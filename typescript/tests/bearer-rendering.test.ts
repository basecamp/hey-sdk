/**
 * Bearer members render redacted (SECURITY.md "Bearer members render redacted"; ported from
 * basecamp-sdk#1234).
 *
 * TypeScript's generated types are types only: an operation answers the parsed JSON object,
 * and console.log or util.inspect of a plain object shows every value. Redacting one member
 * would take a class or a non-enumerable property, which would change what the object is to
 * every caller that spreads, compares or serializes it. The client has no hooks. What the SDK
 * itself renders is held here: the error a refused request becomes carries no bearer value its
 * request or its answer held.
 */
import { describe, it, expect } from "vitest";
import { readFileSync } from "node:fs";
import { inspect } from "node:util";
import { HeyClient, HeyError } from "../src/index.js";
import { stringifyJSON } from "../src/security.js";

const json = (body: unknown, status = 200) =>
  new Response(stringifyJSON(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
function client(responses: Response[]) {
  return new HeyClient({
    token: "test-token",
    maxRetries: 0,
    fetch: async () => {
      const response = responses.shift();
      if (!response) throw new Error("Unexpected request");
      return response;
    },
  });
}

/** Every (schema.member) openapi.json marks bearer. */
function bearerMembers(): string[] {
  const spec = JSON.parse(readFileSync(new URL("../../openapi.json", import.meta.url), "utf8")) as {
    components: { schemas: Record<string, { properties?: Record<string, { "x-hey-sensitive"?: { bearer?: boolean } }> }> };
  };
  const out: string[] = [];
  for (const [name, schema] of Object.entries(spec.components.schemas)) {
    for (const [member, property] of Object.entries(schema.properties ?? {})) {
      if (property["x-hey-sensitive"]?.bearer === true) out.push(`${name}.${member}`);
    }
  }
  return out.sort();
}

describe("bearer members", () => {
  it("are the members the other SDKs' rendering tests hold", () => {
    expect(bearerMembers()).toEqual([
      "CreateSudoSessionRequestContent.password",
      "CreateTokenRequestContent.code",
      "CreateTokenRequestContent.code_verifier",
      "CreateTokenRequestContent.refresh_token",
      "GetAccountExportDownloadResponseContent.url",
      "GetAccountInvoiceResponseContent.url",
      "GetStorefrontLocationResponseContent.url",
      "OAuthToken.access_token",
      "OAuthToken.refresh_token",
      "RevokeTokenRequestContent.token",
    ]);
  });

  it("never reach the error a refused request becomes", async () => {
    const password = "canary-password-7f3a";
    const refresh = "canary-refresh-7f3a";
    const failures: unknown[] = [];
    // A 422 whose body echoes the password it was sent.
    await client([json({ error: "Invalid password", password }, 422)])
      .createSudoSession({ body: { password } })
      .catch((e: unknown) => failures.push(e));
    // A 400 whose body echoes the refresh token it was sent.
    await client([json({ error: "invalid_grant", refresh_token: refresh }, 400)])
      .createToken({ body: { grant_type: "refresh_token", client_id: "client", install_id: "install", refresh_token: refresh } })
      .catch((e: unknown) => failures.push(e));

    expect(failures).toHaveLength(2);
    expect((failures[0] as HeyError).httpStatus).toBe(422);
    for (const failure of failures) {
      expect(failure).toBeInstanceOf(HeyError);
      const renderings = [String(failure), inspect(failure, { depth: null, showHidden: true }), JSON.stringify(failure)];
      for (const text of renderings) {
        expect(text).not.toContain(password);
        expect(text).not.toContain(refresh);
      }
    }
  });

  it("answer a plain object, rendered as plain objects render (the documented limit)", async () => {
    const url = "https://storage.example.com/invoice.pdf?X-Signature=canary-signature-7f3a";
    const { data } = await client([json({ url })]).getAccountInvoice({ path: { accountId: 5, invoiceId: 7 } });

    // If an operation ever answers a class instance here, give it a redacting inspect and a
    // toJSON that keeps the value, as the other SDKs' models have.
    expect(Object.getPrototypeOf(data)).toBe(Object.prototype);
    expect(data?.url).toBe(url);
  });
});
