package com.basecamp.hey

import com.basecamp.hey.generated.world
import com.basecamp.hey.services.WORLD_ADDRESS
import com.basecamp.hey.services.importFilename
import com.basecamp.hey.services.subscriberImportBody
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue
import kotlinx.coroutines.test.runTest

private const val POST = """{"post":{"id":42,"token":"a1b2c3d4","subject":"On writing even less","summary":"Less","content":"<p>Less</p>","list_email_address":"david@example.com","delivered":false,"deliverable":true,"pinned_at":null,"url":"https://world.hey.com/david/less-a1b2c3d4","created_at":"2026-12-01T10:00:00Z","updated_at":"2026-12-11T10:00:00Z"}}"""

class WorldServiceTest {
    private val csv = "email_address\njane.dawson@example.com\n"

    @Test
    fun publishingAddressesTheWorldAndAnswersThePostToken() = runTest {
        val hey = mockHey(ok(IDENTITY), status(302, headers = mapOf("Location" to "/world/posts/a1b2c3d4")))
        val log = OperationLog()
        val token = hey.client { hooks = log }.world.publish("On writing less", "<div>Fewer words, more meaning.</div>")
        assertEquals("a1b2c3d4", token)
        val request = hey.requests[1]
        assertEquals("POST", request.method)
        assertEquals("/messages", request.path)
        assertEquals(BROWSER_ACCEPT_HEADER, request.header("Accept"))
        assertEquals(
            listOf(
                "acting_sender_id" to "100",
                "message[subject]" to "On writing less",
                "message[content]" to "<div>Fewer words, more meaning.</div>",
                "entry[addressed][directly]" to WORLD_ADDRESS,
                "entry[status]" to "active",
            ),
            formPairs(request.body),
        )
        assertEquals("World.PublishWorldPost:world_post:true:null", log.started.last())
    }

    @Test
    fun aMessageThatDidNotBecomeAPostSaysWhereItLanded() = runTest {
        val hey = mockHey(ok(IDENTITY), status(302, headers = mapOf("Location" to "/messages/4471829/edit?notice=x", "X-Request-Id" to "req-draft")))
        val log = OperationLog()
        val refused = assertFailsWith<HeyException.Api> { hey.client { hooks = log }.world.publish("On writing less", "<div>Fewer words.</div>") }
        assertEquals("HEY answered HTTP 302 to /messages/4471829/edit, not this write's success answer, so the write is not confirmed", refused.message)
        assertEquals(302, refused.httpStatus)
        assertEquals("req-draft", refused.requestId)
        assertEquals("World.PublishWorldPost:api_error", log.ended.last(), "the hooks hear the failure the caller gets")
    }

    @Test
    fun thePostTokenIsThePostsOwnSegment() = runTest {
        val hey = mockHey(ok(IDENTITY), status(303, headers = mapOf("Location" to "https://app.hey.com/world/posts/a1b2c3d4/?welcome=1")), status(302, headers = mapOf("Location" to "/world/posts")), status(302, headers = mapOf("Location" to "/world/posts/a1b2c3d4/edit")))
        val client = hey.client()
        assertEquals("a1b2c3d4", client.world.publish("Hello", "World"), "the origin, a trailing slash and the query are not the token")
        for (attempt in 1..2) {
            val elsewhere = assertFailsWith<HeyException.Api> { client.world.publish("Hello", "World") }
            assertEquals(302, elsewhere.httpStatus, "a redirect under /world/posts deeper or shallower than a post is no post")
        }
    }

    @Test
    fun anEditSendsJsonAndLeavesOutWhatItWasNotGiven() = runTest {
        val hey = mockHey(ok(POST), ok(POST))
        val log = OperationLog()
        val world = hey.client { hooks = log }.world
        world.updatePost("a1b2c3d4", subject = "On writing even less")
        world.updatePost("a1b2c3d4", "", "")
        val request = hey.requests[0]
        assertEquals("PATCH", request.method)
        assertEquals("/world/posts/a1b2c3d4.json", request.path)
        assertEquals("""{"world_post":{"subject":"On writing even less"}}""", request.body, "a null content is left off the wire")
        assertEquals("""{"world_post":{"subject":"","content":""}}""", hey.requests[1].body, "an empty subject and content are sent, which clears them")
        assertEquals(listOf("World.UpdateWorldPost:world_post:true:null", "World.UpdateWorldPost:world_post:true:null"), log.started)
    }

