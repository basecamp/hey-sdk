package com.basecamp.hey

import com.basecamp.hey.generated.attachments
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.engine.mock.toByteArray
import io.ktor.http.ContentType
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.ktor.http.content.OutgoingContent
import io.ktor.http.headersOf
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.InternalAPI
import io.ktor.utils.io.availableForRead
import io.ktor.utils.io.readAvailable
import io.ktor.utils.io.readBuffer
import io.ktor.utils.io.writer
import kotlin.random.Random
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.atomicfu.locks.SynchronizedObject
import kotlinx.atomicfu.locks.synchronized
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlinx.io.Buffer
import kotlinx.io.IOException
import kotlinx.io.buffered
import kotlinx.io.readByteArray
import kotlinx.io.files.Path
import kotlinx.io.files.SystemFileSystem
import kotlinx.io.files.SystemTemporaryDirectory

/**
 * An upload's storage put, read by a storage service as slow as a slow connection: it reports its
 * bytes as they go, and ends only once it goes quiet ([StorageHop]), never because it is long.
 * The waits are real, since the engine's are: the client's timeout is cut to a second and the put
 * paced to outlive it several times over, and the stall bound cut to a second where a test needs
 * the put to go quiet.
 */
class UploadProgressTest {
    private val folder = Path(SystemTemporaryDirectory, "hey-upload-progress-${Random.nextLong()}")

    @AfterTest
    fun deleteTheFolder() {
        if (SystemFileSystem.exists(folder)) SystemFileSystem.list(folder).forEach(SystemFileSystem::delete)
        SystemFileSystem.delete(folder, mustExist = false)
    }

    private fun file(bytes: ByteArray): Path {
        SystemFileSystem.createDirectories(folder)
        val path = Path(folder, "video.mov")
        SystemFileSystem.sink(path).buffered().use { it.write(bytes) }
        return path
    }

    /** How the storage service reads the put: [PACED] as [SlowStorage] says, [EXACT]ly its length and no further, or [NONE] of it. */
    private enum class Reads { PACED, EXACT, NONE }

    /**
     * A HEY that reserves the blob at once ([reserved] runs as it does) and a storage service
     * that reads the put [piece] bytes every [pace], or, with [stall], reads one piece and then
     * nothing more. With [Reads.EXACT] it reads the `Content-Length` and answers without looking
     * for the body's end, as cURL does; with [Reads.NONE] it answers having read nothing.
     */
    private class SlowStorage(
        private val piece: Int,
        private val pace: Duration,
        private val stall: Boolean = false,
        private val redirect: Boolean = false,
        private val reads: Reads = Reads.PACED,
        private val answer: HttpStatusCode = HttpStatusCode.OK,
        private val reserved: () -> Unit = {},
    ) {
        private val lock = SynchronizedObject()
        private var stored = 0L
        private var puts = 0

        val received: Long get() = synchronized(lock) { stored }

        val engine = MockEngine { request ->
            if (request.method == HttpMethod.Post) {
                request.body.toByteArray()
                reserved()
                return@MockEngine respond(
                    """{"signed_id":"signed-1","attachable_sgid":"sgid-1","direct_upload":{"url":"https://storage.example.com/blobs/1?signature=s","headers":{"Content-Type":"video/quicktime"}}}""",
                    HttpStatusCode.OK,
                    headersOf("Content-Type", "application/json"),
                )
            }
            if (redirect && synchronized(lock) { puts++ } == 0) {
                // A storage service sending the put to its region first, as S3 does with a 307.
                return@MockEngine respond("", HttpStatusCode.TemporaryRedirect, headersOf("Location", "https://storage-2.example.com/blobs/1?signature=s"))
            }
            coroutineScope {
                // As the engines take a body: one read as it is, one written out as it is read.
                val wire = when (val body = request.body) {
                    is OutgoingContent.ReadChannelContent -> body.readFrom()
                    is OutgoingContent.WriteChannelContent -> writer { body.writeTo(channel) }.channel
                    else -> ByteReadChannel(request.body.toByteArray())
                }
                if (reads == Reads.NONE) return@coroutineScope
                if (reads == Reads.EXACT) {
                    val length = checkNotNull(request.body.contentLength)
                    var got = 0L
                    while (got < length) {
                        @OptIn(InternalAPI::class)
                        if (wire.readBuffer.exhausted()) wire.awaitContent()
                        @OptIn(InternalAPI::class)
                        val read = wire.readBuffer.readByteArray(minOf(piece.toLong(), wire.availableForRead.toLong(), length - got).toInt()).size
                        got += read
                        synchronized(lock) { stored += read }
                        delay(pace)
                    }
                    return@coroutineScope
                }
                var reads = 0
                while (!wire.isClosedForRead) {
                    if (stall && reads == 1) awaitCancellation()
                    val read = wire.readBuffer(piece).use { it.readByteArray().size }
                    synchronized(lock) { stored += read }
                    reads += 1
                    delay(pace)
                }
            }
            respond("", answer)
        }

        fun client(timeout: Duration, stall: Duration = STORAGE_STALL_TIMEOUT): HeyClient = HeyClient {
            accessToken("test-token")
            engine = this@SlowStorage.engine
            this.timeout = timeout
            storageStallTimeout = stall
            enableRetry = false
        }
    }

