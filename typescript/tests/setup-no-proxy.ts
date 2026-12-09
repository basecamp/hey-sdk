import http from "node:http";
import https from "node:https";

// The upload's PUT takes the SDK's own transport only when no proxy is in play
// (src/storage-hop.ts, proxyInPlay), so a proxy in the environment running the tests would
// send every upload test down the fetch path. The tests that want a proxy set one themselves.
for (const name of [
  "HTTPS_PROXY",
  "https_proxy",
  "HTTP_PROXY",
  "http_proxy",
  "NODE_USE_ENV_PROXY",
])
  delete process.env[name];
for (const agent of [http.globalAgent, https.globalAgent])
  delete (agent as unknown as { options: { proxyEnv?: unknown } }).options
    .proxyEnv;
