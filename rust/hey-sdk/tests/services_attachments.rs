//! Wire-level tests for the `attachments` service: what each call sends and how it reads what HEY answers, against literal bodies.

mod support;

use hey_sdk::ErrorCode;
#[cfg(feature = "reqwest")]
use hey_sdk::http::{HeaderMap, ReqwestClient};
use serde_json::{Value, json};
use wiremock::matchers::{method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

#[cfg(feature = "reqwest")]
use support::builder;
use support::client;

const CONTENTS: &[u8] = b"quarterly report contents";

/// The base64 MD5 of [`CONTENTS`], which is the integrity check Active Storage insists on.
const CHECKSUM: &str = "MQHgXimkWeoCLgITDhwBfg==";

#[tokio::test]
async fn an_upload_reserves_a_blob_and_puts_the_bytes_where_hey_said() {
    let storage = MockServer::start().await;
    mock_storage(&storage, ResponseTemplate::new(204)).await;
    let server = MockServer::start().await;
    mock_direct_upload(
        &server,
        ResponseTemplate::new(200).set_body_json(direct_upload(&storage.uri())),
    )
    .await;

    let upload = client(&server)
        .attachments()
        .upload("quarterly-report.pdf", Some("application/pdf"), CONTENTS)
        .await
        .unwrap();

    assert_eq!(upload.signed_id, "signed-123");
    assert_eq!(upload.attachable_sgid, "sgid-456");
    assert_eq!(
        reserved_blob(&server).await,
        json!({
            "filename": "quarterly-report.pdf",
            "byte_size": CONTENTS.len(),
            "checksum": CHECKSUM,
            "content_type": "application/pdf"
        })
    );

    let stored = storage.received_requests().await.unwrap();
    assert_eq!(stored.len(), 1);
    assert_eq!(stored[0].body, CONTENTS);
    assert_eq!(stored[0].headers["content-type"], "application/pdf");
    assert_eq!(stored[0].headers["content-md5"], CHECKSUM);
    assert_eq!(
        stored[0].headers["content-length"],
        CONTENTS.len().to_string().as_str()
    );
}

/// The HEY credentials belong on the HEY origin. The storage URL authenticates itself, and
/// even an `Authorization` HEY echoed back in the upload headers is dropped.
#[tokio::test]
async fn the_upload_carries_no_credentials_to_the_storage_service() {
    let storage = MockServer::start().await;
    mock_storage(&storage, ResponseTemplate::new(204)).await;
    let server = MockServer::start().await;
    let mut answer = direct_upload(&storage.uri());
    answer["direct_upload"]["headers"]["Authorization"] = json!("Bearer must-not-leak");
    mock_direct_upload(&server, ResponseTemplate::new(200).set_body_json(answer)).await;

    client(&server)
        .attachments()
        .upload("quarterly-report.pdf", Some("application/pdf"), CONTENTS)
        .await
        .unwrap();

    let stored = storage.received_requests().await.unwrap();
    assert!(!stored[0].headers.contains_key("authorization"));
}

#[tokio::test]
async fn an_attachment_with_no_content_type_is_a_stream_of_bytes() {
    let storage = MockServer::start().await;
    mock_storage(&storage, ResponseTemplate::new(204)).await;
    let server = MockServer::start().await;
    mock_direct_upload(
        &server,
        ResponseTemplate::new(200).set_body_json(direct_upload(&storage.uri())),
    )
    .await;

    client(&server)
        .attachments()
        .upload("notes", None, b"".as_slice())
        .await
        .unwrap();

    assert_eq!(
        reserved_blob(&server).await,
        json!({
            "filename": "notes",
            "byte_size": 0,
            "checksum": "1B2M2Y8AsgTpgAmY7PhCfg==",
            "content_type": "application/octet-stream"
        })
    );
}

#[tokio::test]
async fn an_attachment_needs_a_filename() {
    let server = MockServer::start().await;

    let refused = client(&server)
        .attachments()
        .upload("", Some("application/pdf"), CONTENTS)
        .await
        .unwrap_err();

    assert_eq!(refused.code(), ErrorCode::Usage);
    assert_eq!(refused.message(), "an attachment needs a filename");
    assert!(server.received_requests().await.unwrap().is_empty());
}

#[tokio::test]
async fn a_reservation_that_names_no_upload_is_refused() {
    let server = MockServer::start().await;
    mock_direct_upload(
        &server,
        ResponseTemplate::new(200).set_body_json(json!({
            "signed_id": "signed-123",
            "attachable_sgid": "",
            "direct_upload": { "url": "https://uploads.example.com/blob", "headers": {} }
        })),
    )
    .await;

    let refused = client(&server)
        .attachments()
        .upload("report.pdf", Some("application/pdf"), b"report".as_slice())
        .await
        .unwrap_err();

    assert_eq!(refused.code(), ErrorCode::Api);
    assert_eq!(
        refused.message(),
        "HEY returned an empty attachment upload response"
    );
}

/// The bytes would carry the storage service's own credentials, so a plain-HTTP target is
/// refused before anything is sent.
#[tokio::test]
async fn an_insecure_storage_target_is_refused() {
    let server = MockServer::start().await;
    mock_direct_upload(
        &server,
        ResponseTemplate::new(200).set_body_json(json!({
            "signed_id": "signed-123",
            "attachable_sgid": "sgid-456",
            "direct_upload": { "url": "http://uploads.example.com/blob", "headers": {} }
        })),
    )
    .await;

    let refused = client(&server)
        .attachments()
        .upload("report.pdf", Some("application/pdf"), b"report".as_slice())
        .await
        .unwrap_err();

    assert_eq!(refused.code(), ErrorCode::Usage);
    assert!(
        refused
            .message()
            .starts_with("unsafe attachment upload target"),
        "{}",
        refused.message()
    );
}

#[tokio::test]
async fn a_storage_service_that_refuses_the_bytes_reports_its_status() {
    let storage = MockServer::start().await;
    mock_storage(&storage, ResponseTemplate::new(403)).await;
    let server = MockServer::start().await;
    mock_direct_upload(
        &server,
        ResponseTemplate::new(200).set_body_json(direct_upload(&storage.uri())),
    )
    .await;

    let refused = client(&server)
        .attachments()
        .upload("quarterly-report.pdf", Some("application/pdf"), CONTENTS)
        .await
        .unwrap_err();

    assert_eq!(refused.code(), ErrorCode::Forbidden);
    assert_eq!(refused.http_status(), Some(403));
}

/// A storage service answers a refusal with a document of its own, and one that echoes the
/// signature it refused would carry it into the error: a storage failure carries its status
/// alone.
#[tokio::test]
async fn a_storage_refusal_carries_its_status_alone() {
    for (status, body) in [
        (
            403,
            json!({"error": "denied", "error_description": "signature distinctive-secret does not match"}),
        ),
        (
            422,
            json!({"errors": ["signature distinctive-secret expired"]}),
        ),
        (
            400,
            json!({"message": "signature distinctive-secret expired"}),
        ),
    ] {
        let storage = MockServer::start().await;
        mock_storage(&storage, ResponseTemplate::new(status).set_body_json(body)).await;
        let server = MockServer::start().await;
        mock_direct_upload(
            &server,
            ResponseTemplate::new(200).set_body_json(direct_upload(&storage.uri())),
        )
        .await;

        let refused = client(&server)
            .attachments()
            .upload("quarterly-report.pdf", Some("application/pdf"), CONTENTS)
            .await
            .unwrap_err();

        assert_eq!(refused.http_status(), Some(status));
        assert_eq!(
            refused.body(),
            None,
            "{status}: the storage service's body is not kept"
        );
        for text in [
            refused.to_string(),
            format!("{refused:?}"),
            refused.message().to_string(),
            refused.hint().unwrap_or_default().to_string(),
        ] {
            assert!(
                !text.contains("distinctive-secret"),
                "{status}: the signature leaked into {text}"
            );
        }
    }
}

/// A read HEY redirects to a storage service carries the hop's refusal by its status alone.
#[tokio::test]
async fn a_hops_refusal_carries_its_status_alone() {
    let storage = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/blob"))
        .respond_with(ResponseTemplate::new(403).set_body_json(
            json!({"error": "denied", "error_description": "signature distinctive-secret does not match"}),
        ))
        .mount(&storage)
        .await;
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/boxes.json"))
        .respond_with(ResponseTemplate::new(302).insert_header(
            "Location",
            format!("{}/blob?signature=distinctive-secret", storage.uri()),
        ))
        .mount(&server)
        .await;

    let refused = client(&server).boxes().list().await.unwrap_err();

    assert_eq!(refused.http_status(), Some(403));
    assert_eq!(
        storage.received_requests().await.unwrap().len(),
        1,
        "the hop was followed"
    );
    assert_eq!(refused.body(), None, "the hop's body is not kept");
    for text in [
        refused.to_string(),
        format!("{refused:?}"),
        refused.hint().unwrap_or_default().to_string(),
    ] {
        assert!(
            !text.contains("distinctive-secret"),
            "the signature leaked into {text}"
        );
    }
}

/// A redirect back to the very URL asked for is still a hop: what answers it is whatever
/// handled the redirected request, so its refusal carries its status alone too.
#[tokio::test]
async fn a_redirect_to_the_same_url_still_refuses_by_status_alone() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/boxes.json"))
        .respond_with(
            ResponseTemplate::new(302)
                .insert_header("Location", format!("{}/boxes.json", server.uri())),
        )
        .up_to_n_times(1)
        .with_priority(1)
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/boxes.json"))
        .respond_with(
            ResponseTemplate::new(422)
                .set_body_json(json!({"errors": ["signature distinctive-secret expired"]})),
        )
        .with_priority(2)
        .mount(&server)
        .await;

    let refused = client(&server).boxes().list().await.unwrap_err();

    assert_eq!(refused.http_status(), Some(422));
    assert_eq!(
        server.received_requests().await.unwrap().len(),
        2,
        "the hop was followed"
    );
    assert_eq!(refused.body(), None, "the hop's body is not kept");
    for text in [
        refused.to_string(),
        format!("{refused:?}"),
        refused.hint().unwrap_or_default().to_string(),
    ] {
        assert!(
            !text.contains("distinctive-secret"),
            "the signature leaked into {text}"
        );
    }
}

