import Foundation
import XCTest

#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
#if canImport(Glibc)
import Glibc
#elseif canImport(Darwin)
import Darwin
#endif

@testable import Hey

/// A server on a loopback port, speaking just enough HTTP/1.1 for a test: each connection is
/// handed to the test's handler on a thread of its own, over a blocking socket.
final class LoopbackServer: @unchecked Sendable {
    let port: Int
    private let listener: Int32
    private let lock = NSLock()
    private var open: [Int32] = []
    private var stopped = false
    private var accepted = 0
    /// Signalled when the server stops, for a handler holding a connection open until then.
    let stopping = DispatchSemaphore(value: 0)

    /// `receiveBuffer` shrinks the kernel's receive buffer of every accepted connection, so a
    /// body the handler does not read soon fills it and holds the sender back.
    init(receiveBuffer: Int32? = nil, _ handle: @escaping @Sendable (LoopbackConnection) -> Void) throws {
        #if canImport(Glibc)
        let fd = socket(AF_INET, Int32(SOCK_STREAM.rawValue), 0)
        #else
        let fd = socket(AF_INET, SOCK_STREAM, 0)
        #endif
        guard fd >= 0 else { throw LoopbackError.socket("socket") }
        var one: Int32 = 1
        setsockopt(fd, SOL_SOCKET, SO_REUSEADDR, &one, socklen_t(MemoryLayout<Int32>.size))
        if var size = receiveBuffer {
            setsockopt(fd, SOL_SOCKET, SO_RCVBUF, &size, socklen_t(MemoryLayout<Int32>.size))
        }
        var address = sockaddr_in()
        #if canImport(Darwin)
        address.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
        #endif
        address.sin_family = sa_family_t(AF_INET)
        address.sin_port = 0
        address.sin_addr.s_addr = inet_addr("127.0.0.1")
        let bound = withUnsafePointer(to: &address) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { bind(fd, $0, socklen_t(MemoryLayout<sockaddr_in>.size)) }
        }
        guard bound == 0, listen(fd, 16) == 0 else {
            close(fd)
            throw LoopbackError.socket("bind")
        }
        var length = socklen_t(MemoryLayout<sockaddr_in>.size)
        _ = withUnsafeMutablePointer(to: &address) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { getsockname(fd, $0, &length) }
        }
        listener = fd
        port = Int(UInt16(bigEndian: address.sin_port))
        let thread = Thread { [self] in acceptLoop(handle) }
        thread.start()
    }

    /// How many connections the server has accepted.
    var connections: Int { lock.withLock { accepted } }

    private func acceptLoop(_ handle: @escaping @Sendable (LoopbackConnection) -> Void) {
        while true {
            var pending = pollfd(fd: listener, events: Int16(POLLIN), revents: 0)
            let ready = poll(&pending, 1, 50)
            if lock.withLock({ stopped }) { return }
            guard ready > 0 else { continue }
            let fd = accept(listener, nil, nil)
            guard fd >= 0 else { continue }
            #if canImport(Darwin)
            var one: Int32 = 1
            setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &one, socklen_t(MemoryLayout<Int32>.size))
            #endif
            lock.withLock {
                open.append(fd)
                accepted += 1
            }
            let connection = LoopbackConnection(fd: fd, server: self)
            let worker = Thread { handle(connection) }
            worker.start()
        }
    }

    var isStopped: Bool { lock.withLock { stopped } }

    /// Stops accepting, wakes every handler waiting on `stopping`, and closes every connection.
    func stop() {
        let fds: [Int32] = lock.withLock {
            stopped = true
            let fds = open
            open = []
            return fds
        }
        for _ in 0..<64 { stopping.signal() }
        for fd in fds { shutdown(fd, Int32(SHUT_RDWR)) }
        close(listener)
    }
}

enum LoopbackError: Error {
    case socket(String)
}

