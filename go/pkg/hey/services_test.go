package hey

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// newServiceTestClient creates a Client pointing at a test server that
// routes based on URL path and returns appropriate JSON responses.
func newServiceTestClient(t *testing.T, routes map[string]string, methods ...string) *Client { //nolint:unparam // methods intentionally variadic for non-GET service tests
	t.Helper()
	wantMethod := "GET"
	if len(methods) > 0 {
		wantMethod = methods[0]
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != wantMethod {
			t.Errorf("expected %s, got %s", wantMethod, r.Method)
		}
		path := r.URL.Path
		for pattern, body := range routes {
			if pathMatch(pattern, path) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(200)
				w.Write([]byte(body))
				return
			}
		}
		w.WriteHeader(404)
		w.Write([]byte(`{"error":"not found: ` + path + `"}`))
	}))
	t.Cleanup(server.Close)

	cfg := &Config{BaseURL: server.URL}
	return NewClient(cfg, &StaticTokenProvider{Token: "test-token"},
		WithMaxRetries(0),
		WithBaseDelay(1*time.Millisecond),
		WithMaxJitter(1*time.Millisecond),
	)
}

func pathMatch(pattern, path string) bool {
	// Simple matching: pattern segments containing %s match any single segment
	pp := strings.Split(pattern, "/")
	sp := strings.Split(path, "/")
	if len(pp) != len(sp) {
		return false
	}
	for i, seg := range pp {
		if strings.Contains(seg, "%s") {
			continue
		}
		if seg != sp[i] {
			return false
		}
	}
	return true
}

// identityJSON is used by mutation tests that need DefaultSenderID to resolve.
const identityJSON = `{"email_address":"user@hey.com","id":1,"senders":[{"id":42,"default":true}],"primary_contact":{"id":42}}`

// newMutationTestClientWithValidation creates a test client that validates request bodies.
func newMutationTestClientWithValidation(t *testing.T, wantMethod, wantPath string, validateBody func(t *testing.T, body map[string]any), responseJSON string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/identity.json" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(200)
			w.Write([]byte(identityJSON))
			return
		}
		if r.Method != wantMethod {
			t.Errorf("expected %s, got %s", wantMethod, r.Method)
		}
		if !pathMatch(wantPath, path) {
			t.Errorf("expected path matching %s, got %s", wantPath, path)
		}
		if validateBody != nil {
			data, _ := io.ReadAll(r.Body)
			var body map[string]any
			if err := json.Unmarshal(data, &body); err != nil {
				t.Fatalf("failed to parse request body: %v", err)
			}
			validateBody(t, body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(responseJSON))
	}))
	t.Cleanup(server.Close)

	cfg := &Config{BaseURL: server.URL}
	return NewClient(cfg, &StaticTokenProvider{Token: "test-token"},
		WithMaxRetries(0),
		WithBaseDelay(1*time.Millisecond),
		WithMaxJitter(1*time.Millisecond),
	)
}

// newFormTestClient creates a Client pointing at a test server that validates
// form-encoded requests and returns redirect responses.
func newFormTestClient(t *testing.T, wantMethod, wantPath string, validateForm func(t *testing.T, values url.Values), redirectLocation string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/identity.json" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(200)
			w.Write([]byte(identityJSON))
			return
		}
		if r.Method != wantMethod {
			t.Errorf("expected %s, got %s", wantMethod, r.Method)
		}
		if !pathMatch(wantPath, path) {
			t.Errorf("expected path matching %s, got %s", wantPath, path)
		}
		if validateForm != nil {
			if err := r.ParseForm(); err != nil {
				t.Fatalf("failed to parse form: %v", err)
			}
			validateForm(t, r.PostForm)
		}
		if redirectLocation != "" {
			w.Header().Set("Location", redirectLocation)
			w.WriteHeader(302)
		} else {
			w.WriteHeader(200)
		}
	}))
	t.Cleanup(server.Close)

	cfg := &Config{BaseURL: server.URL}
	return NewClient(cfg, &StaticTokenProvider{Token: "test-token"},
		WithMaxRetries(0),
		WithBaseDelay(1*time.Millisecond),
		WithMaxJitter(1*time.Millisecond),
	)
}

// newFormJSONTestClient creates a Client pointing at a test server that validates
// form-encoded requests and answers the written resource, the way the .json write
// endpoints do.
func newFormJSONTestClient(t *testing.T, wantMethod, wantPath string, validateForm func(t *testing.T, values url.Values), status int, responseJSON string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/identity.json" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(200)
			w.Write([]byte(identityJSON))
			return
		}
		if r.Method != wantMethod {
			t.Errorf("expected %s, got %s", wantMethod, r.Method)
		}
		if !pathMatch(wantPath, path) {
			t.Errorf("expected path matching %s, got %s", wantPath, path)
		}
		if validateForm != nil {
			if err := r.ParseForm(); err != nil {
				t.Fatalf("failed to parse form: %v", err)
			}
			validateForm(t, r.PostForm)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		w.Write([]byte(responseJSON))
	}))
	t.Cleanup(server.Close)

	cfg := &Config{BaseURL: server.URL}
	return NewClient(cfg, &StaticTokenProvider{Token: "test-token"},
		WithMaxRetries(0),
		WithBaseDelay(1*time.Millisecond),
		WithMaxJitter(1*time.Millisecond),
	)
}

// --- Identity ---

func TestIdentityService_GetIdentity(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/identity.json": `{"email_address":"user@example.com","id":1}`,
	})

	result, err := client.Identity().GetIdentity(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestIdentityService_GetNavigation(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/my/navigation.json": `{"accounts":[],"identity":{}}`,
	})

	result, err := client.Identity().GetNavigation(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestIdentityService_UpdateFirstWeekDay(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "PUT", "/calendar/identity/first_week_day.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			preference, _ := body["identity_preference"].(map[string]any)
			if preference["first_week_day"] != "monday" {
				t.Errorf("expected monday, got %v", preference["first_week_day"])
			}
		}, `{"first_week_day":1}`)

	stored, err := client.Identity().UpdateFirstWeekDay(context.Background(), time.Monday)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stored != time.Monday {
		t.Errorf("stored day = %v, want Monday", stored)
	}
}

func TestIdentityService_UpdateTimeFormat(t *testing.T) {
	twentyFour := newMutationTestClientWithValidation(t, "PUT", "/identity/time_format.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			if body["twenty_four_hour_time_format"] != true {
				t.Errorf("expected true, got %v", body["twenty_four_hour_time_format"])
			}
		}, `{"time_format":"twenty_four_hour"}`)

	stored, err := twentyFour.Identity().UpdateTimeFormat(context.Background(), TimeFormatTwentyFourHour)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stored != TimeFormatTwentyFourHour {
		t.Errorf("stored format = %v, want twenty_four_hour", stored)
	}

	twelve := newMutationTestClientWithValidation(t, "PUT", "/identity/time_format.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			if body["twenty_four_hour_time_format"] != false {
				t.Errorf("expected false, got %v", body["twenty_four_hour_time_format"])
			}
		}, `{"time_format":"twelve_hour"}`)

	stored, err = twelve.Identity().UpdateTimeFormat(context.Background(), TimeFormatTwelveHour)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stored != TimeFormatTwelveHour {
		t.Errorf("stored format = %v, want twelve_hour", stored)
	}
}

func TestIdentityService_UpdateUndoSend(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		client := newMutationTestClientWithValidation(t, "PUT", "/identity/undo_send.json",
			func(t *testing.T, body map[string]any) {
				t.Helper()
				if !reflect.DeepEqual(body, map[string]any{"undo_send_enabled": enabled}) {
					t.Errorf("body = %#v, want undo_send_enabled %v", body, enabled)
				}
			}, "")

		if err := client.Identity().UpdateUndoSend(context.Background(), enabled); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func TestIdentityService_JoinAndLeaveSpamCorps(t *testing.T) {
	joiner := newRequestTestClient(t, "POST", "/my/spam_spotter.json", nil, 204, "")
	if err := joiner.Identity().JoinSpamCorps(context.Background()); err != nil {
		t.Fatalf("unexpected error joining: %v", err)
	}
	leaver := newRequestTestClient(t, "DELETE", "/my/spam_spotter.json", nil, 204, "")
	if err := leaver.Identity().LeaveSpamCorps(context.Background()); err != nil {
		t.Fatalf("unexpected error leaving: %v", err)
	}
}

func TestIdentityService_GetSaysWhetherYoureInTheSpamCorps(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/identity.json": `{"id":1,"name":"David","spam_spotter":true}`,
	})
	identity, err := client.Identity().GetIdentity(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !identity.SpamSpotter {
		t.Errorf("SpamSpotter = false, want true")
	}
}

func TestIdentityService_UpdateDefaultSender(t *testing.T) {
	contactID := int64(42)
	chosen := newMutationTestClientWithValidation(t, "PUT", "/identity/default_sender.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			want := map[string]any{"identity_default_sender": map[string]any{"contact_id": float64(42)}}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %#v, want %#v", body, want)
			}
		}, "")

	if err := chosen.Identity().UpdateDefaultSender(context.Background(), &contactID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	lastUsed := newMutationTestClientWithValidation(t, "PUT", "/identity/default_sender.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			want := map[string]any{"identity_default_sender": map[string]any{"contact_id": nil}}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %#v, want an explicit null contact_id", body)
			}
		}, "")

	if err := lastUsed.Identity().UpdateDefaultSender(context.Background(), nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestIdentityService_UpdateAutoTimeZone(t *testing.T) {
	withZone := newMutationTestClientWithValidation(t, "PUT", "/identity/auto_time_zone.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			want := map[string]any{"auto_time_zone_enabled": false, "time_zone": "Europe/Zagreb"}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %#v, want %#v", body, want)
			}
		}, "")

	if err := withZone.Identity().UpdateAutoTimeZone(context.Background(), false, "Europe/Zagreb"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	keepZone := newMutationTestClientWithValidation(t, "PUT", "/identity/auto_time_zone.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			if !reflect.DeepEqual(body, map[string]any{"auto_time_zone_enabled": true}) {
				t.Errorf("body = %#v, want auto_time_zone_enabled alone", body)
			}
		}, "")

	if err := keepZone.Identity().UpdateAutoTimeZone(context.Background(), true, ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestIdentityService_UpdateAutoTimeZone_UnknownZone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		w.Write([]byte(`{"error":"unknown time_zone"}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	err := client.Identity().UpdateAutoTimeZone(context.Background(), true, "Mars/Olympus_Mons")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.HTTPStatus != http.StatusUnprocessableEntity {
		t.Fatalf("err = %v, want a 422", err)
	}
}

func TestIdentityService_GetIdentity_Error(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{})
	_, err := client.Identity().GetIdentity(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
}

// --- Boxes ---

func TestBoxesService_List(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/boxes.json": `[{"id":1,"kind":"imbox","name":"Imbox"}]`,
	})

	result, err := client.Boxes().List(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestBoxesService_Get(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/boxes/%s": `{"id":1,"kind":"imbox","name":"Imbox","postings":[]}`,
	})

	result, err := client.Boxes().Get(context.Background(), 1, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestBoxesService_GetImbox(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/imbox.json": `{"id":1,"kind":"imbox","name":"Imbox","postings":[]}`,
	})

	result, err := client.Boxes().GetImbox(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestBoxesService_GetFeedbox(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/feedbox.json": `{"id":2,"kind":"feedbox","name":"The Feed","postings":[]}`,
	})

	result, err := client.Boxes().GetFeedbox(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestBoxesService_GetTrailbox(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/paper_trail.json": `{"id":3,"kind":"trailbox","name":"Paper Trail","postings":[]}`,
	})

	result, err := client.Boxes().GetTrailbox(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestBoxesService_GetAsidebox(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/set_aside.json": `{"id":4,"kind":"asidebox","name":"Set Aside","postings":[]}`,
	})

	result, err := client.Boxes().GetAsidebox(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestBoxesService_GetLaterbox(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/reply_later.json": `{"id":5,"kind":"laterbox","name":"Reply Later","postings":[]}`,
	})

	result, err := client.Boxes().GetLaterbox(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestBoxesService_GetBubblebox(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/bubble_up.json": `{"id":6,"kind":"bubblebox","name":"Bubbled Up","postings":[]}`,
	})

	result, err := client.Boxes().GetBubblebox(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestBoxesService_List_Error(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{})
	// All paths will 404 since we provide no routes, verifying error propagation
	_, err := client.Boxes().List(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
}

// --- Topics ---

func TestTopicsService_Get(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/topics/%s": `{"id":42,"subject":"Hello","screened_in":true}`,
	})

	result, err := client.Topics().Get(context.Background(), 42)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if !result.ScreenedIn {
		t.Error("ScreenedIn = false, want the true HEY sent")
	}
}

func TestTopicsService_GetEntries(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/topics/%s/entries.json": `[{"id":1}]`,
	})

	result, err := client.Topics().GetEntries(context.Background(), 42, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestTopicsService_GetSent(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/topics/sent.json": `{"title":"Sent","topics":[{"id":1,"latest_entry":{"id":2,"active_at":"2026-09-19T14:30:00Z","addressed":{"directly":[{"id":3,"email_address":"sarah@example.com"}],"copied":[{"id":4,"email_address":"jamal@example.com"}],"blindcopied":[{"id":5,"email_address":"pat@example.com"}]}}}]}`,
	})

	result, err := client.Topics().GetSent(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if got := result.Topics[0].LatestEntry.ActiveAt.Format(time.RFC3339); got != "2026-09-19T14:30:00Z" {
		t.Fatalf("active time = %q, want 2026-09-19T14:30:00Z", got)
	}
	if got := result.Topics[0].LatestEntry.Addressed.Directly[0].EmailAddress; got != "sarah@example.com" {
		t.Fatalf("direct recipient = %q, want sarah@example.com", got)
	}
	if got := result.Topics[0].LatestEntry.Addressed.Copied[0].EmailAddress; got != "jamal@example.com" {
		t.Fatalf("copied recipient = %q, want jamal@example.com", got)
	}
	if got := result.Topics[0].LatestEntry.Addressed.Blindcopied[0].EmailAddress; got != "pat@example.com" {
		t.Fatalf("blind-copied recipient = %q, want pat@example.com", got)
	}
}

func TestTopicsService_GetSentPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("page"); got != "2" {
			t.Errorf("page = %q, want 2", got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Link", `</topics/sent.json?page=3>; rel="next"`)
		fmt.Fprint(w, `{"title":"Sent","topics":[{"id":1}]}`)
	}))
	t.Cleanup(server.Close)

	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))
	page, err := client.Topics().GetSentPage(context.Background(), "2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(page.Topics) != 1 || page.Topics[0].Id != 1 {
		t.Fatalf("topics = %#v, want topic 1", page.Topics)
	}
	if page.NextPage != "3" {
		t.Fatalf("next page = %q, want 3", page.NextPage)
	}
}

func TestTopicsService_GetSpam(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/topics/spam.json": `{"title":"Spam","topics":[{"id":1}]}`,
	})

	result, err := client.Topics().GetSpam(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestTopicsService_GetNettingsPage(t *testing.T) {
	var afters []string
	client := newRequestTestClient(t, "GET", "/topics/nettings.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		afters = append(afters, r.URL.Query().Get("after"))
	}, 200, `{"nettings":[{"account_id":7,"topic":{"id":501,"name":"Hello","active_at":"2026-12-03T10:00:00Z"},`+
		`"entry":{"id":9001,"subject":"Hello","summary":"Is anyone there?"},`+
		`"sender":{"id":77,"name":"Grace Hopper","email_address":"grace@example.com"},"recipient":"sales@example.com"}],"next":"cursor-2"}`)

	first, err := client.Topics().GetNettingsPage(context.Background(), "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(first.Nettings) != 1 || first.NextPage != "cursor-2" {
		t.Fatalf("first page = %+v", first)
	}
	caught := first.Nettings[0]
	if caught.AccountId != 7 || caught.Topic.Id != 501 || caught.Entry.Summary != "Is anyone there?" ||
		caught.Sender.EmailAddress != "grace@example.com" || caught.Recipient != "sales@example.com" {
		t.Errorf("netting = %+v", caught)
	}

	if _, err := client.Topics().GetNettingsPage(context.Background(), "cursor-2"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Join(afters, ",") != ",cursor-2" {
		t.Errorf("after params = %q", afters)
	}
}

func TestTopicsService_GetNettingsPageEndsOnANullNext(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/topics/nettings.json": `{"nettings":[],"next":null}`,
	})

	page, err := client.Topics().GetNettingsPage(context.Background(), "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if page.NextPage != "" || len(page.Nettings) != 0 || page.Nettings == nil {
		t.Errorf("page = %+v", page)
	}
}

func TestTopicsService_GetTrash(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/topics/trash.json": `{"title":"Trash","topics":[{"id":1}]}`,
	})

	result, err := client.Topics().GetTrash(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestTopicsService_GetEverything(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/topics/everything.json": `{"title":"Everything","topics":[{"id":1}]}`,
	})

	result, err := client.Topics().GetEverything(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestTopicsService_TopicListPages(t *testing.T) {
	views := []struct {
		name string
		path string
		read func(*Client, context.Context, string) (*TopicListPage, error)
	}{
		{"Spam", "/topics/spam.json", func(c *Client, ctx context.Context, p string) (*TopicListPage, error) {
			return c.Topics().GetSpamPage(ctx, p)
		}},
		{"Trash", "/topics/trash.json", func(c *Client, ctx context.Context, p string) (*TopicListPage, error) {
			return c.Topics().GetTrashPage(ctx, p)
		}},
		{"Everything", "/topics/everything.json", func(c *Client, ctx context.Context, p string) (*TopicListPage, error) {
			return c.Topics().GetEverythingPage(ctx, p)
		}},
		{"Screened Out", "/contacts/denied.json", func(c *Client, ctx context.Context, p string) (*TopicListPage, error) {
			return c.Contacts().GetScreenedOutPage(ctx, p)
		}},
	}
	for _, view := range views {
		t.Run(view.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != view.path {
					t.Errorf("path = %q, want %q", r.URL.Path, view.path)
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Total-Count", "47")
				switch page := r.URL.Query().Get("page"); page {
				case "":
					w.Header().Set("Link", `<`+view.path+`?page=2%3Aafter-981>; rel="next"`)
					fmt.Fprintf(w, `{"title":%q,"description":"Quarterly planning threads","topics":[{"id":981,"name":"Quarterly planning"}]}`, view.name)
				case "2:after-981":
					fmt.Fprintf(w, `{"title":%q,"topics":[]}`, view.name)
				default:
					t.Errorf("page = %q, want the first page or 2:after-981", page)
				}
			}))
			t.Cleanup(server.Close)
			client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))

			first, err := view.read(client, context.Background(), "")
			if err != nil {
				t.Fatalf("first page: %v", err)
			}
			if first.Title != view.name || first.Description != "Quarterly planning threads" {
				t.Errorf("title, description = %q, %q", first.Title, first.Description)
			}
			if len(first.Topics) != 1 || first.Topics[0].Id != 981 {
				t.Errorf("topics = %#v, want topic 981", first.Topics)
			}
			if first.NextPage != "2:after-981" {
				t.Errorf("next page = %q, want 2:after-981", first.NextPage)
			}
			if first.TotalCount != 47 {
				t.Errorf("total count = %d, want 47", first.TotalCount)
			}

			last, err := view.read(client, context.Background(), first.NextPage)
			if err != nil {
				t.Fatalf("last page: %v", err)
			}
			if last.NextPage != "" {
				t.Errorf("last page's next page = %q, want none", last.NextPage)
			}
			if last.Topics == nil || len(last.Topics) != 0 {
				t.Errorf("last page's topics = %#v, want an empty list", last.Topics)
			}
		})
	}
}

func TestTopicsService_TopicListPageErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":"unauthorized"}`)
	}))
	t.Cleanup(server.Close)
	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))

	for name, read := range map[string]func(context.Context, string) (*TopicListPage, error){
		"Spam":         client.Topics().GetSpamPage,
		"Trash":        client.Topics().GetTrashPage,
		"Everything":   client.Topics().GetEverythingPage,
		"Screened Out": client.Contacts().GetScreenedOutPage,
	} {
		page, err := read(context.Background(), "")
		if err == nil {
			t.Errorf("%s: expected an error, got page %#v", name, page)
		}
		if page != nil {
			t.Errorf("%s: page = %#v, want nil with the error", name, page)
		}
	}
}

// --- Messages ---

func TestMessagesService_Get(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/messages/%s": `{"id":1,"subject":"Test","topic_id":321,"screened_in":true,"content":"<p>Hi</p>","display_content":"<style>p{color:red}</style><p>Hi</p>"}`,
	})

	result, err := client.Messages().Get(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.TopicId != 321 || !result.ScreenedIn {
		t.Errorf("TopicId, ScreenedIn = %d, %v; want the 321, true HEY sent", result.TopicId, result.ScreenedIn)
	}
	if result.Content != "<p>Hi</p>" || result.DisplayContent != "<style>p{color:red}</style><p>Hi</p>" {
		t.Errorf("Content, DisplayContent = %q, %q; want the editing and display bodies HEY sent", result.Content, result.DisplayContent)
	}
}

