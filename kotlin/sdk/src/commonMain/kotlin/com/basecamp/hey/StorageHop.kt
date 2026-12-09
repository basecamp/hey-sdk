package com.basecamp.hey

import io.ktor.client.network.sockets.ConnectTimeoutException
import io.ktor.client.plugins.HttpTimeoutConfig
import io.ktor.client.plugins.timeout
import io.ktor.client.request.HttpRequestBuilder
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.content.OutgoingContent
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.ByteWriteChannel
import io.ktor.utils.io.writeFully
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import kotlinx.coroutines.supervisorScope
import kotlinx.io.IOException
import kotlin.concurrent.Volatile
import kotlin.concurrent.atomics.AtomicReference
import kotlin.concurrent.atomics.ExperimentalAtomicApi
import kotlin.time.Duration
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeMark
import kotlin.time.TimeSource

// The storage hop's bounds. The attachment upload's PUT to its signed storage URL is bounded
// wherever no bytes move and never as a whole, so a large file on a slow link still goes.

/** The TCP connect, as the engine bounds it per request (CIO: its connect timeout). */
internal val STORAGE_CONNECT_TIMEOUT: Duration = 30.seconds

/** The TLS handshake. CIO has no knob for it, so it is one budget with the connect: [STORAGE_CONNECTING_BUDGET]. */
internal val STORAGE_TLS_HANDSHAKE_TIMEOUT: Duration = 10.seconds

/**
 * Everything before the first byte of the file is taken — the connect, a proxy's CONNECT, the
 * TLS handshake — as one budget, since CIO bounds only the connect itself: the connect's 30
 * seconds and the handshake's 10.
 */
internal val STORAGE_CONNECTING_BUDGET: Duration = STORAGE_CONNECT_TIMEOUT + STORAGE_TLS_HANDSHAKE_TIMEOUT

/**
 * How long the hop may go with no bytes moving before it fails as a network timeout: no
 * chunk of the file taken by the transport, no answer once the file is sent, or no byte of
 * the answer's body delivered.
 */
internal val STORAGE_STALL_TIMEOUT: Duration = 2.minutes

/** How much of the file is handed to the transport at a time: each chunk it takes is progress. */
private const val STORAGE_CHUNK = 64 * 1024

/** How far a hop has got, for the error's name of where it stopped. */
internal enum class StoragePhase(val described: String) {
    CONNECTING("connecting to the storage service"),
    SENDING("sending the file"),
    AWAITING("waiting for the storage service to answer"),
    RECEIVING("reading the storage service's answer"),
}

/** Why the hop's answer was given up: its body stalled. A transport failure like any other, which the status it came with outranks. */
internal class StorageStalled(message: String) : IOException(message)

/**
 * One storage hop's watchdog: it fails the hop when no bytes move for [stall], and bounds
 * the connecting as a whole by [STORAGE_CONNECTING_BUDGET] (or [stall], when a test has made
 * that shorter). It runs from before the connection is made until the exchange, its cleanup
 * included, is over, and bounds no phase that moves bytes as a whole.
 *
 * Progress is what the transport takes: a chunk of the file the engine's channel accepted,
 * or a byte of the answer's body it delivered. A chunk accepted is not yet on the wire — CIO
 * holds what it accepted in its channels and the socket's buffer, and flushes after the body
 * is written — so the watchdog stays armed past the last chunk, and the wait for the answer
 * counts from it: what was still buffered then has the stall bound to drain and be answered.
 *
 * Before the answer, a stall cancels the exchange and the hop fails with [timeout]. Once the
 * answer has come its status is the result, so a stall cancels the answer's body and the
 * call's job instead: the body read fails as a lost body does, which the status outranks, and
 * the cleanup that waits on the call's job — the file still being written after an early
 * answer — ends.
 *
 * The phase, the last progress and the watchdog's verdict are one [State], swapped whole by
 * compare-and-set: the transport's writer and reader, the exchange and the watchdog each
 * change it only from the state they read. The watchdog judges a bound lapsed on one state
 * and commits its verdict only if that state still stands, so a move landing between its
 * reading and its acting — the first chunk taken, a byte delivered, the answer come — sends it
 * back to look again rather than end a hop that moved. Once a verdict stands, nothing moves the
 * state again.
 */
