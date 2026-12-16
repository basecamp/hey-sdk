//! The response body cap: what is refused, at which byte, and with which error.

mod support;

use std::time::{Duration, Instant};

use hey_sdk::{Client, Config, ErrorCode, StaticTokenProvider};
use serde_json::json;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::TcpListener;
use wiremock::matchers::{method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::{TOKEN, builder, client};

#[tokio::test]
async fn a_body_at_the_cap_reads_whole_and_one_declared_past_it_never_starts() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/at-the-cap"))
        .respond_with(ResponseTemplate::new(200).set_body_string("x".repeat(64)))
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/past-the-cap"))
        .respond_with(ResponseTemplate::new(200).set_body_string("x".repeat(65)))
        .mount(&server)
        .await;

    let client = builder(&server)
        .max_response_body_bytes(64)
        .build()
        .unwrap();

    assert_eq!(client.get("/at-the-cap").await.unwrap().body.len(), 64);
    let refused = client.get("/past-the-cap").await.unwrap_err();
    assert!(refused.is_response_too_large());
    assert_eq!(refused.code(), ErrorCode::Api);
    assert_eq!(
        refused.message(),
        "GET /past-the-cap: response body exceeds 64 bytes"
    );
}

/// An answer that declares no length is refused on the first byte past the cap instead.
/// The server here answers once, so the refusal standing rather than a connection failure
/// is also what says the request was not sent again.
#[tokio::test]
async fn a_streamed_body_is_refused_the_moment_it_passes_the_cap() {
    let address = serve_one_chunked_answer(vec![b'x'; 4096]).await;
    let client = Client::builder(Config::default().with_base_url(address))
        .token_provider(StaticTokenProvider::new(TOKEN))
        .http_client(support::http_client())
        .max_response_body_bytes(1024)
        .base_delay(Duration::from_millis(1))
        .max_jitter(Duration::ZERO)
        .build()
        .unwrap();

    let refused = client.get("/items").await.unwrap_err();

    assert!(refused.is_response_too_large());
    assert_eq!(
        refused.message(),
        "GET /items: response body exceeds 1024 bytes"
    );
}

/// What the request asked for decides how much may come back, not what the server labels
/// the answer: a document the SDK parses is held to the configured cap, and a blob or an
/// export to the far larger fixed one.
#[tokio::test]
async fn what_was_asked_for_decides_how_much_may_come_back() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/big"))
        .respond_with(ResponseTemplate::new(200).set_body_string("%".repeat(4096)))
        .mount(&server)
        .await;

    let client = builder(&server)
        .max_response_body_bytes(1024)
        .build()
        .unwrap();

    assert_eq!(client.get_blob("/big").await.unwrap().body.len(), 4096);
    assert_eq!(client.get_csv("/big").await.unwrap().body.len(), 4096);
    assert!(
        client
            .get_html("/big")
            .await
            .unwrap_err()
            .is_response_too_large()
    );
    assert!(
        client
            .get("/big")
            .await
            .unwrap_err()
            .is_response_too_large()
    );
}

/// The status is what matters about a failure, and a body too long to read is no reason to
/// lose it.
#[tokio::test]
async fn an_oversized_error_body_still_reports_the_status_it_came_with() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/denied"))
        .respond_with(
            ResponseTemplate::new(401)
                .insert_header("X-Request-Id", "req-7f3a")
                .set_body_string("e".repeat(4096)),
        )
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/broken"))
        .respond_with(ResponseTemplate::new(500).set_body_string("e".repeat(4096)))
        .mount(&server)
        .await;

    let client = builder(&server)
        .max_response_body_bytes(1024)
        .max_retries(0)
        .build()
        .unwrap();
    let denied = client.get("/denied").await.unwrap_err();
    let broken = client.get("/broken").await.unwrap_err();

    assert_eq!(denied.code(), ErrorCode::Auth);
    assert_eq!(denied.http_status(), Some(401));
    assert_eq!(denied.request_id(), Some("req-7f3a"));
    assert!(denied.is_response_too_large());
    assert_eq!(
        denied.hint(),
        Some("GET /denied: response body exceeds 1024 bytes")
    );

    assert_eq!(broken.code(), ErrorCode::Api);
    assert_eq!(broken.http_status(), Some(500));
    assert!(broken.is_retryable());
    assert!(broken.is_response_too_large());
    assert_eq!(server.received_requests().await.unwrap().len(), 2);
}

#[tokio::test]
async fn a_cap_of_zero_asks_for_the_default_rather_than_for_nothing() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/big"))
        .respond_with(ResponseTemplate::new(200).set_body_string("%".repeat(4096)))
        .mount(&server)
        .await;

    let client = builder(&server).max_response_body_bytes(0).build().unwrap();

    assert_eq!(client.get("/big").await.unwrap().body.len(), 4096);
}

