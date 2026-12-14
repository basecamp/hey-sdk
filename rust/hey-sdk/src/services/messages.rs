//! Delivering messages and keeping drafts, on top of the generated message routes.

use crate::client::Response;
use crate::error::Error;
use crate::generated::routes;
use crate::generated::types::{
    CreateMessageRequestContent, MessageAddressed, MessageEntryPayload, MessagePayload, SentMessage,
};

pub use crate::generated::services::messages::*;

/// What `entry.status` carries to keep an entry a draft. Any other value — or omitting
/// the status — has HEY deliver it.
const DRAFTED: &str = "drafted";

/// A message to deliver: the subject, the Trix HTML body and the recipients per kind.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct MessageContent {
    /// The subject line.
    pub subject: String,
    /// The body, as Trix HTML.
    pub content: String,
    /// The addresses the message goes to.
    pub to: Vec<String>,
    /// The addresses copied on it.
    pub cc: Vec<String>,
    /// The addresses copied on it without the others seeing.
    pub bcc: Vec<String>,
    /// The identity the message goes out as. `None` resolves the client's default sender.
    pub acting_sender_id: Option<i64>,
    /// Bubble the new thread up on this day unless someone replies by then: YYYY-MM-DD,
    /// "today" or "tomorrow". HEY's "Send & Bubble Up if no reply"; `None` asks nothing.
    pub bubble_up_on: Option<String>,
}

/// When a draft goes out, read in UTC, as HEY's API reads every JSON request's times.
/// HEY schedules to the hour.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct DeliverySchedule {
    /// `YYYY-MM-DD`, "today" or "tomorrow".
    pub date: String,
    /// 0 through 23.
    pub hour: u8,
}

/// The whole of what a draft carries. HEY revises a draft from the whole of it, so a
/// caller edits by reading the draft, changing fields and sending everything back: empty
/// recipients remove them, and a `None` schedule clears one already set.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct DraftContent {
    /// The subject line.
    pub subject: String,
    /// The body, as Trix HTML.
    pub content: String,
    /// The addresses the draft goes to.
    pub to: Vec<String>,
    /// The addresses copied on it.
    pub cc: Vec<String>,
    /// The addresses copied on it without the others seeing.
    pub bcc: Vec<String>,
    /// The identity the draft is saved — and ultimately delivered — as. `None` resolves
    /// the client's default sender. A caller who chose an alternate identity carries it
    /// on every revision, since a revision that leaves it out hands the draft back to
    /// the default one.
    pub acting_sender_id: Option<i64>,
    /// When HEY delivers the draft on its own. `None` is a draft that waits to be sent.
    pub schedule: Option<DeliverySchedule>,
    /// Once [`Messages::send_draft`] delivers a reply drafted in a thread, move the sender's
    /// own posting of it to the Imbox: HEY's "Send & Mark Done". Saving a draft ignores it.
    pub mark_done: bool,
    /// Once [`Messages::send_draft`] delivers a reply drafted in a thread, cancel the bubble
    /// up on the sender's own posting of it: HEY's "Send & Pop". Saving a draft ignores it.
    pub pop: bool,
    /// Bubble the thread up on this day unless someone replies by then: YYYY-MM-DD,
    /// "today" or "tomorrow". HEY's "Send & Bubble Up if no reply"; only sending the draft
    /// sends it, and `None` asks nothing.
    pub bubble_up_on: Option<String>,
}

