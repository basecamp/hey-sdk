# Write consistency: read-your-writes tokens and idempotency keys

Two client-side mechanisms every HEY SDK carries, the same in Go, Rust, TypeScript, Kotlin
and Swift. They port basecamp-sdk's SPEC.md §13 "Read-Your-Writes Tokens" and "Idempotency
Keys" to HEY, matching what haystack sends (haystack#8124, `lib/hey/fresh_after.rb`). Both do
nothing against a server that sends neither header: a request is byte for byte what it was,
but for the `Idempotency-Key` header on a create (below).

## Read-your-writes tokens

A client that writes and then reads can be answered by a database replica that has not yet
applied its write. HEY cures that with a token it mints after the write commits and judges
when the client echoes it. To the client the token is opaque, like a pagination cursor: it is
stored and sent back, never parsed, compared or edited.

### The wire, as haystack has it

| Header | Direction | Value |
|--------|-----------|-------|
| `Fresh-After` | response | One token: `v1.` and a url-safe encrypted payload, at most 512 bytes. HEY sends it on a response whose request wrote to one of its replicated databases, and on every API 2xx answering a POST, PUT, PATCH or DELETE. |
| `Fresh-After` | request | The client's live tokens, oldest first, joined by `", "`: at most 4, at most 2,048 bytes. HEY reads it on GET and HEAD only, and ignores all of it when there are more than 4 or more bytes. |
| `Freshness` | response | On a read that carried tokens: `fresh` when what HEY read reflects every write they name, `stale` when it does not (and then also `Cache-Control: private, no-store`). Absent means unknown: no token HEY could read, an error while it checked, or a read it could not vouch for. |

No server sends any other `Freshness` value, and the SDK gives none a meaning: a value other
than `fresh` or `stale` is unknown and drops nothing, and a token the server could not use
simply expires. HEY also sets a `_fresh_after` cookie for browsers; no SDK keeps or sends cookies, so the header is the only
path.

The SDK reads a response's `Fresh-After` only when the whole value matches
`[A-Za-z0-9._-]{1,512}`; anything else is ignored. `Freshness` is compared case-sensitively
with `fresh` and `stale`; any other value is unknown. When the live tokens would
exceed 2,048 bytes as a request header, the oldest are left off until they fit.

### The jar

