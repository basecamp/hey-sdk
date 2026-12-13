/*
 * Copyright 2014-2022 JetBrains s.r.o and contributors. Use of this source code is governed by the Apache 2.0 license.
 * Modified from Ktor 3.6.1 (io.ktor.client.engine.winhttp); VENDORED.md beside this package lists the changes.
 */

package com.basecamp.hey.winhttp

import io.ktor.client.engine.*
import io.ktor.utils.io.*

/**
 * A Kotlin/Native client engine that targets Windows-based operating systems.
 *
 * To create the client with this engine, pass it to the `HttpClient` constructor:
 * ```kotlin
 * val client = HttpClient(WinHttp)
 * ```
 * To configure the engine, pass settings exposed by [WinHttpClientEngineConfig] to the `engine` method:
 * ```kotlin
 * val client = HttpClient(WinHttp) {
 *     engine {
 *         // this: WinHttpClientEngineConfig
 *     }
 * }
 * ```
 *
 * You can learn more about client engines from [Engines](https://ktor.io/docs/http-client-engines.html).
 *
 * [Report a problem](https://ktor.io/feedback/?fqname=com.basecamp.hey.winhttp.WinHttp)
 */
@OptIn(InternalAPI::class)
internal data object WinHttp : HttpClientEngineFactory<WinHttpClientEngineConfig> {
    override fun create(block: WinHttpClientEngineConfig.() -> Unit): HttpClientEngine {
        return WinHttpClientEngine(WinHttpClientEngineConfig().apply(block))
    }
}
