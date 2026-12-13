package com.basecamp.hey

import com.basecamp.hey.winhttp.WinHttp
import io.ktor.client.engine.HttpClientEngineFactory

internal actual fun nativeEngineFactory(): HttpClientEngineFactory<*>? = WinHttp
