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
     * Edits a snippet. A field left null is left off the wire, and so left as it was; empty
     * [content] clears it. An empty [name] is left off like a null one, since HEY would save a
     * blank one as "Snippet". The generated [update] takes the same request as a body.
     */
    suspend fun update(snippetId: Long, name: String? = null, content: String? = null) {
        update(
            snippetId,
            UpdateSnippetRequestContent(
                snippet = OptionalSnippetParams(name = name?.ifEmpty { null }, content = content),
            ),
        )
    }
}
