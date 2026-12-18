import { describe, it, expect, vi } from "vitest";
import { HeyClient, HeyError } from "../src/index.js";
import { stringifyJSON } from "../src/security.js";

const json = (body: unknown, status = 200, headers: Record<string, string> = {}) =>
  new Response(stringifyJSON(body), {
    status,
    headers: { "Content-Type": "application/json", ...headers },
  });

function mock(responses: Response[]) {
  const requests: Request[] = [];
  const fetch: typeof globalThis.fetch = async (input, init) => {
    requests.push(new Request(input, init));
    const response = responses.shift();
    if (!response) throw new Error("Unexpected request");
    return response;
  };
  return { fetch, requests };
}

const boxes = [{ id: 7, kind: "imbox", name: "Imbox" }];

describe("request options", () => {
  it("noRetry sends a read once though its policy would resend the 503", async () => {
    const m = mock([json({}, 503), json(boxes)]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });
    const failure = await client.listBoxes({}, { noRetry: true }).catch((e: unknown) => e);
    expect(failure).toBeInstanceOf(HeyError);
    expect((failure as HeyError).httpStatus).toBe(503);
    expect(m.requests).toHaveLength(1);
  });

  it("noRetry hands back a network failure on a read rather than resending it", async () => {
    const requests: Request[] = [];
    const client = new HeyClient({
      token: "secret",
      fetch: async (input, init) => {
        requests.push(new Request(input, init));
        throw new TypeError("connection reset");
      },
    });
    const failure = await client.listBoxes({}, { noRetry: true }).catch((e: unknown) => e);
    expect((failure as HeyError).code).toBe("network");
    expect(requests).toHaveLength(1);
  });

  it("noRetry still resends a 401 a credential refresh answered", async () => {
    const m = mock([json({}, 401), json(boxes)]);
    const refresh = vi.fn();
    const client = new HeyClient({ token: { getToken: () => "token", refresh }, fetch: m.fetch });
    const result = await client.listBoxes({}, { noRetry: true });
    expect(result.data).toEqual(boxes);
    expect(m.requests).toHaveLength(2);
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("noCache neither consults nor fills the cache, and leaves what a default read stored", async () => {
    const m = mock([
      json(boxes, 200, { ETag: '"v1"' }),
      json(boxes, 200, { ETag: '"v1"' }),
      json(boxes, 200, { ETag: '"v1"' }),
      new Response(null, { status: 304, headers: { ETag: '"v1"' } }),
    ]);
    const client = new HeyClient({ token: "secret", cache: true, fetch: m.fetch });
    await client.listBoxes({}, { noCache: true }); // stores nothing
    await client.listBoxes(); // goes out unconditional, and stores
    await client.listBoxes({}, { noCache: true }); // does not consult what was stored
    const cached = await client.listBoxes(); // still revalidates against it
    expect(m.requests.map((r) => r.headers.get("If-None-Match"))).toEqual([null, null, null, '"v1"']);
    expect(cached.data).toEqual(boxes);
  });

  it("carries the options onto every page a walk reads", async () => {
    const m = mock([
      json([], 200, { Link: "</contacts.json?page=2>; rel=next" }),
      json({}, 503),
      json([]),
    ]);
    const walk = new HeyClient({ token: "secret", fetch: m.fetch }).pages("ListContacts", {}, { noRetry: true });
    await walk.next();
    await expect(walk.next()).rejects.toMatchObject({ httpStatus: 503 });
    expect(m.requests).toHaveLength(2);
  });
});
