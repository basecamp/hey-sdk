/*
 * Copyright 2014-2022 JetBrains s.r.o and contributors. Use of this source code is governed by the Apache 2.0 license.
 * Modified from Ktor 3.6.1 (io.ktor.client.engine.winhttp); VENDORED.md beside this package lists the changes.
 */

package com.basecamp.hey.winhttp.internal

import io.ktor.utils.io.core.*
import kotlinx.cinterop.*
import kotlinx.coroutines.*
import platform.winhttp.*
import kotlin.coroutines.*

@OptIn(ExperimentalForeignApi::class)
internal suspend inline fun <T> Closeable.closeableCoroutine(
    state: WinHttpConnect,
    errorMessage: String,
    crossinline block: (CancellableContinuation<T>) -> Unit
): T = suspendCancellableCoroutine { continuation ->
    if (!continuation.isActive) {
        close()
        return@suspendCancellableCoroutine
    }

    continuation.invokeOnCancellation {
        close()
    }

    state.handlers[WinHttpCallbackStatus.RequestError.value] = { statusInfo, _ ->
        if (continuation.isActive) {
            val result = statusInfo!!.reinterpret<WINHTTP_ASYNC_RESULT>().pointed
            continuation.resumeOnceWithException(getWinHttpException(errorMessage, result.dwError))
        } else {
            close()
        }
    }

    state.handlers[WinHttpCallbackStatus.SecureFailure.value] = { statusInfo, _ ->
        if (continuation.isActive) {
            val securityCode = statusInfo!!.reinterpret<UIntVar>().pointed.value
            continuation.resumeOnceWithException(getWinHttpException(errorMessage, securityCode))
        } else {
            close()
        }
    }

    try {
        block(continuation)
    } catch (cause: Throwable) {
        if (continuation.isActive) {
            continuation.resumeOnceWithException(cause)
        } else {
            close()
        }
    }
}

// The one change from Ktor's (VENDORED.md): a WinHttp status handler resumes its continuation only
// once, whatever resumed it first. Send and receive share one handler per status, so a RequestError
// can resume an operation before its own WriteComplete arrives, and a second resume would throw
// inside WinHttp's callback, where nothing catches it and the process aborts.
@OptIn(InternalCoroutinesApi::class)
internal fun <T> CancellableContinuation<T>.resumeOnce(value: T) {
    tryResume(value)?.let(::completeResume)
}

@OptIn(InternalCoroutinesApi::class)
internal fun CancellableContinuation<*>.resumeOnceWithException(cause: Throwable) {
    tryResumeWithException(cause)?.let(::completeResume)
}
