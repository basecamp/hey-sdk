package hey

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

const historyContactJSON = `{"id":3,"account_id":1,"updated_at":"2026-12-01T10:00:00Z","name":"Ann","email_address":"ann@example.com","avatar_url":"https://app.hey.com/avatar/3","initials":"A","avatar_background_color":"#fff","contactable_type":"User"}`

func TestBoxesService_GlanceReadsAndRecords(t *testing.T) {
	var seen []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"last_glanced_at":null,"description":"New since you last visited"}`))
	})

	glance, err := client.Boxes().GetGlance(context.Background(), 12)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if glance.LastGlancedAt != nil || glance.Description != "New since you last visited" {
		t.Errorf("expected no glance yet and the line's words, got %+v", glance)
	}
	if err := client.Boxes().RecordGlance(context.Background(), 12); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Join(seen, ",") != "GET /boxes/12/glance.json,POST /boxes/12/glance.json" {
		t.Errorf("unexpected requests: %v", seen)
	}
}

func TestBoxesService_GlanceOnABoxWithoutGlancesIsNotFound(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	_, err := client.Boxes().GetGlance(context.Background(), 11)
	if apiErr := AsError(err); apiErr == nil || apiErr.Code != CodeNotFound {
		t.Errorf("expected not_found, got %v", err)
	}
}

func TestContactsService_AttendableReadsTheRows(t *testing.T) {
	var query string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Path + "?" + r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[["ann@example.com","Ann"],["bo@example.com","bo@example.com"],["only"],["","Nobody"]]`))
	})

	got, err := client.Contacts().Attendable(context.Background(), true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []AttendableContact{{"ann@example.com", "Ann"}, {"bo@example.com", "bo@example.com"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("expected %v, got %v", want, got)
	}
	if query != "/calendar/autocompletable/attendable_contacts.json?include_self=true" {
		t.Errorf("unexpected request: %s", query)
	}
}

func TestContactsService_ListAttachmentsPagesByTheLinkHeader(t *testing.T) {
	var paths []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "" && strings.HasPrefix(r.URL.Path, "/contacts/") {
			w.Header().Set("Link", `<https://app.hey.com/contacts/3/attachments.json?page=2>; rel="next"`)
		}
		_, _ = w.Write([]byte(`[{"id":501,"filename":"plan.pdf","content_type":null,"byte_size":null,"url":"https://app.hey.com/uploads/77/plan.pdf","created_at":"2026-12-01T10:00:00Z","entry_id":9,"topic_id":null,"subject":null,"creator":` + historyContactJSON + `}]`))
	})

	first, err := client.Contacts().ListAttachments(context.Background(), 3, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(first.Attachments) != 1 || first.Attachments[0].Filename != "plan.pdf" || first.NextPage != "2" {
		t.Errorf("unexpected first page: %+v", first)
	}
	if first.Attachments[0].TopicId != nil || first.Attachments[0].Creator == nil {
		t.Errorf("expected no thread and a sender, got %+v", first.Attachments[0])
	}
	second, err := client.Contacts().ListAttachments(context.Background(), 3, first.NextPage)
	if err != nil || second.NextPage != "" {
		t.Fatalf("expected the last page, got %+v, %v", second, err)
	}
	if _, err := client.Contacts().ListDomainAttachments(context.Background(), 6, ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "/contacts/3/attachments.json?,/contacts/3/attachments.json?page=2,/domains/6/attachments.json?"
	if strings.Join(paths, ",") != want {
		t.Errorf("expected %s, got %v", want, paths)
	}
}

func TestContactsService_ListEmailsFromAndTo(t *testing.T) {
	var paths []string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":9,"created_at":"2026-12-01T10:00:00Z","updated_at":"2026-12-01T10:00:00Z","creator":` + historyContactJSON + `,"alternative_sender_name":"Ann","summary":"See you then","kind":"message","app_url":"https://app.hey.com/topics/4/entries/9","topic_id":4,"subject":"Plans","addressed":{"directly":[` + historyContactJSON + `],"copied":[],"blindcopied":[]}}]`))
	})

	from, err := client.Contacts().ListEmailsFrom(context.Background(), 3, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(from.Entries) != 1 || from.Entries[0].Subject != "Plans" || len(from.Entries[0].Addressed.Directly) != 1 {
		t.Errorf("unexpected entries: %+v", from.Entries)
	}
	if _, err := client.Contacts().ListEmailsTo(context.Background(), 3, "2"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Join(paths, ",") != "/contacts/3/every_from.json?,/contacts/3/every_to.json?page=2" {
		t.Errorf("unexpected requests: %v", paths)
	}
}

// Each of the three calendar writes answers with a redirect, which is the answer: the import to
// the calendar's weeks, a reply and a sync to the calendar file's page.
func TestCalendarFileWritesTakeTheRedirectAsTheAnswer(t *testing.T) {
	for _, tc := range []struct {
		name, location, path, query string
		call                        func(*Client) error
		body                        func(t *testing.T, body map[string]any)
	}{
		{
			name: "import", location: "/calendar/weeks", path: "/calendar/ical/file_uploads.json",
			call: func(c *Client) error { return c.Calendars().ImportIcalFile(context.Background(), "signed-id", 5) },
			body: func(t *testing.T, body map[string]any) {
				upload, _ := body["calendar_ical_upload_file"].(map[string]any)
				if upload["ical_file"] != "signed-id" || upload["destination_calendar_id"] != float64(5) {
					t.Errorf("expected the file under calendar_ical_upload_file, got %v", body)
				}
			},
		},
		{
			name: "reply", location: "https://app.hey.com/entries/7/ical_events/31", path: "/entries/7/ical_events/31/outbound_replies.json",
			call: func(c *Client) error {
				return c.CalendarEvents().ReplyToEntryIcalEvent(context.Background(), 7, 31,
					generated.EntryIcalEventReply{Status: "accepted", SenderEmailAddress: "jo@example.com", CalendarId: 5})
			},
			body: func(t *testing.T, body map[string]any) {
				reply, _ := body["calendar_event_outbound_reply"].(map[string]any)
				if reply["status"] != "accepted" || reply["sender_email_address"] != "jo@example.com" || reply["calendar_id"] != float64(5) {
					t.Errorf("expected the reply under calendar_event_outbound_reply, got %v", body)
				}
			},
		},
		{
			name: "sync", location: "/entries/7/ical_events/31", path: "/entries/7/ical_events/31/sync.json", query: "calendar_id=5",
			call: func(c *Client) error { return c.CalendarEvents().SyncEntryIcalEvent(context.Background(), 7, 31, 5) },
		},
		{
			name: "sync without a calendar", location: "/entries/7/ical_events/31", path: "/entries/7/ical_events/31/sync.json",
			call: func(c *Client) error { return c.CalendarEvents().SyncEntryIcalEvent(context.Background(), 7, 31, 0) },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var method, path, query string
			client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				method, path, query = r.Method, r.URL.Path, r.URL.RawQuery
				if tc.body != nil {
					tc.body(t, requestBody(t, r))
				}
				w.Header().Set("Location", tc.location)
				w.WriteHeader(http.StatusFound)
			})
			if err := tc.call(client); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if method != http.MethodPost || path != tc.path || query != tc.query {
				t.Errorf("expected POST %s?%s, got %s %s?%s", tc.path, tc.query, method, path, query)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("expected the redirect to be the answer, not followed: %d requests", got)
			}
		})
	}
}

