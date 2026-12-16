package com.basecamp.hey

import com.basecamp.hey.generated.*
import com.basecamp.hey.generated.models.ContactPayload
import com.basecamp.hey.generated.models.CreateContactRequestContent
import io.ktor.client.request.HttpRequestBuilder
import io.ktor.client.request.header
import io.ktor.http.HttpHeaders
import io.ktor.http.encodedPath
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertContains
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.time.Duration

class RedirectTest {
    /** A strategy that signs with headers of its own naming, as a custom [AuthStrategy] may. */
    private class ApiKeyAuth : AuthStrategy {
        override suspend fun authenticate(request: HttpRequestBuilder) {
            request.header("X-Api-Key", "key-123")
            request.header(HttpHeaders.Authorization, "Bearer secret")
            request.header(HttpHeaders.Cookie, "session=abc")
        }
    }

    private fun client(hey: MockHey): HeyClient = HeyClient {
        auth(ApiKeyAuth())
        engine = hey.engine
        timeout = Duration.INFINITE
        maxRetryJitter = Duration.ZERO
    }

    @Test
    fun aHopToAnotherOriginGoesOutWithoutAnyHeaderTheStrategySet() = runTest {
        val hey = mockHey(status(302, headers = mapOf("Location" to "https://files.example.com/boxes.json")), ok("[]"))
        client(hey).boxes.list()

        assertEquals(2, hey.requests.size)
        val hop = hey.requests[1]
        assertEquals("files.example.com", hop.url.host)
        assertNull(hop.header("X-Api-Key"))
        assertNull(hop.header("Authorization"))
        assertNull(hop.header("Cookie"))
        assertEquals("application/json", hop.header("Accept"))
        assertEquals(HeyConfig.DEFAULT_USER_AGENT, hop.header("User-Agent"))
    }

    @Test
    fun aHopOnTheSameOriginKeepsThem() = runTest {
        val hey = mockHey(status(302, headers = mapOf("Location" to "/boxes/all.json")), ok("[]"))
        client(hey).boxes.list()

        val hop = hey.requests[1]
        assertEquals("/boxes/all.json", hop.path)
        assertEquals("key-123", hop.header("X-Api-Key"))
        assertEquals("Bearer secret", hop.header("Authorization"))
        assertEquals("session=abc", hop.header("Cookie"))
    }

    @Test
    fun aHopOnHeyKeepsTheAccountScopeWhateverTheLocationSaid() = runTest {
        val hey = mockHey(
            ok(IDENTITY),
            status(302, headers = mapOf("Location" to "/boxes/all.json")),
            ok("[]"),
            status(302, headers = mapOf("Location" to "/boxes/all.json?filtered_account_id=7")),
            ok("[]"),
        )
        val work = hey.client().forAccount(42)
        work.boxes.list()
        work.boxes.list()

        assertEquals("42", hey.requests[1].query("filtered_account_id"))
        assertEquals("42", hey.requests[2].query("filtered_account_id"), "the hop is scoped when the Location leaves the filter off")
        assertEquals("42", hey.requests[4].query("filtered_account_id"), "and when the Location names another account")
        assertEquals(listOf("42"), hey.requests[4].url.parameters.getAll("filtered_account_id"))
    }

    @Test
    fun aHopOffHeyCarriesNoAccountScope() = runTest {
        val hey = mockHey(ok(IDENTITY), status(302, headers = mapOf("Location" to "https://files.example.com/export.json")), ok("[]"))
        hey.client().forAccount(42).boxes.list()
        assertNull(hey.requests[2].query("filtered_account_id"))
    }

    @Test
    fun aRedirectNeitherCarriesNorTakesTheCacheEntryOfTheUrlAskedFor() = runTest {
        val hey = mockHey(
            ok("""{"which":"a"}""", mapOf("ETag" to "\"x\"")),
            status(302, headers = mapOf("Location" to "/b.json")),
            ok("""{"which":"b"}""", mapOf("ETag" to "\"x\"")),
            status(304, headers = mapOf("ETag" to "\"x\"")),
        )
        val client = hey.client { enableCache = true }
        val a = client.request(Method.GET, "/a")
        assertEquals("""{"which":"a"}""", client.execute(a).text())
        assertEquals("""{"which":"b"}""", client.execute(client.request(Method.GET, "/a")).text(), "the answer reached through the redirect is b's")
        assertNull(hey.requests[2].header("If-None-Match"), "b is not asked to validate a's entry")
        assertEquals("/b.json", hey.requests[2].path)
        assertEquals("""{"which":"a"}""", client.execute(client.request(Method.GET, "/a")).text(), "a's entry is still a's, not b's")
        assertEquals("\"x\"", hey.requests[3].header("If-None-Match"))
    }

