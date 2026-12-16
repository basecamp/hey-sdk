package com.basecamp.hey

import com.basecamp.hey.generated.*
import com.basecamp.hey.generated.models.CreateTokenRequestContent
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import io.ktor.utils.io.ByteChannel
import io.ktor.utils.io.writeFully
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout
import kotlin.concurrent.Volatile
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds

class BodyLimitTest {
    @Volatile
    private var produced = 0L

    /**
     * The producer and the read both run on real threads rather than the test scheduler, so
     * the only thing between them is the channel's own backpressure: the producer can get no
     * further ahead of the SDK than the channel's buffer allows, and how far it got is how
     * much the SDK let through.
     */
    @Test
    fun aBodyPastTheCapIsRefusedWhileItIsStillArriving() = runTest(timeout = 30.seconds) {
        // A repeated run (`--ktest_repeat`) keeps this instance, and the last run's count with it.
        produced = 0
        val cap = 100 * 1024
        val chunk = ByteArray(64 * 1024) { '1'.code.toByte() }
        val total = 64L * 1024 * 1024
        val channel = ByteChannel(autoFlush = true)
        val producers = CoroutineScope(Dispatchers.Default + SupervisorJob())
        producers.launch {
            try {
                while (produced < total) {
                    channel.writeFully(chunk)
                    produced += chunk.size
                }
                channel.flushAndClose()
            } catch (_: Throwable) {
                // The reader went away: the SDK stopped consuming, which is what the test is for.
            }
        }
        val engine = MockEngine {
            respond(channel, HttpStatusCode.OK, headersOf(HttpHeaders.ContentType, "application/json"))
        }
        val client = HeyClient {
            accessToken("test-token")
            this.engine = engine
            timeout = Duration.INFINITE
            maxResponseBodyBytes = cap
        }
        try {
            val error = withContext(Dispatchers.Default) { assertFailsWith<HeyException.Api> { client.boxes.list() } }
            assertEquals(true, error.responseTooLarge)
            assertTrue(produced < 8L * 1024 * 1024, "the SDK read on well past its cap: $produced bytes were produced of $total")
        } finally {
            producers.cancel()
            channel.cancel(null)
            client.close()
        }
    }

    @Test
    fun aBodyExactlyAtTheCapIsRead() = runTest {
        val cap = 100 * 1024
        val body = "[" + "1,".repeat((cap - 4) / 2) + "1]"
        val exact = body.padEnd(cap, ' ')
        assertEquals(cap, exact.length)
        val hey = mockHey(ok(exact))
        val client = hey.client { maxResponseBodyBytes = cap }
        val response = client.execute(client.request(Method.GET, "/big"))
        assertEquals(cap, response.body.size)

        val over = mockHey(ok(exact + " "))
        val error = assertFailsWith<HeyException.Api> { over.client { maxResponseBodyBytes = cap }.execute(over.client { maxResponseBodyBytes = cap }.request(Method.GET, "/big")) }
        assertEquals(true, error.responseTooLarge)
    }
    /** A body that delivers [total] bytes of `x` and then holds the connection open with nothing more. */
    private fun dripping(total: Long, producers: CoroutineScope): ByteChannel {
        val channel = ByteChannel(autoFlush = true)
        val chunk = ByteArray(64 * 1024) { 'x'.code.toByte() }
        producers.launch {
            try {
                var left = total
                while (left > 0) {
                    val piece = minOf(chunk.size.toLong(), left).toInt()
                    channel.writeFully(chunk, 0, piece)
                    left -= piece
                }
            } catch (_: Throwable) {
                // The reader went away.
            }
        }
        return channel
    }

    private fun answering(channel: ByteChannel, code: HttpStatusCode, vararg headers: Pair<String, String>): HeyClient = HeyClient {
        accessToken("test-token")
        engine = MockEngine { respond(channel, code, headersOf(HttpHeaders.ContentType to listOf("application/json"), *headers.map { it.first to listOf(it.second) }.toTypedArray())) }
        timeout = Duration.INFINITE
        enableRetry = false
    }

