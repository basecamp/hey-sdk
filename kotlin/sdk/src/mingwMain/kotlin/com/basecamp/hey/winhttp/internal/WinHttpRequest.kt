/*
 * Copyright 2014-2026 JetBrains s.r.o and contributors. Use of this source code is governed by the Apache 2.0 license.
 * Modified from Ktor 3.6.1 (io.ktor.client.engine.winhttp); VENDORED.md beside this package lists the changes.
 */

package com.basecamp.hey.winhttp.internal

import com.basecamp.hey.winhttp.*
import io.ktor.client.plugins.HttpTimeoutCapability
import io.ktor.client.plugins.HttpTimeoutConfig
import io.ktor.client.plugins.websocket.WEBSOCKETS_KEY
import io.ktor.client.request.*
import io.ktor.http.*
import io.ktor.http.content.*
import io.ktor.utils.io.InternalAPI
import io.ktor.utils.io.core.*
import io.ktor.websocket.ChannelConfig
import kotlinx.atomicfu.atomic
import kotlinx.cinterop.*
import platform.windows.DWORDVar
import platform.windows.GetLastError
import platform.windows.SECURITY_FLAG_IGNORE_CERT_CN_INVALID
import platform.windows.SECURITY_FLAG_IGNORE_CERT_DATE_INVALID
import platform.windows.SECURITY_FLAG_IGNORE_UNKNOWN_CA
import platform.winhttp.*
import kotlin.coroutines.CoroutineContext
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

