//! Saving and throwing away clips, on top of the generated clip route.
//!
//! Clips have no JSON surface for writes: a write answers with a Turbo Stream rather than a
//! record, so both of them are browser form posts. Each asks for `*/*`, which HEY answers
//! with a 200; that is the success, and any redirect is an API error carrying the status and
//! request id, not followed (HEY's account guards send a write to an account page before it
//! runs).

use crate::error::Error;
use crate::form_success::FormSuccess;
use crate::http::Method;
use crate::services::write_info;

pub use crate::generated::services::clips::*;

impl Clips<'_> {
    /// Clips a piece of an entry, so it can be found again without the thread. HEY answers
    /// with a 2xx, which is the success. Any other redirect or 2xx, a redirect anywhere else included (HEY's account guards send a
    /// write to an account page before it runs), is an API error carrying the status and
    /// request id, and is not followed.
    pub async fn create(&self, entry_id: i64, content: &str) -> Result<(), Error> {
        let entry = entry_id.to_string();
        let mut operation = self.client().form(Method::POST, "/clips")?;
        operation.info(write_info("Clips", "CreateClip", "clip", Some(entry_id)));
        operation.form(&[
            ("clip[entry_id]", entry.as_str()),
            ("clip[content]", content),
        ]);
        self.client()
            .submit_form(operation, &FormSuccess::answers_document())
            .await
            .map(|_| ())
    }

    /// Throws a clip away. HEY answers with a 2xx, which is the success. Any other redirect or 2xx, a redirect anywhere else included (HEY's account guards send a
    /// write to an account page before it runs), is an API error carrying the status and
    /// request id, and is not followed.
    pub async fn delete(&self, clip_id: i64) -> Result<(), Error> {
        let mut operation = self
            .client()
            .form(Method::DELETE, &format!("/clips/{clip_id}"))?;
        operation.info(write_info("Clips", "DeleteClip", "clip", Some(clip_id)));
        self.client()
            .submit_form(operation, &FormSuccess::answers_document())
            .await
            .map(|_| ())
    }
}
