package hey

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The storage hops' bounds (storage_hop.go). Every test here goes through the transports
// NewClient builds: only the stall bound is shortened, through storageStall.

const storageSecret = "STORAGESIGNATURE"

// blackHole is a storage service at a raw TCP listener: it accepts every connection and
// hands it to serve, counting them.
type blackHole struct {
	ln       net.Listener
	accepted atomic.Int32
	mu       sync.Mutex
	conns    []net.Conn
}

func newBlackHole(t *testing.T, serve func(net.Conn)) *blackHole {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return newBlackHoleOn(t, ln, serve)
}

func newBlackHoleOn(t *testing.T, ln net.Listener, serve func(net.Conn)) *blackHole {
	t.Helper()
	b := &blackHole{ln: ln}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			b.accepted.Add(1)
			b.mu.Lock()
			b.conns = append(b.conns, conn)
			b.mu.Unlock()
			go serve(conn)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		b.mu.Lock()
		defer b.mu.Unlock()
		for _, c := range b.conns {
			_ = c.Close()
		}
	})
	return b
}

func (b *blackHole) url() string {
	return "http://" + b.ln.Addr().String() + "/bucket/key?X-Amz-Signature=" + storageSecret
}

// readsAndNeverAnswers takes the whole request and never says a word.
func readsAndNeverAnswers(conn net.Conn) { _, _ = io.Copy(io.Discard, conn) }

// neverReads takes nothing after the connection: the client's writes back up.
func neverReads(net.Conn) {}

// answersSlowly reads the request, then sends a body of pieces bytes, one every pause.
func answersSlowly(pieces int, pause time.Duration) func(net.Conn) {
	return func(conn net.Conn) {
		if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
			return
		}
		if _, err := fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nContent-Length: %d\r\n\r\n", pieces); err != nil {
			return
		}
		for i := 0; i < pieces; i++ {
			time.Sleep(pause)
			if _, err := io.WriteString(conn, "x"); err != nil {
				return
			}
		}
	}
}

// stallingClient is a client of the API at baseURL whose storage hops have the stall bound
// shortened to stall.
func stallingClient(baseURL string, stall time.Duration, opts ...ClientOption) *Client {
	opts = append([]ClientOption{WithMaxRetries(0), WithBaseDelay(time.Millisecond), WithMaxJitter(time.Millisecond)}, opts...)
	c := NewClient(&Config{BaseURL: baseURL}, &StaticTokenProvider{Token: "test-token"}, opts...)
	c.storageStall = stall
	return c
}

