package hey

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestRequireHTTPS(t *testing.T) {
	if err := requireHTTPS("https://example.com"); err != nil {
		t.Fatalf("expected no error for HTTPS, got %v", err)
	}
	if err := requireHTTPS("http://example.com"); err == nil {
		t.Fatal("expected error for HTTP")
	}
	if err := requireHTTPS("://bad"); err == nil {
		t.Fatal("expected error for invalid URL")
	}
}

func TestIsSameOrigin(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"https://example.com/a", "https://example.com/b", true},
		{"https://example.com", "https://other.com", false},
		{"https://example.com", "http://example.com", false},
		{"https://example.com:443/a", "https://example.com/b", true},
		{"http://example.com:80/a", "http://example.com/b", true},
		{"https://example.com:8080", "https://example.com:9090", false},
		{"/relative", "https://example.com", false},
		{"https://example.com", "/relative", false},
		{"://bad", "https://ok.com", false},
	}
	for _, tc := range cases {
		t.Run(tc.a+"_"+tc.b, func(t *testing.T) {
			got := isSameOrigin(tc.a, tc.b)
			if got != tc.want {
				t.Fatalf("isSameOrigin(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestIsLocalhost(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"http://localhost:8080", true},
		{"http://127.0.0.1:3000", true},
		{"http://[::1]:3000", true},
		{"http://sub.localhost:3000", true},
		{"https://example.com", false},
		{"://bad", false},
	}
	for _, tc := range cases {
		t.Run(tc.url, func(t *testing.T) {
			got := isLocalhost(tc.url)
			if got != tc.want {
				t.Fatalf("isLocalhost(%q) = %v, want %v", tc.url, got, tc.want)
			}
		})
	}
}

func TestResolveURL(t *testing.T) {
	got := resolveURL("https://example.com/foo", "/bar")
	if got != "https://example.com/bar" {
		t.Fatalf("expected https://example.com/bar, got %s", got)
	}

	got = resolveURL("https://example.com/foo", "https://other.com/baz")
	if got != "https://other.com/baz" {
		t.Fatalf("expected absolute URL preserved, got %s", got)
	}

	// Invalid base returns target as-is
	got = resolveURL("://bad", "/bar")
	if got != "/bar" {
		t.Fatalf("expected fallback to target, got %s", got)
	}
}

func TestRequireSecureEndpoint(t *testing.T) {
	if err := RequireSecureEndpoint("http://localhost:3000"); err != nil {
		t.Fatalf("expected localhost HTTP to be allowed, got %v", err)
	}
	if err := RequireSecureEndpoint("https://example.com"); err != nil {
		t.Fatalf("expected HTTPS to be allowed, got %v", err)
	}
	if err := RequireSecureEndpoint("http://example.com"); err == nil {
		t.Fatal("expected error for non-localhost HTTP")
	}
	// Localhost lets plain HTTP through, not any scheme at all.
	for _, endpoint := range []string{"ftp://localhost/token", "javascript://localhost/%0Aalert(1)"} {
		if err := RequireSecureEndpoint(endpoint); err == nil {
			t.Fatalf("expected error for %s", endpoint)
		}
	}
}

func TestPlainHTTPGoesOnlyToTheBaseURLThatAllowsIt(t *testing.T) {
	cfg := DefaultConfig()
	cfg.BaseURL = "http://hey2-staging-app-01"

	if err := cfg.RequireSecureEndpoint("http://hey2-staging-app-01/oauth/tokens"); err == nil {
		t.Fatal("expected plain HTTP to be refused until it is allowed")
	}

	cfg.AllowPlainHTTP = true
	if err := cfg.RequireSecureEndpoint("http://hey2-staging-app-01/oauth/tokens"); err != nil {
		t.Fatalf("expected the base URL to be allowed plain HTTP, got %v", err)
	}
	for _, refused := range []string{
		"http://hey2-staging-app-01:8080/oauth/tokens",
		"http://example.com/oauth/tokens",
		"ftp://hey2-staging-app-01/oauth/tokens",
		"http:hey2-staging-app-01",
	} {
		if err := cfg.RequireSecureEndpoint(refused); err == nil {
			t.Errorf("expected %s to be refused", refused)
		}
	}

	// An HTTPS base URL lets no plain HTTP through to its host.
	cfg.BaseURL = "https://app.hey.com"
	if err := cfg.RequireSecureEndpoint("http://app.hey.com/oauth/tokens"); err == nil {
		t.Fatal("expected plain HTTP to an HTTPS base URL's host to be refused")
	}
	// An IPv6 base URL with a port is not a different host whose address ends in that port.
	cfg.BaseURL = "http://[2001:db8::1]:8080"
	if err := cfg.RequireSecureEndpoint("http://[2001:db8::1]:8080/oauth/tokens"); err != nil {
		t.Fatalf("expected the IPv6 base URL to be allowed plain HTTP, got %v", err)
	}
	if err := cfg.RequireSecureEndpoint("http://[2001:db8::1:8080]/oauth/tokens"); err == nil {
		t.Fatal("expected another IPv6 host to be refused")
	}
	// Nor is a base URL with no host the origin of another URL with none.
	cfg.BaseURL = "http:hey2-staging-app-01"
	if err := cfg.RequireSecureEndpoint("http:elsewhere"); err == nil {
		t.Fatal("expected a hostless URL to be refused")
	}
	if err := (*Config)(nil).RequireSecureEndpoint("http://example.com"); err == nil {
		t.Fatal("expected a nil Config to allow nothing more")
	}
}

func TestAllowPlainHTTPFromTheEnvironment(t *testing.T) {
	t.Setenv("HEY_ALLOW_PLAIN_HTTP", "1")
	cfg := DefaultConfig()
	cfg.LoadConfigFromEnv()
	if !cfg.AllowPlainHTTP {
		t.Fatal("expected HEY_ALLOW_PLAIN_HTTP=1 to allow plain HTTP")
	}
}

func TestRedactHeaders(t *testing.T) {
	h := http.Header{}
	h.Set("Authorization", "Bearer secret")
	h.Set("Cookie", "session=abc")
	h.Set("Content-Type", "application/json")
	h.Set("X-CSRF-Token", "tok")

	redacted := RedactHeaders(h)

	if redacted.Get("Authorization") != "[REDACTED]" {
		t.Fatal("expected Authorization redacted")
	}
	if redacted.Get("Cookie") != "[REDACTED]" {
		t.Fatal("expected Cookie redacted")
	}
	if redacted.Get("X-CSRF-Token") != "[REDACTED]" {
		t.Fatal("expected X-CSRF-Token redacted")
	}
	if redacted.Get("Content-Type") != "application/json" {
		t.Fatal("expected Content-Type preserved")
	}

	// Original should not be modified
	if h.Get("Authorization") != "Bearer secret" {
		t.Fatal("expected original header unchanged")
	}
}

func TestRequestLogsExcludeUserProvidedURLs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(server.Close)

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	client := NewClient(
		&Config{BaseURL: server.URL},
		&StaticTokenProvider{Token: "token"},
		WithLogger(logger),
	)
	if _, err := client.Get(context.Background(), "/messages.json?subject=forged-document-log-entry"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.PostForm(
		context.Background(),
		"/messages.json?subject=forged-form-log-entry",
		url.Values{"body": {"hello"}},
	); err != nil {
		t.Fatal(err)
	}

	output := logs.String()
	if strings.Contains(output, "forged-document-log-entry") || strings.Contains(output, "forged-form-log-entry") {
		t.Fatalf("request URL reached logs: %s", output)
	}
	if !strings.Contains(output, "method=GET") {
		t.Fatalf("request method missing from logs: %s", output)
	}

	logs.Reset()
	failingClient := NewClient(
		&Config{BaseURL: "https://example.com"},
		&StaticTokenProvider{Token: "token"},
		WithLogger(logger),
		WithTransport(failingRoundTripper{}),
		WithMaxRetries(1),
		WithBaseDelay(time.Nanosecond),
		WithMaxJitter(time.Nanosecond),
	)
	if _, err := failingClient.Get(context.Background(), "/messages.json?subject=forged-network-log-entry"); err == nil {
		t.Fatal("failing request returned no error")
	}
	output = logs.String()
	if strings.Contains(output, "forged-network-log-entry") {
		t.Fatalf("network error URL reached logs: %s", output)
	}
	if !strings.Contains(output, "errorCode=network") {
		t.Fatalf("network error code missing from retry log: %s", output)
	}
}

type failingRoundTripper struct{}

func (failingRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection failed")
}

func TestLimitedReadAll(t *testing.T) {
	data := "hello world"
	r := strings.NewReader(data)
	result, err := limitedReadAll(r, 100)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(result) != data {
		t.Fatalf("expected %q, got %q", data, result)
	}

	r2 := strings.NewReader("too long")
	_, err = limitedReadAll(r2, 3)
	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("err = %v, want ErrResponseTooLarge for exceeding the limit", err)
	}
}

func TestTruncateString(t *testing.T) {
	if got := truncateString("hi", 10); got != "hi" {
		t.Fatalf("expected 'hi', got %q", got)
	}
	if got := truncateString("hello world", 8); got != "hello..." {
		t.Fatalf("expected 'hello...', got %q", got)
	}
	if got := truncateString("hello", 3); got != "hel" {
		t.Fatalf("expected 'hel' (maxLen<=3 no ellipsis), got %q", got)
	}
	if got := truncateString("hello", 5); got != "hello" {
		t.Fatalf("expected 'hello', got %q", got)
	}
	// A cut inside a multibyte character backs up to its start.
	if got := truncateString("ab😀😀", 8); got != "ab..." || !utf8.ValidString(got) {
		t.Errorf("truncateString cut a rune: %q", got)
	}
	if got := truncateString("😀😀", 3); got != "" {
		t.Errorf("truncateString(%q, 3) = %q, want empty", "😀😀", got)
	}
}

func TestNormalizeHost(t *testing.T) {
	tests := []struct {
		rawURL string
		want   string
	}{
		{"https://example.com", "example.com"},
		{"https://example.com:443", "example.com"},
		{"http://example.com:80", "example.com"},
		{"https://example.com:8080", "example.com:8080"},
		{"http://[2001:db8::1]:8080", "[2001:db8::1]:8080"},
		{"http://[2001:db8::1]", "2001:db8::1"},
	}
	for _, tc := range tests {
		t.Run(tc.rawURL, func(t *testing.T) {
			u, _ := url.Parse(tc.rawURL)
			got := normalizeHost(u)
			if got != tc.want {
				t.Fatalf("normalizeHost(%q) = %q, want %q", tc.rawURL, got, tc.want)
			}
		})
	}
}
