package hey

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// redirectingServer answers every request as answer says and counts them, so a test can
// tell a redirect taken as the answer from one that was followed.
func redirectingServer(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) (*Client, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(3)), &requests
}

// HEY answers an undo with a 303 to the draft. The redirect is the answer: it names the
// entry called back, and following it would only read a page.
func TestTopicsService_UndoSendAnswersTheEntryCalledBack(t *testing.T) {
	for name, location := range map[string]string{
		"a message on a thread of its own": "/messages/77/edit",
		"a reply":                          "/topics/9?expanded_draft=77",
		"an absolute URL":                  "https://app.hey.com/messages/77/edit?native_undo=true",
	} {
		t.Run(name, func(t *testing.T) {
			var method, path, authorization string
			client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
				method, path, authorization = r.Method, r.URL.Path, r.Header.Get("Authorization")
				w.Header().Set("Location", location)
				w.WriteHeader(http.StatusSeeOther)
			})

			entryID, err := client.Topics().UndoSend(context.Background(), 9)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if entryID != 77 {
				t.Errorf("expected entry 77 called back, got %d", entryID)
			}
			if method != http.MethodPost || path != "/topics/9/undo_send.json" {
				t.Errorf("expected POST /topics/9/undo_send.json, got %s %s", method, path)
			}
			if authorization != "Bearer t" {
				t.Errorf("expected the undo to be signed, got %q", authorization)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("expected the redirect to be the answer, not followed: %d requests", got)
			}
		})
	}
}

// A redirect that names no entry is still an undo: HEY acted. The caller learns only that
// it can't say which entry it was.
func TestTopicsService_UndoSendAnswersNoEntryWhenTheRedirectNamesNone(t *testing.T) {
	client, _ := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/somewhere/else")
		w.WriteHeader(http.StatusSeeOther)
	})

	entryID, err := client.Topics().UndoSend(context.Background(), 9)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entryID != 0 {
		t.Errorf("expected no entry named, got %d", entryID)
	}
}

// Once the delay has run out HEY answers 400: too late, told apart from an undo by its
// status, and never asked twice.
func TestTopicsService_UndoSendTooLate(t *testing.T) {
	client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})

	entryID, err := client.Topics().UndoSend(context.Background(), 9)
	if err == nil {
		t.Fatal("expected an error once nothing is left to undo")
	}
	if apiErr := AsError(err); apiErr.HTTPStatus != http.StatusBadRequest || apiErr.Code != CodeAPI {
		t.Errorf("expected an API error with status 400, got %+v", apiErr)
	}
	if entryID != 0 {
		t.Errorf("expected no entry, got %d", entryID)
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("expected one request, got %d", got)
	}
}

// A second undo calls back the next delayed entry, so a failure is never sent again,
// whatever the client's retry budget.
func TestTopicsService_UndoSendIsNotResentAfterAFailure(t *testing.T) {
	client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})

	if _, err := client.Topics().UndoSend(context.Background(), 9); err == nil {
		t.Fatal("expected the 503 to surface")
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("expected the undo to be sent once, got %d requests", got)
	}
}

func TestUndoneEntryID(t *testing.T) {
	for location, want := range map[string]int64{
		"/messages/77/edit":                                              77,
		"https://app.hey.com/messages/77/edit":                           77,
		"https://app.hey.com/messages/77/edit?native_undo=true&notice=x": 77,
		"/topics/9?expanded_draft=77":                                    77,
		"https://app.hey.com/topics/9?expanded_draft=77#__entry_77":      77,
		"https://app.hey.com/collections/5?expanded_draft=77#__entry_77": 77, // a reply on a collection's comment thread
	} {
		if got, ok := UndoneEntryID(location); !ok || got != want {
			t.Errorf("UndoneEntryID(%q) = %d, %v; want %d", location, got, ok, want)
		}
	}
	for _, location := range []string{
		"",
		"/topics/9", // where HEY's pages send a browser with nothing to undo
		"/topics/9?expanded_draft=",
		"/topics/9?expanded_draft=abc",
		"/topics/9?expanded_draft=-4",
		"/messages/77", // the message, not its draft
		"/messages/abc/edit",
		"/messages/0/edit",
		"/entries/77/edit",
		"/topics/9/entries?expanded_draft=77",
		"/collections/5", // the collection alone
		"/collections/5/topics?expanded_draft=77",
		"not a url at all: %",
	} {
		if got, ok := UndoneEntryID(location); ok {
			t.Errorf("UndoneEntryID(%q) = %d, want no entry", location, got)
		}
	}
}

