package com.basecamp.hey

import com.basecamp.hey.generated.attachments
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import io.ktor.utils.io.ByteChannel
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.close
import io.ktor.utils.io.writeFully
import kotlin.random.Random
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeSource
import kotlinx.atomicfu.locks.SynchronizedObject
import kotlinx.atomicfu.locks.synchronized
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlinx.io.IOException
import kotlinx.io.RawSink
import kotlinx.io.buffered
import kotlinx.io.files.Path
import kotlinx.io.files.SystemFileSystem
import kotlinx.io.files.SystemTemporaryDirectory
import kotlinx.io.readByteArray

/**
 * A download, served by a HEY that sends the file as slowly as a slow connection does: it goes to
 * its file as it arrives, reports its bytes as they go, and the client's timeout ends it only once
 * it goes quiet, never because it is long. The waits are real, since the engine's are: the
 * client's timeout is cut to a second and the body paced to outlive it several times over.
 */
class DownloadTest {
    private val folder = Path(SystemTemporaryDirectory, "hey-download-${Random.nextLong()}")
    private val serving = CoroutineScope(Dispatchers.Default + Job())

    @AfterTest
    fun cleanUp() {
        serving.cancel()
        if (SystemFileSystem.exists(folder)) SystemFileSystem.list(folder).forEach(SystemFileSystem::delete)
        SystemFileSystem.delete(folder, mustExist = false)
    }

    private fun target(name: String = "video.mov"): Path {
        SystemFileSystem.createDirectories(folder)
        return Path(folder, name)
    }

    private fun read(path: Path): ByteArray = SystemFileSystem.source(path).buffered().use { it.readByteArray() }

    private fun names(): List<String> = SystemFileSystem.list(folder).map { it.name }.sorted()

