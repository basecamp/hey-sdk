import assert from "node:assert/strict";

type Check = (value: unknown) => boolean;
const record = (value: unknown): value is Record<string, unknown> =>
  value !== null && typeof value === "object" && !Array.isArray(value);
const text: Check = value => typeof value === "string";
const nonempty: Check = value => text(value) && (value as string).length > 0;
const nonnegative: Check = value => typeof value === "number" && Number.isFinite(value) && value >= 0;
const integer: Check = value => nonnegative(value) && Number.isSafeInteger(value);
// An entry id is an int64, so one past 2^53 arrives from the lossless fixture parse as bigint.
const entryId: Check = value => integer(value) || (typeof value === "bigint" && value >= 0n);
// A request index: 0-based, negative from the end.
const requestIndex: Check = value => typeof value === "number" && Number.isSafeInteger(value);
const positiveAccountId: Check = value =>
  (typeof value === "bigint" && value > 0n) ||
  (typeof value === "number" && Number.isSafeInteger(value) && value > 0);
const baseUrl: Check = value => {
  if (!nonempty(value)) return false;
  try {
    new URL(value as string);
    return true;
  } catch {
    return false;
  }
};
const scalar: Check = value => value === null || text(value) || typeof value === "boolean" ||
  typeof value === "bigint" || (typeof value === "number" && Number.isFinite(value));
// Fixture JSON is parsed losslessly, so large integer literals arrive as bigint.
const json: Check = value => scalar(value) || (Array.isArray(value)
  ? value.every(json) : record(value) && Object.values(value).every(json));