// HEY answers an entry restore with a 303 to the thread. The redirect is the answer: a
// read of the thread that failed would report a restore that went through as one that
// did not.
func TestEntriesService_RestoreTakesTheRedirectAsTheAnswer(t *testing.T) {
	var method, path string
	client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		method, path = r.Method, r.URL.Path
		w.Header().Set("Location", "/topics/9")
		w.WriteHeader(http.StatusSeeOther)
	})

	if err := client.Entries().Restore(context.Background(), 77); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if method != http.MethodPut || path != "/entries/77/status/active.json" {
		t.Errorf("expected PUT /entries/77/status/active.json, got %s %s", method, path)
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("expected the redirect to be the answer, not followed: %d requests", got)
	}
}

func TestEntriesService_RestoreSurfacesARefusal(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
		client, _ := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		})

		err := client.Entries().Restore(context.Background(), 77)
		if err == nil {
			t.Fatalf("expected HTTP %d to surface", status)
		}
		if apiErr := AsError(err); apiErr.HTTPStatus != status {
			t.Errorf("expected status %d on the error, got %+v", status, apiErr)
		}
	}
}

func TestPutFormCapturesTheRedirect(t *testing.T) {
	client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("expected a PUT, got %s", r.Method)
		}
		if got := r.Header.Get("Content-Type"); got != "" {
			t.Errorf("expected no content type on a PUT without a body, got %q", got)
		}
		w.Header().Set("Location", "/topics/9")
		w.WriteHeader(http.StatusSeeOther)
	})

	resp, err := client.PutForm(context.Background(), "/entries/77/status/active.json", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.StatusCode != http.StatusSeeOther || resp.Location != "/topics/9" {
		t.Errorf("expected the 303 and its Location, got %+v", resp)
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("expected one request, got %d", got)
	}
}

// Only a 302 or a 303 is HEY saying the write is done. A 301, 307 or 308 asks for it to be
// sent again somewhere else: the hop is not taken, and it is an error with that status,
// never an undo or a restore reported as done that reached nowhere.
func TestRedirectAsAnswerTakesOnlyACompletedWritesRedirect(t *testing.T) {
	type write struct {
		send     func(*Client) (int64, error)
		location string // where HEY sends the write it made
	}
	writes := map[string]write{
		"undo": {func(c *Client) (int64, error) { return c.Topics().UndoSend(context.Background(), 9) }, "/messages/77/edit"},
		"restore": {func(c *Client) (int64, error) {
			return 0, c.Entries().Restore(context.Background(), 77)
		}, "/topics/9"},
	}
	for name, w := range writes {
		write, location := w.send, w.location
		for _, status := range []int{http.StatusFound, http.StatusSeeOther} {
			client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", location)
				w.WriteHeader(status)
			})
			if _, err := write(client); err != nil {
				t.Errorf("%s: expected a %d to be the answer, got %v", name, status, err)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("%s: expected one request for a %d, got %d", name, status, got)
			}
		}
		for _, status := range []int{http.StatusMovedPermanently, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
			client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", location)
				w.WriteHeader(status)
			})
			entryID, err := write(client)
			if err == nil {
				t.Fatalf("%s: expected a %d to be an error, not the write done", name, status)
			}
			if apiErr := AsError(err); apiErr.HTTPStatus != status {
				t.Errorf("%s: expected status %d on the error, got %+v", name, status, apiErr)
			}
			if entryID != 0 {
				t.Errorf("%s: expected no entry from a %d, got %d", name, status, entryID)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("%s: expected the %d not to be followed or resent, got %d requests", name, status, got)
			}
		}
	}
}

// brokenRedirect answers a 303 whose body is cut off: it promises more bytes than it sends
// and drops the connection, so reading the body fails after the status has arrived.
func brokenRedirect(location string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", location)
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusSeeOther)
		_, _ = w.Write([]byte("<html>"))
		if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
			_ = conn.Close()
		}
	}
}

// The redirect is the answer even when its body never arrives: the undo went through, and
// reporting it as failed would invite a second undo that calls back the next held message.
func TestTopicsService_UndoSendTakesTheRedirectBeforeItsBody(t *testing.T) {
	client, requests := redirectingServer(t, brokenRedirect("/messages/77/edit"))

	entryID, err := client.Topics().UndoSend(context.Background(), 9)
	if err != nil {
		t.Fatalf("expected the undo to stand, got %v", err)
	}
	if entryID != 77 {
		t.Errorf("expected entry 77 called back, got %d", entryID)
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("expected one request, got %d", got)
	}
}

