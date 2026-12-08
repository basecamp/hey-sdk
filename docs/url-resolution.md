# URL resolution

## What this is

Apps and tools get HEY URLs they did not ask for: a tapped link, a notification's target, an
`app_url` or `app_bundle_url` in a response, a URL pasted into a chat. Each has matched them with
hand-written patterns (a topic-id scrape here, a table of app routes there), which
break when a route moves and never agree with each other. The resolver answers one question,
**which modeled read does this URL address?**, offline and without guessing: either a typed
resource reference (the kind, the read's ids, and the generated operation that reads it) or a
typed reason it addresses nothing the SDK can read.

A resolved URL is never sent. The caller reads the resource through the named generated
operation, with the ids the resolver returns. A `resource` result is the *modeled address* the URL
spells, not a promise about what HEY will serve there: the record may have been trashed or never
existed, and the read is what finds out.

This is basecamp-sdk's SPEC §25 resolver, ported to HEY's routes. Where HEY differs, this
document says so under [Departures from basecamp-sdk](#departures-from-basecamp-sdk).

## Model

The routing knowledge lives in the spec, once. A read operation a URL can address carries
`@heyResourceRoute(kind, paths, dates)` (`spec/hey-traits.smithy`, projected as
`x-hey-resource-route`):

- `kind` names the resource (`Topic`, `CalendarDay`). Kinds are unique: one kind, one read
  operation. `GetMessageEdit`'s kind is `Draft`, because that page is a draft's editor.
- `paths` lists further URL paths that address it, in `@http` label syntax. The operation's own
  `@http` URI, `.json` removed, always addresses it and is not repeated. Today the only further
  path is `/`, which HEY serves as the Imbox.
- `dates` names the labels that are calendar dates rather than integer ids: the `day`, `week` and
  `year` of the calendar reads, which HEY writes `YYYY-MM-DD` in a path. They stay plain strings
  in the generated reads; the trait, not the parameter's schema, is what types them here, so the
  generated method signatures do not change.

Every label in a path is one of the operation's own path labels, each appears exactly once and in
the operation's order, so a match always yields everything the read needs.

`scripts/generate-resource-routes` derives `spec/resource-routes.json` from `openapi.json` (`make
resource-routes`): every kind, its operation, its labels in `@http` order with their types, and its
paths. That file is the roster; this document does not restate it. The same script emits it as
source for every SDK, so no SDK reads JSON at runtime:

| SDK | Emitted copy |
|-----|--------------|
| Go | `go/pkg/hey/resource_routes_gen.go` |
| Rust | `rust/hey-sdk/src/resource_routes_gen.rs` |
| TypeScript | `typescript/src/resource-routes.gen.ts` |
| Kotlin | `kotlin/sdk/src/commonMain/kotlin/com/basecamp/hey/ResourceRoutes.kt` |
| Swift | `swift/Sources/Hey/ResourceRoutes.swift` |

The matching algorithm below is the only hand-written part. `scripts/check-resource-routes` (`make
resource-routes-check`, in `make check` and the Smithy workflow) holds the invariants:

- the table and every emitted copy match regeneration from `openapi.json`;
- every kind's operation is a GET with no request body whose only required inputs are its path
  labels; kinds and operations are unique; a kind is a PascalCase identifier;
- every path starts with `/`, its segments are lowercase literals or whole labels, and its labels
  are exactly the operation's, in the operation's order;
- no two paths, of one kind or two, can match the same URL path under the matching rules below
  (a literal is checked against the label it sits beside: `/topics/sent` cannot be a topic id, and
  a literal that could be would fail), so match order never matters;
- every path is a GET route in `spec/route-snapshot.json`, HEY's routes at the revision
  `spec/api-provenance.json` pins, labels matched by position. A catch-all is not evidence.
  The snapshot records method and path, not the controller action, so this proves HEY serves
  a page there, not that it is the same page: a further path in `paths` is a claim the spec
  review makes, and the only one today is `/`;
- every integer label is an `int64`, so the read takes every id the resolver returns
  (`scripts/generate-resource-routes` refuses a narrower one).

`make test-check-resource-routes` breaks a copy of the inputs once per invariant and asserts the
gate names each break.

### Which reads have a kind

A read gets a kind when a URL names what it reads without help from its query: a record (a topic,
a message, a contact, a box, a collection, a label's folder, a workflow and its stages, a calendar
day, week or year, a day's journal entry), or a page that is one fixed thing (the Imbox and the
other boxes, the Screener, the topic lists, Drafts, your identity). Left out, and so
`unrecognized`:

- search, autocompletion, and lists whose content a query chooses (`AdvancedSearch`,
  `ListContacts`, `ListJournalEntries`, `ListTimeTracks`, `GetCalendarRecordings`);
- change feeds and forms for something new (`GetBoxPostingChanges`, `NewBulkReply`,
  `NewEntryReply`, `NewEntryForward`, `GetTopicCommentAudience`);
- indexes of records (`/boxes`, `/contacts`, `/collections`, `/clips`, `/snippets`,
  `/stickies`, `/calendars`), `/topics/{id}/entries` (the topic's own read covers it), and the
  JSON-only reads no page is linked to (`/my/navigation`, `/my/clearances`,
  `/calendar/ongoing_time_track`, the calendar and time-track indexes);
- every page with no modeled read: edit and new forms, settings, `/calendar`, `/world/…`,
  `/topics/{id}/messages/{id}`, and the relative days `/calendar/days/now` and `today`, which
  name a different day tomorrow.

A kind is added by adding the trait to its read and regenerating.

## Result

```
UNION ResolvedUrl
  Resource(kind, operation, params, anchor?)
      kind        : ResourceKind     -- generated closed enum, one value per kind
      operation   : String           -- the operation id, e.g. "GetTopic"
      params      : ordered (label → Int | Date)  -- the operation's path labels, in @http order
      anchor      : Int?             -- an unverified focus id from "#__entry_<id>"
  Unrecognized                       -- this client's HEY, but no modeled read
  Foreign                            -- not one of this client's HEY origins
  Invalid                            -- not a URL the resolver will read (step 1)
END
```

`Int` is an id from 1 to 2^63 − 1 in every SDK, the int64 HEY's ids are and every SDK's generated
reads take (Go `int64`, Rust `i64`, Kotlin `Long`, Swift `Int`; TypeScript a `number` up to
2^53 − 1 and a `bigint` past it, as it reads ids from JSON), so all five return one result for one
URL, and a larger id is `Unrecognized`, never clamped or rounded. `Date` is a calendar date written `YYYY-MM-DD`, the
string the generated calendar reads take. `params` keeps the operation's label names (`topicId`,
`day`) so a caller passes them straight to the generated method.

`anchor` is the entry a page was opened scrolled to. HEY writes a later entry's link as its topic's
page (or, for a topic shown inside a collection, the collection's page) with `#__entry_<id>`. The
entry's kind is not knowable from the URL, and nothing checks that it exists or belongs to the
page: it is a focus id, not a reference, and the resolver names no operation for it. Any other
fragment is ignored, not refused.

## Resolution algorithm

```
FUNCTION resolveUrl(url, origins?) → ResolvedUrl
  0. accepted ← acceptedOrigins(config.base_url, origins), which may throw for a bad
     `origins` before url is read at all.
  1. Read the string as written; no URL parser repairs or decodes it.
     a. If it holds a character at or below U+0020, U+007F, a non-ASCII character, or a `\`
        → Invalid.
     b. It must begin with `https://` or `http://` (scheme in any case). Split the rest at
        the first `/`, `?` or `#`: before is the authority, after is the remainder. The
        authority is a host, optionally `:` and a port: the host one or more dot-separated
        labels of ASCII letters, digits and `-` (no label empty, none starting or ending with
        `-`), the port 1 to 5 ASCII digits from 1 to 65535. Anything else (empty, `@`, `%`,
        `[`, a second `:`) → Invalid.
     c. Split the remainder at the first `#` (fragment after it), then at the first `?`
        (query after it, ignored). What is left is the path, which is empty or starts with
        `/`. Any `%` in the path not followed by two hex digits → Invalid.
  2. origin ← (lowercased scheme, lowercased host, port or the scheme's default).
     If origin is not in accepted → Foreign.
  3. If the path is empty or `/`, there are no segments. Otherwise drop one trailing `/`
     and split what follows the leading `/` on `/` (so `//` gives one empty segment). If
     any segment is empty, is `.` or `..` in any letter case or percent-encoding, or
     contains `%2F` or `%5C` in either case → Invalid.
  4. If the last segment ends in `.json`, remove that once. If that leaves it empty
     → Unrecognized.
  5. Match the segments against every path in the table:
     - a literal segment matches itself exactly, letter case included;
     - an integer label matches ASCII digits with no leading zero naming 1 to 2^63 − 1;
     - a date label matches `YYYY-MM-DD` naming a real date in the proleptic Gregorian
       calendar, years 0001 to 9999.
     No path matches → Unrecognized. The table is unambiguous, so at most one does.
  6. anchor ← the id when the fragment is exactly `__entry_` followed by an integer
     label's digits; otherwise absent.
  7. → Resource(kind, operation, params, anchor).
END

FUNCTION acceptedOrigins(base_url, origins?) → Set<Origin>
  1. S ← { origin(base_url) as written, and origin(base_url) as the SDK's own URL parser
     reads it }: both name the client's own origin, and parsers normalize spellings
     differently (TypeScript's and Rust's write `127.1` as `127.0.0.1`, Kotlin's drops a
     port's leading zeros, Swift's writes an international host in punycode). A form either
     reading refuses adds nothing.
  2. For each of the caller's `origins`: it must be exactly a scheme, `://` and an
     authority as in step 1b, with no path (a lone trailing `/` is allowed), and must not
     hold a character step 1a refuses. Its scheme must be https, or http when its host,
     lowercased, is `localhost`, `127.0.0.1` or ends in `.localhost`. Add it. An origin
     that fails → ⊥ the SDK's usage error, before anything is resolved: `origins` is the
     program's own configuration, not data.
  3. → S
END
```

The query is ignored: web links carry view and paging parameters (`?page=`), and no address in the
table is chosen by one. The root path is the Imbox because HEY serves `/` as the Imbox; a
`/.json` names nothing.

The host grammar of step 1b admits names and dotted IPv4 literals; an IPv6 literal is `Invalid`, so
a client configured on one resolves nothing.

**Origins.** A client accepts URLs on its base URL's origin: `https://app.hey.com` for the default
configuration, and a plain-HTTP base URL a client was allowed to use is accepted as configured.
Nothing derives another host from it. A staging or local HEY reached at another origin than the
base URL is passed as `origins` by the caller testing against it. HEY World
(`world.hey.com`) and published pages are other hosts serving no modeled read, so their URLs are
`Foreign`. An origin in `origins` is taken to serve HEY's app routes, as the base URL does, and
is matched against the same table; do not pass a host that serves other pages (World's `/` is
not the Imbox).

**Why results, not errors.** A URL handed to the resolver is data from outside the program, and
"not ours" is an ordinary answer, so every outcome is a value; only a malformed `origins` argument
throws. The resolver sends nothing, reads nothing and calls no hook.

**Why the table, not the URL's shape.** A path such as `/topics/123` looks self-describing, and
the earlier matchers read it that way: find `/topics/` anywhere, take the number after it. That is
right until it is not — `/topics/123/messages/456` is a message's page inside the topic,
`/messages/77/edit` is a draft and not the message, `/topics/sent` is a list — and every guess is
wrong in silence. The table names exactly the paths HEY serves for each read, and anything else is
`Unrecognized`.

## Surface

The resolver is a method of the client, because it needs the configured base URL. It is pure and
synchronous.

| SDK | Method | Result | Kind |
|-----|--------|--------|------|
| Go | `(*Client).ResolveURL(rawURL string, opts ...ResolveOption) (ResolvedURL, error)` (error only for a bad `WithOrigins`) | struct: `Outcome` (`ResolvedResource`, `ResolvedUnrecognized`, `ResolvedForeign`, `ResolvedInvalid`), `Resource *ResourceRef` | `type ResourceKind string` constants |
| TypeScript | `client.resolveUrl(url, { origins? })` | discriminated union on `outcome` | string-literal union |
| Kotlin | `client.resolveUrl(url, origins = emptyList())` | `sealed interface ResolvedUrl` | `enum class ResourceKind` |
| Swift | `client.resolveURL(_:origins:) throws` | `enum ResolvedURL` with associated values | `enum ResourceKind: String` |
| Rust | `client.resolve_url(url, origins) -> Result<ResolvedUrl, Error>` | `#[non_exhaustive] enum ResolvedUrl` | `#[non_exhaustive] enum ResourceKind` |

It is infrastructure, not a hand-written API method: it calls no operation, builds no request
path and sends nothing.

The earlier route matchers — Go's `Router` over `url-routes.json`, and the Rust, Kotlin and Swift
`Router`s — recognize the path shape of any modeled operation, for any method, and check no
origin. They stay, unchanged, for callers that name an operation from an API path; new code
resolving a URL from outside uses the resolver.

## Conformance

`conformance/vectors/url-resolution.json` holds the cases, each expected outcome written out by
hand with synthetic ids, and every SDK's unit tests run all of them against a client configured
with the file's `config`:

- every `app_url` and `app_bundle_url` shape HEY's JSON renders, with and without the entry
  anchor;
- every path in the table, with and without `.json` and a trailing slash. These restate the table,
  so they hold each SDK's emitted copy and matcher to it rather than check the table;
- the pages the table leaves out on purpose (above), and the shapes the earlier matchers read
  wrongly;
- origins: the base URL's in either letter case and with its default port written, a caller's
  local origin, refused `origins` entries, and foreign hosts (`app.hey.com.evil.example`,
  `app.hey.com@evil.example`, a percent-encoded host, another port, HEY World);
- every step-1 and step-3 refusal, one and two trailing slashes, a query, an unknown fragment, an
  id with a leading zero or past 2^63 − 1, ids either side of 2^53 (exact past it), an impossible date and a relative one.

## Departures from basecamp-sdk

This ports basecamp-sdk's SPEC §25 (basecamp/basecamp-sdk#1207). It departs where HEY's routes
differ:

- **No account.** Basecamp paths start with the account; HEY's never do (a HEY client is scoped to
  an account by a query parameter its transports add, not by the path), so there is no
  `OtherAccount` outcome and no `account_id` in a result.
- **No `{bucketId}`, no `@` segments, no origin families.** HEY has no projects, no
  two-ids-in-one-segment pages, and one app host serving both the web app and the API.
- **The anchor is `#__entry_<id>`**, what HEY writes, not Basecamp's `#__recording_<id>`.
- **Dates are `YYYY-MM-DD` only.** HEY writes no `YYYYMMDD` day, and the trait declares which
  labels are dates, since HEY's day, week and year are plain strings in the model.
- **Pages with no id resolve.** Basecamp leaves singletons out; HEY's boxes, the Screener and the
  topic lists are what its links most often name, so they have kinds, and `/` is the Imbox.
- **Ids run to 2^63 − 1, not 2^53 − 1.** basecamp-sdk caps them where every one of its SDKs'
  generated reads, TypeScript's `number` among them, takes an id unrounded. HEY's ids are int64
  and its TypeScript SDK already reads and sends a `bigint` past 2^53 − 1, so the resolver takes
  the whole int64 range and TypeScript returns such an id as a `bigint`.
- **Evidence is `spec/route-snapshot.json`**, which this repository already keeps from HEY's routes
  at the pinned revision, rather than a documented-route file plus an allowlist.
