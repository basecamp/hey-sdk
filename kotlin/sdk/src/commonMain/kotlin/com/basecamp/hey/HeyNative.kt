package com.basecamp.hey

/**
 * The User-Agent a HEY-Native app sends: its product token,
 * `HEY-Native/<version> (<app>; <platform>; build <build>)`, then the SDK's own
 * `hey-sdk-kotlin/<version> (api:<date>)`, which tells HEY which contract the client is working
 * from. HEY reads the token where it heads the string or follows a space, and several of the
 * operations its native apps call (the family plan, say) answer JSON only when it is there, a
 * redirect otherwise.
 *
 * ```kotlin
 * val client = HeyClient {
 *     accessToken(token)
 *     userAgent = heyNativeUserAgent(version = "2.0.1", app = "Email", platform = "iOS", build = 318)
 * }
 * client.accounts.getFamily(accountId)
 * ```
 *
 * [platform] is the system as HEY names it: `iOS`, `iPadOS`, `Android`, `macOS`, `Windows` or
 * `Linux`. A value HEY's pattern cannot read — a space, `/`, `(`, `)` or `;` in [version], a
 * `(`, `)` or `;` in [app] or [platform], either of those blank, or a negative [build] — or one
 * no header can carry, a control character (CR, LF, NUL and the rest) in any of the three, throws
 * [HeyException.Usage] rather than going out as a User-Agent HEY would not recognize.
 */
fun heyNativeUserAgent(version: String, app: String, platform: String, build: Int): String {
    if (version.isEmpty() || version.any { it.isWhitespace() || it.isISOControl() || it in "/();" }) throw HeyException.Usage("version $version cannot go in a HEY-Native token")
    if (app.isBlank() || app.any { it.isISOControl() || it in "();" }) throw HeyException.Usage("app $app cannot go in a HEY-Native token")
    if (platform.isBlank() || platform.any { it.isISOControl() || it in "();" }) throw HeyException.Usage("platform $platform cannot go in a HEY-Native token")
    if (build < 0) throw HeyException.Usage("build $build cannot go in a HEY-Native token")
    return "HEY-Native/$version ($app; $platform; build $build) ${HeyConfig.DEFAULT_USER_AGENT}"
}
