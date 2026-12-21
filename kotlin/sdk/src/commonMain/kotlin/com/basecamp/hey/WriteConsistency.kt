@file:OptIn(ExperimentalAtomicApi::class)

package com.basecamp.hey

import io.ktor.client.network.sockets.ConnectTimeoutException
import io.ktor.http.Headers
import kotlin.coroutines.AbstractCoroutineContextElement
import kotlin.coroutines.CoroutineContext
import kotlin.concurrent.atomics.AtomicReference
import kotlin.concurrent.atomics.ExperimentalAtomicApi
import kotlin.time.TimeSource
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

/**
 * How a read treats the client's read-your-writes tokens (docs/write-consistency.md, "Freshness
 * mode"): a per-call [RequestOptions.freshness]. It reads on a GET only, and is ignored on any
 * other method.
 */
enum class FreshnessMode {
    /** The default: the client's live tokens ride on the read, and `Freshness` changes nothing about the call. */
    Automatic,

    /**
     * The tokens ride on the read, and a read whose response maps to success (a 2xx, or a 304 the
     * cache answered) fails with [NotConfirmedException] unless HEY answered `Freshness: fresh`;
     * every page of a walk must be. Never resent. Against a server that sends no tokens it always
     * fails, so opt in only where a write must be confirmed: read with it, and on the error keep
     * the write's pending state.
     */
    Require,

    /** No tokens ride on the read, though what it answers is still captured: for a background poller. */
    Omit,
}

/**
 * A read made under [FreshnessMode.Require] that HEY did not confirm fresh. Never retryable,
 * and outside the sealed [HeyException], so an exhaustive `when` over that still compiles; its
 * [code] is `not_confirmed` and its [exitCode] 7, `api_error`'s. While a token is live a later
 * `Require` read can still confirm the write; once none is, nothing can.
 */
class NotConfirmedException(
    /** `stale`, or `unknown` when the response carried no `Freshness` HEY's contract names. */
    val freshness: String,
    /** The status of the response that was not confirmed. */
    val httpStatus: Int,
) : Exception("the read was not confirmed fresh (freshness: $freshness, HTTP $httpStatus)") {
    /** The error code every HEY SDK reports for this failure. */
    val code: String get() = CODE

    /** Always false: the same read can only be answered the same way until a replica catches up. */
    val retryable: Boolean get() = false

    /** Exit code for CLI applications: 7, `api_error`'s. */
    val exitCode: Int get() = HeyException.exitCodeFor(HeyException.CODE_API)

    companion object {
        const val CODE = "not_confirmed"
    }
}

/**
 * A keyed create HEY refused without running it, because it cannot tell whether an earlier
 * attempt under the same key happened: a 409 `idempotency_outcome_unknown` or
 * `idempotency_unreplayable`, or a 410 `idempotency_key_expired`. The create may or may not
 * have happened. Never retryable, and outside the sealed [HeyException]; its [code] is
 * `outcome_unknown` and its [exitCode] 7. Check whether it happened, or send it again under
 * [idempotencyKey] (as [RequestOptions.idempotencyKey]) while the server still remembers it.
 */
class OutcomeUnknownException(
    /** The `Idempotency-Key` the refused request sent, as it went on the wire. */
    val idempotencyKey: String,
    /** The refusal's status: 409 or 410. */
    val httpStatus: Int,
    message: String = DEFAULT_MESSAGE,
    /** Request ID from the server for debugging. */
    val requestId: String? = null,
) : Exception(message) {
    /** The error code every HEY SDK reports for this failure. */
    val code: String get() = CODE

    /** Always false: a blind resend is what the refusal warns against. */
    val retryable: Boolean get() = false

    /** Exit code for CLI applications: 7, `api_error`'s. */
    val exitCode: Int get() = HeyException.exitCodeFor(HeyException.CODE_API)

    companion object {
        const val CODE = "outcome_unknown"
        internal const val DEFAULT_MESSAGE = "the create may or may not have happened"
    }
}

