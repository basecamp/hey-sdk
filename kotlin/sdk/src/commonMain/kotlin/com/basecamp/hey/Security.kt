package com.basecamp.hey

import io.ktor.http.URLBuilder
import io.ktor.http.Url
import io.ktor.http.parseUrl
import io.ktor.http.takeFrom

/**
 * Parses an absolute URL with Ktor's own parser — the same parser the transport dials with
 * — so a guard can never disagree with the client about which host a URL targets. Null
 * (fail closed) when the input is malformed or not absolute.
 */
internal fun parseAbsoluteUrl(url: String): Url? {
    val parsed = parseUrl(url) ?: return null
    if (!url.startsWith("${parsed.protocol.name}://", ignoreCase = true)) return null
    return parsed
}

/**
 * A URL reference HEY sent — a `Location`, a `Link` target — resolved against the URL it came
 * in, as RFC 3986 resolves one. An absolute reference stands on its own; a relative one is
 * resolved against the base's path, and never takes the query the request went out with, so
 * that never rides along to where the answer points. A reference that names nothing — empty,
 * blank — is null, as is one that will not parse: a redirect to nowhere is not followed.
 */
internal fun resolveReference(base: Url, reference: String): Url? {
    val trimmed = reference.trim()
    if (trimmed.isEmpty()) return null
    parseAbsoluteUrl(trimmed)?.let { return it }
    return runCatching {
        URLBuilder(base).apply {
            encodedParameters.clear()
            fragment = ""
            // Ktor reads a reference that starts at the query or the fragment as a path
            // segment; RFC 3986 keeps the base's path in front of it.
            takeFrom(if (trimmed[0] == '?' || trimmed[0] == '#') base.encodedPath + trimmed else trimmed)
        }.build()
    }.getOrNull()
}

/**
 * The authority of an absolute or network-path reference as written, "" for any other: a
 * parser may drop an empty userinfo (`https://@host`, `https://:@host`), which shows only here.
 */
private fun rawAuthority(reference: String): String {
    val start = reference.indexOf("//")
    if (start < 0) return ""
    val scheme = reference.substring(0, start)
    if (scheme.isNotEmpty() && !URI_SCHEME.matches(scheme)) return ""
    return reference.substring(start + 2).split('/', '?', '#', '\\').first()
}

private val URI_SCHEME = Regex("^[a-zA-Z][a-zA-Z0-9+.-]*:$")

/**
 * Whether a redirect's [location], resolved to [target], names a username or a password: the
 * hop would send them as Basic credentials, and hooks and logs would render them. An `@` in
 * the path or the query is no userinfo.
 */
internal fun carriesUserinfo(target: Url, location: String): Boolean =
    target.user != null || target.password != null || '@' in rawAuthority(location.trim())

/** Whether a hop from [from] to [to] leaves https for plain http, which a redirect never may. */
internal fun isDowngrade(from: Url, to: Url): Boolean =
    from.protocol.name.equals("https", ignoreCase = true) && to.protocol.name.equals("http", ignoreCase = true)

/** Whether a host is this machine: `localhost`, a `.localhost` name, or a loopback address. */
internal fun isLocalhostHost(host: String): Boolean {
    val lowered = host.lowercase().removePrefix("[").removeSuffix("]")
    return lowered == "localhost" || lowered == "127.0.0.1" || lowered == "::1" || lowered.endsWith(".localhost")
}

internal fun isLocalhost(url: Url): Boolean = isLocalhostHost(url.host)

/** Whether two URLs share a scheme, host and port, default ports treated as equal to their explicit form. */
internal fun isSameOrigin(a: Url, b: Url): Boolean =
    a.protocol.name.equals(b.protocol.name, ignoreCase = true) &&
        a.host.equals(b.host, ignoreCase = true) &&
        a.port == b.port

