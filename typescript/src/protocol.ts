import type { FreshnessMode } from "./consistency.js";
import type { operations } from "./generated/schema.js";
export type OperationName = keyof operations;
type Parameters<T> = T extends { parameters: infer P }
  ? {
      [K in keyof P as K extends "path" | "query"
        ? [NonNullable<P[K]>] extends [never]
          ? never
          : K
        : never]: P[K];
    }
  : {};
type Body<T> = T extends {
  requestBody: { content: { "application/json": infer B } };
}
  ? { body: B }
  : {};
export type OperationInput<K extends OperationName> = Parameters<
  operations[K]
> &
  Body<operations[K]>;
type Content<T> = T extends { content: { "application/json": infer C } }
  ? C
  : T extends { content: { "text/html": infer C } }
    ? C
    : undefined;
type Success<T> = {
  [K in keyof T]: K extends string | number
    ? `${K}` extends `2${string}`
      ? Content<T[K]>
      : never
    : never;
}[keyof T];
export type OperationData<K extends OperationName> = Success<
  operations[K]["responses"]
>;
export type OperationResponse<K extends OperationName> = ApiResponse<
  OperationData<K>
>;
/**
 * How one call is sent, without a client of its own for it: every generated operation takes
 * them last. They reach every request the call makes (each attempt, the resend after a
 * refreshed 401, and each page `pages` reads) and nothing past it. Each option can only take
 * something away from how the client would send the call, never add to it: none makes the
 * client resend a request it would not have resent, or answer from a cache it would not have
 * consulted. `{}` changes nothing. (`freshness: "require"` can turn an answer into an error; it
 * still sends nothing the client would not have.)
 */
export interface RequestOptions {
  signal?: AbortSignal;
  /** Request Rails' explicit .json representation using the generated route. */
  format?: "json";
  /**
   * Keeps the call's reads away from the response cache: nothing is looked up, no
   * `If-None-Match` is sent from it, and nothing the call reads is stored. For a read whose
   * ETag covers less than the body it answers, which a 304 must not answer from what the
   * cache holds. A client without a cache is unchanged by it.
   */
  noCache?: boolean;
  /**
   * Sends each request of the call once on a failure the client would otherwise resend: a
   * retryable status (429, 503 and the like) or no answer at all. A 401 that a credential
   * refresh answered is still sent once more, since HEY did not act on it. For a write that
   * must not go out twice even where its operation's policy would resend it.
   */
  noRetry?: boolean;
  /**
   * Whether the call's reads carry the client's read-your-writes tokens, and whether they must
   * come back confirmed (docs/write-consistency.md). `"automatic"`, the default, sends the live
   * tokens on every GET and HEAD. `"require"` also fails a GET or HEAD whose answer maps to
   * success unless HEY said `Freshness: fresh`, with `NotConfirmedError`: that is how a writer
   * confirms its write, and it is the one option that turns an answer into an error. It is
   * ignored on any other method, and never resends anything. `"omit"` sends no token (a
   * background poller); what the call's responses carry is still captured.
   */
  freshness?: FreshnessMode;
  /**
   * The `Idempotency-Key` a create sends, exactly as given on every attempt: for an app that
   * queues a write and persists the key with it. 1 to 257 characters, each 0x20 to 0x7E, or the
   * call fails `usage` before anything is sent. Without it the SDK mints a UUIDv7 per call.
   * Only a POST of an operation that is not idempotent sends a key.
   */
  idempotencyKey?: string;
}
export interface ApiResponse<T> {
  /** Empty-on status and empty successful responses have no data. */
  data: T | undefined;
  status: number;
  headers: Headers;
  totalCount?: number | bigint;
  nextPage?: string;
  /** Validated same-origin URL; sync bookmarks in data are never followed. */
  nextUrl?: string;
}
/** A download's answer: the bytes written to its destination, and the status and headers they came with. */
export interface DownloadResponse {
  written: number;
  status: number;
  headers: Headers;
}
export interface Transport {
  execute<K extends OperationName>(
    operation: K,
    input: OperationInput<K>,
    options?: RequestOptions,
  ): Promise<OperationResponse<K>>;
  download<K extends OperationName>(
    operation: K,
    input: OperationInput<K>,
    destination: WritableStream<Uint8Array>,
    options?: RequestOptions,
  ): Promise<DownloadResponse>;
}
