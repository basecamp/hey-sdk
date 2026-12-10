package com.basecamp.hey

import com.basecamp.hey.generated.bulkReplies
import com.basecamp.hey.generated.calendarEvents
import com.basecamp.hey.generated.clips
import com.basecamp.hey.generated.collections
import com.basecamp.hey.generated.extenzions
import com.basecamp.hey.generated.publications
import com.basecamp.hey.generated.snippets
import com.basecamp.hey.generated.timeTracks
import com.basecamp.hey.generated.workflows
import com.basecamp.hey.services.CalendarEventUpdate
import com.basecamp.hey.services.CreateCalendarEventParams
import com.basecamp.hey.services.CreateCollectionParams
import com.basecamp.hey.services.CreateExtenzionParams
import com.basecamp.hey.services.OccurrenceId
import com.basecamp.hey.services.OccurrenceScope
import com.basecamp.hey.services.UpdateCalendarEventParams
import com.basecamp.hey.services.UpdateExtenzionParams
import com.basecamp.hey.services.world
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/**
 * Every hand-written form write takes only its own success answer as success. HEY's account
 * guards answer every write with a 303 to an account page before the action runs, so a 302 or
 * 303 proves nothing on its own; anything but the write's declared answer is a
 * [HeyException.Api] with HEY's status and request id, not retryable, and not followed.
 */
class FormWritesTest {
    /**
     * One form convenience and the answers HEY gives it. [success] is what it answers when the
     * write goes through; [elsewhere] are redirects that look like success but are not, another
     * record's page or where an action sends a refusal. [before] is what the convenience reads
     * first (the default sender); [after] is the second request a write makes once its first
     * succeeded (the publication read-back, the stage selection).
     */
    private class FormWrite(
        val name: String,
        val operation: String,
        val success: Answer,
        val elsewhere: List<String> = emptyList(),
        val before: List<Answer> = emptyList(),
        val after: List<Answer> = emptyList(),
        val call: suspend (HeyClient) -> Unit,
    ) {
        val redirects: Boolean get() = success.status in 300..399
    }

    private fun see(location: String): Answer = status(303, headers = mapOf("Location" to location))

    private val recording = """{"id":99,"type":"Calendar::Event"}"""
    private val extenzion = """{"id":55,"name":"sales","app_url":"https://app.hey.com/contacts/10"}"""
    private val turboStream = Answer(200, "<turbo-stream></turbo-stream>", headers = mapOf("Content-Type" to "text/vnd.turbo-stream.html"))

