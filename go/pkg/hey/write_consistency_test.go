package hey

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// consistencyServer records every request it serves and answers each with respond.
type consistencyServer struct {
	mu       sync.Mutex
	requests []*http.Request
	server   *httptest.Server
}

func newConsistencyServer(t *testing.T, respond func(w http.ResponseWriter, r *http.Request, n int)) *consistencyServer {
	t.Helper()
	s := &consistencyServer{}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, r.Clone(r.Context()))
		n := len(s.requests) - 1
		s.mu.Unlock()
		respond(w, r, n)
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *consistencyServer) recorded() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*http.Request(nil), s.requests...)
}

// dropConnection reads the request and closes the connection with no answer.
func dropConnection(w http.ResponseWriter) {
	if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
		_ = conn.Close()
	}
}

func consistencyClient(s *consistencyServer, opts ...ClientOption) *Client {
	return NewClient(&Config{BaseURL: s.server.URL}, &StaticTokenProvider{Token: "test-token"},
		append([]ClientOption{WithBaseDelay(time.Millisecond)}, opts...)...)
}

var habit = HabitParams{Name: "Morning run", Icon: "run", Color: "green", Days: []int32{1, 3, 5}}

// Two writes answered in reverse order keep both tokens, beside an older one: a newer token
// never replaces an older one.
func TestFreshAfterOverlappingWritesAnsweredInReverseOrder(t *testing.T) {
	jar := newFreshAfterJar()
	jar.Absorb("older")
	jar.capture("tokenB") // B answered first
	jar.capture("tokenA")
	if got := fmt.Sprint(jar.Tokens()); got != "[older tokenB tokenA]" {
		t.Fatalf("tokens = %s, want every token, in arrival order", got)
	}

	// A write sent after both answers replaces neither: a token names only the writes its
	// minting primary had made, so it need not cover theirs. The cap of four drops the
	// earliest received, and a repeated token moves to newest.
	jar.capture("tokenC")
	if got := fmt.Sprint(jar.Tokens()); got != "[older tokenB tokenA tokenC]" {
		t.Fatalf("tokens = %s, want all four, oldest first", got)
	}
	jar.capture("tokenD")
	if got := fmt.Sprint(jar.Tokens()); got != "[tokenB tokenA tokenC tokenD]" {
		t.Fatalf("tokens = %s, want the newest four", got)
	}
	jar.capture("tokenB")
	if got := fmt.Sprint(jar.Tokens()); got != "[tokenA tokenC tokenD tokenB]" {
		t.Fatalf("tokens = %s, want the repeat moved to newest", got)
	}
}

// The same overlap through a client: the read after both carries both tokens.
func TestFreshAfterOverlappingWritesThroughClient(t *testing.T) {
	release := make(chan struct{})
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Query().Get("w") == "a":
			<-release // A is answered after B
			w.Header().Set("Fresh-After", "tokenA")
		case r.Method == http.MethodPost:
			w.Header().Set("Fresh-After", "tokenB")
		}
		_, _ = io.WriteString(w, `{}`)
	})
	client := consistencyClient(s, WithMaxRetries(0))
	ctx := context.Background()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, err := client.Post(ctx, "/writes.json?w=a", map[string]any{}); err != nil {
			t.Error(err)
		}
	}()
	// Wait for A to be in flight.
	for deadline := time.Now().Add(5 * time.Second); len(s.recorded()) == 0 && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	if _, err := client.Post(ctx, "/writes.json?w=b", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	close(release)
	wg.Wait()
	if _, err := client.Get(ctx, "/boxes.json"); err != nil {
		t.Fatal(err)
	}
	reqs := s.recorded()
	if got := reqs[len(reqs)-1].Header.Get("Fresh-After"); got != "tokenB, tokenA" {
		t.Fatalf("read carried Fresh-After %q, want both tokens oldest first", got)
	}
}

