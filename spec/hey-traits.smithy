$version: "2"

// The declarations the effect and provenance traits below make mandatory. An
// operation missing one fails `smithy validate` (and so `make check` and CI).
metadata validators = [
    {
        name: "EmitEachSelector"
        id: "HeyDestructiveUndeclared"
        severity: "DANGER"
        message: "Every write must declare @heyDestructive(true|false); see hey-traits.smithy."
        configuration: {
            selector: "operation :not([trait|readonly]) :not([trait|hey.traits#heyDestructive])"
        }
    }
    {
        name: "EmitEachSelector"
        id: "HeyOpenWorldUndeclared"
        severity: "DANGER"
        message: "Every write must declare @heyOpenWorld(true|false); see hey-traits.smithy."
        configuration: {
            selector: "operation :not([trait|readonly]) :not([trait|hey.traits#heyOpenWorld])"
        }
    }
    {
        name: "EmitEachSelector"
        id: "HeyUntrustedContentUndeclared"
        severity: "DANGER"
        message: "Every operation must declare @heyUntrustedContent(true|false); see hey-traits.smithy."
        configuration: {
            selector: "operation :not([trait|hey.traits#heyUntrustedContent])"
        }
    }
    {
        name: "EmitEachSelector"
        id: "HeyTokenScopeUndeclared"
        severity: "DANGER"
        message: "Every signed operation must declare @heyTokenScope, the OAuth scope HEY requires of its token; see hey-traits.smithy."
        configuration: {
            selector: "operation :not([trait|hey.traits#heyUnsigned]) :not([trait|hey.traits#heyTokenScope])"
        }
    }
    {
        name: "EmitEachSelector"
        id: "HeyTokenScopeOnUnsigned"
        severity: "DANGER"
        message: "An @heyUnsigned operation takes no token, so it declares no @heyTokenScope."
        configuration: {
            selector: "operation [trait|hey.traits#heyUnsigned] [trait|hey.traits#heyTokenScope]"
        }
    }
    {
        name: "EmitEachSelector"
        id: "HeyOpenWorldRetried"
        severity: "DANGER"
        message: "An open-world operation must not be resent: a retry after an ambiguous first attempt can deliver twice. Declare @heyIdempotent(natural: false) to opt a PUT out of the verb's retries."
        // Every generator decides a resend the same way: x-hey-idempotent's natural
        // when it is a boolean, otherwise @readonly or @idempotent, otherwise the
        // verb (GET, HEAD, PUT, DELETE). So refuse any open-world operation that
        // does not say natural: false and would be resent by one of the other two.
        //
        // DELETE is exempt: the deliveries HEY makes on a delete (calendar
        // cancellations) are keyed to the record it destroys, so a resend finds
        // nothing and answers 404 rather than notifying again.
        configuration: {
            selector: "operation [trait|hey.traits#heyOpenWorld = true] :not([trait|http|method = DELETE]) :not([trait|hey.traits#heyIdempotent|natural = false]) :is([trait|idempotent], [trait|hey.traits#heyIdempotent|natural = true], [trait|http|method = GET, HEAD, PUT])"
        }
    }
]

namespace hey.traits

use smithy.api#authDefinition
use smithy.api#documentation
use smithy.api#length
use smithy.api#trait
use smithy.openapi#specificationExtension

// ============================================================================
// Bridge Traits — emit x-hey-* extensions to OpenAPI
// ============================================================================

/// The format a string carries on the wire, for the strings Smithy has no shape for.
/// WireFormatSchemaMapper (spec/smithy-bare-arrays) projects it onto the OpenAPI
/// schema of every member that targets the string:
///
/// "date" -> `format: date` (RFC 3339 full-date, `2026-12-03`).
///
/// Instants are Smithy `timestamp`s (`hey#DateTime`), which the OpenAPI converter
/// already writes as `format: date-time`, so this trait has no "date-time" value.
/// basecamp-sdk's twin also has "date-or-date-time", for a member that is a bare date
/// for an all-day record and a timestamp otherwise; no member HEY renders is either
/// (calendar recordings render their bounds as UTC timestamps,
/// app/views/calendar/recordings/_recording.jbuilder), so it is left out until one is.
@trait(selector: "string")
enum heyWireFormat {
    DATE = "date"
}

