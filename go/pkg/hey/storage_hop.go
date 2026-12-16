package hey

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"sync"
	"time"
)

// The storage hops' bounds. The attachment upload's PUT to its signed storage URL and a
// blob read (GetBlob, DownloadBlob) — whose answer HEY hands to a signed storage URL, or
// sends itself — are bounded wherever no bytes move and never as a whole, so a large file
// on a slow link still goes. Both bounds are the hop's watchdog (hopBoundTransport), so
// they hold whatever transport settings the process installed: the connect budget covers
// everything before the hop has a connection (dial, proxy CONNECT, TLS handshake), and the
// stall bound the rest — the request body, the wait for the answer once it is sent, and the
// answer's body.
const (
	// storageConnectBudget is how long a hop off HEY's origin may take to get a
	// connection: the dial, a proxy's CONNECT and the TLS handshake together. Bounds the
	// process's transport sets of its own (http.DefaultTransport's 30 s dial and 10 s
	// handshake, unless it changed them) still apply within it.
	storageConnectBudget = 40 * time.Second
	// storageStallTimeout is how long a storage hop may go with no bytes moving before it
	// fails as a network timeout: no request-body bytes taken by the transport, no answer
	// once the request is sent, or no answer-body bytes delivered.
	storageStallTimeout = 2 * time.Minute
)

// newStorageTransport is the transport a hop off HEY's origin goes on — an attachment
// upload's PUT, a blob read's hop to storage — whatever transport the caller gave: a clone
// of the SDK's default transport, and so of http.DefaultTransport, left as the process set
// it. Its dialer (DialContext, or a legacy Dial), its TLS hooks and settings, its proxy and
// its timeouts are the process's connection policy, and the storage hop keeps them all; the
// SDK's own bounds are the watchdog's, which hold whatever dialer is installed.
//
// One setting is the hop's own. HTTP/2 shares a connection between requests to one host,
// and a write blocked on it holds up every stream's frames, including the ones that end a
// stalled stream: the watchdog fails the hop, but only a write bound closes the connection,
// which the next hop to that host would otherwise be handed. So a connection whose writes
// stop for the stall bound is closed, unless the process set a write bound of its own; the
// rest of its HTTP/2 configuration is kept.
func newStorageTransport() http.RoundTripper {
	t := newDefaultTransport().(*http.Transport)
	h2 := &http.HTTP2Config{}
	if t.HTTP2 != nil {
		*h2 = *t.HTTP2
	}
	if h2.WriteByteTimeout == 0 {
		h2.WriteByteTimeout = storageStallTimeout
	}
	t.HTTP2 = h2
	return t
}

// storagePhase is how far a hop has got. Phases only advance: net/http can report the
// request written after the answer has arrived (an early answer), which must not move the
// phase back.
type storagePhase int

const (
	phaseConnecting storagePhase = iota
	phaseSending
	phaseAwaiting
	phaseReceiving
)

// hopKind is which transfer a hop belongs to, for the phases' names.
type hopKind int

const (
	hopUpload hopKind = iota
	hopDownload
)

func (p storagePhase) describe(kind hopKind) string {
	switch p {
	case phaseConnecting:
		return "connecting to the storage service"
	case phaseSending:
		if kind == hopUpload {
			return "sending the file"
		}
		return "sending the request"
	case phaseAwaiting:
		return "waiting for the storage service to answer"
	default:
		if kind == hopUpload {
			return "reading the storage service's answer"
		}
		return "receiving the file"
	}
}

// storageTimeoutError is why a storage hop was given up: no bytes moved for after while it
// was in phase (the watchdog's stall); with connect set, no connection within the connect
// budget, after; with after zero, one of the transport's own bounds (a dial or TLS
// handshake timeout the process's transport sets) lapsing in phase; or, with api set, HEY
// not answering a blob read within the client's timeout. It is a net.Error whose Timeout is
// true. A storage bound is neither context.Canceled nor context.DeadlineExceeded: the caller
// cancelled nothing and set no deadline. HEY not answering within the client's timeout (api)
// is context.DeadlineExceeded, as that timeout lapsing is on any API request. It names no
// URL.
type storageTimeoutError struct {
	phase   storagePhase
	kind    hopKind
	after   time.Duration
	api     bool
	connect bool
}

