package hey

import (
	"context"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// Default values for HTTP client configuration.
const (
	DefaultMaxRetries = 3
	DefaultBaseDelay  = 1 * time.Second
	DefaultMaxJitter  = 100 * time.Millisecond
	DefaultTimeout    = 30 * time.Second
	DefaultMaxPages   = 10000

	// DefaultMaxResponseBodyBytes is the most a JSON or HTML response may deliver, in
	// decompressed bytes: 16 MiB, which is a message with a very large HTML body several
	// times over, and small enough that a server answering one page with gigabytes is
	// refused long before it exhausts memory.
	DefaultMaxResponseBodyBytes int64 = 16 << 20
)

// HTTPOptions configures the HTTP client behavior.
type HTTPOptions struct {
	// Timeout is the request timeout (default: 30s). It bounds every API request whole.
	// A storage transfer — the attachment upload's PUT, a blob read — is bounded by phase
	// instead, never as a whole: see AttachmentsService.Upload and Client.DownloadBlob.
	Timeout time.Duration

	// MaxRetries is the most times any request is resent (default: 3). A modelled
	// operation is resent as many times as its own retry policy allows and no more; this
	// only lowers that. A GET on a path the caller wrote, which no policy covers, is
	// resent this many times.
	MaxRetries int

	// BaseDelay is the least the client waits before the first resend (default: 1s). A
	// modelled operation whose policy names a longer wait starts from that instead.
	BaseDelay time.Duration

	// MaxJitter is the maximum random jitter to add to delays (default: 100ms).
	MaxJitter time.Duration

	// MaxPages is the maximum pages to fetch in GetAll (default: 10000).
	MaxPages int

	// Transport is the HTTP transport to use. If nil, a default transport
	// with sensible connection pooling is created.
	Transport http.RoundTripper

	// MaxResponseBodyBytes is the most a JSON or HTML response body may deliver, in
	// decompressed bytes, before its read fails with an error wrapping ErrResponseTooLarge —
	// success and error responses alike; a refused error body still carries its status. 0
	// or a negative value means DefaultMaxResponseBodyBytes: the cap is always installed.
	// The transport applies it; a client built with WithHTTPClient keeps it only on Get and
	// GetHTML, which bound their own buffering at the same number, not on the service
	// methods.
	//
	// Blob (*/*) and CSV answers are not capped here: GetBlob and GetCSV buffer under the
	// 50 MiB MaxResponseBodyBytes constant instead, and only DownloadBlob streams without
	// a bound.
	MaxResponseBodyBytes int64
}

// DefaultHTTPOptions returns HTTPOptions with sensible defaults.
func DefaultHTTPOptions() HTTPOptions {
	return HTTPOptions{
		Timeout:              DefaultTimeout,
		MaxRetries:           DefaultMaxRetries,
		BaseDelay:            DefaultBaseDelay,
		MaxJitter:            DefaultMaxJitter,
		MaxPages:             DefaultMaxPages,
		MaxResponseBodyBytes: DefaultMaxResponseBodyBytes,
	}
}

// responseBodyLimit is the cap NewClient installs: the configured MaxResponseBodyBytes, or
// the default when that is 0 or negative. There is no opting out — a consumer that wants
// more raises the cap.
func (o HTTPOptions) responseBodyLimit() int64 {
	if o.MaxResponseBodyBytes <= 0 {
		return DefaultMaxResponseBodyBytes
	}
	return o.MaxResponseBodyBytes
}

// WithTimeout sets the HTTP request timeout. It bounds every API request whole; a storage
// transfer (the attachment upload's PUT, a blob read) is bounded by phase instead, so a
// large file on a slow link still goes. A blob read's request to HEY keeps this timeout
// until HEY answers.
func WithTimeout(d time.Duration) ClientOption {
	return func(c *Client) {
		c.httpOpts.Timeout = d
	}
}

// WithMaxRetries caps the resends of any request. Every modelled operation carries its
// own retry policy from the API contract — how many sends it gets in all, which statuses
// earn another, and the wait before the first resend — and the client's settings only
// ever make that gentler: an operation is sent at most n+1 times, or as many times as its
// policy allows when that is fewer, and never more than its policy allows; the one resend
// after a 401 that a credential refresh answered is granted on top when those sends are
// already spent. The policy holds on the first request and on every page read after it,
// through the service methods' page parameters and FollowPagination. A GET on a path the caller wrote
// (Get, GetAll) has no policy to bring and is resent n times on the SDK's own list of
// transient failures.
func WithMaxRetries(n int) ClientOption {
	return func(c *Client) {
		c.httpOpts.MaxRetries = n
	}
}

// WithBaseDelay sets the least the client waits before the first resend. A modelled
// operation whose policy names a longer wait starts from that instead; each wait after the
// first is longer by the backoff multiplier.
func WithBaseDelay(d time.Duration) ClientOption {
	return func(c *Client) {
		c.httpOpts.BaseDelay = d
	}
}

// WithMaxJitter sets the maximum random jitter to add to delays.
func WithMaxJitter(d time.Duration) ClientOption {
	return func(c *Client) {
		c.httpOpts.MaxJitter = d
	}
}

// WithMaxPages sets the maximum pages to fetch in GetAll.
func WithMaxPages(n int) ClientOption {
	return func(c *Client) {
		c.httpOpts.MaxPages = n
	}
}

// WithTransport sets a custom HTTP transport. The SDK still wraps it with its own
// response body cap, logging and hooks; WithHTTPClient is the option that replaces all of
// that. It never carries a hop off the origin a request started on, since a transport that
// adds credentials of its own would add them beneath the SDK's strip: such an API redirect
// is refused, the 3xx the answer, and the storage hops of a blob download and an
// attachment upload, and any hop off the origin of an absolute URL the caller names, go
// out without credentials on a transport the SDK builds.
func WithTransport(t http.RoundTripper) ClientOption {
	return func(c *Client) {
		c.httpOpts.Transport = t
	}
}

// WithMaxResponseBodyBytes sets the most a JSON or HTML response body may deliver, in
// decompressed bytes, before its read fails with an error wrapping ErrResponseTooLarge. 0
// or a negative value restores DefaultMaxResponseBodyBytes; the cap cannot be removed.
func WithMaxResponseBodyBytes(n int64) ClientOption {
	return func(c *Client) {
		c.httpOpts.MaxResponseBodyBytes = n
	}
}

// retryableError wraps an error with retry metadata.
type retryableError struct {
	err        error
	retryAfter time.Duration
}

func (r *retryableError) Error() string {
	return r.err.Error()
}

func (r *retryableError) Unwrap() error {
	return r.err
}

// newDefaultTransport creates an HTTP transport with sensible defaults.
// It clones http.DefaultTransport to keep its proxy, HTTP/2, dial and TLS settings; a
// program that replaced http.DefaultTransport with a RoundTripper of its own gets
// net/http's stock settings instead of a panic.
func newDefaultTransport() http.RoundTripper {
	var t *http.Transport
	if stock, ok := http.DefaultTransport.(*http.Transport); ok && stock != nil {
		t = stock.Clone()
	} else {
		t = &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			ForceAttemptHTTP2:     true,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		}
	}
	t.MaxIdleConns = 100
	t.MaxIdleConnsPerHost = 10
	t.IdleConnTimeout = 90 * time.Second
	return t
}

