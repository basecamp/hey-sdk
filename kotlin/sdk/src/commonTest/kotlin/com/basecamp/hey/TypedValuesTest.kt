package com.basecamp.hey

import com.basecamp.hey.generated.calendars
import com.basecamp.hey.generated.calendarTodos
import com.basecamp.hey.generated.models.Account
import com.basecamp.hey.generated.models.AccountPurpose
import com.basecamp.hey.generated.models.AccountStatus
import com.basecamp.hey.generated.models.Calendar
import com.basecamp.hey.generated.models.CalendarKind
import com.basecamp.hey.generated.models.CalendarTodoPayload
import com.basecamp.hey.generated.models.TimeTrackRequestContent
import com.basecamp.hey.services.TodoChanges
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertSame
import kotlin.test.assertTrue
import kotlin.time.Instant

/** Open enums, instants and calendar days as the generated models read and write them. */
class TypedValuesTest {
    private val plain = Json { ignoreUnknownKeys = true }

    @Test
    fun anUnknownEnumValueDecodesAndEncodesBackUnchanged() {
        val account = plain.decodeFromString(Account.serializer(), """{"id":1,"status":"suspended","purpose":"work"}""")
        val status = account.status!!
        assertEquals("suspended", status.value)
        assertEquals("suspended", status.toString())
        assertFalse(status.isKnown)
        assertNotEquals(AccountStatus.ACTIVE, status)
        assertEquals(AccountStatus("suspended"), status, "an unknown value equals another instance of the same string")
        assertEquals(AccountStatus("suspended").hashCode(), status.hashCode())
        val encoded = plain.parseToJsonElement(plain.encodeToString(Account.serializer(), account)).jsonObject
        assertEquals("suspended", encoded.getValue("status").jsonPrimitive.content)
        assertEquals("work", encoded.getValue("purpose").jsonPrimitive.content)
    }

    @Test
    fun aKnownEnumValueDecodesToItsConstant() {
        val account = plain.decodeFromString(Account.serializer(), """{"id":1,"status":"active","purpose":"domains"}""")
        assertSame(AccountStatus.ACTIVE, account.status)
        assertSame(AccountPurpose.DOMAINS, account.purpose)
        assertTrue(account.status!!.isKnown)
        assertSame(AccountStatus.INACTIVE, AccountStatus("inactive"))
        assertSame(AccountStatus.INACTIVE, AccountStatus.of("inactive"))
        assertEquals(listOf("active", "inactive", "canceled", "purged"), AccountStatus.entries.map { it.value })
        // A value is matched exactly: another case is another value, kept as it came.
        assertFalse(AccountStatus("Active").isKnown)
        val label = when (account.status) {
            AccountStatus.ACTIVE -> "active"
            else -> "other"
        }
        assertEquals("active", label)
    }

    @Test
    fun anEnumIsSentAsItsString() {
        val sent = plain.encodeToString(Account.serializer(), Account(id = 1, status = AccountStatus("frozen"), purpose = AccountPurpose.HOME))
        assertEquals("""{"id":1,"status":"frozen","purpose":"home"}""", sent)
    }

    @Test
    fun instantsDecodeWithOrWithoutAFractionOrAZ() {
        val calendar = plain.decodeFromString(
            Calendar.serializer(),
            """{"id":1,"kind":"birthdays","created_at":"2026-01-02T03:04:05.678+05:30","updated_at":"2026-01-02T03:04:05Z"}""",
        )
        assertEquals(Instant.parse("2026-01-01T21:34:05.678Z"), calendar.createdAt)
        assertEquals(Instant.fromEpochSeconds(1767323045), calendar.updatedAt)
        assertEquals("birthdays", calendar.kind!!.value)
        assertFalse(calendar.kind!!.isKnown)
        val encoded = plain.parseToJsonElement(plain.encodeToString(Calendar.serializer(), calendar)).jsonObject
        // The same moments, written in UTC as the stdlib spells an instant.
        assertEquals("2026-01-01T21:34:05.678Z", encoded.getValue("created_at").jsonPrimitive.content)
        assertEquals("2026-01-02T03:04:05Z", encoded.getValue("updated_at").jsonPrimitive.content)
        assertEquals("birthdays", encoded.getValue("kind").jsonPrimitive.content)
        assertSame(CalendarKind.MAYBE, plain.decodeFromString(Calendar.serializer(), """{"id":2,"kind":"maybe"}""").kind)
    }

