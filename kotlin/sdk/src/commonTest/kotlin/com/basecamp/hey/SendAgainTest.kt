package com.basecamp.hey

import com.basecamp.hey.generated.entries
import com.basecamp.hey.services.SentAgain
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

/** Send it again, answered as what the press did. */
class SendAgainTest {
    @Test
    fun sendItAgainPostsToTheGiveUpNotesRedeliveryAndA204IsPressed() = runTest {
        val hey = mockHey(status(204))
        val log = OperationLog()

        val sentAgain = hey.client { hooks = log }.entries.sendAgain(600)

        assertEquals(SentAgain.PRESSED, sentAgain)
        val request = hey.requests.single()
        assertEquals("POST", request.method)
        assertEquals("/entries/600/redelivery.json", request.path, "the note's id, on its redelivery")
        assertEquals(listOf("Entries.SendEntryAgain:entry:true:600"), log.started)
        assertEquals(listOf("Entries.SendEntryAgain:null"), log.ended)
    }

    @Test
    fun sendItAgainAnswersA422AsRefusedAndA404AsNoSuchMessageWithoutThrowing() = runTest {
        val hey = mockHey(status(422), status(404, """{"status":404,"error":"Not Found"}"""))
        val log = OperationLog()
        val client = hey.client { hooks = log }

        assertEquals(SentAgain.REFUSED, client.entries.sendAgain(600))
        assertEquals(SentAgain.NO_SUCH_MESSAGE, client.entries.sendAgain(601))

        assertEquals(2, hey.requests.size)
        assertEquals("/entries/601/redelivery.json", hey.requests[1].path)
        assertEquals(
            listOf("Entries.SendEntryAgain:null", "Entries.SendEntryAgain:null"),
            log.ended,
            "an answer the caller is handed is no failure for the hooks either",
        )
    }

    @Test
    fun sendItAgainIsSentOnceAndAnyOtherFailureThrows() = runTest {
        val hey = mockHey(status(503), status(204))
        val log = OperationLog()

        val error = assertFailsWith<HeyException.Api> {
            hey.client {
                hooks = log
                maxRetries = 3
            }.entries.sendAgain(600)
        }

        assertEquals(503, error.httpStatus)
        assertEquals(1, hey.requests.size, "a press that may have gone through is not pressed again")
        assertEquals(listOf("Entries.SendEntryAgain:api_error"), log.ended)
    }
}