/// One connection to a `LoopbackServer`.
final class LoopbackConnection: @unchecked Sendable {
    private let fd: Int32
    private let server: LoopbackServer
    private var buffered = Data()

    init(fd: Int32, server: LoopbackServer) {
        self.fd = fd
        self.server = server
    }

    /// The request line and headers, and how long the body says it is; nil once the peer is gone.
    func readHead() -> (head: String, contentLength: Int)? {
        let end = Data("\r\n\r\n".utf8)
        while buffered.range(of: end) == nil {
            guard let chunk = receive(65_536) else { return nil }
            buffered.append(chunk)
        }
        let range = buffered.range(of: end)!
        let head = String(decoding: buffered[buffered.startIndex..<range.lowerBound], as: UTF8.self)
        buffered = Data(buffered[range.upperBound...])
        let length = head.split(separator: "\r\n").compactMap { line -> Int? in
            let parts = line.split(separator: ":", maxSplits: 1)
            guard parts.count == 2, parts[0].lowercased() == "content-length" else { return nil }
            return Int(parts[1].trimmingCharacters(in: .whitespaces))
        }.first ?? 0
        return (head, length)
    }

    /// Reads and drops `count` bytes of body, no faster than `rate` bytes a second when given;
    /// false once the peer is gone.
    @discardableResult
    func discard(_ count: Int, rate: Double? = nil) -> Bool {
        var left = count
        let taken = min(buffered.count, left)
        buffered.removeFirst(taken)
        left -= taken
        var read = 0
        let started = Date()
        while left > 0 {
            guard let data = receive(min(65_536, left)) else { return false }
            left -= data.count
            read += data.count
            if let rate {
                let due = Double(read) / rate - Date().timeIntervalSince(started)
                if due > 0 { Thread.sleep(forTimeInterval: due) }
            }
        }
        return true
    }

    func write(_ text: String) {
        let bytes = Array(text.utf8)
        var sent = 0
        while sent < bytes.count {
            #if canImport(Glibc)
            let n = bytes[sent...].withUnsafeBytes { Glibc.send(fd, $0.baseAddress, $0.count, Int32(MSG_NOSIGNAL)) }
            #else
            let n = bytes[sent...].withUnsafeBytes { Darwin.send(fd, $0.baseAddress, $0.count, 0) }
            #endif
            if n <= 0 { return }
            sent += n
        }
    }

    /// Holds the connection open, reading nothing, until the server stops.
    func hold() {
        server.stopping.wait()
    }

    private func receive(_ count: Int) -> Data? {
        var bytes = [UInt8](repeating: 0, count: count)
        #if canImport(Glibc)
        let n = bytes.withUnsafeMutableBytes { Glibc.recv(fd, $0.baseAddress, count, 0) }
        #else
        let n = bytes.withUnsafeMutableBytes { Darwin.recv(fd, $0.baseAddress, count, 0) }
        #endif
        guard n > 0 else { return nil }
        return Data(bytes[0..<n])
    }
}

/// An attachment's upload to its storage URL, on the transport the SDK ships against a real
/// loopback server, with the storage bounds and the client's timeout shortened: the transfer is
/// bounded wherever no bytes move and never as a whole.
final class StorageHopTests: XCTestCase {
    private let stall: Duration = .milliseconds(400)
    private let apiTimeout: Duration = .milliseconds(400)

