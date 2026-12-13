package com.basecamp.hey.generator

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlin.test.Test
import kotlin.test.assertContains
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertFailsWith
import kotlin.test.assertIs
import kotlin.test.assertTrue

class ModelTest {
    private val names = """
        [resource_types]
        boxes = "box"
        workflows = "workflow"
        [hand_written_services]
        boxes = "com.basecamp.hey.services.BoxesService"
    """.trimIndent()

    private fun model(paths: String, schemas: String, behavior: Map<String, String> = emptyMap()): Model {
        val openapi = Json.parseToJsonElement(
            """{"openapi":"3.1.0","info":{"version":"2026-01-01"},"paths":$paths,"components":{"schemas":$schemas}}""",
        ) as JsonObject
        val operations = buildJsonObject {
            for (item in (openapi["paths"] as JsonObject).values) {
                for (operation in (item as JsonObject).values) {
                    val id = (operation as JsonObject).string("operationId")!!
                    val semantics = Json.parseToJsonElement(behavior[id] ?: """{"readonly": false}""") as JsonObject
                    // A signed operation must carry its scopes; one the test says nothing about reads.
                    val scoped = if ("x-hey-unsigned" in operation || "token_scope" in semantics) {
                        semantics
                    } else {
                        JsonObject(semantics + ("token_scope" to Json.parseToJsonElement(readScope)))
                    }
                    put(id, scoped)
                }
            }
        }
        val behaviorModel = buildJsonObject { put("operations", operations) }
        return Model.build(openapi, behaviorModel, Naming.parse(names))
    }

    private val readScope = """{"any_of":[{"scopes":["read"]}],"requires":[],"summary":"OAuth scope: `read`."}"""

    private val boxSchemas = """{
        "Box": {"type":"object","properties":{"id":{"type":"integer","format":"int64"},"kind":{"type":"string"},"owner":{"${'$'}ref":"#/components/schemas/Owner"},"created_at":{"type":"string","format":"date-time"},"trial_ends_on":{"type":"string","format":"date"},"seen_at":{"type":"string"},"renewed_on":{"type":"string"},"start_date":{"type":"string","format":"date"},"stamps":{"type":"array","items":{"type":"string","format":"date-time"}},"email_address":{"type":"string","x-hey-sensitive":{"category":"pii"}},"labels":{"type":"array","items":{"type":"string"}},"extra":{"type":"object"},"counts":{"type":"object","additionalProperties":{"type":"integer","format":"int32"}}},"required":["id","kind"],"x-hey-polymorphic":{"discriminator":"kind","variants":{"topic":["name"],"Calendar::Event":[]},"discriminatorValues":{"Calendar::Event":["CalendarEvent","Calendar::Event"]}}},
        "Owner": {"type":"object","properties":{"name":{"type":"string"}}},
        "GetBoxResponseContent": {"${'$'}ref":"#/components/schemas/Box"},
        "ListBoxesResponseContent": {"type":"array","items":{"${'$'}ref":"#/components/schemas/Box"}},
        "StagePage": {"type":"string"}
    }"""

    private val boxPaths = """{
        "/boxes.json": {"get": {"operationId":"ListBoxes","tags":["Boxes"],"description":"List the boxes","responses":{"200":{"content":{"application/json":{"schema":{"${'$'}ref":"#/components/schemas/ListBoxesResponseContent"}}}}}}},
        "/boxes/{boxId}": {"get": {"operationId":"GetBox","tags":["Boxes"],"parameters":[{"name":"boxId","in":"path","required":true,"schema":{"type":"integer","format":"int64"}},{"name":"page","in":"query","schema":{"type":"string"}},{"name":"since","in":"query","required":true,"schema":{"type":"string"}}],"x-hey-empty-on":{"statusCodes":[404]},"responses":{"200":{"content":{"application/json":{"schema":{"${'$'}ref":"#/components/schemas/GetBoxResponseContent"}}}},"404":{"description":"gone"}}}},
        "/boxes/{boxId}/observation.json": {"post": {"operationId":"MarkBoxSeen","tags":["Boxes"],"x-hey-idempotent":{"natural":true},"x-hey-lenient-success":{},"x-hey-unsigned":{},"x-hey-no-redirect":{},"parameters":[{"name":"boxId","in":"path","required":true,"schema":{"type":"integer","format":"int64"}}],"responses":{"200":{"description":"ok"}}}},
        "/workflows/{workflowId}/stages/{stageId}": {"get": {"operationId":"GetWorkflowStage","tags":["Workflows"],"parameters":[{"name":"workflowId","in":"path","required":true,"schema":{"type":"integer","format":"int64"}},{"name":"stageId","in":"path","required":true,"schema":{"type":"integer","format":"int64"}}],"responses":{"200":{"content":{"text/html":{"schema":{"${'$'}ref":"#/components/schemas/StagePage"}}}}}}}
    }"""

