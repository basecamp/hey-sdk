import { afterEach, describe, expect, it, vi } from "vitest";
import {
  createServer as createHttpServer,
  type IncomingMessage,
} from "node:http";
import { createServer, type Server, type Socket } from "node:net";
import { HeyClient, HeyError } from "../src/index.js";
import { storageBounds } from "../src/storage-hop.js";

// The upload's PUT to storage (src/storage-hop.ts), through the transport uploadBytes really
// builds: only the stall bound is shortened, through storageBounds.stallMs.

const SECRET = "STORAGESIGNATURE";
// Plain-http storage is taken only by a client that talks to HEY over plain http.
const LOOPBACK = "http://localhost";
const defaultStall = storageBounds.stallMs;
const servers: Server[] = [];
afterEach(() => {
  storageBounds.stallMs = defaultStall;
  for (const server of servers.splice(0)) server.close();
});

/** A storage service at a raw TCP listener, counting connections and handing each to serve. */
async function blackHole(serve: (socket: Socket) => void) {
  const sockets: Socket[] = [];
  let accepted = 0;
  const server = createServer((socket) => {
    accepted++;
    sockets.push(socket);
    socket.on("error", () => {});
    serve(socket);
  });
  const close = server.close.bind(server);
  server.close = (callback?: (error?: Error) => void) => {
    for (const socket of sockets) socket.destroy();
    return close(callback);
  };
  servers.push(server);
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address() as { port: number };
  return {
    url: (scheme = "http") =>
      `${scheme}://127.0.0.1:${port}/bucket/key?X-Amz-Signature=${SECRET}`,
    accepted: () => accepted,
  };
}

/** Reads one request's head and its Content-Length body, then calls answer. */
function readsRequest(answer: (socket: Socket) => void) {
  return (socket: Socket) => {
    let buffered = Buffer.alloc(0);
    const onData = (chunk: Buffer) => {
      buffered = Buffer.concat([buffered, chunk]);
      const end = buffered.indexOf("\r\n\r\n");
      if (end < 0) return;
      const length = Number(
        /content-length:\s*(\d+)/i.exec(
          buffered.subarray(0, end).toString(),
        )?.[1] ?? 0,
      );
      if (buffered.length < end + 4 + length) return;
      socket.off("data", onData);
      answer(socket);
    };
    socket.on("data", onData);
  };
}

const target = (url: string) => ({
  signed_id: "signed",
  attachable_sgid: "sgid",
  direct_upload: {
    url,
    headers: { "Content-Type": "application/octet-stream" },
  },
});

async function failure(promise: Promise<unknown>): Promise<HeyError> {
  const error = await promise.then(
    () => undefined,
    (value: unknown) => value,
  );
  expect(error).toBeInstanceOf(HeyError);
  return error as HeyError;
}

/** A storage bound in the phase named: a retryable network error, not a cancellation. */
function expectTimeout(error: HeyError, phase: string) {
  expect(error.code).toBe("network");
  expect(error.retryable).toBe(true);
  expect(error.name).toBe("HeyError");
  expect(error.message).toContain(phase);
  expect((error.cause as Error).name).toBe("TimeoutError");
  expect(`${error.message} ${String(error.cause)} ${error.hint}`).not.toContain(
    SECRET,
  );
}

