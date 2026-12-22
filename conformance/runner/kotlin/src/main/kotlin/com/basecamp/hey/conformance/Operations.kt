package com.basecamp.hey.conformance

import com.basecamp.hey.CalendarDate
import com.basecamp.hey.HeyClient
import com.basecamp.hey.HeyException
import com.basecamp.hey.Page
import com.basecamp.hey.SensitiveString
import com.basecamp.hey.TokenProvider
import com.basecamp.hey.generated.*
import com.basecamp.hey.generated.models.AddPostingsToBoxGroupRequestContent
import com.basecamp.hey.generated.models.BulkReplyMessagePayload
import com.basecamp.hey.generated.models.BulkReplyRequestContent
import com.basecamp.hey.generated.models.BulkUpdateClearancesRequestContent
import com.basecamp.hey.generated.models.CalendarEventReply
import com.basecamp.hey.generated.models.CreateIcalFileUploadRequestContent
import com.basecamp.hey.generated.models.EntryIcalEventReply
import com.basecamp.hey.generated.models.IcalFileUpload
import com.basecamp.hey.generated.models.CalendarTodoPayload
import com.basecamp.hey.generated.models.ClipParams
import com.basecamp.hey.generated.models.CollectionParams
import com.basecamp.hey.generated.models.ContactAvatarPayload
import com.basecamp.hey.generated.models.ContactAvatarRequestContent
import com.basecamp.hey.generated.models.ContactNotePayload
import com.basecamp.hey.generated.models.ContactNoteRequestContent
import com.basecamp.hey.generated.models.ContactPayload
import com.basecamp.hey.generated.models.ContactRequestContent
import com.basecamp.hey.generated.models.CreateBoxDesignationRequestContent
import com.basecamp.hey.generated.models.CreateBoxGroupRequestContent
import com.basecamp.hey.generated.models.CreateCalendarTodoRequestContent
import com.basecamp.hey.generated.models.CreateClipRequestContent
import com.basecamp.hey.generated.models.CreateCollectionRequestContent
import com.basecamp.hey.generated.models.CreateContactRequestContent
import com.basecamp.hey.generated.models.CreateDirectUploadRequestContent
import com.basecamp.hey.generated.models.CreateFolderForPostingsRequestContent
import com.basecamp.hey.generated.models.CreateFolderRequestContent
import com.basecamp.hey.generated.models.CreateMessageRequestContent
import com.basecamp.hey.generated.models.CreateReplyRequestContent
import com.basecamp.hey.generated.models.CreateSnippetRequestContent
import com.basecamp.hey.generated.models.CreateSudoSessionRequestContent
import com.basecamp.hey.generated.models.CreateAccountDeletionRequestContent
import com.basecamp.hey.generated.models.CreateAccountExportRequestContent
import com.basecamp.hey.generated.models.CreateAccountFamilyInvitationAcceptanceRequestContent
import com.basecamp.hey.generated.models.CreateDevicePayload
import com.basecamp.hey.generated.models.CreateDeviceRequestContent
import com.basecamp.hey.generated.models.UpdateDevicePayload
import com.basecamp.hey.generated.models.UpdateDeviceRequestContent
import com.basecamp.hey.generated.models.CreateTokenRequestContent
import com.basecamp.hey.generated.models.CreateTopicCommentRequestContent
import com.basecamp.hey.generated.models.CreateWorkflowStageRequestContent
import com.basecamp.hey.generated.models.CreateWorkflowStagingRequestContent
import com.basecamp.hey.generated.models.DirectUploadBlob
import com.basecamp.hey.generated.models.FilePostingsRequestContent
import com.basecamp.hey.generated.models.FolderParams
import com.basecamp.hey.generated.models.FolderPayload
import com.basecamp.hey.generated.models.HabitPayload
import com.basecamp.hey.generated.models.HabitRequestContent
import com.basecamp.hey.generated.models.JournalEntryPayload
import com.basecamp.hey.generated.models.MarkPostingsRequestContent
import com.basecamp.hey.generated.models.MergeContactsRequestContent
import com.basecamp.hey.generated.models.MessagePayload
import com.basecamp.hey.generated.models.MovePostingsRequestContent
import com.basecamp.hey.generated.models.MoveStickyRequestContent
import com.basecamp.hey.generated.models.MoveTopicRequestContent
import com.basecamp.hey.generated.models.MoveWorkflowStagingRequestContent
import com.basecamp.hey.generated.models.RenameTopicRequestContent
import com.basecamp.hey.generated.models.ReplyMessagePayload
import com.basecamp.hey.generated.models.ReplyToCalendarEventRequestContent
import com.basecamp.hey.generated.models.ReplyToEntryIcalEventRequestContent
import com.basecamp.hey.generated.models.RevokeTokenRequestContent
import com.basecamp.hey.generated.models.SchedulePostingsBubbleUpRequestContent
import com.basecamp.hey.generated.models.SnippetParams
import com.basecamp.hey.generated.models.StickyPayload
import com.basecamp.hey.generated.models.StickyRequestContent
import com.basecamp.hey.generated.models.TimeTrackRequestContent
import com.basecamp.hey.generated.models.TopicCommentPayload
import com.basecamp.hey.generated.models.TopicNamePayload
import com.basecamp.hey.generated.models.TrashPostingsRequestContent
import com.basecamp.hey.generated.models.UpdateClearanceRequestContent
import com.basecamp.hey.generated.models.UpdateContactClearanceRequestContent
import com.basecamp.hey.generated.models.UpdateJournalEntryRequestContent
import com.basecamp.hey.generated.models.UpdateMyClearanceRequestContent
import com.basecamp.hey.generated.models.UpdateTimeTrackPayload
import com.basecamp.hey.generated.models.UpdateTimeTrackRequestContent
import com.basecamp.hey.generated.models.UpdateWorkflowRequestContent
import com.basecamp.hey.generated.models.UpdateWorkflowStageRequestContent
import com.basecamp.hey.generated.models.WorkflowParams
import com.basecamp.hey.generated.models.WorkflowStageParams
import com.basecamp.hey.generated.models.WorkflowStagingPayload
import com.basecamp.hey.generated.services.AdvancedSearchOptions
import com.basecamp.hey.generated.services.GetBoxPostingChangesOptions
import com.basecamp.hey.generated.services.GetBundleUnseenPostingsOptions
import com.basecamp.hey.generated.services.GetCalendarRecordingsOptions
import com.basecamp.hey.generated.services.ListEntryIcalEventsOptions
import com.basecamp.hey.generated.services.GetCollectionOptions
import com.basecamp.hey.generated.services.GetWorldListOptions
import com.basecamp.hey.generated.services.GetContactOptions
import com.basecamp.hey.generated.services.GetTopicNettingsOptions
import com.basecamp.hey.generated.services.ListAddressableContactsOptions
import com.basecamp.hey.generated.services.ListAttendableContactsOptions
import com.basecamp.hey.generated.services.ListContactAttachmentsOptions
import com.basecamp.hey.generated.services.ListContactEmailsFromOptions
import com.basecamp.hey.generated.services.ListContactEmailsToOptions
import com.basecamp.hey.generated.services.ListDomainAttachmentsOptions
import com.basecamp.hey.generated.services.SyncEntryIcalEventOptions
import com.basecamp.hey.generated.services.ListStickiesOptions
import com.basecamp.hey.generated.services.TrashTopicOptions
import com.basecamp.hey.generated.services.UnfilePostingsOptions
import com.basecamp.hey.generated.world
import com.basecamp.hey.nextPage
import com.basecamp.hey.services.CalendarEventUpdate
import com.basecamp.hey.services.DraftContent
import com.basecamp.hey.services.MessageContent
import com.basecamp.hey.services.OccurrenceId
import com.basecamp.hey.services.OccurrenceScope
import com.basecamp.hey.services.ReplyContent
import com.basecamp.hey.services.StickySize
import com.basecamp.hey.services.UpdateCalendarEventParams
import com.basecamp.hey.services.UpdateCollectionParams
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import kotlin.random.Random
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant
import kotlinx.io.files.Path
import kotlinx.io.files.SystemFileSystem
import kotlinx.io.files.SystemTemporaryDirectory
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.serializer

