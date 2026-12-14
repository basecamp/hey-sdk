package com.basecamp.hey

import com.basecamp.hey.generated.contacts
import com.basecamp.hey.generated.services.GetScreenedOutTopicsOptions
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class ScreenedOutTest {
    private val firstPage = """{"title":"Screened Out","topics":[{"id":981,"name":"Quarterly planning"}]}"""

    @Test
    fun screenedOutIsReadAPageAtATimeWithItsTotal() = runTest {
        val hey = mockHey(
            ok(firstPage, mapOf("Link" to "</contacts/denied.json?page=2%3Aafter-981>; rel=\"next\"", "X-Total-Count" to "47")),
            ok("""{"title":"Screened Out","topics":[]}""", mapOf("X-Total-Count" to "47")),
        )
        val client = hey.client()

        val first = client.contacts.getScreenedOutTopics()
        assertEquals("GET", hey.requests[0].method)
        assertEquals("/contacts/denied.json", hey.requests[0].path)
        assertEquals("Screened Out", first.value.title)
        assertEquals(listOf(981L), first.value.topics!!.map { it.id })
        assertEquals("2:after-981", first.nextPage)
        assertEquals(47L, first.totalCount)

        val last = client.contacts.getScreenedOutTopics(GetScreenedOutTopicsOptions(page = first.nextPage))
        assertEquals("2:after-981", hey.requests[1].query("page"))
        assertEquals(emptyList(), last.value.topics)
        assertNull(last.nextPage)
    }

    @Test
    fun erasingScreenedOutIsOneDeleteHeyAnswersWithNoContent() = runTest {
        val hey = mockHey(status(204))
        hey.client().contacts.eraseScreenedOut()
        assertEquals("DELETE", hey.requests[0].method)
        assertEquals("/contacts/denied.json", hey.requests[0].path)
    }
}
