package com.basecamp.hey

import com.basecamp.hey.generated.workflows
import com.basecamp.hey.services.WorkflowStageTopic
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

class WorkflowsServiceTest {
    private val stagings = "/topics/4471829/workflows/8801/stagings"

    @Test
    fun theListIsEveryAccountsWorkflowsOrOneAccounts() = runTest {
        val workflows = """[{"id":8801,"account_id":77,"name":"Hiring"},{"id":8802,"account_id":78,"name":"Sales pipeline"}]"""
        val hey = mockHey(ok(workflows), ok(workflows))
        val log = OperationLog()
        val client = hey.client { hooks = log }
        assertEquals(listOf(8801L), client.workflows.list(77).map { it.id })
        assertEquals(listOf(8801L, 8802L), client.workflows.list(null).map { it.id })
        assertEquals("GET", hey.requests[0].method)
        assertEquals("/workflows.json", hey.requests[0].path)
        assertEquals("Workflows.ListWorkflows:workflow:false:null", log.started[0])
    }

    @Test
    fun theStagesComeOffTheWorkflowItself() = runTest {
        val hey = mockHey(ok("""{"id":8801,"name":"Hiring","stages":[{"id":5512,"name":"Applied"},{"id":5513}]}"""), ok("""{"id":8801}"""))
        val client = hey.client()
        assertEquals(listOf(5512L, 5513L), client.workflows.stages(8801).map { it.id })
        assertEquals("/workflows/8801.json", hey.requests[0].path)
        assertEquals(emptyList(), client.workflows.stages(8801), "a workflow without stages has none rather than a missing list")
    }

    @Test
    fun aStageAndItsThreadsAreReadAsJson() = runTest {
        val hey = mockHey(
            ok(
                """{"id":5512,"name":"Applied","workflow_id":8801,"topics":[""" +
                    """{"id":4471829,"name":"Application","status":"active","staging_id":91,"emails_count":3,"notes_count":1},""" +
                    """{"id":4471830,"staging_id":92}]}""",
            ),
        )
        val log = OperationLog()
        val stage = hey.client { hooks = log }.workflows.stage(8801, 5512)
        assertEquals(5512L, stage.id)
        assertEquals("Applied", stage.name)
        assertEquals(
            listOf(
                WorkflowStageTopic(stagingId = 91, topicId = 4471829, subject = "Application", entryCount = 3),
                WorkflowStageTopic(stagingId = 92, topicId = 4471830, subject = "", entryCount = 0),
            ),
            stage.topics,
            "the email count alone, and a sparse thread as defaults, in the order HEY lists them",
        )
        val request = hey.requests.single()
        assertEquals("/workflows/8801/stages/5512.json", request.path)
        assertEquals("application/json", request.header("Accept"))
        assertEquals(listOf("Workflows.GetWorkflowStage:workflow_stage:false:5512"), log.started)
    }

    @Test
    fun aStageHeyDoesNotHaveIsNotFound() = runTest {
        val hey = mockHey(status(404, """{"error":"Not Found"}"""))
        assertFailsWith<HeyException.NotFound> { hey.client().workflows.stage(8801, 5512) }
    }

    @Test
    fun aWorkflowIsMadeOnTheAccountItNamesOrOnTheOneHeyPicks() = runTest {
        val made = status(201, """{"id":8801,"account_id":77,"name":"Hiring","stages":[{"id":5512,"name":"Untitled"}]}""")
        val hey = mockHey(made, made)
        val client = hey.client()
        val workflow = client.workflows.create("Hiring", 77)
        client.workflows.create("Hiring", 0)
        assertEquals(8801L, workflow.id)
        assertEquals(listOf("Untitled"), workflow.stages.orEmpty().map { it.name })
        assertEquals("POST", hey.requests[0].method)
        assertEquals("/workflows.json", hey.requests[0].path)
        assertJsonEquals("""{"workflow":{"name":"Hiring"},"account_id":77}""", hey.requests[0].body)
        assertJsonEquals("""{"workflow":{"name":"Hiring"}}""", hey.requests[1].body, "a zero account id is no account")
    }

