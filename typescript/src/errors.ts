export type ErrorCode =
  | "usage"
  | "not_found"
  | "auth_required"
  | "forbidden"
  /**
   * A 403 whose body is HEY's `{"error": "sudo_required"}`: HEY wants the person's password
   * again. Enter sudo with `createSudoSession` and make the call again. Every other 403 is
   * `forbidden`.
   */
  | "sudo_required"
  | "rate_limit"
  | "network"
  | "api_error"
  | "validation"
  | "conflict"
  | "response_too_large";
/**
 * One reason HEY gave for refusing what was sent (422): the field it objected to, when it
 * named one, and what it said. HEY answers a 422 with `{"errors": ["Subject can't be blank"]}`,
 * the model's own full messages, which name no field apart from the message, so `field` is
 * absent for those; an entry that is an object, `{"field": "subject", "message": "can't be
 * blank"}` (`attribute` is read as well), carries both.
 */
export interface FieldError {
  readonly field?: string;
  readonly message: string;
}
export class HeyError extends Error {
  readonly name = "HeyError";
  constructor(
    readonly code: ErrorCode,
    message: string,
    readonly httpStatus = 0,
    readonly retryable = false,
    readonly requestId = "",
    readonly hint = "",
    options?: ErrorOptions,
    /**
     * Each reason HEY gave for a 422, in the order it gave them: the entries of the body's
     * `errors` list, or its single `error` or `message` when the list is absent or gives no
     * usable reason (so `{"errors":[],"message":"Invalid"}` gives one). The message joins the
     * same reasons.
     * Empty for any other error.
     */
    readonly fieldErrors: readonly FieldError[] = [],
    /**
     * The RFC 6749 error code an OAuth token endpoint refused with (`invalid_grant`,
     * `invalid_client`, ...), on an operation whose refusals take that shape. It is what a
     * caller acts on: a 401 `invalid_grant` is a dead refresh token, a 401 `invalid_client`
     * a misconfigured client. Absent for any other error.
     */
    readonly oauthError?: string,
    /**
     * Where a redirect HEY answered with points, for a 302 or 303 on the API's own origin:
     * the `Location` as HEY sent it. A write HEY answers with a redirect says what it did
     * there (`restoredTopicId`, `undoneEntryId`). Absent for any other error, for any other
     * 3xx (HEY answers a write with neither, and a 307 or 308 asks for the request again
     * rather than saying what it did), for a redirect anywhere else, which is not HEY's
     * to describe, and for a `Location` carrying a username or password, on any origin: the
     * error's message then names the origin it points at, and none of the rest.
     */
    readonly location?: string,
    /**
     * The `Idempotency-Key` a create sent, on every error it failed with once the key went out
     * (a status, retries spent, a lost answer): resend under it only to a server that honours
     * keys. Absent for any other request's error.
     */
    readonly idempotencyKey?: string,
  ) {
    super(message, options);
  }
}
const text = (value: unknown): value is string =>
  typeof value === "string" && value.trim() !== "";
/** One entry of an `errors` list: a message, or an object naming the field and the message. */
function fieldError(entry: unknown): FieldError | undefined {
  if (text(entry)) return { message: entry };
  if (!entry || typeof entry !== "object") return undefined;
  const e = entry as Record<string, unknown>;
  if (!text(e.message)) return undefined;
  const field = text(e.field) ? e.field : text(e.attribute) ? e.attribute : undefined;
  return field === undefined ? { message: e.message } : { field, message: e.message };
}
/**
 * Errors given as a map of field to its messages, as Rails renders a record's, field by field
 * in name order. A map holding anything else gives no reasons.
 */
function reasonsByField(byField: Record<string, unknown>): FieldError[] {
  const reasons: FieldError[] = [];
  for (const field of Object.keys(byField).sort()) {
    const messages = byField[field];
    if (!Array.isArray(messages) || !messages.every((m) => typeof m === "string")) return [];
    for (const message of messages) if (text(message)) reasons.push({ field, message });
  }
  return reasons;
}
/**
 * The reasons a failure body gives: the `errors` list or map, or RFC 6749's `error` with its
 * `error_description`, or its single `error` or `message`.
 */