    @Test
    fun aModelWithInstantsAndDaysUsesTheSdkTypesAndTheInstantSerializer() {
        val box = model(boxPaths, boxSchemas).schemas.first { it.name == "Box" }
        val source = renderSchema(box)
        assertTrue(source.startsWith(HEADER + "@file:UseSerializers(WireInstantSerializer::class)\n\npackage "), source.take(200))
        assertContains(source, "import com.basecamp.hey.WireInstantSerializer\n")
        assertContains(source, "import kotlin.time.Instant\n")
        assertContains(source, "import com.basecamp.hey.CalendarDate\n")
        assertContains(source, "    val createdAt: Instant? = null,\n")
        assertContains(source, "    val trialEndsOn: CalendarDate? = null,\n")
        assertContains(source, "    val seenAt: String? = null,\n")
        assertContains(source, "    val stamps: List<Instant>? = null,\n")
        val owner = renderSchema(model(boxPaths, boxSchemas).schemas.first { it.name == "Owner" })
        assertFalse("UseSerializers" in owner, "a model with no instant names no serializer")
    }

    @Test
    fun aNullableMemberIsGeneratedAsTheTypeItNamesOtherwise() {
        val schemas = """{
            "Owner": {"type":"object","properties":{"name":{"type":"string"}}},
            "Box": {"type":"object","properties":{"contact_id":{"type":["integer","null"],"format":"int64"},"owner":{"anyOf":[{"${'$'}ref":"#/components/schemas/Owner"},{"type":"null"}]}}},
            "GetBoxResponseContent": {"${'$'}ref":"#/components/schemas/Box"}
        }"""
        val paths = """{"/boxes/1.json": {"get": {"operationId":"GetBox","tags":["Boxes"],"responses":{"200":{"content":{"application/json":{"schema":{"${'$'}ref":"#/components/schemas/GetBoxResponseContent"}}}}}}}}"""
        val box = model(paths, schemas).schemas.first { it.name == "Box" }
        val fields = (box.shape as Shape.Struct).fields.associate { it.wireName to it.kind }

        assertEquals(FieldType.Int64, fields["contact_id"])
        assertEquals(FieldType.Named("Owner"), fields["owner"])
    }

    private val enumSchemas = """{
        "Status": {"description":"Where a thing is.","anyOf":[{"type":"string","enum":["active","twenty_four_hour","Calendar::Event"]},{"type":"string"}],"x-hey-open-enum":true},
        "Thing": {"type":"object","properties":{"id":{"type":"integer","format":"int64"},"status":{"${'$'}ref":"#/components/schemas/Status","description":"The thing's status."}},"required":["id"]}
    }"""

    private val thingPaths = """{
        "/things.json": {"get": {"operationId":"GetThing","tags":["Boxes"],"responses":{"200":{"content":{"application/json":{"schema":{"${'$'}ref":"#/components/schemas/Thing"}}}}}}}
    }"""