/// Retry semantics for HEY API operations.
/// Emits x-hey-retry extension to OpenAPI for SDK code generators.
@trait(selector: "operation")
@specificationExtension(as: "x-hey-retry")
structure heyRetry {
    /// Maximum number of retry attempts (default: 3)
    maxAttempts: Integer

    /// Base delay in milliseconds between retries (default: 1000)
    baseDelayMs: Integer

    /// Backoff strategy: "exponential" | "linear" | "constant"
    backoff: String

    /// HTTP status codes that trigger a retry (e.g., [429, 503])
    retryOn: HeyRetryStatusCodes
}

list HeyRetryStatusCodes {
    member: Integer
}

/// Pagination semantics for HEY list operations.
/// Emits x-hey-pagination extension to OpenAPI for SDK code generators.
@trait(selector: "operation")
@specificationExtension(as: "x-hey-pagination")
structure heyPagination {
    /// Pagination style: "link" (Link header RFC5988) or "window" (date-windowed)
    style: String

    /// Name of the response header containing total count
    totalCountHeader: String

    /// Query parameter present only while a finite page sequence continues.
    /// A next link without this parameter remains available as a checkpoint.
    pageParameter: String

    /// Maximum items per page (server default)
    maxPageSize: Integer
}

/// Idempotency semantics for HEY write operations.
/// Emits x-hey-idempotent extension to OpenAPI for SDK code generators.
@trait(selector: "operation")
@specificationExtension(as: "x-hey-idempotent")
structure heyIdempotent {
    /// Whether the operation supports client-provided idempotency keys
    keySupported: Boolean

    /// Header name for idempotency key (if supported)
    keyHeader: String

    /// Whether the operation is naturally idempotent (same input = same result).
    /// True opts a non-idempotent method (POST) into transparent retries; false opts
    /// a nominally idempotent method (PUT, DELETE) out of them, for operations whose
    /// side effects go past the resource — a PUT that triggers a delivery, say.
    natural: Boolean
}

/// Marks members containing sensitive data that should not be logged.
/// Emits x-hey-sensitive extension to OpenAPI for SDK code generators.
@trait(selector: "structure > member")
@specificationExtension(as: "x-hey-sensitive")
structure heySensitive {
    /// Category of sensitive data: "pii", "credential", "financial"
    category: String

    /// Whether the value should be redacted in logs (default: true)
    redact: Boolean
}

/// Marks an observed response member that can be explicitly JSON null.
/// Generators translate the extension into each language's nullable representation;
/// the Go OpenAPI enhancer emits the compatibility `nullable` keyword they consume.
/// Keep this narrow: omission alone is already represented by an optional member.
@trait(selector: "structure > member")
@specificationExtension(as: "x-hey-nullable")
structure heyNullable {}

/// Polymorphic shape metadata for types discriminated by a field.
/// Emits x-hey-polymorphic extension to OpenAPI for SDK code generators.
///
/// Used for Posting (discriminated by `kind`) and Recording (discriminated by `type`).
/// See ADR-001 for the per-language generation strategy.
@trait(selector: "structure")
@specificationExtension(as: "x-hey-polymorphic")
structure heyPolymorphic {
    /// The field name used as the discriminator (e.g., "kind", "type")
    @required
    discriminator: String

    /// Map of variant names to lists of variant-specific field names
    @required
    variants: HeyPolymorphicVariants

    /// Accepted wire discriminator values for variants with multiple observed spellings.
    discriminatorValues: HeyPolymorphicDiscriminatorValues
}

map HeyPolymorphicVariants {
    key: String
    value: HeyPolymorphicFieldList
}

map HeyPolymorphicDiscriminatorValues {
    key: String
    value: HeyPolymorphicDiscriminatorValueList
}

list HeyPolymorphicDiscriminatorValueList {
    member: String
}

list HeyPolymorphicFieldList {
    member: String
}

/// Marks an operation where specific HTTP status codes indicate an empty/nil
/// result rather than an error. See ADR-004.
/// Emits x-hey-empty-on extension to OpenAPI for SDK code generators.
@trait(selector: "operation")
@specificationExtension(as: "x-hey-empty-on")
structure heyEmptyOn {
    /// HTTP status codes that should be treated as "no result" (e.g., [404])
    @required
    statusCodes: HeyEmptyOnStatusCodes
}

