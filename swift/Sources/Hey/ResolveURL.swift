// URL resolution (docs/url-resolution.md).
//
// resolveURL answers one question about a HEY URL from outside the program (a tapped link, a
// notification's target, an app_url): which modeled read does it address? It is offline and never
// guesses. The paths it knows come from the generated route table (ResourceRoutes.swift, emitted
// from the spec's @heyResourceRoute traits); this file is only the matching algorithm, read over
// the string's UTF-8 bytes with no URL library. It sends nothing, reads nothing and calls no hook.

import Foundation

/// What a URL turned out to be: the result of ``HeyClient/resolveURL(_:origins:)``.
public enum ResolvedURL: Sendable, Equatable {
    /// The URL addresses a modeled read.
    case resource(ResourceRef)
    /// This client's HEY, but no modeled read.
    case unrecognized
    /// Not one of this client's HEY origins.
    case foreign
    /// Not a URL the resolver will read.
    case invalid
}

/// A modeled read and the ids it takes. It is the address the URL spells, not a promise that the
/// record exists: the read finds out.
public struct ResourceRef: Sendable, Equatable {
    /// The resource the URL addresses.
    public let kind: ResourceKind
    /// The generated operation id, e.g. `GetTopic`.
    public let operation: String
    /// The operation's path labels, in the operation's order, named as the operation names them.
    public let params: [ResourceParam]
    /// The entry the page was opened scrolled to (`#__entry_<id>`): an unverified focus id of
    /// unknown kind. Nil when the URL has none.
    public let anchor: Int?

    public init(kind: ResourceKind, operation: String, params: [ResourceParam], anchor: Int? = nil) {
        self.kind = kind
        self.operation = operation
        self.params = params
        self.anchor = anchor
    }

    /// The integer label `name`, or nil when the reference has no such id.
    public func id(_ name: String) -> Int? {
        for param in params where param.name == name {
            if case let .id(value) = param.value { return value }
        }
        return nil
    }

    /// The date label `name` (YYYY-MM-DD), or nil when the reference has no such date.
    public func date(_ name: String) -> String? {
        for param in params where param.name == name {
            if case let .date(value) = param.value { return value }
        }
        return nil
    }
}

/// One label of a ``ResourceRef``.
public struct ResourceParam: Sendable, Equatable {
    /// The label's name, as the operation names it.
    public let name: String
    /// The label's value.
    public let value: ResourceParamValue

    public init(name: String, value: ResourceParamValue) {
        self.name = name
        self.value = value
    }
}

/// A label's value: an integer id, or for a calendar read's day, week or year a date written
/// YYYY-MM-DD.
public enum ResourceParamValue: Sendable, Equatable {
    case id(Int)
    case date(String)
}

extension HeyClient {
    /// Resolves `url` to the modeled read it addresses, by docs/url-resolution.md's algorithm.
    /// Pure and synchronous: it sends nothing.
    ///
    /// A URL counts as this client's HEY when its origin is the base URL's or one of `origins`:
    /// a staging or local HEY's, say. Each origin must be a scheme and an authority with no path,
    /// and use https unless its host is `localhost`, `127.0.0.1` or under `.localhost`.
    ///
    /// ```swift
    /// if case let .resource(ref) = try client.resolveURL(link), ref.kind == .topic,
    ///    let topicId = ref.id("topicId") {
    ///     let topic = try await client.topics.get(topicId: topicId)
    /// }
    /// ```
    ///
    /// - Throws: `HeyError.usage` for a malformed origin. Every URL, however malformed, is an
    ///   outcome rather than an error.
    public func resolveURL(_ url: String, origins: [String] = []) throws -> ResolvedURL {
        // The base URL as configured and as the client parsed it: both name this client's origin.
        resolveRawURL(Array(url.utf8), try acceptedResolverOrigins([config.baseURL, baseURL.absoluteString], origins))
    }
}

