package com.basecamp.hey

/** Creates a thread-safe mutable map for service caching. */
@PublishedApi
internal expect fun <V> createServiceCache(): MutableMap<String, V>

/**
 * The value under [key] in a cache made by [createServiceCache], made with [factory] the
 * first time and only then: two callers asking at the same moment get the same value.
 */
@PublishedApi
internal expect fun <V : Any> MutableMap<String, V>.getOrCreate(key: String, factory: () -> V): V

/** The SHA-256 of [bytes], as lowercase hex. */
internal expect fun sha256Hex(bytes: ByteArray): String


/** The MD5 of [bytes], which is the checksum Active Storage wants a blob reserved with. */
internal fun md5(bytes: ByteArray): ByteArray = md5().apply { update(bytes, 0, bytes.size) }.digest()

/** An MD5 taken a piece at a time, for a file too large to hold whole. */
internal interface Md5 {
    fun update(bytes: ByteArray, offset: Int, length: Int)

    fun digest(): ByteArray
}

/** A new [Md5], over nothing yet. */
internal expect fun md5(): Md5

/** Today where this machine is, as a calendar day: the day a calendar write with no day named is filed on, as Go and Rust file it. */
internal expect fun todayLocalDate(): CalendarDate
