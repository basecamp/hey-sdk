@file:OptIn(ExperimentalAtomicApi::class)

package com.basecamp.hey

import com.basecamp.hey.generated.OPEN_WORLD_OPERATIONS
import com.basecamp.hey.generated.Routes
import com.basecamp.hey.generated.models.Account
import com.basecamp.hey.generated.models.AccountPurpose
import com.basecamp.hey.generated.models.AccountStatus
import com.basecamp.hey.generated.models.Identity
import io.ktor.client.HttpClient
import io.ktor.client.HttpClientConfig
import io.ktor.client.engine.HttpClientEngine
import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.plugins.HttpTimeoutCapability
import io.ktor.client.plugins.HttpTimeoutConfig
import io.ktor.client.plugins.timeout
import io.ktor.client.utils.EmptyContent
import io.ktor.client.request.HttpRequestBuilder
import io.ktor.client.request.header
import io.ktor.client.request.prepareRequest
import io.ktor.client.request.request
import io.ktor.client.request.setBody
import io.ktor.client.request.url
import io.ktor.client.statement.HttpResponse
import io.ktor.client.statement.bodyAsChannel
import io.ktor.http.ContentType
import io.ktor.http.Headers
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.URLBuilder
import io.ktor.http.Url
import io.ktor.http.encodedPath
import io.ktor.http.hostWithPort
import io.ktor.http.parseQueryString
import io.ktor.http.takeFrom
import io.ktor.utils.io.readAvailable
import kotlin.concurrent.atomics.AtomicLong
import kotlin.concurrent.atomics.ExperimentalAtomicApi
import kotlin.concurrent.atomics.incrementAndFetch
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.cancel
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.isActive
import kotlinx.coroutines.delay
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.io.files.Path
import kotlinx.serialization.DeserializationStrategy
import kotlinx.serialization.serializer
import kotlin.concurrent.Volatile
import kotlin.random.Random
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeMark
import kotlin.time.TimeSource

/** The wait before the first resend of a path the model says nothing about; each one after doubles it. */
private val DEFAULT_BASE_DELAY: Duration = 1.seconds

/** The statuses a request the model says nothing about — a path the caller wrote — is resent on. */
private val RETRYABLE_STATUSES = listOf(429, 500, 502, 503, 504)

/**
 * The longest `Retry-After` the client waits out before resending. A longer one is not slept
 * and nothing is resent: the answer comes back at once as the error its status maps to,
 * carrying the server's value, so the caller decides whether to wait a day for HEY. Not a cap:
 * waiting the ceiling and resending early would be asking again before HEY said to.
 */
internal const val RETRY_AFTER_CEILING_SECONDS: Long = 60

/**
 * The most one exchange with the token endpoint (CreateToken, RevokeToken) may take, whatever
 * the client's own timeout: it carries a grant or a token, and a stalled one must not hold a
 * sign-in or a refresh for ever. A client timeout shorter than this still wins.
 */
internal val TOKEN_TIMEOUT: Duration = 30.seconds
private const val ACCOUNT_FILTER_PARAMETER = "filtered_account_id"
private const val MAX_REDIRECTS = 10
private val REDIRECT_STATUSES = setOf(301, 302, 303, 307, 308)

/**
 * The redirects a browser form answers a write with, completed or turned away: an account
 * guard answers the same way. A 301, 307 or 308 is a request to send it again, not an answer.
 * A captured one reaches its reader as an empty response, so [HeyClient.sendForm] and
 * [HeyClient.sendUnit] take any of them; a convenience declares its success ([FormSuccess]).
 */
private val FORM_ANSWER_STATUSES = setOf(302, 303)

/**
 * Builder DSL for configuring a [HeyClient].
 *
 * ```kotlin
 * val client = HeyClient {
 *     accessToken("your-token")
 *     userAgent = "my-app/1.0"
 *     enableCache = true
 *     hooks = consoleHooks()
 * }
 * ```
 */
class HeyClientBuilder {
    /** Token provider for authentication. Set via [accessToken]. */
    var tokenProvider: TokenProvider? = null

    /** Custom authentication strategy. Mutually exclusive with [tokenProvider]. */
    var authStrategy: AuthStrategy? = null

    /** Base URL for the API. Defaults to HEY itself. Plain HTTP is refused anywhere but this machine. */
    var baseUrl: String = HeyConfig.DEFAULT_BASE_URL

    /** User-Agent header. */
    var userAgent: String = HeyConfig.DEFAULT_USER_AGENT

    /** Enable ETag-based HTTP caching. [cache] chooses the store; without one, entries are kept in memory. */
    var enableCache: Boolean = false

    /** Enable automatic retry of transient failures. */
    var enableRetry: Boolean = true

    /**
     * The most times any operation is resent after a transient failure. A modelled route is
     * resent as many times as its own policy allows and no more; this only lowers that.
     */
    var maxRetries: Int = HeyConfig.DEFAULT_MAX_RETRIES

    /** Maximum pages a walk reads before it stops (safety cap). */
    var maxPages: Int = HeyConfig.DEFAULT_MAX_PAGES

    /**
     * Request timeout. Use [Duration.INFINITE] to disable. It bounds every request to HEY, but
     * not an attachment upload's transfer to storage, which is bounded by phase instead (see
     * [com.basecamp.hey.services.AttachmentsService.upload]), and a download only by its
     * silence: [HeyClient.download] ends once the transport has given nothing for this long,
     * however long it runs. Disabled, a download has no such bound.
     */
    var timeout: Duration = HeyConfig.DEFAULT_TIMEOUT

    /** The least the client waits before the first resend. A route's own policy holds it up when longer. */
    var baseRetryDelay: Duration? = null

    /**
     * The most the client waits between attempts, jitter included. The wait a `Retry-After`
     * names is honoured as given up to a minute; a longer one is not waited out, and the
     * answer comes back as its error, carrying the server's value.
     */
    var maxRetryDelay: Duration = HeyConfig.DEFAULT_MAX_RETRY_DELAY

    /** The most added at random to each wait. */
    var maxRetryJitter: Duration = HeyConfig.DEFAULT_MAX_RETRY_JITTER

    /** The most a JSON or HTML answer may deliver before the client refuses to hold it. */
    var maxResponseBodyBytes: Int = HeyConfig.DEFAULT_MAX_RESPONSE_BODY_BYTES

    /** The store [enableCache] reads and writes. Defaults to an [InMemoryCache]. */
    var cache: ResponseCache? = null

    /** Observability hooks. */
    var hooks: HeyHooks = NoopHooks

    /**
     * What the durations the hooks are told are measured on: a monotonic clock, so a clock
     * set back or stepped forward while a request is out does not show up in them. Only a
     * test has reason to hand over another.
     */
    internal var timeSource: TimeSource = TimeSource.Monotonic

    /**
     * How long a storage hop may go with no bytes moving before it fails: two minutes. Only a
     * test has reason to shorten it, so it need not wait that long.
     */
    internal var storageStallTimeout: Duration = STORAGE_STALL_TIMEOUT

    /**
     * The most the token endpoint's exchange may take ([TOKEN_TIMEOUT]), whatever [timeout] says.
     * Only a test has reason to shorten it.
     */
    internal var tokenTimeout: Duration = TOKEN_TIMEOUT

    /**
     * The wall clock, in Unix milliseconds, that the `Idempotency-Key` the client mints
     * carries as its time. Only a test has reason to hand over another.
     */
    internal var wallClock: () -> Long = ::epochMillis

    /**
     * Custom Ktor [HttpClientEngine] (e.g., for testing with MockEngine). The client built
     * on it is the SDK's own: there is no way to hand over a configured
     * [HttpClient], since a plugin on one — a retry, a default request, redirect following,
     * response validation — would run ahead of the retry policy, the credential handling on
     * redirects, the error mapping and the timeout this client is responsible for.
     */
    var engine: HttpClientEngine? = null

    /**
     * Where the client does its own file work: kotlinx.coroutines' `Dispatchers.IO` unless the
     * app hands its own. On Kotlin/Native each of that pool's threads, once made, lives for the
     * process and wakes 10 times a second with nothing to do, so an app that keeps pools of its
     * own hands one here.
     */
    var ioDispatcher: CoroutineDispatcher = Dispatchers.IO

    /**
     * Where the client runs what outlives a request, a refresh of its credentials:
     * kotlinx.coroutines' `Dispatchers.Default` unless the app hands its own, for the same reason
     * as [ioDispatcher].
     */
    var backgroundDispatcher: CoroutineDispatcher = Dispatchers.Default

    /** Set a static access token. */
    fun accessToken(token: String) {
        tokenProvider = StaticTokenProvider(token)
    }

    /** Set a dynamic access token provider, which is also asked to refresh after a 401. */
    fun accessToken(provider: TokenProvider) {
        tokenProvider = provider
    }

    /** Set a custom authentication strategy. */
    fun auth(strategy: AuthStrategy) {
        authStrategy = strategy
    }

    internal fun build(): HeyClient {
        if (tokenProvider != null && authStrategy != null) {
            throw HeyException.Usage("Cannot set both accessToken and auth. Use one or the other.")
        }
        if (timeout != Duration.INFINITE && !timeout.isPositive()) {
            throw HeyException.Usage("timeout must be positive or Duration.INFINITE, got: $timeout")
        }
        if (timeout.isFinite() && timeout.inWholeMilliseconds == 0L) {
            throw HeyException.Usage("timeout must be at least one millisecond or Duration.INFINITE, got: $timeout")
        }
        val resolvedAuth = authStrategy
            ?: tokenProvider?.let { BearerAuth(it) }
            ?: throw HeyException.Usage("Authentication must be configured. Use accessToken(\"token\") or auth(strategy).")
        val parsed = parseAbsoluteUrl(baseUrl) ?: throw HeyException.Usage("Invalid base URL: $baseUrl")
        requireSecureEndpoint(parsed)
        // A base URL is an origin and a path prefix, nothing more: a query would ride along
        // on every request, and a userinfo or fragment would ride into every URL the hooks
        // and logs see.
        if (parsed.encodedQuery.isNotEmpty() || parsed.user != null || parsed.encodedFragment.isNotEmpty()) {
            throw HeyException.Usage("base URL must carry no query, credentials or fragment: ${parsed.protocol.name}://${parsed.host}")
        }

        val config = try {
            HeyConfig(
                baseUrl = baseUrl,
                userAgent = userAgent,
                enableCache = enableCache,
                enableRetry = enableRetry,
                timeout = timeout,
                maxRetries = maxRetries,
                maxPages = maxPages,
                baseRetryDelay = baseRetryDelay,
                maxRetryDelay = maxRetryDelay,
                maxRetryJitter = maxRetryJitter,
                maxResponseBodyBytes = if (maxResponseBodyBytes <= 0) HeyConfig.DEFAULT_MAX_RESPONSE_BODY_BYTES else maxResponseBodyBytes,
            )
        } catch (error: IllegalArgumentException) {
            throw HeyException.Usage(error.message ?: "invalid configuration")
        }

        val http =
            engine?.let { HttpClient(it) { configure(timeout) } }
                // Windows' WinHttp copy, whose operations resume once (winhttp/VENDORED.md).
                ?: engineFactory()?.let { HttpClient(it) { configure(timeout) } }
                ?: HttpClient { configure(timeout) }
        val shared = Shared(
            config = config,
            baseUrl = parsed,
            http = http,
            auth = resolvedAuth,
            cache = if (enableCache) cache ?: InMemoryCache() else null,
            hooks = hooks,
            timeSource = timeSource,
            wallClock = wallClock,
            storageStall = storageStallTimeout,
            tokenTimeout = tokenTimeout,
            io = ioDispatcher,
            background = backgroundDispatcher,
        )
        return HeyClient(shared, null, ScopeState(), root = true)
    }

