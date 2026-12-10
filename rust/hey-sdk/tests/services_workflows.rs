//! Wire-level tests for the `workflows` service: what each call sends and how it reads what HEY answers, against literal bodies.

mod support;

use hey_sdk::ErrorCode;
use hey_sdk::models::{
    CreateWorkflowRequestContent, CreateWorkflowStageRequestContent,
    CreateWorkflowStagingRequestContent, OptionalWorkflowStageParams,
    OptionalWorkflowStagingPayload, RepositionWorkflowStagingRequestContent, WorkflowParams,
    WorkflowStageDetail,
};
use hey_sdk::services::WorkflowStageView;
use serde_json::{Value, json};
use wiremock::matchers::{header, method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::client;

#[tokio::test]
async fn the_workflow_list_carries_each_workflows_account() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/workflows.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!([
            {"id": 8801, "account_id": 77, "name": "Hiring"},
            {"id": 8802, "account_id": 78, "name": "Sales pipeline"}
        ])))
        .mount(&server)
        .await;

    let workflows = client(&server).workflows().list().await.unwrap();

    let listed: Vec<(i64, Option<i64>)> = workflows.iter().map(|w| (w.id, w.account_id)).collect();
    assert_eq!(listed, [(8801, Some(77)), (8802, Some(78))]);
}

#[tokio::test]
async fn a_workflows_stages_come_off_the_workflow_itself() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/workflows/8801.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "id": 8801,
            "name": "Hiring",
            "stages": [{ "id": 5512, "name": "Applied" }, { "id": 5513, "name": "Interviewing" }]
        })))
        .mount(&server)
        .await;

    let stages = client(&server).workflows().stages(8801).await.unwrap();

    assert_eq!(stages.len(), 2);
    assert_eq!(stages[0].id, 5512);
    assert_eq!(stages[0].name.as_deref(), Some("Applied"));
    assert_eq!(stages[1].name.as_deref(), Some("Interviewing"));
}

#[tokio::test]
async fn a_workflow_is_made_and_answered_with_its_stages() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/workflows.json"))
        .respond_with(ResponseTemplate::new(201).set_body_json(json!({
            "id": 8801, "account_id": 77, "name": "Hiring", "stages": [{"id": 5512, "name": "Untitled"}]
        })))
        .mount(&server)
        .await;

    let body = CreateWorkflowRequestContent {
        account_id: Some(77),
        workflow: WorkflowParams {
            name: "Hiring".into(),
        },
    };
    let workflow = client(&server).workflows().create(&body).await.unwrap();

    assert_eq!(workflow.id, 8801);
    assert_eq!(
        workflow.stages.unwrap_or_default()[0].name.as_deref(),
        Some("Untitled")
    );
    assert_eq!(
        sent_json(&server, 0).await,
        json!({"account_id": 77, "workflow": {"name": "Hiring"}})
    );
}

#[tokio::test]
async fn a_stage_is_made_named_or_untitled() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/workflows/8801/stages.json"))
        .respond_with(ResponseTemplate::new(201).set_body_json(json!({
            "id": 5514, "name": "Shortlist", "workflow_id": 8801
        })))
        .mount(&server)
        .await;
    let workflows = client(&server);

    let named = CreateWorkflowStageRequestContent {
        workflow_stage: Some(OptionalWorkflowStageParams {
            name: Some("Shortlist".into()),
        }),
    };
    let stage = workflows
        .workflows()
        .create_stage(8801, &named)
        .await
        .unwrap();
    workflows
        .workflows()
        .create_stage(8801, &CreateWorkflowStageRequestContent::default())
        .await
        .unwrap();

    assert_eq!(stage.id, 5514);
    assert_eq!(
        sent_json(&server, 0).await,
        json!({"workflow_stage": {"name": "Shortlist"}})
    );
    assert_eq!(sent_json(&server, 1).await, json!({}));
}

