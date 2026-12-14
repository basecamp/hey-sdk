import Foundation

/// A message to deliver: the subject, the Trix HTML body and the recipients per kind.
public struct MessageContent: Sendable, Equatable {
    /// The subject line.
    public var subject: String
    /// The body, as Trix HTML.
    public var content: String
    /// The addresses the message goes to.
    public var to: [String]
    /// The addresses copied on it.
    public var cc: [String]
    /// The addresses copied on it without the others seeing.
    public var bcc: [String]
    /// The identity the message goes out as. Nil resolves the client's default sender.
    public var actingSenderId: Int?
    /// Bubble the new thread up on this day unless someone replies by then: YYYY-MM-DD, "today" or
    /// "tomorrow". HEY's "Send & Bubble Up if no reply"; nil asks nothing.
    public var bubbleUpOn: String?

    /// A message from its parts.
    public init(
        subject: String = "", content: String = "", to: [String] = [], cc: [String] = [], bcc: [String] = [],
        actingSenderId: Int? = nil, bubbleUpOn: String? = nil
    ) {
        self.subject = subject
        self.content = content
        self.to = to
        self.cc = cc
        self.bcc = bcc
        self.actingSenderId = actingSenderId
        self.bubbleUpOn = bubbleUpOn
    }
}

/// When a draft goes out, read in UTC, as HEY's API reads every JSON request's times.
/// HEY schedules to the hour.
public struct DeliverySchedule: Sendable, Equatable {
    /// `YYYY-MM-DD`, "today" or "tomorrow".
    public var date: String
    /// 0 through 23.
    public var hour: Int

    /// A schedule from its parts.
    public init(date: String, hour: Int) {
        self.date = date
        self.hour = hour
    }
}

/// The whole of what a draft carries. HEY revises a draft from the whole of it, so a caller edits
/// by reading the draft, changing fields and sending everything back: empty recipients remove
/// them, and a nil schedule clears one already set.
public struct DraftContent: Sendable, Equatable {
    /// The subject line.
    public var subject: String
    /// The body, as Trix HTML.
    public var content: String
    /// The addresses the draft goes to.
    public var to: [String]
    /// The addresses copied on it.
    public var cc: [String]
    /// The addresses copied on it without the others seeing.
    public var bcc: [String]
    /// The identity the draft is saved — and ultimately delivered — as. Nil resolves the client's
    /// default sender. A caller who chose an alternate identity carries it on every revision, since
    /// a revision that leaves it out hands the draft back to the default one.
    public var actingSenderId: Int?
    /// When HEY delivers the draft on its own. Nil is a draft that waits to be sent.
    public var schedule: DeliverySchedule?
    /// Once ``MessagesService/sendDraft(entryId:draft:)`` delivers a reply drafted in a thread, move
    /// the sender's own posting of it to the Imbox: HEY's "Send & Mark Done". Saving a draft ignores it.
    public var markDone: Bool
    /// Once ``MessagesService/sendDraft(entryId:draft:)`` delivers a reply drafted in a thread, cancel
    /// the bubble up on the sender's own posting of it: HEY's "Send & Pop". Saving a draft ignores it.
    public var pop: Bool
    /// Bubble the thread up on this day unless someone replies by then: YYYY-MM-DD, "today" or
    /// "tomorrow". HEY's "Send & Bubble Up if no reply"; only sending the draft sends it, and nil asks nothing.
    public var bubbleUpOn: String?

    /// A draft from its parts.
    public init(
        subject: String = "", content: String = "", to: [String] = [], cc: [String] = [], bcc: [String] = [],
        actingSenderId: Int? = nil, schedule: DeliverySchedule? = nil, bubbleUpOn: String? = nil,
        markDone: Bool = false, pop: Bool = false
    ) {
        self.subject = subject
        self.content = content
        self.to = to
        self.cc = cc
        self.bcc = bcc
        self.actingSenderId = actingSenderId
        self.schedule = schedule
        self.markDone = markDone
        self.pop = pop
        self.bubbleUpOn = bubbleUpOn
    }
}

