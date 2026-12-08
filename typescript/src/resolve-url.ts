// URL resolution (docs/url-resolution.md).
//
// resolveUrl answers one question about a HEY URL from outside the program (a tapped link, a
// notification's target, an app_url): which modeled read does it address? It is offline and
// never guesses. The paths it knows come from the generated route table
// (resource-routes.gen.ts, emitted from the spec's @heyResourceRoute traits); this file is only
// the matching algorithm, read by hand from the string as written: no URL parser and no regular
// expression. It sends nothing, reads nothing and calls no hook.

import { HeyError } from "./errors.js";
import {
  RESOURCE_ROUTES,
  type ResourceKind,
  type ResourceRoute,
} from "./resource-routes.gen.js";

export type { ResourceKind } from "./resource-routes.gen.js";

/**
 * One label of a {@link ResourceRef}, named as the operation names it: an integer id (1 to
 * 2^63 - 1, a number while it is safe and a bigint past that, as the SDK reads ids from JSON and
 * as the generated reads take them), or for a calendar read's day, week or year a date written
 * YYYY-MM-DD.
 */
export interface ResourceParam {
  readonly name: string;
  readonly value: number | bigint | string;
}

/**
 * A modeled read and the ids it takes. It is the address the URL spells, not a promise that the
 * record exists: the read finds out.
 */
export interface ResourceRef {
  readonly kind: ResourceKind;
  /** The generated operation id, e.g. "GetTopic". */
  readonly operation: string;
  /** The operation's path labels, in the operation's order. */
  readonly params: readonly ResourceParam[];
  /**
   * The entry the page was opened scrolled to ("#__entry_<id>"): an unverified focus id of
   * unknown kind. Absent when the URL has none.
   */
  readonly anchor?: number | bigint;
}

/**
 * What a URL turned out to be (docs/url-resolution.md "Result"). Every outcome is a value; only a
 * malformed `origins` entry throws.
 */
export type ResolvedUrl =
  | { readonly outcome: "resource"; readonly resource: ResourceRef }
  /** This client's HEY, but no modeled read. */
  | { readonly outcome: "unrecognized" }
  /** Not one of this client's HEY origins. */
  | { readonly outcome: "foreign" }
  /** Not a URL the resolver will read. */
  | { readonly outcome: "invalid" };

export interface ResolveUrlOptions {
  /**
   * Origins whose URLs count as this client's HEY beyond the base URL's own: a staging or local
   * HEY's, say. Each must be a scheme and an authority with no path, and use https unless its
   * host is localhost, 127.0.0.1 or under .localhost.
   */
  origins?: readonly string[];
}

/** 2^63 - 1, the largest id the generated reads take: HEY's ids are int64. */
const MAX_RESOLVED_ID = 9223372036854775807n;

type Authority = { scheme: string; host: string; port: string; rest: string };

function asciiLower(s: string): string {
  let out = "";
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    out += c >= 0x41 && c <= 0x5a ? String.fromCharCode(c + 0x20) : s.charAt(i);
  }
  return out;
}

function isDigit(c: number): boolean {
  return c >= 0x30 && c <= 0x39;
}

function allASCIIDigits(s: string): boolean {
  for (let i = 0; i < s.length; i++)
    if (!isDigit(s.charCodeAt(i))) return false;
  return true;
}

function isASCIIHex(c: number): boolean {
  return isDigit(c) || (c >= 0x61 && c <= 0x66) || (c >= 0x41 && c <= 0x46);
}

/** Step 1a: a character at or below U+0020, U+007F or above, or a backslash. */
function hasForbiddenChar(s: string): boolean {
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    if (c <= 0x20 || c >= 0x7f || c === 0x5c) return true;
  }
  return false;
}

/** The index of the first of chars in s, or -1. */
function indexOfAny(s: string, chars: string): number {
  for (let i = 0; i < s.length; i++) if (chars.includes(s.charAt(i))) return i;
  return -1;
}

function validPort(p: string): boolean {
  if (p.length === 0 || p.length > 5 || !allASCIIDigits(p)) return false;
  const n = Number(p);
  return n >= 1 && n <= 65535;
}

