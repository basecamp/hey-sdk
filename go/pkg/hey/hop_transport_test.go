package hey

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// credentialAddingTransport is a caller's transport that authenticates whatever it sends,
// as oauth2.Transport does: beneath the SDK's redirect policy and credential strip, where
// neither can take the header back off.
type credentialAddingTransport struct {
	inner http.RoundTripper
	mu    sync.Mutex
	hosts []string
}

func (t *credentialAddingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.mu.Lock()
	t.hosts = append(t.hosts, req.URL.Host)
	t.mu.Unlock()
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer CALLERSECRET")
	return t.inner.RoundTrip(req)
}

func (t *credentialAddingTransport) sentTo() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string(nil), t.hosts...)
}

func mustHost(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Host
}

// Each way a caller hands the SDK a transport of their own, with the client it builds.
func callerTransportClients(t *testing.T, baseURL string, caller http.RoundTripper) map[string]*Client {
	t.Helper()
	build := func(opt ClientOption) *Client {
		return NewClient(&Config{BaseURL: baseURL}, &StaticTokenProvider{Token: "HEYTOKEN"},
			opt, WithMaxRetries(0))
	}
	return map[string]*Client{
		"WithTransport":  build(WithTransport(caller)),
		"WithHTTPClient": build(WithHTTPClient(&http.Client{Transport: caller})),
	}
}

func hopRequest(ctx context.Context, t *testing.T, raw string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

// The SDK's own hop rules, one by one: a downgrade from https to http on any hop of the
// chain, a scheme other than http(s), and userinfo on any origin are refused whatever the
// transport; a hop off the origin is refused under a caller's transport unless the request
// is a storage request, which goes on the SDK's own.
func TestHopAllowed(t *testing.T) {
	plain := context.Background()
	storage := markProjectedRequest(context.Background())
	cases := []struct {
		name            string
		chain           []string
		ctx             context.Context
		callerTransport bool
		want            bool
	}{
		{"same-origin https hop", []string{"https://hey.example/a", "https://hey.example/b"}, plain, false, true},
		{"https down to http on another origin", []string{"https://hey.example/a", "http://elsewhere.example/b"}, plain, false, false},
		{"https down to http on localhost", []string{"https://hey.example/a", "http://localhost:3000/b"}, plain, false, false},
		{"upper-case HTTP after https", []string{"https://hey.example/a", "HTTP://elsewhere.example/b"}, plain, false, false},
		{"https down to http on a later hop", []string{"http://localhost/a", "https://hey.example/b", "http://localhost/c"}, plain, false, false},
		{"http to http on localhost", []string{"http://localhost:3000/a", "http://localhost:3000/b"}, plain, false, true},
		{"http up to https", []string{"http://localhost:3000/a", "https://hey.example/b"}, plain, false, true},
		{"a scheme other than http(s)", []string{"https://hey.example/a", "ftp://hey.example/b"}, plain, false, false},
		{"userinfo on the same origin", []string{"https://hey.example/a", "https://user:pass@hey.example/b"}, plain, false, false},
		{"userinfo on another origin", []string{"https://hey.example/a", "https://user@storage.example/b"}, storage, false, false},
		{"off the origin on the SDK's transport", []string{"https://hey.example/a", "https://elsewhere.example/b"}, plain, false, true},
		{"off the origin under a caller's transport", []string{"https://hey.example/a", "https://elsewhere.example/b"}, plain, true, false},
		{"back on the origin under a caller's transport", []string{"https://hey.example/a", "https://hey.example/b"}, plain, true, true},
		{"a storage hop under a caller's transport", []string{"https://hey.example/a", "https://storage.example/b"}, storage, true, true},
		{"a storage downgrade under a caller's transport", []string{"https://hey.example/a", "http://storage.example/b"}, storage, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var via []*http.Request
			for _, raw := range tc.chain[:len(tc.chain)-1] {
				via = append(via, hopRequest(tc.ctx, t, raw))
			}
			req := hopRequest(tc.ctx, t, tc.chain[len(tc.chain)-1])
			if got := hopAllowed(req, via, tc.callerTransport); got != tc.want {
				t.Errorf("hopAllowed = %v, want %v", got, tc.want)
			}
		})
	}
}