func TestEntriesService_RestoreTakesTheRedirectBeforeItsBody(t *testing.T) {
	client, _ := redirectingServer(t, brokenRedirect("/topics/9"))

	if err := client.Entries().Restore(context.Background(), 77); err != nil {
		t.Fatalf("expected the restore to stand, got %v", err)
	}
}

// An error answer still goes through the generated parser, so a body past the cap keeps
// ErrResponseTooLarge on the error beside its status.
func TestUndoAndRestoreKeepARefusedErrorBodysCause(t *testing.T) {
	oversized404 := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"` + strings.Repeat("x", 4096) + `"}`))
	}
	client, _ := newCappedTestClient(t, oversized404)

	_, err := client.Topics().UndoSend(context.Background(), 9)
	assertRefusedNotFound(t, "UndoSend", err)
	assertRefusedNotFound(t, "Restore", client.Entries().Restore(context.Background(), 77))
}

func assertRefusedNotFound(t *testing.T, name string, err error) {
	t.Helper()
	if !errors.Is(err, ErrResponseTooLarge) {
		t.Errorf("%s: err = %v, want one that wraps ErrResponseTooLarge", name, err)
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.HTTPStatus != http.StatusNotFound {
		t.Errorf("%s: err = %v, want the 404 it answered", name, err)
	}
}

// HEY restores an entry and redirects to its thread, and only that redirect is the
// restore: it answers others when it restored nothing, and none is followed.
func TestEntriesService_RestoreTellsARestoreFromARedirectThatIsNot(t *testing.T) {
	for _, tc := range []struct {
		name, location, says string
	}{
		{"a held message HEY could not send", "/messages/77/edit", "could not send the message Undo Send holds"},
		{"a held reply HEY could not send", "/topics/9?expanded_draft=77", "not the entry's thread"},
		{"an account waiting on its family organizer", "/accounts/5/family_reactivations/new", "family organizer"},
		{"anywhere else", "/somewhere/else", "not the entry's thread"},
		{"another entry's thread entry", "/topics/9/entries/77", "not the entry's thread"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", tc.location)
				w.WriteHeader(http.StatusFound)
			})
			err := client.Entries().Restore(context.Background(), 77)
			if err == nil {
				t.Fatal("expected an error: nothing was restored")
			}
			apiErr := AsError(err)
			if apiErr.Code != CodeAPI || apiErr.HTTPStatus != http.StatusFound {
				t.Errorf("expected an API error with the 302's status, got %+v", apiErr)
			}
			if !strings.Contains(apiErr.Message, tc.says) {
				t.Errorf("expected the message to say %q, got %q", tc.says, apiErr.Message)
			}
			if strings.Contains(apiErr.Message, tc.location) {
				t.Errorf("expected the message not to quote the Location, got %q", apiErr.Message)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("expected the redirect not to be followed or resent, got %d requests", got)
			}
		})
	}
}

func TestRestoredTopicID(t *testing.T) {
	for location, want := range map[string]int64{
		"/topics/9":                      9,
		"https://app.hey.com/topics/9":   9,
		"https://app.hey.com/topics/9/":  9,
		"/topics/9?notice=Restored":      9,
		"https://app.hey.com/topics/9#x": 9,
	} {
		if got, ok := RestoredTopicID(location); !ok || got != want {
			t.Errorf("RestoredTopicID(%q) = %d, %v; want %d", location, got, ok, want)
		}
	}
	for _, location := range []string{
		"", "/topics", "/topics/0", "/topics/-1", "/topics/abc", "/topics/9/entries",
		"/topics/9?expanded_draft=77", "/messages/77/edit", "/accounts/5/family_reactivations/new",
		"not a url at all: %",
	} {
		if got, ok := RestoredTopicID(location); ok {
			t.Errorf("RestoredTopicID(%q) = %d, want no thread", location, got)
		}
	}
}

// HEY acknowledges a spam mark with a 204 alone. A redirect is HEY marking nothing: one to
// the draft's editor when it could not send a held message, one to the family reactivation
// page. Neither is followed, and both are errors carrying the redirect's status.
func TestEntriesService_MarkSpamTakesOnlyTheAcknowledgement(t *testing.T) {
	var method, path string
	client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	if err := client.Entries().MarkSpam(context.Background(), 77); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if method != http.MethodPut || path != "/entries/77/status/spam.json" {
		t.Errorf("expected PUT /entries/77/status/spam.json, got %s %s", method, path)
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("expected one request, got %d", got)
	}

	for location, says := range map[string]string{
		"/messages/77/edit":                    "could not send the message Undo Send holds",
		"/accounts/5/family_reactivations/new": "family organizer",
		"/":                                    "rather than marking",
	} {
		for _, status := range []int{http.StatusFound, http.StatusSeeOther} {
			client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					w.WriteHeader(http.StatusOK)
					return
				}
				w.Header().Set("Location", location)
				w.WriteHeader(status)
			})
			err := client.Entries().MarkSpam(context.Background(), 77)
			if err == nil {
				t.Fatalf("%s %d: expected an error, not a mark", location, status)
			}
			if apiErr := AsError(err); apiErr.HTTPStatus != status || !strings.Contains(apiErr.Message, says) {
				t.Errorf("%s %d: expected status %d saying %q, got %+v", location, status, status, says, apiErr)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("%s %d: expected the redirect not followed or resent, got %d requests", location, status, got)
			}
		}
	}
}

// Marking spam or restoring can send what Undo Send holds, so a failure is not sent again.
func TestEntriesService_SpamAndRestoreAreNotResentAfterAFailure(t *testing.T) {
	for name, send := range map[string]func(*Client) error{
		"spam":    func(c *Client) error { return c.Entries().MarkSpam(context.Background(), 77) },
		"restore": func(c *Client) error { return c.Entries().Restore(context.Background(), 77) },
		"ham":     func(c *Client) error { return c.Topics().MarkHam(context.Background(), 9) },
	} {
		client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		})
		if err := send(client); err == nil {
			t.Fatalf("%s: expected the 503 to surface", name)
		}
		if got := requests.Load(); got != 1 {
			t.Errorf("%s: expected one request, got %d", name, got)
		}
	}
}

// HEY saves a draft with a 204. An entry sent and since trashed is redirected to where it
// was, saving nothing; followed, the redirect read as a 200 and the save as done.
func TestMessagesService_UpdateDraftRedirectIsNotASave(t *testing.T) {
	// A 307 or 308 HEY never sends here is no save either, and its body is not read.
	for _, status := range []int{http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				w.Header().Set("Content-Type", "text/html")
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("Location", "/topics/9")
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(status)
			_, _ = w.Write([]byte("{"))
		})
		err := client.Messages().UpdateDraft(context.Background(), 77, DraftContent{Subject: "s", Content: "c", ActingSenderID: 5})
		if err == nil {
			t.Fatalf("%d: expected an error, not a save", status)
		}
		if apiErr := AsError(err); apiErr.HTTPStatus != status || !strings.Contains(apiErr.Message, "did not save") {
			t.Errorf("%d: expected status %d saying it did not save, got %+v", status, status, apiErr)
		}
		if got := requests.Load(); got != 1 {
			t.Errorf("%d: expected the redirect not followed, got %d requests", status, got)
		}
	}

	client, _ := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/messages/77/edit")
		w.WriteHeader(http.StatusNoContent)
	})
	if err := client.Messages().UpdateDraft(context.Background(), 77, DraftContent{Subject: "s", Content: "c", ActingSenderID: 5}); err != nil {
		t.Errorf("expected the 204 to be the save, got %v", err)
	}
}

// A send HEY refuses before it chooses between saving and sending is a redirect: to the
// thread of a message sent and since trashed, or to wherever a draft HEY kept unsent goes.
// Followed, it read as a send. None is followed, and each is an error with its status.
func TestMessagesService_SendDraftRedirectIsNotASend(t *testing.T) {
	cases := []struct {
		status   int
		location string
		kept     int64 // the draft the redirect names as kept; 0 for none
	}{
		{http.StatusSeeOther, "/topics/9", 0},
		{http.StatusSeeOther, "/", 0},
		{http.StatusSeeOther, "/topics/nettings", 0},
		{http.StatusSeeOther, "/messages/77/edit", 77},
		{http.StatusSeeOther, "/topics/9?expanded_draft=77#__entry_77", 77},
		{http.StatusTemporaryRedirect, "/messages/77/edit", 0},
		{http.StatusFound, "https://app.hey.com/topics/9", 0},
		// The composer is no post: its segment is not a token.
		{http.StatusSeeOther, "/world/posts/new", 0},
		// A 307 or 308 to a post asks for the write again; it is not HEY's answer.
		{http.StatusTemporaryRedirect, "/world/posts/1a2b3c4d", 0},
		{http.StatusPermanentRedirect, "/world/posts/1a2b3c4d", 0},
	}
	for _, c := range cases {
		client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":77,"topic_id":9}`))
				return
			}
			w.Header().Set("Location", c.location)
			w.Header().Set("X-Request-Id", "req-send")
			w.WriteHeader(c.status)
		})
		sent, err := client.Messages().SendDraft(context.Background(), 77, DraftContent{Subject: "s", Content: "c", To: []string{"a@example.com"}, ActingSenderID: 5})
		if err == nil {
			t.Fatalf("%d %s: expected an error, not a send (%+v)", c.status, c.location, sent)
		}
		apiErr := AsError(err)
		if apiErr.HTTPStatus != c.status || apiErr.Retryable || apiErr.RequestID != "req-send" || !strings.Contains(apiErr.Message, "did not send") {
			t.Errorf("%d %s: expected status %d saying it did not send, got %+v", c.status, c.location, c.status, apiErr)
		}
		if apiErr.KeptDraftID != c.kept {
			t.Errorf("%d %s: KeptDraftID = %d, want %d", c.status, c.location, apiErr.KeptDraftID, c.kept)
		}
		if got := requests.Load(); got != 1 {
			t.Errorf("%d %s: expected the redirect not followed, got %d requests", c.status, c.location, got)
		}
	}
}