    // A refusal's body is read only as far as the error keeps of it, a mebibyte, under the
    // 16 MiB a success may run to. This one sends eight and never ends, so a read that went on
    // past the mebibyte would wait for the end and never answer. How much the body's producer got
    // to send says nothing of it: Ktor copies the body into a channel of its own, and that and
    // this test's fill for as long as the producer is scheduled, whatever the SDK takes of them.
    @Test
    fun anErrorBodyIsReadNoFurtherThanAMebibyte() = runTest(timeout = 30.seconds) {
        val producers = CoroutineScope(Dispatchers.Default + SupervisorJob())
        val channel = dripping(8L shl 20, producers)
        val client = answering(channel, HttpStatusCode.InternalServerError)
        try {
            val error = withContext(Dispatchers.Default) {
                withTimeout(10.seconds) { assertFailsWith<HeyException.Api> { client.boxes.list() } }
            }
            assertEquals(500, error.httpStatus)
            assertEquals(HeyException.MAX_ERROR_BODY_BYTES, error.body?.size, "the mebibyte read is kept")
            assertEquals(false, error.responseTooLarge)
        } finally {
            producers.cancel()
            channel.cancel(null)
            client.close()
        }
    }

    // An error body that fills the mebibyte and then holds the connection open answers with its
    // status there and then, rather than waiting on a byte past it that never comes.
    @Test
    fun anErrorBodyThatFillsTheMebibyteAndStallsAnswersAtOnce() = runTest(timeout = 30.seconds) {
        val producers = CoroutineScope(Dispatchers.Default + SupervisorJob())
        val channel = dripping(HeyException.MAX_ERROR_BODY_BYTES.toLong(), producers)
        val client = answering(channel, HttpStatusCode.NotFound)
        try {
            val error = withContext(Dispatchers.Default) {
                withTimeout(10.seconds) { assertFailsWith<HeyException.NotFound> { client.boxes.get(1) } }
            }
            assertEquals(HeyException.MAX_ERROR_BODY_BYTES, error.body?.size)
        } finally {
            producers.cancel()
            channel.cancel(null)
            client.close()
        }
    }

    // The token endpoint is read to a mebibyte whatever it answers: a success past it is refused.
    @Test
    fun aTokenAnswerPastAMebibyteIsRefused() = runTest {
        val token = """{"access_token":"a","token_type":"bearer","expires_in":1,"refresh_token":"r"}"""
        val code = CreateTokenRequestContent(grantType = "authorization_code", clientId = "app", installId = "i", code = SensitiveString("c"), redirectUri = "heyapp://cb", codeVerifier = SensitiveString("v"))

        val exact = mockHey(ok(token.padEnd(HeyException.MAX_ERROR_BODY_BYTES, ' ')))
        assertEquals("a", exact.client().oauth.createToken(code).accessToken.expose(), "a token answer at the mebibyte reads")

        val over = mockHey(ok(token.padEnd(HeyException.MAX_ERROR_BODY_BYTES + 1, ' ')))
        val error = assertFailsWith<HeyException.Api> { over.client().oauth.createToken(code) }
        assertEquals(true, error.responseTooLarge)
        assertTrue("exceeds ${HeyException.MAX_ERROR_BODY_BYTES} bytes" in error.message.orEmpty(), error.message)
    }

    // A success whose Content-Length is past the cap is refused before any of it is read: here
    // the body never comes at all, which a read would wait on.
    @Test
    fun aSuccessDeclaringALengthPastTheCapIsRefusedUnread() = runTest(timeout = 30.seconds) {
        val channel = ByteChannel(autoFlush = true)
        val client = HeyClient {
            accessToken("test-token")
            engine = MockEngine { respond(channel, HttpStatusCode.OK, headersOf(HttpHeaders.ContentType to listOf("application/json"), HttpHeaders.ContentLength to listOf("1000"))) }
            timeout = Duration.INFINITE
            maxResponseBodyBytes = 100
        }
        try {
            val error = withContext(Dispatchers.Default) { withTimeout(10.seconds) { assertFailsWith<HeyException.Api> { client.boxes.list() } } }
            assertEquals(true, error.responseTooLarge)
        } finally {
            channel.cancel(null)
            client.close()
        }
    }
}