describe("upload to storage", () => {
  it("fails as a network timeout when storage takes the request and never answers, sent once", async () => {
    storageBounds.stallMs = 300;
    const storage = await blackHole((socket) => socket.resume());
    const start = performance.now();
    const error = await failure(
      new HeyClient({ token: "x", baseUrl: LOOPBACK }).uploadBytes(
        target(storage.url()),
        new Uint8Array([1, 2, 3]),
      ),
    );
    expectTimeout(
      error,
      "stalled: no bytes moved for 300ms while waiting for the storage service to answer",
    );
    expect(performance.now() - start).toBeLessThan(3000);
    expect(storage.accepted()).toBe(1);
  });

  it("fails as a stall while sending the file when storage stops reading the body", async () => {
    storageBounds.stallMs = 300;
    const storage = await blackHole((socket) => socket.pause());
    const start = performance.now();
    const error = await failure(
      new HeyClient({ token: "x", baseUrl: LOOPBACK }).uploadBytes(
        target(storage.url()),
        new Uint8Array(64 << 20),
      ),
    );
    expectTimeout(
      error,
      "stalled: no bytes moved for 300ms while sending the file",
    );
    expect(performance.now() - start).toBeLessThan(5000);
    expect(storage.accepted()).toBe(1);
  });

  // What separates the stall bound from a cap on the whole transfer, the client's timeout
  // included: storage reads the body in bursts with a pause after each, never as long as
  // the bound, so the PUT takes several bounds and many client timeouts in all. A burst is
  // larger than what loopback buffers hold (about 1 MiB on macOS, a few on Linux), so once
  // the socket has taken the last byte storage has at most one pause of reading left.
  it("succeeds when a slow but progressing upload outlasts several stall bounds and the client's timeout", async () => {
    const stall = 800;
    const burst = 16 << 20;
    const pause = 300;
    const bursts = 10;
    storageBounds.stallMs = stall;
    let reading = 0;
    const storage = createHttpServer((req: IncomingMessage, res) => {
      const start = performance.now();
      let taken = 0;
      req.on("data", (chunk: Buffer) => {
        taken += chunk.byteLength;
        if (taken >= burst) {
          taken -= burst;
          req.pause();
          setTimeout(() => req.resume(), pause);
        }
      });
      req.on("end", () => {
        reading = performance.now() - start;
        res.writeHead(204).end();
      });
    });
    let connections = 0;
    storage.on("connection", () => connections++);
    servers.push(storage as unknown as Server);
    await new Promise<void>((resolve) =>
      storage.listen(0, "127.0.0.1", resolve),
    );
    const { port } = storage.address() as { port: number };
    const start = performance.now();
    await new HeyClient({ token: "x", baseUrl: LOOPBACK, timeoutMs: stall / 2 }).uploadBytes(
      target(`http://127.0.0.1:${port}/bucket/key?X-Amz-Signature=${SECRET}`),
      new Uint8Array(bursts * burst),
    );
    const elapsed = performance.now() - start;
    expect(elapsed).toBeGreaterThan(3 * stall);
    expect(reading).toBeGreaterThan(3 * stall);
    expect(connections).toBe(1);
    storage.closeAllConnections();
  }, 30_000);

  it("keeps a 2xx status whose answer body then stalls", async () => {
    storageBounds.stallMs = 300;
    const storage = await blackHole(
      readsRequest((socket) =>
        socket.write("HTTP/1.1 201 Created\r\nContent-Length: 10\r\n\r\nab"),
      ),
    );
    await new HeyClient({ token: "x", baseUrl: LOOPBACK }).uploadBytes(
      target(storage.url()),
      new Uint8Array([1]),
    );
    expect(storage.accepted()).toBe(1);
  });

  // The stall bound stays at its two minutes here, past the test's own limit, so an answer that
  // waited on the body at all would fail the test.
  it.each([
    ["stalls", "Content-Length: 10\r\n\r\nab", false],
    ["runs past the body cap", `Content-Length: 1000\r\n\r\n${"x".repeat(1000)}`, false],
    ["is cut off", "Content-Length: 10\r\n\r\nab", true],
  ])("answers a 503 with its status when its body %s", async (_, rest, cut) => {
    const storage = await blackHole(
      readsRequest((socket) => {
        const answer = `HTTP/1.1 503 Service Unavailable\r\nX-Request-Id: r\r\n${rest}`;
        if (cut) socket.end(answer);
        else socket.write(answer);
      }),
    );
    const error = await failure(
      new HeyClient({
        token: "x",
        baseUrl: LOOPBACK,
        maxResponseBodyBytes: 100,
      }).uploadBytes(target(storage.url()), new Uint8Array([1])),
    );
    expect(error).toMatchObject({
      code: "api_error",
      httpStatus: 503,
      retryable: true,
      requestId: "r",
    });
    expect(storage.accepted()).toBe(1);
  });

  it.each([undefined, "https://app.hey.com"])(
    "refuses plain-http storage under an https baseUrl (%s), connecting nowhere",
    async (baseUrl) => {
      const storage = await blackHole(
        readsRequest((socket) =>
          socket.end("HTTP/1.1 204 No Content\r\n\r\n"),
        ),
      );
      const fetch = vi.fn();
      const error = await failure(
        new HeyClient({ token: "x", baseUrl, fetch }).uploadBytes(
          target(storage.url()),
          new Uint8Array([1]),
        ),
      );
      expect(error.code).toBe("usage");
      expect(error.message).not.toContain(SECRET);
      expect(storage.accepted()).toBe(0);
      expect(fetch).not.toHaveBeenCalled();
    },
  );

  it("carries no location on storage's redirect: where storage points is not HEY's", async () => {
    const storage = await blackHole(
      readsRequest((socket) =>
        socket.end(
          "HTTP/1.1 302 Found\r\nLocation: /bucket/elsewhere\r\nContent-Length: 0\r\n\r\n",
        ),
      ),
    );
    const error = await failure(
      new HeyClient({ token: "x", baseUrl: LOOPBACK }).uploadBytes(
        target(storage.url()),
        new Uint8Array([1]),
      ),
    );
    expect(error).toMatchObject({ code: "api_error", httpStatus: 302 });
    expect(error.location).toBeUndefined();
    expect(storage.accepted()).toBe(1);
  });

  it.each<Record<string, string>>([
    { "X-Bad": "a\r\nInjected: b" },
    { "Bad Name": "value" },
    { "X-Bad": "a\u0001b" },
    { "X-Bad": "a\u007fb" },
  ])("refuses a header storage cannot be sent, without quoting it: %o", async (headers) => {
    const storage = await blackHole((socket) => socket.resume());
    const error = await failure(
      new HeyClient({ token: "x", baseUrl: LOOPBACK }).uploadBytes(
        {
          ...target(storage.url()),
          direct_upload: { url: storage.url(), headers },
        },
        new Uint8Array([1]),
      ),
    );
    expect(error).toMatchObject({ code: "api_error" });
    expect(error.cause).toBeUndefined();
    expect(error.message).not.toMatch(/Injected|Bad Name|X-Bad/);
    expect(storage.accepted()).toBe(0);
  });

  it("bounds the connection by the stall bound when it is shorter: a host that never speaks TLS", async () => {
    storageBounds.stallMs = 300;
    const storage = await blackHole((socket) => socket.resume());
    const error = await failure(
      new HeyClient({ token: "x" }).uploadBytes(
        target(storage.url("https")),
        new Uint8Array([1]),
      ),
    );
    expectTimeout(
      error,
      "stalled: no bytes moved for 300ms while connecting to the storage service",
    );
  });

  it("gives up a TLS handshake that never completes at its own 10 seconds", async () => {
    storageBounds.stallMs = 60_000;
    const storage = await blackHole((socket) => socket.resume());
    const start = performance.now();
    const error = await failure(
      new HeyClient({ token: "x" }).uploadBytes(
        target(storage.url("https")),
        new Uint8Array([1]),
      ),
    );
    const elapsed = performance.now() - start;
    expectTimeout(error, "timed out while connecting to the storage service");
    expect(elapsed).toBeGreaterThanOrEqual(storageBounds.tlsMs - 50);
    expect(elapsed).toBeLessThan(storageBounds.tlsMs + 5000);
  }, 20_000);

  it("is cancelled by the caller's signal as an AbortError, not a timeout", async () => {
    const storage = await blackHole((socket) => socket.resume());
    const controller = new AbortController();
    const upload = new HeyClient({ token: "x", baseUrl: LOOPBACK }).uploadBytes(
      target(storage.url()),
      new Uint8Array([1]),
      { signal: controller.signal },
    );
    setTimeout(() => controller.abort(), 100);
    await expect(upload).rejects.toMatchObject({ name: "AbortError" });
  });
});

