import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import http from "node:http";
import https from "node:https";
import { describe, expect, it, vi } from "vitest";
import { HeyClient } from "../src/index.js";
import { envProxyBeyondAgent } from "../src/storage-hop.js";

// On Node 24.0–24.4 under an env proxy, Node's fetch goes through the proxy and node:http(s)
// cannot, so uploadBytes keeps the PUT on the client's fetch rather than go around the proxy.

const routing = vi.hoisted(() => ({ fetchPath: false }));
vi.mock("../src/storage-hop.js", async (original) => ({
  ...(await original<typeof import("../src/storage-hop.js")>()),
  envProxyBeyondAgent: () => routing.fetchPath,
}));
const { envProxyBeyondAgent: decide, globalProxyEnv } = await vi.importActual<
  typeof import("../src/storage-hop.js")
>("../src/storage-hop.js");

describe("envProxyBeyondAgent", () => {
  const proxy = {
    NODE_USE_ENV_PROXY: "1",
    HTTPS_PROXY: "http://proxy.test:3128",
  };
  it.each([
    ["24.0.0", proxy, true],
    ["24.4.1", proxy, true],
    [
      "24.4.1",
      { NODE_USE_ENV_PROXY: "0", http_proxy: "http://proxy.test:3128" },
      true,
    ],
    ["24.4.1", { HTTPS_PROXY: "http://proxy.test:3128" }, false],
    ["24.4.1", { NODE_USE_ENV_PROXY: "1" }, false],
    ["24.5.0", proxy, false],
    ["26.14.0", proxy, false],
    ["22.12.0", proxy, false],
    ["22.21.0", proxy, false],
  ] as const)("Node %s with %o: fetch path %s", (version, env, expected) => {
    expect(decide({ ...env }, version, true, undefined)).toBe(expected);
  });

  // The agent's proxyEnv is set when Node proxies (NODE_USE_ENV_PROXY); fetch also takes a
  // socks5: proxy, which the agent would go around.
  it.each([
    [{ HTTPS_PROXY: "socks5://proxy.test:1080" }, true, true],
    [{ https_proxy: "socks5h://proxy.test:1080" }, true, true],
    [{ HTTP_PROXY: "socks5://proxy.test:1080" }, true, true],
    [{ HTTPS_PROXY: "http://proxy.test:3128" }, true, false],
    [{ HTTPS_PROXY: "https://proxy.test:3128" }, true, false],
    [
      {
        HTTP_PROXY: "http://proxy.test:3128",
        HTTPS_PROXY: "socks5://proxy.test:1080",
      },
      false,
      false,
    ],
    [{ HTTP_PROXY: "socks5://proxy.test:1080" }, false, true],
    [{}, true, false],
  ] as const)(
    "Node 26 with agent proxyEnv %o (https %s): fetch path %s",
    (proxyEnv, secure, expected) => {
      expect(
        decide({ NODE_USE_ENV_PROXY: "1" }, "26.14.0", secure, { ...proxyEnv }),
      ).toBe(expected);
    },
  );

  it("takes the fetch path for a proxy scheme Node's agent will not read: uppercase", () => {
    expect(
      decide({}, "26.14.0", true, { HTTPS_PROXY: "HTTP://proxy.test:3128" }),
    ).toBe(true);
  });

  // http.setGlobalProxyFromEnv({ HTTP_PROXY }) sets only the http agent's proxyEnv, and
  // fetch still sends an https request through that proxy.
  it("reads an https PUT's proxy from the http agent when the https agent has none", () => {
    type Options = { options: { proxyEnv?: Record<string, string> } };
    const plain = http.globalAgent as unknown as Options;
    const secure = https.globalAgent as unknown as Options;
    const saved = [plain.options.proxyEnv, secure.options.proxyEnv];
    try {
      plain.options.proxyEnv = { HTTP_PROXY: "http://proxy.test:3128" };
      delete secure.options.proxyEnv;
      expect(globalProxyEnv(true)).toEqual({
        HTTP_PROXY: "http://proxy.test:3128",
      });
      secure.options.proxyEnv = { HTTPS_PROXY: "http://secure.test:3128" };
      expect(globalProxyEnv(true)).toEqual({
        HTTPS_PROXY: "http://secure.test:3128",
      });
    } finally {
      plain.options.proxyEnv = saved[0];
      secure.options.proxyEnv = saved[1];
    }
  });

  it("keeps the agent when Node proxies nothing", () => {
    expect(decide({}, "26.14.0", true, undefined)).toBe(false);
  });
});

describe("uploadBytes routing", () => {
  const upload = {
    signed_id: "signed",
    attachable_sgid: "sgid",
    direct_upload: {
      url: "https://storage.hey-sdk.test/bucket/key?X-Amz-Signature=STORAGESIGNATURE",
      headers: { "Content-Type": "application/octet-stream" },
    },
  };

  it("sends the PUT through the client's fetch when node:http(s) cannot take the env proxy", async () => {
    routing.fetchPath = true;
    const calls: { url: string; init: RequestInit }[] = [];
    const fetch = vi.fn(async (url: URL | RequestInfo, init?: RequestInit) => {
      calls.push({ url: String(url), init: init! });
      return new Response(null, { status: 204 });
    });
    const bytes = new Uint8Array([1, 2, 3]);
    const sent = new HeyClient({ token: "x", fetch }).uploadBytes(
      upload,
      bytes,
    );
    bytes.fill(0);
    await sent;
    expect(calls).toHaveLength(1);
    expect(calls[0]!.url).toBe(upload.direct_upload.url);
    expect(calls[0]!.init.method).toBe("PUT");
    expect([...(calls[0]!.init.body as Uint8Array)]).toEqual([1, 2, 3]);
    expect(new Headers(calls[0]!.init.headers).get("authorization")).toBeNull();
  });

  it("keeps the client's fetch off the PUT otherwise", async () => {
    routing.fetchPath = false;
    const received: string[] = [];
    const storage = createServer((req, res) => {
      received.push(`${req.method} ${req.url}`);
      req.resume();
      req.on("end", () => res.writeHead(204).end());
    });
    await new Promise<void>((resolve) =>
      storage.listen(0, "127.0.0.1", resolve),
    );
    try {
      const { port } = storage.address() as AddressInfo;
      const fetch = vi.fn(async () => new Response(null, { status: 204 }));
      await new HeyClient({ token: "x", fetch }).uploadBytes(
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
});
