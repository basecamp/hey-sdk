import { describe, it, expect } from "vitest";
import { HeyClient } from "../src/index.js";
import { stringifyJSON } from "../src/security.js";
import { USER_AGENT } from "../src/version.js";

// Several account operations answer JSON only to a HEY-Native User-Agent (haystack's native_app_json?).
const NATIVE = `HEY-Native/2.0.1 (Email; iOS; build 318) ${USER_AGENT}`;
const json = (body: unknown, status = 200) =>
  new Response(stringifyJSON(body), { status, headers: { "Content-Type": "application/json" } });
function mock(responses: Response[]) {
  const requests: Request[] = [];
  const fetch: typeof globalThis.fetch = async (input, init) => {
    requests.push(new Request(input, init));
    const response = responses.shift();
    if (!response) throw new Error("Unexpected request");
    return response;
  };
  return { fetch, requests };
}
const client = (m: ReturnType<typeof mock>, extra: { userAgent?: string; maxRetries?: number } = {}) =>
  new HeyClient({ token: "secret", fetch: m.fetch, maxRetries: 3, ...extra });

describe("account lifecycle operations", () => {
  it("reads who bills an account and until when", async () => {
    const m = mock([json({
      billed_by: "apple", paid_until: "2027-01-01", store_retrying_until: "2026-12-20T10:00:00Z",
      second_store_subscription: false, family: "member", store_token: "a1b2",
    })]);
    const result = await client(m).getAccountPaidStatus({ path: { accountId: 7 } });
    expect(m.requests[0]!.method).toBe("GET");
    expect(m.requests[0]!.url).toBe("https://app.hey.com/accounts/7/paid_status.json");
    expect(result.data?.billed_by).toBe("apple");
    expect(result.data?.family).toBe("member");
  });

  it("lists exports, and starts one by kind without sending it twice on a conflict", async () => {
    const m = mock([
      json({ exports: [{ id: 3, kind: "emails", status: "processing", created_at: "2026-12-10T09:00:00Z" }], exporting: ["emails"], domains: false }),
      json({ error: "There’s already a emails export in progress." }, 409),
      json({ export: { id: 4, kind: "calendars", status: "pending", created_at: "2026-12-11T09:00:00Z" } }, 201),
    ]);
    const list = await client(m).listAccountExports({ path: { accountId: 7 } });
    expect(list.data?.exports[0]!.status).toBe("processing");
    expect(list.data?.exporting).toEqual(["emails"]);

    await expect(client(m).createAccountExport({ path: { accountId: 7 }, body: { kind: "emails" } }))
      .rejects.toMatchObject({ code: "conflict", httpStatus: 409 });
    const created = await client(m).createAccountExport({ path: { accountId: 7 }, body: { kind: "calendars" } });
    expect(m.requests[2]!.method).toBe("POST");
    expect(await m.requests[2]!.json()).toEqual({ kind: "calendars" });
    expect(created.data?.export.id).toBe(4);
    expect(m.requests).toHaveLength(3);
  });

  it("reads an export's download address, and an expired one is a 410", async () => {
    const m = mock([json({ url: "https://storage.example.com/export.zip?signature=x" }), json({ error: "expired" }, 410)]);
    const ok = await client(m, { userAgent: NATIVE }).getAccountExportDownload({ path: { accountId: 7, exportId: 3 } });
    expect(m.requests[0]!.url).toBe("https://app.hey.com/accounts/7/exports/3/download.json");
    expect(m.requests[0]!.headers.get("User-Agent")).toBe(NATIVE);
    expect(ok.data?.url).toBe("https://storage.example.com/export.zip?signature=x");
    await expect(client(m, { userAgent: NATIVE }).getAccountExportDownload({ path: { accountId: 7, exportId: 3 } }))
      .rejects.toMatchObject({ httpStatus: 410 });
    expect(m.requests).toHaveLength(2);
  });

  it("reads a family invitation and accepts it by its id, once", async () => {
    const m = mock([
      json({ id: 12, organizer: { name: "Jo", email_address: "jo@hey.com" }, will_stop_paying: true, renewing_store: "apple" }),
      new Response(null, { status: 503 }),
    ]);
    const invitation = await client(m, { userAgent: NATIVE }).getAccountFamilyInvitation({ path: { accountId: 7 } });
    expect(m.requests[0]!.url).toBe("https://app.hey.com/accounts/7/family_invitation_acceptances/new.json");
    expect(invitation.data?.renewing_store).toBe("apple");
    await expect(
      client(m, { userAgent: NATIVE }).createAccountFamilyInvitationAcceptance({ path: { accountId: 7 }, body: { invitation_id: 12 } }),
    ).rejects.toMatchObject({ httpStatus: 503 });
    expect(m.requests[1]!.url).toBe("https://app.hey.com/accounts/7/family_invitation_acceptances.json");
    expect(await m.requests[1]!.json()).toEqual({ invitation_id: 12 });
    expect(m.requests).toHaveLength(2);
  });

  it("reads a closed account and deletes it with the confirmation phrase, never twice", async () => {
    const m = mock([
      json({
        purpose: "home", domain: null, purged: false, marked_for_full_deletion: false,
        deleted_by: "2027-01-10", backups_deleted_by: null, owner: true, can_delete: true, allow_outbound_forwarding: false,
        urls: { reopening: "https://app.hey.com/accounts/7/reopening/new", forwarding: "https://app.hey.com/my/accounts/7/forwardings/outbound" },
      }),
      new Response(null, { status: 503 }),
      new Response(null, { status: 204 }),
    ]);
    const closed = await client(m).getClosedAccount({ path: { accountId: 7 } });
    expect(closed.data?.can_delete).toBe(true);
    expect(closed.data?.backups_deleted_by).toBeNull();
    await expect(client(m, { userAgent: NATIVE }).createAccountDeletion({ path: { accountId: 7 }, body: { confirmation_phrase: "DELETE" } }))
      .rejects.toMatchObject({ httpStatus: 503 });
    await client(m, { userAgent: NATIVE }).createAccountDeletion({ path: { accountId: 7 }, body: { confirmation_phrase: "DELETE" } });
    expect(m.requests.map((r) => `${r.method} ${new URL(r.url).pathname}`)).toEqual([
      "GET /accounts/7/closed.json", "POST /accounts/7/deletion.json", "POST /accounts/7/deletion.json",
    ]);
    expect(await m.requests[2]!.json()).toEqual({ confirmation_phrase: "DELETE" });
  });
});

