import ConformanceSupport
import Foundation
import Hey

private let conformanceToken = "conformance-test-token"
private let refreshedToken = "conformance-refreshed-token"

/// Builds the client the case asks for and runs its operation as many times as `repeatOperation`
/// says, answering what the last run did. A case at the generated layer goes on past a run that
/// failed with a status HEY answered, as the Go runner's generated client does; any other failure
/// ends the case. Each refresh the client asks for is counted in `refreshes`.
func executeCase(
    _ testCase: TestCase, _ baseURL: String, _ refreshes: RefreshCounter, received: @escaping @Sendable () -> Int = { 0 }
) async -> Result<Outcome, any Error> {
    let client: HeyClient
    switch await capture({ try await clientFor(testCase, baseURL, refreshes, received: received) }) {
    case let .success(built): client = built
    case let .failure(error): return .failure(error)
    }
    // The case's prior calls run first, in order, on the same client; one that fails fails the case.
    for prior in testCase.priorCalls {
        if case let .failure(error) = await capture({ try await execute(client, prior) }) {
            return .failure(PriorCallFailed(name: prior.name, error: error))
        }
    }
    var outcome: Result<Outcome, any Error> = .success(.unit)
    for _ in 0..<testCase.runs {
        outcome = await capture { try await execute(client, testCase) }
        if case let .failure(error) = outcome {
            let answered = !testCase.isHeyLayer && (error as? HeyError)?.httpStatus != nil
            if !answered { return outcome }
        }
    }
    return outcome
}

/// The client layer the case exercises. `received` counts the requests the mock server has had,
/// for `signingFailsAfter`.
func clientFor(
    _ testCase: TestCase, _ baseURL: String, _ refreshes: RefreshCounter = RefreshCounter(),
    received: @escaping @Sendable () -> Int = { 0 }
) async throws -> HeyClient {
    let overrides = testCase.configOverrides
    let credentials = ConformanceCredentials(
        refreshable: overrides.refreshableCredentials, refreshes: refreshes, failsAfter: overrides.signingFailsAfter, received: received)
    // The client's own per-request timeout, when the case sets one; the SDK's default otherwise.
    let timeout = overrides.timeoutMs.map { Duration.milliseconds($0) } ?? HeyConfig.defaultTimeout
    if testCase.isHeyLayer {
        var config = HeyConfig(baseURL: baseURL, enableCache: overrides.cacheEnabled, timeout: timeout, maxRetries: overrides.maxRetries ?? 0)
        if let delay = overrides.baseDelayMs { config.baseRetryDelay = .milliseconds(delay) }
        return try HeyClient(tokenProvider: credentials, config: config)
    }
    if let accountId = overrides.accountId {
        return try await HeyClient(tokenProvider: credentials, config: HeyConfig(baseURL: baseURL, timeout: timeout, maxRetries: 0))
            .forAccount(accountId)
    }
    return try HeyClient(
        tokenProvider: credentials,
        config: HeyConfig(baseURL: baseURL, timeout: timeout, maxRetries: 3, baseRetryDelay: .seconds(1), maxRetryDelay: .seconds(30)))
}

/// A prior call that failed, which fails the case whatever its assertions say.
struct PriorCallFailed: Error, CustomStringConvertible {
    let name: String
    let error: any Error

    var description: String { "\(name) failed: \(error)" }
}

/// How many times a client asked its credentials to refresh, whether or not the refresh succeeded.
final class RefreshCounter: @unchecked Sendable {
    private let lock = NSLock()
    private var count = 0

    var value: Int { lock.withLock { count } }

    func increment() { lock.withLock { count += 1 } }
}

/// The token every request goes out with. A refreshable one is swapped for the refreshed token on a 401.
/// With `failsAfter`, once the server has received that many requests every signing fails with
/// the SDK's own retryable network error: counted in requests, not reads of the token, since the
/// SDK may read it more than once per request.
private final class ConformanceCredentials: TokenProvider, @unchecked Sendable {
    private let refreshable: Bool
    private let refreshes: RefreshCounter
    private let failsAfter: Int?
    private let received: @Sendable () -> Int
    private let lock = NSLock()
    private var token = conformanceToken

    init(refreshable: Bool, refreshes: RefreshCounter, failsAfter: Int?, received: @escaping @Sendable () -> Int) {
        self.refreshable = refreshable
        self.refreshes = refreshes
        self.failsAfter = failsAfter
        self.received = received
    }

    func accessToken() async throws -> String {
        if let failsAfter, received() >= failsAfter {
            throw HeyError.network(message: "signing failed", retryable: true, detail: ErrorDetail())
        }
        return lock.withLock { token }
    }

    func refresh() async throws -> Bool {
        refreshes.increment()
        guard refreshable else { return false }
        lock.withLock { token = refreshedToken }
        return true
    }
}

private func execute(_ client: HeyClient, _ testCase: TestCase) async throws -> Outcome {
    if testCase.requestOptions != RequestOptions(), !TestCase.requestOptionOperations.contains(testCase.operation) {
        throw HeyError.usage(message: "requestOptions are not passed on for \(testCase.operation); add its arm to requestOptionOperations")
    }
    if testCase.isHeyLayer { return try await executeHeyOperation(client, testCase) }
    if testCase.configOverrides.accountId != nil { return try await executeAccountScopedOperation(client, testCase) }
    return try await executeOperation(client, testCase)
}

/// The value as the assertions read it: encoded as the SDK would send it, and parsed back.
private func asJSON<T: Encodable>(_ value: T) throws -> Outcome {
    .json(try encoded(value))
}

private func encoded<T: Encodable>(_ value: T) throws -> FixtureJSON {
    try FixtureJSON.parse(String(decoding: JSONEncoder().encode(value), as: UTF8.self))
}

private func page<T: Encodable>(_ client: HeyClient, _ result: Page<T>, _ follow: Bool) async throws -> Outcome {
    let check: Result<Void, any Error>? = follow ? await capture { _ = try await client.nextPage(result) } : nil
    return .page(value: try encoded(result.value), nextPage: result.nextPage, totalCount: result.totalCount, nextURLCheck: check)
}

