import XCTest

@testable import HeyGenerator

/// The open-enum collapse against the contract every generator here meets
/// (spec/open-enum-collapse.json), and what the generator makes of an open enum and of instants.
final class OpenEnumCollapseTests: XCTestCase {
    private func contract() throws -> JSON {
        let root = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
        let text = try String(contentsOf: root.appendingPathComponent("spec/open-enum-collapse.json"), encoding: .utf8)
        return try JSON.parse(text)
    }

    /// The wrapped document collapses to the collapsed one exactly, member order included.
    func testTheWrappedDocumentCollapsesToTheContractsCollapsedOne() throws {
        let contract = try contract()
        let wrapped = try XCTUnwrap(contract["wrapped"])
        let collapsed = try XCTUnwrap(contract["collapsed"])
        let out = try collapseOpenEnums(wrapped)
        XCTAssertEqual(out, collapsed)
        XCTAssertEqual(out["components"]?["schemas"]?["Status"]?.keys, ["type", "description", "enum", "x-hey-open-enum"])
    }

    func testTheCollapsedDocumentIsLeftAsItIs() throws {
        let collapsed = try XCTUnwrap(try contract()["collapsed"])
        XCTAssertEqual(try collapseOpenEnums(collapsed), collapsed)
    }

    func testEveryRefusedSchemaIsRefusedNamingIt() throws {
        let refused = try XCTUnwrap(try contract()["refused"]?.array)
        XCTAssertFalse(refused.isEmpty)
        for entry in refused {
            let why = entry["why"]?.string ?? "?"
            let schema = try XCTUnwrap(entry["schema"], why)
            XCTAssertThrowsError(try collapseOpenEnum(name: "Bad", schema), why) { error in
                XCTAssertTrue(String(describing: error).hasPrefix("Bad: "), "\(why): \(error)")
            }
            // And through the whole document, as the generator reads it.
            let document = JSON.object([("components", .object([("schemas", .object([("Bad", schema)]))]))])
            XCTAssertThrowsError(try collapseOpenEnums(document), why)
        }
    }

    /// The generator itself reads openapi.json through the collapse: the checked-in document is
    /// written in the wrapped form, and its six open enums come out as open enums.
    func testTheRepositorysDocumentIsReadThroughTheCollapse() throws {
        let root = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
        let openapi = try JSON.parse(try String(contentsOf: root.appendingPathComponent("openapi.json"), encoding: .utf8))
        XCTAssertNotNil(openapi["components"]?["schemas"]?["AccountStatus"]?["anyOf"], "openapi.json writes open enums wrapped")
        let files = Dictionary(uniqueKeysWithValues: try generate(root: root))
        for name in ["AccountStatus", "AccountPurpose", "ClearanceStatus", "CalendarKind", "AttendanceStatus", "TimeFormat"] {
            let source = try XCTUnwrap(files["Models/\(name).swift"], name)
            XCTAssertTrue(source.contains("public struct \(name): RawRepresentable, Codable, Sendable, Hashable, CustomStringConvertible {"), name)
        }
    }
}

