package com.basecamp.hey

import com.basecamp.hey.generated.*
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import kotlinx.coroutines.test.runTest
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Duration.Companion.microseconds
import kotlin.time.Duration.Companion.milliseconds
import kotlin.test.Test
import kotlin.test.assertContains
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

class ClientBuilderTest {
    private val engine = MockEngine { respond("[]") }

    @Test
    fun plainHttpIsRefusedOffThisMachine() {
        val error = assertFailsWith<HeyException.Usage> {
            HeyClient {
                accessToken("token")
                baseUrl = "http://evil.example.com"
                this.engine = this@ClientBuilderTest.engine
            }
        }
        assertEquals(HeyException.CODE_USAGE, error.code)
        assertContains(error.message!!, "must use HTTPS")
    }

    @Test
    fun plainHttpIsAllowedOnLocalhost() {
        for (base in listOf("http://localhost:3000", "http://127.0.0.1:8080", "http://app.localhost", "https://app.hey.com")) {
            val client = HeyClient {
                accessToken("token")
                baseUrl = base
                this.engine = this@ClientBuilderTest.engine
            }
            assertEquals(base, client.baseUrl.toString().trimEnd('/'))
        }
    }

    @Test
    fun credentialsAreRequired() {
        assertFailsWith<HeyException.Usage> { HeyClient { engine = this@ClientBuilderTest.engine } }
        assertFailsWith<HeyException.Usage> {
            HeyClient {
                accessToken("token")
                auth(BearerAuth(StaticTokenProvider("other")))
            }
        }
    }

    @Test
    fun aBlankTokenIsAUsageError() {
        // An unset environment variable hands over "", and the failure is the one every
        // other mistake in the setup is, not a bare IllegalArgumentException.
        for (blank in listOf("", "   ", "\t\n")) {
            val fromBuilder = assertFailsWith<HeyException.Usage> { HeyClient { accessToken(blank); engine = this@ClientBuilderTest.engine } }
            assertEquals(HeyException.CODE_USAGE, fromBuilder.code)
            assertEquals("Access token must not be blank", fromBuilder.message)
            val direct = assertFailsWith<HeyException.Usage> { StaticTokenProvider(blank) }
            assertEquals("Access token must not be blank", direct.message)
        }
    }

    @Test
    fun aConfigBuiltByHandIsCheckedTheSameWay() {
        // HeyConfig is meant to come from the builder, but a caller who constructs or copies
        // one meets the same usage error rather than a bare IllegalArgumentException.
        val bad = assertFailsWith<HeyException.Usage> { HeyConfig(maxPages = 0) }
        assertContains(bad.message!!, "maxPages")
        assertFailsWith<HeyException.Usage> { HeyConfig().copy(maxRetryDelay = (-1).seconds) }
    }

    @Test
    fun theSettingsAreChecked() {
        assertFailsWith<HeyException.Usage> { HeyClient { accessToken("t"); maxPages = 0; engine = this@ClientBuilderTest.engine } }
        assertFailsWith<HeyException.Usage> { HeyClient { accessToken("t"); maxRetries = -1; engine = this@ClientBuilderTest.engine } }
        assertFailsWith<HeyException.Usage> { HeyClient { accessToken("t"); timeout = kotlin.time.Duration.ZERO; engine = this@ClientBuilderTest.engine } }
        assertFailsWith<HeyException.Usage> { HeyClient { accessToken("t"); baseUrl = "not a url" } }
    }

    @Test
    fun theUserAgentNamesTheSdkAndTheApiContract() {
        assertEquals("hey-sdk-kotlin/${HeyConfig.VERSION} (api:${HeyConfig.API_VERSION})", HeyConfig.DEFAULT_USER_AGENT)
        assertTrue(Regex("\\d{4}-\\d{2}-\\d{2}").matches(HeyConfig.API_VERSION))
    }

    @Test
    fun closingADerivedClientLeavesTheTransportToTheRoot() = runTest {
        val hey = mockHey(ok(IDENTITY), ok(IDENTITY), ok("[]"), ok("[]"))
        val root = hey.client()
        val work = root.forAccount(42)
        val other = root.forAccount(42)
        work.close()
        other.boxes.list()
        root.boxes.list()
        assertEquals(4, hey.requests.size, "the root and a sibling still send after a derived client is closed")
        root.close()
        val error = assertFailsWith<HeyException.Usage> { root.boxes.list() }
        assertEquals("client is closed", error.message)
        assertFailsWith<HeyException.Usage> { other.boxes.list() }
    }

    @Test
    fun aRetryWaitHasToBeOneTheClientCanWait() {
        assertFailsWith<HeyException.Usage> { HeyClient { accessToken("t"); engine = this@ClientBuilderTest.engine; maxRetryJitter = Duration.INFINITE } }
        assertFailsWith<HeyException.Usage> { HeyClient { accessToken("t"); engine = this@ClientBuilderTest.engine; maxRetryDelay = (-1).seconds } }
        assertFailsWith<HeyException.Usage> { HeyClient { accessToken("t"); engine = this@ClientBuilderTest.engine; baseRetryDelay = Duration.INFINITE } }
        HeyClient { accessToken("t"); engine = this@ClientBuilderTest.engine; maxRetryJitter = Duration.ZERO }.close()
    }

    @Test
    fun aTimeoutBelowAMillisecondIsRefusedAsAUsageError() {
        val error = assertFailsWith<HeyException.Usage> { HeyClient { accessToken("t"); engine = this@ClientBuilderTest.engine; timeout = 500.microseconds } }
        assertTrue(error.message!!.contains("millisecond"), error.message)
        HeyClient { accessToken("t"); engine = this@ClientBuilderTest.engine; timeout = 1.milliseconds }.close()
    }

    @Test
    fun aBaseUrlIsAnOriginAndAPathPrefixAndNothingMore() {
        for (base in listOf("https://app.hey.com?filtered_account_id=42", "https://user:pass@app.hey.com", "https://app.hey.com/#fragment")) {
            val error = assertFailsWith<HeyException.Usage> { HeyClient { accessToken("t"); engine = this@ClientBuilderTest.engine; baseUrl = base } }
            assertEquals(false, error.message!!.contains("pass") || error.message!!.contains("42") || error.message!!.contains("#fragment"), "the refusal names the origin, not what was refused: ${error.message}")
        }
        HeyClient { accessToken("t"); engine = this@ClientBuilderTest.engine; baseUrl = "https://app.hey.com/prefix" }.close()
    }

    @Test
    fun theDispatchersAnAppHandsAreTheOnesTheClientKeeps() {
        val io = CountingDispatcher(kotlinx.coroutines.Dispatchers.Default)
        val background = CountingDispatcher(kotlinx.coroutines.Dispatchers.Default)
        val client = HeyClient {
            accessToken("token")
            engine = this@ClientBuilderTest.engine
            ioDispatcher = io
            backgroundDispatcher = background
        }
        assertTrue(client.shared.io === io)
        assertTrue(client.shared.scope.coroutineContext[kotlin.coroutines.ContinuationInterceptor] === background)
    }
}
