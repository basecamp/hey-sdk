package hey

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// DefaultUserAgent is the default User-Agent header value.
const DefaultUserAgent = "hey-sdk-go/" + Version + " (api:" + APIVersion + ")"

type clientShared struct {
	tokenProvider  TokenProvider
	authStrategy   AuthStrategy
	rootHTTPClient *http.Client
	cfg            *Config
	cache          *Cache
	userAgent      string
	logger         *slog.Logger
	httpOpts       HTTPOptions
	hooks          Hooks
	// refresh coordinates the credential refreshes the clients' 401s ask for: one per
	// set of credentials, shared by every client derived from the root, as the
	// credentials are.
	refresh credentialRefresh
	// defaultSenderChanges counts the UpdateDefaultSender calls that succeeded through any
	// client sharing these credentials; a default sender cached under an earlier count is
	// stale.
	defaultSenderChanges atomic.Uint64
	// storageStall, when positive, replaces storageStallTimeout for the storage hops;
	// unexported, a test seam, so tests needn't wait two minutes.
	storageStall time.Duration
	// storageConnect, when positive, replaces storageConnectBudget for the storage hops;
	// unexported, a test seam, so tests needn't wait forty seconds.
	storageConnect time.Duration
	// jar holds the read-your-writes tokens the clients' writes earned, and idempotency
	// what the API origin has said about Idempotency-Key: one identity on one origin,
	// shared by every client derived from the root (docs/write-consistency.md).
	jar         *FreshAfterJar
	idempotency idempotencySupport
}

// Client is an HTTP client for the HEY API. A root client represents the
// authenticated identity and presents mail from All Accounts. ForAccount
// derives an immutable client that presents mail for one linked account.
//
// Client is safe for concurrent use after construction.
type Client struct {
	*clientShared
	httpClient *http.Client
	accountID  int64

	// Generated client for this account scope
	genOnce sync.Once
	gen     *generated.ClientWithResponses

	// Cached default sender ID (lazy-initialized, retries on error)
	senderMu   sync.Mutex
	senderID   int64
	senderDone bool
	senderAt   uint64

	// Cached user ID for the selected account (lazy-initialized, retries on error)
	accountUserMu   sync.Mutex
	accountUserID   int64
	accountUserDone bool

	// Cached box IDs by kind (imbox, feedbox, ...), lazy-initialized from ListBoxes
	boxMu     sync.Mutex
	boxByKind map[string]int64

	// Services (lazy-initialized, protected by mu)
	mu              sync.Mutex
	identity        *IdentityService
	boxes           *BoxesService
	postings        *PostingsService
	topics          *TopicsService
	messages        *MessagesService
	attachments     *AttachmentsService
	entries         *EntriesService
	bulkReplies     *BulkRepliesService
	contacts        *ContactsService
	clearances      *ClearancesService
	calendars       *CalendarsService
	calendarPeriods *CalendarPeriodsService
	calendarTodos   *CalendarTodosService
	calendarEvents  *CalendarEventsService
	habits          *HabitsService
	timeTracks      *TimeTracksService
	journal         *JournalService
	search          *SearchService
	designations    *DesignationsService
	extenzions      *ExtenzionsService
	folders         *FoldersService
	accounts        *AccountsService
	collections     *CollectionsService
	stickies        *StickiesService
	clips           *ClipsService
	snippets        *SnippetsService
	workflows       *WorkflowsService
	publications    *PublicationsService
	world           *WorldService
	oauth           *OAuthService
	devices         *DevicesService
}

// Response wraps an API response.
type Response struct {
	Data       json.RawMessage
	StatusCode int
	Headers    http.Header
	FromCache  bool
	// BodyErr is set when HEY answered a POST, PUT, PATCH or DELETE with a success
	// status but its body could not be read in full: the connection broke mid-body, or
	// the body ran past the response body limit. The request took effect, so the call
	// reports it as the success it was, with Data nil and the read failure here as a
	// *BodyReadError. Treating it as a failed send would make the caller send it again.
	// A GET whose body cannot be read is still an error, because a GET changes nothing
	// and can simply be repeated. A read the caller's own context ends is an error too.
	BodyErr error
}

// FormResponse wraps a response from a form-encoded request that returns a redirect.
type FormResponse struct {
	// Location is the URL from the Location header of the redirect response.
	Location string
	// StatusCode is the HTTP status code (typically 302 or 303).
	StatusCode int
	// Body is the response body, which a redirect leaves empty. Endpoints reached with a
	// .json path answer the created resource here instead of redirecting. It is a string
	// rather than a byte slice so a FormResponse stays comparable.
	Body string
	// RequestID is the X-Request-Id HEY sent with the answer, for an error that refuses it.
	RequestID string
	// BodyErr is set, as on Response, when a 2xx answer's body could not be read in full.
	// The request took effect and Body is empty. It is always a *BodyReadError, a pointer,
	// so a FormResponse stays comparable.
	BodyErr error
}

// BodyReadError is a Response's or FormResponse's BodyErr: HEY answered a mutation with a
// success status, and its body was then lost mid-stream or refused past the size limit.
// Err is the read failure, so errors.Is finds ErrResponseTooLarge or the network error
// beneath it.
type BodyReadError struct {
	StatusCode int
	Err        error
}

func (e *BodyReadError) Error() string {
	return fmt.Sprintf("HTTP %d answer could not be read: %v", e.StatusCode, e.Err)
}

func (e *BodyReadError) Unwrap() error { return e.Err }

// UnmarshalData unmarshals the response data into the given value. A response whose
// body could not be read (BodyErr) answers that error rather than a decode failure.
func (r *Response) UnmarshalData(v any) error {
	if r.BodyErr != nil {
		return r.BodyErr
	}
	return json.Unmarshal(r.Data, v)
}

// unreadSuccess decides what a 2xx answer whose body failed to read becomes. A mutation
// has taken effect by now, so it becomes a *BodyReadError for the response to carry, and
// a warning in the log; the request is not failed, since a caller told it failed would
// send it again. A GET's read failure, and one the caller's own context ended, stays the
// error it was: nothing returns to a GET's caller that it couldn't fetch again, and a
// cancelled send must not be reported as delivered.
func (c *Client) unreadSuccess(ctx context.Context, method string, status int, err error) *BodyReadError {
	mutation := method != http.MethodGet && method != http.MethodHead
	if !mutation || isCallerCancellation(ctx) {
		return nil
	}
	c.logger.Warn("success answer could not be read; the request took effect",
		"method", method, "status", status, "reason", unreadReason(err))
	// The write took effect, so the failure is not one to send it again over.
	if sdkErr, ok := err.(*Error); ok && sdkErr.Retryable {
		settled := *sdkErr
		settled.Retryable = false
		err = &settled
	}
	return &BodyReadError{StatusCode: status, Err: err}
}

// isCallerCancellation reports whether the caller's own context has ended.
func isCallerCancellation(ctx context.Context) bool {
	return ctx.Err() != nil
}

// unreadReason names why a body went unread, for the log, which never carries the error's
// text: a transport error can quote the URL.
func unreadReason(err error) string {
	if errors.Is(err, ErrResponseTooLarge) {
		return "too_large"
	}
	return CodeNetwork
}

// ClientOption configures a Client.
type ClientOption func(*Client)

// WithHTTPClient sets a custom HTTP client. It replaces the one NewClient would build, so
// none of what that one carries — the request timeout, the response body cap, logging and
// hooks — applies to it. Its redirect policy is kept and decides each hop first; a hop it
// accepts then gets the cleanup every client's hops get: a hop off the origin goes out
// without the credentials, and no hop carries the validator of the URL asked for. Its
// transport is kept too, beneath the one that holds the credentials back from such a hop
// at the wire, past anything a Jar adds. That transport never carries a hop off the origin a
// request started on: such an API redirect is refused, the 3xx the answer, and the storage
// hops of a blob download and an attachment upload, and any hop off the origin of an
// absolute URL the caller names, go out on a transport the SDK builds. WithTransport keeps all of what the built client carries and swaps only the
// transport underneath.
func WithHTTPClient(c *http.Client) ClientOption {
	return func(client *Client) {
		client.httpClient = c
	}
}

// WithUserAgent sets the User-Agent header.
func WithUserAgent(ua string) ClientOption {
	return func(client *Client) {
		client.userAgent = ua
	}
}

// WithLogger sets a custom slog logger for debug output.
func WithLogger(l *slog.Logger) ClientOption {
	return func(client *Client) {
		if l != nil {
			client.logger = l
		}
	}
}

// WithCache sets a custom cache.
func WithCache(cache *Cache) ClientOption {
	return func(client *Client) {
		client.cache = cache
	}
}

// WithAuthStrategy sets a custom authentication strategy.
func WithAuthStrategy(strategy AuthStrategy) ClientOption {
	return func(client *Client) {
		client.authStrategy = strategy
	}
}