/// The bytes go out on the client's own HTTP client, so whatever the caller configured it
/// with — a proxy, a certificate, the headers below standing in for both — reaches the
/// storage service too. Only the HEY credentials are held back.
#[cfg(feature = "reqwest")]
#[tokio::test]
async fn the_bytes_go_out_on_the_clients_own_http_client() {
    let storage = MockServer::start().await;
    mock_storage(&storage, ResponseTemplate::new(204)).await;
    let server = MockServer::start().await;
    mock_direct_upload(
        &server,
        ResponseTemplate::new(200).set_body_json(direct_upload(&storage.uri())),
    )
    .await;
    let mut configured = HeaderMap::new();
    configured.insert("x-through-the-proxy", "yes".parse().unwrap());

    builder(&server)
        .http_client(
            ReqwestClient::from_builder(reqwest::Client::builder().default_headers(configured))
                .unwrap(),
        )
        .build()
        .unwrap()
        .attachments()
        .upload("quarterly-report.pdf", Some("application/pdf"), CONTENTS)
        .await
        .unwrap();

    let stored = storage.received_requests().await.unwrap();
    assert_eq!(stored[0].headers["x-through-the-proxy"], "yes");
    assert!(!stored[0].headers.contains_key("authorization"));
}

async fn mock_direct_upload(server: &MockServer, answer: ResponseTemplate) {
    Mock::given(method("POST"))
        .and(path("/rails/active_storage/direct_uploads.json"))
        .respond_with(answer)
        .mount(server)
        .await;
}

