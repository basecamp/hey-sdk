package com.basecamp.hey.conformance

import com.basecamp.hey.FieldError
import com.basecamp.hey.HeyException
import com.basecamp.hey.NotConfirmedException
import com.basecamp.hey.OutcomeUnknownException
import com.basecamp.hey.nextLink
import com.basecamp.hey.generated.Routes
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.doubleOrNull
import kotlinx.serialization.json.longOrNull
import java.net.URI

class AssertionFailure(message: String) : RuntimeException(message)

/** One case after it ran: what the SDK answered, what the mock server saw and how many times the client asked its credentials to refresh. */
class Run(
    val case: TestCase,
    val outcome: Result<Outcome>,
    val recorded: Recorded,
    val refreshes: Int,
    val baseUrl: String,
)

fun checkAll(run: Run) {
    for (assertion in run.case.assertions) check(run, assertion)
}

private fun fail(message: String): Nothing = throw AssertionFailure(message)

private fun check(run: Run, assertion: Assertion) {
    when (assertion.type) {
        "requestCount" -> checkRequestCount(run, assertion)
        "refreshCount" -> checkRefreshCount(run, assertion)
        "delayBetweenRequests" -> checkDelayBetweenRequests(run, assertion)
        "noError" -> checkNoError(run)
        "errorCode" -> checkErrorCode(run, assertion)
        "errorMessageContains" -> checkErrorMessageContains(run, assertion)
        "errorField" -> checkErrorField(run, assertion)
        "statusCode" -> checkStatusCode(run, assertion)
        "requestPath" -> if (assertion.index != null) checkRequestPathAt(run, assertion) else checkRequestPath(run, assertion, Which.FIRST)
        "lastRequestPath" -> checkRequestPath(run, assertion, Which.LAST)
        "requestMethod" -> checkRequestMethod(run, assertion)
        "requestQuery" -> checkRequestQuery(run, assertion, Which.FIRST)
        "lastRequestQuery" -> checkRequestQuery(run, assertion, Which.LAST)
        "requestBody" -> checkRequestBody(run, assertion)
        "requestForm" -> checkRequestForm(run, assertion, Which.FIRST)
        "lastRequestForm" -> checkRequestForm(run, assertion, Which.LAST)
        "headerPresent" -> checkHeaderPresent(run, assertion)
        "headerAbsent" -> checkHeaderAbsent(run, assertion)
        "lastRequestHeader" -> checkLastRequestHeader(run, assertion)
        "requestHeaderValue" -> checkRequestHeaderValue(run, assertion)
        "requestHeaderSame" -> checkRequestHeaderSame(run, assertion)
        "responseMeta" -> checkResponseMeta(run, assertion)
        "urlOrigin" -> checkUrlOrigin(run, assertion)
        "responseBody" -> checkResponseBody(run, assertion)
        else -> fail("Unknown assertion type: ${assertion.type}")
    }
}

private fun checkRequestCount(run: Run, assertion: Assertion) {
    val expected = expectedInt(assertion, "requestCount")
    if (run.recorded.count.toLong() != expected) fail("Expected $expected requests, got ${run.recorded.count}")
}

private fun checkRefreshCount(run: Run, assertion: Assertion) {
    val expected = expectedInt(assertion, "refreshCount")
    if (run.refreshes.toLong() != expected) fail("Expected $expected credential refreshes, got ${run.refreshes}")
}

/** Every wait between one request and the next, not only the first: a backoff that collapses after the second send is still a broken backoff. */
private fun checkDelayBetweenRequests(run: Run, assertion: Assertion) {
    val minimum = assertion.min.toLong()
    for (index in 1 until run.recorded.times.size) {
        val delay = (run.recorded.times[index] - run.recorded.times[index - 1]) / 1_000_000
        if (delay < minimum) fail("Expected delay >= ${minimum}ms before request ${index + 1}, got ${delay}ms")
    }
}

private fun emptyStatuses(operation: String): List<Int> = Routes.ALL.firstOrNull { it.id == operation }?.emptyOn.orEmpty()