// NewClient creates a new API client.
func NewClient(cfg *Config, tokenProvider TokenProvider, opts ...ClientOption) *Client {
	cfgCopy := *cfg
	c := &Client{clientShared: &clientShared{
		tokenProvider: tokenProvider,
		cfg:           &cfgCopy,
		userAgent:     DefaultUserAgent,
		logger:        slog.New(discardHandler{}),
		hooks:         NoopHooks{},
		httpOpts:      DefaultHTTPOptions(),
		jar:           newFreshAfterJar(),
	}}

	for _, opt := range opts {
		opt(c)
	}

	if c.authStrategy == nil {
		// Nothing to sign with is a forgotten token, caught here rather than at the first
		// send; a client meant to hold no credentials says so with NoCredentials.
		if c.tokenProvider == nil {
			panic("hey: a client needs a token provider or an auth strategy; " +
				"WithAuthStrategy(NoCredentials{}) builds one that sends only the operations HEY takes unsigned")
		}
		c.authStrategy = &BearerAuth{TokenProvider: c.tokenProvider}
	}

	if c.httpClient != nil {
		// The caller's client is used as given but for its redirect policy, which still
		// decides each hop and is followed by the SDK's own cleanup of the hops it
		// accepts, and for its transport, which the credential strip wraps. The copy
		// keeps the caller's client as it was, since the same one may be in use elsewhere.
		//
		// A transport of the caller's may add a credential to whatever it sends, as
		// oauth2.Transport does, beneath the strip and out of its reach. So a chain that
		// leaves the origin never goes through it: an API request's hop off the origin is
		// refused, and the storage hops (a blob download's signed URL, the attachment
		// upload's PUT) go on a transport the SDK builds.
		supplied := *c.httpClient
		callerTransport := c.httpClient.Transport != nil
		supplied.CheckRedirect = redirectPolicy(c.httpClient.CheckRedirect, callerTransport)
		strip := &credentialStrippingTransport{inner: c.httpClient.Transport}
		if !callerTransport {
			strip.inner = http.DefaultTransport
		}
		// A hop off the origin goes on a transport the SDK builds even with no transport
		// set: the client's default is http.DefaultTransport, which a process may have
		// replaced with one that adds a credential of its own. A storage transfer's hop
		// goes on the storage transport; any other on the default one.
		strip.offOrigin = newDefaultTransport()
		strip.storage = newStorageTransport()
		supplied.Transport = &consistencyTransport{inner: strip, shared: c.clientShared}
		c.httpClient = &supplied
	} else {
		callerTransport := c.httpOpts.Transport != nil

		// The cap sits inside the logging transport, so logging and hooks see every round
		// trip, and outside the transport that negotiated the encoding, so it counts the
		// decompressed bytes a parser would buffer. The credential strip sits outside them
		// all, on the request as net/http hands it over: a hook may give the chain beneath
		// a context of its own, and the redirect state the strip reads must not be lost
		// with the one it replaced.
		layered := func(base http.RoundTripper) http.RoundTripper {
			base = &bodyLimitTransport{inner: base, limit: c.httpOpts.responseBodyLimit(), apiOrigin: c.cfg.BaseURL}
			return &loggingTransport{inner: base, client: c}
		}
		// A storage transfer's hop off the origin goes on the SDK's storage transport, under
		// the same cap, logging and hooks; any other keeps the transport it went on before.
		strip := &credentialStrippingTransport{storage: layered(newStorageTransport())}
		if callerTransport {
			// WithTransport's transport carries API requests alone; a chain off the
			// origin goes on the SDK's own, under the same cap, logging and hooks.
			strip.inner = layered(c.httpOpts.Transport)
			strip.offOrigin = layered(newDefaultTransport())
		} else {
			strip.inner = layered(newDefaultTransport())
		}

		c.httpClient = &http.Client{
			Timeout:       c.httpOpts.Timeout,
			Transport:     &consistencyTransport{inner: strip, shared: c.clientShared},
			CheckRedirect: redirectPolicy(nil, callerTransport),
		}
	}

	// A base URL NewClient cannot use is a programming error here, as an option out of
	// range is; the panic's value is the *Error Config.Validate returns, a usage error, so
	// a caller taking the URL from a user checks it with Validate first.
	if err := c.cfg.Validate(); err != nil {
		panic(err)
	}
	if c.httpOpts.Timeout <= 0 {
		panic("hey: timeout must be positive")
	}
	if c.httpOpts.MaxRetries < 0 {
		panic("hey: max retries must be non-negative")
	}
	if c.httpOpts.MaxPages <= 0 {
		panic("hey: max pages must be positive")
	}

	if c.cache == nil && cfg.CacheEnabled {
		c.cache = NewCache(cfg.CacheDir)
	}

	c.rootHTTPClient = c.httpClient
	return c
}

// redirectPolicy is the CheckRedirect every client runs. The policy the caller set on a
// client of their own, or net/http's own limit when they set none, decides whether the
// hop is taken; the SDK's bookkeeping and cleanup then come last, so nothing the caller's
// policy put on the request outlives them. A hop never carries the validator of the URL
// asked for — the one pointed to has its own — and a hop off the origin goes out without
// the credentials the strategy set, as does every hop after it, whether or not it comes
// back. The strip is made again at the transport, since net/http adds a Jar's cookies to
// the hop only after this has run.
func redirectPolicy(next func(req *http.Request, via []*http.Request) error, callerTransport bool) func(req *http.Request, via []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		// An operation that follows no redirect takes the 3xx for its answer, whatever the
		// caller's policy would decide: its body carries secrets a 307 or 308 would carry
		// to the Location.
		if operationMetadataOf(req).NoRedirect || redirectIsAnswer(req.Context()) {
			return refuseHop(req)
		}
		// A write to HEY is never followed, on any origin: its 3xx is its answer, an
		// api_error carrying its status (basecamp-sdk SPEC §13 "Redirect Handling"). HEY
		// redirects a shared topic's trash to a confirmation page, and net/http would turn
		// a 301, 302 or 303 into a bodiless GET whose 200 reads as the write's answer though
		// nothing was written, or resend a 307 or 308's body wherever it points. via[0] is
		// the request as sent: req's method is already the rewritten one. Only a storage
		// transfer (the attachment upload's PUT to the URL HEY signed) keeps the hop policy
		// below: it is not a write to HEY. A caller's absolute URL, projected for the hooks
		// as storage is, is a write like any other. Its body goes unread, so the status
		// stands alone whatever came with it.
		if m := via[0].Method; m != http.MethodGet && m != http.MethodHead && !isStorageTransfer(req.Context()) {
			discardAnswer(req)
			return refuseHop(req)
		}
		// The SDK's own refusals come first, ahead of the caller's policy and the hop
		// limit, so a forbidden hop is always the 3xx answer, an api_error carrying its
		// status rather than an error naming the Location or one the retry loop resends.
		// Its body goes unread: nothing downstream can fail reading it.
		if len(via) > 0 && !hopAllowed(req, via, callerTransport) {
			discardAnswer(req)
			return refuseHop(req)
		}
		if next != nil {
			if err := next(req, via); err != nil {
				return err
			}
		} else if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		// A send without a state of its own — the attachment upload's PUT to storage — is
		// given one on its first hop, and every later hop takes over the hop before's:
		// net/http builds each hop on the first request's context, not the last hop's. It
		// goes onto the hop in place, since the hop is net/http's to send and the transport
		// reads the state there.
		state := redirectStateFromContext(req.Context())
		if state == nil && len(via) > 0 {
			state = redirectStateOfHop(via[len(via)-1])
		}
		if state == nil {
			state = &redirectState{}
		}
		if redirectStateFromContext(req.Context()) != state {
			*req = *req.WithContext(context.WithValue(req.Context(), redirectStateKey{}, state))
		}
		state.followed = true
		req.Header.Del("If-None-Match")
		// net/http sets Referer to the URL the hop came from, path and query whole; on a
		// storage chain that is a signed URL, which the next origin has no business seeing.
		req.Header.Del("Referer")
		if len(via) > 0 && !isSameOrigin(req.URL.String(), via[0].URL.String()) {
			state.unauthenticated = true
		}
		if state.unauthenticated {
			req.Header.Del("Authorization")
			for _, name := range state.credentialHeaders {
				req.Header.Del(name)
			}
		}
		return nil
	}
}

// hopAllowed reports whether the SDK follows a redirect to req, given the chain so far.
// It refuses a hop to a scheme other than http or https, a hop from https down to plain
// http on any hop of the chain (a 307 or 308 would resend the body in the clear), and a
// Location carrying userinfo on any origin, which net/http turns into Basic Authorization
// after this policy has run, out of the strip's reach and into what hooks and logs
// render. Under a transport of the caller's, which may add a credential the strip
// cannot see, an API request's hop off the origin is refused too; a storage hop (a
// request the hooks see projected, as a blob download is) is followed on the SDK's own
// transport instead (credentialStrippingTransport.offOrigin, or its storage transport for a
// storage transfer).
func hopAllowed(req *http.Request, via []*http.Request, callerTransport bool) bool {
	previous := via[len(via)-1].URL
	scheme := strings.ToLower(req.URL.Scheme)
	switch {
	case scheme != "https" && scheme != "http":
		return false
	case strings.EqualFold(previous.Scheme, "https") && scheme == "http":
		return false
	case req.URL.User != nil:
		return false
	case callerTransport && !isProjectedRequest(req.Context()) && !isSameOrigin(req.URL.String(), via[0].URL.String()):
		return false
	}
	return true
}

