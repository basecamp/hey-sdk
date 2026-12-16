package com.basecamp.hey

import io.ktor.client.network.sockets.ConnectTimeoutException
import io.ktor.client.plugins.HttpTimeoutConfig
import io.ktor.client.plugins.timeout
import io.ktor.client.request.HttpRequestBuilder
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.isSuccess
import io.ktor.http.content.OutgoingContent
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.InternalAPI
import kotlinx.atomicfu.locks.SynchronizedObject
import kotlinx.atomicfu.locks.synchronized
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import kotlinx.coroutines.supervisorScope
import kotlinx.io.Buffer
import kotlinx.io.IOException
import kotlinx.io.Source
import kotlinx.io.buffered
import kotlinx.io.files.Path
import kotlinx.io.files.SystemFileSystem
import kotlin.concurrent.Volatile
import kotlin.concurrent.atomics.AtomicInt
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

/** How much of the file is read at a time, as the engine asks for more of it. */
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
 * Progress is what the transport takes: bytes of the file the engine read out of the body
 * ([StorageBody]), or a byte of the answer's body it delivered. Bytes read are not yet on the
 * wire — CIO holds what it read in its connection's channel, and every engine has the socket's
 * buffer — so the watchdog stays armed past the last of them, and the wait for the answer counts
 * from it: what was still buffered then has the stall bound to drain and be answered.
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

    /** The file's channel the engine is reading, which a 2xx answer tells whole and the hop's end closes. */
    @Volatile private var feed: StorageBody.Feed? = null

    /** What the caller's progress threw, which ends the hop as the caller's own failure, never resent. */
    @Volatile private var callerFailure: Throwable? = null

    /** Why the body could not be sent — a file that changed or could not be read — which ends the hop as it is. */
    @Volatile private var bodyFailure: Throwable? = null

    /** The exchange under way, which a failure of the body's own ends at once. */
    @Volatile private var work: Job? = null

    /** The caller's progress threw [failure]: the hop ends with it ([guard]). */
    fun callerFailed(failure: Throwable) {
        if (callerFailure == null) callerFailure = failure
        work?.cancel()
    }

    /**
     * The body could not be sent, for [failure]: the hop ends with it ([guard]) rather than wait
     * on an engine that may never say so, as a body it was reading failing need not end its
     * exchange.
     */
    fun bodyFailed(failure: Throwable) {
        if (bodyFailure == null) bodyFailure = failure
        work?.cancel()
    }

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
        // Told after the answer is the hop's state: the caller's progress runs here.
        feed?.answered(response.status)
    }

    /** The engine began a send of the file, from [channel]. */
    fun sending(channel: StorageBody.Feed) {
        feed?.cancel(null)
        feed = channel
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
     * transport taking them, to the watchdog and to [progress] as a running count from zero,
     * and the engine's timeouts for the hop in place of the client's —
     * the connect's own, and no request or socket timeout, since those would cap a transfer
     * that is still moving. A timeout set on the request also keeps CIO from its own default
     * request timeout of 15 seconds, which it applies when the client sets none.
     */
    fun dress(request: HttpRequestBuilder, timeouts: Boolean, progress: ((Long) -> Unit)? = null): HttpRequestBuilder {
        val sent = HttpRequestBuilder().takeFrom(request)
        val file = when (val body = request.body) {
            is ByteArray -> {
                val type = request.headers[HttpHeaders.ContentType]?.let { ContentType.parse(it) } ?: ContentType.Application.OctetStream
                StorageBody(type, body.size.toLong(), StorageSource.Bytes(body))
            }
            is StorageBody -> body
            else -> null
        }
        if (file != null) {
            sent.headers.remove(HttpHeaders.ContentType)
            sent.setBody(file.watchedBy(this, progress))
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
        // Started only once the hop holds it, so a body that fails at once has an exchange to end.
        val work = async(start = CoroutineStart.LAZY) { exchange() }
        this@StorageHop.work = work
        work.start()
        // On a dispatcher of its own, so the clock is the wall's even under a test's virtual time.
        val watchdog = launch(Dispatchers.Default) { watch { work.cancel() } }
        try {
            work.await()
        } catch (error: Throwable) {
            // The caller's progress threw: its failure, however the transport passed it on.
            if (error !is CancellationException || currentCoroutineContext().isActive) {
                callerFailure?.let { throw CallerFailed(it) }
                bodyFailure?.let { throw it }
            }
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
            // A file the engine stopped reading part way is closed here, whatever the engine did.
            feed?.cancel(null)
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

/** Where a storage hop's body is read from: bytes the caller holds, or a file read as it goes. */
internal sealed class StorageSource {
    class Bytes(val bytes: ByteArray) : StorageSource()

    class File(val path: Path) : StorageSource()
}

private const val CHANGED = "the file changed while it was uploaded"

/**
 * The file as the storage hop sends it: a channel the engine reads, filled [STORAGE_CHUNK]
 * bytes at a time as the engine asks for more, so what counts as sent is what the engine has
 * read out of it, never what a buffer between the two accepted. Each send ([readFrom]) reads
 * the file afresh and tells the [hop]'s watchdog, and [progress] as a running count from zero,
 * as the engine takes it. The length is known, so it goes with a `Content-Length` as the bytes
 * always have. Undressed — no [hop] — it is the body a request built for a file carries until
 * the hop dresses it ([StorageHop.dress]). The put follows no redirect, so the body goes once.
 *
 * A read body rather than a written one ([OutgoingContent.WriteChannelContent]): every engine
 * but CIO runs a written body in a writer of its own and reads the channel that writer fills,
 * and that channel takes a mebibyte before its writer waits, so a count of what it accepted ran
 * up to a mebibyte ahead of the transport — the whole of a smaller file at once. A read body
 * goes to Darwin's stream, cURL's read callback, WinHTTP's writes and OkHttp's sink as they ask
 * for it. CIO copies either kind into its connection's own channel, so there the count is what
 * that channel took: still ahead of the socket by what it holds.
 *
 * A file is read [STORAGE_CHUNK] bytes at a time, so a file too large to hold is never held.
 * One no longer [length] bytes long, one that grew or shrank since its length and checksum were
 * taken, fails the send before its last chunk goes, rather than send other bytes than the
 * `Content-Length` and the checksum it went with.
 */
internal class StorageBody(
    override val contentType: ContentType,
    private val length: Long,
    private val source: StorageSource,
    private val hop: StorageHop? = null,
    private val progress: ((Long) -> Unit)? = null,
) : OutgoingContent.ReadChannelContent() {
    override val contentLength: Long get() = length

    /** This body, sent under [hop] and telling [progress]. */
    fun watchedBy(hop: StorageHop, progress: ((Long) -> Unit)?): StorageBody = StorageBody(contentType, length, source, hop, progress)

    override fun readFrom(): ByteReadChannel = Feed().also {
        hop?.sending(it)
        // An empty body may never be read — an engine that sends `Content-Length: 0` has nothing
        // to ask for — so it starts, and its file is checked, as it is handed over.
        if (length == 0L) it.fill(1)
    }

    /**
     * One send of the body: the channel the engine reads. The engine reads [buffer] directly, so
     * what it took shows as the buffer shrinking, and is counted where the engine comes back to
     * this channel: for more ([awaitContent]), or to find the body at its end
     * ([isClosedForRead]). Whatever has been put in the buffer and is no longer there was taken.
     * The engine is this channel's one reader — however many threads it hops between, it reads
     * one call at a time — so the buffer, the file and the count of what was fed are the
     * reader's alone, and the answer path never touches them.
     *
     * An engine that reads the `Content-Length` and stops, as cURL does, never comes back after
     * taking the last of the body, so that last count is told as the answer comes instead
     * ([answered]): a 2xx from storage says it received the whole declared body, so the whole
     * of it is what was sent, even where bytes the engine never drained still sat in a buffer.
     * Any other answer adds nothing to the count.
     *
     * Nothing here suspends: the file is read as the engine asks, as it was written before.
     */
    @OptIn(ExperimentalAtomicApi::class)
    inner class Feed : ByteReadChannel {
        private val buffer = Buffer()
        private var file: Source? = null
        private var started = false

        /** Bytes of the body put in [buffer]; feeding moves this and the buffer alike, so the count of what was taken stands. */
        private var fed = 0L

        /** What the reader last counted as taken, which the watchdog heard. */
        private var taken = 0L

        /** The whole body is in [buffer], or was. */
        @Volatile private var ended = false

        /**
         * Who has the file: [IDLE] between reads, [READING] while the reader reads it, [CLOSED]
         * once this send ended. The hop's end ([StorageHop.guard]) cancels this channel from
         * another thread, and may do so while a read the disk stalled is under way — a timeout,
         * or the caller cancelling. Closing the file under that read would tear the source out
         * from under it, and waiting for it would hold the timeout or the cancellation until the
         * disk answered; so a cancel during a read leaves the file to the reader, which closes it
         * as the read returns, and a cancel between reads closes it at once.
         */
        private val owner = AtomicInt(IDLE)

        /** Why this send ended early: the file, the caller's progress, or the engine or the hop cancelling it. The first one stands. */
        private val failure = AtomicReference<Throwable?>(null)

        /**
         * Keeps the calls to [progress] one at a time and in order, held only while it is told,
         * never across a file read. The reader and the answer path both tell counts, and
         * storage answering 2xx before the engine has taken the whole body — the hop's own
         * watchdog allows for an early answer — would otherwise let the whole length be told
         * from the answer path while the reader is still telling a smaller count, the two
         * arriving out of order or at once.
         */
        private val telling = SynchronizedObject()

        /** The count last told, under [telling]; below zero until the send starts. */
        private var told = -1L

        override val closedCause: Throwable? get() = failure.load()

        override val isClosedForRead: Boolean
            get() {
                val drained = ended && buffer.exhausted()
                // The engine read the last of the body and is looking for more: it took it all.
                if (drained && failure.load() == null) count()
                return failure.load() != null || drained
            }

        @InternalAPI
        override val readBuffer: Source get() = buffer

        override suspend fun awaitContent(min: Int): Boolean = fill(min)

        /** Starts the send if it has not started, and puts at least [min] bytes in the buffer if the body has them. */
        fun fill(min: Int): Boolean {
            if (failure.load() == null && !started) {
                started = true
                hop?.enter(StoragePhase.SENDING)
                tell(0)
            }
            while (failure.load() == null && !ended && buffer.size < min) {
                val wanted = minOf(STORAGE_CHUNK.toLong(), length - fed)
                if (!owner.compareAndSet(IDLE, READING)) break
                val chunk = runCatching { read(wanted) }
                if (!owner.compareAndSet(READING, IDLE)) {
                    // Cancelled during the read: the file is the reader's to close.
                    closeFile()
                    break
                }
                chunk.onSuccess { read ->
                    buffer.transferFrom(read)
                    fed += wanted
                    if (fed == length) ended = true
                }.onFailure { failed ->
                    if (failure.compareAndSet(null, failed)) hop?.bodyFailed(failed)
                }
            }
            if (failure.load() != null || ended) release()
            if (failure.load() == null) count()
            return failure.load() == null && buffer.size >= min
        }

        /**
         * The answer came, with [status]. A 2xx means storage received the whole body, so a
         * send whose last chunk was handed over is told whole, for an engine that, the body all
         * taken, never came back to say so.
         */
        fun answered(status: HttpStatusCode) {
            if (status.isSuccess() && ended && failure.load() == null) tell(length)
        }

        /** Ends this send — the engine gave up on the body, or the hop is over — closing the file unless a read under way has it. */
        override fun cancel(cause: Throwable?) {
            failure.compareAndSet(null, cause ?: IOException("the upload's body was cancelled"))
            release()
        }

        // Counts what the engine has taken since the reader last looked, on the reader's side.
        private fun count() {
            val now = fed - buffer.size
            if (now > taken) {
                taken = now
                hop?.progress()
                tell(now)
            }
            if (failure.load() == null && ended && now == length) hop?.enter(StoragePhase.AWAITING)
        }

        // The next [wanted] bytes of the body, read from the file and checked as they go. An empty
        // file is read too, so one that grew from nothing fails rather than go empty.
        private fun read(wanted: Long): Buffer {
            val chunk = Buffer()
            when (source) {
                is StorageSource.Bytes -> chunk.write(source.bytes, fed.toInt(), (fed + wanted).toInt())
                is StorageSource.File -> {
                    val from = file ?: SystemFileSystem.source(source.path).buffered().also { file = it }
                    while (chunk.size < wanted) {
                        if (from.readAtMostTo(chunk, wanted - chunk.size) == -1L) throw IOException(CHANGED)
                    }
                    // Checked before the last chunk goes, so a file that grew never reaches storage whole.
                    if (fed + wanted == length && !from.exhausted()) throw IOException(CHANGED)
                }
            }
            return chunk
        }

        // This send is over: the file is closed now if no read has it, or by the reader once its read returns.
        private fun release() {
            if (owner.exchange(CLOSED) == IDLE) closeFile()
        }

        private fun closeFile() {
            file?.close()
            file = null
        }

        // Tells [progress] the count, if it is more than was told. Anything it throws is the
        // caller's own, which no resend would change, rather than a failure to get an answer: it
        // ends the hop as the caller's ([StorageHop.callerFailed]), and closes this channel with
        // it rather than be thrown into whatever scope the engine reads the body in, which may
        // report it as uncaught. A CancellationException is the callback's own too — nothing
        // here suspends, so nothing cancelled it here — and is recorded like any other; the hop
        // ([StorageHop.guard]) still lets the caller's own cancellation stand as it is.
        private fun tell(bytes: Long) {
            synchronized(telling) {
                if (bytes <= told || failure.load() != null) return
                told = bytes
                val tell = progress ?: return
                val failed = runCatching { tell(bytes) }.exceptionOrNull() ?: return
                // Recorded before the lock is let go, so a count told next from the other side
                // finds the send failed, and the caller's first failure is the one that stands.
                if (failure.compareAndSet(null, failed)) hop?.callerFailed(failed)
            }
            // Closed now unless a read has it, which closes it as the read returns.
            release()
        }
    }
}

private const val IDLE = 0
private const val READING = 1
private const val CLOSED = 2
