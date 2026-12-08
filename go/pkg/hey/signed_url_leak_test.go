package hey

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// leakHooks keeps every string the hooks were handed: each request's URL and every
// error a request, a retry or the operation ended with, in all its renderings.
type leakHooks struct {
	NoopHooks
	mu                     sync.Mutex
	texts                  []string
	urls                   []string
	starts, ends, retries  int
	operationEnds          int
	operationErrs, reqErrs int
}

func (h *leakHooks) OnRequestStart(ctx context.Context, info RequestInfo) context.Context {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.starts++
	h.urls = append(h.urls, info.URL)
	h.texts = append(h.texts, info.URL)
	return ctx
}

func (h *leakHooks) OnRequestEnd(_ context.Context, info RequestInfo, result RequestResult) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ends++
	h.texts = append(h.texts, info.URL)
	if result.Error != nil {
		h.reqErrs++
		h.texts = append(h.texts, renderings(result.Error)...)
	}
}

func (h *leakHooks) OnRetry(_ context.Context, info RequestInfo, _ int, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.retries++
	h.texts = append(h.texts, info.URL)
	if err != nil {
		h.texts = append(h.texts, renderings(err)...)
	}
}

func (h *leakHooks) OnOperationEnd(_ context.Context, _ OperationInfo, err error, _ time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.operationEnds++
	if err != nil {
		h.operationErrs++
		h.texts = append(h.texts, renderings(err)...)
	}
}

// errorTexts is every rendering of err a caller can reach: the chain and the SDK
// error's own fields.
func errorTexts(err error) []string {
	texts := renderings(err)
	if sdkErr := AsError(err); sdkErr != nil {
		texts = append(texts, sdkErr.Hint, sdkErr.Message)
	}
	return texts
}

func assertNoneContain(t *testing.T, what string, texts []string, markers ...string) {
	t.Helper()
	for _, text := range texts {
		for _, marker := range markers {
			if strings.Contains(text, marker) {
				t.Errorf("%s: %q leaked into %q", what, marker, text)
			}
		}
	}
}

func hijackAndClose(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		_ = conn.Close()
	}
}

// TestGeneratedOperationMalformedSignedLocationRendersNoSignature: net/http fails to
// parse a Location before any hop is sent, and reports it under the API request's own
// *url.Error, quoting the Location whole. The API URL is trusted, but what it wraps is
// the redirect target's text, signature and all.
func TestGeneratedOperationMalformedSignedLocationRendersNoSignature(t *testing.T) {
	var storageHits int
	var mu sync.Mutex
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		storageHits++
		mu.Unlock()
	}))
	t.Cleanup(storage.Close)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", storage.URL+"/blob/SIGPATH%zz?sig=SECRETVALUE")
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(api.Close)

	hooks := &leakHooks{}
	client := NewClient(&Config{BaseURL: api.URL}, &StaticTokenProvider{Token: "test-token"},
		WithMaxRetries(1), WithBaseDelay(time.Millisecond), WithMaxJitter(time.Millisecond), WithHooks(hooks))
	_, err := client.Boxes().List(context.Background())
	if err == nil {
		t.Fatal("expected the unparsable Location to fail the request")
	}
	if storageHits != 0 {
		t.Fatalf("no hop should have been sent, storage heard %d", storageHits)
	}
	if hooks.operationErrs == 0 || hooks.retries == 0 {
		t.Fatalf("the hooks should have heard the failure and its retry: operation errors %d, retries %d", hooks.operationErrs, hooks.retries)
	}
	if !strings.Contains(err.Error(), "failed to parse Location header") {
		t.Errorf("the error should still say what went wrong, got %v", err)
	}
	assertNoneContain(t, "error", errorTexts(err), "SECRETVALUE", "SIGPATH")
	assertNoneContain(t, "hooks", hooks.texts, "SECRETVALUE", "SIGPATH")
}

