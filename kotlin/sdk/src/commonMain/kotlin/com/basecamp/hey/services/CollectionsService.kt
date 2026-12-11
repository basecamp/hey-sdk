package com.basecamp.hey.services

import com.basecamp.hey.HeyClient
import com.basecamp.hey.generated.models.Collection
import com.basecamp.hey.generated.models.CollectionParams
import com.basecamp.hey.generated.models.CollectionPayload
import com.basecamp.hey.generated.models.CreateCollectionRequestContent
import com.basecamp.hey.generated.models.UpdateCollectionRequestContent
import com.basecamp.hey.generated.services.CollectionsService as GeneratedCollectionsService

/** What a new collection is made of. */
data class CreateCollectionParams(
    /** What the collection is called. */
    val name: String,
    /** The blurb shown under the name. */
    val summary: String? = null,
    /** The account that owns it. Null leaves HEY to pick your first. */
    val accountId: Long? = null,
)

/**
 * What an edit changes about a collection. A field left unset — null or empty — is left off
 * the wire, and HEY leaves what a request does not name alone.
 */
data class UpdateCollectionParams(
    /** A new name. */
    val name: String? = null,
    /** A new blurb under the name. */
    val summary: String? = null,
)

/** Collections service with parameter conveniences on top of the generated surface. */
class CollectionsService(client: HeyClient) : GeneratedCollectionsService(client) {
    /** Makes a collection and returns it. The generated [create] takes the same request as a body. */
    suspend fun create(params: CreateCollectionParams): Collection =
        create(
            CreateCollectionRequestContent(
                accountId = params.accountId,
                collection = CollectionParams(name = params.name, summary = present(params.summary)),
            ),
        )

    /** Renames a collection or changes its summary. The generated [update] takes the same request as a body. */
    suspend fun updateCollection(collectionId: Long, params: UpdateCollectionParams) {
        val body = UpdateCollectionRequestContent(
            collection = CollectionPayload(name = present(params.name), summary = present(params.summary)),
        )
        update(collectionId, body)
    }

    /** Files a topic into a collection. The generated [createTopicCollecting] is the same call. */
    suspend fun addTopic(topicId: Long, collectionId: Long) = createTopicCollecting(topicId, collectionId)

    /**
     * Takes a topic back out of a collection. A shadowed topic is left alone. The generated
     * [deleteTopicCollecting] is the same call.
     */
    suspend fun removeTopic(topicId: Long, collectionId: Long) = deleteTopicCollecting(topicId, collectionId)
}

/** An empty string is no value, and is left off the wire like a null one — the omission is what tells HEY to leave the field as it is. */
private fun present(value: String?): String? = value?.takeIf { it.isNotEmpty() }
