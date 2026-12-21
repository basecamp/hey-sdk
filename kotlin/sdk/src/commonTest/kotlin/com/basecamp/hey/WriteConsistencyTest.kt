package com.basecamp.hey

import com.basecamp.hey.generated.*
import com.basecamp.hey.generated.models.CreateMessageRequestContent
import com.basecamp.hey.generated.models.HabitPayload
import com.basecamp.hey.generated.models.HabitRequestContent
import com.basecamp.hey.generated.models.MessagePayload
import com.basecamp.hey.services.MessageContent
import io.ktor.client.network.sockets.ConnectTimeoutException
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertSame
import kotlin.test.assertTrue
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.TestTimeSource
import kotlinx.coroutines.test.runTest
import kotlinx.io.IOException

@OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
class WriteConsistencyTest {
    private val habit = HabitRequestContent(calendarHabit = HabitPayload(name = "Morning run"))
    private val created = """{"id":789,"type":"Calendar::Habit","title":"Morning run"}"""
    private val message = CreateMessageRequestContent(actingSenderId = 1, message = MessagePayload("Hello", "World"))
    private val honoured = mapOf("Idempotency-Key-Honored" to "?1")

    private fun lost(): Answer = Answer(0, failure = IOException("connection reset"))

    // -- The jar --------------------------------------------------------------------------

    @Test
    fun overlappingWritesAnsweredInReverseOrderKeepBothTokens() {
        val jar = FreshAfterJar()
        jar.capture("tok-second")
        jar.capture("tok-first")
        assertEquals(listOf("tok-second", "tok-first"), jar.tokens())
        // A write built after both answered replaces neither: a token names only the writes its
        // minting primary had made, so it need not cover theirs.
        jar.capture("tok-third")
        assertEquals(listOf("tok-second", "tok-first", "tok-third"), jar.tokens())
    }

    @Test
    fun aRepeatedTokenIsHeldOnce() {
        val jar = FreshAfterJar()
        jar.absorb("tok")
        jar.absorb("tok")
        assertEquals(listOf("tok"), jar.tokens())
    }

    @Test
    fun theJarHoldsFourTokensAndDropsTheOldest() {
        val jar = FreshAfterJar()
        for (index in 1..5) jar.absorb("tok-$index")
        assertEquals(listOf("tok-2", "tok-3", "tok-4", "tok-5"), jar.tokens())
    }

    @Test
    fun aReadCarriesAtMost2048BytesOfTokensDroppingTheOldest() = runTest {
        val hey = mockHey(ok("[]"))
        val client = hey.client()
        val tokens = ('a'..'d').map { it.toString().repeat(FreshAfterJar.MAX_TOKEN_LENGTH) }
        tokens.forEach(client.freshAfter::absorb)
        client.boxes.list()
        val sent = hey.requests.single().header("Fresh-After")!!
        assertTrue(sent.length <= 2048, "sent ${sent.length} bytes")
        assertEquals(tokens.drop(1).joinToString(", "), sent, "four 512-byte tokens and their separators pass 2,048 bytes, so the oldest goes")
        assertEquals(4, client.freshAfter.tokens().size, "the jar itself keeps all four")
    }

    @Test
    fun aTokenExpires15SecondsAfterItArrived() {
        val clock = TestTimeSource()
        val jar = FreshAfterJar(clock)
        jar.absorb("tok")
        clock += 14_999.milliseconds
        assertEquals(listOf("tok"), jar.tokens())
        clock += 1.milliseconds
        assertEquals(emptyList(), jar.tokens())
    }

    @Test
    fun absorbTakesAValidTokenAndRefusesAnyOther() = runTest {
        val hey = mockHey(ok("[]"), ok("[]"))
        val client = hey.client()
        assertFailsWith<HeyException.Usage> { client.freshAfter.absorb("") }
        assertFailsWith<HeyException.Usage> { client.freshAfter.absorb("a b") }
        assertFailsWith<HeyException.Usage> { client.freshAfter.absorb("x".repeat(513)) }
        client.freshAfter.absorb("v1.from-a-webview")
        client.boxes.list()
        assertEquals("v1.from-a-webview", hey.requests[0].header("Fresh-After"))
        assertEquals("no-cache", hey.requests[0].header("Cache-Control"))

        client.freshAfter.clear()
        client.boxes.list()
        assertNull(hey.requests[1].header("Fresh-After"))
        assertNull(hey.requests[1].header("Cache-Control"))
    }

    // -- Capture and attach -----------------------------------------------------------------