/// A fixture's time as the SDK takes it: a Date, exact to the nanosecond the fixture wrote.
private func instant(_ text: String) throws -> Date {
    guard let parsed = RFC3339Instant(text) else { throw HeyError.usage(message: "\(text) is not an RFC 3339 date-time") }
    return Date(timeIntervalSince1970: Double(parsed.seconds) + Double(parsed.nanoseconds) / 1_000_000_000)
}

private func unknown(_ operation: String) -> HeyError {
    .usage(message: "unknown operation: \(operation)")
}

private func executeOperation(_ client: HeyClient, _ testCase: TestCase) async throws -> Outcome {
    let path = testCase.pathParams
    let query = testCase.queryParams
    let body = testCase.requestBody
    let follow = testCase.followsNextPage

    switch testCase.operation {
    case "GetIdentity": return try asJSON(try await client.identity.get())
    case "GetNavigation": return try asJSON(try await client.identity.getNavigation())

    case "ListBoxes": return try await page(client, try await client.boxes.list(requestOptions: testCase.requestOptions), follow)
    case "GetBox": return try await page(client, try await client.boxes.get(boxId: path.int("boxId")), follow)
    case "GetBoxPostingChanges":
        return try await page(
            client,
            try await client.postings.getBoxChanges(
                boxId: path.int("boxId"), since: query.string("since"),
                options: GetBoxPostingChangesOptions(v: query.nonEmptyString("v"), page: query.nonEmptyString("page"))),
            follow)
    case "GetImbox": return try asJSON(try await client.boxes.getImbox())
    case "GetFeedbox": return try asJSON(try await client.boxes.getFeedbox())
    case "GetTrailbox": return try asJSON(try await client.boxes.getTrailbox())
    case "GetAsidebox": return try asJSON(try await client.boxes.getAsidebox())
    case "GetLaterbox": return try asJSON(try await client.boxes.getLaterbox())
    case "GetBubblebox": return try asJSON(try await client.boxes.getBubblebox())

    case "RenameTopic":
        try await client.topics.rename(topicId: path.int("topicId"), body: RenameTopicRequestContent(topic: TopicNamePayload(name: body.string("name"))))
        return .unit
    case "GetTopic": return try asJSON(try await client.topics.get(topicId: path.int("topicId")))
    case "GetTopicNotificationBell": return try asJSON(try await client.topics.getNotificationBell(topicId: path.int("topicId")))
    case "EnableTopicNotificationBell":
        try await client.topics.enableNotificationBell(topicId: path.int("topicId"))
        return .unit
    case "DisableTopicNotificationBell":
        try await client.topics.disableNotificationBell(topicId: path.int("topicId"))
        return .unit
    case "GetTopicEntries": return try await page(client, try await client.topics.getEntries(topicId: path.int("topicId")), follow)
    case "GetTopicCommentAudience": return try asJSON(try await client.topics.getCommentAudience(topicId: path.int("topicId")))
    case "CreateTopicComment":
        return try asJSON(
            try await client.topics.createComment(
                topicId: path.int("topicId"),
                body: CreateTopicCommentRequestContent(comment: TopicCommentPayload(content: body.string("content")))))
    case "GetSentTopics": return try await page(client, try await client.topics.getSent(), follow)
    case "GetSpamTopics": return try await page(client, try await client.topics.getSpam(), follow)
    case "GetScreenedOutTopics": return try await page(client, try await client.contacts.getScreenedOutTopics(), follow)
    case "GetCatchall":
        return try asJSON(try await client.accounts.getCatchall(accountId: path.int("accountId")))
    case "ToggleCatchall":
        return try asJSON(try await client.accounts.toggleCatchall(accountId: path.int("accountId")))
    case "GetTopicNettings":
        return try asJSON(try await client.topics.getNettings(options: GetTopicNettingsOptions(after: query.stringOrNil("after"))))
    case "GetTrashTopics": return try await page(client, try await client.topics.getTrash(), follow)
    case "GetEverythingTopics": return try await page(client, try await client.topics.getEverything(), follow)

    case "GetMessage": return try asJSON(try await client.messages.get(messageId: path.int("messageId")))
    case "ListMessageAttachments":
        return try asJSON(try await client.messages.listAttachments(messageId: path.int("messageId")))
    case "GetMessageAttachment":
        return try asJSON(try await client.messages.getAttachment(
            messageId: path.int("messageId"), attachment: Int32(clamping: path.int("attachment"))))
    case "GetMessageAttachmentPage":
        return try asJSON(try await client.messages.getAttachmentPage(
            messageId: path.int("messageId"), attachment: Int32(clamping: path.int("attachment")),
            page: Int32(clamping: path.int("page"))))
    case "CreateMessage": return try asJSON(try await client.messages.create(body: messageBody(body)))
    case "UpdateMessage":
        return try asJSON(try await client.messages.update(messageId: path.int("messageId"), body: messageBody(body)))
    case "DeleteMessage":
        try await client.messages.delete(messageId: path.int("messageId"))
        return .unit
    case "DownloadMessageOriginal":
        let file = FileManager.default.temporaryDirectory.appendingPathComponent("conformance-original-\(UUID().uuidString).eml")
        defer { try? FileManager.default.removeItem(at: file) }
        _ = try await client.messages.downloadOriginal(messageId: path.int("messageId"), to: file)
        return .unit
    case "GetMessageEdit": return try asJSON(try await client.messages.getEdit(messageId: path.int("messageId")))
    case "CreateDirectUpload":
        return try asJSON(
            try await client.attachments.createDirectUpload(
                body: CreateDirectUploadRequestContent(
                    blob: DirectUploadBlob(
                        filename: body.string("filename"), byteSize: body.int("byte_size"), checksum: body.string("checksum"),
                        contentType: body.string("content_type")))))
    case "ListDrafts": return try await page(client, try await client.entries.listDrafts(), follow)
    case "DeleteDraft":
        try await client.entries.deleteDraft(entryId: path.int("entryId"))
        return .unit
    case "NewEntryReply": return try asJSON(try await client.entries.newReply(entryId: path.int("entryId")))
    case "CreateReply":
        return try asJSON(
            try await client.entries.createReply(
                entryId: path.int("entryId"),
                body: CreateReplyRequestContent(
                    actingSenderId: body.int("acting_sender_id"),
                    message: ReplyMessagePayload(content: body.string("content"), subject: body.string("subject")))))

    case "ListContacts": return try await page(client, try await client.contacts.list(), follow)
    case "GetContact":
        return try await page(
            client,
            try await client.contacts.get(contactId: path.int("contactId"), options: GetContactOptions(page: query.stringOrNil("page"))),
            follow)
    case "ListAddressableContacts":
        return try asJSON(
            try await client.contacts.listAddressable(options: ListAddressableContactsOptions(includeSelf: query.boolOrNil("include_self"))))

    case "ListCalendars": return try asJSON(try await client.calendars.list())
    case "GetCalendarRecordings":
        return try await page(
            client,
            try await client.calendars.getRecordings(
                calendarId: path.int("calendarId"), startsOn: query.string("starts_on"), endsOn: query.string("ends_on"),
                options: GetCalendarRecordingsOptions(page: query.stringOrNil("page"))),
            follow)

    case "CreateCalendarTodo":
        var startsAt: CalendarDate?
        if let day = body.stringOrNil("starts_at") {
            guard let parsed = CalendarDate(day) else { throw HeyError.usage(message: "starts_at \(day) is not a YYYY-MM-DD day") }
            startsAt = parsed
        }
        return try asJSON(
            try await client.calendarTodos.create(
                body: CreateCalendarTodoRequestContent(calendarTodo: CalendarTodoPayload(title: body.string("title"), startsAt: startsAt))))
    case "CompleteCalendarTodo": return try asJSON(try await client.calendarTodos.complete(todoId: path.int("todoId")))
    case "UncompleteCalendarTodo": return try asJSON(try await client.calendarTodos.uncomplete(todoId: path.int("todoId")))
    case "DeleteCalendarTodo":
        try await client.calendarTodos.delete(todoId: path.int("todoId"))
        return .unit

    case "CompleteHabit": return try asJSON(try await client.habits.complete(day: path.string("day"), habitId: path.int("habitId")))
    case "UncompleteHabit": return try asJSON(try await client.habits.uncomplete(day: path.string("day"), habitId: path.int("habitId")))

    case "GetOngoingTimeTrack":
        guard let track = try await client.timeTracks.getOngoing(requestOptions: testCase.requestOptions) else { return .unit }
        return try asJSON(track)
    case "StartTimeTrack": return try asJSON(try await client.timeTracks.start())
    case "UpdateTimeTrack":
        return try asJSON(
            try await client.timeTracks.update(
                timeTrackId: path.int("timeTrackId"), body: UpdateTimeTrackRequestContent(calendarTimeTrack: UpdateTimeTrackPayload(notes: body.stringOrNil("notes")))))

    case "ListJournalEntries": return try await page(client, try await client.journal.listEntries(), follow)
    case "GetJournalEntry":
        guard let entry = try await client.journal.getEntry(day: path.string("day")) else { return .unit }
        return try asJSON(entry)
    case "UpdateJournalEntry":
        return try asJSON(
            try await client.journal.updateEntry(
                day: path.string("day"),
                body: UpdateJournalEntryRequestContent(calendarJournalEntry: JournalEntryPayload(content: body.string("body")))))

    case "GetAdvancedSearchFilters": return try asJSON(try await client.search.getAdvancedFilters())
    case "AdvancedSearch":
        return try await page(
            client,
            try await client.search.advanced(
                options: AdvancedSearchOptions(q: query.nonEmptyString("q"), refineFrom: query.nonEmptyString("refine[from]"))),
            follow)

    case "ListClips": return try await page(client, try await client.clips.list(), follow)
    case "ListSnippets": return try asJSON(try await client.snippets.list())
    case "GetWorkflow": return try asJSON(try await client.workflows.get(workflowId: path.int("workflowId")))
    case "CreateFolder":
        return try asJSON(
            try await client.folders.create(body: CreateFolderRequestContent(folder: FolderParams(name: body.string("name")))))
    case "CreateCollection":
        let accountId = body.int("account_id")
        return try asJSON(
            try await client.collections.create(
                body: CreateCollectionRequestContent(collection: CollectionParams(name: body.string("name")), accountId: accountId == 0 ? nil : accountId)))
    case "UpdateSnippet":
        // Through the convenience, so update-clears.json proves its "" reaches the wire.
        try await client.snippets.update(snippetId: path.int("snippetId"), name: body.stringOrNil("name"), content: body.stringOrNil("content"))
        return .unit
    case "ListWorldLists": return try asJSON(try await client.world.listLists())
    case "GetWorldList":
        return try await page(
            client, try await client.world.getList(listId: path.string("listId"), options: GetWorldListOptions(page: query.gatedString("page"))), follow)
    case "GetWorldPost": return try asJSON(try await client.world.getPost(postToken: path.string("postToken")))
    case "GetWorldPostEdit": return try asJSON(try await client.world.getPostEdit(postToken: path.string("postToken")))
    case "UpdateWorldPost":
        // Through the convenience, so update-clears.json proves its "" reaches the wire.
        try await client.world.updatePost(token: path.string("postToken"), subject: body.stringOrNil("subject"), content: body.stringOrNil("content"))
        return .unit
    case "DeleteWorldPost":
        try await client.world.deletePost(postToken: path.string("postToken"))
        return .unit
    case "CreateWorldPostPin":
        try await client.world.pinPost(postToken: path.string("postToken"))
        return .unit
    case "DeleteWorldPostPin":
        try await client.world.unpinPost(postToken: path.string("postToken"))
        return .unit
    case "DeleteSnippet":
        try await client.snippets.delete(snippetId: path.int("snippetId"))
        return .unit
    case "DeleteTopicCollecting":
        try await client.collections.deleteTopicCollecting(topicId: path.int("topicId"), collectionId: query.int("collection_id"))
        return .unit
    case "DeleteClip":
        try await client.clips.delete(clipId: path.int("clipId"))
        return .unit
    case "CreateSnippet":
        return try asJSON(
            try await client.snippets.create(
                body: CreateSnippetRequestContent(snippet: SnippetParams(name: body.string("name"), content: body.string("content")))))
    case "CreateTopicCollecting":
        try await client.collections.createTopicCollecting(topicId: path.int("topicId"), collectionId: query.int("collection_id"))
        return .unit
    case "CreateClip":
        return try asJSON(
            try await client.clips.create(
                body: CreateClipRequestContent(clip: ClipParams(entryId: body.int("entry_id"), content: body.string("content")))))
    case "CreateWorkflowStaging":
        try await client.workflows.createStaging(topicId: path.int("topicId"), workflowId: path.int("workflowId"), body: CreateWorkflowStagingRequestContent())
        return .unit
    case "UpdateWorkflow":
        try await client.workflows.update(workflowId: path.int("workflowId"), body: UpdateWorkflowRequestContent(workflow: WorkflowParams(name: body.string("name"))))
        return .unit
    case "UpdateWorkflowStage":
        try await client.workflows.updateStage(
            workflowId: path.int("workflowId"), stageId: path.int("stageId"),
            body: UpdateWorkflowStageRequestContent(workflowStage: WorkflowStageParams(name: body.string("name"))))
        return .unit
    case "CreateWorkflowStage":
        _ = try await client.workflows.createStage(workflowId: path.int("workflowId"), body: CreateWorkflowStageRequestContent())
        return .unit
    case "DeleteWorkflowStaging":
        try await client.workflows.deleteStaging(topicId: path.int("topicId"), workflowId: path.int("workflowId"))
        return .unit
    case "MoveWorkflowStaging":
        try await client.workflows.moveStaging(
            topicId: path.int("topicId"), workflowId: path.int("workflowId"),
            body: MoveWorkflowStagingRequestContent(
                workflowStaging: WorkflowStagingPayload(workflowStageId: body.int("workflow_stage_id"))))
        return .unit
    case "ListTimeTracks": return try await page(client, try await client.timeTracks.list(), follow)
    case "ListTimeTrackCategories": return try asJSON(try await client.timeTracks.listCategories())
    case "GetTopicPublication": return try asJSON(try await client.publications.get(topicId: path.int("topicId")))

    case "MarkPostingsSeen":
        try await client.postings.markSeen(body: postingIdsBody(body))
        return .unit
    case "MarkPostingsUnseen":
        try await client.postings.markUnseen(body: postingIdsBody(body))
        return .unit
    case "MovePostings":
        try await client.postings.movePostings(
            body: MovePostingsRequestContent(postingIds: body.intList("posting_ids"), boxId: body.int("box_id")))
        return .unit
    case "TrashPostings":
        try await client.postings.trash(body: TrashPostingsRequestContent(postingIds: body.intList("posting_ids")))
        return .unit
    case "MutePostings":
        try await client.postings.mute(body: postingIdsBody(body))
        return .unit
    case "UnmutePostings":
        try await client.postings.unmute(postingIds: query.string("posting_ids"))
        return .unit
    case "GetBundleUnseenPostings":
        return try await page(
            client,
            try await client.postings.getBundleUnseen(
                postingId: path.int("postingId"), options: GetBundleUnseenPostingsOptions(page: query.stringOrNil("page"))),
            follow)
    case "MarkPostingsSpam":
        try await client.postings.markSpam(body: postingIdsBody(body))
        return .unit
    case "AddPostingsToBoxGroup":
        try await client.postings.addToBoxGroup(
            body: AddPostingsToBoxGroupRequestContent(
                postingIds: body.intList("posting_ids"), boxId: body.int("box_id"), boxGroupId: body.int("box_group_id")))
        return .unit
    case "RemovePostingsFromBoxGroup":
        try await client.postings.removeFromBoxGroup(postingIds: query.string("posting_ids"))
        return .unit
    case "FilePostings":
        try await client.postings.file(
            body: FilePostingsRequestContent(postingIds: body.intList("posting_ids"), folderId: body.int("folder_id")))
        return .unit
    case "UnfilePostings":
        try await client.postings.unfile(
            postingIds: query.string("posting_ids"), options: UnfilePostingsOptions(folderId: query.gatedInt("folder_id")))
        return .unit
    case "CreateFolderForPostings":
        try await client.postings.createFolder(
            body: CreateFolderForPostingsRequestContent(
                postingIds: body.intList("posting_ids"), folder: FolderPayload(name: body.string("name"))))
        return .unit
    case "CancelPostingsBubbleUp":
        try await client.postings.cancelBubbleUp(postingIds: query.string("posting_ids"))
        return .unit
    case "SchedulePostingsBubbleUp":
        try await client.postings.scheduleBubbleUp(
            body: SchedulePostingsBubbleUpRequestContent(
                postingIds: body.intList("posting_ids"), slot: body.string("slot"), date: body.nonEmptyString("date")))
        return .unit
    case "BubbleUpPostingsNow":
        try await client.postings.bubbleUpNow(body: postingIdsBody(body))
        return .unit

    case "TrashTopic":
        try await client.topics.trash(
            topicId: path.int("topicId"), options: TrashTopicOptions(confirmDestroy: query.gatedString("confirm_destroy")))
        return .unit
    case "RestoreTopic":
        try await client.topics.restore(topicId: path.int("topicId"))
        return .unit
    case "UndoTopicSend":
        try await client.topics.undoSend(topicId: path.int("topicId"))
        return .unit
    case "MarkTopicHam":
        try await client.topics.markHam(topicId: path.int("topicId"))
        return .unit
    case "EmptyTrash":
        try await client.topics.emptyTrash()
        return .unit
    case "DeleteSpamTopic":
        try await client.topics.deleteSpam(topicId: path.int("topicId"))
        return .unit
    case "EmptySpam":
        try await client.topics.emptySpam()
        return .unit
    case "EraseScreenedOut":
        try await client.contacts.eraseScreenedOut()
        return .unit
    case "JoinSpamCorps":
        try await client.identity.joinSpamCorps()
        return .unit
    case "GetCalendarDay":
        return try asJSON(try await client.calendarPeriods.getDay(day: path.string("day")))
    case "GetCalendarWeek":
        return try asJSON(try await client.calendarPeriods.getWeek(week: path.string("week")))
    case "GetAccountBilling":
        return try asJSON(try await client.accounts.getBilling(accountId: path.int("accountId")))
    case "GetAccountInvoice":
        return try asJSON(try await client.accounts.getInvoice(accountId: path.int("accountId"), invoiceId: path.int("invoiceId")))
    case "GetAccountFamily":
        return try asJSON(try await client.accounts.getFamily(accountId: path.int("accountId")))
    case "GetStorefrontLocation":
        return try asJSON(try await client.identity.getStorefrontLocation(userId: path.int("userId")))
    case "ListEntryIcalEvents":
        return try await page(
            client,
            try await client.calendarEvents.listForEntry(
                entryId: path.int("entryId"),
                options: ListEntryIcalEventsOptions(
                    recentlySelectedCalendarId: query["recently_selected_calendar_id"]?.int, page: query.stringOrNil("page"))),
            follow)
    case "CreateContactNoteTyping":
        try await client.contacts.createNoteTyping(contactId: path.int("contactId"))
        return .unit
    case "SendEntryAgain":
        try await client.entries.sendEntryAgain(entryId: path.int("entryId"))
        return .unit
    case "CreateAccountCancellation":
        try await client.accounts.createCancellation(accountId: path.int("accountId"))
        return .unit
    case "GetAccountPaidStatus": return try asJSON(try await client.accounts.getPaidStatus(accountId: path.int("accountId")))
    case "ListAccountExports": return try asJSON(try await client.accounts.listExports(accountId: path.int("accountId")))
    case "CreateAccountExport":
        return try asJSON(try await client.accounts.createExport(
            accountId: path.int("accountId"), body: CreateAccountExportRequestContent(kind: body.string("kind"))))
    case "GetAccountExportDownload":
        return try asJSON(try await client.accounts.getExportDownload(accountId: path.int("accountId"), exportId: path.int("exportId")))
    case "GetAccountFamilyInvitation": return try asJSON(try await client.accounts.getFamilyInvitation(accountId: path.int("accountId")))
    case "CreateAccountFamilyInvitationAcceptance":
        try await client.accounts.createFamilyInvitationAcceptance(
            accountId: path.int("accountId"),
            body: CreateAccountFamilyInvitationAcceptanceRequestContent(invitationId: body.int("invitation_id")))
        return .unit
    case "GetClosedAccount": return try asJSON(try await client.accounts.getClosed(accountId: path.int("accountId")))
    case "CreateAccountDeletion":
        try await client.accounts.createDeletion(
            accountId: path.int("accountId"),
            body: CreateAccountDeletionRequestContent(confirmationPhrase: body.string("confirmation_phrase")))
        return .unit
    case "CreateDevice":
        return try asJSON(try await client.devices.create(body: CreateDeviceRequestContent(device: CreateDevicePayload(
            token: body.string("token"), platform: body.string("platform"), name: body.stringOrNil("name"),
            silent: body.boolOrNil("silent"), app: body.stringOrNil("app")))))
    case "UpdateDevice":
        try await client.devices.update(deviceId: path.string("deviceId"), body: UpdateDeviceRequestContent(device: UpdateDevicePayload(
            token: body.stringOrNil("token"), platform: body.stringOrNil("platform"), name: body.stringOrNil("name"),
            silent: body.boolOrNil("silent"), app: body.stringOrNil("app"))))
        return .unit
    case "DestroyDevice":
        try await client.devices.destroy(deviceId: path.string("deviceId"))
        return .unit
    case "CreateSudoSession":
        try await client.identity.createSudoSession(body: CreateSudoSessionRequestContent(password: SensitiveString(body.string("password"))))
        return .unit
    case "LeaveSpamCorps":
        try await client.identity.leaveSpamCorps()
        return .unit
    case "MoveTopic":
        try await client.topics.moveTopic(topicId: path.int("topicId"), body: MoveTopicRequestContent(boxId: body.int("box_id")))
        return .unit

    case "MarkEntrySpam":
        try await client.entries.markSpam(entryId: path.int("entryId"))
        return .unit
    case "RestoreEntry":
        try await client.entries.restore(entryId: path.int("entryId"))
        return .unit
    case "ReplyToCalendarEvent":
        try await client.calendarEvents.reply(
            eventId: path.int("eventId"), body: ReplyToCalendarEventRequestContent(calendarEventOutboundReply: calendarEventReply(body)))
        return .unit
    case "GetBoxGlance": return try asJSON(try await client.boxes.getGlance(boxId: path.int("boxId")))
    case "RecordBoxGlance":
        try await client.boxes.recordGlance(boxId: path.int("boxId"))
        return .unit
    case "CreateIcalFileUpload":
        try await client.calendars.createIcalFileUpload(body: CreateIcalFileUploadRequestContent(calendarIcalUploadFile: icalFileUpload(body)))
        return .unit
    case "ListAttendableContacts":
        return try asJSON(
            try await client.contacts.listAttendable(options: ListAttendableContactsOptions(includeSelf: query.boolOrNil("include_self"))))
    case "ListContactAttachments":
        return try await page(
            client,
            try await client.contacts.listAttachments(
                contactId: path.int("contactId"), options: ListContactAttachmentsOptions(page: query.stringOrNil("page"))),
            testCase.followsNextPage)
    case "ListDomainAttachments":
        return try await page(
            client,
            try await client.contacts.listDomainAttachments(
                domainId: path.int("domainId"), options: ListDomainAttachmentsOptions(page: query.stringOrNil("page"))),
            testCase.followsNextPage)
    case "ListContactEmailsFrom":
        return try await page(
            client,
            try await client.contacts.listEmailsFrom(
                contactId: path.int("contactId"), options: ListContactEmailsFromOptions(page: query.stringOrNil("page"))),
            testCase.followsNextPage)
    case "ListContactEmailsTo":
        return try await page(
            client,
            try await client.contacts.listEmailsTo(
                contactId: path.int("contactId"), options: ListContactEmailsToOptions(page: query.stringOrNil("page"))),
            testCase.followsNextPage)
    case "ReplyToEntryIcalEvent":
        try await client.calendarEvents.replyToIcalEvent(
            entryId: path.int("entryId"), icalEventId: path.int("icalEventId"),
            body: ReplyToEntryIcalEventRequestContent(calendarEventOutboundReply: entryIcalEventReply(body)))
        return .unit
    case "SyncEntryIcalEvent":
        try await client.calendarEvents.syncIcalEvent(
            entryId: path.int("entryId"), icalEventId: path.int("icalEventId"),
            options: SyncEntryIcalEventOptions(calendarId: query["calendar_id"]?.int))
        return .unit
    case "NewEntryForward": return try asJSON(try await client.entries.newForward(entryId: path.int("entryId")))

    case "NewBulkReply": return try asJSON(try await client.bulkReplies.newBulkReply(postingIds: query.string("posting_ids")))
    case "CreateBulkReply":
        return try asJSON(
            try await client.bulkReplies.create(
                body: BulkReplyRequestContent(
                    entryIds: body.intList("entry_ids"), message: BulkReplyMessagePayload(content: body.string("content")))))

    case "BundleContact":
        try await client.contacts.bundle(contactId: path.int("contactId"))
        return .unit
    case "UnbundleContact":
        try await client.contacts.unbundle(contactId: path.int("contactId"))
        return .unit
    case "UpdateContactClearance":
        try await client.contacts.updateClearance(
            contactId: path.int("contactId"), body: UpdateContactClearanceRequestContent(status: body.string("status")))
        return .unit
    case "GetClearances": return try await page(client, try await client.clearances.get(), follow)
    case "UpdateClearance":
        return try asJSON(
            try await client.clearances.update(
                clearanceId: path.int("clearanceId"), body: UpdateClearanceRequestContent(status: body.string("status"))))
    case "BulkUpdateClearances":
        return try asJSON(
            try await client.clearances.bulkUpdate(
                body: BulkUpdateClearancesRequestContent(ids: body.string("ids"), status: body.string("status"))))
    case "PuntClearances":
        try await client.clearances.punt()
        return .unit
    case "GetMyClearances": return try await page(client, try await client.clearances.getMy(), follow)
    case "UpdateMyClearance":
        return try asJSON(
            try await client.clearances.updateMy(
                clearanceId: path.int("clearanceId"), body: UpdateMyClearanceRequestContent(status: body.string("status"))))

    case "CreateContact":
        return try asJSON(
            try await client.contacts.create(
                body: CreateContactRequestContent(contact: contactPayload(body), actingUserId: body.gatedInt("acting_user_id"))))
    case "UpdateContact":
        return try asJSON(
            try await client.contacts.update(contactId: path.int("contactId"), body: ContactRequestContent(contact: contactPayload(body))))
    case "HideContact":
        try await client.contacts.hide(contactId: path.int("contactId"))
        return .unit
    case "RevealContact": return try asJSON(try await client.contacts.reveal(contactId: path.int("contactId")))
    case "UpdateContactAvatar":
        return try asJSON(
            try await client.contacts.updateAvatar(
                contactId: path.int("contactId"),
                body: ContactAvatarRequestContent(contact: ContactAvatarPayload(uploadedAvatar: body.string("uploaded_avatar")))))
    case "DeleteContactAvatar":
        try await client.contacts.deleteAvatar(contactId: path.int("contactId"))
        return .unit
    case "GetContactNote": return try asJSON(try await client.contacts.getNote(contactId: path.int("contactId")))
    case "MergeContacts":
        return try asJSON(
            try await client.contacts.merge(
                contactId: path.int("contactId"),
                body: MergeContactsRequestContent(mergingContactIds: body.intList("merging_contact_ids"))))
    case "GetContactImport": return try asJSON(try await client.contacts.getImport(importId: path.int("importId")))
    case "UpdateContactNote":
        return try asJSON(
            try await client.contacts.updateNote(
                contactId: path.int("contactId"),
                body: ContactNoteRequestContent(contact: ContactNotePayload(note: body.string("note")))))
    case "DeleteContactNote":
        try await client.contacts.deleteNote(contactId: path.int("contactId"))
        return .unit

    case "CreateBoxDesignation":
        try await client.designations.create(
            boxId: path.int("boxId"), body: CreateBoxDesignationRequestContent(contactId: body.int("contact_id")))
        return .unit
    case "DeleteBoxDesignation":
        try await client.designations.delete(boxId: path.int("boxId"), designationId: path.int("designationId"))
        return .unit
    case "ListBoxGroups": return try asJSON(try await client.boxes.listGroups(boxId: path.int("boxId")))
    case "GetBoxGroup":
        return try await page(client, try await client.boxes.getGroup(boxId: path.int("boxId"), groupId: path.int("groupId")), follow)
    case "CreateBoxGroup":
        return try asJSON(
            try await client.boxes.createGroup(
                boxId: path.int("boxId"), body: CreateBoxGroupRequestContent(postingIds: body.intList("posting_ids"))))
    case "DeleteBoxGroup":
        try await client.boxes.deleteGroup(boxId: path.int("boxId"), groupId: path.int("groupId"))
        return .unit
    case "MarkBoxSeen":
        try await client.boxes.markSeen(boxId: path.int("boxId"))
        return .unit

    case "GetFolder": return try await page(client, try await client.folders.get(folderId: path.int("folderId")), follow)

    case "ListCollections": return try asJSON(try await client.collections.list())
    case "GetCollection":
        return try await page(
            client,
            try await client.collections.get(
                collectionId: path.int("collectionId"), options: GetCollectionOptions(page: query.gatedString("page"))),
            follow)
    case "UpdateCollection":
        // Through the convenience, so update-clears.json proves its "" reaches the wire.
        try await client.collections.updateCollection(
            collectionId: path.int("collectionId"),
            params: UpdateCollectionParams(name: body.stringOrNil("name"), summary: body.stringOrNil("summary")))
        return .unit

    case "ListStickies":
        return try asJSON(try await client.stickies.list(options: ListStickiesOptions(limit: query.gatedInt("limit").map { Int32($0) })))
    case "CreateSticky": return try asJSON(try await client.stickies.create(body: stickyBody(body)))
    case "UpdateSticky":
        // Through the convenience, so update-clears.json proves its "" reaches the wire.
        return try asJSON(
            try await client.stickies.updateSticky(
                stickyId: path.int("stickyId"), body: body.stringOrNil("body"), size: try body.nonEmptyString("size").map(StickySize.parse)))
    case "DeleteCollection":
        try await client.collections.delete(collectionId: path.int("collectionId"))
        return .unit
    case "DeleteSticky":
        try await client.stickies.delete(stickyId: path.int("stickyId"))
        return .unit
    case "MoveSticky":
        try await client.stickies.moveSticky(
            body: MoveStickyRequestContent(id: body.int("id"), position: Int32(clamping: body.int("position"))))
        return .unit

    case "CreateTimeTrack":
        return try asJSON(
            try await client.timeTracks.create(
                body: TimeTrackRequestContent(
                    startsAt: try instant(body.string("starts_at")), endsAt: try instant(body.string("ends_at")),
                    categoryTitle: body.nonEmptyString("category_title"), notes: body.nonEmptyString("notes"))))
    case "DeleteTimeTrack":
        try await client.timeTracks.delete(timeTrackId: path.int("timeTrackId"))
        return .unit

    case "CreateHabit":
        return try asJSON(try await client.habits.create(body: habitBody(body), requestOptions: testCase.requestOptions))
    case "UpdateHabit": return try asJSON(try await client.habits.update(habitId: path.int("habitId"), body: habitBody(body)))
    case "DeleteHabit":
        try await client.habits.delete(habitId: path.int("habitId"))
        return .unit
    case "StopHabit":
        try await client.habits.stop(habitId: path.int("habitId"))
        return .unit
    case "ResumeHabit":
        try await client.habits.resume(habitId: path.int("habitId"))
        return .unit

    case "CreateToken": return try asJSON(try await client.oauth.createToken(body: grantBody(body)))
    case "RevokeToken":
        try await client.oauth.revokeToken(
            body: RevokeTokenRequestContent(clientId: body.string("client_id"), token: SensitiveString(body.string("token"))))
        return .unit

    default:
        throw unknown(testCase.operation)
    }
}

