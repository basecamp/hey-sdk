package hey

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

// A HEY-Native User-Agent, as haystack's ApplicationPlatform::HeyNative reads one.
const nativeUserAgent = "HEY-Native/2.0.1 (Email; iOS; build 318) " + DefaultUserAgent

func nativeTestClient(t *testing.T, handler http.HandlerFunc, opts ...ClientOption) (*Client, *recordingHook) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	hooks := &recordingHook{}
	opts = append([]ClientOption{WithMaxRetries(0), WithHooks(hooks)}, opts...)
	return NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, opts...), hooks
}

func wantCode(t *testing.T, err error, code string, status int) {
	t.Helper()
	var sdkError *Error
	if !errors.As(err, &sdkError) || sdkError.Code != code || sdkError.HTTPStatus != status {
		t.Fatalf("error = %#v, want %s (%d)", err, code, status)
	}
}

func TestAccountsService_GetFamilyAsANativeApp(t *testing.T) {
	client, hooks := nativeTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/accounts/7/families.json" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("User-Agent"); got != nativeUserAgent {
			t.Errorf("User-Agent = %q, want the native app's", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"organizer":true,"open_slots":3,"relations":[
			{"kind":"membership","organizer":true,"account_name":"Jo","email_address":"jo@hey.com"},
			{"kind":"invitation","organizer":false,"account_name":null,"email_address":"sam@example.com"}]}`)
	}, WithUserAgent(nativeUserAgent))

	family, err := client.Accounts().GetFamily(context.Background(), 7)
	if err != nil {
		t.Fatalf("get family: %v", err)
	}
	if !family.Organizer || family.OpenSlots != 3 || len(family.Relations) != 2 {
		t.Fatalf("family = %+v", family)
	}
	if family.Relations[1].Kind != "invitation" || family.Relations[1].AccountName != nil {
		t.Errorf("invitation = %+v", family.Relations[1])
	}
	if want := []string{"Accounts.GetAccountFamily"}; !reflect.DeepEqual(hooks.starts, want) {
		t.Errorf("hooks = %v, want %v", hooks.starts, want)
	}
}

// For a native app, an account in no family is a 404 and a refused account a 403 (haystack's
// native_app_json?); neither is sent again.
func TestAccountsService_GetFamilyRefusals(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
	}{{404, CodeNotFound}, {403, CodeForbidden}} {
		var requests atomic.Int32
		client, _ := nativeTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, `{"error":"no"}`)
		}, WithUserAgent(nativeUserAgent))
		_, err := client.Accounts().GetFamily(context.Background(), 7)
		wantCode(t, err, tc.code, tc.status)
		if requests.Load() != 1 {
			t.Errorf("%d: %d requests, want 1", tc.status, requests.Load())
		}
	}
}

func TestIdentityService_GetStorefrontLocation(t *testing.T) {
	client, _ := nativeTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/storefront/users/1000/location.json" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"url":"https://app.hey.com/storefront/trial_upgrade/new?token=x"}`)
	})
	location, err := client.Identity().GetStorefrontLocation(context.Background(), 1000)
	if err != nil || location != "https://app.hey.com/storefront/trial_upgrade/new?token=x" {
		t.Fatalf("location, err = %q, %v", location, err)
	}
}

// A token whose client does not stand in for the person's browser (the macOS app's, the
// CLI's) is HEY's 403, whatever the User-Agent.
func TestIdentityService_GetStorefrontLocationRefusedForATokenThatIsNoBrowser(t *testing.T) {
	client, _ := nativeTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}, WithUserAgent("HEY-Native/2.0.1 (Suite; macOS; build 12)"))
	_, err := client.Identity().GetStorefrontLocation(context.Background(), 1000)
	wantCode(t, err, CodeForbidden, 403)
}