    @Test
    fun anOpenEnumIsOneTypeWithAConstantPerKnownValue() {
        val model = model(thingPaths, enumSchemas)
        val status = model.schemas.first { it.name == "Status" }
        assertEquals(listOf("active", "twenty_four_hour", "Calendar::Event"), assertIs<Shape.OpenEnum>(status.shape).values)
        val thing = assertIs<Shape.Struct>(model.schemas.first { it.name == "Thing" }.shape)
        assertEquals(FieldType.Named("Status"), thing.fields.first { it.wireName == "status" }.kind)
        val source = renderSchema(status)
        assertContains(source, "@Serializable(with = Status.Serializer::class)\nclass Status private constructor(")
        assertContains(source, " * Where a thing is.\n")
        assertContains(source, "        val ACTIVE: Status = Status(\"active\")\n")
        assertContains(source, "        val TWENTY_FOUR_HOUR: Status = Status(\"twenty_four_hour\")\n")
        assertContains(source, "        val CALENDAR_EVENT: Status = Status(\"Calendar::Event\")\n")
        assertContains(source, "val entries: List<Status> = listOf(ACTIVE, TWENTY_FOUR_HOUR, CALENDAR_EVENT)")
        assertContains(source, "fun of(value: String): Status = entries.firstOrNull { it.value == value } ?: Status(value)")
        assertContains(source, "override fun deserialize(decoder: Decoder): Status = of(decoder.decodeString())")
        assertContains(renderSchema(model.schemas.first { it.name == "Thing" }), "    val status: Status? = null,\n")
    }

    @Test
    fun theCollapsedFormReadsTheSameAsTheWrapper() {
        val collapsed = """{
            "Status": {"type":"string","description":"Where a thing is.","enum":["active","twenty_four_hour","Calendar::Event"],"x-hey-open-enum":true},
            "Thing": {"type":"object","properties":{"id":{"type":"integer","format":"int64"},"status":{"${'$'}ref":"#/components/schemas/Status","description":"The thing's status."}},"required":["id"]}
        }"""
        assertEquals(render(model(thingPaths, enumSchemas)), render(model(thingPaths, collapsed)))
    }

    @Test
    fun anEnumTheGeneratorCannotKeepOpenIsRefused() {
        val closed = assertFailsWith<GeneratorException> {
            model(thingPaths, """{"Status":{"type":"string","enum":["a"]},"Thing":{"type":"object","properties":{"status":{"${'$'}ref":"#/components/schemas/Status"}}}}""")
        }
        assertContains(closed.message!!, "Status: an enum without x-hey-open-enum")
        val inline = assertFailsWith<GeneratorException> {
            model(thingPaths, """{"Thing":{"type":"object","properties":{"status":{"type":"string","enum":["a"]}}}}""")
        }
        assertContains(inline.message!!, "status: an inline enum")
        val clash = assertFailsWith<GeneratorException> {
            render(model(thingPaths, """{"Status":{"anyOf":[{"type":"string","enum":["a-b","a_b"]},{"type":"string"}],"x-hey-open-enum":true},"Thing":{"type":"object","properties":{"status":{"${'$'}ref":"#/components/schemas/Status"}}}}"""))
        }
        assertContains(clash.message!!, "both become the constant A_B")
        assertEquals("_24_HOUR", enumConstantName("24-hour"))
        assertEquals("AUTOLINKED_IMAGE", enumConstantName("AutolinkedImage"))
    }

    @Test
    fun schemasBecomeStructsAndAliases() {
        val model = model(boxPaths, boxSchemas)
        assertEquals("2026-01-01", model.apiVersion)
        val box = model.schemas.first { it.name == "Box" }
        val shape = assertIs<Shape.Struct>(box.shape)
        val byName = shape.fields.associateBy { it.wireName }
        assertEquals(FieldType.Int64, byName.getValue("id").kind)
        assertTrue(byName.getValue("id").required)
        assertEquals(FieldType.Named("Owner"), byName.getValue("owner").kind)
        assertEquals(FieldType.DateTime, byName.getValue("created_at").kind)
        assertEquals(FieldType.Date, byName.getValue("trial_ends_on").kind)
        assertEquals(FieldType.Str, byName.getValue("seen_at").kind, "an _at without a format is a string")
        assertEquals(FieldType.Str, byName.getValue("renewed_on").kind, "an _on without a format is a string")
        assertEquals(FieldType.Date, byName.getValue("start_date").kind, "a format: date is a day whatever the name")
        assertEquals(FieldType.ListOf(FieldType.DateTime), byName.getValue("stamps").kind)
        assertEquals(FieldType.SensitiveStr, byName.getValue("email_address").kind)
        assertEquals(FieldType.ListOf(FieldType.Str), byName.getValue("labels").kind)
        assertEquals(FieldType.Json, byName.getValue("extra").kind)
        assertEquals(FieldType.MapOf(FieldType.Int32), byName.getValue("counts").kind)
        assertEquals(listOf("topic", "Calendar::Event"), shape.polymorphic?.variants?.map { it.name })
        assertEquals(listOf("topic"), shape.polymorphic?.variants?.get(0)?.values, "a variant the model gives no aliases is matched by its name")
        assertEquals(listOf("CalendarEvent", "Calendar::Event"), shape.polymorphic?.variants?.get(1)?.values)
        assertIs<Shape.Alias>(model.schemas.first { it.name == "GetBoxResponseContent" }.shape)
        assertEquals(
            FieldType.ListOf(FieldType.Named("Box")),
            (model.schemas.first { it.name == "ListBoxesResponseContent" }.shape as Shape.Alias).kind,
        )
    }