/// A token grant as the case writes it: the secrets as the SDK holds them, and a member the case
/// leaves out left off the wire.
private func grantBody(_ body: FixtureJSON) -> CreateTokenRequestContent {
    let secret = { (key: String) -> SensitiveString? in body.nonEmptyString(key).map { SensitiveString($0) } }
    return CreateTokenRequestContent(
        grantType: body.string("grant_type"), clientId: body.string("client_id"), installId: body.string("install_id"),
        code: secret("code"), redirectUri: body.nonEmptyString("redirect_uri"), codeVerifier: secret("code_verifier"),
        refreshToken: secret("refresh_token"))
}

/// A HEY-layer operation, the hand-written conveniences the generated methods sit under.
private func executeHeyOperation(_ client: HeyClient, _ testCase: TestCase) async throws -> Outcome {
    let path = testCase.pathParams
    let body = testCase.requestBody
    switch testCase.operation {
    // Generated operations, sent through the client a HEY-layer case configures.
    case "DeleteMessage", "DownloadMessageOriginal", "GetAccountInvoice", "RenameTopic", "GetCollection", "CreateCalendarTodo", "DeleteCollection", "UpdateWorkflow", "CreateSnippet", "CreateHabit",
        "CreateTopicCollecting", "CreateClip", "CreateCollection", "CreateFolder", "UpdateSnippet", "DeleteSnippet", "DeleteTopicCollecting", "DeleteClip",
        // update-clears.json: each sends a member as "", which the generated payload carries.
        "UpdateCollection", "UpdateWorldPost", "UpdateSticky", "UpdateTimeTrack", "UpdateDevice":
        return try await executeOperation(client, testCase)
    // A null contact_id is the last used address, which only the convenience can send.
    case "UpdateDefaultSender":
        try await client.identity.setDefaultSender(body["contact_id"]?.int)
        return .unit
    // The restore convenience answers the thread; Go's answers nothing, so the cases read only
    // whether it went through.
    case "RestoreEntry":
        try await client.entries.restoreEntry(entryId: path.int("entryId"))
        return .unit
    // The reply convenience answers whether the reply deleted the event.
    case "ReplyToCalendarEvent":
        return try asJSON([
            "event_deleted": try await client.calendarEvents.replyToCalendarEvent(eventId: path.int("eventId"), reply: calendarEventReply(body))
        ])
    case "CreateIcalFileUpload":
        let upload = icalFileUpload(body)
        try await client.calendars.importIcalFile(signedId: upload.icalFile, calendarId: upload.destinationCalendarId)
        return .unit
    case "ReplyToEntryIcalEvent":
        try await client.calendarEvents.replyToEntryIcalEvent(
            entryId: path.int("entryId"), icalEventId: path.int("icalEventId"), reply: entryIcalEventReply(body))
        return .unit
    case "SyncEntryIcalEvent":
        try await client.calendarEvents.syncEntryIcalEvent(
            entryId: path.int("entryId"), icalEventId: path.int("icalEventId"), calendarId: testCase.queryParams["calendar_id"]?.int)
        return .unit
    case "UndoSend":
        return try asJSON(["entry_id": try await client.topics.undoTopicSend(topicId: path.int("topicId"))])
    case "ListBoxes": return try await page(client, try await client.boxes.list(requestOptions: testCase.requestOptions), testCase.followsNextPage)
    case "GetWorkflowStage":
        return try asJSON(try await client.workflows.stage(workflowId: path.int("workflowId"), stageId: path.int("stageId")))
    case "UpdateCalendarEvent":
        try await client.calendarEvents.update(eventId: path.int("eventId"), update: calendarEventUpdate(body))
        return .unit
    case "DeleteCalendarEvent":
        try await client.calendarEvents.delete(eventId: path.int("eventId"))
        return .unit
    case "DeleteCalendarEventOccurrence":
        try await client.calendarEvents.deleteOccurrenceScoped(
            occurrence: try OccurrenceId.parse(path.string("occurrenceId")), scope: try OccurrenceScope.parse(body.string("scope")))
        return .unit
    case "UpdateCalendarEventOccurrence":
        return try asJSON(
            try await client.calendarEvents.updateOccurrence(
                occurrence: try OccurrenceId.parse(path.string("occurrenceId")), scope: try OccurrenceScope.parse(body.string("scope")),
                params: UpdateCalendarEventParams(startTime: body.string("start_time"))))
    case "DeleteExtenzion":
        try await client.extenzions.delete(accountId: path.int("accountId"), extenzionId: path.int("extenzionId"))
        return .unit
    case "CreateReply":
        return try asJSON(try await client.entries.reply(entryId: path.int("entryId"), reply: replyContent(body)))
    case "CreateReplyDraft":
        _ = try await client.entries.replyDraft(entryId: path.int("entryId"), reply: replyContent(body))
        return .unit
    case "CreateDraft":
        _ = try await client.messages.createDraft(draftContent(body))
        return .unit
    case "UpdateDraft":
        try await client.messages.updateDraft(entryId: path.int("entryId"), draft: draftContent(body))
        return .unit
    case "SendDraft":
        return try asJSON(try await client.messages.sendDraft(entryId: path.int("entryId"), draft: draftContent(body)))
    case "SendMessage":
        let draft = draftContent(body)
        return try asJSON(
            try await client.messages.send(
                MessageContent(
                    subject: draft.subject, content: draft.content, to: draft.to, cc: draft.cc, bcc: draft.bcc,
                    actingSenderId: draft.actingSenderId)))
    case "CreateContactImport":
        _ = try await client.contacts.createImport(filename: body.string("filename"), vcard: Data(body.string("vcard").utf8))
        return .unit
    case "ImportWorldSubscribers":
        try await client.world.importSubscribers(
            listEmailAddress: body.string("list_email_address"), filename: body.string("filename"),
            csv: Data(body.string("csv").utf8))
        return .unit
    // The form conveniences, each taking only its own success answer as success.
    case "UndoBulkReplySend":
        try await client.bulkReplies.undo(bulkReplyId: path.int("bulkReplyId"))
        return .unit
    case "UpdateTimeTrackCategory":
        try await client.timeTracks.updateCategory(categoryId: path.int("categoryId"), title: body.string("title"))
        return .unit
    default:
        throw unknown(testCase.operation)
    }
}

