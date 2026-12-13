import Foundation
import XCTest

@testable import Hey

/// Bearer members render redacted (SECURITY.md "Bearer members render redacted"; ported from
/// basecamp-sdk#1234). Swift redacts wider than the bearer set: every member whose
/// x-hey-sensitive says redact is a SensitiveString, which renders as [REDACTED] in print,
/// interpolation, String(reflecting:) and dump, however it is reached, and keeps its value on
/// the wire. These tests hold the bearer members among them, read from openapi.json, and hold
/// that no hook argument carries one.
final class BearerRenderingTests: XCTestCase {
    /// The bearer members this file renders: one the spec marks and no test here renders fails.
    private let rendered: [String: [String]] = [
        "CreateSudoSessionRequestContent": ["password"],
        "CreateTokenRequestContent": ["code", "code_verifier", "refresh_token"],
        "GetAccountExportDownloadResponseContent": ["url"],
        "GetAccountInvoiceResponseContent": ["url"],
        "GetStorefrontLocationResponseContent": ["url"],
        "OAuthToken": ["access_token", "refresh_token"],
        "RevokeTokenRequestContent": ["token"],
    ]

    private func canary(_ schema: String, _ member: String) -> String { "canary-\(schema)-\(member)-7f3a" }

    /// Every (schema, member) openapi.json marks bearer, read here rather than through a
    /// generator, so a regression in that reader cannot remove its own expectation.
    private func bearerMembers() throws -> Set<String> {
        let root = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent().deletingLastPathComponent()
        let data = try Data(contentsOf: root.appendingPathComponent("openapi.json"))
        let spec = try XCTUnwrap(try JSONSerialization.jsonObject(with: data) as? [String: Any])
        let schemas = try XCTUnwrap((spec["components"] as? [String: Any])?["schemas"] as? [String: Any])
        var out = Set<String>()
        for (name, schema) in schemas {
            for (member, property) in (schema as? [String: Any])?["properties"] as? [String: Any] ?? [:] {
                if ((property as? [String: Any])?["x-hey-sensitive"] as? [String: Any])?["bearer"] as? Bool == true {
                    out.insert("\(name).\(member)")
                }
            }
        }
        return out
    }

    /// The schema's wire value: each bearer member its canary, the rest it requires plain.
    private func wire(_ schema: String) -> [String: Any] {
        var value: [String: Any] =
            switch schema {
            case "CreateTokenRequestContent": ["grant_type": "authorization_code", "client_id": "client", "install_id": "install"]
            case "OAuthToken": ["token_type": "Bearer", "expires_in": 3600]
            case "RevokeTokenRequestContent": ["client_id": "client"]
            default: [:]
            }
        for member in rendered[schema] ?? [] { value[member] = canary(schema, member) }
        return value
    }

    /// Every rendering a caller reaches for, of the value and nested in an array, an optional, a
    /// dictionary and a tuple, and every string a walk of its mirror reaches.
    private func renderings<T>(_ value: T) -> [String: String] {
        var dumped = ""
        dump(value, to: &dumped)
        var dumpedNested = ""
        dump([value], to: &dumpedNested)
        let optional: T? = value
        func walk(_ subject: Any) -> String {
            Mirror(reflecting: subject).children.map { "\($0.label ?? "_")=\(String(describing: $0.value)) \(walk($0.value))" }
                .joined(separator: " ")
        }
        return [
            "interpolation": "\(value)",
            "String(describing:)": String(describing: value),
            "String(reflecting:)": String(reflecting: value),
            "array": "\([value])",
            "optional": String(describing: optional),
            "dictionary": "\(["k": value])",
            "tuple": "\((value, 1))",
            "dump": dumped,
            "dump of an array": dumpedNested,
            "mirror walk": walk(value),
        ]
    }

    private func assertRedacts<T>(_ value: T, _ secrets: [String], file: StaticString = #filePath, line: UInt = #line) {
        for (how, text) in renderings(value) {
            for secret in secrets {
                XCTAssertFalse(text.contains(secret), "\(how) renders \(secret): \(text)", file: file, line: line)
            }
            if how != "mirror walk" {
                XCTAssertTrue(text.contains("[REDACTED]"), "\(how) shows no [REDACTED]: \(text)", file: file, line: line)
            }
        }
    }

    private func check<T: Codable>(_ type: T.Type, _ schema: String) throws {
        let members = try XCTUnwrap(rendered[schema])
        let data = try JSONSerialization.data(withJSONObject: wire(schema))
        let value = try JSONDecoder().decode(T.self, from: data)
        assertRedacts(value, members.map { canary(schema, $0) })
        let back = try XCTUnwrap(try JSONSerialization.jsonObject(with: JSONEncoder().encode(value)) as? [String: Any])
        for member in members {
            XCTAssertEqual(back[member] as? String, canary(schema, member), "\(schema).\(member) on the wire")
        }
    }