    @Test
    fun operationsCarryTheirBehaviour() {
        val model = model(
            boxPaths,
            boxSchemas,
            mapOf(
                "ListBoxes" to """{"readonly":true,"pagination":{"style":"link"},"retry":{"max":3,"base_delay_ms":1000,"retry_on":[429,503]}}""",
            ),
        )
        val boxes = model.services.first { it.name == "boxes" }
        assertEquals(listOf("get", "list", "markSeen"), boxes.operations.map { it.methodName })
        val list = boxes.operations.first { it.id == "ListBoxes" }
        assertEquals(Pagination.LINK, list.pagination)
        assertEquals(3, list.retry.max)
        assertEquals(listOf(429, 503), list.retry.on)
        assertTrue(list.readonly)
        assertTrue(list.idempotent)
        assertEquals(Response.Json("ListBoxesResponseContent"), list.response)

        val get = boxes.operations.first { it.id == "GetBox" }
        assertEquals(listOf(404), get.emptyOn)
        assertEquals(ParamRole.RECORDING, get.pathParams.single().role)
        assertEquals(listOf("page" to false, "since" to true), get.queryParams.map { it.wireName to it.required })
        assertEquals(0, get.retry.max)

        val seen = boxes.operations.first { it.id == "MarkBoxSeen" }
        assertTrue(seen.idempotent, "x-hey-idempotent.natural wins over the method")
        assertEquals(Response.Empty, seen.response)
        assertTrue(seen.lenientSuccess, "x-hey-lenient-success is carried onto the operation")
        assertFalse(get.lenientSuccess)
        assertTrue(seen.unsigned, "x-hey-unsigned is carried onto the operation")
        assertFalse(get.unsigned)
        assertTrue(seen.noRedirect, "x-hey-no-redirect is carried onto the operation")
        assertFalse(get.noRedirect)

        val stage = model.services.first { it.name == "workflows" }.operations.single()
        assertEquals(Response.Html("StagePage"), stage.response)
        assertEquals(listOf(ParamRole.PARENT, ParamRole.RECORDING), stage.pathParams.map { it.role })
    }

    @Test
    fun anHtmlResponseThatIsNotAStringIsRefused() {
        val schemas = boxSchemas.replace(""""StagePage": {"type":"string"}""", """"StagePage": {"type":"object","properties":{}}""")
        val error = assertFailsWith<GeneratorException> { model(boxPaths, schemas) }
        assertContains(error.message!!, "GetWorkflowStage answers text/html as StagePage")
    }

    @Test
    fun aMissingReferenceIsRefused() {
        val schemas = boxSchemas.replace(""""Owner": {"type":"object","properties":{"name":{"type":"string"}}},""", "")
        val error = assertFailsWith<GeneratorException> { model(boxPaths, schemas) }
        assertContains(error.message!!, "Box refers to Owner")
    }

    @Test
    fun anUnknownRepresentationIsRefused() {
        val paths = boxPaths.replace("text/html", "image/png")
        val error = assertFailsWith<GeneratorException> { model(paths, boxSchemas) }
        assertContains(error.message!!, "image/png")
    }

