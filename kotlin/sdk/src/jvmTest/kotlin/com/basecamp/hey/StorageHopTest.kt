package com.basecamp.hey

import com.basecamp.hey.generated.attachments
import io.ktor.client.engine.ProxyBuilder
import io.ktor.client.engine.cio.CIO
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.plugins.HttpTimeoutCapability
import io.ktor.client.plugins.HttpTimeoutConfig
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.withTimeout
import io.ktor.http.Url
import kotlinx.coroutines.runBlocking
import java.io.BufferedInputStream
import java.io.IOException
import java.io.InputStream
import java.net.InetSocketAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import kotlin.concurrent.thread
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue
import kotlin.test.fail
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeSource

/**
 * The storage hop's bounds (StorageHop.kt). Every test here goes through the client the
 * builder makes on the JVM's default engine, CIO, against real sockets — the proxy test names
 * a CIO engine of its own, since a proxy is engine configuration — and only the stall bound
 * is shortened, through [HeyClientBuilder.storageStallTimeout].
 */
class StorageHopTest {
    private val servers = CopyOnWriteArrayList<RawServer>()

    @AfterTest
    fun closeServers() {
        servers.forEach { it.close() }
    }

    @Test
    fun storageThatNeverAnswersIsANetworkTimeoutSentOnce() = runBlocking {
        val stall = 300.milliseconds
        val storage = serve { socket -> readRequest(socket.getInputStream()); socket.getInputStream().readBytes() }
        val hey = reserving { storage.url(SIGNED_PATH) }
        val started = TimeSource.Monotonic.markNow()
        val error = assertFailsWith<HeyException.Network> {
            client(hey.url(""), stall) { maxRetries = 2 }.attachments.upload("a.txt", null, "hello".encodeToByteArray())
        }
        val elapsed = started.elapsedNow()
        assertTimeout(error, "stalled: no bytes moved for 300ms while waiting for the storage service to answer")
        assertEquals(1, storage.accepted.get(), "the PUT is sent once, as ever")
        assertTrue(elapsed >= stall && elapsed < stall * 10, "took $elapsed; want one stall bound of $stall")
    }

    @Test
    fun storageThatStopsReadingTheBodyIsAStallWhileSendingTheFile() = runBlocking {
        val stall = 300.milliseconds
        // Takes the connection and never reads: far more than loopback's socket buffers and the
        // transport's channels hold, so the writes back up while the file is still going out.
        val storage = serve { Thread.sleep(60_000) }
        val hey = reserving { storage.url(SIGNED_PATH) }
        val error = assertFailsWith<HeyException.Network> {
            client(hey.url(""), stall).attachments.upload("big.bin", null, ByteArray(64 shl 20))
        }
        assertTimeout(error, "stalled: no bytes moved for 300ms while sending the file")
        assertEquals(1, storage.accepted.get())
    }

    /**
     * What separates the stall bound from a cap on the whole transfer, the client's timeout
     * included: storage reads the file in bursts with a pause after each, never as long as the
     * bound, so the PUT takes several bounds and many client timeouts in all. Storage's receive
     * buffer is fixed small and each burst is larger than what the transport's channels hold,
     * so once the last chunk is taken, storage has at most a pause of reading left.
     */
    @Test
    fun slowButProgressingStorageSucceeds() = runBlocking {
        val stall = 500.milliseconds
        val burst = 8 shl 20
        val bursts = 10
        val reading = AtomicLong()
        val storage = serve(receiveBuffer = 256 shl 10) { socket ->
            val input = BufferedInputStream(socket.getInputStream())
            val length = contentLength(readHead(input))
            val started = TimeSource.Monotonic.markNow()
            var left = length
            val buffer = ByteArray(64 shl 10)
            while (left > 0) {
                var taken = 0L
                while (taken < burst && left > 0) {
                    val read = input.read(buffer, 0, minOf(buffer.size.toLong(), left, burst - taken).toInt())
                    if (read < 0) return@serve
                    taken += read
                    left -= read
                }
                Thread.sleep(150)
            }
            reading.set(started.elapsedNow().inWholeMilliseconds)
            socket.getOutputStream().write("HTTP/1.1 204 No Content\r\nConnection: close\r\n\r\n".encodeToByteArray())
            socket.getOutputStream().flush()
        }
        val hey = reserving { storage.url(SIGNED_PATH) }
        val started = TimeSource.Monotonic.markNow()
        client(hey.url(""), stall, timeout = stall / 2).attachments.upload("slow.bin", null, ByteArray(burst * bursts))
        val elapsed = started.elapsedNow()
        assertTrue(elapsed >= stall * 3 && reading.get() >= (stall * 3).inWholeMilliseconds, "took $elapsed (storage read for ${reading.get()} ms); the test needs at least ${stall * 3} to tell a stall bound from a whole-transfer cap")
        assertEquals(1, storage.accepted.get(), "one PUT, unresent")
    }

