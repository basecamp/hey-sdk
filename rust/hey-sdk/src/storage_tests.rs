//! The storage hops' bounds, against the transports the client really builds: only the
//! stall bound (and, for the connect tests, the connect bound) is shortened, through the
//! builder's test-only [`ClientBuilder::storage_bounds`].

use std::net::SocketAddr;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use bytes::Bytes;
use serde_json::json;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::{TcpListener, TcpSocket, TcpStream};
use tokio::task::{JoinHandle, JoinSet};
use wiremock::matchers::{method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

use crate::auth::StaticTokenProvider;
use crate::client::{Client, ClientBuilder};
use crate::config::Config;
use crate::error::{Error, ErrorCode};
use crate::http::{Method, Request};

use super::shipped::Shipped;
use super::{Hop, Transfer};

const SECRET: &str = "STORAGESIGNATURE";
const CONNECT: Duration = Duration::from_secs(30);

/// A server at a raw TCP listener: it accepts every connection and hands it to a serve
/// function, counting them. Dropping it stops the listener and every connection.
struct Raw {
    addr: SocketAddr,
    accepted: Arc<AtomicUsize>,
    task: JoinHandle<()>,
}

impl Drop for Raw {
    fn drop(&mut self) {
        self.task.abort();
    }
}

impl Raw {
    fn url(&self) -> String {
        format!("http://{}/bucket/key?X-Amz-Signature={SECRET}", self.addr)
    }

    fn base(&self) -> String {
        format!("http://{}", self.addr)
    }

    fn accepted(&self) -> usize {
        self.accepted.load(Ordering::SeqCst)
    }
}

async fn raw<F, Fut>(serve: F) -> Raw
where
    F: Fn(TcpStream) -> Fut + Send + Sync + 'static,
    Fut: Future<Output = ()> + Send + 'static,
{
    raw_on(TcpListener::bind("127.0.0.1:0").await.unwrap(), serve)
}

fn raw_on<F, Fut>(listener: TcpListener, serve: F) -> Raw
where
    F: Fn(TcpStream) -> Fut + Send + Sync + 'static,
    Fut: Future<Output = ()> + Send + 'static,
{
    let addr = listener.local_addr().unwrap();
    let accepted = Arc::new(AtomicUsize::new(0));
    let counted = accepted.clone();
    let task = tokio::spawn(async move {
        let mut connections = JoinSet::new();
        while let Ok((stream, _)) = listener.accept().await {
            counted.fetch_add(1, Ordering::SeqCst);
            connections.spawn(serve(stream));
        }
    });
    Raw {
        addr,
        accepted,
        task,
    }
}

/// A listener whose sockets take at most `size` bytes into their receive buffer, so what is
/// in flight to a slow reader stays small.
fn small_window_listener(size: u32) -> TcpListener {
    let socket = TcpSocket::new_v4().unwrap();
    socket.set_recv_buffer_size(size).unwrap();
    socket.bind("127.0.0.1:0".parse().unwrap()).unwrap();
    socket.listen(64).unwrap()
}

/// Reads a request's head, answering it, its declared body length, and how much of the body
/// came in with it.
async fn read_head(stream: &mut TcpStream) -> Option<(String, usize, usize)> {
    let mut buffer = Vec::new();
    let mut chunk = [0_u8; 4096];
    loop {
        if let Some(end) = buffer.windows(4).position(|window| window == b"\r\n\r\n") {
            let head = String::from_utf8_lossy(&buffer[..end]).to_string();
            let length = head
                .lines()
                .find_map(|line| {
                    let (name, value) = line.split_once(':')?;
                    if name.trim().eq_ignore_ascii_case("content-length") {
                        value.trim().parse().ok()
                    } else {
                        None
                    }
                })
                .unwrap_or(0);
            return Some((head, length, buffer.len() - end - 4));
        }
        let read = stream.read(&mut chunk).await.ok()?;
        if read == 0 {
            return None;
        }
        buffer.extend_from_slice(&chunk[..read]);
    }
}

async fn discard(stream: &mut TcpStream, mut remaining: usize) -> Option<()> {
    let mut buffer = vec![0_u8; 64 << 10];
    while remaining > 0 {
        let read = stream
            .read(&mut buffer[..remaining.min(64 << 10)])
            .await
            .ok()?;
        if read == 0 {
            return None;
        }
        remaining -= read;
    }
    Some(())
}

/// Reads the whole request, answering its head.
async fn read_request(stream: &mut TcpStream) -> Option<String> {
    let (head, length, have) = read_head(stream).await?;
    discard(stream, length.saturating_sub(have)).await?;
    Some(head)
}

/// Takes the whole request and never says a word.
async fn reads_and_never_answers(mut stream: TcpStream) {
    let _ = read_request(&mut stream).await;
    std::future::pending::<()>().await;
}

/// Takes the connection and nothing after it: the client's writes back up.
async fn never_reads(stream: TcpStream) {
    let _held = stream;
    std::future::pending::<()>().await;
}

/// Reads each request on the connection, then sends a body of `pieces` bytes, one every
/// `pause`.
fn answers_slowly(
    pieces: usize,
    pause: Duration,
) -> impl Fn(TcpStream) -> std::pin::Pin<Box<dyn Future<Output = ()> + Send>> + Send + Sync {
    move |mut stream| {
        Box::pin(async move {
            while read_request(&mut stream).await.is_some() {
                let head = format!(
                    "HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nContent-Length: {pieces}\r\n\r\n"
                );
                if stream.write_all(head.as_bytes()).await.is_err() {
                    return;
                }
                for _ in 0..pieces {
                    tokio::time::sleep(pause).await;
                    if stream.write_all(b"x").await.is_err() {
                        return;
                    }
                }
            }
        })
    }
}

/// Reads the request, then promises a body of 100 bytes with `status` and sends three.
fn answers_then_stalls(
    status: &'static str,
) -> impl Fn(TcpStream) -> std::pin::Pin<Box<dyn Future<Output = ()> + Send>> + Send + Sync {
    move |mut stream| {
        Box::pin(async move {
            if read_request(&mut stream).await.is_none() {
                return;
            }
            let answer = format!("HTTP/1.1 {status}\r\nContent-Length: 100\r\n\r\nabc");
            let _ = stream.write_all(answer.as_bytes()).await;
            std::future::pending::<()>().await;
        })
    }
}

/// A client of the HEY at `base` whose storage hops stall after `stall`, sending everything
/// once.
fn stalling(base: &str, stall: Duration) -> ClientBuilder {
    Client::builder(Config::default().with_base_url(base))
        .token_provider(StaticTokenProvider::new("test-token"))
        .max_retries(0)
        .base_delay(Duration::from_millis(1))
        .max_jitter(Duration::ZERO)
        .storage_bounds(CONNECT, stall)
}

/// HEY reserving every upload at `storage_url`.
async fn reserving(storage_url: &str) -> MockServer {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/rails/active_storage/direct_uploads.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "signed_id": "signed",
            "attachable_sgid": "sgid",
            "direct_upload": {
                "url": storage_url,
                "headers": { "Content-Type": "application/octet-stream" }
            }
        })))
        .mount(&server)
        .await;
    server
}

