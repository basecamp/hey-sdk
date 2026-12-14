import Foundation

/// A reply, as the reply prefill (``EntriesService/newReply(entryId:)``) hands its parts over.
public struct ReplyContent: Sendable, Equatable {
    /// The identity the reply goes out as. HEY resolves a reply's sender from the thread and hands
    /// it back as the prefill's sender; pass that id. Zero falls back to the client's default
    /// sender, which on a shared address is the wrong identity.
    public var actingSenderId: Int
    /// HEY derives no subject for a reply, so pass the prefill's "Re: …". Empty leaves it off the
    /// wire.
    public var subject: String
    /// The reply body alone: HEY appends the quoted original at delivery.
    public var content: String
    /// The addresses the reply goes to.
    public var to: [String]
    /// The addresses copied on it.
    public var cc: [String]
    /// The addresses copied on it without the others seeing.
    public var bcc: [String]
    /// Once the reply is delivered, move the sender's own posting of the thread to the Imbox: HEY's
    /// "Send & Mark Done" for a thread in Reply Later or Set Aside. A reply draft does not send it.
    public var markDone: Bool
    /// Once the reply is delivered, cancel the bubble up on the sender's own posting of the thread:
    /// HEY's "Send & Pop" for a bubbled-up thread. A reply draft does not send it.
    public var pop: Bool
    /// Bubble the thread up on this day unless someone replies by then: YYYY-MM-DD, "today" or
    /// "tomorrow". HEY's "Send & Bubble Up if no reply"; nil asks nothing. A reply draft does not send it.
    public var bubbleUpOn: String?

    /// A reply from its parts.
    public init(actingSenderId: Int = 0, subject: String = "", content: String = "", to: [String] = [], cc: [String] = [], bcc: [String] = [], markDone: Bool = false, pop: Bool = false, bubbleUpOn: String? = nil) {
        self.actingSenderId = actingSenderId
        self.subject = subject
        self.content = content
        self.to = to
        self.cc = cc
        self.bcc = bcc
        self.markDone = markDone
        self.pop = pop
        self.bubbleUpOn = bubbleUpOn
    }
}

/// Reply conveniences on top of the generated surface (`createReply`, `newReply`, `deleteDraft`,
/// ...).
extension EntriesService {
    /// Delivers a reply to an entry. HEY does not reply-all on the caller's behalf, and saves an
    /// unaddressed reply as a draft rather than delivering it, so the recipients are required.
    ///
    /// It answers what HEY said about the delivery, as ``MessagesService/send(_:)`` does. `topicId`
    /// is the thread the reply landed on: the one replied to, or — for a reply that breaks out into
    /// a thread of its own on a Domains account — the new one.
    ///
    /// - Throws: ``HeyError/usage(message:hint:)`` for a reply addressed to nobody, before anything
    ///   is sent. `HeyError.api` whose `httpStatus` is the redirect's for any redirect, which sent
    ///   nothing and is not followed: HEY enters a reply as a draft before it delivers it, and answers
    ///   so for one it then keeps unsent (addressed to no one it could deliver to, the account at its
    ///   sending limit, or a delivery it could not queue). That draft stays in Drafts, so replying
    ///   again makes a second one.
    @discardableResult
    public func reply(entryId: Int, reply: ReplyContent) async throws -> SentMessage {
        guard messageHasRecipients(reply.to, reply.cc, reply.bcc) else {
            throw HeyError.usage(message: "a reply needs at least one recipient (to, cc or bcc); HEY saves an unaddressed reply as a draft")
        }
        let body = CreateReplyRequestContent(
            actingSenderId: try await senderFor(reply),
            message: replyPayload(reply),
            entry: replyEntry(reply))
        var operation = try client.operation(Routes.createReply, [entryId])
        operation.resourceId(entryId)
        try operation.json(body)
        operation.captureRedirects()
        // The redirect is made the error inside the operation, so the hooks hear the error the caller gets.
        operation.quiet()
        return try await client.asOperation(operation.info) {
            let response = try await client.execute(operation)
            if (300...399).contains(response.status) {
                throw entryWriteRedirected(response, entryId: entryId, flushes: false, done: "sent", otherwise: sendRedirected("the reply"))
            }
            return sentMessage(from: response)
        }
    }

    /// Saves a reply as a draft instead of delivering it, and answers the draft's entry id. It
    /// needs no recipients. HEY answers a saved draft with a 204 and its `Location`.
    ///
    /// - Throws: `HeyError.api` whose `httpStatus` is the redirect's when HEY answers with a
    ///   redirect, which is no save it can name and is not followed.
    public func replyDraft(entryId: Int, reply: ReplyContent) async throws -> Int {
        let body = CreateReplyRequestContent(
            actingSenderId: try await senderFor(reply),
            message: replyPayload(reply),
            entry: draftedMessageEntry(reply.to, reply.cc, reply.bcc))
        var operation = try client.operation(Routes.createReply, [entryId])
        operation.resourceId(entryId)
        try operation.json(body)
        return try await client.savedDraft(
            operation, entryId: entryId, otherwise: "HEY did not save the reply draft: it answered with a redirect, not the draft's Location")
    }

