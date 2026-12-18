package com.basecamp.hey

import com.basecamp.hey.generated.*
import com.basecamp.hey.generated.models.DefaultSenderParams
import com.basecamp.hey.generated.models.UpdateDefaultSenderRequestContent
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

class AccountScopeTest {
    @Test
    fun aScopedClientChecksTheAccountAndFiltersEveryRequest() = runTest {
        val hey = mockHey(ok(IDENTITY), ok("[]", mapOf("Link" to "</boxes.json?page=2>; rel=\"next\"")), ok("[]"))
        val work = hey.client().forAccount(42)
        val page = work.boxes.list()
        work.nextPage(page)

        assertEquals("/identity.json", hey.requests[0].path)
        assertNull(hey.requests[0].query("filtered_account_id"))
        assertEquals("42", hey.requests[1].query("filtered_account_id"))
        assertEquals("42", hey.requests[2].query("filtered_account_id"), "the next page is filtered too")
        assertEquals("2", hey.requests[2].query("page"))
        assertEquals(42L, work.accountId)
    }

    @Test
    fun anAccountTheIdentityCannotReachIsRefused() = runTest {
        val hey = mockHey(ok(IDENTITY), ok(IDENTITY))
        val client = hey.client()
        assertFailsWith<HeyException.NotFound> { client.forAccount(43) }
        assertFailsWith<HeyException.NotFound> { client.forAccount(99) }
        assertFailsWith<HeyException.Usage> { client.forAccount(0) }
    }

    @Test
    fun theDefaultSenderFollowsTheScope() = runTest {
        val hey = mockHey(ok(IDENTITY), ok(IDENTITY), ok(IDENTITY))
        val client = hey.client()
        assertEquals(100L, client.defaultSenderId(), "the identity's default sender")
        assertEquals(100L, client.defaultSenderId(), "read once")
        val work = client.forAccount(42)
        assertEquals(100L, work.defaultSenderId())
        assertEquals(1000L, work.accountUserId())
        assertEquals(2, hey.requests.size)
        assertFailsWith<HeyException.Usage> { client.accountUserId() }
    }

    @Test
    fun changingTheDefaultSenderForgetsTheOneRemembered() = runTest {
        val changed = IDENTITY.replace(""""id":100,"account_id":42,"default":true""", """"id":100,"account_id":42""")
            .replace(""""id":101,"account_id":42""", """"id":101,"account_id":42,"default":true""")
        val hey = mockHey(ok(IDENTITY), ok(IDENTITY), status(204), ok(changed), ok(changed))
        val client = hey.client()
        assertEquals(100L, client.defaultSenderId())
        val work = client.forAccount(42)
        assertEquals(100L, work.defaultSenderId())

        client.identity.updateDefaultSender(UpdateDefaultSenderRequestContent(DefaultSenderParams(contactId = 101)))

        assertEquals(101L, client.defaultSenderId(), "the client that changed it reads it again")
        assertEquals(101L, work.defaultSenderId(), "so does a client derived before the change")
        assertEquals(listOf("/identity.json", "/identity.json", "/identity/default_sender.json", "/identity.json", "/identity.json"), hey.requests.map { it.path })
    }

    @Test
    fun choosingTheLastUsedAddressForgetsTheSenderRemembered() = runTest {
        val hey = mockHey(ok(IDENTITY), status(204), ok(IDENTITY))
        val client = hey.client()
        assertEquals(100L, client.defaultSenderId())

        client.identity.setDefaultSender(null)

        assertEquals(100L, client.defaultSenderId(), "read again after the change, through the same route")
        assertEquals(listOf("/identity.json", "/identity/default_sender.json", "/identity.json"), hey.requests.map { it.path })
    }

    @Test
    fun withoutADefaultSenderTheFirstOneOrThePrimaryContactStandsIn() = runTest {
        val hey = mockHey(ok("""{"id":1,"primary_contact":{"id":9},"senders":[{"id":5},{"id":6}]}"""), ok("""{"id":1,"primary_contact":{"id":9}}"""))
        assertEquals(5L, hey.client().defaultSenderId())
        assertEquals(9L, hey.client().defaultSenderId())
    }

    @Test
    fun aScopedClientSharesTheRootsRenderingVersion() = runTest {
        val hey = mockHey(ok(IDENTITY, mapOf("Hey-Rendering-Version" to "2026-10-08+3")), ok("[]", mapOf("Hey-Rendering-Version" to "2026-11-01+1")))
        val client = hey.client()
        val work = client.forAccount(42)
        assertEquals("2026-10-08+3", work.renderingVersion)

        work.boxes.list()
        assertEquals("2026-11-01+1", client.renderingVersion, "what the scoped client reads, the root reads too")

        work.noteRenderingVersion("2026-12-01+1")
        assertEquals("2026-12-01+1", client.renderingVersion)
    }
}
