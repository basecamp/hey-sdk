package com.basecamp.hey.services

import com.basecamp.hey.HeyClient
import com.basecamp.hey.HeyException
import com.basecamp.hey.redactLocation
import com.basecamp.hey.Response
import com.basecamp.hey.generated.Routes
import com.basecamp.hey.generated.models.CreateMessageRequestContent
import com.basecamp.hey.generated.models.MessageAddressed
import com.basecamp.hey.generated.models.MessageEntryPayload
import com.basecamp.hey.generated.models.MessagePayload
import com.basecamp.hey.generated.models.SentMessage
import com.basecamp.hey.json
import io.ktor.http.URLBuilder
import io.ktor.http.encodedPath
import io.ktor.http.takeFrom
import com.basecamp.hey.generated.services.MessagesService as GeneratedMessagesService

/** What `entry.status` carries to keep an entry a draft. Any other value, or omitting it, has HEY deliver it. */
private const val DRAFTED = "drafted"

/** A message to deliver: the subject, the Trix HTML body and the recipients per kind. */
data class MessageContent(
    /** The subject line. */
    val subject: String = "",
    /** The body, as Trix HTML. */
    val content: String = "",
    /** The addresses the message goes to. */
    val to: List<String> = emptyList(),
    /** The addresses copied on it. */
    val cc: List<String> = emptyList(),
    /** The addresses copied on it without the others seeing. */
    val bcc: List<String> = emptyList(),
    /** The identity the message goes out as. Null resolves the client's default sender. */
    val actingSenderId: Long? = null,
    /**
     * Bubble the new thread up on this day unless someone replies by then: YYYY-MM-DD, "today" or
     * "tomorrow". HEY's "Send & Bubble Up if no reply"; null asks nothing.
     */
    val bubbleUpOn: String? = null,
)

/** When a draft goes out, read in UTC, as HEY's API reads every JSON request's times. HEY schedules to the hour. */
data class DeliverySchedule(
    /** `YYYY-MM-DD`, "today" or "tomorrow". */
    val date: String,
    /** 0 through 23. */
    val hour: Int,
)

/**
 * The whole of what a draft carries. HEY revises a draft from the whole of it, so a caller
 * edits by reading the draft, changing fields and sending everything back: empty recipients
 * remove them, and a null schedule clears one already set.
 */
data class DraftContent(
    val subject: String = "",
    val content: String = "",
    val to: List<String> = emptyList(),
    val cc: List<String> = emptyList(),
    val bcc: List<String> = emptyList(),
    /**
     * The identity the draft is saved — and ultimately delivered — as. Null resolves the
     * client's default sender. A caller who chose an alternate identity carries it on every
     * revision, since a revision that leaves it out hands the draft back to the default one.
     */
    val actingSenderId: Long? = null,
    /** When HEY delivers the draft on its own. Null is a draft that waits to be sent. */
    val schedule: DeliverySchedule? = null,
    /**
     * Bubble the thread up on this day unless someone replies by then: YYYY-MM-DD, "today" or
     * "tomorrow". HEY's "Send & Bubble Up if no reply"; only sending the draft sends it, and null
     * asks nothing.
     */
    val bubbleUpOn: String? = null,
    /**
     * Once [MessagesService.sendDraft] delivers a reply drafted in a thread, move the sender's own
     * posting of it to the Imbox: HEY's "Send & Mark Done". Saving a draft ignores it.
     */
    val markDone: Boolean = false,
    /**
     * Once [MessagesService.sendDraft] delivers a reply drafted in a thread, cancel the bubble up
     * on the sender's own posting of it: HEY's "Send & Pop". Saving a draft ignores it.
     */
    val pop: Boolean = false,
)

/** Messages service with delivery and draft conveniences on top of the generated surface (`create`, `update`, `get`, `getEdit`). */
/**
 * A draft as HEY stored it: its entry id, and its [version], the fingerprint HEY's sync names a
 * draft by, which HEY answers a JSON draft save with in `Draft-Fingerprint`. A sync save naming
 * that version keeps its words beside anything saved since, never over it. Null from a HEY that
 * answers none.
 */
data class SavedDraft(val entryId: Long, val version: String?)