    @Test
    fun anAnswerWhoseBodyStallsAfterASuccessIsStillStored() = runBlocking {
        val stall = 300.milliseconds
        val storage = serve(handle = stallingAnswer("200 OK"))
        val hey = reserving { storage.url(SIGNED_PATH) }
        val started = TimeSource.Monotonic.markNow()
        val upload = client(hey.url(""), stall).attachments.upload("a.txt", null, "hello".encodeToByteArray())
        assertEquals("signed", upload.signedId)
        assertTrue(started.elapsedNow() < stall * 10, "the drain gives up after the stall bound")
    }

    @Test
    fun anAnswerWhoseBodyStallsAfterAFailureIsThatFailure() = runBlocking {
        val stall = 300.milliseconds
        val storage = serve(handle = stallingAnswer("503 Service Unavailable"))
        val hey = reserving { storage.url(SIGNED_PATH) }
        val started = TimeSource.Monotonic.markNow()
        val error = assertFailsWith<HeyException> {
            client(hey.url(""), stall).attachments.upload("a.txt", null, "hello".encodeToByteArray())
        }
        assertEquals(503, error.httpStatus, "the status is the answer: $error")
        assertTrue(started.elapsedNow() < stall * 10, "the drain gives up after the stall bound")
        assertEquals(1, storage.accepted.get())
    }

    /** A host that takes the connection and never speaks TLS: CIO has no handshake bound of its own, so the hop's connecting budget is what ends it. */
    @Test
    fun aTlsHandshakeThatNeverEndsIsATimeoutWhileConnecting() = runBlocking {
        val stall = 300.milliseconds
        val storage = serve { socket -> socket.getInputStream().readBytes() }
        val hey = reserving { "https://127.0.0.1:${storage.port}$SIGNED_PATH" }
        val started = TimeSource.Monotonic.markNow()
        val error = assertFailsWith<HeyException.Network> {
            client(hey.url(""), stall).attachments.upload("a.txt", null, "hello".encodeToByteArray())
        }
        assertTimeout(error, "timed out while connecting to the storage service")
        assertTrue(started.elapsedNow() < stall * 10, "took ${started.elapsedNow()}")
    }

    /**
     * The PUT for an https URL through an HTTP proxy that takes the CONNECT and never answers.
     * A proxy is engine configuration, so this names a CIO engine with an explicit proxy rather
     * than the default one; CIO sends every request through it, so the proxy answers the
     * reservation itself and holds only the CONNECT, for a storage host that is not loopback.
     */
    @Test
    fun aBlackHoleProxyIsATimeoutWhileConnecting() = runBlocking {
        val stall = 300.milliseconds
        val connects = LinkedBlockingQueue<String>()
        lateinit var proxy: RawServer
        proxy = serve { socket ->
            val input = BufferedInputStream(socket.getInputStream())
            val head = readHead(input)
            if (head.first().startsWith("CONNECT")) {
                connects += head.first()
                input.readBytes()
            } else {
                input.readNBytes(contentLength(head).toInt())
                answer(socket, "200 OK", reservation("https://storage.hey-sdk.test$SIGNED_PATH"))
            }
        }
        val engine = CIO.create { this.proxy = ProxyBuilder.http(Url("http://127.0.0.1:${proxy.port}")) }
        val started = TimeSource.Monotonic.markNow()
        val error = assertFailsWith<HeyException.Network> {
            client(proxy.url(""), stall) { this.engine = engine }.attachments.upload("a.txt", null, "hello".encodeToByteArray())
        }
        assertTimeout(error, "timed out while connecting to the storage service")
        assertTrue(started.elapsedNow() < stall * 10, "took ${started.elapsedNow()}")
        assertEquals("CONNECT storage.hey-sdk.test:443 HTTP/1.1", connects.poll(5, TimeUnit.SECONDS), "the hop went through the proxy")
    }

