import http from "node:http";
import https from "node:https";
import type { Socket } from "node:net";
import { HeyError, responseError } from "./errors.js";
import { networkFailure } from "./security.js";

/**
 * The upload's PUT to its signed storage URL is bounded wherever no bytes move and never
 * as a whole, so a large file on a slow link still goes: the client's `timeoutMs` bounds API
 * requests, not this hop. Private constants, not configuration; `stallMs` is shortened by
 * this package's own tests alone (this module is not exported from the package).
 *
 * - `connectMs`: from the start until the TCP connection is made (DNS included). Through
 *   a proxy (Node's own, under NODE_USE_ENV_PROXY or --use-env-proxy), Node hands the request
 *   no socket until the tunnel's TLS handshake is done, so the proxy's TCP connection, its
 *   CONNECT and the TLS handshake through the tunnel share this one budget.
 * - `tlsMs`: from the TCP connection until the TLS handshake is done (direct https).
 * - `stallMs`: no request-body bytes taken by the socket (a write's callback, which Node
 *   runs once the bytes are handed to the kernel), no answer once the body is sent, or no
 *   answer-body bytes, for this long. It also caps the two budgets above.
 */
export const storageBounds = {
  connectMs: 30_000,
  tlsMs: 10_000,
  stallMs: 120_000,
};

type Phase = "connecting" | "sending" | "awaiting" | "receiving";
const PHASES: Phase[] = ["connecting", "sending", "awaiting", "receiving"];
const DESCRIBE: Record<Phase, string> = {
  connecting: "connecting to the storage service",
  sending: "sending the file",
  awaiting: "waiting for the storage service to answer",
  receiving: "reading the storage service's answer",
};
/** One write in flight at a time, so each write's callback is the socket taking it. */
const CHUNK = 64 * 1024;

function duration(ms: number): string {
  if (ms % 60_000 === 0) return `${ms / 60_000}m`;
  if (ms % 1000 === 0) return `${ms / 1000}s`;
  return `${ms}ms`;
}

/**
 * Fails the hop once no bytes move for its phase's bound. Progress only moves `last`; the
 * timer, when it fires early, re-arms itself for what remains, so a chunk costs no timer.
 */
class Watchdog {
  phase: Phase = "connecting";
  private last = performance.now();
  private bound: number;
  /** Whether the bound in force is one of the connection's budgets rather than the stall bound. */
  private budget: boolean;
  private timer?: ReturnType<typeof setTimeout>;
  private stopped = false;
  constructor(
    private readonly stall: number,
    private readonly fire: (detail: string) => void,
  ) {
    this.budget = storageBounds.connectMs < stall;
    this.bound = Math.min(storageBounds.connectMs, stall);
    this.arm();
  }
  private arm(): void {
    clearTimeout(this.timer);
    if (this.stopped) return;
    const remaining = this.bound - (performance.now() - this.last);
    this.timer = setTimeout(
      () => this.check(),
      Math.max(0, Math.ceil(remaining)),
    );
  }
  private check(): void {
    if (this.stopped) return;
    if (performance.now() - this.last < this.bound) return this.arm();
    this.stopped = true;
    this.fire(
      this.budget
        ? `timed out while ${DESCRIBE[this.phase]}`
        : `stalled: no bytes moved for ${duration(this.stall)} while ${DESCRIBE[this.phase]}`,
    );
  }
  progress(): void {
    this.last = performance.now();
  }
  /** The TCP connection is made: the TLS handshake has its own budget. */
  handshaking(): void {
    if (this.phase !== "connecting") return;
    this.last = performance.now();
    this.budget = storageBounds.tlsMs < this.stall;
    this.bound = Math.min(storageBounds.tlsMs, this.stall);
    this.arm();
  }
  /** Phases only advance: an early answer must not be moved back by the body's end. */
  enter(phase: Phase): void {
    if (PHASES.indexOf(phase) <= PHASES.indexOf(this.phase)) return;
    this.phase = phase;
    this.last = performance.now();
    if (this.budget) {
      this.budget = false;
      this.bound = this.stall;
      this.arm();
    }
  }
  stop(): void {
    this.stopped = true;
    clearTimeout(this.timer);
  }
}