/// HEY answering every blob read with a redirect to `storage_url`.
async fn redirecting(storage_url: &str) -> MockServer {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .respond_with(ResponseTemplate::new(302).insert_header("Location", storage_url))
        .mount(&server)
        .await;
    server
}

async fn reads(server: &MockServer) -> usize {
    server.received_requests().await.unwrap().len()
}

const BLOB: &str = "/rails/active_storage/blobs/redirect/a/f.bin";

/// A storage hop's bound in the phase named: a network error, not a cancellation, naming
/// the phase and none of the signed URL.
#[track_caller]
fn assert_timeout(error: &Error, retryable: bool, phase: &str) {
    assert_eq!(error.code(), ErrorCode::Network, "{error}");
    assert_eq!(error.is_retryable(), retryable, "{error}");
    let text = error.to_string();
    assert!(text.contains(phase), "{text} does not name {phase:?}");
    assert!(!text.contains("cancelled"), "{text}");
    let rendered = format!("{error} {error:?}");
    assert!(
        !rendered.contains(SECRET),
        "the signed URL leaked: {rendered}"
    );
}

#[tokio::test]
async fn an_upload_to_storage_that_never_answers_is_a_network_timeout() {
    let stall = Duration::from_millis(300);
    let storage = raw(reads_and_never_answers).await;
    let hey = reserving(&storage.url()).await;

    let started = Instant::now();
    let error = stalling(&hey.uri(), stall)
        .max_retries(2)
        .build()
        .unwrap()
        .attachments()
        .upload("a.txt", None, b"hello".as_slice())
        .await
        .unwrap_err();
    let elapsed = started.elapsed();

    assert_timeout(
        &error,
        true,
        "stalled: no bytes moved for 300ms while waiting for the storage service to answer",
    );
    assert_eq!(storage.accepted(), 1, "the PUT is sent once, as ever");
    assert!(
        elapsed >= stall && elapsed < stall * 10,
        "took {elapsed:?}; want one stall bound of {stall:?}"
    );
}

#[tokio::test]
async fn an_upload_to_storage_that_stops_reading_the_body_stalls_while_sending_the_file() {
    let stall = Duration::from_millis(300);
    let storage = raw(never_reads).await;
    let hey = reserving(&storage.url()).await;

    // Far more than loopback's socket buffers hold, so the transport's writes back up while
    // the body is still being sent.
    let content = Bytes::from(vec![0_u8; 256 << 20]);
    let error = stalling(&hey.uri(), stall)
        .build()
        .unwrap()
        .attachments()
        .upload("big.bin", None, content)
        .await
        .unwrap_err();

    assert_timeout(&error, true, "while sending the file");
    assert_eq!(storage.accepted(), 1);
}