function validHost(h: string): boolean {
  if (h === "") return false;
  for (const label of h.split(".")) {
    if (label === "" || label.startsWith("-") || label.endsWith("-"))
      return false;
    for (let i = 0; i < label.length; i++) {
      const c = label.charCodeAt(i);
      const ok =
        (c >= 0x61 && c <= 0x7a) ||
        (c >= 0x41 && c <= 0x5a) ||
        isDigit(c) ||
        c === 0x2d;
      if (!ok) return false;
    }
  }
  return true;
}

/**
 * Step 1b: the lowercased scheme, the host and optional port of a string as written, and what
 * follows the authority.
 */
function splitAuthority(s: string): Authority | undefined {
  const lower = asciiLower(s);
  let scheme: string;
  let rest: string;
  if (lower.startsWith("https://")) {
    scheme = "https";
    rest = s.slice("https://".length);
  } else if (lower.startsWith("http://")) {
    scheme = "http";
    rest = s.slice("http://".length);
  } else return undefined;
  let authority = rest;
  const cut = indexOfAny(rest, "/?#");
  if (cut >= 0) {
    authority = rest.slice(0, cut);
    rest = rest.slice(cut);
  } else rest = "";
  let host = authority;
  let port = "";
  const colon = authority.indexOf(":");
  if (colon >= 0) {
    host = authority.slice(0, colon);
    port = authority.slice(colon + 1);
    if (!validPort(port)) return undefined;
  }
  if (!validHost(host)) return undefined;
  return { scheme, host, port, rest };
}

function isLocalHost(host: string): boolean {
  const h = asciiLower(host);
  return h === "localhost" || h === "127.0.0.1" || h.endsWith(".localhost");
}

/** An origin with its scheme and host lowercased and its port always written. */
function originKey({ scheme, host, port }: Authority): string {
  const p =
    port === "" ? (scheme === "https" ? "443" : "80") : String(Number(port));
  return `${scheme}://${asciiLower(host)}:${p}`;
}

/** acceptedOrigins: the base URL's origin and the caller's origins, each validated. */
function acceptedOrigins(
  bases: readonly string[],
  extra: readonly string[],
): Set<string> {
  const accepted = new Set<string>();
  for (const baseUrl of bases) {
    const base = splitAuthority(baseUrl);
    if (base) accepted.add(originKey(base));
  }
  for (const raw of extra) {
    const origin = typeof raw === "string" ? splitAuthority(raw) : undefined;
    if (
      origin === undefined ||
      (origin.rest !== "" && origin.rest !== "/") ||
      hasForbiddenChar(raw)
    )
      throw new HeyError(
        "usage",
        "resolver origin refused: it is not a scheme and authority with no path",
      );
    if (origin.scheme !== "https" && !isLocalHost(origin.host))
      throw new HeyError(
        "usage",
        "resolver origin refused: plain http is allowed only for localhost",
      );
    accepted.add(originKey(origin));
  }
  return accepted;
}

/**
 * An integer label: ASCII digits, no leading zero, 1 to 2^63 - 1. A number while it is safe and
 * a bigint past that, never rounded; past int64, none.
 */
function parseId(s: string): number | bigint | undefined {
  if (
    s === "" ||
    s.length > 19 ||
    s.charCodeAt(0) === 0x30 ||
    !allASCIIDigits(s)
  )
    return undefined;
  const n = BigInt(s);
  if (n > MAX_RESOLVED_ID) return undefined;
  return n <= BigInt(Number.MAX_SAFE_INTEGER) ? Number(n) : n;
}

/** A date label: YYYY-MM-DD naming a real proleptic Gregorian date in years 0001 to 9999. */
function parseDate(s: string): string | undefined {
  if (s.length !== 10 || s.charAt(4) !== "-" || s.charAt(7) !== "-")
    return undefined;
  const ys = s.slice(0, 4);
  const ms = s.slice(5, 7);
  const ds = s.slice(8, 10);
  if (!allASCIIDigits(ys + ms + ds)) return undefined;
  const y = Number(ys);
  const m = Number(ms);
  const d = Number(ds);
  if (y < 1 || m < 1 || m > 12 || d < 1) return undefined;
  const leap = (y % 4 === 0 && y % 100 !== 0) || y % 400 === 0;
  const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31][
    m - 1
  ]!;
  return d <= days ? s : undefined;
}

