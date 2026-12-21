package hey

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// CheckResponse converts HTTP response errors to SDK errors for non-2xx responses.
// It is exported for use by conformance testing and consumers using the raw generated client.
//
// A 422's error carries the reasons HEY gave (Error.FieldErrors), read from the body. A 403
// whose body is {"error": "sudo_required"} is CodeSudoRequired, not CodeForbidden: the remedy is
// IdentityService.CreateSudoSession and the call again, not giving up. That 403's body, and any
// other error status's but a 422's, is read for an RFC 6749 refusal, which HEY's token endpoint
// answers with: its error_description becomes the message and its error the OAuthCode, while
// the error's code, status and retryability stay the status's. Either way the body is left
// for the caller to read again. A response from anywhere but HEY — a redirect's hop, the
// attachment upload's storage request — is converted by its status alone.
//
// Two answers depend on the call the response belongs to, read off its request's context
// (docs/write-consistency.md). A keyed create's error carries the Idempotency-Key it sent
// (Error.IdempotencyKey), and its 409 or 410 refusal saying the outcome is unknown is
// CodeOutcomeUnknown. A GET or HEAD made with FreshnessRequire whose response is a success
// is a *NotConfirmedError unless HEY answered Freshness: fresh.
//
// Converting the response is all this does. Of what the model says about an operation, the
// generated client honours that a 401 on an unsigned one is its answer, and that a
// no-redirect one follows no redirect when its Doer is an *http.Client; leaving an unsigned
// operation's credentials off is a request editor's to do, and only the Client's own does.
func CheckResponse(resp *http.Response) error {
	err := checkResponse(resp)
	if resp == nil {
		return err
	}
	if key := sentIdempotencyKey(resp.Request); key != "" {
		return keyedResponseError(resp, err, key)
	}
	if err == nil {
		return notConfirmed(resp)
	}
	return err
}

// answerError is the one way a convenience makes an error of a response it reads itself, in
// place of CheckResponse: a redirect it takes as a refusal, a 409 it words, a status that
// acknowledges nothing. e is the error it built, fresh for this call. It gains the request id
// HEY answered with and, when resp answers a keyed create, the Idempotency-Key that request
// carried, read off resp.Request as CheckResponse reads it, so the key does not depend on
// where in the call the error is built (docs/write-consistency.md, "The key on other
// errors"). A keyed create's refusal that leaves the outcome unknown is that error instead
// (outcomeUnknown). Only the core reads a response's request id or a request's key, which
// TestOnlyAnswerErrorKeysAResponse holds every other file of the package to.
func answerError(resp *http.Response, e *Error) *Error {
	if resp == nil {
		return e
	}
	key := sentIdempotencyKey(resp.Request)
	if key != "" {
		if unknown := outcomeUnknown(resp, key); unknown != nil {
			return unknown
		}
	}
	if e.RequestID == "" {
		e.RequestID = resp.Header.Get("X-Request-Id")
	}
	if e.IdempotencyKey == "" {
		e.IdempotencyKey = key
	}
	return e
}

// formAnswerError is answerError for a browser form's answer (submitForm, submitMultipart),
// which carries no key: e gains the request id HEY answered with.
func formAnswerError(resp *FormResponse, e *Error) *Error {
	if resp != nil && e.RequestID == "" {
		e.RequestID = resp.RequestID
	}
	return e
}

// checkResponse is CheckResponse's conversion of a response by its status and body alone.
func checkResponse(resp *http.Response) error {
	if resp != nil && !answeredByHEY(resp) {
		// A storage service's refusal is a document of its own, and one that echoes the
		// signature it refused would carry it into the message: its status says it all.
		return statusError(resp)
	}
	if resp != nil && resp.StatusCode == http.StatusUnprocessableEntity {
		e := validationFromBody(peekErrorBody(resp))
		e.RequestID = resp.Header.Get("X-Request-Id")
		return e
	}
	if resp != nil && resp.StatusCode == http.StatusForbidden && asksForSudo(peekErrorBody(resp)) {
		e := &Error{
			Code: CodeSudoRequired, Message: "HEY needs your password for this", HTTPStatus: http.StatusForbidden,
			RequestID: resp.Header.Get("X-Request-Id"),
		}
		describeRefusal(e, peekErrorBody(resp))
		return e
	}
	err := statusError(resp)
	if e, ok := err.(*Error); ok {
		describeRefusal(e, peekErrorBody(resp))
	}
	return err
}

// asksForSudo reports a 403 body that is HEY's {"error": "sudo_required"}: the page is
// behind sudo and the session is out of it, rather than the person not being allowed.
func asksForSudo(body []byte) bool {
	var refusal struct {
		Error string `json:"error"`
	}
	return json.Unmarshal(body, &refusal) == nil && refusal.Error == "sudo_required"
}

// answeredByHEY reports a response to a request the SDK built for HEY, whose body is
// HEY's to describe a failure with: not a hop's answer, which comes from wherever the
// redirect pointed, nor a projected request's, the storage service's own.
func answeredByHEY(resp *http.Response) bool {
	if resp.Request == nil {
		return true
	}
	// The request's context is read for the mark it carries (isProjectedRequest), not
	// carried on.
	projected, _ := resp.Request.Context().Value(projectedRequestKey{}).(bool)
	return !isHop(resp.Request) && !projected
}

// describeRefusal gives e the words of an RFC 6749 refusal in body,
// {"error": "<code>", "error_description": "<sentence>"}: the description as its message
// and the code as its OAuthCode. A body without a description to show is no such refusal —
// HEY's other errors send {"error": ...}, {"errors": [...]} or {"message": ...} — and leaves
// e as the status made it.
func describeRefusal(e *Error, body []byte) {
	var refusal struct {
		Error       json.RawMessage `json:"error"`
		Description json.RawMessage `json:"error_description"`
	}
	var description string
	if json.Unmarshal(body, &refusal) != nil || json.Unmarshal(refusal.Description, &description) != nil ||
		strings.TrimSpace(description) == "" {
		return
	}
	e.Message = truncateString(description, MaxErrorMessageBytes)
	_ = json.Unmarshal(refusal.Error, &e.OAuthCode)
}

