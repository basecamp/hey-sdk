package generated

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// scriptedDoer answers each send with the next of its responses, the last one repeated.
type scriptedDoer struct {
	sends     atomic.Int32
	responses []func() *http.Response
}

func (d *scriptedDoer) Do(req *http.Request) (*http.Response, error) {
	n := int(d.sends.Add(1)) - 1
	resp := d.responses[min(n, len(d.responses)-1)]()
	resp.Request = req
	return resp, nil
}

//nolint:bodyclose // the client under test closes what it is answered
func answer(status int, header http.Header, body string) func() *http.Response {
	return func() *http.Response {
		if header == nil {
			header = http.Header{}
		}
		header.Set("Content-Type", "application/json")
		return &http.Response{StatusCode: status, Header: header.Clone(), Body: io.NopCloser(strings.NewReader(body))}
	}
}

func retryAfter(status int, value string) func() *http.Response {
	return answer( //nolint:bodyclose // the client under test closes what it is answered
		status, http.Header{"Retry-After": []string{value}}, `{"error":"slow down"}`)
}

const box = `{"id":1,"kind":"imbox","name":"Imbox","title":"Imbox"}`

func newScriptedClient(t *testing.T, doer HttpRequestDoer, opts ...ClientOption) *ClientWithResponses {
	t.Helper()
	opts = append([]ClientOption{
		WithHTTPClient(doer),
		WithRetryConfig(RetryConfig{MaxRetries: 3, BaseDelay: time.Millisecond, MaxDelay: time.Millisecond, Multiplier: 1}),
	}, opts...)
	client, err := NewClientWithResponses("https://app.hey.com", opts...)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// A 429 or 503 naming a Retry-After past the ceiling is not waited out and not resent:
// the response it came on is the answer.
func TestGeneratedRetryAfterPastTheCeilingIsTheAnswer(t *testing.T) {
	cases := []struct {
		status int
		value  string
	}{
		{http.StatusTooManyRequests, "61"},
		{http.StatusTooManyRequests, "86400"},
		{http.StatusTooManyRequests, "9999999999999999999999999"},
		{http.StatusTooManyRequests, "Thu, 31 Dec 9998 23:59:59 GMT"},
		{http.StatusServiceUnavailable, "61"},
		{http.StatusServiceUnavailable, "86400"},
	}
	for _, tc := range cases {
		t.Run(http.StatusText(tc.status)+" "+tc.value, func(t *testing.T) {
			doer := &scriptedDoer{responses: []func() *http.Response{retryAfter(tc.status, tc.value), answer(200, nil, box)}} //nolint:bodyclose // the client closes them
			var retries atomic.Int32
			client := newScriptedClient(t, doer, WithRetryHook(func(context.Context, Retry) {
				retries.Add(1)
			}))
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			resp, err := client.GetBoxWithResponse(ctx, 1, nil)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if resp.StatusCode() != tc.status {
				t.Errorf("status %d, want %d", resp.StatusCode(), tc.status)
			}
			if n := doer.sends.Load(); n != 1 {
				t.Errorf("sent %d times, want 1", n)
			}
			if n := retries.Load(); n != 0 {
				t.Errorf("retry hook told %d times, want 0", n)
			}
		})
	}
}

// A Retry-After within the ceiling is still waited, on a 503 as on a 429, and the
// request resent.
func TestGeneratedRetryAfterWithinTheCeilingIsWaited(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			doer := &scriptedDoer{responses: []func() *http.Response{retryAfter(status, "1"), answer(200, nil, box)}} //nolint:bodyclose // the client closes them
			client := newScriptedClient(t, doer)
			start := time.Now()
			resp, err := client.GetBoxWithResponse(context.Background(), 1, nil)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if resp.StatusCode() != 200 || doer.sends.Load() != 2 {
				t.Errorf("status %d after %d sends, want 200 after 2", resp.StatusCode(), doer.sends.Load())
			}
			if waited := time.Since(start); waited < time.Second {
				t.Errorf("waited %v, want at least the 1 s Retry-After", waited)
			}
		})
	}
}

// failingDoer fails every send with err.
type failingDoer struct{ err error }

func (d failingDoer) Do(*http.Request) (*http.Response, error) { return nil, d.err }

// selfCausedURLError is a *url.Error that is its own cause: (*url.Error).Timeout asks its
// cause, so asking it recurses without end.
func selfCausedURLError() *url.Error {
	e := &url.Error{Op: "Get", URL: "https://app.hey.com/boxes/1.json?token=SECRET"}
	e.Err = e
	return e
}

type selfUnwrappingError struct{}

func (e *selfUnwrappingError) Error() string { return "SECRET" }
func (e *selfUnwrappingError) Unwrap() error { return e }

// The debug log's "request failed" line prints the error's type and kind and the request's
// origin, never the error's text, which a transport fills with the URL it sent, query and
// all.
func TestGeneratedDebugLogPrintsNoErrorText(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantType string
		wantKind string
	}{
		{"url.Error with a query", &url.Error{Op: "Get", URL: "https://storage.example.com/x?sig=SECRET", Err: errors.New("dial https://storage.example.com/x?sig=SECRET: refused")}, "url.Error / *errors.errorString", ""},
		{"timeout", &url.Error{Op: "Get", URL: "https://app.hey.com/?SECRET", Err: context.DeadlineExceeded}, "url.Error / context.deadlineExceededError", "timeout"},
		{"canceled", &url.Error{Op: "Get", URL: "https://app.hey.com/?SECRET", Err: context.Canceled}, "url.Error / *errors.errorString", "canceled"},
		{"a url.Error that is its own cause", selfCausedURLError(), "url.Error / *url.Error", ""},
		{"self-unwrapping", &selfUnwrappingError{}, "*generated.selfUnwrappingError", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))
			client := newScriptedClient(t, failingDoer{tc.err}, WithLogger(logger),
				WithRetryConfig(RetryConfig{MaxRetries: 0, BaseDelay: time.Millisecond, MaxDelay: time.Millisecond, Multiplier: 1}))
			done := make(chan struct{})
			go func() {
				defer close(done)
				_, _ = client.GetBoxWithResponse(context.Background(), 1, nil)
			}()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("the call did not return")
			}
			line := out.String()
			if !strings.Contains(line, `msg="request failed"`) {
				t.Fatalf("no request failed line in %q", line)
			}
			if strings.Contains(line, "SECRET") {
				t.Errorf("the log printed the error's text: %q", line)
			}
			kind := "error_kind=" + tc.wantKind
			if tc.wantKind == "" {
				kind = `error_kind=""`
			}
			for _, want := range []string{"url=https://app.hey.com ", "error_type=", tc.wantType, kind} {
				if !strings.Contains(line, want) {
					t.Errorf("want %s in %q", want, line)
				}
			}
		})
	}
}