impl Messages<'_> {
    /// Delivers a new message through HEY's undo-delay window, and answers what HEY said
    /// about it: the entry that went out, the thread it started, its subject and whether
    /// Undo Send is holding it back. An answer that cannot be read costs the ids rather than
    /// the send. Delivery needs somebody to deliver to, so at least one recipient is required.
    ///
    /// A message addressed to HEY World alone is published there rather than mailed: HEY
    /// answers with a redirect to the post, which is the send, and the answer is an empty
    /// [`SentMessage`]. Publishing takes a session-equivalent token: under a scoped one HEY
    /// refuses the message with an `insufficient_scope` error and writes nothing. An author HEY
    /// does not let publish gets an ordinary delivery. Any other redirect sent nothing, and is
    /// an [`crate::ErrorCode::Api`] error whose `http_status` is the redirect's; the redirect
    /// is not followed. HEY enters a
    /// new message as a draft before it delivers it, and answers so for one it then keeps unsent
    /// (addressed to no one it could deliver to, the account at its sending limit, or a delivery
    /// it could not queue): that draft stays in Drafts, so sending the message again makes a
    /// second one.
    pub async fn send(&self, message: &MessageContent) -> Result<SentMessage, Error> {
        if !has_recipients(&message.to, &message.cc, &message.bcc) {
            return Err(Error::usage(
                "a message needs at least one recipient (to, cc or bcc)",
            ));
        }

        let body = CreateMessageRequestContent {
            acting_sender_id: self.sender_for(message.acting_sender_id).await?,
            message: MessagePayload {
                subject: message.subject.clone(),
                content: message.content.clone(),
            },
            entry: Some(schedule_bubble_up(
                delivered_entry(&message.to, &message.cc, &message.bcc),
                message.bubble_up_on.as_deref(),
            )),
        };
        let mut operation = self.client().operation(&routes::CREATE_MESSAGE, &[]);
        operation.json(&body)?;
        operation.take_refused_redirect();
        // The redirect is made the error inside the operation, so the hooks hear the error the
        // caller gets.
        operation.quiet();
        let info = operation.info.clone();
        self.client()
            .as_operation(
                &info,
                Box::pin(async {
                    let response = self.client().execute(operation).await?;
                    if crate::services::entries::redirects_to_world_post(&response) {
                        Ok(SentMessage::default())
                    } else if response.status.is_redirection() {
                        Err(crate::services::entries::entry_write_redirected(
                            &response,
                            0,
                            false,
                            "sent",
                            &send_redirected("the message"),
                        ))
                    } else {
                        Ok(sent_message(&response))
                    }
                }),
            )
            .await
    }

    /// Saves a new message as a draft instead of delivering it, and answers the draft's
    /// entry id — the id [`Messages::get_edit`], [`Messages::update_draft`],
    /// [`Messages::send_draft`] and `Entries::delete_draft` take. A draft needs no
    /// recipients; whatever it carries is kept for the send.
    ///
    /// HEY answers a saved draft, scheduled or not, with a 204 and its `Location`. A redirect is
    /// no save it can name, and is an [`crate::ErrorCode::Api`] error whose `http_status` is the
    /// redirect's; it is not followed.
    pub async fn create_draft(&self, draft: &DraftContent) -> Result<i64, Error> {
        let body = self.drafted_request(draft).await?;
        let mut operation = self.client().operation(&routes::CREATE_MESSAGE, &[]);
        operation.json(&body)?;
        saved_draft(
            self.client(),
            operation,
            0,
            "HEY did not save the draft: it answered with a redirect, not the draft's Location",
        )
        .await
    }

    /// Revises a draft in place from the whole of `draft`. A trashed draft that was never
    /// sent is restored by the revision.
    ///
    /// HEY answers a saved draft with a 204 alone. An entry that is no longer a draft it
    /// can revise is answered otherwise, and nothing is saved: one sent and since trashed is
    /// redirected to where it was, which this takes as the answer rather than follow, an
    /// [`crate::ErrorCode::Api`] error whose `http_status` is the redirect's; one sent
    /// and still active, or held by Undo Send, is a 422 saying it was already sent.
    pub async fn update_draft(&self, entry_id: i64, draft: &DraftContent) -> Result<(), Error> {
        let body = self.drafted_request(draft).await?;
        let mut operation = self
            .client()
            .operation(&routes::UPDATE_MESSAGE, &[&entry_id]);
        operation.json(&body)?;
        operation.take_refused_redirect();
        // The redirect is made the error inside the operation, so the hooks hear the error
        // the caller gets.
        operation.quiet();
        let info = operation.info.clone();
        self.client()
            .as_operation(
                &info,
                Box::pin(async {
                    let response = self.client().execute(operation).await?;
                    if response.status.is_redirection() {
                        Err(crate::services::entries::entry_write_redirected(
                            &response,
                            entry_id,
                            false,
                            "saved",
                            &format!(
                                "HEY did not save the draft: entry {entry_id} is not a draft it can revise (a message sent and since trashed)"
                            ),
                        ))
                    } else {
                        Ok(())
                    }
                }),
            )
            .await
    }

    /// Delivers a draft through HEY's undo-delay window. The revision and the delivery are
    /// one request, so the draft's final state rides along: subject, body and recipients
    /// are replaced with what is sent, exactly as [`Messages::update_draft`] replaces them.
    ///
    /// The request is never retried, despite the PUT: it triggers a delivery, and a resend
    /// after an ambiguous first attempt could send the message twice. Reading the draft, or
    /// the thread, is the caller's way out of an ambiguous failure.
    ///
    /// It answers what HEY said about the delivery, as [`Messages::send`] does. The entry
    /// that went out is normally the draft itself; a draft that breaks out into a thread of
    /// its own on a Domains account goes out as a new entry, and `id` names that one. A draft
    /// addressed to HEY World alone is published there rather than mailed: HEY answers with a
    /// redirect to the post, which is the send, and the answer is an empty [`SentMessage`].
    /// Publishing takes a session-equivalent token: under a scoped one HEY refuses the message
    /// with an `insufficient_scope` error and writes nothing. An author HEY does not let publish
    /// gets an ordinary delivery.
    ///
    /// Any other redirect sent nothing, and is an [`crate::ErrorCode::Api`] error whose
    /// `http_status` is the redirect's; the redirect is not followed. HEY answers so for an
    /// entry it will not revise (a message sent and since trashed) and for a draft it kept
    /// unsent (addressed to no one it could deliver to, the account at its sending limit, or a
    /// delivery it could not queue).
    pub async fn send_draft(
        &self,
        entry_id: i64,
        draft: &DraftContent,
    ) -> Result<SentMessage, Error> {
        if !has_recipients(&draft.to, &draft.cc, &draft.bcc) {
            return Err(Error::usage(
                "sending a draft needs at least one recipient (to, cc or bcc)",
            ));
        }

        let body = CreateMessageRequestContent {
            acting_sender_id: self.sender_for(draft.acting_sender_id).await?,
            message: MessagePayload {
                subject: draft.subject.clone(),
                content: draft.content.clone(),
            },
            entry: Some(MessageEntryPayload {
                mark_done: draft.mark_done.then(|| "true".to_string()),
                pop: draft.pop.then(|| "true".to_string()),
                ..schedule_bubble_up(
                    delivered_entry(&draft.to, &draft.cc, &draft.bcc),
                    draft.bubble_up_on.as_deref(),
                )
            }),
        };
        let mut operation = self
            .client()
            .operation(&routes::UPDATE_MESSAGE, &[&entry_id]);
        operation.json(&body)?;
        operation.idempotent(false);
        operation.take_refused_redirect();
        // The redirect is made the error inside the operation, so the hooks hear the error the
        // caller gets.
        operation.quiet();
        let info = operation.info.clone();
        self.client()
            .as_operation(
                &info,
                Box::pin(async {
                    let response = self.client().execute(operation).await?;
                    if crate::services::entries::redirects_to_world_post(&response) {
                        Ok(SentMessage::default())
                    } else if response.status.is_redirection() {
                        Err(crate::services::entries::entry_write_redirected(
                            &response,
                            entry_id,
                            false,
                            "sent",
                            &format!(
                                "HEY did not send entry {entry_id}: it answered with a redirect, not the sent message (a message sent and since trashed, or a draft HEY kept unsent)"
                            ),
                        ))
                    } else {
                        Ok(sent_message(&response))
                    }
                }),
            )
            .await
    }

    async fn sender_for(&self, chosen: Option<i64>) -> Result<i64, Error> {
        match chosen {
            Some(id) => Ok(id),
            None => self.client().default_sender_id().await,
        }
    }

    async fn drafted_request(
        &self,
        draft: &DraftContent,
    ) -> Result<CreateMessageRequestContent, Error> {
        let mut entry = drafted_entry(&draft.to, &draft.cc, &draft.bcc);
        if let Some(schedule) = &draft.schedule {
            entry.scheduled_delivery = Some("true".to_string());
            entry.scheduled_delivery_at_date = Some(schedule.date.clone());
            entry.scheduled_delivery_at_hour = Some(schedule.hour.to_string());
        }
        Ok(CreateMessageRequestContent {
            acting_sender_id: self.sender_for(draft.acting_sender_id).await?,
            message: MessagePayload {
                subject: draft.subject.clone(),
                content: draft.content.clone(),
            },
            entry: Some(entry),
        })
    }
}

