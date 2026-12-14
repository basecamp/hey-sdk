package hey

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// draftTestRoute is one route a draft test serves: the validation to run on the
// request and the response to answer with. A zero status means 200.
type draftTestRoute struct {
	method    string
	status    int
	location  string
	body      string
	link      string
	requestID string
	validate  func(t *testing.T, body map[string]any)
}

// newDraftTestClient serves /identity.json for the sender lookup and the given routes,
// keyed by path pattern (pathMatch), and fails the test on anything else.
func newDraftTestClient(t *testing.T, routes map[string]draftTestRoute, opts ...ClientOption) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/identity.json" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(200)
			w.Write([]byte(identityJSON))
			return
		}
		for pattern, route := range routes {
			if !pathMatch(pattern, r.URL.Path) || r.Method != route.method {
				continue
			}
			if route.validate != nil {
				data, _ := io.ReadAll(r.Body)
				var body map[string]any
				if err := json.Unmarshal(data, &body); err != nil {
					t.Errorf("unreadable request body: %v", err)
				}
				route.validate(t, body)
			}
			if route.location != "" {
				w.Header().Set("Location", route.location)
			}
			if route.link != "" {
				w.Header().Set("Link", route.link)
			}
			if route.requestID != "" {
				w.Header().Set("X-Request-Id", route.requestID)
			}
			status := route.status
			if status == 0 {
				status = 200
			}
			if route.body != "" {
				w.Header().Set("Content-Type", "application/json")
			}
			w.WriteHeader(status)
			w.Write([]byte(route.body))
			return
		}
		t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(404)
		w.Write([]byte(`{"error":"not found"}`))
	}))
	t.Cleanup(server.Close)

	cfg := &Config{BaseURL: server.URL}
	return NewClient(cfg, &StaticTokenProvider{Token: "test-token"}, append([]ClientOption{
		WithMaxRetries(0),
		WithBaseDelay(1 * time.Millisecond),
		WithMaxJitter(1 * time.Millisecond),
	}, opts...)...)
}

