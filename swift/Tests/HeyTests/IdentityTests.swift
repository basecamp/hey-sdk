import Foundation
import XCTest

@testable import Hey

final class IdentityTests: XCTestCase {
    func testTheDefaultSenderGoesOutAsAContactOrAnExplicitNull() async throws {
        let hey = mockHey(status(204), status(204))
        let log = OperationLog()
        let client = try hey.client(hooks: log)
        try await client.identity.setDefaultSender(315)
        try await client.identity.setDefaultSender(nil)
        XCTAssertEqual(hey.requests.map { "\($0.method) \($0.path)" }, ["PUT /identity/default_sender.json", "PUT /identity/default_sender.json"])
        XCTAssertEqual(
            hey.requests.map(\.body),
            [#"{"identity_default_sender":{"contact_id":315}}"#, #"{"identity_default_sender":{"contact_id":null}}"#],
            "HEY reads a null contact_id as the last used address and answers 400 when the key is missing")
        XCTAssertEqual(log.started.last, "Identity.UpdateDefaultSender:identity:true:nil")
    }

    func testTheFirstWeekDayGoesOutByNameAndComesBackByNumber() async throws {
        let hey = mockHey(ok(#"{"first_week_day":1}"#), ok(#"{"first_week_day":0}"#), ok(#"{"first_week_day":9}"#))
        let log = OperationLog()
        let client = try hey.client(hooks: log)
        let monday = try await client.identity.setFirstWeekDay(.monday)
        XCTAssertEqual(monday, .monday)
        XCTAssertEqual(log.started.last, "Identity.UpdateFirstWeekDay:identity:true:nil")
        XCTAssertEqual(hey.requests[0].method, "PUT")
        XCTAssertEqual(hey.requests[0].path, "/calendar/identity/first_week_day.json")
        XCTAssertEqual(hey.requests[0].body, #"{"identity_preference":{"first_week_day":"monday"}}"#)
        let sunday = try await client.identity.setFirstWeekDay(.sunday)
        XCTAssertEqual(sunday, .sunday, "0 is Sunday, as the identity serves it")
        let error = await assertThrows(HeyError.codeAPI, try await client.identity.setFirstWeekDay(.saturday))
        XCTAssertEqual(error?.message, "first week day 9 is not a day of the week")
        XCTAssertEqual(log.ended.last, "Identity.UpdateFirstWeekDay:api_error", "the hooks hear the failure the caller gets")
        XCTAssertEqual(log.ended.count, 3)
        XCTAssertNil(Weekday.fromIndex(7))
        XCTAssertEqual(Weekday.fromIndex(6), .saturday)
    }

    func testTheTimeFormatGoesOutAsTheWebTogglesFlagAndComesBackByName() async throws {
        let hey = mockHey(ok(#"{"time_format":"twenty_four_hour"}"#), ok(#"{"time_format":"twelve_hour"}"#), ok(#"{"time_format":"decimal"}"#))
        let log = OperationLog()
        let client = try hey.client(hooks: log)
        let twentyFour = try await client.identity.setTimeFormat(.twentyFourHour)
        XCTAssertEqual(twentyFour, .twentyFourHour)
        XCTAssertEqual(hey.requests[0].path, "/identity/time_format.json")
        XCTAssertEqual(hey.requests[0].body, #"{"twenty_four_hour_time_format":true}"#)
        let twelve = try await client.identity.setTimeFormat(.twelveHour)
        XCTAssertEqual(twelve, .twelveHour)
        XCTAssertEqual(hey.requests[1].body, #"{"twenty_four_hour_time_format":false}"#)
        // TimeFormat is an open enum: a format HEY stored that this SDK does not know yet is read as
        // HEY wrote it, not refused, as Go's UpdateTimeFormat answers it.
        let unknown = try await client.identity.setTimeFormat(.twelveHour)
        XCTAssertEqual(unknown.rawValue, "decimal")
        XCTAssertTrue(unknown.isUnknown)
        XCTAssertEqual(log.ended.last, "Identity.UpdateTimeFormat:nil")
        XCTAssertEqual(log.ended.count, 3, "each write is one operation")
        // Only the two clocks can be set: sending an unknown format, even one HEY answered,
        // would write the 12-hour clock in its place, so it is refused before any request.
        await assertThrows(HeyError.codeUsage, try await client.identity.setTimeFormat(unknown))
        XCTAssertEqual(hey.requests.count, 3, "nothing was sent")
        // A caller's own input is still read strictly.
        assertThrowsSync(HeyError.codeUsage) { try TimeFormat.parse("decimal") }
        XCTAssertEqual(try TimeFormat.parse("twelve_hour"), .twelveHour)
    }

    func testARefusedWriteEndsItsOneOperationWithTheRefusal() async throws {
        let hey = mockHey(status(422, #"{"error":"no"}"#))
        let transcript = Transcript()
        await assertThrows(HeyError.codeValidation, try await hey.client(hooks: transcript).identity.setFirstWeekDay(.monday))
        XCTAssertEqual(transcript.log, [
            "start:Identity.UpdateFirstWeekDay:identity:true:nil",
            "request:PUT:1",
            "response:422:validation",
            "end:UpdateFirstWeekDay:validation",
        ])
    }

    func testJoiningAndLeavingTheSpamCorpsAnswerNoContent() async throws {
        let hey = mockHey(status(204), status(204))
        let client = try hey.client()
        try await client.identity.joinSpamCorps()
        try await client.identity.leaveSpamCorps()
        XCTAssertEqual(hey.requests.map { "\($0.method) \($0.path)" }, ["POST /my/spam_spotter.json", "DELETE /my/spam_spotter.json"])
        XCTAssertEqual(hey.requests.map(\.body), ["", ""])
    }
}
