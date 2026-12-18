package com.basecamp.hey

/**
 * How one call is sent, without a client of its own for it. Every generated operation takes
 * them as its last argument, defaulting to [Default], which changes nothing:
 *
 * ```kotlin
 * val status = client.accounts.getPaidStatus(accountId, requestOptions = RequestOptions(noCache = true))
 * ```
 *
 * They reach every request the call makes — each attempt, the resend after a refreshed 401,
 * and each page walked on from the page it answers ([nextPage], [eachPage], [pages]) — and
 * nothing past the call. A request built by hand takes them with [Operation.requestOptions].
 *
 * Each option can only take something away from how the client would send the call, never
 * add to it: no option makes the client resend a request it would not have resent, or answer
 * from a cache it would not have consulted.
 */
data class RequestOptions(
    /**
     * Keeps the call's reads away from the response cache: nothing is looked up, no
     * `If-None-Match` is sent from it, and nothing the call reads is stored. For a read whose
     * ETag covers less than the body it answers, which a 304 must not answer from what the
     * cache holds. A client without a cache is unchanged by it.
     */
    val noCache: Boolean = false,
    /**
     * Sends each request of the call once on a failure the client would otherwise resend: a
     * retryable status (429, 503 and the like) or no answer at all. A 401 that a credential
     * refresh answered is still sent once more, since HEY did not act on it. For a write that
     * must not go out twice even where its operation's policy would resend it.
     */
    val noRetry: Boolean = false,
) {
    companion object {
        /** No options: the call is sent as the client is configured. */
        val Default: RequestOptions = RequestOptions()
    }
}
