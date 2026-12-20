package com.basecamp.hey

import com.basecamp.hey.generated.Routes
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.test.assertTrue

class RouteTest {
    @Test
    fun everyOperationHasOneRoute() {
        assertEquals(245, Routes.ALL.size)
        assertEquals(Routes.ALL.size, Routes.ALL.map { it.id }.toSet().size)
        assertTrue(Routes.ALL.all { it.retry.max >= 0 })
        assertEquals(false, Routes.GET_WORKFLOW_STAGE.html, "HEY answers the stage as JSON")
        assertEquals(listOf(404), Routes.GET_ONGOING_TIME_TRACK.emptyOn)
        assertEquals(Pagination.LINK, Routes.LIST_BOXES.pagination)
        assertEquals(false, Routes.UPDATE_MESSAGE.idempotent)
        assertEquals(true, Routes.COMPLETE_CALENDAR_TODO.idempotent)
        assertEquals("Clearances", Routes.GET_CLEARANCES.service)
        assertEquals("Contacts", Routes.GET_CLEARANCES.resource)
    }

    // The token endpoint is the only part of HEY the model sends unsigned: a flag that spread to
    // another route would send it without the caller's credentials. It follows no redirect, nor
    // do the writes whose redirect says what they did or did not do.
    @Test
    fun onlyTheTokenEndpointIsUnsignedAndFollowsNoRedirect() {
        val tokenEndpoint = setOf("CreateToken", "RevokeToken")
        val workflowWrites = setOf(
            "CreateWorkflow", "UpdateWorkflow", "DeleteWorkflow", "CreateWorkflowStage", "UpdateWorkflowStage", "DeleteWorkflowStage",
            "MoveWorkflowStage", "ClearWorkflowStage", "CreateWorkflowStaging", "MoveWorkflowStaging", "RepositionWorkflowStaging", "DeleteWorkflowStaging",
        )
        assertEquals(tokenEndpoint, Routes.ALL.filter { it.unsigned }.map { it.id }.toSet())
        assertEquals(
            tokenEndpoint + setOf("CreateMessage", "CreateReply", "DeleteCollection", "DeleteMessage", "MarkEntrySpam", "MergeContacts", "RenameTopic", "ReplyToCalendarEvent", "RestoreEntry", "UpdateMessage", "CreateIcalFileUpload", "ReplyToEntryIcalEvent", "SyncEntryIcalEvent") +
                setOf("CreateClip", "CreateCollection", "CreateSnippet", "CreateSudoSession", "CreateTopicCollecting", "DeleteClip", "DeleteSpamTopic", "DeleteSnippet", "DeleteTopicCollecting", "UpdateSnippet", "CreateWorldPostPin", "DeleteWorldPost", "DeleteWorldPostPin", "UpdateWorldPost") + workflowWrites +
                setOf("GetAccountExportDownload"),
            Routes.ALL.filter { it.noRedirect }.map { it.id }.toSet(),
        )
        assertEquals("OAuth", Routes.CREATE_TOKEN.service)
        assertEquals("/oauth/tokens.json", Routes.REVOKE_TOKEN.path)
    }

    @Test
    fun fillingAndRecognizingAPath() {
        val route = Routes.GET_BOX_GROUP
        assertEquals("/boxes/1/groups/2", route.fill(listOf(1, 2)))
        assertFailsWith<HeyException.Usage> { route.fill(listOf(1)) }
        assertEquals(mapOf("boxId" to "1", "groupId" to "2"), route.recognize("/boxes/1/groups/2"))
        assertNull(route.recognize("/boxes/1/groups"))
        assertNull(route.recognize("/boxes//groups/2"))
        assertEquals(listOf(ParamRole.PARENT, ParamRole.RECORDING), route.params.map { it.role })
        assertEquals("/calendar/days/2026-03-04/habits/7/completions", Routes.COMPLETE_HABIT.fill(listOf("2026-03-04", 7)))
        assertEquals("a%20b%2Fc%3Fd", encodePathSegment("a b/c?d"))
        assertEquals("caf%C3%A9", encodePathSegment("café"))
    }

    @Test
    fun aPastedUrlIsRecognisedWhateverItCarries() {
        val topic = router.recognize("https://app.hey.com/topics/456?x=1#y")!!
        assertEquals("GetTopic", topic.operation())
        assertEquals("456", topic.resourceId())
        assertEquals(listOf("topicId" to "456"), topic.params)
        assertEquals("ListBoxes", router.recognize("/boxes.json")!!.operation())
        assertEquals("GetBox", router.recognize("/boxes/123.json")!!.operation())
        assertEquals("123", router.recognize("/boxes/123.json/")!!.resourceId())
        val group = router.recognize("https://app.hey.com/boxes/123/groups/7.json?page=2")!!
        assertEquals(listOf("boxId" to "123", "groupId" to "7"), group.params)
        assertEquals("7", group.resourceId())
        assertEquals("Boxes", router.recognize("/boxes/1")!!.resource)
        assertEquals(true, router.recognize("/boxes/1")!!.operations.containsKey(Method.GET), "every method the pattern serves is named, the GET first among them")
        assertNull(router.recognize("/nothing/like/this"))
        assertNull(router.recognize("https://app.hey.com/"))
    }
}
