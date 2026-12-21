package hey

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Idempotency keys: docs/write-consistency.md "Idempotency keys".
//
// Every call of a modelled POST operation that is neither idempotent nor unsigned carries
// an Idempotency-Key: the caller's (RequestOptions.IdempotencyKey), sent as given, or a
// UUIDv7 minted at the call's first send. The client learns from its API origin's
// responses whether that origin honours keys, and while it does, such a create retries
// under its declared retry policy, every attempt carrying the call's one key, unless the
// operation is open-world. While the client does not know yet, a create whose answer was
// lost sends one GetIdentity to find out.

// Support states for the client's API origin.
const (
	supportUnknown int32 = iota
	supportHonoured
	supportNotHonoured
)

// idempotencySupport is what a client knows about its API origin's handling of
// Idempotency-Key: unknown until a response says, for the client's lifetime, shared by
// every client derived from it, never persisted.
type idempotencySupport struct{ state atomic.Int32 }

func (s *idempotencySupport) honoured() bool { return s.state.Load() == supportHonoured }
func (s *idempotencySupport) unknown() bool  { return s.state.Load() == supportUnknown }

// observe reads one API-origin response: Idempotency-Key-Honored: ?1, at any status, makes
// the origin honoured; a 2xx without it makes it not honoured. Nothing else changes it.
func (s *idempotencySupport) observe(resp *http.Response) {
	switch {
	case advertisesKeys(resp.Header):
		s.state.Store(supportHonoured)
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		s.state.Store(supportNotHonoured)
	}
}

// advertisesKeys reports whether h carries Idempotency-Key-Honored: ?1, the structured-field
// true, exactly once.
func advertisesKeys(h http.Header) bool {
	v := h.Values("Idempotency-Key-Honored")
	return len(v) == 1 && strings.TrimSpace(v[0]) == "?1"
}

// keyedCall is one call of a keyed create: its key, whether the SDK minted it, whether
// anything could make the client resend it, and whether it has probed. It rides the call's
// context to every attempt.
type keyedCall struct {
	key        string
	minted     bool
	resendable bool
	probed     atomic.Bool
}

type keyedCallKey struct{}

func keyedCallOf(ctx context.Context) *keyedCall {
	call, _ := ctx.Value(keyedCallKey{}).(*keyedCall)
	return call
}

// withoutKeyedCall masks a call's state from ctx: for the probe, and for the one request
// a refused minted key is resent as, neither of which carries a key. The resend keeps the
// call's createRecord; the probe drops it too (withoutCreate).
func withoutKeyedCall(ctx context.Context) context.Context {
	return context.WithValue(ctx, keyedCallKey{}, (*keyedCall)(nil))
}

// createRecord is a keyed create's one record (docs/write-consistency.md, "The key on other
// errors"): whether a request for the create has gone out, and the key the last one
// carried. The generated loop writes it as each of the call's requests is handed to the
// transport (Sending); the refusal that resends the create without its key clears the key
// (Resend). Nothing else writes it, and nothing infers a send from an attempt number. It
// rides the call's context, the keyless resend's included, and every error the call ends
// with is decided from it (Failed), as is a failure to read the create's answer
// (ResponseFailed).
type createRecord struct {
	mu      sync.Mutex
	wentOut bool
	key     string
	// sending is the request last handed to the transport, so keyedDoer knows a request
	// of the create's own from anything else sent on a context descended from its.
	sending *http.Request
	// callErr is the caller's context's Err: a response's request carries the transport's
	// own context, which the client's timeout ends too, so it cannot tell the caller's
	// cancellation from the client's timeout.
	callErr func() error
}

type createRecordKey struct{}

func createRecordOf(ctx context.Context) *createRecord {
	record, _ := ctx.Value(createRecordKey{}).(*createRecord)
	return record
}

// withoutCreate masks a call's state and record from ctx, for the probe: it is not the
// create.
func withoutCreate(ctx context.Context) context.Context {
	return context.WithValue(withoutKeyedCall(ctx), createRecordKey{}, (*createRecord)(nil))
}

// sent records req, going out now, under the key it carries ("" for the keyless resend).
func (r *createRecord) sent(req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.wentOut, r.key, r.sending = true, idempotencyKeyOf(req.Header), req
}

// refused clears the key the server refused: the create goes on without it.
func (r *createRecord) refused() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.key = ""
}

// carries reports whether req is the request the record last saw go out.
func (r *createRecord) carries(req *http.Request) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sending == req
}

// decide is err, an error the create's call ends with, as the record makes it: left as it
// is while nothing went out; once something did, carrying the key the last request carried
// (none after a refusal) and, as a network error, not retryable.
func (r *createRecord) decide(err error) error {
	r.mu.Lock()
	wentOut, key := r.wentOut, r.key
	r.mu.Unlock()
	if !wentOut {
		return err
	}
	return withCallKey(err, key)
}

