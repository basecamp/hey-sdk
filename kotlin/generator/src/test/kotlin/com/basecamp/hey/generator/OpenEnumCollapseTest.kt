package com.basecamp.hey.generator

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

/** The generator's open-enum collapse meets the contract every generator here meets: spec/open-enum-collapse.json. */
class OpenEnumCollapseTest {
    private val contract: JsonObject = run {
        var directory: File? = File("").absoluteFile
        while (directory != null && !File(directory, "spec/open-enum-collapse.json").exists()) directory = directory.parentFile
        requireNotNull(directory) { "spec/open-enum-collapse.json not found above the working directory" }
        Json.parseToJsonElement(File(directory, "spec/open-enum-collapse.json").readText()).jsonObject
    }

    @Test
    fun readsTheWrapperBackAsOneEnumKeyOrderIncluded() {
        val collapsed = collapseOpenEnums(contract.getValue("wrapped").jsonObject)
        // JsonObject keeps insertion order, so the strings agree only when the keys come out in the contract's order.
        assertEquals(contract.getValue("collapsed").toString(), collapsed.toString())
    }

    @Test
    fun leavesTheCollapsedFormAsItIs() {
        val collapsed = contract.getValue("collapsed").jsonObject
        assertEquals(collapsed.toString(), collapseOpenEnums(collapsed).toString())
    }

    @Test
    fun refusesEveryMalformedWrapperNamingTheSchema() {
        val refused = contract.getValue("refused").jsonArray
        assertTrue(refused.isNotEmpty())
        for (entry in refused) {
            val why = entry.jsonObject.getValue("why").jsonPrimitive.content
            val error = assertFailsWith<GeneratorException>(why) {
                collapseOpenEnum("Bad", entry.jsonObject.getValue("schema"))
            }
            assertTrue(error.message!!.startsWith("Bad:"), "$why: ${error.message}")
        }
    }

    @Test
    fun refusesAMalformedWrapperInADocument() {
        val document = Json.parseToJsonElement(
            """{"components":{"schemas":{"Broken":{"anyOf":[{"type":"string","enum":["a"]},{"type":"string"}]}}}}""",
        ).jsonObject
        val error = assertFailsWith<GeneratorException> { collapseOpenEnums(document) }
        assertTrue(error.message!!.startsWith("Broken:"))
    }
}