// Every page of a walk carries the token, with Cache-Control: no-cache.
func TestFreshAfterEveryPageOfAWalk(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			w.Header().Set("Fresh-After", "t1")
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"id":1}`)
			return
		}
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Link", fmt.Sprintf(`<%s/items.json?page=2>; rel="next"`, serverURLFromRequest(r)))
			_, _ = io.WriteString(w, `[{"id":1}]`)
			return
		}
		_, _ = io.WriteString(w, `[{"id":2}]`)
	})
	client := consistencyClient(s, WithMaxRetries(0))
	ctx := context.Background()
	if _, err := client.Habits().Create(ctx, habit); err != nil {
		t.Fatal(err)
	}
	items, err := client.GetAll(ctx, "/items.json")
	if err != nil || len(items) != 2 {
		t.Fatalf("walk: %d items, %v", len(items), err)
	}
	reqs := s.recorded()
	if len(reqs) != 3 {
		t.Fatalf("requests = %d, want the write and two pages", len(reqs))
	}
	if reqs[0].Header.Get("Fresh-After") != "" {
		t.Error("the write carried a token")
	}
	for i, r := range reqs[1:] {
		if r.Header.Get("Fresh-After") != "t1" || r.Header.Get("Cache-Control") != "no-cache" {
			t.Errorf("page %d: Fresh-After %q, Cache-Control %q", i+1, r.Header.Get("Fresh-After"), r.Header.Get("Cache-Control"))
		}
	}
}

// FreshnessRequire holds every page of a walk to Freshness: fresh.
func TestFreshnessRequireEveryPage(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Freshness", "fresh")
			w.Header().Set("Link", fmt.Sprintf(`<%s/items.json?page=2>; rel="next"`, serverURLFromRequest(r)))
			_, _ = io.WriteString(w, `[{"id":1}]`)
			return
		}
		w.Header().Set("Freshness", "stale")
		_, _ = io.WriteString(w, `[{"id":2}]`)
	})
	client := consistencyClient(s, WithMaxRetries(0))
	ctx := WithRequestOptions(context.Background(), RequestOptions{Freshness: FreshnessRequire})
	_, err := client.GetAll(ctx, "/items.json")
	var nc *NotConfirmedError
	if !errors.As(err, &nc) || nc.Freshness != "stale" {
		t.Fatalf("err = %v, want not confirmed for the stale second page", err)
	}
}

func TestFreshAfterJarCapAndHeaderCap(t *testing.T) {
	jar := newFreshAfterJar()
	for i := range 5 {
		if err := jar.Absorb(fmt.Sprintf("t%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if got := fmt.Sprint(jar.Tokens()); got != "[t1 t2 t3 t4]" {
		t.Fatalf("tokens = %s, want the newest four", got)
	}

	jar.Clear()
	long := func(c string) string { return strings.Repeat(c, freshAfterMaxTokenLength) }
	for _, c := range []string{"a", "b", "c", "d"} {
		if err := jar.Absorb(long(c)); err != nil {
			t.Fatal(err)
		}
	}
	header := jar.sending()
	if want := strings.Join([]string{long("b"), long("c"), long("d")}, ", "); header != want {
		t.Fatalf("header is %d bytes, want the oldest left off to fit 2048 (%d bytes)", len(header), len(want))
	}
	if len(jar.Tokens()) != 4 {
		t.Fatal("the header cap dropped a token from the jar")
	}
}

func TestFreshAfterAbsorbAndClear(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[]`)
	})
	client := consistencyClient(s, WithMaxRetries(0))
	jar := client.FreshAfter()
	for _, bad := range []string{"", "has space", "a,b", strings.Repeat("x", 513)} {
		if err := jar.Absorb(bad); AsError(err).Code != CodeUsage {
			t.Errorf("Absorb(%q) = %v, want a usage error", bad, err)
		}
	}
	if err := jar.Absorb("from-elsewhere"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := client.Get(ctx, "/boxes.json"); err != nil {
		t.Fatal(err)
	}
	jar.Clear()
	if _, err := client.Get(ctx, "/boxes.json"); err != nil {
		t.Fatal(err)
	}
	reqs := s.recorded()
	if reqs[0].Header.Get("Fresh-After") != "from-elsewhere" {
		t.Errorf("absorbed token not sent: %q", reqs[0].Header.Get("Fresh-After"))
	}
	if reqs[1].Header.Get("Fresh-After") != "" || reqs[1].Header.Get("Cache-Control") != "" {
		t.Errorf("cleared jar still sent %q / %q", reqs[1].Header.Get("Fresh-After"), reqs[1].Header.Get("Cache-Control"))
	}
}

func TestFreshAfterExpiry(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	jar := &FreshAfterJar{now: func() time.Time { return now }}
	jar.capture("t")
	now = now.Add(freshAfterTTL - time.Millisecond)
	if len(jar.Tokens()) != 1 {
		t.Fatal("token expired early")
	}
	now = now.Add(time.Millisecond)
	if len(jar.Tokens()) != 0 {
		t.Fatal("token live 15 s after it arrived")
	}
}

func TestMintIdempotencyKeyIsUUIDv7(t *testing.T) {
	at := time.UnixMilli(0x0123456789ab)
	if got := mintIdempotencyKey(at, bytes.NewReader(bytes.Repeat([]byte{0xff}, 10))); got != `"01234567-89ab-7fff-bfff-ffffffffffff"` {
		t.Fatalf("key = %s", got)
	}
	if got := mintIdempotencyKey(at, bytes.NewReader(make([]byte, 10))); got != `"01234567-89ab-7000-8000-000000000000"` {
		t.Fatalf("key = %s", got)
	}
}

// A response from anywhere but the API origin is not captured, nor does it teach support.
func TestFreshAfterOffOriginNotCaptured(t *testing.T) {
	off := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Fresh-After", "off-origin")
		w.Header().Set("Idempotency-Key-Honored", "?1")
		if r.Header.Get("Fresh-After") != "" {
			t.Errorf("a token went off the origin: %q", r.Header.Get("Fresh-After"))
		}
	}))
	t.Cleanup(off.Close)
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {})
	client := consistencyClient(s)
	_ = client.FreshAfter().Absorb("mine")
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, off.URL+"/blob", nil)
	resp, err := client.httpClient.Transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if got := fmt.Sprint(client.FreshAfter().Tokens()); got != "[mine]" {
		t.Fatalf("tokens = %s, want the off-origin token not captured", got)
	}
	if !client.idempotency.unknown() {
		t.Fatal("an off-origin response taught the client its origin's support")
	}
}

