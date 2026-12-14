package com.basecamp.hey

import com.basecamp.hey.generated.contacts
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

class ContactImportTest {
    @Test
    fun aScopedClientImportsAVCardAsItsAccountsUser() = runTest {
        val hey = mockHey(ok(IDENTITY), status(303, headers = mapOf("Location" to "/contacts/imports/12/edit")))
        val importId = hey.client().forAccount(42).contacts.createImport("contacts.vcf", "BEGIN:VCARD\nEND:VCARD\n".encodeToByteArray())
        assertEquals(12L, importId)
        assertEquals(true, hey.requests[1].body.contains("name=\"acting_user_id\"\r\n\r\n1000\r\n"), "the import names its account's user")
    }

    @Test
    fun anImportMadeWhileTheLastIsStillReadIsAConflict() = runTest {
        val hey = mockHey(status(302, headers = mapOf("Location" to "/contacts", "X-Request-Id" to "req-import-busy")))
        val error = assertFailsWith<HeyException.Conflict> {
            hey.client().contacts.createImport("contacts.vcf", "BEGIN:VCARD\nEND:VCARD\n".encodeToByteArray())
        }
        assertEquals("req-import-busy", error.requestId)
        assertEquals(1, hey.requests.size)
        assertEquals(false, hey.requests[0].body.contains("acting_user_id"), "unscoped, HEY imports into the first account")
    }
}
