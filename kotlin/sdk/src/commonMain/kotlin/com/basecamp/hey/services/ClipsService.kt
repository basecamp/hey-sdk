package com.basecamp.hey.services

import com.basecamp.hey.HeyClient
import com.basecamp.hey.generated.models.Clip
import com.basecamp.hey.generated.models.ClipParams
import com.basecamp.hey.generated.models.CreateClipRequestContent
import com.basecamp.hey.generated.services.ClipsService as GeneratedClipsService

/** Clips service with an entry-and-content convenience on top of the generated surface. */
class ClipsService(client: HeyClient) : GeneratedClipsService(client) {
    /**
     * Clips a piece of an entry, so it can be found again without the thread, and returns the
     * clip. The generated [create] takes the same request as a body.
     */
    suspend fun create(entryId: Long, content: String): Clip =
        create(CreateClipRequestContent(clip = ClipParams(entryId = entryId, content = content)))
}
