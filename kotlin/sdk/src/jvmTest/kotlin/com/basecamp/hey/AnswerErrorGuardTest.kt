package com.basecamp.hey

import java.io.File
import kotlin.test.Test
import kotlin.test.assertTrue

/**
 * Only [Response.answerError] (Response.kt) makes an error of an answer a convenience or a
 * decoder reads, so every such error carries the request id, and the key of the create it
 * answers, that the answer records.
 *
 * What this holds, line by line, in every non-comment line it reads:
 * - In `commonMain/.../services/`, no read of an answer's `X-Request-Id`, no `httpStatus` taken
 *   off an answer's `status`, and no `idempotencyKey` or [HeyException.keyedCopy] written by hand.
 * - In Response.kt, every [HeyException] it constructs sits inside an `answerError { … }` on
 *   the same line, its request id is the one `answerError` hands it, and only `answerError` and
 *   `keyed` read the request id header or write a key.
 *
 * What it cannot see: an error built in another file and thrown through a service, a status
 * held in a local of another name, an argument on a line apart from its call, or an error
 * Response.kt throws that something else built and that skipped `keyed`.
 */
class AnswerErrorGuardTest {
    private val root = File("src/commonMain/kotlin/com/basecamp/hey")

    private val inServices = listOf(
        Regex("(?i)x-request-id") to "reads an answer's request id",
        Regex("""httpStatus\s*=\s*\w+\.status\b""") to "builds an error from an answer's status",
        Regex("""\.idempotencyKey\s*=[^=]|idempotencyKey\s*=\s*\w""") to "keys an error by hand",
        Regex("""keyedCopy\(""") to "keys an error by hand",
    )

    private fun codeLines(file: File) = file.readLines().withIndex()
        .filterNot { (_, line) -> line.trimStart().let { it.startsWith("//") || it.startsWith("*") || it.startsWith("/*") } }

    @Test
    fun onlyAnswerErrorKeysAnAnswer() {
        val services = File(root, "services")
        assertTrue(services.isDirectory, "no services at ${services.absolutePath}")
        val found = services.walk().filter { it.isFile && it.extension == "kt" }.flatMap { file ->
            codeLines(file).flatMap { (index, line) ->
                inServices.filter { (pattern, _) -> pattern.containsMatchIn(line) }
                    .map { (_, what) -> "${file.path}:${index + 1}: $what" }
            }
        }.toList()
        assertTrue(found.isEmpty(), "make the error through Response.answerError or Response.refusal:\n" + found.joinToString("\n"))
    }

    @Test
    fun everyErrorResponseMakesGoesThroughAnswerError() {
        val file = File(root, "Response.kt")
        val found = codeLines(file).flatMap { (index, line) ->
            val construction = Regex("""HeyException\.\w+\(""").containsMatchIn(line)
            val sanctioned = line.contains("answerError {")
            val definesAnswerError = line.trimStart().startsWith("build(status, header(\"X-Request-Id\"))")
            val definesKeyed = line.contains("error.keyedCopy(idempotencyKey")
            listOfNotNull(
                "constructs an error outside answerError".takeIf { construction && !sanctioned },
                "names a request id answerError did not hand it".takeIf { Regex("""requestId\s*=\s*(?!requestId\b)""").containsMatchIn(line) },
                "reads the request id header".takeIf { Regex("(?i)x-request-id").containsMatchIn(line) && !definesAnswerError },
                "keys an error by hand".takeIf { (Regex("""idempotencyKey\s*=\s*idempotencyKey""").containsMatchIn(line) && !definesAnswerError) || (line.contains("keyedCopy(") && !definesKeyed) },
            ).map { "${file.path}:${index + 1}: $it" }
        }
        assertTrue(found.isEmpty(), "make the error through answerError or keyed:\n" + found.joinToString("\n"))
    }
}
