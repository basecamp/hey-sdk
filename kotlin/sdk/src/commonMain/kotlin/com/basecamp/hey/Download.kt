package com.basecamp.hey

import io.ktor.http.Headers
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.client.statement.HttpResponse
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.readAvailable
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.job
import kotlin.coroutines.cancellation.CancellationException
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.io.IOException
import kotlinx.io.RawSink
import kotlinx.io.Sink
import kotlinx.io.buffered
import kotlinx.io.files.Path
import kotlinx.io.files.SystemFileSystem
import kotlinx.io.files.SystemPathSeparator
import kotlin.concurrent.Volatile
import kotlin.random.Random
import kotlin.time.Duration
import kotlin.time.TimeMark
import kotlin.time.TimeSource

/** How a download's part file's name starts ([DownloadSink.part]). */
private const val PART_PREFIX = ".hey-download-"

/** How much of a download's body is taken off the transport and written at a time. */
private const val PIECE = 64 * 1024

/**
 * Where a download's body goes ([HeyClient.download]): a file of its own beside [to], written
 * as the body arrives, a piece at a time, so a body of any size is never held, and put in
 * [to]'s place only once the whole body is in. A resend after a failure part way asks only for
 * the bytes the file still lacks ([range]) and adds them to what the sends before it wrote, so
 * a connection dropped near the end of a large file, or an app suspended while it downloads,
 * costs the rest of the file and not the whole of it again; [progress] goes on from the bytes
 * already written. Where the answer is the whole file after all, or the send before declared no
 * length to ask the rest of, the file is written from its start and [progress] hears zero again.
 * With a [limit], the client's timeout, the send ends only once it has heard nothing for that
 * long ([listened]), never because a large body on a slow connection runs long.
 */
