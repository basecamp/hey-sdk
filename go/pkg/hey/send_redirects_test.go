package hey

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// A new message, a reply and a draft save follow no redirect. HEY enters a new message or a
// reply as a draft before it delivers it, and answers one it keeps unsent with a redirect:
// to the draft's editor, or to the thread with the draft expanded. Followed, that page read
// as a send. Each is an error with its status, and the only request sent.
func TestSendAndReplyRedirectIsNotASend(t *testing.T) {
	locations := []struct {
		status   int
		location string
		kept     int64 // the draft the redirect names as kept; 0 for none
	}{
		{http.StatusSeeOther, "/messages/77/edit", 77},
		{http.StatusSeeOther, "/topics/9?expanded_draft=77", 77},
		// HEY anchors a reply's draft in its thread; the fragment is not part of the id.
		{http.StatusSeeOther, "/topics/9?expanded_draft=77#__entry_77", 77},
		// A 307 or 308 asks for the write again elsewhere; it names no draft HEY kept.
		{http.StatusTemporaryRedirect, "/messages/77/edit", 0},
		{http.StatusFound, "https://app.hey.com/messages/77/edit", 77},
		{http.StatusSeeOther, "/topics/9", 0},
		{http.StatusSeeOther, "/topics/9?expanded_draft=draft", 0},
		{http.StatusSeeOther, "/messages/0/edit", 0},
		// The composer is no post: its segment is not a token.
		{http.StatusSeeOther, "/world/posts/new", 0},
		// A 307 or 308 to a post asks for the write again; it is not HEY's answer.
		{http.StatusTemporaryRedirect, "/world/posts/1a2b3c4d", 0},
		{http.StatusPermanentRedirect, "/world/posts/1a2b3c4d", 0},
	}
	sends := map[string]func(*Client) (any, error){
		"Send": func(c *Client) (any, error) {
			return c.Messages().Send(context.Background(), MessageContent{Subject: "s", Content: "c", To: []string{"a@example.com"}, ActingSenderID: 5})
		},
		"CreateReply": func(c *Client) (any, error) {
			return c.Entries().CreateReply(context.Background(), 70, 5, "Re: s", "c", []string{"a@example.com"}, nil, nil)
		},
	}
	for name, send := range sends {
		for _, c := range locations {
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
			sent, err := send(client)
			if err == nil {
				t.Fatalf("%s %d %s: expected an error, not a send (%+v)", name, c.status, c.location, sent)
			}
			apiErr := AsError(err)
			if apiErr.HTTPStatus != c.status || apiErr.Retryable || apiErr.RequestID != "req-send" || !strings.Contains(apiErr.Message, "did not send") {
				t.Errorf("%s %d %s: expected status %d saying it did not send, got %+v", name, c.status, c.location, c.status, apiErr)
			}
			if apiErr.KeptDraftID != c.kept {
				t.Errorf("%s %d %s: KeptDraftID = %d, want %d", name, c.status, c.location, apiErr.KeptDraftID, c.kept)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("%s %d %s: expected the redirect not followed, got %d requests", name, c.status, c.location, got)
			}
		}
	}
}

// HEY's answer to a reply never names a HEY World post, so a redirect to one is no send of it.
func TestCreateReplyRedirectToAWorldPostIsNotASend(t *testing.T) {
	client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/world/posts/1a2b3c4d")
		w.WriteHeader(http.StatusSeeOther)
	})
	_, err := client.Entries().CreateReply(context.Background(), 70, 5, "Re: s", "c", []string{"a@example.com"}, nil, nil)
	if apiErr := AsError(err); err == nil || apiErr.HTTPStatus != http.StatusSeeOther {
		t.Errorf("expected a 303 error, got %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("expected the redirect not followed, got %d requests", got)
	}
}

// A message addressed to HEY World alone is published, and HEY answers with a redirect to
// the post. That redirect is the send: it is not followed and not an error.
func TestMessagesService_SendToHEYWorldIsASend(t *testing.T) {
	for _, location := range []string{"/world/posts/1a2b3c4d?bypass_backlink=true", "https://app.hey.com/world/posts/1a2b3c4d"} {
		for _, status := range []int{http.StatusFound, http.StatusSeeOther} {
			client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", location)
				w.WriteHeader(status)
			})
			sent, err := client.Messages().Send(context.Background(), MessageContent{Subject: "s", Content: "c", To: []string{"world@hey.com"}, ActingSenderID: 5})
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

// A draft save is a 204 and its Location. A redirect is no save, even one whose Location
// ends in a number the draft id reader would take: it is an error with its status.
func TestDraftSaveRedirectIsNotASave(t *testing.T) {
	saves := map[string]func(*Client) (int64, error){
		"CreateDraft": func(c *Client) (int64, error) {
			return c.Messages().CreateDraft(context.Background(), DraftContent{Subject: "s", Content: "c", ActingSenderID: 5})
		},
		"CreateReplyDraft": func(c *Client) (int64, error) {
			return c.Entries().CreateReplyDraft(context.Background(), 70, 5, "Re: s", "c", nil, nil, nil)
		},
	}
	for name, save := range saves {
		for _, location := range []string{"/topics/9", "/messages/77", "/accounts/5/family_reactivations/new"} {
			client, requests := redirectingServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", location)
				w.Header().Set("X-Request-Id", "req-save")
				w.WriteHeader(http.StatusSeeOther)
			})
			id, err := save(client)
			if err == nil {
				t.Fatalf("%s %s: expected an error, not draft %d", name, location, id)
			}
			apiErr := AsError(err)
			if apiErr.HTTPStatus != http.StatusSeeOther || apiErr.RequestID != "req-save" || !strings.Contains(apiErr.Message, "save") {
				t.Errorf("%s %s: expected a 303 error saying nothing was saved, got %+v", name, location, apiErr)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("%s %s: expected the redirect not followed, got %d requests", name, location, got)
			}
		}
	}
}
