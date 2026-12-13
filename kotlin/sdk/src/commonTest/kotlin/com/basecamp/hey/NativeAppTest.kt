package com.basecamp.hey

import com.basecamp.hey.generated.Routes
import com.basecamp.hey.generated.accounts
import com.basecamp.hey.generated.calendarEvents
import com.basecamp.hey.generated.contacts
import com.basecamp.hey.generated.entries
import com.basecamp.hey.generated.identity
import com.basecamp.hey.generated.models.AttendanceStatus
import com.basecamp.hey.generated.models.CalendarKind
import com.basecamp.hey.generated.models.FamilyRelationKind
import com.basecamp.hey.generated.models.IcalEventState
import com.basecamp.hey.generated.services.ListEntryIcalEventsOptions
import io.ktor.http.HttpHeaders
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

private const val NATIVE = "HEY-Native/2.0.1 (Email; iOS; build 318)"

/**
 * haystack's ApplicationPlatform::HeyNative::PATTERN, ported: what HEY reads a HEY-Native app
 * from. A User-Agent this does not match gets the web's answer, a redirect, where the apps want JSON.
 */
private val HEY_NATIVE = Regex("""(?:\A|\s)HEY-Native/(?<version>[^\s/();]+) \((?<app>[^;()]+); (?<platform>[^;()]+); build (?<build>\d+)(?:;[^()]*)?\)""")

private const val FAMILY = """{"organizer":true,"relations":[
  {"kind":"membership","organizer":true,"account_name":"Jo","email_address":"jo@hey.com"},
  {"kind":"invitation","organizer":false,"account_name":null,"email_address":"sam@example.com"},
  {"kind":"guardianship","organizer":false,"account_name":"Kit","email_address":"kit@hey.com"}
],"open_slots":3}"""

private fun icalEvent(id: Long, state: String) = """{"id":$id,"entry_id":7,"method":"REQUEST","invitation":true,"state":"$state",
  "summary":"Lunch","starts_at":"2026-12-12T12:00:00Z","ends_at":"2026-12-12T13:00:00Z","all_day":false,
  "starts_at_time_zone_name":"Europe/Copenhagen","ends_at_time_zone_name":"Europe/Copenhagen","location":null,
  "recurrence_description":null,"organizer":{"email_address":"ann@example.com","name":"Ann"},
  "attendees":[{"email_address":"ann@example.com","name":"Ann","status":"accepted"},{"email_address":"me@hey.com","name":"Me","status":"needs_action"}],
  "replied_by":null,"newer_entry_id":null,"recording_id":null,"reply_status":null,"sender_email_address":"me@hey.com",
  "calendars":[{"id":5,"name":"Home","color":"blue","kind":"normal"},{"id":6,"name":null,"color":null,"kind":"maybe"}],"calendar_id":5}"""

/** The operations HEY's native apps call: the family plan, the storefront, a message's calendar files, note typing, send again. */
class NativeAppTest {
    @Test
    fun theUserAgentIsOneHeyReadsAsAHeyNativeApp() {
        val agent = heyNativeUserAgent(version = "2.0.1", app = "Calendar", platform = "iPadOS", build = 318)
        val match = HEY_NATIVE.find(agent)
        assertTrue(match != null, agent)
        assertEquals("2.0.1", match.groups["version"]?.value)
        assertEquals("Calendar", match.groups["app"]?.value)
        assertEquals("iPadOS", match.groups["platform"]?.value)
        assertEquals("318", match.groups["build"]?.value)
        assertTrue(agent.endsWith(" ${HeyConfig.DEFAULT_USER_AGENT}"), "and it still says which SDK and contract: $agent")
    }

    @Test
    fun aValueHeyCouldNotReadIsRefusedBeforeItGoesOut() {
        assertFailsWith<HeyException.Usage> { heyNativeUserAgent("2.0 beta", "Email", "iOS", 1) }
        assertFailsWith<HeyException.Usage> { heyNativeUserAgent("2.0/1", "Email", "iOS", 1) }
        assertFailsWith<HeyException.Usage> { heyNativeUserAgent("2.0.1", "Email; x", "iOS", 1) }
        assertFailsWith<HeyException.Usage> { heyNativeUserAgent("2.0.1", "Email", "(iOS)", 1) }
        assertFailsWith<HeyException.Usage> { heyNativeUserAgent("2.0.1", " ", "iOS", 1) }
        assertFailsWith<HeyException.Usage> { heyNativeUserAgent("2.0.1", "Email", "iOS", -1) }
    }

    @Test
    fun aControlCharacterNoHeaderCanCarryIsRefusedInEveryField() {
        assertFailsWith<HeyException.Usage> { heyNativeUserAgent("2.0.1\u0000", "Email", "iOS", 1) }
        assertFailsWith<HeyException.Usage> { heyNativeUserAgent("2.0.1", "Email\r\nX-Injected: 1", "iOS", 1) }
        assertFailsWith<HeyException.Usage> { heyNativeUserAgent("2.0.1", "Email", "iOS\n", 1) }
        assertFailsWith<HeyException.Usage> { heyNativeUserAgent("2.0.1", "Email\u007F", "iOS", 1) }
    }