    private func senderFor(_ reply: ReplyContent) async throws -> Int {
        reply.actingSenderId == 0 ? try await client.defaultSenderId() : reply.actingSenderId
    }

    private func replyEntry(_ reply: ReplyContent) -> MessageEntryPayload {
        var entry = deliveredMessageEntry(reply.to, reply.cc, reply.bcc)
        if reply.markDone {
            entry.markDone = "true"
        }
        if reply.pop {
            entry.pop = "true"
        }
        return scheduleBubbleUp(entry, on: reply.bubbleUpOn)
    }

    private func replyPayload(_ reply: ReplyContent) -> ReplyMessagePayload {
        ReplyMessagePayload(content: reply.content, subject: reply.subject.isEmpty ? nil : reply.subject)
    }
}

/// Restoring an entry, whose redirect says whether HEY restored it.
extension EntriesService {
    /// Restores an entry: active again if it was ever sent or received, a draft otherwise, whatever
    /// status it is in, and answers the thread HEY says it restored it to. Only the entry's status
    /// changes, never its topic's: a draft that was its topic's only entry is restored with
    /// `TopicsService.restore`, which brings back the topic and the draft together.
    ///
    /// HEY first sends on an entry Undo Send still holds, as before every entry status change, so
    /// this calls no send back (`TopicsService.undoTopicSend` does), and a restored draft keeps its
    /// schedule. It is never sent twice. HEY sends only a draft, though: a held message
    /// `MessagesService.delete` trashed is not sent, its pending send is dropped, and it comes
    /// back an unsent draft.
    ///
    /// HEY answers a restore with a redirect to the entry's thread, `/topics/{id}`, which this takes
    /// as the answer rather than follow (`restoredTopicId(_:)`). The generated `restore(entryId:)`
    /// follows no redirect, so every answer HEY gives it is an error carrying the 3xx, a restore's
    /// included.
    ///
    /// - Throws: `HeyError.api` whose `httpStatus` is the redirect's for any other redirect, HEY
    ///   restoring nothing: one to the draft's editor when it could not hand a held message to
    ///   delivery (the message is still held), one to the family reactivation page when the
    ///   account's family organizer has to reactivate it.
    @discardableResult
    public func restoreEntry(entryId: Int) async throws -> Int {
        var operation = try client.operation(Routes.restoreEntry, [entryId])
        operation.resourceId(entryId)
        operation.captureRedirects()
        // The redirect is made the error inside the operation, so the hooks hear the error the caller gets.
        operation.quiet()
        return try await client.asOperation(operation.info) {
            let response = try await client.execute(operation)
            if let location = redirectLocation(response), let topicId = restoredTopicId(location) {
                return topicId
            }
            throw entryWriteRedirected(
                response, entryId: entryId, flushes: true, done: "restored",
                otherwise: "HEY answered with a redirect that is not the entry's thread, so nothing is known to be restored")
        }
    }

    /// Send it again on a message HEY gave up delivering: sends the message the DeliveryError note
    /// `deliveryErrorId` answers again, by its writer, under the same `Message-ID` and `Date`. The id
    /// is the note's, the DeliveryError entry HEY wrote when it gave up, never the message's own.
    ///
    /// HEY's `204`, `422` and `404` are each the ``SentAgain`` they mean rather than an error, as a
    /// person pressed a button and this is what the press did; any other success is
    /// ``SentAgain/pressed``, and any other failure throws as the SDK's other calls do.
    ///
    /// It is sent once, never resent on a timeout or a `5xx`, as the generated
    /// ``sendEntryAgain(entryId:)`` is: HEY takes a second press while the first is on its way as
    /// the same press, but one that arrives after the message went out again and failed meets a
    /// newer note and is refused, which would tell the person something that did not happen.
    public func sendAgain(deliveryErrorId: Int) async throws -> SentAgain {
        var operation = try client.operation(Routes.sendEntryAgain, [deliveryErrorId])
        operation.resourceId(deliveryErrorId)
        // The refusals are answers the caller gets, so the request goes quiet inside an operation
        // that ends with what the caller is handed, as the hooks should hear it.
        operation.quiet()
        return try await client.asOperation(operation.info) {
            do {
                try await client.sendVoid(operation)
                return .pressed
            } catch let error as HeyError where error.httpStatus == 422 {
                return .refused
            } catch let error as HeyError where error.httpStatus == 404 {
                return .noSuchMessage
            }
        }
    }
}

