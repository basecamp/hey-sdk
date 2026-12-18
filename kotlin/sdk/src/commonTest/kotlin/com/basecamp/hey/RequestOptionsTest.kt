package com.basecamp.hey

import com.basecamp.hey.generated.*
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

@OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
class RequestOptionsTest {
    private val once = RequestOptions(noRetry = true)
    private val uncached = RequestOptions(noCache = true)

    @Test
    fun noRetrySendsOnceWhatThePolicyWouldResend() = runTest {
        val hey = mockHey(status(503), ok("[]"))
        val error = assertFailsWith<HeyException.Api> { hey.client().boxes.list(requestOptions = once) }
        assertEquals(503, error.httpStatus)
        assertEquals(1, hey.requests.size)

        val resent = mockHey(status(503), ok("[]"))
        resent.client().boxes.list()
        assertEquals(2, resent.requests.size, "without it the same read is resent")
    }

    @Test
    fun noRetryTakesAnIdempotentWriteDownToOneSend() = runTest {
        val hey = mockHey(status(503), ok(""))
        assertFailsWith<HeyException.Api> { hey.client().extenzions.delete(1, 2, requestOptions = once) }
        assertEquals(1, hey.requests.size)
    }

    @Test
    fun noRetryStillResendsA401ARefreshAnswered() = runTest {
        val credentials = object : TokenProvider {
            var token = "stale"
            var refreshes = 0
            override suspend fun accessToken(): String = token
            override suspend fun refresh(): Boolean {
                refreshes += 1
                token = "fresh"
                return true
            }
        }
        val hey = mockHey(status(401), ok("[]"))
        hey.client { accessToken(credentials) }.boxes.list(requestOptions = once)
        assertEquals(2, hey.requests.size)
        assertEquals(1, credentials.refreshes)
    }

    @Test
    fun noCacheNeitherConsultsNorFillsTheCache() = runTest {
        val tagged = mapOf("ETag" to "\"v1\"")
        val hey = mockHey(
            ok("[]", tagged),
            ok("[]", tagged),
            ok("[]", tagged),
            status(304, headers = tagged),
        )
        val client = hey.client { enableCache = true }
        client.boxes.list(requestOptions = uncached)
        client.boxes.list()
        client.boxes.list(requestOptions = uncached)
        client.boxes.list()
        assertEquals(listOf(null, null, null, "\"v1\""), hey.requests.map { it.header("If-None-Match") })
    }

    @Test
    fun theOptionsGoWithEveryPageOfTheWalk() = runTest {
        val hey = mockHey(
            ok("[]", mapOf("Link" to "</contacts.json?page=2>; rel=\"next\"")),
            status(503),
            ok("[]"),
        )
        val client = hey.client()
        val first = client.contacts.list(requestOptions = once)
        assertFailsWith<HeyException.Api> { client.nextPage(first) }
        assertEquals(2, hey.requests.size)
    }

    @Test
    fun theDefaultChangesNothing() {
        assertEquals(RequestOptions(), RequestOptions.Default)
        assertEquals(false, RequestOptions.Default.noCache)
        assertEquals(false, RequestOptions.Default.noRetry)
    }
}
