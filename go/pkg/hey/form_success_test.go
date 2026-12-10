package hey

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// assertFormWriteRefused checks that err is the API error a form write answered with
// something other than its success becomes: HEY's status, not retryable.
func assertFormWriteRefused(t *testing.T, err error, status int) {
	t.Helper()
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected an *Error, got %v", err)
	}
	if apiErr.Code != CodeAPI || apiErr.HTTPStatus != status || apiErr.Retryable {
		t.Errorf("expected a non-retryable api_error with status %d, got %+v", status, apiErr)
	}
}

// formWrite is one hand-written form convenience and the answers HEY gives it.
type formWrite struct {
	name string
	call func(*Client) error
	// success is the status and Location HEY answers the write with when it goes through;
	// an empty Location is a 2xx document.
	successStatus int
	success       string
	// elsewhere are redirects that look like success but are not: another record's page,
	// or the page an action sends a refusal to.
	elsewhere []string
	// refusalsOnly marks a write that makes a second request once the first succeeds, whose
	// success has a test of its own.
	refusalsOnly bool
}

func formWrites() []formWrite {
	ctx := context.Background()
	return []formWrite{
		{"Snippets.Create", func(c *Client) error { return c.Snippets().Create(ctx, "Sig", "Thanks") }, 303, "/snippets", nil, false},
		{"Snippets.Update", func(c *Client) error { return c.Snippets().Update(ctx, 7, "Sig", "") }, 303, "/snippets", []string{"/snippets/7"}, false},
		{"Snippets.Delete", func(c *Client) error { return c.Snippets().Delete(ctx, 7) }, 303, "/snippets", nil, false},
		{"Collections.Create", func(c *Client) error {
			return c.Collections().Create(ctx, CreateCollectionParams{Name: "Kitchen"})
		}, 303, "/collections", []string{"/collections/12"}, false},
		{"Collections.Delete", func(c *Client) error { return c.Collections().Delete(ctx, 12) }, 303, "/collections", []string{"/collections/12"}, false},
		{"Collections.AddTopic", func(c *Client) error { return c.Collections().AddTopic(ctx, 41, 12) }, 303, "/topics/41", []string{"/topics/42", "/topics/41/collecting/new"}, false},
		{"Collections.RemoveTopic", func(c *Client) error { return c.Collections().RemoveTopic(ctx, 41, 12) }, 303, "/topics/41", []string{"/topics/42"}, false},
		{"Clips.Create", func(c *Client) error { return c.Clips().Create(ctx, 5512, "Tuesday") }, 200, "", []string{"/clips"}, false},
		{"Clips.Delete", func(c *Client) error { return c.Clips().Delete(ctx, 9182) }, 200, "", []string{"/clips"}, false},
		{"BulkReplies.Undo", func(c *Client) error { return c.BulkReplies().Undo(ctx, 77) }, 303, "/bulk_replies/77?notice=Undone&native_undo=true", []string{"/", "/bulk_replies/78"}, false},
		{"Publications.Delete", func(c *Client) error { return c.Publications().Delete(ctx, 41) }, 303, "/topics/41", []string{"/topics/42"}, false},
		{"Workflows.Create", func(c *Client) error { return c.Workflows().Create(ctx, "Hiring", 0) }, 303, "/workflows", nil, false},
		{"Workflows.Update", func(c *Client) error { return c.Workflows().Update(ctx, 8801, "Hiring") }, 303, "/workflows/8801", []string{"/workflows/8802", "/workflows"}, false},
		{"Workflows.Delete", func(c *Client) error { return c.Workflows().Delete(ctx, 8801) }, 303, "/workflows", nil, false},
		{"Workflows.CreateStage", func(c *Client) error { return c.Workflows().CreateStage(ctx, 8801) }, 204, "", []string{"/workflows/8801"}, false},
		{"Workflows.UpdateStage", func(c *Client) error { return c.Workflows().UpdateStage(ctx, 8801, 5512, "Applied") }, 303, "/workflows/8801/stages/5512", []string{"/workflows/8801/stages/5513", "/workflows/8802/stages/5512"}, false},
		{"Workflows.DeleteStage", func(c *Client) error { return c.Workflows().DeleteStage(ctx, 8801, 5512) }, 204, "", []string{"/workflows/8801"}, false},
		{"Workflows.MoveTopic", func(c *Client) error { return c.Workflows().MoveTopic(ctx, 41, 8801, 5512) }, 303, "/topics/41/workflows", []string{"/topics/42/workflows"}, false},
		{"Workflows.UnstageTopic", func(c *Client) error { return c.Workflows().UnstageTopic(ctx, 41, 8801) }, 303, "/topics/41/workflows", []string{"/topics/42/workflows", "/topics/42"}, false},
		{"Workflows.UnstageTopic on a mobile app", func(c *Client) error { return c.Workflows().UnstageTopic(ctx, 41, 8801) }, 303, "/topics/41", nil, false},
		{"TimeTracks.CreateCategory", func(c *Client) error { return c.TimeTracks().CreateCategory(ctx, "Deep work") }, 303, "/calendar/time_tracks/categories", nil, false},
		{"TimeTracks.UpdateCategory", func(c *Client) error { return c.TimeTracks().UpdateCategory(ctx, 31, "Deep work") }, 303, "/calendar/time_tracks/categories/31", []string{"/calendar/time_tracks/categories/32", "/calendar/time_tracks/categories"}, false},
		{"TimeTracks.DeleteCategory", func(c *Client) error { return c.TimeTracks().DeleteCategory(ctx, 31) }, 303, "/calendar/time_tracks/categories", nil, false},
		{"World.Update", func(c *Client) error { return c.World().Update(ctx, "a1b2c3d4", "Hello", "") }, 303, "/world/posts/a1b2c3d4", []string{"/world/posts/ffffffff"}, false},
		{"World.Delete", func(c *Client) error { return c.World().Delete(ctx, "a1b2c3d4") }, 303, "/world/lists/david", []string{"/world/lists", "/world/posts/a1b2c3d4"}, false},
		{"World.Delete from a native app", func(c *Client) error { return c.World().Delete(ctx, "a1b2c3d4") }, 303, "/recede_historical_location", []string{"/recede_historical_location/1"}, false},
		{"World.ImportSubscribers", func(c *Client) error {
			return c.World().ImportSubscribers(ctx, "david@example.com", "subscribers.csv", []byte("email_address\n"))
		}, 303, "/world/lists/david@example.com/imports/12", []string{"/world/lists/david@example.com/imports/new"}, false},
		{"CalendarEvents.Create", func(c *Client) error {
			_, err := c.CalendarEvents().Create(ctx, CreateCalendarEventParams{CalendarID: 1, Title: "Standup", StartsAt: "2026-04-06", AllDay: true})
			return err
		}, 201, "", []string{"/calendar/events/99"}, false},
		{"CalendarEvents.UpdateOccurrence", func(c *Client) error {
			_, err := c.CalendarEvents().UpdateOccurrence(ctx, EventOccurrence{EventID: 99, Date: time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC)}, OccurrenceScopeThisEvent, UpdateCalendarEventOccurrenceParams{})
			return err
		}, 200, "", []string{"/calendar/events/99", "/calendar/cover"}, false},
		{"Extenzions.Create", func(c *Client) error {
			_, err := c.Extenzions().Create(ctx, 1, CreateExtenzionParams{Name: "sales"})
			return err
		}, 201, "", []string{"/accounts/1/domains/extenzions"}, false},
		{"CalendarEvents.Update", func(c *Client) error {
			_, err := c.CalendarEvents().Update(ctx, 99, UpdateCalendarEventParams{})
			return err
		}, 200, "", []string{"/calendar/events/99"}, false},
		{"Extenzions.Update", func(c *Client) error {
			_, err := c.Extenzions().Update(ctx, 1, 99, UpdateExtenzionParams{Name: "sales"})
			return err
		}, 200, "", []string{"/accounts/1/domains/extenzions/99"}, false},
		{"World.Publish", func(c *Client) error {
			_, err := c.World().Publish(ctx, "Hello", "World")
			return err
		}, 303, "/world/posts/a1b2c3d4", []string{"/messages/5/edit", "/topics/5?expanded_draft=6", "/world/posts/new", "/world/posts/A1B2C3D4"}, false},
		{"Publications.Create", func(c *Client) error {
			_, err := c.Publications().Create(ctx, 41)
			return err
		}, 303, "/topics/41/publication/edit", []string{"/topics/41", "/topics/42/publication/edit"}, true},
		{"Workflows.StageTopic", func(c *Client) error { return c.Workflows().StageTopic(ctx, 41, 8801, 5512) }, 303, "/topics/41/workflows", []string{"/topics/42/workflows"}, true},
	}
}