func TestMessagesService_Create(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "POST", "/messages.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			if got := body["acting_sender_id"]; got != float64(42) {
				t.Errorf("acting_sender_id = %v, want the account default 42", got)
			}
			msg, ok := body["message"].(map[string]any)
			if !ok {
				t.Fatal("missing message wrapper")
			}
			if msg["subject"] != "Test" {
				t.Errorf("expected subject 'Test', got %v", msg["subject"])
			}
			if msg["content"] != "Hello" {
				t.Errorf("expected content 'Hello', got %v", msg["content"])
			}
			entry, ok := body["entry"].(map[string]any)
			if !ok {
				t.Fatal("missing entry wrapper")
			}
			addressed, ok := entry["addressed"].(map[string]any)
			if !ok {
				t.Fatal("missing addressed in entry")
			}
			directly, ok := addressed["directly"].([]any)
			if !ok || len(directly) != 1 || directly[0] != "test@example.com" {
				t.Errorf("expected directly ['test@example.com'], got %v", addressed["directly"])
			}
			copied, ok := addressed["copied"].([]any)
			if !ok || len(copied) != 1 || copied[0] != "cc@example.com" {
				t.Errorf("expected copied ['cc@example.com'], got %v", addressed["copied"])
			}
			if _, ok := addressed["blindcopied"]; ok {
				t.Error("expected no blindcopied key for empty bcc")
			}
		},
		`{"notice":"sent"}`,
	)

	_, err := client.Messages().Create(context.Background(), "Test", "Hello", []string{"test@example.com"}, []string{"cc@example.com"}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMessagesService_SendSchedulesABubbleUpIfNoReply(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "POST", "/messages.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			entry, _ := body["entry"].(map[string]any)
			if entry["scheduled_bubble_up"] != "true" || entry["scheduled_bubble_up_on"] != "tomorrow" {
				t.Errorf("entry = %v, want a bubble up tomorrow if no reply", entry)
			}
		},
		`{"notice":"sent"}`,
	)

	_, err := client.Messages().Send(context.Background(), MessageContent{
		Subject:        "Lunch?",
		Content:        "Friday?",
		To:             []string{"jane@example.com"},
		ActingSenderID: 314,
		BubbleUpOn:     "tomorrow",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMessagesService_SendUsesSelectedSender(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "POST", "/messages.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			if got := body["acting_sender_id"]; got != float64(314) {
				t.Errorf("acting_sender_id = %v, want selected sender 314", got)
			}
			msg, ok := body["message"].(map[string]any)
			if !ok {
				t.Fatal("missing message wrapper")
			}
			if msg["subject"] != "From support" || msg["content"] != "How can we help?" {
				t.Errorf("message = %v", msg)
			}
		},
		`{"notice":"sent"}`,
	)

	_, err := client.Messages().Send(context.Background(), MessageContent{
		Subject:        "From support",
		Content:        "How can we help?",
		To:             []string{"jane@example.com"},
		ActingSenderID: 314,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- Entries ---

func TestEntriesService_ListDrafts(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/entries/drafts.json": `[{"id":1}]`,
	})

	result, err := client.Entries().ListDrafts(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestEntriesService_CreateReply(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "POST", "/entries/%s/replies.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			if _, ok := body["acting_sender_id"]; !ok {
				t.Error("missing acting_sender_id")
			}
			msg, ok := body["message"].(map[string]any)
			if !ok {
				t.Fatal("missing message wrapper")
			}
			if msg["content"] != "My reply" {
				t.Errorf("expected content 'My reply', got %v", msg["content"])
			}
			if msg["subject"] != "Re: A thread" {
				t.Errorf("expected subject 'Re: A thread', got %v", msg["subject"])
			}
		},
		`{"notice":"sent"}`,
	)

	_, err := client.Entries().CreateReply(context.Background(), 10, 0, "Re: A thread", "My reply", []string{"test@example.com"}, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEntriesService_CreateReplyWithTriage(t *testing.T) {
	cases := []struct {
		triage               ReplyTriage
		markDone, pop        any
		bubbleUp, bubbleUpOn any
	}{
		{ReplyTriage{MarkDone: true, Pop: true}, "true", "true", nil, nil},
		{ReplyTriage{BubbleUpOn: "2026-12-20"}, nil, nil, "true", "2026-12-20"},
		{ReplyTriage{}, nil, nil, nil, nil},
	}
	for _, c := range cases {
		client := newMutationTestClientWithValidation(t, "POST", "/entries/%s/replies.json",
			func(t *testing.T, body map[string]any) {
				t.Helper()
				entry, _ := body["entry"].(map[string]any)
				if entry["mark_done"] != c.markDone {
					t.Errorf("%+v: entry.mark_done = %v, want %v", c.triage, entry["mark_done"], c.markDone)
				}
				if entry["pop"] != c.pop {
					t.Errorf("%+v: entry.pop = %v, want %v", c.triage, entry["pop"], c.pop)
				}
				if entry["scheduled_bubble_up"] != c.bubbleUp || entry["scheduled_bubble_up_on"] != c.bubbleUpOn {
					t.Errorf("%+v: entry scheduled bubble up = %v on %v, want %v on %v", c.triage,
						entry["scheduled_bubble_up"], entry["scheduled_bubble_up_on"], c.bubbleUp, c.bubbleUpOn)
				}
			},
			`{"notice":"sent"}`,
		)

		_, err := client.Entries().CreateReplyWithTriage(context.Background(), 10, 0, "Re: A thread", "My reply", []string{"test@example.com"}, nil, nil, c.triage)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func TestEntriesService_CreateReply_SendsTheChosenActingSender(t *testing.T) {
	// The identity a reply goes out as: HEY resolves it from the thread (a shared
	// support address, an extension) and hands it back as NewReply's sender. The
	// caller's choice must reach the wire untouched — not the account default.
	client := newMutationTestClientWithValidation(t, "POST", "/entries/%s/replies.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			if got, _ := body["acting_sender_id"].(float64); got != 4242 {
				t.Errorf("acting_sender_id = %v, want the chosen sender 4242", body["acting_sender_id"])
			}
		},
		`{"notice":"sent"}`,
	)

	_, err := client.Entries().CreateReply(context.Background(), 10, 4242, "Re: A thread", "My reply", []string{"test@example.com"}, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEntriesService_CreateReply_PassesNonZeroSendersThroughUntouched(t *testing.T) {
	// Only zero means "the account default". Anything else — a stale or even
	// negative id — goes to the server as given; an invalid sender is the
	// server's to reject, not this SDK's to silently rewrite.
	client := newMutationTestClientWithValidation(t, "POST", "/entries/%s/replies.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			if got, _ := body["acting_sender_id"].(float64); got != -7 {
				t.Errorf("acting_sender_id = %v, want -7 passed through", body["acting_sender_id"])
			}
		},
		`{"notice":"sent"}`,
	)

	_, err := client.Entries().CreateReply(context.Background(), 10, -7, "Re: A thread", "My reply", []string{"test@example.com"}, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEntriesService_CreateReply_ZeroActingSenderFallsBackToDefault(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "POST", "/entries/%s/replies.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			if got, _ := body["acting_sender_id"].(float64); got != 42 {
				t.Errorf("acting_sender_id = %v, want the account default 42", body["acting_sender_id"])
			}
		},
		`{"notice":"sent"}`,
	)

	_, err := client.Entries().CreateReply(context.Background(), 10, 0, "Re: A thread", "My reply", []string{"test@example.com"}, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEntriesService_CreateReply_EmptySubjectStaysOffTheWire(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "POST", "/entries/%s/replies.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			msg, _ := body["message"].(map[string]any)
			if _, present := msg["subject"]; present {
				t.Errorf("an empty subject must be omitted, got %v", msg["subject"])
			}
		},
		`{"notice":"sent"}`,
	)

	_, err := client.Entries().CreateReply(context.Background(), 10, 0, "", "My reply", []string{"test@example.com"}, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEntriesService_CreateReply_RequiresRecipients(t *testing.T) {
	// HEY saves an unaddressed reply as a draft instead of delivering it, so the
	// SDK refuses before making a request.
	client := newMutationTestClientWithValidation(t, "POST", "/entries/%s/replies.json",
		func(t *testing.T, _ map[string]any) { t.Helper(); t.Error("no request should be sent") },
		`{"notice":"sent"}`,
	)
	_, err := client.Entries().CreateReply(context.Background(), 10, 0, "Re: hello", "hello", nil, nil, nil)
	if e := AsError(err); e == nil || e.Code != CodeUsage {
		t.Fatalf("expected a usage error, got %#v", err)
	}
	_, err = client.Messages().Create(context.Background(), "s", "b", nil, nil, nil)
	if e := AsError(err); e == nil || e.Code != CodeUsage {
		t.Fatalf("expected a usage error for a message with no recipients, got %#v", err)
	}
}

func TestEntriesService_CreateReply_RecipientsAreArrays(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "POST", "/entries/%s/replies.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			entry, _ := body["entry"].(map[string]any)
			addressed, _ := entry["addressed"].(map[string]any)
			if _, ok := addressed["directly"].([]any); !ok {
				t.Errorf("directly must be a JSON array, got %T", addressed["directly"])
			}
			if _, ok := addressed["blindcopied"].([]any); !ok {
				t.Errorf("blindcopied must be a JSON array, got %T", addressed["blindcopied"])
			}
			if _, present := addressed["copied"]; present {
				t.Errorf("empty cc must be omitted, got %v", addressed["copied"])
			}
		},
		`{"notice":"sent"}`,
	)

	_, err := client.Entries().CreateReply(context.Background(), 10, 0, "Re: hi", "hi", []string{"a@x.com"}, nil, []string{"b@x.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- Contacts ---

func TestContactsService_List(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/contacts.json": `[{"id":1,"name":"Alice"}]`,
	})

	result, err := client.Contacts().List(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestContactsService_Get(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/contacts/%s": `{"id":1,"name":"Alice"}`,
	})

	result, err := client.Contacts().Get(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestContactsService_Merge(t *testing.T) {
	var sent generated.MergeContactsRequestContent
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/contacts/7/merges.json" {
			t.Errorf("request = %s %s, want POST /contacts/7/merges.json", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Errorf("decoding the merge: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"contact":{"id":7,"name":"Jane"},"merged_contact_ids":[8,9,10],"unmerged_contact_ids":[11]}`))
	})

	result, err := client.Contacts().Merge(context.Background(), 7, []int64{8, 9, 10, 11})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if !slices.Equal(sent.MergingContactIds, []int64{8, 9, 10, 11}) {
		t.Errorf("sent merging_contact_ids %v", sent.MergingContactIds)
	}
	if result.Contact.Id != 7 || !slices.Equal(result.MergedContactIds, []int64{8, 9, 10}) || !slices.Equal(result.UnmergedContactIds, []int64{11}) {
		t.Errorf("Merge answered %+v", result)
	}

	if _, err = client.Contacts().Merge(context.Background(), 7, nil); err == nil {
		t.Error("merging nobody went through")
	}
}

func TestContactsService_CreateImportAnswersTheImportItsRedirectNames(t *testing.T) {
	var filename, contentType string
	var vcard []byte
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/contacts/imports" {
			t.Errorf("request = %s %s, want POST /contacts/imports", r.Method, r.URL.Path)
		}
		file, header, err := r.FormFile("import[file]")
		if err != nil {
			t.Fatalf("reading import[file]: %v", err)
		}
		defer file.Close()
		filename, contentType = header.Filename, header.Header.Get("Content-Type")
		vcard, _ = io.ReadAll(file)
		w.Header().Set("Location", "/contacts/imports/12/edit")
		w.WriteHeader(http.StatusSeeOther)
	})

	importID, err := client.Contacts().CreateImport(context.Background(), "", []byte("BEGIN:VCARD\nEND:VCARD\n"))
	if err != nil {
		t.Fatalf("CreateImport: %v", err)
	}
	if importID != 12 {
		t.Errorf("import id = %d, want 12", importID)
	}
	if filename != "contacts.vcf" || contentType != "text/vcard" || string(vcard) != "BEGIN:VCARD\nEND:VCARD\n" {
		t.Errorf("sent %q (%s): %q", filename, contentType, vcard)
	}
}

func TestContactsService_CreateImportWhileTheLastIsStillReadIsAConflict(t *testing.T) {
	var actingUser string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		actingUser = r.FormValue("acting_user_id")
		w.Header().Set("X-Request-Id", "req-import-busy")
		w.Header().Set("Location", "/contacts")
		w.WriteHeader(http.StatusFound)
	})

	_, err := client.Contacts().CreateImport(context.Background(), "contacts.vcf", []byte("BEGIN:VCARD\nEND:VCARD\n"))
	var sdkErr *Error
	if !errors.As(err, &sdkErr) || sdkErr.Code != CodeConflict || sdkErr.RequestID != "req-import-busy" {
		t.Fatalf("CreateImport while busy = %v, want a conflict carrying the request id", err)
	}
	if actingUser != "" {
		t.Errorf("an unscoped import named acting user %q", actingUser)
	}
}

func TestContactsService_GetImport(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/contacts/imports/%s": `{"id":12,"status":"processing","processed_cards_count":40,"cards_count":120}`,
	})

	result, err := client.Contacts().GetImport(context.Background(), 12)
	if err != nil {
		t.Fatalf("GetImport: %v", err)
	}
	if result.Id != 12 || result.Status != "processing" || result.ProcessedCardsCount != 40 || result.CardsCount != 120 {
		t.Errorf("GetImport answered %+v", result)
	}
}

func TestContactsService_ThreadsPage(t *testing.T) {
	var queries []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Link", `<http://`+r.Host+`/contacts/88.json?page=b2xkZXI>; rel="next"`)
		}
		_, _ = w.Write([]byte(`{"id":88,"name":"GitHub","entries_title":"All threads with GitHub","postings":[{"id":501,"kind":"topic","name":"Deploy failed on main","app_url":"https://app.hey.com/topics/9001"}]}`))
	}))
	t.Cleanup(server.Close)
	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))

	page, err := client.Contacts().ThreadsPage(context.Background(), 88, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if page.Contact.EntriesTitle != "All threads with GitHub" || len(page.Contact.Postings) != 1 {
		t.Errorf("page = %+v", page.Contact)
	}
	if page.NextPage != "b2xkZXI" {
		t.Errorf("NextPage = %q, want the Link header's cursor", page.NextPage)
	}

	next, err := client.Contacts().ThreadsPage(context.Background(), 88, page.NextPage)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if next.NextPage != "" {
		t.Errorf("NextPage = %q, want none on the last page", next.NextPage)
	}
	if len(queries) != 2 || queries[0] != "" || queries[1] != "page=b2xkZXI" {
		t.Errorf("queries = %q, want the cursor passed through", queries)
	}
}

func TestContactsService_Addressable(t *testing.T) {
	var paths, queries []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		queries = append(queries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			["jason@example.com","Jason Fried"],
			["annie.edison@example.org","Annie Edison"],
			["broken@example.com"],
			[],
			["","Everyone at Solo Co","@solo.example"],
			["jason@example.com,david@example.com","Everyone at Example Co","@example.com"],
			["","Nobody yet","Contact group with 0 people"],
			["troy@example.org,abed@example.org,britta@example.org","Study group","Contact group with 3 people"]
		]`))
	}))
	t.Cleanup(server.Close)
	rec := &opRecorder{}
	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0), WithHooks(rec))

	recipients, err := client.Contacts().Addressable(context.Background(), true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []AddressableRecipient{
		{Value: "jason@example.com", Label: "Jason Fried"},
		{Value: "annie.edison@example.org", Label: "Annie Edison"},
		{Value: "jason@example.com,david@example.com", Label: "Everyone at Example Co", Detail: "@example.com"},
		{Value: "troy@example.org,abed@example.org,britta@example.org", Label: "Study group", Detail: "Contact group with 3 people"},
	}
	if len(recipients) != len(want) {
		t.Fatalf("got %d recipients %+v, want %d with the short rows and the ones with no address skipped", len(recipients), recipients, len(want))
	}
	for i := range want {
		if recipients[i] != want[i] {
			t.Errorf("recipient %d = %+v, want %+v in HEY's order", i, recipients[i], want[i])
		}
	}
	if len(paths) != 1 || paths[0] != "/autocompletable/contacts/addressable.json" {
		t.Errorf("paths = %q, want the addressable autocomplete route", paths)
	}
	if queries[0] != "include_self=true" {
		t.Errorf("query = %q, want include_self=true", queries[0])
	}
	if len(rec.ops) != 1 || rec.ops[0] != "ListAddressableContacts" {
		t.Errorf("hooks saw %v, want [ListAddressableContacts]", rec.ops)
	}

	if _, err := client.Contacts().Addressable(context.Background(), false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if queries[1] != "" {
		t.Errorf("query = %q, want include_self left off when not asked for", queries[1])
	}
}

func TestContactsService_Addressable_Error(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"unauthorized"}`))
	}))
	t.Cleanup(server.Close)
	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))

	recipients, err := client.Contacts().Addressable(context.Background(), true)
	if err == nil {
		t.Fatalf("expected an error, got %+v", recipients)
	}
}

// --- Calendars ---

func TestCalendarsService_List(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/calendars.json": `{"calendars":[{"calendar":{"id":1,"name":"My Calendar"}}]}`,
	})

	result, err := client.Calendars().List(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestCalendarsService_GetRecordings(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/calendars/%s/recordings.json": `{"events":[{"id":1}]}`,
	})

	result, err := client.Calendars().GetRecordings(context.Background(), 1, &generated.GetCalendarRecordingsParams{StartsOn: "2026-08-01", EndsOn: "2026-08-31"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

// HEY answers 400 without starts_on and ends_on, so a read without the window is refused
// before it goes out.
func TestCalendarsService_GetRecordingsNeedsAWindow(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)
	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	for name, params := range map[string]*generated.GetCalendarRecordingsParams{
		"nil params":    nil,
		"no starts_on":  {EndsOn: "2026-08-31"},
		"no ends_on":    {StartsOn: "2026-08-01"},
		"neither bound": {},
	} {
		_, err := client.Calendars().GetRecordings(context.Background(), 1, params)
		if e := AsError(err); e == nil || e.Code != CodeUsage {
			t.Errorf("%s: expected a usage error, got %v", name, err)
		}
	}
	if requests != 0 {
		t.Errorf("expected nothing sent, got %d requests", requests)
	}
}

func TestCalendarsService_GetRecordingsPage(t *testing.T) {
	var gotPage, gotStartsOn, gotEndsOn string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPage = r.URL.Query().Get("page")
		gotStartsOn = r.URL.Query().Get("starts_on")
		gotEndsOn = r.URL.Query().Get("ends_on")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Link", `<http://`+r.Host+`/calendars/1/recordings.json?page=next-cursor>; rel="next"`)
		_, _ = io.WriteString(w, `{"Calendar::Event":[{"id":1}]}`)
	}))
	t.Cleanup(server.Close)
	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	cursor := "current-cursor"
	page, err := client.Calendars().GetRecordingsPage(context.Background(), 1, &generated.GetCalendarRecordingsParams{StartsOn: "2026-08-01", EndsOn: "2026-08-31", Page: &cursor})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPage != cursor {
		t.Errorf("page = %q, want %q", gotPage, cursor)
	}
	if gotStartsOn != "2026-08-01" || gotEndsOn != "2026-08-31" {
		t.Errorf("window = %q..%q, want 2026-08-01..2026-08-31", gotStartsOn, gotEndsOn)
	}
	if page.Recordings == nil || len((*page.Recordings)["Calendar::Event"]) != 1 {
		t.Errorf("recordings = %+v, want the event page", page.Recordings)
	}
	if page.NextPage != "next-cursor" {
		t.Errorf("next page = %q, want the Link header's cursor", page.NextPage)
	}
}

// --- CalendarTodos ---

