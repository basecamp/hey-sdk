package com.basecamp.hey.services

import com.basecamp.hey.FormSuccess
import com.basecamp.hey.HeyClient
import com.basecamp.hey.Method
import com.basecamp.hey.submitForm
import com.basecamp.hey.writeInfo
import com.basecamp.hey.generated.services.ClipsService as GeneratedClipsService

/**
 * Clips service with the writes on top of the generated surface (`list`). Clips have no
 * JSON surface for writes — a write answers with a Turbo Stream rather than a record — so
 * both of them are browser form posts. They go out accepting any type, as Go and Rust send them, which HEY answers
 * with the Turbo Stream: a browser's `Accept` gets a 406 for a create and a redirect for a
 * delete.
 */
class ClipsService(client: HeyClient) : GeneratedClipsService(client) {
    /**
     * Clips a piece of an entry, so it can be found again without the thread. HEY answers it
     * with a 200 Turbo Stream, which is the success. Any other redirect or 2xx, a redirect included
     * (HEY's account guards send a write to an account page before it runs), is a
     * [com.basecamp.hey.HeyException.Api] carrying the status and request id, and is not followed.
     */
    suspend fun create(entryId: Long, content: String) {
        val operation = client.form(Method.POST, "/clips")
        operation.info(writeInfo("Clips", "CreateClip", "clip", entryId))
        operation.form(listOf("clip[entry_id]" to entryId.toString(), "clip[content]" to content))
        operation.accept("*/*")
        client.submitForm(operation, FormSuccess.answersDocument())
    }

    /**
     * Throws a clip away. HEY answers it with a 200 Turbo Stream, which is the success. Any
     * other answer, a redirect included (HEY's account guards send a write to an account page
     * before it runs), is a [com.basecamp.hey.HeyException.Api] carrying the status and
     * request id, and is not followed.
     */
    suspend fun delete(clipId: Long) {
        val operation = client.form(Method.DELETE, "/clips/$clipId")
        operation.info(writeInfo("Clips", "DeleteClip", "clip", clipId))
        operation.accept("*/*")
        client.submitForm(operation, FormSuccess.answersDocument())
    }
}