    @Test
    fun aFilesProgressRisesAsItGoesToTheWholeFile() = runTest {
        val bytes = Random.nextBytes(6 shl 20)
        val storage = SlowStorage(piece = 512 shl 10, pace = 20.milliseconds)
        val heard = mutableListOf<Long>()

        withContext(Dispatchers.Default) {
            storage.client(timeout = 5.seconds).attachments.upload("video.mov", "video/quicktime", file(bytes)) { heard += it }
        }

        assertEquals(0L, heard.first(), "it starts from nothing sent")
        assertEquals(bytes.size.toLong(), heard.last(), "and ends at the whole file")
        assertEquals(heard.sorted(), heard, "never going back")
        assertTrue(heard.count { it in 1 until bytes.size } >= 10, "and is heard on its way, not only at the end: $heard")
        assertEquals(bytes.size.toLong(), storage.received)
    }

    // A file under the mebibyte an engine's own channel holds, read by a storage service a little
    // at a time: progress is what storage has read, never what a buffer on the way accepted,
    // which was the whole file at once.
    @Test
    fun progressNeverRunsAheadOfWhatTheTransportRead() = runTest {
        val bytes = Random.nextBytes(512 shl 10)
        val storage = SlowStorage(piece = 16 shl 10, pace = 5.milliseconds)
        val heard = mutableListOf<Long>()
        val ahead = mutableListOf<Pair<Long, Long>>()

        withContext(Dispatchers.Default) {
            storage.client(timeout = 5.seconds).attachments.upload("video.mov", "video/quicktime", file(bytes)) {
                heard += it
                val read = storage.received
                if (it > read) ahead += it to read
            }
        }

        assertEquals(emptyList(), ahead, "progress heard (first) ahead of what storage had read (second)")
        assertEquals(0L, heard.first(), "it starts from nothing sent")
        assertEquals(bytes.size.toLong(), heard.last(), "and ends at the whole file")
        assertEquals(heard.sorted(), heard, "never going back")
        assertTrue(heard.count { it in 1 until bytes.size } >= 4, "heard on its way: $heard")
        assertEquals(bytes.size.toLong(), storage.received)
    }

    // cURL reads the `Content-Length` and stops, never asking the body for its end: the last of
    // the count is heard as the answer comes.
    @Test
    fun anEngineThatReadsTheLengthAndStopsStillHearsTheWholeFile() = runTest {
        val bytes = Random.nextBytes(200_000)
        val storage = SlowStorage(piece = 16 shl 10, pace = 1.milliseconds, reads = Reads.EXACT)
        val heard = mutableListOf<Long>()

        withContext(Dispatchers.Default) {
            storage.client(timeout = 5.seconds).attachments.upload("video.mov", "video/quicktime", file(bytes)) { heard += it }
        }

        assertEquals(bytes.size.toLong(), storage.received)
        assertEquals(0L, heard.first())
        assertEquals(bytes.size.toLong(), heard.last(), "the whole file is heard: $heard")
        assertEquals(heard.sorted(), heard)
    }