    @Test
    fun aStageIsMadeNamedOrUntitled() = runTest {
        val made = status(201, """{"id":5514,"name":"Shortlist","workflow_id":8801}""")
        val hey = mockHey(made, made)
        val client = hey.client()
        assertEquals(5514L, client.workflows.createStage(8801, "Shortlist").id)
        client.workflows.createStage(8801)
        assertEquals("/workflows/8801/stages.json", hey.requests[0].path)
        assertJsonEquals("""{"workflow_stage":{"name":"Shortlist"}}""", hey.requests[0].body)
        assertJsonEquals("""{}""", hey.requests[1].body)
    }

    @Test
    fun theWritesWithNoContentSendTheirJson() = runTest {
        val hey = mockHey(*Array(10) { status(204) })
        val client = hey.client()
        client.workflows.update(8801, "Jobs")
        client.workflows.delete(8801)
        client.workflows.updateStage(8801, 5512, "Applied")
        client.workflows.deleteStage(8801, 5512)
        client.workflows.moveStage(8801, 5512, 2)
        client.workflows.clearStage(8801, 5512)
        client.workflows.stageTopic(4471829, 8801, 5513)
        client.workflows.moveTopicToStage(4471829, 8801, 5513)
        client.workflows.repositionTopic(8801, 5513, 9901, 0)
        client.workflows.unstageTopic(4471829, 8801)
        assertEquals(
            listOf(
                "PATCH /workflows/8801.json",
                "DELETE /workflows/8801.json",
                "PATCH /workflows/8801/stages/5512.json",
                "DELETE /workflows/8801/stages/5512.json",
                "POST /workflows/8801/stage_moves.json",
                "DELETE /workflows/8801/stages/5512/stagings/destroy_all.json",
                "POST $stagings.json",
                "PATCH $stagings.json",
                "POST /workflows/8801/stages/5513/staging_moves.json",
                "DELETE $stagings.json",
            ),
            hey.requests.map { "${it.method} ${it.path}" },
        )
        assertJsonEquals("""{"workflow":{"name":"Jobs"}}""", hey.requests[0].body)
        assertJsonEquals("""{"workflow_stage":{"name":"Applied"}}""", hey.requests[2].body)
        assertJsonEquals("""{"id":5512,"position":2}""", hey.requests[4].body)
        assertJsonEquals("""{"workflow_staging":{"workflow_stage_id":5513}}""", hey.requests[6].body)
        assertJsonEquals("""{"workflow_staging":{"workflow_stage_id":5513}}""", hey.requests[7].body)
        assertJsonEquals("""{"id":9901,"position":0}""", hey.requests[8].body)
    }

    @Test
    fun aTopicIsStagedInTheFirstStageWhenNoneIsNamed() = runTest {
        val hey = mockHey(status(204))
        hey.client().workflows.stageTopic(4471829, 8801)
        assertJsonEquals("""{}""", hey.requests.single().body)
    }

    @Test
    fun aTopicsWorkflowsComeWithTheStageItIsOn() = runTest {
        val hey = mockHey(ok("""[{"id":8801,"name":"Hiring","staging_id":9901,"stage":{"id":5513,"name":"Interviewing"}}]"""))
        val workflows = hey.client().workflows.listTopic(4471829)
        assertEquals("/topics/4471829/workflows.json", hey.requests.single().path)
        assertEquals(listOf(Triple(8801L, 9901L, "Interviewing")), workflows.map { Triple(it.id, it.stagingId, it.stage.name) })
    }

    @Test
    fun aRedirectAnsweringAWriteIsAnErrorAndIsNotFollowed() = runTest {
        val hey = mockHey(status(303, headers = mapOf("Location" to "/account/billing")))
        assertFailsWith<HeyException.Api> { hey.client().workflows.delete(8801) }
        assertEquals(1, hey.requests.size)
    }

    private fun assertJsonEquals(expected: String, actual: String, message: String? = null) =
        assertEquals(Json.parseToJsonElement(expected), Json.parseToJsonElement(actual), message)
}
