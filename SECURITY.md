# Reporting Security Issues

If you discover a security vulnerability, please report it through [Basecamp's security page](https://basecamp.com/about/policies/security) or email **security@basecamp.com** rather than opening a public issue. You can also use [GitHub Security Advisories](https://github.com/basecamp/hey-sdk/security/advisories) to report privately.

## What the SDKs do to keep credentials where they belong

### Bearer members render redacted

A member the spec marks `@heySensitive(category: "credential", bearer: true)` holds a bearer
value: holding it grants a capability. Today those are the OAuth codes and tokens
(`CreateTokenRequestContent.code`, `.code_verifier`, `.refresh_token`; `OAuthToken.access_token`,
`.refresh_token`; `RevokeTokenRequestContent.token`), the sudo password
(`CreateSudoSessionRequestContent.password`), an invoice's signed URL
(`GetAccountInvoiceResponseContent.url`) and the storefront's sign-in URL
(`GetStorefrontLocationResponseContent.url`). `openapi.json` carries the flag as
`x-hey-sensitive.bearer`, and `behavior-model.json`'s `redaction` carries it beside each
sensitive member's category; `scripts/generate-behavior-model` fails when the two disagree.
Ported from basecamp-sdk#1234.

Where an SDK prints its own model and request types, a bearer member renders as `[REDACTED]`,
and keeps its value everywhere else: reading it, encoding it for the wire, comparing it.

- **Go.** Each generated type with a bearer member, and the hand-written `hey.Credentials`,
  `oauth.Token`, `oauth.ExchangeRequest` and `oauth.RefreshRequest`, has `Format` and
  `LogValue`: every `fmt` verb (`%#v` names the type) and `log/slog`'s text and JSON
  handlers print `[REDACTED]`, on the value, a pointer, and nested in a slice, struct or map.
  An empty member prints as itself: whether it is set is not the secret. Limits: `fmt` calls
  no `Format` on an unexported field, so a struct of yours holding one of these types in an
  unexported field prints its tokens when the struct itself is formatted (log the value, not
  the struct that holds it); `slog`'s JSON
  handler encodes a slice, map or struct holding one of these types with `encoding/json`,
  which is the wire encoding and keeps the value; and `hey.Accounts().GetInvoiceURL` answers the
  signed URL as a plain `string`, which prints as itself.
- **Rust, Kotlin, Swift.** Every member `openapi.json` marks `x-hey-sensitive`, bearer or not,
  is a `SensitiveString`, which prints `[REDACTED]`
  through `Debug`, `toString`, `description`, `String(reflecting:)` and `dump` wherever it sits,
  and exposes its value only when asked (`expose()`). Swift's has no mirror children, so
  `dump` and a `Mirror` walk cannot read past it.
- **TypeScript.** An operation answers the parsed JSON object, and `console.log` or
  `util.inspect` of a plain object shows every value: redacting one member would take a class
  or a non-enumerable property, changing what the object is to every caller that spreads,
  compares or serializes it.

Each SDK's bearer-rendering test (`go/pkg/hey/redaction_test.go`,
`rust/hey-sdk/tests/bearer_rendering.rs`, `kotlin/sdk/src/jvmTest/.../BearerRenderingTest.kt`,
`swift/Tests/HeyTests/BearerRenderingTests.swift`, `typescript/tests/bearer-rendering.test.ts`)
reads the bearer members from `openapi.json` and fails when they change without the test
changing with them. Where the SDK has hooks or a logger (Go, Rust, Kotlin, Swift) it holds that
none of their arguments carries a bearer value, on success or failure; TypeScript's, which has
neither, holds that the error a refused request becomes drops the fields of HEY's answer it
does not read (a 422 echoing the password it was sent). In every SDK an error keeps the
message and validation reasons HEY wrote, so a value HEY put in its own message would reach
the error.

### A write's redirect is never followed

A redirect is followed only for a read (GET or HEAD). A write's 3xx, on HEY's own origin as on
any other, is its answer: a non-retryable API error carrying its status, with nothing sent to
the `Location` (basecamp-sdk SPEC §13 "Redirect Handling", rule 4; ported from
basecamp-sdk#1217). Followed, a 301, 302 or 303 would read the page it points at as the
write's answer though nothing says the write was made (HEY redirects a shared topic's trash to
a confirmation page), and a 307 or 308 would send the write, and its body, again wherever it
points. A form write still takes its 302 or 303 for its answer, and a convenience that reads
HEY's redirect (Undo Send, a restore, an RSVP) still reads its `Location`. The attachment
upload's PUT to the signed storage URL HEY named is a transfer to storage, not a write to HEY.
Kotlin, Rust, Swift and TypeScript follow no redirect from it: a 3xx is an API error carrying
its status, and the bytes go once. Go's `hey.Client` keeps its hop policy for it (below).
`conformance/tests/write-redirects.json` holds every SDK to the rule for writes.

### Plain HTTP goes only to this machine

