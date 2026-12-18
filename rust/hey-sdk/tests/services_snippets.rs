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

/// A field left `None` is left off the wire, so HEY leaves it alone.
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
        .update_snippet(44, Some("Scheduling"), None)
        .await
        .unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(
        body(&requests[0].body),
        json!({"snippet": {"name": "Scheduling"}})
    );
}

/// Empty content is sent, which clears it. An empty name is left off the wire, since HEY
/// would save a blank one as "Snippet".
#[tokio::test]
async fn empty_content_clears_it_and_an_empty_name_stays_off_the_wire() {
    let server = MockServer::start().await;
    Mock::given(method("PATCH"))
        .and(path("/snippets/44.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;

    client(&server)
        .snippets()
        .update_snippet(44, Some(""), Some(""))
        .await
        .unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(body(&requests[0].body), json!({"snippet": {"content": ""}}));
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
