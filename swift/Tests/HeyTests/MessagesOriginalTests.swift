import Foundation
import XCTest

#if canImport(FoundationNetworking)
import FoundationNetworking
#endif

@testable import Hey

private let original = "From: ada@example.com\r\nTo: bob@example.com\r\nSubject: Plans\r\n\r\nSee you Friday.\r\n"

/// Sends a message's original in pieces, as a connection does, or cuts it off after the first.
final class OriginalProtocol: URLProtocol {
    nonisolated(unsafe) static var cutsOff = false
    private static let lock = NSLock()
    nonisolated(unsafe) private static var seen = 0

    static var requests: Int {
        lock.lock()
        defer { lock.unlock() }
        return seen
    }

    static func reset(cutsOff: Bool) {
        lock.lock()
        seen = 0
        self.cutsOff = cutsOff
        lock.unlock()
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        Self.lock.lock()
        Self.seen += 1
        let cutsOff = Self.cutsOff
        Self.lock.unlock()
        let response = HTTPURLResponse(
            url: request.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "message/rfc822"])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        let bytes = Data(original.utf8)
        client?.urlProtocol(self, didLoad: bytes.prefix(10))
        if cutsOff {
            client?.urlProtocol(self, didFailWithError: URLError(.networkConnectionLost))
            return
        }
        client?.urlProtocol(self, didLoad: bytes.dropFirst(10))
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}

#if !canImport(FoundationNetworking)
extension OriginalProtocol: @unchecked Sendable {}
#endif

final class MessagesOriginalTests: XCTestCase {
    private var folder: URL!

    override func setUpWithError() throws {
        folder = FileManager.default.temporaryDirectory.appendingPathComponent("hey-original-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
    }

    override func tearDownWithError() throws {
        try FileManager.default.removeItem(at: folder)
    }

    private var file: URL { folder.appendingPathComponent("42.eml") }

    private func leftovers() throws -> [String] {
        try FileManager.default.contentsOfDirectory(atPath: folder.path).sorted()
    }

    func testDownloadOriginalWritesTheEmailSourceFromThePathAsWritten() async throws {
        let hey = mockHey(Answer(status: 200, body: original, headers: [("Content-Type", "message/rfc822")]))
        let log = OperationLog()

        let written = try await hey.client(hooks: log).messages.downloadOriginal(messageId: 42, to: file)

        let request = try XCTUnwrap(hey.requests.first)
        XCTAssertEqual(hey.requests.count, 1)
        XCTAssertEqual(request.method, "GET")
        XCTAssertEqual(request.path, "/messages/42/original")
        XCTAssertEqual(request.headers["Accept"], "message/rfc822")
        XCTAssertEqual(written, original.utf8.count)
        XCTAssertEqual(try String(contentsOf: file, encoding: .utf8), original)
        XCTAssertEqual(try leftovers(), ["42.eml"])
        XCTAssertEqual(log.started, ["Messages.DownloadMessageOriginal:message:false:42"])
    }

    func testAMessageNeverEmailedHasNoOriginalAndLeavesNoFile() async throws {
        let hey = mockHey(Answer(status: 404))

        await assertThrows(HeyError.codeNotFound, try await hey.client().messages.downloadOriginal(messageId: 42, to: file))
        XCTAssertEqual(try leftovers(), [])
    }

    func testTheShippedTransportStreamsTheOriginalToTheFile() async throws {
        OriginalProtocol.reset(cutsOff: false)
        let transport = URLSessionTransport(timeout: .seconds(5), protocolClasses: [OriginalProtocol.self])
        let client = try HeyClient(accessToken: "test-token", config: HeyConfig(maxRetryJitter: .zero), transport: transport)

        let written = try await client.messages.downloadOriginal(messageId: 42, to: file)

        XCTAssertEqual(written, original.utf8.count)
        XCTAssertEqual(try String(contentsOf: file, encoding: .utf8), original)
        XCTAssertEqual(OriginalProtocol.requests, 1)
    }

    func testAnOriginalCutOffPartWayIsNotResentAndLeavesNoFile() async throws {
        OriginalProtocol.reset(cutsOff: true)
        let transport = URLSessionTransport(timeout: .seconds(5), protocolClasses: [OriginalProtocol.self])
        let client = try HeyClient(
            accessToken: "test-token",
            config: HeyConfig(maxRetries: 3, baseRetryDelay: .milliseconds(1), maxRetryJitter: .zero),
            transport: transport)

        do {
            _ = try await client.messages.downloadOriginal(messageId: 42, to: file)
            XCTFail("a download cut off part way succeeded")
        } catch let error as HeyError {
            XCTAssertEqual(error.code, HeyError.codeNetwork)
            XCTAssertFalse(error.isRetryable)
        }
        XCTAssertEqual(OriginalProtocol.requests, 1)
        XCTAssertEqual(try leftovers(), [])
    }
}
