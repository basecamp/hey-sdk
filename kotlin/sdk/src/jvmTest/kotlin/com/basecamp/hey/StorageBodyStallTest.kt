package com.basecamp.hey

import io.ktor.http.ContentType
import kotlinx.coroutines.runBlocking
import kotlinx.io.files.Path
import java.nio.file.Files
import kotlin.concurrent.thread
import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue
import kotlin.time.Duration.Companion.seconds
import kotlin.time.measureTime

/**
 * The storage body against a file read the disk stalls (StorageHop.kt). The hop's end cancels
 * the body from another thread — a timeout, or the caller cancelling — and must not wait on
 * the read, nor close the file under it. A named pipe with no writer stands in for the disk:
 * opening it blocks until one comes.
 */
class StorageBodyStallTest {
    @Test
    fun aCancelDuringAStalledFileReadReturnsAtOnceAndLeavesTheFileToTheReader() {
        val folder = Files.createTempDirectory("hey-storage-stall")
        val pipe = folder.resolve("stalled")
        try {
            check(ProcessBuilder("mkfifo", pipe.toString()).start().waitFor() == 0) { "mkfifo failed" }
            val wire = StorageBody(ContentType.Application.OctetStream, 10, StorageSource.File(Path(pipe.toString()))).readFrom()
            var filled: Boolean? = null
            val reader = thread { filled = runBlocking { wire.awaitContent(1) } }
            // The reader is in the read, held at the pipe's open.
            val deadline = System.nanoTime() + 5.seconds.inWholeNanoseconds
            while (reader.state != Thread.State.RUNNABLE && System.nanoTime() < deadline) Thread.sleep(10)
            Thread.sleep(200)
            assertTrue(reader.isAlive, "the read is under way")

            val took = measureTime { wire.cancel(null) }

            assertTrue(took < 1.seconds, "the cancel waited on the read: $took")
            assertNotNull(wire.closedCause)
            // The disk answers: the reader finishes its read, finds the send cancelled and ends.
            Files.newOutputStream(pipe).use { it.write(ByteArray(10)) }
            reader.join(5.seconds.inWholeMilliseconds)
            assertFalse(reader.isAlive, "the reader ended once its read returned")
            assertFalse(filled ?: true, "a cancelled send has nothing to read")
        } finally {
            Files.deleteIfExists(pipe)
            Files.deleteIfExists(folder)
        }
    }
}
