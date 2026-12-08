import Foundation
import XCTest

@testable import Hey

/// Entry writes whose redirect says what HEY did, or did not do.
final class EntryWritesTests: XCTestCase {
    func testARestoreAnswersTheThreadItRedirectsTo() async throws {
        for code in [302, 303] {
            let hey = mockHey(status(code, nil, [("Location", "/topics/9")]), ok())
            let log = OperationLog()
            let topicId = try await hey.client(hooks: log) { $0.maxRetries = 3 }.entries.restoreEntry(entryId: 77)
            XCTAssertEqual(topicId, 9)
            XCTAssertEqual(hey.requests.count, 1, "the redirect is the answer, not followed")
            XCTAssertEqual(hey.requests[0].method, "PUT")
            XCTAssertEqual(hey.requests[0].path, "/entries/77/status/active.json")
            XCTAssertEqual(log.ended, ["Entries.RestoreEntry:nil"])
        }
    }

    func testARedirectThatRestoredNothingIsAnErrorThatSaysWhich() async throws {
        for (location, says) in [
            ("/messages/77/edit", "could not send the message Undo Send holds"),
            ("/topics/9?expanded_draft=77", "not the entry's thread"),
            ("/accounts/5/family_reactivations/new", "family organizer"),
            ("/somewhere/else", "not the entry's thread"),
        ] {
            let hey = mockHey(status(302, nil, [("Location", location), ("X-Request-Id", "req-1")]), ok())
            let log = OperationLog()
            let client = try hey.client(hooks: log)
            let error = await assertThrows(HeyError.codeAPI, try await client.entries.restoreEntry(entryId: 77))
            XCTAssertEqual(error?.httpStatus, 302, location)
            XCTAssertEqual(error?.requestId, "req-1", location)
            XCTAssertEqual(error?.isRetryable, false, location)
            XCTAssertTrue(error?.message.contains(says) == true, "\(location): \(String(describing: error?.message))")
            XCTAssertFalse(error?.message.contains(location) == true, "the Location is not quoted")
            XCTAssertEqual(hey.requests.count, 1, location)
            XCTAssertEqual(log.ended, ["Entries.RestoreEntry:api_error"], "the hooks hear the error the caller gets")
        }
    }

    func testARestoreNeitherFollowsNorResendsA307() async throws {
        let hey = mockHey(status(307, nil, [("Location", "/topics/9")]), ok())
        let client = try hey.client { $0.maxRetries = 3 }
        let error = await assertThrowsHeyError(try await client.entries.restoreEntry(entryId: 77))
        XCTAssertEqual(error?.httpStatus, 307)
        XCTAssertEqual(hey.requests.count, 1)
    }

    func testASpamMarkIsTheAcknowledgementAloneAndARedirectIsNone() async throws {
        let acknowledged = mockHey(status(204))
        try await acknowledged.client().entries.markSpam(entryId: 77)
        XCTAssertEqual(acknowledged.requests[0].path, "/entries/77/status/spam.json")

        let hey = mockHey(status(302, nil, [("Location", "/messages/77/edit")]), ok())
        let error = await assertThrowsHeyError(try await hey.client().entries.markSpam(entryId: 77))
        XCTAssertEqual(error?.httpStatus, 302)
        XCTAssertEqual(hey.requests.count, 1, "the redirect is not followed")
    }

    func testSpamRestoreAndHamAreNotResentAfterAFailure() async throws {
        let hey = mockHey(status(503), status(503), status(503), ok())
        let client = try hey.client { $0.maxRetries = 3 }
        _ = await assertThrowsHeyError(try await client.entries.markSpam(entryId: 77))
        _ = await assertThrowsHeyError(try await client.entries.restoreEntry(entryId: 77))
        _ = await assertThrowsHeyError(try await client.topics.markHam(topicId: 9))
        XCTAssertEqual(hey.requests.count, 3, "each is sent once")
    }

    func testADraftRevisionRedirectedAwaySavedNothing() async throws {
        for code in [302, 303] {
            let hey = mockHey(status(code, nil, [("Location", "/topics/9")]), ok())
            let client = try hey.client()
            let error = await assertThrows(
                HeyError.codeAPI,
                try await client.messages.updateDraft(entryId: 77, draft: DraftContent(subject: "s", content: "c", actingSenderId: 5)))
            XCTAssertEqual(error?.httpStatus, code)
            XCTAssertTrue(error?.message.contains("did not save") == true, String(describing: error?.message))
            XCTAssertEqual(hey.requests.count, 1, "the redirect is not followed")
        }
        // A redirect HEY never sends here, whose body breaks off, still saved nothing and keeps its status.
        let cut = mockHey(Answer(status: 307, body: "<html>", headers: [("Location", "/topics/9")], failure: URLError(.networkConnectionLost)), ok())
        let error = await assertThrowsHeyError(
            try await cut.client().messages.updateDraft(entryId: 77, draft: DraftContent(subject: "s", content: "c", actingSenderId: 5)))
        XCTAssertEqual(error?.httpStatus, 307)
        XCTAssertEqual(cut.requests.count, 1)
        let saved = mockHey(status(204, nil, [("Location", "/messages/77/edit")]))
        try await saved.client().messages.updateDraft(entryId: 77, draft: DraftContent(subject: "s", content: "c", actingSenderId: 5))
        XCTAssertEqual(saved.requests.count, 1)
    }