#[tokio::test]
async fn an_upload_whose_answer_body_stalls_keeps_the_status() {
    for (status, stored) in [("200 OK", true), ("503 Service Unavailable", false)] {
        let stall = Duration::from_millis(300);
        let storage = raw(answers_then_stalls(status)).await;
        let hey = reserving(&storage.url()).await;

        let started = Instant::now();
        let outcome = stalling(&hey.uri(), stall)
            .build()
            .unwrap()
            .attachments()
            .upload("a.txt", None, b"hello".as_slice())
            .await;
        let elapsed = started.elapsed();

        assert!(
            elapsed < stall * 10,
            "{status}: took {elapsed:?}; the drain gives up after {stall:?}"
        );
        if stored {
            assert!(
                outcome.is_ok(),
                "a 2xx whose body stalls is still stored: {outcome:?}"
            );
        } else {
            assert_eq!(outcome.unwrap_err().http_status(), Some(503), "{status}");
        }
        assert_eq!(storage.accepted(), 1);
    }
}

/// A refusal is its status as soon as its head is in. Its body is not waited on, so one that
/// stalls cannot let the operation's limit lapse first and turn the status into a timeout.
#[tokio::test]
async fn a_refused_upload_answers_its_status_without_waiting_on_the_body() {
    let storage = raw(answers_then_stalls("403 Forbidden")).await;
    let hey = reserving(&storage.url()).await;

    let error = stalling(&hey.uri(), Duration::from_secs(120))
        .operation_timeout(Duration::from_secs(3))
        .build()
        .unwrap()
        .attachments()
        .upload("a.txt", None, b"hello".as_slice())
        .await
        .unwrap_err();

    assert_eq!(error.http_status(), Some(403), "{error:?}");
    assert_eq!(storage.accepted(), 1);
}

/// What separates the stall bound from a cap on the whole transfer, the client's timeout
/// included: storage reads the body in bursts with a pause after each, never as long as the
/// bound, so the PUT takes several bounds and many client timeouts in all. Storage's receive
/// buffer is held small, so once the transport has handed over the last byte storage has
/// little left to read, and the wait for the answer stays under the bound too.
#[tokio::test]
async fn a_slow_but_progressing_upload_succeeds() {
    let stall = Duration::from_millis(500);
    let pause = Duration::from_millis(150);
    let burst = 8 << 20;
    let bursts = 10;
    let took = Arc::new(Mutex::new(Duration::ZERO));
    let head = Arc::new(Mutex::new(String::new()));
    let (took_by, head_by) = (took.clone(), head.clone());
    let storage = raw_on(small_window_listener(256 << 10), move |mut stream| {
        let (took, head) = (took_by.clone(), head_by.clone());
        async move {
            let Some((request, length, mut have)) = read_head(&mut stream).await else {
                return;
            };
            *head.lock().unwrap() = request;
            let started = Instant::now();
            while have < length {
                let take = burst.min(length - have);
                if discard(&mut stream, take).await.is_none() {
                    return;
                }
                have += take;
                tokio::time::sleep(pause).await;
            }
            *took.lock().unwrap() = started.elapsed();
            let _ = stream.write_all(b"HTTP/1.1 204 No Content\r\n\r\n").await;
            std::future::pending::<()>().await;
        }
    });
    let hey = reserving(&storage.url()).await;

    let started = Instant::now();
    let outcome = stalling(&hey.uri(), stall)
        .timeout(stall / 2)
        .build()
        .unwrap()
        .attachments()
        .upload("slow.bin", None, Bytes::from(vec![0_u8; bursts * burst]))
        .await;
    let elapsed = started.elapsed();

    outcome.expect("a slow but progressing upload goes through");
    let reading = *took.lock().unwrap();
    assert!(
        elapsed >= stall * 3 && reading >= stall * 3,
        "took {elapsed:?} (storage read for {reading:?}); the test needs {:?} to tell a stall bound from a whole cap",
        stall * 3
    );
    assert_eq!(storage.accepted(), 1, "one PUT, unresent");
    let head = head.lock().unwrap().to_ascii_lowercase();
    assert!(
        head.contains(&format!("content-length: {}", bursts * burst)),
        "the signed PUT is framed by its length: {head}"
    );
    assert!(!head.contains("transfer-encoding"), "{head}");
}

#[tokio::test]
async fn a_blob_from_storage_that_never_answers_is_resent_as_a_network_timeout() {
    let stall = Duration::from_millis(300);
    let storage = raw(reads_and_never_answers).await;
    let hey = redirecting(&storage.url()).await;

    let started = Instant::now();
    let mut destination = Vec::new();
    let error = stalling(&hey.uri(), stall)
        .max_retries(1)
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .unwrap_err();
    let elapsed = started.elapsed();

    assert_timeout(
        &error,
        true,
        "while waiting for the storage service to answer",
    );
    assert_eq!(
        (storage.accepted(), reads(&hey).await),
        (2, 2),
        "nothing reached the destination, so the read is resent like any network failure"
    );
    assert!(
        elapsed >= stall * 2 && elapsed < stall * 10,
        "took {elapsed:?}; want two stall bounds of {stall:?}"
    );
}

#[tokio::test]
async fn a_blob_whose_storage_body_stalls_is_not_resent() {
    let stall = Duration::from_millis(300);
    let storage = raw(answers_then_stalls("200 OK")).await;
    let hey = redirecting(&storage.url()).await;

    let mut destination = Vec::new();
    let error = stalling(&hey.uri(), stall)
        .max_retries(2)
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .unwrap_err();

    assert_timeout(&error, false, "while receiving the file");
    assert_eq!(
        destination, b"abc",
        "what came before the stall was written"
    );
    assert_eq!(
        reads(&hey).await,
        1,
        "bytes reached the destination: nothing is resent"
    );
}