    /**
     * A HEY that answers the file's path with [bytes], [piece] of them every [pace]: with [stall],
     * one piece and then nothing more; with [redirect], first a 302 to a storage service of its
     * own host, which answers. [failFirst] cuts the first answer short part way, as a dropped
     * connection does; [endFirstEarly] ends it there as if it were whole, short of the length it
     * declared, as an engine that keeps a dropped connection's cause to itself does. With
     * [ranges], a `Range: bytes=<n>-` is answered with a 206 of the rest, as the storage service
     * and a disk service answer one, or with [wrongRange] a 206 of another span the
     * first time; without, the whole file again. [declared] says whether the answer names its
     * length.
     */
    private inner class SlowHey(
        private val bytes: ByteArray,
        private val piece: Int,
        private val pace: Duration,
        private val stall: Boolean = false,
        private val redirect: Boolean = false,
        private val failFirst: Boolean = false,
        private val endFirstEarly: Boolean = false,
        private val redirectAfterFirst: Boolean = false,
        private val status: HttpStatusCode = HttpStatusCode.OK,
        private val ranges: Boolean = false,
        private val wrongRange: Boolean = false,
        private val declared: Boolean = true,
        // What the first answer's cut waits for, so the client has written part of the file by then.
        private val cutOnce: CompletableDeferred<Unit>? = null,
        private val etag: String? = null,
    ) {
        private val lock = SynchronizedObject()
        private var asked = 0
        private var sentBytes = 0L
        private var wrongSent = false
        val authorizations = mutableListOf<String?>()
        val hosts = mutableListOf<String>()

        /** The `Range` each request that reached the file asked with, null for none. */
        val rangesAsked = mutableListOf<String?>()

        /** The `If-Range` each request that reached the file asked with, null for none. */
        val ifRanges = mutableListOf<String?>()

        val requests: Int get() = synchronized(lock) { asked }

        /** How many bytes of the file's bodies were sent, over every answer. */
        val served: Long get() = synchronized(lock) { sentBytes }

        val engine = MockEngine { request ->
            val attempt = synchronized(lock) {
                authorizations += request.headers[HttpHeaders.Authorization]
                hosts += request.url.host
                asked++
            }
            if ((redirect || (redirectAfterFirst && attempt > 0)) && request.url.host != "storage.example.com") {
                return@MockEngine respond("", HttpStatusCode.Found, headersOf(HttpHeaders.Location, "https://storage.example.com/blobs/1?signature=s"))
            }
            if (status != HttpStatusCode.OK) return@MockEngine respond("""{"error":"gone"}""", status, headersOf(HttpHeaders.ContentType, "application/json"))
            val range = request.headers[HttpHeaders.Range]
            // Which of the file's answers this is, the redirects aside, for the cuts to come first.
            val answer = synchronized(lock) {
                ifRanges += request.headers[HttpHeaders.IfRange]
                rangesAsked.size.also { rangesAsked += range }
            }
            val askedFrom = range?.removePrefix("bytes=")?.removeSuffix("-")?.toIntOrNull()
            val wrong = ranges && askedFrom != null && wrongRange && synchronized(lock) { !wrongSent.also { wrongSent = true } }
            val from = when {
                !ranges || askedFrom == null -> 0
                wrong -> askedFrom - 1
                else -> askedFrom
            }
            val body = ByteChannel()
            serving.launch {
                try {
                    var at = from
                    while (at < bytes.size) {
                        if (stall && at > 0) awaitCancellation()
                        if (failFirst && answer == 0 && at >= bytes.size / 2) {
                            cutOnce?.await()
                            body.cancel(IOException("connection reset"))
                            return@launch
                        }
                        if (endFirstEarly && answer == 0 && at >= bytes.size / 2) {
                            cutOnce?.await()
                            body.close()
                            return@launch
                        }
                        val count = minOf(piece, bytes.size - at)
                        body.writeFully(bytes, at, at + count)
                        body.flush()
                        synchronized(lock) { sentBytes += count }
                        at += count
                        delay(pace)
                    }
                    body.close()
                } catch (failed: Throwable) {
                    body.cancel(failed)
                }
            }
            val length = if (declared) listOf(HttpHeaders.ContentLength to listOf((bytes.size - from).toString())) else emptyList()
            val tagged = length + listOfNotNull(etag?.let { HttpHeaders.ETag to listOf(it) })
            if (from > 0) {
                val span = HttpHeaders.ContentRange to listOf("bytes $from-${bytes.size - 1}/${bytes.size}")
                respond(body, HttpStatusCode.PartialContent, headersOf(*(tagged + span).toTypedArray()))
            } else {
                respond(body, HttpStatusCode.OK, headersOf(*tagged.toTypedArray()))
            }
        }

        fun client(timeout: Duration, retry: Boolean = false, configure: HeyClientBuilder.() -> Unit = {}): HeyClient = HeyClient {
            accessToken("test-token")
            engine = this@SlowHey.engine
            this.timeout = timeout
            enableRetry = retry
            baseRetryDelay = 1.milliseconds
            maxRetryJitter = Duration.ZERO
            configure()
        }
    }

    @Test
    fun aDownloadsProgressRisesAsItGoesToTheWholeFile() = runTest {
        val bytes = Random.nextBytes(6 shl 20)
        val hey = SlowHey(bytes, piece = 256 shl 10, pace = 10.milliseconds)
        val heard = mutableListOf<Long>()
        val to = target()

        val written = withContext(Dispatchers.Default) {
            hey.client(timeout = 5.seconds).attachments.download("/attachments/1/video.mov", to) { heard += it }
        }

        assertEquals(bytes.size.toLong(), written)
        assertContentEquals(bytes, read(to))
        assertEquals(0L, heard.first(), "it starts from nothing received")
        assertEquals(bytes.size.toLong(), heard.last(), "and ends at the whole file")
        assertEquals(heard.sorted(), heard, "never going back")
        assertTrue(heard.count { it in 1 until bytes.size } >= 10, "and is heard on its way, not only at the end: ${heard.size} counts")
        assertEquals(listOf("video.mov"), names(), "and nothing is left beside it")
    }

