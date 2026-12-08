//! Workflows — kanban-style boards of threads — on top of the generated workflow routes.
//!
//! Workflows, their stages and the threads on a stage are read as JSON; every write is a
//! browser form post.

use std::borrow::Cow;

use crate::error::Error;
use crate::form_success::FormSuccess;
use crate::generated::routes;
use crate::generated::types::{WorkflowStage, WorkflowStageDetail};
use crate::http::Method;
use crate::observability::OperationInfo;
use crate::operation::Operation;
use crate::services::write_info;

pub use crate::generated::services::workflows::*;

/// One thread on a workflow stage.
#[derive(Debug, Clone, Default, PartialEq, Eq, serde::Serialize)]
#[non_exhaustive]
pub struct WorkflowStageTopic {
    /// The staging record that puts the thread on this stage.
    pub staging_id: i64,
    /// The thread.
    pub topic_id: i64,
    /// The thread's subject; empty when HEY names none.
    pub subject: String,
    /// How many emails the thread holds (HEY counts its notes separately); zero when HEY
    /// does not say.
    pub entry_count: u64,
}

/// A workflow stage and the threads on it.
#[derive(Debug, Clone, Default, PartialEq, Eq, serde::Serialize)]
#[non_exhaustive]
pub struct WorkflowStageView {
    /// The stage.
    pub id: i64,
    /// The stage's name; empty when HEY names none.
    pub name: String,
    /// The threads on the stage, in the order the stage shows them.
    pub topics: Vec<WorkflowStageTopic>,
}

impl From<WorkflowStageDetail> for WorkflowStageView {
    /// The stage as [`Workflows::get_stage`] answers it, reduced to the threads' ids,
    /// subjects and email counts. A negative count, which HEY does not send, reads as zero.
    fn from(stage: WorkflowStageDetail) -> Self {
        WorkflowStageView {
            id: stage.id,
            name: stage.name.unwrap_or_default(),
            topics: stage
                .topics
                .unwrap_or_default()
                .into_iter()
                .map(|topic| WorkflowStageTopic {
                    staging_id: topic.staging_id,
                    topic_id: topic.id,
                    subject: topic.name.unwrap_or_default(),
                    entry_count: topic
                        .emails_count
                        .and_then(|count| u64::try_from(count).ok())
                        .unwrap_or_default(),
                })
                .collect(),
        }
    }
}

/// A workflow as the autocomplete endpoint names it.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
#[non_exhaustive]
pub struct WorkflowSummary {
    /// The workflow's id.
    pub id: i64,
    /// What the workflow is called.
    pub name: String,
    /// The account the workflow belongs to, empty when the row names none.
    pub account_name: String,
}

