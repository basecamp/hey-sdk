import http from "node:http";
import https from "node:https";
import type { Socket } from "node:net";
import { HeyError, storageResponseError } from "./errors.js";
import { networkFailure } from "./security.js";

/**
 * The upload's PUT to its signed storage URL is bounded wherever no bytes move and never
 * as a whole, so a large file on a slow link still goes: the client's `timeoutMs` bounds API
 * requests, not this hop. Private constants, not configuration; `stallMs` is shortened by
 * this package's own tests alone (this module is not exported from the package).
 *
 * - `connectMs`: from the start until the TCP connection is made (DNS included).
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

/** The environment variables that put a proxy in play for Node's fetch or node:http(s). */
const PROXY_VARIABLES = [
  "HTTPS_PROXY",
  "https_proxy",
  "HTTP_PROXY",
  "http_proxy",
  "NODE_USE_ENV_PROXY",
] as const;

/**
 * Whether any proxy configuration is in play: one of the proxy variables is present in the
 * environment (set at all, even empty), or either of Node's global agents carries a
 * `proxyEnv` (NODE_USE_ENV_PROXY, --use-env-proxy, http.setGlobalProxyFromEnv()). Then the
 * upload's PUT stays on fetch, which picks the proxy itself, rather than have this module's
 * agent second-guess which proxy fetch would choose.
 */
export function proxyInPlay(
  env: Record<string, string | undefined> = process.env,
): boolean {
  if (PROXY_VARIABLES.some((name) => env[name] !== undefined)) return true;
  const proxyEnv = (agent: unknown) =>
    (agent as { options?: { proxyEnv?: unknown } }).options?.proxyEnv;
  return (
    proxyEnv(http.globalAgent) !== undefined ||
    proxyEnv(https.globalAgent) !== undefined
  );
}

/**
 * Reads the storage service's 2xx answer to a PUT sent on fetch, under the stall bound and
 * the answer cap. Only a non-empty chunk moves the bound. Once the status has come it is the
 * answer: a stall in the body leaves it standing, as on the SDK's own transport. `signal`
 * cancels the read, whether or not the stream honours it.
 */
export async function drainStorageAnswer(
  response: Response,
  maxBytes: number,
  signal?: AbortSignal,
): Promise<void> {
  if (!response.body) return;
  signal?.throwIfAborted();
  const reader = response.body.getReader();
  let size = 0;
  let last = performance.now();
  let timer: ReturnType<typeof setTimeout> | undefined;
  // The stall timer and the caller's abort interrupt the one pending read directly: cancelling
  // the reader settles it as done. Racing each read against a shared promise instead would
  // leave a reaction on that promise per read, held until the drain ends.
  let interrupted: "stalled" | "aborted" | undefined;
  const interrupt = (why: "stalled" | "aborted") => {
    interrupted ??= why;
    reader.cancel().catch(() => {});
  };
  const arm = () => {
    clearTimeout(timer);
    timer = setTimeout(() => interrupt("stalled"), storageBounds.stallMs);
  };
  const aborted = () => interrupt("aborted");
  signal?.addEventListener("abort", aborted, { once: true });
  arm();
  try {
    while (true) {
      const next = await reader.read();
      if (interrupted === "aborted") signal!.throwIfAborted();
      // Checked here too, by the clock rather than the timer alone, for a stream that answers
      // every read with an empty chunk.
      if (interrupted === "stalled" || performance.now() - last >= storageBounds.stallMs)
        return;
      if (next.done) return;
      if (next.value.byteLength === 0) {
        // Yield, so a stream of empty chunks cannot hold the event loop until the bound.
        await new Promise((resolve) => setImmediate(resolve));
        continue;
      }
      last = performance.now();
      arm();
      size += next.value.byteLength;
      if (size > maxBytes)
        throw new HeyError(
          "response_too_large",
          `Response exceeds ${maxBytes} bytes`,
          response.status,
          false,
          response.headers.get("X-Request-Id") ?? "",
        );
    }
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener("abort", aborted);
    reader.cancel().catch(() => {});
  }
}

/**
 * PUTs `bytes` to a signed storage URL on a node:http(s) agent of the SDK's own, whatever
 * `fetch` the client was given: Fetch reports no progress of the request body (a stream's
 * pulls run ahead of the network), and a bound without it would be a cap on the whole
 * upload. Taken only when no proxy is in play (proxyInPlay); its agent carries none.
 * Sent once. A 2xx is success, even when the answer's body then stalls. Any other status is
 * its error as soon as it comes, the body unread: the error carries none of it.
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
  const agent = secure ? new https.Agent() : new http.Agent();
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
      res.on("error", failed);
      if (status < 200 || status >= 300) {
        // The status is the error, and the body is no part of it, so it is not waited on: one
        // that stalls, is cut off or runs past the cap must not take the status's place.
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
        return settle(storageResponseError(response));
      }
      answer = () => settle();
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
      res.on("end", () => settle());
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