    @Test
    fun a401FromAHopThatCarriedNoCredentialsRefreshesNothing() = runTest {
        var refreshes = 0
        val hey = mockHey(status(302, headers = mapOf("Location" to "https://files.example.com/export.json")), status(401), ok("[]"))
        val client = HeyClient {
            accessToken(object : TokenProvider {
                override suspend fun accessToken(): String = "token"
                override suspend fun refresh(): Boolean {
                    refreshes += 1
                    return true
                }
            })
            engine = hey.engine
            timeout = Duration.INFINITE
        }
        assertFailsWith<HeyException.Auth> { client.boxes.list() }
        assertEquals(0, refreshes, "HEY's credentials were not the ones rejected")
        assertEquals(2, hey.requests.size, "and nothing is sent again")
    }

    /** A strategy that signs the method and path, as an HMAC scheme does: a hop to another URL needs a signature of its own. */
    private class SigningAuth : AuthStrategy {
        override suspend fun authenticate(request: HttpRequestBuilder) {
            request.header("X-Signature", "${request.method.value} ${request.url.encodedPath}")
        }
    }

    @Test
    fun aHopOnTheSameOriginIsSignedForWhereItGoes() = runTest {
        val hey = mockHey(
            status(302, headers = mapOf("Location" to "/boxes/all.json")),
            ok("[]"),
            status(302, headers = mapOf("Location" to "https://files.example.com/export.json")),
            ok("[]"),
        )
        val client = HeyClient {
            auth(SigningAuth())
            engine = hey.engine
            timeout = Duration.INFINITE
        }
        client.boxes.list()
        assertEquals("GET /boxes.json", hey.requests[0].header("X-Signature"))
        assertEquals("GET /boxes/all.json", hey.requests[1].header("X-Signature"), "signed again for the URL the hop goes to")

        client.boxes.list()
        assertNull(hey.requests[3].header("X-Signature"), "a hop off the origin is never signed")
    }

    @Test
    fun aStrategyThatCannotSignAHopFailsAsItselfAndIsNotResent() = runTest {
        var signings = 0
        val failing = object : AuthStrategy {
            override suspend fun authenticate(request: HttpRequestBuilder) {
                signings += 1
                if (signings > 1) throw IllegalStateException("signer offline")
                request.header("X-Signature", "ok")
            }
        }
        val hey = mockHey(status(302, headers = mapOf("Location" to "/boxes/all.json")), ok("[]"))
        val log = mutableListOf<String>()
        val client = HeyClient {
            auth(failing)
            engine = hey.engine
            timeout = Duration.INFINITE
            hooks = object : HeyHooks {
                override fun onRetry(info: RequestInfo, attempt: Int, error: Throwable, delayMs: Long) { log += "retry" }
                override fun onRequestEnd(info: RequestInfo, result: RequestResult) { log += "request:${result.error?.message}" }
                override fun onOperationEnd(info: OperationInfo, result: OperationResult) { log += "operation:${result.error?.message}" }
            }
        }
        val error = assertFailsWith<IllegalStateException> { client.boxes.list() }
        assertEquals("signer offline", error.message)
        assertEquals(1, hey.requests.size, "the hop is never sent and nothing is resent")
        assertEquals(listOf("request:signer offline", "operation:signer offline"), log)
    }

    // Only User-Agent and Accept go on once the chain leaves its origin: an allowlist, so a
    // header the SDK cannot name — the caller's own, HEY's content version — stays behind too.
    @Test
    fun aHopToAnotherOriginCarriesOnlyTheAllowlistedHeaders() = runTest {
        val hey = mockHey(status(302, headers = mapOf("Location" to "https://files.example.com/thing.json")), ok("{}"))
        val client = client(hey)
        client.execute(client.request(Method.GET, "/thing").header("X-Caller-Secret", "c4ller"))

        val hop = hey.requests[1]
        assertEquals("files.example.com", hop.url.host)
        assertEquals(setOf("accept", "user-agent"), hop.headers.names().map { it.lowercase() }.toSet() - IGNORED, "only these: ${hop.headers.entries()}")
        assertNull(hop.header("X-Caller-Secret"))
        assertNull(hop.header(CONTENT_VERSION_HEADER))
    }

