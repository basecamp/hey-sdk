package com.basecamp.hey.services

import com.basecamp.hey.HeyClient
import com.basecamp.hey.HeyException
import com.basecamp.hey.Response
import com.basecamp.hey.generated.Routes
import com.basecamp.hey.generated.models.CreateReplyRequestContent
import com.basecamp.hey.generated.models.ReplyMessagePayload
import com.basecamp.hey.generated.models.SentMessage
import com.basecamp.hey.json
import com.basecamp.hey.resolveReference
import io.ktor.http.Url
import com.basecamp.hey.generated.services.EntriesService as GeneratedEntriesService

/** A reply, as the reply prefill (`EntriesService.newReply`) hands its parts over. */
data class ReplyContent(
    /**
     * The identity the reply goes out as. HEY resolves a reply's sender from the thread and
     * hands it back as the prefill's sender; pass that id. Zero falls back to the client's
     * default sender, which on a shared address is the wrong identity.
     */
    val actingSenderId: Long = 0,
    /** HEY derives no subject for a reply, so pass the prefill's "Re: …". Empty leaves it off the wire. */
    val subject: String = "",
    /** The reply body alone: HEY appends the quoted original at delivery. */
    val content: String = "",
    val to: List<String> = emptyList(),
    val cc: List<String> = emptyList(),
    val bcc: List<String> = emptyList(),
    /**
     * Once the reply is delivered, move the sender's own posting of the thread to the Imbox:
     * HEY's "Send & Mark Done" for a thread in Reply Later or Set Aside. A reply draft does not send it.
     */
    val markDone: Boolean = false,
    /**
     * Once the reply is delivered, cancel the bubble up on the sender's own posting of the thread:
     * HEY's "Send & Pop" for a bubbled-up thread. A reply draft does not send it.
     */
    val pop: Boolean = false,
    /**
     * Bubble the thread up on this day unless someone replies by then: YYYY-MM-DD, "today" or
     * "tomorrow". HEY's "Send & Bubble Up if no reply"; null asks nothing. A reply draft does not send it.
     */
    val bubbleUpOn: String? = null,
)

/**
 * What Send it again ([EntriesService.sendAgain]) came to, as HEY answers it. Each is an answer,
 * not a failure: a person pressed a button and this is what the press did.
 */
enum class SentAgain {
    /** Pressed now, or pressed before and still on its way: the message goes again (a `204`). */
    PRESSED,

    /**
     * Refused: the person is not the message's writer, the note is not the newest DeliveryError
     * answering it, the message or its thread is no longer held (thrown away, or in the Trash), the
     * account may not send, or the message is not failed, as when it went on a try after the note
     * was written (a `422`).
     */
    REFUSED,

    /** No such message: the id is no entry the person may read, or no DeliveryError answering a message HEY mails (a `404`). */
    NO_SUCH_MESSAGE,
}

/** Entries service with reply conveniences on top of the generated surface (`createReply`, `newReply`, `deleteDraft`, ...). */
class EntriesService(client: HeyClient) : GeneratedEntriesService(client) {
    /**
     * Delivers a reply to an entry. HEY does not reply-all on the caller's behalf, and saves
     * an unaddressed reply as a draft rather than delivering it, so the recipients are
     * required.
     *
     * It answers what HEY said about the delivery, as `MessagesService.send` does. `topicId` is
     * the thread the reply landed on: the one replied to, or — for a reply that breaks out into
     * a thread of its own on a Domains account — the new one.
     *
     * Any redirect sent nothing, and is a [HeyException.Api] whose `httpStatus` is the redirect's;
     * the redirect is not followed. HEY enters a reply as a draft before it delivers it, and answers
     * so for one it then keeps unsent (addressed to no one it could deliver to, the account at its
     * sending limit, or a delivery it could not queue): that draft stays in Drafts, so replying
     * again makes a second one.
     */
    suspend fun reply(entryId: Long, reply: ReplyContent): SentMessage {
        if (!hasRecipients(reply.to, reply.cc, reply.bcc)) {
            throw HeyException.Usage("a reply needs at least one recipient (to, cc or bcc); HEY saves an unaddressed reply as a draft")
        }
        val body = CreateReplyRequestContent(
            actingSenderId = senderFor(reply),
            message = replyPayload(reply),
            entry = deliveredEntry(reply.to, reply.cc, reply.bcc).copy(
                markDone = "true".takeIf { reply.markDone },
                pop = "true".takeIf { reply.pop },
            ).scheduleBubbleUp(reply.bubbleUpOn),
        )
        val operation = client.operation(Routes.CREATE_REPLY, listOf(entryId))
        operation.resourceId(entryId)
        operation.json(body)
        operation.captureRedirects()
        // The redirect is made the error inside the operation, so the hooks hear the error the caller gets.
        operation.quiet()
        return client.asOperation(operation.info) {
            val response = client.execute(operation)
            if (response.status in 300..399) {
                throw entryWriteRedirected(response, entryId, flushes = false, done = "sent", otherwise = sendRedirected("the reply"))
            }
            sentMessageFrom(response)
        }
    }