    // Only a 2xx says storage received the whole body: refused, the count stays at what the
    // engine was seen to take, short of the whole file.
    @Test
    fun anEngineThatReadsTheLengthAndIsRefusedNeverHearsTheWholeFile() = runTest {
        val bytes = Random.nextBytes(200_000)
        val storage = SlowStorage(piece = 16 shl 10, pace = 1.milliseconds, reads = Reads.EXACT, answer = HttpStatusCode.Forbidden)
        val heard = mutableListOf<Long>()

        withContext(Dispatchers.Default) {
            assertFailsWith<HeyException> {
                storage.client(timeout = 5.seconds).attachments.upload("video.mov", "video/quicktime", file(bytes)) { heard += it }
            }
        }

        assertEquals(bytes.size.toLong(), storage.received)
        assertEquals(0L, heard.first())
        assertTrue(heard.last() < bytes.size, "the whole file is not heard: $heard")
        assertEquals(heard.sorted(), heard)
    }

    @Test
    fun aProgressThatThrowsAtTheWholeFileFailsAsItThrewThoughTheEngineStoppedReading() = runTest {
        val bytes = Random.nextBytes(200_000)
        val storage = SlowStorage(piece = 16 shl 10, pace = 1.milliseconds, reads = Reads.EXACT)

        val failure = withContext(Dispatchers.Default) {
            assertFailsWith<IllegalStateException> {
                storage.client(timeout = 5.seconds).attachments.upload("video.mov", "video/quicktime", file(bytes)) {
                    check(it < bytes.size) { "the caller's own bug" }
                }
            }
        }

        assertEquals("the caller's own bug", failure.message)
    }

    // An empty body may never be read at all: it still starts from nothing, and a file that grew
    // from nothing since it was reserved still fails rather than go empty.
    @Test
    fun anEmptyFileNoEngineReadsIsStillHeardAndStillChecked() = runTest {
        val path = file(ByteArray(0))
        val heard = mutableListOf<Long>()

        withContext(Dispatchers.Default) {
            SlowStorage(piece = 1, pace = 1.milliseconds, reads = Reads.NONE).client(timeout = 5.seconds)
                .attachments.upload("video.mov", "video/quicktime", path) { heard += it }
        }
        assertEquals(listOf(0L), heard)

        val grows = SlowStorage(piece = 1, pace = 1.milliseconds, reads = Reads.NONE, reserved = {
            SystemFileSystem.sink(path, append = true).buffered().use { it.write(ByteArray(10)) }
        })
        // Storage answers 200 having read nothing, so only the check as the body is handed over fails it.
        val failure = withContext(Dispatchers.Default) {
            assertFailsWith<HeyException.Usage> { grows.client(timeout = 5.seconds).attachments.upload("video.mov", "video/quicktime", path) }
        }
        assertTrue(failure.message.orEmpty().endsWith("changed while it was uploaded"), "failed as the file changed: $failure")
    }

    @Test
    fun heldBytesReportTheirProgressAsTheyGoToo() = runTest {
        val bytes = Random.nextBytes(3 shl 20)
        val storage = SlowStorage(piece = 256 shl 10, pace = 10.milliseconds)
        val heard = mutableListOf<Long>()

        withContext(Dispatchers.Default) {
            storage.client(timeout = 5.seconds).attachments.upload("video.mov", "video/quicktime", bytes) { heard += it }
        }

        assertEquals(bytes.size.toLong(), heard.last())
        assertTrue(heard.count { it in 1 until bytes.size } >= 10, "heard on its way: $heard")
    }

    @Test
    fun aSlowPutThatKeepsMovingOutlivesTheTimeout() = runTest {
        val bytes = Random.nextBytes(16 shl 20)
        // 256 KiB every 50 ms: the 16 MiB take over 3 s, three times the timeout, while the
        // longest the put waits to hand on more, for the megabyte the storage holds, is 200 ms.
        val storage = SlowStorage(piece = 256 shl 10, pace = 50.milliseconds)

        val upload = withContext(Dispatchers.Default) {
            storage.client(timeout = 1.seconds).attachments.upload("video.mov", "video/quicktime", file(bytes))
        }

        assertEquals("signed-1", upload.signedId)
        assertEquals(bytes.size.toLong(), storage.received, "every byte reached the storage service")
    }

    // A storage service sending the put to its region first, as S3 can with a 307, is not
    // followed: the 307 is the answer, and the file is not sent again to where it points.
    @Test
    fun aRedirectedPutIsAnErrorAndTheFileIsNotSentAgain() = runTest {
        val bytes = Random.nextBytes(1 shl 20)
        val storage = SlowStorage(piece = 256 shl 10, pace = 1.milliseconds, redirect = true)

        val error = withContext(Dispatchers.Default) {
            assertFailsWith<HeyException.Api> {
                storage.client(timeout = 1.seconds).attachments.upload("video.mov", "video/quicktime", file(bytes))
            }
        }

        assertEquals(307, error.httpStatus)
        assertEquals(0L, storage.received, "no second put took the file")
    }

