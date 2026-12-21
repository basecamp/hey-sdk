package com.basecamp.hey

import com.basecamp.hey.generated.Routes
import com.basecamp.hey.generated.models.HabitPayload
import com.basecamp.hey.generated.models.HabitRequestContent
import io.ktor.client.engine.mock.MockEngine
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.time.Duration
import kotlinx.atomicfu.locks.SynchronizedObject
import kotlinx.atomicfu.locks.synchronized
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.test.runTest
import kotlinx.io.IOException

/**
 * What a create's call has sent is kept per call, never on the [Operation]: one built
 * operation sent from two coroutines at once fails each call under the key its own request
 * carried (docs/write-consistency.md, "The key on other errors").
 */
class CreateRecordPerCallTest {
    @Test
    fun twoSendsOfOneOperationEachFailUnderTheirOwnKey() = runTest {
        // The first call's signing waits until the second call's create is out, so the second
        // call starts while the first is between its start and its request.
        val secondOut = CompletableDeferred<Unit>()
        val lock = SynchronizedObject()
        var signings = 0
        val sent = mutableListOf<String>()
        val credentials = object : TokenProvider {
            override suspend fun accessToken(): String {
                val signing = synchronized(lock) { signings += 1; signings }
                if (signing == 1) secondOut.await()
                return "t"
            }
        }
        val engine = MockEngine { request ->
            request.headers["Idempotency-Key"]?.let { key -> synchronized(lock) { sent += key } }
            secondOut.complete(Unit)
            throw IOException("connection reset")
        }
        val client = HeyClient {
            accessToken(credentials)
            this.engine = engine
            timeout = Duration.INFINITE
            maxRetryJitter = Duration.ZERO
        }
        val operation = client.operation(Routes.CREATE_HABIT, emptyList())
        operation.json(HabitRequestContent(calendarHabit = HabitPayload(name = "Morning run")))
        val first = async { runCatching { client.execute(operation) }.exceptionOrNull() }
        val second = async { runCatching { client.execute(operation) }.exceptionOrNull() }
        val errors = listOf(first.await(), second.await()).map { assertNotNull(it as? HeyException.Network, "$it") }
        val keys = synchronized(lock) { sent.toList() }
        assertEquals(2, keys.size, "each call sends its create once: $keys")
        assertNotEquals(keys[0], keys[1], "each call mints its own key")
        assertEquals(keys.toSet(), errors.map { it.idempotencyKey }.toSet(), "each call fails under the key its request carried")
        for (error in errors) assertFalse(error.retryable, "a create that may have happened is not retryable")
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
