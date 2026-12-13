package com.basecamp.hey.services

import com.basecamp.hey.HeyClient
import com.basecamp.hey.HeyException
import com.basecamp.hey.Method
import com.basecamp.hey.Operation
import com.basecamp.hey.generated.Routes
import com.basecamp.hey.json
import com.basecamp.hey.generated.models.CreateDirectUploadRequestContent
import com.basecamp.hey.generated.models.DirectUpload
import com.basecamp.hey.generated.models.DirectUploadBlob
import com.basecamp.hey.generated.models.DirectUploadTarget
import com.basecamp.hey.md5
import com.basecamp.hey.parseAbsoluteUrl
import com.basecamp.hey.requireSecureEndpoint
import io.ktor.http.HttpHeaders
import io.ktor.http.headers
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import kotlinx.io.IOException
import kotlinx.io.buffered
import kotlinx.io.files.Path
import kotlinx.io.files.SystemFileSystem
import kotlin.io.encoding.Base64
import com.basecamp.hey.generated.services.AttachmentsService as GeneratedAttachmentsService

/** A path part that climbs to the one above it. */
private const val CLIMB = ".."

/** What an attachment is taken to be when the caller names no content type. */
private const val DEFAULT_CONTENT_TYPE = "application/octet-stream"

/**
 * Attachments service: uploading an outgoing attachment on top of the generated
 * `createDirectUpload`, and downloading one to a file. An upload takes two requests — HEY
 * reserves an Active Storage blob and names a storage URL, and the bytes then go to that URL
 * rather than to HEY.
 */
class AttachmentsService(client: HeyClient) : GeneratedAttachmentsService(client) {
    /**
     * Downloads the file HEY serves at [path] to the file at [to], a piece at a time as it
     * arrives, so a file of any size goes without being held, as [HeyClient.download] says;
     * answers how many bytes it is. [path] is one of HEY's own, relative to the client's base
     * URL and escaped as a request line wants it, such as a blob's
     * `/rails/active_storage/blobs/redirect/...`. It goes out with the client's
     * credentials and account scope, with no `.json` put on it, asking for any type, and the
     * redirect to the storage service is followed without them.
     *
     * A path with a `..` part would name another of HEY's paths than the file's, so it is
     * refused before anything is sent. [progress] hears the bytes written as they go in, from
     * zero, on the I/O thread that writes them, so it hands the count on and returns.
     */
    suspend fun download(path: String, to: Path, progress: (received: Long) -> Unit = {}): Long {
        if (path.isEmpty()) throw HeyException.Usage("a download needs the attachment's path")
        if (path.substringBefore('?').split('/').any(::climbs)) {
            throw HeyException.Usage("an attachment's path may not climb out of it with \"..\"")
        }
        val operation = client.request(Method.GET, path).withoutJsonSuffix().accept("*/*")
        return client.download(operation, to, progress)
    }

    /**
     * Reserves an Active Storage blob and uploads the bytes to the storage URL HEY named.
     * The answer's `attachableSgid` is what embeds the attachment in Trix rich text.
     *
     * Empty content is an empty attachment rather than a mistake, so only a missing
     * filename is refused.
     *
     * The PUT to storage is bounded wherever no bytes move rather than by the client's
     * `timeout`, so a large file on a slow link still goes: 30 seconds for the TCP connect, 40
     * for everything before the first byte of the file is taken (the connect, a proxy's
     * `CONNECT`, the TLS handshake), and two minutes in which the transport takes no chunk of
     * the file, the storage service doesn't answer once the transport has taken the last
     * chunk, or its answer delivers no byte. The transport holds what it has taken in buffers
     * ahead of the wire — about 3 MiB on CIO — so that last stretch of the file (all of a
     * smaller one) has the two minutes as a whole to reach storage and be answered. A bound
     * lapsing fails the upload as a retryable [HeyException.Network] whose hint names the
     * phase. The PUT is sent once, as any failure of it is. A stall in the answer's body once
     * its status has come leaves the status standing. The client's `timeout` bounds the
     * reservation, not the PUT; cancelling the calling coroutine cancels both.
     */
    suspend fun upload(filename: String, contentType: String? = null, content: ByteArray): DirectUpload =
        upload(filename, contentType, content.size.toLong(), { md5(content) }, progress = null) { type -> bodyBytes(type, content) }

