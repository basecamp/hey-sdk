import { describe, it, expect } from "vitest";
import { HeyClient, HeyError, entryIcalEventAnswered, icalFileImported } from "../src/index.js";
import { stringifyJSON } from "../src/security.js";

// A box's glance, importing a calendar file, the attendees a calendar event suggests, a
// contact's or a domain's files, a contact's emails, and answering or syncing a calendar file a
// message carried.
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
const contact = {
  id: 3, account_id: 1, updated_at: "2026-12-01T10:00:00Z", name: "Ann", email_address: "ann@example.com",
  avatar_url: "https://app.hey.com/avatar/3", initials: "A", avatar_background_color: "#fff", contactable_type: "User",
};

describe("glances, calendar files and a contact's history", () => {
  it("reads a box's glance, null before the first, and records one", async () => {
    const m = mock([
      json({ last_glanced_at: null, description: "New since you last visited" }),
      new Response(null, { status: 204 }),
      json({ last_glanced_at: "2026-12-11T09:30:00.001Z", description: "New since you last visited" }),
    ]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });
    const before = await client.getBoxGlance({ path: { boxId: 12 } });
    expect(before.data?.last_glanced_at).toBeNull();
    expect((await client.recordBoxGlance({ path: { boxId: 12 } })).status).toBe(204);
    const after = await client.getBoxGlance({ path: { boxId: 12 } });
    expect(after.data?.description).toBe("New since you last visited");
    expect(m.requests.map((r) => `${r.method} ${new URL(r.url).pathname}`)).toEqual([
      "GET /boxes/12/glance.json",
      "POST /boxes/12/glance.json",
      "GET /boxes/12/glance.json",
    ]);
  });
  it("reads the attendees a calendar event suggests as bare rows", async () => {
    const m = mock([json([["ann@example.com", "Ann"], ["bo@example.com", "bo@example.com"]])]);
    const result = await new HeyClient({ token: "secret", fetch: m.fetch }).listAttendableContacts({ query: { include_self: true } });
    expect(m.requests[0]!.url).toBe("https://app.hey.com/calendar/autocompletable/attendable_contacts.json?include_self=true");
    expect(result.data).toEqual([["ann@example.com", "Ann"], ["bo@example.com", "bo@example.com"]]);
  });
  it("pages a contact's files by the Link header, with a sender HEY no longer has", async () => {
    const file = {
      id: 501, filename: "plan.pdf", content_type: "application/pdf", byte_size: 2048,
      url: "https://app.hey.com/uploads/77/plan.pdf", created_at: "2026-12-01T10:00:00Z",
      entry_id: 9, topic_id: null, subject: null, creator: null,
    };
    const m = mock([
      json([file], 200, { Link: '<https://app.hey.com/contacts/3/attachments.json?page=2>; rel="next"' }),
      json([{ ...file, id: 502, topic_id: 4, subject: "Plans", creator: contact }]),
    ]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });
    const first = await client.listContactAttachments({ path: { contactId: 3 } });
    expect(first.data?.[0]!.creator).toBeNull();
    expect(first.nextPage).toBe("2");
    const second = await client.listContactAttachments({ path: { contactId: 3 }, query: { page: first.nextPage } });
    expect(second.data?.[0]!.creator?.name).toBe("Ann");
    expect(second.nextPage).toBeUndefined();
    const domain = mock([json([])]);
    await new HeyClient({ token: "secret", fetch: domain.fetch }).listDomainAttachments({ path: { domainId: 6 } });
    expect(domain.requests[0]!.url).toBe("https://app.hey.com/domains/6/attachments.json");
  });
  it("reads a contact's emails from and to, with whom each was addressed to", async () => {
    const entry = {
      id: 9, created_at: "2026-12-01T10:00:00Z", updated_at: "2026-12-01T10:00:00Z", creator: contact,
      alternative_sender_name: "Ann", summary: "See you then", kind: "message",
      app_url: "https://app.hey.com/topics/4/entries/9", topic_id: 4, subject: "Plans",
      addressed: { directly: [contact], copied: [], blindcopied: [] },
    };
    const m = mock([json([entry]), json([])]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });
    const from = await client.listContactEmailsFrom({ path: { contactId: 3 } });
    expect(from.data?.[0]!.addressed.directly[0]!.email_address).toBe("ann@example.com");
    await client.listContactEmailsTo({ path: { contactId: 3 }, query: { page: "2" } });
    expect(m.requests.map((r) => r.url)).toEqual([
      "https://app.hey.com/contacts/3/every_from.json",
      "https://app.hey.com/contacts/3/every_to.json?page=2",
    ]);
  });
  it("follows no redirect from a calendar file import, and reads the import out of its Location", async () => {
    for (const [status, location, imported] of [
      [302, "/calendar/weeks", true],
      [303, "https://app.hey.com/calendar/weeks", true],
      [303, "/accounts/5/family_reactivations/new", false],
    ] as const) {
      const m = mock([new Response(null, { status, headers: { Location: location } }), json({}, 200)]);
      const error = await new HeyClient({ token: "secret", fetch: m.fetch })
        .createIcalFileUpload({ body: { calendar_ical_upload_file: { ical_file: "signed-id", destination_calendar_id: 5 } } })
        .catch((e: HeyError) => e);
      expect(error).toBeInstanceOf(HeyError);
      expect((error as HeyError).httpStatus).toBe(status);
      expect(icalFileImported((error as HeyError).location)).toBe(imported);
      expect(m.requests).toHaveLength(1);
      expect(new URL(m.requests[0]!.url).pathname).toBe("/calendar/ical/file_uploads.json");
    }
  });
  it("follows no redirect from a reply to or a sync of a message's calendar file", async () => {
    for (const [status, location, answered] of [
      [302, "/entries/7/ical_events/31", true],
      [303, "https://app.hey.com/entries/7/ical_events/31", true],
      [303, "/accounts/5/family_reactivations/new", false],
    ] as const) {
      const m = mock([
        new Response(null, { status, headers: { Location: location } }),
        new Response(null, { status, headers: { Location: location } }),
      ]);
      const client = new HeyClient({ token: "secret", fetch: m.fetch });
      const replied = await client
        .replyToEntryIcalEvent({
          path: { entryId: 7, icalEventId: 31 },
          body: { calendar_event_outbound_reply: { status: "accepted", sender_email_address: "jo@example.com", calendar_id: 5 } },
        })
        .catch((e: HeyError) => e);
      const synced = await client
        .syncEntryIcalEvent({ path: { entryId: 7, icalEventId: 31 }, query: { calendar_id: 5 } })
        .catch((e: HeyError) => e);
      for (const error of [replied, synced]) {
        expect(error).toBeInstanceOf(HeyError);
        expect((error as HeyError).httpStatus).toBe(status);
        expect(entryIcalEventAnswered((error as HeyError).location, 7, 31)).toBe(answered);
      }
      expect(m.requests.map((r) => r.url)).toEqual([
        "https://app.hey.com/entries/7/ical_events/31/outbound_replies.json",
        "https://app.hey.com/entries/7/ical_events/31/sync.json?calendar_id=5",
      ]);
    }
  });
  it("never sends a reply to a message's calendar file again after a 503", async () => {
    const m = mock([json({}, 503), new Response(null, { status: 302, headers: { Location: "/entries/7/ical_events/31" } })]);
    await expect(
      new HeyClient({ token: "secret", fetch: m.fetch, maxRetries: 3 }).replyToEntryIcalEvent({
        path: { entryId: 7, icalEventId: 31 },
        body: { calendar_event_outbound_reply: { status: "declined", sender_email_address: "jo@example.com" } },
      }),
    ).rejects.toMatchObject({ httpStatus: 503 });
    expect(m.requests).toHaveLength(1);
  });
  it("reads the Locations those writes answer with", () => {
    for (const l of ["/calendar/weeks", "https://app.hey.com/calendar/weeks/"]) expect(icalFileImported(l)).toBe(true);
    for (const l of [undefined, "", "/calendar", "/calendar/weeks/2026-12-07", "/accounts/5/family_reactivations/new"])
      expect(icalFileImported(l)).toBe(false);
    expect(entryIcalEventAnswered("/entries/7/ical_events/31", 7n, 31n)).toBe(true);
    for (const l of [undefined, "", "/entries/7/ical_events", "/entries/8/ical_events/31", "/entries/7/ical_events/32",
      "/entries/7/ical_events/31/edit", "/accounts/5/family_reactivations/new"])
      expect(entryIcalEventAnswered(l, 7, 31)).toBe(false);
  });
});