/**
 * A client's read-your-writes jar (docs/write-consistency.md): the `Fresh-After` tokens its
 * writes earned, which ride on its next reads so a replica that has not applied those writes
 * does not answer them. One per client, shared by every client derived from it
 * ([HeyClient.forAccount]); in memory only, since a token lives 15 seconds; safe from any thread
 * or coroutine.
 *
 * The client fills and reads it itself. This handle is for traffic the SDK does not send: a
 * WebView, an app's own networking, a CLI that carries a token across processes.
 */
class FreshAfterJar internal constructor(timeSource: TimeSource = TimeSource.Monotonic) {
    private val origin = timeSource.markNow()

    /** Milliseconds on the client's monotonic clock. */
    private fun now(): Long = origin.elapsedNow().inWholeMilliseconds

    private class Entry(val token: String, val receivedAt: Long)

    /** The held entries, in the order they were received. */
    private val state = AtomicReference(emptyList<Entry>())

    /** The live tokens, oldest first. */
    fun tokens(): List<String> {
        val at = now()
        return state.load().filter { live(it, at) }.map { it.token }
    }

    /**
     * Adds [token], received elsewhere, as if it arrived now.
     *
     * @throws HeyException.Usage when [token] is not 1 to 512 characters of letters, digits,
     *   `.`, `_` and `-`.
     */
    fun absorb(token: String) {
        if (!isToken(token)) {
            throw HeyException.Usage("a Fresh-After token is 1 to $MAX_TOKEN_LENGTH characters of letters, digits, '.', '_' and '-'")
        }
        capture(token)
    }

    /** Drops every entry. */
    fun clear() {
        update { emptyList() }
    }

    override fun toString(): String = "FreshAfterJar(${tokens().size} live)"

    /**
     * The tokens a read carries in its `Fresh-After`: the live ones, oldest first, less the
     * oldest while the joined value would pass [MAX_HEADER_BYTES]. Empty when none is live.
     */
    internal fun sendable(): List<String> {
        val live = tokens().toMutableList()
        // Tokens are ASCII, so characters are bytes.
        while (live.isNotEmpty() && live.sumOf { it.length } + SEPARATOR.length * (live.size - 1) > MAX_HEADER_BYTES) {
            live.removeAt(0)
        }
        return live
    }

    /**
     * Captures [token] from a response on the API origin: any equal token goes, then the token
     * joins as the newest, and the oldest go while more than [MAX_TOKENS] remain. A newer token
     * never replaces an older one: a token names only the writes its minting primary had made,
     * so after a failover it need not cover a write an older token names.
     */
    internal fun capture(token: String) {
        val at = now()
        update { entries ->
            (entries.filter { live(it, at) && it.token != token } + Entry(token, at)).takeLast(MAX_TOKENS)
        }
    }

    private inline fun update(transform: (List<Entry>) -> List<Entry>) {
        while (true) {
            val current = state.load()
            if (state.compareAndSet(current, transform(current))) return
        }
    }

    private fun live(entry: Entry, at: Long): Boolean = at - entry.receivedAt < TTL_MILLIS

    internal companion object {
        const val TTL_MILLIS = 15_000L
        const val MAX_TOKENS = 4
        const val MAX_TOKEN_LENGTH = 512
        const val MAX_HEADER_BYTES = 2048
        const val SEPARATOR = ", "

        const val FRESH_AFTER = "Fresh-After"
        const val FRESHNESS = "Freshness"

        fun isToken(value: String): Boolean =
            value.length in 1..MAX_TOKEN_LENGTH &&
                value.all { it in 'a'..'z' || it in 'A'..'Z' || it in '0'..'9' || it == '.' || it == '_' || it == '-' }

        /** A response's `Fresh-After`, when it is exactly one value in the token grammar. */
        fun tokenOf(headers: Headers): String? = headers.getAll(FRESH_AFTER)?.singleOrNull()?.takeIf(::isToken)

        /** A response's `Freshness`, compared case-sensitively: `fresh`, `stale`, or null for unknown. */
        fun freshnessOf(headers: Headers): String? =
            headers.getAll(FRESHNESS)?.singleOrNull()?.takeIf { it == "fresh" || it == "stale" }
    }
}

