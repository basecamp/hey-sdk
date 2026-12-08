//! Keeping snippets — the reusable bits of text the composer offers — on top of the
//! generated snippet route.
//!
//! Snippets have no JSON surface for writes: every one of them redirects, so they are
//! browser form posts.

use crate::error::Error;
use crate::form_success::FormSuccess;
use crate::http::Method;
use crate::services::write_info;

pub use crate::generated::services::snippets::*;

impl Snippets<'_> {
    /// Saves a snippet. HEY answers with a redirect to `/snippets`, which is the success.
    /// Any other redirect or 2xx, a redirect anywhere else included (HEY's account guards send a
    /// write to an account page before it runs), is an API error carrying the status and
    /// request id, and is not followed.
    pub async fn create(&self, name: &str, content: &str) -> Result<(), Error> {
        let mut operation = self.client().form(Method::POST, "/snippets")?;
        operation.info(write_info("Snippets", "CreateSnippet", "snippet", None));
        operation.form(&snippet_fields(name, content));
        self.client()
            .submit_form(operation, &snippets_page())
            .await
            .map(|_| ())
    }

    /// Edits a snippet. An empty field is left out of the form, and so left as it was. HEY
    /// answers with a redirect to `/snippets`, which is the success. Any other redirect or 2xx, a redirect anywhere else included (HEY's account guards send a
    /// write to an account page before it runs), is an API error carrying the status and
    /// request id, and is not followed.
    pub async fn update(&self, snippet_id: i64, name: &str, content: &str) -> Result<(), Error> {
        let mut operation = self
            .client()
            .form(Method::PATCH, &format!("/snippets/{snippet_id}"))?;
        operation.info(write_info(
            "Snippets",
            "UpdateSnippet",
            "snippet",
            Some(snippet_id),
        ));
        operation.form(&snippet_fields(name, content));
        self.client()
            .submit_form(operation, &snippets_page())
            .await
            .map(|_| ())
    }

    /// Throws a snippet away. HEY answers with a redirect to `/snippets`, which is the
    /// success. Any other redirect or 2xx, a redirect anywhere else included (HEY's account guards send a
    /// write to an account page before it runs), is an API error carrying the status and
    /// request id, and is not followed.
    pub async fn delete(&self, snippet_id: i64) -> Result<(), Error> {
        let mut operation = self
            .client()
            .form(Method::DELETE, &format!("/snippets/{snippet_id}"))?;
        operation.info(write_info(
            "Snippets",
            "DeleteSnippet",
            "snippet",
            Some(snippet_id),
        ));
        self.client()
            .submit_form(operation, &snippets_page())
            .await
            .map(|_| ())
    }
}

/// What every snippet write succeeds with: a redirect to the snippets page.
fn snippets_page() -> FormSuccess {
    FormSuccess::redirects_to(&["/snippets"])
}

fn snippet_fields<'a>(name: &'a str, content: &'a str) -> Vec<(&'a str, &'a str)> {
    let mut fields = Vec::new();
    if !name.is_empty() {
        fields.push(("snippet[name]", name));
    }
    if !content.is_empty() {
        fields.push(("snippet[content]", content));
    }
    fields
}
