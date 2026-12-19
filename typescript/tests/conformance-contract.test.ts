import { it, expect } from "vitest";
import {
  repetitionCount,
  validateFixture,
} from "../../conformance/runner/typescript/contract.js";
import {
  assertBodyFields,
  assertResponseValue,
  parseInstant,
  sameInstant,
  serializeMockResponseBody,
} from "../../conformance/runner/typescript/assertions.js";
const legitimate: Record<string, unknown>[] = [
  { type: "requestCount", expected: 0 },
  { type: "refreshCount", expected: 1 },
  { type: "delayBetweenRequests", min: 0 },
  { type: "delayBetweenRequests", max: 2000 },
  { type: "delayBetweenRequests", min: 1000, max: 2000 },
  { type: "noError" },
  { type: "errorCode", expected: "auth_required" },
  { type: "errorMessageContains", expected: "Invalid refresh token." },
  { type: "errorField", path: "httpStatus", expected: 401 },
  { type: "errorField", path: "retryable", expected: false },
  { type: "errorField", path: "requestId", expected: "" },
  { type: "statusCode", expected: 200 },
  { type: "requestPath", expected: "/identity.json" },
  { type: "lastRequestPath", expected: "/identity.json" },
  { type: "requestMethod", expected: "GET" },
  ...["requestQuery", "lastRequestQuery", "requestForm", "lastRequestForm"].map(type => ({
    type, expected: { absent: null, text: "", count: 1, enabled: true, id: 9007199254740993n },
  })),
  { type: "requestBody", expected: { absent: null, nested: { list: [true, 9007199254740993n] } } },
  { type: "headerPresent", path: "Authorization" },
  { type: "requestHeaderValue", path: "Fresh-After", expected: "v1.a, v1.b", index: -1 },
  { type: "requestHeaderSame", path: "Idempotency-Key", index: 0, otherIndex: 2, expected: false },
  { type: "errorField", path: "idempotencyKey", expected: "key-1" },
  { type: "errorField", path: "freshness", expected: "unknown" },
  { type: "headerAbsent", path: "DPoP" },
  { type: "lastRequestHeader", path: "If-None-Match", expected: "" },
  { type: "responseMeta", path: "totalCount", expected: 42 },
  { type: "responseMeta", path: "nextPage", expected: "cursor" },
  { type: "urlOrigin", expected: "rejected" },
  ...[null, false, 42, "", 9007199254740993n, [1], { nested: [null] }].map(expected => ({
    type: "responseBody", path: "data", expected,
  })),
];
function validate(assertion: unknown) {
  validateFixture({ name: "shape test", assertions: [assertion as { type: string }] });
}
it.each(legitimate)("accepts legitimate assertion %# $type", assertion => {
  expect(() => validate(assertion)).not.toThrow();
});
it.each(legitimate)("rejects extra, missing and inherited fields for assertion %# $type", assertion => {
  expect(() => validate({ ...assertion, expectd: "cursor" })).toThrow();
  for (const key of Object.keys(assertion)) {
    if (assertion.type === "delayBetweenRequests" && Object.hasOwn(assertion, "min") && Object.hasOwn(assertion, "max") && key !== "type") continue;
    const missing = { ...assertion };
    delete missing[key];
    expect(() => validate(missing), `missing ${key}`).toThrow();
    expect(() => validate(Object.assign(Object.create({ [key]: assertion[key] }), missing)), `inherited ${key}`).toThrow();
  }
});
it.each([
  null, [], {}, { type: 1 },
  { type: "responseMeta", path: "nextPage", expectd: "cursor" },
  ...["requestCount", "refreshCount", "statusCode"].flatMap(type => ["1", -1, 1.5, NaN, Infinity].map(expected => ({ type, expected }))),
  { type: "delayBetweenRequests" },
  { type: "delayBetweenRequests", min: "100" },
  { type: "delayBetweenRequests", max: -1 },
  { type: "delayBetweenRequests", min: 2, max: 1 },
  { type: "delayBetweenRequests", min: undefined },
  { type: "errorCode", expected: 401 },
  { type: "errorMessageContains", expected: "" },
  { type: "errorMessageContains", expected: 401 },
  ...["requestPath", "lastRequestPath", "requestMethod"].map(type => ({ type, expected: 1 })),
  { type: "errorField", path: "httpStatus", expected: "401" },
  { type: "errorField", path: "retryable", expected: "false" },
  { type: "errorField", path: "requestId", expected: 1 },
  { type: "responseMeta", path: "totalCount", expected: "42" },
  { type: "responseMeta", path: "nextPage", expected: 1 },
  ...["requestQuery", "lastRequestQuery", "requestForm", "lastRequestForm", "requestBody"].flatMap(type =>
    [null, [], "fields", { field: undefined }].map(expected => ({ type, expected }))),
  { type: "requestQuery", expected: { field: {} } },
  { type: "headerPresent", path: 1 },
  { type: "headerPresent", path: "Idempotency-Key", index: 1.5 },
  { type: "headerAbsent", path: "Fresh-After", index: "1" },
  { type: "requestPath", expected: "/identity.json", index: null },
  { type: "requestHeaderValue", path: "Fresh-After", expected: 1, index: 0 },
  { type: "requestHeaderSame", path: "Idempotency-Key", index: 0, otherIndex: 1, expected: "true" },
  { type: "errorField", path: "freshness", expected: "fresh" },
  { type: "errorField", path: "idempotencyKey", expected: "" },
  { type: "headerPresent", path: "" },
  { type: "headerAbsent", path: 1 },
  { type: "headerAbsent", path: "" },
  { type: "headerAbsent", path: "Authorization", expected: "" },
  { type: "lastRequestHeader", path: "Authorization", expected: false },
  { type: "urlOrigin", expected: "allowed" },
  { type: "responseBody", path: 1, expected: null },
  { type: "responseBody", path: "id", expected: undefined },
  { type: "responseBody", path: "id", expected: { nested: undefined } },
])("rejects malformed assertion %#", assertion => {
  expect(() => validate(assertion)).toThrow();
});

