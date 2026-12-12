package com.basecamp.hey

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertTrue
import kotlin.time.Clock

/**
 * The platform helpers a caller's own transport builds on: public so code outside the library,
 * a WebSocket client on [HeyEngine.factory] say, reads them as the client does.
 */
class PlatformHelpersTest {
    @Test
    fun randomBytesAreAsManyAsAskedAndDifferEachTime() {
        assertEquals(0, randomBytes(0).size)
        val first = randomBytes(16)
        assertEquals(16, first.size)
        // Two 128-bit draws that match are a generator handing back a constant.
        assertNotEquals(first.toList(), randomBytes(16).toList())
    }

    @Test
    fun epochMillisIsTheWallClock() {
        val before = Clock.System.now().toEpochMilliseconds()
        val now = epochMillis()
        assertTrue(now >= before && now - before < 60_000, "epochMillis $now, the clock read $before")
    }

    @Test
    fun noPlatformIsBothWindowsAndApple() {
        assertFalse(onWindows && onDarwin)
    }

    @Test
    fun theVersionHeadersAreTheNamesHeyReads() {
        assertEquals("Hey-Content-Version", CONTENT_VERSION_HEADER)
        assertEquals("Hey-Rendering-Version", RENDERING_VERSION_HEADER)
        assertTrue(Regex("""\d{4}-\d{2}-\d{2}""").matches(HeyConfig.CONTENT_VERSION))
    }
}