@OptIn(ExperimentalAtomicApi::class)
internal class StorageHop(private val stall: Duration, private val origin: String, private val clock: TimeSource = TimeSource.Monotonic) {
    private val connecting = minOf(STORAGE_CONNECTING_BUDGET, stall)
    private val started: TimeMark = clock.markNow()

    /**
     * How far the hop has got and when bytes last moved; [fired] once a bound of the hop's
     * ended it, and [connectingLapsed] when the connecting budget is what lapsed.
     */
    private class State(val phase: StoragePhase, val last: TimeMark, val fired: Boolean = false, val connectingLapsed: Boolean = false)

    private val state = AtomicReference(State(StoragePhase.CONNECTING, started))

    /** The answer, set before the state reaches [StoragePhase.RECEIVING], so a state there has it. */
    @Volatile private var answer: HttpResponse? = null

    @Volatile private var body: ByteReadChannel? = null

    val phase: StoragePhase get() = state.load().phase

    /** Moves the state by [change] (no move when it gives null), unless a verdict already stands. */
    private inline fun advance(change: (State) -> State?) {
        while (true) {
            val seen = state.load()
            val next = if (seen.fired) null else change(seen)
            if (next == null || state.compareAndSet(seen, next)) return
        }
    }

    /** Commits the verdict on [seen], if it is still the state: whether this call ended the hop. */
    private fun fire(seen: State, connectingLapsed: Boolean): Boolean =
        !seen.fired && state.compareAndSet(seen, State(seen.phase, seen.last, fired = true, connectingLapsed = connectingLapsed))

    /** Bytes moved. */
    fun progress() {
        // The clock is read after the state it replaces, so a slower writer cannot commit a
        // mark older than the one it overwrites.
        advance { State(it.phase, clock.markNow()) }
    }

    /** The hop reached [next], which counts as progress. Only forward: a later phase already reached stands. */
    fun enter(next: StoragePhase) {
        advance { if (next.ordinal <= it.phase.ordinal) null else State(next, clock.markNow()) }
    }

    /** The answer came: from here a stall gives up its body, not the answer. */
    fun answered(response: HttpResponse) {
        answer = response
        enter(StoragePhase.RECEIVING)
    }

    /** The channel the answer's body is read from, which a stall cancels. */
    fun reading(channel: ByteReadChannel) {
        body = channel
    }

    /** Why the answer's body was given up, when the watchdog gave it up. */
    fun stalled(): StorageStalled? = state.load().let { if (it.fired && it.phase == StoragePhase.RECEIVING) StorageStalled(describe(it)) else null }

    private fun describe(state: State): String =
        if (state.connectingLapsed) "timed out while ${state.phase.described}" else "stalled: no bytes moved for $stall while ${state.phase.described}"

    /** The failure the caller gets when a bound of the hop's ended it: a network timeout naming the phase, and nothing of the signed URL. */
    fun timeout(): HeyException =
        HeyException.Network("Network timeout", hint = "The upload to $origin ${describe(state.load())}", retryable = true)

