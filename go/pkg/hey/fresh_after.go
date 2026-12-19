package hey

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Read-your-writes tokens: docs/write-consistency.md "Read-your-writes tokens".
const (
	// freshAfterTTL is how long a captured token stays live in the jar.
	freshAfterTTL = 15 * time.Second
	// freshAfterMaxTokens is the jar's capacity, and the most a read carries.
	freshAfterMaxTokens = 4
	// freshAfterMaxTokenLength is the longest token captured or absorbed.
	freshAfterMaxTokenLength = 512
	// freshAfterMaxHeaderBytes is the longest request Fresh-After sent; the oldest tokens
	// are left off until it fits.
	freshAfterMaxHeaderBytes = 2048
	// freshAfterCookie is the cookie haystack also sets for browsers, and reads when no
	// header comes. The SDK neither keeps nor sends it: a jar holding it would defeat
	// FreshnessOmit and expiry.
	freshAfterCookie = "_fresh_after"
)

// FreshnessMode is how a call uses the client's read-your-writes tokens, set per call
// through RequestOptions.Freshness. Any value but the three declared here is
// FreshnessAutomatic.
type FreshnessMode string

const (
	// FreshnessAutomatic, which the zero value also means, attaches the client's live
	// tokens to every GET and HEAD it sends to the API origin; HEY's Freshness answer
	// changes nothing about the call.
	FreshnessAutomatic FreshnessMode = "automatic"
	// FreshnessRequire attaches the tokens, and fails a GET or HEAD whose response maps to
	// success (a 2xx, or a 304 the cache resolved) unless HEY answered Freshness: fresh,
	// with a *NotConfirmedError. Nothing is resent for it. Every page of a walk must be
	// fresh. Ignored on any other method. Against a server that sends no tokens it always
	// fails, which is why it is opt-in: it is how a writer confirms a write.
	FreshnessRequire FreshnessMode = "require"
	// FreshnessOmit attaches no tokens; responses are still captured. For a background
	// poller.
	FreshnessOmit FreshnessMode = "omit"
)

func (m FreshnessMode) normalize() FreshnessMode {
	switch m {
	case FreshnessRequire, FreshnessOmit:
		return m
	default:
		return FreshnessAutomatic
	}
}

// NotConfirmedError is a FreshnessRequire read HEY did not confirm fresh. Its answer was
// not stale data necessarily, only not vouched for: keep the write's pending state, and
// read again with FreshnessRequire while a token is live, or fall back to a plain read
// once none is. It is never retryable, and its exit code is ExitAPI. Match it with
// errors.As.
type NotConfirmedError struct {
	// Freshness is what HEY said: "stale", "invalid", or "unknown" for no answer, any
	// other value, or an answer from another origin.
	Freshness string
	// HTTPStatus is the status of the response that was not confirmed.
	HTTPStatus int
}

func (e *NotConfirmedError) Error() string {
	return "hey: read not confirmed fresh (freshness " + e.Freshness + ")"
}

// ExitCode is ExitAPI, as an api_error's.
func (e *NotConfirmedError) ExitCode() int { return ExitAPI }

// FreshAfterJar holds the read-your-writes tokens a client's writes earned: at most four,
// each live for 15 seconds after it arrived. The client sends its live tokens on every
// GET and HEAD it makes to the API origin, so a replica that has not applied those writes
// yet waits or hands the read to one that has. Every client derived from a root client
// (ForAccount) shares its jar. It lives in memory only and is safe for concurrent use.
//
// Client.FreshAfter returns it, for traffic the SDK does not send: an app's own
// networking, a WebView handed a token, a CLI that carries one across processes.
type FreshAfterJar struct {
	mu       sync.Mutex
	entries  []freshAfterEntry // ascending index
	received uint64            // tokens ever received: the next index
	// now reads the clock; time.Now's reading is monotonic. Tests inject one.
	now func() time.Time
}

type freshAfterEntry struct {
	token      string
	receivedAt time.Time
	index      uint64
}

func newFreshAfterJar() *FreshAfterJar {
	return &FreshAfterJar{now: time.Now}
}

func (j *FreshAfterJar) clock() time.Time {
	if j.now != nil {
		return j.now()
	}
	return time.Now()
}

// Tokens returns the live tokens, oldest first.
func (j *FreshAfterJar) Tokens() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.expireLocked()
	tokens := make([]string, 0, len(j.entries))
	for _, e := range j.entries {
		tokens = append(tokens, e.token)
	}
	return tokens
}