// refuseHop declines a hop, making its 3xx the answer. net/http has already reopened the
// body of a 307 or 308 for the hop, and returns without closing it when the hop is
// declined, so it is closed here: a file or a caller's stream would otherwise stay open.
// discardAnswer closes the body of the 3xx that led to req, the response net/http hands
// back once the hop is refused, and leaves it empty.
func discardAnswer(req *http.Request) {
	if req.Response != nil && req.Response.Body != nil {
		_ = req.Response.Body.Close()
		req.Response.Body = http.NoBody
		req.Response.ContentLength = 0
	}
}

func refuseHop(req *http.Request) error {
	if req.Body != nil && req.Body != http.NoBody {
		_ = req.Body.Close()
	}
	return http.ErrUseLastResponse
}

// refreshCredentials renews what the next request will authenticate with, and reports
// whether anything was able to. The strategy is asked before the token provider because a
// client given both is authenticated by the strategy, so the strategy is what holds the
// credentials a 401 was about. A 401 from a hop that carried no credentials rejected none
// of HEY's: there is nothing to refresh, and nothing a resend would change.
//
// The refresh is one per set of credentials, not one per request: every request signed
// with the same stale credentials shares the one refresh their 401s earn, whether it is
// the request that ran it, one that found it in flight and waited, or one whose 401
// arrived after it had ended. A refresh that could not renew them is shared the same way,
// so an outage at the token's issuer costs one call rather than one per request in
// flight; a request signed after that failure asks again, since its 401 is news. ctx is
// the request's, carrying the state it was signed under; a send made without one is
// taken as signed now.
func (c *Client) refreshCredentials(ctx context.Context) bool {
	renewed, _ := c.answer401(ctx)
	return renewed
}

// resendAfter401 is the generated client's refresher hook: it refreshes as
// refreshCredentials does, and answers whether to send the operation again. Only a read's
// redirect is followed (redirectPolicy), so a 401 is never a hop of a write that already
// went through, and a renewal always earns the resend.
func (c *Client) resendAfter401(ctx context.Context) bool {
	return c.refreshCredentials(ctx)
}

// answer401 is refreshCredentials with the reason a request got no answer: ctx.Err() when
// its context ended while it waited on the refresh its 401 joined. The hand-written send
// paths surface that error rather than an authentication failure, since the request was
// cut off, not refused; the refresh goes on for the requests still waiting. The generated
// client's refresher hook answers only whether to resend, so there the 401 is the answer.
func (c *Client) answer401(ctx context.Context) (bool, error) {
	state := redirectStateFromContext(ctx)
	if state != nil && state.unauthenticated {
		return false, nil
	}
	refresher, ok := c.refresher()
	if !ok {
		return false, nil
	}
	signedUnder := c.refresh.generation()
	var signedWith string
	if state != nil {
		signedUnder, signedWith = state.signedUnder, state.signedWith
	}
	return c.refresh.answer(ctx, signedUnder, c.renewal(refresher, signedWith), c.refreshTimeout())
}

// renewal is what the coordinated refresh runs for a request whose credential, when the
// SDK's own bearer strategy signed it, was rejected: it first asks the provider what it
// would sign with now, and a token other than the rejected one is a renewal the provider
// has already made — AuthManager renews an expiring token as it hands it out — so the
// refresher is not asked to renew it again. Only when the provider would still sign
// with the rejected token is the refresher asked. A provider that cannot hand over a
// token at all is the refresh failing — its own renewal failing, as often as not — so
// the refresh ends not renewed, shared like any other failure, and the refresher is not
// asked on top. A request signed by any other strategy names no credential, and its
// refresh asks the refresher directly.
func (c *Client) renewal(refresher TokenRefresher, rejected string) func(context.Context) bool {
	return func(ctx context.Context) bool {
		if bearer, ok := c.authStrategy.(*BearerAuth); ok && rejected != "" {
			token, err := bearer.TokenProvider.AccessToken(ctx)
			if err != nil {
				return false
			}
			if bearerCredential(token) != rejected {
				return true
			}
		}
		return refresher.Refresh(ctx) == nil
	}
}

// bearerCredential is the credential req was signed with when the SDK's own bearer
// strategy signed it — the Authorization header as set — and empty for any other
// strategy, whose headers may legitimately differ from one request to the next.
func (c *Client) bearerCredential(req *http.Request) string {
	if _, ok := c.authStrategy.(*BearerAuth); !ok {
		return ""
	}
	return req.Header.Get("Authorization")
}

// bearerCredential is the Authorization value BearerAuth sets for token.
func bearerCredential(token string) string {
	return "Bearer " + token
}

// refreshTimeout is the bound on a refresh: the timeout of the client every send goes
// through, so a refresh is given what a request is given. A client supplied with
// WithHTTPClient carries its own, or none; with none, the SDK's configured timeout
// bounds the refresh instead, since NewClient requires that to be positive and an
// unbounded refresh would hold every waiter, and every signing after it, for as long as
// the refresher took.
func (c *Client) refreshTimeout() time.Duration {
	if c.httpClient.Timeout > 0 {
		return c.httpClient.Timeout
	}
	return c.httpOpts.Timeout
}

// refresher is what renews the client's credentials, the strategy before the provider,
// or nothing when neither can.
func (c *Client) refresher() (TokenRefresher, bool) {
	if refresher, ok := c.authStrategy.(TokenRefresher); ok {
		return refresher, true
	}
	if refresher, ok := c.tokenProvider.(TokenRefresher); ok {
		return refresher, true
	}
	return nil, false
}

// initGeneratedClient initializes the generated OpenAPI client for this account scope.
func (c *Client) initGeneratedClient() {
	c.genOnce.Do(func() {
		serverURL := strings.TrimSuffix(c.cfg.BaseURL, "/")
		authEditor := func(ctx context.Context, req *http.Request) error {
			req.URL.Path = withJSONExtension(req.URL.Path)
			if req.URL.RawPath != "" {
				req.URL.RawPath = withJSONExtension(req.URL.RawPath)
			}
			// An operation HEY takes unsigned goes out with no credentials and outside any
			// account scope, whatever the client holds. Neither the strategy nor the
			// provider is asked, so a client that has none can send it, and nothing they
			// would set — a token being exchanged or revoked among them — goes with it.
			if operationMetadataOf(req).Unsigned {
				req.Header.Set("User-Agent", c.userAgent)
			} else if err := c.prepareAPIRequest(ctx, req); err != nil {
				// A keyed create's signing failure is decided where its call ends.
				return err
			}
			if req.Header.Get("Content-Type") == "" {
				req.Header.Set("Content-Type", "application/json")
			}
			req.Header.Set("Accept", "application/json")
			// A keyed create's attempts carry the one key the call began with.
			return setIdempotencyKey(req)
		}
		// The generated client runs its own retry loop on each operation's policy, and
		// what WithMaxRetries and WithBaseDelay configured is its ceiling: the count can
		// only come down and the first wait only go up. Idempotency still gates it: a
		// non-idempotent operation gets one attempt no matter the count. The generated
		// MaxDelay ceiling is lifted to the configured BaseDelay when that is higher,
		// since the hand-written paths sleep BaseDelay verbatim and the generated loop
		// must not sleep less than asked.
		retryCfg := generated.DefaultRetryConfig()
		retryCfg.MaxRetries = max(c.httpOpts.MaxRetries, 0)
		retryCfg.BaseDelay = max(c.httpOpts.BaseDelay, 0)
		retryCfg.MaxDelay = max(retryCfg.MaxDelay, retryCfg.BaseDelay)

		// The generated loop announces each resend the way doRequestURL does: the attempt
		// that failed in the request info, the one about to be made alongside, the URL as
		// the account-scoped transport will send it, and the failure as the SDK's error.
		retryHook := func(ctx context.Context, retry generated.Retry) {
			url := retry.Request.URL.String()
			if scoped, err := c.accountScopedURL(url); err == nil && !operationMetadataOf(retry.Request).Unsigned {
				url = scoped
			}
			info := RequestInfo{Method: retry.Request.Method, URL: url, Attempt: retry.Attempt - 1}
			c.hooks.OnRetry(ctx, info, retry.Attempt, retryCause(retry, c.cfg.BaseURL))
		}

		// A client with a response cache sends generated requests through it, so the
		// generated operations revalidate with If-None-Match and read 304s from the
		// cache the way the hand-written paths do.
		var doer generated.HttpRequestDoer = c.httpClient
		if c.cache != nil {
			doer = &cachingDoer{client: c}
		}
		doer = &projectingDoer{inner: doer, client: c}
		doer = &keyedDoer{inner: doer, client: c}

		gen, err := generated.NewClientWithResponses(serverURL,
			generated.WithHTTPClient(doer),
			generated.WithRetryConfig(retryCfg),
			generated.WithAuthRefresher(c.resendAfter401),
			generated.WithAttemptContext(withRedirectState),
			generated.WithRetryHook(retryHook),
			generated.WithRetryGate(idempotencyGate{c: c}),
			generated.WithSendOnce(func(ctx context.Context) bool { return requestOptionsOf(ctx).NoRetry }),
			generated.WithRequestEditorFn(authEditor))
		if err != nil {
			panic(fmt.Sprintf("hey: failed to create generated client: %v", err))
		}
		c.gen = gen
	})
}

// operationMetadataOf is what the model says of the generated operation req was sent for,
// which the generated client names on every attempt's context, and nothing for any other
// request: a hand-written path, a blob's hop to storage. A redirect's hop is built on the
// first request's context, so it names the same operation.
func operationMetadataOf(req *http.Request) generated.OperationMetadata {
	meta, _ := generated.GetOperationMetadata(generated.OperationFromContext(req.Context()))
	return meta
}