func TestCalendarTodosService_Create(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "POST", "/calendar/todos.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			todo, ok := body["calendar_todo"].(map[string]any)
			if !ok {
				t.Fatal("missing calendar_todo wrapper")
			}
			if todo["title"] != "Do something" {
				t.Errorf("expected title 'Do something', got %v", todo["title"])
			}
			if _, ok := todo["starts_at"]; !ok {
				t.Error("missing starts_at")
			}
		},
		`{"id":1,"type":"Calendar::Todo"}`,
	)

	result, err := client.CalendarTodos().Create(context.Background(), "Do something", "2026-03-13")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestCalendarTodosService_Update(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "PATCH", "/calendar/todos/1.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			todo, ok := body["calendar_todo"].(map[string]any)
			if !ok {
				t.Fatal("missing calendar_todo wrapper")
			}
			if todo["title"] != "Renew the passport" {
				t.Errorf("expected title 'Renew the passport', got %v", todo["title"])
			}
			// A rename says nothing about the day or the focus, so the server keeps them.
			if _, ok := todo["starts_at"]; ok {
				t.Errorf("a rename sent starts_at: %v", todo)
			}
			if _, ok := todo["focused"]; ok {
				t.Errorf("a rename sent focused: %v", todo)
			}
		},
		`{"id":1,"type":"Calendar::Todo","title":"Renew the passport"}`,
	)

	result, err := client.CalendarTodos().Update(context.Background(), 1, TodoChanges{Title: "Renew the passport"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

// starts_at goes out as the bare date it was given: sent as an RFC 3339 instant at UTC
// midnight it can land on the day before once the server reads it in the user's zone.
func TestCalendarTodosService_UpdateSendsABareDate(t *testing.T) {
	focused := true
	client := newMutationTestClientWithValidation(t, "PATCH", "/calendar/todos/1.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			todo, ok := body["calendar_todo"].(map[string]any)
			if !ok {
				t.Fatal("missing calendar_todo wrapper")
			}
			if todo["starts_at"] != "2026-03-13" {
				t.Errorf("starts_at = %v, want the bare date", todo["starts_at"])
			}
			if todo["focused"] != true {
				t.Errorf("focused = %v", todo["focused"])
			}
		},
		`{"id":1,"type":"Calendar::Todo"}`,
	)

	if _, err := client.CalendarTodos().Update(context.Background(), 1, TodoChanges{
		StartsAt: "2026-03-13",
		Focused:  &focused,
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCalendarTodosService_UpdateRefusesAnEmptyChange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("an update that changes nothing reached the server: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(200)
	}))
	defer server.Close()

	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"})
	if _, err := client.CalendarTodos().Update(context.Background(), 1, TodoChanges{}); err == nil {
		t.Fatal("an update that changes nothing was accepted")
	}
}

func TestCalendarTodosService_Complete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"id":1,"type":"Calendar::Todo"}`))
	}))
	defer server.Close()

	cfg := &Config{BaseURL: server.URL}
	client := NewClient(cfg, &StaticTokenProvider{Token: "test-token"})

	result, err := client.CalendarTodos().Complete(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestCalendarTodosService_Uncomplete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"id":1,"type":"Calendar::Todo"}`))
	}))
	defer server.Close()

	cfg := &Config{BaseURL: server.URL}
	client := NewClient(cfg, &StaticTokenProvider{Token: "test-token"})

	result, err := client.CalendarTodos().Uncomplete(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestCalendarTodosService_Delete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(204)
	}))
	defer server.Close()

	cfg := &Config{BaseURL: server.URL}
	client := NewClient(cfg, &StaticTokenProvider{Token: "test-token"})

	err := client.CalendarTodos().Delete(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- Habits ---

func TestHabitsService_Complete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"id":1,"type":"Habit"}`))
	}))
	defer server.Close()

	cfg := &Config{BaseURL: server.URL}
	client := NewClient(cfg, &StaticTokenProvider{Token: "test-token"})

	result, err := client.Habits().Complete(context.Background(), "2026-03-09", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestHabitsService_Uncomplete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"id":1,"type":"Habit"}`))
	}))
	defer server.Close()

	cfg := &Config{BaseURL: server.URL}
	client := NewClient(cfg, &StaticTokenProvider{Token: "test-token"})

	result, err := client.Habits().Uncomplete(context.Background(), "2026-03-09", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

// --- TimeTracks ---

func TestTimeTracksService_ListPage(t *testing.T) {
	var gotPage, gotCategory string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/calendar/time_tracks.json" {
			t.Errorf("expected GET /calendar/time_tracks.json, got %s %s", r.Method, r.URL.Path)
		}
		gotPage = r.URL.Query().Get("page")
		gotCategory = r.URL.Query().Get("category_id")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Link", `<http://`+r.Host+`/calendar/time_tracks.json?page=eyJwYWdlIjozfQ&category_id=31>; rel="next"`)
		_, _ = w.Write([]byte(`{"time_tracks":[
			{"id":701,"type":"Calendar::TimeTrack","title":"Time Track",
			 "starts_at":"2026-08-19T09:00:00Z","ends_at":"2026-08-19T11:30:00Z",
			 "completed_at":"2026-08-19T11:30:00Z",
			 "notes":"Reviewed the migration plan","category":"Client work"}],
			"categories":[{"id":31,"title":"Client work"},{"id":32,"title":"Internal"}]}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	cursor, categoryID := "eyJwYWdlIjoyfQ", int64(31)
	page, err := client.TimeTracks().ListPage(context.Background(), &generated.ListTimeTracksParams{
		Page:       &cursor,
		CategoryId: &categoryID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPage != "eyJwYWdlIjoyfQ" {
		t.Errorf("expected the cursor to be passed through, got %q", gotPage)
	}
	if gotCategory != "31" {
		t.Errorf("expected the category filter to be passed through, got %q", gotCategory)
	}
	if len(page.TimeTracks) != 1 || idOf(page.TimeTracks[0].Id) != 701 {
		t.Fatalf("expected time track 701, got %+v", page.TimeTracks)
	}
	// A categorized track carries the category title.
	if got := page.TimeTracks[0].Category; got == nil || *got != "Client work" {
		t.Errorf("category = %v, want \"Client work\"", got)
	}
	if got := page.TimeTracks[0].Notes; got != "Reviewed the migration plan" {
		t.Errorf("notes = %q, want the notes the track was filed with", got)
	}
	// The categories ride along, so filtering needs no second read.
	if len(page.Categories) != 2 || page.Categories[0].Title != "Client work" || page.Categories[1].Title != "Internal" {
		t.Errorf("expected both categories from the same read, got %+v", page.Categories)
	}
	if page.NextPage != "eyJwYWdlIjozfQ" {
		t.Errorf("expected the cursor for the next page, got %q", page.NextPage)
	}
}

// The last page carries no Link header, which is how a caller walking the list is told it
// has reached the end. A nil Link is the end of the list, not an error.
func TestTimeTracksService_ListPageOnLastPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("page") || r.URL.Query().Has("category_id") {
			t.Errorf("expected no empty query parameters on the first unfiltered read, got %q", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"time_tracks":[{"id":701,"type":"Calendar::TimeTrack","category":null}],
			"categories":[]}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	page, err := client.TimeTracks().ListPage(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(page.TimeTracks) != 1 {
		t.Fatalf("expected one time track, got %+v", page.TimeTracks)
	}
	// An uncategorized track preserves the explicit null as nil.
	if got := page.TimeTracks[0].Category; got != nil {
		t.Errorf("category = %q, want nil for an uncategorized track", *got)
	}
	if page.NextPage != "" {
		t.Errorf("expected no cursor past the last page, got %q", page.NextPage)
	}
}

// A cursor on an empty page is still the end of the list: the caller stops on the empty
// page rather than following a cursor into nothing.
func TestTimeTracksService_ListPageEmptyWithACursor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Link", `<http://`+r.Host+`/calendar/time_tracks.json?page=eyJwYWdlIjo5fQ>; rel="next"`)
		_, _ = w.Write([]byte(`{"time_tracks":[],"categories":[{"id":31,"title":"Client work"}]}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	page, err := client.TimeTracks().ListPage(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(page.TimeTracks) != 0 {
		t.Fatalf("expected an empty page, got %+v", page.TimeTracks)
	}
	// The cursor is reported as served; ending the list on an empty page is the caller's
	// move, and it must be able to see both facts.
	if page.NextPage != "eyJwYWdlIjo5fQ" {
		t.Errorf("expected the served cursor to be reported, got %q", page.NextPage)
	}
}

// List answers the payload and drops the cursor.
func TestTimeTracksService_List(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Link", `<http://`+r.Host+`/calendar/time_tracks.json?page=eyJwYWdlIjoyfQ>; rel="next"`)
		_, _ = w.Write([]byte(`{"time_tracks":[{"id":701,"type":"Calendar::TimeTrack"}],
			"categories":[{"id":31,"title":"Client work"}]}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	tracked, err := client.TimeTracks().List(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tracked.TimeTracks) != 1 || idOf(tracked.TimeTracks[0].Id) != 701 {
		t.Errorf("expected time track 701, got %+v", tracked.TimeTracks)
	}
	if len(tracked.Categories) != 1 || tracked.Categories[0].Id != 31 {
		t.Errorf("expected the categories alongside the tracks, got %+v", tracked.Categories)
	}
}

// A category_id the calendar has no category for is a 404, not an empty list.
func TestTimeTracksService_ListPage_UnknownCategory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	missing := int64(9999)
	_, err := client.TimeTracks().ListPage(context.Background(), &generated.ListTimeTracksParams{CategoryId: &missing})
	if err == nil {
		t.Fatal("expected an error for a category the calendar does not have")
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.HTTPStatus != http.StatusNotFound || apiErr.Code != CodeNotFound {
		t.Errorf("expected a 404 *Error, got %v", err)
	}
}

func TestTimeTracksService_GetOngoing(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/calendar/ongoing_time_track.json": `{"id":1,"type":"TimeTrack"}`,
	})

	result, err := client.TimeTracks().GetOngoing(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestTimeTracksService_GetOngoing_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
	}))
	defer server.Close()

	cfg := &Config{BaseURL: server.URL}
	client := NewClient(cfg, &StaticTokenProvider{Token: "test-token"})

	result, err := client.TimeTracks().GetOngoing(context.Background())
	if err != nil {
		t.Fatalf("expected no error for 404 (ADR-004), got %v", err)
	}
	if result != nil {
		t.Fatal("expected nil result for no ongoing time track")
	}
}

func TestTimeTracksService_Start(t *testing.T) {
	// The server ignores any body on start, so the SDK sends none.
	client := newMutationTestClientWithValidation(t, "POST", "/calendar/ongoing_time_track.json",
		nil,
		`{"id":1,"type":"TimeTrack"}`,
	)

	result, err := client.TimeTracks().Start(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestTimeTracksService_Update(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "PUT", "/calendar/time_tracks/%s.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			if _, ok := body["calendar_time_track"]; !ok {
				t.Fatal("missing calendar_time_track wrapper")
			}
		},
		`{"id":1,"type":"TimeTrack"}`,
	)

	body := generated.UpdateTimeTrackJSONRequestBody{}
	result, err := client.TimeTracks().Update(context.Background(), 1, body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestTimeTracksService_Stop(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "PUT", "/calendar/time_tracks/%s.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			tt, ok := body["calendar_time_track"].(map[string]any)
			if !ok {
				t.Fatal("missing calendar_time_track wrapper")
			}
			if _, ok := tt["ends_at"]; !ok {
				t.Error("missing ends_at in stop body")
			}
			// Stop must not touch the start: a zero-valued starts_at would be
			// applied by the server and rewrite the track to year 0001.
			for _, k := range []string{"starts_at", "category", "category_title", "notes", "title"} {
				if v, present := tt[k]; present {
					t.Errorf("stop body must only carry ends_at; got %s=%v", k, v)
				}
			}
		},
		`{"id":1,"type":"TimeTrack"}`,
	)

	err := client.TimeTracks().Stop(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// Stopping and filing is one PUT, and the category rides on category_title — the
// category field the payload also carries is one the server throws away.
func TestTimeTracksService_StopAndFile(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "PUT", "/calendar/time_tracks/%s.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			tt, ok := body["calendar_time_track"].(map[string]any)
			if !ok {
				t.Fatal("missing calendar_time_track wrapper")
			}
			if got := tt["category_title"]; got != "Client work" {
				t.Errorf("category_title = %v, want \"Client work\"", got)
			}
			if _, ok := tt["ends_at"]; !ok {
				t.Error("missing ends_at: filing a track is stopping it")
			}
			for _, k := range []string{"starts_at", "category", "notes", "title"} {
				if v, present := tt[k]; present {
					t.Errorf("body must only carry ends_at and category_title; got %s=%v", k, v)
				}
			}
		},
		`{"id":1,"type":"TimeTrack"}`,
	)

	if err := client.TimeTracks().StopAndFile(context.Background(), 1, "Client work"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// Update carries a category the same way, and does not smuggle in the fields it wasn't given.
func TestTimeTracksService_Update_FilesUnderACategory(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "PUT", "/calendar/time_tracks/%s.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			tt, ok := body["calendar_time_track"].(map[string]any)
			if !ok {
				t.Fatal("missing calendar_time_track wrapper")
			}
			for field, want := range map[string]string{
				"category_title": "Client work",
				"notes":          "Reviewed the migration plan",
			} {
				if got := tt[field]; got != want {
					t.Errorf("%s = %v, want %q", field, got, want)
				}
			}
			for _, k := range []string{"starts_at", "ends_at", "category", "title"} {
				if v, present := tt[k]; present {
					t.Errorf("body must not carry %s; got %v", k, v)
				}
			}
		},
		`{"id":1,"type":"TimeTrack"}`,
	)

	_, err := client.TimeTracks().Update(context.Background(), 1, generated.UpdateTimeTrackJSONRequestBody{
		CalendarTimeTrack: generated.UpdateTimeTrackPayload{
			CategoryTitle: "Client work",
			Notes:         "Reviewed the migration plan",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// StopAndFile with no category is Stop, and must not send a blank category_title:
// haystack ignores a blank one, but a caller reading the wire should not see a field
// that does nothing.
func TestTimeTracksService_StopAndFile_WithoutACategory(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "PUT", "/calendar/time_tracks/%s.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			tt, ok := body["calendar_time_track"].(map[string]any)
			if !ok {
				t.Fatal("missing calendar_time_track wrapper")
			}
			if v, present := tt["category_title"]; present {
				t.Errorf("category_title should be omitted, got %v", v)
			}
		},
		`{"id":1,"type":"TimeTrack"}`,
	)

	if err := client.TimeTracks().StopAndFile(context.Background(), 1, ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- Journal ---

func TestJournalService_Get(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/calendar/days/%s/journal_entry.json": `{"id":1,"type":"JournalEntry"}`,
	})

	result, err := client.Journal().Get(context.Background(), "2026-03-09")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestJournalService_Update(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "PATCH", "/calendar/days/%s/journal_entry.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			entry, ok := body["calendar_journal_entry"].(map[string]any)
			if !ok {
				t.Fatal("missing calendar_journal_entry wrapper")
			}
			if entry["content"] != "Today was great" {
				t.Errorf("expected content 'Today was great', got %v", entry["content"])
			}
		},
		`{"id":1,"type":"Calendar::JournalEntry","content":"Today was great","content_html":"<div class=\"trix-content\">Today was great</div>"}`,
	)

	recording, err := client.Journal().Update(context.Background(), "2026-03-09", "Today was great")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if recording == nil || recording.Content != "Today was great" || recording.ContentHtml == "" {
		t.Fatalf("expected the written entry back, got %#v", recording)
	}
}

func TestJournalService_UpdateEmptyContentRemovesEntry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	recording, err := client.Journal().Update(context.Background(), "2026-03-09", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if recording != nil {
		t.Errorf("expected nil when the entry was removed, got %#v", recording)
	}
}

func TestJournalService_GetContentPrefersHTMLAndNoLongerScrapes(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/calendar/days/2026-03-09/journal_entry.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":1,"type":"Calendar::JournalEntry","content":"plain","content_html":"<div class=\"trix-content\"><strong>rich</strong></div>"}`))
		case "/calendar/days/2026-03-10/journal_entry.json":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	content, err := client.Journal().GetContent(context.Background(), "2026-03-09")
	if err != nil || !strings.Contains(content, "<strong>rich</strong>") {
		t.Fatalf("expected the HTML content, got %q err=%v", content, err)
	}
	content, err = client.Journal().GetContent(context.Background(), "2026-03-10")
	if err != nil || content != "" {
		t.Fatalf("expected empty content for a day without an entry, got %q err=%v", content, err)
	}
	for _, p := range paths {
		if strings.HasSuffix(p, "/edit") {
			t.Errorf("edit page must not be fetched any more, got %s", p)
		}
	}
}

// --- Search ---

func TestSearchService_Search(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/advanced_search.json" {
			w.WriteHeader(404)
			return
		}
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"matches":[{"topic":{"id":331,"name":"Kitchen remodel"},"posting_id":4471829,"entries":[{"id":5512,"summary":"The cabinets arrive on Tuesday","kind":"message"}]}]}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	result, err := client.Search().Search(context.Background(), SearchParams{Query: "cabinets", From: "Jane", Page: 2})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Matches) != 1 {
		t.Fatalf("expected one match, got %d", len(result.Matches))
	}
	m := result.Matches[0]
	if m.Topic.Id != 331 || m.Topic.Name != "Kitchen remodel" || m.PostingId != 4471829 {
		t.Errorf("unexpected match %+v", m)
	}
	if len(m.Entries) != 1 || m.Entries[0].Summary != "The cabinets arrive on Tuesday" {
		t.Errorf("unexpected entries %+v", m.Entries)
	}
	for _, want := range []string{"q=cabinets", "page=2", "refine%5Bfrom%5D=Jane"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q should contain %q", gotQuery, want)
		}
	}
	if strings.Contains(gotQuery, "refine%5Bto%5D") {
		t.Errorf("unset refinements must not be sent, got %q", gotQuery)
	}
}