// Absorb adds a token received elsewhere, as if it arrived now. It supersedes nothing,
// since nothing says what it covers. A value outside the token grammar (1 to 512
// characters of A-Z, a-z, 0-9, '.', '_' and '-') is refused with a usage *Error.
func (j *FreshAfterJar) Absorb(token string) error {
	if !validFreshAfterToken(token) {
		return ErrUsage("a Fresh-After token is 1 to 512 characters of A-Z, a-z, 0-9, '.', '_' and '-'")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.addLocked(token, 0)
	return nil
}

// Clear drops every token.
func (j *FreshAfterJar) Clear() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.entries = nil
}

// capture adds token, answering a request sent when the jar had received n tokens: every
// entry received before that request was sent, and any holding the same token, is
// superseded.
func (j *FreshAfterJar) capture(token string, n uint64) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.addLocked(token, n)
}

// addLocked drops every entry below index n and any holding token, adds token at the next
// index, and keeps the newest four.
func (j *FreshAfterJar) addLocked(token string, n uint64) {
	kept := j.entries[:0]
	for _, e := range j.entries {
		if e.index >= n && e.token != token {
			kept = append(kept, e)
		}
	}
	kept = append(kept, freshAfterEntry{token: token, receivedAt: j.clock(), index: j.received})
	j.received++
	if over := len(kept) - freshAfterMaxTokens; over > 0 {
		kept = kept[over:]
	}
	j.entries = kept
}

// expireLocked drops every entry 15 seconds or more after it arrived.
func (j *FreshAfterJar) expireLocked() {
	now := j.clock()
	kept := j.entries[:0]
	for _, e := range j.entries {
		if now.Sub(e.receivedAt) < freshAfterTTL {
			kept = append(kept, e)
		}
	}
	j.entries = kept
}

// sending is what a read sent now carries: the request Fresh-After for the live tokens,
// oldest first, the oldest left off until it fits freshAfterMaxHeaderBytes (empty with no
// live token), and how many tokens the jar has received, which a token answering the
// read supersedes by.
func (j *FreshAfterJar) sending() (header string, n uint64) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.expireLocked()
	tokens := make([]string, 0, len(j.entries))
	for _, e := range j.entries {
		tokens = append(tokens, e.token)
	}
	for len(tokens) > 0 {
		if v := strings.Join(tokens, ", "); len(v) <= freshAfterMaxHeaderBytes {
			return v, j.received
		}
		tokens = tokens[1:]
	}
	return "", j.received
}

// count is how many tokens the jar has ever received.
func (j *FreshAfterJar) count() uint64 {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.received
}

