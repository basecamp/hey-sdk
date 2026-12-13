package com.basecamp.hey

import com.basecamp.hey.generated.accounts
import com.basecamp.hey.generated.identity
import com.basecamp.hey.generated.models.CreateSudoSessionRequestContent
import com.basecamp.hey.generated.models.CreateTokenRequestContent
import com.basecamp.hey.generated.models.GetAccountExportDownloadResponseContent
import com.basecamp.hey.generated.models.GetAccountInvoiceResponseContent
import com.basecamp.hey.generated.models.GetStorefrontLocationResponseContent
import com.basecamp.hey.generated.models.OAuthToken
import com.basecamp.hey.generated.models.RevokeTokenRequestContent
import com.basecamp.hey.generated.oauth
import java.io.File
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import kotlinx.serialization.serializer
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/**
 * Bearer members render redacted (SECURITY.md "Bearer members render redacted"; ported from
 * basecamp-sdk#1234). Kotlin redacts wider than the bearer set: every member whose
 * `x-hey-sensitive` says redact is a [SensitiveString], whose `toString` is `[REDACTED]`, so
 * a data class's `toString` prints it redacted wherever it sits, and the serializer keeps it.
 * These tests hold the bearer members among them, read from openapi.json, and hold that no hook
 * argument carries one.
 */
class BearerRenderingTest {
    /** Every (schema, member) whose `x-hey-sensitive` marks it bearer. */
    private fun bearerMembers(): Set<Pair<String, String>> {
        val spec = heyJson.parseToJsonElement(File("../../openapi.json").readText()).jsonObject
        val schemas = spec.getValue("components").jsonObject.getValue("schemas").jsonObject
        return buildSet {
            for ((name, schema) in schemas) {
                val properties = schema.jsonObject["properties"]?.jsonObject ?: continue
                for ((member, property) in properties) {
                    val sensitive = property.jsonObject["x-hey-sensitive"]?.jsonObject ?: continue
                    if (sensitive["bearer"]?.jsonPrimitive?.boolean == true) add(name to member)
                }
            }
        }
    }

    /** The bearer members this file renders: one the spec marks and no test here renders fails. */
    private val rendered: Map<String, List<String>> = mapOf(
        "CreateSudoSessionRequestContent" to listOf("password"),
        "CreateTokenRequestContent" to listOf("code", "code_verifier", "refresh_token"),
        "GetAccountExportDownloadResponseContent" to listOf("url"),
        "GetAccountInvoiceResponseContent" to listOf("url"),
        "GetStorefrontLocationResponseContent" to listOf("url"),
        "OAuthToken" to listOf("access_token", "refresh_token"),
        "RevokeTokenRequestContent" to listOf("token"),
    )

    private fun canary(schema: String, member: String) = "canary-$schema-$member-7f3a"

    /** The schema's wire value: each bearer member its canary, the rest it requires plain. */
    private fun wire(schema: String, members: List<String>): JsonObject = buildJsonObject {
        when (schema) {
            "CreateTokenRequestContent" -> {
                put("grant_type", "authorization_code")
                put("client_id", "client")
                put("install_id", "install")
            }
            "OAuthToken" -> {
                put("token_type", "Bearer")
                put("expires_in", 3600)
            }
            "RevokeTokenRequestContent" -> put("client_id", "client")
        }
        for (member in members) put(member, canary(schema, member))
    }

    private fun renderings(value: Any): List<String> = listOf(
        value.toString(),
        "$value",
        listOf(value).toString(),
        mapOf("k" to value).toString(),
        (value to 1).toString(),
        arrayOf(value).contentToString(),
    )

    private fun assertRedacts(value: Any, secrets: List<String>) {
        for (text in renderings(value)) {
            for (secret in secrets) assertFalse(text.contains(secret), "renders $secret: $text")
            assertTrue(text.contains("[REDACTED]"), "no [REDACTED]: $text")
        }
    }

