package com.basecamp.hey

import com.basecamp.hey.generated.messages
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

// A made-up signed id in the shape ActiveStorage's url-safe verifier writes.
private const val SIGNED_ID = "eyJfcmFpbHMiOnsiZGF0YSI6NDIsInB1ciI6ImJsb2JfaWQifX0--0123456789abcdef"

class MessagesAttachmentsTest {
    @Test
    fun anAttachmentIsDescribedByItsSignedIdUnderItsMessage() = runTest {
        val hey = mockHey(
            ok(
                """{"filename":"notes.txt","content_type":"text/plain","byte_size":300000,""" +
                    """"page_count":null,"text":"Hello","text_truncated":true}""",
            ),
        )
        val log = OperationLog()
        val attachment = hey.client { hooks = log }.messages.getAttachment(42, SIGNED_ID)
        assertEquals("notes.txt", attachment.filename)
        assertEquals("text/plain", attachment.contentType)
        assertEquals(300000L, attachment.byteSize)
        assertNull(attachment.pageCount)
        assertEquals("Hello", attachment.text)
        assertEquals(true, attachment.textTruncated)
        val request = hey.requests.single()
        assertEquals("GET", request.method)
        assertEquals("/messages/42/attachments/$SIGNED_ID.json", request.path)
        assertEquals(listOf("Messages.GetMessageAttachment:message:false:42"), log.started)
    }

    @Test
    fun aPdfAttachmentCountsItsPages() = runTest {
        val hey = mockHey(
            ok("""{"filename":"invoice.pdf","content_type":"application/pdf","byte_size":52000,"page_count":3}"""),
        )
        val attachment = hey.client().messages.getAttachment(42, SIGNED_ID)
        assertEquals(3, attachment.pageCount)
        assertNull(attachment.text)
        assertNull(attachment.textTruncated)
    }

    @Test
    fun aPageIsRenderedAsABase64Jpeg() = runTest {
        val hey = mockHey(ok("""{"page":2,"page_count":3,"content_type":"image/jpeg","image":"/9j/4AAQSkZJRg=="}"""))
        val log = OperationLog()
        val page = hey.client { hooks = log }.messages.getAttachmentPage(42, SIGNED_ID, 2)
        assertEquals(2, page.page)
        assertEquals(3, page.pageCount)
        assertEquals("image/jpeg", page.contentType)
        assertEquals("/9j/4AAQSkZJRg==", page.image)
        assertEquals("/messages/42/attachments/$SIGNED_ID/pages/2.json", hey.requests.single().path)
        assertEquals(listOf("Messages.GetMessageAttachmentPage:attachment_page:false:2"), log.started)
    }

    @Test
    fun aPageHeyCannotRenderSaysWhy() = runTest {
        val hey = mockHey(status(422, """{"error":"password_protected"}"""))
        val error = assertFailsWith<HeyException.Validation> { hey.client().messages.getAttachmentPage(42, SIGNED_ID, 1) }
        assertEquals(listOf("password_protected"), error.fieldErrors.map { it.message })
    }

    @Test
    fun anAttachmentOfAMessageInSpamIsForbidden() = runTest {
        val hey = mockHey(status(403, """{"error":"spam"}"""))
        assertFailsWith<HeyException.Forbidden> { hey.client().messages.getAttachment(42, SIGNED_ID) }
    }

    @Test
    fun anAttachmentNotOnTheMessageIsNotFound() = runTest {
        val hey = mockHey(status(404))
        assertFailsWith<HeyException.NotFound> { hey.client().messages.getAttachmentPage(42, SIGNED_ID, 9) }
    }
}