// TestGeneratedOperationSameOriginHopRendersNoSignedPath: a storage service on the API's
// own origin signs its path and query like any other, so a hop is projected to its
// origin whatever host it lands on.
func TestGeneratedOperationSameOriginHopRendersNoSignedPath(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/boxes.json" {
			http.Redirect(w, r, server.URL+"/blob/SIGPATH?sig=SECRETVALUE", http.StatusFound)
			return
		}
		hijackAndClose(t)(w, r)
	}))
	t.Cleanup(server.Close)

	for name, supplied := range map[string]bool{"default client": false, "WithHTTPClient": true} {
		t.Run(name, func(t *testing.T) {
			hooks := &leakHooks{}
			opts := []ClientOption{WithMaxRetries(0), WithHooks(hooks)}
			if supplied {
				opts = append(opts, WithHTTPClient(&http.Client{}))
			}
			client := NewClient(&Config{BaseURL: server.URL}, &StaticTokenProvider{Token: "test-token"}, opts...)
			_, err := client.Boxes().List(context.Background())
			if err == nil {
				t.Fatal("expected the hop's failure")
			}
			if hooks.operationErrs == 0 {
				t.Fatal("the operation-end hook should have heard the failure")
			}
			if !supplied && (len(hooks.urls) != 2 || hooks.urls[0] != server.URL+"/boxes.json" || hooks.urls[1] != server.URL) {
				t.Errorf("the hooks should hear the API request whole and the hop as its origin, got %v", hooks.urls)
			}
			assertNoneContain(t, "error", errorTexts(err), "SECRETVALUE", "SIGPATH")
			assertNoneContain(t, "hooks", hooks.texts, "SECRETVALUE", "SIGPATH")
		})
	}
}

// directUploadServer answers the reservation with storageURL as the upload target.
func directUploadServer(t *testing.T, storageURL string) *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"signed_id":"signed-123","attachable_sgid":"sgid-456",
			"direct_upload":{"url":"` + storageURL + `","headers":{"Content-Type":"text/plain"}}}`))
	}))
	t.Cleanup(server.Close)
	return server
}

// TestAStorageRefusalCarriesItsStatusAlone: a storage service answers a refusal with a
// document of its own, and one that echoes the signature it refused would carry it into
// the error's message or hint. A storage failure carries its status alone.
func TestAStorageRefusalCarriesItsStatusAlone(t *testing.T) {
	refusals := map[string]struct {
		status int
		body   string
	}{
		"OAuth-shaped 403": {http.StatusForbidden, `{"error":"denied","error_description":"signature SECRETVALUE does not match"}`},
		"validation 422":   {http.StatusUnprocessableEntity, `{"errors":["signature SECRETVALUE expired"]}`},
		"message 400":      {http.StatusBadRequest, `{"message":"signature SECRETVALUE expired"}`},
	}
	for name, refusal := range refusals {
		t.Run("upload/"+name, func(t *testing.T) {
			storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(refusal.status)
				_, _ = w.Write([]byte(refusal.body))
			}))
			t.Cleanup(storage.Close)
			api := directUploadServer(t, storage.URL+"/blob/SIGPATH?sig=SECRETVALUE")
			hooks := &leakHooks{}
			client := NewClient(&Config{BaseURL: api.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0), WithHooks(hooks))

			_, err := client.Attachments().Upload(context.Background(), "note.txt", "text/plain", strings.NewReader("contents"))
			sdkErr := AsError(err)
			if sdkErr == nil || sdkErr.HTTPStatus != refusal.status {
				t.Fatalf("expected the storage status %d, got %v", refusal.status, err)
			}
			assertNoneContain(t, "error", errorTexts(err), "SECRETVALUE", "SIGPATH")
			assertNoneContain(t, "hooks", hooks.texts, "SECRETVALUE", "SIGPATH")
		})
		t.Run("generated hop/"+name, func(t *testing.T) {
			storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(refusal.status)
				_, _ = w.Write([]byte(refusal.body))
			}))
			t.Cleanup(storage.Close)
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, storage.URL+"/blob/SIGPATH?sig=SECRETVALUE", http.StatusFound)
			}))
			t.Cleanup(api.Close)
			hooks := &leakHooks{}
			client := NewClient(&Config{BaseURL: api.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0), WithHooks(hooks))

			_, err := client.Boxes().List(context.Background())
			sdkErr := AsError(err)
			if sdkErr == nil || sdkErr.HTTPStatus != refusal.status {
				t.Fatalf("expected the hop's status %d, got %v", refusal.status, err)
			}
			if hooks.operationErrs == 0 {
				t.Fatal("the operation-end hook should have heard the failure")
			}
			assertNoneContain(t, "error", errorTexts(err), "SECRETVALUE", "SIGPATH")
			assertNoneContain(t, "hooks", hooks.texts, "SECRETVALUE", "SIGPATH")
		})
	}

	t.Run("generated hop/retried 503", func(t *testing.T) {
		storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"busy","error_description":"signature SECRETVALUE, try later"}`))
		}))
		t.Cleanup(storage.Close)
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, storage.URL+"/blob/SIGPATH?sig=SECRETVALUE", http.StatusFound)
		}))
		t.Cleanup(api.Close)
		hooks := &leakHooks{}
		client := NewClient(&Config{BaseURL: api.URL}, &StaticTokenProvider{Token: "test-token"},
			WithMaxRetries(1), WithBaseDelay(time.Millisecond), WithMaxJitter(time.Millisecond), WithHooks(hooks))

		_, err := client.Boxes().List(context.Background())
		sdkErr := AsError(err)
		if sdkErr == nil || sdkErr.HTTPStatus != http.StatusServiceUnavailable {
			t.Fatalf("expected the hop's 503, got %v", err)
		}
		if hooks.retries == 0 || hooks.operationErrs == 0 {
			t.Fatalf("expected a retry and an operation-end error, got %d retries, %d operation errors", hooks.retries, hooks.operationErrs)
		}
		assertNoneContain(t, "error", errorTexts(err), "SECRETVALUE", "SIGPATH")
		assertNoneContain(t, "hooks", hooks.texts, "SECRETVALUE", "SIGPATH")
	})
}

