//! Wire-level tests for what the `collections` service writes, against literal bodies.

mod support;

use hey_sdk::services::{CreateCollectionParams, UpdateCollectionParams};
use serde_json::json;
use wiremock::matchers::{method, path, query_param};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::client;

#[tokio::test]
async fn a_collection_carries_its_name_summary_and_account_and_answers_the_collection() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/collections.json"))
        .respond_with(ResponseTemplate::new(201).set_body_json(json!({
            "id": 12,
            "name": "Kitchen remodel",
            "app_url": "https://app.hey.com/collections/12"
        })))
        .mount(&server)
        .await;
    let params = CreateCollectionParams {
        name: "Kitchen remodel".to_string(),
        summary: Some("Quotes, drawings and the schedule".to_string()),
        account_id: Some(77),
    };

    let collection = client(&server)
        .collections()
        .create_collection(&params)
        .await
        .unwrap();

    assert_eq!(collection.id, 12);
    let requests = server.received_requests().await.unwrap();
    assert_eq!(
        serde_json::from_slice::<serde_json::Value>(&requests[0].body).unwrap(),
        json!({
            "account_id": 77,
            "collection": {"name": "Kitchen remodel", "summary": "Quotes, drawings and the schedule"}
        })
    );
}

#[tokio::test]
async fn a_collection_with_nothing_but_a_name_sends_nothing_but_the_name() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/collections.json"))
        .respond_with(
            ResponseTemplate::new(201).set_body_json(json!({"id": 12, "name": "Kitchen remodel"})),
        )
        .mount(&server)
        .await;
    let params = CreateCollectionParams {
        name: "Kitchen remodel".to_string(),
        ..CreateCollectionParams::default()
    };

    client(&server)
        .collections()
        .create_collection(&params)
        .await
        .unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(
        serde_json::from_slice::<serde_json::Value>(&requests[0].body).unwrap(),
        json!({"collection": {"name": "Kitchen remodel"}})
    );
}

/// A field left `None` is left off the wire, so HEY leaves the one it does not hear about
/// alone; an empty summary is sent, which clears it, and an empty name is not.
#[tokio::test]
async fn an_edit_sends_only_the_fields_it_names() {
    let server = MockServer::start().await;
    Mock::given(method("PATCH"))
        .and(path("/collections/3.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;
    let client = client(&server);

    client
        .collections()
        .update_collection(
            3,
            &UpdateCollectionParams {
                name: Some("Kitchen remodel".to_string()),
                summary: Some("Quotes and drawings".to_string()),
            },
        )
        .await
        .unwrap();
    client
        .collections()
        .update_collection(
            3,
            &UpdateCollectionParams {
                summary: Some(String::new()),
                ..UpdateCollectionParams::default()
            },
        )
        .await
        .unwrap();
    client
        .collections()
        .update_collection(
            3,
            &UpdateCollectionParams {
                name: Some(String::new()),
                ..UpdateCollectionParams::default()
            },
        )
        .await
        .unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(
        serde_json::from_slice::<serde_json::Value>(&requests[0].body).unwrap(),
        json!({ "collection": { "name": "Kitchen remodel", "summary": "Quotes and drawings" } })
    );
    assert_eq!(
        serde_json::from_slice::<serde_json::Value>(&requests[1].body).unwrap(),
        json!({ "collection": { "summary": "" } })
    );
    assert_eq!(
        serde_json::from_slice::<serde_json::Value>(&requests[2].body).unwrap(),
        json!({ "collection": {} })
    );
}

#[tokio::test]
async fn filing_a_topic_names_the_collection_in_the_query() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/topics/4471829/collecting.json"))
        .and(query_param("collection_id", "3"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;

    client(&server)
        .collections()
        .add_topic(4_471_829, 3)
        .await
        .unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests[0].url.path(), "/topics/4471829/collecting.json");
    assert_eq!(requests[0].url.query(), Some("collection_id=3"));
}

#[tokio::test]
async fn deleting_a_collection_deletes_its_path() {
    let server = MockServer::start().await;
    Mock::given(method("DELETE"))
        .and(path("/collections/55.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;

    client(&server).collections().delete(55).await.unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests.len(), 1);
    assert_eq!(requests[0].url.path(), "/collections/55.json");
    assert!(requests[0].body.is_empty());
}

#[tokio::test]
async fn taking_a_topic_back_out_deletes_the_same_path() {
    let server = MockServer::start().await;
    Mock::given(method("DELETE"))
        .and(path("/topics/4471829/collecting.json"))
        .and(query_param("collection_id", "3"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;

    client(&server)
        .collections()
        .remove_topic(4_471_829, 3)
        .await
        .unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests[0].url.path(), "/topics/4471829/collecting.json");
    assert_eq!(requests[0].url.query(), Some("collection_id=3"));
}