final class OpenEnumModelTests: XCTestCase {
    private func build(_ schemas: String) throws -> Model {
        let openapi = try JSON.parse(#"{"openapi":"3.1.0","info":{"version":"2026-01-01"},"paths":{},"components":{"schemas":\#(schemas)}}"#)
        return try Model.build(openapi: try collapseOpenEnums(openapi), behavior: try JSON.parse(#"{"operations":{}}"#), naming: Naming())
    }

    private let wrapped = #"{"description":"A clock.","anyOf":[{"type":"string","enum":["twelve_hour","twenty_four_hour","default","2fa"]},{"type":"string"}],"x-hey-open-enum":true}"#

    func testAnOpenEnumBecomesAValueTypeWithAConstantPerValue() throws {
        let model = try build(##"{"Clock":\##(wrapped),"Thing":{"type":"object","properties":{"clock":{"$ref":"#/components/schemas/Clock"}}}}"##)
        guard case let .openEnum(values) = model.schemas.first(where: { $0.name == "Clock" })?.shape else {
            return XCTFail("Clock is an open enum")
        }
        XCTAssertEqual(values.map(\.identifier), ["twelveHour", "twentyFourHour", "default", "_2fa"])
        let files = Dictionary(uniqueKeysWithValues: render(model))
        let clock = try XCTUnwrap(files["Models/Clock.swift"])
        XCTAssertTrue(clock.contains("/// A clock.\n///\n/// An open enum:"), clock)
        XCTAssertTrue(clock.contains("public struct Clock: RawRepresentable, Codable, Sendable, Hashable, CustomStringConvertible {"), clock)
        XCTAssertTrue(clock.contains("    public static let twentyFourHour = Clock(rawValue: \"twenty_four_hour\")\n"), clock)
        XCTAssertTrue(clock.contains("    public static let `default` = Clock(rawValue: \"default\")\n"), clock)
        XCTAssertTrue(clock.contains("        .`default`,\n"), clock)
        XCTAssertTrue(clock.contains("        case \"twelve_hour\", \"twenty_four_hour\", \"default\", \"2fa\": return true\n"), clock)
        XCTAssertFalse(clock.contains("ExpressibleByStringLiteral"), clock)
        XCTAssertTrue(try XCTUnwrap(files["Models/Thing.swift"]).contains("    public var clock: Clock?\n"))
    }

    func testAnEnumThatIsNotOpenOrCannotBeNamedIsRefused() {
        let cases: [(String, String)] = [
            ("a closed enum", #"{"type":"string","enum":["a"]}"#),
            ("a marker that is not the boolean true", #"{"type":"string","enum":["a"],"x-hey-open-enum":1}"#),
            ("an integer enum", #"{"type":"integer","enum":[1],"x-hey-open-enum":true}"#),
            ("values that are not strings", #"{"type":"string","enum":[1],"x-hey-open-enum":true}"#),
            ("no values", #"{"type":"string","enum":[],"x-hey-open-enum":true}"#),
            ("two values naming one constant", #"{"type":"string","enum":["a_b","a-b"],"x-hey-open-enum":true}"#),
            ("a value naming a member the type declares", #"{"type":"string","enum":["raw_value"],"x-hey-open-enum":true}"#),
            ("a value with nothing to name a constant after", #"{"type":"string","enum":["::"],"x-hey-open-enum":true}"#),
        ]
        for (why, schema) in cases {
            XCTAssertThrowsError(try build(#"{"Bad":\#(schema)}"#), why) { error in
                XCTAssertTrue(String(describing: error).hasPrefix("Bad: "), "\(why): \(error)")
            }
        }
        XCTAssertThrowsError(
            try build(#"{"Thing":{"type":"object","properties":{"kind":{"type":"string","enum":["a"]}}}}"#),
            "an inline enum has no type to name")
    }

    func testAnInstantACollectionOrAnAliasHoldsIsRefused() {
        let instant = #"{"type":"string","format":"date-time"}"#
        for (why, schemas) in [
            ("a list of instants", #"{"Thing":{"type":"object","properties":{"at":{"type":"array","items":\#(instant)}}}}"#),
            ("a map of instants", #"{"Thing":{"type":"object","properties":{"at":{"type":"object","additionalProperties":\#(instant)}}}}"#),
            ("an alias of an instant", #"{"Stamp":\#(instant)}"#),
            ("an alias of a list of instants", #"{"Stamps":{"type":"array","items":\#(instant)}}"#),
        ] {
            XCTAssertThrowsError(try build(schemas), why)
        }
        XCTAssertNoThrow(
            try build(#"{"Days":{"type":"array","items":{"type":"string","format":"date"}}}"#),
            "a day codes itself, so a list of days needs nothing of the model")
    }
}
