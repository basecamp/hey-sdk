package com.basecamp.hey

import io.ktor.http.Headers
import io.ktor.http.Url
import kotlinx.serialization.DeserializationStrategy
import kotlinx.serialization.SerializationException
import kotlinx.serialization.serializer

/** What came back from HEY, before it is decoded. */
class Response internal constructor(
    /** What HEY answered. */
    val status: Int,
    /** The headers that came with it. */
    val headers: Headers,
    /** The body, read whole. */
    val body: ByteArray,
    /** Where the answer came from, once any redirects were followed. */
    val url: Url,
    /** The body came out of the response cache: HEY answered 304 and the SDK read the entry it was holding. */
    val fromCache: Boolean,
    /** The operation takes this status for "nothing there" or for its whole answer: a 404 or a 204 its route lists as empty, or the redirect a form request went out to collect. */
    val empty: Boolean,
    /**
     * Why the body is missing from a success: HEY answered a raw POST, PUT, PATCH or DELETE
     * ([HeyClient.request]) with a 2xx, and its body was then lost mid-read or ran past the
     * response body limit. The write took effect, so the call is the success it was, with an
     * empty [body] and the read failure here — a caller told it failed would send it again.
     * A GET whose body cannot be read, and a modelled operation, still fail as before.
     */
    bodyError: HeyException? = null,
    /**
     * The `Idempotency-Key` the keyed create this answers went out with, as the call's record
     * had it when the answer came in; null for anything but a keyed create's answer.
     */
    internal val idempotencyKey: String? = null,
) {
    /**
     * Why the body is missing from a success: HEY answered a raw POST, PUT, PATCH or DELETE
     * ([HeyClient.request]) with a 2xx, and its body was then lost mid-read or ran past the
     * response body limit. The write took effect, so the call is the success it was, with an
     * empty [body] and the read failure here — a caller told it failed would send it again.
     * A GET whose body cannot be read, and a modelled operation, still fail as before. It
     * carries the answer's key like every error made of an answer ([keyed]).
     */
    val bodyError: HeyException? = bodyError?.let(::keyed)

    /** One header's value, when HEY sent it. */
    fun header(name: String): String? = headers[name]

    /** The body as text. A success whose body could not be read ([bodyError]) throws that error rather than answering an empty string. */
    fun text(): String {
        bodyError?.let { throw it }
        return body.decodeToString()
    }

    /**
     * Decodes the body as JSON. A success whose body could not be read throws [bodyError]. A body that will not decode is an error that still says what
     * HEY answered: the status, and the request id when the answer named one.
     */
    fun <T> json(deserializer: DeserializationStrategy<T>): T {
        bodyError?.let { throw it }
        if (body.isEmpty()) throw refusal("empty response body")
        return try {
            heyJson.decodeFromString(deserializer, text())
        } catch (error: SerializationException) {
            throw undecodable(error)
        } catch (error: IllegalArgumentException) {
            throw undecodable(error)
        }
    }

    /**
     * The error for a body that will not decode. It says where the body went wrong — the
     * field, the path, the offset — and never what the body held: the decoder's own message
     * quotes the input, and a body can carry an address or a name, so neither the message
     * nor the exception that carried it is kept.
     */
    private fun undecodable(error: Exception): HeyException.Api =
        answerError { status, requestId -> HeyException.Api("unexpected JSON in the response", httpStatus = status, hint = decodeHint(error.message), retryable = false, requestId = requestId) }

    /** Decodes the body as [T]. */
    inline fun <reified T> json(): T = json(serializer<T>())

    /**
     * The one way a convenience makes an error of an answer it reads itself — a redirect it
     * takes as a refusal, an answer that names nothing it can read: [build] makes it from this
     * answer's status and request id, and it gains, when this answers a keyed create, the key
     * the create went out with ([idempotencyKey]). The key is the call's, recorded on the
     * answer, so it does not depend on where in the call the error is built
     * (docs/write-consistency.md, "The key on other errors"). Only this file reads an answer's
     * request id, and every error this file makes goes through here or [keyed]:
     * `AnswerErrorGuardTest` holds the services and this file to it.
     */
    internal fun <E : HeyException> answerError(build: (status: Int, requestId: String?) -> E): E =
        build(status, header("X-Request-Id")).also { if (it.idempotencyKey == null) it.idempotencyKey = idempotencyKey }

    /** [error], made elsewhere of this answer, with this answer's key when it has none: a copy, so the error itself is left as it was. */
    private fun keyed(error: HeyException): HeyException =
        if (idempotencyKey != null && error.idempotencyKey == null) error.keyedCopy(idempotencyKey, unretryable = false) else error

    /** [answerError] for a [HeyException.Api] with this answer's status and [message], not retryable. */
    internal fun refusal(message: String): HeyException.Api =
        answerError { status, requestId -> HeyException.Api(message, httpStatus = status, retryable = false, requestId = requestId) }
}

/**
 * What a decoder's message says about where it stopped, with the input it quotes left out:
 * a required field it names, the path it reached, the offset it reached.
 */
internal fun decodeHint(message: String?): String {
    if (message == null) return "body does not decode"
    // The decoder quotes the input after "JSON input:"; only what comes before is its own
    // diagnostic, and only names shaped like the model's — a field, a path of fields and
    // indexes — are taken from that, since a map key in a path is the body's.
    val diagnostic = message.substringBefore("JSON input")
    val parts = mutableListOf<String>()
    Regex("Field '([A-Za-z0-9_]+)' is required")
        .find(diagnostic)
        ?.let { parts += "missing required field '${it.groupValues[1]}'" }
    Regex("path: (\\$(?:\\.[A-Za-z0-9_]+|\\[\\d+\\])*)(?=[\\s,]|$)").find(diagnostic)?.let { parts += "at path ${it.groupValues[1]}" }
    Regex("offset (\\d+)").find(diagnostic)?.let { parts += "at offset ${it.groupValues[1]}" }
    return if (parts.isEmpty()) "body does not decode" else "body does not decode: " + parts.joinToString(", ")
}