/** Matches segments against one table path (step 5), values in the operation's label order. */
function matchPath(
  pattern: string,
  segments: readonly string[],
  route: ResourceRoute,
): ResourceParam[] | undefined {
  const parts = pattern === "/" ? [] : pattern.slice(1).split("/");
  if (parts.length !== segments.length) return undefined;
  const values = new Map<string, number | bigint | string>();
  for (let i = 0; i < parts.length; i++) {
    const part = parts[i]!;
    const seg = segments[i]!;
    if (!part.startsWith("{")) {
      if (part !== seg) return undefined;
      continue;
    }
    const name = part.slice(1, -1);
    const label = route.labels.find((l) => l.name === name);
    const value = label?.date ? parseDate(seg) : parseId(seg);
    if (value === undefined) return undefined;
    values.set(name, value);
  }
  return route.labels.map((l) => ({
    name: l.name,
    value: values.get(l.name)!,
  }));
}

/** Steps 1 to 7. */
function resolve(raw: string, accepted: Set<string>): ResolvedUrl {
  const invalid: ResolvedUrl = { outcome: "invalid" };
  const unrecognized: ResolvedUrl = { outcome: "unrecognized" };

  // Step 1.
  if (typeof raw !== "string" || hasForbiddenChar(raw)) return invalid;
  const authority = splitAuthority(raw);
  if (!authority) return invalid;
  let path = authority.rest;
  let fragment = "";
  const hash = path.indexOf("#");
  if (hash >= 0) {
    fragment = path.slice(hash + 1);
    path = path.slice(0, hash);
  }
  const query = path.indexOf("?");
  if (query >= 0) path = path.slice(0, query);
  for (let i = 0; i < path.length; i++) {
    if (
      path.charAt(i) === "%" &&
      (i + 2 >= path.length ||
        !isASCIIHex(path.charCodeAt(i + 1)) ||
        !isASCIIHex(path.charCodeAt(i + 2)))
    )
      return invalid;
  }

  // Step 2.
  if (!accepted.has(originKey(authority))) return { outcome: "foreign" };

  // Step 3.
  let segments: string[] = [];
  if (path !== "" && path !== "/") {
    if (path.endsWith("/")) path = path.slice(0, -1);
    segments = path.slice(1).split("/");
    for (const seg of segments) {
      const lower = asciiLower(seg);
      const dots = lower.split("%2e").join(".");
      if (
        seg === "" ||
        dots === "." ||
        dots === ".." ||
        lower.includes("%2f") ||
        lower.includes("%5c")
      )
        return invalid;
    }
  }

  // Step 4.
  const last = segments.length - 1;
  if (last >= 0 && segments[last]!.endsWith(".json")) {
    segments[last] = segments[last]!.slice(0, -".json".length);
    if (segments[last] === "") return unrecognized;
  }

  // Step 5.
  for (const route of RESOURCE_ROUTES) {
    for (const pattern of route.paths) {
      const params = matchPath(pattern, segments, route);
      if (!params) continue;
      // Step 6.
      const anchor = fragment.startsWith("__entry_")
        ? parseId(fragment.slice("__entry_".length))
        : undefined;
      // Step 7.
      const resource: ResourceRef = {
        kind: route.kind,
        operation: route.operation,
        params,
        ...(anchor === undefined ? {} : { anchor }),
      };
      return { outcome: "resource", resource };
    }
  }
  return unrecognized;
}

/**
 * Resolves url to the modeled read it addresses, by docs/url-resolution.md's algorithm, against
 * baseUrl's origin and the caller's origins. Throws HeyError "usage" only for a malformed origin.
 * @internal
 */
export function resolveUrl(
  baseUrl: string | readonly string[],
  url: string,
  options?: ResolveUrlOptions,
): ResolvedUrl {
  // Only an omitted value defaults: a JavaScript caller's null is a malformed argument, and
  // a malformed origins argument is refused before the URL is read (step 0).
  if (
    options !== undefined &&
    (options === null ||
      (typeof options !== "object" && typeof options !== "function"))
  )
    throw new HeyError("usage", "resolver options must be an object");
  const given = options?.origins; // read once: a getter answers one value
  const origins = given === undefined ? [] : given;
  if (!Array.isArray(origins))
    throw new HeyError("usage", "resolver origins must be an array of strings");
  return resolve(
    url,
    acceptedOrigins(typeof baseUrl === "string" ? [baseUrl] : baseUrl, origins),
  );
}
