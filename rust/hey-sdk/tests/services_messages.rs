//! Wire-level tests for deleting a message rather than its thread.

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