    @Test
    fun aSlowDownloadThatKeepsMovingOutlivesTheTimeout() = runTest {
        val bytes = Random.nextBytes(16 shl 20)
        // 256 KiB every 50 ms: the 16 MiB take over 3 s, three times the timeout.
        val hey = SlowHey(bytes, piece = 256 shl 10, pace = 50.milliseconds)
        val to = target()

        withContext(Dispatchers.Default) {
            hey.client(timeout = 1.seconds).attachments.download("/attachments/1/video.mov", to)
        }

        assertContentEquals(bytes, read(to))
    }

    // The storage service HEY's redirect named is the one place the file comes from: a redirect
    // it answers with in turn is not followed, and is the error its status maps to, naming
    // nothing of where it pointed. The redirect on HEY's own origin still is.
    @Test
    fun aRedirectFromStorageIsNotFollowed() = runTest {
        for (code in listOf(301, 302, 303, 307, 308)) {
            val hey = mockHey(
                status(code = 302, headers = mapOf("Location" to "https://storage.example.com/blobs/1?signature=s")),
                status(code, headers = mapOf("Location" to "https://elsewhere.example.com/blobs/1?signature=S1GNED")),
                ok("the file"),
            )
            val to = target()

            val error = assertFailsWith<HeyException.Api>("$code") {
                hey.client().attachments.download("/rails/active_storage/blobs/redirect/abc--def/video.mov", to)
            }

            assertEquals(code, error.httpStatus)
            assertEquals(listOf("app.hey.com", "storage.example.com"), hey.requests.map { it.url.host }, "$code: elsewhere is never asked")
            assertFalse("S1GNED" in "${error.message} ${error.hint}")
            assertEquals(emptyList(), names(), "$code: nothing is written")
        }
    }

    @Test
    fun aRedirectOnHeyBeforeStorageIsStillFollowed() = runTest {
        val hey = mockHey(
            status(302, headers = mapOf("Location" to "/rails/active_storage/blobs/redirect/abc--def/moved.mov")),
            status(302, headers = mapOf("Location" to "https://storage.example.com/blobs/1?signature=s")),
            ok("the file"),
        )
        val to = target()

        hey.client().attachments.download("/rails/active_storage/blobs/redirect/abc--def/video.mov", to)

        assertEquals(listOf("app.hey.com", "app.hey.com", "storage.example.com"), hey.requests.map { it.url.host })
        assertContentEquals("the file".encodeToByteArray(), read(to))
    }

    @Test
    fun aSlowDownloadRedirectedToStorageStillOutlivesTheTimeoutWithoutTheToken() = runTest {
        val bytes = Random.nextBytes(16 shl 20)
        val hey = SlowHey(bytes, piece = 256 shl 10, pace = 50.milliseconds, redirect = true)
        val to = target()

        withContext(Dispatchers.Default) {
            hey.client(timeout = 1.seconds).attachments.download("/rails/active_storage/blobs/redirect/abc--def/video.mov", to)
        }

        assertContentEquals(bytes, read(to))
        assertEquals(listOf("app.hey.com", "storage.example.com"), hey.hosts)
        assertEquals("Bearer test-token", hey.authorizations[0])
        assertNull(hey.authorizations[1], "the token stays on HEY's own host")
    }

    @Test
    fun aDownloadThatGoesQuietFailsAsTheNetworksAndLeavesNothing() = runTest {
        val bytes = Random.nextBytes(8 shl 20)
        val hey = SlowHey(bytes, piece = 512 shl 10, pace = 10.milliseconds, stall = true)
        val to = target()

        val failure = withContext(Dispatchers.Default) {
            assertFailsWith<HeyException.Network> {
                hey.client(timeout = 1.seconds).attachments.download("/attachments/1/video.mov", to)
            }
        }

        assertTrue(failure.hint.orEmpty().contains("nothing was received"), "it says it went quiet: ${failure.hint}")
        assertEquals(emptyList(), names(), "no file, and nothing written part way")
    }

