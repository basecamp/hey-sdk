package com.basecamp.hey

import com.basecamp.hey.generated.messages
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

class MessagesAttachmentsTest {
    @Test
    fun aMessageListsItsAttachmentsByPosition() = runTest {
        val hey = mockHey(
            ok(
                """[{"attachment":1,"filename":"invoice.pdf","content_type":"application/pdf","byte_size":52000},""" +
                    """{"attachment":2,"filename":"notes.txt","content_type":"text/plain","byte_size":300}]""",
            ),
        )
        val attachments = hey.client().messages.listAttachments(42)
        assertEquals(listOf(1 to "invoice.pdf", 2 to "notes.txt"), attachments.map { it.attachment to it.filename })
        assertEquals("/messages/42/attachments.json", hey.requests.single().path)
    }

    @Test
    fun anAttachmentIsDescribedByItsPositionUnderItsMessage() = runTest {
        val hey = mockHey(
            ok(
                """{"filename":"notes.txt","content_type":"text/plain","byte_size":300000,""" +
                    """"page_count":null,"text":"Hello","text_truncated":true}""",
            ),
        )
        val log = OperationLog()
        val attachment = hey.client { hooks = log }.messages.getAttachment(42, 2)
        assertEquals("notes.txt", attachment.filename)
        assertEquals("text/plain", attachment.contentType)
        assertEquals(300000L, attachment.byteSize)
        assertNull(attachment.pageCount)
        assertEquals("Hello", attachment.text)
        assertEquals(true, attachment.textTruncated)
        val request = hey.requests.single()
        assertEquals("GET", request.method)
        assertEquals("/messages/42/attachments/2.json", request.path)
        assertEquals(listOf("Messages.GetMessageAttachment:attachment:false:2"), log.started)
    }

    @Test
    fun aPdfAttachmentCountsItsPages() = runTest {
        val hey = mockHey(
            ok("""{"filename":"invoice.pdf","content_type":"application/pdf","byte_size":52000,"page_count":3}"""),
        )
        val attachment = hey.client().messages.getAttachment(42, 1)
        assertEquals(3, attachment.pageCount)
        assertNull(attachment.text)
        assertNull(attachment.textTruncated)
    }

    @Test
    fun aPageIsRenderedAsABase64Jpeg() = runTest {
        val hey = mockHey(ok("""{"page":2,"page_count":3,"content_type":"image/jpeg","image":"/9j/4AAQSkZJRg=="}"""))
        val log = OperationLog()
        val page = hey.client { hooks = log }.messages.getAttachmentPage(42, 1, 2)
        assertEquals(2, page.page)
        assertEquals(3, page.pageCount)
        assertEquals("image/jpeg", page.contentType)
        assertEquals("/9j/4AAQSkZJRg==", page.image)
        assertEquals("/messages/42/attachments/1/pages/2.json", hey.requests.single().path)
        assertEquals(listOf("Messages.GetMessageAttachmentPage:attachment_page:false:2"), log.started)
    }

    @Test
    fun aPageHeyCannotRenderSaysWhy() = runTest {
        val hey = mockHey(status(422, """{"error":"password_protected"}"""))
        val error = assertFailsWith<HeyException.Validation> { hey.client().messages.getAttachmentPage(42, 1, 1) }
        assertEquals(listOf("password_protected"), error.fieldErrors.map { it.message })
    }

    @Test
    fun anAttachmentOfAMessageInSpamIsForbidden() = runTest {
        val hey = mockHey(status(403, """{"error":"spam"}"""))
        assertFailsWith<HeyException.Forbidden> { hey.client().messages.getAttachment(42, 1) }
    }

    @Test
    fun anAttachmentNotOnTheMessageIsNotFound() = runTest {
        val hey = mockHey(status(404))
        assertFailsWith<HeyException.NotFound> { hey.client().messages.getAttachmentPage(42, 1, 9) }
    }
}
