package hey

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

// selfExposingError exposes, through As alone, a *url.Error on the API origin whose
// cause leads back to the error itself: directly, or joined with itself so that every
// level of the walk branches in two. Every As call builds a fresh *url.Error, so no
// error in the chain is ever seen twice.
type selfExposingError struct {
	url    string
	branch bool
}

func (e *selfExposingError) Error() string { return "self-exposing transport failure" }

func (e *selfExposingError) As(target any) bool {
	p, ok := target.(**url.Error)
	if !ok {
		return false
	}
	var cause error = e
	if e.branch {
		cause = errors.Join(e, e)
	}
	*p = &url.Error{Op: "Get", URL: e.url, Err: cause}
	return true
}

// selfUnwrappingError is its own cause: errors.As and errors.Is follow it forever.
type selfUnwrappingError struct{}

func (e *selfUnwrappingError) Error() string { return "self-unwrapping" }
func (e *selfUnwrappingError) Unwrap() error { return e }

// panickingUnwrapError's Unwrap panics, as a caller's method on a typed nil can.
type panickingUnwrapError struct{}

func (e *panickingUnwrapError) Error() string { return "panicking unwrap" }
func (e *panickingUnwrapError) Unwrap() error { panic("unwrap") }

type cycleRoundTripper func(*http.Request) (*http.Response, error)

func (f cycleRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// cycleChildDone is the line the child prints once the call returned the error it
// should, so that a child that ran no test at all is not taken for a pass.
const cycleChildDone = "transport error cycle: call returned a network error"

// TestTransportErrorCycleThroughClient makes one call through a client whose transport
// fails with an error that leads back to itself: through As, on the API origin, where the
// redaction keeps walking beneath the URL, and through Unwrap off it, where what is beneath
// is classified. The redaction's walk used to follow the cycle
// until the stack overflowed, a fatal error that no recover catches, so each call runs in
// a child test binary with a small stack limit and a deadline.
func TestTransportErrorCycleThroughClient(t *testing.T) {
	if shape := os.Getenv("HEY_TRANSPORT_ERROR_CYCLE_CHILD"); shape != "" {
		transportErrorCycleChild(t, shape)
		return
	}
	for _, shape := range []string{"self", "branch", "off origin", "url error"} {
		t.Run(shape, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestTransportErrorCycleThroughClient$", "-test.v") //nolint:gosec // re-running this test binary
			cmd.Env = append(os.Environ(), "HEY_TRANSPORT_ERROR_CYCLE_CHILD="+shape)
			out, err := cmd.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("the call did not return within the deadline\n%s", firstLines(out))
			}
			if err != nil {
				t.Fatalf("child failed: %v\n%s", err, firstLines(out))
			}
			if !strings.Contains(string(out), cycleChildDone) {
				t.Fatalf("child did not make the call\n%s", firstLines(out))
			}
		})
	}
}

func transportErrorCycleChild(t *testing.T, shape string) {
	debug.SetMaxStack(64 << 20)
	const base = "http://127.0.0.1:1"
	failing := cycleRoundTripper(func(*http.Request) (*http.Response, error) {
		switch shape {
		case "off origin":
			// Off the API origin the URL is projected and its cause only classified.
			return nil, &url.Error{Op: "Get", URL: "https://storage.example.com/x", Err: &selfUnwrappingError{}}
		case "url error":
			// Its Timeout asks its cause's, which is its own.
			cycle := &url.Error{Op: "Get", URL: "https://storage.example.com/x"}
			cycle.Err = cycle
			return nil, cycle
		}
		return nil, &selfExposingError{url: base + "/x", branch: shape == "branch"}
	})
	client := NewClient(&Config{BaseURL: base}, &StaticTokenProvider{Token: "test"},
		WithTransport(failing), WithMaxRetries(1))

	_, err := client.Get(context.Background(), "/x")
	var sdkErr *Error
	if !errors.As(err, &sdkErr) || sdkErr.Code != CodeNetwork {
		t.Fatalf("expected a network *Error, got %T: %v", err, err)
	}
	t.Log(cycleChildDone)
}

// firstLines is the head of a child's output: a stack overflow prints every frame.
func firstLines(out []byte) string {
	lines := strings.Split(string(out), "\n")
	if len(lines) > 40 {
		lines = lines[:40]
	}
	return strings.Join(lines, "\n")
}