    @Test
    fun aRequestBodyTheGeneratorCannotSendIsRefused() {
        val markSeen = """"operationId":"MarkBoxSeen","tags":["Boxes"],"""
        val inline = boxPaths.replace(
            markSeen,
            markSeen + """"requestBody":{"content":{"application/json":{"schema":{"type":"object","properties":{"seen":{"type":"boolean"}}}}}},""",
        )
        assertContains(assertFailsWith<GeneratorException> { model(inline, boxSchemas) }.message!!, "MarkBoxSeen takes a request body with a schema that is not a \$ref")

        val form = boxPaths.replace(
            markSeen,
            markSeen + """"requestBody":{"content":{"application/x-www-form-urlencoded":{"schema":{"${'$'}ref":"#/components/schemas/Box"}}}},""",
        )
        assertContains(assertFailsWith<GeneratorException> { model(form, boxSchemas) }.message!!, "MarkBoxSeen takes a application/x-www-form-urlencoded request body")

        val referenced = boxPaths.replace(markSeen, markSeen + """"requestBody":{"${'$'}ref":"#/components/requestBodies/Seen"},""")
        assertContains(assertFailsWith<GeneratorException> { model(referenced, boxSchemas) }.message!!, "MarkBoxSeen takes a \$ref request body")

        val supported = boxPaths.replace(
            markSeen,
            markSeen + """"requestBody":{"content":{"application/json":{"schema":{"${'$'}ref":"#/components/schemas/Box"}}}},""",
        )
        assertEquals("Box", model(supported, boxSchemas).services.single { it.name == "boxes" }.operations.single { it.id == "MarkBoxSeen" }.body)
    }

    @Test
    fun discriminatorValuesAreReadTheWayTheOtherGeneratorsReadThem() {
        val declared = """"discriminatorValues":{"Calendar::Event":["CalendarEvent","Calendar::Event"]}"""
        val empty = model(boxPaths, boxSchemas.replace(declared, """"discriminatorValues":{"Calendar::Event":[]}"""))
        val event = (empty.schemas.first { it.name == "Box" }.shape as Shape.Struct).polymorphic!!.variants[1]
        assertEquals(listOf("Calendar::Event"), event.values, "an empty list means the name alone, never a check that cannot be true")

        val stray = boxSchemas.replace(declared, """"discriminatorValues":{"Calendar::Todo":["CalendarTodo"]}""")
        val error = assertFailsWith<GeneratorException> { model(boxPaths, stray) }
        assertContains(error.message!!, "Box: discriminatorValues names Calendar::Todo, which is not a variant")
    }

    @Test
    fun idempotencyComesFromTheOverrideThenTheModelThenTheVerb() {
        val markSeen = """"operationId":"MarkBoxSeen","tags":["Boxes"],"x-hey-idempotent":{"natural":true},"""
        val patched = boxPaths.replace(markSeen, """"operationId":"MarkBoxSeen","tags":["Boxes"],""").replace(""""/boxes/{boxId}/observation.json": {"post":""", """"/boxes/{boxId}/observation.json": {"patch":""")
        val fromModel = model(patched, boxSchemas, mapOf("MarkBoxSeen" to """{"readonly":false,"idempotent":true}"""))
        assertTrue(fromModel.services.first { it.name == "boxes" }.operations.single { it.id == "MarkBoxSeen" }.idempotent, "a PATCH the model calls idempotent is")
        val fromVerb = model(patched, boxSchemas, mapOf("MarkBoxSeen" to """{"readonly":false}"""))
        assertEquals(false, fromVerb.services.first { it.name == "boxes" }.operations.single { it.id == "MarkBoxSeen" }.idempotent, "and one it says nothing about goes by its verb")

        val put = boxPaths.replace(markSeen, """"operationId":"MarkBoxSeen","tags":["Boxes"],"x-hey-idempotent":{"natural":false},""").replace(""""/boxes/{boxId}/observation.json": {"post":""", """"/boxes/{boxId}/observation.json": {"put":""")
        val overridden = model(put, boxSchemas, mapOf("MarkBoxSeen" to """{"readonly":false,"idempotent":true}"""))
        assertEquals(false, overridden.services.first { it.name == "boxes" }.operations.single { it.id == "MarkBoxSeen" }.idempotent, "the override wins over the model, as UpdateMessage needs")
    }

