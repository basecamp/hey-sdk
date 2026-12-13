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

    /** The file's channel the engine is reading, which the answer settles and the hop's end closes. */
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
        // Counted after the answer is the hop's state, so a settle that waits on a file read
        // under way leaves the watchdog judging the answer's body, never the exchange.
        feed?.settle()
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
 * the hop dresses it ([StorageHop.dress]), and a redirect that keeps the body carries it on.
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
     * what it took shows as the buffer shrinking: each time it comes back for more
     * ([awaitContent]), when it finds the body at its end ([isClosedForRead]), and once the
     * answer comes ([settle]) for an engine that, the body all read, never looks again.
     * Whatever has been put in the buffer and is no longer there was taken.
     *
     * Nothing here suspends: the file is read as the engine asks, as it was written before. The
     * lock keeps the count and the calls to [progress] in order between the engine's reads and
     * the answer's [settle], which may run on another thread; the file itself is read outside
     * it, so neither the answer nor the hop's end ([cancel]) waits on the disk.
     */
    inner class Feed : ByteReadChannel {
        private val lock = SynchronizedObject()
        private val buffer = Buffer()
        private var file: Source? = null
        private var started = false

        /** Bytes of the body put in [buffer]; feeding moves this and the buffer alike, so the count of what was taken stands. */
        private var fed = 0L

        /** The whole body is in [buffer], or was. */
        @Volatile private var ended = false

        /** Bytes the engine has taken, as last told. */
        private var told = 0L

        /** A file read is under way, outside the lock; the file is the reader's until it returns. */
        private var reading = false

        /** Why this send ended early: the file, the caller's progress, or the engine or the hop cancelling it. */
        @Volatile private var failure: Throwable? = null

        override val closedCause: Throwable? get() = failure

        override val isClosedForRead: Boolean
            get() {
                val drained = ended && buffer.exhausted()
                // The engine read the last of the body and is looking for more: it took it all.
                if (drained) settle()
                return failure != null || drained
            }

        @InternalAPI
        override val readBuffer: Source get() = buffer

        override suspend fun awaitContent(min: Int): Boolean = fill(min)

        /** Starts the send if it has not started, and puts at least [min] bytes in the buffer if the body has them. */
        fun fill(min: Int): Boolean {
            synchronized(lock) {
                if (failure == null && !started) {
                    started = true
                    hop?.enter(StoragePhase.SENDING)
                    tell(0)
                }
            }
            while (true) {
                val wanted = synchronized(lock) {
                    if (failure != null || ended || buffer.size >= min) null else minOf(STORAGE_CHUNK.toLong(), length - fed).also { reading = true }
                } ?: break
                // Read outside the lock, so a read the disk stalls holds up neither the answer's
                // count nor the hop's end. Only this reader moves [fed] and opens the file.
                val chunk = runCatching { read(wanted) }
                synchronized(lock) {
                    reading = false
                    chunk.onSuccess { read ->
                        if (failure == null) {
                            buffer.transferFrom(read)
                            fed += wanted
                            if (fed == length) ended = true
                        }
                    }.onFailure { failed ->
                        if (failure == null) {
                            failure = failed
                            hop?.bodyFailed(failed)
                        }
                    }
                    if (failure != null || ended) close()
                }
            }
            return synchronized(lock) {
                if (failure == null) taken()
                failure == null && buffer.size >= min
            }
        }

        /** Counts what the engine has taken, as the answer comes: the last of the body, if the engine read it all and never asked again. */
        fun settle() {
            synchronized(lock) { if (started && failure == null) taken() }
        }

        /** Ends this send — the engine gave up on the body, or the hop is over — closing the file. */
        override fun cancel(cause: Throwable?) {
            synchronized(lock) {
                if (failure == null) failure = cause ?: IOException("the upload's body was cancelled")
                // A read under way has the file: the reader closes it once the read returns.
                if (!reading) close()
            }
        }

        private fun taken() {
            val taken = fed - buffer.size
            if (taken > told) {
                hop?.progress()
                tell(taken)
            }
            if (failure == null && ended && taken == length) hop?.enter(StoragePhase.AWAITING)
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

        private fun close() {
            file?.close()
            file = null
        }

        // Tells [progress] the count. Anything it throws is the caller's own, which no resend would
        // change, rather than a failure to get an answer: it ends the hop as the caller's
        // ([StorageHop.callerFailed]), and closes this channel with it rather than be thrown into
        // whatever scope the engine reads the body in, which may report it as uncaught. A
        // CancellationException is the callback's own too — nothing here suspends, so nothing
        // cancelled it here — and is recorded like any other; the hop ([StorageHop.guard]) still
        // lets the caller's own cancellation stand as it is.
        private fun tell(bytes: Long) {
            told = bytes
            val tell = progress ?: return
            try {
                tell(bytes)
            } catch (failed: Throwable) {
                failure = failed
                close()
                hop?.callerFailed(failed)
            }
        }
    }
}
