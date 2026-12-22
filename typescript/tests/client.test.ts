import { describe, it, expect, expectTypeOf, vi } from "vitest";
import { createServer as createNetServer } from "node:net";
import { HeyClient, HeyError, calendarEventReplied, keptDraftId, publishedToWorld, restoredTopicId, undoneEntryId } from "../src/index.js";
import { nextLink, parseJSON, stringifyJSON } from "../src/security.js";
import { VERSION, API_VERSION } from "../src/version.js";
import { operationMetadata } from "../src/generated/operations.js";
function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}
const json = (
  body: unknown,
  status = 200,
  headers: Record<string, string> = {},
) =>
  new Response(stringifyJSON(body), {
    status,
    headers: { "Content-Type": "application/json", ...headers },
  });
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
describe("HEY transport", () => {
  it("reads an account's billing with its prices and invoices", async () => {
    const m = mock([json({
      account: { id: 7, name: "Basecamp", purpose: "domains" }, state: "paid",
      subscription: { name: "HEY for Domains", price: 12, frequency: "monthly", free: false, premium: false },
      price: 99.5, users_count: 3, renews_on: "2027-01-01", credit_card: null,
      family: { organizer: false, can_switch: false, organizing_account: null }, close: "renewal",
      invoices: [{ id: 42, created_on: "2026-10-01" }],
      urls: { credit_card: "https://app.hey.com/c", renewal: "https://app.hey.com/r", families: "https://app.hey.com/f", family_membership: null },
    })]);
    const result = await new HeyClient({ token: "secret", fetch: m.fetch }).getAccountBilling({ path: { accountId: 7 } });
    expect(m.requests[0]!.url).toBe("https://app.hey.com/accounts/7/billing.json");
    expect(result.data?.state).toBe("paid");
    expect(result.data?.price).toBe(99.5);
    expect(result.data?.invoices[0]!.id).toBe(42);
  });
  it("closes the account once and reads no body", async () => {
    const m = mock([new Response(null, { status: 204 })]);
    const result = await new HeyClient({ token: "secret", fetch: m.fetch }).createAccountCancellation({ path: { accountId: 7 } });
    expect(result.status).toBe(204);
    expect(m.requests).toHaveLength(1);
    expect(m.requests[0]!.method).toBe("POST");
    expect(m.requests[0]!.url).toBe("https://app.hey.com/accounts/7/cancellation.json");
  });
  it("tells a refusal for want of sudo apart from any other 403, on any method", async () => {
    const sudo = { error: "sudo_required", sudo_url: "https://app.hey.com/sessions/sudo/new" };
    const read = mock([json(sudo, 403)]);
    await expect(new HeyClient({ token: "secret", fetch: read.fetch }).getAccountBilling({ path: { accountId: 7 } }))
      .rejects.toMatchObject({ code: "sudo_required", httpStatus: 403, retryable: false, message: "sudo_required" });
    expect(read.requests).toHaveLength(1);

    const write = mock([json({ error: "sudo_required", error_description: "Re-enter your password." }, 403)]);
    await expect(new HeyClient({ token: "secret", fetch: write.fetch }).createAccountCancellation({ path: { accountId: 7 } }))
      .rejects.toMatchObject({
        code: "sudo_required",
        httpStatus: 403,
        message: "sudo_required: Re-enter your password.",
        hint: "Enter sudo with createSudoSession, then try again",
      });
    expect(write.requests).toHaveLength(1);

    for (const body of [{ error: "Forbidden" }, { message: "sudo_required" }, ["sudo_required"]]) {
      const other = mock([json(body, 403)]);
      await expect(new HeyClient({ token: "secret", fetch: other.fetch }).getAccountBilling({ path: { accountId: 7 } }))
        .rejects.toMatchObject({ code: "forbidden", httpStatus: 403 });
    }
    const bare = mock([new Response(null, { status: 403 })]);
    await expect(new HeyClient({ token: "secret", fetch: bare.fetch }).getAccountBilling({ path: { accountId: 7 } }))
      .rejects.toMatchObject({ code: "forbidden" });
    const unprocessable = mock([json({ error: "sudo_required" }, 422)]);
    await expect(new HeyClient({ token: "secret", fetch: unprocessable.fetch }).createAccountCancellation({ path: { accountId: 7 } }))
      .rejects.toMatchObject({ code: "validation" });
  });
  it("enters sudo with the password once, never retrying a refusal", async () => {
    const ok = mock([new Response(null, { status: 204 })]);
    const result = await new HeyClient({ token: "secret", fetch: ok.fetch }).createSudoSession({ body: { password: "secret123456" } });
    expect(result.status).toBe(204);
    expect(ok.requests[0]!.url).toBe("https://app.hey.com/sessions/sudo.json");
    expect(await ok.requests[0]!.json()).toEqual({ password: "secret123456" });

    const limited = mock([json({ error: "rate_limited" }, 429)]);
    await expect(new HeyClient({ token: "secret", fetch: limited.fetch }).createSudoSession({
      body: { password: "wrong" },
    })).rejects.toMatchObject({ code: "rate_limit" });
    expect(limited.requests).toHaveLength(1);
  });
  it("deletes one message without a draft-only filter or thread mutation", async () => {
    const m = mock([new Response(null, { status: 204 })]);
    const result = await new HeyClient({ token: "secret", fetch: m.fetch }).deleteMessage({
      path: { messageId: 42 },
    });
    expect(result.status).toBe(204);
    expect(m.requests).toHaveLength(1);
    const request = m.requests[0]!;
    expect(request.method).toBe("DELETE");
    expect(request.url).toBe("https://app.hey.com/messages/42");
    expect(request.headers.get("Accept")).toBe("application/json");
    expect(await request.text()).toBe("");
    expect(operationMetadata.DeleteMessage).toMatchObject({ safe: true, noRedirect: true });
  });
  it("reports an inaccessible message when deleting", async () => {
    const m = mock([json({}, 404)]);
    await expect(new HeyClient({ token: "secret", fetch: m.fetch }).deleteMessage({
      path: { messageId: 42 },
    })).rejects.toMatchObject({ code: "not_found" });
  });
  it.each(["Kitchen renovation", "", 'Renovation: "café" & garden'])(
    "renames a topic with the exact name %j and no read-back",
    async (name) => {
      const m = mock([new Response(null, { status: 204 })]);
      const result = await new HeyClient({ token: "secret", fetch: m.fetch }).renameTopic({
        path: { topicId: 9 }, body: { topic: { name } },
      });
      expect(result.status).toBe(204);
      expect(m.requests).toHaveLength(1);
      expect(m.requests[0]!.method).toBe("PATCH");
      expect(m.requests[0]!.url).toBe("https://app.hey.com/topics/9");
      expect(m.requests[0]!.headers.get("Accept")).toBe("application/json");
      expect(parseJSON(await m.requests[0]!.text())).toEqual({ topic: { name } });
    },
  );
  it("reads, turns on and turns off a thread's bell at the thread", async () => {
    const m = mock([json({ notifying: true }), new Response(null, { status: 204 }), new Response(null, { status: 204 })]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });

    const bell = await client.getTopicNotificationBell({ path: { topicId: 9 } });
    expect(bell.data).toEqual({ notifying: true });
    expect((await client.enableTopicNotificationBell({ path: { topicId: 9 } })).status).toBe(204);
    expect((await client.disableTopicNotificationBell({ path: { topicId: 9 } })).status).toBe(204);

    expect(m.requests.map((r) => `${r.method} ${r.url}`)).toEqual([
      "GET https://app.hey.com/topics/9/notification_bell",
      "POST https://app.hey.com/topics/9/notification_bell",
      "DELETE https://app.hey.com/topics/9/notification_bell",
    ]);
  });
  it("reports the bell of a thread the caller isn't on as not found", async () => {
    const m = mock([json({}, 404)]);
    await expect(new HeyClient({ token: "secret", fetch: m.fetch }).enableTopicNotificationBell({
      path: { topicId: 9 },
    })).rejects.toMatchObject({ code: "not_found" });
  });
  it("lists a message's attachments, describes one by its position and renders a page of it", async () => {
    const m = mock([
      json([
        { attachment: 1, filename: "invoice.pdf", content_type: "application/pdf", byte_size: 52000 },
        { attachment: 2, filename: "notes.txt", content_type: "text/plain", byte_size: 300000 },
      ]),
      json({ filename: "invoice.pdf", content_type: "application/pdf", byte_size: 52000, page_count: 3 }),
      json({ filename: "notes.txt", content_type: "text/plain", byte_size: 300000, page_count: null, text: "Hello", text_truncated: true }),
      json({ page: 2, page_count: 3, content_type: "image/jpeg", image: "/9j/4AAQSkZJRg==" }),
    ]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });

    const listed = await client.listMessageAttachments({ path: { messageId: 42 } });
    expect(listed.data?.map((a) => [a.attachment, a.filename])).toEqual([[1, "invoice.pdf"], [2, "notes.txt"]]);
    const pdf = await client.getMessageAttachment({ path: { messageId: 42, attachment: 1 } });
    expect(pdf.data).toEqual({ filename: "invoice.pdf", content_type: "application/pdf", byte_size: 52000, page_count: 3 });
    const text = await client.getMessageAttachment({ path: { messageId: 42, attachment: 2 } });
    expect(text.data).toMatchObject({ page_count: null, text: "Hello", text_truncated: true });
    const page = await client.getMessageAttachmentPage({ path: { messageId: 42, attachment: 1, page: 2 } });
    expect(page.data).toEqual({ page: 2, page_count: 3, content_type: "image/jpeg", image: "/9j/4AAQSkZJRg==" });

    expect(m.requests.map((r) => `${r.method} ${new URL(r.url).pathname}`)).toEqual([
      "GET /messages/42/attachments",
      "GET /messages/42/attachments/1",
      "GET /messages/42/attachments/2",
      "GET /messages/42/attachments/1/pages/2",
    ]);
  });
  it("says why HEY can't render an attachment's page, and refuses one in Spam", async () => {
    const m = mock([json({ error: "password_protected" }, 422), json({ error: "spam" }, 403)]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });
    const attachment = { messageId: 42, attachment: 1 };

    await expect(client.getMessageAttachmentPage({ path: { ...attachment, page: 1 } })).rejects.toMatchObject({
      code: "validation",
      httpStatus: 422,
      fieldErrors: [{ message: "password_protected" }],
    });
    await expect(client.getMessageAttachment({ path: attachment })).rejects.toMatchObject({ code: "forbidden", httpStatus: 403 });
  });
  it("reports an inaccessible topic when renaming", async () => {
    const m = mock([json({}, 404)]);
    await expect(new HeyClient({ token: "secret", fetch: m.fetch }).renameTopic({
      path: { topicId: 9 }, body: { topic: { name: "Kitchen renovation" } },
    })).rejects.toMatchObject({ code: "not_found" });
  });
  it("writes the identity's undo send, default sender and automatic time zone settings", async () => {
    const m = mock(Array.from({ length: 4 }, () => new Response(null, { status: 204 })));
    const client = new HeyClient({ token: "secret", fetch: m.fetch });
    await client.updateUndoSend({ body: { undo_send_enabled: true } });
    await client.updateDefaultSender({ body: { identity_default_sender: { contact_id: 42 } } });
    await client.updateDefaultSender({ body: { identity_default_sender: { contact_id: null } } });
    await client.updateAutoTimeZone({ body: { auto_time_zone_enabled: false, time_zone: "Europe/Zagreb" } });

    expect(m.requests.map((r) => `${r.method} ${r.url}`)).toEqual([
      "PUT https://app.hey.com/identity/undo_send",
      "PUT https://app.hey.com/identity/default_sender",
      "PUT https://app.hey.com/identity/default_sender",
      "PUT https://app.hey.com/identity/auto_time_zone",
    ]);
    const bodies = await Promise.all(m.requests.map(async (r) => parseJSON(await r.text())));
    expect(bodies).toEqual([
      { undo_send_enabled: true },
      { identity_default_sender: { contact_id: 42 } },
      { identity_default_sender: { contact_id: null } },
      { auto_time_zone_enabled: false, time_zone: "Europe/Zagreb" },
    ]);
  });
  it("writes auto responder, notification bell, redelivery, recycler, contact group, contact user and publication settings", async () => {
    const m = mock(Array.from({ length: 10 }, () => new Response(null, { status: 204 })));
    const client = new HeyClient({ token: "secret", fetch: m.fetch });
    const sgid = "BAh7CEkiCGdpZAY6BkVU-Ii_==--0123abcd";
    await client.updateAutoResponder({ path: { userId: 3 }, body: { auto_responder: { active: false } } });
    await client.enableNotificationBell({ path: { notifiableSgid: sgid } });
    await client.disableNotificationBell({ path: { notifiableSgid: sgid } });
    await client.toggleNotificationBell({ path: { notifiableSgid: sgid } });
    await client.deleteInboundRedelivery({ path: { inboundRedeliveryId: 21 } });
    await client.updateRecycler({ path: { accountId: 5, recyclableSgid: "contact-sgid" }, body: { period: "90_days" } });
    await client.deleteRecycler({ path: { accountId: 5, recyclableSgid: "contact-sgid" } });
    await client.updateContactGroup({ path: { accountId: 5, contactGroupId: 4 }, body: { contact_group: { name: "Close family" } } });
    await client.deleteContactGroup({ path: { accountId: 5, contactGroupId: 4 } });
    await client.deletePublication({ path: { accountId: 5, publicationId: 7 } });

    const escaped = "BAh7CEkiCGdpZAY6BkVU-Ii_%3D%3D--0123abcd";
    expect(m.requests.map((r) => `${r.method} ${r.url}`)).toEqual([
      "PUT https://app.hey.com/my/users/3/auto_responder",
      `PUT https://app.hey.com/my/notification_bells/${escaped}`,
      `DELETE https://app.hey.com/my/notification_bells/${escaped}`,
      `POST https://app.hey.com/my/notification_bells/${escaped}/toggle`,
      "DELETE https://app.hey.com/my/inbound_redeliveries/21",
      "PUT https://app.hey.com/my/accounts/5/recyclables/contact-sgid",
      "DELETE https://app.hey.com/my/accounts/5/recyclables/contact-sgid",
      "PUT https://app.hey.com/my/accounts/5/contact_groups/4",
      "DELETE https://app.hey.com/my/accounts/5/contact_groups/4",
      "DELETE https://app.hey.com/my/accounts/5/publications/7",
    ]);
    expect(parseJSON(await m.requests[0]!.text())).toEqual({ auto_responder: { active: false } });
    expect(parseJSON(await m.requests[5]!.text())).toEqual({ period: "90_days" });
    expect(parseJSON(await m.requests[7]!.text())).toEqual({ contact_group: { name: "Close family" } });
  });
  it("reads recyclables with a null period and creates a contact group", async () => {
    const group = { id: 4, name: "Family", contacts_count: 1 };
    const m = mock([
      json({
        feedbox: { recyclable_sgid: "feed-sgid", recyclable_type: "Box", recyclable_id: 2, name: "The Feed", period: "30_days" },
        recyclers: [],
        suggested_contacts: [{ recyclable_sgid: "heavy-sgid", recyclable_type: "Contact", recyclable_id: 10, name: "Deals", email_address: "deals@example.com", period: null }],
      }),
      json({ contact_group: group }, 201),
    ]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });

    const recyclables = await client.listRecyclables({ path: { accountId: 5 } });
    expect(recyclables.data?.feedbox.period).toBe("30_days");
    expect(recyclables.data?.suggested_contacts?.[0]!.period).toBeNull();

    const created = await client.createContactGroup({
      path: { accountId: 5 }, body: { contact_group: { name: "Family", contacts: ["jason@example.com"] } },
    });
    expect(created.status).toBe(201);
    expect(created.data?.contact_group).toEqual(group);
    expect(m.requests.map((r) => `${r.method} ${r.url}`)).toEqual([
      "GET https://app.hey.com/my/accounts/5/recyclables.json",
      "POST https://app.hey.com/my/accounts/5/contact_groups.json",
    ]);
  });
  it("lists inbound redeliveries by page", async () => {
    const m = mock([json({ inbound_redeliveries: [{ id: 21, sender: { id: 9, email_address: "news@example.com" } }] })]);
    const result = await new HeyClient({ token: "secret", fetch: m.fetch }).listInboundRedeliveries({ query: { page: "2" } });
    expect(m.requests[0]!.url).toBe("https://app.hey.com/my/inbound_redeliveries.json?page=2");
    expect(result.data?.inbound_redeliveries[0]!.sender?.email_address).toBe("news@example.com");
  });
  it("reads a contact group and its contacts by page", async () => {
    const m = mock([
      json({ contact_group: { id: 4, name: "Family", contacts_count: 51 } }),
      json({ contacts: [{ id: 42, name: "Jason", email_address: "jason@example.com" }] }),
    ]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });

    const group = await client.getContactGroup({ path: { accountId: 5, contactGroupId: 4 } });
    const contacts = await client.listContactGroupContacts({ path: { accountId: 5, contactGroupId: 4 }, query: { page: "2" } });

    expect(group.data?.contact_group).toEqual({ id: 4, name: "Family", contacts_count: 51 });
    expect(contacts.data?.contacts[0]!.email_address).toBe("jason@example.com");
    expect(m.requests.map((r) => `${r.method} ${r.url}`)).toEqual([
      "GET https://app.hey.com/my/accounts/5/contact_groups/4",
      "GET https://app.hey.com/my/accounts/5/contact_groups/4/contacts.json?page=2",
    ]);
  });
  it("reports an unknown time zone as a validation error", async () => {
    const m = mock([json({ error: "unknown time_zone" }, 422)]);
    await expect(new HeyClient({ token: "secret", fetch: m.fetch }).updateAutoTimeZone({
      body: { auto_time_zone_enabled: true, time_zone: "Mars/Olympus_Mons" },
    })).rejects.toMatchObject({ httpStatus: 422 });
  });
  it("preserves int64 path/body/response, decimals, nulls and absent fields", async () => {
    const m = mock([
      json({ id: 9007199254740993n, position: 1.5, description: null }),
    ]);
    const result = await new HeyClient({
      token: "secret",
      fetch: m.fetch,
    }).getBox({ path: { boxId: 9007199254740993n } });
    expect(result.data).toEqual({
      id: 9007199254740993n,
      position: 1.5,
      description: null,
    });
    expect(m.requests[0]!.url).toContain("/boxes/9007199254740993");
    expect(parseJSON(stringifyJSON({ id: 9007199254740993n }))).toEqual({
      id: 9007199254740993n,
    });
    expect(result.data).not.toHaveProperty("name");
  });
  it("rejects unsafe input numbers before auth/network", async () => {
    const fetch = vi.fn();
    const c = new HeyClient({ token: "secret", fetch });
    await expect(
      c.getBox({ path: { boxId: 9007199254740992 } }),
    ).rejects.toMatchObject({ code: "usage" });
    await expect(
      c.movePostings({ body: { posting_ids: [9007199254740992], box_id: 1 } }),
    ).rejects.toMatchObject({ code: "usage" });
    expect(fetch).not.toHaveBeenCalled();
  });
  it.each(["..", ".", "../identity", "a/b", "%2e%2e", "a?b", "a\\b"])(
    "refuses malicious path label %s",
    async (day) => {
      const fetch = vi.fn();
      const c = new HeyClient({ token: "secret", fetch });
      await expect(c.getCalendarDay({ path: { day } })).rejects.toMatchObject({
        code: "usage",
      });
      expect(fetch).not.toHaveBeenCalled();
    },
  );
  it.each([
    "http://evil.example",
    "https://user:pass@app.hey.com",
    "file:///tmp/x",
    "https://app.hey.com/#secret",
    "https://app.hey.com/prefix",
  ])("refuses unsafe base %s", (baseUrl) => {
    expect(() => new HeyClient({ token: "secret", baseUrl })).toThrow(HeyError);
  });
  it("uses HEY authorization, Accept and versioned User-Agent", async () => {
    const m = mock([json([])]);
    await new HeyClient({ token: "secret", fetch: m.fetch }).listBoxes();
    expect(m.requests[0]!.headers.get("Authorization")).toBe("Bearer secret");
    expect(m.requests[0]!.headers.get("Accept")).toBe("application/json");
    expect(m.requests[0]!.headers.get("User-Agent")).toBe(
      `hey-sdk-typescript/${VERSION} (API ${API_VERSION})`,
    );
  });
  it("reads the addressable recipients as HEY's bare rows, in order", async () => {
    const rows = [
      ["jason@example.com", "Jason Fried"],
      ["jason@example.com,david@example.com", "Everyone at Example Co", "@example.com"],
      ["troy@example.org,abed@example.org", "Study group", "Contact group with 2 people"],
    ];
    const m = mock([json(rows)]);
    const result = await new HeyClient({
      token: "secret",
      fetch: m.fetch,
    }).listAddressableContacts({ query: { include_self: true } });
    const url = new URL(m.requests[0]!.url);
    expect(m.requests[0]!.method).toBe("GET");
    expect(url.pathname).toBe("/autocompletable/contacts/addressable.json");
    expect(url.searchParams.get("include_self")).toBe("true");
    expectTypeOf(result.data).toEqualTypeOf<string[][] | undefined>();
    expect(result.data).toEqual(rows);
  });
  it("updates and deletes a contact avatar", async () => {
    const m = mock([
      json({ id: 91824, avatar_url: "https://example.com/avatar.png" }),
      new Response(null, { status: 204 }),
    ]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });

    const updated = await client.updateContactAvatar({
      path: { contactId: 91824 },
      body: { contact: { uploaded_avatar: "signed-blob-id" } },
    });
    await client.deleteContactAvatar({ path: { contactId: 91824 } });

    expect(updated.data).toMatchObject({ id: 91824 });
    expect(new URL(m.requests[0]!.url).pathname).toBe(
      "/contacts/91824/uploaded_avatar.json",
    );
    expect(await m.requests[0]!.json()).toEqual({
      contact: { uploaded_avatar: "signed-blob-id" },
    });
    expect(m.requests[1]!.method).toBe("DELETE");
    expect(new URL(m.requests[1]!.url).pathname).toBe(
      "/contacts/91824/uploaded_avatar.json",
    );
  });
  it("adds a note to a topic and answers the entry HEY created", async () => {
    const content =
      "<div>Can you take a look at the <strong>spine</strong>?</div>";
    const m = mock([
      json(
        {
          id: 1019246358,
          kind: "comment",
          topic_id: 4471829,
          summary: "Can you take a look at the spine?",
          creator: {
            id: 197214974,
            name: "Jason Fried",
            email_address: "jason@example.com",
          },
          content,
          visible_to: [{ id: 140958377, name: "Andrea LaRowe" }],
          collection_only: false,
        },
        201,
      ),
    ]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });

    const created = await client.createTopicComment({
      path: { topicId: 4471829 },
      body: { comment: { content } },
    });

    expect(created.status).toBe(201);
    expect(created.data).toMatchObject({
      id: 1019246358,
      kind: "comment",
      topic_id: 4471829,
      content,
      visible_to: [{ id: 140958377, name: "Andrea LaRowe" }],
      collection_only: false,
    });
    expect(m.requests[0]!.method).toBe("POST");
    expect(new URL(m.requests[0]!.url).pathname).toBe(
      "/topics/4471829/comments.json",
    );
    expect(await m.requests[0]!.json()).toEqual({ comment: { content } });
  });
  it("reads who a note would reach without posting one", async () => {
    const m = mock([json({ visible_to: [], collection_only: true })]);
    const client = new HeyClient({ token: "secret", fetch: m.fetch });

    const audience = await client.getTopicCommentAudience({
      path: { topicId: 4471829 },
    });

    expect(audience.data).toEqual({ visible_to: [], collection_only: true });
    expect(m.requests[0]!.method).toBe("GET");
    expect(new URL(m.requests[0]!.url).pathname).toBe(
      "/topics/4471829/comments/new.json",
    );
  });
  it.each([
    [422, { errors: ["Content can't be blank"] }, "validation"],
    [404, { error: "Not found" }, "not_found"],
  ])("surfaces a %i from adding a note as %s", async (status, body, code) => {
    const m = mock([json(body, status)]);
    const client = new HeyClient({
      token: "secret",
      fetch: m.fetch,
      maxRetries: 0,
    });

    await expect(
      client.createTopicComment({
        path: { topicId: 4471829 },
        body: { comment: { content: "" } },
      }),
    ).rejects.toMatchObject({ code, httpStatus: status });
    expect(m.requests).toHaveLength(1);
  });
  it("reads a workflow stage and its threads as JSON", async () => {
    const stage = {
      id: 5512,
      name: "Applied",
      workflow_id: 8801,
      topics: [
        { id: 4471829, name: "Application", staging_id: 91, emails_count: 3, notes_count: 1 },
        { id: 4471830, staging_id: 92 },
      ],
    };
    const m = mock([json(stage)]);
    const result = await new HeyClient({ token: "secret", fetch: m.fetch })
      .getWorkflowStage(
        { path: { workflowId: 8801, stageId: 5512 } },
        { format: "json" },
      );
    expect(new URL(m.requests[0]!.url).pathname).toBe(
      "/workflows/8801/stages/5512.json",
    );
    expect(m.requests[0]!.headers.get("Accept")).toBe("application/json");
    expect(result.data).toEqual(stage);
    expect(result.data?.topics?.[0]?.staging_id).toBe(91);
  });
  // No modelled operation answers HTML today; the client still knows how to ask for one when
  // the model marks it so, which these tests check by marking one for their duration.
  async function asHTML<T>(run: () => Promise<T>): Promise<T> {
    const meta = operationMetadata.GetWorkflowStage as { responseMediaType?: string };
    meta.responseMediaType = "text/html";
    try {
      return await run();
    } finally {
      delete meta.responseMediaType;
    }
  }
  it("requests and returns modeled HTML without inventing a JSON representation", async () => {
    const html = '<section id="page_5512">Applied</section>';
    const m = mock([
      new Response(html, {
        headers: { "Content-Type": "text/html; charset=utf-8" },
      }),
    ]);
    const result = await asHTML(() =>
      new HeyClient({ token: "secret", fetch: m.fetch }).getWorkflowStage(
        { path: { workflowId: 8801, stageId: 5512 } },
        { format: "json" },
      ),
    );
    expect(new URL(m.requests[0]!.url).pathname).toBe(
      "/workflows/8801/stages/5512",
    );
    expect(m.requests[0]!.headers.get("Accept")).toBe("text/html");
    expect(result.data as unknown).toBe(html);
  });
  it("decodes JSON errors from modeled HTML operations", async () => {
    const m = mock([
      json({ errors: ["Stage is unavailable"] }, 422, {
        "X-Request-Id": "req-html-error",
      }),
    ]);
    await expect(
      asHTML(() =>
        new HeyClient({ token: "secret", fetch: m.fetch }).getWorkflowStage({
          path: { workflowId: 8801, stageId: 5512 },
        }),
      ),
    ).rejects.toMatchObject({
      code: "validation",
      message: "Stage is unavailable",
      requestId: "req-html-error",
    });
  });
  it.each([301, 302, 303, 307, 308])(
    "never follows %s redirects with credentials or bodies",
    async (status) => {
      const m = mock([
        new Response(null, {
          status,
          headers: { Location: "https://evil.example/collect" },
        }),
      ]);
      await expect(
        new HeyClient({ token: "secret", fetch: m.fetch }).createMessage({
          body: {
            acting_sender_id: 0,
            message: { subject: "x", content: "x" },
          },
        }),
      ).rejects.toMatchObject({ httpStatus: status });
      expect(m.requests).toHaveLength(1);
      expect(m.requests[0]!.redirect).toBe("manual");
    },
  );
  it("surfaces the 303 HEY answers an undo or an entry restore with as an error of that status, sent once", async () => {
    // No redirect is followed, so the answer HEY gives a success is the error here: a caller
    // reads httpStatus 303 as the undo or the restore having gone through.
    const undo = mock([
      new Response(null, {
        status: 303,
        headers: { Location: "/topics/9?expanded_draft=77" },
      }),
    ]);
    await expect(
      new HeyClient({ token: "secret", fetch: undo.fetch, maxRetries: 3 }).undoTopicSend({
        path: { topicId: 9 },
      }),
    ).rejects.toMatchObject({ code: "api_error", httpStatus: 303, retryable: false });
    expect(undo.requests).toHaveLength(1);
    expect(undo.requests[0]!.method).toBe("POST");
    expect(undo.requests[0]!.url).toBe("https://app.hey.com/topics/9/undo_send.json");
    expect(undo.requests[0]!.headers.get("Accept")).toBe("application/json");
    const restore = mock([
      new Response(null, { status: 303, headers: { Location: "/topics/9" } }),
    ]);
    await expect(
      new HeyClient({ token: "secret", fetch: restore.fetch, maxRetries: 3 }).restoreEntry({
        path: { entryId: 77 },
      }),
    ).rejects.toMatchObject({ code: "api_error", httpStatus: 303, retryable: false });
    expect(restore.requests).toHaveLength(1);
    expect(restore.requests[0]!.method).toBe("PUT");
    expect(restore.requests[0]!.url).toBe("https://app.hey.com/entries/77/status/active.json");
  });
  it("keeps the 303 an undo or a restore answers with when its body is cut off", async () => {
    // A body that fails part way must not turn the redirect into a network failure: the
    // 303 is the write having gone through, and a caller who saw a failure might undo again.
    const cutOff = (location: string) =>
      new Response(
        new ReadableStream({
          // The first read gets part of the page and the next one fails, as a connection
          // dropped mid-body does.
          pull(controller) {
            controller.enqueue(new TextEncoder().encode("<html>"));
            return new Promise<void>((resolve) => {
              setTimeout(() => {
                controller.error(new TypeError("terminated"));
                resolve();
              }, 0);
            });
          },
        }),
        { status: 303, headers: { Location: location } },
      );
    const undo = mock([cutOff("/messages/77/edit")]);
    await expect(
      new HeyClient({ token: "secret", fetch: undo.fetch, maxRetries: 3 }).undoTopicSend({
        path: { topicId: 9 },
      }),
    ).rejects.toMatchObject({ code: "api_error", httpStatus: 303, retryable: false });
    expect(undo.requests).toHaveLength(1);
    const restore = mock([cutOff("/topics/9")]);
    await expect(
      new HeyClient({ token: "secret", fetch: restore.fetch, maxRetries: 3 }).restoreEntry({
        path: { entryId: 77 },
      }),
    ).rejects.toMatchObject({ code: "api_error", httpStatus: 303, retryable: false });
    expect(restore.requests).toHaveLength(1);
  });
  it.each([400, 503])(
    "never sends an undo again after a %s, whatever the client allows",
    async (status) => {
      const m = mock([
        json({}, status),
        new Response(null, { status: 303, headers: { Location: "/messages/77/edit" } }),
      ]);
      await expect(
        new HeyClient({ token: "secret", fetch: m.fetch, maxRetries: 3 }).undoTopicSend({
          path: { topicId: 9 },
        }),
      ).rejects.toMatchObject({ httpStatus: status });
      expect(m.requests).toHaveLength(1);
    },
  );
  it("never sends a spam mark, an entry restore or a ham mark again after a 503", async () => {
    // Each can send mail on the way (a held message, or a scheduled draft back in play), so
    // none is resent on a failure whose outcome is unknown.
    const m = mock([json({}, 503), json({}, 503), json({}, 503), new Response(null, { status: 204 })]);
    const c = new HeyClient({ token: "secret", fetch: m.fetch, maxRetries: 3 });
    await expect(c.markEntrySpam({ path: { entryId: 77 } })).rejects.toMatchObject({ httpStatus: 503 });
    await expect(c.restoreEntry({ path: { entryId: 77 } })).rejects.toMatchObject({ httpStatus: 503 });
    await expect(c.markTopicHam({ path: { topicId: 9 } })).rejects.toMatchObject({ httpStatus: 503 });
    expect(m.requests).toHaveLength(3);
  });
  it("carries the Location of a redirect on the API's origin, and reads a restore out of it", async () => {
    for (const [location, topicId] of [
      ["/topics/9", 9],
      ["https://app.hey.com/topics/9", 9],
      ["/messages/77/edit", undefined],
      ["/topics/9?expanded_draft=77", undefined],
      ["/accounts/5/family_reactivations/new", undefined],
    ] as const) {
      const m = mock([new Response(null, { status: 302, headers: { Location: location } })]);
      const error = await new HeyClient({ token: "secret", fetch: m.fetch })
        .restoreEntry({ path: { entryId: 77 } })
        .catch((e: HeyError) => e);
      expect(error).toBeInstanceOf(HeyError);
      expect((error as HeyError).httpStatus).toBe(302);
      expect((error as HeyError).location).toBe(location);
      expect(restoredTopicId((error as HeyError).location)).toBe(topicId);
    }
    const elsewhere = mock([
      new Response(null, { status: 302, headers: { Location: "https://elsewhere.example/topics/9" } }),
    ]);
    const error = await new HeyClient({ token: "secret", fetch: elsewhere.fetch })
      .restoreEntry({ path: { entryId: 77 } })
      .catch((e: HeyError) => e);
    expect((error as HeyError).location).toBeUndefined();
    // A 307 or 308 says nothing of what HEY did, so no thread is read out of it.
    for (const status of [301, 307, 308]) {
      const again = mock([new Response(null, { status, headers: { Location: "/topics/9" } })]);
      const redirected = await new HeyClient({ token: "secret", fetch: again.fetch })
        .restoreEntry({ path: { entryId: 77 } })
        .catch((e: HeyError) => e);
      expect((redirected as HeyError).httpStatus).toBe(status);
      expect((redirected as HeyError).location).toBeUndefined();
      expect(restoredTopicId((redirected as HeyError).location)).toBeUndefined();
    }
  });
  it("never carries a Location holding a username or password, and names only its origin", async () => {
    for (const [location, origin] of [
      ["https://user:pass@app.hey.com/topics/9", "https://app.hey.com"],
      ["https://user@app.hey.com/topics/9", "https://app.hey.com"],
      ["https://:@app.hey.com/topics/9", "https://app.hey.com"],
      ["//user@app.hey.com/topics/9", "https://app.hey.com"],
      ["/\\user:pass@app.hey.com/topics/9", "https://app.hey.com"],
      ["https://user:pass@elsewhere.example/topics/9", "https://elsewhere.example"],
    ] as const) {
      const m = mock([new Response(null, { status: 302, headers: { Location: location } })]);
      const error = await new HeyClient({ token: "secret", fetch: m.fetch })
        .restoreEntry({ path: { entryId: 77 } })
        .catch((e: HeyError) => e);
      expect(error).toBeInstanceOf(HeyError);
      expect((error as HeyError).code).toBe("api_error");
      expect((error as HeyError).httpStatus).toBe(302);
      expect((error as HeyError).location).toBeUndefined();
      expect((error as HeyError).message).toBe(
        `HEY returned HTTP 302: its Location to ${origin} carries a username or password`,
      );
      expect((error as HeyError).message).not.toMatch(/user[:@]|pass@|:@|\/topics/);
      expect(m.requests).toHaveLength(1);
    }
    // An "@" in a path or query is data, not userinfo.
    for (const location of ["/topics/9?to=a@b.example", "/a@b/c", "https://app.hey.com/@x"]) {
      const m = mock([new Response(null, { status: 302, headers: { Location: location } })]);
      const error = await new HeyClient({ token: "secret", fetch: m.fetch })
        .restoreEntry({ path: { entryId: 77 } })
        .catch((e: HeyError) => e);
      expect((error as HeyError).location).toBe(location);
      expect((error as HeyError).message).toBe("HEY returned HTTP 302");
    }
  });
  it("follows no redirect from an RSVP, and reads the reply out of its Location", async () => {
    for (const [status, location, replied] of [
      [302, "/calendar/events/91", { eventDeleted: false }],
      [303, "https://app.hey.com/calendar/events/91", { eventDeleted: false }],
      [302, "/calendar/events", { eventDeleted: true }],
      [303, "/accounts/5/family_reactivations/new", undefined],
      [303, "/calendar/events/92", undefined],
    ] as const) {
      const m = mock([new Response(null, { status, headers: { Location: location } }), json({}, 200)]);
      const error = await new HeyClient({ token: "secret", fetch: m.fetch })
        .replyToCalendarEvent({
          path: { eventId: 91 },
          body: { calendar_event_outbound_reply: { status: "declined", sender_email_address: "jason@example.com" } },
        })
        .catch((e: HeyError) => e);
      expect(error).toBeInstanceOf(HeyError);
      expect((error as HeyError).httpStatus).toBe(status);
      expect(calendarEventReplied((error as HeyError).location, 91)).toEqual(replied);
      expect(m.requests).toHaveLength(1);
      expect(m.requests[0]?.method).toBe("POST");
      expect(new URL(m.requests[0]!.url).pathname).toBe("/calendar/events/91/outbound_replies.json");
    }
  });
  it("never sends an RSVP again after a 503, and surfaces a scope refusal as forbidden", async () => {
    const body = { calendar_event_outbound_reply: { status: "accepted", sender_email_address: "jason@example.com" } };
    const unavailable = mock([json({}, 503), new Response(null, { status: 302, headers: { Location: "/calendar/events/91" } })]);
    await expect(
      new HeyClient({ token: "secret", fetch: unavailable.fetch, maxRetries: 3 }).replyToCalendarEvent({ path: { eventId: 91 }, body }),
    ).rejects.toMatchObject({ httpStatus: 503 });
    expect(unavailable.requests).toHaveLength(1);
    const scoped = mock([
      json({ error: "insufficient_scope", error_description: "The access token's scope does not cover this request.", scope: "send read" }, 403),
    ]);
    await expect(
      new HeyClient({ token: "secret", fetch: scoped.fetch }).replyToCalendarEvent({ path: { eventId: 91 }, body }),
    ).rejects.toMatchObject({ code: "forbidden", httpStatus: 403 });
  });
  it("reads the reply an RSVP's redirect names", () => {
    for (const l of ["/calendar/events/91", "https://app.hey.com/calendar/events/91", "/calendar/events/91/"])
      expect(calendarEventReplied(l, 91)).toEqual({ eventDeleted: false });
    expect(calendarEventReplied("/calendar/events/91", 91n)).toEqual({ eventDeleted: false });
    for (const l of ["/calendar/events", "https://app.hey.com/calendar/events/"])
      expect(calendarEventReplied(l, 91)).toEqual({ eventDeleted: true });
    for (const l of [undefined, "", "/calendar", "/calendar/events/92", "/calendar/events/91/edit", "/calendar/events/abc",
      "/topics/91", "/accounts/5/family_reactivations/new"])
      expect(calendarEventReplied(l, 91)).toBeUndefined();
  });
  it("tells a send published to HEY World from a send HEY refused with a redirect", async () => {
    for (const [location, published] of [
      ["/world/posts/1a2b3c4d?bypass_backlink=true", true],
      ["https://app.hey.com/world/posts/1a2b3c4d", true],
      ["/topics/9", false],
      ["/", false],
      ["/messages/77/edit", false],
      ["/accounts/5/family_reactivations/new", false],
    ] as const) {
      const m = mock([
        new Response(null, { status: 303, headers: { Location: location } }),
        new Response(JSON.stringify({ id: 77 }), { status: 200 }),
      ]);
      const error = await new HeyClient({ token: "secret", fetch: m.fetch, maxRetries: 3 })
        .updateMessage({
          path: { messageId: 77 },
          body: {
            acting_sender_id: 5,
            message: { subject: "s", content: "c" },
            entry: { addressed: { directly: ["a@example.com"] } },
          },
        })
        .catch((e: HeyError) => e);
      expect(error).toBeInstanceOf(HeyError);
      expect((error as HeyError).httpStatus).toBe(303);
      expect((error as HeyError).location).toBe(location);
      expect(publishedToWorld((error as HeyError).location)).toBe(published);
      expect(m.requests).toHaveLength(1);
    }
    for (const l of [undefined, "", "/world/posts", "/world/posts/", "/world/posts/1a2b/edit", "/world/lists/1", "/world/posts/new", "/world/posts/ABCD"])
      expect(publishedToWorld(l)).toBe(false);
  });
  it("surfaces a send's, a reply's and a rename's redirect as an error and follows none", async () => {
    const writes: [string, (c: HeyClient) => Promise<unknown>][] = [
      ["/world/posts/1a2b3c4d", (c) => c.createMessage({ body: { acting_sender_id: 5, message: { subject: "s", content: "c" } } })],
      ["/topics/9?expanded_draft=77", (c) => c.createReply({ path: { entryId: 1 }, body: { acting_sender_id: 5, message: { subject: "s", content: "c" } } })],
      ["/topics/10", (c) => c.renameTopic({ path: { topicId: 9 }, body: { topic: { name: "Kitchen renovation" } } })],
    ];
    for (const [location, write] of writes) {
      const m = mock([
        new Response(null, { status: 303, headers: { Location: location, "X-Request-Id": "req-1" } }),
        new Response(JSON.stringify({ id: 77 }), { status: 200 }),
      ]);
      const error = await write(new HeyClient({ token: "secret", fetch: m.fetch, maxRetries: 3 })).catch((e: HeyError) => e);
      expect(error).toBeInstanceOf(HeyError);
      expect((error as HeyError).httpStatus).toBe(303);
      expect((error as HeyError).requestId).toBe("req-1");
      expect((error as HeyError).location).toBe(location);
      expect(publishedToWorld((error as HeyError).location)).toBe(location.startsWith("/world/posts/"));
      expect(m.requests).toHaveLength(1);
    }
  });
  it("takes a trashing's 204 as the trashing and a redirect as none", async () => {
    const trash = (fetch: typeof globalThis.fetch) =>
      new HeyClient({ token: "secret", fetch, maxRetries: 3 }).trashTopic({ path: { topicId: 9 } });
    await trash(mock([new Response(null, { status: 204 })]).fetch);
    for (const location of ["/topics/9/removal/new", "/imbox", "https://elsewhere.example/topics/9/removal/new"]) {
      for (const status of [301, 302, 303, 307, 308]) {
        const m = mock([
          new Response(null, { status, headers: { Location: location } }),
          new Response(null, { status: 204 }),
        ]);
        await expect(trash(m.fetch), `${status} to ${location}`).rejects.toMatchObject({ code: "api_error", httpStatus: status });
        expect(m.requests).toHaveLength(1);
        expect(m.requests[0]!.redirect).toBe("manual");
      }
    }
  });
  it("names the draft HEY kept a send as from the send's redirect, and no other", async () => {
    const sends: [number, string, number | undefined, (c: HeyClient) => Promise<unknown>][] = [
      [303, "/messages/77/edit", 77, (c) => c.createMessage({ body: { acting_sender_id: 5, message: { subject: "s", content: "c" } } })],
      [302, "https://api.example.test/messages/77/edit", 77, (c) => c.createMessage({ body: { acting_sender_id: 5, message: { subject: "s", content: "c" } } })],
      [303, "/topics/9?expanded_draft=77#__entry_77", 77, (c) => c.createReply({ path: { entryId: 1 }, body: { acting_sender_id: 5, message: { subject: "s", content: "c" } } })],
      [303, "/topics/9", undefined, (c) => c.updateMessage({ path: { messageId: 77 }, body: { acting_sender_id: 5, message: { subject: "s", content: "c" } } })],
      [303, "/world/posts/1a2b3c4d", undefined, (c) => c.createMessage({ body: { acting_sender_id: 5, message: { subject: "s", content: "c" } } })],
      // A 307 asks for the write again elsewhere: it carries no location, so it names no draft.
      [307, "/messages/77/edit", undefined, (c) => c.createMessage({ body: { acting_sender_id: 5, message: { subject: "s", content: "c" } } })],
    ];
    for (const [status, location, kept, send] of sends) {
      const m = mock([
        new Response(null, { status, headers: { Location: location } }),
        new Response(JSON.stringify({ id: 77 }), { status: 200 }),
      ]);
      const error = await send(new HeyClient({ token: "secret", baseUrl: "https://api.example.test", fetch: m.fetch, maxRetries: 3 })).catch((e: HeyError) => e);
      expect(error).toBeInstanceOf(HeyError);
      expect(keptDraftId((error as HeyError).location)).toBe(kept);
      expect(m.requests).toHaveLength(1);
    }
    for (const l of [undefined, "", "/topics/9?expanded_draft=draft", "/topics/9?expanded_draft=0", "/messages/0/edit", "/messages/77"])
      expect(keptDraftId(l)).toBeUndefined();
  });
  it("takes a spam mark's 204 as the mark and a redirect as none", async () => {
    const m = mock([
      new Response(null, { status: 204 }),
      new Response(null, { status: 302, headers: { Location: "/messages/77/edit" } }),
    ]);
    const c = new HeyClient({ token: "secret", fetch: m.fetch, maxRetries: 3 });
    expect((await c.markEntrySpam({ path: { entryId: 77 } })).status).toBe(204);
    await expect(c.markEntrySpam({ path: { entryId: 77 } })).rejects.toMatchObject({
      code: "api_error",
      httpStatus: 302,
    });
    expect(m.requests).toHaveLength(2);
    expect(m.requests[1]!.redirect).toBe("manual");
  });
  it.each([401, 404, 422, 500])(
    "keeps the %s of an error whose body is cut off",
    async (status) => {
      const m = mock([
        new Response(
          new ReadableStream({
            pull(controller) {
              controller.enqueue(new TextEncoder().encode('{"error":'));
              return new Promise<void>((resolve) => {
                setTimeout(() => {
                  controller.error(new TypeError("terminated"));
                  resolve();
                }, 0);
              });
            },
          }),
          { status, headers: { "Content-Type": "application/json" } },
        ),
      ]);
      await expect(
        new HeyClient({ token: "secret", fetch: m.fetch }).getTopic({ path: { topicId: 1 } }),
      ).rejects.toMatchObject({ httpStatus: status });
    },
  );
  it("reads the thread a restore went to and the entry an undo called back out of a Location", () => {
    for (const l of ["/topics/9", "https://app.hey.com/topics/9", "/topics/9/"])
      expect(restoredTopicId(l)).toBe(9);
    for (const l of [undefined, "", "/topics/0", "/topics/abc", "/topics/9/entries", "/topics/9?expanded_draft=77", "/messages/77/edit"])
      expect(restoredTopicId(l)).toBeUndefined();
    for (const l of ["/messages/77/edit", "/topics/9?expanded_draft=77", "https://app.hey.com/messages/77/edit?native_undo=true",
      "/collections/5?expanded_draft=77#__entry_77"])
      expect(undoneEntryId(l)).toBe(77);
    for (const l of [undefined, "/topics/9", "/topics/9?expanded_draft=", "/messages/0/edit", "/messages/77",
      "/collections/5", "/collections/5/topics?expanded_draft=77"])
      expect(undoneEntryId(l)).toBeUndefined();
    // Past the safe range an id is a bigint, as the SDK reads ids from JSON; past int64, none.
    expect(restoredTopicId("/topics/9007199254740991")).toBe(9007199254740991);
    expect(restoredTopicId("/topics/9007199254740993")).toBe(9007199254740993n);
    expect(undoneEntryId("/messages/9007199254740993/edit")).toBe(9007199254740993n);
    expect(undoneEntryId("/topics/9?expanded_draft=9223372036854775807")).toBe(9223372036854775807n);
    expect(restoredTopicId("/topics/9223372036854775808")).toBeUndefined();
  });
  it("bounds success and error bodies including decompressed streamed chunks", async () => {
    // A success past the cap is refused; an error's body is read to the cap and the prefix
    // stands in for it, the status keeping its mapping.
    for (const [status, expected] of [
      [200, { code: "response_too_large", httpStatus: 200, retryable: false }],
      [503, { code: "api_error", httpStatus: 503, retryable: true }],
    ] as const) {
      let cancelled = false;
      const response = new Response(
        new ReadableStream({
          pull(c) {
            c.enqueue(new Uint8Array(100));
          },
          cancel() {
            cancelled = true;
          },
        }),
        { status },
      );
      const m = mock([response]);
      await expect(
        new HeyClient({
          token: "secret",
          fetch: m.fetch,
          maxResponseBodyBytes: 50,
          maxRetries: 0,
        }).listBoxes(),
      ).rejects.toMatchObject(expected);
      expect(cancelled).toBe(true);
      expect(m.requests).toHaveLength(1);
    }
  });
  it("reads at most 1 MiB of an error's body, whatever maxResponseBodyBytes allows", async () => {
    let pulled = 0;
    let cancelled = false;
    const chunk = new TextEncoder().encode(`{"error":"gone",${" ".repeat(64 * 1024 - 16)}`);
    const response = new Response(
      new ReadableStream({
        pull(c) {
          pulled += chunk.byteLength;
          c.enqueue(chunk);
        },
        cancel() {
          cancelled = true;
        },
      }, { highWaterMark: 0 }),
      { status: 404 },
    );
    const m = mock([response]);
    await expect(
      new HeyClient({ token: "secret", fetch: m.fetch }).listBoxes(),
    ).rejects.toMatchObject({
      code: "not_found",
      httpStatus: 404,
      message: "HEY returned HTTP 404",
    });
    expect(cancelled).toBe(true);
    expect(pulled).toBeLessThanOrEqual(1024 * 1024 + chunk.byteLength);
  });
  it("answers an error whose body fills 1 MiB and then stalls without waiting on it", async () => {
    let sent = 0;
    const response = new Response(
      new ReadableStream({
        pull(c) {
          if (sent >= 1024 * 1024) return new Promise<void>(() => {});
          sent += 64 * 1024;
          c.enqueue(new Uint8Array(64 * 1024).fill(0x20));
        },
      }, { highWaterMark: 0 }),
      { status: 500 },
    );
    const m = mock([response]);
    await expect(
      new HeyClient({ token: "secret", fetch: m.fetch }).listBoxes(),
    ).rejects.toMatchObject({ code: "api_error", httpStatus: 500 });
  });
  it("returns undefined only for annotated 404, and empty 204 success", async () => {
    const m = mock([
      json({}, 404),
      json({}, 404),
      new Response(null, { status: 204 }),
    ]);
    const c = new HeyClient({ token: "secret", fetch: m.fetch });
    expect((await c.getOngoingTimeTrack()).data).toBeUndefined();
    await expect(c.getBox({ path: { boxId: 1 } })).rejects.toMatchObject({
      code: "not_found",
    });
    expect((await c.startTimeTrack()).data).toBeUndefined();
  });
  it("reads a day with no journal entry (204) as no entry", async () => {
    const m = mock([
      new Response(null, { status: 204 }),
      json({ id: 7, type: "Calendar::JournalEntry" }),
    ]);
    const c = new HeyClient({ token: "secret", fetch: m.fetch });
    const empty = await c.getJournalEntry({ path: { day: "2026-03-04" } });
    expect(empty.status).toBe(204);
    expect(empty.data).toBeUndefined();
    const entry = await c.getJournalEntry({ path: { day: "2026-03-05" } });
    expect(entry.data).toMatchObject({ id: 7 });
    expect(m.requests).toHaveLength(2);
  });
  it("keeps each reason a 422 gives as a field error", async () => {
    // The body HEY answers a refused habit with: the model's full messages.
    const m = mock([
      json(
        { errors: ["Title can't be blank", "Days must include at least one day"] },
        422,
        { "X-Request-Id": "req-422" },
      ),
      json(
        {
          errors: [
            { field: "subject", message: "is too long" },
            { attribute: "content", message: "can't be blank" },
            7,
            { field: "days" },
            "",
          ],
        },
        422,
      ),
      json({ error: "Subject can't be blank" }, 422),
      json({ errors: { subject: ["is too long", "is reserved"], content: ["can't be blank"] } }, 422),
      json({ errors: "wrong", message: "Invalid" }, 422),
      json({ errors: [{ field: 7, message: "is invalid" }], message: "Invalid" }, 422),
      json({ errors: ["Email address is taken"] }, 409),
    ]);
    const c = new HeyClient({ token: "secret", fetch: m.fetch });
    const refusal = await c
      .createHabit({ body: { calendar_habit: {} } })
      .catch((error: unknown) => error);
    expect(refusal).toBeInstanceOf(HeyError);
    expect(refusal).toMatchObject({
      code: "validation",
      httpStatus: 422,
      retryable: false,
      requestId: "req-422",
      message: "Title can't be blank; Days must include at least one day",
      fieldErrors: [
        { message: "Title can't be blank" },
        { message: "Days must include at least one day" },
      ],
    });
    expect((refusal as HeyError).fieldErrors[0]).not.toHaveProperty("field");
    await expect(c.listBoxes()).rejects.toMatchObject({
      message: "subject: is too long; content: can't be blank",
      fieldErrors: [
        { field: "subject", message: "is too long" },
        { field: "content", message: "can't be blank" },
      ],
    });
    await expect(c.listBoxes()).rejects.toMatchObject({
      message: "Subject can't be blank",
      fieldErrors: [{ message: "Subject can't be blank" }],
    });
    await expect(c.listBoxes()).rejects.toMatchObject({
      message: "content: can't be blank; subject: is too long; subject: is reserved",
      fieldErrors: [
        { field: "content", message: "can't be blank" },
        { field: "subject", message: "is too long" },
        { field: "subject", message: "is reserved" },
      ],
    });
    await expect(c.listBoxes()).rejects.toMatchObject({
      message: "Invalid",
      fieldErrors: [{ message: "Invalid" }],
    });
    await expect(c.listBoxes()).rejects.toMatchObject({
      message: "is invalid",
      fieldErrors: [{ message: "is invalid" }],
    });
    await expect(c.listBoxes()).rejects.toMatchObject({
      code: "conflict",
      fieldErrors: [],
    });
  });
  it("preserves 409 and 422 messages and request IDs; bounds error text", async () => {
    const m = mock([
      json({ errors: ["a", "b"] }, 422, { "X-Request-Id": "r" }),
      json({ error: "x".repeat(900) }, 409),
    ]);
    const c = new HeyClient({ token: "secret", fetch: m.fetch });
    await expect(c.listBoxes()).rejects.toMatchObject({
      code: "validation",
      message: "a; b",
      requestId: "r",
    });
    await expect(c.listBoxes()).rejects.toMatchObject({
      code: "conflict",
      message: "x".repeat(500),
    });
  });
  it("rejects malformed successful JSON with response metadata, does not echo HTML errors", async () => {
    const m = mock([
      new Response("<html>secret</html>", {
        headers: { "X-Request-Id": "req-garbled" },
      }),
      new Response("<html>secret</html>", { status: 403 }),
    ]);
    const c = new HeyClient({ token: "secret", fetch: m.fetch });
    await expect(c.listBoxes()).rejects.toMatchObject({
      code: "api_error",
      httpStatus: 200,
      retryable: false,
      requestId: "req-garbled",
      message: "Invalid JSON response",
      cause: expect.any(Error),
    });
    await expect(c.listBoxes()).rejects.toMatchObject({
      code: "forbidden",
      message: "HEY returned HTTP 403",
    });
  });
  it("does not fail a delivery whose successful answer cannot be read", async () => {
    // A message HEY answers a success for has gone out, so the operations that deliver one
    // answer no data for an unreadable 2xx: a caller told the send failed would send again.
    const send = {
      body: {
        acting_sender_id: 314,
        message: { subject: "Lunch on Friday", content: "Are you free at noon?" },
      },
    };
    const m = mock([
      new Response("<html>Message sent</html>"),
      new Response('{"id":2201,"topic_'),
      new Response(" ".repeat(4096)),
      new Response(null, { status: 204 }),
    ]);
    const c = new HeyClient({
      token: "secret",
      fetch: m.fetch,
      maxResponseBodyBytes: 1024,
    });
    for (let i = 0; i < 4; i++) {
      const sent = await c.createMessage(send);
      expect(sent.data).toBeUndefined();
      expect(sent.status).toBeLessThan(300);
    }
  });
  it("reads only a delivery's success leniently", async () => {
    const m = mock([
      new Response("not json", { status: 422 }),
      new Response("not json"),
    ]);
    const c = new HeyClient({ token: "secret", fetch: m.fetch });
    await expect(
      c.createMessage({
        body: {
          acting_sender_id: 314,
          message: { subject: "Lunch on Friday", content: "Are you free at noon?" },
        },
      }),
    ).rejects.toMatchObject({ httpStatus: 422 });
    await expect(c.getMessage({ path: { messageId: 9 } })).rejects.toMatchObject({
      message: "Invalid JSON response",
    });
  });
  it("does not replay non-idempotent POST or explicitly unsafe PUT on 429/503", async () => {
    for (const status of [429, 503]) {
      const m = mock([json({}, status), json({}, status)]);
      const c = new HeyClient({ token: "secret", fetch: m.fetch });
      await expect(
        c.createMessage({
          body: {
            acting_sender_id: 0,
            message: { subject: "x", content: "y" },
          },
        }),
      ).rejects.toMatchObject({ httpStatus: status });
      await expect(
        c.updateMessage({
          path: { messageId: 1 },
          body: {
            acting_sender_id: 0,
            message: { subject: "x", content: "y" },
          },
        }),
      ).rejects.toMatchObject({ httpStatus: status });
      expect(m.requests).toHaveLength(2);
    }
  });
  it.each([
    { retryAfter: "0", delayMs: 1000 },
    { retryAfter: "2", delayMs: 2000 },
  ])(
    "keeps the retry-policy floor and honors a longer Retry-After of $retryAfter seconds",
    async ({ retryAfter, delayMs }) => {
      vi.useFakeTimers();
      try {
        const m = mock([
          json({}, 503, { "Retry-After": retryAfter }),
          json([]),
        ]);
        const request = new HeyClient({ token: "secret", fetch: m.fetch })
          .listContacts({ query: { page: "cursor+with/slash" } });
        await vi.advanceTimersByTimeAsync(0);
        expect(m.requests).toHaveLength(1);
        await vi.advanceTimersByTimeAsync(delayMs - 1);
        expect(m.requests).toHaveLength(1);
        await vi.advanceTimersByTimeAsync(1);
        await request;
        expect(m.requests).toHaveLength(2);
        expect(m.requests[0]!.url).toBe(m.requests[1]!.url);
      } finally {
        vi.useRealTimers();
      }
    },
  );
  it.each([
    { status: 429, retryAfter: () => "86400", code: "rate_limit" },
    { status: 503, retryAfter: () => "61", code: "api_error" },
    {
      status: 503,
      retryAfter: () => new Date(Date.now() + 120_000).toUTCString(),
      code: "api_error",
    },
  ])(
    "answers a $status whose Retry-After is past the 60-second ceiling at once, unresent",
    async ({ status, retryAfter, code }) => {
      vi.useFakeTimers();
      try {
        const m = mock([
          json({ error: "slow down" }, status, { "Retry-After": retryAfter() }),
          json([]),
        ]);
        const request = new HeyClient({ token: "secret", fetch: m.fetch }).listBoxes();
        const settled = request.then(
          () => "resolved",
          (error: unknown) => error,
        );
        await vi.advanceTimersByTimeAsync(0);
        expect(m.requests).toHaveLength(1);
        // Already settled: nothing was waited out.
        const result = await Promise.race([settled, Promise.resolve("pending")]);
        expect(result).toMatchObject({
          code,
          httpStatus: status,
          message: "slow down",
        });
        await vi.advanceTimersByTimeAsync(86_400_000);
        expect(m.requests).toHaveLength(1);
      } finally {
        vi.useRealTimers();
      }
    },
  );
  it("waits out a Retry-After of exactly the 60-second ceiling", async () => {
    // node:timers/promises is not faked, so the wait is seen begun, then cancelled.
    const m = mock([json({}, 429, { "Retry-After": "60" }), json([])]);
    const controller = new AbortController();
    const request = new HeyClient({
      token: "secret",
      fetch: m.fetch,
      timeoutMs: 120_000,
    }).listBoxes({}, { signal: controller.signal });
    const settled = request.then(
      () => "resolved",
      (error: unknown) => error,
    );
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(await Promise.race([settled, Promise.resolve("pending")])).toBe("pending");
    expect(m.requests).toHaveLength(1);
    const reason = new Error("caller gave up");
    controller.abort(reason);
    expect(await settled).toBe(reason);
    expect(m.requests).toHaveLength(1);
  });
  it.each([
    "999999999999",
    "Fri, 31 Dec 9999 23:59:59 GMT",
  ])(
    "preserves structured errors when Retry-After %s exceeds the timer range",
    async (retryAfter) => {
      const m = mock([
        json({ error: "quota exhausted" }, 429, {
          "Retry-After": retryAfter,
        }),
      ]);
      await expect(
        new HeyClient({ token: "secret", fetch: m.fetch }).listBoxes(),
      ).rejects.toMatchObject({
        code: "rate_limit",
        httpStatus: 429,
        message: "quota exhausted",
      });
      expect(m.requests).toHaveLength(1);
    },
  );
  it("honors maxRetries=0 for a huge Retry-After", async () => {
    const m = mock([
      json({ error: "quota exhausted" }, 429, {
        "Retry-After": "999999999999",
      }),
    ]);
    await expect(
      new HeyClient({
        token: "secret",
        fetch: m.fetch,
        maxRetries: 0,
      }).listBoxes(),
    ).rejects.toMatchObject({
      code: "rate_limit",
      httpStatus: 429,
      message: "quota exhausted",
    });
    expect(m.requests).toHaveLength(1);
  });
  it("rejects non-finite Retry-After seconds without an early resend", async () => {
    const m = mock([
      json({ error: "quota exhausted" }, 429, {
        "Retry-After": "9".repeat(400),
      }),
      json([]),
    ]);
    await expect(
      new HeyClient({ token: "secret", fetch: m.fetch }).listBoxes(),
    ).rejects.toMatchObject({
      code: "rate_limit",
      httpStatus: 429,
      message: "quota exhausted",
    });
    expect(m.requests).toHaveLength(1);
  });
  it("normalizes generated Fetch and response-stream failures when retries are disabled", async () => {
    const failures = [
      vi.fn(async () => {
        throw new Error("secret socket detail");
      }),
      vi.fn(async () =>
        new Response(
          new ReadableStream({
            start(controller) {
              controller.error(new Error("secret stream detail"));
            },
          }),
        ),
      ),
    ];
    for (const fetch of failures) {
      const error = await new HeyClient({
        token: "secret",
        fetch,
        maxRetries: 0,
      })
        .listBoxes()
        .catch((value: unknown) => value);
      expect(error).toMatchObject({
        code: "network",
        message: "Network request failed",
        cause: expect.any(Error),
      });
      expect(fetch).toHaveBeenCalledTimes(1);
    }
  });
  it("retries safe operations after a transport failure", async () => {
    vi.useFakeTimers();
    try {
      const fetch = vi
        .fn<typeof globalThis.fetch>()
        .mockRejectedValueOnce(new Error("socket closed"))
        .mockResolvedValueOnce(json([]));
      const request = new HeyClient({ token: "secret", fetch }).listBoxes();
      await vi.advanceTimersByTimeAsync(0);
      expect(fetch).toHaveBeenCalledTimes(1);
      await vi.advanceTimersByTimeAsync(999);
      expect(fetch).toHaveBeenCalledTimes(1);
      await vi.advanceTimersByTimeAsync(1);
      await expect(request).resolves.toMatchObject({ data: [] });
      expect(fetch).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
    }
  });
  it("does not replay ambiguous network failures", async () => {
    const fetch = vi.fn(async () => {
      throw new Error("socket closed");
    });
    await expect(
      new HeyClient({ token: "secret", fetch }).createMessage({
        body: { acting_sender_id: 0, message: { subject: "x", content: "x" } },
      }),
    ).rejects.toMatchObject({ code: "network" });
    expect(fetch).toHaveBeenCalledTimes(1);
  });
  it("charges a refresh resend to the remaining retry budget", async () => {
    const m = mock([json({}, 401), json({}, 503), json([])]);
    await expect(
      new HeyClient({
        token: { getToken: () => "token", refresh: vi.fn() },
        fetch: m.fetch,
        maxRetries: 1,
      }).listBoxes(),
    ).rejects.toMatchObject({ httpStatus: 503 });
    expect(m.requests).toHaveLength(2);
  });
  it("refreshes once on a definite 401 and replays exact mutation body", async () => {
    let token = "old";
    const refresh = vi.fn(() => {
      token = "new";
    });
    const m = mock([json({}, 401), json({}, 401)]);
    await expect(
      new HeyClient({
        token: { getToken: () => token, refresh },
        fetch: m.fetch,
      }).createMessage({
        body: { acting_sender_id: 0, message: { subject: "x", content: "x" } },
      }),
    ).rejects.toMatchObject({ code: "auth_required" });
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(m.requests[1]!.headers.get("Authorization")).toBe("Bearer new");
    expect(await m.requests[0]!.text()).toBe(await m.requests[1]!.text());
  });
  it("coalesces concurrent refreshes and propagates failures", async () => {
    let token = "old";
    const refresh = vi.fn(async () => {
      await Promise.resolve();
      token = "new";
    });
    const fetch: typeof globalThis.fetch = async (_url, init) =>
      new Headers(init?.headers).get("Authorization") === "Bearer old"
        ? json({}, 401)
        : json([]);
    const c = new HeyClient({
      token: { getToken: () => token, refresh },
      fetch,
    });
    await Promise.all([c.listBoxes(), c.listBoxes()]);
    expect(refresh).toHaveBeenCalledTimes(1);
    const refreshFailure = new Error("provider failed");
    const failedRefresh = vi.fn(async () => {
      throw refreshFailure;
    });
    const m = mock([json({}, 401)]);
    const error = await new HeyClient({
      token: { getToken: () => "old", refresh: failedRefresh },
      fetch: m.fetch,
    })
      .listBoxes()
      .catch((value: unknown) => value);
    expect(error).toMatchObject({
      code: "auth_required",
      message: "HEY credentials could not be refreshed",
      cause: refreshFailure,
    });
    expect(failedRefresh).toHaveBeenCalledTimes(1);
    expect(m.requests).toHaveLength(1);
  });
  it.each(["timeout", "caller abort"])(
    "settles a hanging getToken on %s without sending",
    async (cancellation) => {
      const started = deferred<void>();
      const controller = new AbortController();
      const fetch = vi.fn();
      const c = new HeyClient({
        token: {
          getToken: () => {
            started.resolve();
            return new Promise<string>(() => {});
          },
        },
        fetch,
        timeoutMs: cancellation === "timeout" ? 10 : 30_000,
      });
      const request = c.listBoxes({}, { signal: controller.signal });
      const rejected = expect(request).rejects.toMatchObject({
        name: cancellation === "timeout" ? "TimeoutError" : "AbortError",
      });
      await started.promise;
      if (cancellation === "caller abort") controller.abort();
      await rejected;
      expect(fetch).not.toHaveBeenCalled();
    },
    1000,
  );
  it.each(["timeout", "caller abort"])(
    "settles a hanging refresh on %s without replaying",
    async (cancellation) => {
      const started = deferred<void>();
      const controller = new AbortController();
      const refresh = vi.fn(() => {
        started.resolve();
        return new Promise<void>(() => {});
      });
      const m = mock([json({}, 401)]);
      const c = new HeyClient({
        token: { getToken: () => "old", refresh },
        fetch: m.fetch,
        timeoutMs: cancellation === "timeout" ? 10 : 30_000,
      });
      const request = c.listBoxes({}, { signal: controller.signal });
      const rejected = expect(request).rejects.toMatchObject({
        name: cancellation === "timeout" ? "TimeoutError" : "AbortError",
      });
      await started.promise;
      if (cancellation === "caller abort") controller.abort();
      await rejected;
      expect(refresh).toHaveBeenCalledTimes(1);
      expect(m.requests).toHaveLength(1);
    },
    1000,
  );
  it("cancels one refresh waiter without cancelling another or replaying the cancelled request", async () => {
    const renewal = deferred<void>();
    let token = "old";
    const refresh = vi.fn(async () => {
      await renewal.promise;
      token = "new";
    });
    const fetch = vi.fn<typeof globalThis.fetch>(async (_url, init) =>
      new Headers(init?.headers).get("Authorization") === "Bearer old"
        ? json({}, 401)
        : json([]),
    );
    const c = new HeyClient({
      token: { getToken: () => token, refresh },
      fetch,
    });
    const controller = new AbortController();
    const cancelled = c.listBoxes({}, { signal: controller.signal });
    const rejected = expect(cancelled).rejects.toMatchObject({
      name: "AbortError",
    });
    const other = c.listBoxes();
    await new Promise((r) => setImmediate(r));
    expect(fetch).toHaveBeenCalledTimes(2);
    expect(refresh).toHaveBeenCalledTimes(1);
    controller.abort();
    await rejected;
    renewal.resolve();
    expect((await other).data).toEqual([]);
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(fetch).toHaveBeenCalledTimes(3);
  }, 1000);
  it("does not dispatch when cancellation coincides with token acquisition", async () => {
    const controller = new AbortController();
    const fetch = vi.fn();
    const c = new HeyClient({
      token: {
        getToken: async () => {
          controller.abort();
          return "token";
        },
      },
      fetch,
    });
    await expect(
      c.listBoxes({}, { signal: controller.signal }),
    ).rejects.toMatchObject({ name: "AbortError" });
    expect(fetch).not.toHaveBeenCalled();
  });
  it("does not rotate again when an old async token read resolves after a completed refresh", async () => {
    const oldRead = deferred<string>();
    let token = "old";
    const getToken = vi.fn((): string | Promise<string> => token)
      .mockImplementationOnce(() => oldRead.promise);
    const refresh = vi.fn(() => {
      token = "new";
    });
    const authorization: string[] = [];
    const fetch: typeof globalThis.fetch = async (_url, init) => {
      const value = new Headers(init?.headers).get("Authorization")!;
      authorization.push(value);
      return value === "Bearer old" ? json({}, 401) : json([]);
    };
    const c = new HeyClient({ token: { getToken, refresh }, fetch });
    const delayed = c.listBoxes();
    expect((await c.listBoxes()).data).toEqual([]);
    expect(refresh).toHaveBeenCalledTimes(1);
    oldRead.resolve("old");
    expect((await delayed).data).toEqual([]);
    expect(authorization).toEqual([
      "Bearer old", "Bearer new", "Bearer old", "Bearer new",
    ]);
    expect(refresh).toHaveBeenCalledTimes(1);
  });
  it("aborts before sending or while waiting for a retry", async () => {
    const controller = new AbortController();
    controller.abort(new Error("cancelled"));
    const m = mock([json({}, 503)]);
    const c = new HeyClient({ token: "secret", fetch: m.fetch });
    await expect(
      c.listBoxes({}, { signal: controller.signal }),
    ).rejects.toThrow("cancelled");
    expect(m.requests).toHaveLength(0);
    const later = new AbortController();
    const request = c.listBoxes({}, { signal: later.signal });
    await new Promise((r) => setImmediate(r));
    const reason = new Error("retry cancelled");
    const rejected = expect(request).rejects.toBe(reason);
    later.abort(reason);
    await rejected;
    expect(m.requests).toHaveLength(1);
  });
});
describe("HEY pagination", () => {
  it("parses complex Link relations without mistaking quoted parameter text for rel", () => {
    expect(
      nextLink(
        '<https://app.hey.com/contacts.json?x=1,2>; rel="prev NEXT"; title="a,b", </old>; rel=prev',
      ),
    ).toBe("https://app.hey.com/contacts.json?x=1,2");
    expect(
      nextLink(
        '</fake>; title="not a relation; rel=next; \\"still quoted\\"", </real?page=2>; title="ok; still ok"; rel="next"',
      ),
    ).toBe("/real?page=2");
    expect(
      nextLink('</contacts.json?page=2>; rel=next   ; title=page'),
    ).toBe("/contacts.json?page=2");
  });
  it("follows the real next link after fake rel text in a quoted parameter", async () => {
    const m = mock([
      json([], 200, {
        Link: '</fake>; title="ignore; rel=next; \\"quoted\\"", </contacts.json?page=2>; rel=next   ; title=page',
      }),
      json([]),
    ]);
    const pages = new HeyClient({ token: "secret", fetch: m.fetch }).pages(
      "ListContacts",
      {},
    );
    await pages.next();
    await pages.next();
    expect(new URL(m.requests[1]!.url).searchParams.get("page")).toBe("2");
  });
  it("follows full relative URLs and preserves envelopes instead of treating bookmarks as pages", async () => {
    const m = mock([
      json(
        {
          postings: [{ id: 1 }],
          next_history_url: "https://evil.example/sync",
        },
        200,
        { Link: '<?page=opaque%2B>; rel="next"' },
      ),
      json({ postings: [{ id: 2 }] }),
    ]);
    const c = new HeyClient({ token: "secret", fetch: m.fetch });
    const data = [];
    for await (const page of c.pages("GetContact", { path: { contactId: 1 } }))
      data.push(page.data);
    expect(data).toHaveLength(2);
    expect(new URL(m.requests[1]!.url).searchParams.get("page")).toBe(
      "opaque+",
    );
  });
  it("stops a changes-feed page sequence at its terminal sync cursor", async () => {
    const m = mock([
      json({ added: [{ id: 1 }] }, 200, {
        Link: "<?since=start&page=page-2>; rel=next",
      }),
      json({ added: [{ id: 2 }] }, 200, {
        Link: "<?since=next-sync>; rel=next",
      }),
    ]);
    const pages = [];
    for await (const page of new HeyClient({
      token: "secret",
      fetch: m.fetch,
    }).pages("GetBoxPostingChanges", {
      path: { boxId: 1 },
      query: { since: "start" },
    }))
      pages.push(page);
    expect(m.requests).toHaveLength(2);
    expect(pages).toHaveLength(2);
    expect(new URL(pages[1]!.nextUrl!).searchParams.get("since")).toBe(
      "next-sync",
    );
  });
  it.each([
    "https://evil.example/x",
    "//evil.example/x",
    "http://app.hey.com/x",
    "https://secret@app.hey.com/x",
  ])("rejects unsafe next link %s before second request", async (link) => {
    const m = mock([json([], 200, { Link: `<${link}>; rel=next` })]);
    await expect(
      new HeyClient({ token: "secret", fetch: m.fetch }).listContacts(),
    ).rejects.toMatchObject({ code: "usage" });
    expect(m.requests).toHaveLength(1);
  });
  it.each(["operation", "pages"])(
    "normalizes a malformed next link from %s into HeyError",
    async (entryPoint) => {
      const m = mock([
        json([], 200, { Link: "<https://[>; rel=next" }),
      ]);
      const client = new HeyClient({ token: "secret", fetch: m.fetch });
      const request =
        entryPoint === "operation"
          ? client.listContacts()
          : client.pages("ListContacts", {}).next();
      const error = await request.catch((value: unknown) => value);
      expect(error).toBeInstanceOf(HeyError);
      expect(error).toMatchObject({
        code: "usage",
        message: "Invalid endpoint URL",
      });
      expect(m.requests).toHaveLength(1);
    },
  );
  it("caps pages explicitly, detects cycles and refuses window pagination", async () => {
    const m = mock([json([], 200, { Link: "<?page=2>; rel=next" })]);
    const c = new HeyClient({ token: "secret", fetch: m.fetch, maxPages: 1 });
    const iterator = c.pages("ListContacts", {});
    await iterator.next();
    await expect(iterator.next()).rejects.toThrow("maxPages");
    const cycle = mock([json([], 200, { Link: "</contacts.json>; rel=next" })]);
    const it = new HeyClient({ token: "secret", fetch: cycle.fetch }).pages(
      "ListContacts",
      {},
    );
    await it.next();
    await expect(it.next()).rejects.toThrow("cycle");
    await expect(
      c
        .pages("GetCalendarRecordings", {
          path: { calendarId: 1 },
          query: { starts_on: "2026-08-01", ends_on: "2026-08-31" },
        })
        .next(),
    ).rejects.toThrow("window");
  });
});
it("rejects unsafe exponential integer encodings rather than rounding IDs", async () => {
  const m = mock([new Response('{"id":9007199254740993e0}')]);
  await expect(
    new HeyClient({ token: "x", fetch: m.fetch }).getBox({
      path: { boxId: 1 },
    }),
  ).rejects.toMatchObject({ message: "Invalid JSON response" });
});
it("validates retry ceilings and delay floors before credentials", () => {
  const token = vi.fn(() => "token");
  for (const options of [
    { maxRetries: -1 },
    { maxRetries: 1.5 },
    { baseDelayMs: -1 },
    { baseDelayMs: 1.5 },
    { baseDelayMs: 2_147_483_648 },
  ])
    expect(
      () => new HeyClient({ token: { getToken: token }, ...options }),
    ).toThrow(HeyError);
  expect(token).not.toHaveBeenCalled();
});