    /// A server answering HEY's reservation, naming its own `/storage` as the upload's target,
    /// and handing that request to `storage` once its head has been read.
    private func server(
        receiveBuffer: Int32? = nil, apiAnswers: Bool = true,
        storage: @escaping @Sendable (LoopbackConnection, Int) -> Void
    ) throws -> LoopbackServer {
        let port = PortBox()
        let server = try LoopbackServer(receiveBuffer: receiveBuffer) { connection in
            while let (head, length) = connection.readHead() {
                if head.hasPrefix("POST /rails/active_storage/direct_uploads") {
                    guard connection.discard(length) else { return }
                    guard apiAnswers else {
                        connection.hold()
                        return
                    }
                    let body = #"{"signed_id":"signed-1","attachable_sgid":"sgid-1","direct_upload":{"url":"http://127.0.0.1:\#(port.value)/storage/blob?sig=x","headers":{"Content-Type":"application/octet-stream"}}}"#
                    connection.write("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: \(body.utf8.count)\r\n\r\n\(body)")
                } else if head.hasPrefix("PUT /storage/") {
                    storage(connection, length)
                    return
                } else {
                    connection.write("HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n")
                }
            }
        }
        port.value = server.port
        addTeardownBlock { server.stop() }
        return server
    }

    private func client(_ server: LoopbackServer, connect: Duration? = nil, stall: Duration? = nil, proxy: [AnyHashable: Any]? = nil) throws -> HeyClient {
        // A generous connect bound unless a test is of it, so a loaded runner cannot fail the others
        // as a slow connection.
        let bounds = StorageHopBounds(connect: connect ?? .seconds(10), stall: stall ?? self.stall)
        let transport = URLSessionTransport(timeout: apiTimeout, protocolClasses: nil, storageBounds: bounds, proxy: proxy)
        return try HeyClient(
            accessToken: "test-token",
            config: HeyConfig(baseURL: "http://127.0.0.1:\(server.port)", timeout: apiTimeout, maxRetryJitter: .zero),
            transport: transport)
    }

    private func upload(_ client: HeyClient, _ size: Int) async throws -> DirectUpload {
        try await client.attachments.upload(filename: "big.bin", content: Data(repeating: 0x61, count: size))
    }

    func testStorageThatNeverAnswersFailsAsAStallWhileAwaitingItsAnswerSentOnce() async throws {
        let storage = StorageCount()
        let server = try server { connection, length in
            storage.add()
            guard connection.discard(length) else { return }
            connection.hold()
        }
        let client = try client(server)
        let started = ContinuousClock.now
        let error = await assertThrows(HeyError.codeNetwork, try await upload(client, 1024))
        XCTAssertEqual(error?.message, "Network timeout")
        XCTAssertEqual(
            error?.hint,
            "The upload to http://127.0.0.1:\(server.port) stalled: no bytes moved for 400ms while waiting for the storage service to answer")
        XCTAssertEqual(error?.isRetryable, true, "a network error, as any other failure of the upload")
        XCTAssertLessThan(ContinuousClock.now - started, .seconds(5), "the stall bound, not the connect bound")
        XCTAssertEqual(storage.count, 1, "the upload is sent once")
    }

    func testStorageThatStopsReadingTheBodyFailsAsAStallWhileSendingTheFile() async throws {
        let storage = StorageCount()
        let server = try server(receiveBuffer: 4096) { connection, _ in
            storage.add()
            connection.hold()
        }
        let client = try client(server)
        let error = await assertThrows(HeyError.codeNetwork, try await upload(client, 16 << 20))
        XCTAssertEqual(error?.message, "Network timeout")
        XCTAssertEqual(error?.hint, "The upload to http://127.0.0.1:\(server.port) stalled: no bytes moved for 400ms while sending the file")
        XCTAssertEqual(storage.count, 1, "the upload is sent once")
    }

