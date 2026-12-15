import Foundation

/// Parses an absolute URL: a scheme, `://`, and a host. Nil — fail closed — for anything
/// malformed or relative, so a guard never reads a host the transport would not dial.
func parseAbsoluteURL(_ string: String) -> URL? {
    guard let components = URLComponents(string: string),
          let scheme = components.scheme, !scheme.isEmpty,
          let host = components.host, !host.isEmpty,
          string.lowercased().hasPrefix("\(scheme.lowercased())://"),
          let url = components.url
    else { return nil }
    return url
}

/// A URL reference HEY sent — a `Location`, a `Link` target — resolved against the URL it came
/// in, as RFC 3986 resolves one. An absolute reference stands on its own; a relative one is
/// resolved against the base's path, and never takes the query the request went out with, so
/// that never rides along to where the answer points. A reference that names nothing — empty,
/// blank — is nil, as is one that will not parse: a redirect to nowhere is not followed.
func resolveReference(_ base: URL, _ reference: String) -> URL? {
    let trimmed = reference.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !trimmed.isEmpty else { return nil }
    if let absolute = parseAbsoluteURL(trimmed) { return absolute }
    guard var components = URLComponents(url: base, resolvingAgainstBaseURL: true) else { return nil }
    components.percentEncodedQuery = nil
    components.percentEncodedFragment = nil
    if trimmed.hasPrefix("?") || trimmed.hasPrefix("#") {
        // RFC 3986 keeps the base's path in front of a reference that starts at the query or
        // the fragment.
        guard let stripped = components.string, let url = URL(string: stripped + trimmed) else { return nil }
        return url
    }
    guard let stripped = components.url,
          let resolved = URL(string: trimmed, relativeTo: stripped)?.absoluteURL,
          resolved.host != nil
    else { return nil }
    return resolved
}

/// Whether a hop from `from` to `to` leaves https for plain http, which a redirect never may.
func isDowngrade(_ from: URL, _ to: URL) -> Bool {
    from.scheme?.lowercased() == "https" && to.scheme?.lowercased() == "http"
}

/// Whether a URL carries a userinfo, an empty one (`https://@host`, `https://:@host`) included. A
/// redirect to one is never followed: the transport would offer it as credentials, and every hook
/// and log that renders the URL would print it.
func carriesUserinfo(_ url: URL) -> Bool {
    if url.user != nil || url.password != nil { return true }
    guard let components = URLComponents(url: url, resolvingAgainstBaseURL: true) else { return false }
    return components.percentEncodedUser != nil || components.percentEncodedPassword != nil
}

/// Whether a host is this machine: `localhost`, a `.localhost` name, or a loopback address.
func isLocalhostHost(_ host: String) -> Bool {
    var lowered = host.lowercased()
    if lowered.hasPrefix("["), lowered.hasSuffix("]") { lowered = String(lowered.dropFirst().dropLast()) }
    return lowered == "localhost" || lowered == "127.0.0.1" || lowered == "::1" || lowered.hasSuffix(".localhost")
}

/// The port a URL goes to, its scheme's default when it names none.
func effectivePort(_ url: URL) -> Int? {
    if let port = url.port { return port }
    switch url.scheme?.lowercased() {
    case "https": return 443
    case "http": return 80
    default: return nil
    }
}

/// Whether two URLs share a scheme, host and port, a default port equal to its explicit form.
func isSameOrigin(_ a: URL, _ b: URL) -> Bool {
    (a.scheme ?? "").lowercased() == (b.scheme ?? "").lowercased()
        && (a.host ?? "").lowercased() == (b.host ?? "").lowercased()
        && effectivePort(a) == effectivePort(b)
}

/// An origin as an error may name it: scheme and host.
func originDescription(_ url: URL) -> String {
    "\(url.scheme ?? "")://\(url.host ?? "")"
}

/// Refuses an endpoint that would carry credentials over plain HTTP, unless it is on this
/// machine.
func requireSecureEndpoint(_ url: URL) throws {
    let scheme = (url.scheme ?? "").lowercased()
    if scheme == "https" || (scheme == "http" && isLocalhostHost(url.host ?? "")) { return }
    throw HeyError.usage(message: "\(originDescription(url)) must use HTTPS")
}