// A hop from https down to plain http is refused before anything goes to the http origin:
// the 3xx is the answer, an api_error carrying its status, and a 307's body is never resent
// in the clear. The storage requests are where the SDK follows a hop off the origin under a
// caller's transport, so they show the downgrade rule on its own.
func TestRedirectFromHTTPSDownToHTTPIsRefused(t *testing.T) {
	var plainHits atomic.Int64
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		plainHits.Add(1)
		_, _ = io.WriteString(w, "plaintext")
	}))
	t.Cleanup(plain.Close)
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status := http.StatusFound
		if r.Method == http.MethodPut {
			status = http.StatusTemporaryRedirect
		}
		http.Redirect(w, r, plain.URL+"/signed?signature=SECRETVALUE", status)
	}))
	t.Cleanup(secure.Close)
	client := NewClient(&Config{BaseURL: secure.URL}, &StaticTokenProvider{Token: "HEYTOKEN"},
		WithTransport(secure.Client().Transport), WithMaxRetries(0))

	for name, send := range map[string]func() error{
		"DownloadBlob": func() error {
			_, _, err := client.DownloadBlob(context.Background(), "/blob", io.Discard)
			return err
		},
		"PUT with a body": func() error {
			_, err := client.Put(context.Background(), secure.URL+"/thing.json", map[string]string{"secret": "BODYSECRET"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			plainHits.Store(0)
			err := send()
			var sdkErr *Error
			if !errors.As(err, &sdkErr) || sdkErr.Code != CodeAPI || sdkErr.Retryable ||
				(sdkErr.HTTPStatus != http.StatusFound && sdkErr.HTTPStatus != http.StatusTemporaryRedirect) {
				t.Fatalf("expected a non-retryable api_error carrying the 3xx, got %T: %v", err, err)
			}
			if plainHits.Load() != 0 {
				t.Errorf("the plain-http origin got %d requests, want none", plainHits.Load())
			}
			for _, text := range renderings(err) {
				if strings.Contains(text, "SECRETVALUE") {
					t.Errorf("the Location leaked into %q", text)
				}
			}
		})
	}
}

// A Location carrying userinfo is refused on the API's own origin too: net/http would send
// it as Basic Authorization after the redirect policy has run, and the hooks would render it.
func TestRedirectToALocationCarryingUserinfoIsRefused(t *testing.T) {
	var basic atomic.Int64
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := r.BasicAuth(); ok {
			basic.Add(1)
		}
		if r.URL.Path == "/start.json" {
			target, _ := url.Parse(server.URL + "/next.json")
			target.User = url.UserPassword("user", "SECRETVALUE")
			w.Header().Set("Location", target.String())
			w.WriteHeader(http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{}")
	}))
	t.Cleanup(server.Close)
	hooks := &requestRecordingHooks{}
	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "HEYTOKEN"},
		WithMaxRetries(0), WithHooks(hooks))

	_, err := client.Get(context.Background(), "/start.json")
	var sdkErr *Error
	if !errors.As(err, &sdkErr) || sdkErr.Code != CodeAPI || sdkErr.HTTPStatus != http.StatusFound {
		t.Fatalf("expected an api_error carrying the 302, got %T: %v", err, err)
	}
	if basic.Load() != 0 {
		t.Errorf("%d requests carried the userinfo as Basic Authorization", basic.Load())
	}
	if len(hooks.infos) != 1 {
		t.Errorf("hooks heard %d requests, want the one that was answered with the redirect", len(hooks.infos))
	}
	for _, text := range renderings(err) {
		if strings.Contains(text, "SECRETVALUE") {
			t.Errorf("the userinfo leaked into %q", text)
		}
	}
}

// Under a caller's transport, which may add a credential beneath the strip, an API
// request's redirect off the origin is refused rather than followed: the foreign origin
// gets nothing.
func TestCallerTransportNeverCarriesAnAPIRedirectOffTheOrigin(t *testing.T) {
	var foreignHits atomic.Int64
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		foreignHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{}")
	}))
	t.Cleanup(foreign.Close)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, foreign.URL+"/elsewhere.json", http.StatusFound)
	}))
	t.Cleanup(server.Close)

	for name, client := range callerTransportClients(t, server.URL, &credentialAddingTransport{inner: http.DefaultTransport}) {
		t.Run(name, func(t *testing.T) {
			foreignHits.Store(0)
			_, err := client.Get(context.Background(), "/start.json")
			var sdkErr *Error
			if !errors.As(err, &sdkErr) || sdkErr.Code != CodeAPI || sdkErr.HTTPStatus != http.StatusFound {
				t.Fatalf("expected an api_error carrying the 302, got %T: %v", err, err)
			}
			if foreignHits.Load() != 0 {
				t.Errorf("the foreign origin got %d requests, want none", foreignHits.Load())
			}
		})
	}
}

