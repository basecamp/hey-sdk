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
    nonisolated(unsafe) static var folder: URL?
    private static let lock = NSLock()
    nonisolated(unsafe) private static var seen = 0

    static var requests: Int {
        lock.lock()
        defer { lock.unlock() }
        return seen
    }

    static func reset(cutsOff: Bool, folder: URL? = nil) {
        lock.lock()
        seen = 0
        self.cutsOff = cutsOff
        self.folder = folder
        lock.unlock()
    }

    // Whether the first bytes of the original are in a file in the folder the download writes to.
    private static func firstBytesWritten(_ count: Int) -> Bool {
        guard let folder, let names = try? FileManager.default.contentsOfDirectory(atPath: folder.path) else { return false }
        return names.contains { name in
            let size = (try? FileManager.default.attributesOfItem(atPath: folder.appendingPathComponent(name).path)[.size]) as? Int
            return (size ?? 0) >= count
        }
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
            // The connection drops once those bytes are in the file: URLSession on macOS hands
            // a failure on before the bytes that came ahead of it.
            DispatchQueue.global().async {
                let deadline = Date().addingTimeInterval(5)
                while !Self.firstBytesWritten(10), Date() < deadline {
                    Thread.sleep(forTimeInterval: 0.01)
                }
                self.client?.urlProtocol(self, didFailWithError: URLError(.networkConnectionLost))
            }
            return
        }
        client?.urlProtocol(self, didLoad: bytes.dropFirst(10))
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}

extension OriginalProtocol: @unchecked Sendable {}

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

    func testAnOriginalReplacesAFileAlreadyThereButNeverAFolder() async throws {
        try "an older download".write(to: file, atomically: true, encoding: .utf8)
        let hey = mockHey(Answer(status: 200, body: original, headers: [("Content-Type", "message/rfc822")]))

        _ = try await hey.client().messages.downloadOriginal(messageId: 42, to: file)
        XCTAssertEqual(try String(contentsOf: file, encoding: .utf8), original)
        XCTAssertEqual(try leftovers(), ["42.eml"])

        let mail = folder.appendingPathComponent("Mail")
        try FileManager.default.createDirectory(at: mail, withIntermediateDirectories: false)
        try "kept".write(to: mail.appendingPathComponent("note.txt"), atomically: true, encoding: .utf8)
        await assertThrows(HeyError.codeUsage, try await hey.client().messages.downloadOriginal(messageId: 42, to: mail))
        XCTAssertEqual(try String(contentsOf: mail.appendingPathComponent("note.txt"), encoding: .utf8), "kept")
        XCTAssertEqual(try leftovers(), ["42.eml", "Mail"])
        XCTAssertEqual(hey.requests.count, 1)
    }

    func testAWriteThatFailsStillCountsAsReachingTheFile() throws {
        let partial = folder.appendingPathComponent("partial")
        XCTAssertTrue(FileManager.default.createFile(atPath: partial.path, contents: nil))
        let handle = try FileHandle(forWritingTo: partial)
        let sink = BodySink(handle)
        XCTAssertFalse(sink.reached)

        try handle.close()
        XCTAssertThrowsError(try sink.write(Data("From: ada".utf8)))

        XCTAssertTrue(sink.reached)
        XCTAssertEqual(sink.written, 0)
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
        OriginalProtocol.reset(cutsOff: true, folder: folder)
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

    /// HEY's redirect to the signed storage URL is followed; a redirect from storage is not, and
    /// its Location is never dialled.
    func testARedirectFromTheStorageHopIsNotFollowed() async throws {
        for code in [301, 302, 303, 307, 308] {
            let hey = mockHey(
                status(302, nil, [("Location", "https://storage.example.com/originals/42?signature=s")]),
                status(code, nil, [("Location", "https://elsewhere.example.com/42.eml")]),
                Answer(status: 200, body: original, headers: [("Content-Type", "message/rfc822")]))
            let error = await assertThrows(HeyError.codeAPI, try await hey.client().messages.downloadOriginal(messageId: 42, to: file))
            XCTAssertEqual(error?.httpStatus, code)
            XCTAssertEqual(error?.isRetryable, false)
            XCTAssertEqual(error?.message, "redirect \(code) on the signed download hop is not followed")
            XCTAssertEqual(hey.requests.count, 2, "\(code): elsewhere is never asked")
            XCTAssertEqual(try leftovers(), [], "\(code): and no file is left")
        }
    }

    func testARedirectOnHEYsOwnOriginBeforeStorageIsStillFollowed() async throws {
        let hey = mockHey(
            status(302, nil, [("Location", "/messages/42/original/moved")]),
            status(302, nil, [("Location", "https://storage.example.com/originals/42?signature=s")]),
            Answer(status: 200, body: original, headers: [("Content-Type", "message/rfc822")]))
        let written = try await hey.client().messages.downloadOriginal(messageId: 42, to: file)
        XCTAssertEqual(written, original.utf8.count)
        XCTAssertEqual(hey.requests.count, 3)
        XCTAssertEqual(hey.requests[2].url.host, "storage.example.com")
    }
}