class MessagesService(client: HeyClient) : GeneratedMessagesService(client) {
    /**
     * Delivers a new message through HEY's undo-delay window, and answers what HEY said about
     * it: the entry that went out, the thread it started, its subject and whether Undo Send is
     * holding it back. An answer that cannot be read costs the ids rather than the send.
     * Delivery needs somebody to deliver to, so at least one recipient is required.
     *
     * A message addressed to HEY World alone is published there rather than mailed: HEY answers
     * with a redirect to the post, which is the send, and the answer is an empty [SentMessage].
     * Publishing takes a session-equivalent token: under a scoped one HEY refuses the message
     * with an `insufficient_scope` error and writes nothing. An author HEY does not let publish
     * gets an ordinary delivery.
     * Any other redirect sent nothing, and is a [HeyException.Api] whose `httpStatus` is the
     * redirect's; the redirect is not followed. HEY enters a new message as a draft before it
     * delivers it, and answers so for one it then keeps unsent (addressed to no one it could
     * deliver to, the account at its sending limit, or a delivery it could not queue): that draft
     * stays in Drafts, so sending the message again makes a second one.
     */
    suspend fun send(message: MessageContent): SentMessage {
        if (!hasRecipients(message.to, message.cc, message.bcc)) {
            throw HeyException.Usage("a message needs at least one recipient (to, cc or bcc)")
        }
        val body = CreateMessageRequestContent(
            actingSenderId = message.actingSenderId ?: client.defaultSenderId(),
            message = MessagePayload(subject = message.subject, content = message.content),
            entry = deliveredEntry(message.to, message.cc, message.bcc).scheduleBubbleUp(message.bubbleUpOn),
        )
        val operation = client.operation(Routes.CREATE_MESSAGE, emptyList())
        operation.json(body)
        operation.captureRedirects()
        // The redirect is made the error inside the operation, so the hooks hear the error the caller gets.
        operation.quiet()
        return client.asOperation(operation.info) {
            val response = client.execute(operation)
            when {
                redirectsToWorldPost(response) -> SentMessage()
                response.status in 300..399 -> throw entryWriteRedirected(
                    response, 0, flushes = false, done = "sent", otherwise = sendRedirected("the message"),
                )
                else -> sentMessageFrom(response)
            }
        }
    }

    /**
     * Saves a new message as a draft instead of delivering it, and answers the draft's entry
     * id — the id [getEdit], [updateDraft], [sendDraft] and `EntriesService.deleteDraft`
     * take. A draft needs no recipients.
     *
     * HEY answers a saved draft, scheduled or not, with a 204 and its `Location`. A redirect is no
     * save it can name, and is a [HeyException.Api] whose `httpStatus` is the redirect's; it is not
     * followed.
     */
    suspend fun createDraft(draft: DraftContent): Long = createVersionedDraft(draft).entryId

    /** As [createDraft], answering the version HEY stored too. */
    suspend fun createVersionedDraft(draft: DraftContent): SavedDraft {
        val operation = client.operation(Routes.CREATE_MESSAGE, emptyList())
        operation.json(draftedRequest(draft))
        return client.savedVersionedDraft(operation, 0, "HEY did not save the draft: it answered with a redirect, not the draft's Location")
    }

    /**
     * Revises a draft in place from the whole of [draft]. A trashed draft that was never sent
     * is restored by the revision.
     *
     * HEY answers a saved draft with a 204 alone. An entry that is no longer a draft it can
     * revise is answered otherwise, and nothing is saved: one sent and since trashed is
     * redirected to where it was, which this takes as the answer rather than follow, a
     * [HeyException.Api] whose `httpStatus` is the redirect's; one sent and still active, or
     * held by Undo Send, is a 422 saying it was already sent.
     */
    suspend fun updateDraft(entryId: Long, draft: DraftContent) {
        updateVersionedDraft(entryId, draft)
    }

    /** As [updateDraft], answering the version HEY stored. */
    suspend fun updateVersionedDraft(entryId: Long, draft: DraftContent): SavedDraft {
        val operation = client.operation(Routes.UPDATE_MESSAGE, listOf(entryId))
        operation.resourceId(entryId)
        operation.json(draftedRequest(draft))
        operation.captureRedirects()
        // The redirect is made the error inside the operation, so the hooks hear the error the caller gets.
        operation.quiet()
        return client.asOperation(operation.info) {
            val response = client.execute(operation)
            if (response.status in 300..399) {
                throw entryWriteRedirected(
                    response, entryId, flushes = false, done = "saved",
                    otherwise = "HEY did not save the draft: entry $entryId is not a draft it can revise (a message sent and since trashed)",
                )
            }
            SavedDraft(entryId, draftVersionOf(response))
        }
    }