Each client holds one jar: the tokens its writes earned, for one identity on one origin. A
client derived from it (Rust's `with_request_options`, an account-scoped client, Kotlin's and
Swift's per-call options) shares it. At most 4 entries of `(token, receivedAt)` in the order
they were received, `receivedAt` from a monotonic clock. In memory only, safe across concurrent
calls.

**Capture.** From every response to a request on the API origin (the client's base URL's
origin), whatever its method and status, before anything is decoded: a 204 and an error
capture alike, and so does a form send (`Client::form` and its twins). Never from another
origin (storage hop 2, a redirect elsewhere), and never from a cache's own answer. A token T
answering a request on the API origin:

1. drops any held entry whose token equals T;
2. adds T with `receivedAt` now;
3. drops the earliest received while more than 4 are held.

A newer token does not replace an older one. A token names only the writes the primary that
minted it had made, so after a failover, or a switch back to a former primary, it need not
cover a write an older token names. The server joins every token a read sends. Serial writes
therefore hold up to 4 tokens for 15 s each, and so do overlapping writes answered in either
order.

**Expiry.** An entry is live for 15 s after `receivedAt`; an expired entry is never sent and
is dropped. Nothing drops one early: a missing or unknown `Freshness` says nothing about the
token.

**Attach.** On every GET and HEAD to the API origin, when the jar holds a live entry, the SDK
sets `Fresh-After` to the live tokens and `Cache-Control: no-cache`. That covers every page of
a walk, storage hop 1, a convenience's read before its write, and the read-back inside a
convenience. With no live entry nothing is set. Neither is set on a write, on a request off
the API origin (storage hop 2, a redirect that leaves the origin), or under the `omit` mode.

**The cache.** The SDK's own `Fresh-After` and `Cache-Control` do not make the response cache
step aside and are not part of its key: a tokened read still sends `If-None-Match` and still
stores. A 2xx carrying `Freshness: stale` is returned but never stored, and the entry already
held stays. A 304 carrying `Freshness: stale` still answers from the entry it validated.

### Freshness mode

A per-call request option:

| Mode | Meaning |
|------|---------|
| `automatic` | The default. Tokens are attached; `Freshness` changes nothing about the call. |
| `require` | Tokens are attached, and a GET or HEAD whose response maps to success (a 2xx, a 304 the cache resolved, or a status the operation answers as empty, such as `GetOngoingTimeTrack`'s 404) fails unless that response carries `Freshness: fresh`: `stale` and unknown fail alike, with the not-confirmed error. Never resent. For a walk, every page must be fresh. A response that maps to an error surfaces that error. Ignored on any other method. |
| `omit` | No tokens are attached; capture still runs. For a background poller. |

`require` is how a writer confirms a write: read with it, and on the error keep the pending
state. Against a server that sends no tokens it always fails, which is why it is opt-in. Like
the other request options it never makes the SDK resend a request or consult a cache it would
not have: it only turns an answer it cannot vouch for into an error.

The not-confirmed error is never retryable, carries `freshness` (`stale` or `unknown`) and the HTTP status, and has exit code 7, `api_error`'s.

### The jar's handle

For traffic the SDK does not send (a WebView, an app's own networking, a CLI carrying a token
across processes): `tokens()` (the live tokens, oldest first), `absorb(token)` (adds one as if
it arrived now; a value outside the grammar is refused with `usage`) and
`clear()`.

## Idempotency keys

A create whose response is lost cannot be resent safely: HEY may have committed it, and a
resend makes a second. `Idempotency-Key` (draft-ietf-httpapi-idempotency-key-header) fixes
that on a server that honours it. A resend to a server that ignores the key is the duplicate
the key exists to prevent, so the SDK resends a create only to an origin that has said it
honours keys.

**HEY honours no key today.** haystack has no `Idempotency-Key` handling, sends no
`Idempotency-Key-Honored`, and ignores the header. Against it the client side is inert: the
header goes out, no create is ever resent, and the errors are the ones they were but for the
key they carry. The one new request is the probe below, at most one per client.

**Which requests carry a key.** The POST of every modelled operation whose route is not
idempotent and not unsigned: a generated method, or a convenience sending a modelled route.
Not a form send (`Client::form` and its twins, which HEY's browser forms answer), any other
method, the OAuth token endpoint, or storage hop 2.

**The key.** A caller's key, given through the `idempotencyKey` request option, is sent
exactly as given on every attempt, neither quoted nor unquoted. It is refused with `usage`
before anything is sent when it is empty, over 257 characters, or holds a character outside
`0x20`–`0x7E`. Without one, the SDK mints a lowercase version 7 UUID (RFC 9562) as a
structured-field string, between double quotes, once per call, immediately before the first
attempt and outside the retry and 401-refresh loops. A UUIDv7 carries its mint time, which
lets a server refuse a key older than its window rather than create again. An app that queues
a write mints its own UUIDv7 at the first send and persists it with the pending record.

**Support, per origin.** Each client (and every client derived from it) knows one of three
things about its API origin: unknown (where it starts), honoured, or not honoured. A response
on the API origin carrying `Idempotency-Key-Honored: ?1`, whatever the status, makes it
honoured. A 2xx on the API origin without it makes it not honoured. Nothing else changes it.

**Retry.** A keyed POST is retry-eligible when the origin is honoured and the operation is not
open-world. It then retries under the `retry` block `behavior-model.json` declares for it
(until now inert for a non-idempotent POST): its statuses, its `max` and backoff, and network
errors where the SDK retries those for an idempotent operation, with the same key on every
attempt. A 409 whose error body has `code` `idempotency_in_progress` joins its statuses, its
`Retry-After` honoured. Any other 409 stays final, as does a 422 (`idempotency_key_reused`).
`noRetry` holds as it does everywhere.

**Open-world operations are never resent.** HEY's rule is that an open-world operation other
than a DELETE is never resent (AGENTS.md "Effect and provenance traits"). `CreateMessage`,
`CreateReply` and the other open-world POSTs carry a key, so a server that honours keys can
deduplicate a person's or an agent's resend under it, but the SDK resends none of them and
probes for none of them. This is a departure from basecamp-sdk, which has no open-world
operations; widening it is a decision for a person, once haystack honours keys.

**Probe on ambiguity.** A keyed POST whose response is lost (a network error or timeout once
the request may have been sent) while the origin is unknown sends one probe: `GetIdentity`
(`GET /identity.json`) through the same client, carrying no key and no `Fresh-After`, whose
answer counts for nothing but support. If the probe left the origin honoured, the create is
resent under the same key, counting the failed attempt; otherwise the create's own failure
surfaces. A status is never ambiguous: a 5xx is an answer. At most one probe per call, never
while the origin is known, never for an open-world operation, and never when the SDK would not
resend that failure on an honoured origin (one attempt in its policy, `noRetry`, a body that
cannot be sent again, a failure to connect at all, the caller's cancellation or deadline).

**Refusals**, read from the error body's `code`:

| Status, `code` | The SDK |
|----------------|---------|
| 409 `idempotency_in_progress` | retries, as above |
| 409 `idempotency_outcome_unknown` | fails with the outcome-unknown error |
| 409 `idempotency_unreplayable` | fails with the outcome-unknown error |
| 410 `idempotency_key_expired` | fails with the outcome-unknown error |
| 400 `idempotency_unsupported` | resends once without the key if the SDK minted it and the operation is not open-world (a new request, never retried); a caller's key, or an open-world operation, fails as any 400 |

**The outcome-unknown error** says the create may or may not have happened, and names the
key. It is never retryable, carries `idempotencyKey` and the HTTP status, and has exit code 7.

**The key on other errors.** Every other error a keyed POST fails with (a network error, a
5xx, retries spent, a redirect a convenience turns into an error) keeps its type and code and
carries the key it sent; a keyed POST's network error is not retryable, since a blind resend
duplicates on a server that does not honour keys. Swift's `HeyError` is a closed enum, so a
Swift caller that needs the key passes its own.

Each SDK decides this in one place, the point where the create's call ends, from one record
the call keeps: whether a request for the create has gone out, and the key the last one
carried. The record is written as each request is handed to the transport (a request whose
connection then fails has gone out, as far as the record knows), and its key is cleared when
the server refuses the key and the create is resent without it. Nothing else writes it, and
no layer below decides on its own. From the record:

- **Before anything went out** (the first attempt's signing failed), the error is left as it
  is: no key, and as retryable as it was.
- **Once a request has gone out**, any failure that ends the call, a later attempt's signing
  or the credential refresh a 401 earns among them, carries the key the last request carried,
  and a network error is not retryable. This holds even where the last answer was a refusal
  that leaves nothing unknown, such as a 401: an earlier attempt's answer may have been lost,
  and the client does not tell the two apart.
- **Once the server has refused the key**, the error carries no key, whether or not the
  resend without it went out, but a network error is still not retryable: that resend is a
  create too, and the request before it went out. The client's own timeout is a network
  error here as anywhere.

This covers the create's own requests. A composite's later step, such as the storage PUT of
an upload, is a request of its own: its failure keeps the retryability its own request gave
it, whatever the create's record says.

The SDK's error is copied, never changed in place: a transport, a credential provider or a
refresh many calls share may hand back one error value every time, and each call's error
carries that call's own key without changing what another call was given. The caller's own
cancellation passes as it is.

## Per SDK

| SDK | Freshness mode | Caller key | Not confirmed | Outcome unknown | Key on other errors | Jar |
|-----|----------------|------------|---------------|-----------------|---------------------|-----|
| Go | `RequestOptions{Freshness: hey.FreshnessRequire}` | `RequestOptions{IdempotencyKey: k}` | `*hey.NotConfirmedError` (`Freshness`, `HTTPStatus`) | `*hey.Error`, `Code` `outcome_unknown` (`hey.CodeOutcomeUnknown`) | `Error.IdempotencyKey` | `client.FreshAfter()` |
| TypeScript | `{ freshness: "require" }` | `{ idempotencyKey: k }` | `NotConfirmedError` (`freshness`, `httpStatus`; code `api_error`) | `OutcomeUnknownError` (`idempotencyKey`, `httpStatus`; code `api_error`) | `HeyError.idempotencyKey` | `client.freshAfter` |
| Rust | `RequestOptions::new().freshness(FreshnessMode::Require)` | `client.with_idempotency_key(k)?` | `Error` with `ErrorCode::NotConfirmed` | `Error` with `ErrorCode::OutcomeUnknown` | `Error::idempotency_key()` | `client.fresh_after()` |
| Kotlin | `RequestOptions(freshness = FreshnessMode.Require)` | `RequestOptions(idempotencyKey = k)` | `NotConfirmedException`, outside the sealed `HeyException` | `OutcomeUnknownException`, outside it too | `HeyException.idempotencyKey` | `client.freshAfter` |
| Swift | `RequestOptions(freshness: .require)` | `RequestOptions(idempotencyKey: k)` | `NotConfirmedError`, outside the closed `HeyError` | `OutcomeUnknownError`, outside it too | none | `client.freshAfter` |

Rust's `RequestOptions` is `Copy`, so a key, which is a `String`, goes on a client of its own.

## Conformance

`conformance/tests/read-your-writes.json` and `conformance/tests/idempotency-key.json` run in
all five runners. They use these harness features, beyond the older fixtures':

- `priorCalls`: calls made, in order, on the same client before the case's own operation,
  each with `operation`, `method`, `path` and optional `pathParams`, `queryParams`,
  `requestBody` and `requestOptions`. Each takes its answers from the front of
  `mockResponses`. A prior call that fails fails the case. Request indexes count the whole
  run, prior calls' requests first.
- A mock response's `delay` (milliseconds the server waits before answering) and
  `networkError: true` (the server reads the request and closes the connection unanswered).
- `requestOptions.freshness` (`automatic`, `require`, `omit`) and
  `requestOptions.idempotencyKey` (a string).
- `index` on `headerPresent`, `headerAbsent` and `requestPath` (0-based, negative from the
  end; without it each keeps its old meaning), and two assertions: `requestHeaderValue`
  (`path`, `expected`, `index`: that request carries the header exactly once, with that
  value) and `requestHeaderSame` (`path`, `index`, `otherIndex`, `expected`: both requests
  carry the header exactly once, and whether the two values are equal).
- `errorCode` `not_confirmed` and `outcome_unknown`, which a runner maps from its SDK's error
  type where the code is `api_error`; `errorField` paths `idempotencyKey` and `freshness`.
- `configOverrides.signingFailsAfter` (a count): once the mock server has received that many
  requests, the runner's credentials fail every later signing with the SDK's own retryable
  network error. `0` fails the first. It counts requests, not credential reads, since SDKs
  read credentials a different number of times.
- `configOverrides.timeoutMs`: the client's own per-request timeout, which with a response's
  `delay` makes the client give up on an answer.
- `errorField` `idempotencyKey` with `expected: null`: the error carries no key.

The harness runs one call at a time, so overlapping writes, a walk's pages, the cap of 4,
the 2,048-byte cap, the UUIDv7 layout against an injected clock, and an off-origin response
are each SDK's own tests.