func TestMessagesService_CreateDraft(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages.json": {
			method:   "POST",
			status:   204,
			location: "https://app.hey.com/messages/12345",
			validate: func(t *testing.T, body map[string]any) {
				t.Helper()
				entry, _ := body["entry"].(map[string]any)
				if entry["status"] != "drafted" {
					t.Errorf("entry.status = %v, want drafted", entry["status"])
				}
				if _, present := entry["addressed"]; !present {
					t.Error("a draft always carries addressed, empty included")
				}
				msg, _ := body["message"].(map[string]any)
				if msg["subject"] != "Quarterly planning" || msg["content"] != "<div>Agenda to follow.</div>" {
					t.Errorf("message = %v", msg)
				}
			},
		},
	})

	// No recipients: a draft with nobody on it yet is the normal case.
	id, err := client.Messages().CreateDraft(context.Background(), DraftContent{
		Subject: "Quarterly planning",
		Content: "<div>Agenda to follow.</div>",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != 12345 {
		t.Errorf("draft entry id = %d, want 12345 (from Location)", id)
	}
}

func TestMessagesService_CreateDraft_SchedulesToTheHour(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages.json": {
			method:   "POST",
			status:   204,
			location: "https://app.hey.com/messages/7",
			validate: func(t *testing.T, body map[string]any) {
				t.Helper()
				entry, _ := body["entry"].(map[string]any)
				if entry["scheduled_delivery"] != "true" {
					t.Errorf("scheduled_delivery = %v, want \"true\"", entry["scheduled_delivery"])
				}
				if entry["scheduled_delivery_at_date"] != "2026-09-01" {
					t.Errorf("scheduled_delivery_at_date = %v", entry["scheduled_delivery_at_date"])
				}
				// Midnight must survive: the hour rides as a string so 0 is not omitted.
				if entry["scheduled_delivery_at_hour"] != "0" {
					t.Errorf("scheduled_delivery_at_hour = %v, want \"0\"", entry["scheduled_delivery_at_hour"])
				}
			},
		},
	})

	_, err := client.Messages().CreateDraft(context.Background(), DraftContent{
		Subject:  "Launch reminder",
		Content:  "<div>It ships today.</div>",
		To:       []string{"maria@example.com"},
		Schedule: &DraftSchedule{Date: "2026-09-01", Hour: 0},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMessagesService_UpdateDraft_ReplacesRecipientsWithWhatIsSent(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages/12345.json": {
			method:   "PUT",
			status:   204,
			location: "https://app.hey.com/messages/12345",
			validate: func(t *testing.T, body map[string]any) {
				t.Helper()
				entry, _ := body["entry"].(map[string]any)
				if entry["status"] != "drafted" {
					t.Errorf("entry.status = %v, want drafted", entry["status"])
				}
				// addressed present but empty is how recipients are removed: HEY
				// replaces the recipient set with what is sent, and an omitted
				// addressed would keep them instead.
				addressed, present := entry["addressed"].(map[string]any)
				if !present {
					t.Fatal("an update always carries addressed, or removed recipients would survive")
				}
				if len(addressed) != 0 {
					t.Errorf("addressed = %v, want empty for a draft with no recipients", addressed)
				}
				if _, scheduled := entry["scheduled_delivery"]; scheduled {
					t.Error("no schedule was asked for; sending one would set it")
				}
			},
		},
	})

	err := client.Messages().UpdateDraft(context.Background(), 12345, DraftContent{
		Subject: "Quarterly planning (v2)",
		Content: "<div>Rewritten agenda.</div>",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMessagesService_SendDraft(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages/12345.json": {
			method: "PUT",
			body:   `{"id":99}`,
			validate: func(t *testing.T, body map[string]any) {
				t.Helper()
				entry, _ := body["entry"].(map[string]any)
				if _, present := entry["status"]; present {
					t.Errorf("sending must omit entry.status, got %v", entry["status"])
				}
				addressed, _ := entry["addressed"].(map[string]any)
				directly, _ := addressed["directly"].([]any)
				if len(directly) != 1 || directly[0] != "maria@example.com" {
					t.Errorf("directly = %v", addressed["directly"])
				}
			},
		},
	})

	_, err := client.Messages().SendDraft(context.Background(), 12345, DraftContent{
		Subject: "Quarterly planning",
		Content: "<div>Final agenda attached.</div>",
		To:      []string{"maria@example.com"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMessagesService_SendDraft_CarriesTheTriage(t *testing.T) {
	for _, tc := range []struct {
		triage        ReplyTriage
		markDone, pop any
	}{
		{ReplyTriage{}, nil, nil},
		{ReplyTriage{MarkDone: true}, "true", nil},
		{ReplyTriage{Pop: true}, nil, "true"},
	} {
		client := newDraftTestClient(t, map[string]draftTestRoute{
			"/messages/12345.json": {
				method: "PUT",
				body:   `{"id":99}`,
				validate: func(t *testing.T, body map[string]any) {
					t.Helper()
					entry, _ := body["entry"].(map[string]any)
					if entry["mark_done"] != tc.markDone || entry["pop"] != tc.pop {
						t.Errorf("triage %+v sent mark_done=%v pop=%v", tc.triage, entry["mark_done"], entry["pop"])
					}
				},
			},
		})
		if _, err := client.Messages().SendDraft(context.Background(), 12345, DraftContent{
			Subject: "Re: Quarterly planning",
			Content: "<div>Works for me.</div>",
			To:      []string{"maria@example.com"},
			Triage:  tc.triage,
		}); err != nil {
			t.Fatalf("triage %+v: %v", tc.triage, err)
		}
	}
}

func TestMessagesService_SendDraftSchedulesABubbleUpIfNoReply(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages/12345.json": {
			method: "PUT",
			body:   `{"id":99}`,
			validate: func(t *testing.T, body map[string]any) {
				t.Helper()
				entry, _ := body["entry"].(map[string]any)
				if entry["scheduled_bubble_up"] != "true" || entry["scheduled_bubble_up_on"] != "2026-12-20" {
					t.Errorf("entry = %v, want a bubble up on 2026-12-20 if no reply", entry)
				}
			},
		},
	})

	_, err := client.Messages().SendDraft(context.Background(), 12345, DraftContent{
		Subject:    "Quarterly planning",
		Content:    "<div>Final agenda attached.</div>",
		To:         []string{"maria@example.com"},
		BubbleUpOn: "2026-12-20",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDraftLifecycleCarriesTheChosenActingSender(t *testing.T) {
	// A draft saved as an alternate identity (the reply prefill's sender) must stay
	// that identity through every revision and the final send: HEY revises a draft
	// from the whole of what is sent, acting_sender_id included, so a lifecycle call
	// that fell back to the account default would hand the draft back to it.
	senderOn := func(want float64) func(*testing.T, map[string]any) {
		return func(t *testing.T, body map[string]any) {
			t.Helper()
			if got, _ := body["acting_sender_id"].(float64); got != want {
				t.Errorf("acting_sender_id = %v, want %v", body["acting_sender_id"], want)
			}
		}
	}
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages.json": {
			method: "POST", status: 204,
			location: "https://app.hey.com/messages/12345",
			validate: senderOn(4242),
		},
		"/messages/12345.json": {
			method: "PUT", status: 204,
			location: "https://app.hey.com/messages/12345",
			validate: senderOn(4242),
		},
		"/messages/67890.json": {
			method: "PUT", body: `{"id":99}`,
			validate: senderOn(42), // zero falls back to the account default
		},
	})

	chosen := DraftContent{Subject: "From the support address", Content: "<div>…</div>", ActingSenderID: 4242}
	if _, err := client.Messages().CreateDraft(context.Background(), chosen); err != nil {
		t.Fatalf("CreateDraft: %v", err)
	}
	if err := client.Messages().UpdateDraft(context.Background(), 12345, chosen); err != nil {
		t.Fatalf("UpdateDraft: %v", err)
	}
	chosen.ActingSenderID = 4242
	chosen.To = []string{"maria@example.com"}
	if _, err := client.Messages().SendDraft(context.Background(), 12345, chosen); err != nil {
		t.Fatalf("SendDraft: %v", err)
	}

	unchosen := DraftContent{Subject: "As myself", Content: "<div>…</div>", To: []string{"maria@example.com"}}
	if _, err := client.Messages().SendDraft(context.Background(), 67890, unchosen); err != nil {
		t.Fatalf("SendDraft (default sender): %v", err)
	}
}