// formWriteServer answers every form write with status and location, and the reads a
// convenience makes around one (the sender, a publication) with what they expect.
func formWriteServer(t *testing.T, status int, location string, requests *int) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/identity.json" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(identityJSON))
			return
		}
		*requests++
		w.Header().Set("X-Request-Id", "req-guarded")
		if location != "" {
			w.Header().Set("Location", location)
		}
		if status >= 200 && status < 300 && status != http.StatusNoContent {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"id":99,"type":"Calendar::Event","name":"sales","app_url":"https://app.hey.com/contacts/4821"}`))
			return
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	return NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0))
}

func TestFormWrites_SucceedOnTheirOwnAnswer(t *testing.T) {
	for _, write := range formWrites() {
		if write.refusalsOnly {
			continue
		}
		t.Run(write.name, func(t *testing.T) {
			requests := 0
			client := formWriteServer(t, write.successStatus, write.success, &requests)
			if err := write.call(client); err != nil {
				t.Fatalf("expected success, got %v", err)
			}
			if requests != 1 {
				t.Errorf("expected one request and no redirect followed, got %d", requests)
			}
		})
	}
}

// HEY's account guards answer a write with a 303 to an account page before the action runs.
func TestFormWrites_AnAccountGuardRedirectIsAnAPIError(t *testing.T) {
	guards := []string{
		"/accounts/1/reactivation/new",
		"/accounts/1/closed",
		"/accounts/1/family_reactivations/new",
		"/accounts/1/suspension",
		"/accounts",
	}
	for _, write := range formWrites() {
		for _, status := range []int{http.StatusFound, http.StatusSeeOther} {
			for _, guard := range guards {
				requests := 0
				client := formWriteServer(t, status, guard, &requests)
				err := write.call(client)
				assertFormWriteRefused(t, err, status)
				if apiErr := AsError(err); apiErr.RequestID != "req-guarded" {
					t.Errorf("%s: expected the request id, got %q", write.name, apiErr.RequestID)
				}
				if requests != 1 {
					t.Errorf("%s: expected one request and no redirect followed, got %d", write.name, requests)
				}
			}
		}
	}
}

func TestFormWrites_ARedirectElsewhereIsAnAPIError(t *testing.T) {
	for _, write := range formWrites() {
		for _, location := range write.elsewhere {
			requests := 0
			client := formWriteServer(t, http.StatusSeeOther, location, &requests)
			err := write.call(client)
			if err == nil {
				t.Errorf("%s: expected a redirect to %s to be an error", write.name, location)
				continue
			}
			assertFormWriteRefused(t, err, http.StatusSeeOther)
		}
	}
}

// A write that redirects on success does not take a 2xx for one, nor any 3xx but a 302 or
// 303; a write answered with a document takes no 3xx at all.
func TestFormWrites_AnyOtherStatusIsAnAPIError(t *testing.T) {
	for _, write := range formWrites() {
		statuses := []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect}
		if write.success != "" {
			statuses = append(statuses, http.StatusOK)
		}
		for _, status := range statuses {
			location := write.success
			if location == "" {
				location = "/clips"
			}
			requests := 0
			client := formWriteServer(t, status, location, &requests)
			err := write.call(client)
			if err == nil {
				t.Errorf("%s: expected HTTP %d to be an error", write.name, status)
				continue
			}
			if apiErr := AsError(err); apiErr.HTTPStatus != status {
				t.Errorf("%s: expected status %d on the error, got %+v", write.name, status, apiErr)
			}
		}
	}
}

func TestFormSuccess_TheErrorNamesThePathOnly(t *testing.T) {
	_, err := checkFormAnswer(&FormResponse{StatusCode: http.StatusSeeOther, Location: "https://user:secret@app.hey.com/accounts/1/reactivation/new?signature=s3cret#top"}, redirectsTo("/snippets"))
	message := err.Error()
	if !strings.Contains(message, "/accounts/1/reactivation/new") || strings.Contains(message, "secret") || strings.Contains(message, "s3cret") {
		t.Errorf("expected the path alone in %q", message)
	}
}

func TestFormSuccess_ComparesThePathOnly(t *testing.T) {
	want := redirectsTo("/workflows/8801")
	for _, location := range []string{
		"/workflows/8801",
		"/workflows/8801/",
		"/workflows/8801?notice=Saved",
		"https://app.hey.com/workflows/8801",
		"https://elsewhere.example/workflows/8801#top",
	} {
		if !want.matches(&FormResponse{StatusCode: http.StatusSeeOther, Location: location}) {
			t.Errorf("expected %q to match", location)
		}
	}
	for _, location := range []string{"", "/workflows/88010", "/workflows/8801/edit", "/workflows", "workflows", "::"} {
		if want.matches(&FormResponse{StatusCode: http.StatusSeeOther, Location: location}) {
			t.Errorf("expected %q not to match", location)
		}
	}
	// A caller's value is literal, whatever it holds.
	for _, token := range []string{"*", "#"} {
		exact := redirectsToExactly("world", "posts", token)
		if exact.matches(&FormResponse{StatusCode: http.StatusSeeOther, Location: "/world/posts/a1b2c3d4"}) {
			t.Errorf("expected a token of %q to match only itself", token)
		}
		if !exact.matches(&FormResponse{StatusCode: http.StatusSeeOther, Location: "/world/posts/" + url.PathEscape(token)}) {
			t.Errorf("expected a token of %q to match itself", token)
		}
	}
	imports := redirectsTo("/world/lists/*/imports/#")
	for location, ok := range map[string]bool{
		"/world/lists/david@example.com/imports/12":   true,
		"/world/lists/david%40example.com/imports/12": true,
		"/world/lists//imports/12":                    false,
		"/world/lists/david/imports/0":                false,
		"/world/lists/david/imports/new":              false,
	} {
		if imports.matches(&FormResponse{StatusCode: http.StatusFound, Location: location}) != ok {
			t.Errorf("%q: expected match %v", location, ok)
		}
	}
}

// failedOps records the error each operation ended with.
type failedOps struct {
	NoopHooks
	ends []error
}

func (h *failedOps) OnOperationEnd(_ context.Context, _ OperationInfo, err error, _ time.Duration) {
	h.ends = append(h.ends, err)
}

// The hooks hear the operation end with the error the caller gets, not as a success.
func TestFormWrites_HooksHearTheRefusal(t *testing.T) {
	for _, write := range formWrites() {
		hooks := &failedOps{}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/identity.json" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(identityJSON))
				return
			}
			w.Header().Set("Location", "/accounts/1/reactivation/new")
			w.WriteHeader(http.StatusSeeOther)
		}))
		client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0), WithHooks(hooks))
		err := write.call(client)
		server.Close()
		// Publish reads the default sender first, an operation of its own.
		if len(hooks.ends) == 0 || hooks.ends[len(hooks.ends)-1] != err || err == nil {
			t.Errorf("%s: expected the hooks to hear the operation end with %v, heard %v", write.name, err, hooks.ends)
		}
	}
}

// The exported form verbs hand back any 302 or 303, so a convenience sent through one would
// take an account guard's redirect for success. Every convenience in this package goes
// through submitForm or submitMultipart, which make it declare its success answer.
func TestFormConveniences_DeclareTheirSuccess(t *testing.T) {
	rawVerb := regexp.MustCompile(`\.(PostForm|PatchForm|PutForm|DeleteForm|PostMultipart|doFormRequest|doBodyRequest)\(`)
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "client.go" || name == "form_success.go" {
			continue
		}
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(source), "\n") {
			if rawVerb.MatchString(line) {
				t.Errorf("%s:%d sends a form without declaring its success answer: %s", name, i+1, strings.TrimSpace(line))
			}
		}
	}
}

// A 2xx whose document is not the write's answer (a JSON null, a {} naming no record, a body
// that will not decode, an extension naming no contact) is an API error carrying HEY's status and request id, and
// the hooks hear the operation end with it.
func TestFormWrites_A2xxWithoutTheDocumentIsAnAPIError(t *testing.T) {
	writes := []struct {
		name   string
		status int
		call   func(*Client) error
	}{
		{"CalendarEvents.Create", http.StatusCreated, func(c *Client) error {
			recording, err := c.CalendarEvents().Create(context.Background(), CreateCalendarEventParams{CalendarID: 1, Title: "Meeting", StartsAt: "2026-04-06", AllDay: true})
			if recording != nil {
				t.Errorf("expected no recording, got %+v", recording)
			}
			return err
		}},
		{"CalendarEvents.Update", http.StatusOK, func(c *Client) error {
			recording, err := c.CalendarEvents().Update(context.Background(), 99, UpdateCalendarEventParams{})
			if recording != nil {
				t.Errorf("expected no recording, got %+v", recording)
			}
			return err
		}},
		{"CalendarEvents.UpdateOccurrence", http.StatusOK, func(c *Client) error {
			occurrence := EventOccurrence{EventID: 99, Date: time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC)}
			recording, err := c.CalendarEvents().UpdateOccurrence(context.Background(), occurrence, OccurrenceScopeThisEvent, UpdateCalendarEventOccurrenceParams{})
			if recording != nil {
				t.Errorf("expected no recording, got %+v", recording)
			}
			return err
		}},
		{"Extenzions.Create", http.StatusCreated, func(c *Client) error {
			extenzion, err := c.Extenzions().Create(context.Background(), 1, CreateExtenzionParams{Name: "sales"})
			if extenzion != nil {
				t.Errorf("expected no extension, got %+v", extenzion)
			}
			return err
		}},
	}
	for _, write := range writes {
		for _, body := range []string{"null", "{}", `{"id": 0, "type": ""}`, `{"type": "Calendar::Event"}`, `{"id": 0, "type": "Calendar::Event"}`, `{"id": null, "type": ""}`, `{"id": null, "type": "Calendar::Event"}`, "{not json", `{"name": "sales", "app_url": "https://app.hey.com/contacts/all"}`} {
			if strings.Contains(body, "app_url") && !strings.HasPrefix(write.name, "Extenzions") {
				continue
			}
			// The occurrence update alone takes a recording HEY never saved, an explicit null id
			// with its type, as its success (TestCalendarEventsService_UpdateOccurrence_AnUnsavedOccurrenceIsASuccess).
			if body == `{"id": null, "type": "Calendar::Event"}` && write.name == "CalendarEvents.UpdateOccurrence" {
				continue
			}
			hooks := &failedOps{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Request-Id", "req-form-doc")
				w.WriteHeader(write.status)
				_, _ = w.Write([]byte(body))
			}))
			client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0), WithHooks(hooks))
			err := write.call(client)
			server.Close()
			var apiErr *Error
			if !errors.As(err, &apiErr) {
				t.Fatalf("%s %s: expected an *Error, got %v", write.name, body, err)
			}
			if apiErr.Code != CodeAPI || apiErr.HTTPStatus != write.status || apiErr.RequestID != "req-form-doc" || apiErr.Retryable {
				t.Errorf("%s %s: expected a non-retryable api_error with status %d and the request id, got %+v", write.name, body, write.status, apiErr)
			}
			if len(hooks.ends) != 1 || hooks.ends[0] != err {
				t.Errorf("%s %s: expected the hooks to hear the operation end with %v, heard %v", write.name, body, err, hooks.ends)
			}
		}
	}
}
