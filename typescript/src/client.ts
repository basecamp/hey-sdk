import { setTimeout as delay } from "node:timers/promises";
import { createHash } from "node:crypto";
import { validateHeaderValue } from "node:http";
import {
  GeneratedOperations,
  openWorldOperations,
  operationMetadata,
} from "./generated/operations.js";
import type { components } from "./generated/schema.js";
import type {
  ApiResponse,
  DownloadResponse,
  OperationName,
  OperationInput,
  OperationResponse,
  RequestOptions,
  Transport,
} from "./protocol.js";
import { HeyError, responseError, storageResponseError } from "./errors.js";
import {
  assertSafeNumbers,
  networkFailure,
  nextLink,
  parseJSON,
  MAX_ERROR_BODY_BYTES,
  readBounded,
  readPrefix,
  sameOriginURL,
  secureURL,
  stringifyJSON,
} from "./security.js";
import { USER_AGENT } from "./version.js";
import {
  drainStorageAnswer,
  proxyInPlay,
  putToStorage,
} from "./storage-hop.js";
import {
  Consistency,
  NotConfirmedError,
  OutcomeUnknownError,
  freshnessOf,
  isCarriableIdempotencyKey,
  isOutcomeUnknownRefusal,
  mayHaveBeenSent,
  mintIdempotencyKey,
  refusalCode,
  withIdempotencyKey,
  type FreshAfterJar,
  type FreshnessMode,
} from "./consistency.js";
import {
  resolveUrl,
  type ResolvedUrl,
  type ResolveUrlOptions,
} from "./resolve-url.js";

export interface TokenProvider {
  getToken(): string | Promise<string>;
  /** Renew after a definite 401 rejection. Called at most once per request. */
  refresh?(): void | Promise<void>;
}
/**
 * The token for a client that holds no credentials, built to send only the operations HEY
 * takes unsigned: exchanging a code, refreshing, revoking. Those never ask for a token; any
 * other operation fails `auth_required` before anything is sent. Passing it is the deliberate
 * opt-in, so a client given no token at all is still refused when it is built.
 */
export const NoCredentials: TokenProvider = Object.freeze({
  getToken(): string {
    throw new HeyError(
      "auth_required",
      "This client has no credentials: it sends only the operations HEY takes unsigned",
    );
  },
});
export interface ClientOptions {
  /** An access token, a provider of one, or `NoCredentials`. */
  token: string | TokenProvider;
  baseUrl?: string;
  userAgent?: string;
  /**
   * The Fetch API requests go through (default: `globalThis.fetch`). The attachment
   * upload's PUT to its signed storage URL (`uploadBytes`) does not: it goes on the SDK's
   * own node:http(s) transport, which reports the progress its bounds need.
   */
  fetch?: typeof globalThis.fetch;
  maxPages?: number;
  maxResponseBodyBytes?: number;
  /**
   * Bounds each API operation as a whole, retries included (default: 30 000). The
   * attachment upload's PUT to storage (`uploadBytes`) is bounded by phase instead, never
   * as a whole, so a large file on a slow link still goes.
   */
  timeoutMs?: number;
  /** Bound the model's retry attempts further; zero disables transient retries. */
  maxRetries?: number;
  /** Hold the model's first retry delay to at least this many milliseconds. */
  baseDelayMs?: number;
  /** Opt-in bounded in-memory ETag revalidation, partitioned by token and URL. */
  cache?: boolean;
}
type Identity = components["schemas"]["Identity"];
type Metadata = {
  method: string;
  path: string;
  parameters: readonly {
    name: string;
    in: string;
    required: boolean;
    type?: string;
  }[];
  bodyRequired: boolean;
  safe: boolean;
  actingSender: boolean;
  actingUser: boolean;
  retry?: {
    maxAttempts: number;
    baseDelayMs: number;
    backoff: string;
    retryOn: readonly number[];
  };
  pagination?: { style: string; pageParameter?: string };
  emptyOn?: readonly number[];
  /**
   * The operation's work is done once HEY answers a success — a message HEY has delivered —
   * so a 2xx whose body cannot be read or does not decode answers no data rather than an
   * error: a caller told such a write failed would do it again.
   */
  lenientSuccess?: true;
  /**
   * HEY takes the operation without the caller's credentials: the provider is not asked for
   * a token, no Authorization goes with it, and a 401 is the answer rather than a reason to
   * refresh, since what HEY judges is in the body.
   */
  unsigned?: true;
  /**
   * A 3xx is the answer, never followed and its body never read: the request's body carries
   * secrets a 307 would take wherever it points.
   */
  noRedirect?: true;
  /** The operation refuses in RFC 6749's `{"error", "error_description"}` shape. */
  oauthErrors?: true;
  responseMediaType?: "text/html";
  /**
   * The media type of the file the operation answers — an email's source — when it answers
   * one rather than a document. It is asked for as written, no `.json`, with that `Accept`,
   * and written to a destination as it arrives.
   */
  download?: string;
};
type RawInput = {
  path?: Record<string, unknown>;
  query?: Record<string, unknown>;
  body?: unknown;
};
/** Cancel only this wait, not the provider work shared with other requests. */
function waitForCredentials<T>(
  pending: Promise<T>,
  signal: AbortSignal,
): Promise<T> {
  return new Promise((resolve, reject) => {
    const cleanup = () => signal.removeEventListener("abort", aborted);
    const aborted = () => {
      cleanup();
      reject(signal.reason);
    };
    signal.addEventListener("abort", aborted, { once: true });
    if (signal.aborted) aborted();
    pending.then(
      (value) => {
        cleanup();
        resolve(value);
      },
      (error: unknown) => {
        cleanup();
        reject(error);
      },
    );
  });
}
/** What a keyed create has sent: whether a request went out, and the key the latest carried. */
interface Sent {
  wentOut: boolean;
  key: string | undefined;
}
/**
 * The error a keyed create's call ends with, from its record. Nothing went out: the error as
 * it is. Once something has: first the client's own timeout becomes the lost answer it is, a
 * network error (the caller's cancellation passes as it is), then a HeyError carries the key
 * the latest request carried, or none once the server refused it, and a network error is not
 * retryable.
 */
