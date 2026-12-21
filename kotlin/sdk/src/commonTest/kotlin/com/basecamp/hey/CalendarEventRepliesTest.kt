package com.basecamp.hey

import com.basecamp.hey.generated.calendarEvents
import com.basecamp.hey.generated.models.CalendarEventReply
import com.basecamp.hey.services.calendarEventReplied
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull

/** An RSVP, whose redirect says whether HEY made the reply, and whether it deleted the event. */
class CalendarEventRepliesTest {
    private val accepted = CalendarEventReply(status = "accepted", senderEmailAddress = "jason@example.com")

    @Test
    fun aReplyIsTheRedirectToTheEventOrTheCalendarNotFollowed() = runTest {
        for ((code, location, deleted) in listOf(
            Triple(302, "/calendar/events/91", false),
            Triple(303, "/calendar/events/91", false),
            Triple(302, "https://app.hey.com/calendar/events/91", false),
            Triple(303, "/calendar/events", true),
            Triple(302, "https://app.hey.com/calendar/events", true),
        )) {
            val hey = mockHey(status(code, headers = mapOf("Location" to location)), ok())
            val log = OperationLog()
            assertEquals(deleted, hey.client { hooks = log; maxRetries = 3 }.calendarEvents.replyToCalendarEvent(91, accepted), "$code $location")
            assertEquals(1, hey.requests.size, "$code $location: the redirect is the answer, not followed")
            val request = hey.requests.single()
            assertEquals("POST", request.method)
            assertEquals("/calendar/events/91/outbound_replies.json", request.path)
            assertEquals(
                Json.parseToJsonElement("""{"calendar_event_outbound_reply":{"status":"accepted","sender_email_address":"jason@example.com"}}"""),
                Json.parseToJsonElement(request.body),
            )
            assertEquals(listOf("CalendarEvents.ReplyToCalendarEvent:null"), log.ended, "$code $location")
        }
    }

    @Test
    fun aRedirectThatRepliedToNothingIsAnErrorThatSaysWhich() = runTest {
        for ((location, message) in listOf(
            "/accounts/5/family_reactivations/new" to "the account is inactive until its family organizer reactivates it, so no reply was sent",
            "https://app.hey.com/accounts/5/family_reactivations/new" to "the account is inactive until its family organizer reactivates it, so no reply was sent",
            "/calendar/events/92" to "HEY answered with a redirect that is neither the event nor the calendar, so no reply is known to be sent",
            "/calendar/events/91/edit" to "HEY answered with a redirect that is neither the event nor the calendar, so no reply is known to be sent",
            "/calendar" to "HEY answered with a redirect that is neither the event nor the calendar, so no reply is known to be sent",
            "/somewhere/else" to "HEY answered with a redirect that is neither the event nor the calendar, so no reply is known to be sent",
        )) {
            for (code in listOf(302, 303)) {
                val hey = mockHey(status(code, headers = mapOf("Location" to location, "X-Request-Id" to "req-rsvp")), ok())
                val log = OperationLog()
                val error = assertFailsWith<HeyException.Api> { hey.client { hooks = log; maxRetries = 3 }.calendarEvents.replyToCalendarEvent(91, accepted) }
                assertEquals(code, error.httpStatus, location)
                assertEquals("api_error", error.code, location)
                assertEquals("req-rsvp", error.requestId, location)
                assertFalse(error.retryable, location)
                assertEquals(message, error.message, location)
                assertEquals(1, hey.requests.size, "$location: the redirect is not followed")
                // The reply is a keyed create, and its error names the key it went out with.
                assertEquals(hey.requests.single().header("Idempotency-Key"), error.idempotencyKey, location)
                kotlin.test.assertNotNull(error.idempotencyKey, location)
                assertEquals(listOf("CalendarEvents.ReplyToCalendarEvent:api_error"), log.ended, "the hooks hear the error the caller gets")
            }
        }
    }

    @Test
    fun aReplyNeitherFollowsNorResendsA307Or308() = runTest {
        for (code in listOf(307, 308)) {
            val hey = mockHey(status(code, headers = mapOf("Location" to "/calendar/events/91")), ok())
            val error = assertFailsWith<HeyException> { hey.client { maxRetries = 3 }.calendarEvents.replyToCalendarEvent(91, accepted) }
            assertEquals(code, error.httpStatus)
            assertEquals(1, hey.requests.size)
        }
    }

    @Test
    fun aRefusedReplyIsTheUsualErrorAndIsNeverResent() = runTest {
        val forbidden = mockHey(
            status(403, """{"error":"insufficient_scope","error_description":"The access token's scope does not cover this request."}"""),
            status(302, headers = mapOf("Location" to "/calendar/events/91")),
        )
        assertFailsWith<HeyException.Forbidden> { forbidden.client { maxRetries = 3 }.calendarEvents.replyToCalendarEvent(91, accepted) }
        assertEquals(1, forbidden.requests.size)

        val missing = mockHey(status(404, """{"error":"Not Found"}"""), status(302, headers = mapOf("Location" to "/calendar/events/91")))
        assertFailsWith<HeyException.NotFound> { missing.client { maxRetries = 3 }.calendarEvents.replyToCalendarEvent(91, accepted) }
        assertEquals(1, missing.requests.size)

        val unavailable = mockHey(status(503), status(503), status(302, headers = mapOf("Location" to "/calendar/events/91")))
        val error = assertFailsWith<HeyException> { unavailable.client { maxRetries = 3 }.calendarEvents.replyToCalendarEvent(91, accepted) }
        assertEquals(503, error.httpStatus)
        assertEquals(1, unavailable.requests.size, "the reply mails the organizer, so it is sent once")
    }

    @Test
    fun theGeneratedReplyFollowsNoRedirect() = runTest {
        val hey = mockHey(status(302, headers = mapOf("Location" to "/calendar/events/91")), ok())
        val error = assertFailsWith<HeyException> {
            hey.client().calendarEvents.reply(91, com.basecamp.hey.generated.models.ReplyToCalendarEventRequestContent(accepted))
        }
        assertEquals(302, error.httpStatus)
        assertEquals(1, hey.requests.size)
    }

    @Test
    fun theReplyIsReadOutOfTheEventOrTheCalendarAlone() {
        for ((location, deleted) in listOf(
            "/calendar/events/91" to false,
            "https://app.hey.com/calendar/events/91" to false,
            "/calendar/events/91/" to false,
            "/calendar/events" to true,
            "/calendar/events/" to true,
            "https://app.hey.com/calendar/events" to true,
        )) {
            assertEquals(deleted, calendarEventReplied(location, 91), location)
        }
        for (location in listOf(
            "", "/calendar/events/92", "/calendar/events/91/edit", "/calendar/events/abc", "/calendar",
            "/accounts/5/family_reactivations/new", "/topics/91",
        )) {
            assertNull(calendarEventReplied(location, 91), location)
        }
    }
}
