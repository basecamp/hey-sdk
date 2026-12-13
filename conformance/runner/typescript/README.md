# HEY TypeScript conformance

`make conformance-ts` runs all `conformance/tests/*.json` against a real loopback HTTP
server through generated `HeyClient` methods. Install once with `make ts-install`.
The private runner manifest delegates to the SDK's single frozen toolchain; it has
no separate runtime dependencies. `make conformance-mvp` aggregates Go, Rust and TypeScript.

Current coverage is **328 applicable, 22 explicitly not applicable, 350 total**. The exact
Current coverage is **344 applicable, 25 explicitly not applicable, 369 total**. The exact
file/name/operation/reason exclusions are in `not-applicable.json`: those for
`form-success.json` cover the hand-written form conveniences of Go, Rust, Kotlin and Swift
(the calendar occurrence update among them), which have no modeled operation to run; three cover Go's
unmodeled `UpdateCalendarEvent` form convenience, one covers the handwritten view that
Go, Rust, Kotlin and Swift reduce the modeled `GetWorkflowStage` JSON to, and twelve cover
redirects, since the TypeScript client follows none: a write's redirect hop refused 401, the
path case for `UndoTopicSend`, which HEY answers with a 303 the other generated clients
follow, the two cases for the hand-written Undo Send that reads the entry out of that 303, and
the one for the hand-written restore that takes its redirect to the entry's thread as the
restore, the two for the hand-written RSVP that takes its redirect to the event, or to the
calendar when a decline deleted it, as the reply (`calendarEventReplied` reads it out of the
error's `location`), the three for the hand-written calendar file import, reply and sync
that take HEY's redirect to the calendar's weeks or to the calendar file as the answer
(`icalFileImported` and `entryIcalEventAnswered` read it out of the error's `location`), and the two for the hand-written SendDraft and send that take HEY's redirect to a post
it published on HEY World as the send (`publishedToWorld` reads it out of the error's `location`). The TypeScript client reports such a redirect as an error with its status and its
`location`; `typescript/tests/client.test.ts` holds that. The TypeScript
operation returns the stage as HEY answers it, typed by the model.
New unknown operations/assertions/config keys, missing or duplicate fixtures, and
stale/duplicate exclusions fail. No API token is needed or read from the environment.

The fixtures use language-neutral arguments. The harness adapts their flattened body
fields to modeled request envelopes, as the Go runner does. Draft convenience aliases
invoke generated CreateMessage/UpdateMessage/CreateReply with real draft/status/sender
payloads; Go-layer `.json` representation fixtures use the SDK's `format: 'json'` option.
Every substantive wire, error, timing, body and pagination assertion is evaluated.
The SDK unit suite separately covers every modeled operation (including operations
without a shared fixture), multipage behavior, OAuth, account selection and uploads.