/// The error message for a redirect HEY answered a new message or a reply with in place of the
/// sent message.
pub(crate) fn send_redirected(what: &str) -> String {
    format!(
        "HEY did not send {what}: it answered with a redirect, not the sent message, as it does when it keeps it as an unsent draft (addressed to no one it could deliver to, the account at its sending limit, or a delivery it could not queue)"
    )
}

/// Sends a draft save and answers the draft's entry id out of its `Location`. The route
/// follows no redirect, and one is the error, made inside the operation so the hooks hear the
/// error the caller gets.
pub(crate) async fn saved_draft(
    client: &crate::Client,
    mut operation: crate::operation::Operation,
    entry_id: i64,
    otherwise: &str,
) -> Result<i64, Error> {
    operation.take_refused_redirect();
    operation.quiet();
    let info = operation.info.clone();
    client
        .as_operation(
            &info,
            Box::pin(async {
                let response = client.execute(operation).await?;
                if response.status.is_redirection() {
                    Err(crate::services::entries::entry_write_redirected(
                        &response, entry_id, false, "saved", otherwise,
                    ))
                } else {
                    entry_id_from_location(&response)
                }
            }),
        )
        .await
}

pub(crate) fn has_recipients(to: &[String], cc: &[String], bcc: &[String]) -> bool {
    !to.is_empty() || !cc.is_empty() || !bcc.is_empty()
}