func TestMessagesService_UpdateDraft_SurfacesTheReasonsFor422(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages/12345.json": {
			method:    "PUT",
			status:    422,
			body:      `{"errors":["Subject is too long (maximum is 255 characters)","Content can't be blank"]}`,
			requestID: "req-draft-422",
		},
	})

	err := client.Messages().UpdateDraft(context.Background(), 12345, DraftContent{
		Subject: "Quarterly planning",
	})
	assertDraftValidationError(t, err, "Subject is too long (maximum is 255 characters); Content can't be blank", "req-draft-422")
}

func TestMessagesService_SendDraft_SurfacesTheReasonsFor422(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages/12345.json": {
			method:    "PUT",
			status:    422,
			body:      `{"errors":["Recipient maria@example is not a valid email address"]}`,
			requestID: "req-draft-422",
		},
	})

	_, err := client.Messages().SendDraft(context.Background(), 12345, DraftContent{
		Subject: "Quarterly planning",
		Content: "<div>Agenda.</div>",
		To:      []string{"maria@example"},
	})
	assertDraftValidationError(t, err, "Recipient maria@example is not a valid email address", "req-draft-422")
}

func TestMessagesService_SendDraft_KeepsTheGenericMessageForABodyless422(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages/12345.json": {method: "PUT", status: 422, requestID: "req-draft-bare"},
	})

	_, err := client.Messages().SendDraft(context.Background(), 12345, DraftContent{
		Subject: "Quarterly planning",
		Content: "<div>Agenda.</div>",
		To:      []string{"maria@example.com"},
	})
	assertDraftValidationError(t, err, "validation error", "req-draft-bare")
}

// assertDraftValidationError checks a draft write's 422 keeps the structured contract
// CheckResponse gives every other status — code, status and request id — with HEY's
// reasons as the message.
func assertDraftValidationError(t *testing.T, err error, message, requestID string) {
	t.Helper()
	e := AsError(err)
	if e == nil || e.Code != CodeValidation {
		t.Fatalf("expected a validation error, got %#v", err)
	}
	if e.Message != message {
		t.Errorf("Message = %q, want %q", e.Message, message)
	}
	if e.HTTPStatus != 422 {
		t.Errorf("HTTPStatus = %d, want 422", e.HTTPStatus)
	}
	if e.RequestID != requestID {
		t.Errorf("RequestID = %q, want %q", e.RequestID, requestID)
	}
	if e.Retryable {
		t.Error("a validation error is not retryable")
	}
}

func TestMessagesService_SendDraft_RequiresRecipients(t *testing.T) {
	client := newDraftTestClient(t, nil)

	_, err := client.Messages().SendDraft(context.Background(), 12345, DraftContent{
		Subject: "Quarterly planning",
		Content: "<div>Agenda.</div>",
	})
	if e := AsError(err); e == nil || e.Code != CodeUsage {
		t.Fatalf("expected a usage error, got %#v", err)
	}
}

func TestMessagesService_GetEdit(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages/12345/edit.json": {
			method: "GET",
			body: `{"id":12345,"subject":"Quarterly planning","content":"<div>Agenda to follow.</div>",
				"addressed":{"directly":[{"id":7,"name":"Maria Delgado","email_address":"maria@example.com"}]}}`,
		},
	})

	edit, err := client.Messages().GetEdit(context.Background(), 12345)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if edit == nil || edit.Id != 12345 || edit.Subject != "Quarterly planning" {
		t.Fatalf("edit = %+v", edit)
	}
	if len(edit.Addressed.Directly) != 1 || edit.Addressed.Directly[0].EmailAddress != "maria@example.com" {
		t.Errorf("addressed = %+v", edit.Addressed)
	}
}

func TestEntriesService_DeleteDraft(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/entries/drafts/12345.json": {method: "DELETE", status: 204},
	})

	if err := client.Entries().DeleteDraft(context.Background(), 12345); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEntriesService_ListDraftsPage(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/entries/drafts.json": {
			method: "GET",
			body:   `[{"id":1,"subject":"Quarterly planning"}]`,
			link:   `<https://app.hey.com/entries/drafts.json?page=draft-cursor-2>; rel="next"`,
		},
	})

	page, err := client.Entries().ListDraftsPage(context.Background(), "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(page.Drafts) != 1 || page.Drafts[0].Id != 1 {
		t.Errorf("drafts = %+v", page.Drafts)
	}
	if page.NextPage != "draft-cursor-2" {
		t.Errorf("next page = %q, want the Link header's cursor", page.NextPage)
	}
}

func TestEntriesService_ListDraftsPage_LastPageEndsTheWalk(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/entries/drafts.json": {method: "GET", body: `[]`},
	})

	page, err := client.Entries().ListDraftsPage(context.Background(), "draft-cursor-2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if page.NextPage != "" {
		t.Errorf("next page = %q, want empty on the last page", page.NextPage)
	}
}

