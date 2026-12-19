/// How one call is sent, without a client of its own for it. Every generated operation but a
/// download takes them as its last argument, defaulting to none, which changes nothing:
///
/// ```swift
/// let status = try await client.accounts.getPaidStatus(accountId: id, requestOptions: RequestOptions(noCache: true))
/// ```
///
/// They reach every request the call makes — each attempt, the resend after a refreshed 401, and
/// each page walked on from the page it answers (``HeyClient/nextPage(_:)`` and the walks built on
/// it) — and nothing past the call. A request built by hand takes them with
/// ``HeyOperation/requestOptions(_:)``.
///
/// Each option can only take something away from how the client would send the call, never add
/// to it: no option makes the client resend a request it would not have resent, or answer from a
/// cache it would not have consulted.
public struct RequestOptions: Sendable, Equatable {
    /// Keeps the call's reads away from the response cache: nothing is looked up, no
    /// `If-None-Match` is sent from it, and nothing the call reads is stored. For a read whose ETag
    /// covers less than the body it answers, which a 304 must not answer from what the cache
    /// holds. A client without a cache is unchanged by it.
    public var noCache: Bool

    /// Sends each request of the call once on a failure the client would otherwise resend: a
    /// retryable status (429, 503 and the like) or no answer at all. A 401 that a credential
    /// refresh answered is still sent once more, since HEY did not act on it. For a write that
    /// must not go out twice even where its operation's policy would resend it.
    public var noRetry: Bool

    /// How the call's reads use the client's read-your-writes tokens (``FreshnessMode``):
    /// ``FreshnessMode/automatic`` unless set. ``FreshnessMode/require`` turns a read HEY did not
    /// confirm fresh into ``NotConfirmedError``; it never resends one. Only a GET reads it.
    public var freshness: FreshnessMode

    /// The `Idempotency-Key` the call's create goes out with, exactly as given on every attempt,
    /// neither quoted nor unquoted, in place of the one the SDK would mint. Only the POST of a
    /// modelled create carries a key. An app that queues a write mints its own key at the first
    /// send (a quoted lowercase UUIDv7) and persists it with the pending record. Refused with
    /// ``HeyError/usage(message:hint:)`` before anything is sent when it is empty, over 257
    /// characters, or holds a character outside 0x20–0x7E.
    public var idempotencyKey: String?

    public init(noCache: Bool = false, noRetry: Bool = false, freshness: FreshnessMode = .automatic, idempotencyKey: String? = nil) {
        self.noCache = noCache
        self.noRetry = noRetry
        self.freshness = freshness
        self.idempotencyKey = idempotencyKey
    }
}