internal class DownloadSink(
    private val to: Path,
    private val progress: (Long) -> Unit,
    val limit: Duration?,
    private val timeSource: TimeSource,
    // Where the body is written: the client's I/O dispatcher, HeyClientBuilder.ioDispatcher.
    private val io: CoroutineDispatcher = Dispatchers.IO,
    // Opens the file the body goes to, adding to what it holds or from its start; a test hands
    // one that fails as a file system can.
    private val open: (Path, Boolean) -> RawSink = { path, append -> SystemFileSystem.sink(path, append) },
) {
    /**
     * The file the body is written to until it is whole: `.hey-download-<16 hex digits>.part` in
     * [to]'s folder, so the move into place stays on one file system, named apart from any other
     * download's, and short whatever [to]'s own name, which may already be as long as its file
     * system allows. A caller that sweeps its folders tells a part left by a process killed part
     * way by that name.
     */
    val part: Path = Path(folderOf(to), "$PART_PREFIX${Random.nextLong().toULong().toString(16).padStart(16, '0')}.part")

    // When the transport last gave anything: a response's head, or a piece of its body.
    @Volatile private var heardAt: TimeMark = timeSource.markNow()

    /** How many bytes of the body [part] holds: what the sends so far wrote of it. */
    @Volatile var received: Long = 0L
        private set

    // The whole body's length, as the send that wrote [part] from its start declared it; null
    // where it declared none, which leaves a resend nothing to ask the rest of.
    @Volatile private var length: Long? = null

    // The strong ETag of the answer that wrote [part] from its start, which a resend names in
    // `If-Range` so a server whose file changed answers the whole new one; null for none, and
    // then a resend asks for the whole file ([range]).
    @Volatile private var validator: String? = null

    // The byte the send going out asked to start from ([range]): 0 for the whole body.
    @Volatile private var askedFrom: Long = 0L

    // Whether a send's body went to [part] whole, so [finish] has a file to put in place.
    @Volatile private var wrote = false

    // Whether the client is waiting on something of its own, not the transport, as a redirect
    // hop waits to be signed; no quiet is counted meanwhile.
    @Volatile private var waiting = false

    /**
     * The `Range` the send going out asks with: from the first byte [part] lacks, where a send
     * before it wrote part of a body whose length and strong ETag it declared; null for the whole
     * body. The ETag goes with it as `If-Range` ([ifRange]), so a file that changed between the
     * sends comes back whole rather than as its new end spliced onto the old start; with no strong
     * ETag there is nothing to tie the rest to the start, and the file is asked for whole again.
     * A redirect's hop carries both to the storage service, which answers the range.
     */
    fun range(): String? {
        val whole = length
        askedFrom = if (validator != null && whole != null && received in 1 until whole) received else 0L
        return if (askedFrom > 0) "bytes=$askedFrom-" else null
    }

    /** The `If-Range` beside the [range] the send going out asks with, where the file named one. */
    fun ifRange(): String? = validator?.takeIf { askedFrom > 0 }

    // An answer that is not the file — an error, or a redirect followed no further — whose body
    // the client is reading, and the channel it reads from: a quiet then gives up that body, not
    // the answer ([listened]).
    @Volatile private var answer: Pair<HttpResponse, ByteReadChannel>? = null

    // Why the answer's body was given up, once the watch gave it up.
    @Volatile private var silence: WentSilent? = null

    /** A send starts: nothing of it is written yet, so [finish] takes none of an earlier one's. */
    fun sending() {
        wrote = false
        answer = null
        silence = null
        heard()
    }

    /** The client reads [channel], the body of [response], an answer that is not the file. */
    fun readingAnswer(response: HttpResponse, channel: ByteReadChannel) {
        answer = response to channel
    }

    /** Why the answer's body was given up, when the watch gave it up. */
    fun silenced(): WentSilent? = silence

    /**
     * The transport gave nothing for [limit]. While an answer that is not the file is being read,
     * its status stands and only its body is lost: the body and the call are cancelled, so the read
     * fails as a lost body does, and the watch ends. Otherwise the send fails as [WentSilent].
     */
    internal fun wentSilent(limit: Duration): Boolean {
        val (response, channel) = answer ?: return false
        val quiet = WentSilent(limit)
        silence = quiet
        channel.cancel(quiet)
        response.coroutineContext.job.cancel(kotlinx.coroutines.CancellationException(quiet.message))
        return true
    }

    /** The transport has given something: a response's head, or a piece of the body. */
    fun heard() {
        heardAt = timeSource.markNow()
    }

    /** How long since the transport last gave anything, nothing while the client waits on itself. */
    fun quietFor(): Duration = if (waiting) Duration.ZERO else heardAt.elapsedNow()

    /**
     * Runs [block], a wait of the client's own such as signing a redirect hop, which may wait on
     * another request's refresh: no silence of the transport's, so the quiet starts again after.
     */
    inline fun <T> waitingOnClient(block: () -> T): T {
        waitOn(true)
        try {
            return block()
        } finally {
            waitOn(false)
        }
    }

    // The quiet starts again before the watch can see the wait end, so it never reads the
    // wait's start as the transport's last word.
    @PublishedApi internal fun waitOn(now: Boolean) {
        heard()
        waiting = now
    }

    /**
     * Writes [channel], a success's body answered with [status] and [headers], to [part], a piece
     * at a time on the client's I/O dispatcher, telling [progress] the bytes written as each piece goes in: a
     * 206 with the rest [range] asked for after what [part] holds, anything else from its start.
     * A 206 for any other range fails as [BodyCutShort] and leaves nothing in [part], so the
     * resend asks for the whole body. A file that cannot be written is the caller's to settle,
     * not the network's: it fails as [HeyException.Usage], which no resend would change. A body
     * that ends early fails, as the transport says where it says, and as [BodyCutShort] where
     * the channel ends quietly short of its cause or of the length the response declared; the
     * retry loop answers either as it answers any other failure to get an answer, and its resend
     * asks for the rest, so a file cut short never takes [to]'s place.
     */
    suspend fun receive(channel: ByteReadChannel, status: Int, headers: Headers) = withContext(io) {
        wrote = false
        heard()
        val resumed = status == HttpStatusCode.PartialContent.value
        // An encoded rest counts its range in encoded bytes, which the engine may decode: none
        // of it is the file's own bytes from where they stopped.
        if (resumed && (!isRest(headers[HttpHeaders.ContentRange]) || !isIdentity(headers))) {
            val asked = askedFrom
            startOver()
            throw BodyCutShort("the answer carried ${headers[HttpHeaders.ContentRange]} for the bytes from $asked")
        }
        val from = if (resumed) askedFrom else 0L
        // A 206 declares the rest's length; the file's is the one the send before declared.
        val expected = if (resumed) length else declaredLength(headers).also { length = it }
        if (!resumed) validator = headers[HttpHeaders.ETag]?.trim()?.takeIf { it.startsWith('"') }
        received = from
        told(from)
        val piece = ByteArray(PIECE)
        val out = writing { open(part, from > 0).buffered() }
        var whole = false
        try {
            while (true) {
                val read = channel.readAvailable(piece, 0, piece.size)
                if (read < 0) break
                heard()
                if (read == 0) continue
                writing { out.write(piece, 0, read) }
                received += read
                told(received)
            }
            // Some engines end a channel whose connection dropped as if the body were whole and
            // keep why only as its cause.
            channel.closedCause?.let { cause ->
                if (cause is CancellationException) currentCoroutineContext().ensureActive()
                throw BodyCutShort("the body ended after $received bytes: ${cause.message}")
            }
            if (expected != null && received != expected) {
                throw BodyCutShort("the body ended after $received of the $expected bytes it declared")
            }
            writing { out.flush() }
            whole = true
        } finally {
            // A file system may report a write it put off only as the file closes, so a close
            // that fails after the body went whole fails the download; after a failure, the
            // failure stands as it was, and the resend asks from what the file holds, which a
            // write the close lost leaves short of the count.
            if (whole) {
                writing { out.close() }
            } else {
                closing(out)
                received = minOf(received, onDisk())
            }
        }
        wrote = true
    }

    // Whether [answered], a 206's Content-Range, is the rest [range] asked for: from the byte
    // asked to the last of the length the send before declared, `bytes <first>-<last>/<length>`.
    private fun isRest(answered: String?): Boolean {
        val whole = length
        if (whole == null || askedFrom <= 0 || answered == null) return false
        val (unit, span) = answered.trim().split(' ', limit = 2).takeIf { it.size == 2 } ?: return false
        val (bytes, total) = span.split('/', limit = 2).takeIf { it.size == 2 } ?: return false
        val (first, last) = bytes.split('-', limit = 2).takeIf { it.size == 2 } ?: return false
        return unit.equals("bytes", ignoreCase = true) &&
            first.trim().toLongOrNull() == askedFrom &&
            last.trim().toLongOrNull() == whole - 1 &&
            total.trim().toLongOrNull() == whole
    }

    // Nothing of [part] is kept: the next send asks for the whole body.
    private fun startOver() {
        deletePart()
        received = 0L
        length = null
        validator = null
    }

    // How many bytes [part] holds; none where it cannot be read.
    private fun onDisk(): Long =
        try {
            SystemFileSystem.metadataOrNull(part)?.size ?: 0L
        } catch (_: IOException) {
            0L
        }

    /**
     * Puts the whole body in [to]'s place, replacing whatever was there, and says how many bytes it
     * is. An answer the client read no body of -- a redirect taken for the answer, a status the
     * operation takes for "nothing there" -- left nothing to put there, and is no download.
     */
    /**
     * Fails unless a send's body went to [part] whole: the answer had a file to give. Touches no
     * file, so the client checks it inside the operation, where its hooks hear the failure.
     */
    fun whole() {
        if (!wrote) {
            throw HeyException.Api("the answer carried no file to download", httpStatus = null, retryable = false)
        }
    }

    /**
     * Puts [part], whole, in [to]'s place, on the client's I/O dispatcher, and answers its length.
     *
     * The rule for a cancel: until the move begins it is honored as anywhere else, and [to] is
     * left as it was — checked on entry and again on the I/O thread at the move, so a move
     * still queued on the dispatcher is never made. The move itself runs `NonCancellable` on the
     * I/O dispatcher, and its outcome is the download's: a move that went through is a success
     * whatever cancel arrived meanwhile, since [to] has been replaced and a cancellation would
     * claim it was not; a move that failed is that failure. The cleanup after a failure
     * ([discard]) runs the same way. A timing between a cancel and the move is decided by this
     * rule, not by a further check.
     */
    suspend fun finish(): Long {
        whole()
        val caller = currentCoroutineContext()[Job]
        caller?.ensureActive()
        var moved = false
        try {
            withContext(io + NonCancellable) {
                // Heard again on the I/O thread, at the move with nothing between: a cancel
                // while the move waited in the dispatcher's queue leaves [to] as it was.
                caller?.ensureActive()
                writing { SystemFileSystem.atomicMove(part, to) }
                moved = true
            }
        } catch (cancelled: CancellationException) {
            // The move ran whole, but withContext hands its result back to a cancelled caller
            // as a cancellation, since it changed dispatcher: the file is in place regardless.
            if (!moved) throw cancelled
        }
        return received
    }

    // Tells [progress] the count, and hands on anything it throws as the caller's own, which no
    // resend would change, rather than as a failure to get an answer.
    private fun told(count: Long) {
        try {
            progress(count)
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (failed: Throwable) {
            throw CallerFailed(failed)
        }
    }

    /**
     * Deletes what a send that did not finish left of the body, on the client's I/O dispatcher,
     * and whether or not the caller was cancelled, since a cancel is one way a send does not finish.
     */
    suspend fun discard() = withContext(io + NonCancellable) { deletePart() }

    // Deletes [part], on whatever thread calls it: [receive] already runs on the I/O dispatcher.
    private fun deletePart() {
        try {
            SystemFileSystem.delete(part, mustExist = false)
        } catch (_: IOException) {
            // A file that cannot be deleted is one that cannot be read either; the failure the
            // caller gets is the download's, not this.
        }
    }

    private inline fun <T> writing(block: () -> T): T =
        try {
            block()
        } catch (failed: IOException) {
            throw HeyException.Usage("the download to $to cannot be written: ${failed.message}")
        }

    private fun closing(out: Sink) {
        try {
            out.close()
        } catch (_: IOException) {
        }
    }
}

/**
 * [to]'s folder, read from its text rather than through [Path.parent], which on Apple is
 * dirname(3): its one buffer another thread's call overwrites, and a download starts while the
 * caller may be working out other paths on other threads.
 */
private fun folderOf(to: Path): String {
    val text = to.toString()
    val at = text.lastIndexOfAny(charArrayOf('/', SystemPathSeparator))
    return when {
        at < 0 -> "."
        at == 0 -> text.substring(0, 1)
        else -> text.substring(0, at)
    }
}

/** What a download's [DownloadSink.progress] threw, which the client hands back to the caller as it was, never resent. */
internal class CallerFailed(val failure: Throwable) : RuntimeException(failure)

/** A download's body that ended before it was whole, for the retry loop to send again. */
internal class BodyCutShort(message: String) : Exception(message)

/** A download that went quiet: the transport gave nothing of it for [limit]. */
internal class WentSilent(limit: Duration) : Exception("nothing was received for $limit")

/**
 * Runs [block], a send that writes to [sink], and ends it with [WentSilent] once the transport
 * has given nothing for the sink's limit, however long it has run while it kept moving. With no
 * sink, or one with no limit, it runs [block] as it is.
 */
internal suspend fun <T> listened(sink: DownloadSink?, block: suspend () -> T): T {
    sink?.sending()
    val limit = sink?.limit ?: return block()
    return coroutineScope {
        val watching = launch {
            while (true) {
                val left = limit - sink.quietFor()
                if (!left.isPositive()) {
                    // An answer's head has come: its status is the result, and only its body is given up.
                    if (sink.wentSilent(limit)) return@launch
                    throw WentSilent(limit)
                }
                delay(left)
            }
        }
        try {
            block()
        } finally {
            watching.cancel()
        }
    }
}

/**
 * The length a download's body declares, which the bytes written must come to: none where the
 * response is encoded, since an engine that decodes it for the caller (Darwin's, OkHttp's) may
 * keep the encoded length beside the decoded body.
 */
internal fun declaredLength(headers: Headers): Long? {
    if (!isIdentity(headers)) return null
    return headers[HttpHeaders.ContentLength]?.trim()?.toLongOrNull()?.takeIf { it >= 0 }
}

/** Whether a body's bytes are the resource's own, no `Content-Encoding` but `identity` on them. */
internal fun isIdentity(headers: Headers): Boolean {
    val encoding = headers[HttpHeaders.ContentEncoding]
    return encoding == null || encoding.equals("identity", ignoreCase = true)
}