    private fun HttpClientConfig<*>.configure(timeout: Duration) {
        expectSuccess = false
        followRedirects = false
        // Installed with no timeout too, setting none: a request that names its own bound, the
        // token endpoint's, is held to it only by the plugin, whatever the client's timeout.
        install(HttpTimeout) {
            if (timeout.isFinite()) {
                requestTimeoutMillis = timeout.inWholeMilliseconds
                connectTimeoutMillis = timeout.inWholeMilliseconds
                socketTimeoutMillis = timeout.inWholeMilliseconds
            }
        }
    }
}

/**
 * Creates a [HeyClient] using the builder DSL.
 *
 * ```kotlin
 * val client = HeyClient { accessToken("your-token") }
 * val boxes = client.boxes.list()
 * ```
 */
fun HeyClient(block: HeyClientBuilder.() -> Unit): HeyClient = HeyClientBuilder().apply(block).build()

internal class Shared(
    val config: HeyConfig,
    val baseUrl: Url,
    val http: HttpClient,
    val auth: AuthStrategy,
    val cache: ResponseCache?,
    val hooks: HeyHooks,
    val timeSource: TimeSource,
    /** The wall clock the minted `Idempotency-Key` carries ([HeyClientBuilder.wallClock]). */
    val wallClock: () -> Long = ::epochMillis,
    /** The storage hop's stall bound ([HeyClientBuilder.storageStallTimeout]). */
    val storageStall: Duration = STORAGE_STALL_TIMEOUT,
    /** The token endpoint's bound ([HeyClientBuilder.tokenTimeout]). */
    val tokenTimeout: Duration = TOKEN_TIMEOUT,
    /** Where the client's own file work runs ([HeyClientBuilder.ioDispatcher]). */
    val io: CoroutineDispatcher = Dispatchers.IO,
    background: CoroutineDispatcher = Dispatchers.Default,
) {
    /** The read-your-writes jar ([HeyClient.freshAfter]), one for the client and every client derived from it. */
    val freshAfter = FreshAfterJar(timeSource)

    /** What the client knows of its API origin's handling of `Idempotency-Key`, shared the same way. */
    val idempotency = IdempotencySupport()

    /** How many times the credentials have been refreshed, so a 401 answered after someone else refreshed is resent rather than refreshed again. */
    @Volatile
    var refreshes: Long = 0

    /** How many refreshes have run to an answer, renewed or not, so a 401 on credentials a refresh already failed to renew shares that answer. */
    @Volatile
    var refreshRuns: Long = 0

    /** Signing and refreshing go one at a time, and never together. Held for a refresh's whole run. */
    val refreshing = Mutex()

    /** Guards [refresh], [lastRefresh] and [refreshRuns]: held only for a moment, so a stale request can find the refresh in flight while it runs. */
    val refreshGate = Mutex()

    /** The refresh in flight, for every stale request to wait on; null between refreshes. */
    var refresh: Deferred<Boolean>? = null

    /** How the last refresh ended: renewed, not renewed, or with what it threw. */
    var lastRefresh: Result<Boolean>? = null

    /** The bearer the SDK's own strategy last put on a request, so a token the provider rotates of its own accord is seen for the renewal it is. Null until a signing, and again after a refresh. */
    var lastBearer: String? = null

    /** The last [RENDERING_VERSION_HEADER] seen on any response from HEY's origin. Null until one has arrived; a response missing the header never clears a version already seen, since an older server sends none. */
    @Volatile
    var renderingVersion: String? = null

    /** The DPoP nonce each origin handed out last (RFC 9449, 8.2 and 9), by [origin]: a proof for one origin names its nonce alone. */
    private val nonces = mutableMapOf<String, String>()

    /** Guards [nonces]: held only for a read or a write. */
    private val nonceGate = Mutex()

    suspend fun nonce(url: Url): String? = nonceGate.withLock { nonces[origin(url)] }

    suspend fun heardNonce(url: Url, nonce: String) = nonceGate.withLock { nonces[origin(url)] = nonce }

    private fun origin(url: Url) = "${url.protocol.name.lowercase()}://${url.host.lowercase()}:${url.port}"

    /** The credentials a request is signed under: the state of the counters at its signing, read under [refreshing]. */
    fun generation(): Generation = Generation(refreshes, refreshRuns)

    /** Set once the root client closes: a request after that is a mistake the caller is told about, not a cancellation. */
    @Volatile
    var closed: Boolean = false

    /** Where the client runs what outlives a request, a refresh, on [HeyClientBuilder.backgroundDispatcher]. Cancelled when the root client closes. */
    val scope = CoroutineScope(SupervisorJob() + background)

    /**
     * How many times an `UpdateDefaultSender` through this client, or any client derived from
     * it, has succeeded. A default sender remembered under an earlier count is stale.
     */
    val defaultSenderChanges = AtomicLong(0)
}

/**
 * What a client works out about the identity it presents and keeps for as long as it lives.
 * A client derived with [HeyClient.forAccount] starts an empty one of its own.
 */
internal class ScopeState {
    val lock = Mutex()
    var defaultSenderId: Long? = null

    /** [Shared.defaultSenderChanges] as it stood when the identity [defaultSenderId] came from was read. */
    var defaultSenderAt: Long = 0
    var accountUserId: Long? = null
    var boxKinds: Map<String, Long>? = null
}

/**
 * Root client for the HEY API: one authenticated identity, presenting mail from All Accounts
 * unless derived for one linked account with [forAccount].
 *
 * Every service the model describes is an extension property in `com.basecamp.hey.generated`
 * — `client.boxes`, `client.messages`, `client.timeTracks` — created on first use and cached
 * for the lifetime of the client. Thread-safe after construction.
 *
 * ```kotlin
 * import com.basecamp.hey.generated.boxes
 *
 * val client = HeyClient { accessToken("your-token") }
 * val boxes = client.boxes.list()
 * ```
 */