    func testASendRedirectedAwaySentNothing() async throws {
        // Only the editor or the thread with the draft expanded names the draft HEY kept.
        let cases: [(Int, String, Int?)] = [
            (303, "/topics/9", nil), (303, "/", nil), (303, "/messages/77/edit", 77),
            (303, "/topics/9?expanded_draft=77#__entry_77", 77), (302, "https://app.hey.com/topics/9", nil),
            (303, "/world/posts/new", nil),
        ]
        for (code, location, kept) in cases {
            let hey = mockHey(status(code, nil, [("Location", location), ("X-Request-Id", "req-send")]), ok(#"{"id":77}"#))
            let log = OperationLog()
            let client = try hey.client(hooks: log)
            let error = await assertThrows(
                HeyError.codeAPI,
                try await client.messages.sendDraft(entryId: 77, draft: DraftContent(subject: "s", content: "c", to: ["a@example.com"], actingSenderId: 5)))
            XCTAssertEqual(error?.httpStatus, code, location)
            XCTAssertEqual(error?.requestId, "req-send", location)
            XCTAssertEqual(error?.keptDraftId, kept, location)
            XCTAssertEqual(error?.isRetryable, false, location)
            XCTAssertTrue(error?.message.contains("did not send") == true, "\(location): \(String(describing: error?.message))")
            XCTAssertEqual(hey.requests.count, 1, "\(location): the redirect is not followed")
            XCTAssertEqual(log.ended, ["Messages.UpdateMessage:api_error"], "the hooks hear the error the caller gets")
        }
        for (code, location) in [(307, "/world/posts/1a2b3c4d"), (308, "/world/posts/1a2b3c4d"), (307, "/messages/77/edit")] {
            let hey = mockHey(status(code, nil, [("Location", location)]), ok(#"{"id":77}"#))
            let error = await assertThrowsHeyError(
                try await hey.client().messages.sendDraft(entryId: 77, draft: DraftContent(subject: "s", content: "c", to: ["a@example.com"], actingSenderId: 5)))
            XCTAssertEqual(error?.httpStatus, code)
            XCTAssertNil(error?.keptDraftId, "\(code) \(location): a 307 or 308 names no draft HEY kept")
            XCTAssertEqual(hey.requests.count, 1)
        }
    }

    func testASendToHeyWorldIsItsRedirectToThePost() async throws {
        for (code, location) in [(303, "/world/posts/1a2b3c4d?bypass_backlink=true"), (302, "https://app.hey.com/world/posts/1a2b3c4d")] {
            let hey = mockHey(status(code, nil, [("Location", location)]), ok(#"{"id":77}"#))
            let log = OperationLog()
            let sent = try await hey.client(hooks: log).messages.sendDraft(
                entryId: 77, draft: DraftContent(subject: "s", content: "c", to: ["world@hey.com"], actingSenderId: 5))
            XCTAssertEqual(sent, SentMessage(), location)
            XCTAssertEqual(hey.requests.count, 1, "\(location): the redirect is the answer, not followed")
            XCTAssertEqual(log.ended, ["Messages.UpdateMessage:nil"])
        }
    }

    func testANewMessageOrReplyRedirectedAwaySentNothing() async throws {
        // The editor and the thread with the draft expanded name the draft HEY kept; nothing else does.
        let cases: [(Int, String, Int?)] = [
            (303, "/messages/77/edit", 77), (303, "/topics/9?expanded_draft=77", 77),
            (303, "/topics/9?expanded_draft=77#__entry_77", 77), (302, "https://app.hey.com/messages/77/edit", 77),
            (303, "/topics/9", nil), (303, "/topics/9?expanded_draft=draft", nil), (303, "/messages/0/edit", nil),
            (303, "/world/posts/new", nil), (307, "/messages/77/edit", nil),
            (307, "/world/posts/1a2b3c4d", nil), (308, "/world/posts/1a2b3c4d", nil),
        ]
        for (code, location, kept) in cases {
            for reply in [false, true] {
                let hey = mockHey(status(code, nil, [("Location", location), ("X-Request-Id", "req-send")]), ok(#"{"id":77}"#))
                let log = OperationLog()
                let client = try hey.client(hooks: log)
                let error = await assertThrowsHeyError(
                    reply
                        ? try await client.entries.reply(entryId: 70, reply: ReplyContent(actingSenderId: 5, content: "c", to: ["a@example.com"]))
                        : try await client.messages.send(MessageContent(subject: "s", content: "c", to: ["a@example.com"], actingSenderId: 5)))
                XCTAssertEqual(error?.httpStatus, code, location)
                XCTAssertEqual(error?.isRetryable, false, location)
                XCTAssertEqual(error?.requestId, "req-send", location)
                XCTAssertEqual(error?.keptDraftId, kept, "\(reply) \(code) \(location)")
                // A 307 or 308 is refused before it reaches the send, as for sendDraft.
                if code == 302 || code == 303 {
                    XCTAssertTrue(error?.message.contains("did not send") == true, "\(location): \(String(describing: error?.message))")
                }
                XCTAssertEqual(hey.requests.count, 1, "\(location): the redirect is not followed")
                XCTAssertEqual(log.ended, [reply ? "Entries.CreateReply:api_error" : "Messages.CreateMessage:api_error"], "the hooks hear the error the caller gets")
            }
        }
    }

    func testANewMessageToHeyWorldIsItsRedirectToThePostButAReplyIsNot() async throws {
        for (code, location) in [(303, "/world/posts/1a2b3c4d?bypass_backlink=true"), (302, "https://app.hey.com/world/posts/1a2b3c4d")] {
            let hey = mockHey(status(code, nil, [("Location", location)]), ok(#"{"id":77}"#))
            let log = OperationLog()
            let sent = try await hey.client(hooks: log).messages.send(
                MessageContent(subject: "s", content: "c", to: ["world@hey.com"], actingSenderId: 5))
            XCTAssertEqual(sent, SentMessage(), location)
            XCTAssertEqual(hey.requests.count, 1, "\(location): the redirect is the answer, not followed")
            XCTAssertEqual(log.ended, ["Messages.CreateMessage:nil"])

            let replied = mockHey(status(code, nil, [("Location", location)]), ok(#"{"id":77}"#))
            let error = await assertThrowsHeyError(
                try await replied.client().entries.reply(entryId: 70, reply: ReplyContent(actingSenderId: 5, content: "c", to: ["world@hey.com"])))
            XCTAssertEqual(error?.httpStatus, code, "\(location): HEY's answer to a reply never names a HEY World post")
            XCTAssertEqual(replied.requests.count, 1)
        }
    }

    func testADraftSaveRedirectedAwaySavedNothing() async throws {
        for location in ["/topics/9", "/messages/77", "/accounts/5/family_reactivations/new"] {
            for reply in [false, true] {
                let hey = mockHey(status(303, nil, [("Location", location), ("X-Request-Id", "req-save")]), ok(#"{"id":77}"#))
                let client = try hey.client()
                let error = await assertThrowsHeyError(
                    reply
                        ? try await client.entries.replyDraft(entryId: 70, reply: ReplyContent(actingSenderId: 5))
                        : try await client.messages.createDraft(DraftContent(subject: "s", content: "c", actingSenderId: 5)))
                XCTAssertEqual(error?.httpStatus, 303, location)
                XCTAssertEqual(error?.requestId, "req-save", location)
                XCTAssertTrue(error?.message.contains("save") == true, "\(location): \(String(describing: error?.message))")
                XCTAssertEqual(hey.requests.count, 1, "\(location): the redirect is not followed")
            }
        }
    }

    func testARenameRedirectedToTheTopicItWasMergedIntoRenamedNothing() async throws {
        let hey = mockHey(status(303, nil, [("Location", "/topics/10"), ("X-Request-Id", "req-rename")]), ok(#"{"id":10}"#))
        let error = await assertThrowsHeyError(
            try await hey.client().topics.rename(topicId: 9, body: RenameTopicRequestContent(topic: TopicNamePayload(name: "New name"))))
        XCTAssertEqual(error?.httpStatus, 303)
        XCTAssertEqual(error?.requestId, "req-rename")
        XCTAssertEqual(hey.requests.count, 1, "the redirect is not followed")
    }

    func testAnErrorWhoseBodyBreaksKeepsItsStatus() async throws {
        for code in [404, 422, 500] {
            let hey = mockHey(interrupted(code, #"{"error":"#, URLError(.networkConnectionLost)))
            let error = await assertThrowsHeyError(try await hey.client().topics.get(topicId: 1))
            XCTAssertEqual(error?.httpStatus, code, "\(code): \(String(describing: error))")
            XCTAssertNotEqual(error?.code, HeyError.codeNetwork, "\(code)")
            XCTAssertEqual(error?.responseTooLarge, false, "\(code): a lost body is not one refused for its size")
        }
    }

    func testTheRestoredThreadIsReadOnlyOutOfTheThreadAlone() {
        for location in ["/topics/9", "https://app.hey.com/topics/9", "/topics/9/", "/topics/9?notice=Restored"] {
            XCTAssertEqual(restoredTopicId(location), 9, location)
        }
        for location in [
            "", "/topics", "/topics/0", "/topics/-1", "/topics/abc", "/topics/9/entries",
            "/topics/9?expanded_draft=77", "/messages/77/edit", "/accounts/5/family_reactivations/new",
        ] {
            XCTAssertNil(restoredTopicId(location), location)
        }
    }
}
