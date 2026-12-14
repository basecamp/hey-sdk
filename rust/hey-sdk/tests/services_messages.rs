//! Wire-level tests for deleting a message rather than its thread, and for downloading its
//! original email.

mod support;

use hey_sdk::ErrorCode;
use wiremock::matchers::{header, method, path, query_param_is_missing};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::client;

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
