import { afterEach, describe, expect, it } from "vitest";
import {
  createServer as createHttpServer,
  type IncomingMessage,
} from "node:http";
import { createServer, type Server, type Socket } from "node:net";
import { spawn } from "node:child_process";
import { fileURLToPath } from "node:url";
import { HeyClient, HeyError } from "../src/index.js";
import {
  httpsFallsBackToHttpProxy,
  storageBounds,
} from "../src/storage-hop.js";

// The upload's PUT to storage (src/storage-hop.ts), through the transport uploadBytes really
// builds: only the stall bound is shortened, through storageBounds.stallMs.

const SECRET = "STORAGESIGNATURE";
const agentProxies = (version: string) => {
  const [major, minor] = version.split(".").map(Number) as [number, number];
  return (
    major > 24 || (major === 24 && minor >= 5) || (major === 22 && minor >= 21)
  );
};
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
      new HeyClient({ token: "x" }).uploadBytes(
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
      new HeyClient({ token: "x" }).uploadBytes(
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
    await new HeyClient({ token: "x", timeoutMs: stall / 2 }).uploadBytes(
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
    await new HeyClient({ token: "x" }).uploadBytes(
      target(storage.url()),
      new Uint8Array([1]),
    );
    expect(storage.accepted()).toBe(1);
  });

  it("keeps a 503 status whose answer body then stalls", async () => {
    storageBounds.stallMs = 300;
    const storage = await blackHole(
      readsRequest((socket) =>
        socket.write(
          "HTTP/1.1 503 Service Unavailable\r\nContent-Length: 10\r\n\r\nab",
        ),
      ),
    );
    const error = await failure(
      new HeyClient({ token: "x" }).uploadBytes(
        target(storage.url()),
        new Uint8Array([1]),
      ),
    );
    expect(error).toMatchObject({
      code: "api_error",
      httpStatus: 503,
      retryable: true,
    });
    expect(storage.accepted()).toBe(1);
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
    const upload = new HeyClient({ token: "x" }).uploadBytes(
      target(storage.url()),
      new Uint8Array([1]),
      { signal: controller.signal },
    );
    setTimeout(() => controller.abort(), 100);
    await expect(upload).rejects.toMatchObject({ name: "AbortError" });
  });

  // Node's own proxy support (NODE_USE_ENV_PROXY) reads the environment once per process
  // and skips loopback targets, so a child with HTTPS_PROXY set uploads to a storage host
  // that is not loopback, and the proxy here takes the CONNECT and never answers. node:http
  // has proxy support from Node 22.21 and 24.5 (on 24.0–24.4 the PUT stays on fetch: see
  // storage-hop-fallback.test.ts); older Node 22 has it in neither node:http nor fetch.
  // Node's fetch sends https through HTTP_PROXY when HTTPS_PROXY is unset; the PUT must too.
  it
    .skipIf(!agentProxies(process.versions.node))
    .each(["HTTPS_PROXY", "HTTP_PROXY"])(
    "bounds a CONNECT to a proxy that never answers, set as %s",
    async (variable) => {
      const connects: string[] = [];
      const proxy = await blackHole((socket) =>
        socket.once("data", (chunk: Buffer) =>
          connects.push(chunk.toString().split("\r\n")[0]!),
        ),
      );
      const env: Record<string, string> = {};
      for (const [name, value] of Object.entries(process.env))
        if (
          value !== undefined &&
          !/^(https?_proxy|no_proxy|all_proxy)$/i.test(name)
        )
          env[name] = value;
      env.NODE_USE_ENV_PROXY = "1";
      env[variable] = new URL(proxy.url()).origin;
      const child = spawn(
        process.execPath,
        [
          "--import",
          "tsx",
          fileURLToPath(
            new URL("./fixtures/storage-proxy-child.ts", import.meta.url),
          ),
        ],
        { env, cwd: fileURLToPath(new URL("..", import.meta.url)) },
      );
      let out = "";
      child.stdout.on("data", (chunk: Buffer) => (out += chunk));
      child.stderr.on("data", (chunk: Buffer) => (out += chunk));
      const code = await new Promise<number | null>((resolve) =>
        child.on("exit", resolve),
      );
      expect(code, out).toBe(0);
      const result = JSON.parse(out.trim().split("\n").at(-1)!) as {
        code: string;
        retryable: boolean;
        message: string;
        elapsed: number;
      };
      expect(result.code).toBe("network");
      expect(result.retryable).toBe(true);
      expect(result.message).toContain(
        "while connecting to the storage service",
      );
      expect(result.message).not.toContain(SECRET);
      expect(result.elapsed).toBeLessThan(5000);
      expect(connects).toEqual(["CONNECT storage.hey-sdk.test:443 HTTP/1.1"]);
    },
    20_000,
  );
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
    const upload = new HeyClient({ token: "x" }).uploadBytes(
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

// The storage agent's proxy for an https PUT is the one Node's fetch (undici's
// EnvHttpProxyAgent) would choose: a lowercase variable set at all, even empty, before the
// uppercase one, then the HTTP proxy.
describe("storage proxy choice", () => {
  const effective = (env: Record<string, string | undefined>) => {
    const chosen = httpsFallsBackToHttpProxy(env, true)!;
    return chosen.https_proxy || chosen.HTTPS_PROXY || undefined;
  };

  it("takes https_proxy before HTTPS_PROXY", () => {
    expect(
      effective({ https_proxy: "http://lower", HTTPS_PROXY: "http://upper" }),
    ).toBe("http://lower");
  });

  it("takes HTTPS_PROXY when https_proxy is unset", () => {
    expect(
      effective({ HTTPS_PROXY: "http://upper", HTTP_PROXY: "http://plain" }),
    ).toBe("http://upper");
  });

  it("falls back to the HTTP proxy when https_proxy is set empty, as fetch does", () => {
    expect(
      effective({
        https_proxy: "",
        HTTPS_PROXY: "http://upper",
        HTTP_PROXY: "http://plain",
      }),
    ).toBe("http://plain");
  });

  it("goes direct when https_proxy is set empty and no HTTP proxy is set", () => {
    expect(
      effective({ https_proxy: "", HTTPS_PROXY: "http://upper" }),
    ).toBeUndefined();
  });

  it("falls back to http_proxy before HTTP_PROXY", () => {
    expect(
      effective({ http_proxy: "http://lower", HTTP_PROXY: "http://upper" }),
    ).toBe("http://lower");
  });

  it("leaves a plain http PUT's environment alone", () => {
    const env = { https_proxy: "", HTTPS_PROXY: "http://upper" };
    expect(httpsFallsBackToHttpProxy(env, false)).toBe(env);
  });
});