// TestRedactTransportErrorPastItsBudget checks that the walk's bound drops what lies
// beyond it rather than keeping it: a signed URL nested deeper than the walk reaches
// renders nowhere, a short chain is projected as before, and a cycle ends in the stand-in.
func TestRedactTransportErrorPastItsBudget(t *testing.T) {
	signed := &url.Error{Op: "Get", URL: "https://storage.example.com/blob?sig=SECRETVALUE", Err: errors.New("request https://storage.example.com/blob?sig=SECRETVALUE failed")}
	var deep error = signed
	for range errorWalkBudget * 2 {
		deep = &opaqueWrapperError{cause: deep}
	}
	got := redactTransportError(deep, "")
	if got == deep { //nolint:errorlint // identity is the point
		t.Fatal("an error beyond the walk's reach came back as it was")
	}
	for _, text := range renderings(got) {
		if strings.Contains(text, "SECRETVALUE") {
			t.Errorf("the signed query leaked into %q", text)
		}
	}

	var shallow error = signed
	for range errorWalkBudget / 2 {
		shallow = &opaqueWrapperError{cause: shallow}
	}
	if got := redactTransportError(shallow, ""); got.Error() != `Get "https://storage.example.com": transport failure` {
		t.Errorf("a chain within the budget should be projected as before, got %q", got.Error())
	}

	cycle := redactTransportError(&url.Error{Op: "Get", URL: "https://api.example.com/x", Err: &selfExposingError{url: "https://api.example.com/x"}}, "https://api.example.com")
	if !strings.HasSuffix(cycle.Error(), ": transport failure") {
		t.Errorf("a cycle should end in the bare stand-in, got %q", cycle.Error())
	}
}

// TestRedactTransportErrorWideJoinPastItsBudget checks that a multi-error wider than the
// walk's budget comes back no wider than the budget: the members it can't reach share one
// stand-in rather than each getting one.
func TestRedactTransportErrorWideJoinPastItsBudget(t *testing.T) {
	members := make([]error, 10_000)
	members[0] = &url.Error{Op: "Get", URL: "https://storage.example.com/blob?sig=SECRETVALUE", Err: context.Canceled}
	for i := 1; i < len(members); i++ {
		members[i] = &url.Error{Op: "Get", URL: "https://storage.example.com/blob", Err: errors.New("refused")}
	}
	got := redactTransportError(errors.Join(members...), "")
	joined, ok := got.(interface{ Unwrap() []error }) //nolint:errorlint // the shape is the point
	if !ok {
		t.Fatalf("got %T, want a multi-error", got)
	}
	if n := len(joined.Unwrap()); n > errorWalkBudget+1 {
		t.Errorf("got %d members, want at most %d", n, errorWalkBudget+1)
	}
	if strings.Contains(got.Error(), "SECRETVALUE") {
		t.Errorf("the signed query leaked into %q", got.Error())
	}
	if !errors.Is(got, context.Canceled) {
		t.Errorf("a member reached within the budget should keep its sentinel, got %v", got)
	}
}

// TestRedactTransportErrorKeepsCallerTreesWithinItsBudget checks that the bound touches
// only what a cycle reaches: a caller's own wide join or deep wrap chain, with nothing to
// project, comes back as it was, and a signed URL past the budget renders nowhere.
func TestRedactTransportErrorKeepsCallerTreesWithinItsBudget(t *testing.T) {
	plain := make([]error, 40)
	for i := range plain {
		plain[i] = errors.New("step failed")
	}
	wide := errors.Join(plain...)
	if got := redactTransportError(wide, ""); got != wide { //nolint:errorlint // identity is the point
		t.Errorf("a join with nothing to project came back changed: %q", got.Error())
	}

	var deep error = &url.Error{Op: "Get", URL: "https://api.example.com/x", Err: context.Canceled}
	for range 40 {
		deep = &opaqueWrapperError{cause: deep}
	}
	if got := redactTransportError(deep, "https://api.example.com"); got != deep { //nolint:errorlint // identity is the point
		t.Errorf("a wrap chain with nothing to project came back changed: %q", got.Error())
	}

	var past error = &url.Error{Op: "Get", URL: "https://storage.example.com/blob?sig=SECRETVALUE", Err: context.Canceled}
	for range errorWalkBudget * 2 {
		past = &opaqueWrapperError{cause: past}
	}
	if got := redactTransportError(past, ""); strings.Contains(got.Error(), "SECRETVALUE") {
		t.Errorf("past the budget the URL should drop, got %q", got.Error())
	}
}

