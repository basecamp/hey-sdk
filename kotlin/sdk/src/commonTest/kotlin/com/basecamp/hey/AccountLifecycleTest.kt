package com.basecamp.hey

import com.basecamp.hey.generated.accounts
import com.basecamp.hey.generated.devices
import com.basecamp.hey.generated.models.AccountExportStatus
import com.basecamp.hey.generated.models.AccountFamilyRole
import com.basecamp.hey.generated.models.AppStore
import com.basecamp.hey.generated.models.CreateAccountDeletionRequestContent
import com.basecamp.hey.generated.models.CreateAccountExportRequestContent
import com.basecamp.hey.generated.models.CreateAccountFamilyInvitationAcceptanceRequestContent
import com.basecamp.hey.generated.models.CreateDevicePayload
import com.basecamp.hey.generated.models.CreateDeviceRequestContent
import com.basecamp.hey.generated.models.UpdateDevicePayload
import com.basecamp.hey.generated.models.UpdateDeviceRequestContent
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

class AccountLifecycleTest {
    @Test
    fun paidStatusKeepsItsNullsAndReadsTheFamilyRole() = runTest {
        val hey = mockHey(ok(PAID_STATUS))
        val status = hey.client().accounts.getPaidStatus(7)
        assertEquals("/accounts/7/paid_status.json", hey.requests.single().path)
        assertEquals("apple", status.billedBy)
        assertEquals("2027-01-01", status.paidUntil.toString())
        assertNull(status.storeRetryingUntil)
        assertNull(status.storeToken)
        assertEquals(AccountFamilyRole.ORGANIZER, status.family)
    }

    @Test
    fun exportsAreListedStartedOnceAndRefusedWhileOneRuns() = runTest {
        val hey = mockHey(
            ok(EXPORTS),
            status(201, """{"export":{"id":4,"kind":"contacts","status":"pending","created_at":"2026-12-11T09:00:00Z"}}"""),
            status(409, """{"error":"There’s already a contacts export in progress."}"""),
        )
        val client = hey.client()
        val list = client.accounts.listExports(7)
        assertEquals(AccountExportStatus.PROCESSING, list.exports.single().status)

        val created = client.accounts.createExport(7, CreateAccountExportRequestContent(kind = "contacts"))
        assertEquals(4L, created.export.id)
        assertEquals("""{"kind":"contacts"}""", hey.requests[1].body)

        assertFailsWith<HeyException.Conflict> {
            client.accounts.createExport(7, CreateAccountExportRequestContent(kind = "contacts"))
        }
        assertEquals(3, hey.requests.size, "a refused export is not sent again")
    }

    @Test
    fun anExpiredDownloadIsHeysGone() = runTest {
        val hey = mockHey(ok("""{"url":"https://storage.example/export.zip?sig=abc"}"""), status(410, """{"error":"expired"}"""))
        val client = hey.client()
        assertEquals("https://storage.example/export.zip?sig=abc", client.accounts.getExportDownload(7, 3).url.expose())
        assertEquals("/accounts/7/exports/3/download.json", hey.requests.first().path)
        assertEquals(410, assertFailsWith<HeyException> { client.accounts.getExportDownload(7, 3) }.httpStatus)
        assertEquals(2, hey.requests.size)
    }

    @Test
    fun aFamilyInvitationIsReadAndAcceptedByItsId() = runTest {
        val hey = mockHey(
            ok("""{"id":12,"organizer":{"name":"Jo","email_address":"jo@hey.com"},"will_stop_paying":true,"renewing_store":null}"""),
            status(204),
            status(409, """{"error":"invitation_id"}"""),
        )
        val client = hey.client()
        val invitation = client.accounts.getFamilyInvitation(7)
        assertEquals("/accounts/7/family_invitation_acceptances/new.json", hey.requests.first().path)
        assertEquals("Jo", invitation.organizer.name)
        assertNull(invitation.renewingStore)

        client.accounts.createFamilyInvitationAcceptance(7, CreateAccountFamilyInvitationAcceptanceRequestContent(invitationId = invitation.id))
        assertEquals("/accounts/7/family_invitation_acceptances.json", hey.requests[1].path)
        assertEquals("""{"invitation_id":12}""", hey.requests[1].body)
        assertFailsWith<HeyException.Conflict> {
            client.accounts.createFamilyInvitationAcceptance(7, CreateAccountFamilyInvitationAcceptanceRequestContent(invitationId = 12))
        }
        assertEquals(3, hey.requests.size)
    }

