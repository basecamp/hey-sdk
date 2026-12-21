// Fixture argument adapters mirror the Go harness, not SDK API implementations.
// All network behavior, retries, parsing, security and assertions use the real SDK.
import { repetitionCount, validateFixture } from "./contract.js";
import {
  assertBodyFields,
  assertResponseValue,
  reencode,
  serializeMockResponseBody,
} from "./assertions.js";
import { readFile, readdir } from "node:fs/promises";
import assert from "node:assert/strict";
import { createServer, type IncomingMessage } from "node:http";
import {
  HeyClient,
  HeyError,
  NotConfirmedError,
  OutcomeUnknownError,
  keptDraftId,
  type OperationName,
  type RequestOptions,
} from "../../../typescript/src/index.js";
import { operationMetadata } from "../../../typescript/src/generated/operations.js";
import { parseJSON } from "../../../typescript/src/security.js";

type RecordValue = Record<string, any>;
/** One call a case makes: its own operation, or one of its `priorCalls`. */
interface Call extends RecordValue {
  operation: string;
  pathParams?: RecordValue;
  queryParams?: RecordValue;
  requestBody?: RecordValue;
  requestOptions?: Pick<RequestOptions, "noCache" | "noRetry" | "freshness" | "idempotencyKey">;
}
interface Fixture extends Call {
  name: string;
  mockResponses: RecordValue[];
  assertions: (RecordValue & { type: string })[];
  priorCalls?: Call[];
}
const testsDir = new URL("../../tests/", import.meta.url);
const spec = JSON.parse(
  await readFile(new URL("../../../openapi.json", import.meta.url), "utf8"),
);
const exclusions: {
  file: string;
  name: string;
  operation: string;
  reason: string;
}[] = JSON.parse(
  await readFile(new URL("./not-applicable.json", import.meta.url), "utf8"),
);
const usedExclusions = new Set<string>();
const inventory: Record<string, { name: string; operation: string }[]> =
  JSON.parse(
    await readFile(
      new URL("./fixture-inventory.json", import.meta.url),
      "utf8",
    ),
  );
assert.equal(
  exclusions.length,
  26,
  "Applicability boundary changed; review required",
);
const schemas = spec.components.schemas;
const operations = Object.fromEntries(
  Object.values(spec.paths).flatMap((p: any) =>
    Object.values(p)
      .filter((o: any) => o.operationId)
      .map((o: any) => [o.operationId, o]),
  ),
);
const aliases: Record<string, OperationName> = {
  CreateDraft: "CreateMessage",
  UpdateDraft: "UpdateMessage",
  SendDraft: "UpdateMessage",
  SendMessage: "CreateMessage",
  CreateReplyDraft: "CreateReply",
  UndoSend: "UndoTopicSend",
};
function resolve(s: any): any {
  return s?.$ref ? schemas[s.$ref.split("/").at(-1)] : s;
}
function bodyFor(s: any, values: RecordValue): RecordValue {
  s = resolve(s);
  const body: RecordValue = {};
  for (const [name, field] of Object.entries(s?.properties ?? {}) as [
    string,
    any,
  ][]) {
    if (Object.hasOwn(values, name)) body[name] = values[name];
    else if (resolve(field)?.type === "object")
      body[name] = bodyFor(field, values);
    else if (s.required?.includes(name)) {
      if (field.type === "string") body[name] = "";
      else if (field.type === "integer") body[name] = 0;
      else if (field.type === "array") body[name] = [];
    }
  }
  return body;
}
function adapt(tc: Call): { operation: OperationName; input: RecordValue } {
  const operation = aliases[tc.operation] ?? (tc.operation as OperationName);
  if (!Object.hasOwn(operationMetadata, operation))
    throw new Error(`Unknown operation: ${tc.operation}`);
  const op = operations[operation];
  const values = { ...tc.requestBody };
  if (operation === "UpdateJournalEntry") values.content = values.body;
  const input: RecordValue = {
    path: { ...tc.pathParams },
    query: { ...tc.queryParams },
  };
  if (op.requestBody)
    input.body = bodyFor(
      op.requestBody.content["application/json"].schema,
      values,
    );
  if (["CreateMessage", "UpdateMessage", "CreateReply"].includes(operation)) {
    input.body = {
      message: { subject: values.subject ?? "", content: values.content ?? "" },
    };
    input.body.acting_sender_id = values.acting_sender_id ?? 0;
    if (tc.operation.includes("Draft") && tc.operation !== "SendDraft")
      input.body.entry = { status: "drafted" };
    if (values.to)
      input.body.entry = {
        ...input.body.entry,
        addressed: { directly: values.to },
      };
    if (tc.operation === "CreateReply" || tc.operation === "SendDraft") {
      if (values.mark_done)
        input.body.entry = { ...input.body.entry, mark_done: "true" };
      if (values.pop) input.body.entry = { ...input.body.entry, pop: "true" };
      if (values.bubble_up_on)
        input.body.entry = {
          ...input.body.entry,
          scheduled_bubble_up: "true",
          scheduled_bubble_up_on: values.bubble_up_on,
        };
    }
    if (operation === "UpdateMessage" && input.path.entryId !== undefined)
      input.path.messageId = input.path.entryId;
  }
  if (
    operation === "DeleteCalendarEventOccurrence" &&
    input.path.occurrenceId
  ) {
    const [eventId, occurrence] = String(input.path.occurrenceId).split("_");
    input.path = { eventId: Number(eventId), occurrence };
    input.query.apply_to_future = values.scope === "this_and_following";
  }
  return { operation, input };
}
function at(value: any, path: string): any {
  return path.split(".").reduce((v, k) => v?.[k], value);
}
function queryFields(query: URLSearchParams, expected: RecordValue) {
  for (const [key, value] of Object.entries(expected)) {
    assert.equal(query.get(key), value === null ? null : String(value));
    if (value !== null) assert.equal(query.getAll(key).length, 1);
  }
}
// The fixture operations that send: the only ones whose error can name a draft HEY kept.
const sends = new Set(["SendMessage", "CreateMessage", "CreateReply", "SendDraft"]);

