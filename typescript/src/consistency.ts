/**
 * Read-your-writes tokens and idempotency keys (docs/write-consistency.md).
 *
 * Each client holds one {@link Consistency}, shared by every client derived from it: the jar of
 * `Fresh-After` tokens its writes earned, and what its API origin has said about honouring
 * `Idempotency-Key`. Both live in memory for the client's lifetime. Against a server that sends
 * neither header nothing here changes a request but the `Idempotency-Key` on a create.
 */
import { HeyError } from "./errors.js";

/** How long a captured token stays live, in milliseconds. */
export const FRESH_AFTER_TTL_MS = 15_000;
/** The jar's capacity, and the most tokens a read carries. */
export const FRESH_AFTER_MAX_TOKENS = 4;
/** The longest request `Fresh-After` the SDK sends, in bytes; the oldest tokens are left off until it fits. */
export const FRESH_AFTER_MAX_HEADER_BYTES = 2048;
/** One token: 1 to 512 characters of `[A-Za-z0-9._-]`, the whole value. */
const TOKEN = /^[A-Za-z0-9._-]{1,512}$/;
const SEPARATOR = ", ";

/**
 * Per-call freshness mode:
 *
 * - `"automatic"`, the default: the jar's live tokens ride on every GET and HEAD to the API, and
 *   the response's `Freshness` changes nothing about the call.
 * - `"require"`: as automatic, and a GET or HEAD whose answer maps to success fails with
 *   {@link NotConfirmedError} unless HEY said `Freshness: fresh`. Never resent; every page of a
 *   walk must be fresh. Ignored on any other method.
 * - `"omit"`: no tokens are sent; capture still runs. For a background poller.
 */
export type FreshnessMode = "automatic" | "require" | "omit";

/** What a response's `Freshness` says, compared case-sensitively; anything else is unknown. */
export type Freshness = "fresh" | "stale" | "invalid" | "unknown";

export function freshnessOf(headers: Headers): Freshness {
  const value = headers.get("Freshness");
  return value === "fresh" || value === "stale" || value === "invalid" ? value : "unknown";
}

/**
 * A read made with `freshness: "require"` that HEY did not confirm fresh: its response said
 * `stale` or `invalid`, or said nothing usable (`unknown`: a server without read-your-writes
 * tokens, no live token to judge, an error while it checked). Keep the pending state and read
 * again later. A `HeyError` with code `api_error`, never retryable.
 */
export class NotConfirmedError extends HeyError {
  constructor(
    /** What the response said: `stale`, `invalid`, or `unknown` when it said nothing usable. */
    readonly freshness: Exclude<Freshness, "fresh">,
    httpStatus: number,
    requestId = "",
  ) {
    super(
      "api_error",
      freshness === "unknown"
        ? `The read was not confirmed fresh: the response carried no Freshness (HTTP ${httpStatus})`
        : `The read was not confirmed fresh: HEY answered Freshness: ${freshness} (HTTP ${httpStatus})`,
      httpStatus,
      false,
      requestId,
      "Keep the write pending and read again later",
    );
  }
}

/**
 * A create HEY may or may not have made: it refused the `Idempotency-Key` as one whose first
 * attempt's outcome it cannot report (409 `idempotency_outcome_unknown` or
 * `idempotency_unreplayable`, 410 `idempotency_key_expired`). Check whether it happened before
 * making it again. A `HeyError` with code `api_error`, never retryable, naming the key.
 */
export class OutcomeUnknownError extends HeyError {
  declare readonly idempotencyKey: string;
  constructor(idempotencyKey: string, httpStatus: number, requestId = "", options?: ErrorOptions) {
    super(
      "api_error",
      `The create may or may not have happened: HEY could not report the outcome of Idempotency-Key ${idempotencyKey} (HTTP ${httpStatus})`,
      httpStatus,
      false,
      requestId,
      "Check whether the create happened, or resend it under the same Idempotency-Key",
      options,
      [],
      undefined,
      undefined,
      idempotencyKey,
    );
  }
}

/**
 * A client's read-your-writes tokens (`client.freshAfter`), for traffic the SDK does not send: a
 * WebView, an app's own networking, a CLI carrying a token across processes.
 */