class HeyClient internal constructor(
    internal val shared: Shared,
    /** The linked account this client presents, or null for All Accounts. */
    val accountId: Long?,
    internal val scope: ScopeState,
    /** Whether this is the client the builder made, which owns the transport; a client derived from it does not. */
    private val root: Boolean,
) {
    @PublishedApi
    internal val serviceCache: MutableMap<String, Any> = createServiceCache()

    /** The configuration this client was built from. */
    val config: HeyConfig get() = shared.config

    /** Where HEY is. */
    val baseUrl: Url get() = shared.baseUrl

    /** The hooks this client reports to. */
    val hooks: HeyHooks get() = shared.hooks

    /**
     * The client's read-your-writes jar (docs/write-consistency.md): the `Fresh-After` tokens
     * its writes earned, which its next reads carry. Shared with every client [forAccount]
     * derives from it. The client fills and reads it on its own; this handle is for traffic it
     * does not send, to take a token out ([FreshAfterJar.tokens]) or bring one in
     * ([FreshAfterJar.absorb]), and for a sign-out to empty it ([FreshAfterJar.clear]).
     */
    val freshAfter: FreshAfterJar get() = shared.freshAfter

    /**
     * The last [RENDERING_VERSION_HEADER] this client has seen on any response from HEY's own
     * origin, shared with every client [forAccount] derives from it. Null until one has arrived;
     * a response missing the header never clears a version already seen, since an older server
     * sends none, and a redirect's hop to another origin is not HEY's to name it. A 304 answered
     * from the response cache reads it off the live 304, never off what the cache stored for an
     * earlier answer.
     */
    val renderingVersion: String? get() = shared.renderingVersion

    /**
     * Records [version] as the [renderingVersion], for a rendering version this client did not
     * read off a response of its own: a sync socket's upgrade, say, so the socket and this client
     * report one value. Last write wins, whichever source wrote it.
     */
    fun noteRenderingVersion(version: String) {
        shared.renderingVersion = version
    }

    /**
     * Resolves [url] to the modeled read it addresses, by docs/url-resolution.md's algorithm:
     * a tapped link, a notification's target or an `app_url` becomes a [ResolvedUrl.Resource]
     * naming the operation and its labels, or [ResolvedUrl.Unrecognized], [ResolvedUrl.Foreign]
     * or [ResolvedUrl.Invalid]. Pure and offline: it sends nothing and calls no hook.
     *
     * URLs on the base URL's origin count as this client's HEY; [origins] adds more (a staging or
     * local HEY's, say). Each must be a scheme and an authority with no path, and use https
     * unless its host is localhost, 127.0.0.1 or under .localhost; one that is not throws
     * [HeyException.Usage].
     */
    fun resolveUrl(url: String, origins: List<String> = emptyList()): ResolvedUrl =
        // The base URL as configured and as the client parsed it: both name this client's origin.
        resolveRawUrl(url, resolverOrigins(listOf(shared.config.baseUrl, shared.baseUrl.toString()), origins))

    /**
     * Gets or creates a cached service instance. This is the extension point for external
     * modules to add services without subclassing:
     * ```kotlin
     * val HeyClient.customService: CustomService
     *     get() = service("custom") { CustomService(this) }
     * ```
     */
    inline fun <reified T : Any> service(key: String, crossinline factory: () -> T): T =
        @Suppress("UNCHECKED_CAST")
        (serviceCache.getOrCreate(key) { factory() } as T)

    /** Starts a request for one of the modelled routes. Generated service methods call this. */
    fun operation(route: Route, params: List<Any>): Operation = Operation.forRoute(route, params)

    /**
     * Starts a request for a path the model does not cover. The path is relative to the base
     * URL and gets the same credentials, `.json` suffix, account scope and retry treatment as
     * a modelled one.
     */
    fun request(method: Method, path: String): Operation = Operation.raw(method, path)

    /**
     * A request to one of the endpoints HEY serves only as a browser form: the path as the
     * caller wrote it, a browser's `Accept`, and the redirect taken for the answer rather than
     * followed. It is not retried, whatever its method; a 401 is the exception, and is
     * answered by a credential refresh and one resend like every other request.
     *
     * The model describes none of these paths, so say what the call means with
     * [Operation.info] and [writeInfo] before sending it. Send it with [sendForm] and check
     * the redirect's `Location` against the write's own destination: HEY's account guards
     * answer every write with a 303 to an account page before the action runs, so a 302 or
     * 303 alone does not say the write happened. [sendUnit] returns on any of them unread.
     */
    fun form(method: Method, path: String): Operation =
        request(method, path).formRepresentation().captureRedirects().idempotent(false)

    /**
     * Sends an operation and decodes its JSON body. A route whose work is done once HEY answers
     * a success ([Route.lenientSuccess]) — a message HEY has delivered — answers what an empty
     * JSON object decodes to when a 2xx body is empty, cannot be read or does not decode.
     */
    suspend fun <T> send(operation: Operation, deserializer: DeserializationStrategy<T>): T {
        val label = operation.label()
        val lenient = operation.route?.lenientSuccess == true
        return execute(operation) { response ->
            try {
                decode(response, deserializer, label)
            } catch (error: HeyException.Api) {
                if (!lenient || response.status !in 200..299) throw error
                runCatching { heyJson.decodeFromString(deserializer, "{}") }.getOrElse { throw error }
            }
        }
    }

    /** Sends an operation and decodes its JSON body as [T]. */
    suspend inline fun <reified T> send(operation: Operation): T = send(operation, serializer<T>())

    /**
     * Sends an operation whose answer carries no body worth reading. A 302 or 303 a [form]
     * request captured returns here unread, and it is not a confirmed write: HEY's account
     * guards answer every write with a 303 to an account page before the action runs, so only
     * the write's own destination says it went through. To know, send it with [sendForm] and
     * check the redirect's `Location`.
     */
    suspend fun sendUnit(operation: Operation) {
        execute(operation)
    }

    /** Sends an operation and reads its body as text: the HTML page a route serves no JSON for. */
    suspend fun sendText(operation: Operation): String = execute(operation) { it.text() }

    /** Sends an operation that answers a status meaning "nothing there" with null. */
    suspend fun <T> sendOptional(operation: Operation, deserializer: DeserializationStrategy<T>): T? {
        val label = operation.label()
        return execute(operation) { response -> if (response.empty) null else decode(response, deserializer, label) }
    }

    /** Sends an operation that answers a status meaning "nothing there" with null. */
    suspend inline fun <reified T> sendOptional(operation: Operation): T? = sendOptional(operation, serializer<T>())

    /** Sends a paginated read and keeps the cursor HEY answered with, and the route, so the next page is read under the same policy. */
    suspend fun <T> sendPage(operation: Operation, deserializer: DeserializationStrategy<T>): Page<T> {
        val label = operation.label()
        val info = operation.info
        val route = operation.route
        val options = operation.requestOptions
        return execute(operation) { response -> Page.of(decode(response, deserializer, label), response, shared.baseUrl, info, route, options, deserializer) }
    }

    /** Sends a paginated read and keeps the cursor HEY answered with. */
    suspend inline fun <reified T> sendPage(operation: Operation): Page<T> = sendPage(operation, serializer<T>())

    /**
     * Sends [operation], a GET, and writes the body of its success to the file at [to] as it
     * arrives, a piece at a time, so a file of any size downloads without being held: the body
     * is never in memory but for the piece on its way to the file. It goes to a file of its own
     * in [to]'s folder, `.hey-download-<16 hex digits>.part`, and takes [to]'s place, replacing
     * what was there, only once it is whole, so a download that fails or is cancelled leaves [to]
     * as it was and nothing beside it. Answers how many bytes the file is.
     *
     * [progress] hears how many bytes have been written as each piece goes in, from zero, on
     * the I/O thread that writes them, so it hands the count on and returns. A resend after a
     * failure part way asks only for the rest, `Range: bytes=<written>-`, where the send before
     * declared the file's length, and [progress] goes on from there; a server that answers the
     * whole file instead has it written from the start, and [progress] hears zero again. What
     * [progress] throws ends the download as it was thrown, and is never resent.
     *
     * The client's timeout ends the download only once the transport has given nothing for that
     * long, never because a large file on a slow connection runs long; the engines' own socket
     * timeouts still stand where they have them. A redirect on HEY is followed as any read's
     * is, to the storage service's own host too, and the credentials stay on HEY's; a redirect
     * the storage service answers with is not followed, and is an [HeyException.Api] error
     * carrying its status, since the host HEY named is the only one the file comes from. A refusal is
     * the error its status maps to, its body read as any other refusal's and never written to
     * [to]. A file that cannot be written fails as [HeyException.Usage].
     */
    suspend fun download(operation: Operation, to: Path, progress: (received: Long) -> Unit = {}): Long {
        if (operation.method != Method.GET) throw HeyException.Usage("a download is a GET, not a ${operation.method.name}")
        val sink = DownloadSink(to, progress, shared.config.timeout.takeIf { it.isFinite() }, shared.timeSource, shared.io)
        // A body that goes to a file is no body the response cache could hold or answer a 304 with.
        operation.noCache()
        operation.download = sink
        try {
            // Whether there is a file is the operation's answer, which its hooks hear; the file's
            // move into place is file work, done on the I/O dispatcher like its writes.
            execute(operation) { sink.whole() }
            return sink.finish()
        } catch (failed: Throwable) {
            sink.discard()
            throw failed
        } finally {
            operation.download = null
        }
    }

    /**
     * Sends a form request and reads the redirect it answered with: any 302 or 303, with its
     * `Location`, or the document a `.json` path answered. This is the raw escape hatch and
     * knows no write's success, so the caller checks the `Location` against the write's own
     * destination: HEY's account guards answer every write with a 303 to an account page
     * (`/accounts/{id}/reactivation/new`, `/accounts/{id}/closed`, ...) before the action runs.
     */
    suspend fun sendForm(operation: Operation): FormResponse = execute(operation) { FormResponse.of(it) }

    private fun <T> decode(response: Response, deserializer: DeserializationStrategy<T>, label: String): T =
        try {
            response.json(deserializer)
        } catch (error: HeyException.Api) {
            if (error === response.bodyError) throw error
            throw HeyException.Api(
                "$label: ${error.message}",
                httpStatus = error.httpStatus,
                hint = error.hint,
                retryable = false,
                requestId = error.requestId,
                cause = error.cause,
            )
        }

    /**
     * Sends an operation: applies credentials and account scope, retries transient failures
     * when the operation is idempotent, resends once after a refreshed 401, and answers a
     * cached body on 304. Non-2xx statuses become errors unless the operation treats them as
     * empty.
     */
    suspend fun execute(operation: Operation): Response = execute(operation) { it }

    /**
     * Sends an operation and reads its answer with [transform] — a decode, a parse — inside
     * the operation the hooks hear, so an answer that will not read ends the operation with
     * the error the caller gets, and its duration counts the reading.
     */
    suspend fun <T> execute(operation: Operation, transform: (Response) -> T): T {
        if (shared.closed) throw HeyException.Usage("client is closed")
        if (operation.quiet) return carryingKey(operation) { transform(sent(operation)) }
        return asOperation(operation) { transform(sent(operation)) }
    }

    /** [dispatch], noting a default sender HEY has accepted a change to. */
    private suspend fun sent(operation: Operation): Response {
        val response = dispatch(operation)
        if (operation.route?.id == Routes.UPDATE_DEFAULT_SENDER.id) shared.defaultSenderChanges.incrementAndFetch()
        return response
    }

    /**
     * Runs [block] as one operation the hooks hear: started before it, ended after it with
     * whatever it answered or threw. A convenience made of several requests — a form post
     * and the read-back that answers it — sends each of them quiet inside this, so the
     * hooks hear one operation that ends when the last request is in, with the error the
     * caller gets when any of them fails.
     */
    internal suspend fun <T> asOperation(info: OperationInfo, block: suspend () -> T): T {
        if (shared.closed) throw HeyException.Usage("client is closed")
        val hooks = shared.hooks
        val started = shared.timeSource.markNow()
        hooks.safeOperationStart(info)
        try {
            val value = block()
            hooks.safeOperationEnd(info, OperationResult(elapsedSince(started)))
            return value
        } catch (error: Throwable) {
            // Whatever ended the operation — an error from HEY, a cancellation, a token
            // provider that threw — the hooks hear the end of what they heard the start of.
            hooks.safeOperationEnd(info, OperationResult(elapsedSince(started), reported(error, "operation cancelled")))
            throw error
        }
    }

    /**
     * [asOperation] for an operation of [operation]'s own, whose error names the
     * `Idempotency-Key` that [operation]'s create went out under ([carryingKey]).
     */
    internal suspend fun <T> asOperation(operation: Operation, block: suspend () -> T): T =
        asOperation(operation.info) { carryingKey(operation, block) }

    /**
     * Runs [block] so that whatever [HeyException] it ends with names the `Idempotency-Key`
     * [operation]'s create went out under, when that error names none of its own: a body that
     * will not decode, or a composite's error read off the create's answer, fails a create that
     * may have happened, and the key is what lets the caller resend it safely. The key goes
     * out on a copy ([HeyException.keyedCopy]), since the failure may be one instance other
     * calls get too: a credential refresh's, met by a composite's read-back. The copy keeps
     * the failure's retryability, which the request that failed already decided: a later
     * step's own request, such as an upload's storage PUT, is not the create.
     */
    private suspend fun <T> carryingKey(operation: Operation, block: suspend () -> T): T =
        try {
            block()
        } catch (error: HeyException) {
            val key = operation.sentKey
            throw if (error.idempotencyKey == null && key != null) error.keyedCopy(key, unretryable = false) else error
        }

    /** What the hooks are told an operation or request failed with: a cancellation is named as one. */
    private fun reported(error: Throwable, cancelled: String): Throwable =
        if (error is CancellationException) HeyException.Network(cancelled, retryable = false) else error

    /** How long since [started] on the client's clock, which only runs forward. */
    private fun elapsedSince(started: TimeMark): Duration = started.elapsedNow()

    private suspend fun dispatch(operation: Operation): Response {
        val callerKey = operation.idempotencyKey?.takeIf { operation.keyed }
        if (callerKey != null && !IdempotencyKeys.isSendable(callerKey)) {
            throw HeyException.Usage("an Idempotency-Key is 1 to ${IdempotencyKeys.MAX_KEY_LENGTH} characters, each a printable ASCII character (0x20 to 0x7E)")
        }
        val url = urlFor(operation)
        val answered = attempt(operation, url)
        answered.key?.let { operation.sentKey = it }
        val outcome = runCatching { confirmed(operation, answered, finish(operation, answered)) }
            .onFailure { error -> if (error is HeyException && answered.key != null) error.idempotencyKey = answered.key }
        shared.hooks.safeRequestEnd(
            answered.info,
            RequestResult(
                statusCode = answered.status,
                duration = answered.duration,
                fromCache = outcome.getOrNull()?.fromCache ?: false,
                error = outcome.exceptionOrNull(),
            ),
        )
        return outcome.getOrThrow()
    }

    /**
     * The response, once a read made under [FreshnessMode.Require] is confirmed fresh: a GET's
     * success, a 304 the cache answered included, must carry `Freshness: fresh` from HEY's own
     * origin, read off the live response and never off the cache's stored headers. Anything
     * else is a [NotConfirmedException], never resent. A failure status never gets here: it
     * fails as itself.
     */
    private fun confirmed(operation: Operation, answered: Answered, response: Response): Response {
        if (operation.method != Method.GET || operation.freshness != FreshnessMode.Require) return response
        val received = answered.received
        val freshness = if (fromApiOrigin(operation, received.url)) FreshAfterJar.freshnessOf(received.headers) else null
        if (freshness == "fresh") return response
        throw NotConfirmedException(freshness ?: "unknown", received.status)
    }

    /**
     * Whether a request to [url] is one of HEY's API on its own origin: what takes part in
     * read-your-writes and in learning whether the origin honours `Idempotency-Key`. A URL that
     * authenticates itself is the storage service's, even on HEY's origin, and takes no part.
     */
    private fun fromApiOrigin(operation: Operation, url: Url): Boolean =
        !operation.selfAuthenticating && !operation.storageHop && isSameOrigin(url, shared.baseUrl)

    /**
     * What the retry loop may spend on one operation. A modelled route brings its own policy
     * from the model; the client's settings only make that gentler. A path the caller wrote
     * runs on the client's settings alone. Whatever the policy, an operation that is not
     * idempotent is sent once, and so is everything when retries are off or the call asked
     * for none ([RequestOptions.noRetry]).
     */
    private fun budget(operation: Operation): Budget {
        val config = shared.config
        // One send plus the retries, without wrapping when the retries are as many as an Int holds.
        val ceiling = if (config.maxRetries == Int.MAX_VALUE) Int.MAX_VALUE else config.maxRetries + 1
        val policy = operation.route?.retry
        val (attempts, retryOn, delay) = when {
            policy != null && policy.max > 0 -> Triple(
                minOf(policy.max, ceiling),
                policy.retryOn,
                maxOf(policy.baseDelayMs.milliseconds, config.baseRetryDelay ?: Duration.ZERO),
            )
            policy != null -> Triple(1, emptyList(), DEFAULT_BASE_DELAY)
            else -> Triple(ceiling, RETRYABLE_STATUSES, config.baseRetryDelay ?: DEFAULT_BASE_DELAY)
        }
        // A keyed create is budgeted as an idempotent call would be; the loop spends past its
        // first attempt only once the origin honours keys (attempt's resendable).
        return Budget(
            attempts = if ((operation.idempotent || operation.keyed) && config.enableRetry && !operation.noRetry) attempts else 1,
            retryOn = retryOn,
            delay = minOf(delay, config.maxRetryDelay),
        )
    }

    private class Budget(val attempts: Int, val retryOn: List<Int>, val delay: Duration)

    private class Answered(
        val received: Received,
        val cached: Pair<String, CachedResponse>?,
        val info: RequestInfo,
        val duration: Duration,
        /** The headers the auth strategy set on the request, lowercased: what an answer that echoes them must not leave in the cache. */
        val credentialNames: Set<String>,
        /** The `Idempotency-Key` the answered request carried, when it carried one. */
        val key: String? = null,
    ) {
        val status: Int get() = received.status
    }

    /**
     * An answer read whole while the connection was still live, which is all the SDK keeps
     * of a response: the status and headers, the body up to its bound, and the refusal when
     * the body ran past it, so the transport can be done with the response before the retry
     * loop looks at any of it.
     */
    private class Received(
        val url: Url,
        val status: Int,
        val headers: Headers,
        val body: ByteArray,
        val refusal: HeyException?,
        /** Whether a redirect was followed to get here: the answer is then another resource's, not the one the cache entry was for. */
        val redirected: Boolean,
        /** Whether the request this answers went out with the credentials: a hop to another origin drops them, and they do not come back. */
        val authenticated: Boolean,
        /** The credentials the request this answers was signed under — the last signing, when a hop was signed again. */
        val signedUnder: Generation,
        /** The `Authorization` the request this answers carried, for a 401 to be checked against what the provider would sign with now. */
        val bearer: String?,
    )

    /** The auth strategy failed to sign a hop; the failure is passed on as the strategy threw it. */
    private class Unsigned(val failure: Throwable) : RuntimeException(failure)

    /** What one send came back with: the answer, or the place a redirect points. */
    private sealed class Outcome {
        class Answer(val received: Received) : Outcome()
        class Redirect(val next: Url, val status: Int) : Outcome()
    }

    /** Sends the operation as many times as its retry budget and HEY's answers call for, and hands back the answer it stopped on. */
    private suspend fun attempt(operation: Operation, url: Url): Answered {
        val hooks = shared.hooks
        val budget = budget(operation)
        var attempts = budget.attempts
        var attempt = 1
        var delay = budget.delay
        // Whether the last transport failure came after the request may have been sent.
        var lost = false
        var refreshed = false
        var reproved = false
        var cached: Pair<String, CachedResponse>? = null
        // A create's key, made once per call before its first attempt and outside the retry
        // and refresh loops, so every attempt carries the same one.
        val keyed = if (operation.keyed) {
            operation.idempotencyKey?.let { KeyedCall(it, minted = false, openWorld = operation.route!!.id in OPEN_WORLD_OPERATIONS) }
                ?: KeyedCall(IdempotencyKeys.mint(shared.wallClock()), minted = true, openWorld = operation.route!!.id in OPEN_WORLD_OPERATIONS)
        } else {
            null
        }
        // A keyed create is resent only to an origin that has said it honours keys, and an
        // open-world one never: until then it has the attempts a refresh or a fresh proof
        // add to its first, and no more. A resend without the key is its last attempt.
        var unkeyedAttempts = 1
        var lastAttempt: Int? = null
        fun resendable(): Boolean = keyed == null ||
            (!keyed.openWorld && !keyed.resent && shared.idempotency.current == IdempotencySupport.State.Honoured)
        fun limit(): Int = lastAttempt ?: if (resendable()) attempts else unkeyedAttempts
        // Whether a request for the create has gone out, and under which key the last one did:
        // from then on a failure thrown anywhere in the call — a later attempt's signing, the
        // refresh a 401 earns — names that key and, as a network error, is not retryable.
        var sent = false
        var sentUnder: String? = null

        try {
            while (true) {
                val prepared = prepare(operation, url, cached, keyed?.sentKey)
                cached = prepared.cached
                // A URL that authenticates itself carries its signature in the open, so the hooks hear its origin and nothing more.
                val info = RequestInfo(operation.method.name, if (operation.selfAuthenticating) redactUrls(url.toString()) else url.toString(), attempt)
                hooks.safeRequestStart(info)
                val started = shared.timeSource.markNow()
                sent = true
                sentUnder = keyed?.sentKey
                val outcome = try {
                    Result.success(listened(operation.download) { transmit(operation, url, prepared) })
                } catch (error: CancellationException) {
                    hooks.safeRequestEnd(info, RequestResult(0, elapsedSince(started), error = reported(error, "request cancelled")))
                    throw error
                } catch (unsigned: Unsigned) {
                    // The strategy could not sign a hop: its failure, as it would be on the
                    // first request, not a network failure a resend would repeat.
                    hooks.safeRequestEnd(info, RequestResult(0, elapsedSince(started), error = unsigned.failure))
                    throw unsigned.failure
                } catch (caller: CallerFailed) {
                    // A transfer's progress threw: the caller's own failure, handed back as it was.
                    hooks.safeRequestEnd(info, RequestResult(0, elapsedSince(started), error = caller.failure))
                    throw caller.failure
                } catch (error: HeyException) {
                    Result.failure(error)
                } catch (error: Exception) {
                    // Whether the request may have reached HEY: a connection never made did not.
                    lost = !isConnectFailure(error)
                    Result.failure(networkFailure(error))
                }
                val duration = elapsedSince(started)

                val failure = outcome.exceptionOrNull()
                if (failure != null) {
                    val heard = failure as HeyException
                    // A keyed create's network failure is not retryable to its caller: a blind
                    // resend duplicates on a server that does not honour keys. The key it sent goes
                    // with it, for a resend under that key instead.
                    val error = if (keyed != null && heard is HeyException.Network && heard.retryable) {
                        HeyException.Network(heard.message ?: "Network error", hint = heard.hint, cause = heard.cause, retryable = false)
                    } else {
                        heard
                    }
                    keyed?.sentKey?.let { error.idempotencyKey = it }
                    hooks.safeRequestEnd(info, RequestResult(0, duration, error = error))
                    val lostResponse = lost
                    lost = false
                    // A keyed create's answer lost while nobody knows whether the origin honours
                    // keys: one probe, whose answer may let the create be resent under its key.
                    if (keyed != null && lostResponse && heard.retryable && attempt < attempts) probe(keyed)
                    if (heard.retryable && attempt < limit()) {
                        val wait = waitFor(delay)
                        hooks.safeRetry(info, attempt + 1, error, wait.inWholeMilliseconds)
                        delay(wait)
                        delay = nextDelay(delay)
                        attempt += 1
                        continue
                    }
                    throw error
                }

                val received = outcome.getOrThrow()
                val status = received.status
                // A keyed create's refusals are read from the error body's code: one still in
                // progress under the key joins the statuses that earn a resend.
                val refusalCode = if (keyed?.sentKey != null && status in 400..499) IdempotencyKeys.errorCode(received.body) else null
                val retryable = status in budget.retryOn || (status == 409 && refusalCode == IdempotencyKeys.IN_PROGRESS)
                // A server that does not take the key the SDK minted is sent the create once more
                // without it: a new request, never retried. A caller's key fails as any 400, and an
                // open-world create is never sent again.
                if (status == 400 && refusalCode == IdempotencyKeys.UNSUPPORTED && keyed != null && keyed.minted && !keyed.openWorld) {
                    val cause = HeyException.fromResponse(status, operation.method, received.headers, ByteArray(0))
                    hooks.safeRequestEnd(info, RequestResult(status, duration, error = cause))
                    hooks.safeRetry(info, attempt + 1, cause, 0)
                    keyed.resent = true
                    attempt += 1
                    lastAttempt = attempt
                    continue
                }
                // A 401 that refuses the request's DPoP proof and not its token: its time or its jti
                // (RFC 9449, 7.1), or a nonce it did not name (9). Sent once more with a fresh proof,
                // naming the nonce just heard, and never a refresh, which would spend a good token. A
                // write's redirect is never followed, so the 401 is never a hop of a write that
                // already went through. A server that
                // takes Bearer and DPoP may send a challenge for each, in one field or in fields of
                // their own: the proof's refusal is heard in whichever carries it. Only a request that
                // went out under a DPoP credential sent a proof to refuse; a Bearer request answered
                // with a DPoP challenge beside its own is refreshed as any other.
                val proofRefused = status == 401 && received.authenticated &&
                    received.bearer?.substringBefore(' ')?.equals("DPoP", ignoreCase = true) == true &&
                    received.headers.getAll(HttpHeaders.WWWAuthenticate).orEmpty().any { field -> challengeErrors(field).any { it in PROOF_REFUSALS } }
                if (proofRefused && !reproved) {
                    val cause = HeyException.Auth("DPoP proof refused")
                    hooks.safeRequestEnd(info, RequestResult(status, duration, error = cause))
                    hooks.safeRetry(info, attempt + 1, cause, 0)
                    reproved = true
                    attempt += 1
                    attempts = maxOf(attempts, attempt)
                    unkeyedAttempts = maxOf(unkeyedAttempts, attempt)
                    lastAttempt = lastAttempt?.let { maxOf(it, attempt) }
                    continue
                }
                // A 401 from a hop that carried no credentials rejected none of HEY's: there is
                // nothing to refresh, and nothing a resend would change.
                val renewed = status == 401 && received.authenticated && !proofRefused && !refreshed && try {
                    refreshCredentials(received.signedUnder, received.bearer)
                } catch (error: Throwable) {
                    hooks.safeRequestEnd(info, RequestResult(status, duration, error = reported(error, "request cancelled")))
                    throw error
                }
                // A followed redirect is a read's alone (Operation.followsHops), so a 401 here is
                // never a hop of a write that already went through.
                if (renewed) {
                    val cause = HeyException.Auth("Token refreshed")
                    hooks.safeRequestEnd(info, RequestResult(status, duration, error = cause))
                    hooks.safeRetry(info, attempt + 1, cause, 0)
                    refreshed = true
                    attempt += 1
                    attempts = maxOf(attempts, attempt)
                    unkeyedAttempts = maxOf(unkeyedAttempts, attempt)
                    lastAttempt = lastAttempt?.let { maxOf(it, attempt) }
                    continue
                }
                // A Retry-After on any status that earns a resend — a 503 says how long the
                // outage is expected to last as plainly as a 429 says how long to back off. One
                // past the ceiling is not waited out: the answer goes back as it came, for its
                // status to map to the error carrying the server's value, and no resend is heard.
                val retryAfter = if (retryable) retryAfterSeconds(received.headers["Retry-After"]) else null
                val waitsTooLong = retryAfter != null && retryAfter > RETRY_AFTER_CEILING_SECONDS
                if (retryable && attempt < limit() && !waitsTooLong) {
                    val cause = HeyException.fromResponse(status, operation.method, received.headers, ByteArray(0))
                    // A Retry-After is honoured as given, zero included: HEY saying "now" is not a
                    // reason to wait the backoff instead.
                    val wait = if (retryAfter != null) retryAfter.seconds else waitFor(delay)
                    hooks.safeRequestEnd(info, RequestResult(status, duration, error = cause))
                    hooks.safeRetry(info, attempt + 1, cause, wait.inWholeMilliseconds)
                    delay(wait)
                    delay = nextDelay(delay)
                    attempt += 1
                    continue
                }
                // An answer reached through a redirect is another resource's: the entry looked up
                // for the URL asked for neither satisfies its 304 nor takes its body.
                return Answered(received, cached.takeUnless { received.redirected }, info, duration, prepared.credentials.names, keyed?.sentKey)
            }
        } catch (error: HeyException) {
            val retryableNetwork = error is HeyException.Network && error.retryable
            throw if (keyed != null && sent && (retryableNetwork || (error.idempotencyKey == null && sentUnder != null))) error.keyedCopy(sentUnder) else error
        }
    }

    /**
     * The probe a keyed create's lost answer earns while the origin's handling of keys is
     * unknown: one `GetIdentity` through this client, carrying no key and no `Fresh-After`,
     * sent once and read for nothing but `Idempotency-Key-Honored`. At most one per call,
     * never once the origin is known, never for an open-world create, never with retries off
     * or refused for the call (the caller checked its policy has a second attempt), and never
     * once the caller has cancelled. Whatever the probe meets, the create's own failure is
     * what the caller hears unless the probe left the origin honoured.
     */
    private suspend fun probe(keyed: KeyedCall) {
        if (keyed.probed || keyed.resent || keyed.openWorld) return
        if (shared.idempotency.current != IdempotencySupport.State.Unknown) return
        if (!currentCoroutineContext().isActive) return
        keyed.probed = true
        val probe = operation(Routes.GET_IDENTITY, emptyList()).apply {
            quiet()
            this.probe = true
            noRetry = true
            noCache = true
        }
        try {
            dispatch(probe)
        } catch (error: CancellationException) {
            throw error
        } catch (_: Exception) {
            // Its answer counted when it arrived, whatever it was; a failure says nothing more.
        }
    }

    /**
     * A transport failure as the SDK reports it: what went wrong, with any URL the transport
     * quoted cut back to its origin, since a redirect target can carry a signed query. The
     * transport's own exception is not kept, for the same reason. A timeout is as retryable
     * as any other failure to get an answer; the operation's idempotency and its budget say
     * whether it is resent.
     */
    /** A transport failure. One after a write's success is not retryable: the write took effect, and resending it would repeat it. */
    private fun networkFailure(error: Exception, retryable: Boolean = true): HeyException =
        HeyException.Network(
            "Network error",
            hint = HeyException.truncateMessage(redactUrls(error.message ?: error::class.simpleName ?: "unknown")),
            retryable = retryable,
        )

    /**
     * Answers a 401 with fresh credentials, once for all the requests the stale ones earned
     * it on. Refreshes go one at a time, and a request that was signed before the last
     * refresh is simply resent: the credentials it will pick up are already the new ones.
     * A refresh that did not renew them is shared the same way: every request signed with
     * the credentials it failed to renew gets its answer — not renewed, or what it threw —
     * rather than a refresh of its own, so an outage at the token's issuer costs one call
     * per set of credentials, not one per request. A request signed after that failure
     * earns a fresh attempt, since its 401 is news. A failed refresh leaves the credentials
     * as they were, so a later refresh of them is a refresh of every request's still signed
     * under them: a 401 arriving while it runs joins it, and is resent if it renews them.
     *
     * The refresh runs in the client's own scope rather than the request's, so a request
     * cancelled while waiting for it leaves it running: a refresh half done is a rotated
     * token nobody holds, and every other stale request is waiting on the same one.
     */
    private suspend fun refreshCredentials(signedUnder: Generation, rejected: String?): Boolean {
        if (shared.closed) throw HeyException.Usage("client is closed")
        val refresh = shared.refreshGate.withLock {
            if (shared.refreshes != signedUnder.refreshes) return true
            shared.refresh?.let { return@withLock it }
            if (shared.refreshRuns != signedUnder.runs) return shared.lastRefresh?.getOrThrow() ?: false
            shared.scope.async { runRefresh(rejected) }.also { shared.refresh = it }
        }
        return refresh.await()
    }

    /**
     * One refresh, under the signing lock for its whole run so no request is signed while
     * the credentials are changing hands, and the counts move with them. Before the SDK's
     * own bearer strategy is asked to refresh, its provider is asked what it would sign with
     * now: a token other than the [rejected] one is a renewal the provider already made, so
     * the request is resent with it rather than the new token's refresh token being spent.
     */
    private suspend fun runRefresh(rejected: String?): Boolean = shared.refreshing.withLock {
        val auth = shared.auth
        val outcome = try {
            Result.success(if (auth is BearerAuth && rejected != null && auth.bearer() != rejected) true else auth.refresh())
        } catch (error: Throwable) {
            if (error is CancellationException && !currentCoroutineContext().isActive) {
                // The refresh itself was cancelled — the client closed — so there is no
                // answer to share, and nothing left in flight.
                withContext(NonCancellable) { shared.refreshGate.withLock { shared.refresh = null } }
                throw error
            }
            // Anything else the strategy threw is its answer, a timeout of its own included:
            // one every request signed under these credentials gets, as an SDK failure.
            Result.failure(refreshFailed(error))
        }
        if (outcome.getOrNull() == true) {
            shared.refreshes += 1
            // The next signing carries the renewed token; that is this refresh, not another.
            shared.lastBearer = null
        }
        shared.refreshGate.withLock {
            shared.refreshRuns += 1
            shared.lastRefresh = outcome
            shared.refresh = null
        }
        outcome.getOrThrow()
    }

    /**
     * What a strategy threw from its refresh, as the failure the caller gets: an SDK error of
     * its own passes through, anything else becomes an authentication error carrying it as
     * the cause, with its message in the hint less any URL, since a token endpoint's may
     * carry a credential.
     */
    private fun refreshFailed(error: Throwable): HeyException =
        error as? HeyException
            ?: HeyException.Auth(
                "credential refresh failed",
                hint = HeyException.truncateMessage(redactUrls(error.message ?: error::class.simpleName ?: "unknown")),
                cause = error,
            )

    internal fun urlFor(operation: Operation): Url {
        val builder = operation.url?.let { URLBuilder(it) } ?: run {
            val (path, query) = operation.path.split('?', limit = 2).let { it[0] to it.getOrNull(1) }
            val full = if (operation.jsonSuffix) withJsonExtension(path) else path
            URLBuilder(shared.baseUrl).apply {
                encodedPath = shared.baseUrl.encodedPath.trimEnd('/') + "/" + full.trimStart('/')
                // The caller's query goes out as written; decoding it here would turn a %26 into a second parameter.
                if (!query.isNullOrEmpty()) encodedParameters.appendAll(parseQueryString(query, decode = false))
            }
        }
        for ((name, value) in operation.query) builder.parameters.append(name, value)
        // An unsigned request goes as built. A URL that authenticates itself is the storage
        // service's, and the account scope is HEY's parameter, not its, even when the two share
        // an origin; a route the model sends unsigned — the token endpoint — acts on the
        // identity's session, which no account scopes.
        return if (operation.unsigned) builder.build() else scoped(builder.build())
    }

    /**
     * The URL with the client's account scope on it, when it has one and the URL is HEY's:
     * whatever the URL carried for the filter already, the scope wins, on the first request
     * and on every redirect that stays on the origin.
     */
    private fun scoped(url: Url): Url {
        val accountId = accountId ?: return url
        if (!isSameOrigin(url, shared.baseUrl)) return url
        return URLBuilder(url).apply {
            parameters.remove(ACCOUNT_FILTER_PARAMETER)
            parameters.append(ACCOUNT_FILTER_PARAMETER, accountId.toString())
        }.build()
    }

    private class Prepared(
        val request: HttpRequestBuilder,
        val cached: Pair<String, CachedResponse>?,
        /** What the auth strategy put on the request: the headers a hop to another origin must not carry, and what partitions the cache. */
        val credentials: Credentials,
        /** The credentials the request was signed under, so a 401 knows whether they are already stale, or already known not to renew. */
        val signedUnder: Generation,
    )

    /** The headers an auth strategy added or changed on a request, by lowercased name, with their values. */
    private class Credentials(val headers: Map<String, List<String>>) {
        val names: Set<String> get() = headers.keys

        /**
         * What partitions the cache: every credential header, canonically ordered, so a
         * cookie-signed identity is kept apart from a bearer-signed one and two identities
         * that share a bearer but differ in another header are kept apart too. Each name and
         * each value goes in with its length in front, so two values can never read as one
         * and one as two. Empty when the strategy set nothing, in which case nothing is cached.
         */
        val partition: String? get() =
            headers.entries.sortedBy { it.key }
                .joinToString("") { (name, values) -> "${name.length}:$name${values.size}:" + values.joinToString("") { "${it.length}:$it" } }
                .ifEmpty { null }
    }

    /**
     * Signs a request with the auth strategy, under the refresh lock so no refresh lands
     * between the signing and the count that says which credentials went out, and answers
     * what the strategy put on it. A hop that stays on the origin is signed again for its
     * own URL and method, since a strategy may sign those, once the previous signature is
     * off; a hop to another origin is never signed.
     */
    private suspend fun sign(request: HttpRequestBuilder): Pair<Credentials, Generation> {
        val before = request.headers.build()
        val nonce = shared.nonce(request.url.build())
        if (nonce != null) request.attributes.put(DpopNonce, nonce) else request.attributes.remove(DpopNonce)
        val signedUnder = shared.refreshing.withLock {
            try {
                shared.auth.authenticate(request)
            } catch (refused: IllegalArgumentException) {
                // The transport's refusal of a header value quotes the value; a credential is
                // exactly what a strategy sets, so the refusal is passed on without it.
                throw HeyException.Auth("auth strategy set a header that is not a valid header value")
            }
            if (shared.auth is BearerAuth) {
                // A provider that hands over a new token of its own accord — renewing ahead of
                // expiry, as OAuth libraries do — has refreshed the credentials as surely as a
                // refresh would: a 401 on the token before it is answered by resending, not
                // by refreshing the new one over the top. Only the SDK's own strategy is read
                // this way; a strategy of the caller's may sign every request differently.
                val bearer = request.headers[HttpHeaders.Authorization]
                if (shared.lastBearer != null && bearer != shared.lastBearer) shared.refreshes += 1
                shared.lastBearer = bearer
            }
            shared.generation()
        }
        val added = request.headers.names()
            .filter { name -> request.headers.getAll(name) != before.getAll(name) }
            .associate { name -> name.lowercase() to request.headers.getAll(name).orEmpty().toList() }
        return Credentials(added) to signedUnder
    }

    /** Builds the request for one attempt, and looks the response cache up the first time it is asked for a key. */
    private suspend fun prepare(operation: Operation, url: Url, previous: Pair<String, CachedResponse>?, idempotencyKey: String? = null): Prepared {
        val request = HttpRequestBuilder()
        request.method = operation.method.ktor()
        request.url(url)
        request.header(HttpHeaders.UserAgent, shared.config.userAgent)
        request.header(CONTENT_VERSION_HEADER, HeyConfig.CONTENT_VERSION)
        request.header(HttpHeaders.Accept, operation.accept)
        for ((name, value) in operation.headers) request.header(name, value)
        operation.body?.let { body ->
            val file = body.file
            if (file != null) {
                // Read as it goes, a piece at a time; the storage hop dresses it to report its progress.
                request.setBody(StorageBody(ContentType.parse(body.contentType), body.length, StorageSource.File(file)))
            } else {
                request.header(HttpHeaders.ContentType, body.contentType)
                request.setBody(body.bytes)
            }
        }
        operation.download?.let { download ->
            // A download has no whole-request bound: the client ends it when the transport has
            // given nothing for the timeout ([listened]), and the transport's own socket timeout,
            // where its engine keeps one, when nothing moves on the wire. Lifted with no timeout
            // too, since a client that sets none installs no timeout plugin and CIO then applies
            // its own 15-second request timeout; set only where the engine takes timeouts, as
            // the storage hop sets its own.
            if (HttpTimeoutCapability in shared.http.engine.supportedCapabilities) {
                request.timeout { requestTimeoutMillis = HttpTimeoutConfig.INFINITE_TIMEOUT_MS }
            }
            // A resend asks only for what the sends before it did not write.
            download.range()?.let { request.header(HttpHeaders.Range, it) }
            download.ifRange()?.let { request.header(HttpHeaders.IfRange, it) }
        }
        // The token endpoint's exchange carries a grant or a token to revoke, and is bounded by
        // its own deadline whatever the client's timeout, Duration.INFINITE included; a client
        // timeout shorter than that still wins. Each attempt is bounded afresh.
        if (operation.route?.unsigned == true && HttpTimeoutCapability in shared.http.engine.supportedCapabilities) {
            val bound = minOf(shared.tokenTimeout, shared.config.timeout)
            request.timeout { requestTimeoutMillis = bound.inWholeMilliseconds.coerceAtLeast(1) }
        }
        // An unsigned request goes out as built: no strategy touches it, so nothing partitions
        // a cache for it and a 401 it earns is about the credentials it carried of its own.
        val (credentials, signedUnder) = if (operation.unsigned) Credentials(emptyMap()) to shared.generation() else sign(request)

        val cache = cacheFor(operation)
        val partition = credentials.partition
        var cached = previous
        if (cache != null && partition != null) {
            val key = cacheKey(url.toString(), partition)
            if (cached == null || cached.first != key) cached = lookUp(cache, key)
        } else {
            cached = null
        }
        cached?.second?.etag?.takeIf { it.isNotEmpty() }?.let { request.header(HttpHeaders.IfNoneMatch, it) }
        idempotencyKey?.let { request.header(IdempotencyKeys.HEADER, it) }
        // A read of HEY's API carries the jar's live tokens, oldest first, and asks every cache
        // between it and HEY to revalidate; the response cache still sends its validator.
        if (carriesTokens(operation, url)) attachTokens(request, hop = false)
        return Prepared(request, cached, credentials, signedUnder)
    }

    /** Whether a request to [url] carries the jar's tokens: a read of HEY's API, unless it is the probe or omits them. */
    private fun carriesTokens(operation: Operation, url: Url): Boolean =
        operation.method == Method.GET && !operation.probe && operation.freshness != FreshnessMode.Omit && fromApiOrigin(operation, url)

    /**
     * Sets the jar's live tokens on [request], with the `no-cache` that rides with them, as the
     * jar holds them now. With none live, a [hop] takes off those it copied from the request
     * before it.
     */
    private fun attachTokens(request: HttpRequestBuilder, hop: Boolean) {
        val carried = shared.freshAfter.sendable()
        if (carried.isNotEmpty()) {
            request.headers[FreshAfterJar.FRESH_AFTER] = carried.joinToString(FreshAfterJar.SEPARATOR)
            request.headers[HttpHeaders.CacheControl] = "no-cache"
        } else if (hop && request.headers.contains(FreshAfterJar.FRESH_AFTER)) {
            request.headers.remove(FreshAfterJar.FRESH_AFTER)
            request.headers.remove(HttpHeaders.CacheControl)
        }
    }

    private fun lookUp(cache: ResponseCache, key: String): Pair<String, CachedResponse> {
        val entry = cache.get(key)
        return when {
            entry == null -> key to CachedResponse("", ByteArray(0))
            entry.body.size <= shared.config.maxResponseBodyBytes -> key to entry
            else -> {
                cache.invalidate(key)
                key to CachedResponse("", ByteArray(0))
            }
        }
    }

    /** The cache the operation reads and writes, when there is one to use. Only a JSON GET is cached. */
    private fun cacheFor(operation: Operation): ResponseCache? =
        if (!operation.noCache && operation.method == Method.GET && operation.accept == "application/json") shared.cache else null

    /**
     * Sends one request and follows the redirects it is answered with, up to [MAX_REDIRECTS]
     * hops, unless the operation is one that takes the redirect for its answer. Credentials
     * stay on the origin they were meant for: once the chain leaves the origin it started on,
     * every hop goes out with only the headers [crossesOrigins] allows, whatever the auth
     * strategy or the caller called theirs. A hop that stays on HEY keeps the client's account
     * scope, unless the request went out unsigned: that URL is the storage service's, wherever
     * it lives, and its hops go as named. A `Location` naming a username or a password is not
     * followed, and neither is a download's redirect once it has left HEY for storage.
     *
     * Each response is read through Ktor's streaming form, so the body is bounded while it
     * is still arriving rather than after the transport has held all of it.
     */
    private suspend fun transmit(operation: Operation, start: Url, prepared: Prepared): Received {
        var url = start
        var request = prepared.request
        var credentials = prepared.credentials
        var signedUnder = prepared.signedUnder
        var hops = 0
        var authenticated = !operation.unsigned
        // Whether a hop has left the origin the request started on: from then on, every hop
        // carries only the allowlisted headers, even one that comes back.
        var left = false
        while (true) {
            // The storage hop goes under a watchdog of its own, each hop of it afresh, rather
            // than the client's timeout; every other request goes as built.
            val hop = if (operation.storageHop) StorageHop(shared.storageStall, "${url.protocol.name}://${url.hostWithPort}") else null
            val sent = hop?.dress(request, timeouts = HttpTimeoutCapability in shared.http.engine.supportedCapabilities, operation.storageProgress) ?: request
            val exchange: suspend () -> Outcome = {
                shared.http.prepareRequest(sent).execute { response ->
                    hop?.answered(response)
                    // A download's head is something heard: a hop starts its quiet from its own answer.
                    operation.download?.heard()
                    // A server hands out its next DPoP nonce with any answer, a redirect's included
                    // (RFC 9449, 8.2), and the proofs for that origin name it from then on: the hop
                    // after it among them.
                    response.headers[DPOP_NONCE]?.let { shared.heardNonce(url, it) }
                    // A redirect may leave HEY's own origin -- a storage service's, say -- and
                    // that hop's Hey-Rendering-Version, if it sent one at all, is not HEY's to name.
                    if (isSameOrigin(url, shared.baseUrl)) {
                        response.headers[RENDERING_VERSION_HEADER]?.let { shared.renderingVersion = it }
                    }
                    // Every answer from HEY's API, whatever its method or status and before
                    // anything decodes it, may bring a read-your-writes token and says whether
                    // the origin honours Idempotency-Key. The probe's counts for the second alone.
                    if (fromApiOrigin(operation, url)) observe(operation, response.status.value, response.headers)
                    // A hop from https down to plain http is never taken, on any hop of the chain:
                    // a 307 or 308 would resend the body in the clear. The 3xx is the answer, an
                    // error carrying its status, as for a route that follows no redirect.
                    val target = if (operation.captureRedirects) null else redirectTarget(url, response)
                    // Nor is one to a Location naming a username or a password, on any origin:
                    // the hop would send them as Basic credentials. The error names no Location.
                    // And a download's hop to storage is the host HEY named, not one that host
                    // names in turn: once off HEY's origin, a download's redirect is its answer.
                    val refused = target != null && (
                        isDowngrade(url, target) ||
                            carriesUserinfo(target, response.headers[HttpHeaders.Location].orEmpty()) ||
                            (operation.download != null && !isSameOrigin(url, shared.baseUrl))
                        )
                    val next = target.takeUnless { refused }
                    // A request whose body is itself a credential takes no hop, since a redirect that
                    // kept the body would hand it to wherever the Location points: the 3xx is its answer.
                    if (next != null && operation.followsHops) Outcome.Redirect(next, response.status.value) else Outcome.Answer(receive(operation, url, response, hops > 0, authenticated, signedUnder, credentials.headers["authorization"]?.firstOrNull(), refusedHop = refused, hop = hop))
                }
            }
            val outcome = hop?.guard(exchange) ?: exchange()
            when (outcome) {
                is Outcome.Answer -> return outcome.received
                is Outcome.Redirect -> {
                    if (hops == MAX_REDIRECTS) {
                        throw HeyException.Network("${operation.label()} redirected more than $MAX_REDIRECTS times", retryable = false)
                    }
                    // A hop of an unsigned request goes where it was sent, as the first request
                    // did: the storage URL authenticates itself, and the account scope is not its.
                    val next = if (operation.unsigned) outcome.next else scoped(outcome.next)
                    requireSecureEndpoint(next)
                    val sameOrigin = isSameOrigin(url, next)
                    if (!sameOrigin) authenticated = false
                    if (!isSameOrigin(start, next)) left = true
                    request = redirected(request, outcome.status, next, credentials.names, left, download = operation.download != null)
                    // A hop that stays on HEY's API carries the jar's tokens as they are now, not
                    // as the request before it did: the answer it left may have brought one.
                    if (!left && carriesTokens(operation, next)) attachTokens(request, hop = true)
                    // The signature was for the URL and method the hop left behind; on the
                    // origin it is made again for the ones it goes to, and off it never is. The
                    // count moves with it: a 401 on the hop is about the credentials it carried.
                    if (sameOrigin && authenticated) {
                        val (signed, count) = try {
                            // Signing may wait on another request's refresh, which is no silence
                            // of the transport's: a download's watch counts none of it.
                            operation.download?.waitingOnClient { sign(request) } ?: sign(request)
                        } catch (error: CancellationException) {
                            throw error
                        } catch (error: Throwable) {
                            throw Unsigned(error)
                        }
                        credentials = signed
                        signedUnder = count
                    }
                    url = next
                    hops += 1
                }
            }
        }
    }

    /**
     * What one answer from HEY's API tells the client: a `Fresh-After` token to capture, and
     * whether the origin honours `Idempotency-Key`.
     */
    private fun observe(operation: Operation, status: Int, headers: Headers) {
        shared.idempotency.observe(status, headers)
        if (operation.probe) return
        FreshAfterJar.tokenOf(headers)?.let { shared.freshAfter.capture(it) }
    }

    /** Reads what the SDK keeps of a response while the connection is live: a 304 has no body to read, and a body past its bound is refused there and then. */
    private suspend fun receive(operation: Operation, url: Url, response: HttpResponse, redirected: Boolean, authenticated: Boolean, signedUnder: Generation, bearer: String?, refusedHop: Boolean = false, hop: StorageHop? = null): Received {
        val status = response.status.value
        val headers = response.headers
        // A 304, a status the operation takes for "nothing there", the redirect a form takes
        // for its answer, and the redirect a request that follows none is refused by carry
        // nothing the SDK reads, so their bodies are not read at all — and so cannot be refused
        // for their size, or lost mid-read into a failure the retry loop would answer. A
        // downgrade the SDK refused to follow is such a redirect too.
        val bodyless = refusedHop || status == 304 || status in operation.emptyOn ||
            (operation.captureRedirects && status in FORM_ANSWER_STATUSES) ||
            (!operation.followsHops && status in 300..399)
        if (bodyless) return Received(url, status, headers, ByteArray(0), refusal = null, redirected, authenticated, signedUnder, bearer)
        // A download's success goes to its file as it arrives and is never held; a body lost part
        // way fails as the transport says, for the retry loop to answer as any read's.
        val download = operation.download
        if (download != null && status in 200..299) {
            return try {
                download.receive(response.bodyAsChannel(), status, headers)
                Received(url, status, headers, ByteArray(0), refusal = null, redirected, authenticated, signedUnder, bearer)
            } catch (refusal: HeyException) {
                Received(url, status, headers, ByteArray(0), refusal, redirected, authenticated, signedUnder, bearer)
            }
        }
        val cap = if (isParsed(operation.accept)) shared.config.maxResponseBodyBytes else HeyConfig.MAX_RESPONSE_BODY_BYTES
        // The token endpoint answers a few hundred bytes of JSON, whatever its status: it is
        // read to a mebibyte at most, a success past that refused like any other.
        val bound = if (operation.route?.unsigned == true) minOf(cap, HeyException.MAX_ERROR_BODY_BYTES) else cap
        // A refusal is read only as far as the error keeps of it, and that much is kept: the
        // read stops at the mebibyte without waiting on a byte past it, so a body that fills
        // it and then stalls still answers with its status. A configured cap below that
        // still refuses the body past it, as it refuses a success's.
        val prefix = status >= 400 && bound >= HeyException.MAX_ERROR_BODY_BYTES
        // A body lost mid-read: what the status makes of it.
        fun lost(error: Exception): Received =
            // A route whose work is done once HEY answers a success reads a 2xx body lost
            // mid-read as no body at all: the write went through either way.
            if (status in 200..299 && operation.route?.lenientSuccess == true) {
                Received(url, status, headers, ByteArray(0), refusal = null, redirected, authenticated, signedUnder, bearer)
            } else if (status in 200..299 && operation.rawWrite) {
                // A raw write HEY answered a success has taken effect: the lost body is kept
                // as the answer's refusal, which finish attaches to the success, rather than
                // thrown into the retry loop, which would send a PUT or DELETE again.
                Received(url, status, headers, ByteArray(0), networkFailure(error, retryable = false), redirected, authenticated, signedUnder, bearer)
            } else if (status >= 300 && status != 304) {
                // An error body, or the body of a redirect followed no further, cut short is
                // still the status's answer: thrown bare, the read's failure would reach the
                // caller as a network error with no status, and a 404 or a 401 would read as the
                // connection dropping. finish maps the status, with the loss as its hint.
                Received(url, status, headers, ByteArray(0), networkFailure(error, retryable = false), redirected, authenticated, signedUnder, bearer)
            } else {
                throw error
            }
        return try {
            val body = if (prefix) readBody(response, HeyException.MAX_ERROR_BODY_BYTES, hop, download, prefix = true) else readBody(response, bound, hop, download)
            Received(url, status, headers, body, refusal = null, redirected, authenticated, signedUnder, bearer)
        } catch (refusal: HeyException) {
            Received(url, status, headers, ByteArray(0), refusal, redirected, authenticated, signedUnder, bearer)
        } catch (error: CancellationException) {
            // The storage hop's watchdog, and a download's watch, give up an answer's stalled
            // body by cancelling it: that is the body lost, which the status outranks, not the
            // caller cancelling.
            val stalled = hop?.stalled() ?: download?.silenced()
            if (stalled == null || !currentCoroutineContext().isActive) throw error
            lost(stalled)
        } catch (error: Exception) {
            lost(download?.silenced() ?: error)
        }
    }

    private fun redirectTarget(url: Url, response: HttpResponse): Url? {
        if (response.status.value !in REDIRECT_STATUSES) return null
        val location = response.headers[HttpHeaders.Location] ?: return null
        return resolveReference(url, location)
    }

    /**
     * The request for the hop: the outgoing one's headers less the validator, less the
     * strategy's own headers (they are put back by a fresh signing when the hop stays on the
     * origin), and, once the chain has [left] its origin, less everything [crossesOrigins] does
     * not allow.
     */
    private fun redirected(outgoing: HttpRequestBuilder, status: Int, to: Url, credentialHeaders: Set<String>, left: Boolean, download: Boolean): HttpRequestBuilder {
        val request = HttpRequestBuilder()
        // A 303 says fetch the answer, whatever the method; a 301 or 302 is only allowed to
        // turn a POST into a GET, and leaves a PUT, PATCH or DELETE as it was, since a GET in
        // its place would report a mutation done that never reached where it was sent; a 307
        // or 308 keeps everything.
        val keepBody = when (status) {
            303 -> outgoing.method == HttpMethod.Get || outgoing.method == HttpMethod.Head
            301, 302 -> outgoing.method != HttpMethod.Post
            else -> true
        }
        request.method = if (keepBody) outgoing.method else HttpMethod.Get
        request.url(to)
        val withBody = keepBody && outgoing.body !is EmptyContent
        outgoing.headers.entries().forEach { (name, values) ->
            // The validator was the resource asked for's; the one pointed to has its own.
            if (name.equals(HttpHeaders.IfNoneMatch, true)) return@forEach
            if (name.lowercase() in credentialHeaders) return@forEach
            if (left && !crossesOrigins(name, withBody, download)) return@forEach
            // A hop that drops the body drops everything that described it — the type, the
            // length, the checksum storage wanted — since a GET with a Content-MD5 and nothing
            // to check it against is a request the destination may well refuse.
            if (!keepBody && isContentHeader(name)) return@forEach
            values.forEach { request.headers.append(name, it) }
        }
        if (keepBody) request.setBody(outgoing.body)
        // A download keeps no whole-request bound on its hops either: the storage service's
        // answer, a blob's redirect away, carries the file.
        outgoing.getCapabilityOrNull(HttpTimeoutCapability)?.let { request.setCapability(HttpTimeoutCapability, it) }
        return request
    }

    private fun finish(operation: Operation, answered: Answered): Response {
        val received = answered.received
        val status = received.status
        val headers = received.headers
        // A keyed create HEY refused because it cannot tell whether an earlier attempt under
        // the key happened: the create may or may not have, which no other error says.
        val sentKey = answered.key
        if (sentKey != null && (status == 409 || status == 410)) {
            if (IdempotencyKeys.isOutcomeUnknown(status, IdempotencyKeys.errorCode(received.body))) {
                throw OutcomeUnknownException(
                    sentKey,
                    status,
                    IdempotencyKeys.errorMessage(received.body) ?: OutcomeUnknownException.DEFAULT_MESSAGE,
                    headers["X-Request-Id"],
                )
            }
        }
        if (status == 304) {
            val (key, entry) = answered.cached ?: (null to null)
            if (entry == null || entry.etag.isEmpty()) {
                throw HeyException.Api("304 received but no cached response available", httpStatus = 304, retryable = false)
            }
            // The 304 answers with the cached body under the cached headers, updated by what
            // it carried, and the entry keeps that update: a validator or cursor HEY moved
            // is what the next read goes out with, and a no-store on the 304 ends the entry.
            val merged = entry.headersUpdatedBy(headers)
            val cache = shared.cache
            if (cache != null && key != null) {
                if (forbidsStoring(merged)) {
                    cache.invalidate(key)
                } else {
                    cache.set(key, CachedResponse(merged[HttpHeaders.ETag] ?: entry.etag, entry.body, storableHeaders(merged, answered.credentialNames)))
                }
            }
            // The caller gets a copy: the entry's bytes are the cache's, and a Response's body is the caller's to do with as it likes.
            return Response(200, merged, entry.body.copyOf(), received.url, fromCache = true, empty = false)
        }
        received.refusal?.takeUnless { status in 200..299 && operation.route?.lenientSuccess == true }?.let { refusal ->
            if (status in 200..299 && operation.rawWrite) {
                return Response(status, headers, ByteArray(0), received.url, fromCache = false, empty = false, bodyError = refusal)
            }
            if (status in 200..299) throw refusal
            // The status is what matters about a failure, and a body the client would not
            // hold is no reason to lose it: the error is the one the status maps to, told why
            // its body is missing.
            throw HeyException.fromResponse(status, operation.method, headers, ByteArray(0), refusal)
        }
        val body = received.body
        if (status in 200..299) {
            val key = answered.cached?.first
            val cache = shared.cache
            if (key != null && cache != null) {
                val etag = headers[HttpHeaders.ETag]
                when {
                    // A read HEY answered from a replica behind the writes its tokens name is
                    // handed back but never kept, and the entry it would have replaced stays:
                    // the next read revalidates against what was held before.
                    FreshAfterJar.freshnessOf(headers) == "stale" -> Unit
                    // An answer HEY says not to keep is not kept, and neither is what it replaced.
                    forbidsStoring(headers) -> cache.invalidate(key)
                    etag != null && body.isNotEmpty() -> cache.set(key, CachedResponse(etag, body.copyOf(), storableHeaders(headers, answered.credentialNames)))
                    // A success that cannot be revalidated — no validator, or nothing to hold —
                    // has replaced what was held, so the old entry goes rather than being sent
                    // back as a validator for a body HEY has moved on from.
                    else -> cache.invalidate(key)
                }
            }
            // A success the route lists as empty (a 204 for a day with no journal entry) is
            // "nothing there": its body went unread above, and the entry it replaced is gone.
            return Response(status, headers, body, received.url, fromCache = false, empty = status in operation.emptyOn)
        }
        if (status in operation.emptyOn || (operation.captureRedirects && status in FORM_ANSWER_STATUSES)) {
            return Response(status, headers, body, received.url, fromCache = false, empty = true)
        }
        if (operation.captureRedirects && status in REDIRECT_STATUSES) {
            throw HeyException.Api(
                "${operation.label()} answered $status; a form write completes with a 302 or 303, and a $status asks for the request again",
                httpStatus = status,
                retryable = false,
                requestId = headers["X-Request-Id"],
            )
        }
        // A storage service's refusal, or a hop's, is a document of its own, and one that echoes
        // the signature it refused would carry it into the error: its status says it all.
        val answeredByHey = !operation.selfAuthenticating && !received.redirected
        throw HeyException.fromResponse(status, operation.method, headers, if (answeredByHey) body else ByteArray(0))
    }

    /**
     * Reads a body up to its bound and refuses it on the first byte past. The buffer never
     * grows past the bound plus one byte — the one that proves the bound was passed — so a
     * body at the bound is held once and a body past it costs no more than the bound. A body
     * whose `Content-Length` already says it is past the bound is refused before any of it is
     * read. With [prefix], the body is read to the bound and no further, and what was read is
     * the answer: the rest is let go unread, never waited on.
     */
    private suspend fun readBody(response: HttpResponse, bound: Int, hop: StorageHop? = null, download: DownloadSink? = null, prefix: Boolean = false): ByteArray {
        if (!prefix) {
            val declared = response.headers[HttpHeaders.ContentLength]?.trim()?.toLongOrNull()
            if (declared != null && declared > bound) {
                val refusal = tooLarge(bound)
                response.bodyAsChannel().cancel(refusal)
                throw refusal
            }
        }
        val channel = response.bodyAsChannel()
        hop?.reading(channel)
        download?.readingAnswer(response, channel)
        // A prefix needs no byte past its bound: it is not refused, so nothing is to be proved.
        val limit = if (prefix || bound == Int.MAX_VALUE) bound else bound + 1
        var out = ByteArray(minOf(16 * 1024, limit))
        var size = 0
        while (true) {
            if (prefix && size == bound) {
                // As much as an error keeps: the rest is never read, so a body that stalls
                // past it holds nothing up.
                channel.cancel(null)
                break
            }
            if (size == out.size) out = out.copyOf(minOf(out.size.toLong() * 2, limit.toLong()).toInt())
            val read = channel.readAvailable(out, size, out.size - size)
            if (read < 0) break
            if (read > 0) {
                hop?.progress()
                download?.heard()
            }
            size += read
            if (size > bound) {
                val refusal = tooLarge(bound)
                // Let the transport go of the rest right here, rather than leaving a body it
                // will never be read for the connection's cleanup to drain or wait on.
                channel.cancel(refusal)
                throw refusal
            }
        }
        return out.copyOf(size)
    }

    private fun tooLarge(bound: Int): HeyException =
        HeyException.Api("response body exceeds $bound bytes", httpStatus = null, retryable = false, responseTooLarge = true)

    private fun waitFor(delay: Duration): Duration {
        val jitter = shared.config.maxRetryJitter
        val added = if (jitter.isPositive()) Random.nextLong(jitter.inWholeMilliseconds + 1).milliseconds else Duration.ZERO
        return minOf(delay + added, shared.config.maxRetryDelay)
    }

    private fun nextDelay(delay: Duration): Duration = minOf(delay * 2, shared.config.maxRetryDelay)

    /**
     * Derives a client that presents mail from one linked account and acts as that account's
     * user and default sender. The account is checked against the identity first, so a stale
     * or foreign id fails here rather than on the first read.
     *
     * Calendar, journal, habits and time tracking belong to the identity, so they read the
     * same through a scoped client.
     */
    suspend fun forAccount(accountId: Long): HeyClient {
        if (accountId <= 0) throw HeyException.Usage("account id must be positive")
        val unscoped = HeyClient(shared, null, ScopeState(), root = false)
        val senderChanges = shared.defaultSenderChanges.load()
        val identity = unscoped.identity()
        val accessible = identity.accounts.orEmpty().any { it.id == accountId && accountIsAccessible(it) }
        if (!accessible) throw HeyException.NotFound("accessible account not found: $accountId")
        val scope = ScopeState()
        scope.defaultSenderId = defaultSenderFor(identity, accountId)
        scope.defaultSenderAt = senderChanges
        scope.accountUserId = identity.allUsers.orEmpty().firstOrNull { it.accountId == accountId }?.id
        return HeyClient(shared, accountId, scope, root = false)
    }

    /**
     * The sender a message goes out as when the caller names none: the scoped account's
     * default sender, or the identity's default sender for All Accounts.
     */
    suspend fun defaultSenderId(): Long = defaultSenderId(quiet = false)

    /**
     * [defaultSenderId] read inside a convenience's own operation ([asOperation]): the identity
     * read is sent quiet, so the hooks hear only the convenience, ending with the error the
     * lookup threw when it fails.
     */
    internal suspend fun defaultSenderIdQuietly(): Long = defaultSenderId(quiet = true)

    private suspend fun defaultSenderId(quiet: Boolean): Long = scope.lock.withLock {
        val senderChanges = shared.defaultSenderChanges.load()
        scope.defaultSenderId?.let { if (scope.defaultSenderAt == senderChanges) return it }
        val identity = identity(quiet)
        val id = defaultSenderFor(identity, accountId)
            ?: when (accountId) {
                null -> identity.primaryContact?.id ?: throw HeyException.Api("no sender found in identity", httpStatus = null, retryable = false)
                else -> throw HeyException.NotFound("sender for account not found: $accountId")
            }
        scope.defaultSenderId = id
        scope.defaultSenderAt = senderChanges
        id
    }

    /** The identity's user in the scoped account, which is what a record is filed under. */
    suspend fun accountUserId(): Long {
        val accountId = accountId ?: throw HeyException.Usage("account user id needs an account-scoped client")
        return scope.lock.withLock {
            scope.accountUserId?.let { return it }
            val identity = identity()
            val user = identity.allUsers.orEmpty().firstOrNull { it.accountId == accountId }
                ?: throw HeyException.NotFound("user for account not found: $accountId")
            scope.accountUserId = user.id
            user.id
        }
    }

    /** The identity read the client makes for itself, sent as the `GetIdentity` operation. */
    private suspend fun identity(quiet: Boolean = false): Identity =
        send(operation(Routes.GET_IDENTITY, emptyList()).apply { if (quiet) quiet() })

    /**
     * Shuts down the HTTP client. Only the client the builder made does so: one derived with
     * [forAccount] shares the transport with the client it came from and its siblings, and
     * closing it closes nothing.
     */
    fun close() {
        if (!root) return
        shared.closed = true
        shared.scope.cancel()
        shared.http.close()
    }
}

