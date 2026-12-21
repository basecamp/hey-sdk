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
import kotlin.test.assertFailsWith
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
        // Whichever request reaches HEY first is held until the other is in, then refused as
        // outcome unknown; the other is created. The two may arrive in either order, so each
        // outcome is matched to the request it answers by key, not by which call went first.
        val bothIn = CompletableDeferred<Unit>()
        val lock = SynchronizedObject()
        var arrivals = 0
        val sent = mutableListOf<String>()
        var refusedKey: String? = null
        val engine = MockEngine { request ->
            val key = request.headers["Idempotency-Key"].orEmpty()
            val arrival = synchronized(lock) {
                arrivals += 1
                sent += key
                if (arrivals == 1) refusedKey = key
                arrivals
            }
            if (arrival == 1) {
                bothIn.await()
                respond("""{"code":"idempotency_key_expired","error":"key expired"}""", HttpStatusCode.Gone, headersOf(HttpHeaders.ContentType, "application/json"))
            } else {
                bothIn.complete(Unit)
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
        val outcomes = listOf(
            async { runCatching { client.execute(operation) } },
            async { runCatching { client.execute(operation) } },
        ).map { it.await() }
        val keys = synchronized(lock) { sent.toList() }
        assertEquals(2, keys.size, "each call sends its create once: $keys")
        assertNotEquals(keys[0], keys[1], "each call mints its own key")
        val refused = outcomes.mapNotNull { it.exceptionOrNull() }.map { assertNotNull(it as? OutcomeUnknownException, "$it") }.single()
        val answered = outcomes.mapNotNull { it.getOrNull() }.single()
        val createdKey = keys.single { it != refusedKey }
        assertEquals(refusedKey, refused.idempotencyKey, "the refused call names the key its own request carried")
        assertEquals(createdKey, answered.idempotencyKey, "the created call's answer carries its own key")
    }

    /**
     * A body the caller decodes after [HeyClient.execute] has returned is outside the call, and
     * its error still names the create's key: an empty body and one that will not decode alike.
     */
    @Test
    fun aKeyedCreatesUndecodableAnswerCarriesItsKey() = runTest {
        for (body in listOf("", "{not json")) {
            val hey = mockHey(status(201, body))
            val client = hey.client()
            val operation = client.operation(Routes.CREATE_HABIT, emptyList())
            operation.json(HabitRequestContent(calendarHabit = HabitPayload(name = "Morning run")))
            val response = client.execute(operation)
            val key = assertNotNull(hey.requests.single().header("Idempotency-Key"))
            val error = assertFailsWith<HeyException.Api>(body) { response.json<HabitPayload>() }
            assertEquals(key, error.idempotencyKey, "body \"$body\"")
        }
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