#[tokio::test]
async fn a_blob_read_whole_whose_storage_body_stalls_is_a_network_timeout() {
    let stall = Duration::from_millis(300);
    let storage = raw(answers_then_stalls("200 OK")).await;
    let hey = redirecting(&storage.url()).await;

    let error = stalling(&hey.uri(), stall)
        .build()
        .unwrap()
        .get_blob(BLOB)
        .await
        .unwrap_err();

    assert_timeout(&error, true, "while receiving the file");
}

/// Storage sends the file a byte at a time, each under the bound, for several bounds and
/// many client timeouts in all.
#[tokio::test]
async fn a_slow_but_progressing_blob_download_succeeds() {
    let stall = Duration::from_millis(300);
    let pause = Duration::from_millis(100);
    let storage = raw(answers_slowly(12, pause)).await;
    let hey = redirecting(&storage.url()).await;

    let started = Instant::now();
    let mut destination = Vec::new();
    let (written, _) = stalling(&hey.uri(), stall)
        .timeout(pause / 2)
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .expect("a slow but progressing download goes through");

    assert_eq!(written, 12);
    let elapsed = started.elapsed();
    assert!(
        elapsed >= stall * 3,
        "took {elapsed:?}; the test needs {:?} to tell a stall bound from a whole cap",
        stall * 3
    );
}

/// HEY can send a blob itself rather than redirect to storage. Its answer comes within the
/// client's timeout; the file after it is held to the stall bound, not to the timeout.
#[tokio::test]
async fn a_blob_hey_sends_itself_is_not_capped_by_the_client_timeout() {
    let stall = Duration::from_millis(300);
    let pause = Duration::from_millis(100);
    let hey = raw(answers_slowly(12, pause)).await;

    let client = stalling(&hey.base(), stall)
        .timeout(pause / 2)
        .build()
        .unwrap();
    let mut destination = Vec::new();
    let (written, _) = client
        .download_blob(BLOB, &mut destination)
        .await
        .expect("a download HEY sends slowly goes through");
    assert_eq!(written, 12);

    let whole = client
        .get_blob(BLOB)
        .await
        .expect("and so does a whole read");
    assert_eq!(whole.body.len(), 12);
}

/// The hop to HEY keeps the client's timeout until HEY answers, as any API request does,
/// and not the storage stall bound.
#[tokio::test]
async fn a_blob_read_from_a_silent_hey_times_out_at_the_client_timeout() {
    let timeout = Duration::from_millis(200);
    let hey = raw(reads_and_never_answers).await;

    let started = Instant::now();
    let error = stalling(&hey.base(), Duration::from_secs(60))
        .timeout(timeout)
        .build()
        .unwrap()
        .get_blob(BLOB)
        .await
        .unwrap_err();
    let elapsed = started.elapsed();

    assert_eq!(error.code(), ErrorCode::Network, "{error}");
    assert!(error.is_retryable());
    assert!(
        error
            .to_string()
            .contains("HEY did not answer within 200ms"),
        "{error}"
    );
    assert!(
        elapsed >= timeout && elapsed < timeout * 10,
        "took {elapsed:?}; want the client's {timeout:?}"
    );
}

/// Only the storage transfers lost the whole cap.
#[tokio::test]
async fn api_requests_keep_the_client_timeout() {
    let timeout = Duration::from_millis(200);
    let hey = raw(answers_slowly(12, Duration::from_millis(100))).await;

    let started = Instant::now();
    let outcome = stalling(&hey.base(), Duration::from_secs(60))
        .timeout(timeout)
        .build()
        .unwrap()
        .get("/topics.json")
        .await;

    assert!(
        outcome.is_err(),
        "an API read slower than the client's timeout succeeded"
    );
    let elapsed = started.elapsed();
    assert!(
        elapsed < timeout * 5,
        "took {elapsed:?}; want the client's {timeout:?}"
    );
}