/// `Retry-After` carries either a count of seconds or the HTTP-date the wait is over.
#[tokio::test]
async fn a_retry_after_date_is_waited_out_as_the_seconds_it_leaves() {
    let server = MockServer::start().await;
    let in_two_seconds = (jiff::Timestamp::now() + jiff::SignedDuration::from_secs(2))
        .strftime("%a, %d %b %Y %H:%M:%S GMT")
        .to_string();
    Mock::given(method("GET"))
        .and(path("/items"))
        .respond_with(
            ResponseTemplate::new(429).insert_header("Retry-After", in_two_seconds.as_str()),
        )
        .up_to_n_times(1)
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/items"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!([])))
        .mount(&server)
        .await;

    let started = Instant::now();
    client(&server).get("/items").await.unwrap();
    let waited = started.elapsed();

    assert_eq!(server.received_requests().await.unwrap().len(), 2);
    assert!(
        waited >= Duration::from_secs(1),
        "resent after only {waited:?}, so the date was not read as a wait"
    );
}

/// One answer with a chunked body and no `Content-Length`, which is what a streamed answer
/// looks like on the wire; wiremock always declares a length.
async fn serve_one_chunked_answer(body: Vec<u8>) -> String {
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let address = listener.local_addr().unwrap();
    tokio::spawn(async move {
        let (mut stream, _) = listener.accept().await.unwrap();
        if stream.read(&mut [0; 1024]).await.unwrap_or(0) == 0 {
            return;
        }
        let head = b"HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nTransfer-Encoding: chunked\r\n\r\n";
        if stream.write_all(head).await.is_err() {
            return;
        }
        for chunk in body.chunks(64) {
            let framed = [format!("{:x}\r\n", chunk.len()).as_bytes(), chunk, b"\r\n"].concat();
            if stream.write_all(&framed).await.is_err() {
                return;
            }
        }
        let _ = stream.write_all(b"0\r\n\r\n").await;
    });
    format!("http://{address}")
}

/// A failure's body is read to its first `MAX_ERROR_BODY_BYTES` and no further: a refusal
/// that streams on past them and never ends is still its status's error, at once, keeping
/// that much of the body.
#[tokio::test]
async fn a_failure_is_read_only_to_the_error_bound() {
    reads_a_stalled_failure_to_the_error_bound(None, 1).await;
}

/// The same holds where the client's own cap is exactly the error bound, and where the
/// server stalls having sent exactly that much: no byte past it is waited for.
#[tokio::test]
async fn a_failure_is_read_only_to_the_error_bound_at_a_cap_equal_to_it() {
    let limit = hey_sdk::error::MAX_ERROR_BODY_BYTES;
    reads_a_stalled_failure_to_the_error_bound(Some(limit), 0).await;
    reads_a_stalled_failure_to_the_error_bound(Some(limit), 1).await;
    reads_a_stalled_failure_to_the_error_bound(None, 0).await;
}

/// Asks for a 404 whose body runs `extra` chunks past the error bound and then never ends.
async fn reads_a_stalled_failure_to_the_error_bound(cap: Option<usize>, extra: usize) {
    let limit = hey_sdk::error::MAX_ERROR_BODY_BYTES;
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let address = listener.local_addr().unwrap();
    let server = tokio::spawn(async move {
        let (mut stream, _) = listener.accept().await.unwrap();
        let _ = stream.read(&mut [0; 1024]).await;
        let head = b"HTTP/1.1 404 Not Found\r\nContent-Type: text/plain\r\nTransfer-Encoding: chunked\r\n\r\n";
        let _ = stream.write_all(head).await;
        let chunk = vec![b'x'; 64 * 1024];
        for _ in 0..(limit / chunk.len() + extra) {
            let framed = [format!("{:x}\r\n", chunk.len()).as_bytes(), &chunk, b"\r\n"].concat();
            if stream.write_all(&framed).await.is_err() {
                return;
            }
        }
        // The body never ends: a client that reads it whole waits here.
        tokio::time::sleep(Duration::from_secs(60)).await;
    });
    let mut builder = Client::builder(Config::default().with_base_url(format!("http://{address}")))
        .token_provider(StaticTokenProvider::new(TOKEN))
        .http_client(support::http_client())
        .max_retries(0);
    if let Some(cap) = cap {
        builder = builder.max_response_body_bytes(cap);
    }
    let client = builder.build().unwrap();

    let refused = tokio::time::timeout(Duration::from_secs(10), client.get("/items"))
        .await
        .expect("the client waited for the rest of the failure's body")
        .unwrap_err();
    server.abort();

    assert_eq!(refused.code(), ErrorCode::NotFound);
    assert_eq!(refused.http_status(), Some(404));
    assert_eq!(refused.body().map(<[u8]>::len), Some(limit));
}
