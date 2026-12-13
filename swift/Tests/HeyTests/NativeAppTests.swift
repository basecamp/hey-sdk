import Foundation
import XCTest

@testable import Hey

/// A HEY-Native User-Agent, as haystack's ApplicationPlatform::HeyNative reads one. Several of the
/// operations HEY's native apps call answer JSON only when it heads the string.
private let native = "HEY-Native/2.0.1 (Email; iOS; build 318) \(HeyConfig.defaultUserAgent)"

private let family = #"""
{"organizer":true,"open_slots":3,"relations":[
  {"kind":"membership","organizer":true,"account_name":"Jo","email_address":"jo@hey.com"},
  {"kind":"invitation","organizer":false,"account_name":null,"email_address":"sam@example.com"},
  {"kind":"guardianship","organizer":false,"account_name":"Kit","email_address":"kit@hey.com"}]}
"""#

private func icalEvent(_ id: Int, _ state: String) -> String {
    #"{"id":\#(id),"entry_id":7,"method":"REQUEST","invitation":true,"state":"\#(state)","summary":"Lunch","#
        + #""starts_at":"2026-12-12T12:00:00Z","ends_at":"2026-12-12T13:00:00Z","all_day":false,"#
        + #""organizer":{"email_address":"ann@example.com","name":"Ann"},"#
        + #""attendees":[{"email_address":"ann@example.com","name":"Ann","status":"accepted"},{"email_address":"me@hey.com","name":"Me","status":"needs_action"}],"#
        + #""calendars":[{"id":5,"name":"Home","color":"blue","kind":"normal"},{"id":6,"name":null,"color":null,"kind":"maybe"}],"calendar_id":5}"#
}

/// The operations HEY's native apps call: the family plan, the storefront, a message's calendar
/// files, note typing, send again.
final class NativeAppTests: XCTestCase {
    /// The family plan answers JSON only to a HEY-Native app; the SDK's own User-Agent would get
    /// the web's redirect.
    func testTheFamilyIsReadAsTheNativeAppSays() async throws {
        let hey = mockHey(ok(family))
        let client = try hey.client(configure: { $0.userAgent = native })

        let read = try await client.accounts.getFamily(accountId: 42)

        let request = hey.requests[0]
        XCTAssertEqual(request.method, "GET")
        XCTAssertEqual(request.path, "/accounts/42/families.json")
        XCTAssertEqual(request.header("User-Agent"), native)
        XCTAssertTrue(read.organizer)
        XCTAssertEqual(read.openSlots, 3)
        XCTAssertEqual(read.relations[0].kind, .membership)
        XCTAssertEqual(read.relations[1].kind, .invitation)
        XCTAssertNil(read.relations[1].accountName, "an invitation to an address with no account")
        XCTAssertEqual(read.relations[2].kind.rawValue, "guardianship", "a kind HEY adds later still reads")
        XCTAssertFalse(read.relations[2].kind.isKnown)
        XCTAssertEqual(read.relations[0].emailAddress.expose(), "jo@hey.com")
        XCTAssertEqual("\(read.relations[0].emailAddress)", "[REDACTED]")
    }

    /// With the native User-Agent, an account in no family is HEY's 404 and a refused account its
    /// 403, neither sent again.
    func testANativeAppsFamilyRefusalsAreNotFoundAndForbidden() async throws {
        let hey = mockHey(status(404, #"{"error":"Not Found"}"#), status(403, #"{"error":"Forbidden"}"#))
        let client = try hey.client(configure: { $0.userAgent = native })

        await assertThrows(HeyError.codeNotFound, try await client.accounts.getFamily(accountId: 42))
        await assertThrows(HeyError.codeForbidden, try await client.accounts.getFamily(accountId: 42))
        XCTAssertEqual(hey.requests.count, 2, "neither is retried")
    }

    /// The storefront refuses a token whose client does not stand in for the person's browser (the
    /// macOS app's, the CLI's) on the token's client, not the User-Agent: Forbidden, unretried.
    func testTheStorefrontRefusingATokenIsForbidden() async throws {
        let hey = mockHey(status(403))
        let client = try hey.client(configure: { $0.userAgent = "HEY-Native/2.0.1 (Suite; macOS; build 12)" })

        await assertThrows(HeyError.codeForbidden, try await client.identity.getStorefrontLocation(userId: 1000))
        XCTAssertEqual(hey.requests.map(\.path), ["/storefront/users/1000/location.json"])
    }

    func testTheStorefrontAddressIsHandedOverButNeverPrinted() async throws {
        let url = "https://app.hey.com/storefront/trial_upgrade/new?token=secret"
        let client = try mockHey(ok(#"{"url":"\#(url)"}"#)).client(configure: { $0.userAgent = native })

        let location = try await client.identity.getStorefrontLocation(userId: 1000)

        XCTAssertEqual(location.url.expose(), url)
        XCTAssertFalse("\(location)".contains("secret"), "\(location)")
        XCTAssertFalse(String(reflecting: location).contains("secret"), String(reflecting: location))
    }

    /// HEY pages a message's calendar files 50 at a time, the next page named in the Link header.
    func testAMessagesCalendarFilesArePagedByTheLinkHeader() async throws {
        let hey = mockHey(
            ok("[\(icalEvent(1, "not_on_calendar"))]", [("Link", #"<https://app.hey.com/entries/7/ical_events.json?recently_selected_calendar_id=5&page=2>; rel="next""#)]),
            ok("[\(icalEvent(2, "rsvp_pending"))]"))
        let client = try hey.client(configure: { $0.userAgent = native })

        let first = try await client.calendarEvents.listForEntry(entryId: 7, options: ListEntryIcalEventsOptions(recentlySelectedCalendarId: 5))
        XCTAssertEqual(first.value.count, 1)
        let event = first.value[0]
        XCTAssertEqual(event.state, .notOnCalendar)
        XCTAssertEqual(event.attendees[1].status, .needsAction)
        XCTAssertEqual(event.calendars[1].kind, .maybe)
        XCTAssertNil(event.calendars[1].name)
        XCTAssertEqual(event.calendarId, 5)
        XCTAssertEqual(first.nextPage, "2")

        let second = try await client.nextPage(first)
        XCTAssertEqual(second?.value.first?.state.rawValue, "rsvp_pending", "a state HEY adds later still reads")
        XCTAssertNil(second?.nextPage)

        XCTAssertEqual(hey.requests.map(\.path), ["/entries/7/ical_events.json", "/entries/7/ical_events.json"])
        XCTAssertEqual(hey.requests[0].query("recently_selected_calendar_id"), "5")
        XCTAssertNil(hey.requests[0].query("page"))
        XCTAssertEqual(hey.requests[1].query("page"), "2")
    }

    func testNoteTypingAndSendAgainArePostsThatAreNeverResent() async throws {
        let hey = mockHey(status(204), status(204), status(503), status(422, #"{"error":"refused"}"#))
        let client = try hey.client(configure: { $0.userAgent = native })

        try await client.contacts.createNoteTyping(contactId: 88)
        try await client.entries.sendEntryAgain(entryId: 9)
        await assertThrowsHeyError(try await client.entries.sendEntryAgain(entryId: 9))
        await assertThrows(HeyError.codeValidation, try await client.entries.sendEntryAgain(entryId: 9))

        XCTAssertEqual(hey.requests.map { "\($0.method) \($0.path)" }, [
            "POST /contacts/88/note/typing.json",
            "POST /entries/9/redelivery.json",
            "POST /entries/9/redelivery.json",
            "POST /entries/9/redelivery.json",
        ])
        XCTAssertFalse(Routes.sendEntryAgain.idempotent, "send again delivers mail: a 503 is not a reason to send it twice")
    }
}