/// The bound times the transport, not the caller's destination. Storage sends one byte and
/// holds the rest until the destination has taken it, which takes several stall bounds:
/// were the clock running while the destination writes, the hop would be stalled by then,
/// and the rest would never arrive.
#[tokio::test]
async fn a_slow_destination_is_not_a_stall() {
    struct Slow {
        taken: Vec<u8>,
        pause: Duration,
        sleep: Option<std::pin::Pin<Box<tokio::time::Sleep>>>,
        written: Arc<tokio::sync::Notify>,
    }
    impl tokio::io::AsyncWrite for Slow {
        fn poll_write(
            self: std::pin::Pin<&mut Self>,
            cx: &mut std::task::Context<'_>,
            buf: &[u8],
        ) -> std::task::Poll<std::io::Result<usize>> {
            let this = self.get_mut();
            let pause = this.pause;
            let sleep = this
                .sleep
                .get_or_insert_with(|| Box::pin(tokio::time::sleep(pause)));
            if sleep.as_mut().poll(cx).is_pending() {
                return std::task::Poll::Pending;
            }
            this.sleep = None;
            this.taken.extend_from_slice(buf);
            this.written.notify_one();
            std::task::Poll::Ready(Ok(buf.len()))
        }
        fn poll_flush(
            self: std::pin::Pin<&mut Self>,
            _cx: &mut std::task::Context<'_>,
        ) -> std::task::Poll<std::io::Result<()>> {
            std::task::Poll::Ready(Ok(()))
        }
        fn poll_shutdown(
            self: std::pin::Pin<&mut Self>,
            _cx: &mut std::task::Context<'_>,
        ) -> std::task::Poll<std::io::Result<()>> {
            std::task::Poll::Ready(Ok(()))
        }
    }

    let stall = Duration::from_millis(100);
    let written = Arc::new(tokio::sync::Notify::new());
    let gate = written.clone();
    let storage = raw(move |mut stream: TcpStream| {
        let gate = gate.clone();
        async move {
            if read_request(&mut stream).await.is_none() {
                return;
            }
            let head = "HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nContent-Length: 3\r\n\r\nx";
            if stream.write_all(head.as_bytes()).await.is_err() {
                return;
            }
            if tokio::time::timeout(Duration::from_secs(10), gate.notified())
                .await
                .is_ok()
            {
                let _ = stream.write_all(b"yz").await;
            }
        }
    })
    .await;
    let hey = redirecting(&storage.url()).await;

    let mut destination = Slow {
        taken: Vec::new(),
        pause: stall * 3,
        sleep: None,
        written,
    };
    let (written, _) = stalling(&hey.uri(), stall)
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .expect("a slow destination is not a stalled network");
    assert_eq!(written, 3);
    assert_eq!(destination.taken, b"xyz");
}

/// A host that takes the connection and never speaks TLS fails at the connect budget — the
/// dial, the handshake and a proxy's CONNECT together — not the stall bound, as a timeout
/// naming the phase.
#[tokio::test]
async fn an_upload_whose_tls_handshake_never_finishes_times_out_connecting() {
    let connect = Duration::from_millis(300);
    let storage = raw(reads_and_never_answers).await;
    let hey = reserving(&format!(
        "https://{}/bucket/key?X-Amz-Signature={SECRET}",
        storage.addr
    ))
    .await;

    let started = Instant::now();
    let error = stalling(&hey.uri(), Duration::from_secs(60))
        .storage_bounds(connect, Duration::from_secs(60))
        .build()
        .unwrap()
        .attachments()
        .upload("a.txt", None, b"hello".as_slice())
        .await
        .unwrap_err();
    let elapsed = started.elapsed();

    assert_timeout(
        &error,
        true,
        "timed out while connecting to the storage service",
    );
    assert!(
        elapsed >= connect && elapsed < connect * 10,
        "took {elapsed:?}; want the connect budget of {connect:?}"
    );
}

/// The PUT for an https URL through an HTTP proxy that takes the CONNECT and never answers.
/// The storage host is not loopback, so nothing could skip the proxy, and the proxy is set
/// on the builder the shipped storage client is made from.
#[tokio::test]
async fn an_upload_through_a_black_hole_proxy_times_out_connecting() {
    let seen = Arc::new(Mutex::new(String::new()));
    let seen_by = seen.clone();
    let proxy = raw(move |mut stream| {
        let seen = seen_by.clone();
        async move {
            if let Some((head, _, _)) = read_head(&mut stream).await {
                *seen.lock().unwrap() = head.lines().next().unwrap_or_default().to_string();
            }
            std::future::pending::<()>().await;
        }
    })
    .await;
    let connect = Duration::from_millis(300);
    let shipped = Shipped::new(
        reqwest::Client::builder().proxy(reqwest::Proxy::all(proxy.base()).unwrap()),
        Duration::from_secs(60),
        connect,
        Duration::from_secs(60),
    )
    .unwrap();
    let request = Request::builder()
        .method(Method::PUT)
        .uri(format!(
            "https://storage.hey-sdk.test/bucket/key?X-Amz-Signature={SECRET}"
        ))
        .body(Bytes::from_static(b"hello"))
        .unwrap();
    let hop = Hop {
        transfer: Transfer::Upload,
        to_hey: false,
        origin: "https://storage.hey-sdk.test",
    };

    let started = Instant::now();
    let error = shipped.send(request, &hop).await.unwrap_err();
    let elapsed = started.elapsed();

    assert_timeout(
        &error,
        true,
        "timed out while connecting to the storage service",
    );
    assert!(elapsed < connect * 10, "took {elapsed:?}");
    assert_eq!(
        *seen.lock().unwrap(),
        "CONNECT storage.hey-sdk.test:443 HTTP/1.1",
        "the hop went through the proxy"
    );
}

/// A client on an HTTP client of the caller's own, which the storage hops go on too.
fn on_the_callers(base: &str, stall: Duration) -> ClientBuilder {
    stalling(base, stall)
        .http_client(crate::http::ReqwestClient::from_builder(reqwest::Client::builder()).unwrap())
}

