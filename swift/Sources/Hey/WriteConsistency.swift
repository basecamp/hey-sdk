import Foundation

// Read-your-writes tokens and idempotency keys: docs/write-consistency.md.

// MARK: - Read-your-writes tokens

/// How one call uses the client's read-your-writes tokens (docs/write-consistency.md,
/// "Freshness mode"). Only a GET reads it; it changes nothing on any other method.
///
/// ```swift
/// let boxes = try await client.boxes.list(requestOptions: RequestOptions(freshness: .require))
/// ```
public enum FreshnessMode: String, Sendable, Equatable {
    /// The default: the client's live tokens ride on the read, and HEY's `Freshness` answer changes
    /// nothing about the call.
    case automatic
    /// The tokens ride on the read, and a success HEY did not mark `Freshness: fresh` fails with
    /// ``NotConfirmedError``. Never resent. Every page of a walk must be fresh. Against a server
    /// that sends no tokens this always fails, which is why it is opt-in.
    case require
    /// No tokens ride on the read: for a background poller that does not need its reads confirmed.
    /// Tokens are still captured from its answers.
    case omit
}

/// A read under ``FreshnessMode/require`` that HEY did not confirm reflects the client's writes.
///
/// A type of its own rather than a ``HeyError`` case, so an exhaustive `switch` over `HeyError`
/// still compiles. Never retryable: keep the write's pending state, and read again with `require`
/// while a token is live; once none is (15 s after the write), nothing can confirm it.
public struct NotConfirmedError: Error, Sendable, Equatable, LocalizedError, CustomStringConvertible {
    /// What HEY said about the read.
    public enum Freshness: String, Sendable, Equatable {
        /// What HEY read does not yet reflect every write the tokens name.
        case stale
        /// No answer: a server from before tokens, an error while it checked, no live token to
        /// send, a `Freshness` other than `fresh` or `stale`, or an answer from somewhere other
        /// than HEY's origin.
        case unknown
    }

    /// What HEY said: `stale` or `unknown`.
    public let freshness: Freshness
    /// The response's HTTP status: a 2xx, 200 for a 304 the cache answered, or a status the
    /// operation answers as empty, such as `GetOngoingTimeTrack`'s 404.
    public let httpStatus: Int

    public init(freshness: Freshness, httpStatus: Int) {
        self.freshness = freshness
        self.httpStatus = httpStatus
    }

    /// The error's code: `api_error`, as every HEY SDK names it.
    public var code: String { HeyError.codeAPI }

    /// Never: a resend is only a read again, and that is the caller's call.
    public var isRetryable: Bool { false }

    /// Exit code for command-line tools: 7, `api_error`'s.
    public var exitCode: Int { HeyError.exitCode(for: code) }

    public var description: String {
        "the read was not confirmed fresh (Freshness: \(freshness.rawValue), HTTP \(httpStatus))"
    }

    public var errorDescription: String? { description }
}

/// A client's read-your-writes tokens: what its writes earned, sent back on its reads so HEY
/// answers them from data that reflects those writes. One per client, shared by every client
/// derived from it; in memory only, and safe from any task or thread.
///
/// The SDK fills and reads it on its own. The handle is for traffic the SDK does not send: an
/// app's own networking, a web view handed a token, a command-line tool carrying one across
/// processes.
public final class FreshAfterJar: Sendable {
    /// How long a token stays live after it arrives.
    static let ttl: Duration = .seconds(15)
    /// The most tokens held, and sent.
    static let maxTokens = 4
    /// The longest token captured.
    static let maxTokenLength = 512
    /// The longest request `Fresh-After` sent.
    static let maxHeaderBytes = 2_048

    private struct Entry {
        let token: String
        let receivedAt: Duration
    }

    private struct State {
        /// The held entries, in the order they were received.
        var entries: [Entry] = []
    }

    private let state = Locked(State())
    private let clock: @Sendable () -> Duration