    /**
     * [upload], telling [progress] how many bytes the storage put has sent as the engine reads
     * them to send, never what a buffer on the way accepted (CIO reads them into its connection's
     * own channel, so there the count leads the socket by what that holds), from zero at each
     * send (a redirect that keeps the body counts it again), on the transport's own thread, so it hands the count on and returns.
     * What [progress] throws ends the upload as it was thrown.
     */
    suspend fun upload(
        filename: String,
        contentType: String? = null,
        content: ByteArray,
        progress: (sent: Long) -> Unit,
    ): DirectUpload =
        upload(filename, contentType, content.size.toLong(), { md5(content) }, progress = progress) { type -> bodyBytes(type, content) }

    /**
     * [upload] from the file at [path], read a piece at a time, so a file of any size goes
     * without being held: it is read once for its length and checksum, on the client's I/O
     * dispatcher, and again as it goes. A file that cannot be read is refused as a
     * [HeyException.Usage] before HEY is asked, and so is one whose length changed while it
     * went: the put fails before its last chunk, so storage never takes other bytes than the
     * ones reserved. [progress] hears the bytes sent as the [ByteArray] overload's does.
     */
    suspend fun upload(
        filename: String,
        contentType: String? = null,
        path: Path,
        progress: (sent: Long) -> Unit = {},
    ): DirectUpload {
        if (filename.isEmpty()) throw HeyException.Usage("an attachment needs a filename")
        val (length, checksum) = try {
            measured(path, client.shared.io)
        } catch (unread: IOException) {
            throw HeyException.Usage("the attachment at $path cannot be read: ${unread.message}")
        }
        // A put that ended on a file no longer the length reserved, as one being written or
        // removed ends it, is the caller's to settle: a retry would send the same changed file.
        val settle: suspend (HeyException.Network) -> HeyException = { failed ->
            if (lengthNow(path, client.shared.io) == length) failed
            else HeyException.Usage("the attachment at $path changed while it was uploaded")
        }
        return upload(filename, contentType, length, { checksum }, settle, progress) { type -> bodyFile(type, path, length) }
    }

    private suspend fun upload(
        filename: String,
        contentType: String?,
        length: Long,
        checksum: () -> ByteArray,
        settle: suspend (HeyException.Network) -> HeyException = { it },
        progress: ((sent: Long) -> Unit)?,
        content: Operation.(contentType: String) -> Unit,
    ): DirectUpload {
        if (filename.isEmpty()) throw HeyException.Usage("an attachment needs a filename")
        val body = CreateDirectUploadRequestContent(
            blob = DirectUploadBlob(
                filename = filename,
                byteSize = length,
                checksum = Base64.encode(checksum()),
                contentType = contentType ?: DEFAULT_CONTENT_TYPE,
            ),
        )
        // Both requests go quiet inside one operation — the reservation's, as the model
        // describes it — so the hooks hear Attachments.CreateDirectUpload once and hear it
        // end only once the bytes are stored, with the failure when the storage service
        // refuses them.
        val reservation = client.operation(Routes.CREATE_DIRECT_UPLOAD, emptyList())
        reservation.json(body)
        reservation.quiet()
        return client.asOperation(reservation.info) {
            val upload = reserved(client.send<DirectUpload>(reservation))
            // Within the operation, so its hooks hear the failure the caller gets.
            try {
                store(upload.directUpload, progress, content)
            } catch (failed: HeyException.Network) {
                throw settle(failed)
            }
            upload
        }
    }

