package com.basecamp.hey

import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.engine.mock.toByteArray
import io.ktor.http.Headers
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.Url
import io.ktor.http.content.OutgoingContent
import io.ktor.http.headers
import kotlin.coroutines.CoroutineContext
import kotlin.time.Duration
import kotlinx.atomicfu.locks.SynchronizedObject
import kotlinx.atomicfu.locks.synchronized
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Runnable

/** One canned answer the mock serves, in order. */
internal class Answer(
    val status: Int,
    val body: String? = null,
    val headers: Map<String, String> = emptyMap(),
    val failure: Exception? = null,
)

internal class RecordedRequest(
    val method: String,
    val url: Url,
    val headers: Headers,
    val body: String,
    private val contentType: String?,
    /** Whether the body went as a stream, read as it went, rather than as bytes held whole. */
    val streamed: Boolean = false,
) {
    val path: String get() = url.encodedPath
    fun query(name: String): String? = url.parameters[name]

    /** Ktor carries a body's content type on the body rather than in the headers, so it is read from either. */
    fun header(name: String): String? =
        headers[name] ?: contentType?.takeIf { name.equals(HttpHeaders.ContentType, ignoreCase = true) }
}

/** A mock HEY that answers each request with the next canned answer and remembers what it saw. */
internal class MockHey(private val answers: List<Answer>) {
    val requests = mutableListOf<RecordedRequest>()

    /** Handlers run on the engine's own threads, so two requests in flight at once record under one lock and take their answer by the index that gave them. */
    private val recording = SynchronizedObject()

    val engine = MockEngine { request ->
        val body = request.body.toByteArray().decodeToString()
        val index = synchronized(recording) {
            val streamed = request.body is OutgoingContent.WriteChannelContent || request.body is OutgoingContent.ReadChannelContent
            requests += RecordedRequest(request.method.value, request.url, request.headers, body, request.body.contentType?.toString(), streamed)
            requests.size - 1
        }
        val answer = answers.getOrNull(index) ?: Answer(500, """{"error":"No more mock responses"}""")
        answer.failure?.let { throw it }
        respond(
            content = answer.body ?: "",
            status = HttpStatusCode.fromValue(answer.status),
            headers = headers {
                if (answer.headers.keys.none { it.equals(HttpHeaders.ContentType, ignoreCase = true) }) {
                    append(HttpHeaders.ContentType, "application/json")
                }
                for ((name, value) in answer.headers) append(name, value)
            },
        )
    }

    fun client(configure: HeyClientBuilder.() -> Unit = {}): HeyClient = HeyClient {
        accessToken("test-token")
        engine = this@MockHey.engine
        timeout = Duration.INFINITE
        maxRetryJitter = Duration.ZERO
        configure()
    }
}

internal fun mockHey(vararg answers: Answer): MockHey = MockHey(answers.toList())

internal fun ok(body: String = "{}", headers: Map<String, String> = emptyMap()): Answer = Answer(200, body, headers)

internal fun status(code: Int, body: String? = null, headers: Map<String, String> = emptyMap()): Answer = Answer(code, body, headers)

internal const val IDENTITY = """{"id":1,"primary_contact":{"id":9},"accounts":[{"id":42,"status":"active"},{"id":43,"status":"inactive","purpose":"personal"}],"senders":[{"id":100,"account_id":42,"default":true},{"id":101,"account_id":42},{"id":200,"account_id":7,"default":true}],"all_users":[{"id":1000,"account_id":42},{"id":7000,"account_id":7}]}"""

/** A dispatcher over [inner] that counts what it is handed, so a test sees which dispatcher ran it, and how often. */
internal class CountingDispatcher(private val inner: CoroutineDispatcher) : CoroutineDispatcher() {
    private val lock = SynchronizedObject()
    private var count = 0

    /** How many times it was handed work. */
    val dispatches: Int get() = synchronized(lock) { count }

    /** Whether it was handed any work. */
    val dispatched: Boolean get() = dispatches > 0

    override fun dispatch(context: CoroutineContext, block: Runnable) {
        synchronized(lock) { count += 1 }
        inner.dispatch(context, block)
    }
}
