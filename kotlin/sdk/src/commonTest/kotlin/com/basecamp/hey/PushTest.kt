package com.basecamp.hey

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

/** A push of HEY's read from the fields HEY sends. */
class PushTest {
    private val newMail = mapOf(
        "title" to "Re: Lunch?",
        "body" to "Jason Fried – Sounds good",
        "url" to "https://app.hey.com/topics/991",
        "avatar_url" to "https://app.hey.com/avatars/1",
        "creator_name" to "Jason Fried",
        "expanded_body" to "Sounds good",
        "sound" to "default",
        "identity_id" to "12",
        "account_id" to "34",
        "user_id" to "56",
        "topic_id" to "991",
        "posting_id" to "7788",
        "shared" to "false",
    )

    private val read = HeyPush.NewMail(
        identityId = 12,
        accountId = 34,
        userId = 56,
        topicId = 991,
        postingId = 7788,
        title = "Re: Lunch?",
        body = "Jason Fried – Sounds good",
        url = "https://app.hey.com/topics/991",
        avatarUrl = "https://app.hey.com/avatars/1",
        creatorName = "Jason Fried",
        expandedBody = "Sounds good",
        sound = "default",
        shared = false,
    )

    @Test
    fun anUnknownKindNeverBecomesNewMail() {
        assertNull(HeyPush.of(newMail + ("kind" to "thread_changed")))
        assertNull(HeyPush.of(newMail + ("kind" to "")))
        assertNull(HeyPush.ofJson("""{"kind":null,"identity_id":"12","account_id":"34","user_id":"56","topic_id":"991"}"""))
        assertNull(HeyPush.ofJson("""{"kind":42,"identity_id":"12","account_id":"34","user_id":"56","topic_id":"991"}"""))
    }

    @Test
    fun anExplicitKindSelectsItsOwnPayload() {
        assertEquals(read, HeyPush.of(newMail + ("kind" to "new_mail")))
        assertEquals(
            HeyPush.CalendarInvalidated(12, 77),
            HeyPush.of(newMail + mapOf("kind" to "calendar_invalidated", "calendar_id" to "77")),
        )
        assertNull(HeyPush.of(newMail + ("kind" to "calendar_invalidated")))
    }

    @Test
    fun newMailReadsEveryFieldHeySends() {
        assertEquals(read, HeyPush.of(newMail))
    }

    @Test
    fun aNoticeWithNoPostingReadsAsNull() {
        assertEquals(read.copy(postingId = null), HeyPush.of(newMail + ("posting_id" to "")))
    }

    @Test
    fun aThreadSharedOrUnsaidReadsAsSo() {
        assertEquals(read.copy(shared = true), HeyPush.of(newMail + ("shared" to "true")))
        assertEquals(read.copy(shared = null), HeyPush.of(newMail - "shared"))
        assertEquals(read.copy(shared = null), HeyPush.of(newMail + ("shared" to "yes")))
    }

    @Test
    fun aCalendarsInvalidationNamesItsCalendar() {
        assertEquals(
            HeyPush.CalendarInvalidated(identityId = 12, calendarId = 77),
            HeyPush.of(mapOf("calendar_id" to "77", "identity_id" to "12")),
        )
    }

    @Test
    fun fcmsTextIsTheSameFields() {
        val json = """{"title":"Re: Lunch?","body":"Jason Fried – Sounds good","url":"https://app.hey.com/topics/991","avatar_url":"https://app.hey.com/avatars/1","creator_name":"Jason Fried","expanded_body":"Sounds good","sound":"default","identity_id":"12","account_id":"34","user_id":"56","topic_id":"991","posting_id":"7788","shared":"false"}"""
        assertEquals(read, HeyPush.ofJson(json))
        assertEquals(read, HeyPush.ofFcm(mapOf(HeyPush.FCM_FIELDS to json)))
    }

    @Test
    fun aPushOfNobodysOrOfNoThreadOrCalendarIsNoneOfHeys() {
        assertNull(HeyPush.of(newMail - "identity_id"))
        assertNull(HeyPush.of(newMail - "account_id"))
        assertNull(HeyPush.of(newMail - "user_id"))
        assertNull(HeyPush.of(mapOf("identity_id" to "12", "title" to "Hello")))
        assertNull(HeyPush.of(newMail + ("topic_id" to "nine")))
        assertNull(HeyPush.of(newMail + ("posting_id" to "x")))
        assertNull(HeyPush.ofJson("not json"))
        assertNull(HeyPush.ofJson("[1,2]"))
        assertNull(HeyPush.ofFcm(mapOf("other" to "{}")))
    }

    @Test
    fun anEscapedTitleReadsAsWritten() {
        val json = """{"title":"Lunch \u0026 more","identity_id":"12","account_id":"34","user_id":"56","topic_id":"991","posting_id":""}"""
        assertEquals("Lunch & more", (HeyPush.ofJson(json) as HeyPush.NewMail).title)
    }

    @Test
    fun aFieldThatIsNoStringIsLeftOut() {
        assertEquals(
            HeyPush.CalendarInvalidated(identityId = 12, calendarId = 77),
            HeyPush.ofJson("""{"calendar_id":"77","identity_id":"12","high_priority":true}"""),
        )
    }
}