private fun checkNoError(run: Run) {
    val error = run.outcome.exceptionOrNull() ?: return
    if (lastStatus(run) in emptyStatuses(run.case.operation)) {
        fail("Expected no error, got: $error (the route treats ${lastStatus(run)} as empty for ${run.case.operation})")
    }
    fail("Expected no error, got: $error")
}

private fun checkErrorCode(run: Run, assertion: Assertion) {
    val expected = expectedString(assertion, "errorCode")
    val error = run.outcome.exceptionOrNull() ?: fail("Expected error code \"$expected\", but got no error")
    val code = codeOf(error) ?: fail("Expected error code \"$expected\", got a non-SDK failure: $error")
    if (code != expected) fail("Expected error code \"$expected\", got \"$code\"")
}

/** The caller's message, which is where HEY's sentence for a person has to reach. */
private fun checkErrorMessageContains(run: Run, assertion: Assertion) {
    val expected = expectedString(assertion, "errorMessageContains")
    val error = run.outcome.exceptionOrNull() ?: fail("Expected an error message containing \"$expected\", but got no error")
    val message = error.message.orEmpty()
    if (!message.contains(expected)) fail("Expected the error message to contain \"$expected\", got \"$message\"")
}

/**
 * The code an SDK failure reports. The two write-consistency errors sit outside the sealed
 * [HeyException], so they are read by type (docs/write-consistency.md, "Conformance").
 */
private fun codeOf(error: Throwable): String? = when (error) {
    is HeyException -> error.code
    is NotConfirmedException -> error.code
    is OutcomeUnknownException -> error.code
    else -> null
}

private fun httpStatusOf(error: Throwable): Int? = when (error) {
    is HeyException -> error.httpStatus
    is NotConfirmedException -> error.httpStatus
    is OutcomeUnknownException -> error.httpStatus
    else -> null
}

private fun checkErrorField(run: Run, assertion: Assertion) {
    val failure = run.outcome.exceptionOrNull()
        ?: fail("Expected error field \"${assertion.path}\", but got no error")
    when (assertion.path) {
        "httpStatus" -> {
            val expected = expectedInt(assertion, "errorField.httpStatus")
            val actual = httpStatusOf(failure) ?: 0
            if (actual.toLong() != expected) fail("Expected error httpStatus $expected, got $actual")
            return
        }
        "retryable" -> {
            val expected = expectedBool(assertion, "errorField.retryable")
            val actual = when (failure) {
                is HeyException -> failure.retryable
                is NotConfirmedException -> failure.retryable
                is OutcomeUnknownException -> failure.retryable
                else -> fail("Expected error retryable=$expected, got a non-SDK failure: $failure")
            }
            if (actual != expected) fail("Expected error retryable=$expected, got $actual")
            return
        }
        "idempotencyKey" -> {
            // `expected: null` says the error carries no key.
            val expected = if (assertion.expected is JsonNull) null else expectedString(assertion, "errorField.idempotencyKey")
            val actual = when (failure) {
                is HeyException -> failure.idempotencyKey
                is OutcomeUnknownException -> failure.idempotencyKey
                else -> null
            }
            if (actual != expected) fail("Expected error idempotencyKey ${expected?.let { "\"$it\"" } ?: "none"}, got ${actual?.let { "\"$it\"" } ?: "none"}")
            return
        }
        "freshness" -> {
            val expected = expectedString(assertion, "errorField.freshness")
            val actual = (failure as? NotConfirmedException)?.freshness
            if (actual != expected) fail("Expected error freshness \"$expected\", got ${actual ?: "none (${failure::class.simpleName})"}")
            return
        }
    }
    val error = failure as? HeyException ?: fail("Expected error field \"${assertion.path}\" on an SDK error, got: $failure")
    when (assertion.path) {
        "requestId" -> {
            val expected = expectedString(assertion, "errorField.requestId")
            val actual = error.requestId ?: ""
            if (actual != expected) fail("Expected error requestId \"$expected\", got \"$actual\"")
        }
        "keptDraftId" -> {
            // 0 is no draft named.
            val expected = expectedInt(assertion, "errorField.keptDraftId")
            val actual = (error as? HeyException.Api)?.keptDraftId ?: 0L
            if (actual != expected) fail("Expected error keptDraftId $expected, got $actual")
        }
        "fieldErrors" -> {
            val expected = expectedFieldErrors(assertion)
            val actual = (error as? HeyException.Validation)?.fieldErrors.orEmpty()
            if (actual != expected) fail("Expected error fieldErrors $expected, got $actual")
        }
        else -> fail("Unknown error field: ${assertion.path}")
    }
}