    // An error whose head came but whose body then went quiet is still that error: the status
    // is HEY's answer, and the quiet costs only its body, as a body lost part way does.
    @Test
    fun anErrorWhoseBodyGoesQuietIsStillThatErrorAndNotSentAgain() = runTest {
        var asked = 0
        val engine = MockEngine {
            asked++
            val body = ByteChannel()
            serving.launch {
                body.writeFully("""{"error":""".encodeToByteArray())
                body.flush()
                awaitCancellation()
            }
            respond(body, HttpStatusCode.NotFound, headersOf(HttpHeaders.ContentType, "application/json"))
        }
        val client = HeyClient {
            accessToken("test-token")
            this.engine = engine
            timeout = 500.milliseconds
            enableRetry = true
            baseRetryDelay = 1.milliseconds
            maxRetryJitter = Duration.ZERO
        }
        val to = target()

        val started = TimeSource.Monotonic.markNow()
        withContext(Dispatchers.Default) {
            assertFailsWith<HeyException.NotFound> { client.attachments.download("/attachments/1/video.mov", to) }
        }

        assertTrue(started.elapsedNow() < 5.seconds, "ended on the quiet, not left hanging: ${started.elapsedNow()}")
        assertEquals(1, asked, "a 404 is not sent again")
        assertEquals(emptyList(), names())
    }

    @Test
    fun aFailedDownloadLeavesTheFileThatWasThereAsItWas() = runTest {
        val hey = SlowHey(ByteArray(0), piece = 1, pace = Duration.ZERO, status = HttpStatusCode.NotFound)
        val to = target()
        SystemFileSystem.sink(to).buffered().use { it.write(byteArrayOf(1, 2, 3)) }

        withContext(Dispatchers.Default) {
            assertFailsWith<HeyException.NotFound> {
                hey.client(timeout = 1.seconds).attachments.download("/attachments/1/video.mov", to)
            }
        }

        assertContentEquals(byteArrayOf(1, 2, 3), read(to), "a refusal's body is never written over the file")
        assertEquals(listOf("video.mov"), names())
    }

    // A progress that opens [gate] once part of the file is written, for the cut to wait on:
    // a cut before the client read a byte would leave it no rest to ask for.
    private fun opening(gate: CompletableDeferred<Unit>, heard: MutableList<Long> = mutableListOf()): (Long) -> Unit = {
        heard += it
        if (it >= 256 shl 10) gate.complete(Unit)
    }

    // The app suspended part way through a large file, or a connection dropped near its end:
    // the resend costs the rest of the file, never the whole of it again.
    @Test
    fun aResendAfterABodyCutShortAsksOnlyForTheRest() = runTest {
        val bytes = Random.nextBytes(2 shl 20)
        val gate = CompletableDeferred<Unit>()
        val hey = SlowHey(bytes, piece = 128 shl 10, pace = 1.milliseconds, failFirst = true, ranges = true, cutOnce = gate, etag = "\"blob-1\"")
        val heard = mutableListOf<Long>()
        val to = target()

        withContext(Dispatchers.Default) {
            hey.client(timeout = 5.seconds, retry = true).attachments.download("/attachments/1/video.mov", to, opening(gate, heard))
        }

        assertEquals(2, hey.requests, "sent again after the body was cut short")
        val rest = hey.rangesAsked[1]
        val from = rest?.removePrefix("bytes=")?.removeSuffix("-")?.toLongOrNull()
        assertNull(hey.rangesAsked[0], "the first send asks for the whole file")
        assertTrue(from != null && from > 0, "the resend asks from the bytes already written: $rest")
        // A whole second send would make it at least half as much again.
        assertTrue(hey.served < bytes.size + bytes.size / 2, "so the bytes before the cut are not sent again: ${hey.served}")
        assertContentEquals(bytes, read(to), "and the two answers make the file")
        assertEquals(1, heard.count { it == 0L }, "the progress starts from zero once")
        assertEquals(heard.sorted(), heard, "and never goes back")
        assertEquals(listOf("video.mov"), names())
    }

