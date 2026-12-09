package com.basecamp.hey

import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.request.get
import io.ktor.client.statement.HttpResponse
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.job
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.concurrent.Volatile
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeMark
import kotlin.time.TimeSource

/**
 * The storage hop's watchdog against bytes that move while it decides (StorageHop.kt). Unlike
 * StorageHopTest these drive [StorageHop.guard] directly, on a clock the test steps by hand:
 * the watchdog's reading of the clock is where the test lands the transport's move, which is
 * the moment between the watchdog seeing a bound lapse and its acting on it. A move landed
 * there means the bound did not lapse, so the watchdog must look again rather than fail the hop.
 */
class StorageHopWatchdogTest {
    @Test
    fun theFirstChunkTakenAsTheConnectingBudgetLapsesKeepsTheHop() = runBlocking {
        val clock = SteppedClock()
        val hop = StorageHop(STORAGE_STALL_TIMEOUT, ORIGIN, clock)
        val lookedAgain = CompletableDeferred<Unit>()
        clock.onRead = {
            clock.now += STORAGE_CONNECTING_BUDGET + 1.seconds
            hop.enter(StoragePhase.SENDING)
            hop.progress()
            clock.onRead = { lookedAgain.complete(Unit) }
        }
        assertEquals("sent", withTimeout(10.seconds) { hop.guard { lookedAgain.await(); "sent" } })
        assertEquals(StoragePhase.SENDING, hop.phase)
    }

    @Test
    fun aChunkTakenAsTheStallBoundLapsesKeepsTheHop() = runBlocking {
        val clock = SteppedClock()
        val hop = StorageHop(STORAGE_STALL_TIMEOUT, ORIGIN, clock)
        hop.enter(StoragePhase.SENDING)
        val lookedAgain = CompletableDeferred<Unit>()
        clock.onRead = {
            clock.now += STORAGE_STALL_TIMEOUT + 1.seconds
            hop.progress()
            clock.onRead = { lookedAgain.complete(Unit) }
        }
        assertEquals("sent", withTimeout(10.seconds) { hop.guard { lookedAgain.await(); "sent" } })
    }

    /** Once a bound has ended the hop, what the transport does in its cleanup changes neither the verdict nor the phase it names. */
    @Test
    fun aVerdictStandsAgainstMovesAfterIt() = runBlocking {
        val clock = SteppedClock()
        val hop = StorageHop(STORAGE_STALL_TIMEOUT, ORIGIN, clock)
        hop.enter(StoragePhase.SENDING)
        clock.onRead = { clock.now += STORAGE_STALL_TIMEOUT + 1.seconds }
        val error = assertFailsWith<HeyException.Network> {
            withTimeout(10.seconds) {
                hop.guard {
                    try {
                        awaitCancellation()
                    } finally {
                        hop.progress()
                        hop.enter(StoragePhase.AWAITING)
                    }
                }
            }
        }
        assertEquals("The upload to $ORIGIN stalled: no bytes moved for ${STORAGE_STALL_TIMEOUT} while sending the file", error.hint)
        assertEquals(StoragePhase.SENDING, hop.phase)
    }

    /** The answer coming as the wait for it lapses is not a stall of the answer's body. */
    @Test
    fun anAnswerTakenAsTheAwaitingBoundLapsesKeepsItsBody() = runBlocking {
        val response = response()
        val clock = SteppedClock()
        val hop = StorageHop(STORAGE_STALL_TIMEOUT, ORIGIN, clock)
        hop.enter(StoragePhase.SENDING)
        hop.enter(StoragePhase.AWAITING)
        val lookedAgain = CompletableDeferred<Unit>()
        clock.onRead = {
            clock.now += STORAGE_STALL_TIMEOUT + 1.seconds
            hop.answered(response)
            clock.onRead = { lookedAgain.complete(Unit) }
        }
        assertEquals("answered", withTimeout(10.seconds) { hop.guard { lookedAgain.await(); "answered" } })
        assertNull(hop.stalled(), "the answer's body was given up as stalled")
        assertEquals(StoragePhase.RECEIVING, hop.phase)
    }

    private suspend fun response(): HttpResponse =
        HttpClient(MockEngine { respond("") }).get("https://storage.hey-sdk.test/key")

    /** A clock that moves only when the test moves it, and runs [onRead] once at the next reading of a mark. */
    private class SteppedClock : TimeSource {
        @Volatile var now: Duration = Duration.ZERO

        @Volatile var onRead: (() -> Unit)? = null

        override fun markNow(): TimeMark = Mark(now)

        private inner class Mark(private val at: Duration) : TimeMark {
            override fun elapsedNow(): Duration {
                onRead?.let { hook ->
                    onRead = null
                    hook()
                }
                return now - at
            }
        }
    }

    private companion object {
        const val ORIGIN = "https://storage.hey-sdk.test"
    }
}
