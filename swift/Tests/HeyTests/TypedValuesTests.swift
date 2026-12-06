import Foundation
import XCTest

@testable import Hey

/// Open enums, instants and days: each decodes itself, whatever decoder a caller hands it to.
final class TypedValuesTests: XCTestCase {
    // MARK: - Open enums

    private static func roundTrip<E: Codable & RawRepresentable>(_: E.Type, _ raw: String) throws -> (E, String)
    where E.RawValue == String {
        let decoded = try JSONDecoder().decode([E].self, from: JSONEncoder().encode([raw]))[0]
        let reencoded = try JSONDecoder().decode([String].self, from: JSONEncoder().encode([decoded]))[0]
        return (decoded, reencoded)
    }

    /// The constants are the schema's values in order, each known and re-encoded as it came.
    func testEveryKnownValueIsKnownAndRoundTrips() throws {
        XCTAssertEqual(AccountStatus.allKnown.map(\.rawValue), ["active", "inactive", "canceled", "purged"])
        XCTAssertEqual(TimeFormat.allKnown, [.twelveHour, .twentyFourHour])
        XCTAssertEqual(ClearanceStatus.allKnown.map(\.rawValue), ClearanceStatus.allKnown.map(\.description))
        var checked = 0
        func check<E: Codable & RawRepresentable & Hashable>(_ type: E.Type, _ all: [E], _ isKnown: (E) -> Bool)
        throws where E.RawValue == String {
            XCTAssertFalse(all.isEmpty)
            for value in all {
                let (decoded, encoded) = try Self.roundTrip(type, value.rawValue)
                XCTAssertEqual(decoded, value)
                XCTAssertTrue(isKnown(decoded), value.rawValue)
                XCTAssertEqual(encoded, value.rawValue)
                checked += 1
            }
        }
        try check(AccountStatus.self, AccountStatus.allKnown, \.isKnown)
        try check(AccountPurpose.self, AccountPurpose.allKnown, \.isKnown)
        try check(ClearanceStatus.self, ClearanceStatus.allKnown, \.isKnown)
        try check(CalendarKind.self, CalendarKind.allKnown, \.isKnown)
        try check(AttendanceStatus.self, AttendanceStatus.allKnown, \.isKnown)
        try check(TimeFormat.self, TimeFormat.allKnown, \.isKnown)
        XCTAssertGreaterThan(checked, 12)
    }