/// Asks HEY to bubble the thread up on a day unless someone replies by then: HEY's "Send &
/// Bubble Up if no reply". `None` or an empty day asks nothing.
pub(crate) fn schedule_bubble_up(
    entry: MessageEntryPayload,
    on: Option<&str>,
) -> MessageEntryPayload {
    match on.filter(|day| !day.is_empty()) {
        Some(day) => MessageEntryPayload {
            scheduled_bubble_up: Some("true".to_string()),
            scheduled_bubble_up_on: Some(day.to_string()),
            ..entry
        },
        None => entry,
    }
}

/// The entry of a message HEY delivers, whose recipient kinds are the ones that name
/// somebody.
pub(crate) fn delivered_entry(to: &[String], cc: &[String], bcc: &[String]) -> MessageEntryPayload {
    let addressed = MessageAddressed {
        directly: recipients(to),
        copied: recipients(cc),
        blindcopied: recipients(bcc),
    };
    MessageEntryPayload {
        addressed: Some(addressed),
        ..MessageEntryPayload::default()
    }
}

fn recipients(addresses: &[String]) -> Option<Vec<String>> {
    if addresses.is_empty() {
        None
    } else {
        Some(addresses.to_vec())
    }
}

/// The entry of a message HEY keeps as a draft. Every recipient kind is present, empty
/// ones included: a draft addressed to nobody yet is the normal case, and on a revision
/// an empty list is how recipients are removed.
pub(crate) fn drafted_entry(to: &[String], cc: &[String], bcc: &[String]) -> MessageEntryPayload {
    let addressed = MessageAddressed {
        directly: Some(to.to_vec()),
        copied: Some(cc.to_vec()),
        blindcopied: Some(bcc.to_vec()),
    };
    MessageEntryPayload {
        addressed: Some(addressed),
        status: Some(DRAFTED.to_string()),
        ..MessageEntryPayload::default()
    }
}

/// What HEY answered for a message it has just delivered — a new message, a reply or a
/// sent draft. By the time it is read the message has gone out, so an answer that cannot be
/// read costs the ids rather than the send: a caller told the send failed would send it
/// again. The routes are `lenient_success` (ADR-005), so a body the client would not hold or
/// lost mid-read arrives here as no body, and one that does not decode is read as `{}`.
/// A HEY that predates the ids answers `{}` — or, while Undo Send holds the delivery
/// back, only the undo members, and `delayed` is read from `undo_action` there, since an
/// undo is only offered while the delivery is delayed.
pub(crate) fn sent_message(response: &Response) -> SentMessage {
    let mut sent: SentMessage = response.json().unwrap_or_default();
    if sent.delayed.is_none() && sent.undo_action.is_some() {
        sent.delayed = Some(true);
    }
    sent
}

/// The entry id out of the `Location` a draft save answers with: the save serves no body,
/// so the header is the only place the id is named.
pub(crate) fn entry_id_from_location(response: &Response) -> Result<i64, Error> {
    let status = response.status.as_u16();
    let location = response.header("location").ok_or_else(|| {
        Error::api(
            status,
            "draft saved but the response named no Location; cannot report the draft's id",
        )
    })?;
    let url = response.url.join(location).map_err(|error| {
        Error::api(
            status,
            format!("draft saved but its Location {location:?} is unreadable: {error}"),
        )
    })?;
    match url.path().rsplit('/').next().unwrap_or_default().parse() {
        Ok(entry_id) if entry_id > 0 => Ok(entry_id),
        _ => Err(Error::api(
            status,
            format!("draft saved but its Location {location:?} names no entry id"),
        )),
    }
}

// Wire tests on the shipped HTTP client; without the `reqwest` feature there is none.
#[cfg(all(test, feature = "reqwest"))]
mod tests {
    use std::time::Duration;

    use serde_json::{Value, json};
    use wiremock::matchers::{method, path};
    use wiremock::{Mock, MockServer, ResponseTemplate};

    use super::*;
    use crate::auth::StaticTokenProvider;
    use crate::client::Client;
    use crate::config::Config;
    use crate::error::ErrorCode;

    #[tokio::test]
    async fn send_refuses_a_message_addressed_to_nobody() {
        let server = MockServer::start().await;
        let message = MessageContent {
            subject: "Hello".to_string(),
            content: "Body".to_string(),
            ..MessageContent::default()
        };

        let error = client(&server).messages().send(&message).await.unwrap_err();

        assert_eq!(error.code(), ErrorCode::Usage);
        assert!(server.received_requests().await.unwrap().is_empty());
    }

