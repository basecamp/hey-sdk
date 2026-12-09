// Run by tests/storage-hop.test.ts in a child under NODE_USE_ENV_PROXY=1 and HTTPS_PROXY.
import { HeyClient, HeyError } from "../../src/index.js";
import { storageBounds } from "../../src/storage-hop.js";

storageBounds.stallMs = 500;
const start = performance.now();
try {
  await new HeyClient({ token: "x" }).uploadBytes(
    {
      signed_id: "signed",
      attachable_sgid: "sgid",
      direct_upload: {
        url: "https://storage.hey-sdk.test/bucket/key?X-Amz-Signature=STORAGESIGNATURE",
        headers: {},
      },
    },
    new Uint8Array([1]),
  );
  console.log(JSON.stringify({ code: "none" }));
} catch (error) {
  const e = error as HeyError;
  console.log(
    JSON.stringify({
      code: e.code ?? e.name,
      retryable: e.retryable,
      message: e.message,
      elapsed: performance.now() - start,
    }),
  );
}