    private val writes = listOf(
        FormWrite("Snippets.create", "Snippets.CreateSnippet", see("/snippets")) { it.snippets.create("Sig", "Thanks") },
        FormWrite("Snippets.update", "Snippets.UpdateSnippet", see("/snippets"), listOf("/snippets/7")) { it.snippets.update(7, "Sig", "") },
        FormWrite("Snippets.delete", "Snippets.DeleteSnippet", see("/snippets"), listOf("/snippets/7")) { it.snippets.delete(7) },
        FormWrite("Collections.create", "Collections.CreateCollection", see("/collections"), listOf("/collections/12")) { it.collections.create(CreateCollectionParams("Kitchen")) },
        FormWrite("Collections.addTopic", "Collections.CreateTopicCollecting", see("/topics/41"), listOf("/topics/42", "/topics/41/collecting/new")) { it.collections.addTopic(41, 12) },
        FormWrite("Collections.delete", "Collections.DeleteCollection", see("/collections"), listOf("/collections/12")) { it.collections.delete(12) },
        FormWrite("Collections.removeTopic", "Collections.DeleteTopicCollecting", see("/topics/41"), listOf("/topics/42")) { it.collections.removeTopic(41, 12) },
        FormWrite("Clips.create", "Clips.CreateClip", turboStream, listOf("/clips")) { it.clips.create(5512, "Tuesday") },
        FormWrite("Clips.delete", "Clips.DeleteClip", turboStream, listOf("/clips")) { it.clips.delete(9182) },
        FormWrite("BulkReplies.undo", "BulkReplies.UndoBulkReplySend", see("/bulk_replies/77?notice=Undone&native_undo=true"), listOf("/", "/bulk_replies/78")) { it.bulkReplies.undo(77) },
        FormWrite(
            "Publications.publish", "Publications.CreateTopicPublication", see("/topics/41/publication/edit"), listOf("/topics/41", "/topics/42/publication/edit"),
            after = listOf(ok("""{"published":true,"url":"https://app.hey.com/p/abc"}""")),
        ) { it.publications.publish(41) },
        FormWrite("Publications.unpublish", "Publications.DeleteTopicPublication", see("/topics/41"), listOf("/topics/42")) { it.publications.unpublish(41) },
        FormWrite("Workflows.create", "Workflows.CreateWorkflow", see("/workflows"), listOf("/workflows/8801")) { it.workflows.create("Hiring") },
        FormWrite("Workflows.update", "Workflows.UpdateWorkflow", see("/workflows/8801"), listOf("/workflows/8802", "/workflows")) { it.workflows.update(8801, "Hiring") },
        FormWrite("Workflows.delete", "Workflows.DeleteWorkflow", see("/workflows"), listOf("/workflows/8801")) { it.workflows.delete(8801) },
        FormWrite("Workflows.createStage", "Workflows.CreateWorkflowStage", status(204), listOf("/workflows/8801")) { it.workflows.createStage(8801) },
        FormWrite(
            "Workflows.updateStage", "Workflows.UpdateWorkflowStage", see("/workflows/8801/stages/5512"),
            listOf("/workflows/8801/stages/5513", "/workflows/8802/stages/5512", "/workflows/8801"),
        ) { it.workflows.updateStage(8801, 5512, "Applied") },
        FormWrite("Workflows.deleteStage", "Workflows.DeleteWorkflowStage", status(204), listOf("/workflows/8801")) { it.workflows.deleteStage(8801, 5512) },
        FormWrite(
            "Workflows.stageTopic", "Workflows.CreateWorkflowStaging", see("/topics/41/workflows"), listOf("/topics/42/workflows", "/topics/42"),
            after = listOf(see("/topics/41/workflows")),
        ) { it.workflows.stageTopic(41, 8801, 5512) },
        FormWrite(
            "Workflows.stageTopic on a mobile app", "Workflows.CreateWorkflowStaging", see("/topics/41"),
            after = listOf(see("/topics/41/workflows")),
        ) { it.workflows.stageTopic(41, 8801, 5512) },
        FormWrite("Workflows.moveTopicToStage", "Workflows.MoveWorkflowStaging", see("/topics/41/workflows"), listOf("/topics/42/workflows", "/topics/41")) { it.workflows.moveTopicToStage(41, 8801, 5512) },
        FormWrite("Workflows.unstageTopic", "Workflows.DeleteWorkflowStaging", see("/topics/41/workflows"), listOf("/topics/42/workflows", "/topics/42")) { it.workflows.unstageTopic(41, 8801) },
        FormWrite("Workflows.unstageTopic on a mobile app", "Workflows.DeleteWorkflowStaging", see("/topics/41")) { it.workflows.unstageTopic(41, 8801) },
        FormWrite("TimeTracks.createCategory", "TimeTracks.CreateTimeTrackCategory", see("/calendar/time_tracks/categories")) { it.timeTracks.createCategory("Deep work") },
        FormWrite(
            "TimeTracks.updateCategory", "TimeTracks.UpdateTimeTrackCategory", see("/calendar/time_tracks/categories/31"),
            listOf("/calendar/time_tracks/categories/32", "/calendar/time_tracks/categories"),
        ) { it.timeTracks.updateCategory(31, "Deep work") },
        FormWrite("TimeTracks.deleteCategory", "TimeTracks.DeleteTimeTrackCategory", see("/calendar/time_tracks/categories"), listOf("/calendar/time_tracks/categories/31")) { it.timeTracks.deleteCategory(31) },
        FormWrite(
            "World.publish", "World.PublishWorldPost", see("/world/posts/a1b2c3d4"), listOf("/world/posts", "/messages/12/edit", "/world/posts/new", "/world/posts/A1B2C3D4"),
            before = listOf(ok(IDENTITY)),
        ) { it.world.publish("Hello", "World") },
        FormWrite("World.updatePost", "World.UpdateWorldPost", see("/world/posts/a1b2c3d4"), listOf("/world/posts/ffffffff")) { it.world.updatePost("a1b2c3d4", "Hello", "") },
        FormWrite("World.deletePost", "World.DeleteWorldPost", see("/world/lists/david"), listOf("/world/lists", "/world/posts/a1b2c3d4")) { it.world.deletePost("a1b2c3d4") },
        FormWrite("World.deletePost on a native app", "World.DeleteWorldPost", see("/recede_historical_location"), listOf("/recede_historical_location/1", "/resume_historical_location")) {
            it.world.deletePost("a1b2c3d4")
        },
        FormWrite(
            "World.importSubscribers", "World.ImportWorldSubscribers", see("/world/lists/david@example.com/imports/12"),
            listOf("/world/lists/david@example.com/imports/new", "/world/lists/david@example.com/imports"),
        ) { it.world.importSubscribers("david@example.com", "subscribers.csv", "email_address\n".encodeToByteArray()) },
        FormWrite("CalendarEvents.create", "CalendarEvents.CreateCalendarEvent", Answer(201, recording), listOf("/calendar/events/99")) {
            it.calendarEvents.create(CreateCalendarEventParams(calendarId = 1, title = "Standup", startsAt = "2026-04-06", allDay = true))
        },
        FormWrite("CalendarEvents.update", "CalendarEvents.UpdateCalendarEvent", ok(""), listOf("/calendar/events/99")) {
            it.calendarEvents.update(99, CalendarEventUpdate(title = "Standup"))
        },
        FormWrite("CalendarEvents.updateEvent", "CalendarEvents.UpdateCalendarEvent", ok(recording), listOf("/calendar/events/99")) {
            it.calendarEvents.updateEvent(99, UpdateCalendarEventParams(title = "Standup"))
        },
        FormWrite("CalendarEvents.updateOccurrence", "CalendarEvents.UpdateCalendarEventOccurrence", ok(recording), listOf("/calendar/events/99")) {
            it.calendarEvents.updateOccurrence(OccurrenceId.parse("99_2026-08-21"), OccurrenceScope.THIS_ONLY, UpdateCalendarEventParams(title = "Moved"))
        },
        FormWrite("Extenzions.create", "Extenzions.CreateExtenzion", Answer(201, extenzion), listOf("/accounts/1/domains/extenzions")) {
            it.extenzions.create(1, CreateExtenzionParams("sales"))
        },
        FormWrite("Extenzions.update", "Extenzions.UpdateExtenzion", ok(extenzion), listOf("/accounts/1/domains/extenzions/10")) {
            it.extenzions.update(1, 10, UpdateExtenzionParams(name = "sales"))
        },
    )