    // The body as an engine reads it, all of it, failing as the channel closed if it did.
    private suspend fun StorageBody.sent(): ByteArray {
        val wire = readFrom()
        val read = Buffer()
        val piece = ByteArray(8192)
        while (true) {
            val count = wire.readAvailable(piece)
            if (count == -1) break
            read.write(piece, 0, count)
        }
        wire.closedCause?.let { throw it }
        return read.readByteArray()
    }

    @Test
    fun aFileGoesWholeAndHeldBytesGoWholeAndAsked() = runTest {
        val bytes = Random.nextBytes(200_000)
        val heard = mutableListOf<Long>()
        val type = ContentType.Application.OctetStream

        assertContentEquals(bytes, StorageBody(type, bytes.size.toLong(), StorageSource.Bytes(bytes), progress = { heard += it }).sent())
        assertContentEquals(bytes, StorageBody(type, bytes.size.toLong(), StorageSource.File(file(bytes))).sent())
        assertEquals(bytes.size.toLong(), heard.last())
    }

    // An empty file is read too before its body ends, so one that grew since its length and
    // checksum were taken fails the send rather than go empty.
    @Test
    fun anEmptyFileThatGrewFailsRatherThanGoEmpty() = runTest {
        val path = file(ByteArray(0))
        val body = StorageBody(ContentType.Application.OctetStream, 0, StorageSource.File(path))
        SystemFileSystem.sink(path).buffered().use { it.write(ByteArray(10)) }

        val failed = assertFailsWith<IOException> { body.sent() }
        assertEquals("the file changed while it was uploaded", failed.message)
    }

    // A file that grew past its length fails before its last chunk goes, so storage never
    // takes the whole of a body that is not the one reserved.
    @Test
    fun aFileThatGrewNeverGoesWhole() = runTest {
        val bytes = Random.nextBytes(200_000)
        val path = file(bytes)
        val body = StorageBody(ContentType.Application.OctetStream, bytes.size.toLong(), StorageSource.File(path))
        SystemFileSystem.sink(path, append = true).buffered().use { it.write(ByteArray(10)) }
        val wire = body.readFrom()
        var read = 0
        val piece = ByteArray(8192)
        while (true) {
            val count = wire.readAvailable(piece)
            if (count == -1) break
            read += count
        }

        assertTrue(wire.closedCause is IOException, "the send failed: ${wire.closedCause}")
        assertTrue(read < bytes.size, "the last chunk stayed behind: $read of ${bytes.size}")
    }

    @Test
    fun anEmptyFileGoesEmpty() = runTest {
        val body = StorageBody(ContentType.Application.OctetStream, 0, StorageSource.File(file(ByteArray(0))))

        assertEquals(0, body.sent().size)
    }

    @Test
    fun aProgressThatThrowsFailsAsItThrew() = runTest {
        val bytes = Random.nextBytes(1 shl 20)
        val storage = SlowStorage(piece = 128 shl 10, pace = 1.milliseconds)

        val failure = withContext(Dispatchers.Default) {
            assertFailsWith<IllegalStateException> {
                storage.client(timeout = 5.seconds).attachments.upload("video.mov", "video/quicktime", file(bytes)) {
                    check(it < 256 shl 10) { "the caller's own bug" }
                }
            }
        }

        assertEquals("the caller's own bug", failure.message)
    }

    @Test
    fun aPutThatGoesQuietFailsAsTheNetworksOnceTheTimeoutPasses() = runTest {
        val bytes = Random.nextBytes(8 shl 20)
        val storage = SlowStorage(piece = 512 shl 10, pace = 10.milliseconds, stall = true)

        val failure = withContext(Dispatchers.Default) {
            assertFailsWith<HeyException.Network> {
                storage.client(timeout = 1.seconds, stall = 1.seconds).attachments.upload("video.mov", "video/quicktime", file(bytes))
            }
        }

        assertTrue(failure.hint.orEmpty().contains("no bytes moved"), "it says it went quiet: ${failure.hint}")
    }
}