const fields = (check: Check): Check => value => record(value) && Object.values(value).every(check);
const shapes: Record<string, { required: Record<string, Check>; optional?: Record<string, Check> }> = {
  requestCount: { required: { expected: integer } },
  refreshCount: { required: { expected: integer } },
  delayBetweenRequests: { required: {}, optional: { min: nonnegative, max: nonnegative } },
  noError: { required: {} },
  errorCode: { required: { expected: nonempty } },
  errorMessageContains: { required: { expected: nonempty } },
  errorField: { required: { path: nonempty, expected: json } },
  statusCode: { required: { expected: integer } },
  requestPath: { required: { expected: nonempty }, optional: { index: requestIndex } },
  lastRequestPath: { required: { expected: nonempty } },
  requestMethod: { required: { expected: nonempty } },
  requestQuery: { required: { expected: fields(scalar) } },
  lastRequestQuery: { required: { expected: fields(scalar) } },
  requestBody: { required: { expected: fields(json) } },
  requestForm: { required: { expected: fields(scalar) } },
  lastRequestForm: { required: { expected: fields(scalar) } },
  headerPresent: { required: { path: nonempty }, optional: { index: requestIndex } },
  headerAbsent: { required: { path: nonempty }, optional: { index: requestIndex } },
  requestHeaderValue: { required: { path: nonempty, expected: text, index: requestIndex } },
  requestHeaderSame: {
    required: { path: nonempty, index: requestIndex, otherIndex: requestIndex, expected: value => typeof value === "boolean" },
  },
  lastRequestHeader: { required: { path: nonempty, expected: text } },
  responseMeta: { required: { path: nonempty, expected: scalar } },
  urlOrigin: { required: { expected: value => value === "rejected" } },
  responseBody: { required: { path: nonempty, expected: json } },
};
const errorFields: Record<string, Check> = {
  httpStatus: integer, retryable: value => typeof value === "boolean", requestId: text, keptDraftId: entryId,
  // null: the error carries no key.
  idempotencyKey: value => value === null || nonempty(value), freshness: value => value === "stale" || value === "unknown",
  fieldErrors: value => Array.isArray(value) && value.every(entry =>
    record(entry) && text(entry.message) && (entry.field === undefined || text(entry.field))),
};
const responseMetadata: Record<string, Check> = { totalCount: integer, nextPage: text };
const config: Record<string, Check> = {
  accountId: positiveAccountId,
  // Insecure but syntactically valid URLs remain valid fixtures: they exercise rejection.
  baseUrl,
  cacheEnabled: value => typeof value === "boolean",
  clientLayer: value => value === "hey",
  maxRetries: integer,
  baseDelayMs: integer,
  refreshableCredentials: value => typeof value === "boolean",
  // Once the mock server has received this many requests, every later signing fails.
  signingFailsAfter: integer,
  // The client's own per-request timeout.
  timeoutMs: value => integer(value) && (value as number) > 0,
};
export function repetitionCount(value: unknown): number {
  assert.ok(integer(value), "repeatOperation must be a nonnegative safe integer");
  return value === 0 ? 1 : (value as number);
}
/** The per-call request options a case or a prior call may make its operation with. */
const requestOptions: Record<string, Check> = {
  noCache: value => typeof value === "boolean",
  noRetry: value => typeof value === "boolean",
  freshness: value => value === "automatic" || value === "require" || value === "omit",
  // Any string: a key no header can carry is a case too, refused by the SDK.
  idempotencyKey: text,
};
function validateRequestOptions(options: unknown) {
  assert.ok(record(options), "requestOptions must be an object");
  for (const [key, value] of Object.entries(options)) {
    assert.ok(Object.hasOwn(requestOptions, key), `Unknown request option: ${key}`);
    assert.ok(requestOptions[key]!(value), `Invalid request option: ${key}`);
  }
}
/** A call made, in order, on the case's client before its own operation. */
const priorCall: Record<string, Check> = {
  operation: nonempty, method: nonempty, path: nonempty,
  pathParams: fields(scalar), queryParams: fields(scalar), requestBody: fields(json),
};
function validatePriorCalls(calls: unknown) {
  assert.ok(Array.isArray(calls) && calls.length, "priorCalls must be a nonempty list");
  for (const call of calls) {
    assert.ok(record(call), "A prior call must be an object");
    for (const key of ["operation", "method", "path"])
      assert.ok(Object.hasOwn(call, key), `Missing prior call field: ${key}`);
    for (const [key, value] of Object.entries(call)) {
      if (key === "requestOptions") {
        validateRequestOptions(value);
        continue;
      }
      assert.ok(Object.hasOwn(priorCall, key), `Unknown prior call field: ${key}`);
      assert.ok(priorCall[key]!(value), `Invalid prior call field: ${key}`);
    }
  }
}
/** One mock answer: a status with headers and a body, or a connection closed unanswered; either after `delay` ms. */
const mockResponse: Record<string, Check> = {
  status: value => integer(value) && (value as number) >= 100 && (value as number) <= 599,
  headers: fields(text), body: json, delay: integer, networkError: value => value === true,
};
function validateMockResponses(mocks: unknown) {
  assert.ok(Array.isArray(mocks), "mockResponses must be a list");
  for (const mock of mocks) {
    assert.ok(record(mock), "A mock response must be an object");
    for (const [key, value] of Object.entries(mock)) {
      assert.ok(Object.hasOwn(mockResponse, key), `Unknown mock response field: ${key}`);
      assert.ok(mockResponse[key]!(value), `Invalid mock response field: ${key}`);
    }
    if (Object.hasOwn(mock, "networkError"))
      for (const key of ["status", "headers", "body"])
        assert.ok(!Object.hasOwn(mock, key), `A networkError mock has no ${key}`);
    else assert.ok(Object.hasOwn(mock, "status"), "A mock response needs a status or networkError");
  }
}
export function validateFixture(tc: {
  name: string;
  assertions: unknown[];
  configOverrides?: Record<string, unknown>;
  repeatOperation?: unknown;
  priorCalls?: unknown;
  mockResponses?: unknown;
}) {
  assert.ok(
    tc.name && Array.isArray(tc.assertions) && tc.assertions.length,
    "Fixture must have a name and assertions",
  );
  for (const a of tc.assertions) {
    assert.ok(record(a) && Object.hasOwn(a, "type") && typeof a.type === "string", "Assertion must have its own type");
    if (!Object.hasOwn(shapes, a.type))
      throw new Error(`Unknown assertion: ${a.type}`);
    const shape = shapes[a.type]!;
    const allowed = { ...shape.required, ...shape.optional };
    for (const key of Object.keys(a)) {
      if (key === "type") continue;
      assert.ok(Object.hasOwn(allowed, key), `Unknown ${a.type} assertion field: ${key}`);
      assert.ok(allowed[key]!(a[key]), `Invalid ${a.type} assertion field: ${key}`);
    }
    for (const key of Object.keys(shape.required))
      assert.ok(Object.hasOwn(a, key), `Missing ${a.type} assertion field: ${key}`);
    if (a.type === "delayBetweenRequests") {
      assert.ok(Object.hasOwn(a, "min") || Object.hasOwn(a, "max"), "Delay assertion requires min or max");
      if (Object.hasOwn(a, "min") && Object.hasOwn(a, "max"))
        assert.ok((a.min as number) <= (a.max as number), "Delay min exceeds max");
    }
    if (a.type === "errorField" || a.type === "responseMeta") {
      const paths = a.type === "errorField" ? errorFields : responseMetadata;
      const path = a.path as string;
      assert.ok(Object.hasOwn(paths, path), `Unknown ${a.type} path: ${path}`);
      assert.ok(paths[path]!(a.expected), `Invalid ${a.type} expected value for ${path}`);
    }
  }
  if (tc.configOverrides !== undefined) {
    assert.ok(record(tc.configOverrides), "configOverrides must be an object");
    for (const [key, value] of Object.entries(tc.configOverrides)) {
      if (!Object.hasOwn(config, key))
        throw new Error(`Unknown config override: ${key}`);
      assert.ok(config[key]!(value), `Invalid config override: ${key}`);
    }
  }
  if (Object.hasOwn(tc, "repeatOperation"))
    repetitionCount((tc as { repeatOperation?: unknown }).repeatOperation);
  if (Object.hasOwn(tc, "requestOptions"))
    validateRequestOptions((tc as { requestOptions?: unknown }).requestOptions);
  if (Object.hasOwn(tc, "priorCalls")) validatePriorCalls(tc.priorCalls);
  if (Object.hasOwn(tc, "mockResponses")) validateMockResponses(tc.mockResponses);
}
/** The per-call request options a case may make its operation with. */
export const requestOptionKeys = Object.keys(requestOptions);