    @Test
    fun aResendRedirectedToStorageAsksTheStorageForTheRest() = runTest {
        val bytes = Random.nextBytes(2 shl 20)
        val gate = CompletableDeferred<Unit>()
        val hey = SlowHey(bytes, piece = 128 shl 10, pace = 1.milliseconds, redirect = true, failFirst = true, ranges = true, cutOnce = gate, etag = "\"blob-1\"")
        val to = target()

        withContext(Dispatchers.Default) {
            hey.client(timeout = 5.seconds, retry = true).attachments.download("/rails/active_storage/blobs/redirect/abc--def/video.mov", to, opening(gate))
        }

        assertEquals(listOf("app.hey.com", "storage.example.com", "app.hey.com", "storage.example.com"), hey.hosts)
        assertTrue(hey.rangesAsked[1].orEmpty().startsWith("bytes="), "the hop to storage carries the range: ${hey.rangesAsked}")
        assertEquals(listOf(null, "\"blob-1\""), hey.ifRanges, "named by the file's ETag, so a changed file comes whole")
        assertTrue(hey.served < bytes.size + bytes.size / 2, "only the rest is sent again: ${hey.served}")
        assertContentEquals(bytes, read(to))
        assertNull(hey.authorizations[3], "and the token still stays on HEY's own host")
    }

    @Test
    fun aResendToAServerThatAnswersTheWholeFileWritesItFromTheStart() = runTest {
        val bytes = Random.nextBytes(2 shl 20)
        val gate = CompletableDeferred<Unit>()
        val hey = SlowHey(bytes, piece = 128 shl 10, pace = 1.milliseconds, failFirst = true, cutOnce = gate, etag = "\"blob-1\"")
        val heard = mutableListOf<Long>()
        val to = target()

        withContext(Dispatchers.Default) {
            hey.client(timeout = 5.seconds, retry = true).attachments.download("/attachments/1/video.mov", to, opening(gate, heard))
        }

        assertEquals(2, hey.requests, "sent again after the body was cut short")
        assertTrue(hey.rangesAsked[1] != null, "asking for the rest")
        assertContentEquals(bytes, read(to), "with nothing of the first send left in it")
        assertEquals(2, heard.count { it == 0L }, "and the progress starts again from zero")
        assertEquals(listOf("video.mov"), names())
    }

    @Test
    fun aRestOfAnotherSpanIsNeverAddedAndTheWholeFileIsAskedAgain() = runTest {
        val bytes = Random.nextBytes(2 shl 20)
        val gate = CompletableDeferred<Unit>()
        val hey = SlowHey(bytes, piece = 128 shl 10, pace = 1.milliseconds, failFirst = true, ranges = true, wrongRange = true, cutOnce = gate, etag = "\"blob-1\"")
        val to = target()

        withContext(Dispatchers.Default) {
            hey.client(timeout = 5.seconds, retry = true).attachments.download("/attachments/1/video.mov", to, opening(gate))
        }

        assertEquals(3, hey.requests, "the answer of the wrong span is sent again")
        assertNull(hey.rangesAsked[2], "for the whole file: ${hey.rangesAsked}")
        assertContentEquals(bytes, read(to))
        assertEquals(listOf("video.mov"), names())
    }

