# @37signals/hey

TypeScript SDK for HEY, generated from the same Smithy/OpenAPI contract as the Go SDK.
All **139 modeled operations** have typed lower-camel-case methods on `HeyClient`.

## Install and runtimes

```sh
npm install @37signals/hey
```

**Registry provisioning is pending:** the proposed name is `@37signals/hey`; until
maintainers activate publishing, install a locally built `npm pack` tarball instead.
A repository release does not imply this package is on npm. See the
[release setup](https://github.com/basecamp/hey-sdk/blob/main/TYPESCRIPT_RELEASE.md).

Supported: **Node.js 22.12+ (22.x), 24.x and 26.x**, native ESM, TypeScript 5.9+.
CI tests those Node majors. No browser, React Native, Deno, Bun or CommonJS support is claimed.
Uses native Fetch, AbortSignal and Node crypto; no API token is needed for tests.

## Read and send

```ts
import { HeyClient, HeyError } from '@37signals/hey';

const hey = new HeyClient({ token: process.env.HEY_TOKEN! });
const { data: boxes } = await hey.listBoxes();
const { data: box } = await hey.getBox({ path: { boxId: 123 } });

// Use an identity sender explicitly; unlike Go's convenience wrapper, a root
// generated call does not fetch the default acting sender for you.
const { data: identity } = await hey.getIdentity();
const sender = identity?.senders?.find(s => s.default) ?? identity?.senders?.[0];
if (!sender?.id) throw new Error('No sender');
await hey.createMessage({ body: {
  acting_sender_id: sender.id,
  message: { subject: 'Hello', content: 'Hello from HEY' },
  entry: { addressed: { directly: ['someone@example.com'] } },
} });
```

Inputs use `{ path, query, body }`; fields keep HEY's wire spelling. Output is
`{ data, status, headers, totalCount?, nextPage?, nextUrl? }`. Bodyless success and
`GetOngoingTimeTrack`'s annotated 404 produce `data: undefined`; other 404s throw.
No redirect is followed, including same-origin redirects. Use `{format: 'json'}`
as the second argument to explicitly select Rails' `.json` representation.

**Full modeled coverage is not full Go-wrapper parity.** Calendar event **updates
are unavailable**: their form PATCH/PUT routes are excluded from the model. Other
unmodeled HTML/form conveniences in Go are likewise not invented here. There is no
HTML scraping or generic arbitrary-path API. Modeled deletes and JSON reads work.
Drafting uses generated `createMessage`/`updateMessage` with `entry.status: 'drafted'`;
delivery omits that status and supplies recipients. HEY may otherwise save a draft.
Use `newEntryReply` to fetch the actual sender/subject/recipient prefill for replies.
An empty success's `Location` remains available through `headers`; it is never followed.

## Accounts

```ts
const work = await hey.forAccount(42); // verifies accessible account via identity
await work.createMessage({ body: {
  acting_sender_id: 0, // selects this linked account's default sender, or errors
  message: { subject: 'Work', content: 'Hello' },
  entry: { addressed: { directly: ['someone@example.com'] } },
} });
```

Root clients present All Accounts. Derived clients are immutable scopes and add exactly
one `filtered_account_id` to same-origin requests, including pagination and retries.
They select acting senders/users from the account when the body supplies zero (or an
optional acting field is absent), and fail rather than fall back to a different account.
Explicit acting IDs remain caller-controlled, as in Go; use `accountSenderId()` and
`accountUserId()` to inspect the selected defaults. Scope is mail filtering, **not an
authorization boundary**: Calendar and Journal remain identity-wide. Re-derive after
membership changes. Separate unlinked identities require separate root token providers.

## Resolving HEY URLs

`resolveUrl` maps a HEY URL from outside the program (a tapped link, an `app_url`) to the
modeled read it addresses, offline and synchronously; it sends nothing. The algorithm and its
outcomes are specified in the repository's `docs/url-resolution.md`.

```ts
const result = hey.resolveUrl('https://app.hey.com/topics/123#__entry_456');
if (result.outcome === 'resource') {
  const { kind, operation, params, anchor } = result.resource; // 'Topic', 'GetTopic', [{ name: 'topicId', value: 123 }], 456
}
// Other outcomes: 'unrecognized' (this HEY, no modeled read), 'foreign', 'invalid'.
hey.resolveUrl(url, { origins: ['http://localhost:3000'] }); // also accept a local HEY
```

An id is a `number` up to 2^53 − 1 and a `bigint` past it, up to 2^63 − 1, as the SDK reads ids
from JSON; the generated reads take either.

## Pagination and data fidelity

Each method fetches **one page**; metadata and envelopes remain intact. To follow Link
pagination explicitly, preserving relative URLs and query cursors:

```ts
for await (const page of hey.pages('ListContacts', { query: { q: 'Jane' } })) {
  console.log(page.data);
}
```

Only Link-paginated operations support `pages`. Calendar window queries are single
requests; pass `starts_on`, `ends_on` and optionally `page` yourself. Sync bookmarks
remain checkpoints rather than pages: fields such as `next_history_url` stay in data,
and a changes feed's terminal `since` Link remains in `nextUrl` without being followed.
Foreign-origin links, credential-bearing links, cycles and exceeding `maxPages`
(default 100) throw rather than silently truncate. This differs intentionally from Go's
automatic aggregation.

64-bit integers use `number | bigint`: safe values are numbers, larger integer JSON
literals are bigints. Supply bigint for large IDs; unsafe input numbers are rejected
before sending. Unsafe exponent/decimal encodings of large integral values are rejected
instead of rounded. Dates remain strings; optional fields stay absent and JSON null remains
null. Use a bigint-aware serializer for application persistence (`JSON.stringify`
cannot serialize bigint). Generated discriminator guards narrow flat Posting/Recording
objects without making optional variant fields required.

## Per-call request options

Every operation takes its `RequestOptions` last, `signal` among them. Two more change how
that one call is sent: `noCache` keeps a read away from the client's response cache (nothing
looked up, no `If-None-Match`, nothing stored), and `noRetry` sends each request once where
the client would resend it, though a 401 a credential refresh answered is still sent again,
since HEY did not act on it. Both reach every request the call makes, `pages` included, and
only ever take something away.

