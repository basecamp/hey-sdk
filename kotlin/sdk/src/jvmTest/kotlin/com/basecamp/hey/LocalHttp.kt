package com.basecamp.hey

import java.io.OutputStream
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.SocketException
import java.util.Collections
import kotlin.concurrent.thread

/**
 * An HTTP/1.1 server on this machine's loopback, one thread a connection, for the client's own
 * engine to talk to over a real socket. [answer] gets the request's path and headers and writes
 * the whole response, head and body, to the stream; the connection closes after it.
 */
internal class LocalHttp(
    private val answer: (path: String, headers: Map<String, String>, out: OutputStream) -> Unit,
) : AutoCloseable {
    private val server = ServerSocket(0, 50, InetAddress.getLoopbackAddress())
    private val open = Collections.synchronizedSet(mutableSetOf<Socket>())

    val port: Int get() = server.localPort

    /** Every request's path and headers, in the order they came. */
    val requests: MutableList<Pair<String, Map<String, String>>> = Collections.synchronizedList(mutableListOf())

    private val accepting = thread(isDaemon = true, name = "local-http") {
        while (!server.isClosed) {
            val socket = try {
                server.accept()
            } catch (_: SocketException) {
                break
            }
            open += socket
            thread(isDaemon = true) { serve(socket) }
        }
    }

    private fun serve(socket: Socket) {
        try {
            socket.use {
                val input = it.getInputStream().bufferedReader(Charsets.ISO_8859_1)
                val line = input.readLine() ?: return
                val headers = mutableMapOf<String, String>()
                while (true) {
                    val header = input.readLine() ?: return
                    if (header.isEmpty()) break
                    headers[header.substringBefore(':').trim().lowercase()] = header.substringAfter(':').trim()
                }
                val path = line.split(' ')[1]
                requests += path to headers
                answer(path, headers, it.getOutputStream().buffered(64 * 1024))
            }
        } catch (_: SocketException) {
            // The client gave up on the answer, which is what a test of its timeout wants.
        } finally {
            open -= socket
        }
    }

    override fun close() {
        server.close()
        synchronized(open) { open.toList() }.forEach { runCatching { it.close() } }
        accepting.join(1_000)
    }
}

/** The head of an answer, written as HTTP/1.1 puts it, with the connection closed after it. */
internal fun OutputStream.head(status: String, vararg headers: Pair<String, String>) {
    val text = buildString {
        append("HTTP/1.1 ").append(status).append("\r\n")
        for ((name, value) in headers) append(name).append(": ").append(value).append("\r\n")
        append("Connection: close\r\n\r\n")
    }
    write(text.toByteArray(Charsets.ISO_8859_1))
}

/**
 * The [index]th byte of a body no one holds: what the server writes and the test checks the file
 * against, a piece at a time on both sides.
 */
internal fun patterned(index: Long): Byte = ((index * 31 + (index ushr 13)) and 0xFF).toByte()

/** Writes [length] patterned bytes, [piece] at a time, waiting [pauseMs] after each. */
internal fun OutputStream.patternedBody(length: Long, piece: Int = 64 * 1024, pauseMs: Long = 0, stallAfter: Long = Long.MAX_VALUE) {
    val buffer = ByteArray(piece)
    var at = 0L
    while (at < length) {
        if (at >= stallAfter) {
            flush()
            Thread.sleep(60_000)
        }
        val count = minOf(piece.toLong(), length - at).toInt()
        for (i in 0 until count) buffer[i] = patterned(at + i)
        write(buffer, 0, count)
        flush()
        at += count
        if (pauseMs > 0) Thread.sleep(pauseMs)
    }
    flush()
}

/** Whether the file at [path] holds exactly [length] patterned bytes, read a piece at a time. */
internal fun holdsPatterned(path: java.nio.file.Path, length: Long): Boolean {
    if (java.nio.file.Files.size(path) != length) return false
    val buffer = ByteArray(64 * 1024)
    var at = 0L
    java.nio.file.Files.newInputStream(path).use { input ->
        while (true) {
            val read = input.read(buffer)
            if (read < 0) break
            for (i in 0 until read) if (buffer[i] != patterned(at + i)) return false
            at += read
        }
    }
    return at == length
}

/** The files under [folder] this process holds open, as Linux lists them; null where it lists none. */
internal fun openUnder(folder: java.nio.file.Path): List<String>? {
    val fds = java.io.File("/proc/self/fd").listFiles() ?: return null
    return fds.mapNotNull { fd -> runCatching { java.nio.file.Files.readSymbolicLink(fd.toPath()).toString() }.getOrNull() }
        .filter { it.startsWith(folder.toString()) }
}
