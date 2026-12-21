package com.basecamp.hey

import io.ktor.http.Headers
import io.ktor.http.fromHttpToGmtDate
import io.ktor.util.date.GMTDate
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

/**
 * Sealed class hierarchy for HEY API errors.
 *
 * Enables exhaustive `when` matching for error handling:
 * ```kotlin
 * try {
 *     client.boxes.get(boxId)
 * } catch (e: HeyException) {
 *     when (e) {
 *         is HeyException.Auth -> println("Token expired")
 *         is HeyException.NotFound -> println("Not found")
 *         is HeyException.RateLimit -> println("Retry in ${e.retryAfterSeconds}s")
 *         is HeyException.Forbidden -> println("Access denied")
 *         is HeyException.Validation -> println("Invalid input: ${e.message}")
 *         is HeyException.Conflict -> println("Conflict: ${e.message}")
 *         is HeyException.Network -> println("Network error")
 *         is HeyException.Api -> println("Server error: ${e.httpStatus}")
 *         is HeyException.Usage -> println("Bad arguments: ${e.message}")
 *         is HeyException.Ambiguous -> println("Ambiguous: ${e.message}")
 *     }
 * }
 * ```
 */
sealed class HeyException(
    message: String,
    /** Error category code matching the Go and Rust SDKs. */
    val code: String,
    /**
     * What to do about it, when there is a word to say: HEY's own message, or when to try again.
     * For a refusal from HEY's token endpoint it is the OAuth `error` code — `invalid_grant` for a
     * dead refresh token, `invalid_client` for a client HEY does not take — and the
     * `error_description` beside it is in the message.
     */
    val hint: String? = null,
    /** HTTP status code that caused the error, if applicable. */
    val httpStatus: Int? = null,
    /** Whether the operation can be retried. */
    val retryable: Boolean = false,
    /** Request ID from the server for debugging. */
    val requestId: String? = null,
    /** What HEY answered the failure with, up to [MAX_ERROR_BODY_BYTES]; null when there was no body or the SDK raised the error itself. */
    val body: ByteArray? = null,
    cause: Throwable? = null,
) : Exception(message, cause) {
    /** Exit code for CLI applications (matches the Go and Rust SDKs). */
    val exitCode: Int get() = exitCodeFor(code)

    /** The answer was longer than the client will hold in memory, so [body] is missing and [hint] says so. */
    var responseTooLarge: Boolean = false
        internal set

    /**
     * The `Idempotency-Key` the failed request carried, when it was a create that carries one:
     * the failure keeps its own type and code, and a caller who sends the create again under
     * this key (as [RequestOptions.idempotencyKey]) while HEY remembers it gets the first
     * outcome back rather than a second create. Null for any other request.
     */
    var idempotencyKey: String? = null
        internal set

    /** The failure body as text, when there is one. */
    fun bodyText(): String? = body?.decodeToString()

    /**
     * This failure as a keyed create's, on an instance of its own: the same type, code and
     * fields, naming [key] (when this names none), and not retryable when it is a network
     * error, since the create may have happened. A copy rather than this error changed, since
     * a failure such as a credential refresh's is one instance that every call waiting on it
     * gets, and each of those calls sent its own key, or none. With [unretryable] false a
     * network error keeps the retryability it had.
     */
    internal fun keyedCopy(key: String?, unretryable: Boolean = true): HeyException {
        val copy = when (this) {
            is Auth -> Auth(message.orEmpty(), hint, requestId, body, cause)
            is SudoRequired -> SudoRequired(message.orEmpty(), hint, requestId, body)
            is Forbidden -> Forbidden(message.orEmpty(), hint, requestId, body)
            is NotFound -> NotFound(message.orEmpty(), hint, requestId, body)
            is RateLimit -> RateLimit(retryAfterSeconds, message.orEmpty(), hint, requestId, body)
            is Network -> Network(message.orEmpty(), hint, cause, retryable = retryable && !unretryable)
            is Api -> Api(message.orEmpty(), httpStatus, hint, retryable, requestId, body, cause).also { it.keptDraftId = keptDraftId }
            is Validation -> Validation(message.orEmpty(), hint, httpStatus ?: 422, requestId, body)
            is Conflict -> Conflict(message.orEmpty(), hint, requestId, body)
            is Ambiguous -> Ambiguous(resource, matches, hint)
            is Usage -> Usage(message.orEmpty(), hint)
        }
        copy.responseTooLarge = responseTooLarge
        copy.idempotencyKey = idempotencyKey ?: key
        return copy
    }

    override fun toString(): String {
        val name = this::class.simpleName
        return if (hint == null) "$name: $message" else "$name: $message: $hint"
    }

    /** Authentication error (401). */
    class Auth(
        message: String = "authentication required",
        hint: String? = null,
        requestId: String? = null,
        body: ByteArray? = null,
        cause: Throwable? = null,
    ) : HeyException(message, CODE_AUTH, hint, 401, false, requestId, body, cause)

    /**
     * Forbidden error (403), code `forbidden`. [SudoRequired] is the one refusal told apart from
     * the rest, with a code of its own.
     */
    open class Forbidden protected constructor(
        message: String,
        hint: String?,
        requestId: String?,
        body: ByteArray?,
        code: String,
    ) : HeyException(message, code, hint, 403, false, requestId, body) {
        constructor(
            message: String = "access denied",
            hint: String? = null,
            requestId: String? = null,
            body: ByteArray? = null,
        ) : this(message, hint, requestId, body, CODE_FORBIDDEN)
    }

    /**
     * HEY wants the person's password again before this (403 `{"error": "sudo_required"}`):
     * enter sudo with `identity.createSudoSession` and make the call again. Its code is
     * [CODE_SUDO_REQUIRED], as in every HEY SDK, since the remedy differs from a refusal's; it is
     * still a [Forbidden], so a caller that catches every refusal alike still catches it, and it
     * leaves with the same exit code. An `error_description` HEY sends with it joins the
     * message, as it does for every other status.
     */
    class SudoRequired(
        message: String = "sudo required",
        hint: String? = SUDO_REQUIRED,
        requestId: String? = null,
        body: ByteArray? = null,
    ) : Forbidden(message, hint, requestId, body, CODE_SUDO_REQUIRED)

    /** Not found error (404). */
    class NotFound(
        message: String = "resource not found",
        hint: String? = null,
        requestId: String? = null,
        body: ByteArray? = null,
    ) : HeyException(message, CODE_NOT_FOUND, hint, 404, false, requestId, body)

    /** Rate limit error (429). Retryable with optional Retry-After. */
    class RateLimit(
        /** Number of seconds to wait before retrying, from the Retry-After header. */
        val retryAfterSeconds: Long? = null,
        message: String = "rate limited - try again later",
        hint: String? = retryHint(retryAfterSeconds),
        requestId: String? = null,
        body: ByteArray? = null,
    ) : HeyException(message, CODE_RATE_LIMIT, hint, 429, true, requestId, body)

    /**
     * Network error (connection failures, DNS, timeout). Retryable because the request can be
     * sent again, not because it never arrived: the client only resends on its own for an
     * operation the model calls idempotent.
     */
    class Network(
        message: String = "Network error",
        hint: String? = null,
        cause: Throwable? = null,
        retryable: Boolean = true,
    ) : HeyException(message, CODE_NETWORK, hint, null, retryable, null, null, cause)

    /** Generic API error (5xx or unexpected status codes), or an answer the SDK could not read. */
    class Api(
        message: String,
        httpStatus: Int? = null,
        hint: String? = null,
        retryable: Boolean = httpStatus != null && httpStatus in 500..599,
        requestId: String? = null,
        body: ByteArray? = null,
        cause: Throwable? = null,
        responseTooLarge: Boolean = false,
    ) : HeyException(message, CODE_API, hint, httpStatus, retryable, requestId, body, cause) {
        init {
            this.responseTooLarge = responseTooLarge
        }

        /**
         * The draft HEY kept a send as instead of sending it: a new message
         * (`MessagesService.send`), a reply (`EntriesService.reply`) or a draft sent
         * (`MessagesService.sendDraft`) that HEY answered with a 302 or 303 to that draft's editor,
         * `/messages/{id}/edit`, or to its thread with the draft expanded,
         * `/topics/{id}?expanded_draft={id}` (the account at its sending limit, nobody it could
         * deliver to, a delivery it could not queue). It names the draft to send later, where
         * sending the message again would make a second draft. Null for any other error, a send's
         * redirect to anywhere else included. A reply's draft on a collection's comment thread is
         * at `/collections/{id}?expanded_draft={id}` instead.
         */
        var keptDraftId: Long? = null
            internal set
    }

    /** Validation error: HEY's 422. A 400 is an [Api] error with that status, as it is in the Go and Rust SDKs. */
    class Validation(
        message: String = "validation error",
        hint: String? = null,
        httpStatus: Int = 422,
        requestId: String? = null,
        body: ByteArray? = null,
    ) : HeyException(message, CODE_VALIDATION, hint, httpStatus, false, requestId, body) {
        /**
         * Each reason HEY gave for the 422, in the order it gave them: the entries of the
         * body's `errors` list, or its single `error` or `message` when the list is absent or
         * gives no usable reason (so `{"errors":[],"message":"Invalid"}` gives one). The [hint] joins the same reasons. Empty when the body is missing or names no reason,
         * and for a refusal the SDK raised itself.
         */
        val fieldErrors: List<FieldError> = if (httpStatus == 422) reasons(body) else emptyList()
    }

    /** Conflict error (409): the request conflicts with what HEY already holds, such as a time track already running. */
    class Conflict(
        message: String = "conflict",
        hint: String? = null,
        requestId: String? = null,
        body: ByteArray? = null,
    ) : HeyException(message, CODE_CONFLICT, hint, 409, false, requestId, body)

    /** Ambiguous match error (multiple resources match a name/identifier). */
    class Ambiguous(
        /** The type of resource that was ambiguous. */
        val resource: String,
        /** The matching resources. */
        val matches: List<String> = emptyList(),
        hint: String? = if (matches.isNotEmpty() && matches.size <= 5) "Did you mean: ${matches.joinToString(", ")}" else "Be more specific",
    ) : HeyException("Ambiguous $resource", CODE_AMBIGUOUS, hint)

    /** Usage error (bad arguments, configuration errors). */
    class Usage(
        message: String,
        hint: String? = null,
    ) : HeyException(message, CODE_USAGE, hint)

    companion object {
        const val CODE_AUTH = "auth_required"
        const val CODE_FORBIDDEN = "forbidden"
        const val CODE_SUDO_REQUIRED = "sudo_required"
        const val CODE_NOT_FOUND = "not_found"
        const val CODE_RATE_LIMIT = "rate_limit"
        const val CODE_NETWORK = "network"
        const val CODE_API = "api_error"
        const val CODE_VALIDATION = "validation"
        const val CODE_CONFLICT = "conflict"
        const val CODE_AMBIGUOUS = "ambiguous"
        const val CODE_USAGE = "usage"

        /** The `error` a 403 carries when the refusal is only for want of sudo. */
        const val SUDO_REQUIRED = "sudo_required"

        private const val EXIT_USAGE = 1
        private const val EXIT_NOT_FOUND = 2
        private const val EXIT_AUTH = 3
        private const val EXIT_FORBIDDEN = 4
        private const val EXIT_RATE_LIMIT = 5
        private const val EXIT_NETWORK = 6
        private const val EXIT_API = 7
        private const val EXIT_AMBIGUOUS = 8
        private const val EXIT_VALIDATION = 9

        /** The most of a failure's body an error keeps. */
        const val MAX_ERROR_BODY_BYTES: Int = 1 shl 20

        /** Maximum length for error messages to prevent unbounded memory growth. */
        const val MAX_ERROR_MESSAGE_LENGTH: Int = 500

        /** Maps an error code to a CLI exit code. A conflict leaves as a validation failure, as it does in Go. */
        fun exitCodeFor(code: String): Int = when (code) {
            CODE_USAGE -> EXIT_USAGE
            CODE_NOT_FOUND -> EXIT_NOT_FOUND
            CODE_AUTH -> EXIT_AUTH
            CODE_FORBIDDEN, CODE_SUDO_REQUIRED -> EXIT_FORBIDDEN
            CODE_RATE_LIMIT -> EXIT_RATE_LIMIT
            CODE_NETWORK -> EXIT_NETWORK
            CODE_API -> EXIT_API
            CODE_AMBIGUOUS -> EXIT_AMBIGUOUS
            CODE_VALIDATION, CODE_CONFLICT -> EXIT_VALIDATION
            else -> EXIT_API
        }

        /** Truncates error messages to a safe length. */
        fun truncateMessage(s: String): String =
            if (s.length <= MAX_ERROR_MESSAGE_LENGTH) s else s.take(MAX_ERROR_MESSAGE_LENGTH - 3) + "..."

        /**
         * Maps a non-2xx response onto the SDK's error vocabulary. The hint carries whatever
         * message the server put in the body, when it sent one as JSON — an HTML error page
         * is never echoed — and the body itself is kept on the error for a caller that needs
         * more of it than a hint.
         */
        fun fromResponse(status: Int, method: Method, headers: Headers, body: ByteArray): HeyException = fromResponse(status, method, headers, body, null)

        /**
         * As [fromResponse], for a failure whose body the client refused to hold or lost
         * mid-read: the error is still the one the status maps to, its message says why the
         * body is missing, and [responseTooLarge] says when that was the refusal.
         */
        internal fun fromResponse(status: Int, method: Method, headers: Headers, body: ByteArray, refusal: HeyException?): HeyException {
            val requestId = headers["X-Request-Id"]
            val kept = if (body.size > MAX_ERROR_BODY_BYTES) body.copyOf(MAX_ERROR_BODY_BYTES) else body
            val stored = kept.takeIf { it.isNotEmpty() }
            // A 422's hint is its field errors joined, so the two never disagree.
            val said = if (status == 422) reasons(body).takeIf { it.isNotEmpty() }?.let { truncateMessage(it.joinToString("; ")) } else serverMessage(body)
            val message = said ?: refusal?.message
            val description = jsonObject(body)?.let { stringMember(it, "error_description") }?.let(::truncateMessage)
            val sudo = status == 403 && jsonObject(body)?.let { stringMember(it, "error") } == SUDO_REQUIRED
            return mapped(status, method, headers, message, description, sudo, requestId, stored).also { it.responseTooLarge = refusal?.responseTooLarge == true }
        }

        /**
         * The error a status maps to. HEY's token endpoint refuses with RFC 6749's `{"error":
         * "invalid_grant", "error_description": "Invalid refresh token."}`: the code becomes the
         * hint, as any body's `error` does, and the description — HEY's sentence for a person —
         * joins the message, after what the status says, so a caller showing the message shows it.
         */
        private fun mapped(status: Int, method: Method, headers: Headers, message: String?, description: String?, sudo: Boolean, requestId: String?, stored: ByteArray?): HeyException {
            fun said(default: String) = if (description == null) default else "$default: $description"
            return when (status) {
                401 -> Auth(said("authentication required"), hint = message, requestId = requestId, body = stored)
                403 -> if (sudo) {
                    SudoRequired(said("sudo required"), requestId = requestId, body = stored)
                } else if (method == Method.GET) {
                    Forbidden(said("access denied"), hint = message, requestId = requestId, body = stored)
                } else {
                    Forbidden(said("Access denied: insufficient scope"), hint = message ?: "Re-authenticate with full scope", requestId = requestId, body = stored)
                }
                404 -> NotFound(said("resource not found"), hint = message, requestId = requestId, body = stored)
                409 -> Conflict(said("conflict"), hint = message, requestId = requestId, body = stored)
                422 -> Validation(said("validation error"), hint = message, requestId = requestId, body = stored)
                429 -> {
                    val retryAfter = retryAfterSeconds(headers["Retry-After"])
                    RateLimit(retryAfter, said("rate limited - try again later"), hint = message ?: retryHint(retryAfter), requestId = requestId, body = stored)
                }
                else -> Api(said("API error: $status"), httpStatus = status, hint = serverHint(status, headers, message), retryable = status in 500..599, requestId = requestId, body = stored)
            }
        }

        /**
         * A server error's hint: what its body said, and the wait its `Retry-After` named, since
         * [Api] has no field of its own for it and a wait past the client's ceiling comes back
         * here unwaited, for the caller to honour.
         */
        private fun serverHint(status: Int, headers: Headers, message: String?): String? {
            val retryAfter = if (status in 500..599) retryAfterSeconds(headers["Retry-After"]) else null
            return when {
                retryAfter == null -> message
                message == null -> retryHint(retryAfter)
                else -> "$message (retry after $retryAfter seconds)"
            }
        }

        private fun retryHint(retryAfter: Long?): String =
            if (retryAfter != null && retryAfter > 0) "Retry after $retryAfter seconds" else "Try again later"

        /**
         * The message a JSON failure body carries: `error`, then `message`, then an `errors`
         * list joined. Anything that is not a JSON object — an HTML page, a bare string —
         * carries none.
         */
        internal fun serverMessage(body: ByteArray): String? {
            val fields = jsonObject(body) ?: return null
            stringMember(fields, "error")?.let { return truncateMessage(it) }
            stringMember(fields, "message")?.let { return truncateMessage(it) }
            val reasons = listedReasons(fields)
            return reasons.takeIf { it.isNotEmpty() }?.let { truncateMessage(it.joinToString("; ")) }
        }

        /** The reasons a 422's body gives: the `errors` list, or its single `error` or `message`. */
        internal fun reasons(body: ByteArray?): List<FieldError> {
            val fields = body?.let { jsonObject(it) } ?: return emptyList()
            listedReasons(fields).takeIf { it.isNotEmpty() }?.let { return it }
            val single = stringMember(fields, "error") ?: stringMember(fields, "message") ?: return emptyList()
            return listOf(FieldError(null, single))
        }

        /**
         * The entries of a body's `errors` list: a message, or an object naming the field and
         * the message. An entry that is neither is skipped, so one malformed entry costs the
         * caller none of the rest. Errors given as a map of field to its messages, as Rails
         * renders a record's, are read field by field in name order; any other `errors` member
         * has no entries.
         */
        private fun listedReasons(fields: JsonObject): List<FieldError> {
            (fields["errors"] as? JsonObject)?.let { return reasonsByField(it) }
            val errors = fields["errors"] as? JsonArray ?: return emptyList()
            return errors.mapNotNull { entry ->
                when (entry) {
                    is JsonPrimitive -> entry.takeIf { it.isString && it.content.isNotBlank() }?.let { FieldError(null, it.content) }
                    is JsonObject -> stringMember(entry, "message")?.let { message ->
                        FieldError(stringMember(entry, "field") ?: stringMember(entry, "attribute"), message)
                    }
                    else -> null
                }
            }
        }

        private fun reasonsByField(byField: JsonObject): List<FieldError> {
            val reasons = byField.entries.sortedBy { it.key }.map { (field, messages) ->
                val listed = messages as? JsonArray ?: return emptyList()
                listed.map { message ->
                    val text = (message as? JsonPrimitive)?.takeIf { it.isString }?.content ?: return emptyList()
                    FieldError(field, text)
                }
            }
            return reasons.flatten().filter { it.message.isNotBlank() }
        }

        private fun jsonObject(body: ByteArray): JsonObject? {
            if (body.isEmpty()) return null
            return runCatching { heyJson.parseToJsonElement(body.decodeToString()) }.getOrNull() as? JsonObject
        }

        private fun stringMember(fields: JsonObject, key: String): String? =
            (fields[key] as? JsonPrimitive)?.takeIf { it.isString }?.content?.takeIf { it.isNotBlank() }
    }
}