// retryCause is the failure a generated resend answers, as the hand-written path reports
// it to OnRetry: a transport failure as the SDK's network error, a response as CheckResponse
// classifies it, and the 401 a credential refresh answered as the retryable authentication
// error singleRequest hands doRequestURL, since the resend is the SDK's own doing.
func retryCause(retry generated.Retry, apiOrigin string) error {
	if retry.Response == nil {
		// A keyed create's lost answer is already the SDK's network error (keyedDoer); its
		// key is decided where the call ends, not on a resend's announcement.
		if sdkErr, ok := retry.Err.(*Error); ok {
			return sdkErr
		}
		return networkError(retry.Err, apiOrigin)
	}
	cause := CheckResponse(retry.Response)
	if authErr, ok := cause.(*Error); ok && authErr.Code == CodeAuth {
		refreshed := *authErr
		refreshed.Message = "Token refreshed"
		refreshed.Retryable = true
		return &refreshed
	}
	return cause
}

// trustedOrigin is the API origin a network error on this request may keep its cause
// beneath, or none for a request the hooks see projected: a blob download's redirect
// can land on a signed URL of HEY's own origin, and there nothing beneath the URL is
// this package's text.
func (c *Client) trustedOrigin(ctx context.Context) string {
	if isProjectedRequest(ctx) {
		return ""
	}
	return c.cfg.BaseURL
}

// withJSONExtension appends ".json" to a request path whose last segment has no
// extension. HEY routes all take an optional format, and every generated operation
// speaks JSON, but Smithy cannot express "{label}.json" inside one URI segment, so
// operations that end in a path parameter are modelled without it and get it here.
func withJSONExtension(path string) string {
	if path == "" || strings.HasSuffix(path, "/") {
		return path
	}
	last := path[strings.LastIndex(path, "/")+1:]
	if strings.Contains(last, ".") {
		return path
	}
	return path + ".json"
}

// discardHandler is a slog.Handler that discards all log records.
type discardHandler struct{}

func (discardHandler) Enabled(context.Context, slog.Level) bool  { return false }
func (discardHandler) Handle(context.Context, slog.Record) error { return nil }
func (h discardHandler) WithAttrs([]slog.Attr) slog.Handler      { return h }
func (h discardHandler) WithGroup(string) slog.Handler           { return h }

// Get performs a GET request.
func (c *Client) Get(ctx context.Context, path string) (*Response, error) {
	return c.doRequest(ctx, "GET", path, nil)
}

// GetHTML performs a GET request with Accept: text/html, returning raw HTML bytes.
// Use this for endpoints that only serve HTML (no JSON equivalent).
func (c *Client) GetHTML(ctx context.Context, path string) (*Response, error) {
	return c.doRequest(contextWithAccept(ctx, "text/html"), "GET", path, nil)
}

// GetBlob performs a same-origin GET request for binary content and bypasses
// the response cache. It buffers up to MaxResponseBodyBytes; DownloadBlob streams
// files of any size. Redirects may leave the HEY origin, and the HTTP client strips
// authorization before following them. It is bounded as DownloadBlob is, by phase and
// never as a whole. A stall before the body's first byte is resent like any network
// failure; one after bytes have come fails it as a retryable CodeNetwork error that is
// not resent.
func (c *Client) GetBlob(ctx context.Context, path string) (*Response, error) {
	resolvedURL, err := c.blobURL(path)
	if err != nil {
		return nil, err
	}

	ctx = contextWithAccept(ctx, "*/*")
	ctx = contextWithoutCache(ctx)
	// HEY answers with a redirect to a signed storage URL, followed on this context:
	// the hooks see every hop projected.
	ctx = markProjectedRequest(ctx)
	ctx = markStorageTransfer(ctx)
	return c.doRequestURL(ctx, http.MethodGet, resolvedURL, nil)
}

// DownloadBlob streams a blob to destination without placing the complete file
// in memory. It returns the number of bytes written and the final response headers.
//
// A blob read is bounded wherever no bytes move, never as a whole, so a large file on a
// slow link still downloads. The request to HEY keeps the client's timeout until HEY
// answers; the hop to the storage service HEY redirects to gets 40 seconds to get a
// connection (the dial, a proxy's CONNECT and the TLS handshake together; the process's own
// transport bounds, such as http.DefaultTransport's 30 s dial and 10 s handshake, can end
// it sooner), and two minutes to answer once asked; and the file, from either, two minutes between bytes. Time the
// destination spends taking bytes is not counted. A bound lapsing fails the read as a
// CodeNetwork error naming the phase, whose cause is a net.Error with Timeout true. Before
// any byte reaches destination it is retryable and resent like any network failure; once
// bytes have, it is not retryable and nothing is resent.
func (c *Client) DownloadBlob(ctx context.Context, path string, destination io.Writer) (int64, http.Header, error) {
	if destination == nil {
		return 0, nil, ErrUsage("a blob download needs a destination")
	}
	resolvedURL, err := c.blobURL(path)
	if err != nil {
		return 0, nil, err
	}

	ctx = contextWithAccept(ctx, "*/*")
	ctx = contextWithoutCache(ctx)
	ctx = markProjectedRequest(ctx)
	ctx = markStorageTransfer(ctx)
	ctx, stream := contextWithStreamDestination(ctx, destination)
	resp, err := c.doRequestURL(ctx, http.MethodGet, resolvedURL, nil)
	if err != nil {
		return stream.written, nil, err
	}
	return stream.written, resp.Headers, nil
}

func (c *Client) blobURL(path string) (string, error) {
	resolvedURL, err := c.buildURL(path)
	if err != nil {
		return "", err
	}
	if !isSameOrigin(c.cfg.BaseURL, resolvedURL) {
		return "", ErrUsage("a blob URL must start on the HEY origin")
	}
	return resolvedURL, nil
}

// GetCSV performs a GET request with Accept: text/csv, returning the raw CSV bytes.
// Use this for the export endpoints, which stream a file rather than a document.
func (c *Client) GetCSV(ctx context.Context, path string) (*Response, error) {
	return c.doRequest(contextWithAccept(ctx, "text/csv"), "GET", path, nil)
}

// Post performs a POST request with a JSON body.
func (c *Client) Post(ctx context.Context, path string, body any) (*Response, error) {
	return c.doRequest(ctx, "POST", path, body)
}

// PostMutation performs a POST mutation with Accept: */*.
// Use this for endpoints where the server may not return JSON.
func (c *Client) PostMutation(ctx context.Context, path string, body any) (*Response, error) {
	return c.doRequest(contextWithAccept(ctx, "*/*"), "POST", path, body)
}

// Put performs a PUT request with a JSON body.
func (c *Client) Put(ctx context.Context, path string, body any) (*Response, error) {
	return c.doRequest(ctx, "PUT", path, body)
}

// Patch performs a PATCH request with a JSON body.
func (c *Client) Patch(ctx context.Context, path string, body any) (*Response, error) {
	return c.doRequest(ctx, "PATCH", path, body)
}

// PatchMutation performs a PATCH mutation with Accept: */*.
// Use this for endpoints where the server may not return JSON.
func (c *Client) PatchMutation(ctx context.Context, path string, body any) (*Response, error) {
	return c.doRequest(contextWithAccept(ctx, "*/*"), "PATCH", path, body)
}

// Delete performs a DELETE request.
func (c *Client) Delete(ctx context.Context, path string) (*Response, error) {
	return c.doRequest(ctx, "DELETE", path, nil)
}

// PostForm performs a POST request with a form-encoded body.
// The server is expected to respond with a redirect (302/303); the redirect
// is captured rather than followed, and the Location header is returned.
//
// PostForm and its neighbours are the raw form transport: they hand back any 302 or 303
// with its Location, and do not know where a given write's success points. HEY also
// answers a write it turned away with a 302 or 303 (an account guard sends every write to an
// account page before it runs), so a caller must check the Location against the write's own
// destination before reading the answer as success. The SDK's own form conveniences do.
func (c *Client) PostForm(ctx context.Context, path string, values url.Values) (*FormResponse, error) {
	return c.doFormRequest(ctx, "POST", path, values)
}

// PatchForm performs a PATCH request with a form-encoded body.
// The server is expected to respond with a redirect (302/303).
func (c *Client) PatchForm(ctx context.Context, path string, values url.Values) (*FormResponse, error) {
	return c.doFormRequest(ctx, "PATCH", path, values)
}

// PutForm performs a PUT request with a form-encoded body, or none when values is nil.
// The server is expected to respond with a redirect (302/303).
func (c *Client) PutForm(ctx context.Context, path string, values url.Values) (*FormResponse, error) {
	return c.doFormRequest(ctx, "PUT", path, values)
}

// DeleteForm performs a DELETE request that expects a redirect response.
func (c *Client) DeleteForm(ctx context.Context, path string) (*FormResponse, error) {
	return c.doFormRequest(ctx, "DELETE", path, nil)
}

// PostMultipart performs a POST request with a multipart body, for the endpoints that take a
// file upload. The server is expected to respond with a redirect (302/303).
func (c *Client) PostMultipart(ctx context.Context, path, contentType string, body []byte) (*FormResponse, error) {
	return c.doBodyRequest(ctx, "POST", path, contentType, body)
}