// statusError is the error CheckResponse builds from the status and headers alone, without
// reading the body: the transport's body cap names it for a refused error body
// (bodyLimitTransport) before anything has read that body.
func statusError(resp *http.Response) error {
	if resp == nil {
		return nil
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	requestID := resp.Header.Get("X-Request-Id")

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return &Error{Code: CodeAuth, Message: "authentication required", HTTPStatus: 401, RequestID: requestID}
	case http.StatusForbidden:
		// A read-only OAuth token can GET but not mutate: tell the caller why,
		// the same way the raw request path does (see doRequest).
		if resp.Request != nil && resp.Request.Method != http.MethodGet {
			e := ErrForbiddenScope()
			e.RequestID = requestID
			return e
		}
		return &Error{Code: CodeForbidden, Message: "access denied", HTTPStatus: 403, RequestID: requestID}
	case http.StatusNotFound:
		return &Error{Code: CodeNotFound, Message: "resource not found", HTTPStatus: 404, RequestID: requestID}
	case http.StatusUnprocessableEntity:
		return &Error{Code: CodeValidation, Message: "validation error", HTTPStatus: 422, RequestID: requestID}
	case http.StatusTooManyRequests:
		return &Error{Code: CodeRateLimit, Message: "rate limited - try again later", HTTPStatus: 429, Retryable: true, RequestID: requestID}
	default:
		retryable := resp.StatusCode >= 500 && resp.StatusCode < 600
		// The status by its number and standard text: an HTTP/1.1 reason phrase is whatever
		// the answering server or a proxy chose to send, and a storage service's can echo the
		// signature it refused.
		status := strings.TrimSpace(fmt.Sprintf("%d %s", resp.StatusCode, http.StatusText(resp.StatusCode)))
		return &Error{Code: CodeAPI, Message: "API error: " + status, HTTPStatus: resp.StatusCode, Retryable: retryable, RequestID: requestID}
	}
}

// peekErrorBody reads up to MaxErrorBodyBytes of an error response's body and puts what it
// read back in front of the rest, so a caller that reads the body after CheckResponse
// still reads all of it. The generated parsers hand the body back the same way once they
// have read it. A body that will not read is no body.
func peekErrorBody(resp *http.Response) []byte {
	if resp.Body == nil || resp.Body == http.NoBody {
		return nil
	}
	read, _ := io.ReadAll(io.LimitReader(resp.Body, MaxErrorBodyBytes))
	resp.Body = readCloser{Reader: io.MultiReader(bytes.NewReader(read), resp.Body), Closer: resp.Body}
	return read
}

// readCloser reads from one reader and closes another: a body put back together in front
// of the one it was read from still closes that one.
type readCloser struct {
	io.Reader
	io.Closer
}

// checkResponseEmptyOn converts HTTP response errors to SDK errors, but treats the
// specified status codes as "empty" rather than error. Used for operations like
// GetOngoingTimeTrack where 404 means "no active track" rather than "resource not found"
// (ADR-004). An empty answer maps to success, so a read made with FreshnessRequire still
// fails as not confirmed unless HEY answered it Freshness: fresh (notConfirmed).
func checkResponseEmptyOn(resp *http.Response, emptyOnCodes []int) error {
	if resp == nil {
		return nil
	}
	for _, code := range emptyOnCodes {
		if resp.StatusCode == code {
			return notConfirmed(resp)
		}
	}
	return CheckResponse(resp)
}

// ListMeta contains pagination metadata from list operations.
type ListMeta struct {
	// TotalCount is the total number of items available (from X-Total-Count header).
	// Zero if the header was not present or could not be parsed.
	TotalCount int `json:"total_count"`
}

// instrument runs a service call inside the gating and hook lifecycle every operation shares,
// so wrappers only have to say what they do.
func (c *Client) instrument(ctx context.Context, op OperationInfo, fn func(context.Context) error) (err error) {
	if gater, ok := c.hooks.(GatingHooks); ok {
		if ctx, err = gater.OnOperationGate(ctx, op); err != nil {
			return err
		}
	}

	start := time.Now()
	ctx = c.hooks.OnOperationStart(ctx, op)
	defer func() { c.hooks.OnOperationEnd(ctx, op, err, time.Since(start)) }()

	return fn(ctx)
}

// gen returns the shared generated client, initializing it on first use.
func (c *Client) genClient() *generated.ClientWithResponses {
	c.initGeneratedClient()
	return c.gen
}

// joinIDs renders ids for endpoints that take posting_ids as a comma-joined query parameter.
func joinIDs(ids []int64) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.FormatInt(id, 10))
	}
	return strings.Join(parts, ",")
}

// mapSlice converts each element of in with f. A nil in stays nil — HEY sent no list — and
// any other in, empty included, comes back non-nil, so a `[]` HEY sent marshals back as `[]`
// rather than null.
func mapSlice[G, T any](in []G, f func(G) T) []T {
	if in == nil {
		return nil
	}
	out := make([]T, len(in))
	for i, item := range in {
		out[i] = f(item)
	}
	return out
}

// appendKept appends src to dst the way append does, except that an empty but non-nil src
// leaves dst non-nil: pages that each sent `[]` gather into `[]`, not nil.
func appendKept[T any](dst, src []T) []T {
	if dst == nil && src != nil {
		dst = make([]T, 0, len(src))
	}
	return append(dst, src...)
}