func TestEntriesService_CreateReplyDraft(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/entries/10/replies.json": {
			method:   "POST",
			status:   204,
			location: "https://app.hey.com/messages/777",
			validate: func(t *testing.T, body map[string]any) {
				t.Helper()
				entry, _ := body["entry"].(map[string]any)
				if entry["status"] != "drafted" {
					t.Errorf("entry.status = %v, want drafted", entry["status"])
				}
				msg, _ := body["message"].(map[string]any)
				if msg["content"] != "<div>Drafting a reply.</div>" {
					t.Errorf("content = %v", msg["content"])
				}
				// HEY does not derive a subject for a reply: a draft saved without
				// one shows as "No subject" in Drafts.
				if msg["subject"] != "Re: Original subject" {
					t.Errorf("subject = %v, want the prefilled Re: subject", msg["subject"])
				}
			},
		},
	})

	// No recipients: unlike CreateReply, a reply draft is allowed to have nobody on it.
	id, err := client.Entries().CreateReplyDraft(context.Background(), 10, 0, "Re: Original subject", "<div>Drafting a reply.</div>", nil, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != 777 {
		t.Errorf("draft entry id = %d, want 777 (from Location)", id)
	}
}

func TestEntriesService_CreateReplyDraft_SendsTheChosenActingSender(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/entries/10/replies.json": {
			method:   "POST",
			status:   204,
			location: "https://app.hey.com/messages/777",
			validate: func(t *testing.T, body map[string]any) {
				t.Helper()
				if got, _ := body["acting_sender_id"].(float64); got != 4242 {
					t.Errorf("acting_sender_id = %v, want the chosen sender 4242", body["acting_sender_id"])
				}
			},
		},
	})

	if _, err := client.Entries().CreateReplyDraft(context.Background(), 10, 4242, "Re: Original subject", "<div>Drafting a reply.</div>", nil, nil, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEntriesService_NewReply(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/entries/10/replies/new.json": {
			method: "GET",
			body: `{"content":"<div>quoted</div>","is_reply":true,
				"addressed":{"directly":[{"id":7,"name":"Maria Delgado","email_address":"maria@example.com"}]}}`,
		},
	})

	reply, err := client.Entries().NewReply(context.Background(), 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reply == nil || !reply.IsReply {
		t.Fatalf("reply = %+v", reply)
	}
	if len(reply.Addressed.Directly) != 1 || reply.Addressed.Directly[0].EmailAddress != "maria@example.com" {
		t.Errorf("addressed = %+v", reply.Addressed)
	}
}

func TestDraftEntryIDFromLocation(t *testing.T) {
	cases := []struct {
		name     string
		location string
		want     int64
	}{
		{"absolute", "https://app.hey.com/messages/12345", 12345},
		{"relative", "/messages/98", 98},
		{"missing header", "", 0},
		{"no id", "https://app.hey.com/imbox", 0},
		{"negative", "https://app.hey.com/messages/-3", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := &http.Response{Header: http.Header{}}
			if tc.location != "" {
				resp.Header.Set("Location", tc.location)
			}
			id, err := draftEntryIDFromLocation(resp)
			if tc.want == 0 {
				if err == nil {
					t.Fatalf("expected an error, got id %d", id)
				}
				return
			}
			if err != nil || id != tc.want {
				t.Fatalf("id = %d, err = %v, want %d", id, err, tc.want)
			}
		})
	}
}

func TestDraftSentAs_SenderElseCreator(t *testing.T) {
	creator := generated.Contact{Id: 11, EmailAddress: "maria@hey.com"}
	alternate := generated.Contact{Id: 22, EmailAddress: "support@example.com"}

	if got := DraftSentAs(&generated.MessageEditState{Sender: alternate, Creator: creator}); got.Id != 22 {
		t.Errorf("a draft with a sender sends as it, got %+v", got)
	}
	// HEY names a sender only when it differs from the creator, so a draft sent
	// from the person's own address carries none.
	if got := DraftSentAs(&generated.MessageEditState{Creator: creator}); got.Id != 11 {
		t.Errorf("a draft without a sender sends as its creator, got %+v", got)
	}
	if got := DraftSentAs(&generated.MessageEditState{}); got.Id != 0 {
		t.Errorf("a draft naming neither answers zero, got %+v", got)
	}
	if got := DraftSentAs(nil); got.Id != 0 {
		t.Errorf("nil answers zero, got %+v", got)
	}
}

func TestReplySentAs_SenderElseCreator(t *testing.T) {
	creator := generated.Contact{Id: 11}
	if got := ReplySentAs(&generated.MessageDraft{Sender: generated.Contact{Id: 22}, Creator: creator}); got.Id != 22 {
		t.Errorf("the thread's resolved sender wins, got %+v", got)
	}
	if got := ReplySentAs(&generated.MessageDraft{Creator: creator}); got.Id != 11 {
		t.Errorf("without one the reply goes as the creator, got %+v", got)
	}
	if got := ReplySentAs(nil); got.Id != 0 {
		t.Errorf("nil answers zero, got %+v", got)
	}
}

