// Read-your-writes tokens and idempotency keys (docs/write-consistency.md): what the shared
// conformance cases cannot drive, one call at a time against a mock server.
import { describe, it, expect } from "vitest";
import { createServer, type IncomingHttpHeaders } from "node:http";
import {
  HeyClient,
  HeyError,
  keptDraftId,
  NotConfirmedError,
  OutcomeUnknownError,
} from "../src/index.js";
import {
  FRESH_AFTER_TTL_MS,
  TokenJar,
  mintIdempotencyKey,
} from "../src/consistency.js";
import { stringifyJSON } from "../src/security.js";

type Reply =
  | Response
  | Error
  | ((request: Request, signal?: AbortSignal) => Response | Error | Promise<Response | Error>);

const json = (body: unknown, status = 200, headers: Record<string, string> = {}) =>
  new Response(status === 204 || status === 304 ? null : stringifyJSON(body), {
    status,
    headers: { "Content-Type": "application/json", ...headers },
  });

/** A fetch answering from a queue, recording what it was sent. */
function mock(replies: Reply[]) {
  const requests: Request[] = [];
  const fetch: typeof globalThis.fetch = async (input, init) => {
    const request = new Request(input, init);
    requests.push(request);
    let reply = replies.shift();
    if (!reply) throw new Error(`Unexpected request ${request.method} ${request.url}`);
    if (typeof reply === "function") reply = await reply(request, init?.signal ?? undefined);
    if (reply instanceof Error) throw reply;
    return reply;
  };
  return { fetch, requests };
}

const habit = { name: "Run", icon: "run", color: "green", days: [1] };
const create = (client: HeyClient, options = {}) =>
  client.createHabit({ body: habit } as never, options);
const boxes = [{ id: 7, kind: "imbox", name: "Imbox" }];
const honoured = { "Idempotency-Key-Honored": "?1" };
const lost = () => new TypeError("fetch failed", { cause: Object.assign(new Error("other side closed"), { code: "UND_ERR_SOCKET" }) });
const refused = () => new TypeError("fetch failed", { cause: Object.assign(new Error("connect ECONNREFUSED"), { code: "ECONNREFUSED" }) });
const paths = (requests: Request[]) => requests.map((r) => new URL(r.url).pathname);
const failure = (promise: Promise<unknown>) => promise.then(() => undefined, (e: unknown) => e);
/** A fetch that answers nothing until the request is aborted, then fails as fetch does. */
const hang = (_: Request, signal?: AbortSignal) =>
  new Promise<Error>((resolve) => signal!.addEventListener("abort", () => resolve(signal!.reason as Error)));
const UUID7 = /^"[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}"$/;

describe("the jar, under an injected clock", () => {
  it("drops a token 15 s after it arrived", () => {
    let now = 1_000;
    const jar = new TokenJar(() => now);
    jar.absorb("v1.a");
    now += FRESH_AFTER_TTL_MS - 1;
    expect(jar.tokens()).toEqual(["v1.a"]);
    now += 1;
    expect(jar.tokens()).toEqual([]);
    expect(jar.outgoing()).toBeUndefined();
  });

  it("a newer token replaces no older one, and an equal token moves to newest", () => {
    const jar = new TokenJar(() => 0);
    jar.absorb("a");
    jar.absorb("b");
    jar.capture("c");
    expect(jar.tokens()).toEqual(["a", "b", "c"]);
    jar.capture("b");
    expect(jar.tokens()).toEqual(["a", "c", "b"]);
  });
});