function decided(
  error: unknown,
  sent: Sent,
  signal: AbortSignal,
  callerSignal: AbortSignal | undefined,
): unknown {
  if (!sent.wentOut) return error;
  let normalised = error;
  if (!(error instanceof HeyError) && signal.aborted && !callerSignal?.aborted)
    normalised = new HeyError(
      "network",
      "The request timed out",
      0,
      false,
      "",
      sent.key === undefined
        ? "The create may or may not have happened: check before sending it again"
        : "The create may or may not have happened: check, or resend it under the same Idempotency-Key to a server that honours keys",
      { cause: error },
    );
  return normalised instanceof HeyError ? withIdempotencyKey(normalised, sent.key) : normalised;
}
/** A body's JSON, or undefined when it is none. */
function parseQuietly(text: string): unknown {
  if (!text) return undefined;
  try {
    return parseJSON(text);
  } catch {
    return undefined;
  }
}
function responseErrorFromText(
  response: Response,
  text: string,
  oauth = false,
): HeyError {
  let body: unknown;
  if (text) {
    try {
      body = parseJSON(text);
    } catch {
      // The HTTP status classifies an error with a non-JSON body.
    }
  }
  return responseError(response, body, oauth);
}
/**
 * The longest Retry-After a retry waits out, in seconds. A longer one ends the retries: the
 * response is the answer, as the error its status maps to.
 */
const RETRY_AFTER_CEILING_SECONDS = 60;
function retryDelayMs(
  meta: Metadata,
  options: ClientOptions,
  attempt: number,
): number {
  return (
    Math.max(meta.retry?.baseDelayMs ?? 1000, options.baseDelayMs ?? 0) *
    2 ** attempt
  );
}
async function waitForRetry(ms: number, signal: AbortSignal): Promise<void> {
  const deadline = performance.now() + ms;
  do {
    try {
      await delay(
        Math.max(0, Math.ceil(deadline - performance.now())),
        undefined,
        {
          signal,
        },
      );
    } catch (cause) {
      signal.throwIfAborted();
      throw cause;
    }
  } while (performance.now() < deadline);
}
class Credentials {
  private refreshing?: Promise<void>;
  private generation = 0;
  constructor(readonly provider: TokenProvider) {}
  async token() {
    // An asynchronous read may return an old token after another request renews.
    const generation = this.generation;
    return {
      value: await this.provider.getToken(),
      generation,
    };
  }
  async refresh(generation: number) {
    if (!this.provider.refresh || generation !== this.generation) return;
    this.refreshing ??= Promise.resolve()
      .then(() => this.provider.refresh!())
      .then(() => {
        this.generation++;
      })
      .catch((cause: unknown) => {
        throw new HeyError(
          "auth_required",
          "HEY credentials could not be refreshed",
          0,
          false,
          "",
          "Re-authenticate with HEY",
          { cause },
        );
      })
      .finally(() => {
        this.refreshing = undefined;
      });
    await this.refreshing;
  }
}
/**
 * A timeout that runs only while nothing moves: each piece of a download starts it again, so
 * a long file on a slow link is never cut off for being long.
 */
class StallTimer {
  private readonly controller = new AbortController();
  private timer: ReturnType<typeof setTimeout>;
  constructor(private readonly ms: number) {
    this.timer = this.start();
  }
  get signal(): AbortSignal {
    return this.controller.signal;
  }
  touch(): void {
    clearTimeout(this.timer);
    this.timer = this.start();
  }
  stop(): void {
    clearTimeout(this.timer);
  }
  private start(): ReturnType<typeof setTimeout> {
    return setTimeout(
      () =>
        this.controller.abort(
          new DOMException("The download went quiet", "TimeoutError"),
        ),
      this.ms,
    );
  }
}
/**
 * Writes a download's body to `destination` as it arrives and closes it; answers the bytes
 * written. A failure aborts `destination`, and is retryable only while nothing was handed to it:
 * a write that fails may have taken part of its chunk. Reading the body and writing it both give
 * way to `signal`, so a timeout or the caller's cancellation ends a download stuck on either,
 * whatever `fetch` handed back.
 */