    @Test
    fun aRenewingStoreIsAnEnum() = runTest {
        val hey = mockHey(ok("""{"id":12,"organizer":{"name":"Jo","email_address":"jo@hey.com"},"will_stop_paying":false,"renewing_store":"google"}"""))
        assertEquals(AppStore.GOOGLE, hey.client().accounts.getFamilyInvitation(7).renewingStore)
    }

    @Test
    fun aClosedAccountIsReadAndDeletedWithItsPhrase() = runTest {
        val hey = mockHey(ok(CLOSED), status(204))
        val client = hey.client()
        val closed = client.accounts.getClosed(7)
        assertEquals("2027-01-10", closed.deletedBy.toString())
        assertEquals(true, closed.canDelete)

        client.accounts.createDeletion(7, CreateAccountDeletionRequestContent(confirmationPhrase = "DELETE"))
        val request = hey.requests[1]
        assertEquals("POST", request.method)
        assertEquals("/accounts/7/deletion.json", request.path)
        assertEquals("""{"confirmation_phrase":"DELETE"}""", request.body)
    }

    @Test
    fun aDeviceIsRegisteredRevisedAndRemoved() = runTest {
        val hey = mockHey(ok(DEVICE), status(204), status(204))
        val client = hey.client()
        val device = client.devices.create(CreateDeviceRequestContent(CreateDevicePayload(token = "abc123", platform = "ios", app = "email")))
        assertEquals(5L, device.id)
        assertEquals("email", device.app)
        assertNull(device.name)
        assertEquals("""{"device":{"token":"abc123","platform":"ios","app":"email"}}""", hey.requests[0].body)

        client.devices.update("abc123", UpdateDeviceRequestContent(UpdateDevicePayload(token = "def456")))
        client.devices.destroy("def456")
        assertEquals(
            listOf("POST /devices.json", "PATCH /devices/abc123.json", "DELETE /devices/def456.json"),
            hey.requests.map { "${it.method} ${it.path}" },
        )
        assertEquals("""{"device":{"token":"def456"}}""", hey.requests[1].body)
    }

    @Test
    fun aDeviceWriteIsNotSentAgainAfterA503() = runTest {
        val hey = mockHey(status(503), ok(DEVICE))
        assertFailsWith<HeyException> {
            hey.client().devices.create(CreateDeviceRequestContent(CreateDevicePayload(token = "abc123", platform = "ios")))
        }
        assertEquals(1, hey.requests.size)
    }

    private companion object {
        const val PAID_STATUS = """{"billed_by":"apple","paid_until":"2027-01-01","store_retrying_until":null,"second_store_subscription":false,"family":"organizer","store_token":null}"""
        const val EXPORTS = """{"exports":[{"id":3,"kind":"emails","status":"processing","created_at":"2026-12-10T09:00:00Z"}],"exporting":["emails"],"domains":false}"""
        const val CLOSED = """{"purpose":"home","domain":null,"purged":false,"marked_for_full_deletion":false,"deleted_by":"2027-01-10","backups_deleted_by":"2027-02-09","owner":true,"can_delete":true,"allow_outbound_forwarding":false,"urls":{"reopening":"https://app.hey.com/accounts/7/reopening/new","forwarding":"https://app.hey.com/my/accounts/7/forwardings/outbound"}}"""
        const val DEVICE = """{"id":5,"session_id":9,"identity_id":1,"name":null,"platform":"ios","token":"abc123","silent":false,"app":"email","created_at":"2026-12-11T09:00:00Z","updated_at":"2026-12-11T09:00:00Z"}"""
    }
}
