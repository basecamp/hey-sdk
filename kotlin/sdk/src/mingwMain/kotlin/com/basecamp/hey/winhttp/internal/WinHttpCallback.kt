/*
 * Copyright 2014-2022 JetBrains s.r.o and contributors. Use of this source code is governed by the Apache 2.0 license.
 * Modified from Ktor 3.6.1 (io.ktor.client.engine.winhttp); VENDORED.md beside this package lists the changes.
 */

package com.basecamp.hey.winhttp.internal

import kotlinx.atomicfu.atomic
import kotlinx.cinterop.*
import platform.windows.*
import platform.windows.HINTERNET
import platform.winhttp.*

@OptIn(ExperimentalForeignApi::class)
internal enum class WinHttpCallbackStatus(val value: UInt) {
    SecureFailure(WINHTTP_CALLBACK_STATUS_SECURE_FAILURE.convert<UInt>()),
    HeadersAvailable(WINHTTP_CALLBACK_STATUS_HEADERS_AVAILABLE.convert<UInt>()),
    DataAvailable(WINHTTP_CALLBACK_STATUS_DATA_AVAILABLE.convert<UInt>()),
    ReadComplete(WINHTTP_CALLBACK_STATUS_READ_COMPLETE.convert<UInt>()),
    WriteComplete(WINHTTP_CALLBACK_STATUS_WRITE_COMPLETE.convert<UInt>()),
    RequestError(WINHTTP_CALLBACK_STATUS_REQUEST_ERROR.convert<UInt>()),
    SendRequestComplete(WINHTTP_CALLBACK_STATUS_SENDREQUEST_COMPLETE.convert<UInt>()),
    CloseComplete(WINHTTP_CALLBACK_STATUS_CLOSE_COMPLETE.convert<UInt>())
}

@OptIn(ExperimentalForeignApi::class)
internal fun winHttpCallback(
    @Suppress("UNUSED_PARAMETER")
    hInternet: HINTERNET?,
    dwContext: DWORD_PTR,
    dwStatus: DWORD,
    statusInfo: LPVOID?,
    statusInfoLength: DWORD
) {
    val contextPtr = dwContext.toLong().toCPointer<COpaque>() ?: return

    val context = contextPtr.asStableRef<WinHttpHandleContext>().get()
    if (dwStatus == WINHTTP_CALLBACK_STATUS_HANDLE_CLOSING.convert<UInt>()) {
        context.free()
        return
    }
    val connect = context.connect
    if (context.isClosed || connect.isClosed) {
        return
    }

    connect.handlers[dwStatus]?.invoke(statusInfo, statusInfoLength)
}

// The third change from Ktor's (VENDORED.md): the context WinHttp hands back with each status of
// one handle, freed at that handle's HANDLE_CLOSING, the last status WinHttp sends of it. WinHttp
// still calls back after WinHttpCloseHandle returns, with the receive that close cancelled among
// others, so Ktor's one reference per request, freed as the request closed, was read after its free
// and the process crashed.
@OptIn(ExperimentalForeignApi::class)
internal class WinHttpHandleContext(val connect: WinHttpConnect) {
    private val reference = StableRef.create(this)
    private val closed = atomic(false)

    /** What WinHttp hands back with each status of the handle that carries it. */
    val pointer: Long
        get() = reference.asCPointer().rawValue.toLong()

    /** Whether the handle was closed, after which what WinHttp still says of it goes nowhere. */
    val isClosed: Boolean
        get() = closed.value

    fun close() {
        closed.value = true
    }

    fun free() {
        reference.dispose()
    }
}
