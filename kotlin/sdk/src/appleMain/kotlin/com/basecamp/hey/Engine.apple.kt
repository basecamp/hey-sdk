package com.basecamp.hey

import io.ktor.client.engine.HttpClientEngineFactory

internal actual fun nativeEngineFactory(): HttpClientEngineFactory<*>? = null