    init(clock: @escaping @Sendable () -> Duration) {
        self.clock = clock
    }

    /// The live tokens, oldest first.
    public func tokens() -> [String] {
        // The clock is read under the lock, as `add` reads it, so no entry is ever newer than the
        // `now` it is pruned against.
        state.withLock { state in
            Self.pruneExpired(&state, clock())
            return state.entries.map(\.token)
        }
    }

    /// Adds a token received outside the SDK, as if it arrived now.
    ///
    /// - Throws: ``HeyError/usage(message:hint:)`` for a value outside the token grammar: 1 to 512
    ///   characters of `A-Z a-z 0-9 . _ -`.
    public func absorb(_ token: String) throws {
        guard Self.isToken(token) else {
            throw HeyError.usage(
                message: "not a Fresh-After token: 1 to \(Self.maxTokenLength) characters of A-Z, a-z, 0-9, '.', '_' or '-'")
        }
        add(token)
    }

    /// Drops every token.
    public func clear() {
        state.withLock { $0.entries.removeAll() }
    }

    // MARK: SDK internals

    /// The request `Fresh-After`: the live tokens, oldest first, joined by `", "`, the oldest left off
    /// until it fits in 2,048 bytes. Nil with no live token.
    func requestHeader() -> String? {
        var live = tokens()
        while !live.isEmpty {
            let joined = live.joined(separator: ", ")
            if joined.utf8.count <= Self.maxHeaderBytes { return joined }
            live.removeFirst()
        }
        return nil
    }

    /// Captures a response's `Fresh-After` when its whole value is one token.
    func capture(_ value: String?) {
        guard let value, Self.isToken(value) else { return }
        add(value)
    }

    /// The capture rule: drop any equal token, add it as the newest, and keep the newest four. A
    /// newer token never replaces an older one: a token names only the writes its minting primary
    /// had made, so after a failover it need not cover a write an older token names.
    private func add(_ token: String) {
        state.withLock { state in
            state.entries.removeAll { $0.token == token }
            state.entries.append(Entry(token: token, receivedAt: clock()))
            while state.entries.count > Self.maxTokens { state.entries.removeFirst() }
        }
    }

    private static func pruneExpired(_ state: inout State, _ now: Duration) {
        // Only an entry 15 s old or more goes: one dated after `now` is never dropped.
        state.entries.removeAll { $0.receivedAt + ttl <= now }
    }

    /// One whole token: 1 to 512 characters of `[A-Za-z0-9._-]`.
    static func isToken(_ value: String) -> Bool {
        let scalars = value.unicodeScalars
        guard (1...maxTokenLength).contains(scalars.count) else { return false }
        return scalars.allSatisfy { scalar in
            switch scalar {
            case "a"..."z", "A"..."Z", "0"..."9", ".", "_", "-": true
            default: false
            }
        }
    }
}

// MARK: - Idempotency keys

/// A create whose outcome HEY could not tell: an earlier attempt under the same `Idempotency-Key`
/// may or may not have created it. HEY answered 409 `idempotency_outcome_unknown` or
/// `idempotency_unreplayable`, or 410 `idempotency_key_expired`.
///
/// A type of its own rather than a ``HeyError`` case, so an exhaustive `switch` over `HeyError`
/// still compiles. Never retryable: check whether the create happened, or send it again under
/// ``idempotencyKey``, which a server that still holds the key answers with what it created.
public struct OutcomeUnknownError: Error, Sendable, Equatable, LocalizedError, CustomStringConvertible {
    /// The `Idempotency-Key` the request sent, exactly as sent.
    public let idempotencyKey: String
    /// The refusal's HTTP status: 409 or 410.
    public let httpStatus: Int
    /// HEY's message, or a default.
    public let message: String
    /// The response's `X-Request-Id`, when it had one.
    public let requestId: String?

