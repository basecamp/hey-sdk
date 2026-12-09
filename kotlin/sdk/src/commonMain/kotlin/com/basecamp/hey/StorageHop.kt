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
 * Each value written from one coroutine and read from the watchdog's is written by one side
 * only: the sending phase and the last progress by the transport's writer or reader, the
 * answer by the exchange.
 */
internal class StorageHop(private val stall: Duration, private val origin: String) {
    private val connecting = minOf(STORAGE_CONNECTING_BUDGET, stall)
    private val started: TimeMark = TimeSource.Monotonic.markNow()

    @Volatile private var last: TimeMark = started

    /** How far the request has got; the answer, once it comes, is [answer]. */
    @Volatile private var sending: StoragePhase = StoragePhase.CONNECTING

    @Volatile private var answer: HttpResponse? = null

    @Volatile private var body: ByteReadChannel? = null

    /** The phase the watchdog fired in, and whether the connecting budget is what lapsed. */
    @Volatile private var fired: StoragePhase? = null

    @Volatile private var connectingLapsed = false

    val phase: StoragePhase get() = if (answer != null) StoragePhase.RECEIVING else sending

    /** Bytes moved. */
    fun progress() {
        last = TimeSource.Monotonic.markNow()
    }

    /** The request reached [next], which counts as progress. Only the request's writer calls this, and only forward. */
    fun enter(next: StoragePhase) {
        if (next.ordinal <= sending.ordinal) return
        last = TimeSource.Monotonic.markNow()
        sending = next
    }

    /** The answer came: from here a stall gives up its body, not the answer. */
    fun answered(response: HttpResponse) {
        last = TimeSource.Monotonic.markNow()
        answer = response
    }

    /** The channel the answer's body is read from, which a stall cancels. */
    fun reading(channel: ByteReadChannel) {
        body = channel
    }

    /** Why the answer's body was given up, when the watchdog gave it up. */
    fun stalled(): StorageStalled? = if (fired == StoragePhase.RECEIVING) StorageStalled(describe()) else null

    private fun describe(): String {
        val phase = fired ?: phase
        return if (connectingLapsed) "timed out while ${phase.described}" else "stalled: no bytes moved for $stall while ${phase.described}"
    }

    /** The failure the caller gets when a bound of the hop's ended it: a network timeout naming the phase, and nothing of the signed URL. */
    fun timeout(): HeyException =
        HeyException.Network("Network timeout", hint = "The upload to $origin ${describe()}", retryable = true)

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
            sending = StoragePhase.AWAITING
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
                if (fired != null) throw timeout()
                // CIO's own connect timeout is the hop's bound too, and named as one.
                if (error is ConnectTimeoutException && phase == StoragePhase.CONNECTING) {
                    connectingLapsed = true
                    throw timeout()
                }
            }
            throw error
        } finally {
            watchdog.cancel()
        }
    }

    private suspend fun watch(cancelExchange: () -> Unit) {
        while (true) {
            val beforeFile = answer == null && sending == StoragePhase.CONNECTING
            val remaining = if (beforeFile) connecting - started.elapsedNow() else stall - last.elapsedNow()
            if (remaining <= Duration.ZERO) {
                connectingLapsed = beforeFile
                val response = answer
                fired = if (response != null) StoragePhase.RECEIVING else sending
                if (response == null) {
                    cancelExchange()
                } else {
                    body?.cancel(StorageStalled(describe()))
                    response.coroutineContext.job.cancel(CancellationException(describe()))
                }
                return
            }
            delay(remaining)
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
            val end = minOf(offset + STORAGE_CHUNK, bytes.size)
            channel.writeFully(bytes, offset, end)
            // A flush waits while the channel holds as much as it takes: returning, it took the chunk.
            channel.flush()
            hop.progress()
            offset = end
        }
        hop.enter(StoragePhase.AWAITING)
    }
}
