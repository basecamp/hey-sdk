/*
 * Copyright 2014-2022 JetBrains s.r.o and contributors. Use of this source code is governed by the Apache 2.0 license.
 * Modified from Ktor 3.6.1 (io.ktor.client.engine.winhttp); VENDORED.md beside this package lists the changes.
 */

package com.basecamp.hey.winhttp.internal

/**
 * Specifies transfer mode for request body.
 */
internal enum class WinHttpChunkedMode {
    // Do not encode body
    Disabled,

    // Encode body
    Enabled,

    // Use native encoder
    Automatic
}