    /**
     * Sends [request] dressed for the hop: the file as a body whose chunks report the
     * transport taking them, and the engine's timeouts for the hop in place of the client's —
     * the connect's own, and no request or socket timeout, since those would cap a transfer
     * that is still moving. A timeout set on the request also keeps CIO from its own default
     * request timeout of 15 seconds, which it applies when the client sets none.
     */
    fun dress(request: HttpRequestBuilder, timeouts: Boolean): HttpRequestBuilder {
        val sent = HttpRequestBuilder().takeFrom(request)
        val bytes = request.body as? ByteArray
        if (bytes != null) {
            val type = request.headers[HttpHeaders.ContentType]?.let { ContentType.parse(it) } ?: ContentType.Application.OctetStream
            sent.headers.remove(HttpHeaders.ContentType)
            sent.setBody(StorageBody(bytes, type, this))
        } else {
            // A hop with no file — a 303 turned the PUT into a GET — has no first chunk to end
            // its connecting, so the whole of it, connect and answer, is held to the stall bound.
            advance { if (it.phase == StoragePhase.CONNECTING) State(StoragePhase.AWAITING, it.last) else null }
        }
        if (timeouts) {
            sent.timeout {
                requestTimeoutMillis = HttpTimeoutConfig.INFINITE_TIMEOUT_MS
                connectTimeoutMillis = STORAGE_CONNECT_TIMEOUT.inWholeMilliseconds
                socketTimeoutMillis = HttpTimeoutConfig.INFINITE_TIMEOUT_MS
            }
        }
        return sent
    }

    /**
     * Runs the [exchange] under the watchdog. A failure a bound of the hop's caused is
     * [timeout], checked before the cancellation it arrives as: the caller cancelled nothing.
     * The caller's own cancellation stands as it is.
     */
    suspend fun <T> guard(exchange: suspend () -> T): T = supervisorScope {
        val work = async { exchange() }
        // On a dispatcher of its own, so the clock is the wall's even under a test's virtual time.
        val watchdog = launch(Dispatchers.Default) { watch { work.cancel() } }
        try {
            work.await()
        } catch (error: Throwable) {
            if (currentCoroutineContext().isActive) {
                // CIO's own connect timeout is the hop's bound too, and named as one.
                if (error is ConnectTimeoutException) {
                    state.load().let { if (it.phase == StoragePhase.CONNECTING) fire(it, connectingLapsed = true) }
                }
                if (state.load().fired) throw timeout()
            }
            throw error
        } finally {
            watchdog.cancel()
        }
    }

    private suspend fun watch(cancelExchange: () -> Unit) {
        while (true) {
            val seen = state.load()
            if (seen.fired) return
            val beforeFile = seen.phase == StoragePhase.CONNECTING
            val remaining = if (beforeFile) connecting - started.elapsedNow() else stall - seen.last.elapsedNow()
            if (remaining > Duration.ZERO) {
                delay(remaining)
            } else if (fire(seen, connectingLapsed = beforeFile)) {
                // The verdict is on the state it judged, which says what the stall ends.
                if (seen.phase == StoragePhase.RECEIVING) {
                    val stalled = state.load()
                    body?.cancel(StorageStalled(describe(stalled)))
                    checkNotNull(answer).coroutineContext.job.cancel(CancellationException(describe(stalled)))
                } else {
                    cancelExchange()
                }
                return
            }
        }
    }
}

/**
 * The file as the storage hop sends it: in chunks, each one the engine's channel accepts
 * counted as progress. The length is known, so it goes with a `Content-Length` as the bytes
 * always have.
 */
private class StorageBody(
    private val bytes: ByteArray,
    override val contentType: ContentType,
    private val hop: StorageHop,
) : OutgoingContent.WriteChannelContent() {
    override val contentLength: Long get() = bytes.size.toLong()

    override suspend fun writeTo(channel: ByteWriteChannel) {
        hop.enter(StoragePhase.SENDING)
        var offset = 0
        while (offset < bytes.size) {
            // Sized from what is left, so offset + STORAGE_CHUNK cannot overflow near Int.MAX_VALUE.
            val end = offset + minOf(STORAGE_CHUNK, bytes.size - offset)
            channel.writeFully(bytes, offset, end)
            // A flush waits while the channel holds as much as it takes: returning, it took the chunk.
            channel.flush()
            hop.progress()
            offset = end
        }
        hop.enter(StoragePhase.AWAITING)
    }
}
