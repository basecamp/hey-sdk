package hey

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// projectingDoer hands the generated client a transport failure with every URL in it
// projected, as networkError does on the hand-written paths. net/http's *url.Error names
// the URL it failed on, which after a redirect is the hop's — a signed storage URL, as
// likely as not — and the generated client returns the error as it got it, so without
// this the signed query reached the caller's error and every rendering of it. A hop is
// projected to its origin whatever host it lands on (hopOrigin). The
// projection keeps the *url.Error, its net.Error flags and the context sentinels it
// wrapped, so the retry loop and a caller's errors.As and errors.Is classify it as before.
type projectingDoer struct {
	inner  generated.HttpRequestDoer
	client *Client
}

func (d *projectingDoer) Do(req *http.Request) (*http.Response, error) {
	resp, err := d.inner.Do(req)
	if err != nil {
		err = redactTransportError(err, hopOrigin(d.client.trustedOrigin(req.Context()), req, err))
	}
	return resp, err
}

// keyedDoer hands the generated client a keyed create's raw transport failure, the
// client's own timeout among them, as the SDK's network error, so the create's one exit
// (idempotencyGate.Failed) has an *Error to decide on. It decides nothing itself: no key,
// and the error as retryable as networkError makes it. An SDK error a transport below
// returned, the caller's own cancellation or deadline, and any request that is not one the
// create's record saw go out pass through as projectingDoer left them.
type keyedDoer struct {
	inner  generated.HttpRequestDoer
	client *Client
}

func (d *keyedDoer) Do(req *http.Request) (*http.Response, error) {
	resp, err := d.inner.Do(req)
	if err == nil || req.Context().Err() != nil {
		return resp, err
	}
	if record := createRecordOf(req.Context()); record == nil || !record.carries(req) {
		return resp, err
	}
	var sdkErr *Error
	if errors.As(err, &sdkErr) {
		return resp, err
	}
	return resp, networkError(err, hopOrigin(d.client.trustedOrigin(req.Context()), req, err))
}

// cachingDoer sends the generated client's requests through the response cache the way
// singleRequest does for hand-written ones: a GET whose URL and credentials have a cached
// body goes out conditional on its ETag, a 304 is answered from the cache under the headers
// stored with the body, and a fresh 200 bearing an ETag replaces what was stored. Only JSON API reads participate: form and
// document representations pass through untouched, as does any request whose context
// bypasses the cache and any request without an Authorization header to key by.
type cachingDoer struct {
	client *Client
}

func (d *cachingDoer) Do(req *http.Request) (*http.Response, error) {
	c := d.client
	authorization := req.Header.Get("Authorization")
	if req.Method != http.MethodGet || authorization == "" ||
		req.Header.Get("Accept") != "application/json" || noCacheFromContext(req.Context()) {
		return c.httpClient.Do(req)
	}

	// The request goes out conditional only when the cache can answer the 304 it may
	// draw: an ETag without its body, or a body the current buffer bound would refuse,
	// is no better than a miss.
	// An entry an older SDK wrote without its headers would answer the 304 without the
	// Link and X-Total-Count of the page it holds, so it is a miss too.
	key := c.cache.Key(req.URL.String(), authorization)
	var cached []byte
	var cachedHeader http.Header
	etag, body, header, ok := c.cache.lookup(key)
	if ok && int64(len(body)) <= c.bufferBound(req) {
		cached, cachedHeader = body, header
		req.Header.Set("If-None-Match", etag)
		c.logger.Debug("cache conditional request", "etag", etag)
	}

	// The generated client sends every attempt with a redirect state of its own; a
	// request from anywhere else is given one here.
	redirected := redirectStateFromContext(req.Context())
	if redirected == nil {
		var ctx context.Context
		ctx, redirected = contextWithRedirectState(req.Context())
		req = req.WithContext(ctx)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return resp, err
	}

	// An answer reached through a redirect is another URL's: the entry keyed by the one
	// asked for can neither stand in for it nor be replaced by it.
	if redirected.followed {
		return resp, nil
	}

	switch {
	case resp.StatusCode == http.StatusNotModified && cached != nil:
		c.logger.Debug("cache hit", "status", 304)
		_ = resp.Body.Close()
		header := revalidatedHeaders(cachedHeader, resp.Header)
		_ = c.cache.revalidate(key, etag, revalidatedETag(etag, resp.Header), header)
		return cachedResponse(req, resp, header, cached), nil
	case resp.StatusCode == http.StatusOK && storesAnswer(resp.Header):
		// An answer HEY marked stale is returned but never stored, and the entry already
		// held stays.
		if etag := resp.Header.Get("ETag"); etag != "" {
			d.store(key, etag, resp, c.bufferBound(req))
		}
	}
	return resp, nil
}

// store reads the response body to cache it and hands the response back a fresh reader. A
// read failure is kept for the caller's own read to surface: the round trip succeeded, and
// an error returned here would send the generated retry loop after a response it already
// has — a body that broke the limit would be refetched at full size once per attempt. A
// body past the bound is handed back unstored, and whatever the key held is dropped: the
// read guard would refuse to serve the new body, so writing it would spend disk on an
// entry no request could use, and the old entry no longer describes the resource, so
// the next read goes out unconditional. Such a body reaches here only on a client whose
// custom transport carries no cap; the built transport fails the read at the limit first.
func (d *cachingDoer) store(key, etag string, resp *http.Response, bound int64) {
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		resp.Body = io.NopCloser(&errorReader{err: err})
		return
	}
	if int64(len(body)) <= bound {
		_ = d.client.cache.SetResponse(key, body, etag, resp.Header)
		d.client.logger.Debug("cache stored", "etag", etag)
	} else {
		_ = d.client.cache.Invalidate(key)
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
}

// cachedResponse answers a 304 with the body stored from the 200 it revalidated, under the
// stored headers the 304 updated. The generated parsers choose a shape by status code and
// Content-Type, and a 304 carries neither for the representation it confirms, so the
// response reports the JSON the cache holds.
func cachedResponse(req *http.Request, notModified *http.Response, header http.Header, body []byte) *http.Response {
	header = header.Clone()
	header.Set("Content-Type", "application/json")
	header.Set("Content-Length", strconv.Itoa(len(body)))
	return &http.Response{
		Status:        "200 OK",
		StatusCode:    http.StatusOK,
		Proto:         notModified.Proto,
		ProtoMajor:    notModified.ProtoMajor,
		ProtoMinor:    notModified.ProtoMinor,
		Header:        header,
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
		Request:       req,
	}
}

// errorReader delivers a body read failure to the reader the response is parsed with.
type errorReader struct{ err error }

func (r *errorReader) Read([]byte) (int, error) { return 0, r.err }
