package hey

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

// retryCountingHooks counts OnRetry calls.
type retryCountingHooks struct {
	NoopHooks
	retries atomic.Int32
}

func (h *retryCountingHooks) OnRetry(context.Context, RequestInfo, int, error) {
	h.retries.Add(1)
}

// TestRawGetDoesNotWaitOutARetryAfterPastTheCeiling: a 429 naming a Retry-After longer
// than RetryAfterCeiling comes back at once as rate_limit, sent once, with no OnRetry.
func TestRawGetDoesNotWaitOutARetryAfterPastTheCeiling(t *testing.T) {
	for _, header := range []string{
		"61",
		"86400",
		"99999999999",
		"9999999999999999999999999",
		"Fri, 31 Dec 9998 23:59:59 GMT",
	} {
		t.Run(header, func(t *testing.T) {
			var requests atomic.Int32
			client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				w.Header().Set("Retry-After", header)
				w.WriteHeader(http.StatusTooManyRequests)
			})
			hooks := &retryCountingHooks{}
			client.hooks = hooks
			client.httpOpts.MaxRetries = 3

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, err := client.Get(ctx, "/boxes/1.json")
			var sdkErr *Error
			if !errors.As(err, &sdkErr) || sdkErr.Code != CodeRateLimit {
				t.Fatalf("expected rate_limit, got %v", err)
			}
			if ctx.Err() != nil {
				t.Fatal("the call waited the Retry-After out")
			}
			if n := requests.Load(); n != 1 {
				t.Errorf("sent %d times, want 1", n)
			}
			if n := hooks.retries.Load(); n != 0 {
				t.Errorf("OnRetry fired %d times, want 0", n)
			}
		})
	}
}

// TestRawGetStillWaitsARetryAfterWithinTheCeiling: a short Retry-After is waited and the
// request resent, as before.
func TestRawGetStillWaitsARetryAfterWithinTheCeiling(t *testing.T) {
	var requests atomic.Int32
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"id":1}`))
	})
	client.httpOpts.MaxRetries = 3
	start := time.Now()
	if _, err := client.Get(context.Background(), "/boxes/1.json"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n := requests.Load(); n != 2 {
		t.Errorf("sent %d times, want 2", n)
	}
	if waited := time.Since(start); waited < time.Second {
		t.Errorf("waited %v, want at least the 1 s Retry-After", waited)
	}
}

// TestParseRetryAfterSaturatesAndRoundsUp: a delta too long for an int saturates rather
// than reading as no value (which would retry at once), a sign is no value, and an
// HTTP-date rounds up.
func TestParseRetryAfterSaturatesAndRoundsUp(t *testing.T) {
	cases := []struct {
		header string
		want   int
	}{
		{"60", 60},
		{" 61 ", 61},
		{"+5", 0},
		{"99999999999", math.MaxInt32},
		{"9999999999999999999999999", math.MaxInt32},
		{"Fri, 31 Dec 9998 23:59:59 GMT", math.MaxInt32},
	}
	for _, tc := range cases {
		if got := parseRetryAfter(tc.header); got != tc.want {
			t.Errorf("parseRetryAfter(%q) = %d, want %d", tc.header, got, tc.want)
		}
	}
	soon := time.Now().Add(1500 * time.Millisecond).UTC().Format(http.TimeFormat)
	if got := parseRetryAfter(soon); got < 1 || got > 2 {
		t.Errorf("parseRetryAfter(%q) = %d, want 1 or 2", soon, got)
	}
	if RetryAfterCeiling != 60*time.Second {
		t.Errorf("RetryAfterCeiling = %v, want 60s", RetryAfterCeiling)
	}
}

// TestRateLimiterHoldsNoLongerThanTheCeiling: a long Retry-After blocks the opt-in limiter
// for RetryAfterCeiling at most.
func TestRateLimiterHoldsNoLongerThanTheCeiling(t *testing.T) {
	now := time.Now()
	rl := newRateLimiter(&RateLimitConfig{
		RequestsPerSecond: 1000,
		BurstSize:         100,
		RespectRetryAfter: true,
		Now:               func() time.Time { return now },
	})
	rl.SetRetryAfterDuration(24 * time.Hour)
	if remaining := rl.RetryAfterRemaining(); remaining > RetryAfterCeiling {
		t.Fatalf("limiter holds for %v, want at most %v", remaining, RetryAfterCeiling)
	}
	now = now.Add(RetryAfterCeiling + time.Second)
	if !rl.Allow() {
		t.Fatal("expected allow once the ceiling passed")
	}
}