/** A fieldErrors assertion's list: each entry a message, and the field when the reason names one. */
private fun expectedFieldErrors(assertion: Assertion): List<FieldError> {
    val invalid = { fail("errorField.fieldErrors: expected a list of {field?, message}, got ${display(assertion.expected)}") }
    val entries = assertion.expected as? JsonArray ?: invalid()
    return entries.map { entry ->
        val fields = entry as? JsonObject ?: invalid()
        val message = (fields["message"] as? JsonPrimitive)?.takeIf { it.isString }?.content ?: invalid()
        FieldError((fields["field"] as? JsonPrimitive)?.takeIf { it.isString }?.content, message)
    }
}

/** A failure has to carry the status on the error itself; only a success reads it off the server. */
private fun checkStatusCode(run: Run, assertion: Assertion) {
    val expected = expectedInt(assertion, "statusCode")
    val error = run.outcome.exceptionOrNull()
    val actual = if (error != null) {
        httpStatusOf(error)?.takeIf { it > 0 }
            ?: fail("Expected status code $expected, but the SDK error carries no HTTP status: $error")
    } else {
        lastStatus(run)
    }
    if (actual.toLong() != expected) fail("Expected status code $expected, got $actual")
}

private fun lastStatus(run: Run): Int = run.recorded.statuses.lastOrNull() ?: 0

private fun checkRequestPath(run: Run, assertion: Assertion, which: Which) {
    val raw = expectedString(assertion, "requestPath")
    val expected = if (run.case.asksAsWritten || !run.case.isGeneratedRoute) raw else withJsonExtension(raw)
    val actual = which.pick(run.recorded.paths) ?: fail(noRequests())
    if (actual != expected) fail("Expected ${which.label} request path \"$expected\", got \"$actual\"")
}

/**
 * HEY answers JSON to paths ending in `.json`, and this SDK puts the extension back on a
 * path whose last segment has none, so the expected path is normalised the same way. A page
 * HEY serves as HTML is the exception: the SDK asks for it as written. So is a hand-written
 * convenience's path, which its fixture writes as sent (see [TestCase.isGeneratedRoute]).
 */
fun withJsonExtension(path: String): String {
    val lastSegment = path.substringAfterLast('/')
    return if (path.isEmpty() || path.endsWith("/") || lastSegment.contains('.')) path else "$path.json"
}

private fun checkRequestMethod(run: Run, assertion: Assertion) {
    val expected = expectedString(assertion, "requestMethod")
    val actual = run.recorded.methods.firstOrNull() ?: fail(noRequests())
    if (actual != expected) fail("Expected request method \"$expected\", got \"$actual\"")
}

private fun checkRequestQuery(run: Run, assertion: Assertion, which: Which) {
    val expected = expectedObject(assertion, assertion.type)
    val query = which.pick(run.recorded.queries) ?: fail(noRequests())
    for ((name, want) in expected) {
        // A scalar the fixture expects once has to be there exactly once: a second copy of an
        // account filter is a request scoped to two accounts, whichever HEY reads.
        val values = query.filter { it.first == name }.map { it.second }
        val got = values.singleOrNull()
        when {
            want is JsonNull && values.isEmpty() -> {}
            want is JsonNull -> fail("Expected ${which.label} query param \"$name\" to be absent, got \"${values.joinToString("&")}\"")
            values.isEmpty() -> fail("Expected ${which.label} query param $name=${display(want)}, got \"\"")
            values.size > 1 -> fail("Expected ${which.label} query param $name=${display(want)} once, got it ${values.size} times")
            got != display(want) -> fail("Expected ${which.label} query param $name=${display(want)}, got \"$got\"")
        }
    }
}

