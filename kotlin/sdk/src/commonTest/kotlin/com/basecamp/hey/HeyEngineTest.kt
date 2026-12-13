package com.basecamp.hey

import kotlin.test.Test
import kotlin.test.assertEquals

class HeyEngineTest {
    // An app's own clients take the engine the SDK's take: the vendored WinHttp copy on Windows,
    // and Ktor's own choice, no factory, everywhere else.
    @Test
    fun anAppsClientsGetAnEngineOfTheSdksOnWindowsAlone() {
        assertEquals(onWindows, HeyEngine.factory != null)
        assertEquals(engineFactory(), HeyEngine.factory)
    }
}