func TestSearchService_SearchPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "3" {
			_, _ = w.Write([]byte(`{"matches":[{"topic":{"id":331,"name":"Kitchen remodel"},"posting_id":4471829}]}`))
			return
		}
		w.Header().Set("Link", `<http://`+r.Host+`/advanced_search.json?q=cabinets&page=3>; rel="next"`)
		_, _ = w.Write([]byte(`{"matches":[{"topic":{"id":332,"name":"Cabinet estimate"},"posting_id":4471830}]}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	results, err := client.Search().SearchPage(context.Background(), SearchParams{Query: "cabinets", Page: 2})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if results.NextPage != 3 {
		t.Errorf("next page = %d, want 3", results.NextPage)
	}

	// The last page carries no Link header, which is how a caller walking the results is
	// told to stop asking.
	last, err := client.Search().SearchPage(context.Background(), SearchParams{Query: "cabinets", Page: 3})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if last.NextPage != 0 || len(last.Result.Matches) != 1 {
		t.Errorf("last page = %+v", last)
	}
}

func TestSearchService_Filters(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/advanced_search_filters.json": `{"refine_in":[{"title":"Imbox","value":"imbox"}],"refine_labels":[{"title":"Receipts","value":"Receipts"}]}`,
	})

	filters, err := client.Search().Filters(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(filters.RefineIn) != 1 || filters.RefineIn[0].Value != "imbox" {
		t.Errorf("expected the imbox refinement, got %+v", filters.RefineIn)
	}
}

// --- CalendarEvents ---

// calendarEventJSON is what the .json create and update branches answer with — the same
// recording shape GET /calendars/{id}/recordings serves.
const calendarEventJSON = `{
	"id": 99,
	"title": "Meeting",
	"type": "Calendar::Event",
	"all_day": false,
	"starts_at": "2026-04-06T14:00:00Z",
	"ends_at": "2026-04-06T15:00:00Z",
	"calendar": {"id": 1, "name": "David Heinemeier Hansson"}
}`

func TestCalendarEventsService_Create(t *testing.T) {
	client := newFormJSONTestClient(t, "POST", "/calendar/events.json",
		func(t *testing.T, values url.Values) {
			t.Helper()
			if values.Get("calendar_event[calendar_id]") != "1" {
				t.Errorf("expected calendar_id 1, got %s", values.Get("calendar_event[calendar_id]"))
			}
			if values.Get("calendar_event[summary]") != "Meeting" {
				t.Errorf("expected summary 'Meeting', got %s", values.Get("calendar_event[summary]"))
			}
			if values.Get("calendar_event[starts_at]") != "2026-04-06" {
				t.Errorf("expected starts_at '2026-04-06', got %s", values.Get("calendar_event[starts_at]"))
			}
			if values.Get("calendar_event[all_day]") != "0" {
				t.Error("expected all_day to be 0")
			}
			if values.Get("calendar_event[starts_at_time]") != "10:00:00" {
				t.Errorf("expected starts_at_time '10:00:00', got %s", values.Get("calendar_event[starts_at_time]"))
			}
			if values.Get("calendar_event[ends_at_time]") != "11:00:00" {
				t.Errorf("expected ends_at_time '11:00:00', got %s", values.Get("calendar_event[ends_at_time]"))
			}
			if values.Get("calendar_event[starts_at_time_zone_name]") != "America/New_York" {
				t.Errorf("expected timezone 'America/New_York', got %s", values.Get("calendar_event[starts_at_time_zone_name]"))
			}
		},
		201, calendarEventJSON,
	)

	recording, err := client.CalendarEvents().Create(context.Background(), CreateCalendarEventParams{
		CalendarID: 1,
		Title:      "Meeting",
		StartsAt:   "2026-04-06",
		StartTime:  "10:00",
		EndTime:    "11:00",

		StartTimeZone: "America/New_York",
		EndTimeZone:   "America/New_York",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if idOf(recording.Id) != 99 {
		t.Errorf("expected ID 99, got %d", recording.Id)
	}
	if recording.Title != "Meeting" {
		t.Errorf("expected the title, got %q", recording.Title)
	}
	if recording.Type != "Calendar::Event" {
		t.Errorf("expected the recording type, got %q", recording.Type)
	}
	if recording.Calendar.Id != 1 {
		t.Errorf("expected calendar 1, got %d", recording.Calendar.Id)
	}
}

// A server without the JSON create branch redirects to the event, which still names its id.
func TestCalendarEventsService_Create_ARedirectIsAnError(t *testing.T) {
	client := newFormTestClient(t, "POST", "/calendar/events.json", nil, "/calendar/events/99")

	recording, err := client.CalendarEvents().Create(context.Background(), CreateCalendarEventParams{
		CalendarID: 1,
		Title:      "Meeting",
		StartsAt:   "2026-04-06",
		StartTime:  "10:00",
		EndTime:    "11:00",

		StartTimeZone: "America/New_York",
		EndTimeZone:   "America/New_York",
	})
	assertFormWriteRefused(t, err, 302)
	if recording != nil {
		t.Errorf("expected no recording from a redirect, got %+v", recording)
	}
}

func TestCalendarEventsService_Create_AllDay(t *testing.T) {
	client := newFormJSONTestClient(t, "POST", "/calendar/events.json",
		func(t *testing.T, values url.Values) {
			t.Helper()
			if values.Get("calendar_event[all_day]") != "1" {
				t.Error("expected all_day to be 1")
			}
			if values.Get("calendar_event[starts_at_time]") != "" {
				t.Error("expected no starts_at_time for all-day event")
			}
			reminders := values["all_day_reminder_durations[]"]
			if len(reminders) != 1 || reminders[0] != "86400" {
				t.Errorf("expected all_day_reminder_durations [86400], got %v", reminders)
			}
		},
		201, `{"id": 100, "title": "Holiday", "type": "Calendar::Event", "all_day": true}`,
	)

	recording, err := client.CalendarEvents().Create(context.Background(), CreateCalendarEventParams{
		CalendarID: 1,
		Title:      "Holiday",
		StartsAt:   "2026-04-06",
		AllDay:     true,
		Reminders:  []time.Duration{24 * time.Hour},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if idOf(recording.Id) != 100 {
		t.Errorf("expected ID 100, got %d", recording.Id)
	}
	if !recording.AllDay {
		t.Error("expected an all-day recording")
	}
}

func TestCalendarEventsService_Update(t *testing.T) {
	newTitle := "Updated Meeting"
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			if values.Get("calendar_event[summary]") != "Updated Meeting" {
				t.Errorf("expected summary 'Updated Meeting', got %s", values.Get("calendar_event[summary]"))
			}
		},
		200, `{"id": 99, "title": "Updated Meeting", "type": "Calendar::Event"}`,
	)

	recording, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{
		Title: &newTitle,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if idOf(recording.Id) != 99 {
		t.Errorf("expected ID 99, got %d", recording.Id)
	}
	if recording.Title != "Updated Meeting" {
		t.Errorf("expected the new title, got %q", recording.Title)
	}
}

// An all-day update carries dates without clock times.
func TestCalendarEventsService_Update_AllDayOmitsClockTimes(t *testing.T) {
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
		func(t *testing.T, values url.Values) {
			assertFormFields(t, values, map[string]string{
				"calendar_event[all_day]": "1",
			},
				"calendar_event[starts_at_time]",
				"calendar_event[ends_at_time]",
			)
		},
		200, `{"id": 99, "title": "Sarah's birthday", "type": "Calendar::Event", "all_day": true}`,
	)

	title := "Sarah's birthday"
	startsAt := "2026-09-02"
	endsAt := "2026-09-02"
	allDay := true
	empty := ""
	_, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{
		Title:     &title,
		StartsAt:  &startsAt,
		EndsAt:    &endsAt,
		AllDay:    &allDay,
		StartTime: &empty,
		EndTime:   &empty,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// An event can start in one zone and finish in another, which is what a flight is.
func TestCalendarEventsService_Update_WithAZonePerEnd(t *testing.T) {
	departs, arrives := "Europe/Zagreb", "America/New_York"
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			for field, want := range map[string]string{
				"calendar_event[set_time_zone]":            "1",
				"calendar_event[starts_at_time_zone_name]": "Europe/Zagreb",
				"calendar_event[ends_at_time_zone_name]":   "America/New_York",
			} {
				if got := values.Get(field); got != want {
					t.Errorf("%s = %q, want %q", field, got, want)
				}
			}
		},
		200, `{"id": 99, "type": "Calendar::Event"}`,
	)

	_, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{
		StartTimeZone: &departs,
		EndTimeZone:   &arrives,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// The deprecated single TimeZone still names both ends, and now carries the flag that makes
// HEY read it — which it never did before.
func TestCalendarEventsService_Create_WithTheDeprecatedTimeZone(t *testing.T) {
	client := newFormJSONTestClient(t, "POST", "/calendar/events.json",
		func(t *testing.T, values url.Values) {
			t.Helper()
			for field, want := range map[string]string{
				"calendar_event[set_time_zone]":            "1",
				"calendar_event[starts_at_time_zone_name]": "America/New_York",
				"calendar_event[ends_at_time_zone_name]":   "America/New_York",
			} {
				if got := values.Get(field); got != want {
					t.Errorf("%s = %q, want %q", field, got, want)
				}
			}
		},
		201, calendarEventJSON,
	)

	_, err := client.CalendarEvents().Create(context.Background(), CreateCalendarEventParams{
		CalendarID: 1,
		Title:      "Meeting",
		StartsAt:   "2026-04-06",
		StartTime:  "10:00",
		EndTime:    "11:00",
		TimeZone:   "America/New_York",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// Empty zones say the times are UTC, and put the event back to having no zones of its own.
func TestCalendarEventsService_Update_ClearingTheZones(t *testing.T) {
	none := ""
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			if got := values.Get("calendar_event[set_time_zone]"); got != "0" {
				t.Errorf("set_time_zone = %q, want 0", got)
			}
			if got := values.Get("calendar_event[starts_at_time_zone_name]"); got != "" {
				t.Errorf("a zone was named anyway: %q", got)
			}
		},
		200, `{"id": 99, "type": "Calendar::Event"}`,
	)

	_, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{
		StartTimeZone: &none,
		EndTimeZone:   &none,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A server without the JSON update branch redirects to the event, which still names its id.
func TestCalendarEventsService_Update_ARedirectIsAnError(t *testing.T) {
	newTitle := "Updated Meeting"
	client := newFormTestClient(t, "PATCH", "/calendar/events/%s", nil, "/calendar/events/99")

	recording, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{
		Title: &newTitle,
	})
	assertFormWriteRefused(t, err, 302)
	if recording != nil {
		t.Errorf("expected no recording from a redirect, got %+v", recording)
	}
}

// newNoContentTestClient answers a JSON delete with 204 and records what it was asked for.
func newNoContentTestClient(t *testing.T, wantMethod, wantPath string) (*Client, *url.Values) {
	t.Helper()
	var gotQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != wantMethod {
			t.Errorf("expected %s, got %s", wantMethod, r.Method)
		}
		if r.URL.Path != wantPath {
			t.Errorf("expected path %s, got %s", wantPath, r.URL.Path)
		}
		if accept := r.Header.Get("Accept"); accept != "application/json" {
			t.Errorf("expected Accept: application/json, got %q", accept)
		}
		gotQuery = r.URL.Query()
		w.WriteHeader(204)
	}))
	t.Cleanup(server.Close)
	return NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0)), &gotQuery
}

// The delete asks for the JSON representation HEY serves it in — the .json path with a JSON
// Accept — rather than the redirect its web form answers with.
func TestCalendarEventsService_Delete(t *testing.T) {
	client, _ := newNoContentTestClient(t, "DELETE", "/calendar/events/99.json")

	err := client.CalendarEvents().Delete(context.Background(), 99)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseOccurrenceID(t *testing.T) {
	occurrence, err := ParseOccurrenceID("153688907_2026-08-21")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if occurrence.EventID != 153688907 {
		t.Errorf("EventID = %d, want 153688907", occurrence.EventID)
	}
	if got := occurrence.Date.Format("2006-01-02"); got != "2026-08-21" {
		t.Errorf("Date = %s, want 2026-08-21", got)
	}
	if got := occurrence.String(); got != "153688907_2026-08-21" {
		t.Errorf("String() = %q, want the occurrence id back", got)
	}
	if got := occurrence.DateParam(); got != "2026-08-21" {
		t.Errorf("DateParam() = %q, want 2026-08-21", got)
	}
}

func TestParseOccurrenceID_Malformed(t *testing.T) {
	for _, occurrenceID := range []string{
		"",
		"153688907",
		"153688907_",
		"153688907_2026-08",
		"153688907_2026-13-40",
		"153688907_20260821",
		"_2026-08-21",
		"0_2026-08-21",
		"summer_2026-08-21",
		"153688907_2026-08-21_extra",
	} {
		if _, err := ParseOccurrenceID(occurrenceID); err == nil {
			t.Errorf("%q was accepted as an occurrence id", occurrenceID)
		}
	}
}

func TestCalendarEventsService_UpdateOccurrence(t *testing.T) {
	newTitle := "Summer Friday"
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/153688907/occurrences/2026-08-21.json",
		func(t *testing.T, values url.Values) {
			t.Helper()
			for field, want := range map[string]string{
				"calendar_event[summary]": "Summer Friday",
				"apply_to_future":         "0",
				"repeat_frequency":        "custom",
			} {
				if got := values.Get(field); got != want {
					t.Errorf("%s = %q, want %q", field, got, want)
				}
			}
		},
		200, `{"id": 153688908, "title": "Summer Friday", "type": "Calendar::Event"}`,
	)

	occurrence, err := ParseOccurrenceID("153688907_2026-08-21")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	recording, err := client.CalendarEvents().UpdateOccurrence(context.Background(), occurrence, OccurrenceScopeThisEvent,
		UpdateCalendarEventOccurrenceParams{
			UpdateCalendarEventParams: UpdateCalendarEventParams{Title: &newTitle},
		})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if idOf(recording.Id) != 153688908 {
		t.Errorf("expected the realized occurrence, got %d", recording.Id)
	}
}

// Naming no frequency has to mean "leave the series alone", because HEY reads a silent update as
// "stop repeating" and cancels every other occurrence.
func TestCalendarEventsService_UpdateOccurrence_KeepsTheSeriesRepeating(t *testing.T) {
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s/occurrences/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			if got := values.Get("repeat_frequency"); got != "custom" {
				t.Errorf("repeat_frequency = %q, want custom", got)
			}
		},
		200, `{"id": 153688908, "type": "Calendar::Event"}`,
	)

	_, err := client.CalendarEvents().UpdateOccurrence(context.Background(),
		EventOccurrence{EventID: 153688907, Date: time.Date(2026, 8, 21, 0, 0, 0, 0, time.UTC)},
		OccurrenceScopeThisEvent, UpdateCalendarEventOccurrenceParams{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCalendarEventsService_UpdateOccurrence_ThisAndFollowing(t *testing.T) {
	startTime := "10:30"
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s/occurrences/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			for field, want := range map[string]string{
				"apply_to_future":                "1",
				"repeat_frequency":               "every_week",
				"calendar_event[starts_at_time]": "10:30:00",
			} {
				if got := values.Get(field); got != want {
					t.Errorf("%s = %q, want %q", field, got, want)
				}
			}
		},
		200, `{"id": 153688908, "type": "Calendar::Event"}`,
	)

	_, err := client.CalendarEvents().UpdateOccurrence(context.Background(),
		EventOccurrence{EventID: 153688907, Date: time.Date(2026, 8, 21, 0, 0, 0, 0, time.UTC)},
		OccurrenceScopeThisAndFollowing, UpdateCalendarEventOccurrenceParams{
			UpdateCalendarEventParams: UpdateCalendarEventParams{
				StartTime: &startTime,
				Repeat:    &RepeatParams{Frequency: RepeatEveryWeek},
			},
		})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// HEY makes a "this and following" edit by recording a new series, and then renders the
// occurrence the request addressed. When that day was never realized HEY never saved it, so the
// answer's id is null. The edit was made: the update is a success, read with a nil Id, not an API
// error that invites sending the edit again.
func TestCalendarEventsService_UpdateOccurrence_AnUnsavedOccurrenceIsASuccess(t *testing.T) {
	startTime := "10:30"
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s/occurrences/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			if got := values.Get("apply_to_future"); got != "1" {
				t.Errorf("apply_to_future = %q, want 1", got)
			}
		},
		200, `{"id": null, "parent_id": 153688907, "title": "Standup", "all_day": false, "recurring": false, "type": "Calendar::Event", "occurrence_id": "153688907_2026-08-21", "starts_at": "2026-08-21T16:30:00Z", "ends_at": "2026-08-21T17:00:00Z"}`,
	)

	recording, err := client.CalendarEvents().UpdateOccurrence(context.Background(),
		EventOccurrence{EventID: 153688907, Date: time.Date(2026, 8, 21, 0, 0, 0, 0, time.UTC)},
		OccurrenceScopeThisAndFollowing, UpdateCalendarEventOccurrenceParams{
			UpdateCalendarEventParams: UpdateCalendarEventParams{StartTime: &startTime},
		})
	if err != nil {
		t.Fatalf("expected the edit HEY made to be a success, got %v", err)
	}
	if recording == nil || recording.Id != nil || recording.Type != "Calendar::Event" {
		t.Fatalf("expected the unsaved occurrence with a nil Id, got %+v", recording)
	}
	if recording.OccurrenceId != "153688907_2026-08-21" {
		t.Errorf("expected the occurrence the request addressed, got %q", recording.OccurrenceId)
	}
}

// assertFormFields checks the fields a write is expected to carry, and that the ones it is
// expected to leave out are absent — for the content and countdown parameters an absent key and
// an empty one mean different things to HEY.
func assertFormFields(t *testing.T, values url.Values, want map[string]string, absent ...string) {
	t.Helper()
	for field, wanted := range want {
		if got := values.Get(field); got != wanted {
			t.Errorf("%s = %q, want %q", field, got, wanted)
		}
	}
	for _, field := range absent {
		if values.Has(field) {
			t.Errorf("%s was sent as %q, want it left out", field, values.Get(field))
		}
	}
}

func TestCalendarEventsService_Create_WithContentAndGuests(t *testing.T) {
	client := newFormJSONTestClient(t, "POST", "/calendar/events.json",
		func(t *testing.T, values url.Values) {
			t.Helper()
			assertFormFields(t, values, map[string]string{
				"calendar_event[description]":                     "<div>Bring the <strong>roadmap</strong>.</div>",
				"calendar_event[location]":                        "Meeting Room 2",
				"calendar_event[url]":                             "https://meet.google.com/abc-defg-hij",
				"calendar_event[entry_id]":                        "884213",
				"calendar_event[highlighted]":                     "1",
				"calendar_event[highlight_id]":                    "",
				"countdown_interval_duration_value":               "2",
				"countdown_interval_duration_unit":                "604800",
				"repeat_frequency":                                "every_other_week",
				"calendar_recurrence_schedule[recurs_until_type]": "date",
				"calendar_recurrence_schedule[recurs_until_date]": "2026-12-18",
			}, "calendar_recurrence_schedule[recurs_count]")

			guests := values["calendar_event[attendance_email_addresses][]"]
			if len(guests) != 2 || guests[0] != "marta.kowalska@example.com" || guests[1] != "yusuf.demir@example.org" {
				t.Errorf("guest list = %v", guests)
			}
		},
		201, calendarEventJSON,
	)

	circled := true
	_, err := client.CalendarEvents().Create(context.Background(), CreateCalendarEventParams{
		CalendarID: 1,
		Title:      "Quarterly roadmap review",
		StartsAt:   "2026-09-10",
		AllDay:     true,
		Content: EventContentParams{
			Notes:    "<div>Bring the <strong>roadmap</strong>.</div>",
			Location: "Meeting Room 2",
			Link:     "https://meet.google.com/abc-defg-hij",
			EntryID:  884213,
		},
		Attendees:   []string{"marta.kowalska@example.com", "yusuf.demir@example.org"},
		Highlighted: &circled,
		Countdown:   CountdownParams{Value: 2, Unit: CountdownUnitWeeks},
		Repeat: &RepeatParams{
			Frequency: RepeatEveryOtherWeek,
			Until:     RepeatUntilDate,
			UntilDate: "2026-12-18",
			Count:     9,
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// HEY defaults all four content fields to nothing on every write, so an update that only means to
// move an event still has to say what its notes are. Sending them empty is the SDK being honest
// about that rather than pretending the fields were left alone.
func TestCalendarEventsService_Update_SendsTheWholeContentEveryTime(t *testing.T) {
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			assertFormFields(t, values, map[string]string{
				"calendar_event[starts_at]":   "2026-09-11",
				"calendar_event[description]": "",
				"calendar_event[location]":    "",
				"calendar_event[url]":         "",
				"calendar_event[entry_id]":    "",
			})
		},
		200, `{"id": 99, "type": "Calendar::Event"}`,
	)

	startsAt := "2026-09-11"
	_, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{
		StartsAt: &startsAt,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// Turning the circle off needs the empty highlight_id: without it HEY reads highlighted=0 as a
// request to build a highlight, which turns the circle on. It goes out with the flag either way.
func TestCalendarEventsService_Update_Highlighted(t *testing.T) {
	for circled, wantFlag := range map[bool]string{true: "1", false: "0"} {
		client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
			func(t *testing.T, values url.Values) {
				t.Helper()
				assertFormFields(t, values, map[string]string{
					"calendar_event[highlighted]":  wantFlag,
					"calendar_event[highlight_id]": "",
				})
			},
			200, `{"id": 99, "type": "Calendar::Event"}`,
		)

		_, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{
			Highlighted: &circled,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

// Nothing is sent for the circle when nobody asked about it, because HEY only reads the flag when
// it is submitted.
func TestCalendarEventsService_Update_LeavesTheCircleAloneUnasked(t *testing.T) {
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			assertFormFields(t, values, nil,
				"calendar_event[highlighted]", "calendar_event[highlight_id]")
		},
		200, `{"id": 99, "type": "Calendar::Event"}`,
	)

	_, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// The zero countdown sends no countdown at all, which is how HEY is told to delete it. There is no
// third state, so this is the same request as one that never had a countdown in mind.
func TestCalendarEventsService_Update_ZeroCountdownSendsNothing(t *testing.T) {
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			assertFormFields(t, values, nil,
				"countdown_interval_duration_value", "countdown_interval_duration_unit")
		},
		200, `{"id": 99, "type": "Calendar::Event"}`,
	)

	_, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A countdown with no unit named is counted in days, which is the web app's own default.
func TestCalendarEventsService_Update_CountdownDefaultsToDays(t *testing.T) {
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			assertFormFields(t, values, map[string]string{
				"countdown_interval_duration_value": "10",
				"countdown_interval_duration_unit":  "86400",
			})
		},
		200, `{"id": 99, "type": "Calendar::Event"}`,
	)

	_, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{
		Countdown: CountdownParams{Value: 10},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A nil guest list leaves the roster alone; an empty one clears it, and needs a blank value on
// the wire to say so, since a form cannot carry an empty array.
func TestCalendarEventsService_Update_Attendees(t *testing.T) {
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			assertFormFields(t, values, nil, "calendar_event[attendance_email_addresses][]")
		},
		200, `{"id": 99, "type": "Calendar::Event"}`,
	)

	_, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	client = newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			guests := values["calendar_event[attendance_email_addresses][]"]
			if len(guests) != 1 || guests[0] != "" {
				t.Errorf("guest list = %v, want a single blank so HEY sees the key", guests)
			}
		},
		200, `{"id": 99, "type": "Calendar::Event"}`,
	)

	_, err = client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{
		Attendees: []string{},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A count-limited recurrence sends the count and no until-date, since HEY reads only the one
// matching the type.
func TestCalendarEventsService_Update_RepeatUntilCount(t *testing.T) {
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			assertFormFields(t, values, map[string]string{
				"repeat_frequency": "every_weekday",
				"calendar_recurrence_schedule[recurs_until_type]": "count",
				"calendar_recurrence_schedule[recurs_count]":      "12",
			}, "calendar_recurrence_schedule[recurs_until_date]")
		},
		200, `{"id": 99, "type": "Calendar::Event"}`,
	)

	_, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{
		Repeat: &RepeatParams{Frequency: RepeatEveryWeekday, Until: RepeatUntilCount, Count: 12},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A whole-event update that says nothing about the recurrence leaves it alone — the one place
// where the occurrence update reads the same silence differently.
func TestCalendarEventsService_Update_WithoutRepeatLeavesTheScheduleAlone(t *testing.T) {
	client := newFormJSONTestClient(t, "PATCH", "/calendar/events/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			assertFormFields(t, values, nil, "repeat_frequency")
		},
		200, `{"id": 99, "type": "Calendar::Event"}`,
	)

	_, err := client.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A delete carries no body, so the scope rides in the query string, as it does in HEY's own
// occurrence links. Both scopes are sent explicitly: the narrower one is the zero value, and
// leaving it off would rely on the server's default instead of stating it.
func TestCalendarEventsService_DeleteOccurrence(t *testing.T) {
	for scope, wantApplyToFuture := range map[OccurrenceScope]string{
		OccurrenceScopeThisEvent:        "false",
		OccurrenceScopeThisAndFollowing: "true",
	} {
		client, gotQuery := newNoContentTestClient(t, "DELETE", "/calendar/events/153688907/occurrences/2026-08-21.json")

		err := client.CalendarEvents().DeleteOccurrence(context.Background(),
			EventOccurrence{EventID: 153688907, Date: time.Date(2026, 8, 21, 0, 0, 0, 0, time.UTC)}, scope)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := gotQuery.Get("apply_to_future"); got != wantApplyToFuture {
			t.Errorf("apply_to_future = %q, want %q for %s", got, wantApplyToFuture, scope)
		}
	}
}

// --- Designations ---

func TestDesignationsService_Create(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "POST", "/boxes/%s/designations.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			contactID, ok := body["contact_id"].(float64)
			if !ok || int64(contactID) != 42 {
				t.Errorf("expected contact_id 42, got %v", body["contact_id"])
			}
		},
		``,
	)

	err := client.Designations().Create(context.Background(), 5, 42)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDesignationsService_Destroy(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "DELETE" {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		if !pathMatch("/boxes/%s/designations/%s.json", r.URL.Path) {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.WriteHeader(204)
	}))
	defer server.Close()

	cfg := &Config{BaseURL: server.URL}
	client := NewClient(cfg, &StaticTokenProvider{Token: "test-token"})

	err := client.Designations().Destroy(context.Background(), 5, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- Extenzions ---

func TestExtenzionsService_List(t *testing.T) {
	navigationJSON := `{
		"items": [
			{"title": "Imbox", "app_url": "https://app.hey.com/imbox"},
			{"title": "Extensions", "menu_items": [
				{"title": "All Extensions", "app_url": "https://app.hey.com/accounts/1/domains/extenzions"},
				{"title": "sales", "app_url": "https://app.hey.com/contacts/10"},
				{"title": "support", "app_url": "https://app.hey.com/contacts/20"}
			]}
		]
	}`

	client := newServiceTestClient(t, map[string]string{
		"/my/navigation.json": navigationJSON,
	})

	result, err := client.Extenzions().List(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 extenzions, got %d", len(result))
	}
	if result[0].ID != 10 || result[0].Name != "sales" {
		t.Errorf("expected sales with ID 10, got %s with ID %d", result[0].Name, result[0].ID)
	}
	if result[1].ID != 20 || result[1].Name != "support" {
		t.Errorf("expected support with ID 20, got %s with ID %d", result[1].Name, result[1].ID)
	}
}

func TestExtenzionsService_Create(t *testing.T) {
	client := newFormJSONTestClient(t, "POST", "/accounts/%s/domains/extenzions.json",
		func(t *testing.T, values url.Values) {
			t.Helper()
			if values.Get("extenzion[name]") != "sales" {
				t.Errorf("expected name 'sales', got %s", values.Get("extenzion[name]"))
			}
			members := values["extenzion[members][]"]
			if len(members) != 1 || members[0] != "jane.dawson@example.com" {
				t.Errorf("expected members [jane.dawson@example.com], got %v", members)
			}
		},
		201, `{"id": 55, "name": "sales", "app_url": "https://app.hey.com/contacts/10"}`,
	)

	extenzion, err := client.Extenzions().Create(context.Background(), 1, CreateExtenzionParams{
		Name:    "sales",
		Members: []string{"jane.dawson@example.com"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// The id is the contact's, out of app_url — the payload's own id belongs to the
	// Extenzion record, which no write endpoint takes.
	if extenzion.ID != 10 {
		t.Errorf("expected ID 10, got %d", extenzion.ID)
	}
	if extenzion.Name != "sales" {
		t.Errorf("expected the name, got %q", extenzion.Name)
	}
	if extenzion.AppURL != "https://app.hey.com/contacts/10" {
		t.Errorf("expected the app URL, got %q", extenzion.AppURL)
	}
}

// A server without the JSON create branch redirects to the extensions page, which names
// nothing about the new extension.
func TestExtenzionsService_Create_ARedirectIsAnError(t *testing.T) {
	client := newFormTestClient(t, "POST", "/accounts/%s/domains/extenzions.json", nil, "/accounts/1/domains/extenzions")

	extenzion, err := client.Extenzions().Create(context.Background(), 1, CreateExtenzionParams{Name: "sales"})
	assertFormWriteRefused(t, err, 302)
	if extenzion != nil {
		t.Errorf("expected no extension back, got %+v", extenzion)
	}
}

func TestExtenzionsService_Update(t *testing.T) {
	client := newFormJSONTestClient(t, "PATCH", "/accounts/%s/domains/extenzions/%s",
		func(t *testing.T, values url.Values) {
			t.Helper()
			if values.Get("extenzion[name]") != "support" {
				t.Errorf("expected name 'support', got %s", values.Get("extenzion[name]"))
			}
		},
		200, `{"id": 55, "name": "support", "app_url": "https://app.hey.com/contacts/10"}`,
	)

	extenzion, err := client.Extenzions().Update(context.Background(), 1, 10, UpdateExtenzionParams{
		Name: "support",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if extenzion.ID != 10 {
		t.Errorf("expected ID 10, got %d", extenzion.ID)
	}
	if extenzion.Name != "support" {
		t.Errorf("expected the new name, got %q", extenzion.Name)
	}
}

func TestExtenzionsService_Update_ARedirectIsAnError(t *testing.T) {
	client := newFormTestClient(t, "PATCH", "/accounts/%s/domains/extenzions/%s", nil, "/accounts/1/domains/extenzions")

	extenzion, err := client.Extenzions().Update(context.Background(), 1, 10, UpdateExtenzionParams{Name: "support"})
	assertFormWriteRefused(t, err, 302)
	if extenzion != nil {
		t.Errorf("expected no extension back, got %+v", extenzion)
	}
}

func TestExtenzionsService_Delete(t *testing.T) {
	client, _ := newNoContentTestClient(t, "DELETE", "/accounts/1/domains/extenzions/10.json")

	err := client.Extenzions().Delete(context.Background(), 1, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- FormResponse ---

func TestFormResponse_ExtractID(t *testing.T) {
	tests := []struct {
		name     string
		location string
		wantID   int64
		wantErr  bool
	}{
		{"simple path", "/calendar/events/42", 42, false},
		{"full URL", "https://app.hey.com/calendar/events/99", 99, false},
		{"trailing slash", "/calendar/events/7/", 7, false},
		{"no ID", "/calendar", 0, true},
		{"empty", "", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &FormResponse{Location: tt.location, StatusCode: 302}
			id, err := resp.ExtractID()
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if id != tt.wantID {
				t.Errorf("expected %d, got %d", tt.wantID, id)
			}
		})
	}
}

// --- Helpers for the 1.0 coverage pass ---

// newRequestTestClient serves a single endpoint and hands the whole request to the test, so
// query strings and bodies alike can be asserted on.
func newRequestTestClient(t *testing.T, wantMethod, wantPath string, inspect func(t *testing.T, r *http.Request), status int, responseJSON string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != wantMethod {
			t.Errorf("expected %s, got %s", wantMethod, r.Method)
		}
		if !pathMatch(wantPath, r.URL.Path) {
			t.Errorf("expected path matching %s, got %s", wantPath, r.URL.Path)
		}
		if inspect != nil {
			inspect(t, r)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if responseJSON != "" {
			w.Write([]byte(responseJSON))
		}
	}))
	t.Cleanup(server.Close)

	cfg := &Config{BaseURL: server.URL}
	return NewClient(cfg, &StaticTokenProvider{Token: "test-token"},
		WithMaxRetries(0),
		WithBaseDelay(1*time.Millisecond),
		WithMaxJitter(1*time.Millisecond),
	)
}

// requestBody parses a request's JSON body for assertions.
func requestBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	data, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("failed to read request body: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("failed to parse request body: %v", err)
	}
	return body
}

// --- Postings, bulk ---

func TestPostingsService_MarkSpam(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/postings/spam.json", nil, 204, "")

	if err := client.Postings().MarkSpam(context.Background(), 3); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPostingsService_BoxGroupMembership(t *testing.T) {
	adder := newRequestTestClient(t, "POST", "/postings/box_groups.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		body := requestBody(t, r)
		if fmt.Sprint(body["box_id"]) != "5" || fmt.Sprint(body["box_group_id"]) != "9" {
			t.Errorf("expected box 5 and group 9, got %v and %v", body["box_id"], body["box_group_id"])
		}
	}, 201, "")
	if err := adder.Postings().AddToBoxGroup(context.Background(), 5, 9, 1); err != nil {
		t.Fatalf("unexpected error adding: %v", err)
	}

	remover := newRequestTestClient(t, "DELETE", "/postings/box_groups.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if got := r.URL.Query().Get("posting_ids"); got != "1" {
			t.Errorf("expected posting_ids 1, got %q", got)
		}
	}, 204, "")
	if err := remover.Postings().RemoveFromBoxGroup(context.Background(), 1); err != nil {
		t.Fatalf("unexpected error removing: %v", err)
	}
}

func TestPostingsService_FileAndUnfile(t *testing.T) {
	filer := newRequestTestClient(t, "POST", "/postings/filings.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if body := requestBody(t, r); fmt.Sprint(body["folder_id"]) != "12" {
			t.Errorf("expected folder_id 12, got %v", body["folder_id"])
		}
	}, 201, "")
	if err := filer.Postings().File(context.Background(), 12, 1); err != nil {
		t.Fatalf("unexpected error filing: %v", err)
	}

	unfiler := newRequestTestClient(t, "DELETE", "/postings/filings.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if got := r.URL.Query().Get("folder_id"); got != "12" {
			t.Errorf("expected folder_id 12, got %q", got)
		}
	}, 204, "")
	if err := unfiler.Postings().Unfile(context.Background(), 12, 1); err != nil {
		t.Fatalf("unexpected error unfiling: %v", err)
	}
}

func TestPostingsService_UnfileEveryLabel(t *testing.T) {
	client := newRequestTestClient(t, "DELETE", "/postings/filings.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if r.URL.Query().Has("folder_id") {
			t.Error("expected folder_id to be left out when removing every label")
		}
	}, 204, "")

	if err := client.Postings().Unfile(context.Background(), 0, 1); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPostingsService_CreateFolder(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/postings/folders.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		folder, ok := requestBody(t, r)["folder"].(map[string]any)
		if !ok {
			t.Fatal("missing folder wrapper")
		}
		if folder["name"] != "Receipts" {
			t.Errorf("expected name Receipts, got %v", folder["name"])
		}
	}, 201, "")

	if err := client.Postings().CreateFolder(context.Background(), "Receipts", 1); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPostingsService_BubbleUp(t *testing.T) {
	canceller := newRequestTestClient(t, "DELETE", "/postings/bubble_up.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if got := r.URL.Query().Get("posting_ids"); got != "1,2" {
			t.Errorf("expected posting_ids 1,2, got %q", got)
		}
	}, 204, "")
	if err := canceller.Postings().CancelBubbleUp(context.Background(), 1, 2); err != nil {
		t.Fatalf("unexpected error cancelling: %v", err)
	}

	bubbler := newRequestTestClient(t, "POST", "/postings/bulk_bubble_up_now.json", nil, 204, "")
	if err := bubbler.Postings().BubbleUpNow(context.Background(), 1, 2); err != nil {
		t.Fatalf("unexpected error bubbling: %v", err)
	}
}

// --- Topics, status and moves ---

func TestTopicsService_Trash(t *testing.T) {
	client := newRequestTestClient(t, "PUT", "/topics/%s/status/trashed.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if got := r.URL.Query().Get("confirm_destroy"); got != "1" {
			t.Errorf("expected confirm_destroy 1, got %q", got)
		}
	}, 204, "")

	if err := client.Topics().Trash(context.Background(), 4471829, true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTopicsService_TrashWithoutConfirmation(t *testing.T) {
	client := newRequestTestClient(t, "PUT", "/topics/%s/status/trashed.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if r.URL.Query().Has("confirm_destroy") {
			t.Error("expected confirm_destroy to be left out")
		}
	}, 204, "")

	if err := client.Topics().Trash(context.Background(), 4471829, false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTopicsService_CreateComment(t *testing.T) {
	var sent generated.CreateTopicCommentRequestContent
	client := newJSONWriteTestClient(t, http.MethodPost, "/topics/4471829/comments.json", &sent, http.StatusCreated,
		`{"id":1019246358,"kind":"comment","topic_id":4471829,"summary":"Can you take a look at the spine?",`+
			`"creator":{"id":197214974,"name":"Jason Fried","email_address":"jason@example.com"},`+
			`"app_url":"https://app.hey.com/topics/4471829#__entry_1019246358",`+
			`"created_at":"2026-10-01T16:59:04.735Z","content":"<div>Can you take a look at the <strong>spine</strong>?</div>",`+
			`"visible_to":[{"id":140958377,"name":"Andrea LaRowe","email_address":"andrea@example.com"}],"collection_only":false}`)

	entry, err := client.Topics().CreateComment(context.Background(), 4471829, "<div>Can you take a look at the <strong>spine</strong>?</div>")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sent.Comment.Content != "<div>Can you take a look at the <strong>spine</strong>?</div>" {
		t.Errorf("expected the content under comment, got %q", sent.Comment.Content)
	}
	if entry == nil || entry.Id != 1019246358 || entry.Kind != "comment" || entry.TopicId != 4471829 {
		t.Fatalf("expected the created note, got %+v", entry)
	}
	if entry.Creator.Name != "Jason Fried" || entry.Content == "" || entry.CreatedAt.IsZero() {
		t.Errorf("expected the creator, content and timestamp decoded, got %+v", entry)
	}
	if len(entry.VisibleTo) != 1 || entry.VisibleTo[0].Name != "Andrea LaRowe" || entry.CollectionOnly {
		t.Errorf("expected the note's audience decoded, got %+v / %v", entry.VisibleTo, entry.CollectionOnly)
	}
}

func TestTopicsService_GetCommentAudience(t *testing.T) {
	client := newJSONWriteTestClient(t, http.MethodGet, "/topics/4471829/comments/new.json", nil, http.StatusOK,
		`{"visible_to":[{"id":140958377,"name":"Andrea LaRowe","email_address":"andrea@example.com"},`+
			`{"id":197214974,"name":"Jason Fried","email_address":"jason@example.com"}],"collection_only":false}`)

	audience, err := client.Topics().GetCommentAudience(context.Background(), 4471829)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(audience.VisibleTo) != 2 || audience.VisibleTo[1].EmailAddress != "jason@example.com" || audience.CollectionOnly {
		t.Errorf("expected two teammates on a thread outside a collection, got %+v", audience)
	}
}

func TestTopicsService_GetCommentAudienceForANoteToSelf(t *testing.T) {
	client := newJSONStatusTestClient(t, http.StatusOK, `{"visible_to":[],"collection_only":true}`)

	audience, err := client.Topics().GetCommentAudience(context.Background(), 4471829)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if audience.VisibleTo == nil || len(audience.VisibleTo) != 0 || !audience.CollectionOnly {
		t.Errorf("expected an empty, non-nil audience on a collection, got %+v", audience)
	}
}

func TestTopicsService_GetCommentAudienceNotFound(t *testing.T) {
	client := newJSONStatusTestClient(t, http.StatusNotFound, `{"error":"Not found"}`)

	_, err := client.Topics().GetCommentAudience(context.Background(), 4471829)

	var heyErr *Error
	if !errors.As(err, &heyErr) || heyErr.Code != CodeNotFound {
		t.Fatalf("expected a not found error, got %v", err)
	}
}

func TestTopicsService_CreateCommentWithoutTheNote(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><body>Imbox</body></html>"))
	}))
	t.Cleanup(server.Close)
	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))

	entry, err := client.Topics().CreateComment(context.Background(), 4471829, "<div>Following up</div>")

	var heyErr *Error
	if !errors.As(err, &heyErr) || heyErr.Code != CodeAPI || heyErr.HTTPStatus != http.StatusOK {
		t.Fatalf("expected an API error for a success without the note, got %v", err)
	}
	if entry != nil {
		t.Errorf("expected no entry, got %+v", entry)
	}
}

func TestTopicsService_CreateCommentInvalid(t *testing.T) {
	client := newJSONStatusTestClient(t, http.StatusUnprocessableEntity, `{"errors":["Content can't be blank"]}`)

	entry, err := client.Topics().CreateComment(context.Background(), 4471829, "")

	var heyErr *Error
	if !errors.As(err, &heyErr) || heyErr.Code != CodeValidation {
		t.Fatalf("expected a validation error, got %v", err)
	}
	if heyErr.Message != "Content can't be blank" {
		t.Errorf("expected the server's own message, got %q", heyErr.Message)
	}
	if entry != nil {
		t.Errorf("expected no entry, got %+v", entry)
	}
}

func TestTopicsService_CreateCommentNotFound(t *testing.T) {
	client := newJSONStatusTestClient(t, http.StatusNotFound, `{"error":"Not found"}`)

	_, err := client.Topics().CreateComment(context.Background(), 4471829, "<div>Following up</div>")

	var heyErr *Error
	if !errors.As(err, &heyErr) || heyErr.Code != CodeNotFound || heyErr.HTTPStatus != http.StatusNotFound {
		t.Fatalf("expected a not found error, got %v", err)
	}
}

func TestTopicsService_RestoreAndHam(t *testing.T) {
	restorer := newRequestTestClient(t, "PUT", "/topics/%s/status/active.json", nil, 204, "")
	if err := restorer.Topics().Restore(context.Background(), 1); err != nil {
		t.Fatalf("unexpected error restoring: %v", err)
	}

	hammer := newRequestTestClient(t, "PUT", "/topics/%s/status/ham.json", nil, 204, "")
	if err := hammer.Topics().MarkHam(context.Background(), 1); err != nil {
		t.Fatalf("unexpected error hamming: %v", err)
	}
}

func TestTopicsService_EmptyTrashAndSpam(t *testing.T) {
	trash := newRequestTestClient(t, "DELETE", "/topics/trash/all.json", nil, 204, "")
	if err := trash.Topics().EmptyTrash(context.Background()); err != nil {
		t.Fatalf("unexpected error emptying trash: %v", err)
	}

	spam := newRequestTestClient(t, "DELETE", "/topics/spam/all.json", nil, 204, "")
	if err := spam.Topics().EmptySpam(context.Background()); err != nil {
		t.Fatalf("unexpected error emptying spam: %v", err)
	}

	one := newRequestTestClient(t, "POST", "/topics/%s/spam_deletion.json", nil, 204, "")
	if err := one.Topics().DeleteSpam(context.Background(), 1); err != nil {
		t.Fatalf("unexpected error deleting a spam thread: %v", err)
	}
}

func TestContactsService_EraseScreenedOut(t *testing.T) {
	client := newRequestTestClient(t, "DELETE", "/contacts/denied.json", nil, 204, "")
	if err := client.Contacts().EraseScreenedOut(context.Background()); err != nil {
		t.Fatalf("unexpected error erasing Screened Out: %v", err)
	}
}

func TestTopicsService_Move(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/topics/%s/moves.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if body := requestBody(t, r); fmt.Sprint(body["box_id"]) != "88" {
			t.Errorf("expected box_id 88, got %v", body["box_id"])
		}
	}, 201, "")

	if err := client.Topics().Move(context.Background(), 4471829, 88); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- Entries ---

func TestEntriesService_MarkSpam(t *testing.T) {
	client := newRequestTestClient(t, "PUT", "/entries/%s/status/spam.json", nil, 204, "")

	if err := client.Entries().MarkSpam(context.Background(), 5512); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEntriesService_NewForward(t *testing.T) {
	client := newRequestTestClient(t, "GET", "/entries/%s/forwards/new.json", nil, 200,
		`{"url":"https://app.hey.com/messages","subject":"Fwd: Quarterly planning","content":"<div>quoted</div>","is_reply":false}`)

	draft, err := client.Entries().NewForward(context.Background(), 5512)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if draft.Subject != "Fwd: Quarterly planning" {
		t.Errorf("expected the forwarded subject, got %q", draft.Subject)
	}
	if draft.Url != "https://app.hey.com/messages" {
		t.Errorf("expected the compose URL, got %q", draft.Url)
	}
}

// --- Contacts, bundles and screening ---

func TestContactsService_BundleAndUnbundle(t *testing.T) {
	bundler := newRequestTestClient(t, "POST", "/contacts/%s/bundle.json", nil, 201, "")
	if err := bundler.Contacts().Bundle(context.Background(), 91824); err != nil {
		t.Fatalf("unexpected error bundling: %v", err)
	}

	unbundler := newRequestTestClient(t, "DELETE", "/contacts/%s/bundle.json", nil, 204, "")
	if err := unbundler.Contacts().Unbundle(context.Background(), 91824); err != nil {
		t.Fatalf("unexpected error unbundling: %v", err)
	}
}

func TestContactsService_Screen(t *testing.T) {
	client := newRequestTestClient(t, "PATCH", "/contacts/%s/clearance.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if body := requestBody(t, r); body["status"] != string(ClearanceDenied) {
			t.Errorf("expected status denied, got %v", body["status"])
		}
	}, 204, "")

	if err := client.Contacts().Screen(context.Background(), 91824, ClearanceDenied); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestContactsService_ScreenRejectsUnknownStatus(t *testing.T) {
	client := newRequestTestClient(t, "PATCH", "/contacts/%s/clearance.json", nil, 204, "")

	err := client.Contacts().Screen(context.Background(), 91824, "maybe")
	if err == nil {
		t.Fatal("expected an error for an unknown clearance status")
	}
	if AsError(err).Code != CodeValidation {
		t.Errorf("expected a validation error, got %v", err)
	}
}

func TestContactsService_Clearances(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/clearances.json": `{"pending_clearances_count":3,"signed_stream_name":"abc"}`,
	})

	summary, err := client.Contacts().Clearances(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if summary.PendingClearancesCount != 3 {
		t.Errorf("expected 3 pending clearances, got %d", summary.PendingClearancesCount)
	}
}

// --- Boxes, groups and observation ---

func TestBoxesService_GetPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/boxes/5.json" {
			t.Errorf("path = %q, want /boxes/5.json", r.URL.Path)
		}
		if page := r.URL.Query().Get("page"); page != "current-cursor" {
			t.Errorf("page = %q, want current-cursor", page)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Total-Count", "214")
		w.Header().Set("Link", `<http://`+r.Host+`/boxes/5.json?page=next-cursor>; rel="next"`)
		_, _ = io.WriteString(w, `{"id":5,"name":"Imbox","postings":[{"id":1,"kind":"topic"}]}`)
	}))
	t.Cleanup(server.Close)

	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))
	cursor := "current-cursor"
	page, err := client.Boxes().GetPage(context.Background(), 5, &generated.GetBoxParams{Page: &cursor})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if page.Box == nil || page.Box.Name != "Imbox" || len(page.Box.Postings) != 1 || page.TotalCount != 214 || page.NextPage != "next-cursor" {
		t.Errorf("unexpected box page: %+v", page)
	}
}

