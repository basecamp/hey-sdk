//! Wire-level tests for the `snippets` service: what each call sends and how it reads what HEY answers, against literal bodies.

mod support;

use serde_json::{Value, json};
use wiremock::matchers::{method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::client;

#[tokio::test]
async fn saving_a_snippet_carries_its_name_and_content_and_answers_the_snippet() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/snippets.json"))
        .respond_with(ResponseTemplate::new(201).set_body_json(json!({
            "id": 44,
            "name": "Scheduling reply",
            "content": "Does Tuesday work?",
            "content_html": "<div>Does Tuesday work?</div>"
        })))
        .mount(&server)
        .await;

    let snippet = client(&server)
        .snippets()
        .create_snippet("Scheduling reply", "<div>Does Tuesday work?</div>")
        .await
        .unwrap();

    assert_eq!(snippet.id, 44);
    assert_eq!(snippet.name.as_deref(), Some("Scheduling reply"));
    let requests = server.received_requests().await.unwrap();
    assert_eq!(
        body(&requests[0].body),
        json!({"snippet": {"name": "Scheduling reply", "content": "<div>Does Tuesday work?</div>"}})
    );
}

/// An empty field is left off the wire, so HEY leaves what it names alone.
#[tokio::test]
async fn a_revision_that_names_only_the_name_sends_only_the_name() {
    let server = MockServer::start().await;
    Mock::given(method("PATCH"))
        .and(path("/snippets/44.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;

    client(&server)
        .snippets()
        .update_snippet(44, "Scheduling", "")
        .await
        .unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(
        body(&requests[0].body),
        json!({"snippet": {"name": "Scheduling"}})
    );
}

#[tokio::test]
async fn throwing_a_snippet_away_deletes_it_by_id() {
    let server = MockServer::start().await;
    Mock::given(method("DELETE"))
        .and(path("/snippets/44.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;

    client(&server).snippets().delete(44).await.unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests[0].url.path(), "/snippets/44.json");
}

fn body(raw: &[u8]) -> Value {
    serde_json::from_slice(raw).unwrap()
}
