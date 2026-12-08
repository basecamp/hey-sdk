import Foundation
import XCTest

@testable import Hey

/// The URL resolver's shared conformance vectors (docs/url-resolution.md "Conformance").
private struct ResolutionVectors: Decodable {
    struct Config: Decodable {
        let base_url: String
    }

    struct Param: Decodable {
        let name: String
        let value: ResourceParamValue

        private enum CodingKeys: String, CodingKey { case name, value }

        init(from decoder: any Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            name = try container.decode(String.self, forKey: .name)
            if let id = try? container.decode(Int.self, forKey: .value) {
                value = .id(id)
            } else {
                value = .date(try container.decode(String.self, forKey: .value))
            }
        }
    }

    struct Expect: Decodable {
        let error: String?
        let outcome: String?
        let kind: String?
        let operation: String?
        let params: [Param]?
        let anchor: Int?
    }

    struct Case: Decodable {
        let name: String
        let url: String
        let origins: [String]?
        let expect: Expect
    }

    let config: Config
    let cases: [Case]

    static func load() throws -> (ResolutionVectors, rawCount: Int) {
        let file = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("conformance/vectors/url-resolution.json")
        let data = try Data(contentsOf: file)
        let raw = try XCTUnwrap(try JSONSerialization.jsonObject(with: data) as? [String: Any])
        let rawCount = try XCTUnwrap(raw["cases"] as? [Any]).count
        return (try JSONDecoder().decode(ResolutionVectors.self, from: data), rawCount)
    }
}

final class ResolveURLTests: XCTestCase {
    func testConformanceVectors() throws {
        let (vectors, rawCount) = try ResolutionVectors.load()
        let client = try HeyClient(accessToken: "test", config: HeyConfig(baseURL: vectors.config.base_url))
        var ran = 0
        for c in vectors.cases {
            ran += 1
            let origins = c.origins ?? []
            if c.expect.error != nil {
                assertThrowsSync(HeyError.codeUsage, { try client.resolveURL(c.url, origins: origins) })
                continue
            }
            let got: ResolvedURL
            do {
                got = try client.resolveURL(c.url, origins: origins)
            } catch {
                XCTFail("\(c.name): unexpected error \(error)")
                continue
            }
            let want: ResolvedURL
            switch c.expect.outcome {
            case "resource":
                guard let kind = ResourceKind(rawValue: c.expect.kind ?? "") else {
                    XCTFail("\(c.name): unknown kind \(c.expect.kind ?? "nil")")
                    continue
                }
                want = .resource(ResourceRef(
                    kind: kind, operation: c.expect.operation ?? "",
                    params: (c.expect.params ?? []).map { ResourceParam(name: $0.name, value: $0.value) },
                    anchor: c.expect.anchor))
            case "unrecognized": want = .unrecognized
            case "foreign": want = .foreign
            case "invalid": want = .invalid
            default:
                XCTFail("\(c.name): unknown outcome \(c.expect.outcome ?? "nil")")
                continue
            }
            XCTAssertEqual(got, want, c.name)
        }
        XCTAssertEqual(ran, rawCount, "every case in the file ran")
        XCTAssertGreaterThan(ran, 200)
    }

    /// Every kind in the table is reachable by at least one vector, so a kind added without one
    /// fails here rather than ships untested.
    func testVectorsCoverEveryKind() throws {
        let (vectors, _) = try ResolutionVectors.load()
        let covered = Set(vectors.cases.compactMap(\.expect.kind))
        for route in resourceRoutes {
            XCTAssertTrue(covered.contains(route.kind.rawValue), "no vector resolves to \(route.kind.rawValue)")
        }
        XCTAssertEqual(Set(resourceRoutes.map(\.kind)), Set(ResourceKind.allCases))
    }

    func testPlainHTTPBaseURL() throws {
        let client = try HeyClient(accessToken: "test", config: HeyConfig(baseURL: "http://localhost:3000"))
        guard case let .resource(ref) = try client.resolveURL("http://localhost:3000/topics/1000008#__entry_1000011") else {
            return XCTFail("did not resolve")
        }
        XCTAssertEqual(ref.kind, .topic)
        XCTAssertEqual(ref.id("topicId"), 1_000_008)
        XCTAssertEqual(ref.anchor, 1_000_011)
        XCTAssertEqual(try client.resolveURL("https://app.hey.com/topics/1000008"), .foreign,
                       "the default origin resolved for a client on another base URL")
    }

    func testBaseOriginAsParsed() throws {
        let client = try HeyClient(accessToken: "test", config: HeyConfig(baseURL: "https://bücher.example"))
        guard case .resource = try client.resolveURL("https://\(client.baseURL.host ?? "")/topics/42") else {
            return XCTFail("the base URL's parsed origin was refused: \(client.baseURL)")
        }
        XCTAssertEqual(try client.resolveURL("https://other.example/topics/42"), .foreign)
    }

    func testDateAccessor() throws {
        let client = try HeyClient(accessToken: "test")
        guard case let .resource(ref) = try client.resolveURL("https://app.hey.com/calendar/days/2026-12-08/journal_entry") else {
            return XCTFail("did not resolve")
        }
        XCTAssertEqual(ref.date("day"), "2026-12-08")
        XCTAssertNil(ref.id("day"), "a date label read as an id")
        XCTAssertNil(ref.date("missing"))
    }
}