    /** The family plan answers JSON only to a HEY-Native app; the SDK's own User-Agent would get the web's redirect. */
    @Test
    fun theFamilyIsReadAsTheNativeAppSays() = runTest {
        val hey = mockHey(ok(FAMILY))
        val client = hey.client { userAgent = heyNativeUserAgent("2.0.1", "Email", "iOS", 318) }

        val family = client.accounts.getFamily(42)

        val request = hey.requests.single()
        assertEquals("GET", request.method)
        assertEquals("/accounts/42/families.json", request.path)
        assertTrue(HEY_NATIVE.containsMatchIn(request.header(HttpHeaders.UserAgent).orEmpty()), "${request.header(HttpHeaders.UserAgent)}")
        assertTrue(family.organizer)
        assertEquals(3, family.openSlots)
        assertEquals(FamilyRelationKind.MEMBERSHIP, family.relations[0].kind)
        assertEquals(FamilyRelationKind.INVITATION, family.relations[1].kind)
        assertNull(family.relations[1].accountName, "an invitation to an address with no account")
        assertEquals("guardianship", family.relations[2].kind.value, "a kind HEY adds later still reads")
        assertFalse(family.relations[2].kind.isKnown)
        assertEquals("[REDACTED]", family.relations[0].emailAddress.toString())
    }

    /** With the native User-Agent, an account in no family is HEY's 404 and a refused account its 403, neither sent again. */
    @Test
    fun aNativeAppsFamilyRefusalsAreNotFoundAndForbidden() = runTest {
        val hey = mockHey(status(404, """{"error":"Not Found"}"""), status(403, """{"error":"Forbidden"}"""))
        val client = hey.client { userAgent = NATIVE }

        assertFailsWith<HeyException.NotFound> { client.accounts.getFamily(42) }
        assertFailsWith<HeyException.Forbidden> { client.accounts.getFamily(42) }
        assertEquals(2, hey.requests.size, "neither is retried")
    }

    /**
     * The storefront refuses a token whose client does not stand in for the person's browser
     * (the macOS app's, the CLI's) on the token's client, not the User-Agent; the SDK hands it
     * back as Forbidden, unretried.
     */
    @Test
    fun theStorefrontRefusingATokenIsForbidden() = runTest {
        val hey = mockHey(status(403))
        val client = hey.client { userAgent = heyNativeUserAgent("2.0.1", "Suite", "macOS", 12) }

        assertFailsWith<HeyException.Forbidden> { client.identity.getStorefrontLocation(1000) }
        assertEquals("/storefront/users/1000/location.json", hey.requests.single().path)
    }

    @Test
    fun theStorefrontAddressIsHandedOverButNeverPrinted() = runTest {
        val url = "https://app.hey.com/storefront/trial_upgrade/new?token=secret"
        val client = mockHey(ok("""{"url":"$url"}""")).client { userAgent = NATIVE }

        val location = client.identity.getStorefrontLocation(1000)

        assertEquals(url, location.url.expose())
        assertFalse(location.toString().contains("secret"), location.toString())
    }

    /** HEY pages a message's calendar files 50 at a time, the next page named in the Link header. */
    @Test
    fun aMessagesCalendarFilesArePagedByTheLinkHeader() = runTest {
        val hey = mockHey(
            ok("[${icalEvent(1, "not_on_calendar")}]", mapOf("Link" to """<https://app.hey.com/entries/7/ical_events.json?recently_selected_calendar_id=5&page=2>; rel="next"""")),
            ok("[${icalEvent(2, "rsvp_pending")}]"),
        )
        val client = hey.client { userAgent = NATIVE }

        val first = client.calendarEvents.listForEntry(7, ListEntryIcalEventsOptions(recentlySelectedCalendarId = 5))
        val event = first.value.single()
        assertEquals(IcalEventState.NOT_ON_CALENDAR, event.state)
        assertEquals(AttendanceStatus.NEEDS_ACTION, event.attendees[1].status)
        assertEquals(CalendarKind.MAYBE, event.calendars[1].kind)
        assertNull(event.calendars[1].name)
        assertEquals(5L, event.calendarId)
        assertEquals("2", first.nextPage)

        val second = client.nextPage(first)
        assertEquals("rsvp_pending", second?.value?.single()?.state?.value, "a state HEY adds later still reads")
        assertNull(second?.nextPage)

        assertEquals(listOf("/entries/7/ical_events.json", "/entries/7/ical_events.json"), hey.requests.map { it.path })
        assertEquals("5", hey.requests[0].query("recently_selected_calendar_id"))
        assertEquals("2", hey.requests[1].query("page"))
    }

    @Test
    fun noteTypingAndSendAgainArePostsThatAreNeverResent() = runTest {
        val hey = mockHey(status(204), status(204), status(503), status(422, """{"error":"refused"}"""))
        val client = hey.client { userAgent = NATIVE }

        client.contacts.createNoteTyping(88)
        client.entries.sendEntryAgain(9)
        assertFailsWith<HeyException> { client.entries.sendEntryAgain(9) }
        assertFailsWith<HeyException.Validation> { client.entries.sendEntryAgain(9) }

        assertEquals(listOf("POST /contacts/88/note/typing.json", "POST /entries/9/redelivery.json", "POST /entries/9/redelivery.json", "POST /entries/9/redelivery.json"), hey.requests.map { "${it.method} ${it.path}" })
        assertFalse(Routes.SEND_ENTRY_AGAIN.idempotent, "send again delivers mail: a 503 is not a reason to send it twice")
    }
}
