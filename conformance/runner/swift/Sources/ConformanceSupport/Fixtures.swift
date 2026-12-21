import Foundation
import Hey

/// One conformance case, as the JSON files under conformance/tests write it. Keys the runner does
/// not read are ignored.
public struct TestCase: Sendable {
    public var name: String
    public var operation: String
    public var pathParams: FixtureJSON
    public var queryParams: FixtureJSON
    public var requestBody: FixtureJSON
    public var mockResponses: [MockResponse]
    public var assertions: [Assertion]
    public var configOverrides: ConfigOverrides
    /// Invokes the operation this many times against one client. Zero means once.
    public var repeatOperation: Int
    /// The per-call options the operation is made with. Only the operations
    /// `requestOptionOperations` names pass them on.
    public var requestOptions: RequestOptions
    /// Calls made, in order, on the same client before the case's own operation, each taking its
    /// answers from the front of `mockResponses` (docs/write-consistency.md, "Conformance").
    public var priorCalls: [TestCase] = []

    public init(
        name: String, operation: String, pathParams: FixtureJSON = .object([]), queryParams: FixtureJSON = .object([]),
        requestBody: FixtureJSON = .object([]), mockResponses: [MockResponse] = [], assertions: [Assertion] = [],
        configOverrides: ConfigOverrides = ConfigOverrides(), repeatOperation: Int = 0,
        requestOptions: RequestOptions = RequestOptions()
    ) {
        self.name = name
        self.operation = operation
        self.pathParams = pathParams
        self.queryParams = queryParams
        self.requestBody = requestBody
        self.mockResponses = mockResponses
        self.assertions = assertions
        self.configOverrides = configOverrides
        self.repeatOperation = repeatOperation
        self.requestOptions = requestOptions
    }

    /// The operations whose dispatch arms pass a case's request options on. The options are a
    /// trailing parameter of every generated method, so each arm passes them itself; a case that
    /// sets them on any other operation fails rather than run without them.
    public static let requestOptionOperations: Set<String> = ["ListBoxes", "CreateHabit", "GetOngoingTimeTrack"]

    public var isHeyLayer: Bool { configOverrides.clientLayer == "hey" }

    public var runs: Int { max(repeatOperation, 1) }

    /// Whether the case's operation reads a page HEY serves as HTML, or a file it downloads, which the
    /// SDK asks for as written.
    public var asksAsWritten: Bool { Routes.all.contains { $0.id == operation && ($0.html || $0.download != nil) } }

    /// Whether the operation is a generated route. A hand-written convenience has none, and its
    /// fixture writes the path as the convenience sends it: a form write to `/snippets` goes there
    /// as written, and a JSON one names its `.json` itself.
    public var isGeneratedRoute: Bool { Routes.all.contains { $0.id == operation } }

    /// Whether the case looks at what the SDK does with the `Link` header.
    public var followsNextPage: Bool { assertions.contains { $0.type == "urlOrigin" } }

    /// Every case in a fixture file.
    public static func load(_ text: String) throws -> [TestCase] {
        guard let cases = try FixtureJSON.parse(text).array else { throw FixtureError("a fixture file is a JSON array of cases") }
        return try cases.map(TestCase.init(fixture:))
    }

    init(fixture: FixtureJSON) throws {
        guard fixture.object != nil else { throw FixtureError("a case is a JSON object") }
        guard let name = fixture["name"]?.string else { throw FixtureError("a case has no name") }
        guard let operation = fixture["operation"]?.string else { throw FixtureError("case \"\(name)\" has no operation") }
        self.init(
            name: name,
            operation: operation,
            pathParams: try Self.object(fixture, "pathParams", name),
            queryParams: try Self.object(fixture, "queryParams", name),
            requestBody: try Self.object(fixture, "requestBody", name),
            mockResponses: try (fixture["mockResponses"]?.array ?? []).map(MockResponse.init(fixture:)),
            assertions: try (fixture["assertions"]?.array ?? []).map(Assertion.init(fixture:)),
            configOverrides: try fixture["configOverrides"].map(ConfigOverrides.init(fixture:)) ?? ConfigOverrides(),
            repeatOperation: fixture["repeatOperation"]?.int ?? 0,
            requestOptions: try Self.requestOptions(fixture, name))
        guard let prior = fixture["priorCalls"], prior != .null else { return }
        guard let calls = prior.array else { throw FixtureError("case \"\(name)\": priorCalls is not an array") }
        priorCalls = try calls.enumerated().map { index, call in
            guard call.object != nil else { throw FixtureError("case \"\(name)\": priorCalls[\(index)] is not an object") }
            let label = "\(name) (prior call \(index))"
            guard let operation = call["operation"]?.string else { throw FixtureError("case \"\(label)\" has no operation") }
            // A prior call runs on the case's client, so it shares the case's configuration.
            var prior = TestCase(
                name: label, operation: operation,
                pathParams: try Self.object(call, "pathParams", label),
                queryParams: try Self.object(call, "queryParams", label),
                requestBody: try Self.object(call, "requestBody", label),
                requestOptions: try Self.requestOptions(call, label))
            prior.configOverrides = configOverrides
            return prior
        }
    }

    private static func requestOptions(_ fixture: FixtureJSON, _ name: String) throws -> RequestOptions {
        guard let value = fixture["requestOptions"], value != .null else { return RequestOptions() }
        guard value.object != nil else { throw FixtureError("case \"\(name)\": requestOptions is not an object") }
        var freshness = FreshnessMode.automatic
        if let mode = value["freshness"]?.string {
            guard let parsed = FreshnessMode(rawValue: mode) else {
                throw FixtureError("case \"\(name)\": requestOptions.freshness \"\(mode)\" is not automatic, require or omit")
            }
            freshness = parsed
        }
        return RequestOptions(
            noCache: value["noCache"]?.bool ?? false, noRetry: value["noRetry"]?.bool ?? false, freshness: freshness,
            idempotencyKey: value["idempotencyKey"]?.string)
    }