// withCallKey is the one place an SDK error is keyed or made not retryable, and it does so
// on a copy: a transport, a credential provider or a shared refresh may hand one error value
// to many calls, and each call's error must carry its own key without changing what another
// call was given. err's *Error gains key, when it carries none yet, and, as a network error,
// is not retryable. An err with no *Error in it gains one only to carry a key, a CodeAPI
// error whose cause it is (AsError). A bare *Error is copied; one wrapped beneath other
// errors is copied beneath a callError, which keeps the whole chain it was found in, so
// errors.As finds the copy and errors.Is still finds everything the original wrapped.
func withCallKey(err error, key string) error {
	var sdkErr *Error
	if !errors.As(err, &sdkErr) {
		if key == "" {
			return err
		}
		keyed := AsError(err)
		keyed.IdempotencyKey = key
		return keyed
	}
	addKey := key != "" && sdkErr.IdempotencyKey == ""
	settle := sdkErr.Code == CodeNetwork && sdkErr.Retryable
	if !addKey && !settle {
		return err
	}
	keyed := *sdkErr
	if addKey {
		keyed.IdempotencyKey = key
	}
	if settle {
		keyed.Retryable = false
	}
	if direct, ok := err.(*Error); ok && direct == sdkErr { //nolint:errorlint // identity, not a walk
		return &keyed
	}
	return &callError{err: err, sdk: &keyed}
}

// callError is a wrapped *Error copied for one call (withCallKey): errors.As finds the copy
// first, and beneath it the chain the original came in, unchanged.
type callError struct {
	err error
	sdk *Error
}

func (e *callError) Error() string { return e.err.Error() }
func (e *callError) Unwrap() error { return e.err }

func (e *callError) As(target any) bool {
	if p, ok := target.(**Error); ok {
		*p = e.sdk
		return true
	}
	return false
}

// mintIdempotencyKey is a lowercase version 7 UUID (RFC 9562) as a structured-field string,
// the UUID between double quotes: the first 48 bits are now in Unix milliseconds, then the
// version, 12 random bits, the variant and 62 more random bits, all read from random.
func mintIdempotencyKey(now time.Time, random io.Reader) string {
	var b [16]byte
	if _, err := io.ReadFull(random, b[6:]); err != nil {
		panic("hey: reading random bytes for an Idempotency-Key: " + err.Error())
	}
	ms := uint64(now.UnixMilli()) // #nosec G115 -- a clock before 1970 is not one to mint by
	for i := 5; i >= 0; i-- {
		b[i] = byte(ms)
		ms >>= 8
	}
	b[6] = b[6]&0x0f | 0x70
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return `"` + h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32] + `"`
}