func (e *storageTimeoutError) Error() string {
	switch {
	case e.api:
		return fmt.Sprintf("timed out: HEY did not answer within %s", e.after)
	case e.connect:
		return fmt.Sprintf("timed out after %s while %s", e.after, e.phase.describe(e.kind))
	case e.after > 0:
		return fmt.Sprintf("stalled: no bytes moved for %s while %s", e.after, e.phase.describe(e.kind))
	}
	return "timed out while " + e.phase.describe(e.kind)
}

func (e *storageTimeoutError) Timeout() bool   { return true }
func (e *storageTimeoutError) Temporary() bool { return true }

// Is makes HEY's silence within the client's timeout context.DeadlineExceeded, as net/http's
// Client.Timeout is on every other API request.
func (e *storageTimeoutError) Is(target error) bool {
	return e.api && target == context.DeadlineExceeded
}

// hopWatchdog fails one hop when no bytes move for the stall bound: it cancels the hop's
// context with a *storageTimeoutError naming the phase. Progress re-arms it. Time spent
// reading the caller's source or writing to the caller's destination is not counted
// (pause/resume), so a slow source or sink is never taken for a stalled network: what it
// times is the transport holding bytes without asking for more, or the far end not
// answering or not sending. It runs from before the connection is made until the answer's
// body is closed. Until the hop has a connection it is held to the connect budget, from
// the hop's start, whatever moves; from then on it bounds no phase as a whole.
//
// A hop to HEY itself (a blob read's first hop, or a redirect back to HEY's origin) keeps
// the client's timeout until the answer arrives, as every API request does, and only its
// body — which can be the file, when HEY sends it rather than a redirect — is held to the
// stall bound.
type hopWatchdog struct {
	parent context.Context
	cancel context.CancelCauseFunc
	stall  time.Duration
	kind   hopKind
	// api is set on a hop to HEY: deadline (the client's timeout, or none) bounds it until
	// the answer, and progress before then counts for nothing.
	api      bool
	deadline time.Duration
	// connect is the budget a hop off HEY's origin has to get a connection; zero for none.
	connect time.Duration

	mu       sync.Mutex
	timer    *time.Timer
	start    time.Time
	last     time.Time // the last progress, shifted past time spent in the caller's I/O
	pausedAt time.Time // when the caller's read or write began; zero when none
	phase    storagePhase
	stopped  bool
}

func startHopWatchdog(ctx context.Context, kind hopKind, stall, connect time.Duration, api bool, deadline time.Duration) (context.Context, *hopWatchdog) {
	hop, cancel := context.WithCancelCause(ctx)
	now := time.Now()
	w := &hopWatchdog{parent: ctx, cancel: cancel, stall: stall, kind: kind, api: api, deadline: deadline, start: now, last: now}
	if !api {
		w.connect = connect
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	switch {
	case w.connecting():
		w.timer = time.AfterFunc(connect, w.fire)
	case !api:
		w.timer = time.AfterFunc(stall, w.fire)
	case deadline > 0:
		w.timer = time.AfterFunc(deadline, w.fire)
	default:
		// No bound until the answer arrives, as for the API request it is.
		w.timer = time.AfterFunc(time.Hour, w.fire)
		w.timer.Stop()
	}
	return hop, w
}

// fire runs when the timer lapses. Progress only moves last, so the timer is re-armed here
// for what remains when there was some. A stall is recorded only while the caller's context
// is live: once it is done, its own error stands.
func (w *hopWatchdog) fire() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped || !w.pausedAt.IsZero() || w.parent.Err() != nil {
		return
	}
	if w.api && w.phase < phaseReceiving {
		if remaining := w.deadline - time.Since(w.start); remaining > 0 {
			w.timer.Reset(remaining)
			return
		}
		w.stopped = true
		w.cancel(&storageTimeoutError{phase: w.phase, kind: w.kind, after: w.deadline, api: true})
		return
	}
	if w.connecting() {
		if remaining := w.connect - time.Since(w.start); remaining > 0 {
			w.timer.Reset(remaining)
			return
		}
		w.stopped = true
		w.cancel(&storageTimeoutError{phase: w.phase, kind: w.kind, after: w.connect, connect: true})
		return
	}
	if remaining := w.stall - time.Since(w.last); remaining > 0 {
		w.timer.Reset(remaining)
		return
	}
	w.stopped = true
	w.cancel(&storageTimeoutError{phase: w.phase, kind: w.kind, after: w.stall})
}