#[tokio::test]
async fn staging_a_topic_names_the_stage_or_leaves_it_to_hey() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/topics/41/workflows/8801/stagings.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;
    let workflows = client(&server);

    let into_stage = CreateWorkflowStagingRequestContent {
        workflow_staging: Some(OptionalWorkflowStagingPayload {
            workflow_stage_id: Some(5513),
        }),
    };
    workflows
        .workflows()
        .create_staging(41, 8801, &into_stage)
        .await
        .unwrap();
    workflows
        .workflows()
        .create_staging(41, 8801, &CreateWorkflowStagingRequestContent::default())
        .await
        .unwrap();

    assert_eq!(
        sent_json(&server, 0).await,
        json!({"workflow_staging": {"workflow_stage_id": 5513}})
    );
    assert_eq!(sent_json(&server, 1).await, json!({}));
}

#[tokio::test]
async fn a_staged_topic_is_moved_to_a_position_on_a_stage() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/workflows/8801/stages/5513/staging_moves.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;

    let body = RepositionWorkflowStagingRequestContent {
        id: 9901,
        position: 0,
    };
    client(&server)
        .workflows()
        .reposition_staging(8801, 5513, &body)
        .await
        .unwrap();

    assert_eq!(
        sent_json(&server, 0).await,
        json!({"id": 9901, "position": 0})
    );
}

#[tokio::test]
async fn a_redirect_answering_a_workflow_write_is_an_error_and_is_not_followed() {
    let server = MockServer::start().await;
    Mock::given(method("DELETE"))
        .and(path("/workflows/8801.json"))
        .respond_with(ResponseTemplate::new(303).insert_header("Location", "/account/billing"))
        .mount(&server)
        .await;

    let error = client(&server).workflows().delete(8801).await.unwrap_err();

    assert_eq!(error.http_status(), Some(303));
    assert_eq!(server.received_requests().await.unwrap().len(), 1);
}

async fn sent_json(server: &MockServer, index: usize) -> Value {
    let requests = server.received_requests().await.unwrap();
    serde_json::from_slice(&requests[index].body).unwrap()
}

#[tokio::test]
async fn a_stage_and_its_threads_are_read_as_json() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/workflows/8801/stages/5512.json"))
        .and(header("accept", "application/json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "id": 5512,
            "name": "Applied",
            "workflow_id": 8801,
            "app_url": "https://app.hey.com/workflows/8801",
            "topics": [
                { "id": 4_471_829, "name": "Application", "status": "active", "staging_id": 91, "emails_count": 3, "notes_count": 1 },
                { "id": 4_471_830, "staging_id": 92 }
            ]
        })))
        .mount(&server)
        .await;

    let stage = client(&server).workflows().stage(8801, 5512).await.unwrap();

    assert_eq!(stage.id, 5512);
    assert_eq!(stage.name, "Applied");
    let topics: Vec<(i64, i64, &str, u64)> = stage
        .topics
        .iter()
        .map(|topic| {
            (
                topic.staging_id,
                topic.topic_id,
                topic.subject.as_str(),
                topic.entry_count,
            )
        })
        .collect();
    assert_eq!(
        topics,
        [(91, 4_471_829, "Application", 3), (92, 4_471_830, "", 0)]
    );
}

/// The conversion `stage` makes, on its own: a stage HEY names nothing on reads as empty.
#[test]
fn a_stage_without_threads_converts_to_an_empty_view() {
    let detail: WorkflowStageDetail = serde_json::from_value(json!({ "id": 3 })).unwrap();

    let view = WorkflowStageView::from(detail);

    assert_eq!(view.id, 3);
    assert_eq!(view.name, "");
    assert!(view.topics.is_empty());
}

#[tokio::test]
async fn a_stage_hey_does_not_have_is_not_found() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/workflows/8801/stages/5512.json"))
        .respond_with(ResponseTemplate::new(404).set_body_json(json!({ "error": "Not Found" })))
        .mount(&server)
        .await;

    let error = client(&server)
        .workflows()
        .stage(8801, 5512)
        .await
        .unwrap_err();

    assert_eq!(error.code(), ErrorCode::NotFound);
}
