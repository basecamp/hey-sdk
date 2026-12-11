package com.basecamp.hey

import java.io.File
import kotlin.test.Test
import kotlin.test.assertTrue

/**
 * Every form convenience declares its success answer. A form write's redirect proves nothing
 * on its own — HEY's account guards answer every write with a 303 to an account page before
 * the action runs — so a convenience that builds a form request ([HeyClient.form], a form
 * body on a [HeyClient.request], or a generated operation sent with
 * [Operation.formRepresentation]) sends it through
 * `submitForm`, which makes it name the one answer it takes for success. [HeyClient.sendForm]
 * hands back any 302 or 303, and [HeyClient.execute] any answer at all, so neither is how a
 * convenience sends a form.
 */
class FormConveniencesTest {
    private val services = File("src/commonMain/kotlin/com/basecamp/hey/services")

    /** Where each function starts, so a form request and the send it goes out through are read as one body. */
    private val function = Regex("""(?m)^\s*(?:(?:private|internal|public|override|protected)\s+)*(?:suspend\s+)?fun\s""")
    /** A form request: [HeyClient.form], a form body on any request (`operation.form(...)`), or a generated operation sent as a form. */
    private val buildsForm = Regex("""\.form\(|\.formRepresentation\(\)""")
    private val rawSend = Regex("""\bsendForm\(""")

    @Test
    fun everyFormConvenienceDeclaresItsSuccess() {
        val files = services.listFiles { file -> file.extension == "kt" }.orEmpty()
        assertTrue(files.size > 10, "the services are where this test looks: ${services.absolutePath}")
        val undeclared = mutableListOf<String>()
        var forms = 0
        for (file in files) {
            val source = file.readText()
            if (rawSend.containsMatchIn(source)) undeclared += "${file.name}: sends a form through sendForm"
            for (body in function.split(source).drop(1)) {
                if (!buildsForm.containsMatchIn(body)) continue
                forms += 1
                if (!body.contains("submitForm(")) undeclared += "${file.name}: fun ${body.substringBefore('(')} builds a form request but does not send it through submitForm"
            }
        }
        assertTrue(forms >= 12, "every form convenience was found, not none of them: $forms")
        assertTrue(undeclared.isEmpty(), undeclared.joinToString("\n"))
    }
}