    private static func object(_ fixture: FixtureJSON, _ key: String, _ name: String) throws -> FixtureJSON {
        guard let value = fixture[key], value != .null else { return .object([]) }
        guard value.object != nil else { throw FixtureError("case \"\(name)\": \(key) is not an object") }
        return value
    }
}

public struct ConfigOverrides: Sendable {
    public var baseURL: String?
    public var clientLayer: String?
    public var cacheEnabled = false
    public var refreshableCredentials = false
    public var accountId: Int?
    public var maxRetries: Int?
    public var baseDelayMs: Int?
    /// Once the mock server has received this many requests, every later signing fails with the
    /// SDK's own retryable network error.
    public var signingFailsAfter: Int?
    /// The client's own per-request timeout, in milliseconds.
    public var timeoutMs: Int?

    public init() {}

    init(fixture: FixtureJSON) throws {
        baseURL = fixture["baseUrl"]?.string
        clientLayer = fixture["clientLayer"]?.string
        cacheEnabled = fixture["cacheEnabled"]?.bool ?? false
        refreshableCredentials = fixture["refreshableCredentials"]?.bool ?? false
        accountId = fixture["accountId"]?.int
        maxRetries = fixture["maxRetries"]?.int
        baseDelayMs = fixture["baseDelayMs"]?.int
        signingFailsAfter = fixture["signingFailsAfter"]?.int
        timeoutMs = fixture["timeoutMs"]?.int
    }
}

public struct MockResponse: Sendable {
    public var status: Int
    public var headers: [(String, String)]
    public var body: FixtureJSON?
    /// Milliseconds to wait before answering.
    public var delay: Int
    /// The server reads the request and closes the connection unanswered.
    public var networkError: Bool

    public init(status: Int, headers: [(String, String)] = [], body: FixtureJSON? = nil, delay: Int = 0, networkError: Bool = false) {
        self.status = status
        self.headers = headers
        self.body = body
        self.delay = delay
        self.networkError = networkError
    }

    init(fixture: FixtureJSON) throws {
        let headers = try (fixture["headers"]?.object ?? []).map { name, value in
            guard let text = value.string else { throw FixtureError("mock header \(name) is not a string") }
            return (name, text)
        }
        let body = fixture["body"]
        self.init(
            status: fixture["status"]?.int ?? 0, headers: headers, body: body == .null ? nil : body,
            delay: fixture["delay"]?.int ?? 0, networkError: fixture["networkError"]?.bool ?? false)
    }

    public var contentType: String? {
        headers.first { $0.0.caseInsensitiveCompare("Content-Type") == .orderedSame }?.1
    }

    public var servesHTML: Bool { contentType?.hasPrefix("text/html") == true }

    /// The bytes the mock answers with: a page HEY serves as HTML as written, anything else as JSON.
    public var bodyData: Data {
        switch body {
        case nil: return Data()
        case let .string(text)? where servesHTML: return Data(text.utf8)
        case let value?: return Data(value.text.utf8)
        }
    }
}

public struct Assertion: Sendable {
    public var type: String
    public var expected: FixtureJSON
    public var min: Double
    public var path: String
    /// The request an assertion reads, 0-based and negative from the end; nil keeps the
    /// assertion's older meaning.
    public var index: Int?
    /// The other request `requestHeaderSame` compares with.
    public var otherIndex: Int?

    public init(type: String, expected: FixtureJSON = .null, min: Double = 0, path: String = "", index: Int? = nil, otherIndex: Int? = nil) {
        self.type = type
        self.expected = expected
        self.min = min
        self.path = path
        self.index = index
        self.otherIndex = otherIndex
    }

    init(fixture: FixtureJSON) throws {
        guard let type = fixture["type"]?.string else { throw FixtureError("an assertion has no type") }
        self.init(
            type: type, expected: fixture["expected"] ?? .null,
            min: fixture["min"].flatMap { if case let .number(text) = $0 { Double(text) } else { nil } } ?? 0,
            path: fixture["path"]?.string ?? "", index: fixture["index"]?.int, otherIndex: fixture["otherIndex"]?.int)
    }
}

extension FixtureJSON {
    /// The integer at `key`, or zero.
    public func int(_ key: String) -> Int { self[key]?.int ?? 0 }

    /// The string at `key`, or empty.
    public func string(_ key: String) -> String { self[key]?.string ?? "" }

    /// The value when it is a string.
    public func stringOrNil(_ key: String) -> String? { self[key]?.string }

    public func boolOrNil(_ key: String) -> Bool? { self[key]?.bool }

    /// The value when it is a non-empty string, for the wire fields an empty string omits.
    public func nonEmptyString(_ key: String) -> String? { stringOrNil(key).flatMap { $0.isEmpty ? nil : $0 } }

    /// Whether the key is there at all, for the optional parameters a case sends by naming them.
    public func has(_ key: String) -> Bool { object?.contains { $0.0 == key } ?? false }

    public func gatedString(_ key: String) -> String? { has(key) ? string(key) : nil }

    public func gatedInt(_ key: String) -> Int? { has(key) ? int(key) : nil }

    public func intList(_ key: String) -> [Int] { self[key]?.array?.compactMap(\.int) ?? [] }

    public func intListOrNil(_ key: String) -> [Int]? { self[key]?.array?.compactMap(\.int) }

    public func stringList(_ key: String) -> [String] { self[key]?.array?.compactMap(\.string) ?? [] }

    public func stringListOrNil(_ key: String) -> [String]? { self[key]?.array?.compactMap(\.string) }
}