describe("upload body", () => {
  // The bytes are the caller's until uploadBytes is called; the upload is reserved against
  // their checksum, so what goes to storage is what they held at the call, whatever the
  // caller does with its array while the PUT is in flight.
  it("sends the bytes as they were at the call when the caller then changes its array", async () => {
    let received: Buffer | undefined;
    const storage = createHttpServer((req: IncomingMessage, res) => {
      const chunks: Buffer[] = [];
      req.on("data", (chunk: Buffer) => chunks.push(chunk));
      req.on("end", () => {
        received = Buffer.concat(chunks);
        res.writeHead(204).end();
      });
    });
    servers.push(storage as unknown as Server);
    await new Promise<void>((resolve) =>
      storage.listen(0, "127.0.0.1", resolve),
    );
    const { port } = storage.address() as { port: number };
    const bytes = new Uint8Array(4 << 20).fill(0xaa);
    const upload = new HeyClient({ token: "x", baseUrl: LOOPBACK }).uploadBytes(
      target(`http://127.0.0.1:${port}/bucket/key?X-Amz-Signature=${SECRET}`),
      bytes,
    );
    bytes.fill(0);
    await upload;
    storage.closeAllConnections();
    expect(received?.byteLength).toBe(4 << 20);
    expect(received!.every((byte) => byte === 0xaa)).toBe(true);
  });
});

it("keeps the client's timeout on API requests", async () => {
  const api = await blackHole((socket) => socket.resume());
  const start = performance.now();
  await expect(
    new HeyClient({
      token: "x",
      baseUrl: new URL(api.url()).origin,
      timeoutMs: 200,
      maxRetries: 0,
    }).listBoxes(),
  ).rejects.toMatchObject({ name: "TimeoutError" });
  expect(performance.now() - start).toBeLessThan(2000);
});
