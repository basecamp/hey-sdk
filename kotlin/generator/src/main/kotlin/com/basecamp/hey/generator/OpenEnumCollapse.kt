package com.basecamp.hey.generator

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonObject

private const val OPEN_ENUM = "x-hey-open-enum"

/**
 * The document with every component open enum read back as one enum.
 *
 * `openapi.json` writes an open enum as `anyOf: [{type, enum}, {type}]` beside
 * `x-hey-open-enum: true`, the form generators outside this repo decode a new value with.
 * This generator reads the document through this collapse, so what it emits does not depend
 * on which of the two forms the document uses. The contract every generator's collapse meets
 * is `spec/open-enum-collapse.json`; `scripts/collapse-open-enums` is Go's.
 */
fun collapseOpenEnums(spec: JsonObject): JsonObject {
    val components = spec["components"] as? JsonObject ?: return spec
    val schemas = components["schemas"] as? JsonObject ?: return spec
    val collapsed = JsonObject(schemas.mapValues { (name, schema) -> collapseOpenEnum(name, schema) })
    return JsonObject(spec + ("components" to JsonObject(components + ("schemas" to collapsed))))
}

/**
 * One schema read back as one enum: `{type, <every other key>, enum, x-hey-open-enum}`, in that
 * order. A malformed wrapper, or the wrapper without the marker (which would read as a closed
 * enum to the tools outside, and as nothing here), fails generation naming the schema.
 */
fun collapseOpenEnum(name: String, schema: JsonElement): JsonElement {
    if (schema !is JsonObject) return schema
    // The boolean true and nothing else: 1 and "true" are a typo, not a marker.
    val marker = schema[OPEN_ENUM] as? JsonPrimitive
    val marked = marker != null && !marker.isString && marker.booleanOrNull == true
    if (!marked) {
        if (isOpenEnumWrapper(schema["anyOf"])) {
            throw GeneratorException("$name: anyOf [enum, string] without $OPEN_ENUM: true")
        }
        return schema
    }
    val anyOf = schema["anyOf"] ?: return schema
    if ("enum" in schema || "type" in schema || !isOpenEnumWrapper(anyOf)) {
        throw GeneratorException(
            "$name: $OPEN_ENUM wrapper must be exactly anyOf [{type, enum}, {type}] of one type, with no type or enum beside it",
        )
    }
    val known = (anyOf as JsonArray)[0].jsonObject
    return buildJsonObject {
        put("type", known.getValue("type"))
        schema.forEach { (key, value) -> if (key != "anyOf" && key != OPEN_ENUM) put(key, value) }
        put("enum", known.getValue("enum"))
        put(OPEN_ENUM, JsonPrimitive(true))
    }
}

private fun isOpenEnumWrapper(anyOf: JsonElement?): Boolean {
    if (anyOf !is JsonArray || anyOf.size != 2) return false
    val known = anyOf[0] as? JsonObject ?: return false
    val open = anyOf[1] as? JsonObject ?: return false
    val type = (known["type"] as? JsonPrimitive)?.takeIf { it.isString } ?: return false
    val values = known["enum"] as? JsonArray ?: return false
    return known.keys == setOf("type", "enum") && values.isNotEmpty() &&
        open.keys == setOf("type") && open["type"] == type
}