/// On the caller's client the SDK still bounds what it can see: the answer's body, and the
/// wait for the answer to a storage hop that carries no body.
#[tokio::test]
async fn on_the_callers_client_a_blob_is_still_bounded_by_phase() {
    let stall = Duration::from_millis(300);

    let silent = raw(reads_and_never_answers).await;
    let hey = redirecting(&silent.url()).await;
    let mut destination = Vec::new();
    let error = on_the_callers(&hey.uri(), stall)
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .unwrap_err();
    assert_timeout(
        &error,
        true,
        "while waiting for the storage service to answer",
    );

    let stalling_body = raw(answers_then_stalls("200 OK")).await;
    let hey = redirecting(&stalling_body.url()).await;
    let mut destination = Vec::new();
    let error = on_the_callers(&hey.uri(), stall)
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .unwrap_err();
    assert_timeout(&error, false, "while receiving the file");
    assert_eq!(destination, b"abc");
}

#[tokio::test]
async fn on_the_callers_client_an_upload_whose_answer_body_stalls_keeps_the_status() {
    let stall = Duration::from_millis(300);
    let storage = raw(answers_then_stalls("201 Created")).await;
    let hey = reserving(&storage.url()).await;

    let started = Instant::now();
    on_the_callers(&hey.uri(), stall)
        .build()
        .unwrap()
        .attachments()
        .upload("a.txt", None, b"hello".as_slice())
        .await
        .expect("a 2xx whose body stalls is still stored");
    assert!(started.elapsed() < stall * 10);
}

/// Reads each request; the first connection gets a success head promising three bytes and
/// then nothing, every later one the whole answer.
fn stalls_before_the_body_once()
-> impl Fn(TcpStream) -> std::pin::Pin<Box<dyn Future<Output = ()> + Send>> + Send + Sync {
    let served = Arc::new(AtomicUsize::new(0));
    move |mut stream| {
        let first = served.fetch_add(1, Ordering::SeqCst) == 0;
        Box::pin(async move {
            if read_request(&mut stream).await.is_none() {
                return;
            }
            let head = "HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nContent-Length: 3\r\n\r\n";
            if first {
                let _ = stream.write_all(head.as_bytes()).await;
                std::future::pending::<()>().await;
            } else {
                let _ = stream.write_all(format!("{head}abc").as_bytes()).await;
                std::future::pending::<()>().await;
            }
        })
    }
}

/// Storage answers a success and stalls before the file's first byte: nothing reached the
/// destination, so the read is resent within its retry budget, as a stall before the answer
/// is.
#[tokio::test]
async fn a_blob_download_whose_storage_body_stalls_before_a_byte_is_resent() {
    let stall = Duration::from_millis(300);
    let storage = raw(stalls_before_the_body_once()).await;
    let hey = redirecting(&storage.url()).await;

    let mut destination = Vec::new();
    let (written, _) = stalling(&hey.uri(), stall)
        .max_retries(1)
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .expect("a stall before the first byte is resent");

    assert_eq!((written, destination.as_slice()), (3, &b"abc"[..]));
    assert_eq!((storage.accepted(), reads(&hey).await), (2, 2));
}

/// The same for a blob read whole: the stall before the first byte is resent.
#[tokio::test]
async fn a_blob_read_whole_whose_storage_body_stalls_before_a_byte_is_resent() {
    let stall = Duration::from_millis(300);
    let storage = raw(stalls_before_the_body_once()).await;
    let hey = redirecting(&storage.url()).await;

    let response = stalling(&hey.uri(), stall)
        .max_retries(1)
        .build()
        .unwrap()
        .get_blob(BLOB)
        .await
        .expect("a stall before the first byte is resent");

    assert_eq!(response.body, &b"abc"[..]);
    assert_eq!((storage.accepted(), reads(&hey).await), (2, 2));
}

/// Out of retries, the stall before the first byte is still the retryable network timeout.
#[tokio::test]
async fn a_blob_whose_storage_body_stalls_before_a_byte_fails_once_out_of_retries() {
    let stall = Duration::from_millis(300);
    let storage = raw(stalls_before_the_body_once()).await;
    let hey = redirecting(&storage.url()).await;

    let mut destination = Vec::new();
    let error = stalling(&hey.uri(), stall)
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .unwrap_err();

    assert_timeout(&error, true, "while receiving the file");
    assert!(destination.is_empty());
    assert_eq!(reads(&hey).await, 1);
}

/// A blob read whole that got a byte before the stall is not resent: only a stall before
/// the first byte is.
#[tokio::test]
async fn a_blob_read_whole_whose_storage_body_stalls_after_a_byte_is_not_resent() {
    let stall = Duration::from_millis(300);
    let storage = raw(answers_then_stalls("200 OK")).await;
    let hey = redirecting(&storage.url()).await;

    let error = stalling(&hey.uri(), stall)
        .max_retries(2)
        .build()
        .unwrap()
        .get_blob(BLOB)
        .await
        .unwrap_err();

    assert_timeout(&error, true, "while receiving the file");
    assert_eq!(reads(&hey).await, 1);
}

