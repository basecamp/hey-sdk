package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// hangingServer accepts each request and answers none until the test ends.
func hangingServer(t *testing.T) *httptest.Server {
	t.Helper()
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})
	return server
}

// returnsWithin fails the test unless call returns an error within limit.
func returnsWithin(t *testing.T, limit time.Duration, call func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- call() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("an unanswered request succeeded")
		}
	case <-time.After(limit):
		t.Fatalf("an unanswered request was still waiting after %v", limit)
	}
}

// A token endpoint or discovery document that never answers ends the request at the
// timeout, on the default client, which has none of its own, and on a caller's.
func TestUnansweredOAuthRequestsEndAtTheTimeout(t *testing.T) {
	server := hangingServer(t)
	for name, client := range map[string]*http.Client{"default": nil, "supplied": {}} {
		t.Run(name+"/refresh", func(t *testing.T) {
			exchanger := NewExchanger(client, WithExchangerTimeout(100*time.Millisecond))
			returnsWithin(t, 5*time.Second, func() error {
				_, err := exchanger.Refresh(context.Background(), RefreshRequest{
					TokenEndpoint: server.URL + "/oauth/tokens", RefreshToken: "refresh", ClientID: "client", InstallID: "install",
				})
				return err
			})
		})
		t.Run(name+"/discover", func(t *testing.T) {
			discoverer := NewDiscoverer(client, WithDiscovererTimeout(100*time.Millisecond))
			returnsWithin(t, 5*time.Second, func() error {
				_, err := discoverer.Discover(context.Background(), server.URL)
				return err
			})
		})
	}
}

// With no timeout given, or one out of range, each request is bounded at DefaultTimeout.
func TestOAuthTimeoutDefaults(t *testing.T) {
	cases := map[time.Duration]time.Duration{
		0:                            DefaultTimeout,
		-time.Second:                 DefaultTimeout,
		MaxTimeout + time.Nanosecond: DefaultTimeout,
		MaxTimeout:                   MaxTimeout,
		5 * time.Second:              5 * time.Second,
	}
	for given, want := range cases {
		if got := boundedTimeout(given); got != want {
			t.Errorf("boundedTimeout(%v) = %v, want %v", given, got, want)
		}
	}
	if DefaultTimeout != 30*time.Second {
		t.Errorf("DefaultTimeout = %v, want 30s", DefaultTimeout)
	}
	if got := NewExchanger(nil).timeout; boundedTimeout(got) != DefaultTimeout {
		t.Errorf("an exchanger made with no option is bounded at %v", boundedTimeout(got))
	}
}
