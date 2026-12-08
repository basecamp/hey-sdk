package com.basecamp.hey

import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlin.time.Instant

/**
 * The serializer every `format: date-time` member uses: the stdlib's [Instant], read with
 * [Instant.parseOrNull] and written with [Instant.toString] (UTC, `Z`, the fraction only as
 * long as it needs), as the stdlib's own serializer does, except for how a malformed value
 * fails.
 *
 * The stdlib's serializer calls [Instant.parse], which throws an [IllegalArgumentException].
 * This one fails as a [SerializationException], as every other value that will not decode
 * does, so a consumer decoding a model with its own `Json` catches one kind of failure. A
 * 2xx body that will not decode reaches the caller as a non-retryable `api_error` either way.
 *
 * Generated models apply it with `@file:UseSerializers`; a hand-written `@Serializable` class
 * with an [Instant] member does the same. On the JVM, `instant.toJavaInstant()` and
 * `javaInstant.toKotlinInstant()` (`kotlin.time`, stable since Kotlin 2.3) convert to and
 * from `java.time`.
 */
object WireInstantSerializer : KSerializer<Instant> {
    override val descriptor: SerialDescriptor =
        PrimitiveSerialDescriptor("com.basecamp.hey.WireInstant", PrimitiveKind.STRING)

    override fun deserialize(decoder: Decoder): Instant {
        val text = decoder.decodeString()
        return Instant.parseOrNull(text)
            ?: throw SerializationException("Expected an RFC 3339 date-time, got \"$text\"")
    }

    override fun serialize(encoder: Encoder, value: Instant) {
        encoder.encodeString(value.toString())
    }
}