impl Workflows<'_> {
    /// The workflows on an account.
    ///
    /// The autocomplete endpoint answers bare `[id, name, account name]` rows, and answers
    /// 304 to a conditional request — the SDK sends none here, so this always comes back
    /// populated.
    pub async fn list(&self, account_id: i64) -> Result<Vec<WorkflowSummary>, Error> {
        let mut operation = self.client().request(
            Method::GET,
            format!("/autocompletable/accounts/{account_id}/workflows"),
        );
        operation
            .info(OperationInfo {
                service: Cow::Borrowed("Workflows"),
                operation: Cow::Borrowed("ListWorkflows"),
                resource_type: Cow::Borrowed("workflow"),
                is_mutation: false,
                resource_id: Some(account_id),
            })
            .without_json_suffix();

        let rows: Vec<Vec<String>> = self.client().send(operation).await?;
        Ok(rows.iter().filter_map(|row| summary(row)).collect())
    }

    /// A workflow's stages, in position order.
    pub async fn stages(&self, workflow_id: i64) -> Result<Vec<WorkflowStage>, Error> {
        Ok(self.get(workflow_id).await?.stages.unwrap_or_default())
    }

    /// One stage and the threads on it: what [`Workflows::get_stage`] answers, as a
    /// [`WorkflowStageView`].
    pub async fn stage(&self, workflow_id: i64, stage_id: i64) -> Result<WorkflowStageView, Error> {
        Ok(self.get_stage(workflow_id, stage_id).await?.into())
    }

    /// Adds a workflow. No account — `None` or a zero id — leaves HEY to pick your first.
    ///
    /// HEY answers with a redirect to `/workflows`, which is the success. Any other redirect or 2xx, a redirect anywhere else included (HEY's account guards send a
    /// write to an account page before it runs), is an API error carrying the status and
    /// request id, and is not followed.
    pub async fn create(&self, name: &str, account_id: Option<i64>) -> Result<(), Error> {
        let account = account_id
            .filter(|account_id| *account_id != 0)
            .map(|account_id| account_id.to_string());
        let mut fields = vec![("workflow[name]", name)];
        if let Some(account) = &account {
            fields.push(("account_id", account.as_str()));
        }

        let mut operation = self.client().form(Method::POST, "/workflows")?;
        operation.info(write_info("Workflows", "CreateWorkflow", "workflow", None));
        operation.form(&fields);
        self.client()
            .submit_form(operation, &FormSuccess::redirects_to(&["/workflows"]))
            .await
            .map(|_| ())
    }

    /// Renames a workflow. HEY answers with a redirect to the workflow,
    /// `/workflows/{workflow_id}`, which is the success. Any other redirect or 2xx, a redirect anywhere else included (HEY's account guards send a
    /// write to an account page before it runs), is an API error carrying the status and
    /// request id, and is not followed.
    pub async fn update(&self, workflow_id: i64, name: &str) -> Result<(), Error> {
        let mut operation = self
            .client()
            .form(Method::PATCH, &format!("/workflows/{workflow_id}"))?;
        operation.info(write_info(
            "Workflows",
            "UpdateWorkflow",
            "workflow",
            Some(workflow_id),
        ));
        operation.form(&[("workflow[name]", name)]);
        self.client()
            .submit_form(
                operation,
                &FormSuccess::redirects_to(&[&format!("/workflows/{workflow_id}")]),
            )
            .await
            .map(|_| ())
    }

    /// Throws a workflow away. HEY answers with a redirect to `/workflows`, which is the
    /// success. Any other redirect or 2xx, a redirect anywhere else included (HEY's account guards send a
    /// write to an account page before it runs), is an API error carrying the status and
    /// request id, and is not followed.
    pub async fn delete(&self, workflow_id: i64) -> Result<(), Error> {
        let mut operation = self
            .client()
            .form(Method::DELETE, &format!("/workflows/{workflow_id}"))?;
        operation.info(write_info(
            "Workflows",
            "DeleteWorkflow",
            "workflow",
            Some(workflow_id),
        ));
        self.client()
            .submit_form(operation, &FormSuccess::redirects_to(&["/workflows"]))
            .await
            .map(|_| ())
    }

    /// Adds a column to a workflow. HEY names it "Untitled"; rename it with
    /// [`Workflows::update_stage`].
    ///
    /// HEY answers with a 2xx (a 204), which is the success; any redirect is an API error
    /// carrying the status and request id, and is not followed.
    pub async fn create_stage(&self, workflow_id: i64) -> Result<(), Error> {
        let mut operation = self
            .client()
            .form(Method::POST, &format!("/workflows/{workflow_id}/stages"))?;
        operation.info(write_info(
            "Workflows",
            "CreateWorkflowStage",
            "workflow_stage",
            Some(workflow_id),
        ));
        operation.form(&[]);
        self.client()
            .submit_form(operation, &FormSuccess::answers_document())
            .await
            .map(|_| ())
    }

    /// Renames a workflow column. HEY answers with a redirect to the column,
    /// `/workflows/{workflow_id}/stages/{stage_id}`, which is the success. Any other redirect or 2xx, a redirect anywhere else included (HEY's account guards send a
    /// write to an account page before it runs), is an API error carrying the status and
    /// request id, and is not followed.
    pub async fn update_stage(
        &self,
        workflow_id: i64,
        stage_id: i64,
        name: &str,
    ) -> Result<(), Error> {
        let mut operation = self.client().form(
            Method::PATCH,
            &format!("/workflows/{workflow_id}/stages/{stage_id}"),
        )?;
        operation.info(write_info(
            "Workflows",
            "UpdateWorkflowStage",
            "workflow_stage",
            Some(stage_id),
        ));
        operation.form(&[("workflow_stage[name]", name)]);
        self.client()
            .submit_form(
                operation,
                &FormSuccess::redirects_to(&[&format!(
                    "/workflows/{workflow_id}/stages/{stage_id}"
                )]),
            )
            .await
            .map(|_| ())
    }

    /// Removes a workflow column. HEY answers with a 2xx (a 204), which is the success; any
    /// redirect is an API error carrying the status and request id, and is not followed.
    pub async fn delete_stage(&self, workflow_id: i64, stage_id: i64) -> Result<(), Error> {
        let mut operation = self.client().form(
            Method::DELETE,
            &format!("/workflows/{workflow_id}/stages/{stage_id}"),
        )?;
        operation.info(write_info(
            "Workflows",
            "DeleteWorkflowStage",
            "workflow_stage",
            Some(stage_id),
        ));
        self.client()
            .submit_form(operation, &FormSuccess::answers_document())
            .await
            .map(|_| ())
    }

    /// Adds a topic to a workflow in the stage named.
    ///
    /// HEY creates the workflow membership before selecting the stage, so a failure to
    /// select it leaves the topic in the workflow's first stage. The generated
    /// [`Workflows::create_staging`] is the first of those two requests on its own.
    ///
    /// Each request succeeds on its own redirect, which is not followed: adding the topic on
    /// one to `/topics/{topic_id}/workflows` (or `/topics/{topic_id}`, HEY's answer to its
    /// mobile apps), selecting the stage on one to `/topics/{topic_id}/workflows`. Any other
    /// answer, a redirect anywhere else included (HEY's account guards send a write to an
    /// account page before it runs), is an API error carrying the status and request id, and
    /// a refused first request makes no second.
    ///
    /// Both requests are [quiet](crate::Operation::quiet) sends inside the one operation, so
    /// the hooks hear `Workflows.CreateWorkflowStaging` once, see both requests under it, and
    /// hear it end the way the caller sees it end, as they do in Go.
    pub async fn stage_topic(
        &self,
        topic_id: i64,
        workflow_id: i64,
        stage_id: i64,
    ) -> Result<(), Error> {
        let mut operation = self
            .client()
            .operation(&routes::CREATE_WORKFLOW_STAGING, &[&topic_id, &workflow_id]);
        operation
            .info(write_info(
                "Workflows",
                "CreateWorkflowStaging",
                "workflow_staging",
                Some(topic_id),
            ))
            .form_representation();
        let info = operation.info.clone();
        self.client()
            .as_operation(
                &info,
                Box::pin(async {
                    self.client()
                        .submit_form_quietly(operation, &topic_workflows(topic_id))
                        .await?;
                    self.client()
                        .submit_form_quietly(
                            self.stage_selection(topic_id, workflow_id, stage_id),
                            &stage_selected(topic_id),
                        )
                        .await
                        .map(|_| ())
                }),
            )
            .await
    }

    /// Moves a staged topic to another stage of its workflow. The generated
    /// [`Workflows::move_staging`] sends the same request as JSON, which HEY's own apps do
    /// not; this one sends the form they do.
    ///
    /// HEY answers with a redirect to `/topics/{topic_id}/workflows`, which is the success.
    /// Any other redirect or 2xx, a redirect anywhere else included (HEY's account guards send a
    /// write to an account page before it runs), is an API error carrying the status and
    /// request id, and is not followed.
    pub async fn move_topic_to_stage(
        &self,
        topic_id: i64,
        workflow_id: i64,
        stage_id: i64,
    ) -> Result<(), Error> {
        let mut operation = self.stage_selection(topic_id, workflow_id, stage_id);
        operation.info(write_info(
            "Workflows",
            "MoveWorkflowStaging",
            "workflow_staging",
            Some(topic_id),
        ));
        self.client()
            .submit_form(operation, &stage_selected(topic_id))
            .await
            .map(|_| ())
    }

    /// Takes a topic back off a workflow. HEY answers with a redirect to
    /// `/topics/{topic_id}/workflows` (or `/topics/{topic_id}`, HEY's answer to its mobile
    /// apps), which is the success. Any other redirect or 2xx, a redirect anywhere else included (HEY's account guards send a
    /// write to an account page before it runs), is an API error carrying the status and
    /// request id, and is not followed.
    pub async fn unstage_topic(&self, topic_id: i64, workflow_id: i64) -> Result<(), Error> {
        let mut operation = self.client().form(
            Method::DELETE,
            &format!("/topics/{topic_id}/workflows/{workflow_id}/stagings"),
        )?;
        operation.info(write_info(
            "Workflows",
            "DeleteWorkflowStaging",
            "workflow_staging",
            Some(topic_id),
        ));
        self.client()
            .submit_form(operation, &topic_workflows(topic_id))
            .await
            .map(|_| ())
    }

    /// The stage selection [`Workflows::stage_topic`] and [`Workflows::move_topic_to_stage`]
    /// share: the generated `MoveWorkflowStaging` sent with the form HEY's own apps send.
    fn stage_selection(&self, topic_id: i64, workflow_id: i64, stage_id: i64) -> Operation {
        let stage = stage_id.to_string();
        let mut operation = self
            .client()
            .operation(&routes::MOVE_WORKFLOW_STAGING, &[&topic_id, &workflow_id]);
        operation
            .form_representation()
            .form(&[("workflow_staging[workflow_stage_id]", stage.as_str())]);
        operation
    }
}

/// What adding a topic to a workflow, or taking it off, succeeds with: a redirect to the
/// topic's workflows, or to the topic itself for HEY's mobile apps.
fn topic_workflows(topic_id: i64) -> FormSuccess {
    FormSuccess::redirects_to(&[
        &format!("/topics/{topic_id}/workflows"),
        &format!("/topics/{topic_id}"),
    ])
}

/// What selecting a staged topic's stage succeeds with: a redirect to the topic's workflows.
fn stage_selected(topic_id: i64) -> FormSuccess {
    FormSuccess::redirects_to(&[&format!("/topics/{topic_id}/workflows")])
}

/// The workflow a row names. A row too short to carry a name, or whose first column is no
/// id, is one the autocomplete list has nothing to say about.
fn summary(row: &[String]) -> Option<WorkflowSummary> {
    match row {
        [id, name, rest @ ..] => Some(WorkflowSummary {
            id: id.parse().ok()?,
            name: name.clone(),
            account_name: rest.first().cloned().unwrap_or_default(),
        }),
        _ => None,
    }
}