// A draft addressed to HEY World is published, and HEY answers with a redirect to the post.
// That redirect is the send: it is not followed and not an error.
func TestMessagesService_SendDraftToHEYWorldIsASend(t *testing.T) {
	for _, location := range []string{"/world/posts/1a2b3c4d?bypass_backlink=true", "https://app.hey.com/world/posts/1a2b3c4d"} {
		for _, status := range []int{http.StatusFound, http.StatusSeeOther} {
			client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", location)
				w.WriteHeader(status)
			})
			sent, err := client.Messages().SendDraft(context.Background(), 77, DraftContent{Subject: "s", Content: "c", To: []string{"world@hey.com"}, ActingSenderID: 5})
			if err != nil {
				t.Fatalf("%d %s: expected the post's redirect to be the send, got %v", status, location, err)
			}
			if sent == nil || sent.Id != 0 || sent.Delayed {
				t.Errorf("%d %s: expected an empty SentMessage, got %+v", status, location, sent)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("%d %s: expected the redirect not followed, got %d requests", status, location, got)
			}
		}
	}
}

// The family reactivation redirect reads as what it is, on a send as on any entry write.
func TestMessagesService_SendDraftOnAnInactiveFamilyAccount(t *testing.T) {
	client, _ := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/accounts/5/family_reactivations/new")
		w.WriteHeader(http.StatusSeeOther)
	})
	_, err := client.Messages().SendDraft(context.Background(), 77, DraftContent{Subject: "s", Content: "c", To: []string{"a@example.com"}, ActingSenderID: 5})
	if apiErr := AsError(err); err == nil || apiErr.HTTPStatus != http.StatusSeeOther || !strings.Contains(apiErr.Message, "nothing was sent") {
		t.Errorf("expected the family reactivation read as nothing sent, got %v", err)
	}
}