    @Test
    fun aMethodCollisionIsRefused() {
        val paths = boxPaths.replace(""""operationId":"MarkBoxSeen"""", """"operationId":"ListBox"""")
        val error = assertFailsWith<GeneratorException> { model(paths, boxSchemas) }
        assertContains(error.message!!, "both become BoxesService.list")
    }

    @Test
    fun renderedCodeHasTheExpectedShape() {
        val model = model(
            boxPaths,
            boxSchemas,
            mapOf("ListBoxes" to """{"readonly":true,"pagination":{"style":"link","pageParameter":"page"},"retry":{"max":3,"base_delay_ms":1000,"retry_on":[429,503]}}"""),
        )
        val files = render(model)
        val box = files.getValue("models/Box.kt")
        assertContains(box, "package com.basecamp.hey.generated.models")
        assertContains(box, "data class Box(")
        assertContains(box, "    val id: Long,\n    val kind: String,\n")
        assertContains(box, "val owner: Owner? = null,")
        assertContains(box, "@SerialName(\"email_address\")\n    val emailAddress: SensitiveString? = null,")
        assertContains(box, "val counts: Map<String, Int>? = null,")
        assertContains(box, "val isTopic: Boolean get() = kind == \"topic\"")
        assertContains(box, "val isCalendarEvent: Boolean get() = kind in setOf(\"CalendarEvent\", \"Calendar::Event\")")
        assertContains(files.getValue("models/ListBoxesResponseContent.kt"), "typealias ListBoxesResponseContent = List<Box>")
        assertContains(files.getValue("models/StagePage.kt"), "typealias StagePage = String")

        val service = files.getValue("services/BoxesService.kt")
        assertContains(service, "package com.basecamp.hey.generated.services")
        assertContains(service, "open class BoxesService(client: HeyClient) : BaseService(client) {")
        assertContains(service, "data class GetBoxOptions(\n    val page: String? = null,\n)")
        assertContains(service, "suspend fun list(): Page<ListBoxesResponseContent> {")
        assertContains(service, "suspend fun get(boxId: Long, since: String, options: GetBoxOptions? = null): GetBoxResponseContent? {")
        assertContains(service, "operation.resourceId(boxId)")
        assertContains(service, "operation.query(\"since\", since)")
        assertContains(service, "operation.queryOptional(\"page\", options?.page)")
        assertContains(service, "return client.sendOptional(operation)")
        assertContains(service, "suspend fun markSeen(boxId: Long): Unit {")
        val workflows = files.getValue("services/WorkflowsService.kt")
        assertContains(workflows, "class WorkflowsService(client: HeyClient) : BaseService(client) {")
        assertContains(workflows, "suspend fun getStage(workflowId: Long, stageId: Long): String {")
        assertContains(workflows, "operation.resourceId(stageId)")

        val routes = files.getValue("Routes.kt")
        assertContains(routes, "package com.basecamp.hey.generated")
        assertContains(routes, "val LIST_BOXES: Route = Route(")
        assertContains(routes, "pagination = Pagination.LINK,")
        assertContains(routes, "pageParameter = \"page\",")
        assertContains(routes, "pageParameter = null,")
        assertContains(routes, "retry = RetryPolicy(max = 3, baseDelayMs = 1000L, retryOn = listOf(429, 503)),")
        assertContains(routes, "RouteParam(\"boxId\", ParamRole.RECORDING, ParamKind.INT64),")
        assertContains(routes, "html = true,")
        val markSeen = routes.substringAfter("val MARK_BOX_SEEN: Route = Route(").substringBefore("\n    )\n")
        assertContains(markSeen, "unsigned = true,")
        assertContains(markSeen, "noRedirect = true,")
        val listBoxes = routes.substringAfter("val LIST_BOXES: Route = Route(").substringBefore("\n    )\n")
        assertFalse("unsigned" in listBoxes, "a route the model does not mark unsigned is signed:\n$listBoxes")
        assertFalse("noRedirect" in listBoxes, "and follows redirects:\n$listBoxes")

        val accessors = files.getValue("ServiceAccessors.kt")
        assertContains(accessors, "val HeyClient.boxes: com.basecamp.hey.services.BoxesService")
        assertContains(accessors, "get() = service(\"Boxes\") { com.basecamp.hey.services.BoxesService(this) }")
        assertContains(accessors, "val HeyClient.workflows: WorkflowsService")
        assertEquals(false, files.containsKey("ApiVersion.kt"))
    }

    @Test
    fun theMarkedAccountFilterIsLeftToTheTransportButAnUnmarkedOneIsNot() {
        fun filter(marked: Boolean) =
            """{"name":"filtered_account_id","in":"query","schema":{"type":"integer","format":"int64"}${if (marked) ""","x-hey-account-scope":true""" else ""}}"""
        val response = """"responses":{"200":{"content":{"application/json":{"schema":{"${'$'}ref":"#/components/schemas/ListBoxesResponseContent"}}}}}"""
        val paths = """{
            "/boxes.json": {"get": {"operationId":"ListBoxes","tags":["Boxes"],"parameters":[{"name":"page","in":"query","schema":{"type":"string"}},${filter(true)}],$response}},
            "/workflows.json": {"get": {"operationId":"ListWorkflows","tags":["Workflows"],"parameters":[${filter(false)}],$response}}
        }"""
        val model = model(paths, boxSchemas)
        fun query(id: String) = model.services.flatMap { it.operations }.first { it.id == id }.queryParams.map { it.wireName }
        assertEquals(listOf("page"), query("ListBoxes"), "an unmarked query parameter stays, the marked one goes")
        assertEquals(listOf("filtered_account_id"), query("ListWorkflows"), "the marker decides, not the name")

        val files = render(model)
        assertFalse("filtered_account_id" in files.getValue("services/BoxesService.kt"))
        assertContains(files.getValue("services/WorkflowsService.kt"), "filtered_account_id")
    }

    @Test
    fun aServiceNameTheCaseConversionGetsWrongIsSettledInNames() {
        val openapi = Json.parseToJsonElement(
            """{"openapi":"3.1.0","info":{"version":"2026-01-01"},"paths":{
                "/oauth/tokens.json":{"post":{"operationId":"CreateToken","tags":["OAuth"],"x-hey-unsigned":{},"x-hey-no-redirect":{},"requestBody":{"content":{"application/json":{"schema":{"${'$'}ref":"#/components/schemas/CreateTokenRequestContent"}}}},"responses":{"200":{"content":{"application/json":{"schema":{"${'$'}ref":"#/components/schemas/OAuthToken"}}}}}}}
            },"components":{"schemas":{
                "CreateTokenRequestContent":{"type":"object","properties":{"grant_type":{"type":"string"},"code":{"type":"string","x-hey-sensitive":{"category":"credential"}}},"required":["grant_type"]},
                "OAuthToken":{"type":"object","properties":{"access_token":{"type":"string","x-hey-sensitive":{"category":"credential"}}},"required":["access_token"]}
            }}}""",
        ) as JsonObject
        val behavior = Json.parseToJsonElement("""{"operations":{"CreateToken":{"readonly":false}}}""") as JsonObject
        val naming = Naming.parse(
            """
            [service_names]
            oauth = "OAuth"
            [resource_types]
            oauth = "token"
            """.trimIndent(),
        )
        val files = render(Model.build(openapi, behavior, naming))

        val service = files.getValue("services/OAuthService.kt")
        assertContains(service, "class OAuthService(client: HeyClient) : BaseService(client) {")
        assertContains(service, "suspend fun createToken(body: CreateTokenRequestContent): OAuthToken {")
        val accessors = files.getValue("ServiceAccessors.kt")
        assertContains(accessors, "val HeyClient.oauth: OAuthService")
        assertContains(accessors, "get() = service(\"OAuth\") { OAuthService(this) }")
        val routes = files.getValue("Routes.kt")
        assertContains(routes, "service = \"OAuth\",")
        assertContains(routes, "resourceType = \"token\",")
        assertContains(files.getValue("models/OAuthToken.kt"), "val accessToken: SensitiveString,")
        assertContains(files.getValue("models/CreateTokenRequestContent.kt"), "val code: SensitiveString? = null,")
    }

    private val sendScope =
        """{"any_of":[{"scopes":["write"],"since":"2026-11-12T00:00:00Z"},{"scopes":["send","read"]}],""" +
            """"requires":[{"scope":"send","when":"delivering_mail"}],""" +
            """"summary":"OAuth scope: `write` (authorized since 2026-11-12T00:00:00Z), or `send` + `read`. Also `send` when `delivering_mail`."}"""

    @Test
    fun tokenScopesAreReadAndWrittenOnRoutesAndMethods() {
        val model = model(boxPaths, boxSchemas, mapOf("GetBox" to """{"readonly":true,"token_scope":$sendScope}"""))
        val boxes = model.services.first { it.name == "boxes" }.operations
        val get = boxes.single { it.id == "GetBox" }
        val scope = get.tokenScope!!
        assertEquals(listOf(listOf("write") to "2026-11-12T00:00:00Z", listOf("send", "read") to null), scope.anyOf.map { it.scopes to it.since })
        assertEquals(listOf("send" to "delivering_mail"), scope.requires.map { it.scope to it.condition })
        assertEquals(null, boxes.single { it.id == "MarkBoxSeen" }.tokenScope, "an unsigned operation needs no scope")

        val files = render(model)
        val routes = files.getValue("Routes.kt")
        val getBox = routes.substringAfter("val GET_BOX: Route = Route(").substringBefore("\n    )\n")
        assertContains(
            getBox,
            """
            |        tokenScope = TokenScope(
            |            anyOf = listOf(
            |                ScopeGrant(listOf("write"), since = "2026-11-12T00:00:00Z"),
            |                ScopeGrant(listOf("send", "read")),
            |            ),
            |            requires = listOf(
            |                ScopeRequirement("send", "delivering_mail"),
            |            ),
            |        ),
            """.trimMargin(),
        )
        val listBoxes = routes.substringAfter("val LIST_BOXES: Route = Route(").substringBefore("\n    )\n")
        assertContains(listBoxes, "                ScopeGrant(listOf(\"read\")),\n            ),\n        ),")
        assertFalse("requires" in listBoxes, "an empty requires is left to the default:\n$listBoxes")
        val markSeen = routes.substringAfter("val MARK_BOX_SEEN: Route = Route(").substringBefore("\n    )\n")
        assertFalse("tokenScope" in markSeen, "an unsigned route keeps the empty default:\n$markSeen")

        val service = files.getValue("services/BoxesService.kt")
        assertContains(
            service,
            "    /**\n     * OAuth scope: `write` (authorized since 2026-11-12T00:00:00Z), or `send` + `read`. Also `send` when `delivering_mail`.\n" +
                "     * @param boxId The box ID\n",
        )
        assertContains(service, "     * OAuth scope: none; HEY takes it without credentials.\n     * @param boxId The box ID\n     */\n    suspend fun markSeen(")
        assertContains(service, "     * List the boxes\n     *\n     * OAuth scope: `read`.\n     */\n    suspend fun list(", message = "the line follows the description as a paragraph of its own")
    }

    @Test
    fun aSignedOperationWithoutAScopeIsRefusedAndAnUnsignedOneWithOneToo() {
        val missing = assertFailsWith<GeneratorException> {
            model(boxPaths, boxSchemas, mapOf("GetBox" to """{"readonly":true,"token_scope":null}"""))
        }
        assertContains(missing.message!!, "GetBox is signed but has no token_scope")

        val contradicted = assertFailsWith<GeneratorException> {
            model(boxPaths, boxSchemas, mapOf("MarkBoxSeen" to """{"readonly":false,"token_scope":$readScope}"""))
        }
        assertContains(contradicted.message!!, "MarkBoxSeen is unsigned but behavior-model.json gives it a token_scope")

        val empty = assertFailsWith<GeneratorException> {
            model(boxPaths, boxSchemas, mapOf("GetBox" to """{"readonly":true,"token_scope":{"any_of":[],"requires":[],"summary":"OAuth scope: none."}}"""))
        }
        assertContains(empty.message!!, "GetBox: token_scope grants nothing")
    }
}
