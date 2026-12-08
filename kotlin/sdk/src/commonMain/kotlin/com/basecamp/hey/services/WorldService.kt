package com.basecamp.hey.services

import com.basecamp.hey.FormSuccess
import com.basecamp.hey.HeyClient
import com.basecamp.hey.HeyException
import com.basecamp.hey.Method
import com.basecamp.hey.OperationInfo
import com.basecamp.hey.encodePathSegment
import com.basecamp.hey.redirectSegments
import com.basecamp.hey.submitForm
import com.basecamp.hey.writeInfo
import kotlin.random.Random

/** The recipient that turns a message into a HEY World post. */
const val WORLD_ADDRESS: String = "world@hey.com"

/** Where a published message lands, and what the token naming the post follows. */
private const val POST_PATH = "/world/posts/"

/** The part a subscriber import is read from. */
private const val IMPORT_PART = "world_list_import[source]"

/** The file name an import falls back to when the caller names none. */
private const val DEFAULT_IMPORT_FILENAME = "subscribers.csv"

/**
 * HEY World — the blog you write by sending an email. None of it is JSON: a post is created
 * by emailing [WORLD_ADDRESS], an edit answers a redirect, and the subscriber list is a CSV
 * stream. There is no generated counterpart, so this is the whole of the service.
 */
class WorldService(client: HeyClient) : BaseService(client) {
    /**
     * Writes a HEY World post by sending a message to [WORLD_ADDRESS], and answers the post's
     * token — the handle [updatePost] and [deletePost] take. HEY answers a publish with a
     * redirect to the post, `/world/posts/{token}`, which is the success and is not followed;
     * the token is HEY's lowercase hex (`SecureRandom.hex`), so `/world/posts/new` is no post.
     * Any other redirect or 2xx, including a redirect to a draft HEY kept unsent or to an account page
     * (HEY's account guards send a write to an account page before it runs), is a
     * [HeyException.Api] carrying the status and request id.
     */
    suspend fun publish(subject: String, content: String): String {
        val info = writeInfo("World", "PublishWorldPost", "world_post")
        // The sender lookup and the post are one operation: the hooks hear it start before the
        // identity read and end with whichever error the caller gets, the lookup's included.
        return client.asOperation(info) {
            val senderId = client.defaultSenderIdQuietly()
            val operation = client.form(Method.POST, "/messages")
            operation.info(info)
            operation.form(
                listOf(
                    "acting_sender_id" to senderId.toString(),
                    "message[subject]" to subject,
                    "message[content]" to content,
                    "entry[addressed][directly]" to WORLD_ADDRESS,
                    "entry[status]" to "active",
                ),
            )
            operation.quiet()
            // The token is the post's own segment: the check has already read the Location as
            // `/world/posts/{token}`.
            client.submitForm(operation, FormSuccess.redirectsTo("/world/posts/{hex}")) { response ->
                redirectSegments(response.header("Location").orEmpty()).orEmpty().last()
            }
        }
    }

    /**
     * Edits a published post. An empty subject or body is left off the wire, and HEY leaves
     * what a request does not name alone. HEY answers it with a redirect to the post,
     * `/world/posts/{token}`, the token as sent, which is the success. Any other redirect or 2xx,
     * including a redirect anywhere else (HEY's account guards send a write to an account
     * page before it runs), is a [HeyException.Api] carrying the status and request id, and
     * is not followed.
     */
    suspend fun updatePost(token: String, subject: String, content: String) {
        val fields = mutableListOf<Pair<String, String>>()
        if (subject.isNotEmpty()) fields += "world_post[subject]" to subject
        if (content.isNotEmpty()) fields += "world_post[content]" to content
        val operation = client.form(Method.PATCH, postPath(token))
        operation.info(writeInfo("World", "UpdateWorldPost", "world_post"))
        operation.form(fields)
        client.submitForm(operation, FormSuccess.redirectsToExactly("world", "posts", token))
    }