it("treats null request-body expectations as absence rather than present null", () => {
  expect(() => assertBodyFields({ kept: 1 }, { absent: null, kept: 1 })).not.toThrow();
  expect(() => assertBodyFields({ absent: null }, { absent: null })).toThrow();
});

it("serializes fixture null and omission as bodyless responses", () => {
  expect(serializeMockResponseBody(undefined)).toBeUndefined();
  expect(serializeMockResponseBody(null)).toBeUndefined();
  expect(serializeMockResponseBody({ id: 1 })).toBe('{"id":1}');
});

it("validates configuration domains and shares zero-means-once repetition", () => {
  const assertion = [{ type: "noError" }];
  for (const configOverrides of [
    { accountId: 0 },
    { accountId: 1.5 },
    { accountId: Number.MAX_SAFE_INTEGER + 1 },
    { accountId: "42" },
    { baseUrl: 1 },
    { baseUrl: "not a URL" },
    { cacheEnabled: 1 },
    { refreshableCredentials: "true" },
    { clientLayer: "generated" },
    { maxRetries: -1 },
    { maxRetries: 1.5 },
    { baseDelayMs: -1 },
    { baseDelayMs: 1.5 },
  ])
    expect(() =>
      validateFixture({ name: "test", assertions: assertion, configOverrides }),
    ).toThrow();
  for (const configOverrides of [
    { accountId: 42 },
    { accountId: 9007199254740993n },
    { baseUrl: "http://evil.example.com" },
    {
      cacheEnabled: false,
      refreshableCredentials: true,
      clientLayer: "hey",
      maxRetries: 2,
      baseDelayMs: 0,
    },
  ])
    expect(() =>
      validateFixture({ name: "test", assertions: assertion, configOverrides }),
    ).not.toThrow();
  for (const repeatOperation of [-1, 1.5, Number.MAX_SAFE_INTEGER + 1, "1"])
    expect(() =>
      validateFixture({ name: "test", assertions: assertion, repeatOperation }),
    ).toThrow();
  expect(repetitionCount(0)).toBe(1);
  expect(repetitionCount(2)).toBe(2);
});

it("fails closed on unknown assertions, fields, configurations and empty assertions even for exclusions", () => {
  for (const assertions of [
    [],
    [{ type: "unknown" }],
    [{ type: "errorField", path: "invented" }],
    [{ type: "responseMeta", path: "invented" }],
  ])
    expect(() => validateFixture({ name: "test", assertions })).toThrow();
  expect(() =>
    validateFixture({
      name: "test",
      assertions: [{ type: "noError" }],
      configOverrides: { unknown: true },
    }),
  ).toThrow();
  expect(() =>
    validateFixture({ name: "test", assertions: [{ type: "noError" }] }),
  ).not.toThrow();
});