// TestErrorCodeForLogWalkIsBounded checks that the debug log's code lookup returns on
// errors errors.As never returns from or panics on, and still finds a real code.
func TestErrorCodeForLogWalkIsBounded(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"self-unwrapping", &selfUnwrappingError{}, CodeAPI},
		{"self-unwrapping joined with itself", errors.Join(&selfUnwrappingError{}, &selfUnwrappingError{}), CodeAPI},
		{"panicking Unwrap", &panickingUnwrapError{}, CodeAPI},
		{"code beneath a wrap", &opaqueWrapperError{cause: ErrRateLimit(5)}, CodeRateLimit},
		{"code beside a cycle", errors.Join(&selfUnwrappingError{}, ErrNetwork(errors.New("x"))), CodeNetwork},
		{"a code the SDK doesn't name", &Error{Code: "SECRETVALUE"}, CodeAPI},
		{"nil", nil, CodeAPI},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			done := make(chan string, 1)
			go func() { done <- errorCodeForLog(tc.err) }()
			select {
			case got := <-done:
				if got != tc.want {
					t.Errorf("errorCodeForLog = %q, want %q", got, tc.want)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("errorCodeForLog did not return")
			}
		})
	}
}

// TestClassifyFailureWalkIsBounded checks that classifying a failure returns on errors that
// errors.Is and errors.As never return from, or whose flags ask themselves, and still finds
// what those two would in any other tree.
func TestClassifyFailureWalkIsBounded(t *testing.T) {
	urlCycle := &url.Error{Op: "Get", URL: "https://storage.example.com"}
	urlCycle.Err = urlCycle
	opCycle := &net.OpError{Op: "dial"}
	opCycle.Err = &url.Error{Op: "Get", URL: "https://storage.example.com", Err: os.NewSyscallError("connect", opCycle)}
	// *os.PathError has a Timeout and no Temporary, so it delegates from beneath another wrapper.
	pathCycle := &url.Error{Op: "Get", URL: "https://storage.example.com"}
	pathCycle.Err = &os.PathError{Op: "open", Path: "/cert.pem", Err: pathCycle}

	cases := []struct {
		name       string
		err        error
		sentinels  []error
		timeout    bool
		classified bool
	}{
		{"self-unwrapping", &selfUnwrappingError{}, nil, false, false},
		{"joined with itself", errors.Join(&selfUnwrappingError{}, &selfUnwrappingError{}), nil, false, false},
		{"a *url.Error that is its own cause", urlCycle, nil, false, true},
		{"a cycle through the network wrappers", opCycle, nil, false, true},
		{"a cycle through an *os.PathError", pathCycle, nil, false, true},
		{"a sentinel beside a cycle", errors.Join(context.Canceled, &selfUnwrappingError{}), []error{context.Canceled}, false, false},
		{"a wrapped sentinel", fmt.Errorf("x: %w", context.DeadlineExceeded), []error{context.DeadlineExceeded}, true, true},
		{"both sentinels", errors.Join(context.DeadlineExceeded, context.Canceled), []error{context.Canceled, context.DeadlineExceeded}, true, true},
		{"the first net.Error decides", errors.Join(&net.OpError{Op: "read", Err: errors.New("x")}, timeoutError{}), nil, false, true},
		{"flags through the standard wrappers", &url.Error{Op: "Get", Err: &net.OpError{Op: "read", Err: timeoutError{}}}, nil, true, true},
		{"flags through an *os.PathError", &url.Error{Op: "Get", Err: &os.PathError{Op: "read", Err: timeoutError{}}}, nil, true, true},
		{"nothing to classify", errors.New("x"), nil, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			type result struct {
				stand      *transportFailureError
				classified bool
			}
			done := make(chan result, 1)
			go func() {
				stand, classified := classifyFailure(tc.err)
				done <- result{stand, classified}
			}()
			select {
			case got := <-done:
				if got.stand.timeout != tc.timeout || got.classified != (tc.classified || tc.sentinels != nil) {
					t.Errorf("timeout %v, classified %v", got.stand.timeout, got.classified)
				}
				for _, sentinel := range []error{context.Canceled, context.DeadlineExceeded} {
					want := false
					for _, s := range tc.sentinels {
						want = want || s == sentinel //nolint:errorlint // identity is the point
					}
					if errors.Is(got.stand, sentinel) != want {
						t.Errorf("errors.Is(%v) = %v, want %v", sentinel, !want, want)
					}
				}
			case <-time.After(5 * time.Second):
				t.Fatal("classifyFailure did not return")
			}
		})
	}
}

// TestStorageTimeoutWalkIsBounded checks that looking for a bound's own error returns on a
// transport failure that leads back to itself, and still finds one beneath a wrap.
func TestStorageTimeoutWalkIsBounded(t *testing.T) {
	origin := func() string { return "https://storage.example.com" }
	done := make(chan *Error, 1)
	go func() { done <- storageTimeout(&selfUnwrappingError{}, origin, true) }()
	select {
	case got := <-done:
		if got != nil {
			t.Errorf("got %v, want nil", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("storageTimeout did not return")
	}
	if got := storageTimeout(&url.Error{Op: "Get", Err: &storageTimeoutError{}}, origin, true); got == nil || got.Code != CodeNetwork {
		t.Errorf("a wrapped bound should be found, got %v", got)
	}
}