function reasonsIn(body: unknown): FieldError[] {
  if (!body || typeof body !== "object") return [];
  const b = body as Record<string, unknown>;
  if (Array.isArray(b.errors)) {
    const listed = b.errors.flatMap((entry) => fieldError(entry) ?? []);
    if (listed.length > 0) return listed;
  } else if (b.errors && typeof b.errors === "object") {
    const byField = reasonsByField(b.errors as Record<string, unknown>);
    if (byField.length > 0) return byField;
  }
  // The description is the sentence for a person ("install_id doesn't identify this
  // install. Upgrade your client."); the code alone would leave them nothing to act on.
  if (text(b.error_description))
    return [
      {
        message: text(b.error)
          ? `${b.error}: ${b.error_description}`
          : b.error_description,
      },
    ];
  const single = [b.error, b.message].find(text);
  return single === undefined ? [] : [{ message: single }];
}
const reasonText = (reason: FieldError) =>
  reason.field === undefined ? reason.message : `${reason.field}: ${reason.message}`;
/**
 * `oauth` says the operation refuses in RFC 6749's shape, so the body's `error` is an OAuth
 * code worth keeping apart from the message; elsewhere HEY's `{"error"}` is only a sentence.
 */
export function responseError(
  response: Response,
  body: unknown,
  oauth = false,
  requested?: string,
  ownRedirect = true,
): HeyError {
  const status = response.status;
  const codes: Record<number, ErrorCode> = {
    400: "usage",
    401: "auth_required",
    403: "forbidden",
    404: "not_found",
    409: "conflict",
    422: "validation",
    429: "rate_limit",
  };
  const reasons = reasonsIn(body);
  const redirect =
    ownRedirect && status >= 300 && status < 400
      ? redirectTarget(response, requested)
      : undefined;
  const message = redirect?.userinfo
    ? `HEY returned HTTP ${status}: its Location to ${redirect.userinfo} carries a username or password`
    : reasons.map(reasonText).join("; ") || `HEY returned HTTP ${status}`;
  const sudo = status === 403 && asksForSudo(body);
  return new HeyError(
    sudo ? "sudo_required" : (codes[status] ?? "api_error"),
    message.slice(0, 500),
    status,
    status === 429 || status >= 500,
    response.headers.get("X-Request-Id") ?? "",
    status === 401
      ? "Re-authenticate with HEY"
      : sudo
        ? "Enter sudo with createSudoSession, then try again"
        : status === 403
          ? "Re-authenticate with full scope"
          : "",
    undefined,
    status === 422 ? reasons : [],
    oauth && body && typeof body === "object"
      ? [(body as Record<string, unknown>).error].find(text)
      : undefined,
    status === 302 || status === 303 ? redirect?.location : undefined,
  );
}
/**
 * The error a storage service's answer to a direct upload's PUT maps to: its status's, with
 * no `location`. Where storage redirects is not HEY's to describe, and no helper reads it.
 */
export function storageResponseError(response: Response): HeyError {
  return responseError(response, undefined, false, undefined, false);
}
/**
 * Whether a 403's body is HEY's `{"error": "sudo_required"}`: the session is out of sudo,
 * rather than the person not being allowed. Only a JSON object's `error` member names it.
 */
function asksForSudo(body: unknown): boolean {
  return (
    !!body &&
    typeof body === "object" &&
    !Array.isArray(body) &&
    (body as Record<string, unknown>).error === "sudo_required"
  );
}
/**
 * A redirect's `Location`, kept as HEY sent it when it points at the origin the request went
 * to (the response's own URL, or the one requested when a fetch leaves that empty). One
 * carrying a username or password is never kept, on any origin: `userinfo` then names the
 * origin it points at, and nothing more.
 */
