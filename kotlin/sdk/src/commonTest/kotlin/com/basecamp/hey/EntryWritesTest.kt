package com.basecamp.hey

import com.basecamp.hey.generated.entries
import com.basecamp.hey.generated.models.RenameTopicRequestContent
import com.basecamp.hey.generated.models.SentMessage
import com.basecamp.hey.generated.models.TopicNamePayload
import com.basecamp.hey.generated.messages
import com.basecamp.hey.generated.topics
import com.basecamp.hey.services.DraftContent
import com.basecamp.hey.services.MessageContent
import com.basecamp.hey.services.ReplyContent
import com.basecamp.hey.services.restoredTopicId
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** Entry writes whose redirect says what HEY did, or did not do. */
class EntryWritesTest {
    @Test
    fun aRestoreAnswersTheThreadItRedirectsTo() = runTest {
        for (code in listOf(302, 303)) {
            val hey = mockHey(status(code, headers = mapOf("Location" to "/topics/9")), ok())
            val log = OperationLog()
            assertEquals(9L, hey.client { hooks = log; maxRetries = 3 }.entries.restoreEntry(77))
            assertEquals(1, hey.requests.size, "the redirect is the answer, not followed")
            assertEquals("PUT", hey.requests.single().method)
            assertEquals("/entries/77/status/active.json", hey.requests.single().path)
            assertEquals(listOf("Entries.RestoreEntry:null"), log.ended)
        }
    }

    @Test
    fun aRedirectThatRestoredNothingIsAnErrorThatSaysWhich() = runTest {
        for ((location, says) in listOf(
            "/messages/77/edit" to "could not send the message Undo Send holds",
            "/topics/9?expanded_draft=77" to "not the entry's thread",
            "/accounts/5/family_reactivations/new" to "family organizer",
            "/somewhere/else" to "not the entry's thread",
        )) {
            val hey = mockHey(status(302, headers = mapOf("Location" to location, "X-Request-Id" to "req-1")), ok())
            val log = OperationLog()
            val error = assertFailsWith<HeyException.Api> { hey.client { hooks = log }.entries.restoreEntry(77) }
            assertEquals(302, error.httpStatus, location)
            assertEquals("req-1", error.requestId, location)
            assertFalse(error.retryable, location)
            assertTrue(says in error.message!!, "$location: ${error.message}")
            assertFalse(location in error.message!!, "the Location is not quoted: ${error.message}")
            assertEquals(1, hey.requests.size, location)
            assertEquals(listOf("Entries.RestoreEntry:api_error"), log.ended, "the hooks hear the error the caller gets")
        }
    }

    @Test
    fun aRestoreNeitherFollowsNorResendsA307() = runTest {
        val hey = mockHey(status(307, headers = mapOf("Location" to "/topics/9")), ok())
        val error = assertFailsWith<HeyException> { hey.client { maxRetries = 3 }.entries.restoreEntry(77) }
        assertEquals(307, error.httpStatus)
        assertEquals(1, hey.requests.size)
    }

    @Test
    fun aSpamMarkIsTheAcknowledgementAloneAndARedirectIsNone() = runTest {
        val acknowledged = mockHey(status(204))
        acknowledged.client().entries.markSpam(77)
        assertEquals("/entries/77/status/spam.json", acknowledged.requests.single().path)

        val hey = mockHey(status(302, headers = mapOf("Location" to "/messages/77/edit")), ok())
        val error = assertFailsWith<HeyException> { hey.client().entries.markSpam(77) }
        assertEquals(302, error.httpStatus)
        assertEquals(1, hey.requests.size, "the redirect is not followed")
    }

    @Test
    fun spamRestoreAndHamAreNotResentAfterAFailure() = runTest {
        val hey = mockHey(status(503), status(503), status(503), ok())
        val client = hey.client { maxRetries = 3 }
        assertFailsWith<HeyException> { client.entries.markSpam(77) }
        assertFailsWith<HeyException> { client.entries.restoreEntry(77) }
        assertFailsWith<HeyException> { client.topics.markHam(9) }
        assertEquals(3, hey.requests.size, "each is sent once")
    }

    @Test
    fun aDraftRevisionRedirectedAwaySavedNothing() = runTest {
        for (code in listOf(302, 303)) {
            val hey = mockHey(status(code, headers = mapOf("Location" to "/topics/9")), ok())
            val error = assertFailsWith<HeyException.Api> {
                hey.client().messages.updateDraft(77, DraftContent(subject = "s", content = "c", actingSenderId = 5))
            }
            assertEquals(code, error.httpStatus)
            assertTrue("did not save" in error.message!!, error.message)
            assertEquals(1, hey.requests.size, "the redirect is not followed")
        }
        val saved = mockHey(status(204, headers = mapOf("Location" to "/messages/77/edit")))
        saved.client().messages.updateDraft(77, DraftContent(subject = "s", content = "c", actingSenderId = 5))
        assertEquals(1, saved.requests.size)
    }