    // Nothing ties a rest to the start a send before wrote but the file's strong ETag: without
    // one, or with only a weak one, the file may have changed between the sends, so it is asked
    // for whole rather than spliced.
    @Test
    fun aFileWithNoStrongETagIsAskedWholeAgainNotResumed() = runTest {
        for (etag in listOf(null, "W/\"blob-1\"")) {
            val bytes = Random.nextBytes(2 shl 20)
            val gate = CompletableDeferred<Unit>()
            val hey = SlowHey(bytes, piece = 128 shl 10, pace = 1.milliseconds, failFirst = true, ranges = true, cutOnce = gate, etag = etag)
            val heard = mutableListOf<Long>()
            val to = target()

            withContext(Dispatchers.Default) {
                hey.client(timeout = 5.seconds, retry = true).attachments.download("/attachments/1/video.mov", to, opening(gate, heard))
            }

            assertEquals(listOf<String?>(null, null), hey.rangesAsked, "no rest is asked for with ETag $etag")
            assertContentEquals(bytes, read(to), "the file is the second answer, whole")
            assertEquals(2, heard.count { it == 0L }, "and the progress starts again from zero")
        }
    }

    @Test
    fun aBodyThatNamedNoLengthIsAskedWholeAgain() = runTest {
        val bytes = Random.nextBytes(2 shl 20)
        val hey = SlowHey(bytes, piece = 128 shl 10, pace = 1.milliseconds, failFirst = true, ranges = true, declared = false)
        val to = target()

        withContext(Dispatchers.Default) {
            hey.client(timeout = 5.seconds, retry = true).attachments.download("/attachments/1/video.mov", to)
        }

        assertEquals(listOf<String?>(null, null), hey.rangesAsked, "no rest to ask of a file whose length is unknown")
        assertContentEquals(bytes, read(to))
    }

    @Test
    fun aBodyThatEndsShortOfItsLengthIsAskedForTheRest() = runTest {
        val bytes = Random.nextBytes(2 shl 20)
        val gate = CompletableDeferred<Unit>()
        val hey = SlowHey(bytes, piece = 128 shl 10, pace = 1.milliseconds, endFirstEarly = true, ranges = true, cutOnce = gate, etag = "\"blob-1\"")
        val to = target()

        withContext(Dispatchers.Default) {
            hey.client(timeout = 5.seconds, retry = true).attachments.download("/attachments/1/video.mov", to, opening(gate))
        }

        assertEquals(2, hey.requests, "a body that ended short of its length is asked for the rest")
        assertTrue(hey.rangesAsked[1] != null)
        assertContentEquals(bytes, read(to))
        assertEquals(listOf("video.mov"), names())
    }

    @Test
    fun aBodyThatEndsShortOfItsLengthIsSentAgainAndNeverTakenForTheFile() = runTest {
        val bytes = Random.nextBytes(2 shl 20)
        val hey = SlowHey(bytes, piece = 128 shl 10, pace = 1.milliseconds, endFirstEarly = true)
        val to = target()

        withContext(Dispatchers.Default) {
            hey.client(timeout = 5.seconds, retry = true).attachments.download("/attachments/1/video.mov", to)
        }

        assertEquals(2, hey.requests, "sent again after the body ended short of its Content-Length")
        assertContentEquals(bytes, read(to))
        assertEquals(listOf("video.mov"), names())
    }

    @Test
    fun aBodyThatEndsShortWithNoResendFailsAndLeavesNothing() = runTest {
        val hey = SlowHey(Random.nextBytes(2 shl 20), piece = 128 shl 10, pace = 1.milliseconds, endFirstEarly = true)
        val to = target()

        val failure = withContext(Dispatchers.Default) {
            assertFailsWith<HeyException.Network> {
                hey.client(timeout = 5.seconds).attachments.download("/attachments/1/video.mov", to)
            }
        }

        assertTrue(failure.hint.orEmpty().contains("bytes it declared"), "it says the body fell short: ${failure.hint}")
        assertEquals(emptyList(), names(), "no file, and nothing written part way")
    }