/** A request's index from the case's `index`: 0-based, negative from the end, absent `fallback`. */
function requestAt<T>(requests: T[], index: number | undefined, fallback = 0): T | undefined {
  const i = index ?? fallback;
  const resolved = i < 0 ? requests.length + i : i;
  return resolved < 0 || resolved >= requests.length ? undefined : requests[resolved];
}
/** The values a request carried for one header, each line separate (Node joins repeats with ", "). */
function headerValues(request: { headersDistinct: IncomingMessage["headersDistinct"] } | undefined, name: string): string[] {
  return request?.headersDistinct[name.toLowerCase()] ?? [];
}
/** The one value a request carried for a header: exactly one line of it. */
function onlyHeader(request: { headersDistinct: IncomingMessage["headersDistinct"] } | undefined, name: string, index: unknown): string {
  assert.ok(request, `no request at index ${index}`);
  const values = headerValues(request, name);
  assert.equal(values.length, 1, `request ${index} carried ${name} ${values.length} times`);
  return values[0]!;
}
/** How a case names an error: the code, or the SDK's own type where that code is api_error. */
function errorCodeOf(error: unknown): string | undefined {
  if (error instanceof NotConfirmedError) return "not_confirmed";
  if (error instanceof OutcomeUnknownError) return "outcome_unknown";
  return error instanceof HeyError ? error.code : undefined;
}
async function run(tc: Fixture) {
  const { operation, input } = adapt(tc);
  const prior = (tc.priorCalls ?? []).map((call) => ({ call, ...adapt(call) }));
  const requests: {
    url: URL;
    headers: IncomingMessage["headers"];
    headersDistinct: IncomingMessage["headersDistinct"];
    method: string;
    body: string;
    time: number;
  }[] = [];
  let serverFailure: Error | undefined;
  const server = createServer(async (req, res) => {
    try {
      const chunks = [];
      for await (const chunk of req) chunks.push(chunk);
      const index = requests.length;
      requests.push({
        url: new URL(req.url!, "http://localhost"),
        headers: req.headers,
        headersDistinct: req.headersDistinct,
        method: req.method!,
        body: Buffer.concat(chunks).toString(),
        time: Date.now(),
      });
      const mock = tc.mockResponses[index];
      if (!mock) throw new Error(`Unexpected request ${index + 1}`);
      if (mock.delay) await new Promise((r) => setTimeout(r, mock.delay));
      // The request was read; the connection closes without an answer.
      if (mock.networkError) {
        req.socket.destroy();
        return;
      }
      const headers = { "Content-Type": "application/json", ...mock.headers };
      res.writeHead(mock.status, headers);
      // An HTML fixture is already wire text, as every runner serves it; a JSON fixture is a
      // structured value.
      res.end(
        typeof mock.body === "string" &&
          headers["Content-Type"].startsWith("text/html")
          ? mock.body
          : serializeMockResponseBody(mock.body),
      );
    } catch (error) {
      serverFailure = error as Error;
      res.writeHead(500);
      res.end();
    }
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const port = (server.address() as { port: number }).port;
  const baseUrl = `http://127.0.0.1:${port}`;
  let error: any, result: any;
  // Every refresh the client asks for is counted; a token that cannot be refreshed offers none.
  let refreshes = 0;
  let priorFailure: Error | undefined;
  try {
    let token = "conformance-test-token";
    // Once the server has received this many requests, every later signing fails with the
    // SDK's own retryable network error: counted from what the server received, not from how
    // often the token was read.
    const signingFailsAfter: number | undefined = tc.configOverrides?.signingFailsAfter;
    const getToken = () => {
      if (signingFailsAfter !== undefined && requests.length >= signingFailsAfter)
        throw new HeyError("network", "Signing failed", 0, true);
      return token;
    };
    let client = new HeyClient({
      baseUrl: tc.configOverrides?.baseUrl ?? baseUrl,
      token: tc.configOverrides?.refreshableCredentials
        ? {
            getToken,
            refresh: () => {
              refreshes++;
              token = "conformance-refreshed-token";
            },
          }
        : signingFailsAfter !== undefined
          ? { getToken }
          : token,
      cache: !!tc.configOverrides?.cacheEnabled,
      maxRetries: tc.configOverrides?.maxRetries,
      baseDelayMs: tc.configOverrides?.baseDelayMs,
      timeoutMs: tc.configOverrides?.timeoutMs,
    });
    if (tc.configOverrides?.accountId)
      client = await client.forAccount(tc.configOverrides.accountId);
    const methodOf = (name: OperationName) => name[0]!.toLowerCase() + name.slice(1);
    const method = methodOf(operation);
    const layer = tc.configOverrides?.clientLayer === "hey" ? { format: "json" } : {};
    // Each prior call takes its answers from the front of mockResponses, on the same client;
    // one that fails fails the case.
    for (const { call, operation: priorOperation, input: priorInput } of prior)
      try {
        await (client as any)[methodOf(priorOperation)](priorInput, {
          ...layer,
          ...call.requestOptions,
        });
      } catch (cause) {
        priorFailure = new Error(`Prior call ${call.operation} failed`, { cause });
        throw priorFailure;
      }
    for (
      let repeat = 0;
      repeat < repetitionCount(tc.repeatOperation ?? 0);
      repeat++
    ) {
      result = undefined;
      error = undefined;
      try {
        const options = { ...layer, ...tc.requestOptions };
        result = (operationMetadata[operation] as { download?: string })
          .download
          ? await (client as any)[method](
              input,
              new WritableStream<Uint8Array>(),
              options,
            )
          : await (client as any)[method](input, options);
      } catch (invocationError) {
        error = invocationError;
      }
    }
  } catch (e) {
    error = e;
  } finally {
    await new Promise<void>((resolve, reject) =>
      server.close((e) => (e ? reject(e) : resolve())),
    );
  }
  if (serverFailure) throw serverFailure;
  if (priorFailure) throw priorFailure;
  const first = requests[0];
  const last = requests.at(-1);
  for (const a of tc.assertions) {
    switch (a.type) {
      case "requestCount":
        assert.equal(requests.length, a.expected);
        break;
      case "refreshCount":
        assert.equal(refreshes, a.expected, "credential refreshes");
        break;
      case "delayBetweenRequests":
        assert.ok(requests.length > 1);
        for (let i = 1; i < requests.length; i++) {
          const ms = requests[i]!.time - requests[i - 1]!.time;
          if (a.min !== undefined)
            assert.ok(ms >= a.min, `delay ${ms} < ${a.min}`);
          if (a.max !== undefined) assert.ok(ms <= a.max);
        }
        break;
      case "noError":
        assert.equal(error, undefined);
        break;
      case "errorCode":
        assert.ok(error instanceof HeyError, String(error));
        assert.equal(errorCodeOf(error), a.expected);
        break;
      case "errorMessageContains":
        assert.ok(error instanceof Error, String(error));
        assert.ok(
          error.message.includes(a.expected),
          `error message ${JSON.stringify(error.message)} lacks ${JSON.stringify(a.expected)}`,
        );
        break;
      case "errorField":
        assert.ok(error);
        assert.ok(
          ["httpStatus", "retryable", "requestId", "fieldErrors", "keptDraftId", "idempotencyKey", "freshness"].includes(a.path),
          `Unknown error field ${a.path}`,
        );
        // The TypeScript surface is generated only, so a send's error carries the redirect's
        // location and keptDraftId reads the draft out of it, as its caller does: only from a
        // send's error, never a draft save's or another operation's. 0 is no draft named.
        if (a.path === "keptDraftId")
          assert.equal(
            (sends.has(tc.operation) ? keptDraftId((error as HeyError).location) : undefined) ?? 0,
            a.expected,
          );
        // null is the field absent: an error that carries no key.
        else if (a.expected === null) assert.equal(at(error, a.path) ?? null, null, `error carries ${a.path}`);
        else assert.deepEqual(at(error, a.path), a.expected);
        break;
      case "statusCode":
        assert.equal(result?.status ?? error?.httpStatus, a.expected);
        break;
      case "requestPath":
        assert.equal(requestAt(requests, a.index)?.url.pathname, a.expected);
        break;
      case "lastRequestPath":
        assert.equal(last?.url.pathname, a.expected);
        break;
      case "requestMethod":
        assert.equal(first?.method, a.expected);
        break;
      case "requestQuery":
        assert.ok(first);
        queryFields(first.url.searchParams, a.expected);
        break;
      case "lastRequestQuery":
        assert.ok(last);
        queryFields(last.url.searchParams, a.expected);
        break;
      case "requestBody":
        assert.ok(first);
        assertBodyFields(parseJSON(first.body), a.expected);
        break;
      case "requestForm":
      case "lastRequestForm": {
        const req = a.type === "requestForm" ? first : last;
        assert.ok(req);
        queryFields(new URLSearchParams(req.body), a.expected);
        break;
      }
      case "headerPresent":
        assert.ok(
          requestAt(requests, a.index)?.headers[a.path.toLowerCase()],
          `request ${a.index ?? 0} lacks ${a.path}`,
        );
        break;
      case "headerAbsent":
        // Node lower-cases the header names it records, so the lookup is case-insensitive.
        // With an index, that one request; without one, every request.
        if (a.index !== undefined) {
          const request = requestAt(requests, a.index);
          assert.ok(request, `no request at index ${a.index}`);
          assert.equal(
            request.headers[a.path.toLowerCase()],
            undefined,
            `request ${a.index} carried ${a.path}`,
          );
        } else
          for (const [index, request] of requests.entries())
            assert.equal(
              request.headers[a.path.toLowerCase()],
              undefined,
              `request ${index + 1} carried ${a.path}`,
            );
        break;
      case "requestHeaderValue":
        assert.equal(
          onlyHeader(requestAt(requests, a.index), a.path, a.index),
          a.expected,
          `request ${a.index} ${a.path}`,
        );
        break;
      case "requestHeaderSame":
        assert.equal(
          onlyHeader(requestAt(requests, a.index), a.path, a.index) ===
            onlyHeader(requestAt(requests, a.otherIndex), a.path, a.otherIndex),
          a.expected,
          `requests ${a.index} and ${a.otherIndex} ${a.path}`,
        );
        break;
      case "lastRequestHeader":
        assert.equal(last?.headers[a.path.toLowerCase()] ?? "", a.expected);
        break;
      case "responseMeta":
        assert.ok(
          ["totalCount", "nextPage"].includes(a.path),
          `Unknown response metadata ${a.path}`,
        );
        assert.deepEqual(at(result, a.path), a.expected);
        break;
      case "urlOrigin":
        assert.equal(a.expected, "rejected");
        assert.ok(
          error instanceof HeyError &&
            error.code === "usage" &&
            /origin/.test(error.message),
          String(error),
        );
        break;
      case "responseBody":
        assertResponseValue(at(reencode(result?.data), a.path), a.expected, a.path);
        break;
      default:
        throw new Error(`Unknown assertion ${a.type}`);
    }
  }
}
let passed = 0,
  failed = 0,
  excluded = 0,
  total = 0;
const files = (await readdir(testsDir))
  .filter((f) => f.endsWith(".json"))
  .sort();
assert.ok(files.length, "No fixtures found");
assert.deepEqual(
  files,
  Object.keys(inventory).sort(),
  "Fixture files changed without inventory update",
);
// CONFORMANCE_ONLY=<part of a file name> runs only the files whose name holds it; the
// inventory above is still checked whole.
const only = process.env.CONFORMANCE_ONLY || "";
const selected = only ? files.filter((f) => f.includes(only)) : files;
assert.ok(selected.length, `No fixture file name contains CONFORMANCE_ONLY="${only}"`);
for (const file of selected) {
  const fixtures = parseJSON(
    await readFile(new URL(file, testsDir), "utf8"),
  ) as Fixture[];
  assert.ok(
    Array.isArray(fixtures) && fixtures.length,
    `Empty/invalid fixture file ${file}`,
  );
  assert.deepEqual(
    fixtures.map(({ name, operation }) => ({ name, operation })),
    inventory[file],
    `Fixture identities changed: ${file}`,
  );
  const names = new Set<string>();
  for (const tc of fixtures) {
    total++;
    validateFixture(tc);
    assert.ok(!names.has(tc.name), `Duplicate fixture ${file}: ${tc.name}`);
    names.add(tc.name);
    const exclusion = exclusions.find(
      (e) => e.file === file && e.name === tc.name,
    );
    if (exclusion) {
      assert.equal(tc.operation, exclusion.operation);
      if (file === "form-success.json") {
        // A hand-written form convenience the other SDKs keep; it has no modeled operation.
        assert.equal(tc.configOverrides?.clientLayer, "hey");
        assert.ok(
          !operations[tc.operation],
          "Only an unmodeled hand-written convenience may be excluded",
        );
      } else if (tc.operation === "GetWorkflowStage") {
        // The case asserts the hand-written view the other SDKs reduce the stage to.
        assert.equal(tc.configOverrides?.clientLayer, "hey");
      } else if (tc.tags?.includes("redirect")) {
        // The client sends with redirect: "manual" and follows no hop, so a case about what
        // happens on one is outside what it does.
        assert.ok(
          tc.mockResponses.some(
            (r: any) =>
              r.status >= 300 && r.status < 400 && r.headers?.Location,
          ),
          "Only a case that answers with a redirect may be excluded for one",
        );
      } else {
        assert.equal(tc.operation, "UpdateCalendarEvent");
        assert.ok(
          !operations[tc.operation],
          "Only the modeled HTML convenience may be excluded",
        );
      }
      assert.ok(exclusion.reason.trim());
      const key = `${file}: ${tc.name}`;
      assert.ok(!usedExclusions.has(key));
      usedExclusions.add(key);
      console.log(`NOT APPLICABLE ${key}: ${exclusion.reason}`);
      excluded++;
      continue;
    }
    try {
      await run(tc);
      console.log(`PASS ${file}: ${tc.name}`);
      passed++;
    } catch (e) {
      console.error(`FAIL ${file}: ${tc.name}`, e);
      failed++;
    }
  }
}
// A filtered run reaches only some exclusions, so only a whole run can call one stale.
if (!only) {
  assert.equal(
    usedExclusions.size,
    exclusions.length,
    "Stale or duplicate applicability exclusions",
  );
}
console.log(
  `TypeScript conformance: ${passed} passed, ${failed} failed, ${total - excluded} applicable, ${excluded} explicitly not applicable, ${total} total`,
);
if (failed) process.exitCode = 1;