private func executeAccountScopedOperation(_ client: HeyClient, _ testCase: TestCase) async throws -> Outcome {
    switch testCase.operation {
    case "DeleteMessage": return try await executeOperation(client, testCase)
    case "ListBoxes": return try await page(client, try await client.boxes.list(requestOptions: testCase.requestOptions), testCase.followsNextPage)
    default: throw unknown(testCase.operation)
    }
}

private func messageBody(_ body: FixtureJSON) -> CreateMessageRequestContent {
    CreateMessageRequestContent(
        actingSenderId: body.int("acting_sender_id"),
        message: MessagePayload(subject: body.string("subject"), content: body.string("content")))
}

private func postingIdsBody(_ body: FixtureJSON) -> MarkPostingsRequestContent {
    MarkPostingsRequestContent(postingIds: body.intList("posting_ids"))
}

private func contactPayload(_ body: FixtureJSON) -> ContactPayload {
    ContactPayload(
        name: body.string("name"), emailAddress: body.nonEmptyString("email_address").map { SensitiveString($0) },
        aliasEmailAddresses: body.stringListOrNil("alias_email_addresses"))
}

private func stickyBody(_ body: FixtureJSON) -> StickyRequestContent {
    StickyRequestContent(sticky: StickyPayload(body: body.stringOrNil("body"), size: body.nonEmptyString("size")))
}