// An account-scoped client shares the root's jar and support.
func TestFreshAfterSharedByAccountScopedClient(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			w.Header().Set("Fresh-After", "scoped-write")
			w.Header().Set("Idempotency-Key-Honored", "?1")
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"id":1}`)
			return
		}
		_, _ = io.WriteString(w, `[]`)
	})
	root := consistencyClient(s, WithMaxRetries(0))
	scoped := scopedTestClient(root, 42)
	if scoped.FreshAfter() != root.FreshAfter() {
		t.Fatal("the account-scoped client has its own jar")
	}
	ctx := context.Background()
	if _, err := scoped.Habits().Create(ctx, habit); err != nil {
		t.Fatal(err)
	}
	if !root.idempotency.honoured() {
		t.Error("support learned through the scoped client is not the root's")
	}
	if _, err := root.Get(ctx, "/boxes.json"); err != nil {
		t.Fatal(err)
	}
	reqs := s.recorded()
	if got := reqs[len(reqs)-1].Header.Get("Fresh-After"); got != "scoped-write" {
		t.Fatalf("root read carried %q, want the scoped write's token", got)
	}
}

// A keyed create made with NoRetry is sent once, even on an honoured origin.
func TestKeyedCreateUnderNoRetry(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Idempotency-Key-Honored", "?1")
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	client := consistencyClient(s)
	client.idempotency.state.Store(supportHonoured)
	ctx := WithRequestOptions(context.Background(), RequestOptions{NoRetry: true})
	_, err := client.Habits().Create(ctx, habit)
	if e := AsError(err); e.HTTPStatus != 503 || e.IdempotencyKey == "" {
		t.Fatalf("err = %#v, want the 503 carrying the key", err)
	}
	if n := len(s.recorded()); n != 1 {
		t.Fatalf("requests = %d, want 1", n)
	}
}

// On an honoured origin a keyed create retries under its route's policy with one key.
func TestKeyedCreateRetriesWithOneKey(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Idempotency-Key-Honored", "?1")
		if n == 0 {
			dropConnection(w)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":1}`)
	})
	client := consistencyClient(s)
	client.idempotency.state.Store(supportHonoured)
	if _, err := client.Habits().Create(context.Background(), habit); err != nil {
		t.Fatal(err)
	}
	reqs := s.recorded()
	if len(reqs) != 2 {
		t.Fatalf("requests = %d, want the create twice", len(reqs))
	}
	if k := reqs[0].Header.Get("Idempotency-Key"); k == "" || k != reqs[1].Header.Get("Idempotency-Key") {
		t.Fatalf("keys %q and %q, want one key", k, reqs[1].Header.Get("Idempotency-Key"))
	}
}

// The probe is skipped once support is known, when the failure sent nothing, and when
// the caller's own context is done.
func TestIdempotencyProbeSkipped(t *testing.T) {
	t.Run("support known not honoured", func(t *testing.T) {
		s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) { dropConnection(w) })
		client := consistencyClient(s)
		client.idempotency.state.Store(supportNotHonoured)
		_, err := client.Habits().Create(context.Background(), habit)
		if e := AsError(err); e.Code != CodeNetwork || e.IdempotencyKey == "" || e.Retryable {
			t.Fatalf("err = %#v, want a non-retryable network error carrying the key", err)
		}
		if n := len(s.recorded()); n != 1 {
			t.Fatalf("requests = %d, want the create alone", n)
		}
	})
	t.Run("caller cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
			cancel()
			dropConnection(w)
		})
		client := consistencyClient(s)
		_, _ = client.Habits().Create(ctx, habit)
		if n := len(s.recorded()); n != 1 {
			t.Fatalf("requests = %d, want no probe after the caller cancelled", n)
		}
	})
	t.Run("nothing sent", func(t *testing.T) {
		if ambiguousFailure(&net.OpError{Op: "dial", Err: errors.New("refused")}) {
			t.Error("a dial failure counted as a lost answer")
		}
		if ambiguousFailure(&url.Error{Op: "Post", Err: context.Canceled}) {
			t.Error("the caller's cancellation counted as a lost answer")
		}
		if !ambiguousFailure(&url.Error{Op: "Post", Err: io.ErrUnexpectedEOF}) {
			t.Error("a dropped connection did not count as a lost answer")
		}
	})
	t.Run("support unknown probes once", func(t *testing.T) {
		s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
			if r.Method == http.MethodGet {
				if r.Header.Get("Idempotency-Key") != "" || r.Header.Get("Fresh-After") != "" {
					t.Error("the probe carried a key or a token")
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":1}`)
				return
			}
			dropConnection(w)
		})
		client := consistencyClient(s)
		_ = client.FreshAfter().Absorb("live")
		_, _ = client.Habits().Create(context.Background(), habit)
		reqs := s.recorded()
		if len(reqs) != 2 || reqs[1].Method != http.MethodGet || reqs[1].URL.Path != "/identity.json" {
			t.Fatalf("requests = %d, want the create then one GetIdentity", len(reqs))
		}
		if client.idempotency.honoured() || client.idempotency.unknown() {
			t.Fatal("the probe's 2xx without the header did not settle support")
		}
	})
}

// An open-world create is never resent, even on an honoured origin.
func TestOpenWorldCreateNeverResent(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Idempotency-Key-Honored", "?1")
		dropConnection(w)
	})
	client := consistencyClient(s)
	client.idempotency.state.Store(supportHonoured)
	_, err := client.Messages().Send(context.Background(), MessageContent{
		ActingSenderID: 314, Subject: "Lunch", Content: "<div>Noon?</div>", To: []string{"maria@example.com"},
	})
	if e := AsError(err); e.Code != CodeNetwork || e.IdempotencyKey == "" {
		t.Fatalf("err = %#v, want a network error carrying the key", err)
	}
	reqs := s.recorded()
	if len(reqs) != 1 || reqs[0].Header.Get("Idempotency-Key") == "" {
		t.Fatalf("requests = %d, want one keyed send", len(reqs))
	}
}

