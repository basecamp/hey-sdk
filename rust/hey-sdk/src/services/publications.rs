//! Turning a thread into a public web page, on top of the generated publication route.
//!
//! Publishing has no JSON surface: both writes are browser form posts that redirect, and
//! the public link only appears once the publication is read back.

use crate::error::Error;
use crate::form_success::FormSuccess;
use crate::generated::routes;
use crate::generated::types::TopicPublication;
use crate::http::Method;
use crate::services::write_info;

pub use crate::generated::services::publications::*;

impl Publications<'_> {
    /// Publishes a thread and answers its public link.
    ///
    /// HEY answers the publish with a redirect to the sharing panel,
    /// `/topics/{topic_id}/publication/edit`, which is the success; it carries no link, so the
    /// publication is then read back. Any other redirect or 2xx, a redirect anywhere else included
    /// (HEY's account guards send a write to an account page before it runs), is an API error
    /// carrying the status and request id, is not followed, and nothing is read back.
    ///
    /// Both requests are [quiet](crate::Operation::quiet) sends inside the one operation, so
    /// the hooks hear `Publications.CreateTopicPublication` once, see both requests under it,
    /// and hear it end the way the caller sees it end, as they do in Go.
    ///
    /// HEY answers a forbidden error on accounts that are not eligible to publish.
    pub async fn publish(&self, topic_id: i64) -> Result<TopicPublication, Error> {
        let mut operation = self
            .client()
            .form(Method::POST, &format!("/topics/{topic_id}/publication"))?;
        operation.info(write_info(
            "Publications",
            "CreateTopicPublication",
            "publication",
            Some(topic_id),
        ));
        operation.form(&[]);
        let info = operation.info.clone();
        let published =
            FormSuccess::redirects_to(&[&format!("/topics/{topic_id}/publication/edit")]);
        self.client()
            .as_operation(
                &info,
                Box::pin(async {
                    self.client()
                        .submit_form_quietly(operation, &published)
                        .await?;
                    let mut read = self
                        .client()
                        .operation(&routes::GET_TOPIC_PUBLICATION, &[&topic_id]);
                    read.quiet();
                    self.client().send(read).await
                }),
            )
            .await
    }

    /// Unpublishes a thread, breaking its public link. HEY answers with a redirect to the
    /// topic, `/topics/{topic_id}`, which is the success. Any other redirect or 2xx, a redirect anywhere else included (HEY's account guards send a
    /// write to an account page before it runs), is an API error carrying the status and
    /// request id, and is not followed.
    pub async fn unpublish(&self, topic_id: i64) -> Result<(), Error> {
        let mut operation = self
            .client()
            .form(Method::DELETE, &format!("/topics/{topic_id}/publication"))?;
        operation.info(write_info(
            "Publications",
            "DeleteTopicPublication",
            "publication",
            Some(topic_id),
        ));
        self.client()
            .submit_form(
                operation,
                &FormSuccess::redirects_to(&[&format!("/topics/{topic_id}")]),
            )
            .await
            .map(|_| ())
    }
}