describe("devices", () => {
  const device = {
    id: 5, session_id: 9, identity_id: 1000, name: "Jo's iPhone", platform: "ios", token: "abc123",
    silent: false, app: "email", created_at: "2026-12-11T09:00:00Z", updated_at: "2026-12-11T09:00:00Z",
  };

  it("registers a device wrapped in device and reads it back", async () => {
    const m = mock([json(device)]);
    const result = await client(m).createDevice({ body: { device: { token: "abc123", platform: "ios", name: "Jo's iPhone", silent: false, app: "email" } } });
    expect(m.requests[0]!.method).toBe("POST");
    expect(m.requests[0]!.url).toBe("https://app.hey.com/devices.json");
    expect(await m.requests[0]!.json()).toEqual({ device: { token: "abc123", platform: "ios", name: "Jo's iPhone", silent: false, app: "email" } });
    expect(result.data?.id).toBe(5);
    expect(result.data?.app).toBe("email");
  });

  it("revises and removes a device by its token, sending neither twice", async () => {
    const m = mock([new Response(null, { status: 204 }), new Response(null, { status: 503 })]);
    await client(m).updateDevice({ path: { deviceId: "abc123" }, body: { device: { token: "def456" } } });
    await expect(client(m).destroyDevice({ path: { deviceId: "abc123" } })).rejects.toMatchObject({ httpStatus: 503 });
    // A path ending in a label goes out as the model writes it, as UpdateTimeTrack's does.
    expect(m.requests.map((r) => `${r.method} ${new URL(r.url).pathname}`)).toEqual([
      "PATCH /devices/abc123", "DELETE /devices/abc123",
    ]);
    expect(await m.requests[0]!.json()).toEqual({ device: { token: "def456" } });
  });
});