/// The caller's operation limit still ends a download, but once any byte has gone to the
/// destination its error is no longer one to send again: a retry would write the file twice.
#[tokio::test]
async fn an_operation_limit_after_a_byte_reached_the_destination_is_not_retryable() {
    let storage = raw(answers_slowly(100, Duration::from_millis(20))).await;
    let hey = redirecting(&storage.url()).await;

    let mut destination = Vec::new();
    let error = stalling(&hey.uri(), Duration::from_secs(30))
        .operation_timeout(Duration::from_millis(500))
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .unwrap_err();

    assert!(error.message().contains("timed out"), "{error}");
    assert!(
        !destination.is_empty(),
        "the test needs bytes written first"
    );
    assert!(!error.is_retryable(), "{error}");
}

/// The limit lapsing inside the destination's write, part of a piece taken: bytes are at
/// the destination though no piece finished, so the error is not retryable either.
#[tokio::test]
async fn an_operation_limit_during_a_partial_write_is_not_retryable() {
    /// Takes one byte, then never takes another; records the length of the first write.
    struct Partial(Vec<u8>, usize);
    impl tokio::io::AsyncWrite for Partial {
        fn poll_write(
            self: std::pin::Pin<&mut Self>,
            _cx: &mut std::task::Context<'_>,
            buf: &[u8],
        ) -> std::task::Poll<std::io::Result<usize>> {
            let this = self.get_mut();
            if this.0.is_empty() {
                this.1 = buf.len();
                this.0.push(buf[0]);
                std::task::Poll::Ready(Ok(1))
            } else {
                std::task::Poll::Pending
            }
        }
        fn poll_flush(
            self: std::pin::Pin<&mut Self>,
            _cx: &mut std::task::Context<'_>,
        ) -> std::task::Poll<std::io::Result<()>> {
            std::task::Poll::Ready(Ok(()))
        }
        fn poll_shutdown(
            self: std::pin::Pin<&mut Self>,
            _cx: &mut std::task::Context<'_>,
        ) -> std::task::Poll<std::io::Result<()>> {
            std::task::Poll::Ready(Ok(()))
        }
    }

    let mut destination = Partial(Vec::new(), 0);
    let error = stalling("https://hey.example", Duration::from_secs(30))
        .operation_timeout(Duration::from_millis(500))
        .http_client(OnePiece(b"abc"))
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .unwrap_err();

    assert!(error.message().contains("timed out"), "{error}");
    assert_eq!(
        (destination.0.len(), destination.1),
        (1, 3),
        "one byte of a three-byte piece went before the write stopped"
    );
    assert!(!error.is_retryable(), "{error}");
}

/// Bytes handed to a destination that never takes the first of them have not reached it:
/// the operation limit lapsing in that write stays retryable.
#[tokio::test]
async fn an_operation_limit_while_the_destination_takes_no_byte_stays_retryable() {
    /// Never takes a byte; records that it was asked to.
    struct Refusing(bool);
    impl tokio::io::AsyncWrite for Refusing {
        fn poll_write(
            self: std::pin::Pin<&mut Self>,
            _cx: &mut std::task::Context<'_>,
            _buf: &[u8],
        ) -> std::task::Poll<std::io::Result<usize>> {
            self.get_mut().0 = true;
            std::task::Poll::Pending
        }
        fn poll_flush(
            self: std::pin::Pin<&mut Self>,
            _cx: &mut std::task::Context<'_>,
        ) -> std::task::Poll<std::io::Result<()>> {
            std::task::Poll::Ready(Ok(()))
        }
        fn poll_shutdown(
            self: std::pin::Pin<&mut Self>,
            _cx: &mut std::task::Context<'_>,
        ) -> std::task::Poll<std::io::Result<()>> {
            std::task::Poll::Ready(Ok(()))
        }
    }

    let storage = raw(answers_slowly(3, Duration::ZERO)).await;
    let hey = redirecting(&storage.url()).await;

    let mut destination = Refusing(false);
    let error = stalling(&hey.uri(), Duration::from_secs(30))
        .operation_timeout(Duration::from_millis(500))
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .unwrap_err();

    assert!(
        destination.0,
        "the limit lapsed before the destination was asked to write"
    );
    assert!(error.message().contains("timed out"), "{error}");
    assert!(error.is_retryable(), "{error}");
}

