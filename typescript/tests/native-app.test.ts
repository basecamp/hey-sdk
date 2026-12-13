import { describe, it, expect } from "vitest";
import { HeyClient } from "../src/index.js";
import { stringifyJSON } from "../src/security.js";
import { USER_AGENT } from "../src/version.js";

// The operations HEY's native apps call: several answer JSON only to a HEY-Native User-Agent.
const NATIVE = `HEY-Native/2.0.1 (Email; iOS; build 318) ${USER_AGENT}`;
const json = (body: unknown, status = 200, headers: Record<string, string> = {}) =>
  new Response(stringifyJSON(body), { status, headers: { "Content-Type": "application/json", ...headers } });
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

describe("native-app operations", () => {
  it("reads an account's family as a HEY-Native app", async () => {
    const m = mock([json({
      organizer: true, open_slots: 3,
      relations: [
        { kind: "membership", organizer: true, account_name: "Jo", email_address: "jo@hey.com" },
        { kind: "invitation", organizer: false, account_name: null, email_address: "sam@example.com" },
      ],
    })]);
    const result = await new HeyClient({ token: "secret", fetch: m.fetch, userAgent: NATIVE }).getAccountFamily({ path: { accountId: 7 } });
    expect(m.requests[0]!.url).toBe("https://app.hey.com/accounts/7/families.json");
    expect(m.requests[0]!.headers.get("User-Agent")).toBe(NATIVE);
    expect(result.data?.relations[1]!.kind).toBe("invitation");
    expect(result.data?.relations[1]!.account_name).toBeNull();
  });
  it("surfaces a native app's family 404 and 403 without sending again", async () => {
    for (const [status, code] of [[404, "not_found"], [403, "forbidden"]] as const) {
      const m = mock([json({ error: "no" }, status)]);
      await expect(
        new HeyClient({ token: "secret", fetch: m.fetch, userAgent: NATIVE, maxRetries: 3 }).getAccountFamily({ path: { accountId: 7 } }),
      ).rejects.toMatchObject({ code, httpStatus: status });
      expect(m.requests).toHaveLength(1);
    }
  });
  it("reads the storefront's address, and a token that is no browser's is forbidden", async () => {
    const ok = mock([json({ url: "https://app.hey.com/storefront/trial_upgrade/new?token=x" })]);
    const result = await new HeyClient({ token: "secret", fetch: ok.fetch }).getStorefrontLocation({ path: { userId: 1000 } });
    expect(ok.requests[0]!.url).toBe("https://app.hey.com/storefront/users/1000/location.json");
    expect(result.data?.url).toBe("https://app.hey.com/storefront/trial_upgrade/new?token=x");

    const refused = mock([new Response(null, { status: 403 })]);
    await expect(
      new HeyClient({ token: "secret", fetch: refused.fetch }).getStorefrontLocation({ path: { userId: 1000 } }),
    ).rejects.toMatchObject({ code: "forbidden", httpStatus: 403 });
  });
  it("pages a message's calendar files by the Link header", async () => {
    const event = {
      id: 1, entry_id: 7, method: "REQUEST", invitation: true, state: "not_on_calendar", summary: "Lunch",
      starts_at: "2026-12-12T12:00:00Z", ends_at: "2026-12-12T13:00:00Z", all_day: false,
      organizer: { email_address: "ann@example.com", name: "Ann" },
      attendees: [{ email_address: "ann@example.com", name: "Ann", status: "accepted" }],
      calendars: [{ id: 5, name: "Home", color: "blue", kind: "normal" }], calendar_id: 5,
    };
    const m = mock([
      json([event], 200, { Link: '<https://app.hey.com/entries/7/ical_events.json?recently_selected_calendar_id=5&page=2>; rel="next"' }),
      json([]),
    ]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });
    const first = await client.listEntryIcalEvents({ path: { entryId: 7 }, query: { recently_selected_calendar_id: 5 } });
    expect(first.data?.[0]!.state).toBe("not_on_calendar");
    expect(first.nextPage).toBe("2");
    const second = await client.listEntryIcalEvents({ path: { entryId: 7 }, query: { recently_selected_calendar_id: 5, page: first.nextPage } });
    expect(second.nextPage).toBeUndefined();
    expect(m.requests.map((r) => r.url)).toEqual([
      "https://app.hey.com/entries/7/ical_events.json?recently_selected_calendar_id=5",
      "https://app.hey.com/entries/7/ical_events.json?recently_selected_calendar_id=5&page=2",
    ]);
  });
  it("posts note typing and send again once each, never resending send again", async () => {
    const m = mock([new Response(null, { status: 204 }), new Response(null, { status: 204 }), json({}, 503), json({ error: "refused" }, 422)]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch, maxRetries: 3 });
    expect((await client.createContactNoteTyping({ path: { contactId: 88 } })).status).toBe(204);
    expect((await client.sendEntryAgain({ path: { entryId: 9 } })).status).toBe(204);
    await expect(client.sendEntryAgain({ path: { entryId: 9 } })).rejects.toMatchObject({ httpStatus: 503 });
    await expect(client.sendEntryAgain({ path: { entryId: 9 } })).rejects.toMatchObject({ code: "validation", httpStatus: 422 });
    expect(m.requests.map((r) => `${r.method} ${new URL(r.url).pathname}`)).toEqual([
      "POST /contacts/88/note/typing.json",
      "POST /entries/9/redelivery.json",
      "POST /entries/9/redelivery.json",
      "POST /entries/9/redelivery.json",
    ]);
  });
});
