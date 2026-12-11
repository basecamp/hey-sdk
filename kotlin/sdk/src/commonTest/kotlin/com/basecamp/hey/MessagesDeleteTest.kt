package com.basecamp.hey

import com.basecamp.hey.generated.messages
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

class MessagesDeleteTest {
    @Test
    fun deleteTrashesOneEntryWithoutADraftOnlyFilterOrReadBack() = runTest {
        val hey = mockHey(status(204))
        val log = OperationLog()
        hey.client { hooks = log }.messages.delete(42)
        val request = hey.requests.single()
        assertEquals("DELETE", request.method)
        assertEquals("/messages/42.json", request.path)
        assertEquals("application/json", request.header("Accept"))
        assertNull(request.query("status"))
        assertEquals("", request.body)
        assertEquals(listOf("Messages.DeleteMessage:message:true:42"), log.started)
        assertEquals(listOf("Messages.DeleteMessage:null"), log.ended)
    }

    @Test
    fun deleteReportsAnInaccessibleMessage() = runTest {
        val hey = mockHey(status(404))
        assertFailsWith<HeyException.NotFound> { hey.client().messages.delete(42) }
    }
}
