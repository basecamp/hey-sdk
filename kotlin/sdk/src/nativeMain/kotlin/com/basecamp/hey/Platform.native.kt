package com.basecamp.hey

import io.ktor.client.engine.HttpClientEngineFactory
import kotlin.experimental.ExperimentalNativeApi
import kotlin.native.OsFamily
import kotlin.native.Platform
import kotlin.time.Clock
import kotlinx.atomicfu.locks.SynchronizedObject
import kotlinx.atomicfu.locks.synchronized
import kotlinx.datetime.TimeZone
import kotlinx.datetime.number
import kotlinx.datetime.todayIn
import org.kotlincrypto.hash.md.MD5
import org.kotlincrypto.hash.sha2.SHA256
import org.kotlincrypto.random.CryptoRand

@PublishedApi
internal actual fun <V> createServiceCache(): MutableMap<String, V> = LockedMap()

@PublishedApi
internal actual fun <V : Any> MutableMap<String, V>.getOrCreate(key: String, factory: () -> V): V =
    (this as LockedMap<V>).getOrPut(key, factory)

internal actual fun sha256Hex(bytes: ByteArray): String = SHA256().digest(bytes).toHexString()

internal actual fun md5(): Md5 = object : Md5 {
    private val digest = MD5()

    override fun update(bytes: ByteArray, offset: Int, length: Int) = digest.update(bytes, offset, length)

    override fun digest(): ByteArray = digest.digest()
}

internal actual fun todayLocalDate(): CalendarDate =
    Clock.System.todayIn(TimeZone.currentSystemDefault()).let { CalendarDate(it.year, it.month.number, it.day) }

actual fun randomBytes(count: Int): ByteArray = CryptoRand.Default.nextBytes(ByteArray(count))

@OptIn(ExperimentalNativeApi::class)
actual val onWindows: Boolean = Platform.osFamily == OsFamily.WINDOWS

@OptIn(ExperimentalNativeApi::class)
actual val onDarwin: Boolean =
    Platform.osFamily in setOf(OsFamily.MACOSX, OsFamily.IOS, OsFamily.TVOS, OsFamily.WATCHOS)

actual fun engineFactory(): HttpClientEngineFactory<*>? = nativeEngineFactory()

/** [engineFactory] for each native family: Windows' alone differs. */
internal expect fun nativeEngineFactory(): HttpClientEngineFactory<*>?

/**
 * A map every call of which holds one lock, so the client's caches can be read and written
 * from any thread, as `ConcurrentHashMap` lets them be on the JVM. The views are copies: the
 * caches only ever get, set, remove and clear.
 */
internal class LockedMap<V> : MutableMap<String, V> {
    private val lock = SynchronizedObject()
    private val map = HashMap<String, V>()

    override val size: Int get() = synchronized(lock) { map.size }

    override fun isEmpty(): Boolean = synchronized(lock) { map.isEmpty() }

    override fun containsKey(key: String): Boolean = synchronized(lock) { map.containsKey(key) }

    override fun containsValue(value: V): Boolean = synchronized(lock) { map.containsValue(value) }

    override fun get(key: String): V? = synchronized(lock) { map[key] }

    override fun put(key: String, value: V): V? = synchronized(lock) { map.put(key, value) }

    override fun remove(key: String): V? = synchronized(lock) { map.remove(key) }

    override fun putAll(from: Map<out String, V>) = synchronized(lock) { map.putAll(from) }

    override fun clear() = synchronized(lock) { map.clear() }

    override val keys: MutableSet<String> get() = synchronized(lock) { map.keys.toMutableSet() }

    override val values: MutableCollection<V> get() = synchronized(lock) { map.values.toMutableList() }

    override val entries: MutableSet<MutableMap.MutableEntry<String, V>>
        get() = synchronized(lock) { HashMap(map).entries }

    /** The factory runs under the lock, so two callers asking at once get the one value. */
    fun getOrPut(key: String, factory: () -> V): V = synchronized(lock) { map.getOrPut(key, factory) }
}

/**
 * The native engines report a connection never made in their own terms (an `NSError`, a curl
 * code) that the SDK does not read, so only Ktor's own connect timeout counts there: a missed
 * one costs at most one probe, never a resend the origin did not allow.
 */
internal actual fun isPlatformConnectFailure(error: Throwable): Boolean = false