private fun checkRequestBody(run: Run, assertion: Assertion) {
    val expected = expectedObject(assertion, "requestBody")
    val raw = run.recorded.bodies.firstOrNull() ?: fail(noRequests())
    val body: JsonElement = if (raw.isEmpty()) {
        JsonNull
    } else {
        runCatching { kotlinx.serialization.json.Json.parseToJsonElement(raw.decodeToString()) }
            .getOrElse { fail("requestBody: request body is not JSON: $it") }
    }
    for ((path, want) in expected) {
        val got = lookup(body, path)
        when {
            want is JsonNull && got == null -> {}
            want is JsonNull -> fail("Expected body key \"$path\" to be absent, got ${display(got!!)}")
            got == null -> fail("Expected body key \"$path\" = ${display(want)}, but it is absent")
            !valuesMatch(want, got) -> fail("Expected body key \"$path\" = ${display(want)}, got ${display(got)}")
        }
    }
}

private fun checkRequestForm(run: Run, assertion: Assertion, which: Which) {
    val expected = expectedObject(assertion, assertion.type)
    val raw = which.pick(run.recorded.bodies) ?: fail(noRequests())
    val fields = queryPairs(raw.decodeToString())
    for ((name, want) in expected) {
        // A scalar the fixture expects once has to be there exactly once: a second copy with
        // another value is a form the server may read either way.
        val values = fields.filter { it.first == name }.map { it.second }
        val got = values.singleOrNull()
        when {
            want is JsonNull && values.isEmpty() -> {}
            want is JsonNull -> fail("${assertion.type}: expected form field \"$name\" to be absent, got \"${values.joinToString("&")}\"")
            values.isEmpty() -> fail("${assertion.type}: expected form field \"$name\" = ${display(want)}, but it is absent")
            values.size > 1 -> fail("${assertion.type}: expected form field \"$name\" = ${display(want)} once, got it ${values.size} times")
            got != display(want) -> fail("${assertion.type}: expected form field \"$name\" = ${display(want)}, got \"$got\"")
        }
    }
}

private fun checkHeaderPresent(run: Run, assertion: Assertion) {
    val name = assertion.path
    if (run.recorded.headers.isEmpty()) fail("Expected request with header \"$name\", but no requests were recorded")
    val index = assertion.index?.let { requestIndex(run, it) } ?: 0
    if (run.recorded.header(index, name).isNullOrEmpty()) fail("Expected header \"$name\" to be present on request ${index + 1}, but it was not")
}

/**
 * Absent from every request recorded, not only the first: a credential on a resend or a hop
 * has gone out all the same. With an index, absent from that request alone.
 */
private fun checkHeaderAbsent(run: Run, assertion: Assertion) {
    val name = assertion.path
    val indices = assertion.index?.let { listOf(requestIndex(run, it)) } ?: run.recorded.headers.indices.toList()
    for (index in indices) {
        if (run.recorded.header(index, name) != null) fail("Expected header \"$name\" to be absent, but request ${index + 1} carried it")
    }
}

/** A request index as a fixture writes it, 0-based and negative from the end, held to the requests recorded. */
private fun requestIndex(run: Run, index: Int): Int {
    val count = run.recorded.count
    val resolved = if (index < 0) count + index else index
    if (resolved !in 0 until count) fail("Expected a request at index $index, but $count were recorded")
    return resolved
}

/** The one value request [index] carried for [name]; a header missing or sent more than once fails. */
private fun singleHeader(run: Run, index: Int, name: String, label: String): String {
    val values = run.recorded.headerValues(index, name)
    if (values.size != 1) fail("$label: expected request $index to carry \"$name\" exactly once, got ${values.size}: $values")
    return values.single()
}

private fun checkRequestHeaderValue(run: Run, assertion: Assertion) {
    val name = assertion.path
    val expected = expectedString(assertion, "requestHeaderValue")
    val index = requestIndex(run, assertion.index ?: 0)
    val actual = singleHeader(run, index, name, "requestHeaderValue")
    if (actual != expected) fail("Expected request $index header \"$name\" = \"$expected\", got \"$actual\"")
}

private fun checkRequestHeaderSame(run: Run, assertion: Assertion) {
    val name = assertion.path
    val expected = expectedBool(assertion, "requestHeaderSame")
    val first = requestIndex(run, assertion.index ?: fail("requestHeaderSame: index is required"))
    val second = requestIndex(run, assertion.otherIndex ?: fail("requestHeaderSame: otherIndex is required"))
    val a = singleHeader(run, first, name, "requestHeaderSame")
    val b = singleHeader(run, second, name, "requestHeaderSame")
    if ((a == b) != expected) fail("Expected \"$name\" on requests $first and $second to be ${if (expected) "equal" else "different"}, got \"$a\" and \"$b\"")
}