    @Test
    fun aSendRedirectedAwaySentNothing() = runTest {
        // Only the editor or the thread with the draft expanded names the draft HEY kept.
        for ((code, location, kept) in listOf(
            Triple(303, "/topics/9", null), Triple(303, "/", null), Triple(303, "/messages/77/edit", 77L),
            Triple(303, "/topics/9?expanded_draft=77#__entry_77", 77L), Triple(302, "https://app.hey.com/topics/9", null),
            Triple(303, "/world/posts/new", null),
        )) {
            val hey = mockHey(status(code, headers = mapOf("Location" to location, "X-Request-Id" to "req-send")), ok("""{"id":77}"""))
            val log = OperationLog()
            val error = assertFailsWith<HeyException.Api> {
                hey.client { hooks = log }.messages.sendDraft(77, DraftContent(subject = "s", content = "c", to = listOf("a@example.com"), actingSenderId = 5))
            }
            assertEquals(code, error.httpStatus, location)
            assertEquals(kept, error.keptDraftId, location)
            assertEquals("req-send", error.requestId, location)
            assertFalse(error.retryable, location)
            assertTrue("did not send" in error.message!!, "$location: ${error.message}")
            assertEquals(1, hey.requests.size, "$location: the redirect is not followed")
            assertEquals(listOf("Messages.UpdateMessage:api_error"), log.ended, "the hooks hear the error the caller gets")
        }
        for ((code, location) in listOf(307 to "/world/posts/1a2b3c4d", 308 to "/world/posts/1a2b3c4d", 307 to "/messages/77/edit")) {
            val hey = mockHey(status(code, headers = mapOf("Location" to location)), ok("""{"id":77}"""))
            val error = assertFailsWith<HeyException> {
                hey.client().messages.sendDraft(77, DraftContent(subject = "s", content = "c", to = listOf("a@example.com"), actingSenderId = 5))
            }
            assertEquals(code, error.httpStatus)
            assertNull((error as? HeyException.Api)?.keptDraftId, "$code $location: a 307 or 308 names no draft HEY kept")
            assertEquals(1, hey.requests.size)
        }
    }

    @Test
    fun aSendToHeyWorldIsItsRedirectToThePost() = runTest {
        for ((code, location) in listOf(303 to "/world/posts/1a2b3c4d?bypass_backlink=true", 302 to "https://app.hey.com/world/posts/1a2b3c4d")) {
            val hey = mockHey(status(code, headers = mapOf("Location" to location)), ok("""{"id":77}"""))
            val log = OperationLog()
            val sent = hey.client { hooks = log }.messages.sendDraft(77, DraftContent(subject = "s", content = "c", to = listOf("world@hey.com"), actingSenderId = 5))
            assertEquals(SentMessage(), sent, location)
            assertEquals(1, hey.requests.size, "$location: the redirect is the answer, not followed")
            assertEquals(listOf("Messages.UpdateMessage:null"), log.ended)
        }
    }

    @Test
    fun aNewMessageOrReplyRedirectedAwaySentNothing() = runTest {
        // The editor and the thread with the draft expanded name the draft HEY kept; nothing else does.
        for ((code, location, kept) in listOf(
            Triple(303, "/messages/77/edit", 77L), Triple(303, "/topics/9?expanded_draft=77", 77L),
            Triple(303, "/topics/9?expanded_draft=77#__entry_77", 77L), Triple(302, "https://app.hey.com/messages/77/edit", 77L),
            Triple(303, "/topics/9", null), Triple(303, "/topics/9?expanded_draft=draft", null), Triple(303, "/messages/0/edit", null),
            Triple(303, "/world/posts/new", null), Triple(307, "/messages/77/edit", null),
            Triple(307, "/world/posts/1a2b3c4d", null), Triple(308, "/world/posts/1a2b3c4d", null),
        )) {
            for (reply in listOf(false, true)) {
                val hey = mockHey(status(code, headers = mapOf("Location" to location, "X-Request-Id" to "req-send")), ok("""{"id":77}"""))
                val log = OperationLog()
                val client = hey.client { hooks = log }
                val error = assertFailsWith<HeyException.Api>("$reply $location") {
                    if (reply) {
                        client.entries.reply(70, ReplyContent(actingSenderId = 5, content = "c", to = listOf("a@example.com")))
                    } else {
                        client.messages.send(MessageContent(subject = "s", content = "c", to = listOf("a@example.com"), actingSenderId = 5))
                    }
                }
                assertEquals(code, error.httpStatus, location)
                assertFalse(error.retryable, location)
                assertEquals("req-send", error.requestId, location)
                assertEquals(kept, error.keptDraftId, "$reply $code $location")
                // A 307 or 308 is refused before it reaches the send, as for sendDraft.
                if (code == 302 || code == 303) assertTrue("did not send" in error.message!!, "$location: ${error.message}")
                assertEquals(1, hey.requests.size, "$location: the redirect is not followed")
                val name = if (reply) "Entries.CreateReply" else "Messages.CreateMessage"
                assertEquals(listOf("$name:api_error"), log.ended, "the hooks hear the error the caller gets")
            }
        }
    }

