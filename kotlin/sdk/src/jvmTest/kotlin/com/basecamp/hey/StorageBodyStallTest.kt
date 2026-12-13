package com.basecamp.hey

import io.ktor.http.ContentType
import kotlinx.coroutines.runBlocking
import kotlinx.io.files.Path
import java.io.RandomAccessFile
import java.nio.file.Files
import kotlin.concurrent.thread
import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue
import kotlin.test.fail
import kotlin.time.Duration.Companion.seconds

/**
 * The storage body against a file read the disk stalls (StorageHop.kt). The hop's end cancels
 * the body from another thread — a timeout, or the caller cancelling — and must not wait on
 * the read, nor close the file under it. A named pipe with no writer stands in for the disk:
 * opening it for reading blocks until a writer comes. Every wait is bounded and every thread a
 * daemon, so a regression fails the test rather than hang it.
 */
class StorageBodyStallTest {
    @Test
    fun aCancelDuringAStalledFileReadReturnsAtOnceAndLeavesTheFileToTheReader() {
        val folder = Files.createTempDirectory("hey-storage-stall")
        val pipe = folder.resolve("stalled")
        var reader: Thread? = null
        try {
            check(ProcessBuilder("mkfifo", pipe.toString()).start().waitFor() == 0) { "mkfifo failed" }
            val wire = StorageBody(ContentType.Application.OctetStream, 10, StorageSource.File(Path(pipe.toString()))).readFrom()
            var filled: Boolean? = null
            reader = thread(isDaemon = true) { filled = runBlocking { wire.awaitContent(1) } }
            // The reader is in the read once it is held at the pipe's open.
            val deadline = System.nanoTime() + 5.seconds.inWholeNanoseconds
            while (reader.stackTrace.none { it.methodName.startsWith("open") && (it.className.startsWith("java.io.") || it.className.startsWith("sun.nio.")) }) {
                if (System.nanoTime() > deadline) fail("the reader never reached the pipe's open: ${reader.stackTrace.take(8)}")
                Thread.sleep(10)
            }

            val cancel = thread(isDaemon = true) { wire.cancel(null) }
            cancel.join(1.seconds.inWholeMilliseconds)

            assertFalse(cancel.isAlive, "the cancel waited on the read")
            assertNotNull(wire.closedCause)
            assertTrue(reader.isAlive, "the read is still under way")
            // The disk answers: the reader finishes its read, finds the send cancelled and ends.
            release(pipe)
            reader.join(5.seconds.inWholeMilliseconds)
            assertFalse(reader.isAlive, "the reader ended once its read returned")
            assertFalse(filled ?: true, "a cancelled send has nothing to read")
        } finally {
            if (reader?.isAlive == true) release(pipe)
            Files.deleteIfExists(pipe)
            Files.deleteIfExists(folder)
        }
    }

    // Opened read-write, a pipe never waits for a reader (Linux), so this never blocks: a reader
    // held at its open gets the ten bytes and the end of the pipe.
    private fun release(pipe: java.nio.file.Path) {
        RandomAccessFile(pipe.toFile(), "rw").use { it.write(ByteArray(10)) }
    }
}