private const val CONFORMANCE_TOKEN = "conformance-test-token"
private const val REFRESHED_TOKEN = "conformance-refreshed-token"

private val json = Json { encodeDefaults = true; explicitNulls = false }

/** What an operation answered, in a shape the assertions can read: the parsed model as JSON, plus a page's metadata. */
sealed class Outcome {
    object Unit : Outcome()
    class Json(val value: JsonElement) : Outcome()
    class Page(val value: JsonElement, val nextPage: String?, val totalCount: Long?, val nextUrlCheck: Result<kotlin.Unit>?) : Outcome()

    fun body(): JsonElement? = when (this) {
        Unit -> null
        is Json -> value
        is Page -> value
    }
}

/**
 * Builds the client the case asks for and runs its operation as many times as
 * `repeatOperation` says, answering what the last run did. A case at the generated layer
 * goes on past a run that failed with a status HEY answered, as the Go runner's generated
 * client does; any other failure ends the case. Each refresh the client asks for is counted in [refreshes].
 */
suspend fun executeCase(case: TestCase, baseUrl: String, refreshes: AtomicInteger, received: () -> Int = { 0 }): Result<Outcome> {
    val client = runCatching { clientFor(case, baseUrl, refreshes, received) }.getOrElse { return Result.failure(it) }
    // The calls before the case's own, on the same client; one that fails fails the case
    // rather than standing in for the outcome its assertions read.
    for (call in case.priorCalls) {
        runCatching { execute(client, case.prior(call)) }.exceptionOrNull()?.let { error ->
            throw AssertionFailure("prior call ${call.operation} failed: ${error::class.simpleName}: ${error.message}")
        }
    }
    var outcome: Result<Outcome> = Result.success(Outcome.Unit)
    repeat(case.runs) {
        outcome = runCatching { execute(client, case) }
        val error = outcome.exceptionOrNull()
        if (error != null) {
            val answered = !case.isHeyLayer && (error as? HeyException)?.httpStatus != null
            if (!answered) return outcome
        }
    }
    return outcome
}

/** The client layer the case exercises. */
suspend fun clientFor(case: TestCase, baseUrl: String, refreshes: AtomicInteger = AtomicInteger(), received: () -> Int = { 0 }): HeyClient {
    val credentials = ConformanceCredentials(case.configOverrides.refreshableCredentials, refreshes, case.configOverrides.signingFailsAfter, received)
    val timeout = case.configOverrides.timeoutMs?.milliseconds
    return when {
        case.isHeyLayer -> HeyClient {
            this.baseUrl = baseUrl
            accessToken(credentials)
            timeout?.let { this.timeout = it }
            maxRetries = case.configOverrides.maxRetries ?: 0
            case.configOverrides.baseDelayMs?.let { baseRetryDelay = it.milliseconds }
            enableCache = case.configOverrides.cacheEnabled
        }
        case.configOverrides.accountId != null -> HeyClient {
            this.baseUrl = baseUrl
            accessToken(credentials)
            timeout?.let { this.timeout = it }
            maxRetries = 0
        }.forAccount(case.configOverrides.accountId)
        else -> HeyClient {
            this.baseUrl = baseUrl
            accessToken(credentials)
            timeout?.let { this.timeout = it }
            maxRetries = 3
            baseRetryDelay = 1.seconds
            maxRetryDelay = 30.seconds
        }
    }
}

/**
 * The token every request goes out with. A refreshable one is swapped for the refreshed token on a 401.
 * Every refresh asked for is counted, whether or not it succeeds.
 */
private class ConformanceCredentials(
    private val refreshable: Boolean,
    private val refreshes: AtomicInteger,
    /** Once the server has received this many requests, every signing fails (`signingFailsAfter`). */
    private val signingFailsAfter: Int?,
    private val received: () -> Int,
) : TokenProvider {
    private val token = AtomicReference(CONFORMANCE_TOKEN)

    override suspend fun accessToken(): String {
        if (signingFailsAfter != null && received() >= signingFailsAfter) {
            throw HeyException.Network("signing failed", hint = "the conformance credentials fail once the server has received $signingFailsAfter requests", retryable = true)
        }
        return token.get()
    }

    override suspend fun refresh(): Boolean {
        refreshes.incrementAndGet()
        if (!refreshable) return false
        token.set(REFRESHED_TOKEN)
        return true
    }
}

private suspend fun execute(client: HeyClient, case: TestCase): Outcome = when {
    case.requestOptions != CaseRequestOptions() && case.operation !in REQUEST_OPTION_OPERATIONS ->
        throw HeyException.Usage("requestOptions are not passed on for ${case.operation}; add its arm to REQUEST_OPTION_OPERATIONS")
    case.isHeyLayer -> executeHeyOperation(client, case)
    case.configOverrides.accountId != null -> executeAccountScopedOperation(client, case)
    else -> executeOperation(client, case)
}

private inline fun <reified T> asJson(value: T): Outcome = Outcome.Json(json.encodeToJsonElement(serializer<T>(), value))

private suspend inline fun <reified T> page(client: HeyClient, result: Page<T>, follow: Boolean): Outcome {
    val check = if (follow) runCatching { client.nextPage(result); Unit } else null
    return Outcome.Page(json.encodeToJsonElement(serializer<T>(), result.value), result.nextPage, result.totalCount, check)
}