    // A strategy may put its credential under a name the allowlist keeps: it still stays behind.
    @Test
    fun anAllowlistedHeaderTheStrategySetDoesNotLeaveTheOrigin() = runTest {
        val hey = mockHey(status(302, headers = mapOf("Location" to "https://files.example.com/thing.json")), ok("{}"))
        val client = HeyClient {
            auth(object : AuthStrategy {
                override suspend fun authenticate(request: HttpRequestBuilder) { request.headers[HttpHeaders.UserAgent] = "agent/secret" }
            })
            engine = hey.engine
            timeout = Duration.INFINITE
        }
        client.execute(client.request(Method.GET, "/thing"))

        assertEquals("agent/secret", hey.requests[0].header("User-Agent"))
        assertEquals("files.example.com", hey.requests[1].url.host)
        assertEquals(false, hey.requests[1].headers.entries().any { (_, values) -> values.any { "secret" in it } })
    }

    @Test
    fun aHopOnTheSameOriginKeepsTheCallersHeaders() = runTest {
        val hey = mockHey(status(302, headers = mapOf("Location" to "/moved.json")), ok("{}"))
        val client = client(hey)
        client.execute(client.request(Method.GET, "/thing").header("X-Caller-Secret", "c4ller"))

        assertEquals("c4ller", hey.requests[1].header("X-Caller-Secret"))
        assertEquals(HeyConfig.CONTENT_VERSION, hey.requests[1].header(CONTENT_VERSION_HEADER))
    }

    // Once the chain has left HEY, a hop that comes back is no less a hop someone else chose:
    // nothing the request carried at the start, nor the credentials, comes back with it.
    @Test
    fun theAllowlistHoldsOnAHopThatComesBack() = runTest {
        val hey = mockHey(
            status(302, headers = mapOf("Location" to "https://files.example.com/a.json")),
            status(302, headers = mapOf("Location" to "https://app.hey.com/back.json")),
            ok("{}"),
        )
        val client = client(hey)
        client.execute(client.request(Method.GET, "/thing").header("X-Caller-Secret", "c4ller"))

        assertEquals(listOf("app.hey.com", "files.example.com", "app.hey.com"), hey.requests.map { it.url.host })
        val back = hey.requests[2]
        assertEquals(setOf("accept", "user-agent"), back.headers.names().map { it.lowercase() }.toSet() - IGNORED, "only these: ${back.headers.entries()}")
        assertNull(back.header("Authorization"))
        assertNull(back.header("X-Api-Key"))
    }

    // A Location naming a username or a password is never followed, on any origin: the hop would
    // send them as Basic credentials. The 3xx is the answer, an error naming nothing of the
    // Location. An empty userinfo counts too, which a parser may drop.
    @Test
    fun aLocationCarryingUserinfoIsTheAnswerAndNeverSent() = runTest {
        for (location in listOf(
            "https://user:pw5ecret@elsewhere.example/x?sig=S1GNED",
            "https://user@app.hey.com/boxes/7.json",
            "https://:pw5ecret@app.hey.com/boxes/7.json",
            "https://:@elsewhere.example/x",
            "https://@elsewhere.example/x",
            "//user:pw5ecret@elsewhere.example/x",
        )) {
            val hey = mockHey(status(302, headers = mapOf("Location" to location)), ok("{}"))
            val error = assertFailsWith<HeyException.Api>(location) { hey.client().boxes.get(7) }
            assertEquals(302, error.httpStatus, location)
            assertEquals(false, error.retryable, location)
            assertEquals(1, hey.requests.size, "$location is not followed")
            val said = "${error.message} ${error.hint}"
            assertFalse("pw5ecret" in said || "user" in said || "S1GNED" in said || "elsewhere" in said, said)
        }
    }

    @Test
    fun anAtSignInTheLocationsPathOrQueryIsNoUserinfo() = runTest {
        val hey = mockHey(status(302, headers = mapOf("Location" to "/boxes/a@b.json?who=c@d")), ok("{}"))
        val client = hey.client()
        client.execute(client.request(Method.GET, "/thing"))
        assertEquals(2, hey.requests.size)
    }

    @Test
    fun aRedirectToNowhereIsTheAnswer() = runTest {
        for (location in listOf("", "   ")) {
            val hey = mockHey(status(302, headers = mapOf("Location" to location)))
            val error = assertFailsWith<HeyException.Api> { hey.client().boxes.get(7) }
            assertEquals(302, error.httpStatus)
            assertEquals(1, hey.requests.size, "a redirect that names nowhere is not followed anywhere")
        }
    }

