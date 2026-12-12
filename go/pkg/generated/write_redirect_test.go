package generated

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// The generated client on its own follows no write's redirect either: on a plain
// *http.Client, a write's 3xx is its answer, its body unread, and nothing goes to the
// Location (basecamp-sdk SPEC §13 "Redirect Handling"). A read still follows.
func TestTheGeneratedClientFollowsNoWritesRedirect(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308} {
		var mu sync.Mutex
		var sent []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			sent = append(sent, r.Method+" "+r.URL.Path)
			mu.Unlock()
			switch r.URL.Path {
			case "/topics/9/undo_send.json":
				w.Header().Set("Location", "/messages/77/edit")
				w.WriteHeader(status)
				_, _ = io.WriteString(w, strings.Repeat("x", 4096))
			case "/topics/9":
				w.Header().Set("Location", "/topics/10")
				w.WriteHeader(status)
			default:
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, "{}")
			}
		}))
		client, err := NewClientWithResponses(server.URL)
		if err != nil {
			t.Fatal(err)
		}

		resp, err := client.UndoTopicSendWithResponse(context.Background(), 9)
		if err != nil {
			t.Fatalf("%d: %v", status, err)
		}
		if resp.StatusCode() != status || len(resp.Body) != 0 {
			t.Errorf("%d: answered %d with %d body bytes, want the %d alone", status, resp.StatusCode(), len(resp.Body), status)
		}
		read, err := client.GetTopicWithResponse(context.Background(), 9)
		if err != nil {
			t.Fatalf("%d: %v", status, err)
		}
		if read.StatusCode() != http.StatusOK {
			t.Errorf("%d: the read answered %d, want its redirect followed to 200", status, read.StatusCode())
		}
		mu.Lock()
		got := strings.Join(sent, ", ")
		mu.Unlock()
		if want := "POST /topics/9/undo_send.json, GET /topics/9, GET /topics/10"; got != want {
			t.Errorf("%d: sent %s; want %s", status, got, want)
		}
		server.Close()
	}
}