func TestDraftContentFromEdit(t *testing.T) {
	var edit generated.MessageEditState
	if err := json.Unmarshal([]byte(`{"id":12345,"subject":"Quarterly planning","content":"<div>Agenda</div>",
		"creator":{"id":11,"email_address":"maria@hey.com"},
		"addressed":{"directly":[{"id":7,"email_address":"ana@example.com"},{"id":8}],
			"copied":[{"id":9,"email_address":"lee@example.com"}],
			"blindcopied":[{"id":10,"email_address":"kim@example.com"}]},
		"scheduled_delivery_at":"2026-11-20T09:00:00-05:00"}`), &edit); err != nil {
		t.Fatal(err)
	}

	got := DraftContentFromEdit(&edit)
	if got.Subject != "Quarterly planning" || got.Content != "<div>Agenda</div>" {
		t.Errorf("subject and body = %q, %q", got.Subject, got.Content)
	}
	if !reflect.DeepEqual(got.To, []string{"ana@example.com"}) || !reflect.DeepEqual(got.CC, []string{"lee@example.com"}) || !reflect.DeepEqual(got.BCC, []string{"kim@example.com"}) {
		t.Errorf("recipients = %v %v %v; a contact served without an address is skipped", got.To, got.CC, got.BCC)
	}
	// The creator, not zero: zero would move the draft to the account's default sender.
	if got.ActingSenderID != 11 {
		t.Errorf("ActingSenderID = %d, want the creator's 11", got.ActingSenderID)
	}
	// HEY's API reads a schedule's date and hour in UTC.
	if got.Schedule == nil || *got.Schedule != (DraftSchedule{Date: "2026-11-20", Hour: 14}) {
		t.Errorf("schedule = %+v, want 2026-11-20 at 14 UTC", got.Schedule)
	}

	edit.Sender = generated.Contact{Id: 22}
	edit.ScheduledDeliveryAt = time.Time{}
	got = DraftContentFromEdit(&edit)
	if got.ActingSenderID != 22 || got.Schedule != nil {
		t.Errorf("ActingSenderID = %d, schedule = %+v; want the sender's 22 and no schedule", got.ActingSenderID, got.Schedule)
	}
	if got := DraftContentFromEdit(nil); !reflect.DeepEqual(got, DraftContent{}) {
		t.Errorf("nil = %+v", got)
	}
}

// An edit read back and revised unchanged sends the identity it was saved as, so a
// draft from the person's own non-default address stays there.
func TestUpdateDraftFromEditKeepsTheCreatorsIdentity(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages/12345/edit.json": {
			method: "GET",
			body:   `{"id":12345,"subject":"Hi","creator":{"id":424242,"email_address":"maria@hey.com"}}`,
		},
		"/messages/12345.json": {
			method: "PUT", status: 204, location: "https://app.hey.com/messages/12345",
			validate: func(t *testing.T, body map[string]any) {
				if got := body["acting_sender_id"]; got != float64(424242) {
					t.Errorf("acting_sender_id = %v, want the creator's 424242, not the default sender", got)
				}
			},
		},
	})

	edit, err := client.Messages().GetEdit(context.Background(), 12345)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Messages().UpdateDraft(context.Background(), 12345, DraftContentFromEdit(edit)); err != nil {
		t.Fatal(err)
	}
}

func TestEntriesService_DeleteAllDrafts(t *testing.T) {
	var called int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/entries/drafts/all.json" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		called++
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"})
	if err := client.Entries().DeleteAllDrafts(context.Background()); err != nil {
		t.Fatalf("DeleteAllDrafts: %v", err)
	}
	if called != 1 {
		t.Fatalf("called = %d, want 1", called)
	}
}

func TestDraftContent_AutodraftFlag(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages.json": {
			method:   "POST",
			status:   204,
			location: "https://app.hey.com/messages/555",
			validate: func(t *testing.T, body map[string]any) {
				if body["autodraft"] != "true" {
					t.Errorf("CreateDraft autodraft = %v, want %q", body["autodraft"], "true")
				}
			},
		},
		"/messages/555.json": {
			method:   "PUT",
			status:   204,
			location: "https://app.hey.com/messages/555",
			validate: func(t *testing.T, body map[string]any) {
				if body["autodraft"] != "true" {
					t.Errorf("UpdateDraft autodraft = %v, want %q", body["autodraft"], "true")
				}
			},
		},
		"/entries/99/replies.json": {
			method:   "POST",
			status:   204,
			location: "https://app.hey.com/messages/556",
			validate: func(t *testing.T, body map[string]any) {
				if body["autodraft"] != "true" {
					t.Errorf("CreateReplyDraftWithOptions autodraft = %v, want %q", body["autodraft"], "true")
				}
			},
		},
	})

	draft := DraftContent{
		Subject:        "Draft with attachments",
		Content:        "<div>Body</div>",
		ActingSenderID: 999999,
		Autodraft:      true,
	}
	id, err := client.Messages().CreateDraft(context.Background(), draft)
	if err != nil || id != 555 {
		t.Fatalf("CreateDraft = (%d, %v), want (555, nil)", id, err)
	}
	if err := client.Messages().UpdateDraft(context.Background(), 555, draft); err != nil {
		t.Fatalf("UpdateDraft: %v", err)
	}
	replyID, err := client.Entries().CreateReplyDraftWithOptions(context.Background(), 99, draft)
	if err != nil || replyID != 556 {
		t.Fatalf("CreateReplyDraftWithOptions = (%d, %v), want (556, nil)", replyID, err)
	}

	plainClient := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages.json": {
			method:   "POST",
			status:   204,
			location: "https://app.hey.com/messages/557",
			validate: func(t *testing.T, body map[string]any) {
				if _, ok := body["autodraft"]; ok {
					t.Errorf("expected autodraft omitted when false, got %v", body["autodraft"])
				}
			},
		},
	})
	if _, err := plainClient.Messages().CreateDraft(context.Background(), DraftContent{
		Subject:        "Manual save",
		Content:        "<div>Body</div>",
		ActingSenderID: 999999,
	}); err != nil {
		t.Fatalf("CreateDraft without autodraft: %v", err)
	}
}

