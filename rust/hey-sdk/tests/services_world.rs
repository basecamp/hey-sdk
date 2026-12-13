//! Wire-level tests for the `world` service: what each call sends and how it reads what HEY answers, against literal bodies.

mod support;

use hey_sdk::ErrorCode;
use hey_sdk::models::{UpdateWorldPostRequestContent, WorldPostParams};
use hey_sdk::services::WORLD_ADDRESS;
use hey_sdk::services::world::GetWorldListParams;
use serde_json::json;
use wiremock::matchers::{body_json, method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::client;

#[tokio::test]
async fn publishing_addresses_the_world_and_answers_the_post_token() {
    let server = MockServer::start().await;
    mock_identity(&server).await;
    mock_publish(&server, "/world/posts/a1b2c3d4").await;

    let token = client(&server)
        .world()
        .publish("On writing less", "<div>Fewer words, more meaning.</div>")
        .await
        .unwrap();

    assert_eq!(token, "a1b2c3d4");
    assert_eq!(
        sent_form(&server).await,
        [
            "acting_sender_id=42".to_string(),
            "message[subject]=On writing less".to_string(),
            "message[content]=<div>Fewer words, more meaning.</div>".to_string(),
            format!("entry[addressed][directly]={WORLD_ADDRESS}"),
            "entry[status]=active".to_string(),
        ]
    );
}

/// A landing that is not a post — a draft HEY kept unsent, an account page — is no publish:
/// an API error carrying the status, naming where it landed.
#[tokio::test]
async fn a_message_that_did_not_become_a_post_says_where_it_landed() {
    let server = MockServer::start().await;
    mock_identity(&server).await;
    mock_publish(&server, "/topics/4471829").await;

    let refused = client(&server)
        .world()
        .publish("On writing less", "<div>Fewer words.</div>")
        .await
        .unwrap_err();

    assert_eq!(refused.code(), ErrorCode::Api);
    assert_eq!(refused.http_status(), Some(302));
    assert_eq!(
        refused.message(),
        "HEY answered HTTP 302 to /topics/4471829, not this write's success answer, so the write is not confirmed"
    );
}

const POST: &str = r#"{"post":{"id":42,"token":"a1b2c3d4","subject":"On writing less, revisited","summary":"Less","content":"<p>Less</p>","list_email_address":"david@example.com","delivered":false,"deliverable":true,"pinned_at":null,"url":"https://world.hey.com/david/on-writing-less-a1b2c3d4","created_at":"2026-12-01T10:00:00Z","updated_at":"2026-12-11T10:00:00Z"}}"#;

#[tokio::test]
async fn an_edit_sends_json_and_reads_the_saved_post() {
    let server = MockServer::start().await;
    Mock::given(method("PATCH"))
        .and(path("/world/posts/a1b2c3d4.json"))
        .and(body_json(
            json!({"world_post": {"subject": "On writing less, revisited"}}),
        ))
        .respond_with(ResponseTemplate::new(200).set_body_raw(POST, "application/json"))
        .expect(1)
        .mount(&server)
        .await;

    let body = UpdateWorldPostRequestContent {
        world_post: WorldPostParams {
            subject: Some("On writing less, revisited".into()),
            content: None,
        },
    };
    let saved = client(&server)
        .world()
        .update_post("a1b2c3d4", &body)
        .await
        .unwrap();
    assert_eq!(
        saved.post.subject.as_deref(),
        Some("On writing less, revisited")
    );
}

#[tokio::test]
async fn deleting_and_pinning_a_post_name_it_by_its_token() {
    let server = MockServer::start().await;
    for (verb, at) in [
        ("DELETE", "/world/posts/a1b2c3d4.json"),
        ("POST", "/world/posts/a1b2c3d4/pins.json"),
        ("DELETE", "/world/posts/a1b2c3d4/pins.json"),
    ] {
        Mock::given(method(verb))
            .and(path(at))
            .respond_with(ResponseTemplate::new(204))
            .expect(1)
            .mount(&server)
            .await;
    }

    let world = client(&server);
    let world = world.world();
    world.pin_post("a1b2c3d4").await.unwrap();
    world.unpin_post("a1b2c3d4").await.unwrap();
    world.delete_post("a1b2c3d4").await.unwrap();
}

#[tokio::test]
async fn a_list_reads_its_pinned_posts_and_a_page_of_the_rest() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/world/lists/david%40example.com"))
        .respond_with(ResponseTemplate::new(200).set_body_raw(
            r#"{"list":{"email_address":"david@example.com","name":"David","url":"https://world.hey.com/david","bio":null,"user_id":7,"subscribers_count":3},"pinned":[{"id":41,"token":"ffff","delivered":true,"pinned_at":"2026-12-02T10:00:00Z","url":"https://world.hey.com/david/p-ffff","created_at":"2026-11-01T10:00:00Z"}],"posts":[{"id":42,"token":"a1b2c3d4","delivered":false,"pinned_at":null,"url":"https://world.hey.com/david/p-a1b2c3d4","created_at":"2026-12-01T10:00:00Z"}]}"#,
            "application/json",
        ))
        .expect(1)
        .mount(&server)
        .await;

    let page = client(&server)
        .world()
        .get_list("david@example.com", &GetWorldListParams::default())
        .await
        .unwrap();
    assert_eq!(page.pinned[0].token, "ffff");
    assert_eq!(page.posts[0].token, "a1b2c3d4");
    assert_eq!(page.list.subscribers_count, 3);
}