export interface FreshAfterJar {
  /** The live tokens, oldest first. */
  tokens(): string[];
  /**
   * Adds a token received elsewhere, as if it arrived now, superseding nothing. A value outside
   * the token grammar (1 to 512 characters of `[A-Za-z0-9._-]`) is refused with `usage`.
   */
  absorb(token: string): void;
  /** Drops every token. */
  clear(): void;
}

interface Entry {
  token: string;
  /** The monotonic clock's reading when the token arrived. */
  receivedAt: number;
  /** How many tokens the jar had received before this one. */
  index: number;
}

/** What one request carried, and how many tokens the jar had received when it was built. */
export interface Ticket {
  readonly started: number;
  readonly carried: ReadonlySet<number>;
}

/** The jar. JavaScript runs one step of a call at a time, so it needs no lock. */
export class TokenJar implements FreshAfterJar {
  #entries: Entry[] = [];
  #received = 0;
  readonly #now: () => number;

  /** `now` is a monotonic clock in milliseconds (`performance.now` unless a test injects one). */
  constructor(now: () => number = () => performance.now()) {
    this.#now = now;
  }

  get received(): number {
    return this.#received;
  }

  #live(): Entry[] {
    const now = this.#now();
    this.#entries = this.#entries.filter((e) => now - e.receivedAt < FRESH_AFTER_TTL_MS);
    return this.#entries;
  }

  tokens(): string[] {
    return this.#live().map((e) => e.token);
  }

  absorb(token: string): void {
    if (typeof token !== "string" || !TOKEN.test(token))
      throw new HeyError(
        "usage",
        "A Fresh-After token is 1 to 512 characters of [A-Za-z0-9._-]",
        0,
        false,
        "",
        "Absorb the whole value of a response's Fresh-After header, unchanged",
      );
    // Nothing says what an absorbed token covers, so it supersedes nothing.
    this.#add(token, 0);
  }

  clear(): void {
    this.#entries = [];
  }

  /**
   * A response's token, answering a request built when the jar had received `started` tokens:
   * drops every entry received before that request and any equal one, adds the token, and keeps
   * the newest four.
   */
  capture(token: string, started: number): void {
    this.#add(token, started);
  }

  #add(token: string, started: number): void {
    this.#entries = this.#live().filter((e) => e.index >= started && e.token !== token);
    this.#entries.push({ token, receivedAt: this.#now(), index: this.#received++ });
    while (this.#entries.length > FRESH_AFTER_MAX_TOKENS) this.#entries.shift();
  }

  /** The live tokens a read carries, oldest first, the oldest left off until they fit 2,048 bytes. */
  outgoing(): { value: string; carried: Set<number> } | undefined {
    let selected = this.#live();
    // Tokens are ASCII, so a character is a byte.
    while (selected.length > 0 && selected.map((e) => e.token).join(SEPARATOR).length > FRESH_AFTER_MAX_HEADER_BYTES)
      selected = selected.slice(1);
    if (selected.length === 0) return undefined;
    return {
      value: selected.map((e) => e.token).join(SEPARATOR),
      carried: new Set(selected.map((e) => e.index)),
    };
  }

  /** Drops the entries a read carried that HEY could use none of (`Freshness: invalid`). */
  drop(carried: ReadonlySet<number>): void {
    this.#entries = this.#entries.filter((e) => !carried.has(e.index));
  }
}

/** What a client knows about its API origin's handling of `Idempotency-Key`. */
export type IdempotencySupport = "unknown" | "honoured" | "not-honoured";

/** A client's jar and its API origin's key support, shared with every client derived from it. */
export class Consistency {
  readonly jar: TokenJar;
  support: IdempotencySupport = "unknown";
  constructor(now?: () => number) {
    this.jar = new TokenJar(now);
  }

  /**
   * Sets `Fresh-After` and `Cache-Control: no-cache` on a GET or HEAD to the API when the jar
   * holds a live token and the mode is not omit. Returns what the answer is judged against.
   */
  begin(headers: Headers, method: string, mode: FreshnessMode): Ticket {
    const started = this.jar.received;
    const outgoing = (method === "GET" || method === "HEAD") && mode !== "omit" ? this.jar.outgoing() : undefined;
    if (!outgoing) return { started, carried: new Set() };
    headers.set("Fresh-After", outgoing.value);
    headers.set("Cache-Control", "no-cache");
    return { started, carried: outgoing.carried };
  }