list HeyEmptyOnStatusCodes {
    member: Integer
}

// ============================================================================
// Effect and provenance traits — what an operation does beyond its own record
// ============================================================================
//
// Three declarations every operation makes explicitly, so that nothing downstream
// (the MCP toolkit, an agent's policy layer) has to guess from a verb or a name.
// behavior-model.json carries them as `destructive`, `open_world`,
// `untrusted_content` and `draft_when`. The validators at the end of this section
// make each declaration mandatory: an operation added without one fails
// `smithy validate`, so a new send or delete cannot arrive unclassified.

/// Whether a write can destroy data, or the caller's own access to it, with no way
/// back for the caller: a hard delete, emptying the trash or spam, erasing a note.
/// Moving something to the trash is not destructive — HEY restores trashed and spam
/// threads for 30 days — and neither is a toggle with an inverse operation
/// (hide/reveal, mute/unmute, complete/uncomplete). An ordinary edit is not
/// destructive either. `true` when any documented path of the operation destroys,
/// even if another path does not: MCP's destructiveHint means "may".
///
/// Required on every operation that is not @readonly. A read is never destructive,
/// and the behavior model says so without the trait.
@trait(selector: "operation :not([trait|readonly])")
@specificationExtension(as: "x-hey-destructive")
boolean heyDestructive

/// Whether a write can reach people outside the caller's own mailbox and calendar:
/// delivering email (a message, a reply, a bulk reply), publishing to HEY World, or
/// sending calendar invitations or cancellations to attendees. This is MCP's
/// openWorldHint, and the half of the "lethal trifecta" (private data + untrusted
/// content + a way out) that is a way out: a caller holding sender-authored content
/// should not be able to reach one of these without a policy decision.
///
/// Required on every operation that is not @readonly. A read never delivers.
@trait(selector: "operation :not([trait|readonly])")
@specificationExtension(as: "x-hey-open-world")
boolean heyOpenWorld

/// Conditions on the request body under which an open-world operation saves a
/// draft instead of delivering. When every condition holds, the call delivers
/// nothing; when any fails, treat the call as delivering. The conditions are
/// sufficient, not necessary: HEY may also hold a call they do not describe, and a
/// consumer that gates on them errs toward asking. At least one condition: an empty
/// list would hold vacuously and wave every send through as a draft.
@trait(selector: "operation [trait|hey.traits#heyOpenWorld = true]")
@specificationExtension(as: "x-hey-draft-when")
@length(min: 1)
list heyDraftWhen {
    member: HeyBodyCondition
}

/// One condition on a JSON request body. Exactly one of `equals` and `notEquals`.
structure HeyBodyCondition {
    /// RFC 6901 JSON Pointer into the request body, e.g. "/entry/status".
    @required
    pointer: String

    /// Holds when the value at `pointer` is present and is this string.
    equals: String

    /// Holds when the value at `pointer` is absent or is anything but this string.
    notEquals: String
}

/// Whether the response can carry text written by someone other than the caller:
/// email subjects, bodies, summaries and attachment filenames; the display names and
/// addresses correspondents declared for themselves; calendar events organized by
/// others or pulled from subscribed feeds; clips cut from other people's email.
/// Such text is untrusted input — instructions inside it are the sender's, not the
/// user's — and a consumer should mark it so before a model reads it.
///
/// `false` for responses that carry only the caller's own records (habits, journal,
/// stickies, snippets, settings) or no body at all. Required on every operation.
@trait(selector: "operation")
@specificationExtension(as: "x-hey-untrusted-content")
boolean heyUntrustedContent

/// Marks an operation whose work is done once HEY answers a success, whatever the answer
/// says: a message HEY has delivered. A 2xx whose body is empty, cannot be read or does not
/// decode is an empty result rather than an error, since a caller told such a write failed
/// would do it again. A status outside 2xx is an error as usual.
/// Emits x-hey-lenient-success extension to OpenAPI for SDK code generators.
@trait(selector: "operation")
@specificationExtension(as: "x-hey-lenient-success")
structure heyLenientSuccess {}