private fun accountIsAccessible(account: Account): Boolean {
    val status = account.status
    val purpose = account.purpose
    return status == AccountStatus.ACTIVE || (status == AccountStatus.INACTIVE && (purpose == AccountPurpose.WORK || purpose == AccountPurpose.DOMAINS))
}

private fun defaultSenderFor(identity: Identity, accountId: Long?): Long? {
    val senders = identity.senders.orEmpty().filter { accountId == null || it.accountId == accountId }
    return (senders.firstOrNull { it.default == true } ?: senders.firstOrNull())?.id
}

/** HEY answers JSON to paths ending in `.json`; a path whose last segment has no extension gets one. */
internal fun withJsonExtension(path: String): String {
    val lastSegment = path.substringAfterLast('/')
    return if (path.isEmpty() || path.endsWith("/") || lastSegment.contains('.')) path else "$path.json"
}

internal fun Method.ktor(): HttpMethod = when (this) {
    Method.GET -> HttpMethod.Get
    Method.POST -> HttpMethod.Post
    Method.PUT -> HttpMethod.Put
    Method.PATCH -> HttpMethod.Patch
    Method.DELETE -> HttpMethod.Delete
}

/** Whether the answer carries `Cache-Control: no-store`, which forbids holding any part of it. */
private fun forbidsStoring(headers: Headers): Boolean =
    headers.getAll(HttpHeaders.CacheControl).orEmpty().any { value ->
        value.split(',').any { directive -> directive.substringBefore('=').trim().equals("no-store", ignoreCase = true) }
    }