// connecting is whether the hop is still getting its connection under the connect budget.
// The caller holds mu.
func (w *hopWatchdog) connecting() bool {
	return w.connect > 0 && w.phase == phaseConnecting
}

// progress records bytes moving. Before HEY's answer, a hop to HEY is under its deadline,
// which progress does not move.
func (w *hopWatchdog) progress() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.api || w.phase >= phaseReceiving {
		w.last = time.Now()
	}
}

// enter records the hop reaching phase, which counts as progress. A phase it has already
// passed is ignored. Reaching the answer moves a hop to HEY from its deadline to the stall
// bound, and getting a connection moves a hop off HEY's origin from the connect budget to
// it.
func (w *hopWatchdog) enter(phase storagePhase) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if phase <= w.phase {
		return
	}
	wasConnecting := w.connecting()
	w.phase = phase
	w.last = time.Now()
	if phase >= phaseReceiving {
		// A source read still under way (net/http writing on after an early answer) no
		// longer holds the clock: the answer is what's awaited.
		w.pausedAt = time.Time{}
		if !w.stopped {
			w.timer.Reset(w.stall)
		}
	} else if wasConnecting && !w.stopped {
		w.timer.Reset(w.stall)
	}
}

// current is the phase the hop is in.
func (w *hopWatchdog) current() storagePhase {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.phase
}

// pauseSource stops the clock while the caller's source is read. Once the answer has
// arrived the request body no longer holds the hop up, so a source read then (net/http
// still writing after an early answer) pauses nothing.
func (w *hopWatchdog) pauseSource() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.phase < phaseReceiving {
		w.pausedAt = time.Now()
	}
}

// pauseSink stops the clock while the caller's destination takes what the hop delivered.
func (w *hopWatchdog) pauseSink() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pausedAt = time.Now()
}

// resume restarts the clock after the caller's read or write: from now when a read
// yielded bytes (the transport has just taken them), else from where it stood, less the
// time spent in the caller's I/O.
func (w *hopWatchdog) resume(yielded bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	counts := !w.api || w.phase >= phaseReceiving
	if w.pausedAt.IsZero() {
		if yielded && counts {
			w.last = time.Now()
		}
		return
	}
	if yielded && counts {
		w.last = time.Now()
	} else {
		w.last = w.last.Add(time.Since(w.pausedAt))
		w.start = w.start.Add(time.Since(w.pausedAt))
	}
	w.pausedAt = time.Time{}
	if w.stopped {
		return
	}
	if w.api && w.phase < phaseReceiving {
		if w.deadline > 0 {
			w.timer.Reset(max(w.deadline-time.Since(w.start), 0))
		}
		return
	}
	if w.connecting() {
		w.timer.Reset(max(w.connect-time.Since(w.start), 0))
		return
	}
	w.timer.Reset(max(w.stall-time.Since(w.last), 0))
}

// stop ends the watchdog and releases the hop's context.
func (w *hopWatchdog) stop() {
	w.mu.Lock()
	w.stopped = true
	w.timer.Stop()
	w.mu.Unlock()
	w.cancel(nil)
}

// timedOut is the bound that ended the hop whose context is hop, if one did.
func timedOut(hop context.Context) *storageTimeoutError {
	var s *storageTimeoutError
	if errors.As(context.Cause(hop), &s) {
		return s
	}
	return nil
}

// stallSource is the request body as the transport sees it: the clock stops while the
// caller's source is read and restarts when the read returns.
type stallSource struct {
	rc io.ReadCloser
	w  *hopWatchdog
}

func (s *stallSource) Read(p []byte) (n int, err error) {
	s.w.pauseSource()
	defer func() { s.w.resume(n > 0) }()
	return s.rc.Read(p)
}

func (s *stallSource) Close() error { return s.rc.Close() }

// hopBody is the answer's body: every byte it delivers is progress, a read the watchdog
// ended fails with the bound that ended it rather than as a cancellation, and closing it
// ends the watchdog. delivered counts the bytes it has handed the reader.
type hopBody struct {
	rc        io.ReadCloser
	hop       context.Context
	w         *hopWatchdog
	once      sync.Once
	delivered int64
}

func (b *hopBody) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	if n > 0 {
		b.delivered += int64(n)
		b.w.progress()
	}
	if err != nil && !errors.Is(err, io.EOF) {
		if bound := timedOut(b.hop); bound != nil {
			err = bound
		}
	}
	return n, err
}