/// A caller's client that answers with a success whose body is one piece, then nothing more.
struct OnePiece(&'static [u8]);

#[async_trait::async_trait]
impl crate::http::HttpClient for OnePiece {
    async fn send(
        &self,
        _request: Request<Bytes>,
    ) -> Result<crate::http::Response<crate::http::Body>, Error> {
        use futures_util::StreamExt as _;
        let piece = Bytes::from_static(self.0);
        let pieces = futures_util::stream::once(async move { Ok(piece) })
            .chain(futures_util::stream::pending())
            .boxed();
        Ok(crate::http::Response::builder()
            .status(200)
            .body(crate::http::Body::from_stream(pieces, None))
            .unwrap())
    }
}

/// Before any byte reaches the destination, the operation limit stays retryable.
#[tokio::test]
async fn an_operation_limit_before_any_byte_stays_retryable() {
    let storage = raw(reads_and_never_answers).await;
    let hey = redirecting(&storage.url()).await;

    let mut destination = Vec::new();
    let error = stalling(&hey.uri(), Duration::from_secs(30))
        .operation_timeout(Duration::from_millis(300))
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .unwrap_err();

    assert!(error.message().contains("timed out"), "{error}");
    assert!(error.is_retryable(), "{error}");
}

/// A caller's client that answers every request with a success whose body is empty pieces,
/// one every `every` (each ready at once when it is zero), and never a byte; it counts the
/// sends.
struct EmptyPieces {
    every: Duration,
    sends: Arc<AtomicUsize>,
}

#[async_trait::async_trait]
impl crate::http::HttpClient for EmptyPieces {
    async fn send(
        &self,
        _request: Request<Bytes>,
    ) -> Result<crate::http::Response<crate::http::Body>, Error> {
        self.sends.fetch_add(1, Ordering::SeqCst);
        let every = self.every;
        let pieces = futures_util::stream::unfold((), move |()| async move {
            if !every.is_zero() {
                tokio::time::sleep(every).await;
            }
            Some((Ok(Bytes::new()), ()))
        });
        Ok(crate::http::Response::builder()
            .status(200)
            .body(crate::http::Body::from_stream(pieces, None))
            .unwrap())
    }
}

/// Empty pieces are no bytes moving: a body that yields them faster than the stall bound
/// still stalls, before its first byte, so the read is resent and then fails retryable.
#[tokio::test]
async fn a_blob_body_of_empty_pieces_still_stalls_and_is_resent() {
    let stall = Duration::from_millis(300);
    let sends = Arc::new(AtomicUsize::new(0));
    let client = stalling("https://hey.example", stall)
        .max_retries(1)
        .http_client(EmptyPieces {
            every: stall / 6,
            sends: sends.clone(),
        })
        .build()
        .unwrap();

    let mut destination = Vec::new();
    let error = tokio::time::timeout(stall * 20, client.download_blob(BLOB, &mut destination))
        .await
        .expect("empty pieces held off the stall bound")
        .unwrap_err();

    assert_timeout(&error, true, "while receiving the file");
    assert!(destination.is_empty());
    assert_eq!(
        sends.load(Ordering::SeqCst),
        2,
        "a stall before a byte is resent"
    );
}

/// Empty pieces that are always ready never leave the timer a poll: the stall is still
/// judged, and the read still fails retryable.
#[tokio::test]
async fn a_blob_body_of_always_ready_empty_pieces_still_stalls() {
    let stall = Duration::from_millis(300);
    let sends = Arc::new(AtomicUsize::new(0));
    let client = stalling("https://hey.example", stall)
        .max_retries(0)
        .http_client(EmptyPieces {
            every: Duration::ZERO,
            sends: sends.clone(),
        })
        .build()
        .unwrap();

    let mut destination = Vec::new();
    let error = tokio::time::timeout(stall * 20, client.download_blob(BLOB, &mut destination))
        .await
        .expect("always-ready empty pieces held off the stall bound")
        .unwrap_err();

    assert_timeout(&error, true, "while receiving the file");
    assert!(destination.is_empty());
}

/// Reads the request, then answers a success declaring one byte more than a whole read
/// holds, sends `sent` of it and stalls.
fn declares_past_the_cap(
    sent: &'static [u8],
) -> impl Fn(TcpStream) -> std::pin::Pin<Box<dyn Future<Output = ()> + Send>> + Send + Sync {
    move |mut stream| {
        Box::pin(async move {
            if read_request(&mut stream).await.is_none() {
                return;
            }
            let head = format!(
                "HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nContent-Length: {}\r\n\r\n",
                crate::client::MAX_RESPONSE_BODY_BYTES + 1
            );
            let _ = stream.write_all(head.as_bytes()).await;
            let _ = stream.write_all(sent).await;
            std::future::pending::<()>().await;
        })
    }
}

/// A blob read whole is refused as too large on the length storage declares, at once: not
/// after waiting out a stall for a first byte, and not sent again.
#[tokio::test]
async fn a_blob_read_whole_declared_past_the_cap_is_refused_before_its_first_byte() {
    let stall = Duration::from_secs(1);
    let storage = raw(declares_past_the_cap(b"")).await;
    let hey = redirecting(&storage.url()).await;

    let started = Instant::now();
    let error = stalling(&hey.uri(), stall)
        .max_retries(1)
        .build()
        .unwrap()
        .get_blob(BLOB)
        .await
        .unwrap_err();

    assert!(error.is_response_too_large(), "{error}");
    assert!(started.elapsed() < stall, "waited {:?}", started.elapsed());
    assert_eq!((storage.accepted(), reads(&hey).await), (1, 1));
}

/// A download writes as it reads and holds no cap: the declared length does not refuse it.
#[tokio::test]
async fn a_blob_download_declared_past_the_cap_is_not_refused() {
    let stall = Duration::from_millis(300);
    let storage = raw(declares_past_the_cap(b"abc")).await;
    let hey = redirecting(&storage.url()).await;

    let mut destination = Vec::new();
    let error = stalling(&hey.uri(), stall)
        .build()
        .unwrap()
        .download_blob(BLOB, &mut destination)
        .await
        .unwrap_err();

    assert_timeout(&error, false, "while receiving the file");
    assert_eq!(destination, b"abc");
}