    @Test
    fun aRetryThatAnswersWithNoBodyNeverPutsTheCutShortAttemptInPlace() = runTest {
        val hey = SlowHey(Random.nextBytes(2 shl 20), piece = 128 shl 10, pace = 1.milliseconds, failFirst = true, redirectAfterFirst = true)
        val client = hey.client(timeout = 5.seconds, retry = true)
        val to = target()
        SystemFileSystem.sink(to).buffered().use { it.write(byteArrayOf(1, 2, 3)) }

        withContext(Dispatchers.Default) {
            assertFailsWith<HeyException.Api> {
                client.download(client.request(Method.GET, "/attachments/1/video.mov").withoutJsonSuffix().captureRedirects(), to)
            }
        }

        assertEquals(2, hey.requests, "the cut-short body was sent again, and answered with a redirect")
        assertContentEquals(byteArrayOf(1, 2, 3), read(to), "the file that was there stays as it was")
        assertEquals(listOf("video.mov"), names())
    }

    @Test
    fun aFileWhoseNameIsAsLongAsTheFileSystemTakesDownloads() = runTest {
        val bytes = Random.nextBytes(64 shl 10)
        val hey = SlowHey(bytes, piece = 16 shl 10, pace = Duration.ZERO)
        // 255 bytes, the most most file systems take for a name.
        val name = "a".repeat(251) + ".mov"
        val to = target(name)

        withContext(Dispatchers.Default) {
            hey.client(timeout = 5.seconds).attachments.download("/attachments/1/video.mov", to)
        }

        assertContentEquals(bytes, read(to))
        assertEquals(listOf(name), names())
    }

    @Test
    fun aFileThatCannotBeWrittenFailsAsUsageAndIsNotSentAgain() = runTest {
        val hey = SlowHey(Random.nextBytes(1024), piece = 1024, pace = Duration.ZERO)
        val to = Path(folder, "no-such-folder", "video.mov")

        val failure = withContext(Dispatchers.Default) {
            assertFailsWith<HeyException.Usage> {
                hey.client(timeout = 5.seconds, retry = true).attachments.download("/attachments/1/video.mov", to)
            }
        }

        assertTrue(failure.message.orEmpty().contains("cannot be written"), failure.message)
        assertEquals(1, hey.requests)
    }

    @Test
    fun aPathThatClimbsIsNeverAskedFor() = runTest {
        val hey = SlowHey(ByteArray(0), piece = 1, pace = Duration.ZERO)
        val client = hey.client(timeout = 1.seconds)

        for (path in listOf(
            "/attachments/../account/export.zip",
            "/attachments/%2e%2E/account/export.zip",
            "/attachments/%2E./x",
            // An escaped separator a server may undo before it splits the path.
            "/attachments/%2e%2e%2faccount/export.zip",
            "/attachments/..%2Faccount/export.zip",
            "/attachments/..%5caccount/export.zip",
        )) {
            assertFailsWith<HeyException.Usage>(path) { client.attachments.download(path, target()) }
        }

        assertEquals(0, hey.requests)
    }

    @Test
    fun aProgressThatThrowsFailsAsItThrewAndIsNotSentAgain() = runTest {
        val hey = SlowHey(Random.nextBytes(1 shl 20), piece = 128 shl 10, pace = 1.milliseconds)
        val to = target()

        val failure = withContext(Dispatchers.Default) {
            assertFailsWith<IllegalStateException> {
                hey.client(timeout = 5.seconds, retry = true).attachments.download("/attachments/1/video.mov", to) {
                    check(it < 256 shl 10) { "the caller's own bug" }
                }
            }
        }

        assertEquals("the caller's own bug", failure.message)
        assertEquals(1, hey.requests, "a caller's failure is no network's, and no resend changes it")
        assertEquals(emptyList(), names(), "and nothing written part way is left")
    }