// doFormRequest executes a form-encoded request and captures the redirect response
// instead of following it. It handles authentication, logging, and hooks.
func (c *Client) doFormRequest(ctx context.Context, method, path string, values url.Values) (*FormResponse, error) {
	if values == nil {
		return c.doBodyRequest(ctx, method, path, "", nil)
	}
	return c.doBodyRequest(ctx, method, path, "application/x-www-form-urlencoded", []byte(values.Encode()))
}

// doBodyRequest executes a request whose response is a redirect rather than a document, and
// captures that redirect instead of following it. The body is held as bytes so a retry after
// a token refresh can send it again. Like doRequestURL's mutations, it retries exactly once,
// and only after a 401 that a refresh answered.
func (c *Client) doBodyRequest(ctx context.Context, method, path, contentType string, body []byte) (*FormResponse, error) {
	reqURL, err := c.buildURL(path)
	if err != nil {
		return nil, err
	}
	ctx = markCallerURL(ctx, path)

	resp, err := c.sendBodyRequest(ctx, method, reqURL, contentType, body, 1)
	if apiErr, ok := err.(*Error); ok && apiErr.Retryable && apiErr.Code == CodeAuth {
		c.logger.Debug("token refreshed, retrying form request", "method", method)
		return c.sendBodyRequest(ctx, method, reqURL, contentType, body, 2)
	}
	return resp, err
}

// sendBodyRequest sends one attempt of doBodyRequest. A 401 on the first attempt that a
// credential refresh answers comes back as a retryable auth error, as singleRequest reports
// it, so the caller decides whether to resend; any other 401 is surfaced as the failure.
func (c *Client) sendBodyRequest(ctx context.Context, method, reqURL, contentType string, body []byte, attempt int) (*FormResponse, error) {
	ctx = contextWithAttempt(ctx, attempt)
	// The redirect is captured rather than followed, so the state records nothing of a
	// chain; it carries what the send was signed under, for a 401 to be read in its light.
	ctx, _ = contextWithRedirectState(ctx)

	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, reqURL, bodyReader)
	if err != nil {
		return nil, err
	}

	if err := c.prepareAPIRequest(ctx, req); err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "*/*")

	c.logger.Debug("http form request", "method", method)

	// Use a derived client that captures redirects instead of following them.
	// This is thread-safe because it shares the transport but not the redirect policy.
	noRedirectClient := &http.Client{
		Transport: c.httpClient.Transport,
		Timeout:   c.httpClient.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	resp, err := noRedirectClient.Do(req)
	if err != nil {
		return nil, networkError(err, hopOrigin(c.trustedOrigin(ctx), req, err))
	}
	defer func() { _ = resp.Body.Close() }()

	c.logger.Debug("http form response", "status", resp.StatusCode)

	switch {
	case resp.StatusCode == http.StatusFound || resp.StatusCode == http.StatusSeeOther:
		location := resp.Header.Get("Location")
		return &FormResponse{
			Location:   location,
			StatusCode: resp.StatusCode,
			RequestID:  resp.Header.Get("X-Request-Id"),
		}, nil

	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		// Asked for with */*, so the transport's cap does not apply; bound it here as
		// singleRequest bounds its own reads.
		responseBody, err := limitedReadAll(resp.Body, MaxResponseBodyBytes)
		if err != nil {
			readErr := networkError(err, c.trustedOrigin(ctx))
			if unread := c.unreadSuccess(ctx, method, resp.StatusCode, readErr); unread != nil {
				return &FormResponse{StatusCode: resp.StatusCode, BodyErr: unread, RequestID: resp.Header.Get("X-Request-Id")}, nil
			}
			return nil, readErr
		}
		return &FormResponse{StatusCode: resp.StatusCode, Body: string(responseBody), RequestID: resp.Header.Get("X-Request-Id")}, nil

	case resp.StatusCode == http.StatusUnauthorized:
		if attempt == 1 {
			renewed, err := c.answer401(ctx)
			if err != nil {
				return nil, err
			}
			if renewed {
				return nil, &Error{
					Code:      CodeAuth,
					Message:   "Token refreshed",
					Retryable: true,
				}
			}
		}
		return nil, ErrAuth("Authentication failed")

	default:
		apiErr := ErrAPI(resp.StatusCode, fmt.Sprintf("Form request failed (HTTP %d)", resp.StatusCode))
		apiErr.RequestID = resp.Header.Get("X-Request-Id")
		return nil, apiErr
	}
}

// ExtractID parses the last numeric path segment from the Location URL.
// This is used to extract resource IDs from redirect responses.
func (r *FormResponse) ExtractID() (int64, error) {
	if r.Location == "" {
		return 0, fmt.Errorf("no location header in response")
	}
	u, err := url.Parse(r.Location)
	if err != nil {
		return 0, fmt.Errorf("failed to parse location URL: %w", err)
	}
	path := strings.TrimSuffix(u.Path, "/")
	segments := strings.Split(path, "/")
	for i := len(segments) - 1; i >= 0; i-- {
		if id, err := strconv.ParseInt(segments[i], 10, 64); err == nil {
			return id, nil
		}
	}
	return 0, fmt.Errorf("no numeric ID found in location: %s", r.Location)
}

type contextKeyRedirectIsAnswer struct{}

// contextWithRedirectAsAnswer marks a send whose answer is the redirect itself: a write HEY
// acknowledges with a 303 to a page, where the Location says what it did (the entry an
// undo called back) and the page says nothing more. The hop is not taken, so a read of that
// page which fails cannot report a write that went through as one that did not.
func contextWithRedirectAsAnswer(ctx context.Context) context.Context {
	return context.WithValue(ctx, contextKeyRedirectIsAnswer{}, true)
}

func redirectIsAnswer(ctx context.Context) bool {
	v, _ := ctx.Value(contextKeyRedirectIsAnswer{}).(bool)
	return v
}

// redirectAnswer is the Location of a redirect taken as an answer, and whether resp is one:
// a 302 or a 303, the redirects HEY answers a completed write with, as the form transport
// takes them. A 307 or 308 asks for the write to be sent again somewhere else, so it is no
// answer: the hop is still not taken, and the caller hears the status as an error rather
// than a write that never arrived reported as done.
func redirectAnswer(resp *http.Response) (location string, ok bool) {
	if resp == nil || (resp.StatusCode != http.StatusFound && resp.StatusCode != http.StatusSeeOther) {
		return "", false
	}
	return resp.Header.Get("Location"), true
}

type contextKeyAccept struct{}

func contextWithAccept(ctx context.Context, accept string) context.Context {
	return context.WithValue(ctx, contextKeyAccept{}, accept)
}

func acceptFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(contextKeyAccept{}).(string); ok {
		return v
	}
	return "application/json"
}

type contextKeyNoCache struct{}

func contextWithoutCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, contextKeyNoCache{}, true)
}

// noCacheFromContext reports whether a request made with ctx stays away from the response
// cache: one the SDK marks itself (a download, a blob), or a call made with
// RequestOptions.NoCache.
func noCacheFromContext(ctx context.Context) bool {
	v, _ := ctx.Value(contextKeyNoCache{}).(bool)
	return v || requestOptionsOf(ctx).NoCache
}

type contextKeyStreamDestination struct{}

type streamDestination struct {
	writer  io.Writer
	written int64
}

func contextWithStreamDestination(ctx context.Context, writer io.Writer) (context.Context, *streamDestination) {
	destination := &streamDestination{writer: writer}
	return context.WithValue(ctx, contextKeyStreamDestination{}, destination), destination
}

func streamDestinationFromContext(ctx context.Context) *streamDestination {
	destination, _ := ctx.Value(contextKeyStreamDestination{}).(*streamDestination)
	return destination
}

func (c *Client) doRequest(ctx context.Context, method, path string, body any) (*Response, error) {
	url, err := c.buildURL(path)
	if err != nil {
		return nil, err
	}
	return c.doRequestURL(markCallerURL(ctx, path), method, url, body)
}

// isAbsoluteURL reports whether path is an absolute URL rather than an API path.
func isAbsoluteURL(path string) bool {
	return hasScheme(path, "https") || hasScheme(path, "http")
}

// hasScheme reports whether rawURL begins with scheme and "://", in any case, as
// net/url reads a scheme.
func hasScheme(rawURL, scheme string) bool {
	prefix := scheme + "://"
	return len(rawURL) >= len(prefix) && strings.EqualFold(rawURL[:len(prefix)], prefix)
}

// markCallerURL marks ctx when path is a caller's absolute URL, on any origin: the one
// shape of URL here the SDK did not build, so the hooks, the network error and the
// SDK's own error text see it projected, as they see a storage request. A relative
// path is an API path and is shown whole. A credential-bearing storage path reaches
// the SDK either as the absolute URL HEY hands out, which this marks, or through
// GetBlob and DownloadBlob, which mark their own; one in relative form handed to a raw
// helper is the caller's own text and is not recognised here, since no fixed prefix
// covers HEY's credential-bearing routes (a signed key or token leads paths outside
// the Active Storage mount as well as under it).
func markCallerURL(ctx context.Context, path string) context.Context {
	if isAbsoluteURL(path) {
		return markProjectedRequest(ctx)
	}
	return ctx
}

func (c *Client) doRequestURL(ctx context.Context, method, url string, body any) (*Response, error) {
	return c.doRequestURLWithBudget(ctx, method, url, body, c.clientBudget())
}