func (b *hopBody) Close() error {
	err := b.rc.Close()
	b.once.Do(b.w.stop)
	return err
}

// sinkWriter is the caller's destination as a streamed blob read writes to it: the clock
// stops while it takes the bytes, so a slow disk is never taken for a stalled network.
type sinkWriter struct {
	w  io.Writer
	wd *hopWatchdog
}

func (s *sinkWriter) Write(p []byte) (int, error) {
	s.wd.pauseSink()
	defer s.wd.resume(false)
	return s.w.Write(p)
}

// watchedSink is destination with the clock stopped while it writes, when body is a hop's
// answer the watchdog watches, else destination itself.
func watchedSink(body io.ReadCloser, destination io.Writer) io.Writer {
	if b, ok := body.(*hopBody); ok {
		return &sinkWriter{w: destination, wd: b.w}
	}
	return destination
}

// hopBoundTransport bounds each hop of a storage transfer — the attachment upload's PUT, a
// blob read and the redirect HEY answers it with — by phase rather than as a whole: the
// client it sits under has no Timeout, which would cut a large transfer on a slow link at
// the client's timeout. A hop the redirect policy took off HEY's origin (every hop of the
// upload, the storage hop of a blob read) is held to the stall bound from its first byte;
// a hop to HEY keeps apiTimeout until HEY answers, and its body, which can be the file, is
// held to the stall bound.
type hopBoundTransport struct {
	inner      http.RoundTripper
	apiTimeout time.Duration
	stall      time.Duration
	connect    time.Duration
	kind       hopKind
}

func (t *hopBoundTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	state := redirectStateFromContext(req.Context())
	api := state == nil || !state.unauthenticated
	hop, watchdog := startHopWatchdog(req.Context(), t.kind, t.stall, t.connect, api, t.apiTimeout)
	trace := &httptrace.ClientTrace{
		GotConn:      func(httptrace.GotConnInfo) { watchdog.enter(phaseSending) },
		WroteRequest: func(httptrace.WroteRequestInfo) { watchdog.enter(phaseAwaiting) },
	}
	binding := &hopBinding{hop: hop, trace: trace}
	sent := req.WithContext(context.WithValue(httptrace.WithClientTrace(hop, trace), hopBindingKey{}, binding))
	if req.Body != nil && req.Body != http.NoBody {
		sent.Body = &stallSource{rc: req.Body, w: watchdog}
		// net/http asks GetBody for a fresh body to send again (an HTTP/2 stream the server
		// refused, a connection lost before the request was written): it is watched too, or
		// a resend that moves steadily would stall at the bound.
		if getBody := req.GetBody; getBody != nil {
			sent.GetBody = func() (io.ReadCloser, error) {
				body, err := getBody()
				if err != nil || body == nil || body == http.NoBody {
					return body, err
				}
				return &stallSource{rc: body, w: watchdog}, nil
			}
		}
	}
	resp, err := t.inner.RoundTrip(sent)
	if err != nil {
		bound := timedOut(hop)
		// A bound of the transport's own (a dial or TLS handshake timeout the process's
		// transport sets) is named the same way, rather than as a deadline the caller never
		// set. One the caller's context set is
		// the caller's.
		if bound == nil && !api && req.Context().Err() == nil {
			if stand, _ := classifyFailure(err); stand.timeout || errors.Is(stand.sentinel, context.DeadlineExceeded) {
				bound = &storageTimeoutError{phase: watchdog.current(), kind: t.kind}
			}
		}
		watchdog.stop()
		if bound != nil {
			return nil, bound
		}
		return nil, err
	}
	watchdog.enter(phaseReceiving)
	if resp.Body == nil {
		// A transport of the caller's may answer with no body at all, which net/http
		// makes empty only once this returns: there is nothing to watch.
		watchdog.stop()
		return resp, nil
	}
	resp.Body = &hopBody{rc: resp.Body, hop: hop, w: watchdog}
	return resp, nil
}

// hopBindingKey carries a hop's hopBinding on the request the watchdog sends.
type hopBindingKey struct{}

// hopBinding is what ties a request to its hop's watchdog: the hop's context, which the
// watchdog cancels, and the trace that reports the hop's phases.
type hopBinding struct {
	hop   context.Context
	trace *httptrace.ClientTrace
}