// validIdempotencyKey reports whether a header can carry v as a key: 1 to 257 characters,
// every one from 0x20-0x7E. The form is the caller's: a bare token and a structured-field
// string both pass, and neither is quoted nor unquoted.
func validIdempotencyKey(v string) bool {
	if len(v) == 0 || len(v) > 257 {
		return false
	}
	for i := 0; i < len(v); i++ {
		if c := v[i]; c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}

// setIdempotencyKey sets the call's key on req, a keyed create's attempt, refusing a
// caller's key no header can carry before anything is sent.
func setIdempotencyKey(req *http.Request) error {
	call := keyedCallOf(req.Context())
	if call == nil || req.Method != http.MethodPost {
		return nil
	}
	if !call.minted && !validIdempotencyKey(call.key) {
		return ErrUsage("an Idempotency-Key is 1 to 257 characters, each from 0x20 to 0x7E")
	}
	req.Header.Set("Idempotency-Key", call.key)
	return nil
}

// sentIdempotencyKey is the Idempotency-Key req sent as a keyed create, or "" for any other
// request.
func sentIdempotencyKey(req *http.Request) string {
	if req == nil || req.Method != http.MethodPost || keyedCallOf(req.Context()) == nil {
		return ""
	}
	return idempotencyKeyOf(req.Header)
}

// errorBodyCode is the top-level "code" string of an error body, or "" when there is none.
func errorBodyCode(body []byte) string {
	var parsed struct {
		Code json.RawMessage `json:"code"`
	}
	if json.Unmarshal(body, &parsed) != nil {
		return ""
	}
	var code string
	if json.Unmarshal(parsed.Code, &code) != nil {
		return ""
	}
	return code
}

// Refusal codes a server that honours keys answers with.
const (
	refusalInProgress     = "idempotency_in_progress"
	refusalOutcomeUnknown = "idempotency_outcome_unknown"
	refusalUnreplayable   = "idempotency_unreplayable"
	refusalKeyExpired     = "idempotency_key_expired"
	refusalUnsupported    = "idempotency_unsupported"
)

// outcomeUnknown is the error a keyed create's refusal maps to when the create may or may
// not have happened, or nil for any other answer.
func outcomeUnknown(resp *http.Response, key string) *Error {
	switch resp.StatusCode {
	case http.StatusConflict, http.StatusGone:
	default:
		return nil
	}
	switch code := errorBodyCode(peekErrorBody(resp)); {
	case resp.StatusCode == http.StatusConflict && (code == refusalOutcomeUnknown || code == refusalUnreplayable),
		resp.StatusCode == http.StatusGone && code == refusalKeyExpired:
	default:
		return nil
	}
	return &Error{
		Code:           CodeOutcomeUnknown,
		Message:        "the create may or may not have happened",
		Hint:           "Check whether it happened, or resend it under the same Idempotency-Key",
		HTTPStatus:     resp.StatusCode,
		RequestID:      resp.Header.Get("X-Request-Id"),
		IdempotencyKey: key,
	}
}

// keyedResponseError is err, the error CheckResponse made of a keyed create's response,
// carrying the key it sent; or the outcome-unknown error its refusal maps to. The key
// goes on a copy (withCallKey).
func keyedResponseError(resp *http.Response, err error, key string) error {
	if key == "" || err == nil {
		return err
	}
	if unknown := outcomeUnknown(resp, key); unknown != nil {
		return unknown
	}
	return withCallKey(err, key)
}

// ambiguousFailure reports whether a transport failure lost an answer: the request may
// have been sent. A failure to connect at all (net/http's dial error, a failed lookup
// included) sent nothing, and the caller's cancellation ends the call.
func ambiguousFailure(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	var opErr *net.OpError
	return !errors.As(err, &opErr) || opErr.Op != "dial"
}

// guardTransportReplay keeps net/http from resending a keyed create on its own. net/http
// treats a request as replayable when its body can be sent again (none, or GetBody set) and
// its header map holds the canonical key "Idempotency-Key", and resends such a request,
// silently, after a reused keep-alive connection fails before an answer: outside the
// client's retry budget, and on an origin not known to honour keys the duplicate the key
// exists to prevent. Only the client's own loop resends a keyed create, counting every
// attempt against the call's policy.
//
// A bodied create loses GetBody, so it is never replayable; the SDK's own loops build every
// attempt afresh, and never follow a write's redirect, GetBody's other reader. A bodiless
// create has nothing to drop, so its key moves to the non-canonical map key
// "idempotency-key". net/http's check reads only the canonical key, and writes header
// names as given, so the bytes on the wire are the same (header names are
// case-insensitive, and HTTP/2 lowercases them anyway).
//
// Anything reading the key back off a request goes through idempotencyKeyOf, which knows
// both spellings.
func guardTransportReplay(req *http.Request) {
	key := idempotencyKeyOf(req.Header)
	if keyedCallOf(req.Context()) == nil || req.Method != http.MethodPost || key == "" {
		return
	}
	req.GetBody = nil
	if req.Body == nil || req.Body == http.NoBody {
		req.Header.Del("Idempotency-Key")
		req.Header[nonCanonicalIdempotencyKey] = []string{key}
	}
}

// nonCanonicalIdempotencyKey is the header map key a bodiless create's key goes under while
// net/http must not replay it (guardTransportReplay).
const nonCanonicalIdempotencyKey = "idempotency-key"

// idempotencyKeyOf is the Idempotency-Key h carries, under either spelling of its map key.
func idempotencyKeyOf(h http.Header) string {
	if key := h.Get("Idempotency-Key"); key != "" {
		return key
	}
	if values := h[nonCanonicalIdempotencyKey]; len(values) > 0 { //nolint:staticcheck // SA1008: the non-canonical key is the point (guardTransportReplay)
		return values[0]
	}
	return ""
}

// idempotencyGate is the client's generated.RetryGate.
type idempotencyGate struct{ c *Client }

// BeginCall takes the caller's key, or mints one, immediately before the call's first
// attempt, and starts the call's createRecord.
func (g idempotencyGate) BeginCall(ctx context.Context, _ string, resendable bool) context.Context {
	call := &keyedCall{resendable: resendable}
	if key := requestOptionsOf(ctx).IdempotencyKey; key != "" {
		call.key = key
	} else {
		call.key = mintIdempotencyKey(time.Now(), rand.Reader)
		call.minted = true
	}
	return context.WithValue(context.WithValue(ctx, keyedCallKey{}, call), createRecordKey{}, &createRecord{callErr: ctx.Err})
}

// Sending records req, one of the create's own requests, as gone out with the key it
// carries, immediately before the generated loop hands it to the transport.
func (g idempotencyGate) Sending(ctx context.Context, req *http.Request) {
	if record := createRecordOf(ctx); record != nil {
		record.sent(req)
	}
}

// Failed is the create's one exit: every error its call ends with, decided from its record
// (createRecord.decide). The caller's own cancellation passes as it is.
func (g idempotencyGate) Failed(ctx context.Context, err error) error {
	record := createRecordOf(ctx)
	if record == nil || record.callerEnded(err) {
		return err
	}
	return record.decide(err)
}

// callerEnded reports whether err is the caller's own cancellation or deadline: the
// caller's context has ended, and err is what ended it.
func (r *createRecord) callerEnded(err error) bool {
	ended := r.callErr()
	return ended != nil && errors.Is(err, ended)
}

// Eligible: a keyed create may be resent while its origin honours keys.
func (g idempotencyGate) Eligible(ctx context.Context) bool {
	return keyedCallOf(ctx) != nil && g.c.idempotency.honoured()
}

// RetryResponse: the 409 a server answers a keyed create with while the key's first attempt
// is still running is resent like a 503. Any other 409 is final.
func (g idempotencyGate) RetryResponse(req *http.Request, resp *http.Response) bool {
	return resp.StatusCode == http.StatusConflict && sentIdempotencyKey(req) != "" &&
		errorBodyCode(peekErrorBody(resp)) == refusalInProgress
}

// Probe sends one GetIdentity through the same client when a keyed create's answer was
// lost while its origin's support is unknown: no key, no Fresh-After, none of the call's
// retries. Only what its answer says about support counts; its body, status and any
// failure are discarded. A call probes at most once, and not when its own context is done
// or the failure sent nothing.
func (g idempotencyGate) Probe(ctx context.Context, _ *http.Request, err error) {
	call := keyedCallOf(ctx)
	if call == nil || !call.resendable || !g.c.idempotency.unknown() || ctx.Err() != nil ||
		!ambiguousFailure(err) || !call.probed.CompareAndSwap(false, true) {
		return
	}
	probeCtx := withoutCreate(WithRequestOptions(ctx, RequestOptions{NoRetry: true, Freshness: FreshnessOmit}))
	probeCtx = context.WithValue(contextWithoutCache(probeCtx), probeKey{}, true)
	if resp, probeErr := g.c.gen.GetIdentity(probeCtx); probeErr == nil && resp != nil && resp.Body != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, MaxErrorBodyBytes))
		_ = resp.Body.Close()
	}
}