// brokenError answers status with a JSON body cut off: it promises more bytes than it
// sends and drops the connection.
func brokenError(t *testing.T, status int) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":`))
		// Flushed first, so the client reads the start of the body before the connection
		// drops: a hijack discards what is still buffered.
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("the fixture cannot flush the partial body")
			return
		}
		flusher.Flush()
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Errorf("the fixture cannot drop the connection: %v", err)
			return
		}
		_ = conn.Close()
	}
}

// An error body cut short is still its status's error: a 404 or a 401 must not read as a
// network failure.
func TestACutShortErrorBodyKeepsItsStatus(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
	}{
		{http.StatusNotFound, CodeNotFound},
		{http.StatusUnauthorized, CodeAuth},
		{http.StatusUnprocessableEntity, CodeValidation},
	} {
		client, _ := redirectingServer(t, brokenError(t, tc.status))
		err := client.Entries().Restore(context.Background(), 77)
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.HTTPStatus != tc.status || apiErr.Code != tc.code {
			t.Errorf("%d: expected a %s error with its status, got %v", tc.status, tc.code, err)
		}
		_, err = client.Topics().Get(context.Background(), 9)
		if !errors.As(err, &apiErr) || apiErr.HTTPStatus != tc.status {
			t.Errorf("%d: expected a read to keep its status too, got %v", tc.status, err)
		}
	}
}