/** The path of the request at the assertion's index, normalised as [checkRequestPath] does. */
private fun checkRequestPathAt(run: Run, assertion: Assertion) {
    val raw = expectedString(assertion, "requestPath")
    val expected = if (run.case.asksAsWritten || !run.case.isGeneratedRoute) raw else withJsonExtension(raw)
    val index = requestIndex(run, assertion.index!!)
    val actual = run.recorded.paths[index]
    if (actual != expected) fail("Expected request $index path \"$expected\", got \"$actual\"")
}

private fun checkLastRequestHeader(run: Run, assertion: Assertion) {
    val name = assertion.path
    val expected = expectedString(assertion, "lastRequestHeader")
    if (run.recorded.headers.isEmpty()) fail("Expected request with header \"$name\", but no requests were recorded")
    val actual = run.recorded.header(run.recorded.headers.size - 1, name) ?: ""
    if (actual != expected) fail("Expected last request header \"$name\" = \"$expected\", got \"$actual\"")
}

private fun checkResponseMeta(run: Run, assertion: Assertion) {
    val page = run.outcome.getOrNull() as? Outcome.Page
        ?: fail("Expected a paginated result to read responseMeta.${assertion.path} from")
    when (assertion.path) {
        "totalCount" -> {
            val expected = expectedInt(assertion, "responseMeta.totalCount")
            val actual = page.totalCount ?: fail("X-Total-Count header not present in response")
            if (actual != expected) fail("Expected X-Total-Count=$expected, got $actual")
        }
        "nextPage" -> {
            val expected = expectedString(assertion, "responseMeta.nextPage")
            val actual = page.nextPage ?: fail("Link header does not contain a valid next URL")
            if (actual != expected) fail("Expected next page \"$expected\", got \"$actual\"")
        }
        else -> fail("Unknown responseMeta path: ${assertion.path}")
    }
}

private fun checkUrlOrigin(run: Run, assertion: Assertion) {
    val expected = expectedString(assertion, "urlOrigin")
    if (expected != "rejected") fail("urlOrigin: unsupported expected value \"$expected\" (only \"rejected\" is supported)")
    val link = run.recorded.links.lastOrNull() ?: fail("No Link header in response to validate origin")
    if (link.isNullOrEmpty()) fail("No Link header in response to validate origin")
    val target = nextLink(link) ?: fail("No next URL found in Link header: $link")
    val server = URI(run.baseUrl)
    val next = runCatching { URI(target) }.getOrNull()?.takeIf { it.isAbsolute }
        ?: fail("Expected cross-origin Link URL for rejection test, but got relative URL: $target")
    if (sameOrigin(next, server)) fail("Expected cross-origin Link URL for rejection test, but $target has same origin as server")
    checkNextPageRefused(run)
}

private fun port(uri: URI): Int = if (uri.port >= 0) uri.port else if (uri.scheme.equals("https", true)) 443 else 80

private fun sameOrigin(a: URI, b: URI): Boolean =
    a.scheme.equals(b.scheme, ignoreCase = true) && a.host.orEmpty().equals(b.host.orEmpty(), ignoreCase = true) && port(a) == port(b)

private fun checkNextPageRefused(run: Run) {
    val page = run.outcome.getOrElse { fail("Expected a paginated result to read the next page from, got: $it") } as? Outcome.Page
        ?: fail("Expected a paginated result to read the next page from")
    val check = page.nextUrlCheck ?: fail("Expected a paginated result to read the next page from")
    val error = check.exceptionOrNull() ?: fail("Expected the cross-origin next page to be refused, but the SDK followed it")
    val code = (error as? HeyException)?.code
    if (code != HeyException.CODE_USAGE) fail("Expected the cross-origin next page to be refused as a usage error, got ${code ?: error}")
}

