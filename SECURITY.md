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
upload's PUT to the signed storage URL HEY named keeps its hop policy (Go, Kotlin, Swift): it
is a transfer to storage, not a write to HEY. TypeScript already followed no redirect.
`conformance/tests/write-redirects.json` holds every SDK to it.