// drop removes every entry holding one of tokens.
func (j *FreshAfterJar) drop(tokens []string) {
	if len(tokens) == 0 {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	kept := j.entries[:0]
	for _, e := range j.entries {
		dropped := false
		for _, t := range tokens {
			if e.token == t {
				dropped = true
				break
			}
		}
		if !dropped {
			kept = append(kept, e)
		}
	}
	j.entries = kept
}

// validFreshAfterToken reports whether s is one token: 1 to 512 characters of
// [A-Za-z0-9._-].
func validFreshAfterToken(s string) bool {
	if s == "" || len(s) > freshAfterMaxTokenLength {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}

// FreshAfter returns the client's read-your-writes jar, shared by every client derived
// from the same root.
func (c *Client) FreshAfter() *FreshAfterJar {
	return c.jar
}

// freshnessModeOf is the freshness mode of the call made with ctx.
func freshnessModeOf(ctx context.Context) FreshnessMode {
	return requestOptionsOf(ctx).Freshness.normalize()
}

// requiresFresh reports whether req is a GET or HEAD made with FreshnessRequire.
func requiresFresh(req *http.Request) bool {
	return req != nil && isReadMethod(req.Method) && freshnessModeOf(req.Context()) == FreshnessRequire
}

// isReadMethod reports whether method carries tokens: GET and HEAD.
func isReadMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead
}

// sentFreshAfterTokens are the tokens a request's Fresh-After carried.
func sentFreshAfterTokens(h http.Header) []string {
	var tokens []string
	for _, line := range h.Values("Fresh-After") {
		for _, t := range strings.Split(line, ",") {
			if t = strings.TrimSpace(t); t != "" {
				tokens = append(tokens, t)
			}
		}
	}
	return tokens
}

// freshnessOf is a response's Freshness: "fresh", "stale" or "invalid", compared
// case-sensitively, or "unknown" for anything else or none.
func freshnessOf(h http.Header) string {
	if values := h.Values("Freshness"); len(values) == 1 {
		switch values[0] {
		case "fresh", "stale", "invalid":
			return values[0]
		}
	}
	return "unknown"
}

// notConfirmed is FreshnessRequire's check of resp, a response that maps to success (a
// 2xx, or a 304 the cache resolved): nil when its request is not a GET or HEAD, when the
// call does not require freshness, or when HEY answered Freshness: fresh. An answer from
// anywhere but the API — a redirect's hop, a storage service — is not HEY's to vouch for,
// so it counts as unknown.
func notConfirmed(resp *http.Response) error {
	if resp == nil || !requiresFresh(resp.Request) {
		return nil
	}
	freshness := freshnessOf(resp.Header)
	if !answeredByHEY(resp) {
		freshness = "unknown"
	}
	if freshness == "fresh" {
		return nil
	}
	return &NotConfirmedError{Freshness: freshness, HTTPStatus: resp.StatusCode}
}

// storesAnswer reports whether a cache may store a 2xx with these headers: not one HEY
// answered Freshness: stale, which is returned but never stored, leaving whatever entry
// the cache already holds.
func storesAnswer(h http.Header) bool {
	return freshnessOf(h) != "stale"
}

// probeKey marks the context of the idempotency probe: its response tells the client the
// origin's support and nothing else.
type probeKey struct{}

func isProbe(ctx context.Context) bool {
	probe, _ := ctx.Value(probeKey{}).(bool)
	return probe
}

// consistencyTransport is the outermost transport every client's requests go through,
// whatever path sent them (a modelled operation, a raw helper, a form send, a walk's page,
// a blob's first hop) and every hop of each. On a GET or HEAD to the API origin it attaches
// the jar's live tokens with Cache-Control: no-cache; from every response on the API origin
// it captures a Fresh-After token, drops the tokens a Freshness: invalid read carried, and
// learns whether the origin honours Idempotency-Key. It keeps net/http from replaying a
// keyed create on its own, and holds the _fresh_after cookie back both ways.
//
// It never sees the cache's own answer: the cache answers a 304 above the transport, and
// the transport sees the 304.
type consistencyTransport struct {
	inner  http.RoundTripper
	shared *clientShared
}

func (t *consistencyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	s := t.shared
	ctx := req.Context()
	onOrigin := isSameOrigin(s.cfg.BaseURL, req.URL.String())

	// The request handed in is the caller's to keep as it was.
	out := req.Clone(ctx)
	removeFreshAfterCookie(out)
	n := s.jar.count()
	if onOrigin && isReadMethod(out.Method) && !isProbe(ctx) && freshnessModeOf(ctx) != FreshnessOmit &&
		out.Header.Get("Fresh-After") == "" {
		var header string
		header, n = s.jar.sending()
		if header != "" {
			out.Header.Set("Fresh-After", header)
			if out.Header.Get("Cache-Control") == "" {
				out.Header.Set("Cache-Control", "no-cache")
			}
		}
	}
	guardTransportReplay(out)

	resp, err := t.inner.RoundTrip(out)
	if resp == nil {
		return resp, err
	}
	removeFreshAfterSetCookie(resp.Header)
	if onOrigin {
		s.idempotency.observe(resp)
		if !isProbe(ctx) {
			if isReadMethod(out.Method) && freshnessOf(resp.Header) == "invalid" {
				s.jar.drop(sentFreshAfterTokens(out.Header))
			}
			if values := resp.Header.Values("Fresh-After"); len(values) == 1 && validFreshAfterToken(values[0]) {
				s.jar.capture(values[0], n)
			}
		}
	}
	return resp, err
}

// removeFreshAfterCookie takes the _fresh_after cookie out of a request's Cookie header,
// which a cookie jar of the caller's may have added.
func removeFreshAfterCookie(req *http.Request) {
	cookies := req.Cookies()
	if !slices.ContainsFunc(cookies, func(c *http.Cookie) bool { return c.Name == freshAfterCookie }) {
		return
	}
	req.Header.Del("Cookie")
	for _, cookie := range cookies {
		if cookie.Name != freshAfterCookie {
			req.AddCookie(cookie)
		}
	}
}

// removeFreshAfterSetCookie takes the _fresh_after cookie out of a response before net/http
// hands its cookies to a cookie jar of the caller's.
func removeFreshAfterSetCookie(h http.Header) {
	lines := h.Values("Set-Cookie")
	if len(lines) == 0 {
		return
	}
	kept := lines[:0:0]
	for _, line := range lines {
		name, _, _ := strings.Cut(line, "=")
		if strings.TrimSpace(name) != freshAfterCookie {
			kept = append(kept, line)
		}
	}
	if len(kept) == len(lines) {
		return
	}
	h.Del("Set-Cookie")
	for _, line := range kept {
		h.Add("Set-Cookie", line)
	}
}

// emptyBody is a request body with nothing in it that net/http cannot replay: neither nil
// nor http.NoBody, and with no GetBody.
type emptyBody struct{}

func (emptyBody) Read([]byte) (int, error) { return 0, io.EOF }
func (emptyBody) Close() error             { return nil }