// contextWithAttempt adds the request attempt number to the context. The generated client
// owns the key, since its retry loop marks its own sends and the transport underneath
// both clients reads the one mark.
func contextWithAttempt(ctx context.Context, attempt int) context.Context {
	return generated.ContextWithAttempt(ctx, attempt)
}

// attemptFromContext extracts the attempt number from context (defaults to 1).
func attemptFromContext(ctx context.Context) int {
	return generated.AttemptFromContext(ctx)
}

// projectedRequestKey is the context key marking a request whose URL, on some hop, is
// the credential: the attachment upload's PUT to the signed storage URL, and a blob
// download, which HEY answers with a redirect to a signed storage URL that net/http
// follows on the same context. The hooks see every hop of such a request projected to
// its origin — a storage service can sign the query or the path. An API request's URL
// carries no credential (the token is in the Authorization header), so the hooks see
// it whole.
type projectedRequestKey struct{}

// markProjectedRequest marks ctx as belonging to a request the hooks see projected.
func markProjectedRequest(ctx context.Context) context.Context {
	return context.WithValue(ctx, projectedRequestKey{}, true)
}

// isProjectedRequest reports whether ctx carries the projection marker.
func isProjectedRequest(ctx context.Context) bool {
	v, _ := ctx.Value(projectedRequestKey{}).(bool)
	return v
}

