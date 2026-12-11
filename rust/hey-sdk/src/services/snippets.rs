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

    /// Edits a snippet. An empty field is left off the wire, and so left as it was. The
    /// generated [`Snippets::update`] takes the same request as a body.
    pub async fn update_snippet(
        &self,
        snippet_id: i64,
        name: &str,
        content: &str,
    ) -> Result<(), Error> {
        let body = UpdateSnippetRequestContent {
            snippet: OptionalSnippetParams {
                name: present(name),
                content: present(content),
            },
        };
        self.update(snippet_id, &body).await
    }
}

fn present(value: &str) -> Option<String> {
    (!value.is_empty()).then(|| value.to_string())
}