private fun unknown(operation: String): Nothing = throw HeyException.Usage("unknown operation: $operation")

private suspend fun executeOperation(client: HeyClient, case: TestCase): Outcome {
    val path = case.pathParams
    val query = case.queryParams
    val body = case.requestBody
    val follow = case.followsNextPage

    return when (case.operation) {
        "GetIdentity" -> asJson(client.identity.get())
        "GetNavigation" -> asJson(client.identity.getNavigation())

        "ListBoxes" -> page(client, client.boxes.list(requestOptions = case.requestOptions.options), follow)
        "GetBox" -> page(client, client.boxes.get(path.int64("boxId")), follow)
        "GetBoxPostingChanges" -> page(
            client,
            client.postings.getBoxChanges(
                path.int64("boxId"),
                query.string("since"),
                GetBoxPostingChangesOptions(v = query.nonEmptyString("v"), page = query.nonEmptyString("page")),
            ),
            follow,
        )
        "GetImbox" -> asJson(client.boxes.getImbox())
        "GetFeedbox" -> asJson(client.boxes.getFeedbox())
        "GetTrailbox" -> asJson(client.boxes.getTrailbox())
        "GetAsidebox" -> asJson(client.boxes.getAsidebox())
        "GetLaterbox" -> asJson(client.boxes.getLaterbox())
        "GetBubblebox" -> asJson(client.boxes.getBubblebox())

        "RenameTopic" -> {
            client.topics.rename(path.int64("topicId"), RenameTopicRequestContent(topic = TopicNamePayload(name = body.string("name"))))
            Outcome.Unit
        }
        "GetTopic" -> asJson(client.topics.get(path.int64("topicId")))
        "GetTopicNotificationBell" -> asJson(client.topics.getNotificationBell(path.int64("topicId")))
        "EnableTopicNotificationBell" -> {
            client.topics.enableNotificationBell(path.int64("topicId"))
            Outcome.Unit
        }
        "DisableTopicNotificationBell" -> {
            client.topics.disableNotificationBell(path.int64("topicId"))
            Outcome.Unit
        }
        "GetTopicEntries" -> page(client, client.topics.getEntries(path.int64("topicId")), follow)
        "GetTopicCommentAudience" -> asJson(client.topics.getCommentAudience(path.int64("topicId")))
        "CreateTopicComment" -> asJson(client.topics.createComment(path.int64("topicId"), CreateTopicCommentRequestContent(comment = TopicCommentPayload(content = body.string("content")))))
        "GetSentTopics" -> page(client, client.topics.getSent(), follow)
        "GetSpamTopics" -> page(client, client.topics.getSpam(), follow)
        "GetScreenedOutTopics" -> page(client, client.contacts.getScreenedOutTopics(), follow)
        "GetCatchall" -> asJson(client.accounts.getCatchall(path.int64("accountId")))
        "ToggleCatchall" -> asJson(client.accounts.toggleCatchall(path.int64("accountId")))
        "GetTopicNettings" -> asJson(client.topics.getNettings(GetTopicNettingsOptions(after = query.stringOrNull("after"))))
        "GetTrashTopics" -> page(client, client.topics.getTrash(), follow)
        "GetEverythingTopics" -> page(client, client.topics.getEverything(), follow)

        "CreateToken" -> asJson(
            client.oauth.createToken(
                CreateTokenRequestContent(
                    grantType = body.string("grant_type"),
                    clientId = body.string("client_id"),
                    installId = body.string("install_id"),
                    code = body.nonEmptyString("code")?.let(::SensitiveString),
                    redirectUri = body.nonEmptyString("redirect_uri"),
                    codeVerifier = body.nonEmptyString("code_verifier")?.let(::SensitiveString),
                    refreshToken = body.nonEmptyString("refresh_token")?.let(::SensitiveString),
                ),
            ),
        )
        "RevokeToken" -> {
            client.oauth.revokeToken(RevokeTokenRequestContent(clientId = body.string("client_id"), token = SensitiveString(body.string("token"))))
            Outcome.Unit
        }

        "GetMessage" -> asJson(client.messages.get(path.int64("messageId")))
        "ListMessageAttachments" -> asJson(client.messages.listAttachments(path.int64("messageId")))
        "GetMessageAttachment" -> asJson(client.messages.getAttachment(path.int64("messageId"), path.int32("attachment")))
        "GetMessageAttachmentPage" -> asJson(client.messages.getAttachmentPage(path.int64("messageId"), path.int32("attachment"), path.int32("page")))
        "CreateMessage" -> asJson(client.messages.create(messageBody(body)))
        "UpdateMessage" -> asJson(client.messages.update(path.int64("messageId"), messageBody(body)))
        "DeleteMessage" -> {
            client.messages.delete(path.int64("messageId"))
            Outcome.Unit
        }
        "DownloadMessageOriginal" -> {
            val to = Path(SystemTemporaryDirectory, "conformance-original-${Random.nextLong()}.eml")
            try {
                client.messages.downloadOriginal(path.int64("messageId"), to)
            } finally {
                SystemFileSystem.delete(to, mustExist = false)
            }
            Outcome.Unit
        }
        "GetMessageEdit" -> asJson(client.messages.getEdit(path.int64("messageId")))
        "CreateDirectUpload" -> asJson(
            client.attachments.createDirectUpload(
                CreateDirectUploadRequestContent(
                    blob = DirectUploadBlob(
                        filename = body.string("filename"),
                        byteSize = body.int64("byte_size"),
                        checksum = body.string("checksum"),
                        contentType = body.string("content_type"),
                    ),
                ),
            ),
        )
        "ListDrafts" -> page(client, client.entries.listDrafts(), follow)
        "DeleteDraft" -> {
            client.entries.deleteDraft(path.int64("entryId"))
            Outcome.Unit
        }
        "NewEntryReply" -> asJson(client.entries.newReply(path.int64("entryId")))
        "CreateReply" -> {
            asJson(
                client.entries.createReply(
                    path.int64("entryId"),
                    CreateReplyRequestContent(
                        actingSenderId = body.int64("acting_sender_id"),
                        message = ReplyMessagePayload(subject = body.string("subject"), content = body.string("content")),
                    ),
                ),
            )
        }

        "ListContacts" -> page(client, client.contacts.list(), follow)
        "GetContact" -> page(client, client.contacts.get(path.int64("contactId"), GetContactOptions(page = query.stringOrNull("page"))), follow)
        "ListAddressableContacts" -> asJson(client.contacts.listAddressable(ListAddressableContactsOptions(includeSelf = query.boolOrNull("include_self"))))

        "ListCalendars" -> asJson(client.calendars.list())
        "GetCalendarRecordings" -> page(
            client,
            client.calendars.getRecordings(
                path.int64("calendarId"),
                query.string("starts_on"),
                query.string("ends_on"),
                GetCalendarRecordingsOptions(page = query.stringOrNull("page")),
            ),
            follow,
        )

        "CreateCalendarTodo" -> asJson(
            client.calendarTodos.create(
                CreateCalendarTodoRequestContent(
                    calendarTodo = CalendarTodoPayload(title = body.string("title"), startsAt = body.stringOrNull("starts_at")?.let(CalendarDate::parse)),
                ),
            ),
        )
        "CompleteCalendarTodo" -> asJson(client.calendarTodos.complete(path.int64("todoId")))
        "UncompleteCalendarTodo" -> asJson(client.calendarTodos.uncomplete(path.int64("todoId")))
        "DeleteCalendarTodo" -> {
            client.calendarTodos.delete(path.int64("todoId"))
            Outcome.Unit
        }

        "CompleteHabit" -> asJson(client.habits.complete(path.string("day"), path.int64("habitId")))
        "UncompleteHabit" -> asJson(client.habits.uncomplete(path.string("day"), path.int64("habitId")))

        "GetOngoingTimeTrack" -> client.timeTracks.getOngoing(requestOptions = case.requestOptions.options)?.let { asJson(it) } ?: Outcome.Unit
        "StartTimeTrack" -> asJson(client.timeTracks.start())
        "UpdateTimeTrack" -> asJson(client.timeTracks.update(path.int64("timeTrackId"), UpdateTimeTrackRequestContent(calendarTimeTrack = UpdateTimeTrackPayload(notes = body.stringOrNull("notes")))))

        "ListJournalEntries" -> page(client, client.journal.listEntries(), follow)
        "GetJournalEntry" -> client.journal.getEntry(path.string("day"))?.let { asJson(it) } ?: Outcome.Unit
        "UpdateJournalEntry" -> asJson(
            client.journal.updateEntry(path.string("day"), UpdateJournalEntryRequestContent(calendarJournalEntry = JournalEntryPayload(content = body.string("body")))),
        )

        "GetAdvancedSearchFilters" -> asJson(client.search.getAdvancedFilters())
        "AdvancedSearch" -> page(client, client.search.advanced(AdvancedSearchOptions(q = query.nonEmptyString("q"), refineFrom = query.nonEmptyString("refine[from]"))), follow)

        "ListClips" -> page(client, client.clips.list(), follow)
        "ListSnippets" -> asJson(client.snippets.list())
        "GetWorkflow" -> asJson(client.workflows.get(path.int64("workflowId")))
        "CreateFolder" -> asJson(client.folders.create(CreateFolderRequestContent(folder = FolderParams(name = body.string("name")))))
        "CreateCollection" -> asJson(
            client.collections.create(
                CreateCollectionRequestContent(accountId = body.int64("account_id").takeIf { it != 0L }, collection = CollectionParams(name = body.string("name"))),
            ),
        )
        "UpdateSnippet" -> {
            // Through the convenience, so update-clears.json proves its "" reaches the wire.
            client.snippets.update(path.int64("snippetId"), name = body.stringOrNull("name"), content = body.stringOrNull("content"))
            Outcome.Unit
        }
        "ListWorldLists" -> asJson(client.world.listLists())
        "GetWorldList" -> page(client, client.world.getList(path.string("listId"), GetWorldListOptions(page = query.gatedString("page"))), follow)
        "GetWorldPost" -> asJson(client.world.getPost(path.string("postToken")))
        "GetWorldPostEdit" -> asJson(client.world.getPostEdit(path.string("postToken")))
        "UpdateWorldPost" -> {
            // Through the convenience, so update-clears.json proves its "" reaches the wire.
            client.world.updatePost(path.string("postToken"), subject = body.stringOrNull("subject"), content = body.stringOrNull("content"))
            Outcome.Unit
        }
        "DeleteWorldPost" -> {
            client.world.deletePost(path.string("postToken"))
            Outcome.Unit
        }
        "CreateWorldPostPin" -> {
            client.world.pinPost(path.string("postToken"))
            Outcome.Unit
        }
        "DeleteWorldPostPin" -> {
            client.world.unpinPost(path.string("postToken"))
            Outcome.Unit
        }
        "DeleteSnippet" -> {
            client.snippets.delete(path.int64("snippetId"))
            Outcome.Unit
        }
        "DeleteTopicCollecting" -> {
            client.collections.deleteTopicCollecting(path.int64("topicId"), query.int64("collection_id"))
            Outcome.Unit
        }
        "DeleteClip" -> {
            client.clips.delete(path.int64("clipId"))
            Outcome.Unit
        }
        "CreateSnippet" -> asJson(client.snippets.create(CreateSnippetRequestContent(SnippetParams(name = body.string("name"), content = body.string("content")))))
        "CreateTopicCollecting" -> {
            client.collections.createTopicCollecting(path.int64("topicId"), query.int64("collection_id"))
            Outcome.Unit
        }
        "CreateClip" -> asJson(client.clips.create(CreateClipRequestContent(ClipParams(entryId = body.int64("entry_id"), content = body.string("content")))))
        "CreateWorkflowStaging" -> {
            client.workflows.createStaging(path.int64("topicId"), path.int64("workflowId"), CreateWorkflowStagingRequestContent())
            Outcome.Unit
        }
        "UpdateWorkflow" -> {
            client.workflows.update(path.int64("workflowId"), UpdateWorkflowRequestContent(WorkflowParams(body.string("name"))))
            Outcome.Unit
        }
        "UpdateWorkflowStage" -> {
            client.workflows.updateStage(path.int64("workflowId"), path.int64("stageId"), UpdateWorkflowStageRequestContent(WorkflowStageParams(body.string("name"))))
            Outcome.Unit
        }
        "CreateWorkflowStage" -> {
            client.workflows.createStage(path.int64("workflowId"), CreateWorkflowStageRequestContent())
            Outcome.Unit
        }
        "DeleteWorkflowStaging" -> {
            client.workflows.deleteStaging(path.int64("topicId"), path.int64("workflowId"))
            Outcome.Unit
        }
        "MoveWorkflowStaging" -> {
            client.workflows.moveStaging(
                path.int64("topicId"),
                path.int64("workflowId"),
                MoveWorkflowStagingRequestContent(workflowStaging = WorkflowStagingPayload(workflowStageId = body.int64("workflow_stage_id"))),
            )
            Outcome.Unit
        }
        "ListTimeTracks" -> page(client, client.timeTracks.list(), follow)
        "ListTimeTrackCategories" -> asJson(client.timeTracks.listCategories())
        "GetTopicPublication" -> asJson(client.publications.get(path.int64("topicId")))

        "MarkPostingsSeen" -> {
            client.postings.markSeen(postingIdsBody(body))
            Outcome.Unit
        }
        "MarkPostingsUnseen" -> {
            client.postings.markUnseen(postingIdsBody(body))
            Outcome.Unit
        }
        "MovePostings" -> {
            client.postings.movePostings(MovePostingsRequestContent(postingIds = body.int64List("posting_ids"), boxId = body.int64("box_id")))
            Outcome.Unit
        }
        "TrashPostings" -> {
            client.postings.trash(TrashPostingsRequestContent(postingIds = body.int64List("posting_ids")))
            Outcome.Unit
        }
        "MutePostings" -> {
            client.postings.mute(postingIdsBody(body))
            Outcome.Unit
        }
        "UnmutePostings" -> {
            client.postings.unmute(query.string("posting_ids"))
            Outcome.Unit
        }
        "GetBundleUnseenPostings" -> page(client, client.postings.getBundleUnseen(path.int64("postingId"), GetBundleUnseenPostingsOptions(page = query.stringOrNull("page"))), follow)
        "MarkPostingsSpam" -> {
            client.postings.markSpam(postingIdsBody(body))
            Outcome.Unit
        }
        "AddPostingsToBoxGroup" -> {
            client.postings.addToBoxGroup(
                AddPostingsToBoxGroupRequestContent(postingIds = body.int64List("posting_ids"), boxId = body.int64("box_id"), boxGroupId = body.int64("box_group_id")),
            )
            Outcome.Unit
        }
        "RemovePostingsFromBoxGroup" -> {
            client.postings.removeFromBoxGroup(query.string("posting_ids"))
            Outcome.Unit
        }
        "FilePostings" -> {
            client.postings.file(FilePostingsRequestContent(postingIds = body.int64List("posting_ids"), folderId = body.int64("folder_id")))
            Outcome.Unit
        }
        "UnfilePostings" -> {
            client.postings.unfile(query.string("posting_ids"), UnfilePostingsOptions(folderId = query.gatedInt64("folder_id")))
            Outcome.Unit
        }
        "CreateFolderForPostings" -> {
            client.postings.createFolder(
                CreateFolderForPostingsRequestContent(postingIds = body.int64List("posting_ids"), folder = FolderPayload(name = body.string("name"))),
            )
            Outcome.Unit
        }
        "CancelPostingsBubbleUp" -> {
            client.postings.cancelBubbleUp(query.string("posting_ids"))
            Outcome.Unit
        }
        "SchedulePostingsBubbleUp" -> {
            client.postings.scheduleBubbleUp(
                SchedulePostingsBubbleUpRequestContent(postingIds = body.int64List("posting_ids"), slot = body.string("slot"), date = body.nonEmptyString("date")),
            )
            Outcome.Unit
        }
        "BubbleUpPostingsNow" -> {
            client.postings.bubbleUpNow(postingIdsBody(body))
            Outcome.Unit
        }

        "TrashTopic" -> {
            client.topics.trash(path.int64("topicId"), TrashTopicOptions(confirmDestroy = query.gatedString("confirm_destroy")))
            Outcome.Unit
        }
        "RestoreTopic" -> {
            client.topics.restore(path.int64("topicId"))
            Outcome.Unit
        }
        "UndoTopicSend" -> {
            client.topics.undoSend(path.int64("topicId"))
            Outcome.Unit
        }
        "MarkTopicHam" -> {
            client.topics.markHam(path.int64("topicId"))
            Outcome.Unit
        }
        "EmptyTrash" -> {
            client.topics.emptyTrash()
            Outcome.Unit
        }
        "DeleteSpamTopic" -> {
            client.topics.deleteSpam(path.int64("topicId"))
            Outcome.Unit
        }
        "EmptySpam" -> {
            client.topics.emptySpam()
            Outcome.Unit
        }
        "EraseScreenedOut" -> {
            client.contacts.eraseScreenedOut()
            Outcome.Unit
        }
        "JoinSpamCorps" -> {
            client.identity.joinSpamCorps()
            Outcome.Unit
        }
        "GetCalendarDay" -> asJson(client.calendarPeriods.getDay(path.string("day")))
        "GetCalendarWeek" -> asJson(client.calendarPeriods.getWeek(path.string("week")))
        "GetAccountBilling" -> asJson(client.accounts.getBilling(path.int64("accountId")))
        "GetAccountInvoice" -> asJson(client.accounts.getInvoice(path.int64("accountId"), path.int64("invoiceId")))
        "GetAccountFamily" -> asJson(client.accounts.getFamily(path.int64("accountId")))
        "GetStorefrontLocation" -> asJson(client.identity.getStorefrontLocation(path.int64("userId")))
        "ListEntryIcalEvents" -> page(
            client,
            client.calendarEvents.listForEntry(
                path.int64("entryId"),
                ListEntryIcalEventsOptions(recentlySelectedCalendarId = query.gatedInt64("recently_selected_calendar_id"), page = query.stringOrNull("page")),
            ),
            follow,
        )
        "CreateContactNoteTyping" -> {
            client.contacts.createNoteTyping(path.int64("contactId"))
            Outcome.Unit
        }
        "SendEntryAgain" -> {
            client.entries.sendEntryAgain(path.int64("entryId"))
            Outcome.Unit
        }
        "CreateAccountCancellation" -> {
            client.accounts.createCancellation(path.int64("accountId"))
            Outcome.Unit
        }
        "GetAccountPaidStatus" -> asJson(client.accounts.getPaidStatus(path.int64("accountId")))
        "ListAccountExports" -> asJson(client.accounts.listExports(path.int64("accountId")))
        "CreateAccountExport" -> asJson(
            client.accounts.createExport(path.int64("accountId"), CreateAccountExportRequestContent(kind = body.string("kind"))),
        )
        "GetAccountExportDownload" -> asJson(client.accounts.getExportDownload(path.int64("accountId"), path.int64("exportId")))
        "GetAccountFamilyInvitation" -> asJson(client.accounts.getFamilyInvitation(path.int64("accountId")))
        "CreateAccountFamilyInvitationAcceptance" -> {
            client.accounts.createFamilyInvitationAcceptance(
                path.int64("accountId"),
                CreateAccountFamilyInvitationAcceptanceRequestContent(invitationId = body.int64("invitation_id")),
            )
            Outcome.Unit
        }
        "GetClosedAccount" -> asJson(client.accounts.getClosed(path.int64("accountId")))
        "CreateAccountDeletion" -> {
            client.accounts.createDeletion(
                path.int64("accountId"),
                CreateAccountDeletionRequestContent(confirmationPhrase = body.string("confirmation_phrase")),
            )
            Outcome.Unit
        }
        "CreateDevice" -> asJson(
            client.devices.create(
                CreateDeviceRequestContent(
                    device = CreateDevicePayload(
                        token = body.string("token"),
                        platform = body.string("platform"),
                        name = body.stringOrNull("name"),
                        silent = body.boolOrNull("silent"),
                        app = body.stringOrNull("app"),
                    ),
                ),
            ),
        )
        "UpdateDevice" -> {
            client.devices.update(
                path.string("deviceId"),
                UpdateDeviceRequestContent(
                    device = UpdateDevicePayload(
                        token = body.stringOrNull("token"),
                        platform = body.stringOrNull("platform"),
                        name = body.stringOrNull("name"),
                        silent = body.boolOrNull("silent"),
                        app = body.stringOrNull("app"),
                    ),
                ),
            )
            Outcome.Unit
        }
        "DestroyDevice" -> {
            client.devices.destroy(path.string("deviceId"))
            Outcome.Unit
        }
        "CreateSudoSession" -> {
            client.identity.createSudoSession(CreateSudoSessionRequestContent(SensitiveString(body.string("password"))))
            Outcome.Unit
        }
        "LeaveSpamCorps" -> {
            client.identity.leaveSpamCorps()
            Outcome.Unit
        }
        "MoveTopic" -> {
            client.topics.moveTopic(path.int64("topicId"), MoveTopicRequestContent(boxId = body.int64("box_id")))
            Outcome.Unit
        }

        "MarkEntrySpam" -> {
            client.entries.markSpam(path.int64("entryId"))
            Outcome.Unit
        }
        "RestoreEntry" -> {
            client.entries.restore(path.int64("entryId"))
            Outcome.Unit
        }
        "ReplyToCalendarEvent" -> {
            client.calendarEvents.reply(path.int64("eventId"), ReplyToCalendarEventRequestContent(calendarEventOutboundReply = calendarEventReply(body)))
            Outcome.Unit
        }
        "GetBoxGlance" -> asJson(client.boxes.getGlance(path.int64("boxId")))
        "RecordBoxGlance" -> {
            client.boxes.recordGlance(path.int64("boxId"))
            Outcome.Unit
        }
        "CreateIcalFileUpload" -> {
            client.calendars.createIcalFileUpload(CreateIcalFileUploadRequestContent(calendarIcalUploadFile = icalFileUpload(body)))
            Outcome.Unit
        }
        "ListAttendableContacts" -> asJson(client.contacts.listAttendable(ListAttendableContactsOptions(includeSelf = query.boolOrNull("include_self"))))
        "ListContactAttachments" -> page(
            client,
            client.contacts.listAttachments(path.int64("contactId"), ListContactAttachmentsOptions(page = query.stringOrNull("page"))),
            follow,
        )
        "ListDomainAttachments" -> page(
            client,
            client.contacts.listDomainAttachments(path.int64("domainId"), ListDomainAttachmentsOptions(page = query.stringOrNull("page"))),
            follow,
        )
        "ListContactEmailsFrom" -> page(
            client,
            client.contacts.listEmailsFrom(path.int64("contactId"), ListContactEmailsFromOptions(page = query.stringOrNull("page"))),
            follow,
        )
        "ListContactEmailsTo" -> page(
            client,
            client.contacts.listEmailsTo(path.int64("contactId"), ListContactEmailsToOptions(page = query.stringOrNull("page"))),
            follow,
        )
        "ReplyToEntryIcalEvent" -> {
            client.calendarEvents.replyToIcalEvent(
                path.int64("entryId"),
                path.int64("icalEventId"),
                ReplyToEntryIcalEventRequestContent(calendarEventOutboundReply = entryIcalEventReply(body)),
            )
            Outcome.Unit
        }
        "SyncEntryIcalEvent" -> {
            client.calendarEvents.syncIcalEvent(
                path.int64("entryId"),
                path.int64("icalEventId"),
                SyncEntryIcalEventOptions(calendarId = query.int64OrNull("calendar_id")),
            )
            Outcome.Unit
        }
        "NewEntryForward" -> asJson(client.entries.newForward(path.int64("entryId")))

        "NewBulkReply" -> asJson(client.bulkReplies.newBulkReply(query.string("posting_ids")))
        "CreateBulkReply" -> asJson(
            client.bulkReplies.create(BulkReplyRequestContent(entryIds = body.int64List("entry_ids"), message = BulkReplyMessagePayload(content = body.string("content")))),
        )

        "BundleContact" -> {
            client.contacts.bundle(path.int64("contactId"))
            Outcome.Unit
        }
        "UnbundleContact" -> {
            client.contacts.unbundle(path.int64("contactId"))
            Outcome.Unit
        }
        "UpdateContactClearance" -> {
            client.contacts.updateClearance(path.int64("contactId"), UpdateContactClearanceRequestContent(status = body.string("status")))
            Outcome.Unit
        }
        "GetClearances" -> page(client, client.clearances.get(), follow)
        "UpdateClearance" -> asJson(client.clearances.update(path.int64("clearanceId"), UpdateClearanceRequestContent(status = body.string("status"))))
        "BulkUpdateClearances" -> asJson(client.clearances.bulkUpdate(BulkUpdateClearancesRequestContent(ids = body.string("ids"), status = body.string("status"))))
        "PuntClearances" -> {
            client.clearances.punt()
            Outcome.Unit
        }
        "GetMyClearances" -> page(client, client.clearances.getMy(), follow)
        "UpdateMyClearance" -> asJson(client.clearances.updateMy(path.int64("clearanceId"), UpdateMyClearanceRequestContent(status = body.string("status"))))

        "CreateContact" -> asJson(client.contacts.create(CreateContactRequestContent(actingUserId = body.gatedInt64("acting_user_id"), contact = contactPayload(body))))
        "UpdateContact" -> asJson(client.contacts.update(path.int64("contactId"), ContactRequestContent(contact = contactPayload(body))))
        "HideContact" -> {
            client.contacts.hide(path.int64("contactId"))
            Outcome.Unit
        }
        "RevealContact" -> asJson(client.contacts.reveal(path.int64("contactId")))
        "UpdateContactAvatar" -> asJson(client.contacts.updateAvatar(path.int64("contactId"), ContactAvatarRequestContent(contact = ContactAvatarPayload(uploadedAvatar = body.string("uploaded_avatar")))))
        "DeleteContactAvatar" -> {
            client.contacts.deleteAvatar(path.int64("contactId"))
            Outcome.Unit
        }
        "GetContactNote" -> asJson(client.contacts.getNote(path.int64("contactId")))
        "MergeContacts" -> asJson(client.contacts.merge(path.int64("contactId"), MergeContactsRequestContent(mergingContactIds = body.int64List("merging_contact_ids"))))
        "GetContactImport" -> asJson(client.contacts.getImport(path.int64("importId")))
        "UpdateContactNote" -> asJson(client.contacts.updateNote(path.int64("contactId"), ContactNoteRequestContent(contact = ContactNotePayload(note = body.string("note")))))
        "DeleteContactNote" -> {
            client.contacts.deleteNote(path.int64("contactId"))
            Outcome.Unit
        }

        "CreateBoxDesignation" -> {
            client.designations.create(path.int64("boxId"), CreateBoxDesignationRequestContent(contactId = body.int64("contact_id")))
            Outcome.Unit
        }
        "DeleteBoxDesignation" -> {
            client.designations.delete(path.int64("boxId"), path.int64("designationId"))
            Outcome.Unit
        }
        "ListBoxGroups" -> asJson(client.boxes.listGroups(path.int64("boxId")))
        "GetBoxGroup" -> page(client, client.boxes.getGroup(path.int64("boxId"), path.int64("groupId")), follow)
        "CreateBoxGroup" -> asJson(client.boxes.createGroup(path.int64("boxId"), CreateBoxGroupRequestContent(postingIds = body.int64List("posting_ids"))))
        "DeleteBoxGroup" -> {
            client.boxes.deleteGroup(path.int64("boxId"), path.int64("groupId"))
            Outcome.Unit
        }
        "MarkBoxSeen" -> {
            client.boxes.markSeen(path.int64("boxId"))
            Outcome.Unit
        }

        "GetFolder" -> page(client, client.folders.get(path.int64("folderId")), follow)

        "ListCollections" -> asJson(client.collections.list())
        "GetCollection" -> page(client, client.collections.get(path.int64("collectionId"), GetCollectionOptions(page = query.gatedString("page"))), follow)
        "UpdateCollection" -> {
            // Through the convenience, so update-clears.json proves its "" reaches the wire.
            client.collections.updateCollection(
                path.int64("collectionId"),
                UpdateCollectionParams(name = body.stringOrNull("name"), summary = body.stringOrNull("summary")),
            )
            Outcome.Unit
        }

        "ListStickies" -> asJson(client.stickies.list(ListStickiesOptions(limit = query.gatedInt32("limit"))))
        "CreateSticky" -> asJson(client.stickies.create(stickyBody(body)))
        // Through the convenience, so update-clears.json proves its "" reaches the wire.
        "UpdateSticky" -> asJson(
            client.stickies.updateSticky(path.int64("stickyId"), body = body.stringOrNull("body"), size = body.nonEmptyString("size")?.let(StickySize::parse)),
        )
        "DeleteCollection" -> {
            client.collections.delete(path.int64("collectionId"))
            Outcome.Unit
        }
        "DeleteSticky" -> {
            client.stickies.delete(path.int64("stickyId"))
            Outcome.Unit
        }
        "MoveSticky" -> {
            client.stickies.moveSticky(MoveStickyRequestContent(id = body.int64("id"), position = body.int32("position")))
            Outcome.Unit
        }

        "CreateTimeTrack" -> asJson(
            client.timeTracks.create(
                TimeTrackRequestContent(
                    startsAt = Instant.parse(body.string("starts_at")),
                    endsAt = Instant.parse(body.string("ends_at")),
                    categoryTitle = body.nonEmptyString("category_title"),
                    notes = body.nonEmptyString("notes"),
                ),
            ),
        )
        "DeleteTimeTrack" -> {
            client.timeTracks.delete(path.int64("timeTrackId"))
            Outcome.Unit
        }

        "CreateHabit" -> asJson(client.habits.create(habitBody(body), requestOptions = case.requestOptions.options))
        "UpdateHabit" -> asJson(client.habits.update(path.int64("habitId"), habitBody(body)))
        "DeleteHabit" -> {
            client.habits.delete(path.int64("habitId"))
            Outcome.Unit
        }
        "StopHabit" -> {
            client.habits.stop(path.int64("habitId"))
            Outcome.Unit
        }
        "ResumeHabit" -> {
            client.habits.resume(path.int64("habitId"))
            Outcome.Unit
        }

        else -> unknown(case.operation)
    }
}