    @Test
    fun anAnswerWithNoBodyReadIsNoDownload() = runTest {
        val hey = SlowHey(Random.nextBytes(1024), piece = 1024, pace = Duration.ZERO, redirect = true)
        val client = hey.client(timeout = 5.seconds)
        val to = target()

        val failure = assertFailsWith<HeyException.Api> {
            client.download(client.request(Method.GET, "/attachments/1/video.mov").withoutJsonSuffix().captureRedirects(), to)
        }

        assertTrue(failure.message.orEmpty().contains("no file"), failure.message)
        assertEquals(emptyList(), names())
    }

    // An app hands its own pools, since on Kotlin/Native each thread of kotlinx.coroutines' own
    // IO pool, once one write made it, wakes 10 times a second for as long as the app runs.
    @Test
    fun aDownloadIsWrittenOnTheIoDispatcherTheAppHanded() = runTest {
        val bytes = Random.nextBytes(256 shl 10)
        val io = CountingDispatcher(Dispatchers.Default)
        val to = target()

        val written = SlowHey(bytes, piece = 64 shl 10, pace = Duration.ZERO)
            .client(timeout = 5.seconds) { ioDispatcher = io }
            .attachments.download("/attachments/1/video.mov", to)

        assertEquals(bytes.size.toLong(), written)
        assertContentEquals(bytes, read(to))
        assertTrue(io.dispatched, "the body is written on the handed dispatcher")
    }

    @Test
    fun aDownloadIsAGet() = runTest {
        val client = SlowHey(ByteArray(0), piece = 1, pace = Duration.ZERO).client(timeout = 1.seconds)

        assertFailsWith<HeyException.Usage> { client.download(client.request(Method.POST, "/exports"), target()) }
        assertFalse(SystemFileSystem.exists(target()))
    }

    // A file system may put off reporting a failed write until the file closes; the body came
    // whole, but the file did not.
    @Test
    fun aFileThatFailsAsItClosesIsNoDownload() = runTest {
        val bytes = Random.nextBytes(256 shl 10)
        val to = target()
        val sink = DownloadSink(to, {}, limit = null, timeSource = TimeSource.Monotonic) { path, append ->
            val real = SystemFileSystem.sink(path, append)
            object : RawSink by real {
                override fun close() {
                    real.close()
                    throw IOException("the write was lost")
                }
            }
        }

        val headers = headersOf(HttpHeaders.ContentLength, bytes.size.toString())
        assertFailsWith<HeyException.Usage> { sink.receive(ByteReadChannel(bytes), HttpStatusCode.OK.value, headers) }
        assertFailsWith<HeyException.Api> { sink.finish() }
        sink.discard()

        assertEquals(emptyList(), names(), "nothing takes the file's place")
    }

    // A redirect on HEY's own host is signed again, which may wait on another request's refresh
    // for longer than the timeout; that is the client's wait, not the transport going quiet.
    @Test
    fun aRedirectHopWhoseSigningWaitsPastTheTimeoutStillDownloads() = runTest {
        val bytes = Random.nextBytes(64 shl 10)
        val engine = MockEngine { request ->
            if (request.url.encodedPath.startsWith("/rails")) {
                respond("", HttpStatusCode.Found, headersOf(HttpHeaders.Location, "https://app.hey.com/attachments/1/video.mov"))
            } else {
                respond(bytes, HttpStatusCode.OK, headersOf(HttpHeaders.ContentLength, bytes.size.toString()))
            }
        }
        var signed = 0
        val client = HeyClient {
            accessToken(
                object : TokenProvider {
                    override suspend fun accessToken(): String {
                        if (signed++ == 1) delay(1500.milliseconds)
                        return "test-token"
                    }
                }
            )
            this.engine = engine
            timeout = 1.seconds
            enableRetry = false
        }
        val to = target()

        withContext(Dispatchers.Default) {
            client.attachments.download("/rails/active_storage/blobs/redirect/abc--def/video.mov", to)
        }

        assertEquals(2, signed, "the hop was signed again, slowly")
        assertContentEquals(bytes, read(to))
    }
}
