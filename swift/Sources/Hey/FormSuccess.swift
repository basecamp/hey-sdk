import Foundation

/// The one answer a hand-written form write takes as success. HEY answers a form write by
/// redirecting to the page a browser would show next, and it answers the writes it turns away the
/// same way: an account guard sends an HTML form write to the reactivation, closed-account,
/// family-reactivation, setup or suspension page before the action runs (a `.json` write gets a
/// 404 from the inactive, closed and setup guards, and a redirect from the others), and a few send a
/// refusal somewhere else (an undo that came too late goes to `/`). So a 302 or 303 proves nothing
/// on its own; only the redirect to the write's own destination does.
///
/// Every convenience over a form declares its success where it builds the request, with
/// ``HeyClient/form(_:_:success:)`` or ``HeyOperation/submitsForm(_:)``, and the client turns any
/// other answer into an API error carrying HEY's status and request id, not retryable and not
/// followed. The public ``HeyClient/form(_:_:)`` declares none, and hands back any 302 or 303.
struct FormSuccess: Sendable, Equatable {
    /// A write HEY answers with a 2xx (a `.json` path, a Turbo Stream, a 204). Any 3xx is then an
    /// error.
    let document: Bool
    /// The paths a 302 or 303 may point to, as segments.
    let destinations: [[PathSegment]]

    /// One segment of a destination: a wildcard (`*` for any one non-empty segment, `#` for a
    /// positive integer, `{hex}` for one or more lowercase hexadecimal digits) or a literal that
    /// must match exactly.
    struct PathSegment: Sendable, Equatable {
        let text: String
        let literal: Bool
    }

    /// The success of a write HEY answers with a 2xx.
    static func answersDocument() -> FormSuccess {
        FormSuccess(document: true, destinations: [])
    }

    /// The success of a write HEY answers with a 302 or 303 to one of `templates`: a `*` segment
    /// stands for any one non-empty segment, a `#` segment for a positive integer, and a `{hex}`
    /// segment for one or more lowercase hexadecimal digits (`[0-9a-f]+`, a HEY World post token). Only the
    /// path is compared: the origin is not, and neither is the query string, so a native app's
    /// notice parameters still match. A trailing slash is ignored. A template holds only the SDK's
    /// own text and integer ids; a value the caller supplied goes through
    /// ``redirectsToExactly(_:)``, so it is never read as a wildcard.
    static func redirectsTo(_ templates: String...) -> FormSuccess {
        FormSuccess(
            document: false,
            destinations: templates.map { template in
                formPathSegments(template).map { PathSegment(text: $0, literal: !wildcards.contains($0)) }
            })
    }

    /// The success of a write HEY answers with a 302 or 303 to the one path whose segments are
    /// `segments`, each matched literally.
    static func redirectsToExactly(_ segments: String...) -> FormSuccess {
        FormSuccess(document: false, destinations: [segments.map { PathSegment(text: $0, literal: true) }])
    }

    /// Whether HEY's answer, its status and the `Location` it named, is this success.
    func matches(status: Int, location: String?) -> Bool {
        if (200...299).contains(status) { return document }
        guard status == 302 || status == 303, let location, let segments = formRedirectSegments(location) else { return false }
        return destinations.contains { segmentsMatch($0, segments) }
    }

    private func segmentsMatch(_ pattern: [PathSegment], _ segments: [String]) -> Bool {
        guard pattern.count == segments.count else { return false }
        return zip(pattern, segments).allSatisfy { want, got in
            if want.literal { return got == want.text }
            if want.text == "*" { return !got.isEmpty }
            if want.text == "{hex}" { return isLowerHex(got) }
            return got.utf8.allSatisfy { (UInt8(ascii: "0")...UInt8(ascii: "9")).contains($0) } && (Int64(got) ?? 0) > 0
        }
    }
}

/// The template segments that are not literals.
private let wildcards: Set<String> = ["*", "#", "{hex}"]

/// Whether `text` is one or more lowercase hexadecimal digits, `[0-9a-f]+`.
func isLowerHex(_ text: String) -> Bool {
    !text.isEmpty && text.utf8.allSatisfy { (UInt8(ascii: "0")...UInt8(ascii: "9")).contains($0) || (UInt8(ascii: "a")...UInt8(ascii: "f")).contains($0) }
}

/// A path as segments: the slashes at either end trimmed, then split on `/`, keeping an empty
/// segment where two slashes meet.
func formPathSegments(_ path: String) -> [String] {
    var trimmed = Substring(path)
    while trimmed.hasPrefix("/") { trimmed.removeFirst() }
    while trimmed.hasSuffix("/") { trimmed.removeLast() }
    return trimmed.split(separator: "/", omittingEmptySubsequences: false).map(String.init)
}

/// The path of a redirect's `Location`, relative or absolute, as segments, decoded as the URL
/// parser decodes it, so `david%40example.com` and `david@example.com` read the same; nil when
/// there is no path to read.
func formRedirectSegments(_ location: String) -> [String]? {
    guard !location.isEmpty, let base = URL(string: "https://hey.invalid/"), let target = resolveReference(base, location),
          let components = URLComponents(url: target, resolvingAgainstBaseURL: true)
    else { return nil }
    return formPathSegments(components.path)
}

/// The error a form write answered with something other than its declared success becomes: HEY's
/// status and request id, not retryable, with the redirect's `Location` named (its path alone) so
/// a caller can tell an account guard from a refusal.
func formAnswerRefused(status: Int, headers: HTTPHeaders) -> HeyError {
    let location = headers["Location"] ?? ""
    let message = location.isEmpty
        ? "HEY answered HTTP \(status), not this write's success answer, so the write is not confirmed"
        : "HEY answered HTTP \(status) to \(redactLocation(location)), not this write's success answer, so the write is not confirmed"
    return .api(message: message, httpStatus: status, retryable: false, detail: ErrorDetail(requestId: headers["X-Request-Id"]))
}
