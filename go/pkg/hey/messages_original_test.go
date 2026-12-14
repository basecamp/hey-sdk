package hey

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

const originalSource = "From: ada@example.com\r\nTo: bob@example.com\r\nSubject: Plans\r\n\r\nSee you Friday.\r\n"

func TestMessagesService_DownloadOriginal(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/messages/42/original" {
			t.Errorf("request = %s %s, want GET /messages/42/original", r.Method, r.URL.Path)
		}
		if r.Header.Get("Accept") != "message/rfc822" {
			t.Errorf("Accept = %q, want message/rfc822", r.Header.Get("Accept"))
		}
		if r.Header.Get("Authorization") != "Bearer t" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "message/rfc822")
		_, _ = w.Write([]byte(originalSource))
	}))
	t.Cleanup(srv.Close)
	hooks := &recordingHook{}
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0), WithHooks(hooks))

	var destination bytes.Buffer
	written, err := client.Messages().DownloadOriginal(context.Background(), 42, &destination)
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	if destination.String() != originalSource || written != int64(len(originalSource)) {
		t.Errorf("wrote %d bytes: %q", written, destination.String())
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
	want := []string{"Messages.DownloadMessageOriginal"}
	if !reflect.DeepEqual(hooks.starts, want) || !reflect.DeepEqual(hooks.ends, want) {
		t.Errorf("hooks = %v / %v, want %v", hooks.starts, hooks.ends, want)
	}
}

func TestMessagesService_DownloadOriginalOfAMessageNeverEmailedIsNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	var destination bytes.Buffer
	written, err := client.Messages().DownloadOriginal(context.Background(), 42, &destination)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != CodeNotFound {
		t.Fatalf("err = %v, want not found", err)
	}
	if written != 0 || destination.Len() != 0 {
		t.Errorf("wrote %d bytes on a 404: %q", written, destination.String())
	}
}

func TestMessagesService_DownloadOriginalIsResentOnlyBeforeItsFirstByte(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(originalSource))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"},
		WithMaxRetries(3), WithBaseDelay(time.Millisecond), WithMaxJitter(time.Millisecond))

	var destination bytes.Buffer
	if _, err := client.Messages().DownloadOriginal(context.Background(), 42, &destination); err != nil {
		t.Fatalf("download after a 503: %v", err)
	}
	if destination.String() != originalSource || requests.Load() != 2 {
		t.Errorf("after %d requests wrote %q", requests.Load(), destination.String())
	}

	requests.Store(1)
	partial := &failingStreamWriter{limit: 4}
	written, err := client.Messages().DownloadOriginal(context.Background(), 42, partial)
	if err == nil || written != 4 || requests.Load() != 2 {
		t.Errorf("a failed write after 4 bytes = %d, %v after %d requests; want it not resent", written, err, requests.Load())
	}
}

func TestMessagesService_DownloadOriginalNeedsADestination(t *testing.T) {
	client := NewClient(&Config{BaseURL: "http://127.0.0.1:9"}, &StaticTokenProvider{Token: "t"})
	if _, err := client.Messages().DownloadOriginal(context.Background(), 42, nil); err == nil {
		t.Fatal("a download with no destination went out")
	}
}
