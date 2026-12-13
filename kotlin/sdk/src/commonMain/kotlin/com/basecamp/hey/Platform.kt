package com.basecamp.hey

import io.ktor.client.engine.HttpClientEngineFactory
import kotlin.time.Clock

/** Creates a thread-safe mutable map for service caching. */
@PublishedApi
internal expect fun <V> createServiceCache(): MutableMap<String, V>

/**
 * The value under [key] in a cache made by [createServiceCache], made with [factory] the
 * first time and only then: two callers asking at the same moment get the same value.
 */
@PublishedApi
internal expect fun <V : Any> MutableMap<String, V>.getOrCreate(key: String, factory: () -> V): V

/** The SHA-256 of [bytes], as lowercase hex. */
internal expect fun sha256Hex(bytes: ByteArray): String

/** The MD5 of [bytes], which is the checksum Active Storage wants a blob reserved with. */
internal fun md5(bytes: ByteArray): ByteArray = md5().apply { update(bytes, 0, bytes.size) }.digest()

/** An MD5 taken a piece at a time, for a file too large to hold whole. */
internal interface Md5 {
    fun update(bytes: ByteArray, offset: Int, length: Int)

    fun digest(): ByteArray
}

/** A new [Md5], over nothing yet. */
internal expect fun md5(): Md5

/** Today where this machine is, as a calendar day: the day a calendar write with no day named is filed on, as Go and Rust file it. */
internal expect fun todayLocalDate(): CalendarDate

/**
 * That many bytes from the platform's cryptographically secure source: `SecureRandom` on the JVM,
 * the system's own generator on the native targets. For a nonce, a WebSocket key or the random
 * part of an identifier.
 */
expect fun randomBytes(count: Int): ByteArray

/** Milliseconds since the Unix epoch, on the wall clock. */
fun epochMillis(): Long = Clock.System.now().toEpochMilliseconds()

/**
 * Whether this is Windows, where the SDK's clients take its copy of Ktor's WinHttp engine
 * ([engineFactory]). False on the JVM, whatever the machine under it.
 */
expect val onWindows: Boolean

/**
 * Whether this is an Apple platform, whose Darwin engine gives a WebSocket's upgrade response no
 * headers but the protocol it chose (Ktor's `DarwinWebsocketSession.didOpen`). False on the JVM.
 */
expect val onDarwin: Boolean

/**
 * The engine [HeyClient] builds its HTTP client on when the caller hands it none, and the one a
 * caller's own Ktor clients should take so every request goes through the same engine: on Windows
 * the SDK's copy of Ktor's WinHttp engine, which resumes each operation once where Ktor's own can
 * resume one twice inside WinHttp's callback and abort the process (winhttp/VENDORED.md); null
 * everywhere else, where the engine Ktor picks is the SDK's too.
 *
 * Each call to the factory makes an engine the client built on it owns. Build a client with
 * `HttpClient(factory) { … }` when it is not null, and with `HttpClient { … }` when it is.
 * [HeyEngine.factory] is the same factory.
 */
expect fun engineFactory(): HttpClientEngineFactory<*>?