/**
 * One reason HEY gave for refusing what was sent (422): the [field] it objected to, when it
 * named one, and the [message] it gave. HEY answers a 422 with `{"errors": ["Subject can't be
 * blank", ...]}`, the model's own full messages, which name no field apart from the message,
 * so [field] is null for those; an entry that is an object, `{"field": "subject", "message":
 * "can't be blank"}` (`attribute` is read as well), carries both.
 */
data class FieldError(
    /** The field HEY objected to, when it named one. */
    val field: String?,
    /** What HEY said about it. */
    val message: String,
) {
    /** The message alone, or the field and the message when HEY named one. */
    override fun toString(): String = if (field == null) message else "$field: $message"
}

/** An HTTP-date's one-digit day, "Sun, 4 Oct 2026", which RFC 1123 allows and ktor's parser does not. */
private val ONE_DIGIT_DAY = Regex("""^(\w+,)\s*(\d)\s""")

/** Where a `Retry-After` reading saturates: a count too long to hold is still a long wait. */
internal const val MAX_RETRY_AFTER_SECONDS: Long = Int.MAX_VALUE.toLong()

/**
 * The seconds a `Retry-After` header names: an integer, or an HTTP-date reduced to the time
 * left until it, rounded up, and 0 once it has passed, either saturating at
 * [MAX_RETRY_AFTER_SECONDS]. Null for a header that is missing, unreadable or signed. The
 * client reads every 429 and 503 through it, and a caller's own transport reads a refusal's
 * header the same way.
 */
fun retryAfterSeconds(value: String?): Long? {
    val trimmed = value?.trim()?.takeIf { it.isNotEmpty() } ?: return null
    // delay-seconds is digits only: a signed number is not a wait of nothing, it is no wait HEY
    // named. A count too long for a Long is still a long wait; reading it as none would resend.
    if (trimmed.all { it in '0'..'9' }) {
        return trimmed.toLongOrNull()?.coerceAtMost(MAX_RETRY_AFTER_SECONDS) ?: MAX_RETRY_AFTER_SECONDS
    }
    if (trimmed.startsWith('-') || trimmed.startsWith('+')) return null
    val target = runCatching { trimmed.fromHttpToGmtDate() }.getOrNull()
        ?: runCatching { trimmed.replace(ONE_DIGIT_DAY, "\$1 0\$2 ").fromHttpToGmtDate() }.getOrNull()
        ?: return null
    val remaining = target.timestamp - GMTDate().timestamp
    return if (remaining > 0) ((remaining + 999) / 1000).coerceAtMost(MAX_RETRY_AFTER_SECONDS) else 0
}