    /**
     * Saves a reply as a draft instead of delivering it, and answers the draft's entry id. It needs no
     * recipients.
     *
     * HEY answers a saved draft with a 204 and its `Location`. A redirect is no save it can name, and
     * is a [HeyException.Api] whose `httpStatus` is the redirect's; it is not followed.
     */
    suspend fun replyDraft(entryId: Long, reply: ReplyContent): Long {
        val body = CreateReplyRequestContent(
            actingSenderId = senderFor(reply),
            message = replyPayload(reply),
            entry = draftedEntry(reply.to, reply.cc, reply.bcc),
        )
        val operation = client.operation(Routes.CREATE_REPLY, listOf(entryId))
        operation.resourceId(entryId)
        operation.json(body)
        return client.savedDraft(operation, entryId, "HEY did not save the reply draft: it answered with a redirect, not the draft's Location")
    }

    /**
     * Restores an entry: active again if it was ever sent or received, a draft otherwise,
     * whatever status it is in, and answers the thread HEY says it restored it to. Only the
     * entry's status changes, never its topic's: a draft that was its topic's only entry is
     * restored with `TopicsService.restore`, which brings back the topic and the draft
     * together.
     *
     * HEY first sends on an entry Undo Send still holds, as before every entry status change,
     * so this calls no send back (`TopicsService.undoTopicSend` does), and a restored draft
     * keeps its schedule. It is never sent twice. HEY sends only a draft, though: a held
     * message `MessagesService.delete` trashed is not sent, its pending send is dropped, and it
     * comes back an unsent draft.
     *
     * HEY answers a restore with a redirect to the entry's thread, `/topics/{id}`, which this
     * takes as the answer rather than follow ([restoredTopicId]). Any other redirect is HEY
     * restoring nothing, a [HeyException.Api] whose `httpStatus` is the redirect's: one to the
     * draft's editor when it could not hand a held message to delivery (the message is still
     * held), one to the family reactivation page when the account's family organizer has to
     * reactivate it.
     *
     * The generated [restore] follows no redirect, so every answer HEY gives it is an error
     * carrying the 3xx, a restore's included.
     */
    suspend fun restoreEntry(entryId: Long): Long {
        val operation = client.operation(Routes.RESTORE_ENTRY, listOf(entryId))
        operation.resourceId(entryId)
        operation.captureRedirects()
        // The redirect is made the error inside the operation, so the hooks hear the error the caller gets.
        operation.quiet()
        return client.asOperation(operation.info) {
            val response = client.execute(operation)
            redirectLocation(response)?.let(::restoredTopicId)
                ?: throw entryWriteRedirected(
                    response, entryId, flushes = true, done = "restored",
                    otherwise = "HEY answered with a redirect that is not the entry's thread, so nothing is known to be restored",
                )
        }
    }

    /**
     * Send it again on a message HEY gave up delivering: sends the message the DeliveryError note
     * [deliveryErrorId] answers again, by its writer, under the same `Message-ID` and `Date`. The id
     * is the note's, the DeliveryError entry HEY wrote when it gave up, never the message's own.
     *
     * HEY's `204`, `422` and `404` are each the [SentAgain] they mean rather than an error, as a
     * person pressed a button and this is what the press did; any other success is [SentAgain.PRESSED],
     * and any other failure throws as the SDK's other calls do.
     *
     * It is sent once, never resent on a timeout or a `5xx`, as the generated [sendEntryAgain] is:
     * HEY takes a second press while the first is on its way as the same press, but one that arrives
     * after the message went out again and failed meets a newer note and is refused, which would tell
     * the person something that did not happen.
     */
    suspend fun sendAgain(deliveryErrorId: Long): SentAgain {
        val operation = client.operation(Routes.SEND_ENTRY_AGAIN, listOf(deliveryErrorId))
        operation.resourceId(deliveryErrorId)
        // The refusals are answers the caller gets, so the request goes quiet inside an operation that
        // ends with what the caller is handed, as the hooks should hear it.
        operation.quiet()
        return client.asOperation(operation.info) {
            try {
                client.sendUnit(operation)
                SentAgain.PRESSED
            } catch (error: HeyException) {
                when (error.httpStatus) {
                    422 -> SentAgain.REFUSED
                    404 -> SentAgain.NO_SUCH_MESSAGE
                    else -> throw error
                }
            }
        }
    }

