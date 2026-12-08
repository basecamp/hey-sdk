package com.basecamp.hey

// URL resolution (docs/url-resolution.md).
//
// HeyClient.resolveUrl answers one question about a HEY URL from outside the program (a tapped
// link, a notification's target, an app_url): which modeled read does it address? It is offline
// and never guesses. The paths it knows come from the generated route table (ResourceRoutes.kt,
// emitted from the spec's @heyResourceRoute traits); this file is only the matching algorithm,
// a port of the Go reference (go/pkg/hey/resolve.go). It sends nothing, reads nothing and calls
// no hook.

/** What [HeyClient.resolveUrl] made of a URL. Every outcome is a value; only a malformed origin throws. */
public sealed interface ResolvedUrl {
    /** The URL addresses a modeled read; [ref] names it. */
    public data class Resource(public val ref: ResourceRef) : ResolvedUrl

    /** This client's HEY, but no modeled read. */
    public data object Unrecognized : ResolvedUrl

    /** Not one of this client's HEY origins. */
    public data object Foreign : ResolvedUrl

    /** Not a URL the resolver will read. */
    public data object Invalid : ResolvedUrl
}

/**
 * A modeled read and the labels it takes. It is the address the URL spells, not a promise that
 * the record exists: the read finds out.
 */
public data class ResourceRef(
    public val kind: ResourceKind,
    /** The generated operation id, e.g. `GetTopic`. */
    public val operation: String,
    /** The operation's path labels, in the operation's order, named as the operation names them. */
    public val params: List<ResourceParam>,
    /**
     * The entry the page was opened scrolled to (`#__entry_<id>`): an unverified focus id of
     * unknown kind. Null when the URL has none.
     */
    public val anchor: Long?,
) {
    /** The integer label [name], or null when the reference has none. */
    public fun id(name: String): Long? =
        params.firstNotNullOfOrNull { if (it is ResourceParam.Id && it.name == name) it.value else null }

    /** The date label [name] (YYYY-MM-DD), or null when the reference has none. */
    public fun date(name: String): String? =
        params.firstNotNullOfOrNull { if (it is ResourceParam.Date && it.name == name) it.value else null }
}

/** One label of a [ResourceRef]: an integer id, or for a calendar read's day, week or year a date. */
public sealed interface ResourceParam {
    /** The label's name, as the operation names it. */
    public val name: String

    /** An integer label, 1 to 2^53 - 1. */
    public data class Id(override val name: String, public val value: Long) : ResourceParam

    /** A date label, written YYYY-MM-DD. */
    public data class Date(override val name: String, public val value: String) : ResourceParam
}

/** 2^53 - 1, the largest id every SDK's generated reads take without rounding. */
private const val MAX_RESOLVED_ID: Long = (1L shl 53) - 1

private class ResolverAuthority(val scheme: String, val host: String, val port: String, val rest: String)

/**
 * acceptedOrigins: the base URL's origin and the caller's [origins], each validated. A malformed
 * caller origin throws [HeyException.Usage].
 */
internal fun resolverOrigins(bases: List<String>, origins: List<String>): Set<String> {
    val accepted = mutableSetOf<String>()
    for (base in bases) splitResolverAuthority(base)?.let { accepted.add(resolverOriginKey(it)) }
    for (raw in origins) {
        val parts = splitResolverAuthority(raw)
        if (parts == null || (parts.rest != "" && parts.rest != "/") || hasResolverForbiddenChar(raw)) {
            throw HeyException.Usage("resolver origin refused: it is not a scheme and authority with no path")
        }
        if (parts.scheme != "https" && !isResolverLocalHost(parts.host)) {
            throw HeyException.Usage("resolver origin refused: plain http is allowed only for localhost")
        }
        accepted.add(resolverOriginKey(parts))
    }
    return accepted
}

/** A host plain http may reach: localhost, 127.0.0.1, or a name under .localhost. */
private fun isResolverLocalHost(host: String): Boolean {
    val h = host.lowercase()
    return h == "localhost" || h == "127.0.0.1" || h.endsWith(".localhost")
}

/** An origin with its scheme and host lowercased and its port always written. */
private fun resolverOriginKey(a: ResolverAuthority): String {
    val port = if (a.port == "") (if (a.scheme == "https") "443" else "80") else a.port.toInt().toString()
    return a.scheme + "://" + a.host.lowercase() + ":" + port
}

private fun hasResolverForbiddenChar(s: String): Boolean = s.any { it.code <= 0x20 || it.code >= 0x7f || it == '\\' }

/** Step 1b: the lowercased scheme, the host and optional port as written, and what follows the authority. */
private fun splitResolverAuthority(s: String): ResolverAuthority? {
    val scheme: String
    var rest: String
    when {
        s.startsWith("https://", ignoreCase = true) -> { scheme = "https"; rest = s.substring("https://".length) }
        s.startsWith("http://", ignoreCase = true) -> { scheme = "http"; rest = s.substring("http://".length) }
        else -> return null
    }
    val end = rest.indexOfAny(charArrayOf('/', '?', '#'))
    val authority = if (end >= 0) rest.substring(0, end) else rest
    rest = if (end >= 0) rest.substring(end) else ""
    val colon = authority.indexOf(':')
    val host = if (colon >= 0) authority.substring(0, colon) else authority
    val port = if (colon >= 0) authority.substring(colon + 1) else ""
    if (colon >= 0 && !validResolverPort(port)) return null
    if (!validResolverHost(host)) return null
    return ResolverAuthority(scheme, host, port, rest)
}