    /**
     * The production bounds, which the tests above shorten through the stall bound: the PUT
     * goes with the engine's connect timeout at 30 seconds and no request or socket timeout,
     * and HEY's own requests with the client's timeouts untouched.
     */
    @Test
    fun theStoragePutCarriesTheHopsOwnTimeouts() = runBlocking {
        val seen = mutableListOf<Pair<String, HttpTimeoutConfig?>>()
        val engine = MockEngine { request ->
            seen += request.url.host to request.getCapabilityOrNull(HttpTimeoutCapability)
            if (request.url.host == "storage.hey-sdk.test") respond("", HttpStatusCode.NoContent)
            else respond(reservation("https://storage.hey-sdk.test$SIGNED_PATH"), headers = headersOf(HttpHeaders.ContentType, "application/json"))
        }
        HeyClient { baseUrl = "https://app.hey.com"; accessToken("test-token"); this.engine = engine }
            .attachments.upload("a.txt", null, "hello".encodeToByteArray())
        assertEquals(listOf("app.hey.com", "storage.hey-sdk.test"), seen.map { it.first })
        val api = assertNotNull(seen[0].second, "the API request carries the client's timeouts")
        assertEquals(HeyConfig.DEFAULT_TIMEOUT.inWholeMilliseconds, api.requestTimeoutMillis)
        assertEquals(HeyConfig.DEFAULT_TIMEOUT.inWholeMilliseconds, api.socketTimeoutMillis)
        val put = assertNotNull(seen[1].second, "the PUT carries timeouts of its own")
        assertEquals(30_000L, put.connectTimeoutMillis)
        assertEquals(HttpTimeoutConfig.INFINITE_TIMEOUT_MS, put.requestTimeoutMillis)
        assertEquals(HttpTimeoutConfig.INFINITE_TIMEOUT_MS, put.socketTimeoutMillis)
        assertEquals(2.minutes, STORAGE_STALL_TIMEOUT)
        assertEquals(40_000L, STORAGE_CONNECTING_BUDGET.inWholeMilliseconds)
    }

    /** The caller's cancellation is theirs: the watchdog names only what a bound of its own ended. */
    @Test
    fun cancellingTheUploadIsACancellationNotATimeout() = runBlocking {
        val storage = serve { socket -> readRequest(socket.getInputStream()); socket.getInputStream().readBytes() }
        val hey = reserving { storage.url(SIGNED_PATH) }
        val client = client(hey.url(""), 1.minutes)
        assertFailsWith<TimeoutCancellationException> {
            withTimeout(300.milliseconds) { client.attachments.upload("a.txt", null, "hello".encodeToByteArray()) }
        }
        assertEquals(1, storage.accepted.get())
    }

    /** Only the storage hop lost the whole cap: HEY's own requests keep the client's timeout. */
    @Test
    fun apiRequestsKeepTheClientTimeout() = runBlocking {
        val timeout = 200.milliseconds
        val hey = serve { socket -> readRequest(socket.getInputStream()); socket.getInputStream().readBytes() }
        val started = TimeSource.Monotonic.markNow()
        assertFailsWith<HeyException.Network> {
            val client = client(hey.url(""), 1.minutes, timeout = timeout) { maxRetries = 0 }
            client.sendText(client.request(Method.GET, "/topics"))
        }
        val elapsed = started.elapsedNow()
        assertTrue(elapsed >= timeout && elapsed < timeout * 5, "took $elapsed; want the client's $timeout")
    }