The Kotlin, Rust, Swift and TypeScript clients, and Go's `hey.Client`, refuse a base URL, and
every hop, that is not `https`, except to `localhost`, a `.localhost` name or a loopback
address. Go's `hey.Client` and Rust also take plain HTTP to the one origin `AllowPlainHTTP`
names (the config field, or `HEY_ALLOW_PLAIN_HTTP`), and to nowhere else. A
redirect from `https` down to plain `http`, on any hop of a chain, is never followed: a 307 or
308 would resend the body in the clear. TypeScript takes a plain-`http` upload target HEY names
only when its `baseUrl` is plain `http` itself.

### A redirect off HEY's origin carries nothing of HEY's

Once a read's redirect leaves HEY's origin, nothing it sends is signed again, even on a hop that
returns.

- **Go's `hey.Client`** drops `Authorization`, every header the auth strategy set, `Referer`
  and the cookie jar's cookies on the way off the origin, and refuses a `Location` carrying a
  username or password on any origin.
- **Kotlin and Swift** send a hop off the origin only `User-Agent`, `Accept` and, when the hop
  carries a body, `Content-Type` (Kotlin also `Range` and `If-Range` on a download, so a resumed
  one still resumes), and keep to that for the rest of the chain. A `Location`
  carrying a username or password is never followed: the 3xx is the answer, an error naming
  only the origin.
- **Rust** drops `Authorization`, `Cookie` and `Proxy-Authorization` on the way off the origin.
- **TypeScript** follows no redirect itself, and never carries a `Location` holding a username
  or password into an error.

A blob or attachment download follows HEY's redirect to the storage service it signed. In
Kotlin, Rust and Swift that hop goes no further: a redirect from the storage service is an API
error carrying its status, and its `Location` is never asked (ported from basecamp-sdk#809).
Go's `hey.Client` follows onward hops under the rules above.

### What the SDKs read is bounded

- **A failure's body** is read to its first 1 MiB and no further by the Kotlin, Rust, Swift
  and TypeScript clients; the status keeps its mapping. Two exceptions: a
  client configured with a cap below 1 MiB drops a failure's body past that cap in Kotlin, Rust
  and Swift, the status still mapped; and TypeScript's exported OAuth functions (`discover`,
  `exchangeCode`, `refreshToken`) answer a body past 1 MiB, on any status, with
  `response_too_large`, the status on the error's `httpStatus`. Go's `hey.Client` keeps the
  status too, under other bounds: its services read a failure's JSON or HTML body to the
  document cap below, and its raw methods (`Get`, `Post` and the rest) drop one past 1 MiB. An
  error's message from HEY is cut at 500 bytes (Go's `hey.Client`, Rust).
- **The token endpoint's answer** is read to 1 MiB, on any status, by the Kotlin, Swift and
  TypeScript clients (ported from fizzy-sdk#312), and by the OAuth helpers in Go
  (`oauth.Exchanger`, `AuthManager`) and Rust (the `oauth` module). The token operations on the
  Go and Rust clients themselves (`OAuth().CreateToken`, `oauth().create_token`) are read like
  any other: a success to the document cap, a failure as above.
- **A document** is read to a configured cap, 16 MiB by default.

### Waits are bounded

- **A request** is bounded at 30 seconds by default in the Kotlin, Rust, Swift and TypeScript
  clients and Go's `hey.Client`; in TypeScript that bound covers its retries and their waits
  too. Storage transfers are bounded by phase instead: connecting, and a stall in the
  bytes.
- **OAuth.** Go's `oauth.Exchanger` and `oauth.Discoverer` bound each request at 30 seconds
  (`WithExchangerTimeout`, `WithDiscovererTimeout`), and `AuthManager`'s refresh bounds a client
  with no timeout of its own at the same (ported from basecamp-sdk#813). Kotlin's token
  exchange is bounded at 30 seconds whatever the client's own timeout.
- **`Retry-After`.** A 429 or 503 naming a wait of 60 seconds or less is waited out and resent,
  as the route's retry policy allows. A longer one is not slept on or resent: the answer that
  named it comes back at once as its error (`rate_limit` for a 429, `api_error` for a 503), and
  no retry hook is told. A value too long to hold saturates rather than reading as no wait, and
  an HTTP-date rounds up. This is not a cap on how long to wait; it is when to give the answer
  back to the caller instead (ported from basecamp-sdk#1271). `conformance/tests/retry.json`
  holds every SDK to it. Two qualifications: in TypeScript the request's own timeout (30 seconds
  by default) covers the wait, so a `Retry-After` it cannot finish ends in that timeout; and Go's
  `hey.Client` raw methods (`Get`, `Post` and the rest) resend a 503 on their own backoff, as
  before, reading no `Retry-After` from it, where its services and every 429 follow the rule.

### Errors and logs name what failed, not where it went

An error from a transport failure names the origin it was talking to, not the URL: a signed
storage URL's query, or a path, does not reach the error's text (Go's `hey.Client`, Rust).
Each walk `hey.Client` makes of a transport's error, to redact it, to classify it and to find
the debug log's code, visits at most 256 errors, so one that leads back to itself cannot hang
or overflow it (ported from fizzy-sdk#313). Go's generated client's debug log names the operation, the attempt, the
request's origin and the error's type and kind, never the error's text (ported from
basecamp-sdk#1272).
