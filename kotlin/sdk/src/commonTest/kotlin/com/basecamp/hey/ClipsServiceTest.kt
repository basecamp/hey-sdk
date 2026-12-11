package com.basecamp.hey

import com.basecamp.hey.generated.clips
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import kotlin.test.Test
import kotlin.test.assertEquals

class ClipsServiceTest {
    @Test
    fun aClipIsSavedAndThrownAwayInJson() = runTest {
        val created = status(201, """{"id":7,"content":"<div>The part worth keeping.</div>","entry_id":4471829,"topic":{"id":41,"name":"Kitchen"}}""")
        val hey = mockHey(created, status(204))
        val log = OperationLog()
        val client = hey.client { hooks = log }
        val clip = client.clips.create(4471829, "<div>The part worth keeping.</div>")
        client.clips.delete(7)
        assertEquals(7, clip.id)
        assertEquals("POST", hey.requests[0].method)
        assertEquals("/clips.json", hey.requests[0].path)
        val sent = Json.parseToJsonElement(hey.requests[0].body).jsonObject.getValue("clip").jsonObject
        assertEquals(4471829, sent.getValue("entry_id").jsonPrimitive.long)
        assertEquals("<div>The part worth keeping.</div>", sent.getValue("content").jsonPrimitive.content)
        assertEquals("DELETE", hey.requests[1].method)
        assertEquals("/clips/7.json", hey.requests[1].path)
        assertEquals(listOf("Clips.CreateClip:clip:true:null", "Clips.DeleteClip:clip:true:7"), log.started)
    }
}