/// Delivery and draft conveniences on top of the generated surface (`create`, `update`, `get`,
/// `getEdit`).
extension MessagesService {
    /// Delivers a new message through HEY's undo-delay window, and answers what HEY said about it:
    /// the entry that went out, the thread it started, its subject and whether Undo Send is holding
    /// it back. An answer that cannot be read costs the ids rather than the send. Delivery needs
    /// somebody to deliver to, so at least one recipient is required. A message addressed to HEY
    /// World alone is published there rather than mailed: HEY answers with a redirect to the post,
    /// which is the send, and the answer is an empty `SentMessage`.
    /// Publishing takes a session-equivalent token: under a scoped one HEY refuses the message
    /// with an `insufficient_scope` error and writes nothing. An author HEY does not let publish
    /// gets an ordinary delivery.
    ///
    /// - Throws: ``HeyError/usage(message:hint:)`` for a message addressed to nobody, before
    ///   anything is sent. `HeyError.api` whose `httpStatus` is the redirect's for any other
    ///   redirect, which sent nothing and is not followed: HEY enters a new message as a draft before
    ///   it delivers it, and answers so for one it then keeps unsent (addressed to no one it could
    ///   deliver to, the account at its sending limit, or a delivery it could not queue). That draft
    ///   stays in Drafts, so sending the message again makes a second one.
    @discardableResult
    public func send(_ message: MessageContent) async throws -> SentMessage {
        guard messageHasRecipients(message.to, message.cc, message.bcc) else {
            throw HeyError.usage(message: "a message needs at least one recipient (to, cc or bcc)")
        }
        let body = CreateMessageRequestContent(
            actingSenderId: try await senderId(message.actingSenderId),
            message: MessagePayload(subject: message.subject, content: message.content),
            entry: scheduleBubbleUp(deliveredMessageEntry(message.to, message.cc, message.bcc), on: message.bubbleUpOn))
        var operation = try client.operation(Routes.createMessage, [])
        try operation.json(body)
        operation.captureRedirects()
        // The redirect is made the error inside the operation, so the hooks hear the error the caller gets.
        operation.quiet()
        return try await client.asOperation(operation.info) {
            let response = try await client.execute(operation)
            if redirectsToWorldPost(response) {
                return SentMessage()
            }
            if (300...399).contains(response.status) {
                throw entryWriteRedirected(response, entryId: 0, flushes: false, done: "sent", otherwise: sendRedirected("the message"))
            }
            return sentMessage(from: response)
        }
    }

    /// Saves a new message as a draft instead of delivering it, and answers the draft's entry id —
    /// the id ``getEdit(messageId:)``, ``updateDraft(entryId:draft:)``,
    /// ``sendDraft(entryId:draft:)`` and ``EntriesService/deleteDraft(entryId:)`` take. A draft
    /// needs no recipients.
    ///
    /// - Throws: ``HeyError/api(message:httpStatus:retryable:detail:)`` when the save names no
    ///   entry id in its `Location`, which the hooks hear as the operation's end, or when HEY
    ///   answers with a redirect, which is no save it can name and is not followed; its
    ///   `httpStatus` is the redirect's.
    public func createDraft(_ draft: DraftContent) async throws -> Int {
        var operation = try client.operation(Routes.createMessage, [])
        try operation.json(try await draftedRequest(draft))
        return try await client.savedDraft(
            operation, entryId: 0, otherwise: "HEY did not save the draft: it answered with a redirect, not the draft's Location")
    }

    /// Revises a draft in place from the whole of `draft`. A trashed draft that was never sent is
    /// restored by the revision.
    ///
    /// HEY answers a saved draft with a 204 alone. An entry that is no longer a draft it can revise
    /// is answered otherwise, and nothing is saved: one sent and since trashed is redirected to where
    /// it was, which this takes as the answer rather than follow; one sent and still active, or held
    /// by Undo Send, is a 422 saying it was already sent.
    ///
    /// - Throws: `HeyError.api` whose `httpStatus` is the redirect's when HEY redirects rather than
    ///   saving the draft.
    public func updateDraft(entryId: Int, draft: DraftContent) async throws {
        var operation = try client.operation(Routes.updateMessage, [entryId])
        operation.resourceId(entryId)
        try operation.json(try await draftedRequest(draft))
        operation.captureRedirects()
        // The redirect is made the error inside the operation, so the hooks hear the error the caller gets.
        operation.quiet()
        try await client.asOperation(operation.info) {
            let response = try await client.execute(operation)
            if (300...399).contains(response.status) {
                throw entryWriteRedirected(
                    response, entryId: entryId, flushes: false, done: "saved",
                    otherwise: "HEY did not save the draft: entry \(entryId) is not a draft it can revise (a message sent and since trashed)")
            }
        }
    }