/// What Send it again (``EntriesService/sendAgain(deliveryErrorId:)``) came to, as HEY answers it.
/// Each is an answer, not a failure: a person pressed a button and this is what the press did.
public enum SentAgain: Sendable, Equatable {
    /// Pressed now, or pressed before and still on its way: the message goes again (a `204`).
    case pressed
    /// Refused: the person is not the message's writer, the note is not the newest DeliveryError
    /// answering it, the message or its thread is no longer held (thrown away, or in the Trash), the
    /// account may not send, or the message is not failed, as when it went on a try after the note
    /// was written (a `422`).
    case refused
    /// No such message: the id is no entry the person may read, or no DeliveryError answering a
    /// message HEY mails (a `404`).
    case noSuchMessage
}

/// The thread a restore's redirect names, for a caller holding that `Location`: `/topics/{id}`,
/// the thread alone, is a restore, and anything else answers nil. A thread with a draft expanded in
/// it (`?expanded_draft=`) is where HEY sends a draft it could not send.
public func restoredTopicId(_ location: String) -> Int? {
    guard let components = locationComponents(location),
          !(components.queryItems ?? []).contains(where: { $0.name == "expanded_draft" })
    else { return nil }
    let segments = pathSegments(components)
    guard segments.count == 2, segments[0] == "topics", let id = Int(segments[1]), id > 0 else { return nil }
    return id
}

/// The `Location` of a redirect HEY answered with; nil for any other answer.
func redirectLocation(_ response: Response) -> String? {
    (300...399).contains(response.status) ? response.header("Location") : nil
}

/// The error for a redirect HEY answered an entry write with in place of making it. `flushes` says
/// the write first sends what Undo Send holds, so a redirect to the draft's editor is that send
/// failing; `done` says in the past tense what the write would have done, and `otherwise` is the
/// message for a redirect with no reading. The redirect's own status is the error's, and the
/// `Location` is not quoted.
func entryWriteRedirected(_ response: Response, entryId: Int, flushes: Bool, done: String, otherwise: String) -> HeyError {
    let segments = redirectLocation(response).flatMap(locationComponents).map(pathSegments) ?? []
    let message: String
    if flushes, segments == ["messages", String(entryId), "edit"] {
        message = "HEY could not send the message Undo Send holds for entry \(entryId), so nothing was \(done); the message is still held"
    } else if segments.count == 4, segments[0] == "accounts", segments[2] == "family_reactivations", segments[3] == "new" {
        message = "the account is inactive until its family organizer reactivates it, so nothing was \(done)"
    } else {
        message = otherwise
    }
    var detail = ErrorDetail(requestId: response.header("X-Request-Id"))
    // The draft's editor or its thread with the draft expanded (haystack's `EntryResponses`),
    // which are the Locations an undo send answers with; the thread alone, where HEY sends a
    // message sent and since trashed, names no draft.
    if done == "sent", response.status == 302 || response.status == 303 {
        detail.keptDraftId = redirectLocation(response).flatMap(undoneEntryId)
    }
    return .api(message: message, httpStatus: response.status, retryable: false, detail: detail)
}

/// Whether `response` is the redirect HEY answers a message it has just published to HEY World with:
/// a 302 or 303 to the post, `/world/posts/{token}`. A 307 or 308 asks for the write again somewhere
/// else, so it is no answer.
func redirectsToWorldPost(_ response: Response) -> Bool {
    guard response.status == 302 || response.status == 303 else { return false }
    let segments = redirectLocation(response).flatMap(locationComponents).map(pathSegments) ?? []
    return segments.count == 3 && segments[0] == "world" && segments[1] == "posts" && isPostToken(segments[2])
}

/// A HEY World post's token: lowercase hex (`SecureRandom.hex`), so `/world/posts/new`, the composer, is
/// no post. Its length is not pinned, so a longer token still reads as the send.
private func isPostToken(_ token: String) -> Bool {
    !token.isEmpty && token.utf8.allSatisfy { (UInt8(ascii: "0")...UInt8(ascii: "9")).contains($0) || (UInt8(ascii: "a")...UInt8(ascii: "f")).contains($0) }
}

/// A `Location`, often a path rather than a whole URL, read against a base that stands for wherever
/// it came from: only its path and query are looked at.
func locationComponents(_ location: String) -> URLComponents? {
    guard let base = URL(string: "https://hey.invalid/"), let target = resolveReference(base, location) else { return nil }
    return URLComponents(url: target, resolvingAgainstBaseURL: true)
}

func pathSegments(_ components: URLComponents) -> [String] {
    var path = Substring(components.percentEncodedPath)
    while path.hasPrefix("/") { path.removeFirst() }
    while path.hasSuffix("/") { path.removeLast() }
    return path.split(separator: "/", omittingEmptySubsequences: false).map(String.init)
}