private func habitBody(_ body: FixtureJSON) -> HabitRequestContent {
    HabitRequestContent(
        calendarHabit: HabitPayload(
            name: body.nonEmptyString("name"), icon: body.nonEmptyString("icon"), color: body.nonEmptyString("color"),
            days: body.intListOrNil("days")?.map { Int32(clamping: $0) }))
}

private func calendarEventUpdate(_ body: FixtureJSON) -> CalendarEventUpdate {
    CalendarEventUpdate(
        title: body.stringOrNil("title"), startsAt: body.stringOrNil("starts_at"), endsAt: body.stringOrNil("ends_at"),
        allDay: body.boolOrNil("all_day"), startTime: body.stringOrNil("start_time"), endTime: body.stringOrNil("end_time"))
}

private func entryIcalEventReply(_ body: FixtureJSON) -> EntryIcalEventReply {
    let reply = body["calendar_event_outbound_reply"] ?? .null
    return EntryIcalEventReply(
        status: reply.string("status"), senderEmailAddress: reply.string("sender_email_address"), calendarId: reply["calendar_id"]?.int)
}

private func icalFileUpload(_ body: FixtureJSON) -> IcalFileUpload {
    let upload = body["calendar_ical_upload_file"] ?? .null
    return IcalFileUpload(icalFile: upload.string("ical_file"), destinationCalendarId: upload.int("destination_calendar_id"))
}

