//! Workflows — kanban-style boards of threads — on top of the generated workflow routes, which
//! read and write them as JSON.

use crate::error::Error;
use crate::generated::types::{WorkflowStage, WorkflowStageDetail};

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

impl Workflows<'_> {
    /// A workflow's stages, in position order.
    pub async fn stages(&self, workflow_id: i64) -> Result<Vec<WorkflowStage>, Error> {
        Ok(self.get(workflow_id).await?.stages.unwrap_or_default())
    }

    /// One stage and the threads on it: what [`Workflows::get_stage`] answers, as a
    /// [`WorkflowStageView`].
    pub async fn stage(&self, workflow_id: i64, stage_id: i64) -> Result<WorkflowStageView, Error> {
        Ok(self.get_stage(workflow_id, stage_id).await?.into())
    }
}
