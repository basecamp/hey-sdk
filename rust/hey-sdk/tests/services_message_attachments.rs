//! Wire-level tests for listing a message's attachments, describing one and rendering its pages.

mod support;

use std::sync::{Arc, Mutex};

use hey_sdk::ErrorCode;
use hey_sdk::observability::{Hooks, OperationInfo, OperationState};
use serde_json::json;
use wiremock::matchers::{method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::{builder, client};

/// What each operation named as its record: resource type and id.
#[derive(Default)]
struct Records(Mutex<Vec<(String, Option<i64>)>>);

impl Hooks for Records {
    fn on_operation_start(&self, op: &OperationInfo) -> OperationState {
        self.0
            .lock()
            .unwrap()
            .push((op.resource_type.to_string(), op.resource_id));
        None
    }
}

#[tokio::test]
async fn a_message_lists_its_attachments_by_position() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/messages/42/attachments.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!([
            {"attachment": 1, "filename": "invoice.pdf", "content_type": "application/pdf", "byte_size": 52_000},
            {"attachment": 2, "filename": "notes.txt", "content_type": "text/plain", "byte_size": 300}
        ])))
        .expect(1)
        .mount(&server)
        .await;

    let attachments = client(&server)
        .messages()
        .list_attachments(42)
        .await
        .unwrap();
    let listed: Vec<(i32, &str)> = attachments
        .iter()
        .map(|a| (a.attachment, a.filename.as_str()))
        .collect();
    assert_eq!(listed, [(1, "invoice.pdf"), (2, "notes.txt")]);
}

#[tokio::test]
async fn an_attachment_is_described_by_its_position_under_its_message() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/messages/42/attachments/2.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "filename": "notes.txt",
            "content_type": "text/plain",
            "byte_size": 300_000,
            "page_count": null,
            "text": "Hello",
            "text_truncated": true
        })))
        .expect(1)
        .mount(&server)
        .await;
    let records = Arc::new(Records::default());
    let client = builder(&server).hooks(records.clone()).build().unwrap();

    let attachment = client.messages().get_attachment(42, 2).await.unwrap();
    assert_eq!(attachment.filename, "notes.txt");
    assert_eq!(attachment.content_type, "text/plain");
    assert_eq!(attachment.byte_size, 300_000);
    assert_eq!(attachment.page_count, None);
    assert_eq!(attachment.text.as_deref(), Some("Hello"));
    assert_eq!(attachment.text_truncated, Some(true));
    assert_eq!(
        records.0.lock().unwrap().clone(),
        [("attachment".to_string(), Some(2))]
    );
}

#[tokio::test]
async fn a_pdf_attachment_counts_its_pages() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "filename": "invoice.pdf",
            "content_type": "application/pdf",
            "byte_size": 52_000,
            "page_count": 3
        })))
        .mount(&server)
        .await;

    let attachment = client(&server)
        .messages()
        .get_attachment(42, 1)
        .await
        .unwrap();
    assert_eq!(attachment.page_count, Some(3));
    assert_eq!(attachment.text, None);
    assert_eq!(attachment.text_truncated, None);
}

#[tokio::test]
async fn a_page_is_rendered_as_a_base64_jpeg() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/messages/42/attachments/1/pages/2.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "page": 2,
            "page_count": 3,
            "content_type": "image/jpeg",
            "image": "/9j/4AAQSkZJRg=="
        })))
        .expect(1)
        .mount(&server)
        .await;
    let records = Arc::new(Records::default());
    let client = builder(&server).hooks(records.clone()).build().unwrap();

    let page = client
        .messages()
        .get_attachment_page(42, 1, 2)
        .await
        .unwrap();
    assert_eq!(page.page, 2);
    assert_eq!(page.page_count, 3);
    assert_eq!(page.content_type, "image/jpeg");
    assert_eq!(page.image, "/9j/4AAQSkZJRg==");
    assert_eq!(
        records.0.lock().unwrap().clone(),
        [("attachment_page".to_string(), Some(2))]
    );
}

#[tokio::test]
async fn a_page_hey_cannot_render_says_why() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .respond_with(
            ResponseTemplate::new(422).set_body_json(json!({"error": "password_protected"})),
        )
        .mount(&server)
        .await;

    let error = client(&server)
        .messages()
        .get_attachment_page(42, 1, 1)
        .await
        .unwrap_err();
    assert_eq!(error.code(), ErrorCode::Validation);
    let reasons: Vec<String> = error
        .field_errors()
        .into_iter()
        .map(|reason| reason.message)
        .collect();
    assert_eq!(reasons, ["password_protected"]);
}

#[tokio::test]
async fn an_attachment_of_a_message_in_spam_is_forbidden() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .respond_with(ResponseTemplate::new(403).set_body_json(json!({"error": "spam"})))
        .mount(&server)
        .await;

    let error = client(&server)
        .messages()
        .get_attachment(42, 1)
        .await
        .unwrap_err();
    assert_eq!(error.code(), ErrorCode::Forbidden);
}

#[tokio::test]
async fn an_attachment_not_on_the_message_is_not_found() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .respond_with(ResponseTemplate::new(404))
        .mount(&server)
        .await;

    let error = client(&server)
        .messages()
        .get_attachment_page(42, 1, 9)
        .await
        .unwrap_err();
    assert_eq!(error.code(), ErrorCode::NotFound);
}