    /// Delivers a draft through HEY's undo-delay window. The revision and the delivery are one
    /// request, so the draft's final state rides along. It is never retried, despite the PUT: it
    /// triggers a delivery, and a resend after an ambiguous first attempt could send twice.
    ///
    /// It answers what HEY said about the delivery, as ``send(_:)`` does. The entry that went out
    /// is normally the draft itself; a draft that breaks out into a thread of its own on a Domains
    /// account goes out as a new entry, and `id` names that one. A draft addressed to HEY World alone
    /// is published there rather than mailed: HEY answers with a redirect to the post, which is the
    /// send, and the answer is an empty `SentMessage`.
    /// Publishing takes a session-equivalent token: under a scoped one HEY refuses the message
    /// with an `insufficient_scope` error and writes nothing. An author HEY does not let publish
    /// gets an ordinary delivery.
    ///
    /// - Throws: ``HeyError/usage(message:hint:)`` for a draft addressed to nobody, before anything
    ///   is sent. `HeyError.api` whose `httpStatus` is the redirect's for any other redirect, which
    ///   sent nothing and is not followed: HEY answers so for an entry it will not revise (a message
    ///   sent and since trashed) and for a draft it kept unsent (addressed to no one it could deliver
    ///   to, the account at its sending limit, or a delivery it could not queue).
    @discardableResult
    public func sendDraft(entryId: Int, draft: DraftContent) async throws -> SentMessage {
        guard messageHasRecipients(draft.to, draft.cc, draft.bcc) else {
            throw HeyError.usage(message: "sending a draft needs at least one recipient (to, cc or bcc)")
        }
        var entry = deliveredMessageEntry(draft.to, draft.cc, draft.bcc)
        entry.markDone = draft.markDone ? "true" : nil
        entry.pop = draft.pop ? "true" : nil
        let body = CreateMessageRequestContent(
            actingSenderId: try await senderId(draft.actingSenderId),
            message: MessagePayload(subject: draft.subject, content: draft.content),
            entry: scheduleBubbleUp(entry, on: draft.bubbleUpOn))
        var operation = try client.operation(Routes.updateMessage, [entryId])
        operation.resourceId(entryId)
        try operation.json(body)
        operation.idempotent = false
        operation.captureRedirects()
        // The redirect is made the error inside the operation, so the hooks hear the error the caller gets.
        operation.quiet()
        return try await client.asOperation(operation.info) {
            let response = try await client.execute(operation)
            if redirectsToWorldPost(response) {
                return SentMessage()
            }
            if (300...399).contains(response.status) {
                throw entryWriteRedirected(
                    response, entryId: entryId, flushes: false, done: "sent",
                    otherwise: "HEY did not send entry \(entryId): it answered with a redirect, not the sent message (a message sent and since trashed, or a draft HEY kept unsent)")
            }
            return sentMessage(from: response)
        }
    }

    private func senderId(_ chosen: Int?) async throws -> Int {
        if let chosen { return chosen }
        return try await client.defaultSenderId()
    }

    private func draftedRequest(_ draft: DraftContent) async throws -> CreateMessageRequestContent {
        var entry = draftedMessageEntry(draft.to, draft.cc, draft.bcc)
        if let schedule = draft.schedule {
            entry.scheduledDelivery = "true"
            entry.scheduledDeliveryAtDate = schedule.date
            entry.scheduledDeliveryAtHour = String(schedule.hour)
        }
        return CreateMessageRequestContent(
            actingSenderId: try await senderId(draft.actingSenderId),
            message: MessagePayload(subject: draft.subject, content: draft.content),
            entry: entry)
    }
}

/// What `entry.status` carries to keep an entry a draft. Any other value, or omitting it, has HEY
/// deliver it.
private let draftedStatus = "drafted"

/// The error message for a redirect HEY answered a new message or a reply with in place of the sent
/// message.
func sendRedirected(_ what: String) -> String {
    "HEY did not send \(what): it answered with a redirect, not the sent message, as it does when it keeps it as an unsent draft "
        + "(addressed to no one it could deliver to, the account at its sending limit, or a delivery it could not queue)"
}

