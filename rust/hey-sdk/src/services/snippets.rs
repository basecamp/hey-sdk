//! Keeping snippets — the reusable bits of text the composer offers — on top of the
//! generated snippet routes.

use crate::error::Error;
use crate::generated::types::{
    CreateSnippetRequestContent, OptionalSnippetParams, Snippet, SnippetParams,
    UpdateSnippetRequestContent,
};

pub use crate::generated::services::snippets::*;

impl Snippets<'_> {
    /// Saves a snippet and returns it. The generated [`Snippets::create`] takes the same
    /// request as a body.
    pub async fn create_snippet(&self, name: &str, content: &str) -> Result<Snippet, Error> {
        let body = CreateSnippetRequestContent {
            snippet: SnippetParams {
                name: name.to_string(),
                content: content.to_string(),
            },
        };
        self.create(&body).await
    }

    /// Edits a snippet. A field left `None` is left off the wire, and so left as it was;
    /// `Some("")` content clears it. An empty name is left off like `None`, since HEY would
    /// save a blank one as "Snippet". The generated [`Snippets::update`] takes the same
    /// request as a body.
    pub async fn update_snippet(
        &self,
        snippet_id: i64,
        name: Option<&str>,
        content: Option<&str>,
    ) -> Result<(), Error> {
        let body = UpdateSnippetRequestContent {
            snippet: OptionalSnippetParams {
                name: name.filter(|name| !name.is_empty()).map(str::to_string),
                content: content.map(str::to_string),
            },
        };
        self.update(snippet_id, &body).await
    }
}