private fun validResolverPort(p: String): Boolean =
    p.isNotEmpty() && p.length <= 5 && allAsciiDigits(p) && p.toInt() in 1..65535

private fun validResolverHost(h: String): Boolean =
    h.isNotEmpty() && h.split('.').all { label ->
        label.isNotEmpty() && label.first() != '-' && label.last() != '-' &&
            label.all { it in 'a'..'z' || it in 'A'..'Z' || it in '0'..'9' || it == '-' }
    }

private fun allAsciiDigits(s: String): Boolean = s.all { it in '0'..'9' }

private fun isAsciiHex(c: Char): Boolean = c in '0'..'9' || c in 'a'..'f' || c in 'A'..'F'

/** Steps 1 to 7, against [accepted] origin keys. */
internal fun resolveRawUrl(raw: String, accepted: Set<String>): ResolvedUrl {
    // Step 1.
    if (hasResolverForbiddenChar(raw)) return ResolvedUrl.Invalid
    val parts = splitResolverAuthority(raw) ?: return ResolvedUrl.Invalid
    var path = parts.rest
    var fragment = ""
    path.indexOf('#').let { if (it >= 0) { fragment = path.substring(it + 1); path = path.substring(0, it) } }
    path.indexOf('?').let { if (it >= 0) path = path.substring(0, it) }
    for (i in path.indices) {
        if (path[i] == '%' && (i + 2 >= path.length || !isAsciiHex(path[i + 1]) || !isAsciiHex(path[i + 2]))) {
            return ResolvedUrl.Invalid
        }
    }

    // Step 2.
    if (resolverOriginKey(parts) !in accepted) return ResolvedUrl.Foreign

    // Step 3.
    val segments = mutableListOf<String>()
    if (path != "" && path != "/") {
        segments += path.removeSuffix("/").substring(1).split('/')
        for (seg in segments) {
            val lower = seg.lowercase()
            val dots = lower.replace("%2e", ".")
            if (seg == "" || dots == "." || dots == ".." || "%2f" in lower || "%5c" in lower) return ResolvedUrl.Invalid
        }
    }

    // Step 4.
    if (segments.isNotEmpty() && segments.last().endsWith(".json")) {
        segments[segments.lastIndex] = segments.last().removeSuffix(".json")
        if (segments.last() == "") return ResolvedUrl.Unrecognized
    }

    // Step 5.
    for (route in RESOURCE_ROUTES) {
        for (pattern in route.paths) {
            val params = matchResourcePath(pattern, segments, route.labels) ?: continue
            // Step 6.
            val anchor = if (fragment.startsWith("__entry_")) parseResolvedId(fragment.substring("__entry_".length)) else null
            return ResolvedUrl.Resource(ResourceRef(route.kind, route.operation, params, anchor))
        }
    }
    // Step 7.
    return ResolvedUrl.Unrecognized
}

/** Matches [segments] against one table path (step 5), returning the labels' values in the operation's order. */
private fun matchResourcePath(pattern: String, segments: List<String>, labels: List<ResourceLabel>): List<ResourceParam>? {
    val patternParts = if (pattern == "/") emptyList() else pattern.substring(1).split('/')
    if (patternParts.size != segments.size) return null
    val isDate = labels.associate { it.name to it.date }
    val values = mutableMapOf<String, ResourceParam>()
    for ((i, part) in patternParts.withIndex()) {
        val seg = segments[i]
        if (!part.startsWith("{")) {
            if (part != seg) return null
            continue
        }
        val name = part.substring(1, part.length - 1)
        values[name] = if (isDate[name] == true) {
            ResourceParam.Date(name, parseResolvedDate(seg) ?: return null)
        } else {
            ResourceParam.Id(name, parseResolvedId(seg) ?: return null)
        }
    }
    return labels.map { values.getValue(it.name) }
}

/** An integer label: ASCII digits, no leading zero, 1 to 2^53 - 1. */
internal fun parseResolvedId(s: String): Long? {
    if (s.isEmpty() || s.length > 16 || s[0] == '0' || !allAsciiDigits(s)) return null
    val n = s.toLong()
    return if (n <= MAX_RESOLVED_ID) n else null
}

/** A date label: YYYY-MM-DD naming a real proleptic Gregorian date in years 0001 to 9999. */
internal fun parseResolvedDate(s: String): String? {
    if (s.length != 10 || s[4] != '-' || s[7] != '-') return null
    if (!allAsciiDigits(s.substring(0, 4) + s.substring(5, 7) + s.substring(8, 10))) return null
    val year = s.substring(0, 4).toInt()
    val month = s.substring(5, 7).toInt()
    val day = s.substring(8, 10).toInt()
    if (year < 1 || month !in 1..12 || day < 1) return null
    val leap = (year % 4 == 0 && year % 100 != 0) || year % 400 == 0
    val days = when (month) {
        2 -> if (leap) 29 else 28
        4, 6, 9, 11 -> 30
        else -> 31
    }
    return if (day <= days) s else null
}