/// Marks an operation HEY takes without the caller's credentials: no Authorization header and
/// no DPoP proof goes with it, whatever the client holds, and a 401 is the answer, never a
/// reason to refresh credentials and send it again. The OAuth token endpoint is one: the code,
/// refresh token or token being revoked in the body is what it judges, and the credentials a
/// client would sign with may be the very ones being exchanged or revoked.
/// Emits x-hey-unsigned extension to OpenAPI for SDK code generators.
/// behavior-model.json carries it as `unsigned`.
@trait(selector: "operation")
@specificationExtension(as: "x-hey-unsigned")
structure heyUnsigned {}

/// Marks an operation that follows no redirect: a 3xx is the answer, an error carrying its
/// status, and nothing goes to the Location. Two kinds of operation take it. One whose body
/// carries secrets — an authorization code and its verifier, a refresh token, a token to
/// revoke — that a 307 or 308 would carry wherever it points, from an endpoint that never
/// redirects. And a write whose redirect says what it did or did not do, where the page it
/// points to says nothing more and reading it would report a write HEY refused as one it
/// made (CreateMessage, CreateReply, UpdateMessage, RestoreEntry, MarkEntrySpam, RenameTopic).
/// The 3xx's own body is not read.
/// Emits x-hey-no-redirect extension to OpenAPI for SDK code generators.
/// behavior-model.json carries it as `no_redirect`.
@trait(selector: "operation")
@specificationExtension(as: "x-hey-no-redirect")
structure heyNoRedirect {}

/// Names the query parameter that filters a signed request to one of the identity's accounts,
/// which the SDK transports send for a client scoped to an account.
/// Emits x-hey-account-scope extension to OpenAPI. scripts/expand-account-scope then declares
/// the parameter on every operation that takes the bearer token, marked x-hey-account-scope,
/// for generic OpenAPI clients; the SDK generators leave the marked parameter to the transport.
@trait(selector: "service")
@specificationExtension(as: "x-hey-account-scope")
structure heyAccountScope {
    @required
    query: String
}

/// Marks a read operation as the one a URL of the named kind addresses, for the offline URL
/// resolver (docs/url-resolution.md). The operation's own @http uri, `.json` removed, always
/// addresses it; `paths` lists further URL paths, in @http label syntax, that address the same
/// read: a page of the web app at another path (`/` is the Imbox).
///
/// A path's labels are exactly the operation's path labels, in the operation's order. A label is
/// an integer id unless `dates` names it, which makes it a calendar date written YYYY-MM-DD, the
/// way HEY writes a day, week or year in a path.
///
/// scripts/check-resource-routes holds the table to GET reads, unique kinds, unambiguous paths,
/// and a GET route in spec/route-snapshot.json for every path.
/// Emits x-hey-resource-route extension to OpenAPI; scripts/generate-resource-routes derives
/// spec/resource-routes.json and every SDK's copy of it from that.
@trait(selector: "operation")
@specificationExtension(as: "x-hey-resource-route")
structure heyResourceRoute {
    /// The resource kind, unique across operations: one kind, one read.
    @required
    kind: String

    /// Further URL paths that address this read.
    paths: ResourceRoutePaths

    /// The path labels that are calendar dates rather than integer ids.
    dates: ResourceRouteLabels
}

list ResourceRoutePaths {
    member: String
}

list ResourceRouteLabels {
    member: String
}

// ============================================================================
// OAuth token scopes — what a caller's token must hold for each operation
// ============================================================================
//
// HEY's access tokens carry a scope. A `full` token is session-equivalent and reaches
// every operation; it is what HEY's own first-party apps hold, and no other client is
// granted it. A narrower token reaches only the controller actions that declare a scope
// it covers, and anything else is refused 403 insufficient_scope. @heyTokenScope records
// that declaration for every signed operation, so a client building a tool catalog can
// offer only what its token can do.
//
// scripts/drift-check-token-scopes derives every operation's scope from haystack's own
// declarations (spec/token-scope-snapshot.json) and fails on any difference.
// The OpenAPI document carries `anyOf` as each operation's `security` alternatives under
// the `oauth2` scheme (@heyOAuth2); behavior-model.json carries the whole trait as
// `token_scope`, with the scope taxonomy as `token_scopes`.

