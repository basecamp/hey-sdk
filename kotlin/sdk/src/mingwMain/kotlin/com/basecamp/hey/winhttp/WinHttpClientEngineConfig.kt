/*
 * Copyright 2014-2022 JetBrains s.r.o and contributors. Use of this source code is governed by the Apache 2.0 license.
 * Modified from Ktor 3.6.1 (io.ktor.client.engine.winhttp); VENDORED.md beside this package lists the changes.
 */

package com.basecamp.hey.winhttp

import io.ktor.client.engine.*
import io.ktor.http.*

internal class WinHttpClientEngineConfig : HttpClientEngineConfig() {

    /**
     * A value indicating whether HTTP 2.0 protocol is enabled in WinHTTP.
     * The default value is true.
     *
     * [Report a problem](https://ktor.io/feedback/?fqname=com.basecamp.hey.winhttp.WinHttpClientEngineConfig.protocolVersion)
     */
    internal var protocolVersion: HttpProtocolVersion = HttpProtocolVersion.HTTP_2_0

    /**
     * A value that allows to set required security protocol versions.
     * By default will be used system setting.
     *
     * [Report a problem](https://ktor.io/feedback/?fqname=com.basecamp.hey.winhttp.WinHttpClientEngineConfig.securityProtocols)
     */
    internal var securityProtocols: WinHttpSecurityProtocol = WinHttpSecurityProtocol.Default

    /**
     * A value that disables TLS verification for outgoing requests.
     *
     * [Report a problem](https://ktor.io/feedback/?fqname=com.basecamp.hey.winhttp.WinHttpClientEngineConfig.sslVerify)
     */
    internal var sslVerify: Boolean = true
}
