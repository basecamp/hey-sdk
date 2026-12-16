import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import http from "node:http";
import { setFlagsFromString } from "node:v8";
import { runInNewContext } from "node:vm";
import { afterEach, describe, expect, it, vi } from "vitest";
import { HeyClient } from "../src/index.js";
import { drainStorageAnswer, storageBounds } from "../src/storage-hop.js";

// The upload's PUT goes on the SDK's own transport, with its bounds by phase
// (storage-hop.test.ts), only when no proxy is in play. With any proxy configuration present
// it stays on the client's fetch, which chooses the proxy, without timeoutMs as a whole.

const upload = {
  signed_id: "signed",
  attachable_sgid: "sgid",
  direct_upload: {
    url: "https://storage.hey-sdk.test/bucket/key?X-Amz-Signature=STORAGESIGNATURE",
    headers: { "Content-Type": "application/octet-stream" },
  },
};
const defaultStall = storageBounds.stallMs;
afterEach(() => {
  vi.unstubAllEnvs();
  storageBounds.stallMs = defaultStall;
});

it("takes the SDK's own transport when no proxy is in play", async () => {
  const received: string[] = [];
  const storage = createServer((req, res) => {
    received.push(`${req.method} ${req.url}`);
    req.resume();
    req.on("end", () => res.writeHead(204).end());
  });
  await new Promise<void>((resolve) => storage.listen(0, "127.0.0.1", resolve));
  try {
    const { port } = storage.address() as AddressInfo;
    const fetch = vi.fn(async () => new Response(null, { status: 204 }));
    await new HeyClient({ token: "x", fetch, baseUrl: "http://localhost" }).uploadBytes(
      {
        ...upload,
        direct_upload: {
          ...upload.direct_upload,
          url: `http://127.0.0.1:${port}/bucket/key`,
        },
      },
      new Uint8Array([1]),
    );
    expect(fetch).not.toHaveBeenCalled();
    expect(received).toEqual(["PUT /bucket/key"]);
  } finally {
    storage.closeAllConnections();
    await new Promise((resolve) => storage.close(resolve));
  }
});