/// acceptedOrigins: the base URL's origin and the caller's origins, each validated.
func acceptedResolverOrigins(_ bases: [String], _ extra: [String]) throws -> Set<String> {
    var accepted = Set<String>()
    for baseURL in bases {
        if let base = splitResolverAuthority(Array(baseURL.utf8)) {
            accepted.insert(resolverOriginKey(base))
        }
    }
    for raw in extra {
        let bytes = Array(raw.utf8)
        guard let origin = splitResolverAuthority(bytes),
              origin.rest.isEmpty || origin.rest == [UInt8(ascii: "/")],
              !hasResolverForbiddenByte(bytes)
        else {
            throw HeyError.usage(message: "resolver origin refused: it is not a scheme and authority with no path")
        }
        guard origin.scheme == "https" || isResolverLocalHost(origin.host) else {
            throw HeyError.usage(message: "resolver origin refused: plain http is allowed only for localhost")
        }
        accepted.insert(resolverOriginKey(origin))
    }
    return accepted
}

private struct ResolverAuthority {
    /// "https" or "http".
    let scheme: String
    /// The host as written.
    let host: [UInt8]
    /// The port's digits as written, empty when there is none.
    let port: [UInt8]
    /// What follows the authority: empty, or starting with `/`, `?` or `#`.
    let rest: [UInt8]
}

private func asciiLower(_ b: UInt8) -> UInt8 {
    b >= UInt8(ascii: "A") && b <= UInt8(ascii: "Z") ? b + 32 : b
}

private func asciiLower(_ s: some Sequence<UInt8>) -> [UInt8] {
    s.map { asciiLower($0) }
}

private func isDigit(_ b: UInt8) -> Bool {
    b >= UInt8(ascii: "0") && b <= UInt8(ascii: "9")
}

private func isHex(_ b: UInt8) -> Bool {
    isDigit(b) || (b >= UInt8(ascii: "a") && b <= UInt8(ascii: "f")) || (b >= UInt8(ascii: "A") && b <= UInt8(ascii: "F"))
}

private func allDigits(_ s: some Collection<UInt8>) -> Bool {
    s.allSatisfy(isDigit)
}

/// The value of a run of ASCII digits short enough not to overflow.
private func digitValue(_ s: some Collection<UInt8>) -> Int {
    s.reduce(0) { $0 * 10 + Int($1 - UInt8(ascii: "0")) }
}

private func hasPrefix(_ s: some Collection<UInt8>, _ prefix: String) -> Bool {
    s.count >= prefix.utf8.count && s.prefix(prefix.utf8.count).elementsEqual(prefix.utf8)
}

private func hasSuffix(_ s: some Collection<UInt8>, _ suffix: String) -> Bool {
    s.count >= suffix.utf8.count && s.suffix(suffix.utf8.count).elementsEqual(suffix.utf8)
}

/// Whether `needle` occurs in `s`.
private func contains(_ s: [UInt8], _ needle: String) -> Bool {
    let n = Array(needle.utf8)
    guard s.count >= n.count else { return false }
    for start in 0...(s.count - n.count) where s[start..<(start + n.count)].elementsEqual(n) {
        return true
    }
    return false
}

private func hasResolverForbiddenByte(_ s: [UInt8]) -> Bool {
    s.contains { $0 <= 0x20 || $0 >= 0x7f || $0 == UInt8(ascii: "\\") }
}

/// A host plain http may reach: localhost, 127.0.0.1, or a name under .localhost.
private func isResolverLocalHost(_ host: [UInt8]) -> Bool {
    let lower = asciiLower(host)
    return lower.elementsEqual("localhost".utf8) || lower.elementsEqual("127.0.0.1".utf8) || hasSuffix(lower, ".localhost")
}

/// An origin with its scheme and host lowercased and its port always written.
private func resolverOriginKey(_ origin: ResolverAuthority) -> String {
    let port = origin.port.isEmpty ? (origin.scheme == "https" ? 443 : 80) : digitValue(origin.port)
    return origin.scheme + "://" + String(decoding: asciiLower(origin.host), as: UTF8.self) + ":" + String(port)
}

