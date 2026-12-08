package com.basecamp.hey

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.test.fail

/** The URL resolver's shared conformance vectors (docs/url-resolution.md "Conformance"). */
class UrlResolverTest {
    private val vectors = Json.parseToJsonElement(File("../../conformance/vectors/url-resolution.json").readText()).jsonObject
    private val cases = vectors.getValue("cases").jsonArray.map { it.jsonObject }

    private fun client(base: String) = HeyClient {
        baseUrl = base
        accessToken("test")
    }

    @Test
    fun everyVectorResolvesAsWritten() {
        val client = client(vectors.getValue("config").jsonObject.getValue("base_url").jsonPrimitive.content)
        val failures = mutableListOf<String>()
        var ran = 0
        try {
            for (case in cases) {
                ran++
                val problem = check(client, case)
                if (problem != null) failures += "${case.getValue("name").jsonPrimitive.content}: $problem"
            }
        } finally {
            client.close()
        }
        assertTrue(cases.size > 200, "the vectors file holds ${cases.size} cases")
        assertEquals(cases.size, ran, "every case ran")
        assertEquals(emptyList(), failures)
    }

    private fun check(client: HeyClient, case: JsonObject): String? {
        val url = case.getValue("url").jsonPrimitive.content
        val origins = case["origins"]?.jsonArray?.map { it.jsonPrimitive.content } ?: emptyList()
        val expect = case.getValue("expect").jsonObject
        if (expect["error"] != null) {
            return try {
                "want a usage error, got ${client.resolveUrl(url, origins)}"
            } catch (_: HeyException.Usage) {
                null
            }
        }
        val got = try {
            client.resolveUrl(url, origins)
        } catch (error: HeyException) {
            return "unexpected error: $error"
        }
        val outcome = when (got) {
            is ResolvedUrl.Resource -> "resource"
            ResolvedUrl.Unrecognized -> "unrecognized"
            ResolvedUrl.Foreign -> "foreign"
            ResolvedUrl.Invalid -> "invalid"
        }
        val wantOutcome = expect.getValue("outcome").jsonPrimitive.content
        if (outcome != wantOutcome) return "outcome = $outcome, want $wantOutcome ($got)"
        if (got !is ResolvedUrl.Resource) return null
        val ref = got.ref
        val want = ResourceRef(
            kind = ResourceKind.entries.single { it.value == expect.getValue("kind").jsonPrimitive.content },
            operation = expect.getValue("operation").jsonPrimitive.content,
            params = expect.getValue("params").jsonArray.map {
                val p = it.jsonObject
                val name = p.getValue("name").jsonPrimitive.content
                val value = p.getValue("value") as JsonPrimitive
                if (value.isString) ResourceParam.Date(name, value.content) else ResourceParam.Id(name, value.long)
            },
            anchor = expect["anchor"]?.jsonPrimitive?.long,
        )
        return if (ref == want) null else "got $ref, want $want"
    }

    /** Every kind in the table is reachable by at least one vector, so a kind added without one fails here. */
    @Test
    fun theVectorsCoverEveryKind() {
        val covered = cases.mapNotNull { it.getValue("expect").jsonObject["kind"]?.jsonPrimitive?.content }.toSet()
        assertEquals(emptyList(), RESOURCE_ROUTES.map { it.kind.value }.filter { it !in covered })
    }

    @Test
    fun aLocalBaseUrlIsItsOwnOrigin() {
        val client = client("http://localhost:3000")
        try {
            val got = client.resolveUrl("http://localhost:3000/topics/1000008#__entry_1000011")
            val ref = (got as? ResolvedUrl.Resource)?.ref ?: fail("got $got")
            assertEquals(ResourceKind.TOPIC, ref.kind)
            assertEquals(1000008L, ref.id("topicId"))
            assertEquals(1000011L, ref.anchor)
            assertEquals(ResolvedUrl.Foreign, client.resolveUrl("https://app.hey.com/topics/1000008"))
        } finally {
            client.close()
        }
    }

    @Test
    fun theBaseOriginCountsAsConfiguredAndAsParsed() {
        val client = client("https://example.test:0008443")
        try {
            assertTrue(client.resolveUrl("https://example.test:8443/topics/42") is ResolvedUrl.Resource)
            assertEquals(ResolvedUrl.Foreign, client.resolveUrl("https://example.test:8444/topics/42"))
        } finally {
            client.close()
        }
    }

    @Test
    fun aDateLabelReadsAsADateOnly() {
        val client = client("https://app.hey.com")
        try {
            val ref = (client.resolveUrl("https://app.hey.com/calendar/days/2026-12-08/journal_entry") as ResolvedUrl.Resource).ref
            assertEquals("2026-12-08", ref.date("day"))
            assertNull(ref.id("day"))
            assertNull(ref.anchor)
        } finally {
            client.close()
        }
    }
}