    public init(idempotencyKey: String, httpStatus: Int, message: String? = nil, requestId: String? = nil) {
        self.idempotencyKey = idempotencyKey
        self.httpStatus = httpStatus
        self.message = message ?? "the create may or may not have happened"
        self.requestId = requestId
    }

    /// The error's code: `api_error`, as every HEY SDK names it.
    public var code: String { HeyError.codeAPI }

    /// Never: a blind resend may create twice.
    public var isRetryable: Bool { false }

    /// Exit code for command-line tools: 7, `api_error`'s.
    public var exitCode: Int { HeyError.exitCode(for: code) }

    /// What to do about it.
    public var hint: String { "Check whether it happened, or send it again under the same Idempotency-Key" }

    public var description: String { "\(message) (HTTP \(httpStatus), Idempotency-Key \(idempotencyKey))" }

    public var errorDescription: String? { description }
}

/// What a client knows about its API origin's handling of `Idempotency-Key`: unknown until a
/// response says, for the client's lifetime, shared by every client derived from it.
final class IdempotencySupport: Sendable {
    enum State: Sendable, Equatable {
        case unknown, honoured, notHonoured
    }

    private let current = Locked(State.unknown)

    var state: State { current.withLock { $0 } }

    /// Reads one API-origin response: `Idempotency-Key-Honored: ?1`, at any status, makes the
    /// origin honoured; a 2xx without it makes it not honoured. Nothing else changes it.
    func observe(status: Int, honored: String?) {
        if honored?.trimmingCharacters(in: .whitespaces) == "?1" {
            current.withLock { $0 = .honoured }
        } else if (200...299).contains(status) {
            current.withLock { $0 = .notHonoured }
        }
    }
}

/// The `Idempotency-Key` field (draft-ietf-httpapi-idempotency-key-header).
enum IdempotencyKey {
    static let header = "Idempotency-Key"
    static let honoredHeader = "Idempotency-Key-Honored"

    /// A new key: a lowercase version 7 UUID (RFC 9562) as a structured-field string, between
    /// double quotes. Its first 48 bits are `now` in Unix milliseconds; then the version, 12 random
    /// bits, the variant and 62 more random bits, all from `random`.
    static func mint(now: Date = Date(), random: (inout [UInt8]) -> Void = fillRandom) -> String {
        var bytes = [UInt8](repeating: 0, count: 16)
        var rest = [UInt8](repeating: 0, count: 10)
        random(&rest)
        bytes.replaceSubrange(6..<16, with: rest)
        var ms = UInt64(max(0, (now.timeIntervalSince1970 * 1000).rounded(.down)))
        for i in stride(from: 5, through: 0, by: -1) {
            bytes[i] = UInt8(truncatingIfNeeded: ms)
            ms >>= 8
        }
        bytes[6] = bytes[6] & 0x0F | 0x70
        bytes[8] = bytes[8] & 0x3F | 0x80
        let digits = Array("0123456789abcdef")
        var hex = ""
        for (i, byte) in bytes.enumerated() {
            if [4, 6, 8, 10].contains(i) { hex.append("-") }
            hex.append(digits[Int(byte >> 4)])
            hex.append(digits[Int(byte & 0x0F)])
        }
        return "\"\(hex)\""
    }

    /// The system's cryptographically secure generator.
    static func fillRandom(_ bytes: inout [UInt8]) {
        var generator = SystemRandomNumberGenerator()
        for i in bytes.indices { bytes[i] = generator.next() }
    }

    /// The longest caller key sent: 255 characters between a pair of quotes.
    static let maxCallerKeyLength = 257

    /// Refuses, before anything is sent, a caller key no header can carry as a key: empty, over 257
    /// characters, or holding a character outside 0x20–0x7E. Anything else is sent as given, never
    /// quoted or unquoted.
    static func validate(_ key: String) throws {
        let scalars = key.unicodeScalars
        guard (1...maxCallerKeyLength).contains(scalars.count), scalars.allSatisfy({ (0x20...0x7E).contains($0.value) }) else {
            throw HeyError.usage(message: "Idempotency-Key must be 1 to \(maxCallerKeyLength) printable ASCII characters (0x20-0x7E)")
        }
    }