// retryBudget is what one hand-written request may spend on being resent: the sends it
// gets in all, the wait before the first resend, and the statuses that earn another. A
// request on a path the caller wrote has no policy behind it, and its budget is the
// client's own settings over every failure the SDK classes as transient; a walk on from
// a modelled operation's first page runs on that operation's policy.
type retryBudget struct {
	attempts  int
	baseDelay time.Duration
	statuses  []int
	declared  bool
	// once is a call made with RequestOptions.NoRetry: nothing is resent but a 401 a
	// credential refresh answered.
	once bool
}

func (c *Client) clientBudget() retryBudget {
	return retryBudget{attempts: min(c.httpOpts.MaxRetries, math.MaxInt-1) + 1, baseDelay: c.httpOpts.BaseDelay}
}

// operationBudget is the policy the generated client holds for the operation, already
// under the client's settings.
func (c *Client) operationBudget(operationID string) retryBudget {
	c.initGeneratedClient()
	policy := c.gen.ClientInterface.(*generated.Client).RetryPolicy(operationID)
	return retryBudget{
		attempts:  policy.MaxAttempts,
		baseDelay: policy.BaseDelay,
		statuses:  policy.RetryableStatuses,
		declared:  true,
	}
}

// resends reports whether a failure the SDK classes as transient earns another send. One
// with no status behind it — a transport failure, a refreshed 401 — always does, as it
// does in the generated loop; a status does when the budget names it, or, with no policy
// behind the budget, always.
func (b retryBudget) resends(status int) bool {
	return !b.declared || status == 0 || slices.Contains(b.statuses, status)
}

func (c *Client) doRequestURLWithBudget(ctx context.Context, method, url string, body any, budget retryBudget) (*Response, error) {
	requestURL, err := c.accountScopedURL(url)
	if err != nil {
		return nil, err
	}
	url = requestURL
	// A call made with RequestOptions.NoRetry spends one send, and one more only on a 401
	// a credential refresh answered, which the loop below tells apart from a transient
	// failure.
	if requestOptionsOf(ctx).NoRetry {
		budget.attempts = min(budget.attempts, 2)
		budget.once = true
	}
	// The retry hook sees the URL as the request hooks do: projected on a request the
	// transport projects (a blob download's URL can carry a query of its own).
	hookURL := displayURL(ctx, url)

	// Non-idempotent mutations: Don't retry on 429/5xx to avoid duplicating data.
	// Only retry once after successful 401 token refresh.
	if method == "POST" || method == "PATCH" {
		resp, err := c.singleRequest(ctx, method, url, body, 1)
		if err == nil {
			return resp, nil
		}
		if apiErr, ok := err.(*Error); ok && apiErr.Retryable && apiErr.Code == CodeAuth {
			c.logger.Debug("token refreshed, retrying mutation", "method", method)
			info := RequestInfo{Method: method, URL: hookURL, Attempt: 1}
			c.hooks.OnRetry(ctx, info, 2, err)
			return c.singleRequest(ctx, method, url, body, 2)
		}
		return nil, err
	}

	// GET requests: Full retry with exponential backoff
	var attempt int
	var lastErr error

	for attempt = 1; attempt <= budget.attempts; attempt++ {
		resp, err := c.singleRequest(ctx, method, url, body, attempt)
		if err == nil {
			return resp, nil
		}

		var delay time.Duration
		if re, ok := err.(*retryableError); ok {
			// A Retry-After past RetryAfterCeiling is not waited out: the 429 goes back
			// as its error, unresent, with no OnRetry.
			if budget.once || !budget.resends(http.StatusTooManyRequests) || re.retryAfter > RetryAfterCeiling {
				return nil, re.err
			}
			lastErr = re.err
			if re.retryAfter > 0 {
				delay = re.retryAfter
			} else {
				delay = c.backoffDelay(budget.baseDelay, attempt)
			}
		} else if apiErr, ok := err.(*Error); ok {
			if !apiErr.Retryable || !budget.resends(apiErr.HTTPStatus) || (budget.once && !refreshedAuth(apiErr)) {
				return nil, err
			}
			lastErr = err
			delay = c.backoffDelay(budget.baseDelay, attempt)
		} else {
			return nil, err
		}
		if attempt >= budget.attempts {
			break
		}

		c.logger.Debug(
			"retrying request",
			"attempt", attempt,
			"maxRetries", budget.attempts-1,
			"delay", delay,
			"errorCode", errorCodeForLog(lastErr),
		)

		info := RequestInfo{Method: method, URL: hookURL, Attempt: attempt}
		c.hooks.OnRetry(ctx, info, attempt+1, lastErr)

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
			continue
		}
	}

	return nil, fmt.Errorf("request failed after %d retries: %w", budget.attempts-1, lastErr)
}

// errorCodeForLog is the code of the first *Error in err's tree, for the debug log, or
// CodeAPI when there is none or its code is not one of the SDK's own. It walks the tree
// itself, breadth first, visiting at most errorWalkBudget errors, rather than calling
// errors.As: an error can lead back to itself through Unwrap, which errors.As follows
// forever, and a caller's As or Unwrap method can panic. Neither stops the log line —
// past the budget, or at a panic, the walk ends with what it found.
func errorCodeForLog(err error) (code string) {
	code = CodeAPI
	defer func() { _ = recover() }()
	queue := []error{err}
	for seen := 0; len(queue) > 0 && seen < errorWalkBudget; seen++ {
		e := queue[0]
		queue = queue[1:]
		if sdkErr, ok := e.(*Error); ok && sdkErr != nil { //nolint:errorlint // one node of a bounded walk
			if isErrorCode(sdkErr.Code) {
				code = sdkErr.Code
			}
			return code
		}
		switch u := e.(type) { //nolint:errorlint // one node of a bounded walk
		case interface{ Unwrap() error }:
			if cause := u.Unwrap(); cause != nil {
				queue = append(queue, cause)
			}
		case interface{ Unwrap() []error }:
			members := u.Unwrap()
			queue = append(queue, members[:min(len(members), errorWalkBudget)]...)
		}
	}
	return code
}

// errorWalkBudget is how many errors a walk of an error tree visits: far more than any
// tree net/http builds, or a caller's own wrapping and joining, so only a cycle or a tree
// as unbounded reaches it, and few enough that a cycle ends at once however it branches.
const errorWalkBudget = 256

// isErrorCode reports whether code is one of the SDK's own error codes: an *Error's Code
// is a string anyone can fill, and the debug log prints only what the SDK names.
func isErrorCode(code string) bool {
	switch code {
	case CodeUsage, CodeNotFound, CodeAuth, CodeForbidden, CodeRateLimit, CodeNetwork,
		CodeAPI, CodeValidation, CodeAmbiguous, CodeConflict, CodeSudoRequired, CodeOutcomeUnknown:
		return true
	}
	return false
}

