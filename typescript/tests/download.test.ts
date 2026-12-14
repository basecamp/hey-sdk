import { describe, it, expect } from "vitest";
import { HeyClient } from "../src/index.js";

const ORIGINAL =
  "From: ada@example.com\r\nTo: bob@example.com\r\nSubject: Plans\r\n\r\nSee you Friday.\r\n";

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

function collector() {
  const chunks: Uint8Array[] = [];
  let closed = false;
  let aborted = false;
  const stream = new WritableStream<Uint8Array>({
    write: (chunk) => {
      chunks.push(chunk);
    },
    close: () => {
      closed = true;
    },
    abort: () => {
      aborted = true;
    },
  });
  return {
    stream,
    text: () => Buffer.concat(chunks).toString(),
    closed: () => closed,
    aborted: () => aborted,
  };
}

describe("a message's original email", () => {
  it("is written to the destination from the path as written, asked for as message/rfc822", async () => {
    const m = mock([
      new Response(ORIGINAL, { headers: { "Content-Type": "message/rfc822" } }),
    ]);
    const destination = collector();

    const answer = await new HeyClient({ token: "secret", fetch: m.fetch }).downloadMessageOriginal(
      { path: { messageId: 42 } },
      destination.stream,
    );

    expect(new URL(m.requests[0]!.url).pathname).toBe("/messages/42/original");
    expect(m.requests[0]!.headers.get("Accept")).toBe("message/rfc822");
    expect(answer.written).toBe(ORIGINAL.length);
    expect(answer.headers.get("Content-Type")).toBe("message/rfc822");
    expect(destination.text()).toBe(ORIGINAL);
    expect(destination.closed()).toBe(true);
  });

  it("is resent after a 503 before anything is written", async () => {
    const m = mock([
      new Response("", { status: 503, headers: { "Retry-After": "0" } }),
      new Response(ORIGINAL, { headers: { "Content-Type": "message/rfc822" } }),
    ]);
    const destination = collector();

    const answer = await new HeyClient({ token: "secret", fetch: m.fetch, baseDelayMs: 1 }).downloadMessageOriginal(
      { path: { messageId: 42 } },
      destination.stream,
    );

    expect(m.requests).toHaveLength(2);
    expect(answer.written).toBe(ORIGINAL.length);
    expect(destination.text()).toBe(ORIGINAL);
  });

  it("of a message never emailed is a not-found error, and nothing is written", async () => {
    const m = mock([new Response("", { status: 404 })]);
    const destination = collector();

    await expect(
      new HeyClient({ token: "secret", fetch: m.fetch }).downloadMessageOriginal(
        { path: { messageId: 42 } },
        destination.stream,
      ),
    ).rejects.toMatchObject({ code: "not_found" });
    expect(destination.text()).toBe("");
    expect(destination.closed()).toBe(false);
  });

  it("cut off part way aborts the destination and is not retryable once bytes reached it", async () => {
    let pulls = 0;
    const body = new ReadableStream<Uint8Array>({
      pull(controller) {
        if (pulls++ === 0)
          controller.enqueue(new TextEncoder().encode(ORIGINAL.slice(0, 10)));
        else controller.error(new Error("connection reset"));
      },
    });
    const m = mock([new Response(body, { headers: { "Content-Type": "message/rfc822" } })]);
    const destination = collector();

    await expect(
      new HeyClient({ token: "secret", fetch: m.fetch }).downloadMessageOriginal(
        { path: { messageId: 42 } },
        destination.stream,
      ),
    ).rejects.toMatchObject({ code: "network", retryable: false });
    expect(m.requests).toHaveLength(1);
    expect(destination.aborted()).toBe(true);
  });

  it("is not retryable once a write to the destination fails, even part way through its chunk", async () => {
    const taken: string[] = [];
    const destination = new WritableStream<Uint8Array>({
      write: (chunk) => {
        taken.push(new TextDecoder().decode(chunk.slice(0, 4)));
        throw new Error("disk full");
      },
    });
    const m = mock([
      new Response(ORIGINAL, { headers: { "Content-Type": "message/rfc822" } }),
      new Response(ORIGINAL, { headers: { "Content-Type": "message/rfc822" } }),
    ]);

    await expect(
      new HeyClient({ token: "secret", fetch: m.fetch }).downloadMessageOriginal(
        { path: { messageId: 42 } },
        destination,
      ),
    ).rejects.toMatchObject({ code: "network", retryable: false });
    expect(m.requests).toHaveLength(1);
    expect(taken).toEqual(["From"]);
  });

  it("ends when the destination stops taking bytes and nothing moves for the client's timeout", async () => {
    const destination = new WritableStream<Uint8Array>({
      write: () => new Promise<void>(() => {}),
    });
    const m = mock([new Response(ORIGINAL, { headers: { "Content-Type": "message/rfc822" } })]);

    await expect(
      new HeyClient({ token: "secret", fetch: m.fetch, timeoutMs: 100 }).downloadMessageOriginal(
        { path: { messageId: 42 } },
        destination,
      ),
    ).rejects.toMatchObject({ code: "network", retryable: false });
    expect(m.requests).toHaveLength(1);
  });

  it("ends when a body the timeout can't reach stops sending, and when the caller cancels", async () => {
    const stalled = () =>
      new Response(
        new ReadableStream<Uint8Array>({
          start(controller) {
            controller.enqueue(new TextEncoder().encode(ORIGINAL.slice(0, 10)));
          },
        }),
        { headers: { "Content-Type": "message/rfc822" } },
      );
    const m = mock([stalled(), stalled()]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch, timeoutMs: 100 });

    await expect(
      client.downloadMessageOriginal({ path: { messageId: 42 } }, collector().stream),
    ).rejects.toMatchObject({ code: "network", retryable: false });

    const cancel = new AbortController();
    const cancelled = client.downloadMessageOriginal(
      { path: { messageId: 42 } },
      collector().stream,
      { signal: cancel.signal },
    );
    setTimeout(() => cancel.abort(), 20);
    await expect(cancelled).rejects.toMatchObject({ retryable: false });
    expect(m.requests).toHaveLength(2);
  });

  it("goes on past the client's timeout while bytes keep arriving", async () => {
    let sent = 0;
    const body = new ReadableStream<Uint8Array>({
      async pull(controller) {
        if (sent === 6) return controller.close();
        await new Promise((resolve) => setTimeout(resolve, 40));
        controller.enqueue(new TextEncoder().encode(String(sent++)));
      },
    });
    const m = mock([new Response(body, { headers: { "Content-Type": "message/rfc822" } })]);
    const destination = collector();

    const answer = await new HeyClient({ token: "secret", fetch: m.fetch, timeoutMs: 100 }).downloadMessageOriginal(
      { path: { messageId: 42 } },
      destination.stream,
    );

    expect(answer.written).toBe(6);
    expect(destination.text()).toBe("012345");
  });
});