    private val guards = listOf(
        "/accounts/1/reactivation/new",
        "/accounts/1/closed",
        "/accounts/1/family_reactivations/new",
        "/accounts/1/suspension",
        "/accounts",
    )

    /** Sends [write] against a mock that answers its first request with [answer], and answers what it threw. */
    private suspend fun refusal(write: FormWrite, answer: Answer): Pair<HeyException.Api, MockHey> {
        val hey = MockHey(write.before + answer + write.after)
        val error = assertFailsWith<HeyException.Api>("${write.name} answered ${answer.status} ${answer.headers["Location"]}") { write.call(hey.client()) }
        return error to hey
    }

    @Test
    fun eachWriteSucceedsOnItsOwnAnswerInOneRequest() = runTest {
        for (write in writes) {
            val hey = MockHey(write.before + write.success + write.after)
            write.call(hey.client())
            assertEquals(write.before.size + 1 + write.after.size, hey.requests.size, "${write.name}: no redirect is followed")
        }
    }

    @Test
    fun anAccountGuardRedirectIsAnApiErrorWithTheStatusAndRequestId() = runTest {
        for (write in writes) {
            for (code in listOf(302, 303)) {
                for (guard in guards) {
                    val (error, hey) = refusal(write, status(code, headers = mapOf("Location" to guard, "X-Request-Id" to "req-guarded")))
                    val label = "${write.name} $code $guard"
                    assertEquals(code, error.httpStatus, label)
                    assertEquals("req-guarded", error.requestId, label)
                    assertEquals("api_error", error.code, label)
                    assertFalse(error.retryable, label)
                    assertTrue(error.message.orEmpty().contains(guard), "$label: the error names where HEY sent the write")
                    assertEquals(write.before.size + 1, hey.requests.size, "$label: one request, the redirect not followed")
                }
            }
        }
    }