it("compares timestamps as instants: an equal moment passes, a dropped offset or fraction fails", () => {
  for (const [expected, actual] of [
    ["2026-08-03T15:00:00.000Z", "2026-08-03T15:00:00Z"],
    ["2026-01-02T03:04:05.678+05:30", "2026-01-01T21:34:05.678Z"],
    ["2026-01-02T03:04:05.678+05:30", "2026-01-02T03:04:05.67800+05:30"],
    ["2026-01-02T03:04:05Z", "2026-01-02t03:04:05z"],
    ["2026-01-02T03:04:05.123456789Z", "2026-01-02T03:04:05.123456789Z"],
  ])
    expect(sameInstant(expected, actual), `${expected} vs ${actual}`).toBe(true);
  for (const [expected, actual] of [
    ["2026-01-02T03:04:05.678+05:30", "2026-01-02T03:04:05.678"],
    ["2026-01-02T03:04:05.678+05:30", "2026-01-02T03:04:05.678Z"],
    ["2026-01-02T03:04:05.678Z", "2026-01-02T03:04:05Z"],
    ["2026-01-02T03:04:05.123456789Z", "2026-01-02T03:04:05.123456788Z"],
    ["2026-01-02T03:04:05Z", "2026-01-02"],
    ["2026-01-02T03:04:05Z", 1767323045],
    ["2026-01-02T03:04:05Z", null],
    ["0001-01-01T00:00:00Z", "1901-01-01T00:00:00Z"],
  ])
    expect(sameInstant(expected, actual), `${expected} vs ${actual}`).toBe(false);
  for (const notInstant of ["2024-02-29", "2026-01-02T03:04:05", "2026-02-30T00:00:00Z", "2026-01-02 03:04:05Z", "2026-01-02T03:04:05+01:60", "2026-01-02T03:04:05+24:00", "maybe", 1])
    expect(parseInstant(notInstant), String(notInstant)).toBeUndefined();
  expect(() => assertResponseValue("2026-08-03T15:00:00Z", "2026-08-03T15:00:00.000Z", "p")).not.toThrow();
  expect(() => assertResponseValue("2026-08-03T15:00:01Z", "2026-08-03T15:00:00.000Z", "p")).toThrow();
  // A bare date is no instant, and compares as the string it is.
  expect(() => assertResponseValue("2024-02-29", "2024-02-29", "p")).not.toThrow();
  expect(() => assertResponseValue("2024-02-29T00:00:00Z", "2024-02-29", "p")).toThrow();
  expect(() => assertResponseValue("suspended", "suspended", "p")).not.toThrow();
  expect(() => assertResponseValue("active", "suspended", "p")).toThrow();
});

it("takes an optional request index, negative from the end, on headerPresent, headerAbsent and requestPath", () => {
  for (const assertion of [
    { type: "headerPresent", path: "Idempotency-Key", index: 0 },
    { type: "headerAbsent", path: "Fresh-After", index: -1 },
    { type: "requestPath", expected: "/identity.json", index: 1 },
  ])
    expect(() => validate(assertion)).not.toThrow();
});

it("validates request options, prior calls and mock responses", () => {
  const ok = (extra: Record<string, unknown>) =>
    expect(() => validateFixture({ name: "t", assertions: [{ type: "noError" }], ...extra })).not.toThrow();
  const bad = (extra: Record<string, unknown>) =>
    expect(() => validateFixture({ name: "t", assertions: [{ type: "noError" }], ...extra }), JSON.stringify(extra, (_, v) => typeof v === "bigint" ? String(v) : v)).toThrow();
  ok({ requestOptions: { noCache: true, noRetry: false, freshness: "require", idempotencyKey: "café" } });
  for (const requestOptions of [{ freshness: "fresh" }, { idempotencyKey: 1 }, { noRetry: "true" }, { other: true }, []])
    bad({ requestOptions });
  const call = { operation: "CreateHabit", method: "POST", path: "/calendar/habits.json" };
  ok({ priorCalls: [call, { ...call, pathParams: { id: 1 }, queryParams: { q: "x" }, requestBody: { days: [1] }, requestOptions: { freshness: "omit" } }] });
  for (const priorCalls of [[], {}, [{ ...call, operation: "" }], [{ method: "GET", path: "/" }], [{ ...call, extra: 1 }], [{ ...call, requestOptions: { freshness: 1 } }]])
    bad({ priorCalls });
  ok({ mockResponses: [{ status: 201, headers: { "Fresh-After": "v1.a" }, body: { id: 1 }, delay: 10 }, { networkError: true, delay: 0 }, { status: 204 }] });
  for (const mockResponses of [
    [{}],
    [{ networkError: false }],
    [{ networkError: true, status: 200 }],
    [{ status: 200, delay: -1 }],
    [{ status: 200, headers: { "X-Count": 1 } }],
    [{ status: 200, other: 1 }],
    [{ status: 42 }],
  ])
    bad({ mockResponses });
});
