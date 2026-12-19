package com.basecamp.hey

import io.ktor.client.engine.HttpClientEngineFactory
import java.security.MessageDigest
import java.security.SecureRandom
import java.time.LocalDate
import java.util.concurrent.ConcurrentHashMap

@PublishedApi
internal actual fun <V> createServiceCache(): MutableMap<String, V> = ConcurrentHashMap()

/** `computeIfAbsent` runs the factory once per key, atomically, and hands every concurrent caller the one it made. */
@PublishedApi
internal actual fun <V : Any> MutableMap<String, V>.getOrCreate(key: String, factory: () -> V): V =
    (this as ConcurrentHashMap<String, V>).computeIfAbsent(key) { factory() }

internal actual fun sha256Hex(bytes: ByteArray): String =
    MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }

internal actual fun md5(): Md5 = object : Md5 {
    private val digest = MessageDigest.getInstance("MD5")

    override fun update(bytes: ByteArray, offset: Int, length: Int) = digest.update(bytes, offset, length)

    override fun digest(): ByteArray = digest.digest()
}

internal actual fun todayLocalDate(): CalendarDate = LocalDate.now().toCalendarDate()

actual fun randomBytes(count: Int): ByteArray = ByteArray(count).also(SecureRandom()::nextBytes)

actual val onWindows: Boolean = false

actual val onDarwin: Boolean = false

actual fun engineFactory(): HttpClientEngineFactory<*>? = null

/**
 * A connection never made: a lookup that failed (CIO's `UnresolvedAddressException`, Java's
 * `UnknownHostException`), or a connection refused or with no route to it.
 */
internal actual fun isPlatformConnectFailure(error: Throwable): Boolean =
    error is java.net.ConnectException ||
        error is java.net.NoRouteToHostException ||
        error is java.net.UnknownHostException ||
        error is java.nio.channels.UnresolvedAddressException