    @Test
    fun aWritesTokenRidesOnEveryPageOfAWalk() = runTest {
        val hey = mockHey(
            Answer(201, created, mapOf("Fresh-After" to "v1.tok-a")),
            ok("[]", mapOf("Link" to """<https://app.hey.com/boxes.json?page=2>; rel="next"""")),
            ok("[]"),
        )
        val client = hey.client()
        client.habits.create(habit)
        assertNull(hey.requests[0].header("Fresh-After"), "a write never carries a token")
        val first = client.boxes.list()
        client.nextPage(first)
        assertEquals("v1.tok-a", hey.requests[1].header("Fresh-After"))
        assertEquals("v1.tok-a", hey.requests[2].header("Fresh-After"), "the second page carries it too")
    }

    @Test
    fun requireHoldsEveryPageOfAWalk() = runTest {
        val hey = mockHey(
            ok("[]", mapOf("Freshness" to "fresh", "Link" to """<https://app.hey.com/boxes.json?page=2>; rel="next"""")),
            ok("[]", mapOf("Freshness" to "stale")),
        )
        val client = hey.client()
        client.freshAfter.absorb("tok")
        val first = client.boxes.list(requestOptions = RequestOptions(freshness = FreshnessMode.Require))
        val error = assertFailsWith<NotConfirmedException> { client.nextPage(first) }
        assertEquals("stale", error.freshness)
        assertEquals(200, error.httpStatus)
        assertFalse(error.retryable)
        assertEquals("not_confirmed", error.code)
        assertEquals(7, error.exitCode)
        assertEquals(2, hey.requests.size, "a read not confirmed is never resent")
    }

    @Test
    fun omitIsCarriedToTheNextPage() = runTest {
        val hey = mockHey(
            ok("[]", mapOf("Link" to """<https://app.hey.com/boxes.json?page=2>; rel="next"""")),
            ok("[]"),
        )
        val client = hey.client()
        client.freshAfter.absorb("tok")
        val first = client.boxes.list(requestOptions = RequestOptions(freshness = FreshnessMode.Omit))
        client.nextPage(first)
        assertNull(hey.requests[0].header("Fresh-After"))
        assertNull(hey.requests[1].header("Fresh-After"))
    }

    @Test
    fun anOffOriginResponseIsNotCapturedAndTheHopCarriesNoToken() = runTest {
        val hey = mockHey(
            status(302, headers = mapOf("Location" to "https://elsewhere.example/boxes.json")),
            ok("[]", mapOf("Fresh-After" to "v1.not-heys", "Idempotency-Key-Honored" to "?1")),
        )
        val client = hey.client()
        client.freshAfter.absorb("tok")
        client.boxes.list()
        assertEquals("tok", hey.requests[0].header("Fresh-After"))
        assertNull(hey.requests[1].header("Fresh-After"), "a hop off HEY's origin carries no token")
        assertNull(hey.requests[1].header("Cache-Control"))
        assertEquals(listOf("tok"), client.freshAfter.tokens(), "nor is another origin's token captured")
        assertEquals(IdempotencyUnknown, client.shared.idempotency.current, "nor does another origin's answer say anything of HEY's keys")
    }

    @Test
    fun aHopOnHeysOriginCarriesTheTokenItsRedirectBrought() = runTest {
        val hey = mockHey(
            status(302, headers = mapOf("Location" to "/boxes/elsewhere.json", "Fresh-After" to "v1.b")),
            ok("[]"),
        )
        val client = hey.client()
        client.freshAfter.absorb("v1.a")
        client.boxes.list()
        assertEquals(2, hey.requests.size)
        assertEquals("v1.a", hey.requests[0].header("Fresh-After"))
        assertEquals("/boxes/elsewhere.json", hey.requests[1].path)
        assertEquals("v1.a, v1.b", hey.requests[1].header("Fresh-After"), "the hop carries what the jar holds now")
        assertEquals("no-cache", hey.requests[1].header("Cache-Control"))
    }

    @Test
    fun anErrorAnswerIsCapturedToo() = runTest {
        val hey = mockHey(status(422, """{"error":"nope"}""", mapOf("Fresh-After" to "v1.tok-e")), ok("[]"))
        val client = hey.client()
        assertFailsWith<HeyException.Validation> { client.habits.create(habit) }
        client.boxes.list()
        assertEquals("v1.tok-e", hey.requests[1].header("Fresh-After"))
    }

    @Test
    fun theJarIsSharedWithAnAccountScopedClient() = runTest {
        val hey = mockHey(ok(IDENTITY), Answer(201, created, mapOf("Fresh-After" to "v1.scoped")), ok("[]"))
        val client = hey.client()
        val scoped = client.forAccount(42)
        assertSame(client.freshAfter, scoped.freshAfter)
        scoped.habits.create(habit)
        client.boxes.list()
        assertEquals("v1.scoped", hey.requests[2].header("Fresh-After"))
    }

    @Test
    fun aStaleAnswerIsReturnedButNeverStoredAndTheEntryStays() = runTest {
        val hey = mockHey(
            ok("""[{"id":1,"kind":"imbox","name":"Old"}]""", mapOf("ETag" to "\"v1\"")),
            ok("""[{"id":1,"kind":"imbox","name":"Stale"}]""", mapOf("ETag" to "\"v2\"", "Freshness" to "stale", "Cache-Control" to "no-store")),
            status(304),
        )
        val client = hey.client { enableCache = true }
        client.boxes.list()
        client.freshAfter.absorb("tok")
        assertEquals("Stale", client.boxes.list().value.single().name)
        assertEquals("\"v1\"", hey.requests[1].header("If-None-Match"), "a tokened read still revalidates")
        assertEquals("Old", client.boxes.list().value.single().name)
        assertEquals("\"v1\"", hey.requests[2].header("If-None-Match"), "the stale answer replaced nothing")
    }

    @Test
    fun requireReadsTheLive304NotTheStoredHeaders() = runTest {
        val hey = mockHey(
            ok("[]", mapOf("ETag" to "\"v1\"", "Freshness" to "fresh")),
            status(304, headers = mapOf("ETag" to "\"v1\"")),
            status(304, headers = mapOf("ETag" to "\"v1\"", "Freshness" to "fresh")),
        )
        val client = hey.client { enableCache = true }
        client.boxes.list()
        val require = RequestOptions(freshness = FreshnessMode.Require)
        val error = assertFailsWith<NotConfirmedException> { client.boxes.list(requestOptions = require) }
        assertEquals("unknown", error.freshness)
        assertEquals(304, error.httpStatus)
        client.boxes.list(requestOptions = require)
    }

    // -- Keys -----------------------------------------------------------------------------

    @Test
    fun aMintedKeyIsAQuotedLowercaseUuidV7CarryingTheInjectedClock() = runTest {
        val hey = mockHey(Answer(201, created))
        hey.client { wallClock = { 0x0190F3C27B1EL } }.habits.create(habit)
        val key = hey.requests.single().header("Idempotency-Key")!!
        assertTrue(Regex("^\"0190f3c2-7b1e-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\"$").matches(key), key)
    }

    @Test
    fun theUuidV7LayoutSetsVersionAndVariantOverTheRandomBits() {
        val key = IdempotencyKeys.mint(0x0190F3C27B1EL, ByteArray(10) { 0xFF.toByte() })
        assertEquals("\"0190f3c2-7b1e-7fff-bfff-ffffffffffff\"", key)
        assertEquals("\"00000000-0000-7000-8000-000000000000\"", IdempotencyKeys.mint(0, ByteArray(10)))
    }

    @Test
    fun aCallersKeyIsRefusedBeforeAnythingIsSent() = runTest {
        val hey = mockHey(Answer(201, created))
        val client = hey.client()
        for (bad in listOf("", "café", "x".repeat(258), "tab\there")) {
            assertFailsWith<HeyException.Usage> { client.habits.create(habit, RequestOptions(idempotencyKey = bad)) }
        }
        assertEquals(0, hey.requests.size)
        client.habits.create(habit, RequestOptions(idempotencyKey = "x".repeat(257)))
        assertEquals("x".repeat(257), hey.requests.single().header("Idempotency-Key"))
    }

    @Test
    fun aFormSendAndAnIdempotentPostCarryNoKey() = runTest {
        val hey = mockHey(ok("""{"id":12345,"type":"Calendar::Todo"}"""))
        hey.client().calendarTodos.complete(12345)
        assertNull(hey.requests.single().header("Idempotency-Key"))
    }

    // -- Keyed retry and the probe ----------------------------------------------------------

    @Test
    fun noRetryHoldsForAKeyedCreateOnAnHonouredOrigin() = runTest {
        val hey = mockHey(ok("[]", honoured), status(503, headers = honoured))
        val client = hey.client()
        client.boxes.list()
        assertFailsWith<HeyException.Api> { client.habits.create(habit, RequestOptions(noRetry = true)) }
        assertEquals(2, hey.requests.size)
    }

    @Test
    fun anHonouredOriginResendsUnderOneKey() = runTest {
        val hey = mockHey(ok("[]", honoured), lost(), Answer(201, created, honoured))
        val client = hey.client()
        client.boxes.list()
        client.habits.create(habit)
        assertEquals(3, hey.requests.size)
        assertEquals(hey.requests[1].header("Idempotency-Key"), hey.requests[2].header("Idempotency-Key"))
    }

    @Test
    fun aLostAnswerWithSupportUnknownProbesOnceAndResendsWhenHonoured() = runTest {
        val hey = mockHey(lost(), ok(IDENTITY, honoured), Answer(201, created, honoured))
        val client = hey.client()
        client.freshAfter.absorb("tok")
        client.habits.create(habit)
        assertEquals(listOf("/calendar/habits.json", "/identity.json", "/calendar/habits.json"), hey.requests.map { it.path })
        assertNull(hey.requests[1].header("Idempotency-Key"), "the probe carries no key")
        assertNull(hey.requests[1].header("Fresh-After"), "nor any token")
        assertEquals(hey.requests[0].header("Idempotency-Key"), hey.requests[2].header("Idempotency-Key"))
    }

    @Test
    fun aLostAnswerOnAnOriginThatDoesNotHonourKeysFailsWithTheKey() = runTest {
        val hey = mockHey(lost(), ok(IDENTITY))
        val error = assertFailsWith<HeyException.Network> {
            hey.client().habits.create(habit, RequestOptions(idempotencyKey = "key-lost"))
        }
        assertEquals(2, hey.requests.size)
        assertEquals("key-lost", error.idempotencyKey)
        assertFalse(error.retryable)
    }

    @Test
    fun aLaterAttemptsSigningFailureAfterALostAnswerNamesTheKey() = runTest {
        val hey = mockHey(ok("[]", honoured), lost())
        var signings = 0
        val credentials = object : TokenProvider {
            override suspend fun accessToken(): String {
                signings += 1
                if (signings > 2) throw HeyException.Network("issuer unreachable")
                return "token"
            }
            override suspend fun refresh(): Boolean = false
        }
        val client = hey.client { accessToken(credentials) }
        client.boxes.list()
        val error = assertFailsWith<HeyException.Network> { client.habits.create(habit, RequestOptions(idempotencyKey = "key-lost")) }
        assertEquals(2, hey.requests.size, "the resend was never signed")
        assertEquals("key-lost", error.idempotencyKey)
        assertFalse(error.retryable, "the create's first send may have happened")
    }

    @Test
    fun aSigningFailureBeforeAnythingWentOutIsLeftAsItWas() = runTest {
        val hey = mockHey()
        val refusal = HeyException.Network("issuer unreachable")
        val credentials = object : TokenProvider {
            override suspend fun accessToken(): String = throw refusal
            override suspend fun refresh(): Boolean = false
        }
        val error = assertFailsWith<HeyException.Network> {
            hey.client { accessToken(credentials) }.habits.create(habit, RequestOptions(idempotencyKey = "key-unsent"))
        }
        assertSame(refusal, error)
        assertTrue(error.retryable)
        assertNull(error.idempotencyKey)
        assertEquals(0, hey.requests.size)
    }

    @Test
    fun theProbeIsSkippedOnceTheOriginIsKnown() = runTest {
        val hey = mockHey(ok("[]"), lost())
        val client = hey.client()
        client.boxes.list()
        assertFailsWith<HeyException.Network> { client.habits.create(habit) }
        assertEquals(2, hey.requests.size)
    }

    @Test
    fun theProbeIsSkippedUnderNoRetry() = runTest {
        val hey = mockHey(lost())
        assertFailsWith<HeyException.Network> { hey.client().habits.create(habit, RequestOptions(noRetry = true)) }
        assertEquals(1, hey.requests.size)
    }

    @Test
    fun theProbeIsSkippedWithRetriesOff() = runTest {
        val hey = mockHey(lost())
        assertFailsWith<HeyException.Network> { hey.client { enableRetry = false }.habits.create(habit) }
        assertEquals(1, hey.requests.size)
    }

    @Test
    fun theProbeIsSkippedWhenTheConnectionWasNeverMade() = runTest {
        val hey = mockHey(Answer(0, failure = ConnectTimeoutException("connect timed out")))
        assertFailsWith<HeyException.Network> { hey.client().habits.create(habit) }
        assertEquals(1, hey.requests.size)
    }

    @Test
    fun anOpenWorldCreateIsNeverResentNorProbedFor() = runTest {
        val lostOne = mockHey(lost())
        val error = assertFailsWith<HeyException.Network> { lostOne.client().messages.create(message) }
        assertEquals(1, lostOne.requests.size, "no probe")
        assertFalse(error.retryable)

        val honouredOne = mockHey(ok("[]", honoured), status(503, headers = honoured))
        val client = honouredOne.client()
        client.boxes.list()
        val refused = assertFailsWith<HeyException.Api> { client.messages.create(message) }
        assertEquals(2, honouredOne.requests.size, "no resend on an honoured origin")
        assertTrue(honouredOne.requests[1].header("Idempotency-Key") != null, "though it carries a key")
        assertEquals(honouredOne.requests[1].header("Idempotency-Key"), refused.idempotencyKey)
    }

    @Test
    fun anOpenWorldCreateIsNotResentWithoutItsKeyEither() = runTest {
        val hey = mockHey(status(400, """{"code":"idempotency_unsupported"}"""))
        assertFailsWith<HeyException.Api> { hey.client().messages.create(message) }
        assertEquals(1, hey.requests.size)
    }

    @Test
    fun aKeyedCreateWhoseAnswerWillNotDecodeFailsWithTheKey() = runTest {
        val caller = mockHey(Answer(201, "{not json", mapOf("Content-Type" to "application/json")))
        val error = assertFailsWith<HeyException.Api> {
            caller.client().habits.create(habit, RequestOptions(idempotencyKey = "key-malformed"))
        }
        assertEquals(201, error.httpStatus)
        assertEquals("key-malformed", error.idempotencyKey)

        val minted = mockHey(Answer(201, "{not json", mapOf("Content-Type" to "application/json")))
        val mintedError = assertFailsWith<HeyException.Api> { minted.client().habits.create(habit) }
        assertEquals(minted.requests.single().header("Idempotency-Key"), mintedError.idempotencyKey)
    }

    @Test
    fun aCompositeCreateFailingOnItsAnswerFailsWithTheKey() = runTest {
        // A redirect that is no World post is the composite's own error, read off the answer.
        val hey = mockHey(status(302, headers = mapOf("Location" to "/somewhere")))
        val error = assertFailsWith<HeyException.Api> {
            hey.client().messages.send(MessageContent("Hello", "World", to = listOf("a@example.com"), actingSenderId = 1))
        }
        assertEquals(302, error.httpStatus)
        assertEquals(hey.requests.single().header("Idempotency-Key"), error.idempotencyKey)
    }

    @Test
    fun anEngineHandingOneErrorToTwoCreatesGivesEachItsOwnKey() = runTest {
        // A custom engine may hand back one exception instance every time. Each call's error is a
        // copy naming that call's key, and what the first call got does not change after the second.
        val cause = IOException("upstream")
        val sharedApi = HeyException.Api("engine refused", cause = cause, retryable = false)
        val sharedNetwork = HeyException.Network("engine down", cause = cause, retryable = false)
        for (shared in listOf<HeyException>(sharedApi, sharedNetwork)) {
            val hey = mockHey(Answer(0, failure = shared), Answer(0, failure = shared))
            val client = hey.client()
            val first = assertFailsWith<HeyException> { client.habits.create(habit, RequestOptions(idempotencyKey = "key-one")) }
            val second = assertFailsWith<HeyException> { client.habits.create(habit, RequestOptions(idempotencyKey = "key-two")) }
            assertEquals(2, hey.requests.size)
            assertEquals("key-one", first.idempotencyKey, "the first call names its own key, after the second")
            assertEquals("key-two", second.idempotencyKey)
            assertNull(shared.idempotencyKey, "the engine's instance is never changed")
            assertTrue(first !== shared && second !== shared && first !== second, "each call gets a copy of its own")
            for (error in listOf(first, second)) {
                assertEquals(shared::class, error::class)
                assertEquals(shared.message, error.message)
                assertSame(cause, error.cause)
                assertFalse(error.retryable)
            }
        }
    }

    @Test
    fun anOutcomeUnknownRefusalNamesTheKey() = runTest {
        val hey = mockHey(status(410, """{"code":"idempotency_key_expired","error":"key expired"}"""))
        val error = assertFailsWith<OutcomeUnknownException> { hey.client().habits.create(habit, RequestOptions(idempotencyKey = "k")) }
        assertEquals("k", error.idempotencyKey)
        assertEquals(410, error.httpStatus)
        assertEquals("key expired", error.message)
        assertEquals("outcome_unknown", error.code)
        assertEquals(7, error.exitCode)
        assertFalse(error.retryable)
    }
}

private val IdempotencyUnknown = IdempotencySupport.State.Unknown
