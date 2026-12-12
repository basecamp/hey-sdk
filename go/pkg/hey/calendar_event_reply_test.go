package hey

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

var declined = generated.CalendarEventReply{Status: "declined", SenderEmailAddress: "jason@example.com"}

// HEY answers an RSVP with a redirect to the event, or to the calendar when a decline deleted
// it. The redirect is the answer: following it to an event a decline deleted would read a 404
// for a reply that went out.
func TestCalendarEventsService_ReplyTakesTheRedirectAsTheAnswer(t *testing.T) {
	for _, tc := range []struct {
		name, location string
		status         int
		deleted        bool
	}{
		{"the event", "/calendar/events/91", http.StatusFound, false},
		{"the event, absolute", "https://app.hey.com/calendar/events/91", http.StatusSeeOther, false},
		{"the calendar, the event deleted", "https://app.hey.com/calendar/events", http.StatusFound, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var method, path string
			var reply map[string]any
			client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				method, path = r.Method, r.URL.Path
				reply, _ = requestBody(t, r)["calendar_event_outbound_reply"].(map[string]any)
				w.Header().Set("Location", tc.location)
				w.WriteHeader(tc.status)
			})

			deleted, err := client.CalendarEvents().Reply(context.Background(), 91, declined)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if deleted != tc.deleted {
				t.Errorf("expected eventDeleted %v, got %v", tc.deleted, deleted)
			}
			if method != http.MethodPost || path != "/calendar/events/91/outbound_replies.json" {
				t.Errorf("expected POST /calendar/events/91/outbound_replies.json, got %s %s", method, path)
			}
			if reply["status"] != "declined" || reply["sender_email_address"] != "jason@example.com" {
				t.Errorf("expected the reply under calendar_event_outbound_reply, got %v", reply)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("expected the redirect to be the answer, not followed: %d requests", got)
			}
		})
	}
}

func TestCalendarEventsService_ReplyTellsAReplyFromARedirectThatIsNot(t *testing.T) {
	for _, tc := range []struct {
		name, location, says string
	}{
		{"an account waiting on its family organizer", "/accounts/5/family_reactivations/new", "family organizer"},
		{"another event", "/calendar/events/92", "neither the event nor the calendar"},
		{"the event's edit page", "/calendar/events/91/edit", "neither the event nor the calendar"},
		{"anywhere else", "/somewhere/else", "neither the event nor the calendar"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", tc.location)
				w.Header().Set("X-Request-Id", "req-1")
				w.WriteHeader(http.StatusSeeOther)
			})
			_, err := client.CalendarEvents().Reply(context.Background(), 91, declined)
			if err == nil {
				t.Fatal("expected an error: no reply was made")
			}
			apiErr := AsError(err)
			if apiErr.Code != CodeAPI || apiErr.HTTPStatus != http.StatusSeeOther || apiErr.Retryable {
				t.Errorf("expected a non-retryable API error with the 303's status, got %+v", apiErr)
			}
			if apiErr.RequestID != "req-1" {
				t.Errorf("expected the request id, got %q", apiErr.RequestID)
			}
			if !strings.Contains(apiErr.Message, tc.says) {
				t.Errorf("expected the message to say %q, got %q", tc.says, apiErr.Message)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("expected the redirect not to be followed or resent, got %d requests", got)
			}
		})
	}
}

func TestCalendarEventsService_ReplySurfacesARefusal(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		code   string
	}{
		{http.StatusForbidden, `{"error":"insufficient_scope","error_description":"The access token's scope does not cover this request.","scope":"send read"}`, CodeForbidden},
		{http.StatusNotFound, `{"error":"Not Found"}`, CodeNotFound},
		{http.StatusUnprocessableEntity, `{"errors":["Status is not included in the list"]}`, CodeValidation},
		{http.StatusServiceUnavailable, ``, CodeAPI},
	} {
		client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		})

		_, err := client.CalendarEvents().Reply(context.Background(), 91, declined)
		if err == nil {
			t.Fatalf("expected HTTP %d to surface", tc.status)
		}
		if apiErr := AsError(err); apiErr.HTTPStatus != tc.status || (tc.code != CodeAPI && apiErr.Code != tc.code) {
			t.Errorf("expected status %d (%s) on the error, got %+v", tc.status, tc.code, apiErr)
		}
		// The reply mails the organizer, so not even a 503 is sent again.
		if got := requests.Load(); got != 1 {
			t.Errorf("%d: expected one request, got %d", tc.status, got)
		}
	}
}

func TestCalendarEventReplied(t *testing.T) {
	for _, tc := range []struct {
		location    string
		deleted, ok bool
	}{
		{"/calendar/events/91", false, true},
		{"https://app.hey.com/calendar/events/91", false, true},
		{"/calendar/events", true, true},
		{"/calendar/events/", true, true},
		{"/calendar/events/92", false, false},
		{"/calendar/events/91/edit", false, false},
		{"/calendar", false, false},
		{"/accounts/5/family_reactivations/new", false, false},
		{"", false, false},
	} {
		deleted, ok := CalendarEventReplied(tc.location, 91)
		if deleted != tc.deleted || ok != tc.ok {
			t.Errorf("%q: expected (%v, %v), got (%v, %v)", tc.location, tc.deleted, tc.ok, deleted, ok)
		}
	}
}
