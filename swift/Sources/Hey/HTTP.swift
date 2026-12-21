import Foundation

/// HTTP header fields in the order they were added, looked up without regard to case, and
/// allowed to repeat a name.
public struct HTTPHeaders: Sendable, Equatable, Sequence {
    private var fields: [(name: String, value: String)]

    public init(_ fields: [(String, String)] = []) {
        self.fields = fields.map { (name: $0.0, value: $0.1) }
    }

    public static func == (lhs: HTTPHeaders, rhs: HTTPHeaders) -> Bool {
        lhs.fields.count == rhs.fields.count && zip(lhs.fields, rhs.fields).allSatisfy { $0 == $1 }
    }

    /// The first value under `name`, whatever its case.
    public subscript(name: String) -> String? {
        fields.first { $0.name.caseInsensitiveCompare(name) == .orderedSame }?.value
    }

    /// The value under `name` when exactly one field carries it, whatever its case; nil when none
    /// or several do, since repeated fields of a header meant to appear once are ambiguous.
    func single(_ name: String) -> String? {
        let values = values(for: name)
        return values.count == 1 ? values[0] : nil
    }

    /// Every value under `name`, whatever its case, in order.
    public func values(for name: String) -> [String] {
        fields.filter { $0.name.caseInsensitiveCompare(name) == .orderedSame }.map(\.value)
    }

    /// The distinct names, lowercased, in the order they first appear.
    public var names: [String] {
        var seen = Set<String>()
        return fields.map { $0.name.lowercased() }.filter { seen.insert($0).inserted }
    }

    /// Adds a value under `name`, keeping any already there.
    public mutating func add(_ name: String, _ value: String) {
        fields.append((name: name, value: value))
    }

    /// Replaces whatever is under `name` with one value.
    public mutating func set(_ name: String, _ value: String) {
        remove(name)
        add(name, value)
    }

    /// Removes every value under `name`.
    public mutating func remove(_ name: String) {
        fields.removeAll { $0.name.caseInsensitiveCompare(name) == .orderedSame }
    }

    public var isEmpty: Bool { fields.isEmpty }

    public func makeIterator() -> AnyIterator<(name: String, value: String)> {
        AnyIterator(fields.makeIterator())
    }
}

/// One request as it goes on the wire.
public struct HTTPRequest: Sendable {
    public var method: String
    public var url: URL
    public var headers: HTTPHeaders
    public var body: Data?
    /// Whether this is an attachment's upload to its storage URL, which the transport the SDK ships
    /// bounds by phase rather than by its timeout (`StorageHopBounds`). A transport of the
    /// caller's own cannot see it, and sends the upload as it sends any request.
    var storageHop = false
    /// Where the body of a success goes as it arrives, for a download: a transport that writes it
    /// here holds none of it. One that does not hands the body back as usual, and the client
    /// writes it here itself.
    public internal(set) var bodySink: BodySink?

    public init(method: String, url: URL, headers: HTTPHeaders = HTTPHeaders(), body: Data? = nil) {
        self.method = method
        self.url = url
        self.headers = headers
        self.body = body
    }
}

/// One answer as it came off the wire: the status and headers, and as much of the body as the
/// client asked to be read.
public struct HTTPResponse: Sendable {
    public var status: Int
    public var headers: HTTPHeaders
    public var body: Data
    /// The body ran past the limit it was read to, so ``body`` is not all of it.
    public var bodyExceeded: Bool
    /// What ended the body before it was all read, once the status and headers were in — a
    /// dropped connection, say. ``body`` is what arrived before it. The client raises it as the
    /// failure it always was, except for a route whose work is done once HEY answers a success
    /// (``Route/lenientSuccess``), where a 2xx cut short is read as no body.
    public var interruption: (any Error)?

    public init(
        status: Int, headers: HTTPHeaders = HTTPHeaders(), body: Data = Data(), bodyExceeded: Bool = false,
        interruption: (any Error)? = nil
    ) {
        self.status = status
        self.headers = headers
        self.body = body
        self.bodyExceeded = bodyExceeded
        self.interruption = interruption
    }
}

/// What sends a request and brings back its answer. ``URLSessionTransport`` is the one the
/// SDK ships; a test hands over one of its own.
///
/// A transport sends the request exactly as given and does not follow a redirect: the client
/// follows redirects itself, since it decides what credentials, validators and account scope a
/// hop may carry. Once the status and headers are in it asks `bodyLimit` how much of the body
/// to read: `nil` to read none of it, or a number of bytes, in which case it reads no more than
/// one byte past that and reports the overrun in ``HTTPResponse/bodyExceeded`` rather than
/// holding the rest.
public protocol Transport: Sendable {
    func send(
        _ request: HTTPRequest, bodyLimit: @escaping @Sendable (_ status: Int, _ headers: HTTPHeaders) -> Int?
    ) async throws -> HTTPResponse
}

/// Where a download's body goes as it arrives: a file, written a piece at a time.
public final class BodySink: @unchecked Sendable {
    private let lock = NSLock()
    private let handle: FileHandle
    private var count = 0
    private var handedOver = false

    init(_ handle: FileHandle) {
        self.handle = handle
    }

    /// The bytes written so far.
    public var written: Int {
        lock.lock()
        defer { lock.unlock() }
        return count
    }

    /// Whether the file has been handed any of the body: a write that fails may have taken part
    /// of its piece, so from then on a resend could write the file twice.
    public var reached: Bool {
        lock.lock()
        defer { lock.unlock() }
        return handedOver
    }

    /// Writes the next piece of the body.
    public func write(_ data: Data) throws {
        lock.lock()
        defer { lock.unlock() }
        if !data.isEmpty { handedOver = true }
        try handle.write(contentsOf: data)
        count += data.count
    }
}