  /** Reads one response's `Idempotency-Key-Honored`: `?1` at any status honours; a 2xx without it does not. */
  observe(response: Response): void {
    if (response.headers.get("Idempotency-Key-Honored")?.trim() === "?1") this.support = "honoured";
    else if (response.status >= 200 && response.status < 300) this.support = "not-honoured";
  }

  /**
   * Reads one response from the API origin, whatever its method and status, before anything
   * decodes it: key support, an `invalid` verdict on the tokens it carried, and its token.
   */
  end(ticket: Ticket, response: Response): void {
    this.observe(response);
    if (ticket.carried.size > 0 && response.headers.get("Freshness") === "invalid") this.jar.drop(ticket.carried);
    const token = response.headers.get("Fresh-After");
    if (token !== null && TOKEN.test(token)) this.jar.capture(token, ticket.started);
  }
}

/** Whether a caller's `Idempotency-Key` can be sent as given: 1 to 257 characters, each 0x20–0x7E. */
export function isCarriableIdempotencyKey(value: unknown): value is string {
  return typeof value === "string" && /^[\x20-\x7E]{1,257}$/.test(value);
}

/**
 * A new key: a lowercase version 7 UUID (RFC 9562) between double quotes, a structured-field
 * string. Its first 48 bits are `now` in Unix milliseconds, then the version (7), 12 random
 * bits, the variant (10) and 62 more random bits.
 */
export function mintIdempotencyKey(
  now: number = Date.now(),
  random: (bytes: Uint8Array<ArrayBuffer>) => void = (bytes) => {
    crypto.getRandomValues(bytes);
  },
): string {
  const bytes = new Uint8Array(16);
  random(bytes.subarray(6));
  let ms = Math.max(0, Math.floor(now));
  for (let i = 5; i >= 0; i--) {
    bytes[i] = ms % 256;
    ms = Math.floor(ms / 256);
  }
  bytes[6] = (bytes[6]! & 0x0f) | 0x70;
  bytes[8] = (bytes[8]! & 0x3f) | 0x80;
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
  return `"${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}"`;
}

/** The top-level `code` of an error body, which names an idempotency refusal. */
export function refusalCode(body: unknown): string | undefined {
  if (!body || typeof body !== "object" || Array.isArray(body)) return undefined;
  const code = (body as Record<string, unknown>).code;
  return typeof code === "string" ? code : undefined;
}

/** Whether a status and code say HEY cannot report what became of the key's first attempt. */
export function isOutcomeUnknownRefusal(status: number, code: string | undefined): boolean {
  return (
    (status === 409 && (code === "idempotency_outcome_unknown" || code === "idempotency_unreplayable")) ||
    (status === 410 && code === "idempotency_key_expired")
  );
}

/** Codes Node's fetch gives a failure to connect: the request was never sent. */
const NOT_SENT = new Set([
  "ECONNREFUSED",
  "ENOTFOUND",
  "EAI_AGAIN",
  "EAI_NONAME",
  "ENETUNREACH",
  "EHOSTUNREACH",
  "UND_ERR_CONNECT_TIMEOUT",
]);

/**
 * Whether a transport failure happened once the request may have been sent: anything but a
 * failure to connect, which Node's fetch names in its cause's `code`. A platform that names
 * neither counts as sent.
 */
export function mayHaveBeenSent(error: unknown): boolean {
  let current: unknown = error;
  for (let depth = 0; depth < 5 && current instanceof Error; depth++) {
    const code = (current as { code?: unknown }).code;
    if (typeof code === "string" && NOT_SENT.has(code)) return false;
    current = current.cause;
  }
  return true;
}

/** `error`, a keyed create's, carrying the key it sent; a network error made non-retryable. */
export function withIdempotencyKey(error: HeyError, key: string): HeyError {
  if (error.idempotencyKey !== undefined) return error;
  return new HeyError(
    error.code,
    error.message,
    error.httpStatus,
    error.code === "network" ? false : error.retryable,
    error.requestId,
    error.hint,
    { cause: error.cause },
    error.fieldErrors,
    error.oauthError,
    error.location,
    key,
  );
}
