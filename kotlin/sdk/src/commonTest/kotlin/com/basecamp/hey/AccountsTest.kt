package com.basecamp.hey

import com.basecamp.hey.generated.accounts
import com.basecamp.hey.generated.identity
import com.basecamp.hey.generated.models.BillingState
import com.basecamp.hey.generated.models.CreateSudoSessionRequestContent
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

class AccountsTest {
    @Test
    fun getBillingReadsThePlanItsPricesAndItsInvoices() = runTest {
        val hey = mockHey(ok(BILLING))
        val billing = hey.client().accounts.getBilling(7)
        assertEquals("/accounts/7/billing.json", hey.requests.single().path)
        assertEquals(BillingState.PAID, billing.state)
        assertEquals(99.5, billing.price)
        assertEquals(12.0, billing.subscription?.price)
        assertEquals("2027-01-01", billing.renewsOn.toString())
        assertNull(billing.creditCard)
        assertEquals(42L, billing.invoices.single().id)
    }

    @Test
    fun invoiceAddressIsRead() = runTest {
        val hey = mockHey(ok("""{"url":"https://queenbee.example.com/i"}"""))
        assertEquals("https://queenbee.example.com/i", hey.client().accounts.getInvoice(7, 42).url.expose())
        assertEquals("/accounts/7/invoices/42.json", hey.requests.single().path)
    }

    @Test
    fun sudoIsEnteredWithThePasswordOnceAndNeverRetried() = runTest {
        val hey = mockHey(status(204), status(429, """{"error":"rate_limited"}"""))
        val client = hey.client()
        client.identity.createSudoSession(CreateSudoSessionRequestContent(SensitiveString("secret123456")))
        assertEquals("/sessions/sudo.json", hey.requests.single().path)
        assertEquals("""{"password":"secret123456"}""", hey.requests.single().body)

        assertFailsWith<HeyException.RateLimit> {
            client.identity.createSudoSession(CreateSudoSessionRequestContent(SensitiveString("wrong")))
        }
        assertEquals(2, hey.requests.size)
    }

    @Test
    fun aRefusalForWantOfSudoIsToldApartFromAnyOther() = runTest {
        val hey = mockHey(
            status(403, """{"error":"sudo_required","sudo_url":"https://app.hey.com/sessions/sudo/new"}"""),
            status(403, """{"error":"sudo_required"}"""),
            status(403, """{"error":"Forbidden"}"""),
        )
        val client = hey.client()
        assertEquals("sudo_required", assertFailsWith<HeyException.SudoRequired> { client.accounts.getBilling(7) }.code)
        assertEquals("sudo_required", assertFailsWith<HeyException.SudoRequired> { client.accounts.createCancellation(7) }.code)
        val owner = assertFailsWith<HeyException.Forbidden> { client.accounts.getBilling(7) }
        assertEquals(false, owner is HeyException.SudoRequired, "the owner's refusal is not a want of sudo")
        assertEquals(3, hey.requests.size, "a refusal is never sent again")
    }

    @Test
    fun closingTheAccountPostsOnceAndAnswersNothing() = runTest {
        val hey = mockHey(status(204))
        hey.client().accounts.createCancellation(7)
        val request = hey.requests.single()
        assertEquals("POST", request.method)
        assertEquals("/accounts/7/cancellation.json", request.path)
    }

    private companion object {
        const val BILLING = """{"account":{"id":7,"name":"Basecamp","purpose":"domains"},"state":"paid","subscription":{"name":"HEY for Domains","price":12,"frequency":"monthly","duration":"month","free":false,"premium":false},"price":99.5,"users_count":3,"renews_on":"2027-01-01","credit_card":null,"family":{"organizer":false,"can_switch":false,"organizing_account":null},"close":"renewal","invoices":[{"id":42,"created_on":"2026-10-01"}],"urls":{"credit_card":"https://app.hey.com/c","renewal":"https://app.hey.com/r","families":"https://app.hey.com/f","family_membership":null}}"""
    }
}