    /**
     * Delivers a draft through HEY's undo-delay window. The revision and the delivery are one
     * request, so the draft's final state rides along. It is never retried, despite the PUT:
     * it triggers a delivery, and a resend after an ambiguous first attempt could send twice.
     *
     * It answers what HEY said about the delivery, as [send] does. The entry that went out is
     * normally the draft itself; a draft that breaks out into a thread of its own on a Domains
     * account goes out as a new entry, and `id` names that one. A draft addressed to HEY World
     * alone is published there rather than mailed: HEY answers with a redirect to the post, which
     * is the send, and the answer is an empty [SentMessage].
     * Publishing takes a session-equivalent token: under a scoped one HEY refuses the message
     * with an `insufficient_scope` error and writes nothing. An author HEY does not let publish
     * gets an ordinary delivery.
     *
     * Any other redirect sent nothing, and is a [HeyException.Api] whose `httpStatus` is the
     * redirect's; the redirect is not followed. HEY answers so for an entry it will not revise (a
     * message sent and since trashed) and for a draft it kept unsent (addressed to no one it could
     * deliver to, the account at its sending limit, or a delivery it could not queue).
     */
    suspend fun sendDraft(entryId: Long, draft: DraftContent): SentMessage {
        if (!hasRecipients(draft.to, draft.cc, draft.bcc)) {
            throw HeyException.Usage("sending a draft needs at least one recipient (to, cc or bcc)")
        }
        val body = CreateMessageRequestContent(
            actingSenderId = draft.actingSenderId ?: client.defaultSenderId(),
            message = MessagePayload(subject = draft.subject, content = draft.content),
            entry = deliveredEntry(draft.to, draft.cc, draft.bcc).scheduleBubbleUp(draft.bubbleUpOn).copy(
                markDone = "true".takeIf { draft.markDone },
                pop = "true".takeIf { draft.pop },
            ),
        )
        val operation = client.operation(Routes.UPDATE_MESSAGE, listOf(entryId))
        operation.resourceId(entryId)
        operation.json(body)
        operation.idempotent(false)
        operation.captureRedirects()
        // The redirect is made the error inside the operation, so the hooks hear the error the caller gets.
        operation.quiet()
        return client.asOperation(operation.info) {
            val response = client.execute(operation)
            when {
                redirectsToWorldPost(response) -> SentMessage()
                response.status in 300..399 -> throw entryWriteRedirected(
                    response, entryId, flushes = false, done = "sent",
                    otherwise = "HEY did not send entry $entryId: it answered with a redirect, not the sent message (a message sent and since trashed, or a draft HEY kept unsent)",
                )
                else -> sentMessageFrom(response)
            }
        }
    }

    private suspend fun draftedRequest(draft: DraftContent): CreateMessageRequestContent {
        var entry = draftedEntry(draft.to, draft.cc, draft.bcc)
        draft.schedule?.let { schedule ->
            entry = entry.copy(
                scheduledDelivery = "true",
                scheduledDeliveryAtDate = schedule.date,
                scheduledDeliveryAtHour = schedule.hour.toString(),
            )
        }
        return CreateMessageRequestContent(
            actingSenderId = draft.actingSenderId ?: client.defaultSenderId(),
            message = MessagePayload(subject = draft.subject, content = draft.content),
            entry = entry,
        )
    }
}

/** The error message for a redirect HEY answered a new message or a reply with in place of the sent message. */
internal fun sendRedirected(what: String): String =
    "HEY did not send $what: it answered with a redirect, not the sent message, as it does when it keeps it as an unsent draft " +
        "(addressed to no one it could deliver to, the account at its sending limit, or a delivery it could not queue)"

/**
 * Sends a draft save and answers the draft's entry id out of its `Location`. The route follows no
 * redirect, and one is the error, made inside the operation so the hooks hear the error the caller gets.
 */
