# Migrating

Breaking changes to the SDKs' public surface, by release, with what to change. Wire behavior
is not versioned here; the conformance fixtures under `conformance/tests/` hold that.

## Every SDK: 0.44.0

Read-your-writes tokens and idempotency keys
([docs/write-consistency.md](docs/write-consistency.md)) are a breaking change. Most calls
compile unchanged, and since HEY honours no `Idempotency-Key` yet, no create is resent, but
what a create's failure says changes, and Kotlin's `RequestOptions` changes shape:

- **A create's network error is no longer retryable once the create has gone out.** Every
  non-idempotent POST of a modelled operation now carries an `Idempotency-Key`, and an error
  it fails with carries that key. In every SDK a network error that ends such a call after
  its first request went out (a lost response, or a later attempt's signing or credential
  refresh failing) keeps its type and code but says not retryable, since a blind resend of a
  create duplicates it on a server that does not honour keys. A failure before anything went
  out is as retryable as before. Code
  that resent a create because its network error said retryable resends it under the key that
  error carries (`IdempotencyKey`, `idempotencyKey`, `idempotency_key()`), or not at all.
  Swift's `HeyError.network` keeps its shape and carries no key: pass your own
  (`RequestOptions(idempotencyKey:)`) and resend under it.
- **Kotlin: `RequestOptions` gains `freshness` and `idempotencyKey`.** Calls compile unchanged,
  but the data class's constructor and `copy` have new JVM signatures, so a library compiled
  against 0.43.0 is recompiled.

### Rust, Kotlin and Swift: an edit's empty string clears the field

