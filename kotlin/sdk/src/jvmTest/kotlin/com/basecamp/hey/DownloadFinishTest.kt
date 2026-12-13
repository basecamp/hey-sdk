package com.basecamp.hey

import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import io.ktor.utils.io.ByteReadChannel
import java.nio.file.Files
import java.util.concurrent.CountDownLatch
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import kotlin.coroutines.CoroutineContext
import kotlin.io.path.listDirectoryEntries
import kotlin.io.path.name
import kotlin.io.path.readBytes
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertTrue
import kotlin.time.TimeSource
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.Runnable
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.io.files.Path

/**
 * The move that puts a finished download in place, against a cancel that lands while the move's
 * result is on its way back to the caller: the file is in place by then, so the download is done.
 */
class DownloadFinishTest {
    private val folder = Files.createTempDirectory("hey-download-finish")

    @AfterTest
    fun cleanUp() {
        folder.toFile().deleteRecursively()
    }

    /** A dispatcher the test runs by hand, one task at a time, so it decides when the caller resumes. */
    private class Gate : CoroutineDispatcher() {
        val tasks = LinkedBlockingQueue<Runnable>()

        override fun dispatch(context: CoroutineContext, block: Runnable) {
            tasks.put(block)
        }

        fun runNext() = checkNotNull(tasks.poll(5, TimeUnit.SECONDS)) { "nothing was handed to the caller's dispatcher" }.run()
    }

    @Test
    fun aCancelThatLandsAfterTheMoveLeavesTheDownloadDone() {
        val bytes = ByteArray(4096) { it.toByte() }
        val to = folder.resolve("video.mov")
        val caller = Job()
        val cancelled = CountDownLatch(1)
        // The I/O dispatcher runs the move, then cancels the caller before the test lets it resume.
        val io = object : CoroutineDispatcher() {
            override fun dispatch(context: CoroutineContext, block: Runnable) {
                Dispatchers.Default.dispatch(context, Runnable {
                    block.run()
                    if (Files.exists(to)) {
                        caller.cancel()
                        cancelled.countDown()
                    }
                })
            }
        }
        val sink = DownloadSink(Path(to.toString()), {}, limit = null, TimeSource.Monotonic, io)
        val headers = headersOf(HttpHeaders.ContentLength, bytes.size.toString())
        runBlocking(Dispatchers.Default) { sink.receive(ByteReadChannel(bytes), HttpStatusCode.OK.value, headers) }

        val gate = Gate()
        var finished: Result<Long>? = null
        // The answer is caught inside the coroutine: the coroutine's own job ends cancelled either way.
        CoroutineScope(gate + caller).launch { finished = runCatching { sink.finish() } }
        gate.runNext() // up to the move, which goes to the I/O dispatcher
        assertTrue(cancelled.await(5, TimeUnit.SECONDS), "the move ran, and the caller was cancelled after it")
        gate.runNext() // the move's result, handed back to a cancelled caller

        assertEquals(Result.success(bytes.size.toLong()), finished, "a download whose file is in place is not reported cancelled")
        assertContentEquals(bytes, to.readBytes())
        assertEquals(listOf("video.mov"), folder.listDirectoryEntries().map { it.name }, "and nothing is left beside it")
    }

    @Test
    fun aCancelWhileTheMoveWaitsInTheIoQueueLeavesTheTargetAsItWas() {
        val bytes = ByteArray(4096) { it.toByte() }
        val to = folder.resolve("video.mov")
        Files.write(to, byteArrayOf(1, 2, 3))
        val caller = Job()
        // The I/O dispatcher holds what it is handed until the test runs it.
        val io = Gate()
        val sink = DownloadSink(Path(to.toString()), {}, limit = null, TimeSource.Monotonic, io)
        val headers = headersOf(HttpHeaders.ContentLength, bytes.size.toString())
        val receiving = CoroutineScope(Dispatchers.Default).launch { sink.receive(ByteReadChannel(bytes), HttpStatusCode.OK.value, headers) }
        // receive does its own file work on the I/O dispatcher too: run it through.
        while (!receiving.isCompleted) io.tasks.poll(10, TimeUnit.MILLISECONDS)?.run()

        val gate = Gate()
        var finished: Result<Long>? = null
        CoroutineScope(gate + caller).launch { finished = runCatching { sink.finish() } }
        gate.runNext() // up to the move, which waits in the I/O dispatcher's queue
        caller.cancel()
        io.runNext() // the move, dequeued after the cancel
        gate.runNext() // its answer, back on the caller's dispatcher

        assertTrue(finished?.exceptionOrNull() is kotlinx.coroutines.CancellationException, "the download is cancelled: $finished")
        assertContentEquals(byteArrayOf(1, 2, 3), to.readBytes(), "and the file that was there is left as it was")
    }
}