func (c *Client) singleRequest(ctx context.Context, method, url string, body any, attempt int) (*Response, error) {
	ctx = contextWithAttempt(ctx, attempt)
	ctx, redirected := contextWithRedirectState(ctx)

	var bodyReader io.Reader
	if body != nil {
		bodyBytes, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal body: %w", err)
		}
		bodyReader = strings.NewReader(string(bodyBytes))
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, err
	}

	if err := c.prepareAPIRequest(ctx, req); err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", acceptFromContext(ctx))

	requestURL := req.URL.String()
	var cacheKey string
	authorization := req.Header.Get("Authorization")
	var cachedETag string
	var cachedBody []byte
	var cachedHeader http.Header
	if method == http.MethodGet && c.cache != nil && authorization != "" && !noCacheFromContext(ctx) {
		cacheKey = c.cache.Key(requestURL, authorization)
		// The entry is read whole before the request goes out, so a 304 is answered from
		// the version it confirms. One an older SDK wrote without its headers would answer
		// without the Link and X-Total-Count of the page it holds, so the read goes out
		// unconditional.
		if etag, body, header, ok := c.cache.lookup(cacheKey); ok {
			cachedETag, cachedBody, cachedHeader = etag, body, header
			req.Header.Set("If-None-Match", etag)
			c.logger.Debug("cache conditional request", "etag", etag)
		}
	}

	c.logger.Debug("http request", "method", method, "attempt", attempt)

	httpClient := c.httpClient
	if isStorageTransfer(ctx) {
		httpClient = c.storageClient(hopDownload)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		// A bound ended the hop before its answer: nothing reached the caller, and the
		// read is resent like any network failure.
		if bound := storageTimeout(err, func() string { return projectURL(failedURL(err, req), false) }, true); bound != nil {
			return nil, bound
		}
		return nil, networkError(err, hopOrigin(c.trustedOrigin(ctx), req, err))
	}
	defer func() { _ = resp.Body.Close() }()

	c.logger.Debug("http response", "status", resp.StatusCode)

	// An answer reached through a redirect is another URL's: the entry keyed by the one
	// asked for can neither stand in for it nor be replaced by it.
	if redirected.followed {
		cacheKey = ""
	}

	// A write answered with any success status took effect: a 202 is as much the write
	// having worked as a 200 is, so it reads as one, and the answer keeps the status HEY
	// sent. A GET keeps to the statuses it always read.
	status := resp.StatusCode
	if method != http.MethodGet && status >= 200 && status < 300 && status != http.StatusNoContent && status != http.StatusCreated {
		status = http.StatusOK
	}
	switch status {
	case http.StatusNotModified:
		if cacheKey != "" && cachedHeader != nil {
			c.logger.Debug("cache hit", "status", 304)
			// The 304 is what HEY vouched for, or did not.
			if err := notConfirmed(resp); err != nil {
				return nil, err
			}
			// Written by a client with a higher cap, or an older SDK with none: the
			// transport never saw it, so it is held to the bound here.
			if bound := c.bufferBound(req); int64(len(cachedBody)) > bound {
				return nil, fmt.Errorf("%s %s: cached response of %d bytes: %w of %d bytes",
					method, req.URL.Path, len(cachedBody), ErrResponseTooLarge, bound)
			}
			// The 304 answers the page as it was first read: the stored headers,
			// updated by what the 304 carried, and the entry keeps the update.
			header := revalidatedHeaders(cachedHeader, resp.Header)
			_ = c.cache.revalidate(cacheKey, cachedETag, revalidatedETag(cachedETag, resp.Header), header)
			return &Response{
				Data:       cachedBody,
				StatusCode: http.StatusOK,
				Headers:    header,
				FromCache:  true,
			}, nil
		}
		return nil, ErrAPI(304, "304 received but no cached response available")

	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		// A read HEY did not confirm fresh fails before anything of it is read or kept.
		if err := notConfirmed(resp); err != nil {
			return nil, err
		}
		if destination := streamDestinationFromContext(ctx); destination != nil {
			destination.written, err = io.Copy(watchedSink(resp.Body, destination.writer), resp.Body)
			if err != nil {
				// A stall before any byte reached the destination left the caller nothing:
				// the read is resent like any network failure, the retry loop resending an
				// *Error it is handed bare. Once bytes have reached it, a stall is not
				// resent, by the retry loop or by a caller reading Retryable.
				nothingWritten := destination.written == 0
				if bound := storageTimeout(err, func() string { return projectURL(answeredURL(resp, req), false) }, nothingWritten); bound != nil {
					if nothingWritten {
						return nil, bound
					}
					err = bound
				}
				return nil, fmt.Errorf("stream response: %w", err)
			}
			return &Response{StatusCode: resp.StatusCode, Headers: resp.Header}, nil
		}
		respBody, err := limitedReadAll(resp.Body, c.bufferBound(req))
		if err != nil {
			// A stall before the body's first byte is resent like any network failure, as
			// DownloadBlob's is. One after bytes have come is not resent here, as no failed
			// read of a body is.
			if bound := storageTimeout(err, func() string { return projectURL(answeredURL(resp, req), false) }, true); bound != nil {
				if bodyDelivered(resp.Body) == 0 {
					return nil, bound
				}
				err = bound
			}
			readErr := fmt.Errorf("failed to read response: %w", err)
			if unread := c.unreadSuccess(ctx, method, resp.StatusCode, readErr); unread != nil {
				return &Response{StatusCode: resp.StatusCode, Headers: resp.Header, BodyErr: unread}, nil
			}
			return nil, readErr
		}

		if resp.StatusCode == http.StatusNoContent {
			respBody = json.RawMessage("null")
		}

		// An answer HEY marked stale is returned but never stored, and the entry already
		// held stays.
		if method == http.MethodGet && cacheKey != "" && storesAnswer(resp.Header) {
			if etag := resp.Header.Get("ETag"); etag != "" {
				_ = c.cache.SetResponse(cacheKey, respBody, etag, resp.Header)
				c.logger.Debug("cache stored", "etag", etag)
			}
		}

		return &Response{
			Data:       respBody,
			StatusCode: resp.StatusCode,
			Headers:    resp.Header,
		}, nil

	case http.StatusTooManyRequests:
		retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
		rateErr := ErrRateLimit(retryAfter)
		return nil, &retryableError{err: rateErr, retryAfter: time.Duration(retryAfter) * time.Second}

	case http.StatusUnauthorized:
		if attempt == 1 {
			renewed, err := c.answer401(ctx)
			if err != nil {
				return nil, err
			}
			// A followed redirect is a read's alone: a write's 3xx is its answer
			// (redirectPolicy), so a 401 here is never a hop of a write that went through.
			if renewed {
				return nil, &Error{
					Code:      CodeAuth,
					Message:   "Token refreshed",
					Retryable: true,
				}
			}
		}
		return nil, ErrAuth("Authentication failed")

	case http.StatusForbidden:
		if method != "GET" {
			return nil, ErrForbiddenScope()
		}
		return nil, ErrForbidden("Access denied")

	case http.StatusNotFound:
		return nil, ErrNotFound("Resource", displayURL(ctx, url))

	case http.StatusUnprocessableEntity:
		// HEY's reasons are the error a caller can act on, as they are on the service
		// methods (CheckResponse). A hop's or a storage request's refusal is the storage
		// service's own document, which can echo the signature it refused: its status alone.
		if !answeredByHEY(resp) {
			return nil, statusError(resp)
		}
		respBody, _ := limitedReadAll(resp.Body, MaxErrorBodyBytes)
		e := validationFromBody(respBody)
		e.RequestID = resp.Header.Get("X-Request-Id")
		return nil, e

	case http.StatusInternalServerError:
		return nil, ErrAPI(500, "Server error (500)")

	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return nil, &Error{
			Code:       CodeAPI,
			Message:    fmt.Sprintf("Gateway error (%d)", resp.StatusCode),
			HTTPStatus: resp.StatusCode,
			Retryable:  true,
		}

	default:
		if !answeredByHEY(resp) {
			return nil, ErrAPI(resp.StatusCode, fmt.Sprintf("Request failed (HTTP %d)", resp.StatusCode))
		}
		respBody, _ := limitedReadAll(resp.Body, MaxErrorBodyBytes)
		var apiErr struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		if json.Unmarshal(respBody, &apiErr) == nil {
			msg := apiErr.Error
			if msg == "" {
				msg = apiErr.Message
			}
			if msg != "" {
				return nil, ErrAPI(resp.StatusCode, truncateString(msg, MaxErrorMessageBytes))
			}
		}
		return nil, ErrAPI(resp.StatusCode, fmt.Sprintf("Request failed (HTTP %d)", resp.StatusCode))
	}
}

// bufferBound is the most singleRequest buffers of an answer to req. A parsed request —
// JSON, HTML — is already capped in the transport at the configured limit, so the bound here
// is that same limit: a second, smaller one would refuse an answer below the cap the caller
// configured, and the same number still holds for a client built with WithHTTPClient, which
// has no transport cap. Anything else — a blob, an export — is bounded at the 50 MiB
// MaxResponseBodyBytes constant.
func (c *Client) bufferBound(req *http.Request) int64 {
	if isParsedRequest(req) {
		return c.httpOpts.responseBodyLimit()
	}
	return MaxResponseBodyBytes
}

// buildURL resolves a caller's path to the URL a request is built from: an absolute
// URL as given, an API path under the base URL. It is the one entry for a caller's
// string, and parses what it returns once, so nothing downstream can fail to parse it
// and render the input: a parse failure is the fixed token alone.
func (c *Client) buildURL(path string) (string, error) {
	var resolved string
	switch {
	case hasScheme(path, "https"):
		resolved = path
	case hasScheme(path, "http"):
		// Allow http:// when the base URL itself uses http:// and the host matches
		// (local development). Reject http:// to different hosts to prevent
		// leaking credentials.
		if !hasScheme(c.cfg.BaseURL, "http") || extractHost(c.cfg.BaseURL) != extractHost(path) {
			return "", fmt.Errorf("URL must use HTTPS, got: %s", describeOrigin(path))
		}
		resolved = path
	default:
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		resolved = strings.TrimSuffix(c.cfg.BaseURL, "/") + path
	}
	if _, err := url.Parse(resolved); err != nil {
		return "", errInvalidURL
	}
	return resolved, nil
}

// extractHost returns the host:port portion of a URL string.
func extractHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Host
}

func (c *Client) backoffDelay(base time.Duration, attempt int) time.Duration {
	delay := base * time.Duration(1<<(attempt-1))
	jitter := time.Duration(rand.Int63n(int64(c.httpOpts.MaxJitter))) // #nosec G404 -- jitter doesn't need cryptographic randomness
	return delay + jitter
}

// parseNextLink extracts the next URL from a Link header.
func parseNextLink(linkHeader string) string {
	if linkHeader == "" {
		return ""
	}

	for part := range strings.SplitSeq(linkHeader, ",") {
		part = strings.TrimSpace(part)
		if strings.Contains(part, `rel="next"`) {
			start := strings.Index(part, "<")
			end := strings.Index(part, ">")
			if start >= 0 && end > start {
				return part[start+1 : end]
			}
		}
	}

	return ""
}

// parseRetryAfter reads a Retry-After header as whole seconds: delta-seconds, digits only
// (a sign is no value), saturating at maxRetryAfterSeconds rather than failing to parse,
// or an HTTP-date, rounded up. Anything else, or a time already past, is 0. A value too
// long to read as an int is still a long wait, which RetryAfterCeiling then refuses to
// wait out; reading it as no value would retry at once.
func parseRetryAfter(header string) int {
	header = strings.TrimSpace(header)
	if header == "" {
		return 0
	}
	if strings.Trim(header, "0123456789") == "" {
		seconds := 0
		for _, digit := range header {
			if seconds > (maxRetryAfterSeconds-9)/10 {
				return maxRetryAfterSeconds
			}
			seconds = seconds*10 + int(digit-'0')
		}
		return min(seconds, maxRetryAfterSeconds)
	}
	if t, err := http.ParseTime(header); err == nil {
		if wait := time.Until(t); wait > 0 {
			seconds := wait / time.Second
			if wait%time.Second != 0 {
				seconds++
			}
			return int(min(seconds, maxRetryAfterSeconds))
		}
	}
	return 0
}

