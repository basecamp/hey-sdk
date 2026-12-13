import Foundation
import XCTest

@testable import Hey

/// Importing a calendar file and answering or syncing one a message carried: each answer is HEY's
/// redirect, not followed.
final class CalendarFilesTests: XCTestCase {
    private let accepted = EntryIcalEventReply(status: "accepted", senderEmailAddress: "jo@example.com", calendarId: 5)

    func testAnImportIsTheRedirectToTheCalendarsWeeksNotFollowed() async throws {
        for location in ["/calendar/weeks", "https://app.hey.com/calendar/weeks"] {
            let hey = mockHey(status(302, nil, [("Location", location)]), ok())
            let log = OperationLog()
            try await hey.client(hooks: log) { $0.maxRetries = 3 }.calendars.importIcalFile(signedId: "signed-id", calendarId: 5)
            XCTAssertEqual(hey.requests.count, 1, "the redirect is the answer, not followed")
            XCTAssertEqual(hey.requests[0].method, "POST")
            XCTAssertEqual(hey.requests[0].path, "/calendar/ical/file_uploads.json")
            let sent = try jsonMember(hey.requests[0].body, "calendar_ical_upload_file")
            XCTAssertEqual(sent["ical_file"] as? String, "signed-id")
            XCTAssertEqual(sent["destination_calendar_id"] as? Int, 5)
            XCTAssertEqual(log.ended, ["Calendars.CreateIcalFileUpload:nil"])
        }
    }

    func testAReplyAndASyncAreTheRedirectToTheCalendarFileNotFollowed() async throws {
        let reply = mockHey(status(302, nil, [("Location", "/entries/7/ical_events/31")]), ok())
        try await reply.client { $0.maxRetries = 3 }.calendarEvents.replyToEntryIcalEvent(entryId: 7, icalEventId: 31, reply: accepted)
        XCTAssertEqual(reply.requests.count, 1)
        XCTAssertEqual(reply.requests[0].path, "/entries/7/ical_events/31/outbound_replies.json")
        let sent = try jsonMember(reply.requests[0].body, "calendar_event_outbound_reply")
        XCTAssertEqual(sent["status"] as? String, "accepted")
        XCTAssertEqual(sent["sender_email_address"] as? String, "jo@example.com")
        XCTAssertEqual(sent["calendar_id"] as? Int, 5)

        let sync = mockHey(status(303, nil, [("Location", "https://app.hey.com/entries/7/ical_events/31")]), ok())
        try await sync.client { $0.maxRetries = 3 }.calendarEvents.syncEntryIcalEvent(entryId: 7, icalEventId: 31, calendarId: 5)
        XCTAssertEqual(sync.requests.count, 1)
        XCTAssertEqual(sync.requests[0].path, "/entries/7/ical_events/31/sync.json")
        XCTAssertEqual(sync.requests[0].query("calendar_id"), "5")

        let bare = mockHey(status(302, nil, [("Location", "/entries/7/ical_events/31")]), ok())
        try await bare.client().calendarEvents.syncEntryIcalEvent(entryId: 7, icalEventId: 31)
        XCTAssertNil(bare.requests[0].query("calendar_id"))
    }

    func testACalendarWriteRedirectedAnywhereElseDidNothing() async throws {
        for (location, says) in [
            ("/accounts/5/family_reactivations/new", "family organizer"),
            ("/entries/8/ical_events/31", "is known to be"),
            ("/calendar/weeks/2026-12-07", "is known to be"),
        ] {
            for write in 0..<3 {
                let hey = mockHey(status(303, nil, [("Location", location), ("X-Request-Id", "req-1")]), ok())
                let client = try hey.client { $0.maxRetries = 3 }
                let error = await assertThrows(HeyError.codeAPI, try await calendarWrite(write, client))
                XCTAssertEqual(error?.httpStatus, 303, location)
                XCTAssertEqual(error?.requestId, "req-1", location)
                XCTAssertEqual(error?.isRetryable, false, location)
                XCTAssertTrue(error?.message.contains(says) == true, "\(location): \(error?.message ?? "")")
                XCTAssertEqual(hey.requests.count, 1, location)
            }
        }
    }

    private func calendarWrite(_ write: Int, _ client: HeyClient) async throws {
        switch write {
        case 0: try await client.calendars.importIcalFile(signedId: "signed-id", calendarId: 5)
        case 1: try await client.calendarEvents.replyToEntryIcalEvent(entryId: 7, icalEventId: 31, reply: accepted)
        default: try await client.calendarEvents.syncEntryIcalEvent(entryId: 7, icalEventId: 31)
        }
    }

    func testAReplyToACalendarFileIsNeverResent() async throws {
        let hey = mockHey(status(503), status(503), status(302, nil, [("Location", "/entries/7/ical_events/31")]))
        let client = try hey.client { $0.maxRetries = 3 }
        let error = await assertThrowsHeyError(
            try await client.calendarEvents.replyToEntryIcalEvent(entryId: 7, icalEventId: 31, reply: accepted))
        XCTAssertEqual(error?.httpStatus, 503)
        XCTAssertEqual(hey.requests.count, 1)
    }

    func testTheLocationsThoseWritesAnswerWithReadAsTheyShould() {
        XCTAssertTrue(icalFileImported("/calendar/weeks"))
        XCTAssertTrue(icalFileImported("https://app.hey.com/calendar/weeks/"))
        for location in ["", "/calendar", "/calendar/weeks/2026-12-07", "/accounts/5/family_reactivations/new"] {
            XCTAssertFalse(icalFileImported(location), location)
        }
        XCTAssertTrue(entryIcalEventAnswered("/entries/7/ical_events/31", entryId: 7, icalEventId: 31))
        XCTAssertTrue(entryIcalEventAnswered("https://app.hey.com/entries/7/ical_events/31", entryId: 7, icalEventId: 31))
        for location in ["", "/entries/8/ical_events/31", "/entries/7/ical_events/32", "/entries/7/ical_events/31/edit", "/entries/7/ical_events"] {
            XCTAssertFalse(entryIcalEventAnswered(location, entryId: 7, icalEventId: 31), location)
        }
    }
}
