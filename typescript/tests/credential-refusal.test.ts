/**
 * An access token that Headers refuses must not reach the error. Headers.set throws a
 * TypeError that quotes the whole value, so a token with a stray CR or LF inside it
 * reached the caller, and any log or error tracker the caller feeds.
 */
import { inspect } from "node:util";
import { describe, expect, it } from "vitest";
import { HeyClient, HeyError } from "../src/index.js";

const SECRET = "SECRETVALUE";

function renderings(value: unknown): string {
  const parts: string[] = [];
  for (let e = value, depth = 0; e && depth < 8; e = (e as { cause?: unknown }).cause, depth++) {
    parts.push(String(e), inspect(e, { depth: Infinity, showHidden: true }));
    if (e instanceof Error) parts.push(e.message, e.stack ?? "");
  }
  return parts.join("\n");
}

describe("an access token Headers refuses", () => {
  it.each([`x\n${SECRET}`, `x\r${SECRET}`, `x\0${SECRET}`])("is refused without its value (%j)", async (token) => {
    let sent = 0;
    const fetch: typeof globalThis.fetch = async () => {
      sent++;
      return new Response("[]", { headers: { "Content-Type": "application/json" } });
    };
    const error = await new HeyClient({ token, fetch }).listBoxes().then(() => null, (e: unknown) => e);

    expect(error).toBeInstanceOf(HeyError);
    expect((error as HeyError).code).toBe("auth_required");
    expect((error as HeyError).cause).toBeUndefined();
    expect(renderings(error)).not.toContain(SECRET);
    expect(sent).toBe(0);
  });

  it("still sends a token whose ends Headers trims", async () => {
    const seen: (string | null)[] = [];
    const fetch: typeof globalThis.fetch = async (input, init) => {
      seen.push(new Request(input, init).headers.get("Authorization"));
      return new Response("[]", { headers: { "Content-Type": "application/json" } });
    };
    await new HeyClient({ token: "abc\n", fetch }).listBoxes();
    expect(seen).toEqual(["Bearer abc"]);
  });
});
