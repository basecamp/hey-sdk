package com.basecamp.hey

import com.basecamp.hey.generated.calendarEvents
import com.basecamp.hey.generated.calendars
import com.basecamp.hey.generated.models.EntryIcalEventReply
import com.basecamp.hey.services.entryIcalEventAnswered
import com.basecamp.hey.services.icalFileImported
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** Importing a calendar file and answering or syncing one a message carried: each answer is HEY's redirect, not followed. */
class CalendarFilesTest {
    private val accepted = EntryIcalEventReply(status = "accepted", senderEmailAddress = "jo@example.com", calendarId = 5)

    @Test
    fun anImportIsTheRedirectToTheCalendarsWeeksNotFollowed() = runTest {
        for (location in listOf("/calendar/weeks", "https://app.hey.com/calendar/weeks")) {
            val hey = mockHey(status(302, headers = mapOf("Location" to location)), ok())
            val log = OperationLog()
            hey.client { hooks = log; maxRetries = 3 }.calendars.importIcalFile("signed-id", 5)
            val request = hey.requests.single()
            assertEquals("POST", request.method)
            assertEquals("/calendar/ical/file_uploads.json", request.path)
            assertEquals(
                Json.parseToJsonElement("""{"calendar_ical_upload_file":{"ical_file":"signed-id","destination_calendar_id":5}}"""),
                Json.parseToJsonElement(request.body),
            )
            assertEquals(listOf("Calendars.CreateIcalFileUpload:null"), log.ended, location)
        }
    }

    @Test
    fun aReplyAndASyncAreTheRedirectToTheCalendarFileNotFollowed() = runTest {
        val reply = mockHey(status(302, headers = mapOf("Location" to "/entries/7/ical_events/31")), ok())
        reply.client { maxRetries = 3 }.calendarEvents.replyToEntryIcalEvent(7, 31, accepted)
        val sent = reply.requests.single()
        assertEquals("/entries/7/ical_events/31/outbound_replies.json", sent.path)
        assertEquals(
            Json.parseToJsonElement("""{"calendar_event_outbound_reply":{"status":"accepted","sender_email_address":"jo@example.com","calendar_id":5}}"""),
            Json.parseToJsonElement(sent.body),
        )

        val sync = mockHey(status(303, headers = mapOf("Location" to "https://app.hey.com/entries/7/ical_events/31")), ok())
        sync.client { maxRetries = 3 }.calendarEvents.syncEntryIcalEvent(7, 31, 5)
        val synced = sync.requests.single()
        assertEquals("/entries/7/ical_events/31/sync.json", synced.path)
        assertEquals("5", synced.query("calendar_id"))

        val bare = mockHey(status(302, headers = mapOf("Location" to "/entries/7/ical_events/31")), ok())
        bare.client().calendarEvents.syncEntryIcalEvent(7, 31)
        assertNull(bare.requests.single().query("calendar_id"))
    }

    @Test
    fun aCalendarWriteRedirectedAnywhereElseDidNothing() = runTest {
        for ((location, says) in listOf(
            "/accounts/5/family_reactivations/new" to "family organizer",
            "/entries/8/ical_events/31" to "is known to be",
            "/calendar/weeks/2026-12-07" to "is known to be",
        )) {
            val writes: List<suspend (HeyClient) -> Unit> = listOf(
                { it.calendars.importIcalFile("signed-id", 5) },
                { it.calendarEvents.replyToEntryIcalEvent(7, 31, accepted) },
                { it.calendarEvents.syncEntryIcalEvent(7, 31) },
            )
            for (write in writes) {
                val hey = mockHey(status(303, headers = mapOf("Location" to location, "X-Request-Id" to "req-1")), ok())
                val error = assertFailsWith<HeyException.Api> { write(hey.client { maxRetries = 3 }) }
                assertEquals(303, error.httpStatus, location)
                assertEquals("req-1", error.requestId, location)
                assertFalse(error.retryable, location)
                assertTrue(error.message!!.contains(says), "$location: ${error.message}")
                assertEquals(1, hey.requests.size, location)
            }
        }
    }

    @Test
    fun aReplyToACalendarFileIsNeverResent() = runTest {
        val hey = mockHey(status(503), status(503), status(302, headers = mapOf("Location" to "/entries/7/ical_events/31")))
        val error = assertFailsWith<HeyException> { hey.client { maxRetries = 3 }.calendarEvents.replyToEntryIcalEvent(7, 31, accepted) }
        assertEquals(503, error.httpStatus)
        assertEquals(1, hey.requests.size)
    }

    @Test
    fun theLocationsThoseWritesAnswerWithReadAsTheyShould() {
        assertTrue(icalFileImported("/calendar/weeks"))
        assertTrue(icalFileImported("https://app.hey.com/calendar/weeks/"))
        for (location in listOf("", "/calendar", "/calendar/weeks/2026-12-07", "/accounts/5/family_reactivations/new")) {
            assertFalse(icalFileImported(location), location)
        }
        assertTrue(entryIcalEventAnswered("/entries/7/ical_events/31", 7, 31))
        assertTrue(entryIcalEventAnswered("https://app.hey.com/entries/7/ical_events/31", 7, 31))
        for (location in listOf("", "/entries/8/ical_events/31", "/entries/7/ical_events/32", "/entries/7/ical_events/31/edit", "/entries/7/ical_events")) {
            assertFalse(entryIcalEventAnswered(location, 7, 31), location)
        }
    }
}