    // The refusal codes a server that honours keys answers with.
    static let inProgress = "idempotency_in_progress"
    static let outcomeUnknown = "idempotency_outcome_unknown"
    static let unreplayable = "idempotency_unreplayable"
    static let keyExpired = "idempotency_key_expired"
    static let unsupported = "idempotency_unsupported"

    /// The top-level `code` string of an error body, or nil.
    static func errorCode(_ body: Data) -> String? {
        guard !body.isEmpty, let object = (try? JSONSerialization.jsonObject(with: body)) as? [String: Any] else { return nil }
        return object["code"] as? String
    }

    /// The outcome-unknown error a keyed POST's refusal maps to, or nil for any other answer.
    static func outcomeUnknown(status: Int, headers: HTTPHeaders, body: Data, key: String) -> OutcomeUnknownError? {
        switch (status, errorCode(body)) {
        case (409, outcomeUnknown?), (409, unreplayable?), (410, keyExpired?):
            return OutcomeUnknownError(
                idempotencyKey: key, httpStatus: status, message: HeyError.serverMessage(body),
                requestId: headers["X-Request-Id"])
        default:
            return nil
        }
    }

    /// Whether a transport failure may have lost an answer to a request that was sent: a failure
    /// to connect at all sent nothing, and a cancellation is the caller's.
    static func isAmbiguous(_ error: any Error) -> Bool {
        if isCancellation(error) { return false }
        if let urlError = error as? URLError { return !notSentCodes.contains(urlError.code) }
        return true
    }

    /// `URLSession`'s failures before any byte of the request left.
    private static let notSentCodes: Set<URLError.Code> = [
        .cannotFindHost, .dnsLookupFailed, .cannotConnectToHost, .notConnectedToInternet,
    ]
}

/// The key one call's keyed POST goes out with, and whether the SDK minted it.
struct CallKey: Sendable {
    var value: String
    var minted: Bool
}

/// What one create's call has sent (docs/write-consistency.md, "The key on other errors"):
/// whether a request for it has gone out, and the key the last one carried. A value the call
/// owns across every attempt and the keyless resend, so no resend resets it and no other call
/// shares it. Written only as each request is handed to the transport, and when the server
/// refuses the key and the create is resent without it.
struct CreateRecord: Sendable {
    /// A request for the create has been handed to the transport.
    private(set) var wentOut = false
    /// The key the last request carried, nil once the server refused it. HEY's own refusals that
    /// name the key (``OutcomeUnknownError``) take it from here.
    private(set) var key: String?

    /// A request is handed to the transport under `key`.
    mutating func record(key: String?) {
        wentOut = true
        self.key = key
    }

    /// The server refused the key: the create is resent without it.
    mutating func dropKey() {
        key = nil
    }

    /// The error the create's call ends with, decided here alone. Before anything went out it is
    /// left as it is. Once a request has gone out, a network error is not retryable, whether or not
    /// the key was refused: the create may have happened, and a blind resend duplicates it on a
    /// server that does not honour keys. Anything that is not a ``HeyError`` — the caller's own
    /// cancellation, a provider's error of its own — passes as it is.
    ///
    /// ``HeyError`` is a closed enum and carries no key; a caller that needs it passes its own
    /// (``RequestOptions/idempotencyKey``).
    func decided(_ error: any Error) -> any Error {
        guard wentOut, !isCancellation(error), let failure = error as? HeyError else { return error }
        return failure.notRetryable()
    }
}

extension HeyError {
    /// A copy of a retryable network error that is not retryable; any other error as it is. A
    /// ``HeyError`` is a value, so the error a transport or provider handed back is never changed.
    func notRetryable() -> HeyError {
        guard case let .network(message, true, detail) = self else { return self }
        return .network(message: message, retryable: false, detail: detail)
    }
}