it("accepts the reliable timer maximum and rejects larger timeouts before credentials", async () => {
  const token = vi.fn(() => "token");
  expect(
    () => new HeyClient({ token: { getToken: token }, timeoutMs: 2_147_483_647 }),
  ).not.toThrow();
  expect(
    () => new HeyClient({ token: { getToken: token }, timeoutMs: 2_147_483_648 }),
  ).toThrow(/timer maximum/);
  expect(token).not.toHaveBeenCalled();
});
it("normalizes storage connection and answer failures without leaking details, on the SDK's own transport", async () => {
  // With no proxy in play the upload's PUT goes on node:http, not the client's fetch
  // (src/storage-hop.ts).
  const refused = createNetServer();
  await new Promise<void>((resolve) => refused.listen(0, "127.0.0.1", resolve));
  const refusedPort = (refused.address() as { port: number }).port;
  await new Promise((resolve) => refused.close(resolve));
  const cutOff = createNetServer((socket) =>
    socket.once("data", () =>
      socket.end("HTTP/1.1 200 OK\r\nContent-Length: 10\r\n\r\nab", () => socket.destroy()),
    ),
  );
  await new Promise<void>((resolve) => cutOff.listen(0, "127.0.0.1", resolve));
  const cutOffPort = (cutOff.address() as { port: number }).port;
  try {
    for (const port of [refusedPort, cutOffPort]) {
      const fetch = vi.fn();
      const error = await new HeyClient({ token: "x", fetch, baseUrl: "http://localhost" })
        .uploadBytes(
          {
            signed_id: "signed",
            attachable_sgid: "attachable",
            direct_upload: { url: `http://127.0.0.1:${port}/file?signature=secret` },
          },
          new Uint8Array([1]),
        )
        .catch((value: unknown) => value);
      expect(error).toMatchObject({
        code: "network",
        message: "Network request failed",
        cause: expect.any(Error),
      });
      expect(String((error as Error).message)).not.toContain("secret");
      expect(fetch).not.toHaveBeenCalled();
    }
  } finally {
    cutOff.close();
  }
});
it("applies operation deadlines to Fetch", async () => {
  const fetch: typeof globalThis.fetch = async (_url, init) =>
    new Promise((_resolve, reject) => {
      init!.signal!.addEventListener(
        "abort",
        () => reject(init!.signal!.reason),
        { once: true },
      );
    });
  await expect(
    new HeyClient({ token: "x", fetch, timeoutMs: 5 }).listBoxes(),
  ).rejects.toMatchObject({ name: "TimeoutError" });
});
