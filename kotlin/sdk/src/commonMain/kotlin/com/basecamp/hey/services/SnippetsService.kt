package com.basecamp.hey.services

import com.basecamp.hey.HeyClient
import com.basecamp.hey.generated.models.CreateSnippetRequestContent
import com.basecamp.hey.generated.models.OptionalSnippetParams
import com.basecamp.hey.generated.models.Snippet
import com.basecamp.hey.generated.models.SnippetParams
import com.basecamp.hey.generated.models.UpdateSnippetRequestContent
import com.basecamp.hey.generated.services.SnippetsService as GeneratedSnippetsService

/** Snippets service with name-and-content conveniences on top of the generated surface. */
class SnippetsService(client: HeyClient) : GeneratedSnippetsService(client) {
    /** Saves a snippet and returns it. The generated [create] takes the same request as a body. */
    suspend fun create(name: String, content: String): Snippet =
        create(CreateSnippetRequestContent(snippet = SnippetParams(name = name, content = content)))

    /**
     * Edits a snippet. An empty field is left off the wire, and so left as it was. The generated
     * [update] takes the same request as a body.
     */
    suspend fun update(snippetId: Long, name: String, content: String) {
        update(
            snippetId,
            UpdateSnippetRequestContent(
                snippet = OptionalSnippetParams(name = name.ifEmpty { null }, content = content.ifEmpty { null }),
            ),
        )
    }
}