/** Refuses an endpoint that would carry credentials over plain HTTP, unless it is on this machine. */
internal fun requireSecureEndpoint(url: Url) {
    val scheme = url.protocol.name.lowercase()
    if (scheme == "https" || (scheme == "http" && isLocalhost(url))) return
    throw HeyException.Usage("${url.protocol.name}://${url.host} must use HTTPS")
}

/**
 * A URL in prose: scheme, an optional userinfo, a host (an IPv6 one in brackets) with its
 * port, and then everything up to whitespace or a quote. A comma or a bracket is legal in a
 * query, so a secret could sit past one; the whole token goes rather than the part before
 * some punctuation, at the cost of a trailing comma or bracket the prose meant.
 */
private val URL_IN_TEXT = Regex("([a-zA-Z][a-zA-Z0-9+.-]*://)(?:[^/?#\\s\"'<>@]*@)?(\\[[^\\]\\s]*\\](?::\\d+)?|[^/?#\\s\"'<>]+)[^\\s\"'<>]*")

/** The text with every URL in it cut back to its origin: a path or a query carries a signed credential, and a userinfo a password. */
internal fun redactUrls(text: String): String = URL_IN_TEXT.replace(text) { "${it.groupValues[1]}${it.groupValues[2]}" }

/**
 * A `Location` as an error may name it: the path alone, with no userinfo, query or fragment,
 * since a signed query is what a redirect target is likeliest to carry.
 */
internal fun redactLocation(location: String): String {
    val absolute = parseAbsoluteUrl(location)
    if (absolute != null) return "${absolute.protocol.name}://${absolute.host}${absolute.encodedPath}"
    // A network-path reference carries an authority, and so can carry a userinfo, without a scheme.
    if (location.startsWith("//")) {
        parseAbsoluteUrl("https:$location")?.let { return "//${it.host}${it.encodedPath}" }
        return "//"
    }
    return location.substringBefore('?').substringBefore('#')
}

private val SENSITIVE_HEADERS = setOf("authorization", "proxy-authorization", "cookie", "set-cookie", "x-csrf-token")

/**
 * The headers that describe a request's body without saying so in their name: what RFC 9110
 * has a client drop, along with every `Content-*` header, when a redirect turns the request
 * into a GET, since they would describe a body that is no longer sent.
 */
private val BODY_HEADERS = setOf("digest", "repr-digest", "last-modified")

/**
 * Whether [name] describes the body a request carries, and so goes with it when a hop drops
 * the body: any `Content-*` header — the type, the length, the checksum storage wanted, the
 * disposition HEY named — and the few that describe it under another name.
 */
internal fun isContentHeader(name: String): Boolean {
    val lowered = name.lowercase()
    return lowered.startsWith("content-") || lowered in BODY_HEADERS
}

/**
 * The only headers a redirect hop carries once the chain has left the origin it started on:
 * an allowlist, not a denylist, so a header the SDK cannot name — a caller's own, or HEY's
 * `Hey-Content-Version` — never goes along. `Content-Type` goes only with a body, and a
 * download's `Range` and `If-Range` only on a download, which asks storage for the rest of a
 * file it already began.
 */
private val CROSS_ORIGIN_HEADERS = setOf("user-agent", "accept")
private val CROSS_ORIGIN_BODY_HEADERS = setOf("content-type")
private val CROSS_ORIGIN_DOWNLOAD_HEADERS = setOf("range", "if-range")

/** Whether [name] may go on a hop once the chain has left its origin ([CROSS_ORIGIN_HEADERS]). */
internal fun crossesOrigins(name: String, withBody: Boolean, download: Boolean): Boolean {
    val lowered = name.lowercase()
    return lowered in CROSS_ORIGIN_HEADERS ||
        (withBody && lowered in CROSS_ORIGIN_BODY_HEADERS) ||
        (download && lowered in CROSS_ORIGIN_DOWNLOAD_HEADERS)
}

/** Whether a header carries credentials and must be neither logged nor sent to another origin. */
internal fun isSensitiveHeader(name: String): Boolean = name.lowercase() in SENSITIVE_HEADERS