    /// A value HEY adds later decodes, keeps its raw string, and re-encodes unchanged.
    func testAnUnknownValueDecodesAndReencodesUnchanged() throws {
        let raw = "incinerated::Value_9"
        let (status, encoded) = try Self.roundTrip(AccountStatus.self, raw)
        XCTAssertEqual(status.rawValue, raw)
        XCTAssertTrue(status.isUnknown)
        XCTAssertFalse(status.isKnown)
        XCTAssertFalse(AccountStatus.allKnown.contains(status))
        XCTAssertEqual(encoded, raw)
        XCTAssertEqual(status.description, raw)
        for check in [
            try Self.roundTrip(AccountPurpose.self, raw).1, try Self.roundTrip(ClearanceStatus.self, raw).1,
            try Self.roundTrip(CalendarKind.self, raw).1, try Self.roundTrip(AttendanceStatus.self, raw).1,
            try Self.roundTrip(TimeFormat.self, raw).1,
        ] {
            XCTAssertEqual(check, raw)
        }
        // Inside a model, too, and out again as it came.
        let account = try JSONDecoder().decode(Account.self, from: Data(#"{"id":1,"status":"frozen","purpose":"school"}"#.utf8))
        XCTAssertEqual(account.status?.rawValue, "frozen")
        XCTAssertTrue(account.status?.isUnknown ?? false)
        XCTAssertEqual(account.purpose?.rawValue, "school")
        let out = try XCTUnwrap(JSONSerialization.jsonObject(with: JSONEncoder().encode(account)) as? [String: Any])
        XCTAssertEqual(out["status"] as? String, "frozen")
        XCTAssertEqual(out["purpose"] as? String, "school")
    }

    /// A known value matches only itself, and a switch needs its default.
    func testNearMissesStayUnknownAndASwitchFallsToDefault() {
        XCTAssertTrue(AccountStatus(rawValue: "Active").isUnknown)
        XCTAssertTrue(AccountStatus(rawValue: " active").isUnknown)
        XCTAssertTrue(AccountStatus(rawValue: "").isUnknown)
        XCTAssertEqual(AccountStatus(rawValue: "active"), .active)
        XCTAssertEqual(Set([AccountStatus(rawValue: "active"), .active]).count, 1)
        func name(_ format: TimeFormat) -> String {
            switch format {
            case .twelveHour: return "12"
            case .twentyFourHour: return "24"
            default: return "other:" + format.rawValue
            }
        }
        XCTAssertEqual(name(TimeFormat(rawValue: "twelve_hour")), "12")
        XCTAssertEqual(name(TimeFormat(rawValue: "decimal")), "other:decimal")
    }

    // MARK: - Instants

    /// 2022-10-28T08:23:58.169Z as seconds since 1970.
    private let leto: Double = 1_666_945_438.169

    func testAnInstantDecodesWithOrWithoutAFractionAndWithZOrAnOffset() throws {
        let cases: [(String, Double)] = [
            ("2022-10-28T08:23:58.169Z", leto),
            ("2022-10-28T13:53:58.169+05:30", leto),
            ("2022-10-28T03:23:58.169-05:00", leto),
            ("2022-10-28T08:23:58Z", 1_666_945_438),
            ("2022-10-28T08:23:58+00:00", 1_666_945_438),
            ("2022-10-28T08:23:58.169000Z", leto),
            ("1969-12-31T23:59:59Z", -1),
            ("2024-02-29T00:00:00Z", 1_709_164_800),
        ]
        for (wire, seconds) in cases {
            let date = try XCTUnwrap(WireInstant.parse(wire), wire)
            XCTAssertEqual(date.timeIntervalSince1970, seconds, accuracy: 0.0005, wire)
        }
        XCTAssertEqual(WireInstant.format(WireInstant.parse("2022-10-28T13:53:58.169+05:30")!), "2022-10-28T08:23:58.169Z")
        XCTAssertEqual(WireInstant.format(WireInstant.parse("2022-10-28T08:23:58Z")!), "2022-10-28T08:23:58.000Z")
        for bad in ["", "2022-10-28", "2022-10-28T08:23:58", "2022-10-28 08:23:58Z", "2022-02-30T08:23:58Z",
                    "2022-10-28T08:23:58+0530", "1666945438"] {
            XCTAssertNil(WireInstant.parse(bad), bad)
        }
    }

    /// A generated model reads and writes its instants itself: a caller's decoder strategy is never asked.
    func testAModelsInstantsIgnoreTheCodersDateStrategy() throws {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .secondsSince1970
        let json = #"{"id":7,"type":"Calendar::Event","title":"Standup","starts_at":"2026-08-03T15:00:00Z","ends_at":"2026-08-03T17:30:00.250+02:00","attendance_status":"tentative_maybe"}"#
        let recording = try decoder.decode(Recording.self, from: Data(json.utf8))
        XCTAssertEqual(recording.startsAt, WireInstant.parse("2026-08-03T15:00:00Z"))
        XCTAssertEqual(recording.endsAt, WireInstant.parse("2026-08-03T15:30:00.250Z"))
        XCTAssertEqual(recording.attendanceStatus?.rawValue, "tentative_maybe")
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .secondsSince1970
        let out = try XCTUnwrap(JSONSerialization.jsonObject(with: encoder.encode(recording)) as? [String: Any])
        XCTAssertEqual(out["starts_at"] as? String, "2026-08-03T15:00:00.000Z")
        XCTAssertEqual(out["ends_at"] as? String, "2026-08-03T15:30:00.250Z")
        XCTAssertEqual(out["attendance_status"] as? String, "tentative_maybe")
        XCTAssertThrowsError(try JSONDecoder().decode(Recording.self, from: Data(#"{"id":7,"type":"Calendar::Event","starts_at":"2026-08-03"}"#.utf8)),
                             "a day is not an instant")
        XCTAssertThrowsError(try JSONDecoder().decode(Recording.self, from: Data(#"{"id":7,"type":"Calendar::Event","starts_at":1785769200}"#.utf8)))
    }

    /// Every millisecond of a second survives Date and back, so HEY's precision is kept.
    func testEveryMillisecondRoundTripsThroughDate() throws {
        for second in ["1969-12-31T23:59:59", "2022-10-28T08:23:58", "9999-12-31T23:59:59"] {
            for ms in 0..<1000 {
                let wire = second + "." + String(format: "%03d", ms) + "Z"
                XCTAssertEqual(WireInstant.format(try XCTUnwrap(WireInstant.parse(wire), wire)), wire)
            }
        }
        XCTAssertNil(WireInstant.format(Date(timeIntervalSince1970: .nan)))
        XCTAssertNil(WireInstant.format(Date(timeIntervalSince1970: 253_402_300_800)))
    }

    /// Every generated model with a Date member codes it itself, never through the coder's strategy.
    func testEveryGeneratedModelWithAnInstantCodesItItself() throws {
        let models = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("Sources/Hey/Generated/Models")
        let files = try FileManager.default.contentsOfDirectory(atPath: models.path).filter { $0.hasSuffix(".swift") }
        var withInstants = 0
        for name in files {
            let source = try String(contentsOf: models.appendingPathComponent(name), encoding: .utf8)
            let members = source.split(separator: "\n").compactMap { line -> String? in
                let parts = line.trimmingCharacters(in: .whitespaces).split(separator: " ")
                guard parts.count == 4, parts[0] == "public", parts[1] == "var",
                      parts[3] == "Date" || parts[3] == "Date?" else { return nil }
                return String(parts[2].dropLast())
            }
            XCTAssertFalse(source.contains("[Date") || source.contains(": Date]"), "\(name) nests a Date")
            guard !members.isEmpty else { continue }
            withInstants += 1
            XCTAssertTrue(source.contains("public init(from decoder: any Decoder)"), name)
            XCTAssertFalse(source.contains("(Date.self"), name)
            for member in members {
                XCTAssertTrue(source.contains("self.\(member) = try container.decodeWireInstant"), "\(name).\(member) decode")
                XCTAssertTrue(source.contains("try container.encodeWireInstant(self.\(member),")
                              || source.contains("try container.encodeWireInstantIfPresent(self.\(member),"), "\(name).\(member) encode")
            }
        }
        XCTAssertGreaterThan(withInstants, 20)
    }

    // MARK: - Days

    func testADayDecodesAndReencodesAsItCame() throws {
        for wire in ["2024-02-29", "2024-12-31", "0001-01-01", "1969-12-31", "2000-02-29"] {
            let day = try JSONDecoder().decode([CalendarDate].self, from: Data("[\"\(wire)\"]".utf8))[0]
            XCTAssertEqual(day.description, wire)
            XCTAssertEqual(String(decoding: try JSONEncoder().encode([day]), as: UTF8.self), "[\"\(wire)\"]")
        }
        let leap = try XCTUnwrap(CalendarDate("2024-02-29"))
        XCTAssertEqual([leap.year, leap.month, leap.day], [2024, 2, 29])
        XCTAssertLessThan(leap, try XCTUnwrap(CalendarDate("2024-03-01")))
        let account = try JSONDecoder().decode(Account.self, from: Data(#"{"id":1,"trial_ends_on":"2024-02-29"}"#.utf8))
        XCTAssertEqual(account.trialEndsOn, leap)
    }

    func testADayThatIsNotOneIsRefused() {
        for bad in ["2023-02-29", "1900-02-29", "2024-13-01", "2024-04-31", "2024-2-29", "2024-02-29T00:00:00Z", ""] {
            XCTAssertNil(CalendarDate(bad), bad)
        }
        XCTAssertThrowsError(try JSONDecoder().decode(Account.self, from: Data(#"{"id":1,"trial_ends_on":"2024-02-29T00:00:00Z"}"#.utf8)))
    }

    /// A day has no zone: which day an instant falls on depends on the zone asked, and the day never moves.
    func testADayDoesNotShiftAcrossTimeZones() throws {
        let instant = try XCTUnwrap(WireInstant.parse("2024-02-29T23:30:00Z"))
        XCTAssertEqual(CalendarDate(instant, in: TimeZone(identifier: "UTC")!)?.description, "2024-02-29")
        XCTAssertEqual(CalendarDate(instant, in: TimeZone(identifier: "Asia/Tokyo")!)?.description, "2024-03-01")
        let day = try XCTUnwrap(CalendarDate("2024-02-29"))
        for zone in ["UTC", "Asia/Tokyo", "America/Los_Angeles", "Pacific/Kiritimati"] {
            let tz = TimeZone(identifier: zone)!
            XCTAssertEqual(CalendarDate(day.startOfDay(in: tz), in: tz), day, zone)
        }
        XCTAssertEqual(WireInstant.format(day.startOfDay(in: TimeZone(identifier: "UTC")!)), "2024-02-29T00:00:00.000Z")
    }
}