    @Test
    fun aMalformedInstantIsASerializationException() {
        for (bad in listOf("not-a-date", "2026-01-02", "2026-13-02T03:04:05Z", "2026-01-02T03:04:05", "2026-01-02T03:04:05Zjunk", "")) {
            val error = assertFailsWith<SerializationException>(bad) {
                plain.decodeFromString(Calendar.serializer(), """{"id":1,"created_at":"$bad"}""")
            }
            assertTrue("RFC 3339" in error.message.orEmpty(), "$bad: ${error.message}")
        }
    }

    @Test
    fun aMalformedInstantInAnAnswerIsANonRetryableApiError() = runTest {
        val hey = mockHey(
            ok("""{"calendars":[{"calendar":{"id":1,"created_at":"yesterday"}}]}"""),
            ok("""{"calendars":[{"calendar":{"id":1,"created_at":"2026-01-02T03:04:05Z"}}]}"""),
        )
        val client = hey.client()
        val error = assertFailsWith<HeyException.Api> { client.calendars.list() }
        assertFalse(error.retryable)
        assertFalse("yesterday" in error.message.orEmpty() + error.hint.orEmpty(), "the error never quotes the body")
        assertEquals(Instant.parse("2026-01-02T03:04:05Z"), client.calendars.list().calendars!!.single().calendar!!.createdAt)
    }

    @Test
    fun aDaySerializesAsTheSameStringItRead() {
        val account = plain.decodeFromString(Account.serializer(), """{"id":1,"trial_ends_on":"2024-02-29"}""")
        assertEquals(CalendarDate(2024, 2, 29), account.trialEndsOn)
        assertTrue(""""trial_ends_on":"2024-02-29"""" in plain.encodeToString(Account.serializer(), account))
        for (bad in listOf("2023-02-29", "2024-02-29T00:00:00Z", "2024-2-29", "")) {
            assertFailsWith<SerializationException>(bad) { plain.decodeFromString(Account.serializer(), """{"id":1,"trial_ends_on":"$bad"}""") }
        }
    }

    @Test
    fun requestBodiesCarryADayAsADayAndAnInstantInUtc() {
        assertEquals(
            """{"title":"Buy milk","starts_at":"2024-02-29"}""",
            plain.encodeToString(CalendarTodoPayload.serializer(), CalendarTodoPayload(title = "Buy milk", startsAt = CalendarDate.parse("2024-02-29"))),
        )
        val track = TimeTrackRequestContent(startsAt = Instant.parse("2026-08-03T15:00:00+02:00"), endsAt = Instant.parse("2026-08-03T14:30:00.500Z"))
        assertEquals("""{"starts_at":"2026-08-03T13:00:00Z","ends_at":"2026-08-03T14:30:00.500Z"}""", plain.encodeToString(TimeTrackRequestContent.serializer(), track))
    }

    @Test
    fun aTodoIsFiledOnTheDayNamedAndAnImpossibleDayIsRefusedUnsent() = runTest {
        val hey = mockHey(ok("""{"id":5,"type":"Calendar::Todo"}"""), ok("""{"id":5,"type":"Calendar::Todo"}"""))
        val client = hey.client()
        client.calendarTodos.createTodo("Buy milk", "2024-02-29")
        assertEquals("""{"calendar_todo":{"title":"Buy milk","starts_at":"2024-02-29"}}""", hey.requests[0].body)
        assertFailsWith<HeyException.Usage> { client.calendarTodos.createTodo("Buy milk", "2023-02-29") }
        assertFailsWith<HeyException.Usage> { client.calendarTodos.updateTodo(5, TodoChanges(startsAt = "2024-02-29T00:00:00Z")) }
        client.calendarTodos.updateTodo(5, TodoChanges(startsAt = "2024-03-01"))
        assertEquals(2, hey.requests.size)
        assertTrue(""""starts_at":"2024-03-01"""" in hey.requests[1].body)
    }
}