    func testASlowButSteadyUploadPastSeveralStallBoundsAndTheClientsTimeoutIsStored() async throws {
        let transfer = Captured()
        let server = try server(receiveBuffer: 4096) { connection, length in
            // 20 MiB read at 4 MiB a second: 5 seconds, far past the stall bound and the client's
            // timeout, and never quiet for long. Apple's URLSession reports the body taken a
            // mebibyte at a time, and some 2 MiB ahead of the wire, so a mebibyte must go, and
            // the last 2 MiB drain, well inside the stall bound.
            let started = ContinuousClock.now
            guard connection.discard(length, rate: 4 * 1_048_576) else { return }
            transfer.set(ContinuousClock.now - started)
            connection.write("HTTP/1.1 201 Created\r\nContent-Length: 0\r\n\r\n")
            connection.hold()
        }
        let stall: Duration = .milliseconds(1200)
        let client = try client(server, stall: stall)
        let upload = try await upload(client, 20 << 20)
        XCTAssertEqual(upload.signedId, "signed-1")
        // Timed at the storage service, from the request's head to its body's last byte: the
        // client's own time includes the checksum.
        let took = try XCTUnwrap(transfer.duration)
        XCTAssertGreaterThan(took, stall * 3, "the transfer outlasted several stall bounds, so none of them is a whole cap")
        XCTAssertGreaterThan(took, apiTimeout * 3, "and the client's timeout does not bound it")
    }

    func testASuccessWhoseBodyStallsIsStoredAndAnErrorWhoseBodyStallsIsTheError() async throws {
        for (code, body) in [(200, "OK"), (503, "Service Unavailable")] {
            let storage = StorageCount()
            let server = try server { connection, length in
                storage.add()
                guard connection.discard(length) else { return }
                // A type, so Apple's URLSession hands the status over rather than wait for a body
                // to sniff.
                connection.write("HTTP/1.1 \(code) \(body)\r\nContent-Type: application/xml\r\nContent-Length: 1000\r\n\r\nthe start")
                connection.hold()
            }
            let client = try client(server)
            if code == 200 {
                let upload = try await upload(client, 1024)
                XCTAssertEqual(upload.signedId, "signed-1", "the status stands: the file is stored")
            } else {
                let error = await assertThrows(HeyError.codeAPI, try await upload(client, 1024))
                XCTAssertEqual(error?.httpStatus, 503)
                // The stall is the status's hint, naming the storage service by its origin alone.
                let hint = error?.hint ?? ""
                XCTAssertTrue(hint.contains("The upload to http://127.0.0.1:\(server.port) stalled"), hint)
                XCTAssertFalse(hint.contains("/storage") || hint.contains("sig="), hint)
            }
            XCTAssertEqual(storage.count, 1, "\(code): the upload is sent once")
        }
    }

    /// A stall names the storage service by its origin — scheme, host and port — so the caller
    /// knows which far end went quiet, and nothing more of the signed URL: not its path, not its
    /// query, in any rendering of the error.
    func testAStallNamesTheStorageOriginAndNothingMoreOfItsURL() async throws {
        let server = try server { connection, length in
            guard connection.discard(length) else { return }
            connection.hold()
        }
        let client = try client(server)
        let thrown = await assertThrows(HeyError.codeNetwork, try await upload(client, 1024))
        let error = try XCTUnwrap(thrown)
        let origin = "http://127.0.0.1:\(server.port)"
        XCTAssertEqual(error.hint, "The upload to \(origin) stalled: no bytes moved for 400ms while waiting for the storage service to answer")
        let texts = [
            error.message, error.hint ?? "", String(describing: error), String(reflecting: error),
            error.localizedDescription, "\((error as NSError).userInfo)",
        ]
        for text in texts {
            XCTAssertFalse(text.contains("/storage") || text.contains("blob") || text.contains("sig="), "names only the origin: \(text)")
        }
    }

    /// The origin a stall names is the URL's scheme, host and port alone: never a userinfo, path,
    /// query or fragment, and a port only where the URL wrote one.
    func testAStallsOriginKeepsSchemeHostAndPortAlone() throws {
        let cases = [
            ("https://user:pw@storage.example.com/blobs/abc?signature=secret#frag", "https://storage.example.com"),
            ("https://storage.example.com:8443/blobs/abc?signature=secret", "https://storage.example.com:8443"),
        ]
        for (signed, origin) in cases {
            let watchdog = StorageWatchdog(bounds: .shipped, bodySize: 1, url: try XCTUnwrap(URL(string: signed)), now: .now)
            XCTAssertEqual(watchdog.origin, origin, signed)
            XCTAssertEqual(
                watchdog.timeout.hint,
                "The upload to \(origin) timed out while connecting to the storage service: no connection within 30s")
            _ = watchdog.progress(to: .sending, at: .now)
            XCTAssertEqual(watchdog.timeout.hint, "The upload to \(origin) stalled: no bytes moved for 2m while sending the file")
            XCTAssertEqual(watchdog.timeout.message, "Network timeout")
        }
    }