    @Test
    fun aRedirectElsewhereIsAnApiError() = runTest {
        for (write in writes) {
            for (location in write.elsewhere) {
                val (error, hey) = refusal(write, status(303, headers = mapOf("Location" to location, "X-Request-Id" to "req-elsewhere")))
                assertEquals(303, error.httpStatus, "${write.name} $location")
                assertEquals("req-elsewhere", error.requestId, "${write.name} $location")
                assertEquals(write.before.size + 1, hey.requests.size, "${write.name} $location")
            }
        }
    }

    /** A write that redirects takes no 2xx for its success, nor any 3xx but a 302 or 303; a write answered with a document takes no 3xx at all. */
    @Test
    fun anyOtherStatusIsAnApiError() = runTest {
        for (write in writes) {
            val location = write.success.headers["Location"] ?: "/clips"
            val answers = mutableListOf(
                status(307, headers = mapOf("Location" to location, "X-Request-Id" to "req-other")),
                status(308, headers = mapOf("Location" to location, "X-Request-Id" to "req-other")),
                status(302, headers = mapOf("X-Request-Id" to "req-other")),
            )
            if (write.redirects) answers += Answer(200, "{}", headers = mapOf("X-Request-Id" to "req-other"))
            for (answer in answers) {
                val (error, hey) = refusal(write, answer)
                assertEquals(answer.status, error.httpStatus, "${write.name} ${answer.status}")
                assertEquals("req-other", error.requestId, "${write.name} ${answer.status}")
                assertFalse(error.retryable, "${write.name} ${answer.status}")
                assertEquals(write.before.size + 1, hey.requests.size, "${write.name} ${answer.status}")
            }
        }
    }

    @Test
    fun theHooksHearTheOperationEndWithTheRefusal() = runTest {
        for (write in writes) {
            val hey = MockHey(write.before + see("/accounts/1/reactivation/new"))
            val log = OperationLog()
            assertFailsWith<HeyException.Api>(write.name) { write.call(hey.client { hooks = log }) }
            // The publish's sender lookup is part of its one operation.
            assertEquals(1, log.started.size, write.name)
            assertEquals("${write.operation}:api_error", log.ended.last(), write.name)
            assertEquals(write.operation, log.started.last().substringBefore(':'), write.name)
        }
    }

    @Test
    fun theSecondRequestOfATwoRequestWriteIsCheckedToo() = runTest {
        val hey = mockHey(see("/topics/41/workflows"), status(303, headers = mapOf("Location" to "/accounts/1/closed", "X-Request-Id" to "req-select")))
        val log = OperationLog()
        val error = assertFailsWith<HeyException.Api> { hey.client { hooks = log }.workflows.stageTopic(41, 8801, 5512) }
        assertEquals(303, error.httpStatus)
        assertEquals("req-select", error.requestId)
        assertEquals(listOf("Workflows.CreateWorkflowStaging:api_error"), log.ended, "one operation, ending with the refused stage selection")
        assertEquals(2, hey.requests.size)
    }

    @Test
    fun theNarrowEventUpdateTakesAGuardRedirectForAnErrorAndDoesNotFollowItToAPage() = runTest {
        val hey = mockHey(
            status(303, headers = mapOf("Location" to "/accounts/1/family_reactivations/new", "X-Request-Id" to "req-guarded")),
            Answer(200, "<html>reactivate</html>", headers = mapOf("Content-Type" to "text/html")),
        )
        val error = assertFailsWith<HeyException.Api> { hey.client().calendarEvents.update(99, CalendarEventUpdate(title = "Standup")) }
        assertEquals(303, error.httpStatus)
        assertEquals("req-guarded", error.requestId)
        assertFalse(error.retryable)
        assertEquals(1, hey.requests.size, "the guard's page is not fetched, so it cannot read as success")
        val request = hey.requests.single()
        assertEquals("/calendar/events/99.json", request.path, "the request is as it was on the wire")
        assertEquals("application/json", request.header("Accept"))
        assertEquals("application/x-www-form-urlencoded", request.header("Content-Type"))
    }

    @Test
    fun aRecordingWriteAnsweredWithNoRecordingIsAnApiError() = runTest {
        val hey = mockHey(Answer(201, "", headers = mapOf("X-Request-Id" to "req-empty")))
        val error = assertFailsWith<HeyException.Api> {
            hey.client().calendarEvents.create(CreateCalendarEventParams(calendarId = 1, title = "Standup", startsAt = "2026-04-06", allDay = true))
        }
        assertEquals(201, error.httpStatus)
        assertEquals("req-empty", error.requestId)
    }