/// A URL in prose: scheme, an optional userinfo, a host (an IPv6 one in brackets) with its
/// port, and then everything up to whitespace or a quote. A comma or a bracket is legal in a
/// query, so a secret could sit past one; the whole token goes rather than the part before some
/// punctuation, at the cost of a trailing comma or bracket the prose meant.
private let urlInText = try! NSRegularExpression(
    pattern: #"([a-zA-Z][a-zA-Z0-9+.-]*://)(?:[^/?#\s"'<>@]*@)?(\[[^\]\s]*\](?::\d+)?|[^/?#\s"'<>]+)[^\s"'<>]*"#)

/// The text with every URL in it cut back to its origin: a path or a query carries a signed
/// credential, and a userinfo a password.
func redactURLs(_ text: String) -> String {
    let range = NSRange(text.startIndex..., in: text)
    return urlInText.stringByReplacingMatches(in: text, range: range, withTemplate: "$1$2")
}

// Foundation's `NSURLErrorFailingURLStringErrorKey`, spelled out: Linux's Foundation deprecates the
// constant, and a transport may still set that key alone.
private let failingURLStringKey = "NSErrorFailingURLStringKey"

/// A transport failure rebuilt from parts the SDK chooses. `URLError` carries the URL it failed on
/// in its `userInfo` — the failing URL, its string twin, and whatever description the transport
/// wrote around it — and every rendering of the error prints all of it, query included: on an
/// upload, the storage service's signed URL. The rebuilt error keeps the code alone, so a
/// cancellation or a timeout classifies as it did, and names the failing URL by its origin and
/// path when it is `requested` — a URL the SDK built for HEY, on `apiOrigin` with no userinfo,
/// whose path is HEY's own and whose token rides in the header — and by its origin alone
/// anywhere else: a hop, a storage URL on any host, the API's included, since a storage service
/// can sign the path as readily as the query. Never its query, userinfo or fragment. Any other
/// error passes through.
func projectedTransportError(_ error: any Error, apiOrigin: URL, requested: URL?) -> any Error {
    guard let urlError = error as? URLError else { return error }
    var userInfo: [String: Any] = [:]
    let failing = urlError.failingURL
        ?? (urlError.userInfo[failingURLStringKey] as? String).flatMap(parseAbsoluteURL)
    if let failing {
        let built = requested.map { isSameOrigin(failing, $0) && failing.path == $0.path } ?? false
        let onAPI = built && isSameOrigin(failing, apiOrigin) && failing.user == nil && failing.password == nil
        if let projected = projectedURL(failing, keepPath: onAPI) {
            userInfo[NSURLErrorFailingURLErrorKey] = projected
            userInfo[failingURLStringKey] = projected.absoluteString
        }
    }
    return URLError(urlError.code, userInfo: userInfo)
}

/// A rebuilt transport failure as a hint reads it: its code and the URL it names, spelled out
/// rather than left to Foundation's description of it, which names the URL on some releases and
/// not on others.
func transportFailureText(_ error: URLError) -> String {
    let named = (error.userInfo[NSURLErrorFailingURLErrorKey] as? URL)?.absoluteString
        ?? error.userInfo[failingURLStringKey] as? String
    return named.map { "URLError \(error.code.rawValue) at \($0)" } ?? "URLError \(error.code.rawValue)"
}

/// A URL cut back to its scheme, host and port, and its path when `keepPath`: never its userinfo,
/// query or fragment.
func projectedURL(_ url: URL, keepPath: Bool) -> URL? {
    guard var components = URLComponents(url: url, resolvingAgainstBaseURL: false) else { return nil }
    components.user = nil
    components.password = nil
    components.query = nil
    components.fragment = nil
    if !keepPath { components.path = "" }
    return components.url
}

/// A `Location` as an error may name it: the path alone, with no userinfo, query or fragment,
/// since a signed query is what a redirect target is likeliest to carry.
func redactLocation(_ location: String) -> String {
    if let absolute = parseAbsoluteURL(location) {
        return "\(absolute.scheme ?? "")://\(absolute.host ?? "")\(absolute.path)"
    }
    // A network-path reference carries an authority, and so can carry a userinfo, without a scheme.
    if location.hasPrefix("//") {
        if let parsed = parseAbsoluteURL("https:\(location)") { return "//\(parsed.host ?? "")\(parsed.path)" }
        return "//"
    }
    return String(location.split(separator: "?", maxSplits: 1, omittingEmptySubsequences: false)[0]
        .split(separator: "#", maxSplits: 1, omittingEmptySubsequences: false)[0])
}

private let sensitiveHeaders: Set<String> = ["authorization", "proxy-authorization", "cookie", "set-cookie", "x-csrf-token"]

/// The headers that describe a request's body without saying so in their name: what RFC 9110
/// has a client drop, along with every `Content-*` header, when a redirect turns the request
/// into a GET, since they would describe a body that is no longer sent.
private let bodyHeaders: Set<String> = ["digest", "repr-digest", "last-modified"]

/// Whether a header describes the body a request carries, and so goes with it when a hop drops
/// the body: any `Content-*` header — the type, the length, the checksum storage wanted, the
/// disposition HEY named — and the few that describe it under another name.
func isContentHeader(_ name: String) -> Bool {
    let lowered = name.lowercased()
    return lowered.hasPrefix("content-") || bodyHeaders.contains(lowered)
}

/// Whether a header goes on a hop once the redirect chain has left the origin it started on: the
/// `User-Agent` and the `Accept`, and the `Content-Type` when the hop carries the body. Nothing
/// else does, so a credential under any name stays behind (basecamp-sdk#1270's allowlist).
func isHeaderKeptOffOrigin(_ name: String, carriesBody: Bool) -> Bool {
    switch name.lowercased() {
    case "user-agent", "accept": return true
    case "content-type": return carriesBody
    default: return false
    }
}

/// Whether a header carries credentials and must never be logged or kept in the cache.
func isSensitiveHeader(_ name: String) -> Bool {
    sensitiveHeaders.contains(name.lowercased())
}