/** A HEY-layer operation, the hand-written conveniences the generated methods sit under. */
private suspend fun executeHeyOperation(client: HeyClient, case: TestCase): Outcome {
    val path = case.pathParams
    val body = case.requestBody
    return when (case.operation) {
        // Generated operations, sent through the client a HEY-layer case configures.
        "DeleteMessage", "DownloadMessageOriginal", "GetAccountInvoice", "RenameTopic", "GetCollection", "CreateCalendarTodo", "DeleteCollection", "UpdateWorkflow",
        "CreateSnippet", "CreateTopicCollecting", "CreateClip",
        "CreateCollection", "CreateFolder", "UpdateSnippet", "DeleteSnippet", "DeleteTopicCollecting", "DeleteClip",
        // read-your-writes.json's cache cases write before they read.
        "CreateHabit",
        // update-clears.json: each sends a member as "", which the generated payload carries.
        "UpdateCollection", "UpdateWorldPost", "UpdateSticky", "UpdateTimeTrack", "UpdateDevice",
        -> executeOperation(client, case)
        // A null contact_id is the last used address, which only the convenience can send.
        "UpdateDefaultSender" -> {
            client.identity.setDefaultSender(body.int64OrNull("contact_id"))
            Outcome.Unit
        }
        // The restore convenience answers the thread; Go's answers nothing, so the cases read
        // only whether it went through.
        "RestoreEntry" -> {
            client.entries.restoreEntry(path.int64("entryId"))
            Outcome.Unit
        }
        // The RSVP convenience answers whether the reply deleted the event, as Go's and Rust's do.
        "ReplyToCalendarEvent" -> asJson(
            mapOf("event_deleted" to client.calendarEvents.replyToCalendarEvent(path.int64("eventId"), calendarEventReply(body))),
        )
        "CreateIcalFileUpload" -> {
            val upload = icalFileUpload(body)
            client.calendars.importIcalFile(upload.icalFile, upload.destinationCalendarId)
            Outcome.Unit
        }
        "ReplyToEntryIcalEvent" -> {
            client.calendarEvents.replyToEntryIcalEvent(path.int64("entryId"), path.int64("icalEventId"), entryIcalEventReply(body))
            Outcome.Unit
        }
        "SyncEntryIcalEvent" -> {
            client.calendarEvents.syncEntryIcalEvent(path.int64("entryId"), path.int64("icalEventId"), case.queryParams.int64OrNull("calendar_id"))
            Outcome.Unit
        }
        "UndoSend" -> asJson(mapOf("entry_id" to client.topics.undoTopicSend(path.int64("topicId"))))
        "ListBoxes" -> page(client, client.boxes.list(requestOptions = case.requestOptions.options), case.followsNextPage)
        "GetWorkflowStage" -> asJson(client.workflows.stage(path.int64("workflowId"), path.int64("stageId")))
        "UpdateCalendarEvent" -> {
            client.calendarEvents.update(path.int64("eventId"), calendarEventUpdate(body))
            Outcome.Unit
        }
        "DeleteCalendarEvent" -> {
            client.calendarEvents.delete(path.int64("eventId"))
            Outcome.Unit
        }
        "DeleteCalendarEventOccurrence" -> {
            client.calendarEvents.deleteOccurrenceScoped(OccurrenceId.parse(path.string("occurrenceId")), OccurrenceScope.parse(body.string("scope")))
            Outcome.Unit
        }
        "UpdateCalendarEventOccurrence" -> asJson(
            client.calendarEvents.updateOccurrence(
                OccurrenceId.parse(path.string("occurrenceId")),
                OccurrenceScope.parse(body.string("scope")),
                UpdateCalendarEventParams(startTime = body.string("start_time")),
            ),
        )
        "DeleteExtenzion" -> {
            client.extenzions.delete(path.int64("accountId"), path.int64("extenzionId"))
            Outcome.Unit
        }
        "CreateReply" -> asJson(client.entries.reply(path.int64("entryId"), replyContent(body)))
        "CreateReplyDraft" -> {
            client.entries.replyDraft(path.int64("entryId"), replyContent(body))
            Outcome.Unit
        }
        "CreateDraft" -> {
            client.messages.createDraft(draftContent(body))
            Outcome.Unit
        }
        "UpdateDraft" -> {
            client.messages.updateDraft(path.int64("entryId"), draftContent(body))
            Outcome.Unit
        }
        "SendDraft" -> asJson(client.messages.sendDraft(path.int64("entryId"), draftContent(body)))
        "SendMessage" -> {
            val draft = draftContent(body)
            asJson(
                client.messages.send(
                    MessageContent(
                        subject = draft.subject, content = draft.content, to = draft.to, cc = draft.cc, bcc = draft.bcc,
                        actingSenderId = draft.actingSenderId,
                    ),
                ),
            )
        }
        "CreateContactImport" -> {
            client.contacts.createImport(body.string("filename"), body.string("vcard").encodeToByteArray())
            Outcome.Unit
        }
        "ImportWorldSubscribers" -> {
            client.world.importSubscribers(body.string("list_email_address"), body.string("filename"), body.string("csv").encodeToByteArray())
            Outcome.Unit
        }
        // The form writes, each taking only its own success answer (form-success.json).
        "UndoBulkReplySend" -> {
            client.bulkReplies.undo(path.int64("bulkReplyId"))
            Outcome.Unit
        }
        "UpdateTimeTrackCategory" -> {
            client.timeTracks.updateCategory(path.int64("categoryId"), body.string("title"))
            Outcome.Unit
        }
        else -> unknown(case.operation)
    }
}