    @Test
    fun aHopFromHttpsDownToHttpIsTheAnswerAndNothingIsResentInTheClear() = runTest {
        for (status in listOf(301, 302, 303, 307, 308)) {
            for (location in listOf("http://files.example.com/thing.json", "http://localhost:3000/thing.json", "HTTP://files.example.com/thing.json")) {
                val hey = mockHey(status(status, headers = mapOf("Location" to location)), ok("{}"))
                val client = hey.client()
                val error = assertFailsWith<HeyException.Api>("$status to $location") {
                    client.execute(client.request(Method.PUT, "/thing").jsonBody("""{"secret":"BODY"}"""))
                }
                assertEquals(status, error.httpStatus)
                assertEquals(false, error.retryable)
                assertEquals(1, hey.requests.size, "a $status to $location is never followed")
                assertFalse(error.message!!.contains("thing.json"), "the error names nothing of the Location")
            }
        }
    }

    @Test
    fun fromAPlainHttpBaseOnThisMachineAHopStaysHttpOnlyOnThisMachine() = runTest {
        val local = mockHey(status(302, headers = mapOf("Location" to "http://localhost:3000/moved.json")), ok("{}"))
        val localClient = local.client { baseUrl = "http://localhost:3000" }
        localClient.execute(localClient.request(Method.GET, "/thing"))
        assertEquals(2, local.requests.size, "http to http on this machine is no downgrade")

        val away = mockHey(status(302, headers = mapOf("Location" to "http://files.example.com/moved.json")), ok("{}"))
        val awayClient = away.client { baseUrl = "http://localhost:3000" }
        val error = assertFailsWith<HeyException.Usage> { awayClient.execute(awayClient.request(Method.GET, "/thing")) }
        assertContains(error.message!!, "must use HTTPS")
        assertEquals(1, away.requests.size)
    }

    @Test
    fun aDowngradeOnALaterHopIsRefusedToo() = runTest {
        val hey = mockHey(
            status(302, headers = mapOf("Location" to "https://files.example.com/a.json")),
            status(307, headers = mapOf("Location" to "http://files.example.com/b.json")),
            ok("{}"),
        )
        val error = assertFailsWith<HeyException.Api> { hey.client().boxes.get(7) }
        assertEquals(307, error.httpStatus)
        assertEquals(2, hey.requests.size, "the first hop stays on https and is followed; the second is not")
    }

    // A write's redirect is never followed, on its own origin as on any other: the 3xx is the
    // answer, a non-retryable error carrying its status, and nothing goes to the Location
    // (basecamp-sdk SPEC §13 "Redirect Handling"). Followed, a 301, 302 or 303 would read the
    // page it points at as the write's answer, and a 307 or 308 would send the write again there.
    // Nor is it sent again for a refreshed token or a refused proof: there was no hop to refuse.
    @Test
    fun aWritesRedirectIsItsAnswer() = runTest {
        for (method in listOf(Method.POST, Method.PUT, Method.PATCH, Method.DELETE)) {
            for (status in listOf(301, 302, 303, 307, 308)) {
                for (location in listOf("/moved.json", "https://elsewhere.example.com/moved.json")) {
                    val hey = mockHey(status(status, headers = mapOf("Location" to location)), ok("{}"))
                    val client = hey.client()
                    val error = assertFailsWith<HeyException.Api>("$method $status to $location") {
                        client.execute(client.request(method, "/thing").jsonBody("""{"a":1}"""))
                    }
                    assertEquals(status, error.httpStatus)
                    assertEquals(false, error.retryable)
                    assertEquals(listOf(method.name), hey.requests.map { it.method }, "$method $status to $location is never followed")
                }
            }
        }
        val hey = mockHey(status(303, headers = mapOf("Location" to "/contacts/1.json")), ok("""{"id":1}"""))
        val error = assertFailsWith<HeyException.Api> {
            hey.client().contacts.create(
                CreateContactRequestContent(contact = ContactPayload(name = "Jane", emailAddress = SensitiveString("jane@example.com"))),
            )
        }
        assertEquals(303, error.httpStatus)
        assertEquals(listOf("POST"), hey.requests.map { it.method }, "a generated write follows none either")
    }

    /** Headers an engine or Ktor adds of its own, which no hop's allowlist decides. */
    private val IGNORED = setOf("accept-charset", "content-length")
}