/**
 * Whether Node's fetch goes through an env proxy that this module's node:http(s) agent
 * cannot. Two cases. Node 24.0–24.4 proxy fetch under NODE_USE_ENV_PROXY (any non-empty
 * value) but gave node:http(s) no proxy support until 24.5; 22.x got both together in
 * 22.21, and before that neither. And the agent speaks only to an http: or https: proxy,
 * where fetch also takes others (a socks5: proxy, on Node 26): the agent would dial the
 * storage host direct. Only there would the PUT go direct where fetch, and the API
 * requests with it, go through the proxy.
 */
export function envProxyBeyondAgent(
  env: Record<string, string | undefined> = process.env,
  version: string = process.versions.node,
  secure = true,
  proxyEnv: Record<string, string | undefined> | undefined = globalProxyEnv(
    secure,
  ),
): boolean {
  const [major, minor] = version.split(".").map(Number);
  if (major === 24 && minor! < 5 && env.NODE_USE_ENV_PROXY)
    return Boolean(
      env.HTTPS_PROXY || env.https_proxy || env.HTTP_PROXY || env.http_proxy,
    );
  const chosen = httpsFallsBackToHttpProxy(proxyEnv, secure);
  if (!chosen) return false;
  const proxy = secure
    ? chosen.https_proxy || chosen.HTTPS_PROXY
    : chosen.http_proxy || chosen.HTTP_PROXY;
  const scheme = /^([a-z][a-z0-9+.-]*):\/\//i.exec(proxy ?? "")?.[1];
  // Node's agent takes only a lowercase http:// or https:// proxy; fetch parses any case.
  return scheme !== undefined && !/^https?$/.test(scheme);
}

/**
 * The proxy environment Node's global agents carry for a request of this scheme. Node sets
 * it under NODE_USE_ENV_PROXY or --use-env-proxy, and http.setGlobalProxyFromEnv()
 * replaces it, on the https agent only when the environment it is given names an https
 * proxy; fetch then still sends an https request through the HTTP proxy, so an https PUT
 * falls back to the http agent's.
 */
export function globalProxyEnv(
  secure: boolean,
): Record<string, string | undefined> | undefined {
  const options = (agent: unknown) =>
    (agent as { options?: http.AgentOptions }).options?.proxyEnv;
  return secure
    ? (options(https.globalAgent) ?? options(http.globalAgent))
    : options(http.globalAgent);
}

/**
 * The proxy environment for the storage agent, made to choose as Node's fetch does: fetch
 * (undici's EnvHttpProxyAgent) takes `https_proxy` when it is set at all, even empty,
 * before `HTTPS_PROXY`, and sends an https request through the HTTP proxy when that
 * leaves none, where node:https alone skips an empty `https_proxy` for `HTTPS_PROXY`
 * and goes direct when neither is set.
 */
export function httpsFallsBackToHttpProxy<
  E extends Record<string, string | undefined>,
>(proxyEnv: E | undefined, secure: boolean): E | undefined {
  if (!proxyEnv || !secure) return proxyEnv;
  if (proxyEnv.https_proxy ?? proxyEnv.HTTPS_PROXY) return proxyEnv;
  const fallback = proxyEnv.http_proxy ?? proxyEnv.HTTP_PROXY;
  return { ...proxyEnv, https_proxy: fallback, HTTPS_PROXY: fallback };
}

/**
 * PUTs `bytes` to a signed storage URL on a node:http(s) agent of the SDK's own, whatever
 * `fetch` the client was given: Fetch reports no progress of the request body (a stream's
 * pulls run ahead of the network), and a bound without it would be a cap on the whole
 * upload. The agent takes its proxy settings from Node's global agent, so a proxy applies
 * exactly when it would to Node's own fetch (NODE_USE_ENV_PROXY on Node 22.21 and 24.5 and
 * later; on 24.0–24.4, where fetch honours it and node:http(s) cannot, the client keeps the
 * PUT on fetch instead: see envProxyBeyondAgent).
 * Sent once. A 2xx is success, and any other status its error, even when the answer's body
 * then stalls.
 */