    #[tokio::test]
    async fn send_resolves_the_identity_default_sender() {
        let server = MockServer::start().await;
        let identity = json!({ "id": 1, "senders": [{ "id": 41 }, { "id": 42, "default": true }] });
        Mock::given(method("GET"))
            .and(path("/identity.json"))
            .respond_with(ResponseTemplate::new(200).set_body_json(identity))
            .mount(&server)
            .await;
        Mock::given(method("POST"))
            .and(path("/messages.json"))
            .respond_with(ResponseTemplate::new(204))
            .mount(&server)
            .await;
        let message = MessageContent {
            subject: "Hello".to_string(),
            content: "Body".to_string(),
            to: vec!["someone@example.com".to_string()],
            ..MessageContent::default()
        };

        client(&server).messages().send(&message).await.unwrap();

        let requests = server.received_requests().await.unwrap();
        assert_eq!(requests.len(), 2);
        assert_eq!(requests[0].url.path(), "/identity.json");
        let body: Value = serde_json::from_slice(&requests[1].body).unwrap();
        assert_eq!(body["acting_sender_id"], 42);
        assert_eq!(
            body["message"],
            json!({ "subject": "Hello", "content": "Body" })
        );
        assert_eq!(
            body["entry"],
            json!({ "addressed": { "directly": ["someone@example.com"] } })
        );
    }

    #[tokio::test]
    async fn create_draft_saves_it_drafted_and_answers_the_entry_id() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/messages.json"))
            .respond_with(
                ResponseTemplate::new(204)
                    .insert_header("Location", "https://app.hey.com/messages/777"),
            )
            .mount(&server)
            .await;
        let draft = DraftContent {
            subject: "From the support address".to_string(),
            content: "Draft body".to_string(),
            acting_sender_id: Some(314),
            schedule: Some(DeliverySchedule {
                date: "2026-09-02".to_string(),
                hour: 0,
            }),
            ..DraftContent::default()
        };

        let entry_id = client(&server)
            .messages()
            .create_draft(&draft)
            .await
            .unwrap();