// The transport neither sends nor keeps haystack's _fresh_after cookie, whatever jar the
// caller's http.Client holds.
func TestFreshAfterCookieNeitherKeptNorSent(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		http.SetCookie(w, &http.Cookie{Name: freshAfterCookie, Value: "cookie-token", Path: "/"})
		http.SetCookie(w, &http.Cookie{Name: "other", Value: "kept", Path: "/"})
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[]`)
	})
	cookies, _ := cookiejar.New(nil)
	client := consistencyClient(s, WithMaxRetries(0), WithHTTPClient(&http.Client{Jar: cookies}))
	ctx := context.Background()
	for range 2 {
		if _, err := client.Get(ctx, "/boxes.json"); err != nil {
			t.Fatal(err)
		}
	}
	reqs := s.recorded()
	if c := reqs[1].Header.Get("Cookie"); strings.Contains(c, freshAfterCookie) || !strings.Contains(c, "other=kept") {
		t.Fatalf("second request's Cookie = %q, want other=kept without %s", c, freshAfterCookie)
	}
}

// A service that reads its own 409 as a conflict still hands a keyed create's refusal back
// as outcome unknown, and its conflict carries the key.
func TestKeyedCreateConflictThroughServiceMapping(t *testing.T) {
	for _, tc := range []struct {
		body, code string
	}{
		{`{"code":"idempotency_outcome_unknown","error":"unknown"}`, CodeOutcomeUnknown},
		{`{"error":"Ongoing time track already in progress"}`, CodeConflict},
	} {
		s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, tc.body)
		})
		client := consistencyClient(s, WithMaxRetries(0))
		_, err := client.TimeTracks().Start(context.Background())
		if e := AsError(err); e.Code != tc.code || e.IdempotencyKey == "" || e.IdempotencyKey != s.recorded()[0].Header.Get("Idempotency-Key") {
			t.Errorf("%s: err = %#v, want %s carrying the key sent", tc.body, err, tc.code)
		}
	}
}

// FreshnessRequire on a 304 the cache resolved judges the 304's own Freshness, never the
// stored 200's, on both the generated and the hand-written path.
func TestFreshnessRequireOnRevalidated304(t *testing.T) {
	for _, path := range []string{"generated", "raw"} {
		for _, tc := range []struct {
			freshness string
			want      string // "" for success
		}{{"fresh", ""}, {"", "unknown"}, {"stale", "stale"}} {
			s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
				w.Header().Set("ETag", `"v1"`)
				if n == 0 {
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("Freshness", "fresh")
					_, _ = io.WriteString(w, `[{"id":1,"kind":"imbox","name":"Imbox"}]`)
					return
				}
				if r.Header.Get("If-None-Match") != `"v1"` {
					t.Errorf("%s: second read not conditional", path)
				}
				if tc.freshness != "" {
					w.Header().Set("Freshness", tc.freshness)
				}
				w.WriteHeader(http.StatusNotModified)
			})
			client := consistencyClient(s, WithMaxRetries(0), WithCache(NewCache(t.TempDir())))
			read := func(ctx context.Context) error {
				if path == "generated" {
					_, err := client.Boxes().List(ctx)
					return err
				}
				_, err := client.Get(ctx, "/boxes.json")
				return err
			}
			if err := read(context.Background()); err != nil {
				t.Fatal(err)
			}
			err := read(WithRequestOptions(context.Background(), RequestOptions{Freshness: FreshnessRequire}))
			var nc *NotConfirmedError
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("%s, 304 Freshness %q: err = %v, want success", path, tc.freshness, err)
			case tc.want != "" && (!errors.As(err, &nc) || nc.Freshness != tc.want):
				t.Errorf("%s, 304 Freshness %q: err = %v, want not confirmed %s", path, tc.freshness, err, tc.want)
			}
			if n := len(s.recorded()); n != 2 {
				t.Errorf("%s: requests = %d, want 2", path, n)
			}
		}
	}
}

// dialFailure fails every POST before anything is sent, and passes the rest on.
type dialFailure struct{ inner http.RoundTripper }

func (d dialFailure) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodPost {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	}
	return d.inner.RoundTrip(req)
}

// The probe is skipped, through the whole pipeline, for a failure that sent nothing, and
// for a call the client would not resend: NoRetry, or no retries at all.
func TestIdempotencyProbeSkippedThroughPipeline(t *testing.T) {
	dropAll := func(w http.ResponseWriter, r *http.Request, n int) {
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":1}`)
			return
		}
		dropConnection(w)
	}
	t.Run("dial failure", func(t *testing.T) {
		s := newConsistencyServer(t, dropAll)
		client := consistencyClient(s, WithHTTPClient(&http.Client{Transport: dialFailure{inner: http.DefaultTransport}}))
		_, err := client.Habits().Create(context.Background(), habit)
		if e := AsError(err); e.Code != CodeNetwork || e.IdempotencyKey == "" {
			t.Fatalf("err = %#v", err)
		}
		if n := len(s.recorded()); n != 0 {
			t.Fatalf("requests = %d, want no probe after a dial failure", n)
		}
	})
	t.Run("NoRetry", func(t *testing.T) {
		s := newConsistencyServer(t, dropAll)
		client := consistencyClient(s)
		_, _ = client.Habits().Create(WithRequestOptions(context.Background(), RequestOptions{NoRetry: true}), habit)
		if n := len(s.recorded()); n != 1 {
			t.Fatalf("requests = %d, want the create alone", n)
		}
	})
	t.Run("no retries", func(t *testing.T) {
		s := newConsistencyServer(t, dropAll)
		client := consistencyClient(s, WithMaxRetries(0))
		_, _ = client.Habits().Create(context.Background(), habit)
		if n := len(s.recorded()); n != 1 {
			t.Fatalf("requests = %d, want the create alone", n)
		}
	})
	t.Run("honoured, no retries", func(t *testing.T) {
		s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
			w.Header().Set("Idempotency-Key-Honored", "?1")
			w.WriteHeader(http.StatusServiceUnavailable)
		})
		client := consistencyClient(s, WithMaxRetries(0))
		client.idempotency.state.Store(supportHonoured)
		_, _ = client.Habits().Create(context.Background(), habit)
		if n := len(s.recorded()); n != 1 {
			t.Fatalf("requests = %d, want 1", n)
		}
	})
}

