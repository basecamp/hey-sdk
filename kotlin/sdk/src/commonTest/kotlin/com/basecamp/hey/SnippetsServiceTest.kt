package com.basecamp.hey

import com.basecamp.hey.generated.snippets
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals

class SnippetsServiceTest {
    @Test
    fun aSnippetIsSavedEditedAndThrownAwayInJson() = runTest {
        val created = status(201, """{"id":12,"name":"Sign-off","content":"Cheers, Jane","content_html":"<div>Cheers, Jane</div>"}""")
        val hey = mockHey(created, status(204), status(204))
        val log = OperationLog()
        val client = hey.client { hooks = log }
        val snippet = client.snippets.create("Sign-off", "<div>Cheers, Jane</div>")
        client.snippets.update(12, "", "<div>Best, Jane</div>")
        client.snippets.delete(12)
        assertEquals(12, snippet.id)
        assertEquals("POST", hey.requests[0].method)
        assertEquals("/snippets.json", hey.requests[0].path)
        val sent = Json.parseToJsonElement(hey.requests[0].body).jsonObject.getValue("snippet").jsonObject
        assertEquals("Sign-off", sent.getValue("name").jsonPrimitive.content)
        assertEquals("<div>Cheers, Jane</div>", sent.getValue("content").jsonPrimitive.content)
        assertEquals("PATCH", hey.requests[1].method)
        assertEquals("/snippets/12.json", hey.requests[1].path)
        val revised = Json.parseToJsonElement(hey.requests[1].body).jsonObject.getValue("snippet") as JsonObject
        assertEquals(setOf("content"), revised.keys, "an empty field is left off the wire, and so left as it was")
        assertEquals("DELETE", hey.requests[2].method)
        assertEquals("/snippets/12.json", hey.requests[2].path)
        assertEquals(
            listOf("Snippets.CreateSnippet:snippet:true:null", "Snippets.UpdateSnippet:snippet:true:12", "Snippets.DeleteSnippet:snippet:true:12"),
            log.started,
        )
    }

    @Test
    fun emptyContentClearsItAndANullFieldIsLeftOffTheWire() = runTest {
        val hey = mockHey(status(204), status(204))
        val client = hey.client()
        client.snippets.update(12, content = "")
        client.snippets.update(12, name = "Sign-off")
        val cleared = Json.parseToJsonElement(hey.requests[0].body).jsonObject.getValue("snippet") as JsonObject
        assertEquals(mapOf("content" to ""), cleared.mapValues { it.value.jsonPrimitive.content }, "empty content is sent, which clears it")
        val renamed = Json.parseToJsonElement(hey.requests[1].body).jsonObject.getValue("snippet") as JsonObject
        assertEquals(setOf("name"), renamed.keys, "a null field is left off the wire, and so left as it was")
    }
}
