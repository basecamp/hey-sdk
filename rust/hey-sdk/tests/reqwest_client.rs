//! The shipped [`ReqwestClient`] keeps a request's URL out of the error a transport failure
//! becomes. reqwest writes the URL into its own error text, and a signed attachment or
//! upload URL carries its credential in the query, so neither the hint nor the source
//! chain may show it.

#![cfg(feature = "reqwest")]
#![allow(clippy::unwrap_used, clippy::expect_used)]

use std::error::Error as _;
use std::time::Duration;

use bytes::Bytes;
use hey_sdk::http::{HttpClient, Request, ReqwestClient};
use hey_sdk::{Error, ErrorCode};
use tokio::net::TcpListener;

const SIGNATURE: &str = "sig-4f3c2a1b-never-logged";

fn client() -> ReqwestClient {
    ReqwestClient::with_timeout(Duration::from_secs(5)).unwrap()
}

fn signed_request(port: u16) -> Request<Bytes> {
    Request::get(format!(
        "http://127.0.0.1:{port}/storage/blob?signature={SIGNATURE}"
    ))
    .body(Bytes::new())
    .unwrap()
}

/// Every rendering a caller or a log would see: the error itself, its hint and each link
/// of its source chain, by `Display` and by `Debug`.
fn renderings(error: &Error) -> Vec<String> {
    let mut seen = vec![format!("{error}"), format!("{error:?}")];
    seen.extend(error.hint().map(str::to_owned));
    let mut source = error.source();
    while let Some(cause) = source {
        seen.push(format!("{cause}"));
        seen.push(format!("{cause:?}"));
        source = cause.source();
    }
    seen
}

fn assert_signature_withheld(error: &Error) {
    assert_eq!(error.code(), ErrorCode::Network);
    assert!(
        error.source().is_some(),
        "the transport failure is chained as the cause"
    );
    assert!(
        error.hint().is_some_and(|hint| !hint.is_empty()),
        "the failure is still described"
    );
    for text in renderings(error) {
        assert!(
            !text.contains(SIGNATURE),
            "the signed query leaked into {text:?}"
        );
    }
}

#[tokio::test]
async fn a_refused_connection_withholds_the_signed_query() {
    let port = TcpListener::bind("127.0.0.1:0")
        .await
        .unwrap()
        .local_addr()
        .unwrap()
        .port();

    let error = client().send(signed_request(port)).await.err().unwrap();
    assert_signature_withheld(&error);
}

/// A connection refused sent nothing, so a create it carried cannot have happened: the error
/// says so, and the client does not probe for key support over it.
#[tokio::test]
async fn a_refused_connection_is_never_sent() {
    let port = TcpListener::bind("127.0.0.1:0")
        .await
        .unwrap()
        .local_addr()
        .unwrap()
        .port();

    let error = client().send(signed_request(port)).await.err().unwrap();
    assert!(error.is_never_sent());
}

/// The shipped transport keeps no cookie jar and sends no cookie: HEY's session cookie would
/// otherwise ride beside the bearer token, and its `Fresh-After` must come from the header the
/// SDK reads, not a cookie (docs/write-consistency.md).
#[tokio::test]
async fn the_transport_keeps_and_sends_no_cookies() {
    use wiremock::matchers::method;
    use wiremock::{Mock, MockServer, ResponseTemplate};

    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .respond_with(
            ResponseTemplate::new(200)
                .insert_header("Set-Cookie", "session=abc; Path=/")
                .insert_header("Set-Cookie", "fresh_after=v1.cookie; Path=/"),
        )
        .mount(&server)
        .await;
    let http = client();
    for _ in 0..2 {
        let request = Request::get(format!("{}/boxes.json", server.uri()))
            .body(Bytes::new())
            .unwrap();
        http.send(request).await.unwrap();
    }
    let received = server.received_requests().await.unwrap();
    assert_eq!(received.len(), 2);
    for request in received {
        assert!(
            !request.headers.contains_key("cookie"),
            "{:?}",
            request.headers
        );
    }
}
