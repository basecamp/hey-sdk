package com.basecamp.hey

import io.ktor.http.Url
import io.ktor.http.decodeURLPart

/**
 * The one answer a hand-written form write takes as success. HEY answers a form write by
 * redirecting to the page the browser would show next, and it answers the writes it turns
 * away the same way: an account guard sends every write to the reactivation, closed-account,
 * family-reactivation, setup or suspension page before the action runs, and a few actions
 * send a refusal somewhere else (an undo that came too late goes to `/`). So a 302 or 303
 * proves nothing on its own; only the redirect to the write's own destination does. Every
 * convenience over [HeyClient.form] declares its success and sends through [submitForm],
 * which turns any other redirect or 2xx into a [HeyException.Api] carrying the status and the request
 * id, not retryable and not followed.
 */
internal class FormSuccess private constructor(
    /** A write HEY answers with a 2xx (a `.json` path, a Turbo Stream, a 204). Any 3xx is then an error. */
    private val document: Boolean,
    /** The paths a 302 or 303 may point to, as segments. */
    private val destinations: List<List<PathSegment>>,
) {
    /** Whether an answer of [status], redirected to [location] when it is a redirect, is the success this write declared. */
    fun matches(status: Int, location: String?): Boolean {
        if (status in 200..299) return document
        if (status != 302 && status != 303) return false
        val segments = location?.let(::redirectSegments) ?: return false
        return destinations.any { segmentsMatch(it, segments) }
    }

    companion object {
        /** The success of a write HEY answers with a 2xx. */
        fun answersDocument(): FormSuccess = FormSuccess(document = true, destinations = emptyList())

        /**
         * The success of a write HEY answers with a 302 or 303 to one of [paths], written as
         * templates: a `*` segment stands for any one non-empty segment, a `#` segment for a
         * positive integer, and a `{hex}` segment for one or more lowercase hexadecimal digits
         * (a World post's token). Only the path is compared: the origin is not, and neither is the
         * query string, so a native app's notice parameters still match. A trailing slash is
         * ignored. A template holds only the SDK's own text and integer ids; a value the caller
         * supplied goes through [redirectsToExactly], so it is never read as a wildcard.
         */
        fun redirectsTo(vararg paths: String): FormSuccess = FormSuccess(
            document = false,
            destinations = paths.map { path -> pathSegments(path).map { PathSegment(it, literal = it !in WILDCARDS) } },
        )

        /** The success of a write HEY answers with a 302 or 303 to the one path whose segments are [segments], each matched literally. */
        fun redirectsToExactly(vararg segments: String): FormSuccess =
            FormSuccess(document = false, destinations = listOf(segments.map { PathSegment(it, literal = true) }))
    }
}

/** The template segments [FormSuccess.redirectsTo] reads as wildcards rather than literals. */
private val WILDCARDS = setOf("*", "#", "{hex}")

/** Lowercase hexadecimal digits, one or more, as HEY's `SecureRandom.hex` writes them. */
private val LOWER_HEX = Regex("[0-9a-f]+")

/**
 * One segment of a destination: a wildcard (`*` for any one non-empty segment, `#` for a
 * positive integer, `{hex}` for lowercase hexadecimal digits) or a literal that must match exactly.
 */
private class PathSegment(val text: String, val literal: Boolean)

private fun pathSegments(path: String): List<String> = path.trim('/').split('/')

private fun segmentsMatch(pattern: List<PathSegment>, segments: List<String>): Boolean {
    if (pattern.size != segments.size) return false
    return pattern.zip(segments).all { (want, got) ->
        when {
            want.literal -> got == want.text
            want.text == "*" -> got.isNotEmpty()
            want.text == "{hex}" -> LOWER_HEX.matches(got)
            else -> (got.toLongOrNull() ?: 0) > 0
        }
    }
}

/** A `%` not followed by two hex digits. */
private val MALFORMED_ESCAPE = Regex("%(?![0-9A-Fa-f]{2})")

/** What a relative `Location` is read against: only its path is looked at. */
private val LOCATION_BASE = Url("https://hey.invalid/")

/**
 * The path of a redirect's [location], relative or absolute, as decoded segments, or null
 * when there is none to read. The path is decoded before it is split, as Go's `url.URL.Path`
 * is, so `david%40example.com` and `david@example.com` are the same segment.
 */
internal fun redirectSegments(location: String): List<String>? {
    // A `%` that starts no escape is a Location Go's parser refuses; Ktor's would quietly
    // escape it, and so read a segment HEY never wrote.
    // Only the path is read, so the query and fragment are dropped before parsing: what they
    // hold cannot refuse a Location whose path is the success.
    val reference = location.substringBefore('#').substringBefore('?')
    if (MALFORMED_ESCAPE.containsMatchIn(reference)) return null
    val encoded = resolveReference(LOCATION_BASE, reference)?.encodedPath ?: return null
    val decoded = try {
        encoded.decodeURLPart()
    } catch (_: Exception) {
        return null
    }
    return pathSegments(decoded)
}

/**
 * [response] when it is the success [success] declared, and otherwise the error the caller
 * gets: HEY's status and request id, not retryable, naming where a redirect pointed (its path
 * alone) so a caller can tell an account guard from a refusal.
 */
internal fun checkFormAnswer(response: Response, success: FormSuccess): Response {
    val location = if (response.status in 300..399) response.header("Location")?.takeIf { it.isNotEmpty() } else null
    if (success.matches(response.status, location)) return response
    throw unconfirmedFormAnswer(response, location)
}

/** The error for a form write HEY answered with something other than its success. */
internal fun unconfirmedFormAnswer(response: Response, location: String?): HeyException.Api {
    val where = location?.let { " to ${redactLocation(it)}" }.orEmpty()
    return HeyException.Api(
        "HEY answered HTTP ${response.status}$where, not this write's success answer, so the write is not confirmed",
        httpStatus = response.status,
        retryable = false,
        requestId = response.header("X-Request-Id"),
    )
}

/**
 * Sends a form write and reads HEY's answer with [read] only when it is the success
 * [success] declared; anything else is the error [checkFormAnswer] makes. The redirect is
 * captured, never followed, and the check runs inside the operation the hooks hear, so a
 * refused write ends that operation with the error the caller gets. Every hand-written form
 * convenience sends through this; [HeyClient.sendForm] hands back whatever redirect HEY
 * answered and leaves the reading to its caller.
 */
internal suspend fun <T> HeyClient.submitForm(operation: Operation, success: FormSuccess, read: (Response) -> T): T {
    operation.captureRedirects()
    return execute(operation) { response -> read(checkFormAnswer(response, success)) }
}

/** [submitForm] for a write whose success carries nothing to read. */
internal suspend fun HeyClient.submitForm(operation: Operation, success: FormSuccess) {
    submitForm(operation, success) { }
}
