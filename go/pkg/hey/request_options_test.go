package hey

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// statusServer answers every request with the statuses in turn, the last one for good,
// and counts what it was sent.
func statusServer(t *testing.T, statuses ...int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(hits.Add(1))
		status := statuses[min(n, len(statuses))-1]
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = fmt.Fprint(w, `[{"id":7,"name":"Imbox"}]`)
		}
	}))
	t.Cleanup(server.Close)
	return server, &hits
}

func retryingTestClient(url string, provider TokenProvider) *Client {
	return NewClient(&Config{BaseURL: url}, provider,
		WithBaseDelay(time.Millisecond), WithMaxJitter(time.Millisecond))
}

// NoRetry sends a modelled read once though its policy would resend the 503, and leaves
// the next call made without it to the policy.
func TestNoRetrySendsAGeneratedReadOnce(t *testing.T) {
	server, hits := statusServer(t, http.StatusServiceUnavailable)
	client := retryingTestClient(server.URL, &StaticTokenProvider{Token: "token"})

	_, err := client.Boxes().List(WithRequestOptions(context.Background(), RequestOptions{NoRetry: true}))
	if err == nil {
		t.Fatal("expected the 503 as an error")
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("NoRetry: sent %d times, want 1", got)
	}

	hits.Store(0)
	if _, err := client.Boxes().List(context.Background()); err == nil {
		t.Fatal("expected the 503 as an error")
	}
	if got := hits.Load(); got != 3 {
		t.Fatalf("without options: sent %d times, want the policy's 3", got)
	}
}

// The raw helpers honour NoRetry as the modelled operations do.
func TestNoRetrySendsARawReadOnce(t *testing.T) {
	server, hits := statusServer(t, http.StatusServiceUnavailable)
	client := retryingTestClient(server.URL, &StaticTokenProvider{Token: "token"})

	if _, err := client.Get(WithRequestOptions(context.Background(), RequestOptions{NoRetry: true}), "/boxes.json"); err == nil {
		t.Fatal("expected the 503 as an error")
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("NoRetry: sent %d times, want 1", got)
	}
}

// A 429 is a resend the raw path waits out; NoRetry hands it back instead.
func TestNoRetryHandsBackARawReads429(t *testing.T) {
	server, hits := statusServer(t, http.StatusTooManyRequests, http.StatusOK)
	client := retryingTestClient(server.URL, &StaticTokenProvider{Token: "token"})

	if _, err := client.Get(WithRequestOptions(context.Background(), RequestOptions{NoRetry: true}), "/boxes.json"); err == nil {
		t.Fatal("expected the 429 as an error")
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("NoRetry: sent %d times, want 1", got)
	}
}

// A 401 a refresh answered is no retry: HEY acted on nothing, so it is sent again under
// NoRetry too, on the modelled path and the raw one.
func TestNoRetryStillResendsARefreshed401(t *testing.T) {
	for _, path := range []string{"generated", "raw"} {
		t.Run(path, func(t *testing.T) {
			server, hits := statusServer(t, http.StatusUnauthorized, http.StatusOK)
			provider := &rotatingProvider{tokens: []string{"t0"}}
			client := retryingTestClient(server.URL, provider)
			ctx := WithRequestOptions(context.Background(), RequestOptions{NoRetry: true})

			var err error
			if path == "generated" {
				_, err = client.Boxes().List(ctx)
			} else {
				_, err = client.Get(ctx, "/boxes.json")
			}
			if err != nil {
				t.Fatalf("expected the resend to succeed: %v", err)
			}
			if got := hits.Load(); got != 2 {
				t.Fatalf("sent %d times, want 2", got)
			}
			if got := provider.refreshes.Load(); got != 1 {
				t.Fatalf("refreshed %d times, want 1", got)
			}
		})
	}
}

// NoCache keeps a read off the cache both ways: no validator goes out from what an
// earlier read stored, and what it reads is not stored for the next.
func TestNoCacheKeepsAReadAwayFromTheCache(t *testing.T) {
	backend := &boxServer{etag: `"v1"`, body: `[{"id":7,"name":"Imbox"}]`}
	server := httptest.NewServer(backend.handler())
	t.Cleanup(server.Close)

	root := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "token"},
		WithMaxRetries(0), WithCache(NewCache(t.TempDir())))
	client := scopedTestClient(root, 42)
	noCache := WithRequestOptions(context.Background(), RequestOptions{NoCache: true})

	// Nothing is stored by an uncached read: the default read after it goes out
	// unconditional.
	if _, err := client.Boxes().List(noCache); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Boxes().List(context.Background()); err != nil {
		t.Fatal(err)
	}
	// What the default read stored is not consulted by an uncached one, on the modelled
	// path or the raw one.
	if _, err := client.Boxes().List(noCache); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Get(noCache, "/boxes.json"); err != nil {
		t.Fatal(err)
	}
	// And it is still there for the next default read.
	if _, err := client.Boxes().List(context.Background()); err != nil {
		t.Fatal(err)
	}

	backend.mu.Lock()
	defer backend.mu.Unlock()
	want := []string{"", "", "", "", `"v1"`}
	if fmt.Sprint(backend.conditionals) != fmt.Sprint(want) {
		t.Fatalf("If-None-Match sent: %q, want %q", backend.conditionals, want)
	}
}

func TestRequestOptionsFromContext(t *testing.T) {
	if _, ok := RequestOptionsFromContext(context.Background()); ok {
		t.Fatal("a bare context carries no options")
	}
	ctx := WithRequestOptions(context.Background(), RequestOptions{NoCache: true})
	ctx = WithRequestOptions(ctx, RequestOptions{NoRetry: true})
	opts, ok := RequestOptionsFromContext(ctx)
	if !ok || opts != (RequestOptions{NoCache: true, NoRetry: true}) {
		t.Fatalf("got %+v, %v; the inner options add to the outer", opts, ok)
	}
}

