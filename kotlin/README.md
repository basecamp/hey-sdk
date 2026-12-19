# HEY Kotlin SDK

The Kotlin client for the [HEY](https://www.hey.com) API. Models, routes and service methods
are generated from the Smithy model in the repository's `spec/` directory, so what the library
offers is what HEY serves. It is a Kotlin Multiplatform library on Ktor and
kotlinx.serialization, for the JVM, iOS (device and Apple-silicon simulator), macOS
on Apple silicon and Intel, Linux on x64 and arm64, and Windows on x64. See [Platforms](#platforms).

```kotlin
dependencies {
    implementation("com.basecamp:hey-sdk:0.43.0")
}
```

The library is published to GitHub Packages, which wants a token for every download, public
packages included. See [Install](#install). Requires JDK 17 and Kotlin 2.3 or newer on the JVM;
the native targets' klibs are built with Kotlin 2.4, so build a native consumer with 2.4 or
newer. `make kt-consumer-check` checks the JVM floor only.

## Authenticate

A fixed token, for scripts and anything that already holds one:

```kotlin
import com.basecamp.hey.HeyClient

val client = HeyClient { accessToken(System.getenv("HEY_TOKEN")) }
```

An application that keeps OAuth tokens hands the client a `TokenProvider` over them: the
client asks it for the token on every request and asks it to `refresh()` once when HEY answers
401, then sends the request again — but not a non-idempotent write HEY answered with a
redirect, which may already be made (a 302 or 303 can answer a write that went through): a 401 on
its hop refreshes and is the caller's. One refresh serves every request that was signed with the
stale credentials, whether it renews them or fails, and a provider that renews of its own
accord — handing over a new token ahead of expiry — is not asked to refresh for a 401 on the
old one; the request is simply resent. Anything that wants the request headers
outright implements `AuthStrategy` and passes it with `auth(strategy)`.

A strategy that signs DPoP proofs (RFC 9449) names `request.dpopNonce` in each proof's `nonce`
claim: the nonce the request's own origin handed out last, from any answer including a redirect,
and never another origin's. A 401 whose challenge refuses only the proof (`invalid_dpop_proof`)
or asks for a nonce (`use_dpop_nonce`) is sent once more with a fresh proof and never refreshes
the token; a second such refusal is the caller's. A non-idempotent write HEY answered with a
redirect is not sent again for its hop's refused proof, since it may already be made (a 302 or
303 can answer a write that went through); an idempotent operation is sent again, as it is after a
refreshed token.

```kotlin
val client = HeyClient {
    accessToken(object : TokenProvider {
        override suspend fun accessToken() = store.accessToken
        override suspend fun refresh(): Boolean = store.renew()
    })
}
```

### Tokens

HEY's token endpoint is the `oauth` service: `createToken` trades an authorization code, or a
refresh token, for tokens, and `revokeToken` withdraws the authorization behind one. Both go with none of
the client's own credentials — no `Authorization`, no DPoP proof, and the provider or strategy is
not asked — take a 401 as the answer rather than a reason to refresh, and take a redirect as a
failure carrying its status rather than following it, since the code, verifier or token rides in
the body. The model marks them so (`Route.unsigned`, `Route.noRedirect`), and any route it marks
is sent the same way. Each exchange is bounded by 30 seconds whatever the client's `timeout`
(a shorter one still wins), and its answer is read to a mebibyte at most.

An app that holds no token yet builds its client with `NoCredentials`, which sends those
operations and refuses any other with `auth_required` before anything goes out. A client with
nothing configured is still refused when it is built, so a forgotten token is caught there.

```kotlin
import com.basecamp.hey.NoCredentials
import com.basecamp.hey.SensitiveString
import com.basecamp.hey.generated.models.CreateTokenRequestContent
import com.basecamp.hey.generated.oauth

val signIn = HeyClient { auth(NoCredentials) }
val token = signIn.oauth.createToken(CreateTokenRequestContent(
    grantType = "authorization_code",
    clientId = clientId,
    installId = installId,
    code = SensitiveString(code),
    redirectUri = redirectUri,
    codeVerifier = SensitiveString(verifier),
))
```

Signing out withdraws the authorization HEY holds behind a token with `revokeToken`, an extension on the
client that sends the generated `RevokeToken` for the two strings it is handed:

```kotlin
import com.basecamp.hey.revokeToken

client.revokeToken(clientId, refreshToken)
```

HEY answers a token it no longer knows as revoked.

## Use it

```kotlin
import com.basecamp.hey.generated.*                // the service accessors: client.boxes, client.messages, ...
import com.basecamp.hey.services.*                 // MessageContent, ReplyContent, BoxKind, ...

val boxes = client.boxes.list()                    // a Page: .value is the list HEY answered
for (box in boxes.value) println("${box.name} (${box.kind})")
val imbox = client.boxes.getImbox()
println("${imbox.postings?.size} postings")

// Sending: recipients are required. HEY saves an unaddressed message as a draft.
client.messages.send(MessageContent(
    subject = "Subject",
    content = "<div>Body</div>",
    to = listOf("someone@example.com"),
))

// Replying: start from the prefill. It carries the subject, the acting sender and the
// recipients HEY resolved, which differ from the account default on shared addresses.
val prefill = client.entries.newReply(entryId)
client.entries.reply(entryId, ReplyContent(
    actingSenderId = prefill.sender?.id ?: 0,
    subject = prefill.subject.orEmpty(),
    content = "<div>Reply</div>",
    to = prefill.addressed?.directly.orEmpty().mapNotNull { it.emailAddress?.expose() },
    markDone = true, // Send & Mark Done; pop = true is Send & Pop for a bubbled-up thread
))

// Postings are bulk operations, as they are in HEY. Moving by kind resolves the box index
// once per client.
client.postings.markPostingsSeen(listOf(a, b))
client.postings.moveToSetAside(listOf(a))
val trail = client.boxes.idByKind(BoxKind.PAPER_TRAIL)

// Calendar
val track = client.timeTracks.startTracking()
track.id?.let { client.timeTracks.stop(it) }
val ongoing = client.timeTracks.getOngoing()       // null when nothing is running
```

### Services

One handle per resource, all extension properties of the client in
`com.basecamp.hey.generated`: `attachments`, `boxes`,
`bulkReplies`, `calendarEvents`, `calendarPeriods`, `calendarTodos`, `calendars`,
`clearances`, `clips`, `collections`, `contacts`, `designations`, `entries`, `extenzions`,
`folders`, `habits`, `identity`, `journal`, `messages`, `oauth`, `postings`, `publications`,
`search`, `snippets`, `stickies`, `timeTracks`, `topics`, `workflows`; and `world`, in
`com.basecamp.hey.services`, for HEY World, which the model has no route for.

Every method the model describes is generated, and named for the operation with the
service's noun dropped: `ListBoxes` is `client.boxes.list()`, `GetBoxPostingChanges` is
`client.postings.getBoxChanges(..)`. Optional query parameters arrive in a nullable
`<Operation>Options` data class (`client.contacts.get(id, GetContactOptions(page = cursor))`);
a request body is the model's own request type from `com.basecamp.hey.generated.models`.
Operation ids, methods and paths are all in `com.basecamp.hey.generated.Routes`.

On top of those, `com.basecamp.hey.services` holds hand-written subclasses of the generated
services, one for every service the Go and Rust SDKs write conveniences for — `attachments`,
`boxes`, `bulkReplies`, `calendarEvents`, `calendarPeriods`, `calendarTodos`, `calendars`,
`clearances`, `clips`, `collections`, `contacts`, `designations`, `entries`, `extenzions`,
`habits`, `identity`, `journal`, `messages`, `postings`, `publications`, `search`, `snippets`,
`stickies`, `timeTracks`, `topics` and `workflows`, plus `WorldService` — which the accessors
hand out, so their conveniences sit beside the generated methods without a further import.
They take the arguments a caller has rather than a request body, and cover the parts of HEY
the model cannot describe: the browser forms that create a calendar event,
publish a topic, upload an attachment, or post to HEY World, and the change feeds a sync
walks (`postings.changes`, `calendars.recordingChanges`), which answer a cursor to resume
from and say when HEY wants the box read in full. A hand-written method keeps the plain name
where the generated service leaves it free, and takes the model's own name for the operation
where it does not: `postings.markPostingsSeen(ids)` alongside the generated
`postings.markSeen(body)`. One that changes the shape of the call may take a descriptive
name instead: `timeTracks.startTracking()` names the conflict a running track answers with.

Every model is a `@Serializable` data class. Its required members come first, without
defaults, so a body that leaves one out fails to decode as a non-retryable `api_error` rather
than reading as a fabricated zero; its optional members are nullable and default to null, so
an absent member stays distinct from a present-but-empty one. Strings the model marks
sensitive — email addresses — are `SensitiveString`s that print as `[REDACTED]` and give up
their value with `expose()`.

### Form-backed writes

Parts of HEY have no JSON surface: they are browser forms that answer a redirect. Creating a
workflow is one, and the SDK covers it; for an endpoint nothing covers,
`client.form` builds the request — the path as written, a browser's `Accept`, the redirect
captured rather than followed, never retried — and `client.sendForm` sends it:

```kotlin
val operation = client.form(Method.POST, "/workflows")
    .info(writeInfo("Workflows", "CreateWorkflow", "workflow"))
    .form(listOf("workflow[name]" to "Launch"))
val answer = client.sendForm(operation)
// HEY answers a created workflow with a 303 to /workflows; anything else, an account guard's
// /accounts/{id}/reactivation/new included, is not a created workflow.
val path = answer.location?.let { Url(it).encodedPath.trimEnd('/') }
check(answer.status in 302..303 && path == "/workflows") {
    "HEY answered ${answer.status} to ${path ?: "no Location"}: the workflow could not be confirmed as created"
}
```

(`client.workflows.create` sends HEY's JSON API instead; the raw form is for an endpoint the SDK
does not cover.)

The model describes none of those paths, so say what the call means with `writeInfo` before
sending it, or the hooks only hear that something raw went out.

`sendForm` hands back any 302 or 303: it knows nothing of the write's success. HEY's account
guards answer every write with a 303 to an account page (`/accounts/{id}/reactivation/new`,
`/accounts/{id}/closed`, ...) before the action runs, so check `answer.location` against the
write's own destination before taking it for done. `sendUnit` returns on a captured redirect
without reading it, so it confirms nothing either. The SDK's own form conveniences each take
only their write's own success answer.

### Pagination

A paginated read answers a `Page`: the value HEY answered, the cursor for the page after it,
and the `X-Total-Count` header when the read carried one. Nothing is followed on its own.

```kotlin
val first = client.contacts.list()
client.eachPage(first) { page ->
    page.value.forEach { println(it.name) }
    true                                            // false stops the walk
}
client.pages(first).collect { page -> /* ... */ }  // the same walk as a Flow
val second = client.nextPage(first)                 // one page on, or null at the end
```

A `Link` pointing off the HEY origin — another host, or a downgrade to plain HTTP — is refused
rather than followed. A list walk that reaches the client's `maxPages` with pages still to
read fails rather than answering a shorter list that looks complete; a change-feed walk
(`allChanges`, `allCalendarChanges`, `allRecordingChanges`) stops there and names the page it
did not read in `nextPage`, which a complete answer never carries.

### Linked accounts

A root client presents mail from All Accounts. Derive one for a linked account to present that
account's mail and act as its user and default sender; it adds HEY's `filtered_account_id` to
every request on the HEY origin, the next pages of a walk included, except an attachment's
upload, whose URL authenticates itself and goes exactly as storage named it. It checks the
account against the identity first so a stale id fails on derivation rather than on the first
read.

```kotlin
val work = client.forAccount(42)
val boxes = work.boxes.list()
val sender = work.defaultSenderId()
```

Calendar, journal, habits and time tracking belong to the identity, so they read the same
through a scoped client.

### Resolving HEY URLs

`resolveUrl` reads a HEY URL from outside the program (a tapped link, a notification's target)
and names the modeled read it addresses, offline and without sending anything. URLs on the base
URL's origin count; pass `origins` for a staging or local HEY. The algorithm is
[docs/url-resolution.md](../docs/url-resolution.md).

```kotlin
when (val resolved = client.resolveUrl("https://app.hey.com/topics/1000008#__entry_1000011")) {
    is ResolvedUrl.Resource -> println("${resolved.ref.operation} ${resolved.ref.id("topicId")} at ${resolved.ref.anchor}")
    ResolvedUrl.Unrecognized -> println("HEY, but nothing the SDK reads")
    ResolvedUrl.Foreign, ResolvedUrl.Invalid -> println("not this client's HEY")
}
```

### Files and pushes

An attachment uploads from bytes or from a file, which is read a piece at a time rather than
held, and downloads to a file the same way. Either can report its bytes as they go, on the
transport's or the I/O thread, so the callback hands the count on and returns. A download is
written beside its target and put in its place only once whole, and a resend after a dropped
connection asks only for the rest; it ends once nothing has arrived for `timeout`, however long
it runs. The upload's put to storage follows no redirect, and a download follows HEY's redirect
to storage but none that storage answers with: either 3xx is an `Api` error carrying its status,
and the file is not sent again. A download's writes and an upload's scan of its file run on `ioDispatcher`,
`Dispatchers.IO` unless the app hands its own.

```kotlin
val upload = client.attachments.upload("report.pdf", "application/pdf", Path("/tmp/report.pdf")) { sent -> show(sent) }
// The attachment's path on HEY, such as a blob's /rails/active_storage/blobs/redirect/...
val written = client.attachments.download(attachmentPath, Path("/tmp/copy.pdf")) { received -> show(received) }
```

`HeyPush.of` reads the fields of a push HEY sends (`HeyPush.ofFcm` an FCM data map) into a
`HeyPush.NewMail` or a `HeyPush.CalendarInvalidated`, and answers null for anything else.

## Errors

Every failure is a `HeyException`, a sealed class, so a `when` over it is exhaustive:
`Usage`, `NotFound`, `Auth`, `Forbidden`, `RateLimit`, `Network`, `Api`, `Validation`,
`Conflict`, `Ambiguous`. Each carries the category as `code` (the string every HEY SDK uses,
`not_found`, `rate_limit`), an `exitCode` for a command-line tool, the HTTP status when HEY
answered, whether the call is `retryable`, the `X-Request-Id` HEY answered with, HEY's own
message as the `hint`, and the failure body up to a megabyte. A `Validation` error's
`fieldErrors` are each reason HEY gave for the 422, in order, with the `message` and the
`field` when HEY named one. An HTML error page is never echoed into a message. A send HEY keeps
as a draft (the account at its sending limit, nobody it could deliver to, a delivery it could not
queue) is an `Api` error with the redirect's status from `messages.send`, `entries.reply` and
`messages.sendDraft`, and its `keptDraftId` names the draft HEY kept: send that one later with
`sendDraft`, since sending the message again makes a second draft. It is null for every other
error, a send's redirect anywhere else included.

A 403 whose body is HEY's `{"error": "sudo_required"}` is a `SudoRequired`, a `Forbidden` of
its own whose code is `sudo_required`: HEY wants the person's password again, so enter sudo
with `identity.createSudoSession` and make the call again. Any other 403 is a plain `Forbidden`
with the code `forbidden`. Both leave with the same `exitCode`.

```kotlin
try {
    client.boxes.get(id)
} catch (e: HeyException.NotFound) {
    println("no such box: ${e.requestId}")
} catch (e: HeyException) {
    exitProcess(e.exitCode)
}
```

## Retries

Each route carries the retry policy the model gives it: how many sends in all, which statuses
earn another, and the wait before the second. The client's own settings only make that
gentler — `maxRetries` caps the sends, `baseRetryDelay` holds the first wait up,
`maxRetryDelay` holds every wait down — so an operation the model calls non-idempotent is sent once whatever the
client says, and one whose policy allows two sends gets two however high the client's ceiling.
A `Retry-After` on any status that earns a resend, a 429 or a 503, is honoured as given up to
60 seconds. A longer one is not waited out and nothing is resent: the answer comes back at once
as its error, a `RateLimit` carrying the server's `retryAfterSeconds`, or an `Api` error whose
hint names the wait. A 401 is answered by one credential refresh and
one resend, for any operation. The one exception to "sent once" is a create carrying an
`Idempotency-Key` to an origin that says it honours keys (below).

## Cache

Set `enableCache = true` on the builder and every JSON read goes out conditional on the
`ETag` it last saw, with a 304 answered from the cache under the headers the body was first
read with, so a revalidated page keeps its `Link` and `X-Total-Count`. An answer marked
`Cache-Control: no-store` is not held. Entries are held in memory, keyed by the URL and the
credential together, so one identity's reading is never answered to another; `cache` on the
builder swaps in a `ResponseCache` of your own.

## Write consistency

The client reads its own writes and keys its creates, as
[docs/write-consistency.md](../docs/write-consistency.md) describes.

**Read-your-writes.** A response from HEY may carry a `Fresh-After` token naming the state it
left; the client keeps up to four for 15 seconds and sends them on its next reads of HEY's
API, so a replica behind your write does not answer them. `RequestOptions(freshness = ...)`
picks how a read treats them: `FreshnessMode.Automatic` (the default), `FreshnessMode.Require`,
which fails a read HEY did not answer `Freshness: fresh` with a `NotConfirmedException`
(`freshness` is `stale`, `invalid` or `unknown`; never retryable; every page of a walk must
pass), and `FreshnessMode.Omit`, which sends none, for a background poller. An answer HEY
calls stale is returned but never stored in the cache. `client.freshAfter` is the jar, shared
with every `forAccount` client: `tokens()` to hand a token to traffic the SDK does not send,
`absorb(token)` to bring one in, `clear()` on sign-out.

**Idempotency keys.** Every create (a POST the model calls neither idempotent nor unsigned;
not a form send) carries an `Idempotency-Key`: a quoted UUIDv7 the client mints once per call,
or your own, sent as given, through `RequestOptions(idempotencyKey = k)`. A create is resent
under its key only once HEY has said it honours keys (`Idempotency-Key-Honored: ?1`), never
for an open-world operation such as `messages.create`, and never under `noRetry`. A create
HEY refuses because an earlier attempt's outcome is unknown fails with an
`OutcomeUnknownException` naming the key: check whether it happened, or send it again under
that key. Every other failure of a keyed create keeps its type and carries the key as
`HeyException.idempotencyKey`, and its network failure is not retryable. HEY honours no key
today, so the key rides along and nothing is resent.

`NotConfirmedException` and `OutcomeUnknownException` sit outside the sealed `HeyException`,
so an exhaustive `when` over that still compiles; catch them by name. Both have exit code 7.

```kotlin
val habit = client.habits.create(request)
val boxes = client.boxes.list(requestOptions = RequestOptions(freshness = FreshnessMode.Require))
```

## Content and rendering versions

Every request names, as `Hey-Content-Version`, the newest dated message-body form the library
reads, `HeyConfig.CONTENT_VERSION`; HEY reads a request without it as asking for its oldest
form. HEY names the rendering it currently produces on its answers as `Hey-Rendering-Version`,
and `client.renderingVersion` is the last one seen on an answer from HEY's own origin (a 304
included, a redirect's hop elsewhere not), shared with every client `forAccount` derives. It is
null until one arrives and is never cleared by an answer that names none. Compare it for
equality only. `noteRenderingVersion` records one the client did not read itself, a sync
socket's, say, so both sources report one value.

## Dispatchers

`ioDispatcher` (default `Dispatchers.IO`) is where the client does its own file work, and
`backgroundDispatcher` (default `Dispatchers.Default`) where it runs what outlives a request, a
credential refresh. An app that keeps pools of its own hands them here; on Kotlin/Native each
thread of kotlinx.coroutines' own pools lives for the process once made.

## Hooks

`hooks` on the builder takes a `HeyHooks`: told when an operation starts and how it ended,
when each request goes out and what it answered, and about each resend before it is made.
Several sets go on as one with `chainHooks`; `consoleHooks()` prints them. A hook that throws
is ignored. An operation ends the way the caller sees it end: a change feed's 409, handed
back as a full-sync answer, is a success, and the durations come from a monotonic clock.

## Platforms

Each target takes the Ktor engine its platform's own networking is: CIO on the JVM, Darwin on
iOS and macOS, Curl on Linux, and on Windows the library's copy of Ktor's WinHTTP engine, which
resumes each operation once where Ktor's own can resume one twice inside WinHTTP's callback and
abort the process (`kotlin/sdk/src/mingwMain/kotlin/com/basecamp/hey/winhttp/VENDORED.md`, Apache
2.0 as Ktor's is). A client built with no engine of its own takes that one, and an app's own Ktor
clients take the same through `HeyEngine.factory`, null wherever the engine Ktor picks is the
library's too:

```kotlin
import com.basecamp.hey.HeyEngine
import io.ktor.client.HttpClient

val http = HeyEngine.factory?.let { HttpClient(it) } ?: HttpClient()
```

Linux builds every target's library; the tests run on the JVM and linuxX64 there, and the Apple
and Windows tests need a Mac and Windows to run.

### Third-party code

The library is MIT. Its Windows artifact, `hey-sdk-mingwx64`, also holds Ktor's WinHTTP engine,
copied from Ktor 3.6.1 and changed as `VENDORED.md` lists: Copyright 2014-2026 JetBrains s.r.o
and contributors, under the Apache License 2.0. Ktor's licence travels inside that klib as
`META-INF/ktor-winhttp/LICENSE`, and beside the copied source as
`kotlin/sdk/src/mingwMain/kotlin/com/basecamp/hey/winhttp/LICENSE`. Ktor ships no NOTICE file
at that tag.

## Install

The library is published to [GitHub Packages](https://github.com/basecamp/hey-sdk/packages),
which requires a token for every download, public packages included. Publishing is switched
off until it is sorted out (`.github/kotlin-publish-enabled`; see CONTRIBUTING.md), so until
the first release lands there, build from a checkout and consume it from your local Maven
repository, with no token at all:

```bash
cd kotlin && ./gradlew :hey-sdk:publishToMavenLocal
```

```kotlin
repositories {
    mavenLocal()
    mavenCentral()
}

dependencies {
    implementation("com.basecamp:hey-sdk:0.43.0")
}
```

`make kt-consumer-check` is that path end to end: it publishes to a scratch repository and
compiles a consumer against it. Once the library is on GitHub Packages, create a
[classic personal access token](https://github.com/settings/tokens) with the `read:packages`
scope, keep it in `~/.gradle/gradle.properties` as `gpr.user` and `gpr.key`, and declare the
repository:

```kotlin
repositories {
    mavenCentral()
    maven {
        url = uri("https://maven.pkg.github.com/basecamp/hey-sdk")
        credentials {
            username = project.findProperty("gpr.user") as String? ?: System.getenv("GITHUB_USER")
            password = project.findProperty("gpr.key") as String? ?: System.getenv("GITHUB_ACCESS_TOKEN")
        }
    }
}

dependencies {
    implementation("com.basecamp:hey-sdk:0.43.0")
}
```

`mavenCentral()` is for the library's own dependencies: Ktor, kotlinx.serialization and
kotlinx.coroutines. Kotlin 2.3 is the oldest compiler that can read what the jar and those
dependencies carry; `make kt-consumer-check` compiles a consumer with it, so the number here
is one the artifact keeps. Maven users depend on `com.basecamp:hey-sdk-jvm`, not `hey-sdk`: Gradle
reads the module metadata beside the root artifact and redirects to the JVM variant, Maven
does not, and the root jar it would resolve holds no classes. Declare a `<repository>` and a
`<server>` in `settings.xml` carrying the same token.

## Versioning

The library shares one version and one `vX.Y.Z` tag with the Go module and the Rust crate,
and follows a pre-1.0 policy: a breaking change bumps the minor version and an
additive one the patch; the default is append-only, but a minor may break source
compatibility to correct the model, and says so in the release notes. Binary compatibility
across versions is not promised — recompile against each release. `HeyConfig.VERSION` and
`HeyConfig.API_VERSION` say which library and which API contract a client is working from,
and go out in every request's `User-Agent`.

## Development

```sh
make kt-generate        # regenerate kotlin/sdk/src/commonMain/kotlin/com/basecamp/hey/generated
make kt-check           # build, unit tests, generator tests, runner tests
make kt-check-drift     # fail if the generated tree is stale
make conformance-kt     # the shared fixtures under conformance/tests through the SDK
```

The build wants JDK 17; `.mise.toml` at the repository root pins one for mise users. The
generator reads `openapi.json`, `behavior-model.json` and `kotlin/generator/names.toml`,
where a method name the derivation gets wrong, an operation filed under another service, or a
schema renamed away from a Kotlin collision is settled.
