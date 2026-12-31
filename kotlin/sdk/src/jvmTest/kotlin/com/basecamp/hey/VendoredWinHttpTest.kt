package com.basecamp.hey

import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull

/**
 * The vendored WinHttp engine (winhttp/VENDORED.md) is a copy of one Ktor's, which follows no Ktor
 * update by itself: a bump of the build's Ktor stops here until someone looks at the copy again.
 */
class VendoredWinHttpTest {
    private val vendored = File("src/mingwMain/kotlin/com/basecamp/hey/winhttp/VENDORED.md")

    @Test
    fun theVendoredWinHttpEngineIsTheBuildsKtors() {
        val ktor = assertNotNull(
            Regex("""^ktor = "([^"]+)"$""", RegexOption.MULTILINE)
                .find(File("../gradle/libs.versions.toml").readText())?.groupValues?.get(1),
            "gradle/libs.versions.toml names a ktor version",
        )
        val copied = assertNotNull(
            Regex("""at Ktor's\s+tag `([^`]+)`""").find(vendored.readText())?.groupValues?.get(1),
            "VENDORED.md names the Ktor tag the copy is of",
        )

        assertEquals(
            ktor,
            copied,
            "The build's Ktor is $ktor, but sdk/src/mingwMain/kotlin/com/basecamp/hey/winhttp is a copy of " +
                "Ktor $copied's WinHttp engine. Copy that folder again from Ktor $ktor and make the changes " +
                "VENDORED.md lists, naming the new tag and commit there; or, if Ktor $ktor's own engine " +
                "resumes each operation once, drop the copy and HeyEngine's factory with it.",
        )
    }

    // Read from the source, since the race it guards is lost one time in thousands, on Windows alone.
    @Test
    fun aHeadersLengthIsNotToldByTheThreadsLastError() {
        val request = File("src/mingwMain/kotlin/com/basecamp/hey/winhttp/internal/WinHttpRequest.kt").readText()
        val getHeader = assertNotNull(
            Regex("""private fun getHeader\(.*?\n    \}\n""", RegexOption.DOT_MATCHES_ALL).find(request)?.value,
            "WinHttpRequest reads a header in getHeader",
        ).lines().filterNot { it.trim().startsWith("//") }

        assertEquals(
            emptyList(),
            getHeader.filter { "GetLastError" in it },
            "The Kotlin runtime can reset the last error between two native calls, which threw away whole " +
                "responses: getHeader tells a failure by the length WinHttp gives (VENDORED.md).",
        )
    }
}