// recordingTransport keeps every request it is handed and answers 201.
type recordingTransport struct {
	mu       sync.Mutex
	requests []*http.Request
}

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.requests = append(r.requests, req)
	r.mu.Unlock()
	if req.Body != nil {
		_, _ = io.Copy(io.Discard, req.Body)
		_ = req.Body.Close()
	}
	return &http.Response{
		StatusCode: http.StatusCreated, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(`{"id":1}`)), Request: req,
	}, nil
}

// net/http cannot replay a keyed create on its own: a bodied one has no GetBody, and a
// bodiless one carries its key under the non-canonical map key net/http's replay check
// does not read, whatever its origin's support and whether the client would resend it.
func TestGuardTransportReplay(t *testing.T) {
	base := &recordingTransport{}
	client := NewClient(&Config{BaseURL: "https://app.hey.com"}, &StaticTokenProvider{Token: "test-token"},
		WithMaxRetries(0), WithHTTPClient(&http.Client{Transport: base}))
	ctx := context.Background()
	if _, err := client.Habits().Create(ctx, habit); err != nil {
		t.Fatal(err)
	}
	_, _ = client.TimeTracks().Start(ctx) // support unknown
	client.idempotency.state.Store(supportHonoured)
	_, _ = client.TimeTracks().Start(WithRequestOptions(ctx, RequestOptions{NoRetry: true}))
	client.idempotency.state.Store(supportHonoured) // the 2xx without the header withdrew it
	_, _ = client.TimeTracks().Start(ctx)
	if len(base.requests) != 4 {
		t.Fatalf("requests = %d, want 4", len(base.requests))
	}
	canonical := func(r *http.Request) bool { _, ok := r.Header["Idempotency-Key"]; return ok }
	hidden := func(r *http.Request) bool {
		return len(r.Header[nonCanonicalIdempotencyKey]) == 1 && !canonical(r) //nolint:staticcheck // SA1008: the non-canonical key is what is checked
	}
	bodied, unknown, once, resendable := base.requests[0], base.requests[1], base.requests[2], base.requests[3]
	if !canonical(bodied) || bodied.GetBody != nil || bodied.Body == nil {
		t.Errorf("keyed bodied create: canonical key %v, GetBody set %v", canonical(bodied), bodied.GetBody != nil)
	}
	if !hidden(unknown) || (unknown.Body != nil && unknown.Body != http.NoBody) {
		t.Errorf("bodiless create, support unknown: header %v, body %T", unknown.Header, unknown.Body)
	}
	if !hidden(once) {
		t.Errorf("NoRetry bodiless create on an honoured origin: header %v", once.Header)
	}
	if !hidden(resendable) {
		t.Errorf("resendable bodiless create on an honoured origin: header %v, want the key hidden", resendable.Header)
	}
}

// On an origin that honours keys, a bodiless keyed create whose reused keep-alive
// connection dies unanswered is still sent no more times than the client's own budget
// allows: with no retries, once, net/http replaying nothing behind the loop's back.
func TestBodilessKeyedCreateHonouredNotReplayedPastBudget(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Idempotency-Key-Honored", "?1")
		if r.Method == http.MethodPost {
			dropConnection(w)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[]`)
	})
	client := consistencyClient(s, WithMaxRetries(0))
	ctx := context.Background()
	if _, err := client.Get(ctx, "/boxes.json"); err != nil {
		t.Fatal(err)
	}
	if !client.idempotency.honoured() {
		t.Fatal("the read did not leave the origin honoured")
	}
	_, err := client.TimeTracks().Start(ctx)
	var posts int
	for _, r := range s.recorded() {
		if r.Method == http.MethodPost {
			posts++
		}
	}
	if posts != 1 {
		t.Fatalf("the create reached the server %d times, want once", posts)
	}
	if e := AsError(err); e.Code != CodeNetwork || e.IdempotencyKey == "" {
		t.Fatalf("err = %#v, want a network error carrying the key", err)
	}
}

// A server that reads a bodiless keyed create on a reused keep-alive connection and closes
// it unanswered gets the create once: net/http does not replay it, and the call fails with
// a network error carrying the key.
func TestBodilessKeyedCreateNotReplayedOnDeadKeepAlive(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if r.Method == http.MethodPost {
			dropConnection(w)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[]`)
	})
	client := consistencyClient(s, WithMaxRetries(0))
	ctx := context.Background()
	// A read leaves a keep-alive connection for the create to reuse.
	if _, err := client.Get(ctx, "/boxes.json"); err != nil {
		t.Fatal(err)
	}
	_, err := client.TimeTracks().Start(ctx)
	var posts []*http.Request
	for _, r := range s.recorded() {
		if r.Method == http.MethodPost {
			posts = append(posts, r)
		}
	}
	if len(posts) != 1 {
		t.Fatalf("the create reached the server %d times, want once", len(posts))
	}
	e := AsError(err)
	if e.Code != CodeNetwork || e.IdempotencyKey == "" || e.IdempotencyKey != posts[0].Header.Get("Idempotency-Key") {
		t.Fatalf("err = %#v, want a network error carrying the key sent (%q)", err, posts[0].Header.Get("Idempotency-Key"))
	}
}