function redirectTarget(
  response: Response,
  requested?: string,
): { location?: string; userinfo?: string } | undefined {
  const location = response.headers.get("Location");
  const origin = response.url || requested;
  if (!location || !origin) return undefined;
  try {
    const from = new URL(origin);
    const target = new URL(location, from);
    if (target.username || target.password || hadUserinfo(location, from, target))
      return { userinfo: target.origin };
    return target.origin === from.origin ? { location } : undefined;
  } catch {
    return undefined;
  }
}
/**
 * Whether the parser took userinfo out of a Location, empty or not. The WHATWG parser drops
 * an empty one ("https://:@host") and accepts many spellings of an authority (extra slashes,
 * backslashes), so the raw text is not judged by its shape. An "@" can only end userinfo: a
 * host may not hold one, and a path, query or fragment keeps it as data. So the Location is
 * parsed again with every "@" written as "%40", and it carried userinfo exactly when that
 * parse fails or lands on another host. (Ported from basecamp-sdk's redirect.ts.)
 */
function hadUserinfo(location: string, base: URL, parsed: URL): boolean {
  try {
    return new URL(location.replaceAll("@", "%40"), base).host !== parsed.host;
  } catch {
    return true;
  }
}
/**
 * The thread a restore's redirect names (`HeyError.location` on `restoreEntry`'s 302 or
 * 303): `/topics/{id}`, the thread alone, is the restore. Anything else is HEY restoring
 * nothing and answers undefined: a redirect to the draft's editor when it could not send a
 * message Undo Send holds (still held), to the family reactivation page when the account's
 * family organizer has to reactivate it, or to a thread with a draft expanded in it.
 */
export function restoredTopicId(location: string | undefined): number | bigint | undefined {
  const target = locationURL(location);
  if (!target || target.searchParams.has("expanded_draft")) return undefined;
  const segments = target.pathname.replace(/^\/+|\/+$/g, "").split("/");
  return segments.length === 2 && segments[0] === "topics"
    ? positiveId(segments[1] ?? "")
    : undefined;
}
/**
 * The reply a calendar event's RSVP redirect names (`HeyError.location` on
 * `replyToCalendarEvent`'s 302 or 303), for the event `eventId` the reply went to: the event,
 * `/calendar/events/{eventId}`, is the reply, and the calendar, `/calendar/events`, is the reply
 * having deleted the event (a decline on a calendar nobody else is on). Anything else is HEY
 * recording nothing and answers undefined: a redirect to the family reactivation page when the
 * account's family organizer has to reactivate it, or to anywhere else.
 */
export function calendarEventReplied(
  location: string | undefined,
  eventId: number | bigint,
): { eventDeleted: boolean } | undefined {
  const target = locationURL(location);
  if (!target) return undefined;
  const segments = target.pathname.replace(/^\/+|\/+$/g, "").split("/");
  if (segments[0] !== "calendar" || segments[1] !== "events") return undefined;
  if (segments.length === 2) return { eventDeleted: true };
  const id = segments.length === 3 ? positiveId(segments[2] ?? "") : undefined;
  return id !== undefined && BigInt(id) === BigInt(eventId) ? { eventDeleted: false } : undefined;
}
/**
 * Whether a calendar file import's redirect (`HeyError.location` on `createIcalFileUpload`'s 302
 * or 303) is the import: the calendar's weeks, `/calendar/weeks`, is. Anything else is HEY
 * importing nothing: a redirect to the family reactivation page when the account's family
 * organizer has to reactivate it, or to anywhere else.
 */
export function icalFileImported(location: string | undefined): boolean {
  const target = locationURL(location);
  if (!target) return false;
  const segments = target.pathname.replace(/^\/+|\/+$/g, "").split("/");
  return segments.length === 2 && segments[0] === "calendar" && segments[1] === "weeks";
}
/**
 * Whether the redirect a reply to, or a sync of, a calendar file a message carried answers with
 * (`HeyError.location` on `replyToEntryIcalEvent`'s or `syncEntryIcalEvent`'s 302 or 303) is HEY
 * taking the request: the calendar file's page, `/entries/{entryId}/ical_events/{icalEventId}`,
 * is. HEY answers a reply it refused for want of a calendar (not a decline, no `calendar_id`,
 * the file on none of the person's calendars) with the same page, so true does not say a reply
 * was sent. Anything else is HEY doing nothing: a redirect to the family reactivation page when
 * the account's family organizer has to reactivate it, or to anywhere else.
 */
