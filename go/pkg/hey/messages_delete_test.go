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
)

func TestMessagesService_Delete(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodDelete || r.URL.Path != "/messages/42.json" {
			t.Errorf("request = %s %s, want DELETE /messages/42.json", r.Method, r.URL.Path)
		}
		if r.Header.Get("Accept") != "application/json" {
			t.Errorf("Accept = %q, want application/json", r.Header.Get("Accept"))
		}
		if r.URL.RawQuery != "" {
			t.Errorf("query = %q, want no draft-only status or other query", r.URL.RawQuery)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || len(body) != 0 {
			t.Errorf("body = %q, error = %v, want no body", body, err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	hooks := &recordingHook{}
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0), WithHooks(hooks))

	if err := client.Messages().Delete(context.Background(), 42); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("requests = %d, want one message mutation without a read-back", got)
	}
	want := []string{"Messages.DeleteMessage"}
	if !reflect.DeepEqual(hooks.starts, want) || !reflect.DeepEqual(hooks.ends, want) {
		t.Errorf("hooks = %v / %v, want %v", hooks.starts, hooks.ends, want)
	}
}

func TestMessagesService_DeleteErrors(t *testing.T) {
	for _, status := range []int{303, 401, 403, 404, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.URL.Path != "/messages/42.json" {
					w.WriteHeader(http.StatusOK)
					return
				}
				w.Header().Set("Location", "/topics/9")
				w.Header().Set("X-Request-Id", "req-delete-failed")
				w.WriteHeader(status)
			}))
			t.Cleanup(srv.Close)
			client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

			err := client.Messages().Delete(context.Background(), 42)
			var sdkError *Error
			if !errors.As(err, &sdkError) || sdkError.HTTPStatus != status || sdkError.RequestID != "req-delete-failed" {
				t.Fatalf("error = %v, want SDK error with status %d and request ID", err, status)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("requests = %d, want one request with no redirect following", got)
			}
		})
	}
}