// A keyed create's plain 409, read by CheckResponse, maps as any 409 does, carrying the key.
func TestKeyedCreatePlain409MapsAsBefore(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Idempotency-Key-Honored", "?1")
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"error":"Conflict"}`)
	})
	client := consistencyClient(s)
	client.idempotency.state.Store(supportHonoured)
	_, err := client.Habits().Create(context.Background(), habit)
	e := AsError(err)
	if e.Code != CodeAPI || e.HTTPStatus != 409 || e.Retryable || e.ExitCode() != ExitAPI || e.IdempotencyKey == "" {
		t.Fatalf("err = %#v, want api_error 409, exit 7, carrying the key", err)
	}
	if n := len(s.recorded()); n != 1 {
		t.Fatalf("requests = %d, want 1", n)
	}
}

// A refused minted key on an open-world create is not resent without it: the refusal fails
// as any 400, carrying the key, after the one request.
func TestOpenWorldRefusedKeyNotResent(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"code":"idempotency_unsupported"}`)
	})
	client := consistencyClient(s)
	_, err := client.Messages().Send(context.Background(), MessageContent{
		ActingSenderID: 314, Subject: "Lunch", Content: "<div>Noon?</div>", To: []string{"maria@example.com"},
	})
	reqs := s.recorded()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d, want the one keyed send", len(reqs))
	}
	if e := AsError(err); e.HTTPStatus != http.StatusBadRequest || e.IdempotencyKey == "" ||
		e.IdempotencyKey != reqs[0].Header.Get("Idempotency-Key") {
		t.Fatalf("err = %#v, want the 400 carrying the key sent", err)
	}
}

// A refused minted key on a create that is not open-world is sent once more without it,
// under NoRetry too: that request is a new one the server did not run, not a retry.
func TestRefusedMintedKeyResentKeylessUnderNoRetry(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "application/json")
		if n == 0 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"code":"idempotency_unsupported"}`)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":1}`)
	})
	client := consistencyClient(s)
	ctx := WithRequestOptions(context.Background(), RequestOptions{NoRetry: true})
	if _, err := client.Habits().Create(ctx, habit); err != nil {
		t.Fatal(err)
	}
	reqs := s.recorded()
	if len(reqs) != 2 || reqs[0].Header.Get("Idempotency-Key") == "" || reqs[1].Header.Get("Idempotency-Key") != "" {
		t.Fatalf("requests = %d, want a keyed create, then one without the key", len(reqs))
	}
}

// Every error a keyed create fails with carries its key, a failure to read or decode the
// response included, keeping its status and its cause.
func TestKeyedCreateResponseFailureCarriesKey(t *testing.T) {
	keyOf := func(s *consistencyServer) string {
		for _, r := range s.recorded() {
			if r.Method == http.MethodPost {
				return r.Header.Get("Idempotency-Key")
			}
		}
		return ""
	}
	t.Run("oversized error body", func(t *testing.T) {
		s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = io.WriteString(w, `{"errors":["`+strings.Repeat("x", 4096)+`"]}`)
		})
		client := consistencyClient(s, WithMaxResponseBodyBytes(256))
		_, err := client.Habits().Create(context.Background(), habit)
		e := AsError(err)
		if !errors.Is(err, ErrResponseTooLarge) || e.HTTPStatus != http.StatusUnprocessableEntity ||
			e.IdempotencyKey == "" || e.IdempotencyKey != keyOf(s) {
			t.Fatalf("err = %#v, want ErrResponseTooLarge with status 422 and the key sent", err)
		}
	})
	t.Run("truncated success", func(t *testing.T) {
		s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"id":`)
		})
		client := consistencyClient(s)
		_, err := client.Habits().Create(context.Background(), habit)
		e := AsError(err)
		if !errors.Is(err, io.ErrUnexpectedEOF) || e.HTTPStatus != http.StatusCreated ||
			e.IdempotencyKey == "" || e.IdempotencyKey != keyOf(s) {
			t.Fatalf("err = %#v, want the read failure with status 201 and the key sent", err)
		}
	})
	t.Run("malformed success", func(t *testing.T) {
		s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"id":`)
		})
		client := consistencyClient(s)
		_, err := client.Habits().Create(context.Background(), habit)
		var syntax *json.SyntaxError
		e := AsError(err)
		if !errors.As(err, &syntax) || e.HTTPStatus != http.StatusCreated ||
			e.IdempotencyKey == "" || e.IdempotencyKey != keyOf(s) {
			t.Fatalf("err = %#v, want the decode failure with status 201 and the key sent", err)
		}
	})
	t.Run("direct parse", func(t *testing.T) {
		s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":`)
		})
		client := consistencyClient(s, WithMaxRetries(0))
		_, err := client.Topics().UndoSend(context.Background(), 7)
		e := AsError(err)
		if e.HTTPStatus != http.StatusInternalServerError || e.IdempotencyKey == "" || e.IdempotencyKey != keyOf(s) {
			t.Fatalf("err = %#v, want the read failure with status 500 and the key sent", err)
		}
	})
}