/** The headers a cache entry keeps beside the body: everything HEY sent that is not a credential. */
/** The headers a cache entry keeps beside the body: everything HEY sent that is not a credential — the usual suspects, and whatever the strategy signs with, should HEY echo it. */
private fun storableHeaders(headers: Headers, credentialNames: Set<String>): Map<String, List<String>> =
    headers.entries()
        .filter { (name, _) -> !isSensitiveHeader(name) && name.lowercase() !in credentialNames }
        .associate { (name, values) -> name to values.toList() }

/**
 * Whether the answer to a request that asked for this is a document the SDK holds whole and
 * goes on to parse — JSON, a `+json` type, or HTML, anywhere in the `Accept` list — and so is
 * held to the configured cap. Anything else, a blob or an export, is held to the fixed one.
 */
internal fun isParsed(accept: String): Boolean =
    accept.isEmpty() || accept.split(',').any { part ->
        val mediaType = part.substringBefore(';').trim()
        mediaType == "application/json" || mediaType.endsWith("+json") || mediaType == "text/html"
    }

/**
 * The credentials a request went out with, by the counts at its signing: how many refreshes
 * had renewed them, and how many refreshes had run at all. The first says whether a 401 is
 * already answered by someone else's refresh; the second whether a refresh of these very
 * credentials already ran and failed, in which case its answer is this request's too.
 */
internal class Generation(val refreshes: Long, val runs: Long)

/** The errors a DPoP challenge names for a proof refused, not a token (RFC 9449, 7.1 and 9). */
private val PROOF_REFUSALS = setOf("invalid_dpop_proof", "use_dpop_nonce")

private const val DPOP_NONCE = "DPoP-Nonce"