#[tokio::test]
async fn subscribers_export_as_the_csv_hey_streamed() {
    let server = MockServer::start().await;
    let csv = "email_address,subscribed_at\njane.dawson@example.com,2026-04-06 09:00:00 UTC\n";
    Mock::given(method("GET"))
        .and(path("/world/lists/david%40example.com/export.csv"))
        .respond_with(ResponseTemplate::new(200).set_body_string(csv))
        .mount(&server)
        .await;

    let exported = client(&server)
        .world()
        .export_subscribers("david@example.com")
        .await
        .unwrap();

    assert_eq!(String::from_utf8(exported.to_vec()).unwrap(), csv);
    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests[0].headers["accept"], "text/csv");
}

#[tokio::test]
async fn an_import_uploads_the_csv_as_the_part_hey_reads() {
    let server = MockServer::start().await;
    mock_import(&server).await;

    client(&server)
        .world()
        .import_subscribers(
            "david@example.com",
            "subscribers",
            b"email_address\njane.dawson@example.com\n",
        )
        .await
        .unwrap();

    let requests = server.received_requests().await.unwrap();
    let content_type = requests[0].headers["content-type"].to_str().unwrap();
    let boundary = content_type
        .strip_prefix("multipart/form-data; boundary=")
        .unwrap();
    let body = String::from_utf8(requests[0].body.clone()).unwrap();
    assert_eq!(
        body,
        format!(
            "--{boundary}\r\nContent-Disposition: form-data; name=\"world_list_import[source]\"; filename=\"subscribers.csv\"\r\nContent-Type: application/octet-stream\r\n\r\nemail_address\njane.dawson@example.com\n\r\n--{boundary}--\r\n"
        )
    );
}

/// A name is the caller's, an extension is HEY's business: the import is read by its `.csv`
/// suffix, so an unnamed file becomes `subscribers.csv` and a named one keeps its name.
#[tokio::test]
async fn an_import_without_a_csv_name_gets_one() {
    let server = MockServer::start().await;
    mock_import(&server).await;
    let client = client(&server);

    client
        .world()
        .import_subscribers("david@example.com", "", b"email_address\n")
        .await
        .unwrap();
    client
        .world()
        .import_subscribers("david@example.com", "readers.csv", b"email_address\n")
        .await
        .unwrap();

    assert_eq!(
        uploaded_filenames(&server).await,
        ["subscribers.csv", "readers.csv"]
    );
}

async fn mock_identity(server: &MockServer) {
    Mock::given(method("GET"))
        .and(path("/identity.json"))
        .respond_with(
            ResponseTemplate::new(200)
                .set_body_json(json!({ "id": 1, "senders": [{ "id": 42, "default": true }] })),
        )
        .mount(server)
        .await;
}

async fn mock_publish(server: &MockServer, location: &str) {
    Mock::given(method("POST"))
        .and(path("/messages"))
        .respond_with(ResponseTemplate::new(302).insert_header("Location", location))
        .mount(server)
        .await;
}

/// HEY sends a file it refuses back to the upload form, and an account it holds back to a page
/// of its own: neither is an import, and each is an error with its status and request id.
#[tokio::test]
async fn an_import_redirected_anywhere_but_the_import_is_an_error() {
    for location in [
        "/world/lists/david@example.com/imports/new",
        "/accounts/5/family_reactivations/new",
        "/world/lists/david@example.com/imports",
    ] {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .respond_with(
                ResponseTemplate::new(303)
                    .insert_header("Location", location)
                    .insert_header("X-Request-Id", "req-import"),
            )
            .mount(&server)
            .await;

        let error = client(&server)
            .world()
            .import_subscribers("david@example.com", "", b"email_address\n")
            .await
            .unwrap_err();
        assert_eq!(error.code(), ErrorCode::Api, "{location}");
        assert_eq!(error.http_status(), Some(303), "{location}");
        assert_eq!(error.request_id(), Some("req-import"), "{location}");
        assert_eq!(server.received_requests().await.unwrap().len(), 1);
    }
}

async fn mock_import(server: &MockServer) {
    Mock::given(method("POST"))
        .and(path("/world/lists/david%40example.com/imports"))
        .respond_with(
            ResponseTemplate::new(302)
                .insert_header("Location", "/world/lists/david@example.com/imports/1"),
        )
        .mount(server)
        .await;
}

/// The form the publish carried. The identity read comes first, so the message is the
/// request after it.
async fn sent_form(server: &MockServer) -> Vec<String> {
    let requests = server.received_requests().await.unwrap();
    let message = requests.last().unwrap();
    url::form_urlencoded::parse(&message.body)
        .map(|(name, value)| format!("{name}={value}"))
        .collect()
}

async fn uploaded_filenames(server: &MockServer) -> Vec<String> {
    server
        .received_requests()
        .await
        .unwrap()
        .iter()
        .map(|request| {
            let body = String::from_utf8(request.body.clone()).unwrap();
            let (_, named) = body.split_once("filename=\"").unwrap();
            let (filename, _) = named.split_once('"').unwrap();
            filename.to_string()
        })
        .collect()
}
