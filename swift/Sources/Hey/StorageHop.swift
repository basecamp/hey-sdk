import Foundation

/// The bounds an attachment's upload to its storage URL is held to, in place of the client's
/// timeout: the transfer is bounded wherever no bytes move and never as a whole, so a large file on
/// a slow link still goes. The transport the SDK ships keeps them (`URLSessionTransport`); a
/// transport of the caller's own sends the upload with whatever bounds it keeps.
///
/// Progress is what `URLSession` reports of the body taken. Apple's reports it a mebibyte at a
/// time and some 2 MiB ahead of the wire, so there a file of under about 2 MiB is taken at once and
/// has one stall bound for its whole transfer and the answer, and a larger one must move a
/// mebibyte within each; FoundationNetworking reports each chunk libcurl takes.
struct StorageHopBounds: Sendable {
    /// How long the hop may take to connect — the TCP connection, the TLS handshake and a proxy's
    /// CONNECT, which `URLSession` reports nothing of apart — up to the transport taking the
    /// body's first bytes.
    var connect: Duration
    /// How long the hop may go with no bytes moving once connected: none of the body taken by the
    /// transport, no answer once it is all sent, or none of the answer's body arriving.
    var stall: Duration

    static let shipped = StorageHopBounds(connect: .seconds(30), stall: .seconds(120))
}

/// How far a storage hop has got. Phases only advance: an answer can arrive before the body is
/// all sent, and the body's last bytes taken after it must not move the phase back.
enum StoragePhase: Int, Comparable, Sendable {
    case connecting, sending, awaiting, receiving

    static func < (lhs: StoragePhase, rhs: StoragePhase) -> Bool { lhs.rawValue < rhs.rawValue }

    var activity: String {
        switch self {
        case .connecting: "connecting to the storage service"
        case .sending: "sending the file"
        case .awaiting: "waiting for the storage service to answer"
        case .receiving: "reading the storage service's answer"
        }
    }
}

/// One storage hop's watchdog: when bytes last moved and the phase the hop is in. Guarded by the
/// lock of the transport that runs it.
final class StorageWatchdog: @unchecked Sendable {
    let bounds: StorageHopBounds
    let bodySize: Int
    /// What the failure names the storage service by: the hop's scheme, host and port, never its
    /// userinfo, path or query, which can carry the signature.
    let origin: String
    private(set) var phase: StoragePhase
    private var last: ContinuousClock.Instant
    /// The failure the watchdog ended the hop with, once it has.
    var fired: HeyError?
    /// The next look at the hop.
    var check: DispatchWorkItem?

    /// A hop with a body is connecting until the transport takes its first bytes. One without is
    /// waiting for its answer from the start: nothing tells its connection apart from that wait,
    /// so it has the stall bound throughout.
    init(bounds: StorageHopBounds, bodySize: Int, url: URL, now: ContinuousClock.Instant) {
        self.bounds = bounds
        self.bodySize = bodySize
        self.origin = projectedURL(url, keepPath: false)?.absoluteString ?? originDescription(url)
        self.phase = bodySize > 0 ? .connecting : .awaiting
        self.last = now
    }

    /// Bytes moved, and the phase they moved in when it is a later one. True when the hop has just
    /// connected, so its next look, timed by the connect bound, is to be timed by the stall bound.
    func progress(to next: StoragePhase?, at now: ContinuousClock.Instant) -> Bool {
        let connected = phase == .connecting && next.map { $0 > .connecting } == true
        if let next, next > phase { phase = next }
        last = now
        return connected
    }

    /// How long until the hop's bound passes with nothing moving; zero or less once it has.
    func remaining(at now: ContinuousClock.Instant) -> Duration {
        (phase == .connecting ? bounds.connect : bounds.stall) - (now - last)
    }

    /// The hop's failure as the SDK reports it: a network error, resent no more than any other
    /// network failure of the upload, naming the phase and the storage service's origin, and
    /// nothing more of the URL.
    var timeout: HeyError {
        let lapsed = phase == .connecting
            ? "timed out while \(phase.activity): no connection within \(spoken(bounds.connect))"
            : "stalled: no bytes moved for \(spoken(bounds.stall)) while \(phase.activity)"
        return .network(message: "Network timeout", retryable: true, detail: ErrorDetail(hint: "The upload to \(origin) \(lapsed)"))
    }
}

/// A bound as a message says it: whole minutes, whole seconds, or milliseconds.
private func spoken(_ duration: Duration) -> String {
    let milliseconds = duration.components.seconds * 1000 + duration.components.attoseconds / 1_000_000_000_000_000
    if milliseconds % 60_000 == 0 { return "\(milliseconds / 60_000)m" }
    if milliseconds % 1000 == 0 { return "\(milliseconds / 1000)s" }
    return "\(milliseconds)ms"
}