extension HeyClient {
    /// Sends a draft save and answers the draft's entry id out of its `Location`. The route follows
    /// no redirect, and one is the error, made inside the operation so the hooks hear the error the
    /// caller gets.
    func savedDraft(_ operation: HeyOperation, entryId: Int, otherwise: String) async throws -> Int {
        var operation = operation
        operation.captureRedirects()
        operation.quiet()
        return try await asOperation(operation.info) {
            let response = try await execute(operation)
            if (300...399).contains(response.status) {
                throw entryWriteRedirected(response, entryId: entryId, flushes: false, done: "saved", otherwise: otherwise)
            }
            return try draftEntryIdFromLocation(response)
        }
    }
}

func messageHasRecipients(_ to: [String], _ cc: [String], _ bcc: [String]) -> Bool {
    !to.isEmpty || !cc.isEmpty || !bcc.isEmpty
}

/// The entry of a message HEY delivers, whose recipient kinds are the ones that name somebody.
/// Asks HEY to bubble the thread up on a day unless someone replies by then: HEY's "Send & Bubble Up
/// if no reply". A nil or empty day asks nothing.
func scheduleBubbleUp(_ entry: MessageEntryPayload, on day: String?) -> MessageEntryPayload {
    guard let day, !day.isEmpty else { return entry }
    var scheduled = entry
    scheduled.scheduledBubbleUp = "true"
    scheduled.scheduledBubbleUpOn = day
    return scheduled
}

func deliveredMessageEntry(_ to: [String], _ cc: [String], _ bcc: [String]) -> MessageEntryPayload {
    MessageEntryPayload(
        addressed: MessageAddressed(
            directly: to.isEmpty ? nil : to,
            copied: cc.isEmpty ? nil : cc,
            blindcopied: bcc.isEmpty ? nil : bcc))
}

/// The entry of a message HEY keeps as a draft. Every recipient kind is present, empty ones
/// included: a draft addressed to nobody yet is the normal case, and on a revision an empty list is
/// how recipients are removed.
func draftedMessageEntry(_ to: [String], _ cc: [String], _ bcc: [String]) -> MessageEntryPayload {
    MessageEntryPayload(addressed: MessageAddressed(directly: to, copied: cc, blindcopied: bcc), status: draftedStatus)
}

/// What HEY answered for a message it has just delivered — a new message, a reply or a sent
/// draft. By the time it is read the message has gone out, so an answer that cannot be read costs
/// the ids rather than the send: a caller told the send failed would send it again. The routes are
/// `lenientSuccess` (ADR-005), so a body the client would not hold arrives here as no body, and one
/// that does not decode is read as `{}`. A HEY that
/// predates the ids answers `{}` — or, while Undo Send holds the delivery back, only the undo
/// members, and `delayed` is read from `undoAction` there, since an undo is only offered while the
/// delivery is delayed.
func sentMessage(from response: Response) -> SentMessage {
    var sent = (try? response.json(SentMessage.self)) ?? SentMessage()
    if sent.delayed == nil && sent.undoAction != nil {
        sent.delayed = true
    }
    return sent
}

/// The entry id out of the `Location` a draft save answers with: the save serves no body, so the
/// header is the only place the id is named.
func draftEntryIdFromLocation(_ response: Response) throws -> Int {
    guard let location = response.header("Location") else {
        throw HeyError.api(
            message: "draft saved but the response named no Location; cannot report the draft's id", httpStatus: response.status,
            retryable: false, detail: ErrorDetail())
    }
    // An empty Location resolves to the request's own path, which names no entry, as Kotlin reads it.
    if location.trimmingCharacters(in: .whitespaces).isEmpty {
        throw HeyError.api(
            message: "draft saved but its Location \"\" names no entry id", httpStatus: response.status,
            retryable: false, detail: ErrorDetail())
    }
    guard let target = resolveReference(response.url, location),
          let path = URLComponents(url: target, resolvingAgainstBaseURL: true)?.percentEncodedPath
    else {
        throw HeyError.api(
            message: "draft saved but its Location \"\(redactLocation(location))\" is unreadable", httpStatus: response.status,
            retryable: false, detail: ErrorDetail())
    }
    var trimmed = Substring(path)
    while trimmed.hasSuffix("/") { trimmed.removeLast() }
    let last = trimmed.split(separator: "/", omittingEmptySubsequences: false).last ?? ""
    guard let entryId = Int(last), entryId > 0 else {
        throw HeyError.api(
            message: "draft saved but its Location \"\(redactLocation(location))\" names no entry id", httpStatus: response.status,
            retryable: false, detail: ErrorDetail())
    }
    return entryId
}