    // A file read a piece at a time goes over the engine's own socket whole, its progress
    // ending at its length.
    @Test
    fun aFileUploadsWholeOverARealSocket() = runBlocking {
        val bytes = kotlin.random.Random.nextBytes(3 shl 20)
        val file = java.nio.file.Files.createTempFile("hey-upload", ".bin").also { java.nio.file.Files.write(it, bytes) }
        val received = LinkedBlockingQueue<ByteArray>()
        val storage = serve { socket ->
            val input = BufferedInputStream(socket.getInputStream())
            received += input.readNBytes(contentLength(readHead(input)).toInt())
            socket.getOutputStream().write("HTTP/1.1 204 No Content\r\nConnection: close\r\n\r\n".encodeToByteArray())
            socket.getOutputStream().flush()
        }
        val hey = reserving { storage.url(SIGNED_PATH) }
        val heard = mutableListOf<Long>()
        try {
            client(hey.url(""), 1.minutes).attachments.upload("file.bin", null, kotlinx.io.files.Path(file.toString())) { heard += it }
        } finally {
            java.nio.file.Files.deleteIfExists(file)
        }
        kotlin.test.assertContentEquals(bytes, received.poll(5, TimeUnit.SECONDS))
        assertEquals(bytes.size.toLong(), heard.last(), "the progress ends at the file's length")
        assertEquals(1, storage.accepted.get(), "one PUT, unresent")
    }

    // A progress that throws a CancellationException of its own ends the put with it at once, on
    // the engine's own socket, where the body is written in a coroutine of the engine's: not a
    // network timeout once the stall bound lapses.
    @Test
    fun aProgressThatThrowsCancellationEndsThePutWithItPromptly() = runBlocking {
        val storage = serve { socket ->
            val input = BufferedInputStream(socket.getInputStream())
            readHead(input)
            input.readBytes()
        }
        val hey = reserving { storage.url(SIGNED_PATH) }
        val stop = kotlinx.coroutines.CancellationException("the caller stopped it")
        val started = TimeSource.Monotonic.markNow()
        val thrown = assertFailsWith<kotlinx.coroutines.CancellationException> {
            client(hey.url(""), 5.seconds).attachments.upload("big.bin", null, ByteArray(8 shl 20)) { sent -> if (sent > 0) throw stop }
        }
        assertTrue(thrown === stop, "the callback's own exception: $thrown")
        assertTrue(started.elapsedNow() < 3.seconds, "it ended as the callback threw, not on the stall bound: ${started.elapsedNow()}")
        assertEquals(1, storage.accepted.get(), "one PUT, unresent")
    }

    // A file that shrank after its checksum fails the put as the caller's mistake, on the
    // engine's own socket too, and promptly rather than once the stall bound lapses.
    @Test
    fun aFileThatShrankFailsPromptlyOverARealSocket() = runBlocking {
        val file = java.nio.file.Files.createTempFile("hey-upload", ".bin").also { java.nio.file.Files.write(it, ByteArray(1 shl 20)) }
        val storage = serve { socket ->
            val input = BufferedInputStream(socket.getInputStream())
            readHead(input)
            input.readBytes()
        }
        val hey = reserving {
            java.nio.file.Files.write(file, ByteArray(10))
            storage.url(SIGNED_PATH)
        }
        val started = TimeSource.Monotonic.markNow()
        try {
            val refused = assertFailsWith<HeyException.Usage> {
                client(hey.url(""), 1.minutes).attachments.upload("file.bin", null, kotlinx.io.files.Path(file.toString()))
            }
            assertTrue(refused.message.orEmpty().contains("changed while it was uploaded"), refused.message)
        } finally {
            java.nio.file.Files.deleteIfExists(file)
        }
        assertTrue(started.elapsedNow() < 30.seconds, "it failed as the file ran out, not on the stall bound: ${started.elapsedNow()}")
    }

    private fun client(base: String, stall: Duration, timeout: Duration = HeyConfig.DEFAULT_TIMEOUT, configure: HeyClientBuilder.() -> Unit = {}): HeyClient = HeyClient {
        baseUrl = base
        accessToken("test-token")
        this.timeout = timeout
        storageStallTimeout = stall
        maxRetryJitter = Duration.ZERO
        configure()
    }