// maxRetryAfterSeconds is where parseRetryAfter saturates: small enough that
// time.Duration(n) * time.Second stays positive on every target.
const maxRetryAfterSeconds = math.MaxInt32

// RetryAfterCeiling is the longest Retry-After the client waits out. A 429 or 503 naming
// a longer one is not slept on and not resent: it comes back at once as the error its
// status maps to.
const RetryAfterCeiling = 60 * time.Second

// Config returns a copy of the client configuration.
func (c *Client) Config() Config {
	return *c.cfg
}

// Service accessors — lazy initialization, protected by mutex.

// Identity returns the IdentityService.
func (c *Client) Identity() *IdentityService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.identity == nil {
		c.identity = NewIdentityService(c)
	}
	return c.identity
}

// Boxes returns the BoxesService.
func (c *Client) Boxes() *BoxesService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.boxes == nil {
		c.boxes = NewBoxesService(c)
	}
	return c.boxes
}

// Postings returns the PostingsService.
func (c *Client) Postings() *PostingsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.postings == nil {
		c.postings = NewPostingsService(c)
	}
	return c.postings
}

// Topics returns the TopicsService.
func (c *Client) Topics() *TopicsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.topics == nil {
		c.topics = NewTopicsService(c)
	}
	return c.topics
}

// Messages returns the MessagesService.
func (c *Client) Messages() *MessagesService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.messages == nil {
		c.messages = NewMessagesService(c)
	}
	return c.messages
}

// Attachments returns the attachment service.
func (c *Client) Attachments() *AttachmentsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.attachments == nil {
		c.attachments = NewAttachmentsService(c)
	}
	return c.attachments
}

// BulkReplies returns the bulk reply service, for answering many threads at once.
func (c *Client) BulkReplies() *BulkRepliesService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.bulkReplies == nil {
		c.bulkReplies = NewBulkRepliesService(c)
	}
	return c.bulkReplies
}

// Entries returns the EntriesService.
func (c *Client) Entries() *EntriesService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = NewEntriesService(c)
	}
	return c.entries
}

// Contacts returns the ContactsService.
func (c *Client) Contacts() *ContactsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.contacts == nil {
		c.contacts = NewContactsService(c)
	}
	return c.contacts
}

// Clearances returns the ClearancesService, for working the Screener.
func (c *Client) Clearances() *ClearancesService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.clearances == nil {
		c.clearances = NewClearancesService(c)
	}
	return c.clearances
}

// Calendars returns the CalendarsService.
func (c *Client) Calendars() *CalendarsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.calendars == nil {
		c.calendars = NewCalendarsService(c)
	}
	return c.calendars
}

// CalendarPeriods returns the CalendarPeriodsService.
func (c *Client) CalendarPeriods() *CalendarPeriodsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.calendarPeriods == nil {
		c.calendarPeriods = NewCalendarPeriodsService(c)
	}
	return c.calendarPeriods
}

// CalendarTodos returns the CalendarTodosService.
func (c *Client) CalendarTodos() *CalendarTodosService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.calendarTodos == nil {
		c.calendarTodos = NewCalendarTodosService(c)
	}
	return c.calendarTodos
}

// CalendarEvents returns the CalendarEventsService.
func (c *Client) CalendarEvents() *CalendarEventsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.calendarEvents == nil {
		c.calendarEvents = NewCalendarEventsService(c)
	}
	return c.calendarEvents
}

// Designations returns the DesignationsService.
func (c *Client) Designations() *DesignationsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.designations == nil {
		c.designations = NewDesignationsService(c)
	}
	return c.designations
}

// Extenzions returns the ExtenzionsService.
func (c *Client) Extenzions() *ExtenzionsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.extenzions == nil {
		c.extenzions = NewExtenzionsService(c)
	}
	return c.extenzions
}

// Habits returns the HabitsService.
func (c *Client) Habits() *HabitsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.habits == nil {
		c.habits = NewHabitsService(c)
	}
	return c.habits
}

// TimeTracks returns the TimeTracksService.
func (c *Client) TimeTracks() *TimeTracksService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timeTracks == nil {
		c.timeTracks = NewTimeTracksService(c)
	}
	return c.timeTracks
}

// Journal returns the JournalService.
func (c *Client) Journal() *JournalService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.journal == nil {
		c.journal = NewJournalService(c)
	}
	return c.journal
}

// Search returns the SearchService.
func (c *Client) Search() *SearchService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.search == nil {
		c.search = NewSearchService(c)
	}
	return c.search
}

// Folders returns the FoldersService.
func (c *Client) Folders() *FoldersService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.folders == nil {
		c.folders = NewFoldersService(c)
	}
	return c.folders
}

// Accounts returns the AccountsService.
func (c *Client) Accounts() *AccountsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.accounts == nil {
		c.accounts = NewAccountsService(c)
	}
	return c.accounts
}

// Collections returns the CollectionsService.
func (c *Client) Collections() *CollectionsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.collections == nil {
		c.collections = NewCollectionsService(c)
	}
	return c.collections
}

// Stickies returns the StickiesService.
func (c *Client) Stickies() *StickiesService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stickies == nil {
		c.stickies = NewStickiesService(c)
	}
	return c.stickies
}

// Clips returns the ClipsService.
func (c *Client) Clips() *ClipsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.clips == nil {
		c.clips = NewClipsService(c)
	}
	return c.clips
}

// Snippets returns the SnippetsService.
func (c *Client) Snippets() *SnippetsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.snippets == nil {
		c.snippets = NewSnippetsService(c)
	}
	return c.snippets
}

// Workflows returns the WorkflowsService.
func (c *Client) Workflows() *WorkflowsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.workflows == nil {
		c.workflows = NewWorkflowsService(c)
	}
	return c.workflows
}

// Publications returns the PublicationsService.
func (c *Client) Publications() *PublicationsService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.publications == nil {
		c.publications = NewPublicationsService(c)
	}
	return c.publications
}

// World returns the WorldService.
func (c *Client) World() *WorldService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.world == nil {
		c.world = NewWorldService(c)
	}
	return c.world
}

// OAuth returns the OAuthService, for HEY's own token endpoint.
func (c *Client) OAuth() *OAuthService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.oauth == nil {
		c.oauth = NewOAuthService(c)
	}
	return c.oauth
}

// Devices returns the DevicesService, for the devices an app registers for pushes.
func (c *Client) Devices() *DevicesService {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.devices == nil {
		c.devices = NewDevicesService(c)
	}
	return c.devices
}

// resolveActingSenderID answers the acting sender an operation goes out as: the
// caller's choice passed through untouched when one was made — an id the server
// does not recognize is the server's to reject — and the account's default sender
// for the zero value.
func (c *Client) resolveActingSenderID(ctx context.Context, actingSenderID int64) (int64, error) {
	if actingSenderID != 0 {
		return actingSenderID, nil
	}
	return c.DefaultSenderID(ctx)
}

// DefaultSenderID returns the default sender contact ID for this client. An
// account-scoped client selects only senders belonging to its account. An All
// Accounts client preserves the identity-wide default sender behavior.
//
// The result is cached after the first successful call, until UpdateDefaultSender
// succeeds through this client or any client sharing its credentials. Transient errors
// are not cached, so subsequent calls retry the identity fetch.
func (c *Client) DefaultSenderID(ctx context.Context) (int64, error) {
	c.senderMu.Lock()
	defer c.senderMu.Unlock()

	senderChanges := c.defaultSenderChanges.Load()
	if c.senderDone && c.senderAt == senderChanges {
		return c.senderID, nil
	}
	c.senderDone = false
	c.senderAt = senderChanges

	identity, err := c.Identity().GetIdentity(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to fetch identity for sender ID: %w", err)
	}
	if identity == nil {
		return 0, ErrAPI(0, "could not fetch identity")
	}

	if c.accountID > 0 {
		for _, sender := range identity.Senders {
			if sender.AccountId == c.accountID && sender.Default {
				c.senderID = sender.Id
				c.senderDone = true
				return c.senderID, nil
			}
		}
		for _, sender := range identity.Senders {
			if sender.AccountId == c.accountID {
				c.senderID = sender.Id
				c.senderDone = true
				return c.senderID, nil
			}
		}
		return 0, ErrNotFound("sender for account", strconv.FormatInt(c.accountID, 10))
	}

	for _, sender := range identity.Senders {
		if sender.Default {
			c.senderID = sender.Id
			c.senderDone = true
			return c.senderID, nil
		}
	}
	if len(identity.Senders) > 0 {
		c.senderID = identity.Senders[0].Id
		c.senderDone = true
		return c.senderID, nil
	}
	if identity.PrimaryContact.Id > 0 {
		c.senderID = identity.PrimaryContact.Id
		c.senderDone = true
		return c.senderID, nil
	}
	return 0, ErrAPI(0, "no sender found in identity")
}