```ts
await hey.getAccountPaidStatus({ path: { accountId } }, { noCache: true });
```

## Write consistency

The client keeps the read-your-writes tokens HEY's writes answer with (`Fresh-After`) and
sends the live ones, at most four and for 15 seconds each, on every GET and HEAD to HEY, with
`Cache-Control: no-cache`, so a read right after a write is answered from data that has it.
Clients `forAccount` derives share the jar. The `freshness` option picks the mode per call:
`"automatic"` (the default), `"omit"` (send no tokens; for a background poller), or
`"require"`, which fails a read HEY did not answer `Freshness: fresh` with
`NotConfirmedError` (`freshness` is `stale`, `invalid` or `unknown`; `httpStatus`; code
`api_error`, never retryable). That is how a writer confirms its write; keep the pending
state on the error. A stale answer is never stored in the response cache.

```ts
await hey.createHabit({ body });
const { data } = await hey.listBoxes({}, { freshness: "require" });
```

`hey.freshAfter` is the jar, for traffic the SDK does not send: `tokens()` (the live tokens,
oldest first), `absorb(token)` (refuses anything outside the token grammar with `usage`) and
`clear()`.

Every create (the POST of an operation that is not idempotent) carries an `Idempotency-Key`:
a UUIDv7 minted once per call, or yours, sent as given, through `{ idempotencyKey }` (1 to 257
printable ASCII characters, or `usage` before anything is sent). HEY honours no key today, so
a create is still never resent. Once a server answers `Idempotency-Key-Honored: ?1`, a create
is retried under its operation's retry policy with the same key, except an operation that can
reach people outside the mailbox (sending a message, a reply, an invitation), which is never
resent. A server's refusal it cannot report on is `OutcomeUnknownError` (`idempotencyKey`,
`httpStatus`; code `api_error`): check whether the create happened before making it again.
Every other error a create fails with once its key went out keeps its code and carries
`HeyError.idempotencyKey`, and a lost answer (a network error, the client's timeout) is not
retryable. [docs/write-consistency.md](https://github.com/basecamp/hey-sdk/blob/main/docs/write-consistency.md) has the whole contract.

## Auth, errors and limits

`token` can be a string or `{ getToken(), refresh?() }`; a client given neither is refused
when built. A definite 401 triggers at most one refresh and resend, even for mutations;
concurrent refreshes coalesce. Refresh failure propagates. Store OAuth credentials outside the SDK. `@37signals/hey/oauth`
provides static HEY endpoint metadata, generic discovery, PKCE, authorization URL, code
exchange and refresh helpers. HEY authorization uses `grant_type=authorization_code`,
and every authorization, exchange and refresh request carries the same stable
installation ID. The helpers validate discovered issuers and accept Bearer access tokens.
Verify the returned OAuth `state` in your callback before exchanging the code; persist the
installation ID and rotated refresh tokens, and use provider `refresh` to renew them. See the
[OAuth example](https://github.com/basecamp/hey-sdk/blob/main/typescript/examples/oauth.ts).

HEY's own token endpoint is modeled too: `createToken` trades a code or a refresh token
and `revokeToken` revokes one, each with a JSON body at `/oauth/tokens.json`. Both go
unsigned, with no Authorization and the provider never asked for a token, carry no
account filter, and take a 401 as the answer rather than a reason to refresh. A 3xx is
their answer too, unread. A client built for them alone passes `token: NoCredentials`;
any other operation on it fails `auth_required` before anything is sent. A refusal's
message carries HEY's `error_description`, and its RFC 6749 code is `HeyError.oauthError`:
on a 401, `invalid_grant` is a dead refresh token, `invalid_client` a misconfigured client.

```ts
import { HeyClient, NoCredentials } from '@37signals/hey';

const auth = new HeyClient({ token: NoCredentials });
const { data: tokens } = await auth.createToken({ body: {
  grant_type: 'refresh_token', client_id, install_id, refresh_token,
} });
await auth.revokeToken({ body: { client_id, token: tokens!.access_token } });
```

`HeyError` has `code`, `httpStatus`, `retryable`, `requestId`, `hint` and `cause`, and on a
422 `fieldErrors`: each reason HEY gave, in order, with the `message` and the `field` when HEY
named one.
A 403 whose body is HEY's `{"error": "sudo_required"}` has the code `sudo_required` rather
than `forbidden`: HEY wants the person's password again, so enter sudo with `createSudoSession`
and make the call again.
Error messages are bounded and HTML error pages are not echoed. `retryable` describes
the error, not permission to replay a mutation. Only model-declared safe operations
retry 429/503 with Retry-After/exponential delay. A Retry-After past 60 seconds is not
waited out: the response is answered at once as the error its status maps to, unresent. Explicit `natural: false` overrides
HTTP method inference (notably `UpdateMessage` PUT). Ambiguous network errors are not
replayed. There are no invented idempotency headers. Redirects are surfaced as errors.
HEY answers two writes with a redirect when they go through, `undoTopicSend` and
`restoreEntry`, and the redirect's `HeyError` carries its `location` when it points at
HEY itself. A `Location` carrying a username or password is never carried, on any origin: the
error's message names the origin it points at, and nothing more. An undo's 302 or 303 is the success, and `undoneEntryId(error.location)` names
the entry it called back; its 400 is nothing left to call back. A restore's redirect is the
success only when `restoredTopicId(error.location)` names the thread: a redirect to the
draft's editor (a held message HEY could not send) or to the family reactivation page
restored nothing. `markEntrySpam` is acknowledged by its 204 alone; a redirect is no mark.
A send (`updateMessage` or `createMessage` without `entry.status: 'drafted'`) answers 200 and
the sent message, except a message addressed to HEY World alone, which HEY publishes and answers
with a 303 to the post: `publishedToWorld(error.location)` is true for that redirect alone. Any
other redirect from a send sent nothing (a message sent and since trashed, or a draft HEY kept
unsent). For a draft HEY kept, `keptDraftId(error.location)` names it, from the 302 or 303 to the
draft's editor or to its thread with the draft expanded: send that one later with
`updateMessage`, since sending the message again makes a second draft. It is undefined for any
other redirect. HEY's answer to a reply (`createReply`) never names a HEY World post, so every
redirect from one sent nothing. A draft save answers 204 and its `Location`; a redirect saved nothing.
`renameTopic` on a topic merged into another is a 303 to that topic, and renamed nothing.
An error whose body is cut off keeps its status.

HTTPS is mandatory except localhost HTTP. Default timeout is 30 seconds per operation,
including retries (`timeoutMs`); the attachment upload's PUT to storage is bounded by
phase instead (see Attachments). Pass `{ signal }` for cancellation. JSON bodies are capped at
16 MiB of decompressed bytes (`maxResponseBodyBytes`, positive and finite); a larger one is
refused as `response_too_large`. An error's body is read to its first 1 MiB (or
`maxResponseBodyBytes`, when smaller) and no further, and its status keeps its mapping. A token
exchange or revocation (`createToken`, `revokeToken`) reads at most 1 MiB on any status. Options
include `maxRetries`, `maxPages`, `timeoutMs`, `fetch` and opt-in `cache` (bounded ETag
revalidation partitioned by current token and scoped URL). No Go circuit breaker,
bulkhead, hooks, persistent token store, or streaming download parity is claimed.

## Attachments

Call generated `createDirectUpload` with the filename, byte size, base64 MD5 checksum
(Active Storage's integrity requirement), and content type. Then call
`uploadBytes(result.data!, bytes)` with the returned target. Signed upload URLs receive
only returned headers (Authorization/Cookie removed) and the exact bytes, never the
HEY token or account filter. Redirects and insecure targets are refused; a plain-http
(localhost) target is taken only when `baseUrl` is itself plain http. The PUT is sent
once, and the bytes are copied when `uploadBytes` is called. It is never bounded as a
whole, so `timeoutMs` does not cut a large file on a slow link. With no proxy in play it
goes on the SDK's own node:http(s) transport, not the client's `fetch`, bounded wherever
no bytes move: 30 seconds to connect, 10 for the TLS handshake, and two minutes in which
the socket takes no byte of the file, storage doesn't answer once the file is sent, or a 2xx
answer's body sends no byte. A lapse before the answer fails as a retryable `network` HeyError
naming the phase; one in a 2xx's body leaves the upload stored. Any other status is its error
at once, its body unread.
Whenever a proxy is in play (`HTTP_PROXY`, `HTTPS_PROXY`, `http_proxy`, `https_proxy` or
`NODE_USE_ENV_PROXY` in the environment, or a `proxyEnv` on Node's global agents), the PUT
goes through the client's `fetch`, which chooses the proxy: fetch's own connect bounds
apply, and a 2xx answer's body is read under the two-minute stall bound. There is no
automatic signing/download helper: returned signed download URLs remain opaque data.

## Development

```sh
npm ci
npm run generate          # OpenAPI + behavior model -> types, methods, metadata, guards
npm run check:generated   # deterministic byte freshness + exact operation coverage
npm run build
npm run typecheck
npm test
npm run conformance
npm run smoke             # pack, isolated offline install, ESM + consumer typecheck
```

The generator adapts Basecamp's openapi-typescript/metadata/service pipeline, not its
account-prefix stripping, service definitions, traits or operation maps. Generated
files are committed; never edit them directly. Conformance uses real HTTP loopback
requests and fails closed on unknown fixtures/assertions. Ten named fixtures are
explicitly not applicable: the conveniences the other SDKs hand-write, and the cases
where a redirect is followed or taken for an answer. See the runner manifest for the exact
applicability boundary.
