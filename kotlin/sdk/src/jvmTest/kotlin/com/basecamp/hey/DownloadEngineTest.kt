package com.basecamp.hey

import com.basecamp.hey.generated.attachments
import io.ktor.client.engine.cio.CIO
import java.nio.file.Files
import kotlin.io.path.listDirectoryEntries
import kotlin.io.path.name
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.runBlocking
import kotlinx.io.files.Path

/**
 * A download over a real socket, through the engine the JVM client picks for itself (CIO), whose
 * timeouts are the ones a running app has: the request's whole-time bound, and the socket's.
 */
class DownloadEngineTest {
    private val folder = Files.createTempDirectory("hey-download-engine")

    @AfterTest
    fun cleanUp() {
        folder.toFile().deleteRecursively()
    }

    private fun client(base: String, timeoutSeconds: Int = 1) = HeyClient {
        accessToken("test-token")
        baseUrl = base
        timeout = timeoutSeconds.seconds
        enableRetry = false
    }

    // 64 KiB every 40 ms: the 4 MiB take over 2.5 s, past the second the client allows a
    // request, while no read waits more than a few tens of milliseconds.
    @Test
    fun aSlowDownloadRedirectedToStorageOutlivesTheRequestTimeoutOnTheEnginesOwnSockets() {
        val length = 4L shl 20
        // The storage service is another origin, a port of its own, as S3 is to HEY.
        val storage = LocalHttp { _, _, out ->
            out.head("200 OK", "Content-Length" to "$length", "Content-Type" to "video/quicktime")
            out.patternedBody(length, pauseMs = 40)
        }
        val hey = LocalHttp { _, _, out ->
            out.head("302 Found", "Location" to "http://127.0.0.1:${storage.port}/storage/1?signature=s", "Content-Length" to "0")
            out.flush()
        }
        storage.use {
            hey.use {
                val to = folder.resolve("video.mov")
                val heard = mutableListOf<Long>()

                val written = runBlocking {
                    client("http://127.0.0.1:${hey.port}").attachments.download(
                        "/rails/active_storage/blobs/redirect/abc--def/video.mov",
                        Path(to.toString()),
                    ) { heard += it }
                }

                assertEquals(length, written)
                assertTrue(holdsPatterned(to, length), "the file is the body, byte for byte")
                assertEquals(length, heard.last())
                assertEquals(listOf("video.mov"), folder.listDirectoryEntries().map { it.name })
                assertEquals("Bearer test-token", hey.requests.single().second["authorization"])
                assertNull(storage.requests.single().second["authorization"], "the token stays on HEY's own host")
                assertEquals(emptyList(), openUnder(folder) ?: emptyList(), "and no file is left open")
            }
        }
    }

    // A client with no timeout installs no timeout plugin, and CIO then bounds every request by
    // its own requestTimeout (15 s by default; 500 ms here): a download must lift it all the same.
    @Test
    fun aDownloadOnAClientWithNoTimeoutOutlivesTheEnginesOwnRequestTimeout() {
        val length = 2L shl 20
        LocalHttp { _, _, out ->
            out.head("200 OK", "Content-Length" to "$length")
            out.patternedBody(length, pauseMs = 40)
        }.use { server ->
            val to = folder.resolve("video.mov")
            val client = HeyClient {
                accessToken("test-token")
                baseUrl = "http://127.0.0.1:${server.port}"
                timeout = Duration.INFINITE
                enableRetry = false
                engine = CIO.create { requestTimeout = 500 }
            }

            val written = runBlocking { client.attachments.download("/attachments/1/video.mov", Path(to.toString())) }

            assertEquals(length, written)
            assertTrue(holdsPatterned(to, length), "the file is the body, byte for byte")
        }
    }

    @Test
    fun aDownloadThatStallsIsCutOffAndLeavesNothingOpen() {
        LocalHttp { _, _, out ->
            out.head("200 OK", "Content-Length" to "${8L shl 20}")
            out.patternedBody(8L shl 20, stallAfter = 1L shl 20)
        }.use { server ->
            val to = folder.resolve("video.mov")

            val started = System.nanoTime()
            assertFailsWith<HeyException.Network> {
                runBlocking { client("http://127.0.0.1:${server.port}").attachments.download("/attachments/1/video.mov", Path(to.toString())) }
            }
            val took = (System.nanoTime() - started) / 1_000_000

            assertTrue(took < 5_000, "cut off within a few seconds of going quiet, not left hanging: $took ms")
            assertEquals(emptyList(), folder.listDirectoryEntries().map { it.name }, "nothing written part way is left")
            assertEquals(emptyList(), openUnder(folder) ?: emptyList(), "and no file is left open")
        }
    }
}