// TestAnOversizedHopAnswerNamesNoSignedPath: the body cap's refusal names the request it
// cut off, and on a hop or a storage request that is a signed path.
func TestAnOversizedHopAnswerNamesNoSignedPath(t *testing.T) {
	oversized := strings.Repeat("x", 256)
	answers := map[string]http.HandlerFunc{
		"declared": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`["` + oversized + `"]`))
		},
		"streamed": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`["`))
			w.(http.Flusher).Flush()
			_, _ = w.Write([]byte(oversized + `"]`))
		},
	}
	for name, answer := range answers {
		t.Run("generated hop/"+name, func(t *testing.T) {
			storage := httptest.NewServer(answer)
			t.Cleanup(storage.Close)
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, storage.URL+"/blob/SIGPATH?sig=SECRETVALUE", http.StatusFound)
			}))
			t.Cleanup(api.Close)
			hooks := &leakHooks{}
			client := NewClient(&Config{BaseURL: api.URL}, &StaticTokenProvider{Token: "test-token"},
				WithMaxRetries(0), WithMaxResponseBodyBytes(64), WithHooks(hooks))

			_, err := client.Boxes().List(context.Background())
			if !errors.Is(err, ErrResponseTooLarge) {
				t.Fatalf("expected ErrResponseTooLarge, got %v", err)
			}
			assertNoneContain(t, "error", errorTexts(err), "SECRETVALUE", "SIGPATH")
			assertNoneContain(t, "hooks", hooks.texts, "SECRETVALUE", "SIGPATH")
		})
		t.Run("upload/"+name, func(t *testing.T) {
			storage := httptest.NewServer(answer)
			t.Cleanup(storage.Close)
			api := directUploadServer(t, storage.URL+"/blob/SIGPATH?sig=SECRETVALUE")
			hooks := &leakHooks{}
			client := NewClient(&Config{BaseURL: api.URL}, &StaticTokenProvider{Token: "test-token"},
				WithMaxRetries(0), WithMaxResponseBodyBytes(200), WithHooks(hooks))

			_, err := client.Attachments().Upload(context.Background(), "note.txt", "text/plain", strings.NewReader("contents"))
			if !errors.Is(err, ErrResponseTooLarge) {
				t.Fatalf("expected ErrResponseTooLarge, got %v", err)
			}
			assertNoneContain(t, "error", errorTexts(err), "SECRETVALUE", "SIGPATH")
			assertNoneContain(t, "hooks", hooks.texts, "SECRETVALUE", "SIGPATH")
		})
	}
}