// redirectState is what one send records for its answer to be read in its light: what
// the strategy signed it under, and what the redirect policy saw of the chain. net/http
// builds every hop on the context of the request it was handed, so the state travels with
// the chain and outlives it.
type redirectState struct {
	// signedUnder is the generation of the credentials the strategy signed the request
	// with, so a 401 can tell whether they have since been refreshed, are being
	// refreshed, or were already refreshed without success.
	signedUnder generation
	// signedWith is the credential the request went out with, when the strategy names
	// one — the SDK's own bearer strategy does — so a refresh can tell a token the
	// provider has already replaced from one it must renew. Empty for any other strategy.
	signedWith string
	// credentialHeaders names every header the auth strategy set on the request, whatever
	// it called them: what a hop that leaves the origin goes out without.
	credentialHeaders []string
	// followed is set once a redirect was taken: the answer is then for a URL other than
	// the one asked for, so the cache entry of the one asked for neither serves it nor
	// keeps it.
	followed bool
	// unauthenticated is set once a hop left the origin and lost its credentials, and
	// stays set for the rest of the chain: a 401 from there rejected none of HEY's.
	unauthenticated bool
}

type redirectStateKey struct{}

// contextWithRedirectState gives ctx a fresh redirect state and hands it back for the
// caller to read once the chain has been answered.
func contextWithRedirectState(ctx context.Context) (context.Context, *redirectState) {
	state := &redirectState{}
	return context.WithValue(ctx, redirectStateKey{}, state), state
}

// withRedirectState is ctx as the generated client derives each attempt's context: with a
// fresh redirect state for the redirect policy to fill and refreshCredentials to read.
func withRedirectState(ctx context.Context) context.Context {
	ctx, _ = contextWithRedirectState(ctx)
	return ctx
}

// redirectStateFromContext is the state a send registered, or nil for a request sent
// without one.
func redirectStateFromContext(ctx context.Context) *redirectState {
	state, _ := ctx.Value(redirectStateKey{}).(*redirectState)
	return state
}

// redirectStateOfHop is the state a hop already sent was given, or nil when it was given
// none.
func redirectStateOfHop(hop *http.Request) *redirectState {
	return redirectStateFromContext(hop.Context())
}

// noteCredentialHeaders records on the request's redirect state every header the auth
// strategy set or changed, given the headers as they were before it ran: whatever the
// strategy called it, that header is a credential, and a hop off the origin goes out
// without it. The state is read from the request rather than an editor's context because
// the generated client edits each attempt on the operation's context while the state is
// the attempt's own.
func noteCredentialHeaders(req *http.Request, before http.Header) {
	state := redirectStateFromContext(req.Context())
	if state == nil {
		return
	}
	for name, values := range req.Header {
		if !slices.Equal(before.Values(name), values) {
			state.credentialHeaders = append(state.credentialHeaders, name)
		}
	}
}

// noteSigning records on the request's state the generation of the credentials the
// strategy signed it with, and the credential itself when the strategy names one, read
// from the request as noteCredentialHeaders reads it. A send without a state records
// nothing, and its 401 is read as one signed now.
func noteSigning(req *http.Request, signedUnder generation, signedWith string) {
	if state := redirectStateFromContext(req.Context()); state != nil {
		state.signedUnder = signedUnder
		state.signedWith = signedWith
	}
}

// credentialStrippingTransport holds HEY's credentials back from a hop the redirect
// policy marked as off the origin, at the last point before the wire. The policy's own
// deletions are not the end of it: net/http adds a Jar's cookies to a hop after
// CheckRedirect has run, and a jar scopes cookies by host alone, so a hop to another port
// of the same host — another origin — would carry them. Every client gets one, outermost,
// on the request as net/http hands it over and before anything beneath can replace the
// context the redirect state is read from.
//
// offOrigin, when set, is the transport such a chain goes on instead of inner: inner is
// then a transport of the caller's, which may add a credential of its own to whatever it
// sends (an oauth2.Transport sets Authorization on every request), beneath this strip and
// out of its reach. The SDK builds offOrigin, so nothing it sends carries more than the
// strip left.
//
// storage, when set, is the transport a storage transfer's chain (the attachment upload's
// PUT, a blob read's hop to storage: markStorageTransfer) goes on off the origin instead,
// with the storage hops' connect and TLS bounds; every other chain keeps inner or offOrigin.
type credentialStrippingTransport struct {
	inner     http.RoundTripper
	offOrigin http.RoundTripper
	storage   http.RoundTripper
}