func TestEntriesService_CreateReplyDraftWithOptions_Schedule(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/entries/42/replies.json": {
			method:   "POST",
			status:   204,
			location: "https://app.hey.com/messages/777",
			validate: func(t *testing.T, body map[string]any) {
				entry := body["entry"].(map[string]any)
				if entry["status"] != "drafted" {
					t.Errorf("status = %v, want drafted", entry["status"])
				}
				if entry["scheduled_delivery"] != "true" {
					t.Errorf("scheduled_delivery = %v, want true", entry["scheduled_delivery"])
				}
				if entry["scheduled_delivery_at_date"] != "2026-12-20" || entry["scheduled_delivery_at_hour"] != "9" {
					t.Errorf("schedule = %v %v, want 2026-12-20 9", entry["scheduled_delivery_at_date"], entry["scheduled_delivery_at_hour"])
				}
			},
		},
	})

	id, err := client.Entries().CreateReplyDraftWithOptions(context.Background(), 42, DraftContent{
		Subject:        "Re: Thread",
		Content:        "<div>Reply</div>",
		To:             []string{"jane@example.com"},
		ActingSenderID: 999999,
		Schedule:       &DraftSchedule{Date: "2026-12-20", Hour: 9},
	})
	if err != nil {
		t.Fatalf("CreateReplyDraftWithOptions: %v", err)
	}
	if id != 777 {
		t.Fatalf("reply draft id = %d, want 777", id)
	}
}

func TestMessagesService_SendDraft_WithSchedule(t *testing.T) {
	client := newDraftTestClient(t, map[string]draftTestRoute{
		"/messages/12345.json": {
			method: "PUT",
			status: 204,
			validate: func(t *testing.T, body map[string]any) {
				entry := body["entry"].(map[string]any)
				if entry["status"] != "drafted" {
					t.Errorf("status = %v, want drafted", entry["status"])
				}
				if entry["scheduled_delivery"] != "true" {
					t.Errorf("scheduled_delivery = %v, want true", entry["scheduled_delivery"])
				}
				if entry["scheduled_delivery_at_date"] != "2026-12-21" || entry["scheduled_delivery_at_hour"] != "15" {
					t.Errorf("schedule = %v %v, want 2026-12-21 15", entry["scheduled_delivery_at_date"], entry["scheduled_delivery_at_hour"])
				}
			},
		},
	})

	sent, err := client.Messages().SendDraft(context.Background(), 12345, DraftContent{
		Subject:        "Scheduled",
		Content:        "<div>Later</div>",
		To:             []string{"jane@example.com"},
		ActingSenderID: 999999,
		Schedule:       &DraftSchedule{Date: "2026-12-21", Hour: 15},
	})
	if err != nil {
		t.Fatalf("SendDraft with schedule: %v", err)
	}
	if sent == nil || sent.Id != 12345 {
		t.Fatalf("sent = %+v, want Id 12345", sent)
	}
}