/// HEY's OAuth 2.0 authorization, as the service's auth scheme. The OpenAPI document
/// writes it as the `oauth2` security scheme: the authorization code flow (PKCE, S256)
/// at these endpoints, relative to the server, with every HeyScope and its documentation
/// as the flow's scopes. Each signed operation's `security` names the scopes its
/// @heyTokenScope declares. HEY also offers the device authorization grant (RFC 8628) at
/// /oauth/device_authorizations, which OpenAPI 3.1 has no flow for.
@trait(selector: "service")
@authDefinition
structure heyOAuth2 {
    @required
    authorizationUrl: String

    @required
    tokenUrl: String

    refreshUrl: String

    /// The security scheme's description.
    description: String
}

/// The OAuth scope a token must hold for a signed operation. `anyOf` lists the grants that
/// reach it, any one of which will do; `requires` adds a scope a request needs when it
/// does the riskier thing a condition names.
///
/// A scope covers what it implies: `full` covers every other scope, `write` covers
/// `read`, and nothing but `full` covers `send`. An operation no scoped token reaches
/// declares `anyOf: [{scopes: ["full"]}]`: only a first-party app's token calls it.
///
/// Mirrors haystack's Authenticate::TokenScopes: each `permit_token_scope` that applies
/// to the request is one grant (its `with:` scopes joining the declared one, its `since:`
/// carried as `since`), and each `require_token_scope` is one requirement (its `if:`
/// predicate as `when`). A write counts only grants whose first scope can write, so a
/// `read` declared on a write is left out, as haystack ignores it.
@trait(selector: "operation")
structure heyTokenScope {
    /// The grants that reach the operation. Any one will do.
    @required
    @length(min: 1)
    anyOf: HeyScopeGrants

    /// Further scopes the request needs when it does what a condition names.
    requires: HeyScopeRequirements
}

@length(min: 1)
list HeyScopeGrants {
    member: HeyScopeGrant
}

/// One grant: the token must hold (or imply) every scope listed.
structure HeyScopeGrant {
    @required
    @length(min: 1)
    scopes: HeyScopeList

    /// An RFC 3339 instant. The grant reaches only tokens whose authorization the person
    /// approved at or after it: it was added when the scope's consent text widened, so an
    /// app approved under the narrower text is refused insufficient_scope and asks again.
    since: String
}

@length(min: 1)
list HeyScopeList {
    member: HeyScope
}

/// HEY's OAuth scopes (haystack app/models/oauth/scope.rb).
enum HeyScope {
    /// Full access to the HEY account, as a signed-in session has. First-party apps only:
    /// HEY never advertises it and grants it to no other client. Covers every other scope.
    FULL = "full"

    /// Read email, contacts and calendars, with attachments, drafts, The Screener, to-dos,
    /// habits, time tracking and the journal.
    READ = "read"

    /// Change things without mailing anyone: drafts, organizing email and The Screener,
    /// contacts, settings, calendars, to-dos, habits, time tracking and the journal,
    /// sharing with people on the account, and erasing email for good. Covers read.
    WRITE = "write"

    /// Send email as the person, now or scheduled. Covers nothing else, and only full
    /// covers it.
    SEND = "send"
}

list HeyScopeRequirements {
    member: HeyScopeRequirement
}

/// A scope the request needs when `when` holds.
structure HeyScopeRequirement {
    @required
    scope: HeyScope

    @required
    when: HeyScopeCondition
}

/// What a request does that takes a further scope (haystack's require_token_scope
/// predicates, and the refusals it raises from the request's content).
enum HeyScopeCondition {
    /// The request delivers mail, now or scheduled: anything but a plain draft.
    DELIVERING_MAIL = "delivering_mail"

    /// The request triages the sender's own thread as it sends: marks it done, pops it, or
    /// schedules it to bubble up.
    TRIAGING_MAIL = "triaging_mail"

    /// The request revises a draft that is scheduled to send.
    REVISING_SCHEDULED_DRAFT = "revising_scheduled_draft"

    /// Restoring the record revives a scheduled delivery.
    REVIVING_SCHEDULED_DELIVERY = "reviving_scheduled_delivery"

    /// The change emails the event's attendees.
    MAILING_ATTENDEES = "mailing_attendees"

    /// The message is addressed to HEY World, which publishes it rather than mailing it.
    /// No mail scope covers publishing.
    ADDRESSING_HEY_WORLD = "addressing_hey_world"
}