private fun checkResponseBody(run: Run, assertion: Assertion) {
    val path = assertion.path
    val outcome = run.outcome.getOrElse { fail("Expected responseBody.$path, got: $it") }
    val body = outcome.body() ?: fail("Expected responseBody.$path, but no response body captured")
    val actual = lookup(body, path) ?: fail("Expected responseBody.$path, but field not present")
    if (!valuesMatch(assertion.expected, actual, instants = true)) fail("Expected responseBody.$path = ${display(assertion.expected)}, got ${display(actual)}")
}

private enum class Which(val label: String) {
    FIRST("first"),
    LAST("last"),
    ;

    fun <T> pick(values: List<T>): T? = if (this == FIRST) values.firstOrNull() else values.lastOrNull()
}

private fun noRequests(): String = "Expected a request, but none were recorded"

private fun expectedInt(assertion: Assertion, label: String): Long =
    (assertion.expected as? JsonPrimitive)?.longOrNull ?: fail("$label: expected an integer, got ${display(assertion.expected)}")

private fun expectedBool(assertion: Assertion, label: String): Boolean =
    (assertion.expected as? JsonPrimitive)?.booleanOrNull ?: fail("$label: expected a bool, got ${display(assertion.expected)}")

private fun expectedString(assertion: Assertion, label: String): String =
    (assertion.expected as? JsonPrimitive)?.takeIf { it.isString }?.content ?: fail("$label: expected a string, got ${display(assertion.expected)}")

private fun expectedObject(assertion: Assertion, label: String): JsonObject =
    assertion.expected as? JsonObject ?: fail("$label: expected an object, got ${display(assertion.expected)}")

/** Walks a JSON value by a dot-separated path, reading integer segments as array indexes. */
fun lookup(value: JsonElement, path: String): JsonElement? {
    var current: JsonElement = value
    for (segment in path.split('.')) {
        current = when (current) {
            is JsonObject -> current[segment] ?: return null
            is JsonArray -> segment.toIntOrNull()?.let { current.getOrNull(it) } ?: return null
            else -> return null
        }
    }
    return current
}

/**
 * Whether two JSON values are the same value of the same kind. A number and the string of
 * that number are not: an SDK that writes `"1"` where the fixture expects `1` has changed the
 * type on the wire, which is what these fixtures exist to catch. Numbers compare as numbers,
 * so `1` and `1.0` agree. With [instants], which only a responseBody assertion passes, two
 * RFC 3339 date-times compare as the instants they name: the SDK reads a `format: date-time`
 * member as an instant and writes it back in UTC, so `2026-01-02T03:04:05.678+05:30` and
 * `2026-01-01T21:34:05.678Z` agree, while a dropped offset or fraction does not. A request
 * body is the wire itself, so there its strings must be exactly what the fixture says.
 */
fun valuesMatch(expected: JsonElement, actual: JsonElement, instants: Boolean = false): Boolean {
    if (expected is JsonPrimitive && actual is JsonPrimitive) {
        if (expected.isString != actual.isString) return false
        if (expected.isString) {
            if (!instants) return expected.content == actual.content
            val expectedInstant = instantOrNull(expected.content)
            val actualInstant = instantOrNull(actual.content)
            if (expectedInstant != null && actualInstant != null) return expectedInstant == actualInstant
            return expected.content == actual.content
        }
        // Exact decimal arithmetic: 1 and 1.0 are the same number, 9007199254740993 and
        // 9007199254740992.0 are not, whatever a double would make of them.
        val expectedNumber = expected.content.toBigDecimalOrNull()
        val actualNumber = actual.content.toBigDecimalOrNull()
        if (expectedNumber != null && actualNumber != null) return expectedNumber.compareTo(actualNumber) == 0
        val expectedBool = expected.booleanOrNull
        val actualBool = actual.booleanOrNull
        if (expectedBool != null && actualBool != null) return expectedBool == actualBool
        return expected.content == actual.content
    }
    return expected == actual
}

/** The instant an RFC 3339 date-time names, or null for any other string: a bare date is not one. */
fun instantOrNull(value: String): java.time.Instant? =
    runCatching { java.time.OffsetDateTime.parse(value).toInstant() }.getOrNull()

fun display(value: JsonElement): String = if (value is JsonPrimitive && value.isString) value.content else value.toString()