/**
 * What the client knows about its API origin's handling of `Idempotency-Key`: unknown until a
 * response says, then honoured or not honoured. One per client, shared by every client derived
 * from it, never persisted.
 */
internal class IdempotencySupport {
    enum class State { Unknown, Honoured, NotHonoured }

    private val state = AtomicReference(State.Unknown)

    val current: State get() = state.load()

    /**
     * Reads one API-origin response: `Idempotency-Key-Honored: ?1`, at any status, makes the
     * origin honoured; a 2xx without it makes it not honoured. Nothing else changes it.
     */
    fun observe(status: Int, headers: Headers) {
        when {
            IdempotencyKeys.advertises(headers) -> state.store(State.Honoured)
            status in 200..299 -> state.store(State.NotHonoured)
        }
    }
}

/** The `Idempotency-Key` side of docs/write-consistency.md: the field's form, the minted key, the support header and the refusals. */
internal object IdempotencyKeys {
    const val HEADER = "Idempotency-Key"
    const val HONORED = "Idempotency-Key-Honored"

    /** The longest caller's key the SDK sends: a 255-character string, quoted. */
    const val MAX_KEY_LENGTH = 257

    const val IN_PROGRESS = "idempotency_in_progress"
    const val OUTCOME_UNKNOWN = "idempotency_outcome_unknown"
    const val UNREPLAYABLE = "idempotency_unreplayable"
    const val KEY_EXPIRED = "idempotency_key_expired"
    const val UNSUPPORTED = "idempotency_unsupported"

    /** Whether a caller's key can be sent as given: 1 to [MAX_KEY_LENGTH] characters, each 0x20–0x7E. */
    fun isSendable(value: String): Boolean = value.length in 1..MAX_KEY_LENGTH && value.all { it.code in 0x20..0x7e }

    /**
     * A lowercase version 7 UUID (RFC 9562) as a structured-field string, between double
     * quotes: the first 48 bits are [nowMillis], Unix milliseconds, then the version, 12 random
     * bits, the variant and 62 more random bits, all from [random] (10 bytes).
     */
    fun mint(nowMillis: Long, random: ByteArray = randomBytes(10)): String {
        require(random.size == 10) { "a UUIDv7 takes 10 random bytes" }
        val b = ByteArray(16)
        var ms = nowMillis
        for (i in 5 downTo 0) {
            b[i] = (ms and 0xff).toByte()
            ms = ms ushr 8
        }
        random.copyInto(b, 6)
        b[6] = ((b[6].toInt() and 0x0f) or 0x70).toByte()
        b[8] = ((b[8].toInt() and 0x3f) or 0x80).toByte()
        val hex = b.joinToString("") { (it.toInt() and 0xff).toString(16).padStart(2, '0') }
        return "\"${hex.substring(0, 8)}-${hex.substring(8, 12)}-${hex.substring(12, 16)}-${hex.substring(16, 20)}-${hex.substring(20, 32)}\""
    }

    /** Whether [headers] carry `Idempotency-Key-Honored: ?1`, the structured-field true, exactly once. */
    fun advertises(headers: Headers): Boolean = headers.getAll(HONORED)?.singleOrNull()?.trim() == "?1"

    /** An error body's top-level `code` string, or null when there is none. */
    fun errorCode(body: ByteArray): String? {
        if (body.isEmpty()) return null
        val fields = runCatching { heyJson.parseToJsonElement(body.decodeToString()) }.getOrNull() as? JsonObject ?: return null
        return (fields["code"] as? JsonPrimitive)?.takeIf { it.isString }?.content
    }

    /** The refusal's own sentence, its body's `error`, when it gave one. */
    fun errorMessage(body: ByteArray): String? {
        if (body.isEmpty()) return null
        val fields = runCatching { heyJson.parseToJsonElement(body.decodeToString()) }.getOrNull() as? JsonObject ?: return null
        return (fields["error"] as? JsonPrimitive)?.takeIf { it.isString }?.content?.takeIf { it.isNotBlank() }
    }

