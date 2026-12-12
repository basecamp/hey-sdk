package com.basecamp.hey

import com.basecamp.hey.generated.Routes
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/**
 * Every route's [Route.tokenScope] is the behaviour model's `token_scope`, read here on its own
 * rather than through the generator, so a generator that dropped a grant, a `since` or a
 * requirement fails this as well as its drift check.
 */
class TokenScopeTest {
    private val operations = Json.parseToJsonElement(File("../../behavior-model.json").readText())
        .jsonObject.getValue("operations").jsonObject

    private fun expected(semantics: JsonObject): TokenScope {
        val scope = semantics["token_scope"]?.jsonObject ?: return TokenScope()
        return TokenScope(
            anyOf = scope.getValue("any_of").jsonArray.map { grant ->
                val grantObject = grant.jsonObject
                ScopeGrant(
                    scopes = grantObject.getValue("scopes").jsonArray.map { it.jsonPrimitive.content },
                    since = grantObject["since"]?.jsonPrimitive?.content,
                )
            },
            requires = scope["requires"]?.jsonArray.orEmpty().map { requirement ->
                val requirementObject = requirement.jsonObject
                ScopeRequirement(
                    scope = requirementObject.getValue("scope").jsonPrimitive.content,
                    condition = requirementObject.getValue("when").jsonPrimitive.content,
                )
            },
        )
    }

    @Test
    fun everyRouteCarriesTheScopeTheBehaviourModelGivesIt() {
        assertEquals(operations.keys, Routes.ALL.map { it.id }.toSet())
        for (route in Routes.ALL) {
            assertEquals(expected(operations.getValue(route.id).jsonObject), route.tokenScope, route.id)
        }
    }

    @Test
    fun onlyAnUnsignedRouteNeedsNoScope() {
        for (route in Routes.ALL) {
            val semantics = operations.getValue(route.id).jsonObject
            val unsigned = semantics["unsigned"]?.jsonPrimitive?.booleanOrNull == true
            assertEquals(unsigned, route.unsigned, "${route.id}: the model and the route agree on unsigned")
            assertEquals(unsigned, route.tokenScope.anyOf.isEmpty(), "${route.id}: a signed route has a grant, an unsigned one none")
        }
        assertTrue(Routes.ALL.any { route -> route.tokenScope.anyOf.any { it.since != null } }, "some grant carries a since")
        assertTrue(Routes.ALL.any { it.tokenScope.requires.isNotEmpty() }, "some route carries a requirement")
        assertEquals(TokenScope(), Routes.CREATE_TOKEN.tokenScope)
    }
}