describe("with a proxy in play", () => {
  const viaFetch = async (timeoutMs?: number, answer?: () => Promise<Response>) => {
    const calls: { url: string; init: RequestInit }[] = [];
    const fetch = vi.fn(async (url: URL | RequestInfo, init?: RequestInit) => {
      calls.push({ url: String(url), init: init! });
      return answer ? answer() : new Response(null, { status: 204 });
    });
    const bytes = new Uint8Array([1, 2, 3]);
    const sent = new HeyClient({ token: "x", fetch, timeoutMs }).uploadBytes(
      upload,
      bytes,
    );
    bytes.fill(0);
    await sent;
    return calls;
  };

  it.each([
    "HTTPS_PROXY",
    "https_proxy",
    "HTTP_PROXY",
    "http_proxy",
    "NODE_USE_ENV_PROXY",
  ])("sends the PUT through the client's fetch when %s is set", async (name) => {
    vi.stubEnv(name, name === "NODE_USE_ENV_PROXY" ? "1" : "");
    const calls = await viaFetch();
    expect(calls).toHaveLength(1);
    expect(calls[0]!.url).toBe(upload.direct_upload.url);
    expect(calls[0]!.init.method).toBe("PUT");
    expect([...(calls[0]!.init.body as Uint8Array)]).toEqual([1, 2, 3]);
    expect(new Headers(calls[0]!.init.headers).get("authorization")).toBeNull();
  });

  it("sends the PUT through the client's fetch when Node's global agent carries a proxy", async () => {
    const options = (http.globalAgent as unknown as {
      options: { proxyEnv?: Record<string, string> };
    }).options;
    options.proxyEnv = { HTTP_PROXY: "http://proxy.test:3128" };
    try {
      expect(await viaFetch()).toHaveLength(1);
    } finally {
      delete options.proxyEnv;
    }
  });

  it("carries no location on storage's redirect answered through fetch", async () => {
    vi.stubEnv("HTTPS_PROXY", "http://proxy.test:3128");
    const fetch = vi.fn(async () => {
      const response = new Response(null, {
        status: 302,
        headers: { Location: "/bucket/elsewhere" },
      });
      // A real fetch names where the answer came from.
      Object.defineProperty(response, "url", { value: upload.direct_upload.url });
      return response;
    });
    const error = await new HeyClient({ token: "x", fetch })
      .uploadBytes(upload, new Uint8Array([1]))
      .catch((value: unknown) => value);
    expect(error).toMatchObject({ code: "api_error", httpStatus: 302 });
    expect((error as { location?: string }).location).toBeUndefined();
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  // An answer body that moves a byte, then stalls, read through fetch.
  const stalling = (cancelled: { at?: number }, empty = false) =>
    new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(new Uint8Array([1]));
      },
      pull(controller) {
        // A stream may answer every read at once with an empty chunk, moving nothing.
        if (empty) controller.enqueue(new Uint8Array(0));
        else return new Promise(() => {});
      },
      cancel() {
        cancelled.at = performance.now();
      },
    });

  // No whole-request cap: an answer slower than timeoutMs stands, and an answer whose body
  // then stalls is read until the stall bound, then keeps its status.
  it.each([
    ["stops", false],
    ["sends only empty chunks", true],
  ])(
    "reads the answer's body until the stall bound when it %s, not the PUT under timeoutMs",
    async (_, empty) => {
      vi.stubEnv("HTTPS_PROXY", "http://proxy.test:3128");
      storageBounds.stallMs = 300;
      const cancelled: { at?: number } = {};
      const start = performance.now();
      const calls = await viaFetch(50, async () => {
        await new Promise((resolve) => setTimeout(resolve, 150));
        return new Response(stalling(cancelled, empty), { status: 201 });
      });
      const elapsed = performance.now() - start;
      expect(calls).toHaveLength(1);
      expect(calls[0]!.init.signal).toBeUndefined();
      expect(elapsed).toBeGreaterThanOrEqual(150 + 300 - 20);
      expect(elapsed).toBeLessThan(3000);
      expect(cancelled.at).toBeDefined();
    },
  );

  // The stall bound stays at its two minutes here, past the test's own limit.
  it.each([
    ["stalls", (cancelled: { at?: number }) => stalling(cancelled)],
    [
      "runs past the body cap",
      (cancelled: { at?: number }) =>
        new ReadableStream<Uint8Array>({
          pull: (controller) => controller.enqueue(new Uint8Array(1000)),
          cancel: () => {
            cancelled.at = performance.now();
          },
        }),
    ],
    [
      "fails",
      (cancelled: { at?: number }) =>
        new ReadableStream<Uint8Array>({
          pull: () => {
            cancelled.at = performance.now();
            throw new Error("cut off");
          },
        }),
    ],
  ])("answers a 503 with its status when its body %s", async (_, body) => {
    vi.stubEnv("HTTPS_PROXY", "http://proxy.test:3128");
    const cancelled: { at?: number } = {};
    const fetch = vi.fn(
      async () => new Response(body(cancelled), { status: 503 }),
    );
    const error = await new HeyClient({
      token: "x",
      fetch,
      maxResponseBodyBytes: 100,
    })
      .uploadBytes(upload, new Uint8Array([1]))
      .catch((value: unknown) => value);
    expect(error).toMatchObject({ code: "api_error", httpStatus: 503 });
    // The body is let go, not left open.
    expect(cancelled.at).toBeDefined();
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it("is cancelled by the caller's signal while reading an answer that ignores it", async () => {
    vi.stubEnv("HTTPS_PROXY", "http://proxy.test:3128");
    const cancelled: { at?: number } = {};
    const fetch = vi.fn(
      async () => new Response(stalling(cancelled), { status: 201 }),
    );
    const controller = new AbortController();
    const sent = new HeyClient({ token: "x", fetch }).uploadBytes(
      upload,
      new Uint8Array([1]),
      { signal: controller.signal },
    );
    setTimeout(() => controller.abort(), 100);
    await expect(sent).rejects.toMatchObject({ name: "AbortError" });
    expect(cancelled.at).toBeDefined();
  });
});

// The drain keeps one pending read at a time. An answer of many tiny chunks must not hold
// memory per read until the drain ends (racing every read against one shared promise held a
// reaction per read: about 160 MiB at the last of 300 000 one-byte chunks, against about 0
// here). Both samples follow a full collection, so garbage cannot hide what is held.
it("drains an answer of many tiny chunks without holding memory per read", async () => {
  setFlagsFromString("--expose-gc");
  const gc = runInNewContext("gc") as () => void;
  const heldNow = () => {
    gc();
    return process.memoryUsage().heapUsed;
  };
  const chunks = 300_000;
  let pulled = 0;
  let start = 0;
  let grown = 0;
  const body = new ReadableStream<Uint8Array>({
    pull(controller) {
      if (pulled === 0) start = heldNow();
      if (pulled++ < chunks) controller.enqueue(new Uint8Array(1));
      else {
        grown = heldNow() - start;
        controller.close();
      }
    },
  });
  await drainStorageAnswer(new Response(body), chunks + 1);
  expect(pulled).toBe(chunks + 1);
  expect(grown).toBeLessThan(32 * 1024 * 1024);
});