    /** Whether a keyed POST's [status] and body [code] are a refusal whose outcome is unknown. */
    fun isOutcomeUnknown(status: Int, code: String?): Boolean =
        (status == 409 && (code == OUTCOME_UNKNOWN || code == UNREPLAYABLE)) || (status == 410 && code == KEY_EXPIRED)
}

/**
 * One call of a keyed create: the key it sends, whether the SDK minted it, whether the
 * operation is open-world, and what the call may do only once. Made once per call, before the
 * first attempt and outside the retry and refresh loops, so every attempt carries one key.
 */
internal class KeyedCall(
    /** The key the call sends: the caller's as given, or the one the SDK minted. */
    val key: String,
    /** Whether the SDK minted [key], which a 400 `idempotency_unsupported` lets it drop. */
    val minted: Boolean,
    /** Whether the operation can reach people outside the mailbox: never resent, never probed for. */
    val openWorld: Boolean,
) {
    /** Whether the call has sent its probe: at most one per call. */
    var probed: Boolean = false

    /** Whether the call has sent its one request without the key, after a 400 `idempotency_unsupported`: never retried. */
    var resent: Boolean = false

    /** The key the call's next request carries, until a resend drops it. */
    val sentKey: String? get() = if (resent) null else key
}

/**
 * What one call of a create has sent, kept once per call (docs/write-consistency.md, "The key
 * on other errors"): whether a request for it has gone out, and the key the last one carried.
 * It is written as each request is handed to the transport ([handedOff]), and its key is
 * cleared when HEY refuses the key and the create is resent without it ([keyRefused]); nothing
 * else writes it, and nothing infers it from an attempt's number. The point where the
 * create's call ends decides every failure from it ([decide]).
 *
 * A record belongs to one call of [operation], never to the [Operation] itself, which a
 * caller may send from several coroutines at once. A composite whose first step is the create
 * ([HeyClient.asOperation]) makes the record and puts it in the coroutine context, so the
 * create's send inside it writes that record and the composite reads it after; any other send
 * makes its own.
 */
internal class CreateRecord(internal val operation: Operation?) {
    /** A composite's record in the coroutine context, for its create's send to write ([HeyClient.carryingKey]). */
    class InContext(val record: CreateRecord) : AbstractCoroutineContextElement(InContext) {
        companion object Key : CoroutineContext.Key<InContext>
    }

    /** Whether a request for the create has been handed to the transport. */
    var wentOut: Boolean = false
        private set

    /** The key the last request carried, or null once HEY refused it. */
    var key: String? = null
        private set

    /** A request for the create, carrying [key] or none, is handed to the transport. */
    fun handedOff(key: String?) {
        wentOut = true
        this.key = key
    }

    /** HEY refused the key, and the create goes again without it. */
    fun keyRefused() {
        key = null
    }

    /**
     * [error] as the create's call ends with it. Nothing went out: as it is. Once something
     * has: carrying the key the last request carried (when it names none of its own), or none
     * once HEY refused it, and a network error is not retryable, since the create may have
     * happened. The caller's own cancellation, and a failure that is not the SDK's, pass as
     * they are. A changed error is a copy ([HeyException.keyedCopy]): the one thrown may be an
     * instance a transport or a credential provider hands every call.
     */
    fun decide(error: Throwable): Throwable {
        if (error !is HeyException || !wentOut) return error
        val rekeyed = error.idempotencyKey == null && key != null
        val unretryable = error is HeyException.Network && error.retryable
        return if (rekeyed || unretryable) error.keyedCopy(key) else error
    }
}

/**
 * Whether [error], a transport failure, happened before the request could be sent: no
 * connection was made (a lookup that failed, a connection refused or not made in time).
 * Anything else may have reached HEY. A connect failure this cannot tell apart costs at most
 * one probe, never a resend the origin did not allow.
 */
internal fun isConnectFailure(error: Throwable): Boolean =
    generateSequence(error) { it.cause.takeIf { cause -> cause !== it } }.take(16).any {
        it is ConnectTimeoutException || isPlatformConnectFailure(it)
    }

/** The platform's own exceptions for a connection never made: `java.net`'s on the JVM. */
internal expect fun isPlatformConnectFailure(error: Throwable): Boolean