    func testTheSpecMarksBearerExactlyTheMembersRenderedHere() throws {
        let expected = Set(rendered.flatMap { schema, members in members.map { "\(schema).\($0)" } })
        XCTAssertEqual(try bearerMembers(), expected)
    }

    func testEveryGeneratedTypeWithABearerMemberRendersItRedacted() throws {
        for schema in rendered.keys {
            switch schema {
            case "CreateSudoSessionRequestContent": try check(CreateSudoSessionRequestContent.self, schema)
            case "CreateTokenRequestContent": try check(CreateTokenRequestContent.self, schema)
            case "GetAccountExportDownloadResponseContent": try check(GetAccountExportDownloadResponseContent.self, schema)
            case "GetAccountInvoiceResponseContent": try check(GetAccountInvoiceResponseContent.self, schema)
            case "GetStorefrontLocationResponseContent": try check(GetStorefrontLocationResponseContent.self, schema)
            case "OAuthToken": try check(OAuthToken.self, schema)
            case "RevokeTokenRequestContent": try check(RevokeTokenRequestContent.self, schema)
            default: XCTFail("no type renders \(schema)")
            }
        }
    }

    func testASensitiveStringDumpsAsRedactedAndExposesItsValueOnlyWhenAsked() {
        let secret = SensitiveString("canary-dump-7f3a")
        var dumped = ""
        dump(secret, to: &dumped)
        XCTAssertFalse(dumped.contains("canary-dump-7f3a"), dumped)
        XCTAssertTrue(dumped.contains("[REDACTED]"), dumped)
        XCTAssertTrue(Mirror(reflecting: secret).children.isEmpty)
        XCTAssertEqual(secret.expose(), "canary-dump-7f3a")
    }

    /// Everything the SDK hands a hook, as a hook that logs it would render it.
    private final class Recording: HeyHooks, @unchecked Sendable {
        let lock = NSLock()
        var lines: [String] = []
        private func record(_ line: String) { lock.withLock { lines.append(line) } }
        private func render(_ error: (any Error)?) -> String {
            guard let error else { return "" }
            var dumped = ""
            dump(error, to: &dumped)
            return "\(error) \(String(reflecting: error)) \(dumped)"
        }
        func onOperationStart(_ info: OperationInfo) { record("\(info)") }
        func onOperationEnd(_ info: OperationInfo, result: OperationResult) { record("\(info) \(result) \(render(result.error))") }
        func onRequestStart(_ info: RequestInfo) { record("\(info)") }
        func onRequestEnd(_ info: RequestInfo, result: RequestResult) { record("\(info) \(result) \(render(result.error))") }
        func onRetry(_ info: RequestInfo, attempt: Int, error: any Error, delay: Duration) { record("\(info) \(attempt) \(render(error))") }
    }

    func testHooksNeverCarryABearerValueOnSuccessOrFailure() async throws {
        let password = "canary-password-7f3a"
        let access = "canary-access-7f3a"
        let refresh = "canary-refresh-7f3a"
        let signed = "canary-signature-7f3a"
        let hey = mockHey(
            ok(#"{"access_token":"\#(access)","token_type":"Bearer","refresh_token":"\#(refresh)","expires_in":3600}"#),
            // Failure: a 422 whose body echoes the password.
            status(422, #"{"error":"Invalid password","password":"\#(password)"}"#),
            ok(#"{"url":"https://storage.example.com/invoice.pdf?X-Signature=\#(signed)"}"#)
        )
        let recording = Recording()
        let client = try hey.client(hooks: recording)

        let body = try JSONDecoder().decode(
            CreateTokenRequestContent.self,
            from: JSONSerialization.data(withJSONObject: [
                "grant_type": "refresh_token", "client_id": "client", "install_id": "install", "refresh_token": refresh,
            ]))
        _ = try await client.oauth.createToken(body: body)
        let sudo = try JSONDecoder().decode(
            CreateSudoSessionRequestContent.self, from: JSONSerialization.data(withJSONObject: ["password": password]))
        let refused = await assertThrowsHeyError(try await client.identity.createSudoSession(body: sudo))
        XCTAssertEqual(refused?.httpStatus, 422)
        _ = try await client.accounts.getInvoice(accountId: 5, invoiceId: 7)

        let lines = recording.lock.withLock { recording.lines }
        XCTAssertGreaterThanOrEqual(lines.count, 9, "\(lines)")
        for line in lines {
            for canary in [password, access, refresh, signed] {
                XCTAssertFalse(line.contains(canary), "a hook carries \(canary): \(line)")
            }
        }
    }
}