    func testAnAPIRequestStillTimesOutAtTheClientsTimeout() async throws {
        let server = try server(apiAnswers: false) { _, _ in }
        // Storage bounds far past the client's timeout: only that timeout can end the wait.
        let client = try client(server, connect: .seconds(60), stall: .seconds(60))
        let started = ContinuousClock.now
        let error = await assertThrows(HeyError.codeNetwork, try await upload(client, 16))
        XCTAssertEqual(error?.message, "Network error")
        XCTAssertLessThan(ContinuousClock.now - started, .seconds(10))
    }

    #if os(macOS)
    /// FoundationNetworking reads no proxy from the session's configuration (swift-corelibs-foundation
    /// 6.0, EasyHandle.swift:286, a TODO), so this runs where it does.
    func testAProxyThatNeverAnswersTheCONNECTFailsAtTheConnectBound() async throws {
        let seen = Captured()
        let proxy = try LoopbackServer { connection in
            if let (head, _) = connection.readHead() { seen.set(head) }
            connection.hold()
        }
        addTeardownBlock { proxy.stop() }
        let hey = try LoopbackServer { connection in
            while let (head, length) = connection.readHead() {
                guard connection.discard(length) else { return }
                if head.hasPrefix("POST /rails/active_storage/direct_uploads") {
                    let body = #"{"signed_id":"signed-1","attachable_sgid":"sgid-1","direct_upload":{"url":"https://storage.example.com/blob?sig=x","headers":{}}}"#
                    connection.write("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: \(body.utf8.count)\r\n\r\n\(body)")
                }
            }
        }
        addTeardownBlock { hey.stop() }
        let client = try client(
            hey, connect: .milliseconds(400), stall: .seconds(60),
            proxy: ["HTTPSEnable": 1, "HTTPSProxy": "127.0.0.1", "HTTPSPort": proxy.port])
        let started = ContinuousClock.now
        let error = await assertThrows(HeyError.codeNetwork, try await upload(client, 1024))
        XCTAssertEqual(error?.message, "Network timeout")
        XCTAssertEqual(
            error?.hint, "The upload to https://storage.example.com timed out while connecting to the storage service: no connection within 400ms")
        XCTAssertLessThan(ContinuousClock.now - started, .seconds(10), "the connect bound, not the stall bound")
        XCTAssertTrue(seen.value?.hasPrefix("CONNECT storage.example.com:443") == true, seen.value ?? "the proxy saw nothing")
    }
    #endif
}

/// The server's port, known only once it is listening, for the upload target it names.
private final class PortBox: @unchecked Sendable {
    private let lock = NSLock()
    private var port = 0
    var value: Int {
        get { lock.withLock { port } }
        set { lock.withLock { port = newValue } }
    }
}

private final class StorageCount: @unchecked Sendable {
    private let lock = NSLock()
    private var seen = 0
    var count: Int { lock.withLock { seen } }
    func add() { lock.withLock { seen += 1 } }
}

private final class Captured: @unchecked Sendable {
    private let lock = NSLock()
    private var head: String?
    private var elapsed: Duration?
    var value: String? { lock.withLock { head } }
    var duration: Duration? { lock.withLock { elapsed } }
    func set(_ text: String) { lock.withLock { head = text } }
    func set(_ duration: Duration) { lock.withLock { elapsed = duration } }
}
