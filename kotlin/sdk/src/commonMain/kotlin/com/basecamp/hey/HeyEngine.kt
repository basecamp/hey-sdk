package com.basecamp.hey

import io.ktor.client.engine.HttpClientEngineFactory

/**
 * The one engine an app's own Ktor clients use, so every request an app makes goes through the
 * engine the SDK's [HeyClient] uses: on Windows the SDK's copy of Ktor's WinHttp engine, which
 * resumes each operation once where Ktor's own can resume one twice inside WinHttp's callback and
 * abort the process (winhttp/VENDORED.md); null elsewhere, where the engine Ktor picks is the
 * SDK's too. Build a client with `HttpClient(factory) { … }` when it is not null, and with
 * `HttpClient { … }` when it is.
 */
object HeyEngine {
    /** The engine's factory on Windows, which each client built on it owns; null elsewhere. */
    val factory: HttpClientEngineFactory<*>?
        get() = engineFactory()
}
