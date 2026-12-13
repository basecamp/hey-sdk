import Foundation
import XCTest

@testable import Hey

final class EntriesTests: XCTestCase {
    func testAReplyCarriesThePrefillsSenderUntouched() async throws {
        let hey = mockHey(ok(""), status(204, nil, [("Location", "/messages/778")]))
        let client = try hey.client()
        var reply = ReplyContent(actingSenderId: 314, subject: "Re: Hello", content: "Reply text", to: ["someone@example.com"])
        try await client.entries.reply(entryId: 456, reply: reply)
        let sent = try jsonObject(hey.requests[0].body)
        XCTAssertEqual(hey.requests[0].path, "/entries/456/replies.json")
        XCTAssertEqual(sent["acting_sender_id"] as? Int, 314)
        XCTAssertEqual((sent["message"] as? [String: Any])?["subject"] as? String, "Re: Hello")

        var draft = reply
        draft.to = []
        draft.subject = ""
        let draftId = try await client.entries.replyDraft(entryId: 456, reply: draft)
        XCTAssertEqual(draftId, 778)
        let drafted = try jsonObject(hey.requests[1].body)
        XCTAssertEqual((drafted["entry"] as? [String: Any])?["status"] as? String, "drafted")
        XCTAssertNil((drafted["message"] as? [String: Any])?["subject"])
        reply.to = []
        await assertThrows(HeyError.codeUsage, try await client.entries.reply(entryId: 456, reply: reply))
        XCTAssertEqual(hey.requests.count, 2)
    }

    func testAReplyWithNoSenderGoesOutAsTheDefaultOne() async throws {
        let hey = mockHey(ok(identityJSON), ok(""))
        try await hey.client().entries.reply(entryId: 456, reply: ReplyContent(content: "Reply text", cc: ["a@example.com"]))
        XCTAssertEqual(hey.requests[0].path, "/identity.json")
        XCTAssertEqual(try jsonObject(hey.requests[1].body)["acting_sender_id"] as? Int, 100)
    }

    func testAReplyAsksHeyToMarkTheThreadDoneAndPopIt() async throws {
        let hey = mockHey(ok(""), ok(""))
        let client = try hey.client()
        var reply = ReplyContent(actingSenderId: 314, content: "Reply text", to: ["someone@example.com"], markDone: true, pop: true)
        try await client.entries.reply(entryId: 456, reply: reply)
        let triaged = try jsonObject(hey.requests[0].body)["entry"] as? [String: Any]
        XCTAssertEqual(triaged?["mark_done"] as? String, "true")
        XCTAssertEqual(triaged?["pop"] as? String, "true")

        reply.markDone = false
        reply.pop = false
        try await client.entries.reply(entryId: 456, reply: reply)
        let plain = try jsonObject(hey.requests[1].body)["entry"] as? [String: Any]
        XCTAssertNil(plain?["mark_done"])
        XCTAssertNil(plain?["pop"])
    }

    func testSendItAgainAnswersEachOfHEYsAnswersAsWhatThePressDid() async throws {
        let hey = mockHey(status(204), status(422), status(404, #"{"status":404,"error":"Not Found"}"#))
        let log = OperationLog()
        let client = try hey.client(hooks: log)
        let pressed = try await client.entries.sendAgain(deliveryErrorId: 600)
        let refused = try await client.entries.sendAgain(deliveryErrorId: 600)
        let gone = try await client.entries.sendAgain(deliveryErrorId: 601)
        XCTAssertEqual(pressed, .pressed)
        XCTAssertEqual(refused, .refused)
        XCTAssertEqual(gone, .noSuchMessage)
        XCTAssertEqual(hey.requests[0].method, "POST")
        XCTAssertEqual(hey.requests[0].path, "/entries/600/redelivery.json", "the note's id, on its redelivery")
        XCTAssertEqual(hey.requests[2].path, "/entries/601/redelivery.json")
        XCTAssertEqual(log.started, Array(repeating: "Entries.SendEntryAgain:entry:true:600", count: 2) + ["Entries.SendEntryAgain:entry:true:601"])
        XCTAssertEqual(log.ended, Array(repeating: "Entries.SendEntryAgain:nil", count: 3), "an answer the caller is handed is no failure for the hooks either")
    }

    func testSendItAgainIsSentOnceAndAnyOtherFailureThrows() async throws {
        let hey = mockHey(status(503), status(204))
        let log = OperationLog()
        let client = try hey.client(hooks: log, configure: { $0.maxRetries = 3 })
        await assertThrows(HeyError.codeAPI, try await client.entries.sendAgain(deliveryErrorId: 600))
        XCTAssertEqual(hey.requests.count, 1, "a press that may have gone through is not pressed again")
        XCTAssertEqual(log.ended, ["Entries.SendEntryAgain:api_error"])
    }
}