// A same-origin redirect under a caller's transport is followed as before: the rule is
// about leaving the origin, not about redirects.
func TestCallerTransportStillFollowsASameOriginRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start.json" {
			http.Redirect(w, r, "/next.json", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"at":"next"}`)
	}))
	t.Cleanup(server.Close)
	for name, client := range callerTransportClients(t, server.URL, &credentialAddingTransport{inner: http.DefaultTransport}) {
		t.Run(name, func(t *testing.T) {
			resp, err := client.Get(context.Background(), "/start.json")
			if err != nil {
				t.Fatal(err)
			}
			if string(resp.Data) != `{"at":"next"}` {
				t.Errorf("answer = %s, want the redirect target's", resp.Data)
			}
		})
	}
}

// A blob download's hop to the signed storage URL never goes through a caller's transport:
// it goes on one the SDK builds, so the storage host gets none of the credentials the
// caller's transport would add.
func TestBlobDownloadStorageHopNeverGoesThroughACallerTransport(t *testing.T) {
	var mu sync.Mutex
	var storageAuth []string
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		storageAuth = append(storageAuth, r.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = io.WriteString(w, "file bytes")
	}))
	t.Cleanup(storage.Close)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, storage.URL+"/signed?signature=abc", http.StatusFound)
	}))
	t.Cleanup(server.Close)

	for _, which := range []string{"WithTransport", "WithHTTPClient"} {
		t.Run(which, func(t *testing.T) {
			caller := &credentialAddingTransport{inner: http.DefaultTransport}
			client := callerTransportClients(t, server.URL, caller)[which]
			mu.Lock()
			storageAuth = nil
			mu.Unlock()
			var got bytes.Buffer
			if _, _, err := client.DownloadBlob(context.Background(), "/blob", &got); err != nil {
				t.Fatal(err)
			}
			if got.String() != "file bytes" {
				t.Errorf("downloaded %q, want the file", got.String())
			}
			mu.Lock()
			defer mu.Unlock()
			if len(storageAuth) != 1 || storageAuth[0] != "" {
				t.Errorf("storage received Authorization %q, want one request without it", storageAuth)
			}
			if sent := caller.sentTo(); len(sent) != 1 || sent[0] != mustHost(t, server.URL) {
				t.Errorf("the caller's transport carried requests to %v, want only HEY's", sent)
			}
		})
	}
}

// The attachment upload's PUT to storage never goes through a caller's transport either,
// and a storage URL carrying userinfo is refused before anything is sent to it.
func TestAttachmentUploadNeverGoesThroughACallerTransport(t *testing.T) {
	var mu sync.Mutex
	var storageAuth []string
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		storageAuth = append(storageAuth, r.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(storage.Close)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"signed_id":"s","attachable_sgid":"g","direct_upload":{"url":"`+storage.URL+`/blob?signature=abc","headers":{"Content-Type":"text/plain"}}}`)
	}))
	t.Cleanup(server.Close)

	for _, which := range []string{"WithTransport", "WithHTTPClient"} {
		t.Run(which, func(t *testing.T) {
			caller := &credentialAddingTransport{inner: http.DefaultTransport}
			client := callerTransportClients(t, server.URL, caller)[which]
			mu.Lock()
			storageAuth = nil
			mu.Unlock()
			if _, err := client.Attachments().Upload(context.Background(), "note.txt", "text/plain", strings.NewReader("contents")); err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(storageAuth) != 1 || storageAuth[0] != "" {
				t.Errorf("storage received Authorization %q, want one PUT without it", storageAuth)
			}
			if sent := caller.sentTo(); len(sent) != 1 || sent[0] != mustHost(t, server.URL) {
				t.Errorf("the caller's transport carried requests to %v, want only HEY's", sent)
			}
		})
	}
}