// TestABlobHopsRefusalCarriesItsStatusAlone: GetBlob, DownloadBlob and a raw read of a
// caller's absolute URL go through the hand-written request path, which reads HEY's own
// refusals for their reasons: a storage service's is a document of its own, and carries
// its status alone.
func TestABlobHopsRefusalCarriesItsStatusAlone(t *testing.T) {
	refusals := map[string]struct {
		status int
		body   string
	}{
		"validation 422": {http.StatusUnprocessableEntity, `{"errors":["signature SECRETVALUE expired"]}`},
		"message 400":    {http.StatusBadRequest, `{"message":"signature SECRETVALUE expired"}`},
		"error 409":      {http.StatusConflict, `{"error":"signature SECRETVALUE expired"}`},
	}
	for name, refusal := range refusals {
		storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(refusal.status)
			_, _ = w.Write([]byte(refusal.body))
		}))
		t.Cleanup(storage.Close)
		signed := storage.URL + "/blob/SIGPATH?sig=SECRETVALUE"
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, signed, http.StatusFound)
		}))
		t.Cleanup(api.Close)
		reads := map[string]func(*Client) error{
			"GetBlob": func(c *Client) error {
				_, err := c.GetBlob(context.Background(), "/rails/blobs/abc")
				return err
			},
			"DownloadBlob": func(c *Client) error {
				_, _, err := c.DownloadBlob(context.Background(), "/rails/blobs/abc", io.Discard)
				return err
			},
			"Get of an absolute URL": func(c *Client) error {
				_, err := c.Get(context.Background(), api.URL+"/rails/blobs/abc")
				return err
			},
		}
		for read, run := range reads {
			t.Run(read+"/"+name, func(t *testing.T) {
				hooks := &leakHooks{}
				client := NewClient(&Config{BaseURL: api.URL}, &StaticTokenProvider{Token: "test-token"}, WithMaxRetries(0), WithHooks(hooks))
				err := run(client)
				sdkErr := AsError(err)
				if sdkErr == nil || sdkErr.HTTPStatus != refusal.status {
					t.Fatalf("expected the storage status %d, got %v", refusal.status, err)
				}
				assertNoneContain(t, "error", errorTexts(err), "SECRETVALUE", "SIGPATH")
				assertNoneContain(t, "hooks", hooks.texts, "SECRETVALUE", "SIGPATH")
			})
		}
	}
}

// TestAStatusErrorNamesNoReasonPhrase: an HTTP/1.1 reason phrase is whatever text the
// answering server or a proxy chose, so a status error names the status by its number and
// its standard text alone.
func TestAStatusErrorNamesNoReasonPhrase(t *testing.T) {
	resp := &http.Response{StatusCode: http.StatusServiceUnavailable, Status: "503 signature SECRETVALUE",
		Header: http.Header{}, Body: http.NoBody}
	err := CheckResponse(resp)
	if sdkErr := AsError(err); sdkErr == nil || sdkErr.HTTPStatus != http.StatusServiceUnavailable || !sdkErr.Retryable {
		t.Fatalf("expected a retryable 503, got %v", err)
	}
	assertNoneContain(t, "error", errorTexts(err), "SECRETVALUE")
}

// TestPaginationErrorsNameNoSignedURL: a page reached through a hop has the hop's URL as
// its request URL, and a Link the SDK refuses to follow is the server's text: neither is
// rendered whole.
func TestPaginationErrorsNameNoSignedURL(t *testing.T) {
	client := NewClient(&Config{BaseURL: "https://app.hey.com"}, &StaticTokenProvider{Token: "test-token"})
	signed, err := url.Parse("https://storage.example.com/blob/SIGPATH?sig=SECRETVALUE")
	if err != nil {
		t.Fatal(err)
	}
	links := map[string]string{
		"unresolvable": `<http://[::1/SIGPATH?sig=SECRETVALUE>; rel="next"`,
		"cross-origin": `<https://elsewhere.example.com/SIGPATH?sig=SECRETVALUE>; rel="next"`,
	}
	for name, link := range links {
		t.Run(name, func(t *testing.T) {
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Link": {link}},
				Request: &http.Request{URL: signed}}
			_, err := client.FollowPagination(context.Background(), resp, 1, 0)
			if err == nil {
				t.Fatal("expected the Link to be refused")
			}
			assertNoneContain(t, "error", errorTexts(err), "SECRETVALUE", "SIGPATH")
		})
	}
}