    @Test
    fun theMatcherComparesThePathOnly() {
        val workflow = FormSuccess.redirectsTo("/workflows/8801")
        for (location in listOf(
            "/workflows/8801",
            "/workflows/8801/",
            "/workflows/8801?notice=Saved",
            "https://app.hey.com/workflows/8801",
            "https://elsewhere.example/workflows/8801#top",
        )) {
            assertTrue(workflow.matches(303, location), location)
            assertTrue(workflow.matches(302, location), location)
            assertFalse(workflow.matches(307, location), location)
            assertFalse(workflow.matches(200, location), location)
        }
        for (location in listOf(null, "", "/workflows/88010", "/workflows/8801/edit", "/workflows", "::")) {
            assertFalse(workflow.matches(303, location), "$location")
        }
        assertTrue(FormSuccess.answersDocument().matches(204, null))
        assertFalse(FormSuccess.answersDocument().matches(303, "/workflows/8801"))
    }

    @Test
    fun aHexSegmentIsLowercaseHexadecimalDigits() {
        val post = FormSuccess.redirectsTo("/world/posts/{hex}")
        mapOf(
            "/world/posts/a1b2c3d4" to true,
            "/world/posts/0" to true,
            "https://app.hey.com/world/posts/ffffffff/?welcome=1" to true,
            "/world/posts/new" to false,
            "/world/posts/A1B2C3D4" to false,
            "/world/posts/a1b2-c3d4" to false,
            "/world/posts/" to false,
            "/world/posts/a1b2c3d4/edit" to false,
        ).forEach { (location, ok) -> assertEquals(ok, post.matches(303, location), location) }
        assertTrue(FormSuccess.redirectsTo("/world/posts/{hex}").matches(303, "/world/posts/%61%62"), "the path is decoded first: %61%62 is ab")
    }

    @Test
    fun aCallersValueIsMatchedLiterally() {
        for (token in listOf("*", "#", "{hex}")) {
            val exact = FormSuccess.redirectsToExactly("world", "posts", token)
            assertFalse(exact.matches(303, "/world/posts/a1b2c3d4"), "a token of $token matches only itself")
            assertTrue(exact.matches(303, "/world/posts/" + encodePathSegment(token)), "a token of $token matches itself")
        }
    }

    @Test
    fun theMatcherComparesThePathAsDecoded() {
        val imports = FormSuccess.redirectsTo("/world/lists/*/imports/#")
        mapOf(
            "/world/lists/david@example.com/imports/12" to true,
            "/world/lists/david%40example.com/imports/12" to true,
            "https://app.hey.com/world/lists/david%40example.com/imports/42?x=1" to true,
            "/world/lists//imports/12" to false,
            "/world/lists/david/imports/0" to false,
            "/world/lists/david/imports/new" to false,
            "/world/lists/david/imports/%zz" to false,
        ).forEach { (location, ok) -> assertEquals(ok, imports.matches(302, location), location) }
        assertTrue(FormSuccess.redirectsToExactly("world", "posts", "a+b").matches(303, "/world/posts/a+b"), "a plus in a path is a plus, not a space")
        assertFalse(FormSuccess.redirectsTo("/world/posts/*").matches(303, "/world/posts/%zz"), "an escape that will not decode is no match")
        assertTrue(FormSuccess.redirectsTo("/bulk_replies/#").matches(303, "/bulk_replies/77?notice=100%"), "the query is not read, so a stray % there does not matter")
    }

    @Test
    fun theRawFormSendsStillTakeAnyRedirect() = runTest {
        val guard = status(303, headers = mapOf("Location" to "/accounts/1/reactivation/new", "X-Request-Id" to "req-raw"))
        val hey = mockHey(guard, guard)
        val client = hey.client()
        val answer = client.sendForm(client.form(Method.POST, "/workflows"))
        assertEquals(303, answer.status)
        assertEquals("/accounts/1/reactivation/new", answer.location, "the raw escape hatch knows no success: its caller checks the Location")
        // sendUnit is published and returns on a captured redirect as it always has; its docs
        // say that is no confirmed write. The conveniences never reach it (FormConveniencesTest).
        client.sendUnit(client.form(Method.POST, "/workflows"))
        assertEquals(2, hey.requests.size, "neither redirect is followed")
    }
}