private func calendarEventReply(_ body: FixtureJSON) -> CalendarEventReply {
    let reply = body["calendar_event_outbound_reply"] ?? .null
    return CalendarEventReply(status: reply.string("status"), senderEmailAddress: reply.string("sender_email_address"))
}

private func replyContent(_ body: FixtureJSON) -> ReplyContent {
    ReplyContent(
        actingSenderId: body.int("acting_sender_id"), subject: body.string("subject"), content: body.string("content"),
        to: body.stringList("to"), cc: body.stringList("cc"), bcc: body.stringList("bcc"),
        markDone: body.boolOrNil("mark_done") ?? false, pop: body.boolOrNil("pop") ?? false,
        bubbleUpOn: body.stringOrNil("bubble_up_on"))
}

/// The draft a lifecycle case sends, acting sender included. A case that names no sender leaves it
/// to the client to resolve.
private func draftContent(_ body: FixtureJSON) -> DraftContent {
    DraftContent(
        subject: body.string("subject"), content: body.string("content"), to: body.stringList("to"), cc: body.stringList("cc"),
        bcc: body.stringList("bcc"), actingSenderId: body.gatedInt("acting_sender_id"),
        markDone: body.boolOrNil("mark_done") ?? false, pop: body.boolOrNil("pop") ?? false)
}