func TestCalendarEventsService_ListForEntryFollowsTheLinkHeader(t *testing.T) {
	client, _ := nativeTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/entries/7/ical_events.json" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "" {
			if got := r.URL.Query().Get("recently_selected_calendar_id"); got != "5" {
				t.Errorf("recently_selected_calendar_id = %q", got)
			}
			w.Header().Set("Link", `<https://app.hey.com/entries/7/ical_events.json?recently_selected_calendar_id=5&page=2>; rel="next"`)
			_, _ = io.WriteString(w, `[{"id":1,"entry_id":7,"method":"REQUEST","invitation":true,"state":"not_on_calendar","summary":"Lunch",
				"starts_at":"2026-12-12T12:00:00Z","ends_at":"2026-12-12T13:00:00Z","all_day":false,
				"organizer":{"email_address":"ann@example.com","name":"Ann"},
				"attendees":[{"email_address":"ann@example.com","name":"Ann","status":"accepted"}],
				"calendars":[{"id":5,"name":"Home","color":"blue","kind":"normal"}],"calendar_id":5}]`)
			return
		}
		_, _ = io.WriteString(w, `[]`)
	})

	first, err := client.CalendarEvents().ListForEntry(context.Background(), 7, 5, "")
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if len(first.IcalEvents) != 1 || first.IcalEvents[0].State != "not_on_calendar" || first.NextPage != "2" {
		t.Fatalf("first page = %+v", first)
	}
	if event := first.IcalEvents[0]; event.Attendees[0].Status != "accepted" || event.Calendars[0].Kind != "normal" {
		t.Errorf("event = %+v", event)
	}
	second, err := client.CalendarEvents().ListForEntry(context.Background(), 7, 5, first.NextPage)
	if err != nil || len(second.IcalEvents) != 0 || second.NextPage != "" {
		t.Fatalf("second page = %+v, %v", second, err)
	}
}

func TestContactsService_NoteTyping(t *testing.T) {
	client, _ := nativeTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/contacts/88/note/typing.json" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := client.Contacts().NoteTyping(context.Background(), 88); err != nil {
		t.Fatalf("note typing: %v", err)
	}
}

// Send again delivers mail, so neither a refusal nor a 503 is sent twice.
func TestEntriesService_SendAgain(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   SentAgain
		code   string
	}{
		{204, SentAgainPressed, ""},
		{422, SentAgainRefused, ""},
		{404, SentAgainNoSuchMessage, ""},
		{503, "", CodeAPI},
	} {
		var requests atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			if r.Method != http.MethodPost || r.URL.Path != "/entries/9/redelivery.json" {
				t.Errorf("request = %s %s", r.Method, r.URL.Path)
			}
			w.WriteHeader(tc.status)
		}))
		var ended []error
		hooks := &sendAgainHooks{onEnd: func(op OperationInfo, err error) {
			if op.Operation != "SendEntryAgain" || op.ResourceID != 9 {
				t.Errorf("%d: operation = %s on %d", tc.status, op.Operation, op.ResourceID)
			}
			ended = append(ended, err)
		}}
		client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithHooks(hooks))
		got, err := client.Entries().SendAgain(context.Background(), 9)
		srv.Close()
		if tc.code == "" {
			if err != nil {
				t.Fatalf("%d: send again: %v", tc.status, err)
			}
			if len(ended) != 1 || ended[0] != nil {
				t.Errorf("%d: hooks heard %v, want one operation ending without error: an answer is no failure", tc.status, ended)
			}
		} else {
			wantCode(t, err, tc.code, tc.status)
		}
		if got != tc.want {
			t.Errorf("%d: answered %q, want %q", tc.status, got, tc.want)
		}
		if requests.Load() != 1 {
			t.Errorf("%d: %d requests, want 1: a press that may have gone through is not pressed again", tc.status, requests.Load())
		}
	}
}

// sendAgainHooks hears how each operation ends.
type sendAgainHooks struct {
	NoopHooks
	onEnd func(OperationInfo, error)
}

func (h *sendAgainHooks) OnOperationEnd(_ context.Context, op OperationInfo, err error, _ time.Duration) {
	h.onEnd(op, err)
}