private suspend fun executeAccountScopedOperation(client: HeyClient, case: TestCase): Outcome =
    when (case.operation) {
        "DeleteMessage" -> executeOperation(client, case)
        "ListBoxes" -> page(client, client.boxes.list(requestOptions = case.requestOptions.options), case.followsNextPage)
        else -> unknown(case.operation)
    }

private fun messageBody(body: JsonObject): CreateMessageRequestContent = CreateMessageRequestContent(
    actingSenderId = body.int64("acting_sender_id"),
    message = MessagePayload(subject = body.string("subject"), content = body.string("content")),
)

private fun postingIdsBody(body: JsonObject): MarkPostingsRequestContent = MarkPostingsRequestContent(postingIds = body.int64List("posting_ids"))

private fun contactPayload(body: JsonObject): ContactPayload = ContactPayload(
    name = body.string("name"),
    emailAddress = body.nonEmptyString("email_address")?.let(::SensitiveString),
    aliasEmailAddresses = body.stringListOrNull("alias_email_addresses"),
)

private fun stickyBody(body: JsonObject): StickyRequestContent =
    StickyRequestContent(sticky = StickyPayload(body = body.stringOrNull("body"), size = body.nonEmptyString("size")))

private fun habitBody(body: JsonObject): HabitRequestContent = HabitRequestContent(
    calendarHabit = HabitPayload(
        name = body.nonEmptyString("name"),
        icon = body.nonEmptyString("icon"),
        color = body.nonEmptyString("color"),
        days = body.int32ListOrNull("days"),
    ),
)

