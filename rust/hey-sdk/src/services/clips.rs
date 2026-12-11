//! Saving clips, on top of the generated clip routes.

use crate::error::Error;
use crate::generated::types::{Clip, ClipParams, CreateClipRequestContent};

pub use crate::generated::services::clips::*;

impl Clips<'_> {
    /// Clips a piece of an entry, so it can be found again without the thread, and returns
    /// the clip. The generated [`Clips::create`] takes the same request as a body.
    pub async fn create_clip(&self, entry_id: i64, content: &str) -> Result<Clip, Error> {
        let body = CreateClipRequestContent {
            clip: ClipParams {
                entry_id,
                content: content.to_string(),
            },
        };
        self.create(&body).await
    }
}