// The last page carries no Link header, which is how a caller walking a box is told to
// stop asking for more.
func TestBoxesService_GetPageOnLastPage(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/boxes/%s": `{"id":5,"name":"Imbox","postings":[{"id":1,"kind":"topic"}]}`,
	})

	page, err := client.Boxes().GetPage(context.Background(), 5, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if page.NextPage != "" {
		t.Errorf("next page = %q, want none", page.NextPage)
	}
}

func TestBoxesService_ListGroups(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/boxes/%s/groups.json": `{"box_groups":[{"id":11},{"id":12}]}`,
	})

	groups, err := client.Boxes().ListGroups(context.Background(), 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(groups.BoxGroups) != 2 || groups.BoxGroups[0].Id != 11 {
		t.Errorf("expected groups 11 and 12, got %+v", groups.BoxGroups)
	}
}

func TestBoxesService_GetGroupPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/boxes/5/groups/11.json" {
			t.Errorf("path = %q, want /boxes/5/groups/11.json", r.URL.Path)
		}
		if page := r.URL.Query().Get("page"); page != "current-cursor" {
			t.Errorf("page = %q, want current-cursor", page)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Total-Count", "150")
		w.Header().Set("Link", `<http://`+r.Host+`/boxes/5/groups/11.json?page=next-cursor>; rel="next"`)
		_, _ = io.WriteString(w, `{"id":11,"box_id":5,"postings":[{"id":1,"kind":"topic","box_group_id":11}]}`)
	}))
	t.Cleanup(server.Close)

	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))
	cursor := "current-cursor"
	page, err := client.Boxes().GetGroupPage(context.Background(), 5, 11, &generated.GetBoxGroupParams{Page: &cursor})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if page.Group == nil || page.Group.Id != 11 || page.Group.BoxId != 5 || page.TotalCount != 150 || page.NextPage != "next-cursor" {
		t.Errorf("unexpected group page: %+v", page)
	}
	if len(page.Group.Postings) != 1 || page.Group.Postings[0].BoxGroupId != 11 {
		t.Errorf("unexpected postings: %+v", page.Group.Postings)
	}
}