    private suspend fun senderFor(reply: ReplyContent): Long =
        if (reply.actingSenderId == 0L) client.defaultSenderId() else reply.actingSenderId

    private fun replyPayload(reply: ReplyContent): ReplyMessagePayload =
        ReplyMessagePayload(subject = reply.subject.ifEmpty { null }, content = reply.content)
}

/**
 * The thread a restore's redirect names, for a caller holding that `Location`: `/topics/{id}`,
 * the thread alone, is a restore, and anything else answers null. A thread with a draft
 * expanded in it (`?expanded_draft=`) is where HEY sends a draft it could not send.
 */
fun restoredTopicId(location: String): Long? {
    val target = resolveReference(ENTRY_LOCATION_BASE, location) ?: return null
    if (target.parameters.contains("expanded_draft")) return null
    val segments = target.encodedPath.trim('/').split('/')
    return if (segments.size == 2 && segments[0] == "topics") segments[1].toLongOrNull()?.takeIf { it > 0 } else null
}

/** The `Location` of a redirect HEY answered with; null for any other answer. */
internal fun redirectLocation(response: Response): String? =
    if (response.status in 300..399) response.header("Location") else null

/**
 * The error for a redirect HEY answered an entry write with in place of making it. [flushes]
 * says the write first sends what Undo Send holds, so a redirect to the draft's editor is that
 * send failing; [done] says in the past tense what the write would have done, and [otherwise]
 * is the message for a redirect with no reading. The redirect's own status is the error's, and
 * the `Location` is not quoted.
 */
internal fun entryWriteRedirected(response: Response, entryId: Long, flushes: Boolean, done: String, otherwise: String): HeyException {
    val segments = redirectLocation(response)
        ?.let { resolveReference(ENTRY_LOCATION_BASE, it) }
        ?.encodedPath?.trim('/')?.split('/')
        .orEmpty()
    val message = when {
        flushes && segments == listOf("messages", entryId.toString(), "edit") ->
            "HEY could not send the message Undo Send holds for entry $entryId, so nothing was $done; the message is still held"
        segments.size == 4 && segments[0] == "accounts" && segments[2] == "family_reactivations" && segments[3] == "new" ->
            "the account is inactive until its family organizer reactivates it, so nothing was $done"
        else -> otherwise
    }
    return HeyException.Api(message, httpStatus = response.status, retryable = false, requestId = response.header("X-Request-Id")).apply {
        // The draft's editor or its thread with the draft expanded (haystack's `EntryResponses`),
        // which are the Locations an undo send answers with; the thread alone, where HEY sends a
        // message sent and since trashed, names no draft.
        if (done == "sent" && (response.status == 302 || response.status == 303)) {
            keptDraftId = redirectLocation(response)?.let(::undoneEntryId)
        }
    }
}

/**
 * Whether [response] is the redirect HEY answers a message it has just published to HEY World
 * with: a 302 or 303 to the post, `/world/posts/{token}`. A 307 or 308 asks for the write again
 * somewhere else, so it is no answer.
 */
internal fun redirectsToWorldPost(response: Response): Boolean {
    if (response.status != 302 && response.status != 303) return false
    val segments = redirectLocation(response)
        ?.let { resolveReference(ENTRY_LOCATION_BASE, it) }
        ?.encodedPath?.trim('/')?.split('/')
        ?: return false
    return segments.size == 3 && segments[0] == "world" && segments[1] == "posts" && isPostToken(segments[2])
}

/**
 * A HEY World post's token: lowercase hex (`SecureRandom.hex`), so `/world/posts/new`, the composer,
 * is no post. Its length is not pinned, so a longer token still reads as the send.
 */
private fun isPostToken(token: String): Boolean = token.isNotEmpty() && token.all { it in '0'..'9' || it in 'a'..'f' }

/** The base a `Location`, often a path rather than a whole URL, is read against: only its path and query are looked at. */
internal val ENTRY_LOCATION_BASE = Url("https://hey.invalid/")