async fn mock_storage(storage: &MockServer, answer: ResponseTemplate) {
    Mock::given(method("PUT"))
        .and(path("/blob"))
        .respond_with(answer)
        .mount(storage)
        .await;
}

/// The reservation HEY answers with, pointing at the storage server this test runs. The URL
/// is plain HTTP on localhost, which is the one place the SDK lets credentials travel
/// unencrypted.
fn direct_upload(storage_uri: &str) -> Value {
    json!({
        "signed_id": "signed-123",
        "attachable_sgid": "sgid-456",
        "direct_upload": {
            "url": format!("{storage_uri}/blob"),
            "headers": { "Content-Type": "application/pdf", "Content-MD5": CHECKSUM }
        }
    })
}

async fn reserved_blob(server: &MockServer) -> Value {
    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests.len(), 1);
    let body: Value = serde_json::from_slice(&requests[0].body).unwrap();
    body["blob"].clone()
}

/// A blob read follows HEY's redirect to the storage service it signed, and no further: a
/// redirect from the storage service is the answer, an error carrying its status, and its
/// Location is never asked. A redirect on HEY's own origin before it is still followed.
#[tokio::test]
async fn a_blob_read_follows_no_redirect_from_the_storage_service() {
    let elsewhere = MockServer::start().await;
    Mock::given(method("GET"))
        .respond_with(ResponseTemplate::new(200).set_body_bytes(CONTENTS))
        .mount(&elsewhere)
        .await;
    let storage = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/blob"))
        .respond_with(
            ResponseTemplate::new(307)
                .insert_header("Location", format!("{}/onward", elsewhere.uri())),
        )
        .mount(&storage)
        .await;
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/rails/blobs/abc"))
        .respond_with(ResponseTemplate::new(302).insert_header(
            "Location",
            format!("{}/rails/blobs/abc/file.bin", server.uri()),
        ))
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/rails/blobs/abc/file.bin"))
        .respond_with(
            ResponseTemplate::new(302)
                .insert_header("Location", format!("{}/blob?signature=s", storage.uri())),
        )
        .mount(&server)
        .await;

    let client = client(&server);
    let mut destination = Vec::new();
    let refused = client
        .download_blob("/rails/blobs/abc", &mut destination)
        .await
        .unwrap_err();
    assert_eq!(refused.code(), ErrorCode::Api);
    assert_eq!(refused.http_status(), Some(307));
    assert!(destination.is_empty());

    let read = client.get_blob("/rails/blobs/abc").await.unwrap_err();
    assert_eq!(read.http_status(), Some(307));

    assert_eq!(
        server.received_requests().await.unwrap().len(),
        4,
        "HEY's own redirect is followed"
    );
    assert_eq!(storage.received_requests().await.unwrap().len(), 2);
    assert!(
        elsewhere.received_requests().await.unwrap().is_empty(),
        "the storage service's Location was asked"
    );
}
