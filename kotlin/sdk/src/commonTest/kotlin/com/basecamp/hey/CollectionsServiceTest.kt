package com.basecamp.hey

import com.basecamp.hey.generated.collections
import com.basecamp.hey.services.CreateCollectionParams
import com.basecamp.hey.services.UpdateCollectionParams
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class CollectionsServiceTest {
    @Test
    fun aCollectionIsMadeWithWhatItWasGivenAndAnswered() = runTest {
        val created = status(201, """{"id":12,"name":"Reading","app_url":"https://app.hey.com/collections/12"}""")
        val hey = mockHey(created, status(201, """{"id":13,"name":"Reading"}"""))
        val log = OperationLog()
        val client = hey.client { hooks = log }
        val collection = client.collections.create(CreateCollectionParams("Reading", summary = "Long reads for the weekend", accountId = 77))
        client.collections.create(CreateCollectionParams("Reading", summary = ""))
        assertEquals(12, collection.id)
        val request = hey.requests[0]
        assertEquals("POST", request.method)
        assertEquals("/collections.json", request.path)
        val sent = Json.parseToJsonElement(request.body).jsonObject
        assertEquals(77, sent.getValue("account_id").jsonPrimitive.content.toLong())
        assertEquals("Long reads for the weekend", sent.getValue("collection").jsonObject.getValue("summary").jsonPrimitive.content)
        val bare = Json.parseToJsonElement(hey.requests[1].body).jsonObject
        assertEquals(setOf("collection"), bare.keys, "no account is left off the wire")
        assertEquals(setOf("name"), bare.getValue("collection").jsonObject.keys, "an empty summary is left off the wire")
        assertEquals("Collections.CreateCollection:collection:true:null", log.started[0])
    }

    @Test
    fun aRevisionSendsOnlyWhatItNamesAsTheGeneratedUpdateDoes() = runTest {
        val hey = mockHey(ok(""), ok(""))
        val client = hey.client()
        client.collections.updateCollection(5, UpdateCollectionParams(name = "Renamed", summary = ""))
        client.collections.updateCollection(5, UpdateCollectionParams(name = ""))
        assertEquals("/collections/5.json", hey.requests[0].path)
        val collection = Json.parseToJsonElement(hey.requests[0].body).jsonObject.getValue("collection").jsonObject
        assertEquals("Renamed", collection.getValue("name").jsonPrimitive.content)
        assertEquals("", collection.getValue("summary").jsonPrimitive.content, "an empty summary is sent, which clears it")
        val unnamed = Json.parseToJsonElement(hey.requests[1].body).jsonObject.getValue("collection").jsonObject
        assertTrue(unnamed.isEmpty(), "an empty name and a null summary are left off the wire, and so left as they were")
    }

    @Test
    fun aCollectionIsDeletedByItsPath() = runTest {
        val hey = mockHey(status(204))
        val log = OperationLog()
        hey.client { hooks = log }.collections.delete(55)
        val request = hey.requests.single()
        assertEquals("DELETE", request.method)
        assertEquals("/collections/55.json", request.path)
        assertEquals("", request.body)
        assertEquals(listOf("Collections.DeleteCollection:collection:true:55"), log.started)
    }

    @Test
    fun aTopicIsFiledIntoAndTakenOutOfACollectionByTheQuery() = runTest {
        val hey = mockHey(status(204), status(204))
        val log = OperationLog()
        val client = hey.client { hooks = log }
        client.collections.addTopic(4471829, 5)
        client.collections.removeTopic(4471829, 5)
        assertEquals("POST", hey.requests[0].method)
        assertEquals("/topics/4471829/collecting.json", hey.requests[0].path)
        assertEquals("5", hey.requests[0].query("collection_id"))
        assertEquals("DELETE", hey.requests[1].method)
        assertEquals("/topics/4471829/collecting.json", hey.requests[1].path)
        assertEquals("5", hey.requests[1].query("collection_id"))
        assertEquals(
            listOf("Collections.CreateTopicCollecting:collecting:true:4471829", "Collections.DeleteTopicCollecting:collecting:true:4471829"),
            log.started,
        )
    }
}