func TestBoxesService_GetGroup(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/boxes/%s/groups/%s.json": `{"id":11,"box_id":5,"postings":[]}`,
	})

	group, err := client.Boxes().GetGroup(context.Background(), 5, 11, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if group.Id != 11 || len(group.Postings) != 0 {
		t.Errorf("expected empty group 11, got %+v", group)
	}
}

func TestBoxesService_CreateGroup(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/boxes/%s/groups.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if body := requestBody(t, r); fmt.Sprint(body["posting_ids"]) != "[1 2]" {
			t.Errorf("expected posting_ids [1 2], got %v", body["posting_ids"])
		}
	}, 200, `{"id":11}`)

	group, err := client.Boxes().CreateGroup(context.Background(), 5, []int64{1, 2})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if group.Id != 11 {
		t.Errorf("expected group 11, got %d", group.Id)
	}
}

func TestBoxesService_DeleteGroup(t *testing.T) {
	client := newRequestTestClient(t, "DELETE", "/boxes/%s/groups/%s.json", nil, 204, "")

	if err := client.Boxes().DeleteGroup(context.Background(), 5, 11); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBoxesService_MarkSeen(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/boxes/%s/observation.json", nil, 201, "")

	if err := client.Boxes().MarkSeen(context.Background(), 5); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- Folders ---

func TestFoldersService_Get(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/folders/%s": `{"id":12,"name":"Receipts","postings":[{"id":1,"kind":"topic"}]}`,
	})

	folder, err := client.Folders().Get(context.Background(), 12, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if folder.Name != "Receipts" || len(folder.Postings) != 1 {
		t.Errorf("expected Receipts with one posting, got %+v", folder)
	}
}

func TestFoldersService_GetPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/folders/12.json" {
			t.Errorf("path = %q, want /folders/12.json", r.URL.Path)
		}
		if page := r.URL.Query().Get("page"); page != "current-cursor" {
			t.Errorf("page = %q, want current-cursor", page)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Total-Count", "42")
		w.Header().Set("Link", `<http://`+r.Host+`/folders/12.json?page=next-cursor>; rel="next"`)
		_, _ = io.WriteString(w, `{"id":12,"name":"Receipts","postings":[{"id":1,"kind":"topic"}]}`)
	}))
	t.Cleanup(server.Close)

	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))
	cursor := "current-cursor"
	page, err := client.Folders().GetPage(context.Background(), 12, &generated.GetFolderParams{Page: &cursor})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if page.Folder == nil || page.Folder.Name != "Receipts" || page.TotalCount != 42 || page.NextPage != "next-cursor" {
		t.Errorf("unexpected folder page: %+v", page)
	}
}

func TestGearedPageFromLink(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{name: "single next link", header: `<https://app.hey.com/folders/12.json?page=next>; rel="next"`, want: "next"},
		{name: "next link last", header: `<https://app.hey.com/folders/12.json?page=previous>; rel="prev", <https://app.hey.com/folders/12.json?page=a,b>; rel="next"`, want: "a,b"},
		{name: "next link first", header: `<https://app.hey.com/folders/12.json?page=next>; rel="next", <https://app.hey.com/folders/12.json?page=previous>; rel="prev"`, want: "next"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gearedPageFromLink(tt.header); got != tt.want {
				t.Errorf("gearedPageFromLink(%q) = %q, want %q", tt.header, got, tt.want)
			}
		})
	}
	for _, header := range []string{"", "not a URL", `<https://app.hey.com/folders/12.json>; rel="next"`, `<https://app.hey.com/folders/12.json?page=previous>; rel="prev", <https://app.hey.com/folders/12.json?page=last>; rel="last"`} {
		if got := gearedPageFromLink(header); got != "" {
			t.Errorf("gearedPageFromLink(%q) = %q, want empty", header, got)
		}
	}
}

// --- Collections ---

func TestCollectionsService_List(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/collections.json": `[{"id":3,"name":"Kitchen remodel"}]`,
	})

	collections, err := client.Collections().List(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(*collections) != 1 || (*collections)[0].Name != "Kitchen remodel" {
		t.Errorf("expected one Kitchen remodel collection, got %+v", collections)
	}
}

func TestCollectionsService_Get(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/collections/%s": `{"id":33,"name":"Kitchen remodel","app_url":"https://app.hey.com/collections/33","postings":[{"id":91,"kind":"topic","account_id":7,"seen":true,"name":"Contractor quotes"}]}`,
	})

	collection, err := client.Collections().Get(context.Background(), 33, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if collection.Id != 33 || collection.Name != "Kitchen remodel" || len(collection.Postings) != 1 {
		t.Fatalf("unexpected collection: %+v", collection)
	}
	posting := collection.Postings[0]
	if posting.Id != 91 || posting.Kind != "topic" || posting.AccountId != 7 || !posting.Seen || posting.Name != "Contractor quotes" {
		t.Errorf("unexpected posting: %+v", posting)
	}
}

func TestCollectionsService_GetPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/collections/33.json" {
			t.Errorf("path = %q, want /collections/33.json", r.URL.Path)
		}
		if page := r.URL.Query().Get("page"); page != "current-cursor" {
			t.Errorf("page = %q, want current-cursor", page)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Total-Count", "42")
		w.Header().Set("Link", `<http://`+r.Host+`/collections/33.json?page=next-cursor>; rel="next"`)
		_, _ = io.WriteString(w, `{"id":33,"name":"Kitchen remodel","postings":[{"id":91,"kind":"topic"}]}`)
	}))
	t.Cleanup(server.Close)

	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))
	cursor := "current-cursor"
	page, err := client.Collections().GetPage(context.Background(), 33, &generated.GetCollectionParams{Page: &cursor})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if page.Collection == nil || page.Collection.Name != "Kitchen remodel" || len(page.Collection.Postings) != 1 || page.TotalCount != 42 || page.NextPage != "next-cursor" {
		t.Errorf("unexpected collection page: %+v", page)
	}
}

func TestCollectionsService_GetNotFound(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{})

	_, err := client.Collections().Get(context.Background(), 33, nil)
	if err == nil || AsError(err).Code != CodeNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestCollectionsService_Update(t *testing.T) {
	client := newRequestTestClient(t, "PATCH", "/collections/%s.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		collection, ok := requestBody(t, r)["collection"].(map[string]any)
		if !ok {
			t.Fatal("missing collection wrapper")
		}
		if collection["name"] != "Kitchen remodel 2026" {
			t.Errorf("expected the new name, got %v", collection["name"])
		}
		if _, ok := collection["summary"]; ok {
			t.Error("expected summary to be left out when unset")
		}
	}, 204, "")

	if err := client.Collections().Update(context.Background(), 3, UpdateCollectionParams{Name: "Kitchen remodel 2026"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCollectionsService_Create(t *testing.T) {
	var body string
	client := newRequestTestClient(t, "POST", "/collections.json", func(t *testing.T, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
	}, 201, `{"id":12,"name":"Kitchen remodel","app_url":"https://app.hey.com/collections/12"}`)

	collection, err := client.Collections().Create(context.Background(), CreateCollectionParams{Name: "Kitchen remodel", AccountID: 77})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if body != `{"account_id":77,"collection":{"name":"Kitchen remodel"}}` {
		t.Errorf("unexpected body %s", body)
	}
	if collection.Id != 12 || collection.Name != "Kitchen remodel" {
		t.Errorf("unexpected collection %+v", collection)
	}
}

func TestCollectionsService_CreateWithoutTheCollection(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/collections.json", nil, 204, "")

	if _, err := client.Collections().Create(context.Background(), CreateCollectionParams{Name: "Kitchen remodel"}); err == nil {
		t.Fatal("expected an error when HEY answers without the new collection")
	}
}

func TestFoldersService_Create(t *testing.T) {
	var body string
	client := newRequestTestClient(t, "POST", "/folders.json", func(t *testing.T, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
	}, 201, `{"id":31,"name":"Receipts","app_url":"https://app.hey.com/folders/31"}`)

	folder, err := client.Folders().Create(context.Background(), "Receipts")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if body != `{"folder":{"name":"Receipts"}}` {
		t.Errorf("unexpected body %s", body)
	}
	if folder.Id != 31 || folder.Name != "Receipts" {
		t.Errorf("unexpected folder %+v", folder)
	}
}

func TestFoldersService_CreateWithANameThatsTaken(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/folders.json", nil, 200, `{"id":7,"name":"Important"}`)

	folder, err := client.Folders().Create(context.Background(), "Important")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if folder.Id != 7 || folder.Name != "Important" {
		t.Errorf("unexpected folder %+v", folder)
	}
}

func TestFoldersService_CreateRefused(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/folders.json", nil, 422, `{"errors":["The label’s name is too long"]}`)

	if _, err := client.Folders().Create(context.Background(), strings.Repeat("a", 194)); err == nil {
		t.Fatal("expected HEY's refusal to be an error")
	}
}

func TestFoldersService_CreateWithoutTheFolder(t *testing.T) {
	for _, answer := range []struct {
		status int
		body   string
	}{{204, ""}, {201, "{}"}, {201, "null"}, {200, "{}"}} {
		client := newRequestTestClient(t, "POST", "/folders.json", nil, answer.status, answer.body)

		if _, err := client.Folders().Create(context.Background(), "Receipts"); err == nil {
			t.Errorf("expected an error when HEY answers %d %q without the label", answer.status, answer.body)
		}
	}
}

func TestFoldersService_Update(t *testing.T) {
	var body string
	client := newRequestTestClient(t, "PATCH", "/folders/%s.json", func(t *testing.T, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
	}, 200, `{"id":31,"name":"Receipts 2026","app_url":"https://app.hey.com/folders/31"}`)

	folder, err := client.Folders().Update(context.Background(), 31, "Receipts 2026")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if body != `{"folder":{"name":"Receipts 2026"}}` {
		t.Errorf("unexpected body %s", body)
	}
	if folder.Id != 31 || folder.Name != "Receipts 2026" {
		t.Errorf("unexpected folder %+v", folder)
	}
}

func TestFoldersService_UpdateRefused(t *testing.T) {
	client := newRequestTestClient(t, "PATCH", "/folders/%s.json", nil, 422, `{"errors":["There’s already a label with that name"]}`)

	_, err := client.Folders().Update(context.Background(), 31, "Home")
	if err == nil || !strings.Contains(err.Error(), "There’s already a label with that name") {
		t.Fatalf("expected HEY's reason in the error, got %v", err)
	}
}

func TestFoldersService_UpdateWithoutTheFolder(t *testing.T) {
	for _, answer := range []struct {
		status int
		body   string
	}{{204, ""}, {200, "{}"}, {200, "null"}} {
		client := newRequestTestClient(t, "PATCH", "/folders/%s.json", nil, answer.status, answer.body)

		if _, err := client.Folders().Update(context.Background(), 31, "Receipts"); err == nil {
			t.Errorf("expected an error when HEY answers %d %q without the label", answer.status, answer.body)
		}
	}
}

func TestCollectionsService_Delete(t *testing.T) {
	client := newRequestTestClient(t, "DELETE", "/collections/%s.json", nil, 204, "")
	if err := client.Collections().Delete(context.Background(), 55); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCollectionsService_AddAndRemoveTopic(t *testing.T) {
	collectionQuery := func(t *testing.T, r *http.Request) {
		if r.URL.Query().Get("collection_id") != "3" {
			t.Errorf("expected collection_id 3, got %q", r.URL.RawQuery)
		}
	}

	adder := newRequestTestClient(t, "POST", "/topics/%s/collecting.json", collectionQuery, 204, "")
	if err := adder.Collections().AddTopic(context.Background(), 4471829, 3); err != nil {
		t.Fatalf("unexpected error adding: %v", err)
	}

	remover := newRequestTestClient(t, "DELETE", "/topics/%s/collecting.json", collectionQuery, 204, "")
	if err := remover.Collections().RemoveTopic(context.Background(), 4471829, 3); err != nil {
		t.Fatalf("unexpected error removing: %v", err)
	}
}

// --- Stickies ---

func TestStickiesService_List(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/stickies.json": `[{"id":1,"body":"Call the plumber","size":"medium"}]`,
	})

	stickies, err := client.Stickies().List(context.Background(), 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(*stickies) != 1 || (*stickies)[0].Body != "Call the plumber" {
		t.Errorf("expected one sticky, got %+v", stickies)
	}
}

func TestStickiesService_Create(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/stickies.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		sticky, ok := requestBody(t, r)["sticky"].(map[string]any)
		if !ok {
			t.Fatal("missing sticky wrapper")
		}
		if sticky["body"] != "Call the plumber" || sticky["size"] != StickyLarge {
			t.Errorf("expected the sticky body and size, got %v", sticky)
		}
	}, 200, `{"id":1,"body":"Call the plumber","size":"large"}`)

	sticky, err := client.Stickies().Create(context.Background(), "Call the plumber", StickyLarge)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sticky.Id != 1 {
		t.Errorf("expected sticky 1, got %d", sticky.Id)
	}
}

func TestStickiesService_Update(t *testing.T) {
	client := newRequestTestClient(t, "PATCH", "/stickies/%s.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		sticky, ok := requestBody(t, r)["sticky"].(map[string]any)
		if !ok {
			t.Fatal("missing sticky wrapper")
		}
		if sticky["body"] != "Call the electrician" {
			t.Errorf("expected the new body, got %v", sticky["body"])
		}
		if _, ok := sticky["size"]; ok {
			t.Error("expected size to be left out when unset")
		}
	}, 200, `{"id":1,"body":"Call the electrician"}`)

	sticky, err := client.Stickies().Update(context.Background(), 1, "Call the electrician", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sticky.Body != "Call the electrician" {
		t.Errorf("expected the new body back, got %q", sticky.Body)
	}
}

func TestStickiesService_DeleteAndMove(t *testing.T) {
	deleter := newRequestTestClient(t, "DELETE", "/stickies/%s.json", nil, 204, "")
	if err := deleter.Stickies().Delete(context.Background(), 1); err != nil {
		t.Fatalf("unexpected error deleting: %v", err)
	}

	mover := newRequestTestClient(t, "POST", "/stickies/moves.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		body := requestBody(t, r)
		if fmt.Sprint(body["id"]) != "1" || fmt.Sprint(body["position"]) != "2" {
			t.Errorf("expected sticky 1 at position 2, got %v", body)
		}
	}, 204, "")
	if err := mover.Stickies().Move(context.Background(), 1, 2); err != nil {
		t.Fatalf("unexpected error moving: %v", err)
	}
}

func TestStickiesService_ListClampsLimit(t *testing.T) {
	client := newRequestTestClient(t, "GET", "/stickies.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if got := r.URL.Query().Get("limit"); got != "100" {
			t.Errorf("limit = %q, want it clamped to 100", got)
		}
	}, 200, `[]`)

	if _, err := client.Stickies().List(context.Background(), 5000); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStickiesService_MoveRejectsOutOfRangePosition(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/stickies/moves.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		t.Error("expected no request for an out-of-range position")
	}, 204, "")

	for _, position := range []int{-1, MaxStickyPosition + 1} {
		err := client.Stickies().Move(context.Background(), 1, position)
		if err == nil {
			t.Fatalf("expected an error for position %d", position)
		}
		if AsError(err).Code != CodeUsage {
			t.Errorf("position %d gave code %q, want %q", position, AsError(err).Code, CodeUsage)
		}
	}
}

// --- Time tracks, write ---

func TestTimeTracksService_Create(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/calendar/time_tracks.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		body := requestBody(t, r)
		if body["category_title"] != "Client work" {
			t.Errorf("expected the category title, got %v", body["category_title"])
		}
		if _, ok := body["starts_at"]; !ok {
			t.Error("missing starts_at")
		}
	}, 200, `{"id":1,"type":"Calendar::TimeTrack"}`)

	recording, err := client.TimeTracks().Create(context.Background(), generated.CreateTimeTrackJSONRequestBody{
		StartsAt:      time.Date(2026, 4, 6, 9, 0, 0, 0, time.UTC),
		EndsAt:        time.Date(2026, 4, 6, 11, 0, 0, 0, time.UTC),
		CategoryTitle: "Client work",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if idOf(recording.Id) != 1 {
		t.Errorf("expected recording 1, got %d", recording.Id)
	}
}

func TestTimeTracksService_Delete(t *testing.T) {
	client := newRequestTestClient(t, "DELETE", "/calendar/time_tracks/%s.json", nil, 204, "")

	if err := client.TimeTracks().Delete(context.Background(), 1); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- Designations ---

func TestDesignationsService_CreateAndDestroy(t *testing.T) {
	creator := newRequestTestClient(t, "POST", "/boxes/%s/designations.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if body := requestBody(t, r); fmt.Sprint(body["contact_id"]) != "91824" {
			t.Errorf("expected contact_id 91824, got %v", body["contact_id"])
		}
	}, 201, "")
	if err := creator.Designations().Create(context.Background(), 5, 91824); err != nil {
		t.Fatalf("unexpected error creating: %v", err)
	}

	destroyer := newRequestTestClient(t, "DELETE", "/boxes/%s/designations/%s.json", nil, 204, "")
	if err := destroyer.Designations().Destroy(context.Background(), 5, 44); err != nil {
		t.Fatalf("unexpected error destroying: %v", err)
	}
}

// --- Habit CRUD ---