func TestDraftMessageAndEditStateOptionalFields(t *testing.T) {
	var withExtras generated.DraftMessage
	if err := json.Unmarshal([]byte(`{
		"id": 10,
		"topic_id": 200,
		"is_reply": true,
		"replied_entry_id": 9,
		"sender": {"id": 33, "email_address": "support@example.com", "name": "Support"},
		"subject": "Re: Help"
	}`), &withExtras); err != nil {
		t.Fatal(err)
	}
	if withExtras.TopicId != 200 {
		t.Errorf("TopicId = %v, want 200", withExtras.TopicId)
	}
	if !withExtras.IsReply {
		t.Errorf("IsReply = %v, want true", withExtras.IsReply)
	}
	if withExtras.RepliedEntryId != 9 {
		t.Errorf("RepliedEntryId = %v, want 9", withExtras.RepliedEntryId)
	}
	if withExtras.Sender.Id != 33 || withExtras.Sender.EmailAddress != "support@example.com" {
		t.Errorf("Sender = %+v, want support@example.com", withExtras.Sender)
	}

	var legacyDraft generated.DraftMessage
	if err := json.Unmarshal([]byte(`{"id": 11, "subject": "Legacy"}`), &legacyDraft); err != nil {
		t.Fatal(err)
	}
	if legacyDraft.TopicId != 0 || legacyDraft.IsReply || legacyDraft.RepliedEntryId != 0 || legacyDraft.Sender.Id != 0 {
		t.Errorf("expected zero optional fields on legacy draft, got %+v", legacyDraft)
	}

	var edit generated.MessageEditState
	if err := json.Unmarshal([]byte(`{
		"id": 10,
		"topic_id": 200,
		"replied_entry_id": 9,
		"is_reply": true,
		"subject": "Re: Help"
	}`), &edit); err != nil {
		t.Fatal(err)
	}
	if edit.TopicId != 200 || edit.RepliedEntryId != 9 {
		t.Errorf("MessageEditState topic_id/replied_entry_id = (%v, %v), want (200, 9)", edit.TopicId, edit.RepliedEntryId)
	}

	var legacyEdit generated.MessageEditState
	if err := json.Unmarshal([]byte(`{"id": 11, "subject": "Legacy"}`), &legacyEdit); err != nil {
		t.Fatal(err)
	}
	if legacyEdit.TopicId != 0 || legacyEdit.RepliedEntryId != 0 {
		t.Errorf("expected zero optional fields on legacy edit state, got (%v, %v)", legacyEdit.TopicId, legacyEdit.RepliedEntryId)
	}
}

func TestExtractAndBuildDraftAttachments(t *testing.T) {
	rawHTML := `<div>Hello world</div>` +
		`<action-text-attachment sgid="sgid-1" filename="Q&amp;A &gt; 2026.pdf" content-type="application/pdf" filesize="4096"><figure class="attachment"></figure></action-text-attachment>` +
		`<p>Middle text</p>` +
		`<ACTION-TEXT-ATTACHMENT sgid='sgid-2' filename='photo.png' content-type='image/png' byte-size='1024' />` +
		`<action-text-attachment content-type="image" url="https://example.com/inline.png"></action-text-attachment>`

	stripped, attachments := ExtractDraftAttachments(rawHTML)
	if want := "<div>Hello world</div><p>Middle text</p>"; stripped != want {
		t.Errorf("stripped = %q, want %q", stripped, want)
	}
	if len(attachments) != 3 {
		t.Fatalf("len(attachments) = %d, want 3", len(attachments))
	}
	if attachments[0].SGID != "sgid-1" || attachments[0].Filename != "Q&A > 2026.pdf" || attachments[0].ContentType != "application/pdf" || attachments[0].ByteSize != 4096 {
		t.Errorf("attachments[0] = %+v", attachments[0])
	}
	if !strings.HasPrefix(attachments[0].RawHTML, `<action-text-attachment sgid="sgid-1"`) || !strings.HasSuffix(attachments[0].RawHTML, `</action-text-attachment>`) {
		t.Errorf("attachments[0].RawHTML = %q", attachments[0].RawHTML)
	}
	if attachments[1].SGID != "sgid-2" || attachments[1].Filename != "photo.png" || attachments[1].ContentType != "image/png" || attachments[1].ByteSize != 1024 {
		t.Errorf("attachments[1] = %+v", attachments[1])
	}
	if attachments[2].SGID != "" || attachments[2].ContentType != "image" || attachments[2].ByteSize != 0 {
		t.Errorf("attachments[2] = %+v", attachments[2])
	}

	if got := StripDraftAttachments(rawHTML); got != "<div>Hello world</div><p>Middle text</p>" {
		t.Errorf("StripDraftAttachments = %q", got)
	}
	if got := StripDraftAttachments("<div>Plain</div>"); got != "<div>Plain</div>" {
		t.Errorf("StripDraftAttachments on plain HTML = %q", got)
	}

	if got := BuildAttachmentTag(nil); got != "" {
		t.Errorf("BuildAttachmentTag(nil) = %q, want empty", got)
	}
	if got := BuildAttachmentTag(&generated.DirectUpload{}); got != "" {
		t.Errorf("BuildAttachmentTag(empty) = %q, want empty", got)
	}
	tag := BuildAttachmentTag(&generated.DirectUpload{AttachableSgid: `abc"123`})
	if tag != `<action-text-attachment sgid="abc&#34;123"></action-text-attachment>` {
		t.Errorf("BuildAttachmentTag = %q", tag)
	}

	appended := AppendAttachments("<div>Updated body</div>", &generated.DirectUpload{AttachableSgid: "new-sgid"}, nil)
	if appended != `<div>Updated body</div><action-text-attachment sgid="new-sgid"></action-text-attachment>` {
		t.Errorf("AppendAttachments = %q", appended)
	}

	// PreserveAttachmentTags keeps missing tags and avoids duplicating existing SGIDs.
	preserved := PreserveAttachmentTags(`<p>Edited</p>`+attachments[0].RawHTML, attachments)
	if preserved != `<p>Edited</p>`+attachments[0].RawHTML+attachments[1].RawHTML+attachments[2].RawHTML {
		t.Errorf("PreserveAttachmentTags = %q", preserved)
	}
}