    private fun assertTimeout(error: HeyException.Network, phase: String) {
        assertTrue(error.retryable, "a network failure of the PUT is retryable, though it is not resent")
        val hint = assertNotNull(error.hint, "the hint names the phase")
        assertTrue(hint.contains(phase), "\"$hint\" doesn't name \"$phase\"")
        assertFalse("${error.message} $hint ${error.cause}".contains(SECRET), "the error renders the signed URL: $hint")
    }

    private fun serve(receiveBuffer: Int? = null, handle: (Socket) -> Unit): RawServer = RawServer(receiveBuffer, handle).also { servers += it }

    /** HEY reserving every upload at the URL [storage] names. */
    private fun reserving(storage: () -> String): RawServer = serve { socket ->
        val input = BufferedInputStream(socket.getInputStream())
        val head = readHead(input)
        input.readNBytes(contentLength(head).toInt())
        answer(socket, "200 OK", reservation(storage()))
    }

    /** Storage that takes the file, then answers [status] with a body it promises and sends only some of. */
    private fun stallingAnswer(status: String): (Socket) -> Unit = { socket ->
        readRequest(socket.getInputStream())
        socket.getOutputStream().write("HTTP/1.1 $status\r\nContent-Length: 100\r\n\r\nabc".encodeToByteArray())
        socket.getOutputStream().flush()
        socket.getInputStream().readBytes()
    }

    private companion object {
        const val SECRET = "STORAGESIGNATURE"
        const val SIGNED_PATH = "/bucket/key?X-Amz-Signature=$SECRET"

        fun reservation(url: String) =
            """{"signed_id":"signed","attachable_sgid":"sgid","direct_upload":{"url":"$url","headers":{"Content-Type":"application/octet-stream"}}}"""

        fun answer(socket: Socket, status: String, body: String) {
            val bytes = body.encodeToByteArray()
            val out = socket.getOutputStream()
            out.write("HTTP/1.1 $status\r\nContent-Type: application/json\r\nContent-Length: ${bytes.size}\r\nConnection: close\r\n\r\n".encodeToByteArray())
            out.write(bytes)
            out.flush()
        }

        /** The request line and headers, up to the blank line. */
        fun readHead(input: InputStream): List<String> {
            val lines = mutableListOf<String>()
            val line = StringBuilder()
            while (true) {
                val byte = input.read()
                if (byte < 0) throw IOException("closed mid-head")
                if (byte == '\n'.code) {
                    val text = line.toString().trimEnd('\r')
                    line.clear()
                    if (text.isEmpty()) return lines
                    lines += text
                } else {
                    line.append(byte.toChar())
                }
            }
        }

        fun contentLength(head: List<String>): Long =
            head.firstOrNull { it.startsWith("Content-Length:", ignoreCase = true) }?.substringAfter(':')?.trim()?.toLong() ?: 0

        /** Reads a request's head and its whole body. */
        fun readRequest(input: InputStream) {
            input.readNBytes(contentLength(readHead(input)).toInt())
        }
    }
}

/** A server at a raw loopback socket: it accepts every connection and hands it to [handle] on a thread of its own, counting them. */
internal class RawServer(receiveBuffer: Int?, private val handle: (Socket) -> Unit) : AutoCloseable {
    private val server = ServerSocket().apply {
        receiveBuffer?.let { receiveBufferSize = it }
        bind(InetSocketAddress("127.0.0.1", 0))
    }
    private val sockets = CopyOnWriteArrayList<Socket>()
    val accepted = AtomicInteger()
    val port: Int get() = server.localPort

    init {
        thread(isDaemon = true, name = "raw-server-$port") {
            while (true) {
                val socket = try {
                    server.accept()
                } catch (closed: IOException) {
                    return@thread
                }
                accepted.incrementAndGet()
                sockets += socket
                thread(isDaemon = true) {
                    try {
                        handle(socket)
                    } catch (_: Exception) {
                        // The test has what it needs, or the socket closed under it.
                    }
                }
            }
        }
    }

    fun url(pathAndQuery: String): String = "http://127.0.0.1:$port$pathAndQuery"

    override fun close() {
        server.close()
        sockets.forEach { runCatching { it.close() } }
    }
}