func TestCalendarFileWritesTellTheAnswerFromARedirectThatIsNot(t *testing.T) {
	calls := map[string]func(*Client) error{
		"import": func(c *Client) error { return c.Calendars().ImportIcalFile(context.Background(), "signed-id", 5) },
		"reply": func(c *Client) error {
			return c.CalendarEvents().ReplyToEntryIcalEvent(context.Background(), 7, 31,
				generated.EntryIcalEventReply{Status: "declined", SenderEmailAddress: "jo@example.com"})
		},
		"sync": func(c *Client) error { return c.CalendarEvents().SyncEntryIcalEvent(context.Background(), 7, 31, 0) },
	}
	for name, call := range calls {
		for _, tc := range []struct{ location, says string }{
			{"/accounts/5/family_reactivations/new", "family organizer"},
			{"/entries/8/ical_events/31", "is known to be"},
			{"/calendar/weeks/2026-12-07", "is known to be"},
		} {
			t.Run(name+" "+tc.location, func(t *testing.T) {
				client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Location", tc.location)
					w.Header().Set("X-Request-Id", "req-1")
					w.WriteHeader(http.StatusSeeOther)
				})
				err := call(client)
				apiErr := AsError(err)
				if apiErr == nil || apiErr.Code != CodeAPI || apiErr.HTTPStatus != http.StatusSeeOther || apiErr.Retryable {
					t.Fatalf("expected a non-retryable API error with the 303's status, got %v", err)
				}
				if apiErr.RequestID != "req-1" || !strings.Contains(apiErr.Message, tc.says) {
					t.Errorf("expected the request id and a message saying %q, got %+v", tc.says, apiErr)
				}
				if got := requests.Load(); got != 1 {
					t.Errorf("expected one request, got %d", got)
				}
			})
		}
	}
}

func TestCalendarEventsService_ReplyToEntryIcalEventIsNotSentAgain(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusUnprocessableEntity, http.StatusNotFound} {
		client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"no"}`))
		})
		err := client.CalendarEvents().ReplyToEntryIcalEvent(context.Background(), 7, 31,
			generated.EntryIcalEventReply{Status: "accepted", SenderEmailAddress: "jo@example.com"})
		if apiErr := AsError(err); apiErr == nil || apiErr.HTTPStatus != status {
			t.Errorf("expected HTTP %d to surface, got %v", status, err)
		}
		if got := requests.Load(); got != 1 {
			t.Errorf("%d: expected one request, got %d", status, got)
		}
	}
}

func TestIcalFileImportedAndEntryIcalEventAnswered(t *testing.T) {
	for location, want := range map[string]bool{
		"/calendar/weeks": true, "https://app.hey.com/calendar/weeks/": true,
		"/calendar/weeks/2026-12-07": false, "/calendar": false, "": false,
	} {
		if got := IcalFileImported(location); got != want {
			t.Errorf("IcalFileImported(%q) = %v, want %v", location, got, want)
		}
	}
	for location, want := range map[string]bool{
		"/entries/7/ical_events/31": true, "https://app.hey.com/entries/7/ical_events/31": true,
		"/entries/8/ical_events/31": false, "/entries/7/ical_events/32": false,
		"/entries/7/ical_events/31/edit": false, "/entries/7/ical_events": false, "": false,
	} {
		if got := EntryIcalEventAnswered(location, 7, 31); got != want {
			t.Errorf("EntryIcalEventAnswered(%q) = %v, want %v", location, got, want)
		}
	}
}