    @Test
    fun aNewMessageToHeyWorldIsItsRedirectToThePostButAReplyIsNot() = runTest {
        for ((code, location) in listOf(303 to "/world/posts/1a2b3c4d?bypass_backlink=true", 302 to "https://app.hey.com/world/posts/1a2b3c4d")) {
            val hey = mockHey(status(code, headers = mapOf("Location" to location)), ok("""{"id":77}"""))
            val log = OperationLog()
            val sent = hey.client { hooks = log }.messages.send(MessageContent(subject = "s", content = "c", to = listOf("world@hey.com"), actingSenderId = 5))
            assertEquals(SentMessage(), sent, location)
            assertEquals(1, hey.requests.size, "$location: the redirect is the answer, not followed")
            assertEquals(listOf("Messages.CreateMessage:null"), log.ended)

            val replied = mockHey(status(code, headers = mapOf("Location" to location)), ok("""{"id":77}"""))
            val error = assertFailsWith<HeyException.Api> {
                replied.client().entries.reply(70, ReplyContent(actingSenderId = 5, content = "c", to = listOf("world@hey.com")))
            }
            assertEquals(code, error.httpStatus, "$location: HEY's answer to a reply never names a HEY World post")
            assertEquals(1, replied.requests.size)
        }
    }

    @Test
    fun aDraftSaveRedirectedAwaySavedNothing() = runTest {
        for (location in listOf("/topics/9", "/messages/77", "/accounts/5/family_reactivations/new")) {
            for (reply in listOf(false, true)) {
                val hey = mockHey(status(303, headers = mapOf("Location" to location, "X-Request-Id" to "req-save")), ok("""{"id":77}"""))
                val client = hey.client()
                val error = assertFailsWith<HeyException.Api>("$reply $location") {
                    if (reply) {
                        client.entries.replyDraft(70, ReplyContent(actingSenderId = 5))
                    } else {
                        client.messages.createDraft(DraftContent(subject = "s", content = "c", actingSenderId = 5))
                    }
                }
                assertEquals(303, error.httpStatus, location)
                assertEquals("req-save", error.requestId, location)
                assertTrue("save" in error.message!!, "$location: ${error.message}")
                assertEquals(1, hey.requests.size, "$location: the redirect is not followed")
            }
        }
    }

    @Test
    fun aRenameRedirectedToTheTopicItWasMergedIntoRenamedNothing() = runTest {
        val hey = mockHey(status(303, headers = mapOf("Location" to "/topics/10", "X-Request-Id" to "req-rename")), ok("""{"id":10}"""))
        val error = assertFailsWith<HeyException> {
            hey.client().topics.rename(9, RenameTopicRequestContent(topic = TopicNamePayload(name = "New name")))
        }
        assertEquals(303, error.httpStatus)
        assertEquals("req-rename", error.requestId)
        assertEquals(1, hey.requests.size, "the redirect is not followed")
    }

    @Test
    fun theRestoredThreadIsReadOnlyOutOfTheThreadAlone() {
        for (location in listOf("/topics/9", "https://app.hey.com/topics/9", "/topics/9/", "/topics/9?notice=Restored")) {
            assertEquals(9L, restoredTopicId(location), location)
        }
        for (location in listOf(
            "", "/topics", "/topics/0", "/topics/-1", "/topics/abc", "/topics/9/entries",
            "/topics/9?expanded_draft=77", "/messages/77/edit", "/accounts/5/family_reactivations/new",
        )) {
            assertNull(restoredTopicId(location), location)
        }
    }
}