describe("client.freshAfter", () => {
  it("absorbs, lists and clears, and the next read carries what it holds", async () => {
    const m = mock([json(boxes), json(boxes)]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    client.freshAfter.absorb("v1.x");
    client.freshAfter.absorb("v1.y");
    expect(client.freshAfter.tokens()).toEqual(["v1.x", "v1.y"]);
    await client.listBoxes();
    expect(m.requests[0]!.headers.get("Fresh-After")).toBe("v1.x, v1.y");
    expect(m.requests[0]!.headers.get("Cache-Control")).toBe("no-cache");
    client.freshAfter.clear();
    expect(client.freshAfter.tokens()).toEqual([]);
    await client.listBoxes();
    expect(m.requests[1]!.headers.has("Fresh-After")).toBe(false);
    expect(m.requests[1]!.headers.has("Cache-Control")).toBe(false);
  });

  it("refuses a value outside the token grammar as usage", () => {
    const client = new HeyClient({ token: "t", fetch: mock([]).fetch });
    for (const bad of ["", "a b", "a,b", "x".repeat(513), "café"])
      expect(() => client.freshAfter.absorb(bad)).toThrow(
        expect.objectContaining({ code: "usage" }),
      );
    expect(client.freshAfter.tokens()).toEqual([]);
  });

  it("holds four tokens, and a read carries at most 2,048 bytes, the oldest left off", async () => {
    const m = mock([json(boxes), json(boxes)]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    for (const t of ["a", "b", "c", "d", "e"]) client.freshAfter.absorb(t);
    expect(client.freshAfter.tokens()).toEqual(["b", "c", "d", "e"]);
    await client.listBoxes();
    expect(m.requests[0]!.headers.get("Fresh-After")).toBe("b, c, d, e");
    client.freshAfter.clear();
    const long = ["a", "b", "c", "d"].map((c) => c.repeat(512));
    for (const t of long) client.freshAfter.absorb(t);
    await client.listBoxes();
    // Four 512-byte tokens joined by ", " are 2,054 bytes: the oldest goes, and stays held.
    expect(m.requests[1]!.headers.get("Fresh-After")).toBe(long.slice(1).join(", "));
    expect(client.freshAfter.tokens()).toEqual(long);
  });
});

describe("capture and attach", () => {
  it("overlapping writes answered in reverse order keep both tokens", async () => {
    let releaseFirst!: () => void;
    const firstHeld = new Promise<void>((resolve) => (releaseFirst = resolve));
    const m = mock([
      async () => {
        await firstHeld;
        return json({}, 201, { "Fresh-After": "v1.a" });
      },
      () => json({}, 201, { "Fresh-After": "v1.b" }),
      json(boxes),
    ]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    const first = create(client);
    const second = create(client);
    await second;
    releaseFirst();
    await first;
    expect(client.freshAfter.tokens()).toEqual(["v1.b", "v1.a"]);
    await client.listBoxes();
    expect(m.requests[2]!.headers.get("Fresh-After")).toBe("v1.b, v1.a");
  });

  it("every page of a walk carries the token", async () => {
    const m = mock([
      json(boxes, 200, { Link: '<https://app.hey.com/boxes.json?page=2>; rel="next"' }),
      json(boxes),
    ]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    client.freshAfter.absorb("v1.a");
    for await (const page of client.pages("ListBoxes", {})) void page;
    expect(m.requests).toHaveLength(2);
    for (const request of m.requests) {
      expect(request.headers.get("Fresh-After")).toBe("v1.a");
      expect(request.headers.get("Cache-Control")).toBe("no-cache");
    }
  });

  it("an answer from another origin is neither captured, judged fresh, nor read for key support", async () => {
    const elsewhere = (response: Response) =>
      Object.defineProperty(response, "url", { value: "https://storage.example/x" });
    const m = mock([
      elsewhere(json(boxes, 200, { "Fresh-After": "v1.off", Freshness: "fresh", ...honoured })),
      elsewhere(json(boxes, 200, { Freshness: "fresh" })),
    ]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    await client.listBoxes();
    expect(client.freshAfter.tokens()).toEqual([]);
    client.freshAfter.absorb("v1.a");
    const error = await failure(client.listBoxes({}, { freshness: "require" }));
    expect(error).toBeInstanceOf(NotConfirmedError);
    expect((error as NotConfirmedError).freshness).toBe("unknown");
  });

  it("the storage PUT's answer is not captured", async () => {
    const server = createServer((req, res) => {
      req.resume();
      req.on("end", () => {
        res.writeHead(200, { "Fresh-After": "v1.storage", ...honoured });
        res.end();
      });
    });
    await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
    const { port } = server.address() as { port: number };
    try {
      const client = new HeyClient({ token: "t", baseUrl: "http://localhost", fetch: mock([]).fetch });
      await client.uploadBytes(
        { direct_upload: { url: `http://127.0.0.1:${port}/bucket/key`, headers: {} } } as never,
        new Uint8Array([1, 2, 3]),
      );
      expect(client.freshAfter.tokens()).toEqual([]);
    } finally {
      server.close();
    }
  });

  it("a client derived for an account shares the jar and key support, both ways", async () => {
    const identity = { accounts: [{ id: 42, status: "active" }], senders: [], all_users: [] };
    const m = mock([
      json(identity),
      json({}, 201, { "Fresh-After": "v1.scoped", ...honoured }),
      json(boxes),
      json({}, 503, honoured),
      json({}, 201, honoured),
    ]);
    const root = new HeyClient({ token: "t", fetch: m.fetch });
    const scoped = await root.forAccount(42);
    await create(scoped);
    expect(root.freshAfter.tokens()).toEqual(["v1.scoped"]);
    await root.listBoxes();
    expect(m.requests[2]!.headers.get("Fresh-After")).toBe("v1.scoped");
    root.freshAfter.clear();
    expect(scoped.freshAfter.tokens()).toEqual([]);
    // The scoped create made the origin honoured for the root client too: its 503 is retried.
    await create(root);
    expect(m.requests).toHaveLength(5);
    expect(m.requests[3]!.headers.get("Idempotency-Key")).toBe(m.requests[4]!.headers.get("Idempotency-Key"));
  });

  it("keeps and sends no cookie", async () => {
    const cookies: (string | undefined)[] = [];
    const server = createServer((req, res) => {
      cookies.push((req.headers as IncomingHttpHeaders).cookie);
      res.writeHead(200, {
        "Content-Type": "application/json",
        "Set-Cookie": "_fresh_after=v1.cookie; path=/",
      });
      res.end("[]");
    });
    await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
    const { port } = server.address() as { port: number };
    try {
      const client = new HeyClient({ token: "t", baseUrl: `http://127.0.0.1:${port}` });
      await client.listBoxes();
      await client.listBoxes();
      expect(cookies).toEqual([undefined, undefined]);
    } finally {
      server.close();
    }
  });
});

describe("the require mode", () => {
  it("fails a walk on a later page that is not fresh, and reads no further", async () => {
    const m = mock([
      json(boxes, 200, { Freshness: "fresh", Link: '<https://app.hey.com/boxes.json?page=2>; rel="next"' }),
      json(boxes, 200, { Freshness: "stale", Link: '<https://app.hey.com/boxes.json?page=3>; rel="next"' }),
    ]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    client.freshAfter.absorb("v1.a");
    const seen: unknown[] = [];
    const error = await failure(
      (async () => {
        for await (const page of client.pages("ListBoxes", {}, { freshness: "require" })) seen.push(page);
      })(),
    );
    expect(seen).toHaveLength(1);
    expect(error).toMatchObject({ freshness: "stale", httpStatus: 200, code: "api_error", retryable: false });
    expect(m.requests).toHaveLength(2);
  });

  it("judges a 304 the cache resolved by the 304's own Freshness, and stores no stale answer", async () => {
    const m = mock([
      json(boxes, 200, { ETag: '"v1"', Freshness: "fresh" }),
      json(undefined, 304, { ETag: '"v1"' }),
      json([{ id: 8 }], 200, { ETag: '"v2"', Freshness: "stale", "Cache-Control": "private, no-store" }),
      json(undefined, 304, { ETag: '"v1"', Freshness: "fresh" }),
    ]);
    const client = new HeyClient({ token: "t", fetch: m.fetch, cache: true });
    client.freshAfter.absorb("v1.a");
    await client.listBoxes({}, { freshness: "require" });
    const error = await failure(client.listBoxes({}, { freshness: "require" }));
    expect(error).toMatchObject({ freshness: "unknown", httpStatus: 200 });
    // A stale 2xx is returned, and the entry already held stays.
    expect((await client.listBoxes()).data).toEqual([{ id: 8 }]);
    const revalidated = await client.listBoxes({}, { freshness: "require" });
    expect(m.requests[3]!.headers.get("If-None-Match")).toBe('"v1"');
    expect(revalidated.data).toEqual(boxes);
  });

  it("judges an answer that maps to no data (emptyOn) and a download before a byte is written", async () => {
    const written: Uint8Array[] = [];
    const m = mock([json({}, 404), new Response("From: a\r\n\r\nhi", { status: 200 })]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    expect(await failure(client.getOngoingTimeTrack({}, { freshness: "require" }))).toBeInstanceOf(NotConfirmedError);
    const destination = new WritableStream<Uint8Array>({ write: (chunk) => void written.push(chunk) });
    const error = await failure(
      client.downloadMessageOriginal({ path: { messageId: 1 } }, destination, { freshness: "require" }),
    );
    expect(error).toBeInstanceOf(NotConfirmedError);
    expect(written).toEqual([]);
  });
});

describe("keys", () => {
  it("a minted key is a quoted lowercase UUIDv7 whose first 48 bits are the injected clock's milliseconds", () => {
    const now = 0x0190f3c27b1e;
    const key = mintIdempotencyKey(now, (bytes) => bytes.fill(0xff));
    expect(key).toBe('"0190f3c2-7b1e-7fff-bfff-ffffffffffff"');
    expect(mintIdempotencyKey(now, (bytes) => bytes.fill(0))).toBe('"0190f3c2-7b1e-7000-8000-000000000000"');
    expect(mintIdempotencyKey()).toMatch(UUID7);
  });

  it("one key per call, the same on every attempt; none on a read, a PUT or an idempotent POST", async () => {
    const m = mock([
      json({}, 200, honoured),
      json({}, 503, honoured),
      json({}, 201, honoured),
      json({}, 201, honoured),
      json({}, 200),
      json({}, 204),
    ]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    await client.getIdentity();
    await create(client);
    await create(client);
    await client.completeHabit({ path: { day: "2026-03-04", habitId: 1 } } as never);
    await client.updateDefaultSender({ body: { contact_id: 1 } } as never);
    const keys = m.requests.map((r) => r.headers.get("Idempotency-Key"));
    expect(keys[1]).toMatch(UUID7);
    expect(keys[2]).toBe(keys[1]);
    expect(keys[3]).toMatch(UUID7);
    expect(keys[3]).not.toBe(keys[1]);
    expect([keys[0], keys[4], keys[5]]).toEqual([null, null, null]);
  });

  it("a caller's key no header can carry is refused as usage before anything is sent", async () => {
    const m = mock([]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    for (const bad of ["", "x".repeat(258), "a\nb", "café"])
      expect(await failure(create(client, { idempotencyKey: bad }))).toMatchObject({ code: "usage" });
    expect(m.requests).toHaveLength(0);
    const ok = mock([json({}, 201)]);
    await create(new HeyClient({ token: "t", fetch: ok.fetch }), { idempotencyKey: "x".repeat(257) });
    expect(ok.requests[0]!.headers.get("Idempotency-Key")).toBe("x".repeat(257));
  });

  it("a caller's key is checked only where it would be sent: a read ignores it", async () => {
    const m = mock([json([])]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    await client.listBoxes({} as never, { idempotencyKey: "" });
    expect(m.requests).toHaveLength(1);
    expect(m.requests[0]!.headers.get("Idempotency-Key")).toBeNull();
  });
});

describe("keyed retry and the probe", () => {
  it("noRetry, or a client allowing no retries, sends a keyed create once on an honoured origin", async () => {
    for (const [clientOptions, options] of [
      [{}, { noRetry: true }],
      [{ maxRetries: 0 }, {}],
    ] as const) {
      const m = mock([json({}, 200, honoured), json({}, 503, honoured)]);
      const client = new HeyClient({ token: "t", fetch: m.fetch, ...clientOptions });
      await client.getIdentity();
      const error = await failure(create(client, options));
      expect(error).toMatchObject({ httpStatus: 503 });
      expect((error as HeyError).idempotencyKey).toMatch(UUID7);
      expect(m.requests).toHaveLength(2);
    }
  });

  it("a probe that advertises resends the create under the same key", async () => {
    const m = mock([lost(), json({}, 200, honoured), json({}, 201, honoured)]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    client.freshAfter.absorb("v1.a");
    await create(client);
    expect(paths(m.requests)).toEqual(["/calendar/habits.json", "/identity.json", "/calendar/habits.json"]);
    expect(m.requests[1]!.headers.has("Fresh-After")).toBe(false);
    expect(m.requests[1]!.headers.has("Idempotency-Key")).toBe(false);
    expect(m.requests[2]!.headers.get("Idempotency-Key")).toBe(m.requests[0]!.headers.get("Idempotency-Key"));
  });

  it("a probe's own token is not captured, and its failure is discarded", async () => {
    const m = mock([lost(), json({}, 200, { "Fresh-After": "v1.probe" })]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    const error = await failure(create(client));
    expect(error).toMatchObject({ code: "network", retryable: false });
    expect(client.freshAfter.tokens()).toEqual([]);
    const n = mock([lost(), lost()]);
    const other = new HeyClient({ token: "t", fetch: n.fetch });
    expect(await failure(create(other))).toMatchObject({ code: "network", retryable: false });
    expect(paths(n.requests)).toEqual(["/calendar/habits.json", "/identity.json"]);
  });

  it("is not sent: noRetry, a one-attempt policy, a failure to connect, the caller's cancellation, a known origin, an open-world create", async () => {
    const cases: [string, (client: HeyClient) => Promise<unknown>, Reply[]][] = [
      ["noRetry", (c) => create(c, { noRetry: true }), [lost()]],
      ["one attempt", (c) => c.createAccountCancellation({ path: { accountId: 1 } } as never), [lost()]],
      ["not connected", (c) => create(c), [refused()]],
      [
        "cancelled",
        (c) => {
          const controller = new AbortController();
          setTimeout(() => controller.abort(), 10);
          return create(c, { signal: controller.signal });
        },
        [hang],
      ],
      [
        "not honoured",
        async (c) => {
          await c.getIdentity();
          return create(c);
        },
        [json({}, 200), lost()],
      ],
      [
        "open world",
        (c) => c.createMessage({ body: { acting_sender_id: 1, message: { subject: "s", content: "c" } } } as never),
        [lost()],
      ],
    ];
    for (const [name, call, replies] of cases) {
      const count = replies.length;
      const m = mock(replies);
      const client = new HeyClient({ token: "t", fetch: m.fetch });
      await failure(call(client));
      expect(paths(m.requests).filter((p) => p === "/identity.json").length, name).toBe(
        name === "not honoured" ? 1 : 0,
      );
      expect(m.requests, name).toHaveLength(count);
    }
  });

  it("an open-world create is never resent on an honoured origin", async () => {
    const send = (c: HeyClient) =>
      c.createMessage({ body: { acting_sender_id: 1, message: { subject: "s", content: "c" } } } as never);
    for (const reply of [
      json({}, 503, honoured),
      lost(),
      json({ error: "x", code: "idempotency_in_progress" }, 409, honoured),
    ]) {
      const m = mock([json({}, 200, honoured), reply]);
      const client = new HeyClient({ token: "t", fetch: m.fetch });
      await client.getIdentity();
      const error = await failure(send(client));
      expect(error).toBeInstanceOf(HeyError);
      expect((error as HeyError).idempotencyKey).toMatch(UUID7);
      expect(m.requests).toHaveLength(2);
    }
  });
});

describe("refusals and the key on errors", () => {
  it("a keyless resend after idempotency_unsupported is never retried, and its error names no key", async () => {
    const m = mock([
      json({ error: "x", code: "idempotency_unsupported" }, 400, honoured),
      json({}, 503, honoured),
    ]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    const error = await failure(create(client));
    expect(m.requests).toHaveLength(2);
    expect(m.requests[1]!.headers.has("Idempotency-Key")).toBe(false);
    expect(error).toMatchObject({ httpStatus: 503 });
    expect((error as HeyError).idempotencyKey).toBeUndefined();
  });

  it("a keyless resend's lost answer is not retryable and names no key", async () => {
    const m = mock([json({ error: "x", code: "idempotency_unsupported" }, 400), lost()]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    const error = await failure(create(client));
    expect(m.requests).toHaveLength(2);
    expect(m.requests[1]!.headers.has("Idempotency-Key")).toBe(false);
    expect(error).toMatchObject({ code: "network", retryable: false });
    expect((error as HeyError).idempotencyKey).toBeUndefined();
  });

  it("idempotency_unsupported on an open-world create fails as any 400: it is not resent without its key", async () => {
    const send = (c: HeyClient) =>
      c.createMessage({ body: { acting_sender_id: 1, message: { subject: "s", content: "c" } } } as never);
    for (const name of ["createMessage", "createReply"]) {
      const m = mock([
        json({ error: "x", code: "idempotency_unsupported" }, 400, honoured),
        json({}, 201, honoured),
      ]);
      const client = new HeyClient({ token: "t", fetch: m.fetch });
      const error = await failure(
        name === "createMessage"
          ? send(client)
          : client.createReply({ path: { entryId: 1 }, body: { acting_sender_id: 1, message: { content: "c" } } } as never),
      );
      expect(m.requests, name).toHaveLength(1);
      expect(error, name).toMatchObject({ httpStatus: 400 });
      expect((error as HeyError).idempotencyKey, name).toBe(m.requests[0]!.headers.get("Idempotency-Key"));
    }
  });

  it("a keyed create whose success body is not JSON fails carrying its key", async () => {
    const m = mock([
      new Response("{not json", { status: 201, headers: { "Content-Type": "application/json" } }),
    ]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    const error = await failure(create(client, { idempotencyKey: "k-malformed" }));
    expect(error).toMatchObject({ code: "api_error", httpStatus: 201, idempotencyKey: "k-malformed" });
  });

  it("outcome unknown names the key; a refusal code on a request without a key maps as its status", async () => {
    const m = mock([
      json({ error: "x", code: "idempotency_outcome_unknown" }, 409),
      json({ error: "x", code: "idempotency_outcome_unknown" }, 409),
    ]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    const error = await failure(create(client, { idempotencyKey: "k1" }));
    expect(error).toBeInstanceOf(OutcomeUnknownError);
    expect(error).toMatchObject({ code: "api_error", idempotencyKey: "k1", httpStatus: 409, retryable: false });
    const plain = await failure(client.updateDefaultSender({ body: { contact_id: 1 } } as never));
    expect(plain).not.toBeInstanceOf(OutcomeUnknownError);
    expect(plain).toMatchObject({ code: "conflict" });
    expect((plain as HeyError).idempotencyKey).toBeUndefined();
  });

  it("retries spent on an honoured origin: the last 503 keeps its code and carries the key", async () => {
    const m = mock([json({}, 200, honoured), json({}, 503, honoured), json({}, 503, honoured)]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    await client.getIdentity();
    const error = await failure(create(client));
    expect(error).toMatchObject({ code: "api_error", httpStatus: 503, retryable: true });
    expect((error as HeyError).idempotencyKey).toBe(m.requests[2]!.headers.get("Idempotency-Key"));
  });

  it("a keyless resend after a refused key that times out is a network error, not retryable, with no key", async () => {
    const m = mock([json({ error: "x", code: "idempotency_unsupported" }, 400, honoured), hang]);
    const client = new HeyClient({ token: "t", fetch: m.fetch, timeoutMs: 100 });
    const error = await failure(create(client));
    expect(m.requests).toHaveLength(2);
    expect(m.requests[1]!.headers.has("Idempotency-Key")).toBe(false);
    expect(error).toBeInstanceOf(HeyError);
    expect(error).toMatchObject({ code: "network", retryable: false });
    expect((error as HeyError).idempotencyKey).toBeUndefined();
    expect((error as HeyError).hint).not.toMatch(/Idempotency-Key/);
  });

  it("a keyed create that times out before anything went out is left as it was", async () => {
    const fetch = async () => {
      throw new Error("unreachable");
    };
    const client = new HeyClient({ token: { getToken: () => new Promise<string>(() => {}) }, fetch, timeoutMs: 20 });
    const error = await failure(create(client, { idempotencyKey: "k-unsent" }));
    expect(error).not.toBeInstanceOf(HeyError);
    expect((error as Error).name).toBe("TimeoutError");
  });

  it("a send's kept-draft error carries the create's key", async () => {
    const m = mock([new Response(null, { status: 303, headers: { Location: "/messages/77/edit" } })]);
    const client = new HeyClient({ token: "t", fetch: m.fetch });
    const error = await failure(
      client.createMessage({ body: { acting_sender_id: 5, message: { subject: "s", content: "c" } } } as never),
    );
    expect(error).toBeInstanceOf(HeyError);
    expect(keptDraftId((error as HeyError).location)).toBe(77);
    expect(m.requests).toHaveLength(1);
    expect((error as HeyError).idempotencyKey).toMatch(UUID7);
    expect((error as HeyError).idempotencyKey).toBe(m.requests[0]!.headers.get("Idempotency-Key"));
  });

  it("one error instance a fetch hands two keyed creates is copied, each naming its own call's key", async () => {
    for (const shared of [
      new HeyError("network", "shared", 0, true),
      new Error("shared"),
    ]) {
      const fetch: typeof globalThis.fetch = async () => {
        throw shared;
      };
      const client = new HeyClient({ token: "t", fetch, maxRetries: 0 });
      const first = (await failure(create(client, { idempotencyKey: "k-first" }))) as HeyError;
      const snapshot = { ...first, message: first.message, cause: first.cause };
      const second = (await failure(create(client, { idempotencyKey: "k-second" }))) as HeyError;
      const label = shared.constructor.name;
      for (const error of [first, second]) {
        expect(error, label).toBeInstanceOf(HeyError);
        expect(error, label).toMatchObject({ code: "network", retryable: false });
        expect(error, label).not.toBe(shared);
      }
      expect(first.idempotencyKey, label).toBe("k-first");
      expect(second.idempotencyKey, label).toBe("k-second");
      expect(second, label).not.toBe(first);
      // The first call's error is as it was, and the shared instance was never changed.
      expect({ ...first, message: first.message, cause: first.cause }, label).toEqual(snapshot);
      expect(first.idempotencyKey, label).toBe("k-first");
      if (shared instanceof HeyError)
        expect(shared, label).toMatchObject({ retryable: true, idempotencyKey: undefined });
    }
  });

  it("the client's timeout is a lost answer carrying the key; the caller's cancellation passes as it is", async () => {
    const m = mock([hang]);
    const client = new HeyClient({ token: "t", fetch: m.fetch, timeoutMs: 50, maxRetries: 0 });
    const timedOut = await failure(create(client, { idempotencyKey: "k-timeout" }));
    expect(timedOut).toMatchObject({ code: "network", retryable: false, idempotencyKey: "k-timeout" });
    const controller = new AbortController();
    const n = mock([hang]);
    const pending = create(new HeyClient({ token: "t", fetch: n.fetch }), { signal: controller.signal });
    setTimeout(() => controller.abort(), 10);
    const cancelled = await failure(pending);
    expect(cancelled).not.toBeInstanceOf(HeyError);
    expect((cancelled as Error).name).toBe("AbortError");
  });
});