    private fun <T : Any> check(serializer: KSerializer<T>, schema: String) {
        val members = rendered.getValue(schema)
        val wire = wire(schema, members)
        val value = heyJson.decodeFromJsonElement(serializer, wire)
        assertRedacts(value, members.map { canary(schema, it) })
        val back = heyJson.encodeToJsonElement(serializer, value).jsonObject
        for (member in members) assertEquals(wire[member], back[member], "$schema.$member on the wire")
    }

    @Test
    fun theSpecMarksBearerExactlyTheMembersRenderedHere() {
        val expected = rendered.flatMap { (schema, members) -> members.map { schema to it } }.toSet()
        assertEquals(expected, bearerMembers())
    }

    @Test
    fun everyGeneratedTypeWithABearerMemberPrintsItRedacted() {
        for (schema in rendered.keys) {
            when (schema) {
                "CreateSudoSessionRequestContent" -> check(serializer<CreateSudoSessionRequestContent>(), schema)
                "CreateTokenRequestContent" -> check(serializer<CreateTokenRequestContent>(), schema)
                "GetAccountExportDownloadResponseContent" -> check(serializer<GetAccountExportDownloadResponseContent>(), schema)
                "GetAccountInvoiceResponseContent" -> check(serializer<GetAccountInvoiceResponseContent>(), schema)
                "GetStorefrontLocationResponseContent" -> check(serializer<GetStorefrontLocationResponseContent>(), schema)
                "OAuthToken" -> check(serializer<OAuthToken>(), schema)
                "RevokeTokenRequestContent" -> check(serializer<RevokeTokenRequestContent>(), schema)
                else -> error("no type renders $schema")
            }
        }
    }

    /** Everything the SDK hands a hook, as a hook that logs it would render it. */
    private class Recording : HeyHooks {
        val lines = mutableListOf<String>()
        private fun chain(error: Throwable?): String =
            generateSequence(error) { it.cause }.joinToString(" ") { "$it ${it.message} ${it.stackTraceToString()}" }
        private fun record(line: String) = synchronized(lines) { lines += line }
        override fun onOperationStart(info: OperationInfo) { record("$info") }
        override fun onOperationEnd(info: OperationInfo, result: OperationResult) { record("$info $result ${chain(result.error)}") }
        override fun onRequestStart(info: RequestInfo) { record("$info") }
        override fun onRequestEnd(info: RequestInfo, result: RequestResult) { record("$info $result ${chain(result.error)}") }
        override fun onRetry(info: RequestInfo, attempt: Int, error: Throwable, delayMs: Long) { record("$info $attempt ${chain(error)}") }
    }

    @Test
    fun hooksNeverCarryABearerValueOnSuccessOrFailure() = runTest {
        val password = "canary-password-7f3a"
        val access = "canary-access-7f3a"
        val refresh = "canary-refresh-7f3a"
        val signed = "canary-signature-7f3a"
        val hey = mockHey(
            ok("""{"access_token":"$access","token_type":"Bearer","refresh_token":"$refresh","expires_in":3600}"""),
            // Failure: a 422 whose body echoes the password.
            status(422, """{"error":"Invalid password","password":"$password"}"""),
            ok("""{"url":"https://storage.example.com/invoice.pdf?X-Signature=$signed"}"""),
        )
        val recording = Recording()
        val client = hey.client { hooks = recording }

        val token = buildJsonObject {
            put("grant_type", "refresh_token")
            put("client_id", "client")
            put("install_id", "install")
            put("refresh_token", refresh)
        }
        client.oauth.createToken(heyJson.decodeFromJsonElement(serializer<CreateTokenRequestContent>(), token))
        val refused = assertFailsWith<HeyException> {
            client.identity.createSudoSession(CreateSudoSessionRequestContent(password = SensitiveString(password)))
        }
        assertEquals(422, refused.httpStatus)
        client.accounts.getInvoice(5, 7)

        assertTrue(recording.lines.size >= 9, "${recording.lines}")
        for (line in recording.lines) {
            for (canary in listOf(password, access, refresh, signed)) {
                assertFalse(line.contains(canary), "a hook carries $canary: $line")
            }
        }
    }
}