    /**
     * Puts the bytes to the storage service. This is the one request the SDK makes outside
     * the HEY API: the storage URL authenticates itself and takes exactly the headers HEY
     * named — including any `Authorization` the storage service wants, which is why the HEY
     * credentials must not ride along — so the request goes out unsigned, once, and quietly:
     * the reservation and this are the two requests of the one operation the hooks hear.
     */
    private suspend fun store(
        target: DirectUploadTarget,
        progress: ((sent: Long) -> Unit)?,
        content: Operation.(contentType: String) -> Unit,
    ) {
        val url = parseAbsoluteUrl(target.url)
            ?: throw HeyException.Api("HEY named an attachment upload target that is not a URL", httpStatus = null, retryable = false)
        try {
            requireSecureEndpoint(url)
        } catch (refused: HeyException.Usage) {
            throw HeyException.Usage("unsafe attachment upload target: ${refused.message}")
        }
        val operation = Operation.at(Method.PUT, url)
        operation.unsigned()
        operation.quiet()
        operation.idempotent(false)
        operation.storageHop()
        progress?.let { operation.storageProgress(it) }
        operation.accept("*/*")
        var contentType = DEFAULT_CONTENT_TYPE
        for ((name, value) in storageHeaders(target)) {
            if (name.equals(HttpHeaders.ContentType, ignoreCase = true)) contentType = value else operation.header(name, value)
        }
        operation.content(contentType)
        client.sendUnit(operation)
    }
}

/**
 * How many bytes the file at [path] is, and their MD5, read a piece at a time on the client's
 * I/O dispatcher, so a large file's scan holds no caller's thread, and a cancel stops it
 * between pieces.
 */
private suspend fun measured(path: Path, io: CoroutineDispatcher): Pair<Long, ByteArray> = withContext(io) {
    val md5 = md5()
    val piece = ByteArray(PIECE)
    var length = 0L
    SystemFileSystem.source(path).buffered().use { source ->
        while (true) {
            ensureActive()
            val read = source.readAtMostTo(piece)
            if (read == -1) break
            md5.update(piece, 0, read)
            length += read
        }
    }
    length to md5.digest()
}

/**
 * Whether [part], one segment of a path, climbs out of where it stands: `..` with any dot
 * escaped as `%2e`, or a segment holding an escaped `/` or `\`, which a server that undoes
 * escapes before it splits the path reads as more than one segment. The rule is the URL
 * resolver's; Active Storage takes both separators out of a blob's filename, so no attachment's
 * own path holds either.
 */
private fun climbs(part: String): Boolean {
    val lower = part.lowercase()
    return lower.replace("%2e", ".") == CLIMB || "%2f" in lower || "%5c" in lower
}

/**
 * How many bytes the file at [path] is now, or none for one that is gone or cannot be read: its
 * size as the file system records it, and the file opened and closed again to show it still
 * reads, so a failed upload of a large file is reported without reading the whole of it again.
 */
private suspend fun lengthNow(path: Path, io: CoroutineDispatcher): Long? = withContext(io) {
    try {
        SystemFileSystem.metadataOrNull(path)?.size?.takeIf { it >= 0 }?.also { SystemFileSystem.source(path).close() }
    } catch (_: IOException) {
        null
    }
}

/** How much of a file is read for its checksum at a time. */
private const val PIECE = 64 * 1024

/**
 * The blob HEY reserved, once it carries everything the upload needs. HEY answers 200 with
 * a payload rather than a status when it has nothing to give, so the fields are what say
 * whether there is an upload to make.
 */
private fun reserved(upload: DirectUpload): DirectUpload {
    if (upload.signedId.isEmpty() || upload.attachableSgid.isEmpty() || upload.directUpload.url.isEmpty()) {
        throw HeyException.Api("HEY returned an empty attachment upload response", httpStatus = null, retryable = false)
    }
    return upload
}

/**
 * The headers HEY named, with any `Authorization` among them dropped: the SDK's own
 * credentials never reach the storage service, and neither does a stale one HEY echoed. A
 * header the transport would refuse is refused here, without its value, since the
 * transport's refusal would quote it.
 */
internal fun storageHeaders(target: DirectUploadTarget): List<Pair<String, String>> =
    target.headers.orEmpty().entries
        .filterNot { (name, _) -> name.equals(HttpHeaders.Authorization, ignoreCase = true) }
        .map { (name, value) ->
            try {
                headers { append(name, value) }
            } catch (refused: IllegalArgumentException) {
                throw HeyException.Api("HEY named an attachment upload header \"$name\" that cannot be sent", httpStatus = null, retryable = false)
            }
            name to value
        }