        assert_eq!(entry_id, 777);
        let body = sent_json(&server).await;
        assert_eq!(body["acting_sender_id"], 314);
        assert_eq!(
            body["entry"],
            json!({
                "addressed": { "directly": [], "copied": [], "blindcopied": [] },
                "status": "drafted",
                "scheduled_delivery": "true",
                "scheduled_delivery_at_date": "2026-09-02",
                "scheduled_delivery_at_hour": "0"
            })
        );
    }

    #[tokio::test]
    async fn update_draft_says_the_acting_sender_back() {
        let server = MockServer::start().await;
        Mock::given(method("PUT"))
            .and(path("/messages/777.json"))
            .respond_with(ResponseTemplate::new(204))
            .mount(&server)
            .await;
        let draft = DraftContent {
            subject: "From the support address (v2)".to_string(),
            content: "Rewritten body".to_string(),
            to: vec!["someone@example.com".to_string()],
            acting_sender_id: Some(314),
            ..DraftContent::default()
        };

        client(&server)
            .messages()
            .update_draft(777, &draft)
            .await
            .unwrap();

        let body = sent_json(&server).await;
        assert_eq!(body["acting_sender_id"], 314);
        assert_eq!(body["entry"]["status"], "drafted");
        assert_eq!(
            body["entry"]["addressed"],
            json!({ "directly": ["someone@example.com"], "copied": [], "blindcopied": [] })
        );
        assert!(body["entry"]["scheduled_delivery"].is_null());
    }

    #[tokio::test]
    async fn send_draft_delivers_it_by_leaving_the_status_off() {
        let server = MockServer::start().await;
        Mock::given(method("PUT"))
            .and(path("/messages/777.json"))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({ "id": 777 })))
            .mount(&server)
            .await;

        client(&server)
            .messages()
            .send_draft(777, &deliverable_draft())
            .await
            .unwrap();

        let body = sent_json(&server).await;
        assert_eq!(body["acting_sender_id"], 314);
        assert!(body["entry"]["status"].is_null());
        assert_eq!(
            body["entry"]["addressed"],
            json!({ "directly": ["someone@example.com"] })
        );
    }

    #[tokio::test]
    async fn send_draft_refuses_a_draft_addressed_to_nobody() {
        let server = MockServer::start().await;
        let draft = DraftContent {
            to: Vec::new(),
            ..deliverable_draft()
        };

        let error = client(&server)
            .messages()
            .send_draft(777, &draft)
            .await
            .unwrap_err();

        assert_eq!(error.code(), ErrorCode::Usage);
        assert!(server.received_requests().await.unwrap().is_empty());
    }

    #[tokio::test]
    async fn send_draft_is_never_resent() {
        let server = MockServer::start().await;
        Mock::given(method("PUT"))
            .and(path("/messages/777.json"))
            .respond_with(ResponseTemplate::new(503))
            .mount(&server)
            .await;
        let client = Client::builder(Config::default().with_base_url(server.uri()))
            .token_provider(StaticTokenProvider::new("t"))
            .base_delay(Duration::from_millis(1))
            .build()
            .unwrap();

        let error = client
            .messages()
            .send_draft(777, &deliverable_draft())
            .await
            .unwrap_err();

        assert_eq!(error.http_status(), Some(503));
        assert_eq!(server.received_requests().await.unwrap().len(), 1);
    }

    #[tokio::test]
    async fn a_draft_save_without_a_location_is_an_error() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/messages.json"))
            .respond_with(ResponseTemplate::new(204))
            .mount(&server)
            .await;

        let draft = DraftContent {
            acting_sender_id: Some(314),
            ..DraftContent::default()
        };

        let error = client(&server)
            .messages()
            .create_draft(&draft)
            .await
            .unwrap_err();

        assert_eq!(error.code(), ErrorCode::Api);
    }

    #[tokio::test]
    async fn send_answers_the_entry_hey_delivered() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/messages.json"))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({
                "id": 2201, "topic_id": 880, "subject": "Lunch on Friday", "delayed": false
            })))
            .mount(&server)
            .await;

        let sent = client(&server)
            .messages()
            .send(&deliverable_message())
            .await
            .unwrap();

        assert_eq!(sent.id, Some(2201));
        assert_eq!(sent.topic_id, Some(880));
        assert_eq!(sent.subject.as_deref(), Some("Lunch on Friday"));
        assert_eq!(sent.delayed, Some(false));
        assert_eq!(sent.undo_action, None);
    }

    #[tokio::test]
    async fn send_draft_answers_an_undoable_delivery() {
        let server = MockServer::start().await;
        Mock::given(method("PUT"))
            .and(path("/messages/777.json"))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({
                "id": 777, "topic_id": 880, "subject": "From the support address", "delayed": true,
                "notice": "Message sent",
                "undo_action": "https://app.hey.com/topics/880/undo_send",
                "undo_timeout": 12
            })))
            .mount(&server)
            .await;

        let sent = client(&server)
            .messages()
            .send_draft(777, &deliverable_draft())
            .await
            .unwrap();

        assert_eq!(sent.id, Some(777));
        assert_eq!(sent.topic_id, Some(880));
        assert_eq!(sent.delayed, Some(true));
        assert_eq!(
            sent.undo_action.as_deref(),
            Some("https://app.hey.com/topics/880/undo_send")
        );
        assert_eq!(sent.undo_timeout, Some(12));
    }

    #[tokio::test]
    async fn send_answers_without_ids_from_a_hey_that_serves_none() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/messages.json"))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({})))
            .mount(&server)
            .await;

        let sent = client(&server)
            .messages()
            .send(&deliverable_message())
            .await
            .unwrap();

        assert_eq!(sent, SentMessage::default());
    }

    #[tokio::test]
    async fn send_reads_the_delay_from_the_undo_of_a_hey_that_serves_no_ids() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/messages.json"))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({
                "notice": "Message sent",
                "undo_action": "https://app.hey.com/topics/880/undo_send",
                "undo_timeout": 12
            })))
            .mount(&server)
            .await;

        let sent = client(&server)
            .messages()
            .send(&deliverable_message())
            .await
            .unwrap();

        assert_eq!(sent.id, None);
        assert_eq!(sent.topic_id, None);
        assert_eq!(sent.delayed, Some(true));
    }

    // The message has gone out by the time its answer is read, so an answer the SDK cannot
    // read must not turn into an error: a caller told the send failed would send it again.
    #[tokio::test]
    async fn a_delivered_message_is_not_an_error_over_an_unreadable_answer() {
        for answer in [
            ResponseTemplate::new(204),
            ResponseTemplate::new(200).set_body_string("<html>Message sent</html>"),
            ResponseTemplate::new(200).set_body_json(json!({ "id": "2201" })),
        ] {
            let server = MockServer::start().await;
            Mock::given(method("POST"))
                .and(path("/messages.json"))
                .respond_with(answer)
                .mount(&server)
                .await;

            let sent = client(&server)
                .messages()
                .send(&deliverable_message())
                .await
                .unwrap();

            assert_eq!(sent, SentMessage::default());
        }
    }

    fn deliverable_message() -> MessageContent {
        MessageContent {
            subject: "Lunch on Friday".to_string(),
            content: "Are you free at noon?".to_string(),
            to: vec!["someone@example.com".to_string()],
            acting_sender_id: Some(314),
            ..MessageContent::default()
        }
    }

    // A message sent and since trashed is redirected to where it was, and nothing is saved;
    // followed, the redirect read as a 200 and the save as done.
    #[tokio::test]
    async fn update_draft_takes_a_redirect_as_no_save() {
        for status in [302, 303] {
            let server = MockServer::start().await;
            Mock::given(method("PUT"))
                .and(path("/messages/777.json"))
                .respond_with(ResponseTemplate::new(status).insert_header("Location", "/topics/9"))
                .mount(&server)
                .await;
            Mock::given(method("GET"))
                .respond_with(ResponseTemplate::new(200).set_body_json(json!({})))
                .mount(&server)
                .await;

            let error = client(&server)
                .messages()
                .update_draft(777, &deliverable_draft())
                .await
                .unwrap_err();

            assert_eq!(error.code(), ErrorCode::Api);
            assert_eq!(error.http_status(), Some(status));
            assert!(error.to_string().contains("did not save"), "{error}");
            assert_eq!(server.received_requests().await.unwrap().len(), 1);
        }
    }

    #[tokio::test]
    async fn send_draft_takes_a_redirect_as_no_send() {
        // A message sent and since trashed goes back to where it was; a draft HEY kept unsent
        // goes to its editor. 307 and 308 ask for the write again, even to a post.
        // Only the editor or the thread with the draft expanded names the draft HEY kept.
        for (status, location, kept) in [
            (303, "/topics/9", None),
            (303, "/", None),
            (303, "/messages/777/edit", Some(777)),
            (303, "/topics/9?expanded_draft=777#__entry_777", Some(777)),
            (302, "https://app.hey.com/topics/9", None),
            (303, "/world/posts/new", None),
            (307, "/messages/777/edit", None),
            (307, "/world/posts/1a2b3c4d", None),
            (308, "/world/posts/1a2b3c4d", None),
        ] {
            let server = MockServer::start().await;
            Mock::given(method("PUT"))
                .and(path("/messages/777.json"))
                .respond_with(
                    ResponseTemplate::new(status)
                        .insert_header("Location", location)
                        .insert_header("X-Request-Id", "req-send"),
                )
                .mount(&server)
                .await;
            Mock::given(method("GET"))
                .respond_with(ResponseTemplate::new(200).set_body_json(json!({ "id": 777 })))
                .mount(&server)
                .await;

            let error = client(&server)
                .messages()
                .send_draft(777, &deliverable_draft())
                .await
                .unwrap_err();

            assert_eq!(error.code(), ErrorCode::Api, "{status} {location}");
            assert_eq!(error.http_status(), Some(status), "{status} {location}");
            assert!(!error.is_retryable(), "{status} {location}");
            assert_eq!(error.kept_draft_id(), kept, "{status} {location}");
            if matches!(status, 302 | 303) {
                assert!(error.to_string().contains("did not send"), "{error}");
                assert_eq!(error.request_id(), Some("req-send"), "{status} {location}");
            }
            assert_eq!(
                server.received_requests().await.unwrap().len(),
                1,
                "{status} {location}"
            );
        }
    }

    #[tokio::test]
    async fn send_draft_takes_hey_worlds_redirect_as_the_send() {
        for (status, location) in [
            (303, "/world/posts/1a2b3c4d?bypass_backlink=true"),
            (302, "https://app.hey.com/world/posts/1a2b3c4d"),
        ] {
            let server = MockServer::start().await;
            Mock::given(method("PUT"))
                .and(path("/messages/777.json"))
                .respond_with(ResponseTemplate::new(status).insert_header("Location", location))
                .mount(&server)
                .await;

            let sent = client(&server)
                .messages()
                .send_draft(777, &deliverable_draft())
                .await
                .unwrap();

            assert_eq!(sent, SentMessage::default(), "{status} {location}");
            assert_eq!(
                server.received_requests().await.unwrap().len(),
                1,
                "{status} {location}"
            );
        }
    }

    #[tokio::test]
    async fn send_and_reply_take_a_redirect_as_no_send() {
        // HEY enters a new message or a reply as a draft before it delivers it, and answers one
        // it keeps unsent with a redirect to the draft's editor or to the thread with the draft
        // expanded. 307 and 308 ask for the write again, even to a post.
        // The editor and the thread with the draft expanded name the draft HEY kept; nothing
        // else does.
        for (status, location, kept) in [
            (303, "/messages/77/edit", Some(77)),
            (303, "/topics/9?expanded_draft=77", Some(77)),
            (303, "/topics/9?expanded_draft=77#__entry_77", Some(77)),
            (302, "https://app.hey.com/messages/77/edit", Some(77)),
            (303, "/topics/9", None),
            (303, "/topics/9?expanded_draft=draft", None),
            (303, "/messages/0/edit", None),
            (303, "/world/posts/new", None),
            (307, "/messages/77/edit", None),
            (307, "/world/posts/1a2b3c4d", None),
            (308, "/world/posts/1a2b3c4d", None),
        ] {
            for reply in [false, true] {
                let server = MockServer::start().await;
                Mock::given(method("POST"))
                    .respond_with(
                        ResponseTemplate::new(status)
                            .insert_header("Location", location)
                            .insert_header("X-Request-Id", "req-send"),
                    )
                    .mount(&server)
                    .await;
                Mock::given(method("GET"))
                    .respond_with(ResponseTemplate::new(200).set_body_json(json!({ "id": 77 })))
                    .mount(&server)
                    .await;

                let client = client(&server);
                let error = if reply {
                    client
                        .entries()
                        .reply(
                            70,
                            &crate::services::entries::ReplyContent {
                                acting_sender_id: 314,
                                content: "Thanks".to_string(),
                                to: vec!["someone@example.com".to_string()],
                                ..Default::default()
                            },
                        )
                        .await
                        .unwrap_err()
                } else {
                    client
                        .messages()
                        .send(&MessageContent {
                            subject: "Hello".to_string(),
                            content: "Body".to_string(),
                            to: vec!["someone@example.com".to_string()],
                            acting_sender_id: Some(314),
                            ..MessageContent::default()
                        })
                        .await
                        .unwrap_err()
                };

                let case = format!("reply={reply} {status} {location}");
                assert_eq!(error.code(), ErrorCode::Api, "{case}");
                assert_eq!(error.http_status(), Some(status), "{case}");
                assert!(!error.is_retryable(), "{case}");
                assert_eq!(error.request_id(), Some("req-send"), "{case}");
                assert_eq!(error.kept_draft_id(), kept, "{case}");
                // A 307 or 308 is refused before it reaches the send, as for SendDraft.
                if matches!(status, 302 | 303) {
                    assert!(error.to_string().contains("did not send"), "{error}");
                }
                assert_eq!(server.received_requests().await.unwrap().len(), 1, "{case}");
            }
        }
    }

    #[tokio::test]
    async fn send_takes_hey_worlds_redirect_as_the_send_and_a_reply_does_not() {
        for (status, location) in [
            (303, "/world/posts/1a2b3c4d?bypass_backlink=true"),
            (302, "https://app.hey.com/world/posts/1a2b3c4d"),
        ] {
            let server = MockServer::start().await;
            Mock::given(method("POST"))
                .respond_with(ResponseTemplate::new(status).insert_header("Location", location))
                .mount(&server)
                .await;

            let sent = client(&server)
                .messages()
                .send(&MessageContent {
                    subject: "Hello".to_string(),
                    content: "Body".to_string(),
                    to: vec!["world@hey.com".to_string()],
                    acting_sender_id: Some(314),
                    ..MessageContent::default()
                })
                .await
                .unwrap();
            assert_eq!(sent, SentMessage::default(), "{status} {location}");

            // HEY's answer to a reply never names a HEY World post, so the same redirect is no send of it.
            let error = client(&server)
                .entries()
                .reply(
                    70,
                    &crate::services::entries::ReplyContent {
                        acting_sender_id: 314,
                        content: "Thanks".to_string(),
                        to: vec!["world@hey.com".to_string()],
                        ..Default::default()
                    },
                )
                .await
                .unwrap_err();
            assert_eq!(error.http_status(), Some(status), "{status} {location}");
            assert_eq!(
                server.received_requests().await.unwrap().len(),
                2,
                "{status} {location}"
            );
        }
    }

    #[tokio::test]
    async fn draft_saves_take_a_redirect_as_no_save() {
        // A save is a 204 and its Location; a redirect is none, even one whose Location ends in
        // a number the id reader would take.
        for location in [
            "/topics/9",
            "/messages/77",
            "/accounts/5/family_reactivations/new",
        ] {
            for reply in [false, true] {
                let server = MockServer::start().await;
                Mock::given(method("POST"))
                    .respond_with(
                        ResponseTemplate::new(303)
                            .insert_header("Location", location)
                            .insert_header("X-Request-Id", "req-save"),
                    )
                    .mount(&server)
                    .await;

                let client = client(&server);
                let result = if reply {
                    client
                        .entries()
                        .reply_draft(
                            70,
                            &crate::services::entries::ReplyContent {
                                acting_sender_id: 314,
                                ..Default::default()
                            },
                        )
                        .await
                } else {
                    client.messages().create_draft(&deliverable_draft()).await
                };

                let case = format!("reply={reply} {location}");
                let error = result.unwrap_err();
                assert_eq!(error.http_status(), Some(303), "{case}");
                assert_eq!(error.request_id(), Some("req-save"), "{case}");
                assert!(error.to_string().contains("save"), "{error}");
                assert_eq!(server.received_requests().await.unwrap().len(), 1, "{case}");
            }
        }
    }

    fn deliverable_draft() -> DraftContent {
        DraftContent {
            subject: "From the support address".to_string(),
            content: "Final body".to_string(),
            to: vec!["someone@example.com".to_string()],
            acting_sender_id: Some(314),
            ..DraftContent::default()
        }
    }

    fn client(server: &MockServer) -> Client {
        Client::builder(Config::default().with_base_url(server.uri()))
            .token_provider(StaticTokenProvider::new("t"))
            .max_retries(0)
            .build()
            .unwrap()
    }

    async fn sent_json(server: &MockServer) -> Value {
        let requests = server.received_requests().await.unwrap();
        assert_eq!(requests.len(), 1);
        serde_json::from_slice(&requests[0].body).unwrap()
    }
}