export function putToStorage(
  url: URL,
  headers: Headers,
  bytes: Uint8Array,
  maxBytes: number,
  signal?: AbortSignal,
): Promise<void> {
  signal?.throwIfAborted();
  const secure = url.protocol === "https:";
  const outgoing: Record<string, string> = {};
  headers.forEach((value, name) => {
    outgoing[name] = value;
  });
  outgoing["content-length"] = String(bytes.byteLength);
  // Node's fetch proxies in the same cases as the global agents (globalProxyEnv).
  const proxyEnv = httpsFallsBackToHttpProxy(globalProxyEnv(secure), secure);
  const agent = secure
    ? new https.Agent({ proxyEnv })
    : new http.Agent({ proxyEnv });
  // Through a proxy, the socket Node makes is handed to the request only once the tunnel's
  // TLS handshake is done: until then neither the request nor the agent holds it, so a hop
  // ended while it waits closes it here, rather than leave it to the proxy.
  const sockets: { destroy(): unknown }[] = [];
  const connect = agent.createConnection as (...args: unknown[]) => {
    destroy(): unknown;
  };
  agent.createConnection = function (this: http.Agent, ...args: unknown[]) {
    const socket = connect.apply(this, args);
    sockets.push(socket);
    return socket;
  } as typeof agent.createConnection;
  return new Promise<void>((resolve, reject) => {
    let settled = false;
    let answer: (() => void) | undefined;
    let stalled: HeyError | undefined;
    const settle = (error?: unknown) => {
      if (settled) return;
      settled = true;
      watchdog.stop();
      signal?.removeEventListener("abort", aborted);
      req.destroy();
      for (const socket of sockets) socket.destroy();
      agent.destroy();
      if (error === undefined) resolve();
      else reject(error);
    };
    // A bound that ended the hop is checked before the caller's signal, and stands for any
    // error the transport raises once it has.
    const failed = (cause: unknown) => {
      if (stalled) return settle(stalled);
      try {
        networkFailure(cause, signal);
      } catch (error) {
        settle(error);
      }
    };
    const watchdog = new Watchdog(storageBounds.stallMs, (detail) => {
      stalled = new HeyError(
        "network",
        `Network timeout: the upload to ${url.origin} ${detail}`,
        0,
        true,
        "",
        "",
        { cause: new DOMException(detail, "TimeoutError") },
      );
      // Once the status has come it is the answer: a stall in the body leaves it standing.
      if (answer) answer();
      else settle(stalled);
    });
    const aborted = () => failed(signal!.reason);
    signal?.addEventListener("abort", aborted, { once: true });

    let req: http.ClientRequest;
    try {
      req = (secure ? https : http).request(url, {
        method: "PUT",
        headers: outgoing,
        agent,
      });
    } catch (cause) {
      watchdog.stop();
      signal?.removeEventListener("abort", aborted);
      agent.destroy();
      try {
        networkFailure(cause, signal);
      } catch (error) {
        reject(error);
      }
      return;
    }
    req.on("error", failed);
    req.on("socket", (socket: Socket) => {
      // A socket handed over already connected came through a proxy's tunnel, its TLS done.
      if (!socket.connecting) return watchdog.enter("sending");
      socket.once("connect", () => {
        if (!secure) return watchdog.enter("sending");
        watchdog.handshaking();
        socket.once("secureConnect", () => watchdog.enter("sending"));
      });
    });
    // The watchdog stays armed past the body's last write until the answer comes.
    req.on("finish", () => watchdog.enter("awaiting"));
    req.on("response", (res) => {
      watchdog.enter("receiving");
      const status = res.statusCode ?? 0;
      answer = () => {
        if (status >= 200 && status < 300) return settle();
        let response: Response;
        try {
          const h = new Headers();
          for (let i = 0; i + 1 < res.rawHeaders.length; i += 2)
            h.append(res.rawHeaders[i]!, res.rawHeaders[i + 1]!);
          response = new Response(null, {
            status,
            statusText: res.statusMessage,
            headers: h,
          });
        } catch {
          return settle(
            new HeyError("api_error", `HEY returned HTTP ${status}`, status),
          );
        }
        settle(responseError(response, undefined, false, url.href));
      };
      let size = 0;
      res.on("data", (chunk: Buffer) => {
        watchdog.progress();
        size += chunk.byteLength;
        if (size > maxBytes)
          settle(
            new HeyError(
              "response_too_large",
              `Response exceeds ${maxBytes} bytes`,
              status,
              false,
              String(res.headers["x-request-id"] ?? ""),
            ),
          );
      });
      res.on("end", () => answer!());
      res.on("error", failed);
      res.on("close", () => {
        if (!res.complete)
          failed(new Error("The storage service's answer was cut off"));
      });
    });

    let offset = 0;
    const pump = () => {
      if (settled || answer) return;
      if (offset >= bytes.byteLength) {
        req.end();
        return;
      }
      const chunk = bytes.subarray(offset, offset + CHUNK);
      offset += chunk.byteLength;
      req.write(chunk, (error) => {
        if (error) return;
        watchdog.progress();
        pump();
      });
    };
    pump();
  });
}