func TestAttachmentUploadRefusesAStorageURLCarryingUserinfo(t *testing.T) {
	var storageHits atomic.Int64
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		storageHits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(storage.Close)
	target, _ := url.Parse(storage.URL + "/blob?signature=SECRETVALUE")
	target.User = url.UserPassword("user", "PASSWORDVALUE")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"signed_id":"s","attachable_sgid":"g","direct_upload":{"url":"`+target.String()+`","headers":{}}}`)
	}))
	t.Cleanup(server.Close)
	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "HEYTOKEN"}, WithMaxRetries(0))

	_, err := client.Attachments().Upload(context.Background(), "note.txt", "text/plain", strings.NewReader("contents"))
	var sdkErr *Error
	if !errors.As(err, &sdkErr) || sdkErr.Code != CodeAPI {
		t.Fatalf("expected an api_error, got %T: %v", err, err)
	}
	if storageHits.Load() != 0 {
		t.Errorf("storage got %d requests, want none", storageHits.Load())
	}
	for _, text := range renderings(err) {
		if strings.Contains(text, "SECRETVALUE") || strings.Contains(text, "PASSWORDVALUE") {
			t.Errorf("the storage URL leaked into %q", text)
		}
	}
}

// A blob download's Location that will not parse is refused by net/http with an error
// quoting it whole; the SDK's error names neither the signed query nor the path.
func TestBlobDownloadMalformedLocationRendersNothingOfIt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://storage.example/%zz/key?signature=SECRETVALUE")
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(server.Close)
	hooks := &requestRecordingHooks{}
	client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "HEYTOKEN"},
		WithMaxRetries(0), WithHooks(hooks))

	for name, download := range map[string]func() error{
		"GetBlob": func() error {
			_, err := client.GetBlob(context.Background(), "/blob")
			return err
		},
		"DownloadBlob": func() error {
			_, _, err := client.DownloadBlob(context.Background(), "/blob", io.Discard)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			hooks.results = nil
			err := download()
			if err == nil {
				t.Fatal("expected the malformed Location to fail the download")
			}
			for _, text := range renderings(err) {
				if strings.Contains(text, "SECRETVALUE") || strings.Contains(text, "%zz") {
					t.Errorf("the Location leaked into %q", text)
				}
			}
			for _, result := range hooks.results {
				if result.Error == nil {
					continue
				}
				for _, text := range renderings(result.Error) {
					if strings.Contains(text, "SECRETVALUE") || strings.Contains(text, "%zz") {
						t.Errorf("the Location leaked into a hook result: %q", text)
					}
				}
			}
		})
	}
}

// net/http refuses a header value it cannot send by naming the header, never quoting the
// value (basecamp-sdk#1182 found the other transports quoting it): a token read with a
// stray line break or control character reaches neither the error nor the hooks.
func TestUnsendableTokenIsNotQuotedInTheError(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{}")
	}))
	t.Cleanup(server.Close)
	for name, token := range map[string]string{"LF": "x\nSECRETVALUE", "CR": "x\rSECRETVALUE", "NUL": "x\x00SECRETVALUE", "SOH": "x\x01SECRETVALUE"} {
		t.Run(name, func(t *testing.T) {
			hooks := &requestRecordingHooks{}
			client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: token},
				WithMaxRetries(0), WithHooks(hooks))
			_, err := client.Get(context.Background(), "/thing.json")
			if err == nil {
				t.Fatal("expected the unsendable token to fail the request")
			}
			texts := renderings(err)
			for _, result := range hooks.results {
				if result.Error != nil {
					texts = append(texts, renderings(result.Error)...)
				}
			}
			for _, text := range texts {
				if strings.Contains(text, "SECRETVALUE") {
					t.Errorf("the token leaked into %q", text)
				}
			}
		})
	}
	if hits.Load() != 0 {
		t.Errorf("the server got %d requests, want none", hits.Load())
	}
}

// A hop never carries the URL it came from: net/http would set Referer to it, path and
// query whole, and on a storage chain that is the signed URL.
func TestARedirectCarriesNoReferer(t *testing.T) {
	var mu sync.Mutex
	referers := map[string]string{}
	third := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		referers["third"] = r.Header.Get("Referer")
		mu.Unlock()
		_, _ = w.Write([]byte("bytes"))
	}))
	t.Cleanup(third.Close)
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		referers["storage"] = r.Header.Get("Referer")
		mu.Unlock()
		http.Redirect(w, r, third.URL+"/next", http.StatusFound)
	}))
	t.Cleanup(storage.Close)
	hey := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, storage.URL+"/blob/SIGNEDPATH?signature=SECRETVALUE", http.StatusFound)
	}))
	t.Cleanup(hey.Close)

	client := NewClient(&Config{BaseURL: hey.URL}, &StaticTokenProvider{Token: "HEYTOKEN"}, WithMaxRetries(0))
	if _, err := client.GetBlob(context.Background(), "/rails/active_storage/blobs/1/a.txt"); err != nil {
		t.Fatalf("GetBlob: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, hop := range []string{"storage", "third"} {
		if referers[hop] != "" {
			t.Errorf("the %s hop carried Referer %q", hop, referers[hop])
		}
	}
}

// Storage on another port of HEY's host answers with a cookie of the name HEY set: the
// Jar scopes by host alone, so it would take it and send it to HEY next.
func TestAStorageHopSetsNoCookieInTheJar(t *testing.T) {
	var storageURL string
	var mu sync.Mutex
	var heyCookies []string
	hey := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		heyCookies = append(heyCookies, r.Header.Get("Cookie"))
		mu.Unlock()
		if r.URL.Path == "/blob" {
			http.Redirect(w, r, storageURL+"/stored", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(hey.Close)
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "planted", Path: "/"})
		_, _ = w.Write([]byte("bytes"))
	}))
	t.Cleanup(storage.Close)
	storageURL = storage.URL

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	heyURL, _ := url.Parse(hey.URL)
	jar.SetCookies(heyURL, []*http.Cookie{{Name: "session", Value: "original", Path: "/"}})
	client := NewClient(&Config{BaseURL: hey.URL}, &StaticTokenProvider{Token: "HEYTOKEN"},
		WithMaxRetries(0), WithHTTPClient(&http.Client{Jar: jar}))

	if _, err := client.GetBlob(context.Background(), "/blob"); err != nil {
		t.Fatalf("GetBlob: %v", err)
	}
	if _, err := client.Get(context.Background(), "/after.json"); err != nil {
		t.Fatalf("Get: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if got := heyCookies[len(heyCookies)-1]; got != "session=original" {
		t.Errorf("HEY's next request carried Cookie %q, want the jar's own session=original", got)
	}
}

// With no transport of its own, a WithHTTPClient client sends on http.DefaultTransport,
// which a process may have replaced with one that authenticates whatever it sends. A
// storage hop never goes through it.
func TestAReplacedDefaultTransportNeverCarriesAStorageHop(t *testing.T) {
	var storageAuth atomic.Value
	storageAuth.Store("")
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		storageAuth.Store(r.Header.Get("Authorization"))
		_, _ = w.Write([]byte("bytes"))
	}))
	t.Cleanup(storage.Close)
	hey := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, storage.URL+"/blob?signature=SECRETVALUE", http.StatusFound)
	}))
	t.Cleanup(hey.Close)

	original := http.DefaultTransport
	replaced := &credentialAddingTransport{inner: original}
	http.DefaultTransport = replaced
	t.Cleanup(func() { http.DefaultTransport = original })

	client := NewClient(&Config{BaseURL: hey.URL}, &StaticTokenProvider{Token: "HEYTOKEN"},
		WithMaxRetries(0), WithHTTPClient(&http.Client{}))
	if _, err := client.GetBlob(context.Background(), "/rails/active_storage/blobs/1/a.txt"); err != nil {
		t.Fatalf("GetBlob: %v", err)
	}
	if got := storageAuth.Load().(string); got != "" {
		t.Errorf("the storage hop carried Authorization %q", got)
	}
	replaced.mu.Lock()
	defer replaced.mu.Unlock()
	for _, host := range replaced.hosts {
		if host == mustHost(t, storage.URL) {
			t.Errorf("the storage hop went through the replaced default transport")
		}
	}
}

// A refused hop's 3xx is the answer whatever its body does: one cut off mid-read is never
// read, so a generated operation reports the status, not the read failure.
func TestARefusedDowngradeReadsNothingOfItsBody(t *testing.T) {
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "http://plain.example.com/boxes.json")
		w.Header().Set("Content-Length", "1000")
		w.WriteHeader(http.StatusTemporaryRedirect)
		_, _ = w.Write([]byte("cut"))
	}))
	t.Cleanup(secure.Close)
	client := NewClient(&Config{BaseURL: secure.URL}, &StaticTokenProvider{Token: "HEYTOKEN"},
		WithMaxRetries(0), WithTransport(secure.Client().Transport))

	_, err := client.Boxes().List(context.Background())
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != CodeAPI || apiErr.HTTPStatus != http.StatusTemporaryRedirect {
		t.Fatalf("expected an api_error carrying 307, got %T: %v", err, err)
	}
}