internal suspend fun HeyClient.savedDraft(operation: com.basecamp.hey.Operation, entryId: Long, otherwise: String): Long =
    savedVersionedDraft(operation, entryId, otherwise).entryId

/** As [savedDraft], with the version HEY answered ([draftVersionOf]). */
internal suspend fun HeyClient.savedVersionedDraft(operation: com.basecamp.hey.Operation, entryId: Long, otherwise: String): SavedDraft {
    operation.captureRedirects()
    operation.quiet()
    return asOperation(operation.info) {
        val response = execute(operation)
        if (response.status in 300..399) {
            throw entryWriteRedirected(response, entryId, flushes = false, done = "saved", otherwise = otherwise)
        }
        SavedDraft(entryIdFromLocation(response), draftVersionOf(response))
    }
}

/** The version a draft save answers in `Draft-Fingerprint`, or null where HEY answered none. */
internal fun draftVersionOf(response: com.basecamp.hey.Response): String? =
    response.header("Draft-Fingerprint")?.takeIf { it.isNotBlank() }

internal fun hasRecipients(to: List<String>, cc: List<String>, bcc: List<String>): Boolean =
    to.isNotEmpty() || cc.isNotEmpty() || bcc.isNotEmpty()

/** The entry of a message HEY delivers, whose recipient kinds are the ones that name somebody. */
/**
 * Asks HEY to bubble the thread up on a day unless someone replies by then: HEY's "Send & Bubble Up
 * if no reply". A null or empty day asks nothing.
 */
internal fun MessageEntryPayload.scheduleBubbleUp(on: String?): MessageEntryPayload =
    if (on.isNullOrEmpty()) this else copy(scheduledBubbleUp = "true", scheduledBubbleUpOn = on)

internal fun deliveredEntry(to: List<String>, cc: List<String>, bcc: List<String>): MessageEntryPayload =
    MessageEntryPayload(
        addressed = MessageAddressed(
            directly = to.ifEmpty { null },
            copied = cc.ifEmpty { null },
            blindcopied = bcc.ifEmpty { null },
        ),
    )

/**
 * The entry of a message HEY keeps as a draft. Every recipient kind is present, empty ones
 * included: a draft addressed to nobody yet is the normal case, and on a revision an empty
 * list is how recipients are removed.
 */
internal fun draftedEntry(to: List<String>, cc: List<String>, bcc: List<String>): MessageEntryPayload =
    MessageEntryPayload(
        addressed = MessageAddressed(directly = to, copied = cc, blindcopied = bcc),
        status = DRAFTED,
    )

/**
 * What HEY answered for a message it has just delivered — a new message, a reply or a sent
 * draft. By the time it is read the message has gone out, so an answer that cannot be read costs
 * the ids rather than the send: a caller told the send failed would send it again. The routes
 * are `lenientSuccess` (ADR-005), so a body the client would not hold or lost mid-read arrives
 * here as no body, and one that does not decode is read as `{}`. A HEY
 * that predates the ids answers `{}` — or, while Undo Send holds the delivery back, only the
 * undo members, and `delayed` is read from `undoAction` there, since an undo is only offered
 * while the delivery is delayed.
 */
internal fun sentMessageFrom(response: Response): SentMessage {
    val sent = runCatching { response.json(SentMessage.serializer()) }.getOrNull() ?: SentMessage()
    return if (sent.delayed == null && sent.undoAction != null) sent.copy(delayed = true) else sent
}

/** The entry id out of the `Location` a draft save answers with: the save serves no body, so the header is the only place the id is named. */
internal fun entryIdFromLocation(response: Response): Long {
    val location = response.header("Location")
        ?: throw HeyException.Api("draft saved but the response named no Location; cannot report the draft's id", httpStatus = response.status, retryable = false)
    val path = runCatching { URLBuilder(response.url).takeFrom(location).build().encodedPath }.getOrNull()
        ?: throw HeyException.Api("draft saved but its Location \"${redactLocation(location)}\" is unreadable", httpStatus = response.status, retryable = false)
    val entryId = path.trimEnd('/').substringAfterLast('/').toLongOrNull()
    if (entryId == null || entryId <= 0) {
        throw HeyException.Api("draft saved but its Location \"${redactLocation(location)}\" names no entry id", httpStatus = response.status, retryable = false)
    }
    return entryId
}