async function writeTo(
  destination: WritableStream<Uint8Array>,
  response: Response,
  signal: AbortSignal,
  stall: StallTimer,
): Promise<number> {
  const writer = destination.getWriter();
  const reader = response.body?.getReader();
  const aborted = new Promise<never>((_, reject) => {
    if (signal.aborted) reject(signal.reason);
    signal.addEventListener("abort", () => reject(signal.reason), { once: true });
  });
  aborted.catch(() => {});
  let written = 0;
  let handedOver = false;
  try {
    while (reader) {
      const { done, value } = await Promise.race([reader.read(), aborted]);
      if (done) break;
      stall.touch();
      if (value.byteLength > 0) handedOver = true;
      await Promise.race([writer.write(value), aborted]);
      written += value.byteLength;
      stall.touch();
    }
    await Promise.race([writer.close(), aborted]);
    return written;
  } catch (cause) {
    reader?.cancel().catch(() => {});
    writer.abort(cause).catch(() => {});
    const reason = signal.aborted ? signal.reason : cause;
    throw new HeyError(
      "network",
      "The download failed part way",
      response.status,
      !handedOver,
      response.headers.get("X-Request-Id") ?? "",
      "",
      { cause: reason },
    );
  }
}
class HttpTransport implements Transport {
  readonly base: URL;
  readonly fetch: typeof globalThis.fetch;
  readonly maxPages: number;
  readonly maxBytes: number;
  readonly timeout: number;
  accountId?: number | bigint;
  identity?: Identity;
  private readonly cache = new Map<
    string,
    { text: string; headers: Headers }
  >();
  constructor(
    readonly options: ClientOptions,
    readonly credentials: Credentials,
    /** The jar and key support, shared by every transport of the client and its derived clients. */
    readonly consistency: Consistency,
  ) {
    this.base = secureURL(options.baseUrl ?? "https://app.hey.com");
    if (this.base.search || !["", "/"].includes(this.base.pathname))
      throw new HeyError(
        "usage",
        "baseUrl must be an origin without a path or query",
      );
    this.fetch = options.fetch ?? globalThis.fetch;
    this.maxPages = options.maxPages ?? 100;
    this.maxBytes = options.maxResponseBodyBytes ?? 16 * 1024 * 1024;
    this.timeout = options.timeoutMs ?? 30_000;
    for (const value of [this.maxPages, this.maxBytes, this.timeout])
      if (!Number.isSafeInteger(value) || value <= 0)
        throw new HeyError("usage", "Limits must be positive safe integers");
    if (this.timeout > 2_147_483_647)
      throw new HeyError(
        "usage",
        "timeoutMs exceeds the reliable Node.js timer maximum",
      );
    if (
      options.maxRetries !== undefined &&
      (!Number.isSafeInteger(options.maxRetries) || options.maxRetries < 0)
    )
      throw new HeyError("usage", "maxRetries must be a nonnegative integer");
    if (
      options.baseDelayMs !== undefined &&
      (!Number.isSafeInteger(options.baseDelayMs) ||
        options.baseDelayMs < 0 ||
        options.baseDelayMs > 2_147_483_647)
    )
      throw new HeyError(
        "usage",
        "baseDelayMs must be a nonnegative reliable timer duration",
      );
  }
  url(operation: OperationName, input: RawInput, options: RequestOptions): URL {
    const meta: Metadata = operationMetadata[operation];
    assertSafeNumbers(input);
    let path = meta.path;
    for (const p of meta.parameters) {
      const value = (p.in === "path" ? input.path : input.query)?.[p.name];
      if (p.required && (value === undefined || value === null || value === ""))
        throw new HeyError("usage", `Missing ${p.in} parameter ${p.name}`);
      if (p.in !== "path") continue;
      if (
        p.type === "integer" &&
        !(
          (typeof value === "number" && Number.isSafeInteger(value)) ||
          typeof value === "bigint"
        )
      )
        throw new HeyError("usage", `${p.name} must be an integer`);
      const label = String(value);
      if (
        !label ||
        label === "." ||
        label === ".." ||
        /[/\\%?#\x00-\x1f]/.test(label)
      )
        throw new HeyError("usage", `Unsafe path parameter ${p.name}`);
      path = path.replace(`{${p.name}}`, encodeURIComponent(label));
    }
    if (
      options.format === "json" &&
      meta.responseMediaType !== "text/html" &&
      !meta.download &&
      !path.endsWith(".json")
    )
      path += ".json";
    const url = new URL(path, this.base);
    for (const [name, value] of Object.entries(input.query ?? {})) {
      if (value === undefined || value === null || value === "") continue;
      if (!meta.parameters.some((p) => p.in === "query" && p.name === name))
        throw new HeyError("usage", `Unknown query parameter ${name}`);
      url.searchParams.set(name, String(value));
    }
    return url;
  }
  async execute<K extends OperationName>(
    operation: K,
    input: OperationInput<K>,
    options: RequestOptions = {},
  ): Promise<OperationResponse<K>> {
    return this.request(
      operation,
      this.url(operation, input, options),
      input,
      options,
    ) as Promise<OperationResponse<K>>;
  }
  /**
   * Writes the file `operation` answers to `destination` as it arrives, and closes it once the
   * file is whole. Bounded wherever no bytes move, never as a whole: the client's timeout ends
   * it only once HEY has sent nothing for that long, so a large file on a slow link still
   * arrives. A failure before HEY answers is resent as any read's is; once the file has begun,
   * nothing is resent, `destination` is aborted, and the error is retryable only while no byte
   * has reached it.
   */
  async download<K extends OperationName>(
    operation: K,
    input: OperationInput<K>,
    destination: WritableStream<Uint8Array>,
    options: RequestOptions = {},
  ): Promise<DownloadResponse> {
    if (!(operationMetadata[operation] as Metadata).download)
      throw new HeyError("usage", `${operation} answers no file to download`);
    const answer = await this.request(
      operation,
      this.url(operation, input, options),
      input,
      options,
      destination,
    );
    return {
      written: answer.data as number,
      status: answer.status,
      headers: answer.headers,
    };
  }
  async request(
    operation: OperationName,
    url: URL,
    input: RawInput,
    options: RequestOptions,
    destination?: WritableStream<Uint8Array>,
    probe = false,
  ): Promise<ApiResponse<unknown>> {
    const meta: Metadata = operationMetadata[operation];
    url = sameOriginURL(url.href, this.base);
    // An account scope filters what the caller's identity sees; an unsigned request has none.
    if (this.accountId !== undefined && !meta.unsigned)
      url.searchParams.set("filtered_account_id", String(this.accountId));
    if (meta.bodyRequired && input.body === undefined)
      throw new HeyError("usage", `Missing body for ${operation}`);
    // A caller's key is checked only where it would be sent: every other call ignores it.
    if (
      options.idempotencyKey !== undefined &&
      meta.method === "POST" &&
      !meta.safe &&
      !meta.unsigned &&
      !isCarriableIdempotencyKey(options.idempotencyKey)
    )
      throw new HeyError(
        "usage",
        "idempotencyKey must be 1 to 257 characters, each 0x20 to 0x7E",
      );
    let body = input.body;
    if (body && typeof body === "object" && this.accountId !== undefined) {
      const value = { ...body } as Record<string, unknown>;
      if (meta.actingSender && !value.acting_sender_id)
        value.acting_sender_id = this.senderId();
      if (meta.actingUser && !value.acting_user_id)
        value.acting_user_id = this.userId();
      body = value;
    }
    const encoded = body === undefined ? undefined : stringifyJSON(body);
    const stall = destination ? new StallTimer(this.timeout) : undefined;
    const signal = AbortSignal.any([
      stall?.signal ?? AbortSignal.timeout(this.timeout),
      ...(options.signal ? [options.signal] : []),
    ]);
    try {
      return await this.send(operation, meta, url, encoded, signal, destination, stall, options, probe);
    } finally {
      stall?.stop();
    }
  }
  private async send(
    operation: OperationName,
    meta: Metadata,
    url: URL,
    encoded: string | undefined,
    signal: AbortSignal,
    destination: WritableStream<Uint8Array> | undefined,
    stall: StallTimer | undefined,
    options: RequestOptions,
    probe: boolean,
  ): Promise<ApiResponse<unknown>> {
    // A create carries a key: the POST of an operation that is neither idempotent nor unsigned.
    // The caller's, or one minted here, once per call, before the first attempt and outside the
    // retry and refresh loops, so every attempt carries the same one.
    const keyed = meta.method === "POST" && !meta.safe && !meta.unsigned;
    const key = keyed ? (options.idempotencyKey ?? mintIdempotencyKey()) : undefined;
    // The create's one record: whether a request went out, and the key the latest carried.
    // Written as each request is handed to fetch, and its key cleared when HEY refuses the key
    // and the create goes again without it (a resend that may create what it sends all the
    // same).
    const sent: Sent = { wentOut: false, key: undefined };
    try {
      return await this.attempts(operation, meta, url, encoded, signal, destination, stall, options, probe, key, sent);
    } catch (error) {
      // The one exit a keyed create's failure leaves by, decided from the record alone.
      throw keyed ? decided(error, sent, signal, options.signal) : error;
    }
  }
  /** The probe: one GetIdentity, one attempt, no key, no token, only its key support read. */
  private async probe(signal: AbortSignal): Promise<void> {
    try {
      await this.request(
        "GetIdentity",
        this.url("GetIdentity", {}, {}),
        {},
        { signal, noRetry: true, noCache: true, freshness: "omit" },
        undefined,
        true,
      );
    } catch {
      // Its failure is discarded: the create's own surfaces.
    }
  }
  /** Whether a response answered from the API origin (one built by hand has no URL, and did). */
  private onOrigin(response: Response): boolean {
    if (!response.url) return true;
    try {
      return new URL(response.url).origin === this.base.origin;
    } catch {
      return false;
    }
  }
  private async attempts(
    operation: OperationName,
    meta: Metadata,
    url: URL,
    encoded: string | undefined,
    signal: AbortSignal,
    destination: WritableStream<Uint8Array> | undefined,
    stall: StallTimer | undefined,
    options: RequestOptions,
    probe: boolean,
    key: string | undefined,
    sent: Sent,
  ): Promise<ApiResponse<unknown>> {
    let refreshed = false;
    const mode: FreshnessMode =
      options.freshness === "require" || options.freshness === "omit"
        ? options.freshness
        : "automatic";
    const require =
      mode === "require" && (meta.method === "GET" || meta.method === "HEAD");
    // An open-world operation is never resent, whatever its retry block says.
    const openWorld = openWorldOperations.has(operation);
    // Set for the one resend without a minted key that HEY refused as unsupported.
    let keyless = false;
    let probed = false;
    // A call made with `noRetry` is resent only after a refreshed 401, which counts no retry; the
    // probe is sent once.
    const retries = options.noRetry || probe
      ? 0
      : Math.min(
          this.options.maxRetries ?? 3,
          Math.max(0, (meta.retry?.maxAttempts ?? 1) - 1),
        );
    // Read at each decision: a create is resent only under its key, to an origin that has said
    // it honours keys.
    const resendable = () =>
      meta.safe ||
      (key !== undefined &&
        !keyless &&
        !openWorld &&
        this.consistency.support === "honoured");
    // A GET or HEAD under `require` that maps to success must have been answered fresh.
    const confirm = (response: Response, status: number) => {
      if (!require) return;
      const freshness = this.onOrigin(response)
        ? freshnessOf(response.headers)
        : "unknown";
      if (freshness === "fresh") return;
      response.body?.cancel().catch(() => {});
      throw new NotConfirmedError(
        freshness,
        status,
        response.headers.get("X-Request-Id") ?? "",
      );
    };
    for (let attempt = 0; ; attempt++) {
      signal.throwIfAborted();
      const token = meta.unsigned
        ? undefined
        : await waitForCredentials(this.credentials.token(), signal);
      if (token && !token.value)
        throw new HeyError("auth_required", "A HEY access token is required");
      const headers = new Headers({
        Accept: meta.download ?? meta.responseMediaType ?? "application/json",
        "User-Agent": this.options.userAgent ?? USER_AGENT,
      });
      if (token) {
        try {
          headers.set("Authorization", `Bearer ${token.value}`);
        } catch {
          // Headers refuses a value carrying CR, LF or NUL with a TypeError that
          // quotes the value, so the refusal is passed on without it.
          throw new HeyError(
            "auth_required",
            "access token is not a valid header value",
          );
        }
      }
      if (encoded !== undefined)
        headers.set("Content-Type", "application/json");
      const sentKey = key !== undefined && !keyless ? key : undefined;
      if (sentKey !== undefined) headers.set("Idempotency-Key", sentKey);
      // The probe carries no token, and its answer counts for nothing but key support.
      if (!probe) this.consistency.begin(headers, meta.method, mode);
      const cacheKey = `${token ? createHash("sha256").update(token.value).digest("hex") : "unsigned"} ${url.href}`;
      const cacheable =
        this.options.cache &&
        !options.noCache &&
        meta.method === "GET" &&
        !destination;
      const cached = cacheable ? this.cache.get(cacheKey) : undefined;
      if (cached) headers.set("If-None-Match", cached.headers.get("ETag")!);
      let response: Response;
      signal.throwIfAborted();
      // Handed to fetch: as far as the record knows, it went out.
      sent.wentOut = true;
      sent.key = sentKey;
      try {
        response = await this.fetch(url, {
          method: meta.method,
          headers,
          body: encoded,
          signal,
          redirect: "manual",
        });
      } catch (cause) {
        signal.throwIfAborted();
        // A create whose answer was lost while nothing is known of the origin's keys sends one
        // probe, when the call would resend that failure on an origin that honours them.
        if (
          sentKey !== undefined &&
          !openWorld &&
          !probed &&
          attempt < retries &&
          this.consistency.support === "unknown" &&
          mayHaveBeenSent(cause)
        ) {
          probed = true;
          await this.probe(signal);
          signal.throwIfAborted();
        }
        if (resendable() && attempt < retries) {
          const ms = retryDelayMs(meta, this.options, attempt);
          if (ms <= 2_147_483_647) {
            await waitForRetry(ms, signal);
            continue;
          }
        }
        // Mutations are not replayed after an ambiguous network failure.
        networkFailure(cause, signal);
      }
      // Every answer from the API origin, before anything reads it: its key support and its
      // token.
      if (this.onOrigin(response)) {
        if (!probe) this.consistency.end(response);
        else this.consistency.observe(response);
      }
      if (
        meta.noRedirect &&
        response.status >= 300 &&
        response.status < 400 &&
        !(response.status === 304 && cached)
      ) {
        // The unread body is released without waiting on it: a fetch that tees or clones its
        // responses can hold a cancel pending past anything the request's timeout bounds, and
        // the redirect is the answer whether releasing it succeeds or fails.
        response.body?.cancel().catch(() => {});
        throw responseError(response, undefined, false, String(url));
      }
      // No redirect is followed, so a 3xx is the answer in its status and Location, and its
      // body is no part of it. Reading it anyway turned one cut off into a network failure,
      // hiding the 303 that says an undo or a restore went through: a caller who tried the
      // undo again would call back the next held message.
      if (
        response.status >= 300 &&
        response.status < 400 &&
        response.status !== 304
      ) {
        response.body?.cancel().catch(() => {});
        if (meta.emptyOn?.includes(response.status)) {
          confirm(response, response.status);
          return {
            data: undefined,
            status: response.status,
            headers: response.headers,
          };
        }
        throw responseError(response, undefined, false, String(url));
      }
      if (destination && response.status >= 200 && response.status < 300) {
        // Judged before a byte reaches the destination.
        confirm(response, response.status);
        return {
          data: await writeTo(destination, response, signal, stall!),
          status: response.status,
          headers: response.headers,
        };
      }
      let text: string;
      // An error's body is read to a prefix of at most 1 MiB, the status keeping its
      // mapping; a success's is refused past maxResponseBodyBytes. A token exchange or
      // revocation is held to 1 MiB on any status, as the OAuth helpers are.
      const errorBody = response.status >= 400;
      const limit =
        errorBody || meta.unsigned
          ? Math.min(this.maxBytes, MAX_ERROR_BODY_BYTES)
          : this.maxBytes;
      try {
        text = errorBody
          ? await readPrefix(response, limit, signal)
          : await readBounded(response, limit, signal);
      } catch (error) {
        signal.throwIfAborted();
        // An operation whose work is done once HEY answers a success reads a 2xx body it
        // could not hold, or lost mid-read, as no body: the write went through either way.
        // An error's body lost the same way is still the status's error: thrown bare, the
        // read's failure reached the caller with no status, and a 404 or a 401 read as the
        // connection dropping.
        // A body refused for its size already carries the status, and says why it is missing.
        const lenient =
          meta.lenientSuccess &&
          response.status >= 200 &&
          response.status < 300;
        const tooLarge =
          error instanceof HeyError && error.code === "response_too_large";
        if (!lenient && (response.status < 400 || tooLarge)) throw error;
        text = "";
      }
      if (
        response.status === 401 &&
        token &&
        !refreshed &&
        this.credentials.provider.refresh
      ) {
        refreshed = true;
        signal.throwIfAborted();
        await waitForCredentials(
          this.credentials.refresh(token.generation),
          signal,
        );
        continue;
      }
      // An idempotency refusal names itself in the error body's `code`.
      const refusal =
        sentKey !== undefined && [400, 409, 410].includes(response.status)
          ? refusalCode(parseQuietly(text))
          : undefined;
      if (
        resendable() &&
        attempt < retries &&
        ((meta.retry?.retryOn ?? [429, 503]).includes(response.status) ||
          (response.status === 409 && refusal === "idempotency_in_progress"))
      ) {
        const retryAfter = response.headers.get("Retry-After");
        let ms = retryDelayMs(meta, this.options, attempt);
        if (retryAfter !== null) {
          const value = retryAfter.trim();
          // The server's wait, in milliseconds, when it names one.
          let asked: number | undefined;
          if (/^\d+$/.test(value)) asked = Number(value) * 1000;
          else {
            const parsed = Date.parse(value) - Date.now();
            if (Number.isFinite(parsed) && parsed >= 0) asked = parsed;
          }
          // A wait past the ceiling is not taken and the request is not resent: the answer
          // is the error its status maps to, now. Waiting the ceiling and resending early
          // would go against what the server asked.
          if (asked !== undefined && !(asked <= RETRY_AFTER_CEILING_SECONDS * 1000))
            throw responseErrorFromText(response, text, meta.oauthErrors);
          if (asked !== undefined) ms = Math.max(ms, asked);
        }
        // Never retry earlier than Retry-After, nor overflow the platform timer.
        if (ms > 2_147_483_647)
          throw responseErrorFromText(response, text, meta.oauthErrors);
        // The monotonic wait keeps configured and server delays as minimums.
        await waitForRetry(ms, signal);
        continue;
      }
      if (sentKey !== undefined && isOutcomeUnknownRefusal(response.status, refusal))
        throw new OutcomeUnknownError(
          sentKey,
          response.status,
          response.headers.get("X-Request-Id") ?? "",
        );
      // HEY takes no key for the operation and ran nothing: a minted key's create goes once
      // more without it, a new request, never retried. A caller's key fails as any 400, and so
      // does an open-world create's, which is never resent.
      if (
        sentKey !== undefined &&
        options.idempotencyKey === undefined &&
        !openWorld &&
        response.status === 400 &&
        refusal === "idempotency_unsupported"
      ) {
        keyless = true;
        sent.key = undefined;
        continue;
      }
      if (meta.emptyOn?.includes(response.status)) {
        confirm(response, response.status);
        return {
          data: undefined,
          status: response.status,
          headers: response.headers,
        };
      }
      let responseHeaders = response.headers;
      let status = response.status;
      if (status === 304 && cached) {
        text = cached.text;
        responseHeaders = new Headers(cached.headers);
        response.headers.forEach((v, k) => responseHeaders.set(k, v));
        status = 200;
      }
      let data: unknown;
      const successful = status >= 200 && status < 300;
      if (text && successful && meta.responseMediaType === "text/html")
        data = text;
      else if (text) {
        try {
          data = parseJSON(text);
        } catch (cause) {
          if (successful && !meta.lenientSuccess)
            throw new HeyError(
              "api_error",
              "Invalid JSON response",
              status,
              false,
              responseHeaders.get("X-Request-Id") ?? "",
              "",
              { cause },
            );
        }
      }
      if (status < 200 || status >= 300)
        throw responseError(response, data, meta.oauthErrors);
      confirm(response, status);
      // A stale answer is returned but never stored, and the entry already held stays.
      if (cacheable && status === 200 && freshnessOf(response.headers) !== "stale") {
        if (
          responseHeaders.has("ETag") &&
          !/no-store/i.test(responseHeaders.get("Cache-Control") ?? "")
        ) {
          if (this.cache.size >= 100)
            this.cache.delete(this.cache.keys().next().value!);
          this.cache.set(cacheKey, {
            text,
            headers: new Headers(responseHeaders),
          });
        } else this.cache.delete(cacheKey);
      }
      if (meta.method !== "GET") this.cache.clear();
      const link = nextLink(responseHeaders.get("Link"));
      const next = link ? sameOriginURL(link, url) : undefined;
      const count = responseHeaders.get("X-Total-Count");
      return {
        data,
        status,
        headers: responseHeaders,
        nextUrl: next?.href,
        nextPage: next?.searchParams.get("page") ?? undefined,
        totalCount:
          count && /^\d+$/.test(count)
            ? (parseJSON(count) as number | bigint)
            : undefined,
      };
    }
  }
  senderId(): number | bigint {
    const senders =
      this.identity?.senders?.filter(
        (s) => String(s.account_id) === String(this.accountId),
      ) ?? [];
    const sender = senders.find((s) => s.default) ?? senders[0];
    if (!sender?.id)
      throw new HeyError("not_found", "No sender for selected account");
    return sender.id;
  }
  userId(): number | bigint {
    const user = this.identity?.all_users?.find(
      (u) => String(u.account_id) === String(this.accountId),
    );
    if (!user?.id)
      throw new HeyError("not_found", "No user for selected account");
    return user.id;
  }
}

/** Full modeled HEY API. Operations and their input/output types are generated. */
export class HeyClient extends GeneratedOperations {
  private http: HttpTransport;
  constructor(options: ClientOptions) {
    // A forgotten token is caught here rather than on the first send; a client meant to hold
    // none says so with NoCredentials.
    if (
      typeof options?.token !== "string" &&
      typeof options?.token?.getToken !== "function"
    )
      throw new HeyError(
        "usage",
        "token is required: an access token, a TokenProvider, or NoCredentials",
      );
    const provider =
      typeof options.token === "string"
        ? { getToken: () => options.token as string }
        : options.token;
    const http = new HttpTransport(
      { ...options },
      new Credentials(provider),
      new Consistency(),
    );
    super(http);
    this.http = http;
  }
  get accountId() {
    return this.http.accountId;
  }
  /**
   * The client's read-your-writes tokens, shared with every client `forAccount` derives from
   * it: `tokens()`, `absorb(token)` and `clear()`, for traffic the SDK does not send.
   */
  get freshAfter(): FreshAfterJar {
    const jar = this.http.consistency.jar;
    return {
      tokens: () => jar.tokens(),
      absorb: (token: string) => jar.absorb(token),
      clear: () => jar.clear(),
    };
  }
  /** Verifies linked-account access once; scope is mail filtering, not authorization. */
  async forAccount(
    accountId: number | bigint,
    options?: RequestOptions,
  ): Promise<HeyClient> {
    assertSafeNumbers(accountId);
    if (
      (typeof accountId !== "bigint" && !Number.isInteger(accountId)) ||
      accountId <= 0
    )
      throw new HeyError("usage", "Account ID must be a positive integer");
    const root = new HttpTransport(
      this.http.options,
      this.http.credentials,
      this.http.consistency,
    );
    const { data: identity } = await root.execute("GetIdentity", {}, options);
    if (
      !identity?.accounts?.some(
        (a) =>
          String(a.id) === String(accountId) &&
          (a.status === "active" ||
            (a.status === "inactive" &&
              ["work", "domains"].includes(a.purpose ?? ""))),
      )
    )
      throw new HeyError("not_found", "Accessible account not found");
    const client = new HeyClient(this.http.options);
    // Share the provider and refresh single-flight, and the jar and key support (one identity
    // on one origin), never mutable account state or cache.
    const scoped = new HttpTransport(
      this.http.options,
      this.http.credentials,
      this.http.consistency,
    );
    scoped.accountId = accountId;
    scoped.identity = identity;
    client.http = scoped;
    client.transport = scoped;
    return client;
  }
  /**
   * Resolves a HEY URL from outside the program (a tapped link, a notification's target, an
   * `app_url`) to the modeled read it addresses, by docs/url-resolution.md's algorithm. Pure and
   * synchronous: it sends nothing. URLs count as this client's HEY on the base URL's origin and
   * on any of `options.origins`; a malformed origin throws HeyError `usage`, and every other
   * outcome is a value.
   */
  resolveUrl(url: string, options?: ResolveUrlOptions): ResolvedUrl {
    // The base URL as configured and as the transport normalized it: both name this
    // client's origin (a configured http://127.1:3000 is sent to 127.0.0.1:3000).
    return resolveUrl(
      [
        this.http.options.baseUrl ?? "https://app.hey.com",
        this.http.base.origin,
      ],
      url,
      options,
    );
  }
  accountSenderId(): number | bigint {
    return this.http.senderId();
  }
  accountUserId(): number | bigint {
    return this.http.userId();
  }
  /** Yields complete response pages, preserving envelopes and sync bookmarks. */
  async *pages<K extends OperationName>(
    operation: K,
    input: OperationInput<K>,
    options: RequestOptions = {},
  ): AsyncGenerator<OperationResponse<K>> {
    const meta: Metadata = operationMetadata[operation];
    if (meta.pagination?.style !== "link")
      throw new HeyError(
        "usage",
        `${operation} is not Link-paginated; window reads are single requests`,
      );
    let url: URL | undefined = this.http.url(operation, input, options);
    const seen = new Set<string>();
    for (let page = 0; url && page < this.http.maxPages; page++) {
      if (seen.has(url.href))
        throw new HeyError("api_error", "Pagination cycle detected");
      seen.add(url.href);
      const result = (await this.http.request(
        operation,
        url,
        input,
        options,
      )) as OperationResponse<K>;
      yield result;
      const next = result.nextUrl ? new URL(result.nextUrl) : undefined;
      if (
        next &&
        meta.pagination.pageParameter &&
        !next.searchParams.has(meta.pagination.pageParameter)
      )
        return;
      url = next;
    }
    if (url) throw new HeyError("api_error", "Pagination exceeded maxPages");
  }
  /**
   * PUT to a self-authenticating Active Storage URL, without HEY auth/account filter.
   *
   * The PUT is bounded wherever no bytes move, never as a whole, so a large file on a slow
   * link still goes; `timeoutMs` does not bound it, and neither does the client's `fetch`
   * carry it (it goes on the SDK's own node:http(s) transport). It gets 30 seconds to
   * connect and 10 for the TLS handshake (through a proxy, the proxy's connection, its
   * CONNECT and the handshake share the 30), then two minutes in which the socket takes no
   * byte of the file, the storage service doesn't answer once the file is sent, or its
   * answer delivers no byte. A bound lapsing fails the upload as a retryable `network`
   * HeyError naming the phase ("stalled: no bytes moved for 2m while sending the file"),
   * never as an AbortError. The PUT is sent once, as any failure of it is. Once the status
   * has come it is the answer: a 2xx is stored even if the answer's body then stalls.
   * `signal` cancels it. One exception: whenever a proxy is in play (any of HTTP(S)_PROXY,
   * http(s)_proxy or NODE_USE_ENV_PROXY in the environment, or a `proxyEnv` on Node's global
   * agents), the PUT goes through the client's `fetch`, which chooses the proxy, without
   * `timeoutMs`: fetch's own connect bounds apply, and the answer's body is read under the
   * two-minute stall bound. Fetch reports no send progress, so the sending itself has no SDK
   * bound there.
   */
  async uploadBytes(
    upload: components["schemas"]["DirectUpload"],
    bytes: Uint8Array,
    options: RequestOptions = {},
  ): Promise<void> {
    const target = upload.direct_upload;
    if (!target?.url)
      throw new HeyError("usage", "Missing direct upload target");
    const url = secureURL(target.url);
    // Plain http is the local development server's, so it is taken for storage only when the
    // client itself talks to HEY over plain http; under an https baseUrl it is refused.
    if (url.protocol === "http:" && this.http.base.protocol !== "http:")
      throw new HeyError(
        "usage",
        "The direct upload's URL must use HTTPS when baseUrl does",
      );
    let headers: Headers;
    try {
      headers = new Headers(target.headers);
      // Headers lets through control characters that node:http refuses, which would
      // otherwise surface as a retryable network failure carrying that refusal.
      headers.forEach((value, name) => validateHeaderValue(name, value));
    } catch {
      // Either refuses a name or value it cannot send with a TypeError that names it, and
      // HEY named these, so the refusal is passed on without it.
      throw new HeyError(
        "api_error",
        "The direct upload names a header that is not a valid header",
      );
    }
    headers.delete("Authorization");
    headers.delete("Cookie");
    // One copy of the caller's bytes, taken now: the PUT reads them as the socket takes
    // them, and the upload was reserved against their checksum, so a caller changing its
    // array while the PUT is in flight must not change what is sent.
    // An already-cancelled upload rejects before that copy is made.
    options.signal?.throwIfAborted();
    const body = new Uint8Array(bytes);
    // Departure: with any proxy in play the PUT stays on fetch, which picks the proxy,
    // rather than the SDK's agent emulating that choice.
    if (proxyInPlay())
      return this.putThroughFetch(url, headers, body, options.signal);
    // Sent once, as ever: a stall is a network error like any other failure of the PUT,
    // and, like one, it is not resent.
    await putToStorage(url, headers, body, this.http.maxBytes, options.signal);
  }

  /**
   * The storage PUT on the client's fetch, used when a proxy is in play: no whole-request
   * cap, fetch's own connect bounds, and a 2xx answer's body read under the stall bound.
   */
  private async putThroughFetch(
    url: URL,
    headers: Headers,
    body: Uint8Array<ArrayBuffer>,
    callerSignal?: AbortSignal,
  ): Promise<void> {
    callerSignal?.throwIfAborted();
    let response: Response;
    try {
      response = await this.http.fetch(url, {
        method: "PUT",
        headers,
        body,
        redirect: "manual",
        signal: callerSignal,
      });
    } catch (cause) {
      networkFailure(cause, callerSignal);
    }
    if (!response.ok) {
      // The status is the error, whatever becomes of the body, which is let go unread. The
      // cancellation is not waited on: on a caller's fetch it may never settle.
      response.body?.cancel().catch(() => {});
      throw storageResponseError(response);
    }
    try {
      await drainStorageAnswer(response, this.http.maxBytes, callerSignal);
    } catch (cause) {
      networkFailure(cause, callerSignal);
    }
  }
}
