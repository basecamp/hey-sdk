package com.basecamp.hey

import com.basecamp.hey.generated.messages
import kotlinx.coroutines.test.runTest
import kotlinx.io.buffered
import kotlinx.io.files.Path
import kotlinx.io.files.SystemFileSystem
import kotlinx.io.files.SystemTemporaryDirectory
import kotlinx.io.readByteArray
import kotlin.random.Random
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse

private const val ORIGINAL = "From: ada@example.com\r\nTo: bob@example.com\r\nSubject: Plans\r\n\r\nSee you Friday.\r\n"

class MessagesOriginalTest {
    private val to = Path(SystemTemporaryDirectory, "hey-original-${Random.nextLong()}.eml")

    @AfterTest
    fun cleanUp() {
        SystemFileSystem.delete(to, mustExist = false)
    }

    @Test
    fun downloadOriginalWritesTheEmailSourceFromThePathAsWritten() = runTest {
        val hey = mockHey(ok(ORIGINAL, mapOf("Content-Type" to "message/rfc822")))
        val log = OperationLog()
        val heard = mutableListOf<Long>()

        val written = hey.client { hooks = log }.messages.downloadOriginal(42, to) { heard += it }

        val request = hey.requests.single()
        assertEquals("GET", request.method)
        assertEquals("/messages/42/original", request.path)
        assertEquals("message/rfc822", request.header("Accept"))
        assertEquals(ORIGINAL.length.toLong(), written)
        assertEquals(ORIGINAL, SystemFileSystem.source(to).buffered().use { it.readByteArray() }.decodeToString())
        assertEquals(ORIGINAL.length.toLong(), heard.last())
        assertEquals(listOf("Messages.DownloadMessageOriginal:message:false:42"), log.started)
    }

    @Test
    fun aMessageNeverEmailedHasNoOriginalAndNoFile() = runTest {
        val hey = mockHey(status(404))

        assertFailsWith<HeyException.NotFound> { hey.client().messages.downloadOriginal(42, to) }
        assertFalse(SystemFileSystem.exists(to))
    }
}