The update conveniences that read `""` as "leave it alone" (#415) now take an optional string:
`None`, `null` or `nil` leaves the field off the wire, and `""` is sent, which HEY stores as the
cleared value. An empty collection name and an empty snippet name are still left off. Creates
are unchanged.

- **Rust:** `update_snippet` takes `name: Option<&str>, content: Option<&str>` and
  `update_sticky` takes `body: Option<&str>`; pass `Some(..)` where you passed a string, and
  `None` where you passed `""` to leave it. `UpdateCollectionParams`'s `summary: Some(String::new())`
  now clears the summary rather than leaving it.
- **Kotlin:** `SnippetsService.update`, `StickiesService.updateSticky` and
  `WorldService.updatePost` take nullable strings defaulting to `null`, and an edit's
  collection `summary = ""` now clears it. A call that passed `""` to leave a field passes
  `null` or leaves the argument out. The JVM signatures are unchanged (a nullable `String` is
  the same type there), so a library compiled against 0.43.0 still links, and its `""` now
  clears the field: find those calls whether or not you recompile.
- **Swift:** `update(snippetId:name:content:)`, `updateSticky(stickyId:body:size:)` and
  `updatePost(token:subject:content:)` take `String?` defaulting to `nil`, and an edit's
  collection `summary: ""` now clears it. A call that passed `""` to leave a field passes `nil`
  or leaves the argument out.

## Swift and Kotlin: 0.43.0

Every existing call compiles unchanged; an unapplied method reference may not. `cargo
semver-checks` against v0.42.0 finds nothing in Rust, and Go and TypeScript only gain.

### Swift

- **Every generated method except a download takes a trailing `requestOptions: RequestOptions = RequestOptions()`** (#413): an unapplied reference, such as `client.boxes.list` passed as a closure, now has that extra parameter; wrap it in a closure that calls the method, `{ try await client.boxes.list() }`. A library built against 0.42.0 is rebuilt against 0.43.0, since the symbols changed.

### Kotlin

- **Every generated method except a download takes a trailing `requestOptions: RequestOptions = RequestOptions.Default`** (#413): a call compiles unchanged, but a callable reference stored without an expected type, such as `val listBoxes = client.boxes::list`, now takes that parameter, so a later `listBoxes()` stops compiling; use a lambda that calls the method, `val listBoxes: suspend () -> Page<ListBoxesResponseContent> = { client.boxes.list() }`. The JVM signatures changed too, so a library compiled against 0.42.0 is recompiled against 0.43.0.

## Every SDK: 0.42.0

Each line names a break and what to change. Every call these signatures now refuse already
failed against HEY: a recordings read without its window got a 400, and a day without a
journal entry failed to decode.

### Rust

- **`Journal::get_entry` returns `Option<GetJournalEntryResponseContent>`** (#394): HEY's 204 for a day without an entry is `None`; match on it, or keep using `journal().entry(day)`.
- **`Calendars::get_recordings(calendar_id, starts_on, ends_on, &params)`** (#394): the window is required and positional, and `GetCalendarRecordingsParams` keeps only `page`; move `starts_on`/`ends_on` out of the params into the call.
- **`Recording.id`, `Attendance.id` and `Reminder.id` are `Option<i64>`, and `CalendarPeriod.recordings` is an `Option`** (#389): HEY sends `null` for an occurrence it worked out and leaves `recordings` out of an empty day; read them with `if let Some(..)` or `.unwrap_or_default()`.
- **`DraftContent` gains `mark_done`, `pop` and `bubble_up_on`; `ReplyContent` and `MessageContent` gain `bubble_up_on`** (#395, #396): a struct literal without `..Default::default()` stops compiling; add it, or set the new fields.
- **`MessageEntryPayload` gains `scheduled_bubble_up` and `scheduled_bubble_up_on`** (#395): same remedy, `..Default::default()` in a literal.
- **`Route` gains `download: Option<&'static str>`** (#397): a hand-written `Route` for `Client::operation` sets `download: None`.
- **`ResourceKind` gains `ContactImport` and `ScreenedOutTopics`, shifting the implicit discriminants after them** (#396, #399): match on the variants, never `as` a number.
- **The response cache drops a held entry when a cacheable read answers empty, or without an `ETag`** (#394): a later 304 can no longer hand back a body HEY has since replaced; nothing to change, but expect a full read where one used to come from the cache.

### Go

- **`Recording.Id`, `Attendance.Id` and `Reminder.Id` are `*int64`, and `Recording` and `Reminder`'s `CreatedAt` and `UpdatedAt` are `*time.Time`** (#389): dereference after a nil check.
- **`GetCalendarRecordingsParams.StartsOn` and `EndsOn` are `string`, and `Calendars().GetRecordings` refuses nil params or an empty bound as a usage error** (#394): always pass both dates.

### Kotlin and Swift

- **`journal.getEntry(day)` returns a nullable (Kotlin) or optional (Swift) result** (#394): handle `null`/`nil` as a day without an entry.
- **`calendars.getRecordings(calendarId, startsOn, endsOn, options)` takes the window positionally, and `GetCalendarRecordingsOptions` keeps only `page`** (#394): move the dates out of the options.
- **`Recording.id`, `Attendance.id` and `Reminder.id` are optional, and so is `CalendarPeriod.recordings`** (#389): unwrap them.
- **`BillingSubscription` gains a required `duration: BillingDuration`, the constructor's (Kotlin) or memberwise initializer's (Swift) member with no default** (#389): a `BillingSubscription` built in code, a test fixture say, passes `duration`; decoding is unaffected, since HEY always sends it.

### TypeScript

- **`getCalendarRecordings` requires `query.starts_on` and `query.ends_on`** (#394): pass both; a call without them is now a type error.
- **`BillingSubscription` has a required `duration`** (#389): an object literal typed as one, a test fixture say, sets it.
- **`Recording.id`, `Attendance.id` and `Reminder.id` may be absent or `null`, `Recording` and `Reminder`'s `created_at` and `updated_at` may be `null`, and `CalendarPeriod.recordings` may be absent** (#389): narrow before use.

## Every SDK: 0.41.0

### HEY World posts are read and written through HEY's JSON API

Editing and deleting a World post are now generated operations answered with JSON (`200` with
the post for an edit, `204` for a delete), not browser forms whose redirect was read as success.
A `3xx` from either is an error carrying its status. The SDKs also gain the reads (`ListWorldLists`,
`GetWorldList`, paged, with the list's pinned posts, `GetWorldPost` and `GetWorldPostEdit`) and
pinning (`CreateWorldPostPin`, `DeleteWorldPostPin`). Publishing is unchanged: it still sends a
message to `world@hey.com` and reads the token from HEY's redirect to the post.

**What breaks:**

- **Rust.** `world().update_post` and `world().delete_post` are the generated operations:
  `update_post(token, &UpdateWorldPostRequestContent)` returns the saved post, and
  `delete_post(token)` is called as before.
- **Kotlin.** The `world` accessor moved from `com.basecamp.hey.services.world` to
  `com.basecamp.hey.generated.world`, so the import changes. `deletePost` is the generated call,
  whose parameter is `postToken`: a call naming its argument, `deletePost(token = ...)`, becomes
  `deletePost(postToken = ...)`.
- **TypeScript.** `UpdateWorldPost` and `DeleteWorldPost` are new operations.

Go's `World().Update` and `World().Delete`, Kotlin's `updatePost(token, subject, content)`, and
Swift's `updatePost(token:subject:content:)` and `deletePost(token:)` keep their signatures.

### A refusal for want of sudo is `sudo_required` in every SDK

A 403 whose JSON body's `error` is `"sudo_required"` (reading billing and closing an account, out
of sudo; an invoice is the owner's without it) now has the error code `sudo_required` in every
SDK, as it already had in Go. The remedy differs from a refusal's: ask the person for their
password, call `CreateSudoSession`, and make the call again. Any other 403 keeps `forbidden`.
Neither is retried, both carry exit code 4 where the SDK has one (every SDK but TypeScript), and
an `error_description` HEY sends with it reaches the message as it does for other statuses. The
sudo operations are new since 0.40.0, so no released caller saw `forbidden` for this case.

**What breaks:**

- **Rust.** `ErrorCode` gains `SudoRequired` (`as_str()` is `"sudo_required"`). A `match` on
  `ErrorCode::Forbidden` no longer sees these refusals; match `SudoRequired` too where both
  mean the same to you. A non-`GET` one no longer reads "Access denied: insufficient scope".
- **TypeScript.** `ErrorCode` gains `"sudo_required"`, and its hint names `createSudoSession`
  rather than re-authenticating.
- **Kotlin.** `HeyException.SudoRequired` keeps its class and is still a `Forbidden`, but its
  `code` is `CODE_SUDO_REQUIRED` (`"sudo_required"`), not `CODE_FORBIDDEN`. Code that compares
  `code` with `CODE_FORBIDDEN` to catch every 403 should check `is HeyException.Forbidden`.
- **Swift.** It is still `HeyError.forbidden`, so a `switch` is unchanged, but its `code` is
  `HeyError.codeSudoRequired` and `isSudoRequired` is true. `ErrorDetail` gains `sudoRequired`.
- **Go.** The code is unchanged. An `error_description` HEY sends with it is now the
  `Message`, as for any other status, and its `error` the `OAuthCode`.

### A write's redirect is never followed

A redirect is followed only for a read. A write (any method but GET or HEAD) answered with a
3xx, on HEY's origin or any other, now fails with an API error carrying the redirect's status,
not retried, with nothing sent to the `Location`. Before, Go, Rust, Kotlin and Swift followed
it: a 301, 302 or 303 became a GET whose 200 read as the write's success (in Rust, Kotlin and
Swift a 301 or 302 kept a PUT or DELETE and sent it again), and a 307 or 308 sent the write
and its body again. See
SECURITY.md "A write's redirect is never followed". TypeScript already followed none.

**What breaks:**

- **The generated Undo Send** (`UndoTopicSend` / `undoSend` / `undo_send`) now fails with
  status 303 when the undo went through, where it used to answer the draft HEY redirected to.
  Use the convenience (`Topics().UndoSend` in Go, `undo_topic_send` in Rust, `undoTopicSend` in
  Kotlin and Swift), which answers the entry, or take the 303 as success.
- **`TrashTopic` without `confirm_destroy`** on a shared topic fails with the redirect's
  status rather than answering the confirmation page as success. Nothing was trashed either way.
- **The trash convenience** (`Topics().Trash` in Go, `trash_topic` in Rust, `trashTopic` in Kotlin
  and Swift) fails with the redirect's status on any redirect but the shared-topic confirmation,
  which is still a usage error. Rust, Kotlin and Swift read such a redirect as the trashing going
  through, but HEY answers a trashing with 204.
- Any other generated write HEY answers with a redirect fails the same way. Form writes and the
  conveniences that read HEY's redirect (a restore, an RSVP, a send kept as a draft) are
  unchanged, as is the attachment upload's PUT to storage.

### Bearer values print as `[REDACTED]`

The spec marks the OAuth codes and tokens, the sudo password and an invoice's signed URL as
bearer members (`x-hey-sensitive.bearer`, and `behavior-model.json` now carries a `redaction`
section). In Go, the generated types that hold one (`CreateTokenRequestContent`,
`CreateSudoSessionRequestContent`, `OAuthToken`, `RevokeTokenRequestContent`,
`GetAccountInvoiceResponseContent`) and `hey.Credentials`, `oauth.Token`,
`oauth.ExchangeRequest` and `oauth.RefreshRequest` gain `Format` and `LogValue`, so `fmt` and
`log/slog` print those members as `[REDACTED]`; read the field to get the value. In Swift,
`SensitiveString` has no mirror children, so `dump` and `Mirror` no longer reach its value;
call `expose()`. Rust and Kotlin already printed these members redacted.

### Snippets, collections and clips are written through HEY's JSON API

Creating, editing and deleting a snippet, creating a collection, filing a thread into a
collection or taking it back out, and creating or deleting a clip are now generated operations
answered with JSON (`201` with the record for a create, `204` otherwise). They are no longer
browser forms whose redirect or Turbo Stream was read as success. A `3xx` from any of them is an
error carrying its status.

**What breaks:**

- **Creating.** A create returns the new record. In Go, `Snippets().Create`,
  `Collections().Create` and `Clips().Create` return `(*generated.Snippet, error)`,
  `(*generated.Collection, error)` and `(*generated.Clip, error)`. In Kotlin and Swift, `create`
  returns the `Snippet`, `Collection` (Swift: `HeyCollection`) or `Clip`; Swift's are
  `@discardableResult`.
- **Rust.** The generated `create` and `update` on `snippets()`, `create` on `collections()`
  and `create` on `clips()` take the request body. The conveniences that took plain arguments
  are `create_snippet(name, content)`, `update_snippet(id, name, content)`,
  `create_collection(&CreateCollectionParams)` and `create_clip(entry_id, content)`, and they
  return the record where the call makes one. `snippets().delete(id)` and `clips().delete(id)`
  are called as before. `add_topic` and `remove_topic` keep their names and call the generated
  `create_topic_collecting` and `delete_topic_collecting`.
- **TypeScript.** `CreateSnippet`, `UpdateSnippet`, `DeleteSnippet`, `CreateCollection`,
  `CreateTopicCollecting`, `DeleteTopicCollecting`, `CreateClip` and `DeleteClip` are new
  operations.

## Every SDK: 0.40.0

### Workflows are written through HEY's JSON API

Every workflow write is now a generated operation answered with JSON (`201` with the record for
a create, `204` otherwise), not a browser form whose redirect was read as success. A `3xx` from
any of them is an error carrying its status. The SDKs also gain `ListWorkflows`,
`ListTopicWorkflows` (a thread's workflows, each with its stage), `MoveWorkflowStage`,
`ClearWorkflowStage` and `RepositionWorkflowStaging` (a thread to a position on a stage).

**What breaks:**

- **Listing.** The list comes from `GET /workflows`, not the account autocomplete. Go's
  `Workflows().List(ctx, accountID)` returns `[]generated.Workflow` (an `accountID` of zero lists
  every account's); Kotlin's `list(accountId)` and Swift's `list(accountId:)` return `Workflow`
  and take null/nil for every account. `WorkflowSummary` and its `account_name` are gone in
  Kotlin, Rust and Swift; a workflow carries `account_id` instead. Rust's `list()` is the
  generated call, with no account argument.
- **Creating.** Go's `Create` returns `(*generated.Workflow, error)`, Kotlin's and Swift's
  `create` return the `Workflow`. Go's `CreateStage(ctx, workflowID, name)` takes a name (empty
  for Untitled) and returns the stage; Kotlin's and Swift's `createStage` take an optional name
  and return it.
- **Staging a thread.** `StageTopic` / `stageTopic` is one request now. In Go, a `stageID` of
  zero puts the thread in the first stage; in Kotlin and Swift the stage is optional.
- **Rust.** The hand-written `create`, `update`, `delete`, `create_stage`, `update_stage`,
  `delete_stage`, `stage_topic`, `move_topic_to_stage` and `unstage_topic` are gone; call the
  generated `create`, `update`, `delete`, `create_stage`, `update_stage`, `delete_stage`,
  `create_staging`, `move_staging` and `delete_staging` with their request bodies.

## TypeScript: the first release after 0.38.0

### The attachment upload goes around the client's `fetch`

`uploadBytes` no longer sends its PUT to the signed storage URL through the `fetch` the
client was given (or `globalThis.fetch`). It goes on the SDK's own `node:http`/`node:https`
transport, which sees the send progress its stall bounds need, and the client's `timeoutMs`
no longer bounds it: a transfer that stops moving before storage answers fails as a retryable
`network` `HeyError` naming the phase, not as a `TimeoutError`, and once the status has come
a stall in the answer's body no longer fails it. Pass a `signal` for a deadline on the whole upload. When a proxy is in play (any of `HTTP_PROXY`,
`HTTPS_PROXY`, `http_proxy`, `https_proxy` or `NODE_USE_ENV_PROXY` present in the
environment, even empty, or a `proxyEnv` on Node's global agents), the PUT still goes on the
client's `fetch`, without `timeoutMs`. API requests are unchanged.

**What breaks:** a `fetch` handed to the client to stub or observe requests no longer sees the
upload when no proxy is configured, and a test that answered the storage PUT through it now
sends it to the real network.

## Rust: the first release after 0.37.0

### `Config` gains `allow_plain_http`

A `Config` written literally adds the field, or ends with `..Default::default()`:

```rust
// before
Config { base_url, oauth_client_id, cache_dir, cache_enabled }

// after
Config { base_url, oauth_client_id, cache_dir, cache_enabled, allow_plain_http: false }
```

`false` keeps the client as it was: plain HTTP only on this machine. `true` lets credentials go
to a plain-HTTP base URL off it, and to its origin alone.

## Go: the first release after 0.37.0

### Clearance and time-format types are the generated ones

`Contacts().Screen` and `Clearances().Screen`, `ScreenMany` and `Rescreen` take a
`generated.ClearanceStatus`, not a `string`, and `hey.ClearanceApproved` and
`hey.ClearanceDenied` are `generated.ClearanceStatus` constants. `hey.TimeFormat` is an alias
of `generated.TimeFormat`, and its constants are the generated ones.

**What breaks:** a `string` variable passed as a status no longer compiles; convert it,
`generated.ClearanceStatus(s)`. The two constants were untyped strings, so one assigned to or
passed as a `string` needs `string(hey.ClearanceApproved)`. String literals passed as a status
compile as before.

### `NewClient` panics with a usage error

`NewClient` checks its base URL with the new `Config.Validate()` and panics with the
`*hey.Error` it returns, a usage error, for a base URL that is not `http` or `https`
(`ftp://localhost` included), names no host (`https://:443`), or is plain HTTP off this
machine without `AllowPlainHTTP`. Before, a base URL on this machine was not checked at all
(`ftp://localhost` got through), an `https` one with no host name got through too, and the
panic for the rest was a `string`.

**What breaks:** a `recover` that expected a `string` gets a `*hey.Error`. Call `Validate()` on a base URL taken from a user before building the client.

## Go, Kotlin, Swift and Rust: the first release after 0.37.0

### No redirect from https down to http

No SDK follows a redirect from an `https` URL to an `http` one any longer, on any hop of the
chain and to any host, this machine's included: it would have resent the request, and a 307 or
308's body, in the clear. The 3xx is the answer, an API error carrying its status that is not
retried. Before, Go followed one anywhere, and Kotlin, Swift and Rust followed one to
`localhost` (Rust also to a plain-HTTP base URL's own origin) and refused any other with a
usage error. TypeScript follows no redirect.

**What breaks:** nothing HEY sends. A proxy or test server in front of an `https` base URL
that redirects to `http` now fails with the redirect's status; point the client at the final
URL instead.

### Go: a caller's transport stays on HEY

A transport set with `WithTransport`, or carried by a `WithHTTPClient` client, no longer
carries a hop off the origin a request started on, since a transport that adds credentials
of its own (an oauth2 transport, say) would add them beneath the SDK's strip. An API
redirect to another origin is refused, the 3xx the answer. The storage hops of
`DownloadBlob` and `GetBlob`, an attachment upload's PUT, and a hop off the origin of an
absolute URL passed to a raw method go out on a transport the SDK builds, with no
credentials, no `Referer` and no cookie from a Jar, and their answers set no cookie in it.
A redirect whose `Location` carries a userinfo (`https://user:pass@…`) is refused for
every client.

**What breaks:** storage traffic no longer goes through the caller's transport. A transport
that set custom root certificates, a client certificate or a proxy of its own no longer
applies to it, so storage behind a private CA fails its TLS handshake, and a test double
handed in with `WithTransport` no longer answers the storage hop, which goes to the real
network. The SDK's transport honours `HTTPS_PROXY` and the system's roots. A redirect from
HEY to another origin under a caller's transport, which HEY does not send for API reads,
now fails with its status.

## Every SDK: a send HEY keeps as a draft, the first release after 0.37.0

HEY keeps a send it will not deliver (the account at its sending limit, nobody it could
deliver to, a delivery it could not queue) as a draft, and answers with a 302 or 303 to that
draft: its editor, `/messages/{id}/edit`, or its thread with the draft expanded,
`/topics/{id}?expanded_draft={id}` (`/collections/{id}?expanded_draft={id}` on a collection's
comment thread). Go, Kotlin, Swift and Rust followed that redirect and read
the page as the sent message. The send conveniences now follow no redirect from a send but HEY
World's post: any other is an API error carrying the redirect's status, and the error names
the draft HEY kept. TypeScript follows no redirect, so its sends already failed with the
redirect's `HeyError`; it gains a reader for the draft.

| SDK | Sends | The kept draft |
|---|---|---|
| Go | `Messages().Send` (and `Create`), `Entries().CreateReply`, `Messages().SendDraft` | `(*hey.Error).KeptDraftID`, `int64`, zero for none |
| Rust | `messages().send`, `entries().reply`, `messages().send_draft` | `Error::kept_draft_id()`, `Option<i64>` |
| Kotlin | `messages.send`, `entries.reply`, `messages.sendDraft` | `HeyException.Api.keptDraftId`, `Long?` |
| Swift | `messages.send`, `entries.reply`, `messages.sendDraft` | `HeyError.keptDraftId` (and `ErrorDetail.keptDraftId`), `Int?` |
| TypeScript | `createMessage`, `createReply`, `updateMessage` | `keptDraftId(error.location)`, `number \| bigint \| undefined` |

Only those Locations name a draft. A send's redirect anywhere else, such as the thread of
a message sent and since trashed, is the same error naming none, and so is a 307 or 308.

**What breaks:** a send HEY kept as a draft no longer answers as sent. Catch the error and send
the draft it names later (`SendDraft` and its counterparts) rather than sending the message
again, which makes a second draft.

## Every SDK: a write HEY turned away is an error, the first release after 0.37.0

HEY answers a write it turned away the way it answers one it made: with a redirect to the page
a browser would show next. Go, Rust, Kotlin and Swift followed some of those redirects and took
others as done without asking where they led, so a write that never happened answered as done. Each hand-written convenience
below now takes only its own success answer as success. Any other redirect (a 301, 307 or 308 included), or an
answer of the wrong kind, is an API error carrying HEY's status and request id, not retried and
not followed. The sends are in the section above; a new message or a sent draft that HEY
answers with its redirect to a published HEY World post (`/world/posts/{token}`) is a publish,
and answers an empty `SentMessage`, with no ids.

- **Restore and spam.** Of the redirects HEY answers a restore with, only the one to the
  entry's thread is a restore: Go `Entries().Restore`, which took any 302 or 303, returns nil
  for that one alone, and the new Rust
  `entries().restore_entry`, Kotlin `entries.restoreEntry` and Swift
  `entries.restoreEntry(entryId:)` answer the thread's id. A redirect to the draft's editor
  (HEY could not send a message Undo Send held, and restored nothing) or to the account's
  family-reactivation page is the error. A spam mark (Go `Entries().MarkSpam`) takes HEY's
  2xx and refuses any redirect.
- **Draft saves.** `UpdateDraft` (Go `Messages().UpdateDraft`, Rust `update_draft`, Kotlin
  and Swift `updateDraft`) and the draft creates (Go `Messages().CreateDraft` and
  `Entries().CreateReplyDraft`, Rust `create_draft` and `reply_draft`, Kotlin and Swift
  `createDraft` and `replyDraft`) take any 3xx as no save. A create succeeds on HEY's 204
  with its `Location`.
- **Topic rename.** Go `Topics().Rename` of a topic merged into another no longer follows HEY's
  redirect to the surviving topic: the error carries that 303 rather than the status of the
  page it led to. The topic was not renamed.
- **HEY World's subscriber import.** Go `World().ImportSubscribers`, Rust
  `import_subscribers`, Kotlin and Swift `importSubscribers` succeed only on HEY's redirect
  to `/world/lists/{list}/imports/{id}`, which acknowledges an import HEY then runs in the
  background. A file HEY refuses, sent back to the upload form, is the error.
- **The other form conveniences**: bulk-reply undo send, calendar events, extenzions, clips,
  collections and collecting, snippets, HEY World posts, publications, workflows with their
  stages and stagings, and time-track categories. Each declares its success, a 2xx document
  or a 302 or 303 to its own destination (with the request's own ids where the destination
  carries them), and its doc names it. HEY's account guards answer a write from an inactive,
  closed, suspended or pending-setup account, or one awaiting family reactivation, before the
  action runs, with a redirect to an account page (or, for some guards, a 404 to a `.json`
  write); most conveniences read the redirect as success, and it is now the error. So is
  bulk-reply undo send's redirect to `/`, after the replies went out.
- **Calendar events and extenzions** no longer fall back on an older HEY's redirect, from which
  the calendar event read its id and the extenzion answered none. A calendar event create or
  update that answers a recording, answered with a 2xx that holds none (an empty body, a JSON
  `null`, or one that will not decode), is an error. An empty extenzion answer is still none.

The raw form calls (Go `PostForm`, `PatchForm`, `PutForm`, `DeleteForm` and
`PostMultipart`; Rust `Client::form` with `send_form`; Kotlin and Swift `client.form` with
`sendForm`) still hand back any 302 or 303. Check its `Location` against the write's own
destination, since an account guard answers with a 303 too.

The generated `RestoreEntry`, `MarkEntrySpam`, `UpdateMessage`, `CreateMessage`,
`CreateReply` and `RenameTopic` follow no redirect in any SDK, HEY World's redirect to a
published post included. Rust, Kotlin and Swift answer the 3xx as an API error carrying its
status, and Go's generated client answers it as the 3xx response, as it answers every
non-2xx. HEY answers every restore with a redirect, so a generated restore in Rust, Kotlin or
Swift now fails even when HEY restored the entry: call `restore_entry` or `restoreEntry`
instead. TypeScript already followed no redirect, so a restore or a HEY World publish there
already arrived as a `HeyError`; that error gains `location`, set for a 302 or 303 on the
API's own origin, and `restoredTopicId`, `publishedToWorld` and `keptDraftId` read it.

**What breaks:** a write HEY turned away no longer answers as done. Catch the API error and
read what HEY holds before sending the write again. An account guard's redirect means the
action never ran, but another answer may leave it made, as a 2xx the SDK could not read (a
calendar event with no recording) may, or leave a draft, as a refused send does (above). Code that called one
of the generated operations above and read the page its redirect led to gets the redirect
instead: call the conveniences, which tell HEY World's post and a restore's thread from a
refusal, or read the `Location` of Go's 3xx response or of TypeScript's `error.location`.

## Every SDK: typed dates and open enums, the first release after 0.37.0

The spec now says which members are dates and which strings are drawn from a set HEY
enumerates, and every SDK types them from that alone; none guesses a date from an `_at` or
`_on` name any more. Six sets are declared, each from the haystack model that enumerates it:

| Enum | Members | Known values |
|---|---|---|
| `AccountStatus` | `Account.status` | active, inactive, canceled, purged |
| `AccountPurpose` | `Account.purpose` | home, work, domains |
| `ClearanceStatus` | `Clearance.status` | pending, approved, denied, unexamined, punting |
| `CalendarKind` | `Calendar.kind` | normal, maybe |
| `AttendanceStatus` | `Attendance.status`, `Recording.attendance_status` | needs_action, accepted, declined, tentative, delegated |
| `TimeFormat` | `Identity.time_format`, `TimeFormatPreference.time_format` | twelve_hour, twenty_four_hour |

Every one is open: a value HEY adds later decodes, keeps the string HEY sent, and is sent
back unchanged. Match with a default arm. `Account.trial_ends_on` and the calendar to-do's
`starts_at` (`CalendarTodoPayload`, `CalendarTodoChanges`) are dates (`YYYY-MM-DD`); the
to-do's `starts_at` was typed as an instant, by its name, in Go's and Rust's models.

### Go

- The members above are named string types (`generated.AccountStatus`, …) with
  `<Type><Value>` constants (`generated.AccountStatusActive`) and `Valid()`, which is false
  for a value this SDK does not know. Assigning a string literal still compiles; a `string`
  variable needs a conversion (`generated.AccountStatus(s)`), and reading one as a string
  needs `string(v)`.
- `CalendarTodoPayload.StartsAt` and `CalendarTodoChanges.StartsAt` are `*types.Date`, not
  `*time.Time`. `hey.CalendarTodosService` still takes the day as a `YYYY-MM-DD` string.

### Rust

- The members above are `#[non_exhaustive]` enums with `Unknown(String)`:
  `Option<AccountStatus>`, `Option<AccountPurpose>`, `Option<CalendarKind>`,
  `Option<models::ClearanceStatus>`, `Option<AttendanceStatus>`, `Option<models::TimeFormat>`
  (`TimeFormatPreference.time_format` is `models::TimeFormat`). They were `String`s.
- Compare against a variant: `clearance.status == Some(models::ClearanceStatus::Approved)`
  replaces `status.as_deref() == Some("approved")`. `.as_str()` is the wire spelling,
  `.is_known()` tells a declared value from `Unknown`, `X::from("value")` builds one. A
  required enum HEY sends as `null` reads as `Unknown("")`.
- `services::TimeFormat` and `services::ClearanceStatus`, the closed enums
  `set_time_format` and `screen` take, are unchanged and distinct from the `models` ones.
- `CalendarTodoPayload.starts_at` and `CalendarTodoChanges.starts_at` are `Option<Date>`,
  not `Option<DateTime>`.

### TypeScript

- The members above are the new types `AccountStatus`, `AccountPurpose`,
  `AttendanceStatus`, `CalendarKind`, `ClearanceStatus` and `TimeFormat`: the known values'
  union widened with `(string & {})`, so existing code compiles. Each name is also exported
  from the package root as an `as const` object of the known values
  (`TimeFormat.TwentyFourHour`); a type of your own by one of these names may now clash with
  a `*` import.
- An unknown value is the string HEY sent. Dates and timestamps stay strings; their JSDoc
  names the declared format.

### Kotlin

- The members above are final classes, not `String`s: compare with the constants
  (`AccountStatus.ACTIVE`) or `when` with an `else`; `.value` is the raw string and
  `.isKnown` is false for a value this SDK does not know; `AccountStatus("x")` builds one.
- Every `format: date-time` member (`createdAt`, `updatedAt`, `startsAt`, …) is a
  `kotlin.time.Instant`, not a `String`, written back in UTC. `TimeTrackRequestContent`
  takes `Instant`s.
- `Account.trialEndsOn` and the to-do's `startsAt` are `com.basecamp.hey.CalendarDate`
  (`CalendarDate.parse("2024-02-29")`, `toJavaLocalDate()` on the JVM).
  `CalendarTodosService` still takes the day as a string and refuses a malformed one as a
  usage error before sending.
- A malformed date or instant in a response is a non-retryable `HeyException.Api`.
- The hand-written `services.TimeFormat` and `services.ClearanceStatus` stay; a file that
  imports both packages aliases one.

### Swift

- Every `format: date-time` member is a Foundation `Date`, not a `String`, and every
  `format: date` member a `CalendarDate` (`CalendarDate("2024-02-29")`, `.description`).
  Models code their own instants, so a decoder's `dateDecodingStrategy` has no effect on
  them; they are written `…T…:…:….sssZ`.
- The members above are `RawRepresentable` structs with `static let` constants
  (`.active`, `.twentyFourHour`), `allKnown`, `isKnown` and `isUnknown`; `rawValue` is the
  string HEY sent. Give every `switch` a `default`.
- `TimeFormat` and `ClearanceStatus` are no longer Swift `enum`s: they are the generated
  structs, extended with what the hand-written enums had. `CaseIterable` and exhaustive
  switches stop compiling; use `allKnown`, and `ClearanceStatus.decisions` for the two
  screening choices. Screening with a status other than `.approved` or `.denied` throws a
  usage error before sending, and `identity.setTimeFormat` answers an unknown stored format
  instead of throwing.

## Rust: the first release after 0.35.1

### Dates and times are jiff's, not chrono's

chrono's maintainer has wound it down, and RustSec now lists it as unmaintained
(RUSTSEC-2026-0543, recommending jiff or time). The crate moves to [jiff](https://docs.rs/jiff/1)
1.x, whose 1.0 commits to a stable public API, and re-exports it as `hey_sdk::jiff`. The wire
format does not change: instants still read RFC 3339 with any offset and write it in UTC with
`Z`, and dates are still `YYYY-MM-DD`.

| Was | Now |
|---|---|
| `DateTime` = `chrono::DateTime<Utc>` | `DateTime` = `jiff::Timestamp` |
| `Date(pub chrono::NaiveDate)`, `From<NaiveDate>` | `Date(pub jiff::civil::Date)`, `From<jiff::civil::Date>` |
| `<Date as FromStr>::Err` = `chrono::ParseError` | `jiff::Error` |
| `Date::from_datetime_in<Tz: chrono::TimeZone>(&moment, &zone)` | `Date::from_datetime_in(&moment, &jiff::tz::TimeZone)` |
| `Date::at_midnight_utc() -> DateTime` | `-> Option<DateTime>`, `None` only for -9999-01-01, -9999-01-02 and 9999-12-31 |
| `Date::weekday() -> chrono::Weekday` | `-> jiff::civil::Weekday` |
| `Identity::set_first_week_day(chrono::Weekday) -> chrono::Weekday` | `jiff::civil::Weekday` both ways |
| `Token::expires_at: Option<DateTime<Utc>>` | `Option<jiff::Timestamp>` |

- `Utc::now()` is `jiff::Timestamp::now()`; `moment + TimeDelta::seconds(n)` is
  `moment.checked_add(jiff::SignedDuration::from_secs(n))`; `later - earlier` is a
  `jiff::SignedDuration`.
- jiff's weekdays are spelled out: `Weekday::Mon` is `Weekday::Monday`, and so on. jiff's
  `Weekday` has no `Display` or `FromStr`; match on it, or use `to_sunday_zero_offset()`.
- A zone for `from_datetime_in` is `jiff::tz::TimeZone::get("America/Chicago")?`,
  `TimeZone::system()`, or a fixed offset, `TimeZone::fixed(jiff::tz::offset(9))`.
  `Date::today()` still answers in this machine's zone, and now finds it the way jiff does:
  `TZ` if set, else the system's setting, read against the platform's time zone database (a
  copy bundled on Windows).
- `Date::new`, `Date::parse`, `add_days`, `add_months`, `add_years`, `days_since`, `year`,
  `month`, `day` and `Display` keep their signatures and answers, and `Date::default()` is
  still 1970-01-01.
- A token stored as JSON by an earlier release reads back unchanged: both crates write
  `expires_at` as RFC 3339 in UTC.
- Instants differ from chrono's only at the edges: a leap second (`23:59:60`) reads as
  `23:59:59`, and more than nine fractional digits is refused rather than truncated. jiff also
  reads a few forms chrono refused, such as a time without seconds and an RFC 9557 zone suffix
  (`[America/Chicago]`).
- Code that keeps chrono at its own boundary converts there:
  `jiff::Timestamp::new(dt.timestamp(), dt.timestamp_subsec_nanos() as i32)?` for an instant,
  `Date::new(d.year(), d.month(), d.day())` for a date, or the `jiff-chrono-conversions` crate
  for both directions.

## Rust, TypeScript, Kotlin and Swift: the first release after 0.34.0

### A workflow stage is read as JSON

HEY now answers `GET /workflows/{workflowId}/stages/{stageId}.json`, so `GetWorkflowStage` is
a JSON operation and the SDKs no longer read the stage's web page. The model's
`WorkflowStageDetail` is the stage, and each of its `topics` a `StagedTopic`: the topic as
`GetTopic` answers it, with `staging_id`, `emails_count` and `notes_count`.

The hand-written stage read keeps its signature and its answer everywhere:
`Workflows::stage` (Rust), `client.workflows.stage` (Kotlin, Swift) and Go's
`WorkflowsService.GetStage` still answer a `WorkflowStageView` of `WorkflowStageTopic`s,
`entry_count` still the thread's email count. What changes:

- The generated `get_stage` / `getStage` / `getWorkflowStage` answers the stage rather than
  the page: `WorkflowStageDetail` in Rust (`GetWorkflowStageResponseContent`), Kotlin and
  Swift, and the stage object as `data` in TypeScript, where it was a `string`.
  `GetWorkflowStageOutputPayload` is gone.
- `WorkflowStageView::parse(html, stage_id)` (Rust), `WorkflowStageView.parse(html, stageId)`
  (Kotlin) and `WorkflowStageView.parse(_:stageId:)` (Swift) are gone, with the HTML parsers
  behind them. Convert what `get_stage` answers instead:

```rust
// before
let view = WorkflowStageView::parse(&page, stage_id)?;

// after
let view = WorkflowStageView::from(client.workflows().get_stage(workflow_id, stage_id).await?);
```

  Kotlin's is `WorkflowStageView.from(stage)`, Swift's `WorkflowStageView(stage)`.
- A stage HEY does not have is its 404, `not_found` as before (it was also what a page
  without the stage read as).
- The Rust crate no longer depends on `scraper` or `ego-tree`, nor Go's module directly on
  `golang.org/x/net`.

## Go, TypeScript and Rust: the first release after 0.33.1

### A client with no credentials is refused when it is built

HEY's OAuth token endpoint is now a generated operation (`CreateToken`, `RevokeToken`) that goes
out unsigned. A client made only to call it holds no credentials and says so with
`NoCredentials`. A client given nothing at all is a forgotten token, so it is now refused when
it is built rather than failing at its first send:

- **Go.** `hey.NewClient` panics when given neither a token provider nor an auth strategy. Such a
  client already crashed on a nil pointer at its first send. Build a credential-less client with
  `hey.WithAuthStrategy(hey.NoCredentials{})`.
- **TypeScript.** `new HeyClient(...)` throws a `usage` `HeyError` when `token` is neither a string nor a
  `TokenProvider`. Before, it failed with a `TypeError` at the first send. Pass
  `token: NoCredentials`.

On a `NoCredentials` client, every signed operation fails `auth_required` before anything is
sent.

### Rust: `Route` gains `unsigned` and `no_redirect`

A `Route` written literally for `Client::operation` adds both fields:

```rust
// before
Route { id, service, method, /* … */ lenient_success: false, pagination, retry }

// after
Route { id, service, method, /* … */ lenient_success: false, unsigned: false, no_redirect: false, pagination, retry }
```

`false` for both keeps the route as it was: signed, and following redirects as before.

## Rust: the first release after 0.32.1

### `CachedResponse` keeps the headers that came with the body

A 304 need not repeat the `Link` and `X-Total-Count` of the 200 it confirms, so a cache
entry now holds the headers it was answered with, and a 304 is answered under them, updated
by whatever the 304 carried (RFC 9111 §4.3.4). `CachedResponse` gains a `headers: HeaderMap`
field. A `ResponseCache` of your own that builds one literally adds the field, and keeps the
headers it is handed in `set` to give them back from `get`:

```rust
// before
CachedResponse { etag, body }

// after
CachedResponse { etag, body, headers }
```

An entry whose headers a cache cannot give back can use `HeaderMap::new()`; a 304 is then
answered under its own headers alone, as before. `ResponseCache` also gains `revalidate`,
which a 304 calls to keep its validator and headers; its default reads the entry and sets it
again, so a cache of your own needs no change for it. Override it to skip writing the body
again, or to make the check and update a single step (the default can put back an older but
still consistent entry over one stored meanwhile, which the next read refetches). `FileCache` writes them to
`responses/<key>.headers`, the file the Go SDK reads, and takes an entry written without one
for a miss, so each page is fetched in full once after the upgrade.

## Every SDK: the first release after 0.31.1

### Delivering a message answers what HEY delivered

The calls that deliver a message used to answer nothing; they now answer a `SentMessage`,
HEY's answer for the delivery: the entry that went out (`id`), the thread it is on
(`topic_id`), its `subject`, and whether Undo Send is holding it back (`delayed`, with
`notice`, `undo_action` and `undo_timeout` while it is). A reply that breaks out into a
thread of its own on a Domains account names the new thread, not the one replied to.

| SDK | calls | was | now |
|---|---|---|---|
| Go | `Messages().Create`, `Messages().Send`, `Messages().SendDraft`, `Entries().CreateReply` | `error` | `(*generated.SentMessage, error)` |
| Rust | `messages().send`, `messages().send_draft`, `entries().reply` | `Result<(), Error>` | `Result<SentMessage, Error>` |
| Kotlin | `messages.send`, `messages.sendDraft`, `entries.reply` | `Unit` | `SentMessage` |
| Swift | `messages.send`, `messages.sendDraft`, `entries.reply` | `Void` | `SentMessage` (`@discardableResult`) |

In Go, a caller that only checked the error takes the answer too:

```go
// before
if err := client.Messages().Create(ctx, subject, body, to, nil, nil); err != nil {

// after
sent, err := client.Messages().Create(ctx, subject, body, to, nil, nil)
if err != nil {
```

Kotlin and Swift callers that ignore the answer need no change; Rust callers that `?` the
call need none either.

Every member is optional, because a HEY that predates the ids answers `{}` — or only the
undo members while the delivery is delayed. Check for a zero or absent `id` and `topic_id`
before using one. The conveniences above read `delayed` from `undo_action` when HEY does not
say. TypeScript has no delivery conveniences: its generated operations answer the
`SentMessage` exactly as HEY served it, so there `delayed` is absent wherever HEY leaves it
out.

The generated operations change with them: `CreateMessage`, `UpdateMessage` and
`CreateReply` now decode their 200 answer as `SentMessage` (`CreateMessageResponseContent`,
`UpdateMessageResponseContent`, `CreateReplyResponseContent`) in every SDK. They are
marked `@heyLenientSuccess` (ADR-005): a 2xx whose body is empty, cannot be read or does not
decode is an empty result rather than an error, since the message has gone out — Go's
`Parse*Response` leaves `JSON200` nil, TypeScript's `data` is `undefined`, and Rust, Kotlin and
Swift answer what `{}` decodes to. A refused delivery is still an error. Saving a draft
through them answers 204 with no body, which reads as that empty result; the draft's id is in
the `Location` header. In Go, Rust, Kotlin and Swift, save a draft through the draft
conveniences (`CreateDraft`, `UpdateDraft`, `CreateReplyDraft` and their equivalents), which
read that header. TypeScript has no draft conveniences: read the draft's id from the
response's `Location` header.

`Route` gains `lenient_success` in Rust (a struct literal needs it), and `lenientSuccess` in
Kotlin and Swift (defaulted to `false`).

## Rust: the first release after 0.30.0

### Response-side types and open enums are `#[non_exhaustive]`

Every type the crate decodes and hands back, and every enum whose set of values is HEY's to
grow, is now `#[non_exhaustive]`. The policy — which side a type is on and what a change to
it costs — is in [rust/hey-sdk/README.md](rust/hey-sdk/README.md#versioning); this is what
it changes for code outside the crate.

**Building one literally no longer compiles**, `..Default::default()` included. This reaches
tests and fixtures more than applications. The generated types and most hand-written results
keep `Default`, so build one and set what the test needs:

```rust
// before
let mailbox = Mailbox { name: "Imbox".into(), ..Default::default() };

// after
let mut mailbox = Mailbox::default();
mailbox.name = "Imbox".into();
```

A few carry no `Default`, and a fixture for one of those comes from where the crate itself
gets it: `Token`, `DeletedCalendar` and `DeletedRecording` deserialize from JSON;
`client::Response`, `FormResponse`, `RequestInfo` and `RequestResult` come out of a call
against a mock server (the crate's own tests use wiremock for this); `url::Match` comes from
`Router::recognize`.

**A `match` over an open enum needs a wildcard arm**, and a struct pattern needs `..`:

```rust
match error.code() {
    ErrorCode::NotFound => …,
    ErrorCode::RateLimit => …,
    _ => …,
}
```

Reading fields, calling methods, `Clone`, `PartialEq` and serde are untouched.

The types affected:

- Generated: every schema the model reads back and nothing the model sends. Request bodies
  (`*RequestContent`) and everything they mention (`MessagePayload`, `ContactPayload`,
  `StickyPayload`, …) stay literal; the generator decides by reachability from the request
  bodies, not by name.
- Hand-written results: `WorkflowSummary`, `CalendarChanges`, `RecordingChanges`,
  `DeletedRecording`, `DeletedCalendar`, `PostingChanges`, `SearchResults`,
  `ContactConflict`, `ListedCalendar`, `CalendarList`, `services::extenzions::Extenzion`,
  `url::Match`.
- Runtime: `client::Response`, `FormResponse`, `oauth::Token`, and what the hooks see —
  `RequestInfo` and `RequestResult`. `OperationInfo` stays literal: `Operation::info` takes
  one from a caller describing its own form-backed call. `Route`, `RouteParam` and `Retry`
  stay literal too: a caller may write a route for a path the model lacks and hand it to
  `Client::operation`.
- Open enums: `ErrorCode`, `route::Pagination`, `route::ParamKind`, `BoxKind`, `StickySize`,
  `BubbleUpSlot`, `RepeatFrequency`, `CountdownUnit`, `TimeFormat`.

Not affected, on purpose: `Config`, the resilience configs, `ExchangeRequest`,
`RefreshRequest`, `ServerMetadata`, `Pkce`, `CachedResponse`, `OperationInfo`, `Route`,
`RouteParam`, `Retry`, the `*Params` structs, the `*Cursor` structs, and the closed enums
`ClearanceStatus`, `OccurrenceScope`, `RepeatUntil` and `ParamRole`. A field added to one of
those is a `0.MINOR` release.