// RoundTrip sends the request as it is unless the chain it belongs to has left the origin,
// in which case it sends a copy without the cookies, the Authorization and every header
// the strategy set: the request handed in is the caller's to keep as it was.
func (t *credentialStrippingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	state := redirectStateFromContext(req.Context())
	if state == nil || !state.unauthenticated {
		return t.inner.RoundTrip(req)
	}
	stripped := req.Clone(req.Context())
	stripped.Header.Del("Cookie")
	stripped.Header.Del("Authorization")
	stripped.Header.Del("Referer")
	for _, name := range state.credentialHeaders {
		stripped.Header.Del(name)
	}
	next := t.inner
	if t.offOrigin != nil {
		next = t.offOrigin
	}
	if t.storage != nil && isStorageTransfer(req.Context()) {
		next = t.storage
	}
	resp, err := next.RoundTrip(stripped)
	if resp != nil {
		// net/http hands this answer's cookies to the client's Jar once the transport
		// returns. The jar scopes a cookie by host, not port, so storage on another port
		// of HEY's host could set one HEY's next request sends: a hop off the origin
		// takes nothing from it, as it carries nothing to it.
		resp.Header.Del("Set-Cookie")
	}
	return resp, err
}

// displayURL is url as the hooks and the SDK's own error text show it: whole on an
// API request, its origin alone on a request the transport projects.
func displayURL(ctx context.Context, url string) string {
	if isProjectedRequest(ctx) {
		return projectURL(url, false)
	}
	return url
}

// loggingTransport wraps an http.RoundTripper to log requests and responses,
// and calls observability hooks for all HTTP requests.
type loggingTransport struct {
	inner  http.RoundTripper
	client *Client
}

// RoundTrip implements http.RoundTripper with logging and hooks.
func (t *loggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// A hop net/http followed — HEY handing a read to a storage host — is heard as its
	// origin too, and its failure as its classification alone: a storage service signs
	// the query or the path, on its own host or the API's, and a request's whole URL is
	// only safe to show when it is one the SDK built for the API.
	marked := isProjectedRequest(req.Context())
	projected := marked || isHop(req) || !trustedURL(req.URL.String(), t.client.cfg.BaseURL)
	displayURL := req.URL.String()
	if projected {
		displayURL = projectURL(displayURL, false)
	}
	info := RequestInfo{
		Method:  req.Method,
		URL:     displayURL,
		Attempt: attemptFromContext(req.Context()),
	}
	hookCtx := t.client.hooks.OnRequestStart(req.Context(), info)
	if marked {
		// A hook may hand back a context of its own; the redirect net/http derives
		// from this request must still carry the mark.
		hookCtx = markProjectedRequest(hookCtx)
	}
	startTime := time.Now()

	// The chain beneath goes on the hook's context, still bound to a storage hop's
	// watchdog when the hook replaced the one the watchdog set.
	req = req.WithContext(keepHop(req.Context(), hookCtx))

	var result RequestResult
	defer func() {
		result.Duration = time.Since(startTime)
		t.client.hooks.OnRequestEnd(hookCtx, info, result)
	}()

	if t.client.logger != nil {
		t.client.logger.Debug("http request", "method", req.Method)
	}

	resp, err := t.inner.RoundTrip(req)

	if err != nil {
		result.Error = err
		if projected {
			// A custom transport's failure is text this package cannot vouch for —
			// a *url.Error of its own, or a message interpolating the URL — so the
			// hooks get its classification alone.
			result.Error, _ = classifyFailure(err)
		}
	} else {
		result.StatusCode = resp.StatusCode
		if resp.StatusCode == 429 || resp.StatusCode == 503 {
			result.RetryAfter = parseRetryAfter(resp.Header.Get("Retry-After"))
		}
		if t.client.logger != nil {
			t.client.logger.Debug("http response",
				"status", resp.StatusCode)
		}
	}

	return resp, err
}