export function entryIcalEventAnswered(
  location: string | undefined,
  entryId: number | bigint,
  icalEventId: number | bigint,
): boolean {
  const target = locationURL(location);
  if (!target) return false;
  const segments = target.pathname.replace(/^\/+|\/+$/g, "").split("/");
  if (segments.length !== 4 || segments[0] !== "entries" || segments[2] !== "ical_events") return false;
  const entry = positiveId(segments[1] ?? "");
  const event = positiveId(segments[3] ?? "");
  return entry !== undefined && event !== undefined &&
    BigInt(entry) === BigInt(entryId) && BigInt(event) === BigInt(icalEventId);
}
/**
 * The entry an undo called back, read out of the redirect `undoTopicSend` answers with
 * (`HeyError.location` on its 302 or 303): `/messages/{id}/edit` for a message on a thread
 * of its own, `/topics/{topicId}?expanded_draft={id}` for a reply. Anything else names no
 * entry and answers undefined. A reply on a collection's comment thread is at
 * `/collections/{id}?expanded_draft={id}` instead.
 */
export function undoneEntryId(location: string | undefined): number | bigint | undefined {
  const target = locationURL(location);
  if (!target) return undefined;
  const segments = target.pathname.replace(/^\/+|\/+$/g, "").split("/");
  if (segments.length === 3 && segments[0] === "messages" && segments[2] === "edit")
    return positiveId(segments[1] ?? "");
  if (segments.length === 2 && (segments[0] === "topics" || segments[0] === "collections"))
    return positiveId(target.searchParams.get("expanded_draft") ?? "");
  return undefined;
}
/**
 * The draft HEY kept a send as instead of sending it, read out of the send's redirect
 * (`HeyError.location` on `createMessage`'s, `createReply`'s or `updateMessage`'s 302 or 303):
 * the draft's editor, `/messages/{id}/edit`, or its thread with the draft expanded,
 * `/topics/{topicId}?expanded_draft={id}` (`/collections/{id}?expanded_draft={id}` on a collection's
 * comment thread), which is how HEY answers a send it keeps as a draft (the
 * account at its sending limit, nobody it could deliver to, a delivery it could not queue). It
 * names the draft to send later with `updateMessage`, where sending the message again would make
 * a second draft. Anything else names no draft and answers undefined: the thread alone, where HEY
 * sends a message sent and since trashed, and HEY World's post, which is the send
 * (`publishedToWorld`). These are the Locations an undo send answers with too, so it reads them as
 * `undoneEntryId` does; read it only from a send's error.
 */
export function keptDraftId(location: string | undefined): number | bigint | undefined {
  return undoneEntryId(location);
}
/**
 * Whether a send's redirect (`HeyError.location` on `updateMessage`'s or `createMessage`'s 302 or
 * 303) is HEY publishing the message to HEY World: `/world/posts/{token}`, the post. That redirect
 * is the send. Any other redirect from a send sent nothing: to wherever a message sent and since
 * trashed was, or to a draft HEY kept unsent.
 */
export function publishedToWorld(location: string | undefined): boolean {
  const target = locationURL(location);
  if (!target) return false;
  const segments = target.pathname.replace(/^\/+|\/+$/g, "").split("/");
  // The token is lowercase hex (SecureRandom.hex), so /world/posts/new, the composer, is no post.
  // Its length is not pinned, so a longer token still reads as the send.
  return (
    segments.length === 3 &&
    segments[0] === "world" &&
    segments[1] === "posts" &&
    /^[0-9a-f]+$/.test(segments[2]!)
  );
}
/** A `Location`, often a path, read against a base standing for wherever it came from. */
function locationURL(location: string | undefined): URL | undefined {
  if (!location) return undefined;
  try {
    return new URL(location, "https://hey.invalid/");
  } catch {
    return undefined;
  }
}
/** A positive 64-bit id, a number while it is safe and a bigint past that, as the SDK reads ids from JSON. */
function positiveId(text: string): number | bigint | undefined {
  if (!/^\d+$/.test(text)) return undefined;
  const id = BigInt(text);
  if (id <= 0n || id > 9223372036854775807n) return undefined;
  return id <= BigInt(Number.MAX_SAFE_INTEGER) ? Number(id) : id;
}
