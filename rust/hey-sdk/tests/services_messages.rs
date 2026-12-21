//! Wire-level tests for deleting a message rather than its thread, and for downloading its
//! original email.

mod support;

use std::pin::Pin;
use std::sync::{Arc, Mutex};
use std::task::{Context, Poll};
use std::time::Duration;

use hey_sdk::observability::{Hooks, OperationInfo, OperationState};
use hey_sdk::{Error, ErrorCode};
use tokio::io::AsyncWrite;
use wiremock::matchers::{header, method, path, query_param_is_missing};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::{builder, client};

#[tokio::test]
async fn delete_trashes_one_entry_with_no_draft_only_filter_or_read_back() {
    let server = MockServer::start().await;
    Mock::given(method("DELETE"))
        .and(path("/messages/42.json"))
        .and(header("Accept", "application/json"))
        .and(query_param_is_missing("status"))
        .respond_with(ResponseTemplate::new(204))
        .expect(1)
        .mount(&server)
        .await;

    client(&server).messages().delete(42).await.unwrap();
    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests.len(), 1);
    assert!(requests[0].body.is_empty());
}

#[tokio::test]
async fn delete_reports_an_inaccessible_message() {
    let server = MockServer::start().await;
    Mock::given(method("DELETE"))
        .and(path("/messages/42.json"))
        .respond_with(ResponseTemplate::new(404))
        .mount(&server)
        .await;
    let error = client(&server).messages().delete(42).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::NotFound);
}

const ORIGINAL: &str =
    "From: ada@example.com\r\nTo: bob@example.com\r\nSubject: Plans\r\n\r\nSee you Friday.\r\n";

#[tokio::test]
async fn download_original_writes_the_email_source_from_the_path_as_written() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/messages/42/original"))
        .and(header("Accept", "message/rfc822"))
        .respond_with(ResponseTemplate::new(200).set_body_raw(ORIGINAL, "message/rfc822"))
        .expect(1)
        .mount(&server)
        .await;

    let mut destination = Vec::new();
    let (written, headers) = client(&server)
        .messages()
        .download_original(42, &mut destination)
        .await
        .unwrap();

    assert_eq!(written, ORIGINAL.len() as u64);
    assert_eq!(destination, ORIGINAL.as_bytes());
    assert_eq!(headers["content-type"], "message/rfc822");
}

#[tokio::test]
async fn download_original_of_a_message_never_emailed_is_not_found_and_writes_nothing() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/messages/42/original"))
        .respond_with(ResponseTemplate::new(404))
        .mount(&server)
        .await;

    let mut destination = Vec::new();
    let error = client(&server)
        .messages()
        .download_original(42, &mut destination)
        .await
        .unwrap_err();
    assert_eq!(error.code(), ErrorCode::NotFound);
    assert!(destination.is_empty());
}

/// How each operation ended, as the hooks heard it: its error's code and whether it may be
/// sent again.
#[derive(Default)]
struct Endings(Mutex<Vec<Result<(), (ErrorCode, bool)>>>);

impl Hooks for Endings {
    fn on_operation_end(
        &self,
        _op: &OperationInfo,
        _state: OperationState,
        outcome: Result<(), &Error>,
        _duration: Duration,
    ) {
        self.0
            .lock()
            .unwrap()
            .push(outcome.map_err(|error| (error.code(), error.is_retryable())));
    }
}

/// A destination that takes nothing: a full disk.
struct Full;

impl AsyncWrite for Full {
    fn poll_write(
        self: Pin<&mut Self>,
        _: &mut Context<'_>,
        _: &[u8],
    ) -> Poll<std::io::Result<usize>> {
        Poll::Ready(Err(std::io::Error::other("disk full")))
    }

    fn poll_flush(self: Pin<&mut Self>, _: &mut Context<'_>) -> Poll<std::io::Result<()>> {
        Poll::Ready(Ok(()))
    }

    fn poll_shutdown(self: Pin<&mut Self>, _: &mut Context<'_>) -> Poll<std::io::Result<()>> {
        Poll::Ready(Ok(()))
    }
}

#[tokio::test]
async fn download_original_ends_once_the_bytes_are_written_not_when_hey_answers() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/messages/42/original"))
        .respond_with(ResponseTemplate::new(200).set_body_raw(ORIGINAL, "message/rfc822"))
        .mount(&server)
        .await;
    let endings = Arc::new(Endings::default());
    let client = builder(&server).hooks(endings.clone()).build().unwrap();

    let error = client
        .messages()
        .download_original(42, &mut Full)
        .await
        .unwrap_err();
    let mut destination = Vec::new();
    client
        .messages()
        .download_original(42, &mut destination)
        .await
        .unwrap();

    assert_eq!(
        *endings.0.lock().unwrap(),
        [Err((error.code(), error.is_retryable())), Ok(())]
    );
    assert_eq!(destination, ORIGINAL.as_bytes());
}

/// A destination that takes the first few bytes and then stops taking any: a disk that hangs.
struct Hangs(usize);

impl AsyncWrite for Hangs {
    fn poll_write(
        mut self: Pin<&mut Self>,
        _: &mut Context<'_>,
        buf: &[u8],
    ) -> Poll<std::io::Result<usize>> {
        if self.0 == 0 {
            Poll::Pending
        } else {
            let taken = self.0.min(buf.len());
            self.0 -= taken;
            Poll::Ready(Ok(taken))
        }
    }

    fn poll_flush(self: Pin<&mut Self>, _: &mut Context<'_>) -> Poll<std::io::Result<()>> {
        Poll::Ready(Ok(()))
    }

    fn poll_shutdown(self: Pin<&mut Self>, _: &mut Context<'_>) -> Poll<std::io::Result<()>> {
        Poll::Ready(Ok(()))
    }
}

#[tokio::test]
async fn download_original_timed_out_after_bytes_were_written_is_final_for_the_hooks_too() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/messages/42/original"))
        .respond_with(ResponseTemplate::new(200).set_body_raw(ORIGINAL, "message/rfc822"))
        .mount(&server)
        .await;
    let endings = Arc::new(Endings::default());
    let client = builder(&server)
        .hooks(endings.clone())
        .operation_timeout(Duration::from_millis(100))
        .build()
        .unwrap();

    let error = client
        .messages()
        .download_original(42, &mut Hangs(4))
        .await
        .unwrap_err();

    assert!(error.message().contains("timed out"), "{error}");
    assert!(!error.is_retryable());
    assert_eq!(*endings.0.lock().unwrap(), [Err((error.code(), false))]);
}

/// A send HEY kept as a draft fails naming the draft and the key the create went out with.
#[tokio::test]
async fn a_send_kept_as_a_draft_carries_the_key_it_went_out_with() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/messages.json"))
        .respond_with(ResponseTemplate::new(302).insert_header("Location", "/messages/77/edit"))
        .expect(1)
        .mount(&server)
        .await;
    let keyed = client(&server).with_idempotency_key("key-draft").unwrap();

    let error = keyed
        .messages()
        .send(&hey_sdk::services::messages::MessageContent {
            subject: "Lunch".into(),
            content: "Noon?".into(),
            to: vec!["maria@example.com".into()],
            acting_sender_id: Some(314),
            ..Default::default()
        })
        .await
        .unwrap_err();

    assert_eq!(error.kept_draft_id(), Some(77));
    assert_eq!(error.idempotency_key(), Some("key-draft"));
}