// Resend: a 400 idempotency_unsupported refusing the key the SDK minted is sent once more
// without it, as a new request. A caller's key fails as any 400, and so does the refusal of
// an open-world operation, which the generated loop never asks about: it is never sent
// again. The refusal clears the key from the call's record, which the resend keeps: it is
// still the create, so its failure is decided like any other, keyless.
func (g idempotencyGate) Resend(ctx context.Context, req *http.Request, resp *http.Response) (context.Context, bool) {
	call := keyedCallOf(ctx)
	if call == nil || !call.minted || resp.StatusCode != http.StatusBadRequest ||
		idempotencyKeyOf(req.Header) != call.key || errorBodyCode(peekErrorBody(resp)) != refusalUnsupported {
		return ctx, false
	}
	if record := createRecordOf(ctx); record != nil {
		record.refused()
	}
	return withoutKeyedCall(ctx), true
}

// ResponseFailed: a keyed create whose response could not be read or decoded (a body past
// its limit or lost mid-stream, a success that does not decode) fails as the create's
// record decides, the request plainly having gone out: carrying the key it sent, none for
// the keyless resend a refused minted key is sent as, and not retryable as a network error.
// An *Error keeps its type and code; the client's own timeout is the network error; any
// other failure becomes a CodeAPI *Error, the code AsError would give it. Either carries the
// response's status and request id, and the failure as its Cause, so errors.Is still finds
// ErrResponseTooLarge. The caller's own cancellation passes as it is.
func (g idempotencyGate) ResponseFailed(resp *http.Response, err error) error {
	ctx := resp.Request.Context()
	record := createRecordOf(ctx)
	// The answer to the create's own POST: not one to anything else a hook or a refresh
	// sent on a context descended from its. (resp.Request is the transport's request,
	// which need not be the one the record saw go out.)
	if record == nil || err == nil || resp.Request.Method != http.MethodPost || record.callerEnded(err) {
		return err
	}
	var sdkErr *Error
	if !errors.As(err, &sdkErr) {
		var failed *Error
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			failed = networkError(err, g.c.trustedOrigin(ctx))
		} else {
			failed = AsError(err)
		}
		failed.HTTPStatus = resp.StatusCode
		failed.RequestID = resp.Header.Get("X-Request-Id")
		err = failed
	}
	return record.decide(err)
}