// The keyless resend a refused minted key is sent as, and the client's own timeout while a
// create's answer is read, fail as the create's record decides.
func TestKeyedCreateResponseFailureFromRecord(t *testing.T) {
	t.Run("keyless resend's unreadable answer", func(t *testing.T) {
		s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
			w.Header().Set("Content-Type", "application/json")
			if n == 0 {
				w.Header().Set("Idempotency-Key-Honored", "?1")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":"refused","code":"idempotency_unsupported"}`)
				return
			}
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = io.WriteString(w, `{"errors":["`+strings.Repeat("x", 4096)+`"]}`)
		})
		client := consistencyClient(s, WithMaxResponseBodyBytes(256))
		_, err := client.Habits().Create(context.Background(), habit)
		e := AsError(err)
		if !errors.Is(err, ErrResponseTooLarge) || e.HTTPStatus != http.StatusUnprocessableEntity || e.IdempotencyKey != "" {
			t.Fatalf("err = %#v, want ErrResponseTooLarge with status 422 and no key", err)
		}
		if reqs := s.recorded(); len(reqs) != 2 || reqs[1].Header.Get("Idempotency-Key") != "" {
			t.Fatalf("requests = %d, want the keyed create and its keyless resend", len(reqs))
		}
	})
	t.Run("client timeout mid-body", func(t *testing.T) {
		release := make(chan struct{})
		t.Cleanup(func() { close(release) })
		s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"id":`)
			w.(http.Flusher).Flush()
			select {
			case <-release:
			case <-r.Context().Done():
			}
		})
		client := consistencyClient(s, WithTimeout(300*time.Millisecond))
		ctx := WithRequestOptions(context.Background(), RequestOptions{IdempotencyKey: "key-slow"})
		_, err := client.Habits().Create(ctx, habit)
		e := AsError(err)
		if e.Code != CodeNetwork || e.Retryable || e.IdempotencyKey != "key-slow" || e.HTTPStatus != http.StatusCreated {
			t.Fatalf("err = %#v, want a network error, not retryable, under key-slow with status 201", err)
		}
	})
}

// GetOngoingTimeTrack's 404 is an empty answer, which maps to success: under
// FreshnessRequire it fails not confirmed unless HEY answered it Freshness: fresh.
func TestEmptyAnswerRequiresFresh(t *testing.T) {
	for _, tc := range []struct {
		name      string
		freshness string
		want      string
	}{
		{"unknown", "", "unknown"},
		{"stale", "stale", "stale"},
		{"fresh", "fresh", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
				if tc.freshness != "" {
					w.Header().Set("Freshness", tc.freshness)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, `{"error":"Not found"}`)
			})
			client := consistencyClient(s)
			ctx := WithRequestOptions(context.Background(), RequestOptions{Freshness: FreshnessRequire})
			track, err := client.TimeTracks().GetOngoing(ctx)
			var nc *NotConfirmedError
			switch {
			case tc.want == "" && (err != nil || track != nil):
				t.Fatalf("GetOngoing = %v, %v; want no track, no error", track, err)
			case tc.want != "" && (!errors.As(err, &nc) || nc.Freshness != tc.want || nc.HTTPStatus != http.StatusNotFound):
				t.Fatalf("err = %#v, want not confirmed (%s, 404)", err, tc.want)
			}
			if n := len(s.recorded()); n != 1 {
				t.Fatalf("requests = %d, want 1", n)
			}
		})
	}
}

// A transport below the client that fails a keyed create with an SDK error of its own keeps
// that error's code and wrapping, but the error names the key and, as a network error, is not
// retryable.
func TestKeyedCreateTransportSDKErrorCarriesKey(t *testing.T) {
	failing := cycleRoundTripper(func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("wrapped: %w", &Error{Code: CodeNetwork, Message: "lost", Retryable: true})
	})
	client := NewClient(&Config{BaseURL: "https://api.example.com"}, &StaticTokenProvider{Token: "t"},
		WithTransport(failing), WithMaxRetries(0))
	_, err := client.Habits().Create(context.Background(), habit)
	var sdkErr *Error
	if !errors.As(err, &sdkErr) || sdkErr.Code != CodeNetwork {
		t.Fatalf("err = %#v, want the network *Error", err)
	}
	if sdkErr.IdempotencyKey == "" || sdkErr.Retryable {
		t.Fatalf("key = %q retryable = %v, want the key and not retryable", sdkErr.IdempotencyKey, sdkErr.Retryable)
	}
}

// signingProvider signs until its count runs out, then fails as the provider shared one
// network error value every time.
type signingProvider struct {
	mu    sync.Mutex
	left  int
	fails *Error
}

func (p *signingProvider) AccessToken(context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.left == 0 {
		return "", p.fails
	}
	p.left--
	return "test-token", nil
}

// Once a create has gone out, a later attempt's signing failure names the key and is not
// retryable; the provider's own error value is left as it was.
func TestKeyedCreateLaterSigningFailureCarriesKey(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) { dropConnection(w) })
	shared := &Error{Code: CodeNetwork, Message: "issuer unreachable", Retryable: true}
	provider := &signingProvider{left: 1, fails: shared}
	client := NewClient(&Config{BaseURL: s.server.URL}, provider, WithBaseDelay(time.Millisecond))
	client.idempotency.state.Store(supportHonoured)
	ctx := WithRequestOptions(context.Background(), RequestOptions{IdempotencyKey: "key-lost"})
	_, err := client.Habits().Create(ctx, habit)
	var sdkErr *Error
	if !errors.As(err, &sdkErr) {
		t.Fatalf("err = %v, want an *Error", err)
	}
	if sdkErr.IdempotencyKey != "key-lost" || sdkErr.Retryable || sdkErr.Code != CodeNetwork {
		t.Fatalf("err = %+v, want the network error, keyed, not retryable", sdkErr)
	}
	if shared.IdempotencyKey != "" || !shared.Retryable {
		t.Fatalf("the provider's error value changed: %+v", shared)
	}
	if n := len(s.recorded()); n != 1 {
		t.Fatalf("requests = %d, want the one create", n)
	}

	// Before anything went out, the signing's failure is left as it was.
	first := NewClient(&Config{BaseURL: s.server.URL}, &signingProvider{fails: shared}, WithBaseDelay(time.Millisecond))
	_, err = first.Habits().Create(ctx, habit)
	var unsent *Error
	if !errors.As(err, &unsent) || unsent.IdempotencyKey != "" || !unsent.Retryable {
		t.Fatalf("unsent create's signing failure = %+v, want it as it was", err)
	}
}

// A send HEY kept as a draft fails with the key the create carried.
func TestKeptDraftRedirectCarriesKey(t *testing.T) {
	s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Location", "/messages/123/edit")
		w.WriteHeader(http.StatusFound)
	})
	client := consistencyClient(s)
	ctx := WithRequestOptions(context.Background(), RequestOptions{IdempotencyKey: "key-draft"})
	_, err := client.Messages().Send(ctx, MessageContent{ActingSenderID: 314, Subject: "Hi", Content: "Hello", To: []string{"maria@example.com"}})
	var sdkErr *Error
	if !errors.As(err, &sdkErr) || sdkErr.KeptDraftID != 123 || sdkErr.IdempotencyKey != "key-draft" {
		t.Fatalf("err = %+v, want the kept draft 123 under key-draft", err)
	}
}

// A transport that hands back one SDK error value for every request, bare or wrapped, fails
// each keyed create with an error naming that call's own key: the value is copied for each
// call, never changed, so an earlier call's error keeps its key and the transport's value
// keeps none. The copy still reaches everything the transport's error wrapped.
func TestKeyedCreateSharedTransportErrorCopiedPerCall(t *testing.T) {
	outer := errors.New("transport layer")
	inner := errors.New("connection reset")
	for _, tc := range []struct {
		name string
		wrap func(*Error) error
	}{
		{"bare", func(e *Error) error { return e }},
		{"wrapped", func(e *Error) error { return fmt.Errorf("%w: %w", outer, e) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shared := &Error{Code: CodeNetwork, Message: "lost", Retryable: true, Cause: inner}
			returned := tc.wrap(shared)
			failing := cycleRoundTripper(func(*http.Request) (*http.Response, error) { return nil, returned })
			client := NewClient(&Config{BaseURL: "https://api.example.com"}, &StaticTokenProvider{Token: "t"},
				WithTransport(failing), WithMaxRetries(0))
			create := func(key string) error {
				ctx := WithRequestOptions(context.Background(), RequestOptions{IdempotencyKey: key})
				_, err := client.Habits().Create(ctx, habit)
				return err
			}
			keyOf := func(err error) *Error {
				t.Helper()
				var sdkErr *Error
				if !errors.As(err, &sdkErr) {
					t.Fatalf("err = %#v, want an *Error", err)
				}
				return sdkErr
			}

			errA := create("key-a")
			a := keyOf(errA)
			var wg sync.WaitGroup
			errs := make([]error, 4)
			for i := range errs {
				wg.Go(func() { errs[i] = create(fmt.Sprintf("key-b%d", i)) })
			}
			wg.Wait()

			if a.IdempotencyKey != "key-a" || a.Retryable || a.Code != CodeNetwork {
				t.Fatalf("first create's error after the others = %+v, want key-a, not retryable", a)
			}
			for i, err := range errs {
				if b := keyOf(err); b.IdempotencyKey != fmt.Sprintf("key-b%d", i) || b.Retryable || b == a {
					t.Fatalf("create %d's error = %+v, want its own key, not retryable", i, b)
				}
				if !errors.Is(err, inner) || !errors.Is(err, shared) && tc.name == "wrapped" {
					t.Fatalf("create %d's error %v no longer reaches what the transport wrapped", i, err)
				}
			}
			if !errors.Is(errA, inner) {
				t.Fatalf("first create's error %v no longer reaches the cause", errA)
			}
			if tc.name == "wrapped" && !errors.Is(errA, outer) {
				t.Fatalf("first create's error %v lost the transport's wrapper", errA)
			}
			if shared.IdempotencyKey != "" || !shared.Retryable {
				t.Fatalf("the transport's error value changed: %+v", shared)
			}
		})
	}
}