    /**
     * Takes a post off HEY World. HEY answers it with a redirect to the post's list,
     * `/world/lists/{list}`; any list counts, since the token alone does not say which one the
     * post was on. A client whose User-Agent is a HEY native app's is answered instead with
     * turbo-rails' 303 to `/recede_historical_location`, which is the success too. Any other redirect or 2xx, including a redirect anywhere else (HEY's account guards
     * send a write to an account page before it runs), is a [HeyException.Api] carrying the
     * status and request id, and is not followed.
     */
    suspend fun deletePost(token: String) {
        val operation = client.form(Method.DELETE, postPath(token))
        operation.info(writeInfo("World", "DeleteWorldPost", "world_post"))
        client.submitForm(operation, FormSuccess.redirectsTo("/world/lists/*", "/recede_historical_location"))
    }

    /**
     * The confirmed subscribers of a list as CSV, with the columns `email_address` and
     * `subscribed_at`. The list is named by its author's email address, which goes into the
     * path escaped as every modelled route escapes a parameter, so the `@` goes out as `%40`.
     */
    suspend fun exportSubscribers(listEmailAddress: String): ByteArray {
        val operation = client.request(Method.GET, "/world/lists/${encodePathSegment(listEmailAddress)}/export.csv")
        operation.info(OperationInfo(service = "World", operation = "ExportWorldSubscribers", resourceType = "world_list", isMutation = false))
        operation.withoutJsonSuffix()
        operation.accept("text/csv")
        return client.execute(operation) { it.body }
    }

    /**
     * Uploads a CSV of subscribers to a list. A blank [filename] becomes `subscribers.csv`,
     * and one that does not already end in `.csv` gets it added: HEY reads the import by its
     * extension.
     *
     * HEY answers an upload it accepted with a redirect to the import,
     * `/world/lists/{list}/imports/{id}`, and processes the file in the background: a return
     * means HEY accepted the import, not that it added the subscribers, and the processing can
     * still fail. Any other redirect or success is not a confirmed import and is a
     * [HeyException.Api] with its status and request id: HEY sends a file it refuses back to the
     * upload form, `/world/lists/{list}/imports/new`. An error status maps as any request's does,
     * so a 422 is a [HeyException.Validation].
     */
    suspend fun importSubscribers(listEmailAddress: String, filename: String, csv: ByteArray) {
        val (contentType, body) = subscriberImportBody(filename, csv)
        val operation = client.form(Method.POST, "/world/lists/${encodePathSegment(listEmailAddress)}/imports")
        operation.info(writeInfo("World", "ImportWorldSubscribers", "world_list"))
        operation.bodyBytes(contentType, body)
        client.submitForm(operation, FormSuccess.redirectsTo("/world/lists/*/imports/#"))
    }
}

/** The HEY World service: publishing posts and keeping a list's subscribers. */
val HeyClient.world: WorldService
    get() = service("World") { WorldService(this) }

private fun postPath(token: String): String = POST_PATH + encodePathSegment(token)

/**
 * The CSV wrapped in the multipart form the import endpoint expects, and the content type
 * naming the boundary it was built with.
 */
internal fun subscriberImportBody(filename: String, csv: ByteArray): Pair<String, ByteArray> {
    // The filename goes into a header line of the multipart body as written; a line break in
    // it would end that line and start another part's headers.
    if (filename.any { it == '\r' || it == '\n' }) throw HeyException.Usage("a subscriber import filename cannot contain a line break")
    val boundary = Random.nextBytes(16).joinToString("") { byte -> (byte.toInt() and 0xFF).toString(16).padStart(2, '0') }
    val head = "--$boundary\r\nContent-Disposition: form-data; name=\"$IMPORT_PART\"; filename=\"${escapeQuotes(importFilename(filename))}\"\r\nContent-Type: application/octet-stream\r\n\r\n"
    val tail = "\r\n--$boundary--\r\n"
    return "multipart/form-data; boundary=$boundary" to (head.encodeToByteArray() + csv + tail.encodeToByteArray())
}

/** The same case-sensitive suffix check Go makes, so every SDK sends the same filename. */
internal fun importFilename(filename: String): String = when {
    filename.isEmpty() -> DEFAULT_IMPORT_FILENAME
    filename.endsWith(".csv") -> filename
    else -> "$filename.csv"
}

/** A quote or a backslash would end the header field early, so both are escaped the way Go's `mime/multipart` escapes them. */
private fun escapeQuotes(text: String): String = text.replace("\\", "\\\\").replace("\"", "\\\"")
