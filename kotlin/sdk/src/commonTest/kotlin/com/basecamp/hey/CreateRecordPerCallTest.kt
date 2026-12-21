package com.basecamp.hey

import com.basecamp.hey.generated.Routes
import com.basecamp.hey.generated.models.HabitPayload
import com.basecamp.hey.generated.models.HabitRequestContent
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.time.Duration
import kotlinx.atomicfu.locks.SynchronizedObject
import kotlinx.atomicfu.locks.synchronized
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.test.runTest

/**
 * What a create's call has sent is kept per call, never on the [Operation]: one built
 * operation sent from two coroutines at once is refused under the key its own request
 * carried, and each answer names its own (docs/write-consistency.md, "The key on other errors").
 */
class CreateRecordPerCallTest {
    @Test
    fun twoSendsOfOneOperationEachAnswerUnderTheirOwnKey() = runTest {
        // The first call's request is held until the second call's is in, so the second call
        // starts and sends while the first is out. The first is then refused as outcome
        // unknown, which names the key its own request carried.
        val secondIn = CompletableDeferred<Unit>()
        val lock = SynchronizedObject()
        var arrivals = 0
        val sent = mutableListOf<String>()
        val engine = MockEngine { request ->
            val arrival = synchronized(lock) {
                arrivals += 1
                sent += request.headers["Idempotency-Key"].orEmpty()
                arrivals
            }
            if (arrival == 1) {
                secondIn.await()
                respond("""{"code":"idempotency_key_expired","error":"key expired"}""", HttpStatusCode.Gone, headersOf(HttpHeaders.ContentType, "application/json"))
            } else {
                secondIn.complete(Unit)
                respond("""{"id":789}""", HttpStatusCode.Created, headersOf(HttpHeaders.ContentType, "application/json"))
            }
        }
        val client = HeyClient {
            accessToken("t")
            this.engine = engine
            timeout = Duration.INFINITE
            maxRetryJitter = Duration.ZERO
        }
        val operation = client.operation(Routes.CREATE_HABIT, emptyList())
        operation.json(HabitRequestContent(calendarHabit = HabitPayload(name = "Morning run")))
        val first = async { runCatching { client.execute(operation) } }
        val second = async { client.execute(operation) }
        val answered = second.await()
        val refused = assertNotNull(first.await().exceptionOrNull() as? OutcomeUnknownException, "${first.await()}")
        val keys = synchronized(lock) { sent.toList() }
        assertEquals(2, keys.size, "each call sends its create once: $keys")
        assertNotEquals(keys[0], keys[1], "each call mints its own key")
        assertEquals(keys[0], refused.idempotencyKey, "the first call is refused under the key its request carried")
        assertEquals(keys[1], answered.idempotencyKey, "the second call's answer carries its own key")
    }

    /**
     * A keyed create's answer carries the key its request went out with, so an error a
     * convenience makes of it ([Response.answerError]) names the key wherever in the call it is
     * built, inside a composite's [HeyClient.asOperation] or not.
     */
    @Test
    fun anErrorMadeOfAKeyedCreatesAnswerCarriesItsKey() = runTest {
        val hey = mockHey(status(201, """{"id":7}"""))
        val client = hey.client()
        val operation = client.operation(Routes.CREATE_HABIT, emptyList())
        operation.json(HabitRequestContent(calendarHabit = HabitPayload(name = "Morning run")))
        val response = client.execute(operation)
        val key = assertNotNull(hey.requests.single().header("Idempotency-Key"))
        assertEquals(key, response.refusal("not what the convenience wanted").idempotencyKey)
    }
}
