import assert from "node:assert/strict";
import { parseJSON, stringifyJSON } from "../../../typescript/src/security.js";

/** The SDK's decoded result as it re-encodes: what a read-modify-write would send back. */
export function reencode(value: unknown): unknown {
  return value === undefined ? undefined : parseJSON(stringifyJSON(value));
}

/** Fixture null and omission both represent a response without body bytes. */
export function serializeMockResponseBody(value: unknown): string | undefined {
  return value === null || value === undefined ? undefined : stringifyJSON(value);
}

function lookup(value: unknown, path: string): { present: boolean; value?: unknown } {
  let current = value;
  for (const key of path.split(".")) {
    if (
      current === null ||
      (typeof current !== "object" && typeof current !== "function") ||
      !Object.hasOwn(current, key)
    )
      return { present: false };
    current = (current as Record<string, unknown>)[key];
  }
  return { present: true, value: current };
}

const RFC3339 =
  /^(\d{4})-(\d{2})-(\d{2})[Tt](\d{2}):(\d{2}):(\d{2})(?:\.(\d+))?(?:([Zz])|([+-])(\d{2}):(\d{2}))$/;

/**
 * An RFC 3339 date-time as the moment it names: whole seconds since the epoch and the
 * fraction's digits without trailing zeros, so no precision is lost to Date's
 * milliseconds. A bare date, a missing offset or any other string is not an instant.
 */
export function parseInstant(value: unknown): { seconds: number; fraction: string } | undefined {
  if (typeof value !== "string") return undefined;
  const m = RFC3339.exec(value);
  if (!m) return undefined;
  const [, y, mo, d, h, mi, s, frac = "", z, sign, oh, om] = m;
  const month = Number(mo), day = Number(d), hour = Number(h), minute = Number(mi), second = Number(s);
  if (month < 1 || month > 12 || day < 1 || hour > 23 || minute > 59 || second > 59) return undefined;
  if (!z && (Number(oh) > 23 || Number(om) > 59)) return undefined;
  // Date.UTC reads a year below 100 as 19xx; setUTCFullYear takes the year as written.
  const at = new Date(0);
  at.setUTCFullYear(Number(y), month - 1, day);
  at.setUTCHours(hour, minute, second, 0);
  const local = at.getTime();
  // Date.UTC rolls an impossible day over into the next month; RFC 3339 does not.
  if (new Date(local).getUTCDate() !== day) return undefined;
  const offset = z ? 0 : (sign === "-" ? -1 : 1) * (Number(oh) * 60 + Number(om)) * 60;
  return { seconds: local / 1000 - offset, fraction: frac.replace(/0+$/, "") };
}

/** Whether two values are RFC 3339 date-times naming the same moment. */
export function sameInstant(expected: unknown, actual: unknown): boolean | undefined {
  const e = parseInstant(expected);
  if (!e) return undefined;
  const a = parseInstant(actual);
  return !!a && a.seconds === e.seconds && a.fraction === e.fraction;
}

/**
 * A responseBody assertion reads the SDK's decoded result re-encoded. A timestamp is
 * compared as an instant, so an equal moment in another spelling passes and a dropped
 * offset or fraction fails; anything else must be equal as JSON.
 */
export function assertResponseValue(actual: unknown, expected: unknown, path: string): void {
  const instant = sameInstant(expected, actual);
  if (instant === undefined) assert.deepEqual(actual, expected, `response body ${path}`);
  else
    assert.ok(
      instant,
      `response body ${path}: expected the instant ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`,
    );
}

/** requestBody null means the path must be absent, matching the shared Go contract. */
export function assertBodyFields(
  actual: unknown,
  expected: Record<string, unknown>,
): void {
  for (const [path, wanted] of Object.entries(expected)) {
    const found = lookup(actual, path);
    if (wanted === null)
      assert.equal(found.present, false, `Expected request body path ${path} to be absent`);
    else {
      assert.equal(found.present, true, `Expected request body path ${path} to be present`);
      assert.deepEqual(found.value, wanted);
    }
  }
}