// keepHop is the context a request whose context was sent is to go on beneath a hook that
// handed back replaced: replaced itself, still bound to the hop's watchdog. A hook may
// return a context of its own (loggingTransport): a fresh one carries neither the hop's
// cancellation nor its trace, and one with the cancellation taken off
// (context.WithoutCancel) carries the trace alone, either leaving a silent storage service
// unbounded under a client with no timeout. The replacement stays the hook's, and is
// ended with the hop whatever it carries; the trace goes back on only where it is gone,
// so the phases are not reported twice.
func keepHop(sent, replaced context.Context) context.Context {
	binding, _ := sent.Value(hopBindingKey{}).(*hopBinding)
	if binding == nil {
		return replaced
	}
	bound, cancel := context.WithCancelCause(replaced)
	// The watchdog always ends the hop's context, when the hop fails or its body closes,
	// so this runs, and releases bound, once the hop is over.
	context.AfterFunc(binding.hop, func() { cancel(context.Cause(binding.hop)) })
	if replaced.Value(hopBindingKey{}) == binding {
		return bound
	}
	bound = httptrace.WithClientTrace(bound, binding.trace)
	return context.WithValue(bound, hopBindingKey{}, binding)
}

// storageTransferKey marks a storage transfer: a blob read, whose hops go on storageClient,
// or the attachment upload's PUT.
type storageTransferKey struct{}

// markStorageTransfer marks ctx as a storage transfer, bounded by phase rather than as a
// whole: a blob read, a file which may come from HEY or the storage service it redirects
// to, or the attachment upload's PUT. Its hops off HEY's origin go on the storage
// transport (credentialStrippingTransport.storage).
func markStorageTransfer(ctx context.Context) context.Context {
	return context.WithValue(ctx, storageTransferKey{}, true)
}

func isStorageTransfer(ctx context.Context) bool {
	v, _ := ctx.Value(storageTransferKey{}).(bool)
	return v
}

// storageClient is the client a storage transfer goes on: c's own, redirect policy,
// transports and all, with no Timeout and each hop bounded by hopBoundTransport instead.
func (c *Client) storageClient(kind hopKind) *http.Client {
	client := *c.httpClient
	client.Timeout = 0
	client.Transport = &hopBoundTransport{
		inner:      c.httpClient.Transport,
		apiTimeout: c.httpClient.Timeout,
		stall:      c.storageStallLimit(),
		connect:    c.storageConnectLimit(),
		kind:       kind,
	}
	return &client
}

func (c *Client) storageStallLimit() time.Duration {
	if c.storageStall > 0 {
		return c.storageStall
	}
	return storageStallTimeout
}

func (c *Client) storageConnectLimit() time.Duration {
	if c.storageConnect > 0 {
		return c.storageConnect
	}
	return storageConnectBudget
}

// bodyDelivered is how many bytes body, a hop's answer, has handed its reader; 0 for a
// body the watchdog does not watch.
func bodyDelivered(body io.ReadCloser) int64 {
	if b, ok := body.(*hopBody); ok {
		return b.delivered
	}
	return 0
}

// storageTimeout is the network error for a storage transfer a bound ended, built from the
// bound alone, or nil when none did. origin is what the error names the far end by, asked
// only once the error is known to be a bound's.
func storageTimeout(err error, origin func() string, retryable bool) *Error {
	var bound *storageTimeoutError
	if !findInTree(err, func(e error) bool {
		b, ok := e.(*storageTimeoutError) //nolint:errorlint // one node of a bounded walk
		bound = b
		return ok
	}) {
		return nil
	}
	what := "The download from "
	if bound.kind == hopUpload {
		what = "The upload to "
	}
	return &Error{
		Code:      CodeNetwork,
		Message:   "Network timeout",
		Hint:      what + origin() + " " + bound.Error(),
		Retryable: retryable,
		Cause:     bound,
	}
}

// answeredURL is the URL resp answers, as its origin is named: the hop's, after a
// redirect. A transport of the caller's may leave resp.Request unset, which net/http
// does not fill in; the request sent stands in for it.
func answeredURL(resp *http.Response, req *http.Request) string {
	if resp != nil && resp.Request != nil && resp.Request.URL != nil {
		return resp.Request.URL.String()
	}
	return req.URL.String()
}

// failedURL is the URL a failed request failed on: the hop's, after a redirect.
func failedURL(err error, req *http.Request) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.URL
	}
	return req.URL.String()
}