    @Test
    fun deletingAndPinningAPostNameItByItsToken() = runTest {
        val hey = mockHey(status(204), status(204), status(204))
        val world = hey.client().world
        world.pinPost("a1b2c3d4")
        world.unpinPost("a1b2c3d4")
        world.deletePost("a1b2c3d4")
        assertEquals(
            listOf("POST /world/posts/a1b2c3d4/pins.json", "DELETE /world/posts/a1b2c3d4/pins.json", "DELETE /world/posts/a1b2c3d4.json"),
            hey.requests.map { "${it.method} ${it.path}" },
        )
    }

    @Test
    fun aPostIsReadWithItsContent() = runTest {
        val hey = mockHey(ok(POST))
        val post = hey.client().world.getPost("a1b2c3d4").post
        assertEquals("a1b2c3d4", post.token)
        assertEquals("/world/posts/a1b2c3d4.json", hey.requests.single().path)
    }

    @Test
    fun subscribersExportAsTheCsvHeyStreamed() = runTest {
        val hey = mockHey(Answer(200, csv, headers = mapOf("Content-Type" to "text/csv")))
        val log = OperationLog()
        val exported = hey.client { hooks = log }.world.exportSubscribers("david@example.com")
        assertEquals(csv, exported.decodeToString())
        val request = hey.requests.single()
        assertEquals("GET", request.method)
        assertEquals("/world/lists/david%40example.com/export.csv", request.path, "the list is named by an address, escaped as a path parameter is")
        assertEquals("text/csv", request.header("Accept"))
        assertEquals(listOf("World.ExportWorldSubscribers:world_list:false:null"), log.started)
    }

    @Test
    fun anImportUploadsTheCsvAsThePartHeyReads() = runTest {
        val hey = mockHey(status(302, headers = mapOf("Location" to "/world/lists/david@example.com/imports/1")))
        val log = OperationLog()
        hey.client { hooks = log }.world.importSubscribers("david@example.com", "subscribers.csv", csv.encodeToByteArray())
        val request = hey.requests.single()
        assertEquals("POST", request.method)
        assertEquals("/world/lists/david%40example.com/imports", request.path)
        val contentType = request.header("Content-Type").orEmpty()
        assertTrue(contentType.startsWith("multipart/form-data; boundary="), contentType)
        val boundary = contentType.removePrefix("multipart/form-data; boundary=")
        assertEquals(
            "--$boundary\r\nContent-Disposition: form-data; name=\"world_list_import[source]\"; filename=\"subscribers.csv\"\r\nContent-Type: application/octet-stream\r\n\r\n$csv\r\n--$boundary--\r\n",
            request.body,
        )
        assertEquals(listOf("World.ImportWorldSubscribers:world_list:true:null"), log.started)
    }

    /**
     * HEY sends a file it refuses back to the upload form, and an account it holds back to a page
     * of its own: neither is an import, and each is an error with its status and request id.
     */
    @Test
    fun anImportRedirectedAnywhereButTheImportIsAnError() = runTest {
        for (location in listOf(
            "/world/lists/david@example.com/imports/new",
            "/accounts/5/family_reactivations/new",
            "/world/lists/david@example.com/imports",
        )) {
            val hey = mockHey(status(303, headers = mapOf("Location" to location, "X-Request-Id" to "req-import")))
            val error = assertFailsWith<HeyException.Api>(location) {
                hey.client().world.importSubscribers("david@example.com", "", "email_address\n".encodeToByteArray())
            }
            assertEquals(303, error.httpStatus, location)
            assertEquals("req-import", error.requestId, location)
            assertEquals(1, hey.requests.size, location)
        }
    }

    @Test
    fun anImportWithoutACsvNameGetsOne() {
        assertEquals("subscribers.csv", importFilename(""))
        assertEquals("people.csv", importFilename("people"))
        assertEquals("people.csv", importFilename("people.csv"))
        assertEquals("PEOPLE.CSV.csv", importFilename("PEOPLE.CSV"), "the suffix check is case-sensitive, as Go's is")
        val (_, body) = subscriberImportBody("say \"hi\"\\now", ByteArray(0))
        assertTrue(body.decodeToString().contains("filename=\"say \\\"hi\\\"\\\\now.csv\""), "a quote or backslash in the name is escaped rather than ending the field")
    }

    @Test
    fun anImportFilenameWithALineBreakIsRefusedBeforeAnythingIsSent() = runTest {
        val hey = mockHey()
        for (filename in listOf("a\r\nContent-Type: text/html\r\n", "a\nb.csv", "a\rb")) {
            assertFailsWith<HeyException.Usage> { hey.client().world.importSubscribers("list@example.com", filename, "x".encodeToByteArray()) }
        }
        assertEquals(0, hey.requests.size)
    }
}
