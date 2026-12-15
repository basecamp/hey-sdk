package com.basecamp.hey

import com.basecamp.hey.generated.attachments
import kotlin.random.Random
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertTrue
import kotlinx.coroutines.test.runTest
import kotlinx.io.buffered
import kotlinx.io.files.Path
import kotlinx.io.files.SystemFileSystem
import kotlinx.io.files.SystemTemporaryDirectory
import kotlinx.io.writeString
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

/** An attachment uploaded from a file on disk, read a piece at a time rather than held. */
class AttachmentFileTest {
    private val folder = Path(SystemTemporaryDirectory, "hey-attachment-${Random.nextLong()}")

    @AfterTest
    fun deleteTheFolder() {
        if (SystemFileSystem.exists(folder)) SystemFileSystem.list(folder).forEach(SystemFileSystem::delete)
        SystemFileSystem.delete(folder, mustExist = false)
    }

    private fun file(text: String): Path {
        SystemFileSystem.createDirectories(folder)
        val path = Path(folder, "report.pdf")
        SystemFileSystem.sink(path).buffered().use { it.writeString(text) }
        return path
    }

    private fun directUpload(url: String) =
        """{"signed_id":"signed-123","attachable_sgid":"sgid-456","direct_upload":{"url":"$url","headers":{"Content-Type":"application/pdf","Content-MD5":"XUFAKrxLKna5cZ2REBfFkg=="}}}"""

    @Test
    fun aFileIsReservedWithItsLengthAndChecksumAndPutAsItIsRead() = runTest {
        val hey = mockHey(ok(directUpload("https://storage.example.com/blobs/abc?signature=secret")), ok(""))

        val upload = hey.client().attachments.upload("report.pdf", "application/pdf", file("hello"))

        assertEquals("signed-123", upload.signedId)
        val blob = Json.parseToJsonElement(hey.requests[0].body).jsonObject.getValue("blob").jsonObject
        assertEquals(5L, blob.getValue("byte_size").jsonPrimitive.content.toLong())
        assertEquals("XUFAKrxLKna5cZ2REBfFkg==", blob.getValue("checksum").jsonPrimitive.content, "the MD5 of the file, read in pieces")
        val put = hey.requests[1]
        assertEquals("PUT", put.method)
        assertEquals("hello", put.body)
        assertTrue(put.streamed, "the file goes as it is read, never held whole")
        assertEquals("application/pdf", put.header("Content-Type"))
        assertEquals("XUFAKrxLKna5cZ2REBfFkg==", put.header("Content-MD5"))
    }

    // The storage put follows no redirect, on its own host or another: the signed URL HEY named
    // is the one place the file goes. The 3xx is an error carrying its status, and the file is
    // sent once.
    @Test
    fun aStorageRedirectIsAnErrorAndTheFileIsNotSentAgain() = runTest {
        for (code in listOf(301, 302, 303, 307, 308)) {
            for (location in listOf("https://storage.example.com/blobs/abc-moved?signature=secret2", "https://elsewhere.example.com/blobs/abc")) {
                val hey = mockHey(
                    ok(directUpload("https://storage.example.com/blobs/abc?signature=secret")),
                    status(code, headers = mapOf("Location" to location)),
                    ok(""),
                )

                val error = assertFailsWith<HeyException.Api>("$code to $location") {
                    hey.client().attachments.upload("report.pdf", "application/pdf", file("hello"))
                }

                assertEquals(code, error.httpStatus)
                assertEquals(false, error.retryable)
                assertFalse(error.message!!.contains("secret"), "the error names nothing of the Location: ${error.message}")
                assertEquals(listOf("POST", "PUT"), hey.requests.map { it.method }, "$code to $location: nothing goes where it points")
            }
        }
    }

    // Changes the file at [path] as the storage put starts, after its length and checksum were
    // taken, and keeps how the operation ended for the hooks.
    private class Changing(private val path: Path, private val change: (Path) -> Unit) : HeyHooks {
        var ended: Throwable? = null

        override fun onRequestStart(info: RequestInfo) {
            if (info.method == "PUT") change(path)
        }

        override fun onOperationEnd(info: OperationInfo, result: OperationResult) {
            ended = result.error
        }
    }

    @Test
    fun aFileThatGrewAfterItsChecksumFailsAndSendsNoMoreThanItsLength() = runTest {
        val hey = mockHey(ok(directUpload("https://storage.example.com/blobs/abc")), ok(""))
        val report = file("hello")
        val grows = Changing(report) { SystemFileSystem.sink(it, append = true).buffered().use { sink -> sink.writeString("+++") } }

        val refused = assertFailsWith<HeyException.Usage> {
            hey.client { hooks = grows }.attachments.upload("report.pdf", "application/pdf", report)
        }
        assertEquals("the attachment at $report changed while it was uploaded", refused.message, "a mistake of the caller's, not the network's, which a retry would repeat")
        assertTrue(grows.ended is HeyException.Usage, "the hooks hear the end the caller does")
        assertEquals(1, hey.requests.size, "storage took no body longer than the length HEY reserved")
    }

    @Test
    fun aFileThatShrankAfterItsChecksumFails() = runTest {
        val hey = mockHey(ok(directUpload("https://storage.example.com/blobs/abc")), ok(""))
        val report = file("hello")
        val shrinks = Changing(report) { SystemFileSystem.sink(it).buffered().use { sink -> sink.writeString("hel") } }

        val refused = assertFailsWith<HeyException.Usage> {
            hey.client { hooks = shrinks }.attachments.upload("report.pdf", "application/pdf", report)
        }
        assertEquals("the attachment at $report changed while it was uploaded", refused.message, "a mistake of the caller's, not the network's, which a retry would repeat")
        assertTrue(shrinks.ended is HeyException.Usage, "the hooks hear the end the caller does")
        assertEquals(1, hey.requests.size, "storage took no body shorter than the length HEY reserved")
    }

    @Test
    fun aFileDeletedAfterItsChecksumFailsAsChanged() = runTest {
        val hey = mockHey(ok(directUpload("https://storage.example.com/blobs/abc")), ok(""))
        val report = file("hello")
        val goes = Changing(report) { SystemFileSystem.delete(it) }

        val refused = assertFailsWith<HeyException.Usage> {
            hey.client { hooks = goes }.attachments.upload("report.pdf", "application/pdf", report)
        }
        assertEquals("the attachment at $report changed while it was uploaded", refused.message)
        assertTrue(goes.ended is HeyException.Usage, "the hooks hear the end the caller does")
        assertEquals(1, hey.requests.size, "storage took no body")
    }

    @Test
    fun aFileThatCannotBeReadIsRefusedBeforeHeyIsAsked() = runTest {
        val hey = mockHey(ok(directUpload("https://storage.example.com/blobs/abc")), ok(""))

        assertFailsWith<HeyException.Usage> {
            hey.client().attachments.upload("report.pdf", "application/pdf", Path(folder, "gone.pdf"))
        }
        assertEquals(0, hey.requests.size)
    }
}