// reservingServer is HEY reserving every upload at storageURL.
func reservingServer(t *testing.T, storageURL func() string) *httptest.Server {
	t.Helper()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"signed_id":"signed","attachable_sgid":"sgid","direct_upload":{"url":%q,"headers":{"Content-Type":"application/octet-stream"}}}`, storageURL())
	}))
	t.Cleanup(api.Close)
	return api
}

// blobRedirectServer is HEY answering every blob read with a redirect to storageURL.
func blobRedirectServer(t *testing.T, storageURL func() string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var reads atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads.Add(1)
		http.Redirect(w, r, storageURL(), http.StatusFound)
	}))
	t.Cleanup(api.Close)
	return api, &reads
}

func asSDKError(t *testing.T, err error) *Error {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %#v; want an *Error", err)
	}
	return e
}

// assertTimeout checks err is a storage hop's bound in the phase named: a network error
// whose cause is a net.Error timeout, not a cancellation or a deadline the caller set,
// naming the phase and none of the signed URL.
func assertTimeout(t *testing.T, err error, retryable bool, phase string) {
	t.Helper()
	e := asSDKError(t, err)
	if e.Code != CodeNetwork || e.Retryable != retryable {
		t.Errorf("code %s, retryable %v; want network, retryable %v (%v)", e.Code, e.Retryable, retryable, err)
	}
	var netErr net.Error
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Errorf("not a net.Error timeout: %#v", err)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("reads as a cancellation or deadline: %v", err)
	}
	if text := err.Error() + " " + e.Hint; !strings.Contains(text, phase) {
		t.Errorf("error doesn't name %q: %s", phase, text)
	}
	if text := fmt.Sprintf("%v %+v %#v", err, e, e.Cause); strings.Contains(text, storageSecret) {
		t.Errorf("error renders the signed URL: %s", text)
	}
}

// zeroSeeker is n zero bytes, seekable as Upload needs.
type zeroSeeker struct{ n, off int64 }

func (z *zeroSeeker) Read(p []byte) (int, error) {
	if z.off >= z.n {
		return 0, io.EOF
	}
	n := min(int64(len(p)), z.n-z.off)
	clear(p[:n])
	z.off += n
	return int(n), nil
}

func (z *zeroSeeker) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		z.off = offset
	case io.SeekCurrent:
		z.off += offset
	case io.SeekEnd:
		z.off = z.n + offset
	}
	return z.off, nil
}

func TestStorageTransportBoundsTheConnection(t *testing.T) {
	tr, ok := newStorageTransport().(*http.Transport)
	if !ok {
		t.Fatalf("storage transport is %T", newStorageTransport())
	}
	if tr.TLSHandshakeTimeout != storageTLSHandshakeTimeout || tr.DialContext == nil {
		t.Errorf("TLS handshake %s, dialer set %v", tr.TLSHandshakeTimeout, tr.DialContext != nil)
	}
	// The watchdog bounds the answer; a transport timer would race it and name no phase.
	if tr.ResponseHeaderTimeout != 0 {
		t.Errorf("ResponseHeaderTimeout = %s", tr.ResponseHeaderTimeout)
	}
	if tr.HTTP2 == nil || tr.HTTP2.WriteByteTimeout != storageStallTimeout {
		t.Errorf("HTTP/2 write bound = %+v", tr.HTTP2)
	}
	if api := newDefaultTransport().(*http.Transport); api.HTTP2 != nil || api.ResponseHeaderTimeout != 0 {
		t.Errorf("the API transport changed: HTTP2 %+v, headers %s", api.HTTP2, api.ResponseHeaderTimeout)
	}
}

// A ResponseHeaderTimeout the process set on http.DefaultTransport would cut the storage
// answer's two minutes short; the storage transport clears it.
func TestStorageTransportClearsAnInheritedHeaderTimeout(t *testing.T) {
	stock, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Skipf("http.DefaultTransport is %T", http.DefaultTransport)
	}
	saved := stock.ResponseHeaderTimeout
	stock.ResponseHeaderTimeout = 30 * time.Second
	t.Cleanup(func() { stock.ResponseHeaderTimeout = saved })

	if tr := newStorageTransport().(*http.Transport); tr.ResponseHeaderTimeout != 0 {
		t.Errorf("ResponseHeaderTimeout = %s, inherited", tr.ResponseHeaderTimeout)
	}
}

// A dialer the process set on http.DefaultTransport is its connection policy: the storage
// transport dials through it, held to the connect bound.
func TestStorageTransportKeepsAnInheritedDialerUnderTheConnectBound(t *testing.T) {
	stock, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Skipf("http.DefaultTransport is %T", http.DefaultTransport)
	}
	saved := stock.DialContext
	refused := errors.New("refused by the process's dialer")
	var deadline time.Time
	var dialed bool
	stock.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		dialed = true
		deadline, _ = ctx.Deadline()
		return nil, refused
	}
	t.Cleanup(func() { stock.DialContext = saved })

	tr := newStorageTransport().(*http.Transport)
	_, err := tr.DialContext(context.Background(), "tcp", "storage.example:443")
	after := time.Now()
	if !dialed || !errors.Is(err, refused) {
		t.Fatalf("dialed %v, err %v: the process's dialer was not used", dialed, err)
	}
	if deadline.IsZero() || deadline.Sub(after) > storageConnectTimeout {
		t.Errorf("dial deadline %v ahead, want within %s", deadline.Sub(after), storageConnectTimeout)
	}
}

// replayingTransport stands in for net/http resending a request: it reads the body it was
// given, then asks GetBody for a fresh one, as a refused HTTP/2 stream makes it.
type replayingTransport struct{ replayed io.ReadCloser }

func (r *replayingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	_, _ = io.Copy(io.Discard, req.Body)
	if req.GetBody == nil {
		return nil, errors.New("no GetBody")
	}
	body, err := req.GetBody()
	if err != nil {
		return nil, err
	}
	r.replayed = body
	_, _ = io.Copy(io.Discard, body)
	return &http.Response{StatusCode: 200, Body: http.NoBody, Request: req}, nil
}

// A body net/http fetches again to resend the request is watched as the first was, so a
// resend's steady progress re-arms the stall bound.
func TestStorageHopWatchesABodyFetchedToResend(t *testing.T) {
	inner := &replayingTransport{}
	hop := &hopBoundTransport{inner: inner, stall: time.Minute, kind: hopUpload}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, "https://storage.example/key", bytes.NewReader([]byte("abc")))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := hop.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if _, ok := inner.replayed.(*stallSource); !ok {
		t.Errorf("the resent body is %T, not watched", inner.replayed)
	}
}

func TestUploadToStorageThatNeverAnswersIsANetworkTimeout(t *testing.T) {
	const stall = 300 * time.Millisecond
	storage := newBlackHole(t, readsAndNeverAnswers)
	api := reservingServer(t, storage.url)

	start := time.Now()
	_, err := stallingClient(api.URL, stall, WithMaxRetries(2)).Attachments().Upload(context.Background(), "a.txt", "", strings.NewReader("hello"))
	elapsed := time.Since(start)

	assertTimeout(t, err, true, "while waiting for the storage service to answer")
	if n := storage.accepted.Load(); n != 1 {
		t.Errorf("%d connections, want 1: the PUT is sent once, as ever", n)
	}
	if elapsed < stall || elapsed > 10*stall {
		t.Errorf("took %s; want one stall bound of %s", elapsed, stall)
	}
}

// A PUT storage redirected that then stalls names the origin it stalled on, not the first.
func TestRedirectedUploadTimeoutNamesTheOriginItStalledOn(t *testing.T) {
	const stall = 300 * time.Millisecond
	second := newBlackHole(t, readsAndNeverAnswers)
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		http.Redirect(w, r, second.url()+"/moved", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(first.Close)
	api := reservingServer(t, func() string { return first.URL + "/bucket/key?X-Amz-Signature=" + storageSecret })

	_, err := stallingClient(api.URL, stall).Attachments().Upload(context.Background(), "a.txt", "", strings.NewReader("hello"))
	assertTimeout(t, err, true, "while waiting for the storage service to answer")
	host := func(u string) string { return strings.SplitN(strings.TrimPrefix(u, "http://"), "/", 2)[0] }
	if msg := err.Error(); !strings.Contains(msg, host(second.url())) || strings.Contains(msg, host(first.URL)) {
		t.Errorf("error %q names the wrong origin; stalled on %s", msg, host(second.url()))
	}
}

func TestUploadToStorageThatStopsReadingTheBodyIsANetworkTimeout(t *testing.T) {
	const stall = 300 * time.Millisecond
	storage := newBlackHole(t, neverReads)
	api := reservingServer(t, storage.url)

	// Far more than loopback's socket buffers hold, so the transport's writes back up
	// while the body is still being sent.
	_, err := stallingClient(api.URL, stall).Attachments().Upload(context.Background(), "big.bin", "", &zeroSeeker{n: 256 << 20})
	assertTimeout(t, err, true, "while sending the file")
}

func TestUploadToStorageWhoseAnswerBodyStallsKeepsTheStatus(t *testing.T) {
	for status, wantErr := range map[string]bool{"200 OK": false, "503 Service Unavailable": true} {
		t.Run(status, func(t *testing.T) {
			const stall = 300 * time.Millisecond
			storage := newBlackHole(t, func(conn net.Conn) {
				req, err := http.ReadRequest(bufio.NewReader(conn))
				if err != nil {
					return
				}
				_, _ = io.Copy(io.Discard, req.Body)
				// Promises a body and sends a little of it.
				_, _ = io.WriteString(conn, "HTTP/1.1 "+status+"\r\nContent-Length: 100\r\n\r\nabc")
			})
			api := reservingServer(t, storage.url)

			start := time.Now()
			_, err := stallingClient(api.URL, stall).Attachments().Upload(context.Background(), "a.txt", "", strings.NewReader("hello"))
			if elapsed := time.Since(start); elapsed > 10*stall {
				t.Errorf("took %s; the drain should give up after %s", elapsed, stall)
			}
			if wantErr {
				if e := asSDKError(t, err); e.HTTPStatus != 503 {
					t.Errorf("err = %v; want the 503", err)
				}
			} else if err != nil {
				t.Errorf("a 2xx whose body stalls is still stored: %v", err)
			}
		})
	}
}

// slowSeeker yields a byte at a time, pausing before each.
type slowSeeker struct {
	r     *strings.Reader
	pause time.Duration
}

func (s *slowSeeker) Read(p []byte) (int, error) {
	time.Sleep(s.pause)
	return s.r.Read(p[:min(len(p), 1)])
}

func (s *slowSeeker) Seek(offset int64, whence int) (int64, error) { return s.r.Seek(offset, whence) }

// TestUploadSlowContentIsNotAStall: the bound times the transport, not the caller's
// content. Content slower than the bound between reads is not the storage service
// stalling.
func TestUploadSlowContentIsNotAStall(t *testing.T) {
	const stall = 100 * time.Millisecond
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(storage.Close)
	api := reservingServer(t, func() string { return storage.URL + "/blob" })

	if _, err := stallingClient(api.URL, stall).Attachments().Upload(context.Background(), "slow.txt", "",
		&slowSeeker{r: strings.NewReader("abc"), pause: 2 * stall}); err != nil {
		t.Fatalf("slow content was taken for a stall: %v", err)
	}
}

// TestUploadSlowButProgressingStorageSucceeds is what separates the stall bound from a cap
// on the whole transfer, the client's timeout included: storage reads the body in bursts
// with a pause after each, never as long as the bound, so the PUT takes several bounds and
// many client timeouts in all. Storage's receive buffer is fixed small, so what is in
// flight between the transport and storage is about the sender's buffer, under one burst:
// once the transport has written the last byte, storage has at most one pause of reading
// left, and the wait for the answer stays under the bound too.
func TestUploadSlowButProgressingStorageSucceeds(t *testing.T) {
	const (
		stall  = 500 * time.Millisecond
		burst  = 8 << 20
		pause  = 150 * time.Millisecond
		bursts = 10
	)
	var took atomic.Int64
	storage := newBlackHoleOn(t, smallWindowListener(t, 256<<10), func(conn net.Conn) {
		req, err := http.ReadRequest(bufio.NewReader(conn))
		if err != nil {
			return
		}
		start := time.Now()
		for {
			n, err := io.CopyN(io.Discard, req.Body, burst)
			if n > 0 {
				time.Sleep(pause)
			}
			if err != nil {
				break
			}
		}
		took.Store(int64(time.Since(start)))
		_, _ = io.WriteString(conn, "HTTP/1.1 204 No Content\r\n\r\n")
	})
	api := reservingServer(t, storage.url)

	start := time.Now()
	_, err := stallingClient(api.URL, stall, WithTimeout(stall/2)).Attachments().Upload(context.Background(), "slow.bin", "", &zeroSeeker{n: bursts * burst})
	if err != nil {
		t.Fatalf("a slow but progressing upload failed: %v", err)
	}
	if elapsed, reading := time.Since(start), time.Duration(took.Load()); elapsed < 3*stall || reading < 3*stall {
		t.Fatalf("took %s (storage read for %s); the test needs at least %s to tell a stall bound from a whole-transfer cap", elapsed, reading, 3*stall)
	}
	if n := storage.accepted.Load(); n != 1 {
		t.Errorf("%d connections; want one PUT, unresent", n)
	}
}

// TestUploadTLSHandshakeTimeoutNamesThePhase: a host that takes the connection and never
// speaks TLS fails at the transport's own 10 seconds, not the stall bound, as the same
// timeout naming the phase rather than as a deadline the caller never set.
func TestUploadTLSHandshakeTimeoutNamesThePhase(t *testing.T) {
	if testing.Short() {
		t.Skip("waits out the 10 s TLS handshake bound")
	}
	storage := newBlackHole(t, readsAndNeverAnswers)
	api := reservingServer(t, func() string {
		return "https://" + storage.ln.Addr().String() + "/bucket/key?X-Amz-Signature=" + storageSecret
	})
	start := time.Now()
	_, err := stallingClient(api.URL, time.Minute).Attachments().Upload(context.Background(), "a.txt", "", strings.NewReader("hello"))
	elapsed := time.Since(start)
	assertTimeout(t, err, true, "timed out while connecting to the storage service")
	if elapsed < storageTLSHandshakeTimeout || elapsed > storageTLSHandshakeTimeout+5*time.Second {
		t.Errorf("took %s; want the %s TLS bound", elapsed, storageTLSHandshakeTimeout)
	}
}

// TestUploadThroughABlackHoleProxyIsANetworkTimeout sends the PUT for an https URL through
// an HTTP proxy that takes the CONNECT and never answers. net/http reads the proxy from
// the environment once per process, and skips it for a loopback target, so the test runs
// itself again in a child with HTTPS_PROXY set and a storage host that is not loopback,
// and checks the proxy was dialled.
func TestUploadThroughABlackHoleProxyIsANetworkTimeout(t *testing.T) {
	if os.Getenv("HEY_STALL_PROXY_CHILD") == "1" {
		blackHoleProxyChild(t)
		return
	}
	proxy, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proxy.Close() })
	connects := make(chan string, 4)
	go func() {
		for {
			conn, err := proxy.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { _ = conn.Close() })
			go func() {
				line, _ := bufio.NewReader(conn).ReadString('\n')
				connects <- strings.TrimSpace(line)
			}()
		}
	}()

	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestUploadThroughABlackHoleProxyIsANetworkTimeout$", "-test.v")
	env := []string{"HEY_STALL_PROXY_CHILD=1", "HTTPS_PROXY=http://" + proxy.Addr().String(), "HTTP_PROXY="}
	for _, kv := range os.Environ() {
		switch name, _, _ := strings.Cut(kv, "="); strings.ToUpper(name) {
		case "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "REQUEST_METHOD":
		default:
			env = append(env, kv)
		}
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child failed: %v\n%s", err, out)
	}
	select {
	case line := <-connects:
		if line != "CONNECT storage.hey-sdk.test:443 HTTP/1.1" {
			t.Errorf("proxy saw %q; want the CONNECT for the storage host", line)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("the proxy saw no request; the hop went around it\n%s", out)
	}
}

func blackHoleProxyChild(t *testing.T) {
	const stall = 500 * time.Millisecond
	api := reservingServer(t, func() string {
		return "https://storage.hey-sdk.test/bucket/key?X-Amz-Signature=" + storageSecret
	})
	start := time.Now()
	_, err := stallingClient(api.URL, stall).Attachments().Upload(context.Background(), "a.txt", "", strings.NewReader("hello"))
	assertTimeout(t, err, true, "while connecting to the storage service")
	if elapsed := time.Since(start); elapsed > 10*stall {
		t.Errorf("took %s", elapsed)
	}
}

func TestBlobDownloadFromStorageThatNeverAnswersIsResentAsANetworkTimeout(t *testing.T) {
	const stall = 300 * time.Millisecond
	storage := newBlackHole(t, readsAndNeverAnswers)
	api, reads := blobRedirectServer(t, storage.url)

	start := time.Now()
	var destination bytes.Buffer
	_, _, err := stallingClient(api.URL, stall, WithMaxRetries(1)).DownloadBlob(context.Background(), "/rails/active_storage/blobs/redirect/a/f.bin", &destination)
	elapsed := time.Since(start)

	assertTimeout(t, err, true, "while waiting for the storage service to answer")
	if n, r := storage.accepted.Load(), reads.Load(); n != 2 || r != 2 {
		t.Errorf("%d storage connections, %d reads; want 2 of each: nothing reached the destination, so the read is resent like any network failure", n, r)
	}
	if elapsed < 2*stall || elapsed > 10*stall {
		t.Errorf("took %s; want two stall bounds of %s", elapsed, stall)
	}
}

func TestBlobDownloadWhoseStorageBodyStallsIsNotResent(t *testing.T) {
	const stall = 300 * time.Millisecond
	storage := newBlackHole(t, func(conn net.Conn) {
		if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
			return
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\nabc")
	})
	api, reads := blobRedirectServer(t, storage.url)

	var destination bytes.Buffer
	written, _, err := stallingClient(api.URL, stall, WithMaxRetries(2)).DownloadBlob(context.Background(), "/rails/active_storage/blobs/redirect/a/f.bin", &destination)
	assertTimeout(t, err, false, "while receiving the file")
	if written != 3 || destination.String() != "abc" {
		t.Errorf("wrote %d bytes %q; want what came before the stall", written, destination.String())
	}
	if r := reads.Load(); r != 1 {
		t.Errorf("%d reads; want 1: bytes reached the destination, so nothing is resent", r)
	}
}

func TestGetBlobWhoseStorageBodyStallsIsANetworkTimeout(t *testing.T) {
	const stall = 300 * time.Millisecond
	storage := newBlackHole(t, func(conn net.Conn) {
		if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
			return
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\nabc")
	})
	api, _ := blobRedirectServer(t, storage.url)

	_, err := stallingClient(api.URL, stall).GetBlob(context.Background(), "/rails/active_storage/blobs/redirect/a/f.bin")
	assertTimeout(t, err, true, "while receiving the file")
}

// TestBlobDownloadSlowButProgressingSucceeds: storage sends the file a byte at a time, each
// under the bound, for several bounds and many client timeouts in all.
func TestBlobDownloadSlowButProgressingSucceeds(t *testing.T) {
	const (
		stall  = 300 * time.Millisecond
		pieces = 12
		pause  = 100 * time.Millisecond
	)
	storage := newBlackHole(t, answersSlowly(pieces, pause))
	api, _ := blobRedirectServer(t, storage.url)

	start := time.Now()
	var destination bytes.Buffer
	written, _, err := stallingClient(api.URL, stall, WithTimeout(pause/2)).DownloadBlob(context.Background(), "/rails/active_storage/blobs/redirect/a/f.bin", &destination)
	if err != nil {
		t.Fatalf("a slow but progressing download failed: %v", err)
	}
	if written != pieces {
		t.Errorf("wrote %d bytes, want %d", written, pieces)
	}
	if elapsed := time.Since(start); elapsed < 3*stall {
		t.Fatalf("took %s; the test needs at least %s to tell a stall bound from a whole-transfer cap", elapsed, 3*stall)
	}
}

// TestBlobSentByHEYItselfIsNotCappedByTheClientTimeout: HEY can send a blob itself rather
// than redirect to storage. Its answer comes within the client's timeout; the file after
// it is held to the stall bound, not to the timeout.
func TestBlobSentByHEYItselfIsNotCappedByTheClientTimeout(t *testing.T) {
	const (
		stall  = 300 * time.Millisecond
		pieces = 12
		pause  = 100 * time.Millisecond
	)
	hey := newBlackHole(t, answersSlowly(pieces, pause))
	base := "http://" + hey.ln.Addr().String()

	written, _, err := stallingClient(base, stall, WithTimeout(pause/2)).DownloadBlob(context.Background(), "/rails/active_storage/blobs/proxy/a/f.bin", io.Discard)
	if err != nil || written != pieces {
		t.Fatalf("DownloadBlob = %d, %v; want %d bytes", written, err, pieces)
	}
}

// TestBlobReadFromASilentHEYTimesOutAtTheClientTimeout: the hop to HEY keeps the client's
// timeout until HEY answers, as any API request does, and not the storage stall bound.
func TestBlobReadFromASilentHEYTimesOutAtTheClientTimeout(t *testing.T) {
	const timeout = 200 * time.Millisecond
	hey := newBlackHole(t, readsAndNeverAnswers)
	base := "http://" + hey.ln.Addr().String()

	start := time.Now()
	_, err := stallingClient(base, time.Minute, WithTimeout(timeout)).GetBlob(context.Background(), "/rails/active_storage/blobs/redirect/a/f.bin")
	elapsed := time.Since(start)
	e := asSDKError(t, err)
	if e.Code != CodeNetwork || !strings.Contains(e.Hint, "HEY did not answer within") {
		t.Errorf("err = %v (%s); want the client's timeout", err, e.Hint)
	}
	if elapsed < timeout || elapsed > 10*timeout {
		t.Errorf("took %s; want the client's %s", elapsed, timeout)
	}
}

// TestAPIRequestsKeepTheClientTimeout: only the storage transfers lost the whole cap.
func TestAPIRequestsKeepTheClientTimeout(t *testing.T) {
	const timeout = 200 * time.Millisecond
	hey := newBlackHole(t, answersSlowly(12, 100*time.Millisecond))
	base := "http://" + hey.ln.Addr().String()

	start := time.Now()
	_, err := stallingClient(base, time.Minute, WithTimeout(timeout)).Get(context.Background(), "/topics.json")
	if err == nil {
		t.Fatal("an API read slower than the client's timeout succeeded")
	}
	if elapsed := time.Since(start); elapsed > 5*timeout {
		t.Errorf("took %s; want the client's %s", elapsed, timeout)
	}
}

// slowWriter takes each write after a pause.
type slowWriter struct {
	pause time.Duration
	buf   bytes.Buffer
}

func (w *slowWriter) Write(p []byte) (int, error) {
	time.Sleep(w.pause)
	return w.buf.Write(p)
}

// TestBlobDownloadSlowDestinationIsNotAStall: the bound times the transport, not the
// caller's destination.
func TestBlobDownloadSlowDestinationIsNotAStall(t *testing.T) {
	const stall = 100 * time.Millisecond
	storage := newBlackHole(t, answersSlowly(3, 0))
	api, _ := blobRedirectServer(t, storage.url)

	destination := &slowWriter{pause: 3 * stall}
	written, _, err := stallingClient(api.URL, stall).DownloadBlob(context.Background(), "/rails/active_storage/blobs/redirect/a/f.bin", destination)
	if err != nil || written != 3 {
		t.Fatalf("a slow destination was taken for a stall: %d, %v", written, err)
	}
}

// answeringTransport is a caller's transport that answers every request itself, counting
// them, as a test double or a custom RoundTripper may: with no Request on the response,
// and the body it chooses, nil included.
type answeringTransport struct {
	sends  atomic.Int32
	answer func(*http.Request) *http.Response
}

func (a *answeringTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	a.sends.Add(1)
	return a.answer(req), nil
}

// failingBody fails its first read.
type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("connection reset mid-body") }
func (failingBody) Close() error             { return nil }

// silentBody delivers nothing until the request it answers ends, then fails as a body on a
// cancelled connection does.
type silentBody struct{ ctx context.Context }

func (b silentBody) Read([]byte) (int, error) {
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}
func (silentBody) Close() error { return nil }

// withoutPanic runs f, failing the test rather than the binary when it panics.
func withoutPanic(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panicked: %v", r)
		}
	}()
	f()
}

// within runs f, failing the test when it is still running after d: a hop nothing bounds
// is a hang, and the test has to end to report it.
func within(t *testing.T, d time.Duration, f func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("panicked: %v", r)
			}
		}()
		done <- f()
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(d):
		t.Fatalf("still running after %s: nothing bounded the hop", d)
		return nil
	}
}

// A caller's transport may hand back a response with no Request, which
// net/http leaves as it is. A failed body read on an ordinary API request must not read
// the URL off it.
func TestAFailedBodyReadOfAResponseWithNoRequestIsAnError(t *testing.T) {
	transport := &answeringTransport{answer: func(*http.Request) *http.Response {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: failingBody{}}
	}}
	client := NewClient(&Config{BaseURL: "https://hey.example.com"}, &StaticTokenProvider{Token: "test-token"},
		WithMaxRetries(0), WithTransport(transport))
	withoutPanic(t, func() {
		if _, err := client.Get(context.Background(), "/topics.json"); err == nil || !strings.Contains(err.Error(), "connection reset mid-body") {
			t.Errorf("err = %v; want the body's failure", err)
		}
	})
}

// A caller's transport may answer with a nil Body, which net/http turns into an
// empty one only once the transport chain returns; the hop's watchdog must not wrap it.
func TestABlobReadAnsweredWithANilBodyIsEmpty(t *testing.T) {
	transport := &answeringTransport{answer: func(*http.Request) *http.Response {
		return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}}
	}}
	client := NewClient(&Config{BaseURL: "https://hey.example.com"}, &StaticTokenProvider{Token: "test-token"},
		WithMaxRetries(0), WithTransport(transport))
	withoutPanic(t, func() {
		if _, err := client.GetBlob(context.Background(), "/rails/active_storage/blobs/proxy/a/f.bin"); err != nil {
			t.Errorf("GetBlob: %v", err)
		}
		var destination bytes.Buffer
		if written, _, err := client.DownloadBlob(context.Background(), "/rails/active_storage/blobs/proxy/a/f.bin", &destination); err != nil || written != 0 {
			t.Errorf("DownloadBlob = %d, %v; want nothing, no error", written, err)
		}
	})
}

// A stall on a response with no Request names the origin the request went to.
func TestABlobStallOnAResponseWithNoRequestNamesTheRequestedOrigin(t *testing.T) {
	transport := &answeringTransport{answer: func(req *http.Request) *http.Response {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, ContentLength: -1, Body: silentBody{ctx: req.Context()}}
	}}
	client := NewClient(&Config{BaseURL: "https://hey.example.com"}, &StaticTokenProvider{Token: "test-token"},
		WithMaxRetries(0), WithTransport(transport))
	client.storageStall = 200 * time.Millisecond
	for name, read := range map[string]func() error{
		"GetBlob": func() error {
			_, err := client.GetBlob(context.Background(), "/rails/active_storage/blobs/proxy/a/f.bin")
			return err
		},
		"DownloadBlob": func() error {
			_, _, err := client.DownloadBlob(context.Background(), "/rails/active_storage/blobs/proxy/a/f.bin", io.Discard)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			withoutPanic(t, func() {
				err := within(t, 10*time.Second, read)
				assertTimeout(t, err, true, "while receiving the file")
				if e := asSDKError(t, err); !strings.Contains(e.Hint, "https://hey.example.com") {
					t.Errorf("hint %q doesn't name the origin asked", e.Hint)
				}
			})
		})
	}
}

// A hook may hand the chain beneath it a context of its own. The hop's watchdog
// still bounds it: a silent storage service fails in the phase it went silent in rather
// than holding the transfer for ever (the client has no timeout over a storage hop).
func TestAStorageHopIsBoundedWhenAHookReplacesTheContext(t *testing.T) {
	for name, hooks := range map[string]Hooks{
		"fresh context":  freshContextHooks{},
		"without cancel": uncancellingHooks{},
	} {
		t.Run(name, func(t *testing.T) { testStorageHopBoundedUnder(t, hooks) })
	}
}

// uncancellingHooks hands every request its context with the cancellation taken off, values
// kept, as a hook detaching its work from the caller's lifetime might.
type uncancellingHooks struct{ NoopHooks }

func (uncancellingHooks) OnRequestStart(ctx context.Context, _ RequestInfo) context.Context {
	return context.WithoutCancel(ctx)
}

func testStorageHopBoundedUnder(t *testing.T, hooks Hooks) {
	const stall = 300 * time.Millisecond
	storage := newBlackHole(t, readsAndNeverAnswers)

	t.Run("upload", func(t *testing.T) {
		api := reservingServer(t, storage.url)
		client := stallingClient(api.URL, stall, WithHooks(hooks))
		err := within(t, 20*stall, func() error {
			_, err := client.Attachments().Upload(context.Background(), "a.txt", "", strings.NewReader("hello"))
			return err
		})
		assertTimeout(t, err, true, "while waiting for the storage service to answer")
	})
	t.Run("blob redirect", func(t *testing.T) {
		api, _ := blobRedirectServer(t, storage.url)
		client := stallingClient(api.URL, stall, WithHooks(hooks))
		err := within(t, 20*stall, func() error {
			_, _, err := client.DownloadBlob(context.Background(), "/rails/active_storage/blobs/redirect/a/f.bin", io.Discard)
			return err
		})
		assertTimeout(t, err, true, "while waiting for the storage service to answer")
	})
}

// dialRecorder is http.DefaultTransport replaced by one whose dialer records every address
// it dials, as a process routing through a dialer of its own would.
// dialRecorder records the addresses dialed through the process's dialer: by the API's
// transport in addrs, by the storage transport in storage.
type dialRecorder struct {
	mu      sync.Mutex
	addrs   []string
	storage []string
}

func (d *dialRecorder) dialed(addr string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Contains(d.addrs, addr)
}

func (d *dialRecorder) dialedForStorage(addr string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Contains(d.storage, addr)
}

func replaceDefaultTransportDialer(t *testing.T) *dialRecorder {
	t.Helper()
	recorder := &dialRecorder{}
	original := http.DefaultTransport
	replaced := original.(*http.Transport).Clone()
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	replaced.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		recorder.mu.Lock()
		if ctx.Value(storageDialKey{}) != nil {
			recorder.storage = append(recorder.storage, addr)
		} else {
			recorder.addrs = append(recorder.addrs, addr)
		}
		recorder.mu.Unlock()
		return dialer.DialContext(ctx, network, addr)
	}
	http.DefaultTransport = replaced
	t.Cleanup(func() { http.DefaultTransport = original })
	return recorder
}

// Only a storage transfer goes on the storage transport. An ordinary API
// request's hop off the origin, where the SDK follows one, keeps the transport it went on
// before, dialer and all; the upload's PUT and a blob read's storage hop go on the storage
// transport.
func TestOnlyStorageTransfersGoOnTheStorageTransport(t *testing.T) {
	for name, opts := range map[string][]ClientOption{
		"built client":   nil,
		"WithHTTPClient": {WithHTTPClient(&http.Client{})},
	} {
		t.Run(name, func(t *testing.T) {
			recorder := replaceDefaultTransportDialer(t)
			elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, "{}")
			}))
			t.Cleanup(elsewhere.Close)
			storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				_, _ = io.WriteString(w, "bytes")
			}))
			t.Cleanup(storage.Close)
			hey := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasPrefix(r.URL.Path, "/rails/active_storage/blobs/"):
					http.Redirect(w, r, storage.URL+"/blob?signature="+storageSecret, http.StatusFound)
				case r.URL.Path == "/moved.json":
					http.Redirect(w, r, elsewhere.URL+"/moved.json", http.StatusFound)
				default:
					w.Header().Set("Content-Type", "application/json")
					_, _ = fmt.Fprintf(w, `{"signed_id":"signed","attachable_sgid":"sgid","direct_upload":{"url":%q,"headers":{}}}`, storage.URL+"/put?signature="+storageSecret)
				}
			}))
			t.Cleanup(hey.Close)

			client := NewClient(&Config{BaseURL: hey.URL}, &StaticTokenProvider{Token: "test-token"},
				append([]ClientOption{WithMaxRetries(0)}, opts...)...)
			if _, err := client.Get(context.Background(), "/moved.json"); err != nil {
				t.Fatalf("Get: %v", err)
			}
			if !recorder.dialed(mustHost(t, elsewhere.URL)) {
				t.Errorf("an API request's hop off the origin left the transport it went on before")
			}
			if _, err := client.GetBlob(context.Background(), "/rails/active_storage/blobs/redirect/a/f.bin"); err != nil {
				t.Fatalf("GetBlob: %v", err)
			}
			if _, err := client.Attachments().Upload(context.Background(), "a.txt", "", strings.NewReader("hello")); err != nil {
				t.Fatalf("Upload: %v", err)
			}
			if recorder.dialed(mustHost(t, storage.URL)) {
				t.Errorf("a storage transfer went on the API's transport, not the storage transport")
			}
			if !recorder.dialedForStorage(mustHost(t, storage.URL)) {
				t.Errorf("a storage transfer did not dial through the process's dialer on the storage transport")
			}
		})
	}
}

// answersHeadersThenSilence sends a success status and headers for a body it never sends.
func answersHeadersThenSilence(conn net.Conn) {
	if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
		return
	}
	_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\n")
}

// A stall before the body's first byte left nothing with the caller, so the
// read is resent like any network failure, by DownloadBlob and GetBlob alike.
func TestABlobStallBeforeTheFirstByteIsResent(t *testing.T) {
	const stall = 300 * time.Millisecond
	for name, read := range map[string]func(*Client) error{
		"DownloadBlob": func(c *Client) error {
			var destination bytes.Buffer
			written, _, err := c.DownloadBlob(context.Background(), "/rails/active_storage/blobs/redirect/a/f.bin", &destination)
			if written != 0 || destination.Len() != 0 {
				t.Errorf("wrote %d bytes; want none", written)
			}
			return err
		},
		"GetBlob": func(c *Client) error {
			_, err := c.GetBlob(context.Background(), "/rails/active_storage/blobs/redirect/a/f.bin")
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			storage := newBlackHole(t, answersHeadersThenSilence)
			api, reads := blobRedirectServer(t, storage.url)
			err := read(stallingClient(api.URL, stall, WithMaxRetries(1)))
			assertTimeout(t, err, true, "while receiving the file")
			if n, r := storage.accepted.Load(), reads.Load(); n != 2 || r != 2 {
				t.Errorf("%d storage connections, %d reads; want 2 of each: nothing reached the caller, so the read is resent", n, r)
			}
		})
	}
}

// Once bytes have come, a stall is not resent, by GetBlob as by DownloadBlob.
func TestGetBlobStallAfterProgressIsNotResent(t *testing.T) {
	const stall = 300 * time.Millisecond
	storage := newBlackHole(t, func(conn net.Conn) {
		if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
			return
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\nabc")
	})
	api, reads := blobRedirectServer(t, storage.url)

	_, err := stallingClient(api.URL, stall, WithMaxRetries(2)).GetBlob(context.Background(), "/rails/active_storage/blobs/redirect/a/f.bin")
	assertTimeout(t, err, true, "while receiving the file")
	if r := reads.Load(); r != 1 {
		t.Errorf("%d reads; want 1: bytes had come, so nothing is resent", r)
	}
}