/// Step 1b: the lowercased scheme, the host and optional port of a string as written, and what
/// follows the authority.
private func splitResolverAuthority(_ s: [UInt8]) -> ResolverAuthority? {
    let lower = asciiLower(s)
    let scheme: String
    let afterScheme: ArraySlice<UInt8>
    if hasPrefix(lower, "https://") {
        scheme = "https"
        afterScheme = s[8...]
    } else if hasPrefix(lower, "http://") {
        scheme = "http"
        afterScheme = s[7...]
    } else {
        return nil
    }
    let end = afterScheme.firstIndex { $0 == UInt8(ascii: "/") || $0 == UInt8(ascii: "?") || $0 == UInt8(ascii: "#") }
        ?? afterScheme.endIndex
    let authority = afterScheme[afterScheme.startIndex..<end]
    var host = authority
    var port = ArraySlice<UInt8>()
    if let colon = authority.firstIndex(of: UInt8(ascii: ":")) {
        host = authority[authority.startIndex..<colon]
        port = authority[(colon + 1)...]
        guard validResolverPort(port) else { return nil }
    }
    guard validResolverHost(host) else { return nil }
    return ResolverAuthority(scheme: scheme, host: Array(host), port: Array(port), rest: Array(afterScheme[end...]))
}

private func validResolverPort(_ p: ArraySlice<UInt8>) -> Bool {
    guard !p.isEmpty, p.count <= 5, allDigits(p) else { return false }
    let n = digitValue(p)
    return n >= 1 && n <= 65535
}

private func validResolverHost(_ h: ArraySlice<UInt8>) -> Bool {
    guard !h.isEmpty else { return false }
    for label in h.split(separator: UInt8(ascii: "."), omittingEmptySubsequences: false) {
        guard let first = label.first, let last = label.last,
              first != UInt8(ascii: "-"), last != UInt8(ascii: "-")
        else { return false }
        for c in label {
            let lower = asciiLower(c)
            guard (lower >= UInt8(ascii: "a") && lower <= UInt8(ascii: "z")) || isDigit(c) || c == UInt8(ascii: "-") else {
                return false
            }
        }
    }
    return true
}

/// Steps 1 to 7.
private func resolveRawURL(_ raw: [UInt8], _ accepted: Set<String>) -> ResolvedURL {
    // Step 1.
    guard !hasResolverForbiddenByte(raw), let origin = splitResolverAuthority(raw) else { return .invalid }
    var path = origin.rest[...]
    var fragment = ArraySlice<UInt8>()
    if let hash = path.firstIndex(of: UInt8(ascii: "#")) {
        fragment = path[(hash + 1)...]
        path = path[path.startIndex..<hash]
    }
    if let question = path.firstIndex(of: UInt8(ascii: "?")) {
        path = path[path.startIndex..<question]
    }
    var i = path.startIndex
    while i < path.endIndex {
        if path[i] == UInt8(ascii: "%"), i + 2 >= path.endIndex || !isHex(path[i + 1]) || !isHex(path[i + 2]) {
            return .invalid
        }
        i += 1
    }

    // Step 2.
    guard accepted.contains(resolverOriginKey(origin)) else { return .foreign }

    // Step 3.
    var segments: [[UInt8]] = []
    if !path.isEmpty && !path.elementsEqual("/".utf8) {
        if path.last == UInt8(ascii: "/") { path = path.dropLast() }
        segments = path.dropFirst().split(separator: UInt8(ascii: "/"), omittingEmptySubsequences: false).map { Array($0) }
        for segment in segments {
            let lower = asciiLower(segment)
            if segment.isEmpty || isDotSegment(lower) || contains(lower, "%2f") || contains(lower, "%5c") {
                return .invalid
            }
        }
    }

    // Step 4.
    if let last = segments.last, hasSuffix(last, ".json") {
        let stem = Array(last.dropLast(5))
        if stem.isEmpty { return .unrecognized }
        segments[segments.count - 1] = stem
    }

    // Step 5.
    for route in resourceRoutes {
        for pattern in route.paths {
            guard let params = matchResourcePath(pattern, segments, route.labels) else { continue }
            // Step 6.
            let anchor = hasPrefix(fragment, "__entry_") ? parseResolvedID(fragment.dropFirst(8)) : nil
            return .resource(ResourceRef(kind: route.kind, operation: route.operation, params: params, anchor: anchor))
        }
    }
    // Step 7.
    return .unrecognized
}