func TestHabitsService_Create(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/calendar/habits.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		habit, ok := requestBody(t, r)["calendar_habit"].(map[string]any)
		if !ok {
			t.Fatal("missing calendar_habit wrapper")
		}
		if habit["name"] != "Morning run" {
			t.Errorf("expected the habit name, got %v", habit["name"])
		}
		if fmt.Sprint(habit["days"]) != "[1 3 5]" {
			t.Errorf("expected days [1 3 5], got %v", habit["days"])
		}
	}, 201, `{"id": 7712, "title": "Morning run", "type": "Calendar::Habit", "days": [1, 3, 5]}`)

	recording, err := client.Habits().Create(context.Background(), HabitParams{Name: "Morning run", Days: []int32{1, 3, 5}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if idOf(recording.Id) != 7712 {
		t.Errorf("expected ID 7712, got %d", recording.Id)
	}
	if recording.Title != "Morning run" {
		t.Errorf("expected the habit name, got %q", recording.Title)
	}
	if fmt.Sprint(recording.Days) != "[1 3 5]" {
		t.Errorf("expected days [1 3 5], got %v", recording.Days)
	}
}

// A server without the JSON create branch redirects to the habits page, which names nothing
// about the new habit.
func TestHabitsService_Create_OnAServerWithoutTheJSONBranch(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/calendar/habits.json", nil, 204, "")

	recording, err := client.Habits().Create(context.Background(), HabitParams{Name: "Morning run", Days: []int32{1, 3, 5}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if recording != nil {
		t.Errorf("expected no recording back, got %+v", recording)
	}
}

func TestHabitsService_Update(t *testing.T) {
	client := newRequestTestClient(t, "PATCH", "/calendar/habits/%s.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		habit, ok := requestBody(t, r)["calendar_habit"].(map[string]any)
		if !ok {
			t.Fatal("missing calendar_habit wrapper")
		}
		if habit["name"] != "Evening run" {
			t.Errorf("expected the new name, got %v", habit["name"])
		}
		if _, ok := habit["color"]; ok {
			t.Error("expected color to be left out when unset")
		}
	}, 200, `{"id": 7712, "title": "Evening run", "type": "Calendar::Habit"}`)

	recording, err := client.Habits().Update(context.Background(), 7712, HabitParams{Name: "Evening run"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if idOf(recording.Id) != 7712 {
		t.Errorf("expected ID 7712, got %d", recording.Id)
	}
	if recording.Title != "Evening run" {
		t.Errorf("expected the new name, got %q", recording.Title)
	}
}

func TestHabitsService_Update_OnAServerWithoutTheJSONBranch(t *testing.T) {
	client := newRequestTestClient(t, "PATCH", "/calendar/habits/%s.json", nil, 204, "")

	recording, err := client.Habits().Update(context.Background(), 7712, HabitParams{Name: "Evening run"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if recording != nil {
		t.Errorf("expected no recording back, got %+v", recording)
	}
}

func TestHabitsService_DeleteStopAndResume(t *testing.T) {
	deleter := newRequestTestClient(t, "DELETE", "/calendar/habits/%s.json", nil, 204, "")
	if err := deleter.Habits().Delete(context.Background(), 7712); err != nil {
		t.Fatalf("unexpected error deleting: %v", err)
	}

	stopper := newRequestTestClient(t, "POST", "/calendar/habits/%s/stop.json", nil, 204, "")
	if err := stopper.Habits().Stop(context.Background(), 7712); err != nil {
		t.Fatalf("unexpected error stopping: %v", err)
	}

	resumer := newRequestTestClient(t, "DELETE", "/calendar/habits/%s/stop.json", nil, 204, "")
	if err := resumer.Habits().Resume(context.Background(), 7712); err != nil {
		t.Fatalf("unexpected error resuming: %v", err)
	}
}

// --- Contact CRUD and notes ---

func TestContactsService_Create(t *testing.T) {
	var sent generated.CreateContactRequestContent
	client := newJSONWriteTestClient(t, http.MethodPost, "/contacts.json", &sent, http.StatusCreated,
		`{"id":91824,"name":"Jane Dawson","email_address":"jane.dawson@example.com"}`)

	contact, err := client.Contacts().Create(context.Background(), ContactParams{
		Name:                "Jane Dawson",
		EmailAddress:        "jane.dawson@example.com",
		AliasEmailAddresses: []string{"j.dawson@example.org"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if contact == nil || contact.Id != 91824 {
		t.Fatalf("expected contact 91824, got %+v", contact)
	}
	if sent.Contact.Name != "Jane Dawson" {
		t.Errorf("expected the contact name, got %q", sent.Contact.Name)
	}
	if sent.Contact.EmailAddress != "jane.dawson@example.com" {
		t.Errorf("expected the email address, got %q", sent.Contact.EmailAddress)
	}
	if aliases := sent.Contact.AliasEmailAddresses; len(aliases) != 1 {
		t.Errorf("expected one alias, got %v", aliases)
	}
	if sent.ActingUserId != 0 {
		t.Errorf("no account asked for, so none should be sent, got %d", sent.ActingUserId)
	}
}

// One identity can hold several accounts, each with its own contacts. Without an account
// the server files the contact under the first one, which is rarely what a two-account
// user means.
func TestContactsService_CreateOnAChosenAccount(t *testing.T) {
	var sent generated.CreateContactRequestContent
	client := newJSONWriteTestClient(t, http.MethodPost, "/contacts.json", &sent, http.StatusCreated,
		`{"id":91824,"name":"Jane Dawson"}`)

	_, err := client.Contacts().Create(context.Background(), ContactParams{
		Name:          "Jane Dawson",
		EmailAddress:  "jane.dawson@example.com",
		AccountUserID: 4849,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sent.ActingUserId != 4849 {
		t.Errorf("expected the account's user, got %d", sent.ActingUserId)
	}
}

// An email address that already belongs to someone else is the case HEY answers by
// sending the web to a merge form. The SDK hands back the contacts to merge with.
func TestContactsService_CreateConflict(t *testing.T) {
	client := newJSONStatusTestClient(t, http.StatusConflict,
		`{"errors":["Some email addresses are already in use for other contacts"],"contact_id":9,"conflicting_contact_ids":[4,5]}`)

	_, err := client.Contacts().Create(context.Background(), ContactParams{Name: "Jane", EmailAddress: "jane@example.com"})

	var conflict *ContactConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("expected a contact conflict, got %v", err)
	}
	if len(conflict.ConflictingContactIDs) != 2 || conflict.ConflictingContactIDs[0] != 4 {
		t.Errorf("expected the contacts to merge with, got %v", conflict.ConflictingContactIDs)
	}
	if conflict.ContactID != 9 {
		t.Errorf("expected the contact that was written, got %d", conflict.ContactID)
	}

	var heyErr *Error
	if !errors.As(err, &heyErr) || heyErr.Code != CodeConflict {
		t.Errorf("a conflict should still read as a hey conflict error, got %v", err)
	}
	if heyErr.Message != "Some email addresses are already in use for other contacts" {
		t.Errorf("expected the server's own message, got %q", heyErr.Message)
	}
}

// HEY can answer a write with a different contact than the one addressed: giving a
// contact one of its own aliases as the main address promotes the alias, and the alias
// becomes the primary. Callers have to read the id back rather than assume it.
func TestContactsService_UpdatePromotesAnAlias(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"id":7,"name":"Jane","email_address":"jane@x.com","aliases":[{"id":8,"email_address":"jd@x.com"}]}`))
		default:
			_, _ = w.Write([]byte(`{"id":8,"name":"Jane","email_address":"jd@x.com"}`))
		}
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	contact, err := client.Contacts().Update(context.Background(), 7, ContactParams{EmailAddress: "jd@x.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if contact == nil || contact.Id != 8 {
		t.Fatalf("expected the promoted alias, got %+v", contact)
	}
}

// A 409 the SDK cannot read still has to produce a usable error.
func TestContactsService_CreateConflictWithoutAMessage(t *testing.T) {
	client := newJSONStatusTestClient(t, http.StatusConflict, `{"conflicting_contact_ids":[4]}`)

	_, err := client.Contacts().Create(context.Background(), ContactParams{Name: "Jane", EmailAddress: "jane@example.com"})

	var conflict *ContactConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("expected a contact conflict, got %v", err)
	}
	if conflict.Error() == "" {
		t.Error("a conflict with no message should still say something")
	}
}

func TestContactsService_CreateInvalid(t *testing.T) {
	client := newJSONStatusTestClient(t, http.StatusUnprocessableEntity,
		`{"errors":["Email address is already in use for another contact"]}`)

	_, err := client.Contacts().Create(context.Background(), ContactParams{Name: "Jane"})

	var heyErr *Error
	if !errors.As(err, &heyErr) || heyErr.Code != CodeValidation {
		t.Fatalf("expected a validation error, got %v", err)
	}
	if heyErr.Message != "Email address is already in use for another contact" {
		t.Errorf("expected the server's own message, got %q", heyErr.Message)
	}
}

func TestContactsService_UpdateAndDeleteAvatar(t *testing.T) {
	var sent generated.ContactAvatarRequestContent
	updater := newJSONWriteTestClient(t, http.MethodPut, "/contacts/91824/uploaded_avatar.json", &sent, http.StatusOK,
		`{"id":91824,"name":"Jane Dawson","avatar_url":"https://example.com/avatar.png"}`)

	contact, err := updater.Contacts().UpdateAvatar(context.Background(), 91824, "signed-blob-id")
	if err != nil {
		t.Fatalf("unexpected error updating the avatar: %v", err)
	}
	if sent.Contact.UploadedAvatar != "signed-blob-id" {
		t.Errorf("expected the signed blob ID, got %q", sent.Contact.UploadedAvatar)
	}
	if contact == nil || contact.Id != 91824 {
		t.Errorf("expected the updated contact, got %+v", contact)
	}

	deleter := newJSONWriteTestClient(t, http.MethodDelete, "/contacts/91824/uploaded_avatar.json", nil, http.StatusNoContent, "")
	if err := deleter.Contacts().DeleteAvatar(context.Background(), 91824); err != nil {
		t.Fatalf("unexpected error deleting the avatar: %v", err)
	}
}

func TestContactsService_UpdateAvatarInvalid(t *testing.T) {
	client := newJSONStatusTestClient(t, http.StatusUnprocessableEntity,
		`{"errors":["Avatar must be a JPEG or PNG image"]}`)

	_, err := client.Contacts().UpdateAvatar(context.Background(), 91824, "signed-blob-id")

	var heyErr *Error
	if !errors.As(err, &heyErr) || heyErr.Code != CodeValidation {
		t.Fatalf("expected a validation error, got %v", err)
	}
	if heyErr.Message != "Avatar must be a JPEG or PNG image" {
		t.Errorf("expected the server's own message, got %q", heyErr.Message)
	}
}

func TestContactsService_HideAndReveal(t *testing.T) {
	hider := newJSONWriteTestClient(t, http.MethodDelete, "/contacts/91824.json", nil, http.StatusNoContent, "")
	if err := hider.Contacts().Hide(context.Background(), 91824); err != nil {
		t.Fatalf("unexpected error hiding: %v", err)
	}

	revealer := newJSONWriteTestClient(t, http.MethodPost, "/contacts/91824/reveal.json", nil, http.StatusOK,
		`{"id":91824,"name":"Jane Dawson"}`)
	contact, err := revealer.Contacts().Reveal(context.Background(), 91824)
	if err != nil {
		t.Fatalf("unexpected error revealing: %v", err)
	}
	if contact == nil || contact.Id != 91824 {
		t.Errorf("expected the revealed contact, got %+v", contact)
	}
}

func TestContactsService_Notes(t *testing.T) {
	reader := newServiceTestClient(t, map[string]string{
		"/contacts/91824/note.json": `{"contact_id":91824,"note":"Prefers a call","note_html":"<div>Prefers a call</div>"}`,
	})
	note, err := reader.Contacts().Note(context.Background(), 91824)
	if err != nil {
		t.Fatalf("unexpected error reading the note: %v", err)
	}
	if note == nil || note.Note != "Prefers a call" {
		t.Fatalf("expected the note, got %+v", note)
	}

	var sent generated.ContactNoteRequestContent
	setter := newJSONWriteTestClient(t, http.MethodPatch, "/contacts/91824/note.json", &sent, http.StatusOK,
		`{"contact_id":91824,"note":"Prefers a call to an email","note_html":"<div>Prefers a call to an email</div>"}`)
	written, err := setter.Contacts().SetNote(context.Background(), 91824, "Prefers a call to an email")
	if err != nil {
		t.Fatalf("unexpected error setting the note: %v", err)
	}
	if sent.Contact.Note != "Prefers a call to an email" {
		t.Errorf("expected the note, got %q", sent.Contact.Note)
	}
	if written == nil || written.Note != "Prefers a call to an email" {
		t.Errorf("expected the note as written, got %+v", written)
	}

	deleter := newJSONWriteTestClient(t, http.MethodDelete, "/contacts/91824/note.json", nil, http.StatusNoContent, "")
	if err := deleter.Contacts().DeleteNote(context.Background(), 91824); err != nil {
		t.Fatalf("unexpected error deleting the note: %v", err)
	}
}

// newJSONWriteTestClient answers a fixed body for one method and path, decoding the
// request body into want when it is not nil.
func newJSONWriteTestClient(t *testing.T, method, path string, want any, status int, body string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method || r.URL.Path != path {
			t.Errorf("expected %s %s, got %s %s", method, path, r.Method, r.URL.Path)
			w.WriteHeader(404)
			return
		}
		if want != nil {
			if err := json.NewDecoder(r.Body).Decode(want); err != nil {
				t.Errorf("decoding the request body: %v", err)
			}
		}
		if body != "" {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	return NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))
}

// newJSONStatusTestClient answers every request with the same status and body.
func newJSONStatusTestClient(t *testing.T, status int, body string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	return NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))
}

// --- Time track categories and exports ---

func TestTimeTracksService_Categories(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/calendar/time_tracks/categories.json": `[{"id":7,"title":"Consulting"},{"id":9,"title":"Writing"}]`,
	})

	categories, err := client.TimeTracks().Categories(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(categories) != 2 || categories[0].Id != 7 || categories[0].Title != "Consulting" {
		t.Errorf("unexpected categories %+v", categories)
	}
}

func TestTimeTracksService_CategoryWrites(t *testing.T) {
	creator := newFormTestClient(t, "POST", "/calendar/time_tracks/categories", func(t *testing.T, values url.Values) {
		t.Helper()
		if values.Get("category[title]") != "Client work" {
			t.Errorf("expected the title, got %q", values.Get("category[title]"))
		}
	}, "/calendar/time_tracks/categories")
	if err := creator.TimeTracks().CreateCategory(context.Background(), "Client work"); err != nil {
		t.Fatalf("unexpected error creating: %v", err)
	}

	updater := newFormTestClient(t, "PATCH", "/calendar/time_tracks/categories/%s", nil, "/calendar/time_tracks/categories/31")
	if err := updater.TimeTracks().UpdateCategory(context.Background(), 31, "Client work 2026"); err != nil {
		t.Fatalf("unexpected error updating: %v", err)
	}

	deleter := newFormTestClient(t, "DELETE", "/calendar/time_tracks/categories/%s", nil, "/calendar/time_tracks/categories")
	if err := deleter.TimeTracks().DeleteCategory(context.Background(), 31); err != nil {
		t.Fatalf("unexpected error deleting: %v", err)
	}
}

func TestTimeTracksService_Export(t *testing.T) {
	csv := "Start,End,Duration,Category,Notes\n2026-04-06 09:00,2026-04-06 11:00,2:00,Client work,Kitchen remodel call\n"

	client := newServiceTestClient(t, map[string]string{
		"/calendar/time_tracks/exports": csv,
	})

	data, err := client.TimeTracks().Export(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(data) != csv {
		t.Errorf("expected the CSV back verbatim, got %q", string(data))
	}
}

// --- Clips ---

func TestClipsService_List(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/clips.json": `[{"id":41,"content":"Remember the wire transfer","entry_id":5512,"creator":{"id":7,"name":"Jason Fried","email_address":"jason@example.com"},"topic":{"id":331,"name":"Wire transfer snafu","app_url":"https://app.hey.com/topics/331"}}]`,
	})

	clips, err := client.Clips().List(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(clips) != 1 || clips[0].Id != 41 || clips[0].Content != "Remember the wire transfer" || clips[0].Topic.Id != 331 {
		t.Errorf("unexpected clips %+v", clips)
	}
	if clips[0].Creator.Name != "Jason Fried" || clips[0].Creator.EmailAddress != "jason@example.com" {
		t.Errorf("expected the entry's sender, got %+v", clips[0].Creator)
	}
}

func TestClipsService_ListPage(t *testing.T) {
	client, pages := newTwoPageTestClient(t, "/clips.json",
		`[{"id":41,"content":"Remember the wire transfer","entry_id":5512}]`, `[]`)

	first, err := client.Clips().ListPage(context.Background(), "")
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	last, err := client.Clips().ListPage(context.Background(), first.NextPage)
	if err != nil {
		t.Fatalf("last page: %v", err)
	}

	if len(first.Clips) != 1 || first.Clips[0].Id != 41 || first.NextPage != "2" {
		t.Errorf("first page = %+v", *first)
	}
	if len(last.Clips) != 0 || last.NextPage != "" {
		t.Errorf("last page = %+v", *last)
	}
	if !reflect.DeepEqual(*pages, []string{"", "2"}) {
		t.Errorf("pages read = %v", *pages)
	}
}

func TestClipsService_CreateAndDelete(t *testing.T) {
	var body string
	creator := newRequestTestClient(t, "POST", "/clips.json", func(t *testing.T, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
	}, 201, `{"id":9182,"content":"The cabinets arrive on Tuesday","entry_id":5512,"topic":{"id":41,"name":"Kitchen"}}`)
	clip, err := creator.Clips().Create(context.Background(), 5512, "The cabinets arrive on Tuesday")
	if err != nil {
		t.Fatalf("unexpected error creating: %v", err)
	}
	if body != `{"clip":{"content":"The cabinets arrive on Tuesday","entry_id":5512}}` {
		t.Errorf("unexpected create body %s", body)
	}
	if clip.Id != 9182 || clip.EntryId != 5512 {
		t.Errorf("unexpected clip %+v", clip)
	}

	deleter := newRequestTestClient(t, "DELETE", "/clips/%s.json", nil, 204, "")
	if err := deleter.Clips().Delete(context.Background(), 9182); err != nil {
		t.Fatalf("unexpected error deleting: %v", err)
	}
}

// --- Snippets ---

func TestSnippetsService_List(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/snippets.json": `[{"id":3,"name":"Rob's \"sig\" & co","content":"Cheers, Rob","content_html":"<div class=\"trix-content\">Cheers, Rob</div>"}]`,
	})

	snippets, err := client.Snippets().List(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snippets) != 1 || snippets[0].Id != 3 || snippets[0].Name != "Rob's \"sig\" & co" {
		t.Errorf("unexpected snippets %+v", snippets)
	}
	if snippets[0].Content != "Cheers, Rob" || !strings.Contains(snippets[0].ContentHtml, "trix-content") {
		t.Errorf("expected text and HTML content, got %+v", snippets[0])
	}
}

func TestSnippetsService_Writes(t *testing.T) {
	var body string
	readBody := func(t *testing.T, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
	}

	creator := newRequestTestClient(t, "POST", "/snippets.json", readBody, 201,
		`{"id":44,"name":"Scheduling reply","content":"Does Tuesday work?","content_html":"<div>Does Tuesday work?</div>"}`)
	snippet, err := creator.Snippets().Create(context.Background(), "Scheduling reply", "<div>Does Tuesday work?</div>")
	if err != nil {
		t.Fatalf("unexpected error creating: %v", err)
	}
	if body != `{"snippet":{"content":"\u003cdiv\u003eDoes Tuesday work?\u003c/div\u003e","name":"Scheduling reply"}}` {
		t.Errorf("unexpected create body %s", body)
	}
	if snippet.Id != 44 || snippet.Name != "Scheduling reply" {
		t.Errorf("unexpected snippet %+v", snippet)
	}

	updater := newRequestTestClient(t, "PATCH", "/snippets/%s.json", readBody, 204, "")
	if err := updater.Snippets().Update(context.Background(), 44, "Scheduling", ""); err != nil {
		t.Fatalf("unexpected error updating: %v", err)
	}
	if body != `{"snippet":{"name":"Scheduling"}}` {
		t.Errorf("unexpected update body %s", body)
	}

	deleter := newRequestTestClient(t, "DELETE", "/snippets/%s.json", nil, 204, "")
	if err := deleter.Snippets().Delete(context.Background(), 44); err != nil {
		t.Fatalf("unexpected error deleting: %v", err)
	}
}

func TestSnippetsService_CreateWithoutTheSnippet(t *testing.T) {
	client := newRequestTestClient(t, "POST", "/snippets.json", nil, 204, "")

	if _, err := client.Snippets().Create(context.Background(), "Scheduling reply", "Tuesday?"); err == nil {
		t.Fatal("expected an error when HEY answers without the new snippet")
	}
}

// --- Workflows ---

func TestWorkflowsService_List(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/workflows.json": `[{"id":8801,"account_id":77,"name":"Hiring"},{"id":8802,"account_id":78,"name":"Sales pipeline"}]`,
	})

	workflows, err := client.Workflows().List(context.Background(), 77)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(workflows) != 1 || workflows[0].Id != 8801 || workflows[0].Name != "Hiring" || workflows[0].AccountId != 77 {
		t.Errorf("expected only Hiring on account 77, got %+v", workflows)
	}

	everywhere, err := client.Workflows().List(context.Background(), 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(everywhere) != 2 {
		t.Errorf("expected the workflows on every account, got %+v", everywhere)
	}
}

func TestWorkflowsService_Stages(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/workflows/%s.json": `{"id":8801,"name":"Hiring","stages":[{"id":5512,"name":"Applied"},{"id":5513,"name":"Interviewing"}]}`,
	})

	stages, err := client.Workflows().Stages(context.Background(), 8801)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(stages) != 2 || stages[0].Id != 5512 || stages[0].Name != "Applied" || stages[1].Name != "Interviewing" {
		t.Errorf("unexpected stages %+v", stages)
	}

	workflow, err := client.Workflows().Get(context.Background(), 8801)
	if err != nil || workflow == nil || workflow.Name != "Hiring" || len(workflow.Stages) != 2 {
		t.Errorf("unexpected workflow %+v err=%v", workflow, err)
	}
}

func TestWorkflowsService_GetStage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/workflows/8801/stages/5512.json" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Fatalf("expected Accept application/json, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"id":5512,"name":"Applied","workflow_id":8801,"app_url":"https://app.hey.com/workflows/8801","topics":[` +
			`{"id":4471829,"name":"Application","status":"active","staging_id":91,"emails_count":3,"notes_count":1},` +
			`{"id":4471830,"staging_id":92}]}`))
	}))
	t.Cleanup(server.Close)
	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))
	stage, err := client.Workflows().GetStage(context.Background(), 8801, 5512)
	if err != nil {
		t.Fatalf("GetStage: %v", err)
	}
	if stage == nil || stage.ID != 5512 || stage.Name != "Applied" || len(stage.Topics) != 2 {
		t.Fatalf("unexpected stage: %+v", stage)
	}
	if topic := stage.Topics[0]; topic.TopicID != 4471829 || topic.StagingID != 91 || topic.Subject != "Application" || topic.EntryCount != 3 {
		t.Errorf("unexpected topic: %+v", topic)
	}
	if topic := stage.Topics[1]; topic.TopicID != 4471830 || topic.StagingID != 92 || topic.Subject != "" || topic.EntryCount != 0 {
		t.Errorf("unexpected sparse topic: %+v", topic)
	}
}

func TestWorkflowsService_GetStageRefusesAnAnswerThatIsNotJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<section id="container_workflow_stage_5512"></section>`))
	}))
	t.Cleanup(server.Close)
	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))
	stage, err := client.Workflows().GetStage(context.Background(), 8801, 5512)
	if err == nil || stage != nil {
		t.Fatalf("expected an error and no stage, got %+v, %v", stage, err)
	}
}

type recordedWorkflowRequest struct {
	method string
	path   string
	body   map[string]any
}

func newWorkflowWriteClient(t *testing.T, status int, answer string) (*Client, *recordedWorkflowRequest) {
	t.Helper()
	recorded := &recordedWorkflowRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorded.method = r.Method
		recorded.path = r.URL.Path
		recorded.body = nil
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			if err := json.Unmarshal(raw, &recorded.body); err != nil {
				t.Errorf("expected a JSON body, got %q", raw)
			}
		}
		if answer != "" {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(srv.Close)
	return NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0)), recorded
}

func assertWorkflowRequest(t *testing.T, recorded *recordedWorkflowRequest, method, path, body string) {
	t.Helper()
	if recorded.method != method || recorded.path != path {
		t.Errorf("expected %s %s, got %s %s", method, path, recorded.method, recorded.path)
	}
	var want map[string]any
	if body != "" {
		if err := json.Unmarshal([]byte(body), &want); err != nil {
			t.Fatalf("bad expected body %q: %v", body, err)
		}
	}
	if !reflect.DeepEqual(recorded.body, want) {
		t.Errorf("expected body %v, got %v", want, recorded.body)
	}
}

func TestWorkflowsService_Create(t *testing.T) {
	client, recorded := newWorkflowWriteClient(t, http.StatusCreated,
		`{"id":8801,"account_id":77,"name":"Hiring","stages":[{"id":5512,"name":"Untitled"}]}`)

	workflow, err := client.Workflows().Create(context.Background(), "Hiring", 77)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertWorkflowRequest(t, recorded, "POST", "/workflows.json", `{"account_id":77,"workflow":{"name":"Hiring"}}`)
	if workflow.Id != 8801 || workflow.AccountId != 77 || len(workflow.Stages) != 1 || workflow.Stages[0].Name != "Untitled" {
		t.Errorf("unexpected workflow %+v", workflow)
	}

	if _, err := client.Workflows().Create(context.Background(), "Hiring", 0); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertWorkflowRequest(t, recorded, "POST", "/workflows.json", `{"workflow":{"name":"Hiring"}}`)
}

func TestWorkflowsService_CreateStage(t *testing.T) {
	client, recorded := newWorkflowWriteClient(t, http.StatusCreated, `{"id":5514,"name":"Shortlist","workflow_id":8801}`)

	stage, err := client.Workflows().CreateStage(context.Background(), 8801, "Shortlist")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertWorkflowRequest(t, recorded, "POST", "/workflows/8801/stages.json", `{"workflow_stage":{"name":"Shortlist"}}`)
	if stage.Id != 5514 || stage.Name != "Shortlist" || stage.WorkflowId != 8801 {
		t.Errorf("unexpected stage %+v", stage)
	}

	if _, err := client.Workflows().CreateStage(context.Background(), 8801, ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertWorkflowRequest(t, recorded, "POST", "/workflows/8801/stages.json", `{}`)
}

func TestWorkflowsService_WritesWithNoContent(t *testing.T) {
	client, recorded := newWorkflowWriteClient(t, http.StatusNoContent, "")
	ctx := context.Background()

	cases := []struct {
		name   string
		call   func() error
		method string
		path   string
		body   string
	}{
		{"Update", func() error { return client.Workflows().Update(ctx, 8801, "Jobs") },
			"PATCH", "/workflows/8801.json", `{"workflow":{"name":"Jobs"}}`},
		{"Delete", func() error { return client.Workflows().Delete(ctx, 8801) },
			"DELETE", "/workflows/8801.json", ""},
		{"UpdateStage", func() error { return client.Workflows().UpdateStage(ctx, 8801, 5512, "Applied") },
			"PATCH", "/workflows/8801/stages/5512.json", `{"workflow_stage":{"name":"Applied"}}`},
		{"DeleteStage", func() error { return client.Workflows().DeleteStage(ctx, 8801, 5512) },
			"DELETE", "/workflows/8801/stages/5512.json", ""},
		{"MoveStage", func() error { return client.Workflows().MoveStage(ctx, 8801, 5512, 2) },
			"POST", "/workflows/8801/stage_moves.json", `{"id":5512,"position":2}`},
		{"ClearStage", func() error { return client.Workflows().ClearStage(ctx, 8801, 5512) },
			"DELETE", "/workflows/8801/stages/5512/stagings/destroy_all.json", ""},
		{"StageTopic into a stage", func() error { return client.Workflows().StageTopic(ctx, 41, 8801, 5513) },
			"POST", "/topics/41/workflows/8801/stagings.json", `{"workflow_staging":{"workflow_stage_id":5513}}`},
		{"StageTopic into the first stage", func() error { return client.Workflows().StageTopic(ctx, 41, 8801, 0) },
			"POST", "/topics/41/workflows/8801/stagings.json", `{}`},
		{"MoveTopic", func() error { return client.Workflows().MoveTopic(ctx, 41, 8801, 5513) },
			"PATCH", "/topics/41/workflows/8801/stagings.json", `{"workflow_staging":{"workflow_stage_id":5513}}`},
		{"RepositionTopic", func() error { return client.Workflows().RepositionTopic(ctx, 8801, 5513, 9901, 0) },
			"POST", "/workflows/8801/stages/5513/staging_moves.json", `{"id":9901,"position":0}`},
		{"UnstageTopic", func() error { return client.Workflows().UnstageTopic(ctx, 41, 8801) },
			"DELETE", "/topics/41/workflows/8801/stagings.json", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertWorkflowRequest(t, recorded, tc.method, tc.path, tc.body)
		})
	}
}

func TestWorkflowsService_GetStageDetail(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/workflows/%s/stages/%s.json": `{"id":5512,"name":"Applied","workflow_id":8801,"topics":[{"id":41,"name":"Offer","staging_id":9901,"emails_count":3,"creator":{"id":7,"name":"Ada"}}]}`,
	})

	stage, err := client.Workflows().GetStageDetail(context.Background(), 8801, 5512)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stage.Name != "Applied" || len(stage.Topics) != 1 || stage.Topics[0].Creator.Name != "Ada" || stage.Topics[0].EmailsCount != 3 {
		t.Errorf("unexpected stage %+v", stage)
	}
}

func TestWorkflowsService_TopicWorkflows(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/topics/%s/workflows.json": `[{"id":8801,"account_id":77,"name":"Hiring","staging_id":9901,"stage":{"id":5513,"name":"Interviewing","workflow_id":8801}}]`,
	})

	workflows, err := client.Workflows().TopicWorkflows(context.Background(), 41)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(workflows) != 1 || workflows[0].Id != 8801 || workflows[0].StagingId != 9901 || workflows[0].Stage.Name != "Interviewing" {
		t.Errorf("unexpected topic workflows %+v", workflows)
	}
}

func TestWorkflowsService_WritesFollowNoRedirect(t *testing.T) {
	client, _ := newWorkflowWriteClient(t, http.StatusSeeOther, "")

	if _, err := client.Workflows().Create(context.Background(), "Hiring", 77); err == nil {
		t.Error("expected a redirect answering a create to surface as an error")
	}
	if err := client.Workflows().Delete(context.Background(), 8801); err == nil {
		t.Error("expected a redirect answering a delete to surface as an error")
	}
	if err := client.Workflows().StageTopic(context.Background(), 41, 8801, 0); err == nil {
		t.Error("expected a redirect answering a staging to surface as an error")
	}
}

func TestWorkflowsService_PositionsOutOfRangeAreRefusedBeforeSending(t *testing.T) {
	client, recorded := newWorkflowWriteClient(t, http.StatusNoContent, "")
	ctx := context.Background()

	for _, position := range []int{-1, MaxWorkflowPosition + 1} {
		if err := client.Workflows().MoveStage(ctx, 8801, 5512, position); err == nil {
			t.Errorf("expected MoveStage to refuse position %d", position)
		}
		if err := client.Workflows().RepositionTopic(ctx, 8801, 5513, 9901, position); err == nil {
			t.Errorf("expected RepositionTopic to refuse position %d", position)
		}
	}
	if recorded.method != "" {
		t.Errorf("a refused position reached HEY: %s %s", recorded.method, recorded.path)
	}
}

func TestWorkflowsService_WriteErrorsSurface(t *testing.T) {
	client, _ := newWorkflowWriteClient(t, http.StatusForbidden, "")

	if err := client.Workflows().Delete(context.Background(), 8801); err == nil {
		t.Fatal("expected a 403 to surface as an error")
	}
	if err := client.Workflows().MoveTopic(context.Background(), 4471829, 8801, 5513); err == nil {
		t.Fatal("expected a 403 moving a staged topic to surface as an error")
	}
	if err := client.Workflows().UnstageTopic(context.Background(), 4471829, 8801); err == nil {
		t.Fatal("expected a 403 to surface as an error")
	}
}

// --- Publications ---

func TestPublicationsService_GetPublished(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/topics/%s/publication.json": `{"published":true,"url":"https://public.hey.com/p/abc123"}`,
	})

	publication, err := client.Publications().Get(context.Background(), 4471829)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !publication.Published || publication.Url != "https://public.hey.com/p/abc123" {
		t.Errorf("expected a published thread with its link, got %+v", publication)
	}
}

func TestPublicationsService_GetUnpublished(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/topics/%s/publication.json": `{"published":false}`,
	})

	publication, err := client.Publications().Get(context.Background(), 4471829)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if publication.Published || publication.Url != "" {
		t.Errorf("expected an unpublished thread, got %+v", publication)
	}
}

func TestPublicationsService_Delete(t *testing.T) {
	client := newFormTestClient(t, "DELETE", "/topics/%s/publication", nil, "/topics/4471829")

	if err := client.Publications().Delete(context.Background(), 4471829); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- HEY World ---

func TestWorldService_Publish(t *testing.T) {
	client := newFormTestClient(t, "POST", "/messages", func(t *testing.T, values url.Values) {
		t.Helper()
		if values.Get("entry[addressed][directly]") != WorldAddress {
			t.Errorf("expected the world address, got %q", values.Get("entry[addressed][directly]"))
		}
		if values.Get("message[subject]") != "On writing less" {
			t.Errorf("expected the subject, got %q", values.Get("message[subject]"))
		}
		if values.Get("entry[status]") != "active" {
			t.Errorf("expected an active entry, got %q", values.Get("entry[status]"))
		}
	}, "/world/posts/a1b2c3d4")

	token, err := client.World().Publish(context.Background(), "On writing less", "<div>Fewer words, more meaning.</div>")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != "a1b2c3d4" {
		t.Errorf("expected the post token, got %q", token)
	}
}

func TestWorldService_PublishWhenTheMessageDidNotBecomeAPost(t *testing.T) {
	client := newFormTestClient(t, "POST", "/messages", nil, "/topics/4471829")

	_, err := client.World().Publish(context.Background(), "On writing less", "<div>Fewer words.</div>")
	if err == nil {
		t.Fatal("expected an error when the message did not land on a world post")
	}
}

const worldPostJSON = `{"post":{"id":42,"token":"a1b2c3d4","subject":"On writing less, revisited","summary":"Less","content":"<p>Less</p>","list_email_address":"david@example.com","delivered":false,"deliverable":true,"pinned_at":null,"url":"https://world.hey.com/david/less-a1b2c3d4","created_at":"2026-12-01T10:00:00Z","updated_at":"2026-12-11T10:00:00Z"}}`

func TestWorldService_UpdateDeleteAndPin(t *testing.T) {
	updater := newRequestTestClient(t, "PATCH", "/world/posts/%s.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		post, _ := requestBody(t, r)["world_post"].(map[string]any)
		if post["subject"] != "On writing less, revisited" {
			t.Errorf("expected the new subject, got %v", post["subject"])
		}
		if _, sent := post["content"]; sent {
			t.Error("expected content to be left out when unset")
		}
	}, 200, worldPostJSON)
	if err := updater.World().Update(context.Background(), "a1b2c3d4", "On writing less, revisited", ""); err != nil {
		t.Fatalf("unexpected error updating: %v", err)
	}

	deleter := newRequestTestClient(t, "DELETE", "/world/posts/%s.json", nil, 204, "")
	if err := deleter.World().Delete(context.Background(), "a1b2c3d4"); err != nil {
		t.Fatalf("unexpected error deleting: %v", err)
	}
	pinner := newRequestTestClient(t, "POST", "/world/posts/%s/pins.json", nil, 204, "")
	if err := pinner.World().PinPost(context.Background(), "a1b2c3d4"); err != nil {
		t.Fatalf("unexpected error pinning: %v", err)
	}
	unpinner := newRequestTestClient(t, "DELETE", "/world/posts/%s/pins.json", nil, 204, "")
	if err := unpinner.World().UnpinPost(context.Background(), "a1b2c3d4"); err != nil {
		t.Fatalf("unexpected error unpinning: %v", err)
	}
}

func TestWorldService_ARefusedEditKeepsItsReasonsByField(t *testing.T) {
	refusal := `{"errors":{"subject":["is too long (maximum is 255 characters)"]}}`
	client := newRequestTestClient(t, "PATCH", "/world/posts/%s.json", nil, http.StatusUnprocessableEntity, refusal)

	err := client.World().Update(context.Background(), "a1b2c3d4", strings.Repeat("a", 256), "")
	var refused *Error
	if !errors.As(err, &refused) {
		t.Fatalf("expected a refused edit to be an API error, got %v", err)
	}
	if got := refused.FieldErrors(); len(got) != 1 || got[0] != (FieldError{Field: "subject", Message: "is too long (maximum is 255 characters)"}) {
		t.Fatalf("FieldErrors = %+v, want the subject's reason", got)
	}
	resp, err := client.genClient().UpdateWorldPostWithResponse(context.Background(), "a1b2c3d4",
		generated.UpdateWorldPostJSONRequestBody{WorldPost: generated.WorldPostParams{Subject: strings.Repeat("a", 256)}})
	if err != nil {
		t.Fatal(err)
	}
	if resp.JSON422 == nil || len(resp.JSON422.Errors["subject"]) != 1 || resp.JSON422.Errors["subject"][0] != "is too long (maximum is 255 characters)" {
		t.Fatalf("JSON422 = %+v, want the subject's reason", resp.JSON422)
	}
}

func TestWorldService_ReadsListsPostsAndPages(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/world/lists.json":
			_, _ = io.WriteString(w, `{"lists":[{"email_address":"david@example.com","url":"https://world.hey.com/david","posts_count":2,"subscribers_count":3}]}`)
		case "/world/lists/david@example.com":
			if r.URL.Query().Get("page") == "" {
				w.Header().Set("Link", `<https://app.hey.com/world/lists/david@example.com?page=2>; rel="next"`)
			}
			_, _ = io.WriteString(w, `{"list":{"email_address":"david@example.com","url":"https://world.hey.com/david","user_id":7,"subscribers_count":3},"pinned":[{"id":41,"token":"ffff","delivered":true,"pinned_at":"2026-12-02T10:00:00Z","url":"u","created_at":"2026-11-01T10:00:00Z"}],"posts":[{"id":42,"token":"a1b2c3d4","delivered":false,"url":"u","created_at":"2026-12-01T10:00:00Z"}]}`)
		case "/world/posts/a1b2c3d4.json":
			_, _ = io.WriteString(w, worldPostJSON)
		case "/world/posts/a1b2c3d4/edit.json":
			_, _ = io.WriteString(w, `{"post":{"id":42,"token":"a1b2c3d4","subject":"On writing less","content":"<div>Less</div>","list_email_address":"david@example.com"}}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	ctx := context.Background()

	lists, err := client.World().Lists(ctx)
	if err != nil || len(lists) != 1 || lists[0].EmailAddress != "david@example.com" {
		t.Fatalf("lists = %+v, %v", lists, err)
	}
	page, err := client.World().List(ctx, "david@example.com", "")
	if err != nil || page.NextPage != "2" || page.Pinned[0].Token != "ffff" || page.Posts[0].Token != "a1b2c3d4" {
		t.Fatalf("page = %+v, %v", page, err)
	}
	post, err := client.World().Post(ctx, "a1b2c3d4")
	if err != nil || post.Token != "a1b2c3d4" || !post.Deliverable {
		t.Fatalf("post = %+v, %v", post, err)
	}
	editable, err := client.World().PostForEditing(ctx, "a1b2c3d4")
	if err != nil || editable.Content == nil || *editable.Content != "<div>Less</div>" {
		t.Fatalf("editable = %+v, %v", editable, err)
	}
}

func TestWorldService_ExportSubscribers(t *testing.T) {
	csv := "email_address,subscribed_at\njane.dawson@example.com,2026-04-06 09:00:00 UTC\n"

	client := newServiceTestClient(t, map[string]string{"/world/lists/%s/export.csv": csv})

	data, err := client.World().ExportSubscribers(context.Background(), "david@example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(data) != csv {
		t.Errorf("expected the CSV back verbatim, got %q", string(data))
	}
}

func TestWorldService_ImportSubscribers(t *testing.T) {
	var method, path, contentType string
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		contentType = r.Header.Get("Content-Type")
		body, _ = io.ReadAll(r.Body)
		w.Header().Set("Location", "/world/lists/david@example.com/imports/1")
		w.WriteHeader(302)
	}))
	t.Cleanup(server.Close)

	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))

	err := client.World().ImportSubscribers(context.Background(), "david@example.com", "subscribers", []byte("email_address\njane.dawson@example.com\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if method != "POST" || path != "/world/lists/david@example.com/imports" {
		t.Errorf("expected POST /world/lists/david@example.com/imports, got %s %s", method, path)
	}
	if !strings.HasPrefix(contentType, "multipart/form-data") {
		t.Errorf("expected a multipart upload, got %q", contentType)
	}
	if !strings.Contains(string(body), `name="world_list_import[source]"; filename="subscribers.csv"`) {
		t.Errorf("expected the CSV part, got %q", string(body))
	}
}

// HEY sends a file it refuses back to the upload form, and an account it holds back to a page
// of its own: neither is an import, and each is an error with its status and request id.
func TestWorldService_ImportSubscribersRefusedIsAnError(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusCreated, http.StatusTemporaryRedirect, http.StatusUnprocessableEntity} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "/world/lists/david@example.com/imports/1")
			w.Header().Set("X-Request-Id", "req-import")
			w.WriteHeader(status)
		}))
		client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))
		err := client.World().ImportSubscribers(context.Background(), "david@example.com", "subscribers", []byte("email_address\n"))
		server.Close()
		apiErr := AsError(err)
		if err == nil || apiErr.HTTPStatus != status || apiErr.RequestID != "req-import" {
			t.Errorf("%d: expected an error with its status and request id, got %v", status, err)
		}
	}
	for _, location := range []string{
		"/world/lists/david@example.com/imports/new",
		"/accounts/5/family_reactivations/new",
		"/world/lists/david@example.com/imports",
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", location)
			w.Header().Set("X-Request-Id", "req-import")
			w.WriteHeader(http.StatusSeeOther)
		}))
		client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))
		err := client.World().ImportSubscribers(context.Background(), "david@example.com", "subscribers", []byte("email_address\n"))
		server.Close()
		apiErr := AsError(err)
		if err == nil || apiErr.Code != CodeAPI || apiErr.HTTPStatus != http.StatusSeeOther || apiErr.RequestID != "req-import" {
			t.Errorf("%s: expected an API error with status 303 and its request id, got %v", location, err)
		}
	}
}

// HEY reads the reminder list matching the event's all-day flag as it stands after the
// write and unschedules the reminders when that list is absent. An update that says nothing
// about the flag sends the durations under both lists, so an all-day event's reminders
// survive a retitle: the list HEY does not read is ignored.
func TestUpdateEventValues_RemindersGoUnderBothListsWhenAllDayIsNotSaid(t *testing.T) {
	values := updateEventValues(UpdateCalendarEventParams{
		Reminders: []time.Duration{24 * time.Hour, 30 * time.Minute},
	})

	want := []string{"86400", "1800"}
	for _, key := range []string{"all_day_reminder_durations[]", "timed_reminder_durations[]"} {
		if got := values[key]; !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
}

// Naming the flag names the list HEY will read, and only that one is sent.
func TestUpdateEventValues_RemindersFollowTheAllDayFlagWhenSaid(t *testing.T) {
	for _, tc := range []struct {
		allDay       bool
		sent, unsent string
	}{
		{allDay: true, sent: "all_day_reminder_durations[]", unsent: "timed_reminder_durations[]"},
		{allDay: false, sent: "timed_reminder_durations[]", unsent: "all_day_reminder_durations[]"},
	} {
		allDay := tc.allDay
		values := updateEventValues(UpdateCalendarEventParams{
			AllDay:    &allDay,
			Reminders: []time.Duration{24 * time.Hour, 30 * time.Minute},
		})

		if got, want := values[tc.sent], []string{"86400", "1800"}; !slices.Equal(got, want) {
			t.Errorf("all_day=%v: %s = %v, want %v", tc.allDay, tc.sent, got, want)
		}
		if _, ok := values[tc.unsent]; ok {
			t.Errorf("all_day=%v: expected %s to be left out, got %v", tc.allDay, tc.unsent, values[tc.unsent])
		}
	}
}

func TestAccountsService_Catchall(t *testing.T) {
	client := newRequestTestClient(t, "GET", "/accounts/7/catchall.json", nil, 200, `{"account_id":7,"enabled":true}`)

	setting, err := client.Accounts().Catchall(context.Background(), 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if setting.AccountId != 7 || !setting.Enabled {
		t.Errorf("setting = %+v, want account 7 on", setting)
	}
}

func TestAccountsService_ToggleCatchall(t *testing.T) {
	client := newRequestTestClient(t, "PATCH", "/accounts/7/catchall.json", func(t *testing.T, r *http.Request) {
		t.Helper()
		if r.ContentLength > 0 {
			t.Errorf("sent a %d-byte body, want none", r.ContentLength)
		}
	}, 200, `{"account_id":7,"enabled":false}`)

	setting, err := client.Accounts().ToggleCatchall(context.Background(), 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if setting.AccountId != 7 || setting.Enabled {
		t.Errorf("setting = %+v, want account 7 off", setting)
	}
}

func TestAccountsService_ToggleCatchallForbidden(t *testing.T) {
	client := newRequestTestClient(t, "PATCH", "/accounts/7/catchall.json", nil, 403, `{}`)

	_, err := client.Accounts().ToggleCatchall(context.Background(), 7)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != CodeForbidden {
		t.Fatalf("err = %v, want a forbidden error", err)
	}
}
