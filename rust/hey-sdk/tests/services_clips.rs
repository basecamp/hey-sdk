//! Wire-level tests for the `clips` service: what each call sends and how it reads what HEY answers, against literal bodies.

mod support;

use std::sync::{Arc, Mutex};

use hey_sdk::observability::{Hooks, OperationInfo, OperationState};
use wiremock::matchers::{method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::{builder, client};

#[tokio::test]
async fn clipping_an_entry_posts_the_clip_and_answers_it() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/clips.json"))
        .respond_with(ResponseTemplate::new(201).set_body_json(serde_json::json!({
            "id": 9182,
            "content": "The cabinets arrive on Tuesday",
            "entry_id": 5512,
            "topic": {"id": 41, "name": "Kitchen"}
        })))
        .mount(&server)
        .await;
    let recorder = Recorder::new();

    let clip = builder(&server)
        .hooks(recorder.clone())
        .build()
        .unwrap()
        .clips()
        .create_clip(5512, "The cabinets arrive on Tuesday")
        .await
        .unwrap();

    assert_eq!(clip.id, 9182);
    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests.len(), 1);
    assert_eq!(
        serde_json::from_slice::<serde_json::Value>(&requests[0].body).unwrap(),
        serde_json::json!({"clip": {"entry_id": 5512, "content": "The cabinets arrive on Tuesday"}})
    );
    assert_eq!(recorder.operations(), ["Clips.CreateClip clip None"]);
}

#[tokio::test]
async fn throwing_a_clip_away_deletes_it_by_id_and_sends_no_body() {
    let server = MockServer::start().await;
    Mock::given(method("DELETE"))
        .and(path("/clips/9182.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;

    client(&server).clips().delete(9182).await.unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests[0].url.path(), "/clips/9182.json");
    assert!(requests[0].body.is_empty());
}

/// What the client's hooks were told each operation was.
#[derive(Default)]
struct Recorder {
    operations: Mutex<Vec<String>>,
}

impl Recorder {
    fn new() -> Arc<Recorder> {
        Arc::new(Recorder::default())
    }

    fn operations(&self) -> Vec<String> {
        self.operations.lock().unwrap().clone()
    }
}

impl Hooks for Recorder {
    fn on_operation_start(&self, op: &OperationInfo) -> OperationState {
        self.operations.lock().unwrap().push(format!(
            "{}.{} {} {:?}",
            op.service, op.operation, op.resource_type, op.resource_id
        ));
        None
    }
}