/// A segment that is `.` or `..`, with any dot written `%2e`. `lower` is lowercased.
private func isDotSegment(_ lower: [UInt8]) -> Bool {
    var dots = 0
    var i = 0
    while i < lower.count {
        if lower[i] == UInt8(ascii: ".") {
            i += 1
        } else if i + 2 < lower.count, lower[i] == UInt8(ascii: "%"), lower[i + 1] == UInt8(ascii: "2"),
                  lower[i + 2] == UInt8(ascii: "e") {
            i += 3
        } else {
            return false
        }
        dots += 1
    }
    return dots == 1 || dots == 2
}

/// Matches segments against one table path (step 5), answering the labels' values in the
/// operation's order.
private func matchResourcePath(_ pattern: String, _ segments: [[UInt8]], _ labels: [ResourceLabel]) -> [ResourceParam]? {
    let parts = pattern == "/"
        ? [] : pattern.utf8.dropFirst().split(separator: UInt8(ascii: "/"), omittingEmptySubsequences: false)
    guard parts.count == segments.count else { return nil }
    var values: [String: ResourceParamValue] = [:]
    for (part, segment) in zip(parts, segments) {
        guard part.first == UInt8(ascii: "{") else {
            guard part.elementsEqual(segment) else { return nil }
            continue
        }
        let name = String(decoding: part.dropFirst().dropLast(), as: UTF8.self)
        if labels.contains(where: { $0.name == name && $0.date }) {
            guard let date = parseResolvedDate(segment) else { return nil }
            values[name] = .date(date)
        } else {
            guard let id = parseResolvedID(segment[...]) else { return nil }
            values[name] = .id(id)
        }
    }
    var params: [ResourceParam] = []
    for label in labels {
        guard let value = values[label.name] else { return nil }
        params.append(ResourceParam(name: label.name, value: value))
    }
    return params
}

/// An integer label: ASCII digits, no leading zero, 1 to `Int.max` (2^63 - 1 on the 64-bit platforms),
/// the `Int` every generated read takes. A larger one overflows and is refused, never clamped.
private func parseResolvedID(_ s: ArraySlice<UInt8>) -> Int? {
    guard !s.isEmpty, s.count <= 19, s.first != UInt8(ascii: "0"), allDigits(s) else { return nil }
    var n = 0
    for digit in s {
        let (shifted, overflowed) = n.multipliedReportingOverflow(by: 10)
        let (sum, carried) = shifted.addingReportingOverflow(Int(digit - UInt8(ascii: "0")))
        guard !overflowed, !carried else { return nil }
        n = sum
    }
    return n
}

/// A date label: YYYY-MM-DD naming a real proleptic Gregorian date in years 0001 to 9999.
private func parseResolvedDate(_ s: [UInt8]) -> String? {
    guard s.count == 10, s[4] == UInt8(ascii: "-"), s[7] == UInt8(ascii: "-"),
          allDigits(s[0..<4]), allDigits(s[5..<7]), allDigits(s[8..<10])
    else { return nil }
    let year = digitValue(s[0..<4])
    let month = digitValue(s[5..<7])
    let day = digitValue(s[8..<10])
    guard year >= 1, (1...12).contains(month), day >= 1, day <= daysInMonth(year, month) else { return nil }
    return String(decoding: s, as: UTF8.self)
}

private func daysInMonth(_ year: Int, _ month: Int) -> Int {
    switch month {
    case 2:
        return (year % 4 == 0 && year % 100 != 0) || year % 400 == 0 ? 29 : 28
    case 4, 6, 9, 11:
        return 30
    default:
        return 31
    }
}