@OptIn(ExperimentalForeignApi::class)
internal class WinHttpRequest(
    hSession: COpaquePointer,
    data: HttpRequestData,
    config: WinHttpClientEngineConfig
) : Closeable {
    private val connect: WinHttpConnect

    private val hRequest: COpaquePointer
    private val closed = atomic(false)
    private val requestClosed = atomic(false)

    private val requestContext: WinHttpHandleContext

    private val attributes = data.attributes

    init {
        val hConnect = WinHttpConnect(hSession, data.url.host, data.url.port.convert(), 0.convert())
            ?: throw getWinHttpException("Unable to create connection")
        connect = WinHttpConnect(hConnect)

        // Try using explicitly specified HTTP protocol version
        val protocolVersion = config.protocolVersion
        val httpVersion = when (protocolVersion) {
            HttpProtocolVersion.HTTP_1_0 -> protocolVersion.toString()
            HttpProtocolVersion.HTTP_1_1 -> protocolVersion.toString()
            else -> null
        }

        hRequest = connect.openRequest(data.method, data.url, httpVersion)
            ?: throw getWinHttpException("Unable to open request")
        setTimeouts(data)
        requestContext = WinHttpHandleContext(connect)
        setContext()

        configureFeatures()

        enableHttpProtocols(protocolVersion)

        if (!config.sslVerify) {
            disableTlsVerification()
        }

        configureStatusCallback(enable = true)
    }

    fun upgradeToWebSocket() {
        if (WinHttpSetOption(hRequest, WINHTTP_OPTION_UPGRADE_TO_WEB_SOCKET.convert(), null, 0.convert()) == 0) {
            throw getWinHttpException("Unable to request WebSocket upgrade")
        }
    }

    /**
     * Sends request with headers to remote server. WinHTTP executes request asynchronously,
     * where to receive notifications about operations used callback function with context.
     *
     * @param headers is request headers.
     */
    suspend fun sendRequest(headers: Map<String, String>) {
        return closeableCoroutine(connect, ERROR_FAILED_TO_SEND_REQUEST) { continuation ->
            val headersString = headers.map {
                "${it.key}: ${it.value}"
            }.joinToString("\r\n")

            connect.on(WinHttpCallbackStatus.SendRequestComplete) { _, _ ->
                continuation.resumeOnce(Unit)
            }

            // Send request
            val statePtr = requestContext.pointer
            if (WinHttpSendRequest(
                    hRequest,
                    headersString,
                    headersString.length.convert(),
                    WINHTTP_NO_REQUEST_DATA,
                    0.convert(),
                    WINHTTP_IGNORE_REQUEST_TOTAL_LENGTH.convert(),
                    statePtr.convert()
                ) == 0
            ) {
                throw getWinHttpException(ERROR_FAILED_TO_SEND_REQUEST)
            }
        }
    }

    /**
     * Writes request body data.
     *
     * @param buffer is source buffer.
     * @param length is a number of bytes to write.
     */
    suspend fun writeData(buffer: Pinned<ByteArray>, length: Int = buffer.get().size) {
        return closeableCoroutine(connect, ERROR_FAILED_TO_WRITE_REQUEST) { continuation ->
            connect.on(WinHttpCallbackStatus.WriteComplete) { _, _ ->
                continuation.resumeOnce(Unit)
            }

            if (WinHttpWriteData(hRequest, buffer.addressOf(0), length.convert(), null) == 0) {
                throw getWinHttpException(ERROR_FAILED_TO_WRITE_REQUEST)
            }
        }
    }

    /**
     * Request server to send a response.
     */
    suspend fun getResponse(): WinHttpResponseData {
        return closeableCoroutine(connect, ERROR_FAILED_TO_RECEIVE_RESPONSE) { continuation ->
            connect.on(WinHttpCallbackStatus.HeadersAvailable) { _, _ ->
                try {
                    val responseData = getResponseData()
                    continuation.resumeOnce(responseData)
                } catch (cause: Exception) {
                    continuation.resumeOnceWithException(cause)
                }
            }

            if (WinHttpReceiveResponse(hRequest, null) == 0) {
                throw getWinHttpException(ERROR_FAILED_TO_RECEIVE_RESPONSE)
            }
        }
    }

    /**
     * Construct a body after receiving response headers.
     */
    private fun getResponseData() = memScoped {
        val dwStatusCode = alloc<UIntVar>()
        val dwSize = alloc<UIntVar> {
            value = UINT_SIZE
        }

        // Get status code
        val statusCodeFlags = WINHTTP_QUERY_STATUS_CODE or WINHTTP_QUERY_FLAG_NUMBER
        if (WinHttpQueryHeaders(hRequest, statusCodeFlags.convert(), null, dwStatusCode.ptr, dwSize.ptr, null) == 0) {
            throw getWinHttpException("Failed to query status code")
        }

        val httpVersion = if (isHttp2Response()) {
            "HTTP/2.0"
        } else {
            getHeader(WINHTTP_QUERY_VERSION)
        }

        WinHttpResponseData(
            statusCode = dwStatusCode.value.convert(),
            httpProtocol = httpVersion,
            headers = getHeader(WINHTTP_QUERY_RAW_HEADERS_CRLF)
        )
    }

    /**
     * Requests a number of available bytes of response body.
     */
    suspend fun queryDataAvailable(): Int {
        return closeableCoroutine(connect, ERROR_FAILED_TO_QUERY_DATA) { continuation ->
            connect.on(WinHttpCallbackStatus.DataAvailable) { statusInfo, _ ->
                // WinHTTP hands DATA_AVAILABLE a DWORD; Ktor's read eight bytes of it (VENDORED.md).
                val dataSize = statusInfo!!.reinterpret<DWORDVar>().pointed.value
                continuation.resumeOnce(dataSize.convert())
            }

            if (WinHttpQueryDataAvailable(hRequest, null) == 0) {
                throw getWinHttpException(ERROR_FAILED_TO_QUERY_DATA)
            }
        }
    }

    /**
     * Reads a response body into buffer.
     *
     * @param buffer is target buffer.
     * @param length is number of bytes to read.
     */
    suspend fun readData(buffer: Pinned<ByteArray>, length: Int): Int {
        return closeableCoroutine(connect, ERROR_FAILED_TO_READ_RESPONSE) { continuation ->
            connect.on(WinHttpCallbackStatus.ReadComplete) { _, statusInfoLength ->
                continuation.resumeOnce(statusInfoLength.convert())
            }

            if (WinHttpReadData(hRequest, buffer.addressOf(0), length.convert(), null) == 0) {
                throw getWinHttpException(ERROR_FAILED_TO_READ_RESPONSE)
            }
        }
    }

    /**
     * Creates a new WebSocket.
     *
     * @param callContext is call context.
     */
    @OptIn(InternalAPI::class)
    fun createWebSocket(callContext: CoroutineContext): WinHttpWebSocket {
        val socketContext = WinHttpHandleContext(connect)
        val hWebsocket = WinHttpWebSocketCompleteUpgrade(hRequest, socketContext.pointer.convert())
            ?: run {
                socketContext.free()
                throw getWinHttpException("Unable to upgrade websocket")
            }
        keepAlive(hWebsocket)
        val wsConfig = attributes[WEBSOCKETS_KEY]

        return WinHttpWebSocket(
            hWebsocket,
            connect,
            callContext,
            wsConfig.channelsConfig
        ).also { closeRequest() }
    }

    /**
     * Has WinHttp send its own keepalive on [hWebsocket], an unasked pong, after
     * [WEB_SOCKET_KEEPALIVE_MS] with nothing on the socket, its least, where its default is 30 s:
     * HEY's sync socket lets go of a client it has heard nothing from for 30 s, and a quiet
     * socket's pong at 30 s is no margin against that. It counts any frame the socket reads as
     * traffic, so a socket a snapshot drains down sends none (a probe in a Windows 11 guest,
     * 2026-11-05). Taken on the
     * upgraded socket's handle, which refuses less than 15 s with ERROR_INVALID_PARAMETER; a
     * refusal leaves WinHttp's default, as before.
     */
    private fun keepAlive(hWebsocket: COpaquePointer) = memScoped {
        val interval = alloc<UIntVar> { value = WEB_SOCKET_KEEPALIVE_MS }
        WinHttpSetOption(hWebsocket, WINHTTP_OPTION_WEB_SOCKET_KEEPALIVE_INTERVAL, interval.ptr, UINT_SIZE)
    }

    // Ktor's engine set the timeouts once, on the session, from whichever request came first, so a
    // later request asking for others went with the first one's (VENDORED.md). Each request's
    // handle takes its own here: WinHTTP takes them on a request handle as on a session's.
    private fun setTimeouts(data: HttpRequestData) {
        val resolveTimeout = 10_000
        var connectTimeout = 60_000
        var sendTimeout = 30_000
        var receiveTimeout = 30_000

        data.getCapabilityOrNull(HttpTimeoutCapability)?.let { timeoutExtension ->
            timeoutExtension.connectTimeoutMillis?.let { value ->
                connectTimeout = winHttpTimeout(value)
            }
            timeoutExtension.socketTimeoutMillis?.let { value ->
                sendTimeout = winHttpTimeout(value)
                receiveTimeout = winHttpTimeout(value)
            }
        }

        if (WinHttpSetTimeouts(hRequest, resolveTimeout, connectTimeout, sendTimeout, receiveTimeout) == 0) {
            throw getWinHttpException("Unable to set request timeouts")
        }
    }

    /**
     * Disables built-in features which are handled by Ktor client.
     */
    private fun configureFeatures() = memScoped {
        val options = alloc<DWORDVar> {
            value = (WINHTTP_DISABLE_COOKIES or WINHTTP_DISABLE_REDIRECTS).convert()
        }

        if (WinHttpSetOption(
                hRequest,
                WINHTTP_OPTION_DISABLE_FEATURE.convert(),
                options.ptr,
                sizeOf<DWORDVar>().convert()
            ) == 0
        ) {
            throw getWinHttpException("Unable to configure request options")
        }
    }

    /**
     * Hands the request's context back with every status of its handle, its HANDLE_CLOSING among
     * them, sent or not.
     */
    private fun setContext() = memScoped {
        val context = alloc<ULongVar> { value = requestContext.pointer.convert() }
        if (WinHttpSetOption(
                hRequest,
                WINHTTP_OPTION_CONTEXT_VALUE.convert(),
                context.ptr,
                sizeOf<ULongVar>().convert()
            ) == 0
        ) {
            throw getWinHttpException("Unable to set request context")
        }
    }

    /**
     * Receive status callbacks about all operations, and each handle's closing, where its context
     * is freed.
     */
    private fun configureStatusCallback(enable: Boolean) = memScoped {
        val notifications =
            (WINHTTP_CALLBACK_FLAG_ALL_COMPLETIONS or WINHTTP_CALLBACK_FLAG_HANDLES).convert<UInt>()
        val callback = if (enable) {
            staticCFunction(::winHttpCallback)
        } else {
            null
        }

        val oldStatusCallback = WinHttpSetStatusCallback(hRequest, callback, notifications, 0.convert())
        if (oldStatusCallback?.rawValue?.toLong() == WINHTTP_INVALID_STATUS_CALLBACK) {
            val errorCode = GetLastError()
            if (errorCode != ERROR_INVALID_HANDLE) {
                throw getWinHttpException("Unable to set request callback", errorCode)
            }
        }
    }

    /**
     * Enables requested HTTP protocols.
     *
     * @param protocolVersion is required protocol version.
     */
    private fun enableHttpProtocols(protocolVersion: HttpProtocolVersion) = memScoped {
        if (protocolVersion != HttpProtocolVersion.HTTP_2_0) return@memScoped
        val flags = alloc<UIntVar> {
            value = WINHTTP_PROTOCOL_FLAG_HTTP2.convert()
        }
        WinHttpSetOption(hRequest, WINHTTP_OPTION_ENABLE_HTTP_PROTOCOL, flags.ptr, UINT_SIZE)
    }

    /**
     * Disables TLS verification for testing purposes.
     */
    private fun disableTlsVerification() = memScoped {
        val flags = alloc<UIntVar> {
            value = (
                SECURITY_FLAG_IGNORE_UNKNOWN_CA or
                    SECURITY_FLAG_IGNORE_CERT_WRONG_USAGE or
                    SECURITY_FLAG_IGNORE_CERT_CN_INVALID or
                    SECURITY_FLAG_IGNORE_CERT_DATE_INVALID
                ).convert()
        }
        if (WinHttpSetOption(hRequest, WINHTTP_OPTION_SECURITY_FLAGS.convert(), flags.ptr, UINT_SIZE) == 0) {
            throw getWinHttpException("Unable to disable TLS verification")
        }
    }

    internal fun isChunked(data: HttpRequestData): Boolean {
        if (data.body is OutgoingContent.NoContent) return false
        val contentLength = data.body.contentLength ?: data.body.headers[HttpHeaders.ContentLength]?.toLong()
        return contentLength == null ||
            data.headers[HttpHeaders.TransferEncoding] == "chunked" ||
            data.body.headers[HttpHeaders.TransferEncoding] == "chunked"
    }

    /**
     * Gets a string length in bytes.
     */
    private fun getLength(dwSize: UIntVar) = (dwSize.value / sizeOf<ShortVar>().convert()).convert<Int>()

    /**
     * Returns a header value.
     *
     * @param headerId is header identifier.
     */
    private fun getHeader(headerId: Int): String = memScoped {
        val dwSize = alloc<UIntVar> { value = 0u }

        // Get header length: the call fails by design, for want of a buffer, and says the size it needs.
        // Ktor told that failure from a real one by GetLastError, but the Kotlin runtime can run Win32
        // calls of its own between two calls, a collection's among them, and leave 0 there, which threw
        // away a whole response (VENDORED.md). The size says the same, and nothing overwrites it.
        WinHttpQueryHeaders(hRequest, headerId.convert(), null, null, dwSize.ptr, null)
        if (dwSize.value == 0u) {
            throw getWinHttpException("Unable to query response headers length")
        }

        // Read header into buffer
        val buffer = allocArray<ShortVar>(getLength(dwSize) + 1)
        if (WinHttpQueryHeaders(hRequest, headerId.convert(), null, buffer, dwSize.ptr, null) == 0) {
            throw getWinHttpException("Unable to query response headers")
        }

        buffer.toKStringFromUtf16()
    }

    /**
     * Gets an HTTP protocol version from server response.
     */
    private fun isHttp2Response(): Boolean = memScoped {
        val flags = alloc<UIntVar>()
        val dwSize = alloc<UIntVar> {
            value = UINT_SIZE
        }
        WinHttpQueryOption(hRequest, WINHTTP_OPTION_HTTP_PROTOCOL_USED, flags.ptr, dwSize.ptr) != 0 &&
            (flags.value.convert<Int>() and WINHTTP_PROTOCOL_FLAG_HTTP2) != 0
    }

    private fun closeRequest() {
        if (!requestClosed.compareAndSet(expect = false, update = true)) return

        // The callback stays, for the handle's HANDLE_CLOSING; what else it says goes nowhere.
        requestContext.close()
        WinHttpCloseHandle(hRequest)
    }

    override fun close() {
        if (!closed.compareAndSet(expect = false, update = true)) return

        closeRequest()
        connect.close()
    }

    companion object {
        private const val WINHTTP_OPTION_ENABLE_HTTP_PROTOCOL = 133u
        private const val WINHTTP_OPTION_HTTP_PROTOCOL_USED = 134u

        // Missing from Kotlin/Native's winhttp.h and winhttp.def, as the WebSocket options are
        // (its def adds WINHTTP_OPTION_UPGRADE_TO_WEB_SOCKET, 114, alone); 116 is Windows' own
        // (Win32 metadata, windows-sys's Networking/WinHttp).
        private const val WINHTTP_OPTION_WEB_SOCKET_KEEPALIVE_INTERVAL = 116u
        private const val WEB_SOCKET_KEEPALIVE_MS = 15_000u
        private const val WINHTTP_PROTOCOL_FLAG_HTTP2 = 0x1
        private const val WINHTTP_INVALID_STATUS_CALLBACK: Long = -1
        private const val ERROR_INVALID_HANDLE = 0x6u
        private val WINHTTP_NO_REQUEST_DATA = null

        private val UINT_SIZE: UInt = sizeOf<UIntVar>().convert()

        private const val ERROR_FAILED_TO_SEND_REQUEST = "Failed to send request"
        private const val ERROR_FAILED_TO_WRITE_REQUEST = "Failed to write request data"
        private const val ERROR_FAILED_TO_RECEIVE_RESPONSE = "Failed to receive response"
        private const val ERROR_FAILED_TO_QUERY_DATA = "Failed to query data length"
        private const val ERROR_FAILED_TO_READ_RESPONSE = "Failed to read response data"
    }
}

// HttpTimeoutConfig.INFINITE_TIMEOUT_MS is Long.MAX_VALUE, which reached WinHTTP as -1 in Ktor's
// engine only because toInt() wraps it. WinHTTP reads -1 as no limit; say so, and hold any other
// value to an Int rather than wrap it.
private fun winHttpTimeout(millis: Long): Int =
    if (millis == HttpTimeoutConfig.INFINITE_TIMEOUT_MS) -1 else millis.coerceIn(1L, Int.MAX_VALUE.toLong()).toInt()