private fun calendarEventUpdate(body: JsonObject): CalendarEventUpdate = CalendarEventUpdate(
    title = body.stringOrNull("title"),
    startsAt = body.stringOrNull("starts_at"),
    endsAt = body.stringOrNull("ends_at"),
    allDay = body.boolOrNull("all_day"),
    startTime = body.stringOrNull("start_time"),
    endTime = body.stringOrNull("end_time"),
)

/** The reply a case sends, read out of its `calendar_event_outbound_reply`. */
private fun entryIcalEventReply(body: JsonObject): EntryIcalEventReply {
    val reply = body["calendar_event_outbound_reply"] as? JsonObject ?: JsonObject(emptyMap())
    return EntryIcalEventReply(
        status = reply.string("status"),
        senderEmailAddress = reply.string("sender_email_address"),
        calendarId = reply.int64OrNull("calendar_id"),
    )
}

private fun icalFileUpload(body: JsonObject): IcalFileUpload {
    val upload = body["calendar_ical_upload_file"] as? JsonObject ?: JsonObject(emptyMap())
    return IcalFileUpload(icalFile = upload.string("ical_file"), destinationCalendarId = upload.int64("destination_calendar_id"))
}

private fun calendarEventReply(body: JsonObject): CalendarEventReply {
    val reply = body["calendar_event_outbound_reply"] as? JsonObject ?: JsonObject(emptyMap())
    return CalendarEventReply(status = reply.string("status"), senderEmailAddress = reply.string("sender_email_address"))
}

private fun replyContent(body: JsonObject): ReplyContent = ReplyContent(
    actingSenderId = body.int64("acting_sender_id"),
    subject = body.string("subject"),
    content = body.string("content"),
    to = body.stringList("to"),
    cc = body.stringList("cc"),
    bcc = body.stringList("bcc"),
    markDone = body.boolOrNull("mark_done") ?: false,
    pop = body.boolOrNull("pop") ?: false,
    bubbleUpOn = body.stringOrNull("bubble_up_on"),
)

/** The draft a lifecycle case sends, acting sender included. A case that names no sender leaves it to the client to resolve. */
private fun draftContent(body: JsonObject): DraftContent = DraftContent(
    subject = body.string("subject"),
    content = body.string("content"),
    to = body.stringList("to"),
    cc = body.stringList("cc"),
    bcc = body.stringList("bcc"),
    actingSenderId = body.gatedInt64("acting_sender_id"),
    markDone = body.boolOrNull("mark_done") ?: false,
    pop = body.boolOrNull("pop") ?: false,
)
