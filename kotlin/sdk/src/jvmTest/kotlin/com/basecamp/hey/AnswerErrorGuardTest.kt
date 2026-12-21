package com.basecamp.hey

import java.io.File
import kotlin.test.Test
import kotlin.test.assertTrue

/**
 * Only [Response.answerError] (Response.kt) makes an error of an answer a convenience reads
 * itself, so every such error carries the request id, and the key of the create it answers,
 * that the answer records.
 *
 * What this holds, in every non-comment line of `commonMain/.../services/`: no read of an
 * answer's `X-Request-Id`, no `httpStatus` taken off an answer's `status`, and no
 * `idempotencyKey` or [HeyException.keyedCopy] written by hand. What it cannot see: an error
 * built in another package and thrown through a service, a status held in a local of another
 * name, or an argument on a line apart from its call.
 */
class AnswerErrorGuardTest {
    private val forbidden = listOf(
        Regex("(?i)x-request-id") to "reads an answer's request id",
        Regex("""httpStatus\s*=\s*\w+\.status\b""") to "builds an error from an answer's status",
        Regex("""\.idempotencyKey\s*=[^=]|idempotencyKey\s*=\s*\w""") to "keys an error by hand",
        Regex("""keyedCopy\(""") to "keys an error by hand",
    )

    @Test
    fun onlyAnswerErrorKeysAnAnswer() {
        val services = File("src/commonMain/kotlin/com/basecamp/hey/services")
        assertTrue(services.isDirectory, "no services at ${services.absolutePath}")
        val found = services.walk().filter { it.isFile && it.extension == "kt" }.flatMap { file ->
            file.readLines().withIndex()
                .filterNot { (_, line) -> line.trimStart().let { it.startsWith("//") || it.startsWith("*") || it.startsWith("/*") } }
                .flatMap { (index, line) ->
                    forbidden.filter { (pattern, _) -> pattern.containsMatchIn(line) }
                        .map { (_, what) -> "${file.path}:${index + 1}: $what" }
                }
        }.toList()
        assertTrue(found.isEmpty(), "make the error through Response.answerError or Response.refusal:\n" + found.joinToString("\n"))
    }
}
