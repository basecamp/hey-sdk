package com.basecamp.hey.services

import com.basecamp.hey.FormSuccess
import com.basecamp.hey.HeyClient
import com.basecamp.hey.HeyException
import com.basecamp.hey.Method
import com.basecamp.hey.submitForm
import com.basecamp.hey.writeInfo
import com.basecamp.hey.generated.services.SnippetsService as GeneratedSnippetsService

/**
 * Snippets service with the writes on top of the generated surface (`list`). Snippets have
 * no JSON surface for writes — every one of them redirects — so they are browser form posts.
 */
class SnippetsService(client: HeyClient) : GeneratedSnippetsService(client) {
    /**
     * Saves a snippet. HEY answers it with a redirect to the snippets, `/snippets`, which is the
     * success.
     * Any other redirect or 2xx, including a redirect anywhere else (HEY's account guards send a
     * write to an account page before it runs), is a [HeyException.Api] carrying the status and
     * request id, and is not followed.
     */
    suspend fun create(name: String, content: String) {
        val operation = client.form(Method.POST, "/snippets")
        operation.info(writeInfo("Snippets", "CreateSnippet", "snippet"))
        operation.form(snippetFields(name, content))
        client.submitForm(operation, SNIPPETS)
    }

    /**
     * Edits a snippet. An empty field is left out of the form, and so left as it was. HEY
     * answers it with a redirect to the snippets, `/snippets`, which is the success.
     * Any other redirect or 2xx, including a redirect anywhere else (HEY's account guards send a
     * write to an account page before it runs), is a [HeyException.Api] carrying the status and
     * request id, and is not followed.
     */
    suspend fun update(snippetId: Long, name: String, content: String) {
        val operation = client.form(Method.PATCH, "/snippets/$snippetId")
        operation.info(writeInfo("Snippets", "UpdateSnippet", "snippet", snippetId))
        operation.form(snippetFields(name, content))
        client.submitForm(operation, SNIPPETS)
    }

    /**
     * Throws a snippet away. HEY answers it with a redirect to the snippets, `/snippets`, which
     * is the success.
     * Any other redirect or 2xx, including a redirect anywhere else (HEY's account guards send a
     * write to an account page before it runs), is a [HeyException.Api] carrying the status and
     * request id, and is not followed.
     */
    suspend fun delete(snippetId: Long) {
        val operation = client.form(Method.DELETE, "/snippets/$snippetId")
        operation.info(writeInfo("Snippets", "DeleteSnippet", "snippet", snippetId))
        client.submitForm(operation, SNIPPETS)
    }
}

/** Where HEY sends every snippet write it made. */
private val SNIPPETS = FormSuccess.redirectsTo("/snippets")

private fun snippetFields(name: String, content: String): List<Pair<String, String>> {
    val fields = mutableListOf<Pair<String, String>>()
    if (name.isNotEmpty()) fields += "snippet[name]" to name
    if (content.isNotEmpty()) fields += "snippet[content]" to content
    return fields
}