func TestExtractDraftAttachments_HTMLAwareAndMalformedSlash(t *testing.T) {
	// Stray slash in attribute list must not hang and must still parse following attributes.
	malformed := `<div>Before</div><action-text-attachment / sgid="x" filename="a.txt"></action-text-attachment><div>After</div>`
	stripped, atts := ExtractDraftAttachments(malformed)
	if stripped != `<div>Before</div><div>After</div>` {
		t.Errorf("malformed stripped = %q", stripped)
	}
	if len(atts) != 1 || atts[0].SGID != "x" || atts[0].Filename != "a.txt" {
		t.Fatalf("malformed atts = %+v", atts)
	}

	// Tag-looking text inside quoted attributes and HTML comments must not be matched.
	safe := `<div title='<action-text-attachment sgid="fake1"></action-text-attachment>'>text</div>` +
		`<!-- <action-text-attachment sgid="fake2"></action-text-attachment> -->`
	stripped, atts = ExtractDraftAttachments(safe)
	if stripped != safe {
		t.Errorf("safe HTML modified: got %q, want %q", stripped, safe)
	}
	if len(atts) != 0 {
		t.Errorf("expected 0 attachments from attribute/comment text, got %+v", atts)
	}
}

func TestDraftContent_AutodraftOmittedVsExplicitMetadata(t *testing.T) {
	t.Run("content-only autodraft omits acting_sender_id and entry.addressed", func(t *testing.T) {
		checkOmitted := func(t *testing.T, body map[string]any) {
			t.Helper()
			if body["autodraft"] != "true" {
				t.Errorf("autodraft = %v, want true", body["autodraft"])
			}
			if _, ok := body["acting_sender_id"]; ok {
				t.Errorf("expected acting_sender_id omitted, got %v", body["acting_sender_id"])
			}
			entry, _ := body["entry"].(map[string]any)
			if entry == nil || entry["status"] != "drafted" {
				t.Fatalf("entry = %v, want status drafted", body["entry"])
			}
			if _, ok := entry["addressed"]; ok {
				t.Errorf("expected entry.addressed omitted, got %v", entry["addressed"])
			}
		}

		client := newDraftTestClient(t, map[string]draftTestRoute{
			"/messages.json": {
				method: "POST", status: 204, location: "https://app.hey.com/messages/601",
				validate: checkOmitted,
			},
			"/messages/601.json": {
				method: "PUT", status: 204, location: "https://app.hey.com/messages/601",
				validate: checkOmitted,
			},
			"/entries/99/replies.json": {
				method: "POST", status: 204, location: "https://app.hey.com/messages/602",
				validate: checkOmitted,
			},
		})

		contentOnly := DraftContent{
			Subject:   "Only content",
			Content:   "<div>Updated body</div>",
			Autodraft: true,
		}
		if _, err := client.Messages().CreateDraft(context.Background(), contentOnly); err != nil {
			t.Fatalf("CreateDraft: %v", err)
		}
		if err := client.Messages().UpdateDraft(context.Background(), 601, contentOnly); err != nil {
			t.Fatalf("UpdateDraft: %v", err)
		}
		if _, err := client.Entries().CreateReplyDraftWithOptions(context.Background(), 99, contentOnly); err != nil {
			t.Fatalf("CreateReplyDraftWithOptions: %v", err)
		}
	})

	t.Run("autodraft with explicit empty slice clears recipients and keeps explicit sender", func(t *testing.T) {
		checkExplicit := func(t *testing.T, body map[string]any) {
			t.Helper()
			if body["acting_sender_id"] != float64(4242) {
				t.Errorf("acting_sender_id = %v, want 4242", body["acting_sender_id"])
			}
			entry, _ := body["entry"].(map[string]any)
			addressed, ok := entry["addressed"].(map[string]any)
			if !ok {
				t.Fatalf("expected entry.addressed to be present, got %v", entry["addressed"])
			}
			if len(addressed) != 0 {
				t.Errorf("expected empty entry.addressed {}, got %v", addressed)
			}
		}

		client := newDraftTestClient(t, map[string]draftTestRoute{
			"/messages/601.json": {
				method: "PUT", status: 204, location: "https://app.hey.com/messages/601",
				validate: checkExplicit,
			},
			"/entries/99/replies.json": {
				method: "POST", status: 204, location: "https://app.hey.com/messages/603",
				validate: checkExplicit,
			},
		})

		clearRecipients := DraftContent{
			Subject:        "Clear recipients",
			Content:        "<div>Body</div>",
			To:             []string{},
			ActingSenderID: 4242,
			Autodraft:      true,
		}
		if err := client.Messages().UpdateDraft(context.Background(), 601, clearRecipients); err != nil {
			t.Fatalf("UpdateDraft: %v", err)
		}
		if _, err := client.Entries().CreateReplyDraftWithOptions(context.Background(), 99, clearRecipients); err != nil {
			t.Fatalf("CreateReplyDraftWithOptions: %v", err)
		}
	})
}
