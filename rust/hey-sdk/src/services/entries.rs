//! Replying to an entry, delivered or kept as a draft, and restoring one.

use url::Url;

use crate::client::Response;
use crate::error::Error;
use crate::generated::routes;
use crate::generated::types::{
    CreateReplyRequestContent, MessageEntryPayload, ReplyMessagePayload, SentMessage,
};
use crate::services::messages::{
    delivered_entry, drafted_entry, has_recipients, saved_draft, schedule_bubble_up,
    send_redirected, sent_message,
};

pub use crate::generated::services::entries::*;

/// A reply, as the reply prefill (`Entries::new_reply`) hands its parts over.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct ReplyContent {
    /// The identity the reply goes out as. HEY resolves a reply's sender from the thread
    /// — on a shared or alternate address that is not the account default — and hands it
    /// back as the prefill's sender; pass that id. Zero falls back to the client's
    /// default sender, which on such a thread is the wrong identity.
    pub acting_sender_id: i64,
    /// HEY derives no subject for a reply, so pass the prefill's "Re: …" — a draft saved
    /// without one reads "No subject". Empty leaves it off the wire.
    pub subject: String,
    /// The reply body alone: HEY appends the quoted original at delivery, so the
    /// prefill's quoted content must not be echoed back.
    pub content: String,
    /// The addresses the reply goes to.
    pub to: Vec<String>,
    /// The addresses copied on it.
    pub cc: Vec<String>,
    /// The addresses copied on it without the others seeing.
    pub bcc: Vec<String>,
    /// Once the reply is delivered, move the sender's own posting of the thread to the
    /// Imbox: HEY's "Send & Mark Done" for a thread in Reply Later or Set Aside.
    /// [`Entries::reply_draft`] does not send it.
    pub mark_done: bool,
    /// Once the reply is delivered, cancel the bubble up on the sender's own posting of
    /// the thread: HEY's "Send & Pop" for a bubbled-up thread. [`Entries::reply_draft`]
    /// does not send it.
    pub pop: bool,
    /// Bubble the thread up on this day unless someone replies by then: YYYY-MM-DD,
    /// "today" or "tomorrow". HEY's "Send & Bubble Up if no reply"; `None` asks nothing.
    /// [`Entries::reply_draft`] does not send it.
    pub bubble_up_on: Option<String>,
}

/// What Send it again ([`Entries::send_again`]) came to, as HEY answers it. Each is an
/// answer, not a failure: a person pressed a button and this is what the press did.
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
#[non_exhaustive]
pub enum SentAgain {
    /// Pressed now, or pressed before and still on its way: the message goes again (a
    /// `204`).
    Pressed,
    /// Refused: the person is not the message's writer, the note is not the newest
    /// `DeliveryError` answering it, the message or its thread is no longer held (thrown
    /// away, or in the Trash), the account may not send, or the message is not failed, as
    /// when it went on a try after the note was written (a `422`).
    Refused,
    /// No such message: the id is no entry the person may read, or no `DeliveryError`
    /// answering a message HEY mails (a `404`).
    NoSuchMessage,
}

impl Entries<'_> {
    /// Delivers a reply to an entry. HEY does not reply-all on the caller's behalf, and
    /// saves an unaddressed reply as a draft rather than delivering it, so the thread's
    /// recipients — the prefill's — are required.
    ///
    /// It answers what HEY said about the delivery, as `Messages::send` does. `topic_id`
    /// is the thread the reply landed on: the one replied to, or — for a reply that breaks
    /// out into a thread of its own on a Domains account — the new one.
    ///
    /// Any redirect sent nothing, and is an [`crate::ErrorCode::Api`] error whose
    /// `http_status` is the redirect's; the redirect is not followed. HEY enters a reply as a
    /// draft before it delivers it, and answers so for one it then keeps unsent (addressed to no
    /// one it could deliver to, the account at its sending limit, or a delivery it could not
    /// queue): that draft stays in Drafts, so replying again makes a second one.
    pub async fn reply(&self, entry_id: i64, reply: &ReplyContent) -> Result<SentMessage, Error> {
        if !has_recipients(&reply.to, &reply.cc, &reply.bcc) {
            return Err(Error::usage(
                "a reply needs at least one recipient (to, cc or bcc); HEY saves an unaddressed reply as a draft",
            ));
        }

        let body = CreateReplyRequestContent {
            acting_sender_id: self.sender_for(reply).await?,
            message: reply_payload(reply),
            entry: Some(MessageEntryPayload {
                mark_done: reply.mark_done.then(|| "true".to_string()),
                pop: reply.pop.then(|| "true".to_string()),
                ..schedule_bubble_up(
                    delivered_entry(&reply.to, &reply.cc, &reply.bcc),
                    reply.bubble_up_on.as_deref(),
                )
            }),
        };
        let mut operation = self.client().operation(&routes::CREATE_REPLY, &[&entry_id]);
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
                    if response.status.is_redirection() {
                        Err(entry_write_redirected(
                            &response,
                            entry_id,
                            false,
                            "sent",
                            &send_redirected("the reply"),
                        ))
                    } else {
                        Ok(sent_message(&response))
                    }
                }),
            )
            .await
    }

    /// Saves a reply as a draft instead of delivering it, and answers the draft's entry
    /// id. Unlike [`Entries::reply`] it needs no recipients; whatever it carries is kept
    /// for the send.
    ///
    /// HEY answers a saved draft with a 204 and its `Location`. A redirect is no save it can
    /// name, and is an [`crate::ErrorCode::Api`] error whose `http_status` is the redirect's;
    /// it is not followed.
    pub async fn reply_draft(&self, entry_id: i64, reply: &ReplyContent) -> Result<i64, Error> {
        let body = CreateReplyRequestContent {
            acting_sender_id: self.sender_for(reply).await?,
            message: reply_payload(reply),
            entry: Some(drafted_entry(&reply.to, &reply.cc, &reply.bcc)),
        };
        let mut operation = self.client().operation(&routes::CREATE_REPLY, &[&entry_id]);
        operation.json(&body)?;
        saved_draft(
            self.client(),
            operation,
            entry_id,
            "HEY did not save the reply draft: it answered with a redirect, not the draft's Location",
        )
        .await
    }

    /// Restores an entry: active again if it was ever sent or received, a draft otherwise,
    /// whatever status it is in. Only the entry's status changes, never its topic's: a
    /// draft that was its topic's only entry is restored with `Topics::restore`, which
    /// brings back the topic and the draft together.
    ///
    /// HEY first sends on an entry Undo Send still holds, as before every entry status
    /// change, so this calls no send back ([`crate::services::topics::Topics::undo_topic_send`]
    /// does), and a restored draft keeps its schedule. It is never sent twice. HEY sends only
    /// a draft, though: a held message `Messages::delete` trashed is not sent, its pending
    /// send is dropped, and it comes back an unsent draft.
    ///
    /// HEY answers a restore with a redirect to the entry's thread, `/topics/{id}`, which
    /// this takes as the answer rather than follow, and answers the thread
    /// ([`restored_topic_id`]). Any other redirect is HEY restoring nothing, an
    /// [`crate::ErrorCode::Api`] error whose `http_status` is the redirect's: one to the
    /// draft's editor when it could not hand a held message to delivery (the message is
    /// still held), one to the family reactivation page when the account's family organizer
    /// has to reactivate it.
    ///
    /// The generated [`Entries::restore`] follows no redirect, so every answer HEY gives it
    /// is an error carrying the 3xx, a restore's included.
    pub async fn restore_entry(&self, entry_id: i64) -> Result<i64, Error> {
        let mut operation = self
            .client()
            .operation(&routes::RESTORE_ENTRY, &[&entry_id]);
        operation.resource_id(entry_id);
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
                    match location(&response).and_then(restored_topic_id) {
                        Some(topic_id) => Ok(topic_id),
                        None => Err(entry_write_redirected(
                            &response,
                            entry_id,
                            true,
                            "restored",
                            "HEY answered with a redirect that is not the entry's thread, so nothing is known to be restored",
                        )),
                    }
                }),
            )
            .await
    }

    /// Send it again on a message HEY gave up delivering: sends the message the
    /// `DeliveryError` note `delivery_error_id` answers again, by its writer, under the same
    /// `Message-ID` and `Date`. The id is the note's, the `DeliveryError` entry HEY wrote when
    /// it gave up, never the message's own.
    ///
    /// HEY's `204`, `422` and `404` are each the [`SentAgain`] they mean rather than an
    /// error, as a person pressed a button and this is what the press did; any other success
    /// is [`SentAgain::Pressed`], and any other failure is the error the SDK's other calls
    /// answer.
    ///
    /// It is sent once, never resent on a timeout or a `5xx`, as the generated
    /// [`Entries::send_entry_again`] is: HEY takes a second press while the first is on its
    /// way as the same press, but one that arrives after the message went out again and
    /// failed meets a newer note and is refused, which would tell the person something that
    /// did not happen.
    pub async fn send_again(&self, delivery_error_id: i64) -> Result<SentAgain, Error> {
        let mut operation = self
            .client()
            .operation(&routes::SEND_ENTRY_AGAIN, &[&delivery_error_id]);
        operation.resource_id(delivery_error_id);
        // The refusals are answers the caller gets, so the request goes quiet inside an
        // operation that ends with what the caller is handed, as the hooks should hear it.
        operation.quiet();
        let info = operation.info.clone();
        self.client()
            .as_operation(
                &info,
                Box::pin(async {
                    match self.client().send_unit(operation).await {
                        Ok(()) => Ok(SentAgain::Pressed),
                        Err(error) if error.http_status() == Some(422) => Ok(SentAgain::Refused),
                        Err(error) if error.http_status() == Some(404) => {
                            Ok(SentAgain::NoSuchMessage)
                        }
                        Err(error) => Err(error),
                    }
                }),
            )
            .await
    }

    async fn sender_for(&self, reply: &ReplyContent) -> Result<i64, Error> {
        if reply.acting_sender_id == 0 {
            self.client().default_sender_id().await
        } else {
            Ok(reply.acting_sender_id)
        }
    }
}

/// The thread a restore's redirect names, for a caller holding that `Location`:
/// `/topics/{id}`, the thread alone, is a restore, and anything else is not. A thread with a
/// draft expanded in it (`?expanded_draft=`) is where HEY sends a draft it could not send.
pub fn restored_topic_id(location: &str) -> Option<i64> {
    let target = against_any_origin(location)?;
    if target
        .query_pairs()
        .any(|(name, _)| name == "expanded_draft")
    {
        return None;
    }
    match segments(&target).as_slice() {
        ["topics", id] => id.parse().ok().filter(|id| *id > 0),
        _ => None,
    }
}

/// The `Location` of a redirect HEY answered with; none for any other answer.
pub(crate) fn location(response: &Response) -> Option<&str> {
    if response.status.is_redirection() {
        response.header("location")
    } else {
        None
    }
}

/// The error for a redirect HEY answered an entry write with in place of making it.
/// `flushes` says the write first sends what Undo Send holds, so a redirect to the draft's
/// editor is that send failing; `done` says in the past tense what the write would have
/// done, and `otherwise` is the message for a redirect with no reading. The redirect's own
/// status is the error's, and the `Location` is not quoted.
pub(crate) fn entry_write_redirected(
    response: &Response,
    entry_id: i64,
    flushes: bool,
    done: &str,
    otherwise: &str,
) -> Error {
    let target = location(response).and_then(against_any_origin);
    let parts = target.as_ref().map(segments).unwrap_or_default();
    let entry = entry_id.to_string();
    let message = match parts.as_slice() {
        ["messages", id, "edit"] if flushes && *id == entry => format!(
            "HEY could not send the message Undo Send holds for entry {entry_id}, so nothing was {done}; the message is still held"
        ),
        ["accounts", _, "family_reactivations", "new"] => format!(
            "the account is inactive until its family organizer reactivates it, so nothing was {done}"
        ),
        _ => otherwise.to_string(),
    };
    let mut error = Error::api(response.status.as_u16(), message);
    if done == "sent" && matches!(response.status.as_u16(), 302 | 303) {
        // The draft's editor or its thread with the draft expanded (haystack's
        // `EntryResponses`), which are the Locations an undo send answers with; the thread
        // alone, where HEY sends a message sent and since trashed, names no draft.
        error = error.with_kept_draft_id(
            location(response)
                .and_then(crate::services::topics::undone_entry_id)
                .and_then(std::num::NonZeroI64::new),
        );
    }
    // The write's own key goes with it, as on any other failure of a keyed create.
    response.keyed(match response.header("x-request-id") {
        Some(request_id) => error.with_request_id(request_id),
        None => error,
    })
}

/// Whether `response` is the redirect HEY answers a message it has just published to HEY World
/// with: a 302 or 303 to the post, `/world/posts/{token}`. A 307 or 308 asks for the write again
/// somewhere else, so it is no answer.
pub(crate) fn redirects_to_world_post(response: &Response) -> bool {
    matches!(response.status.as_u16(), 302 | 303)
        && location(response)
            .and_then(against_any_origin)
            .is_some_and(|target| {
                matches!(segments(&target).as_slice(), ["world", "posts", token] if is_post_token(token))
            })
}

/// A HEY World post's token: lowercase hex (`SecureRandom.hex`), so `/world/posts/new`, the
/// composer, is no post. Its length is not pinned, so a longer token still reads as the send.
fn is_post_token(token: &str) -> bool {
    !token.is_empty()
        && token
            .bytes()
            .all(|b| b.is_ascii_digit() || (b'a'..=b'f').contains(&b))
}

/// A `Location`, often a path rather than a whole URL, read against a base that stands for
/// wherever it came from: only its path and query are looked at.
pub(crate) fn against_any_origin(location: &str) -> Option<Url> {
    Url::parse("https://hey.invalid/").ok()?.join(location).ok()
}

pub(crate) fn segments(target: &Url) -> Vec<&str> {
    target.path().trim_matches('/').split('/').collect()
}

fn reply_payload(reply: &ReplyContent) -> ReplyMessagePayload {
    let subject = if reply.subject.is_empty() {
        None
    } else {
        Some(reply.subject.clone())
    };
    ReplyMessagePayload {
        subject,
        content: reply.content.clone(),
    }
}

// Wire tests on the shipped HTTP client; without the `reqwest` feature there is none.
#[cfg(all(test, feature = "reqwest"))]
mod tests {
    use serde_json::{Value, json};
    use wiremock::matchers::{method, path};
    use wiremock::{Mock, MockServer, ResponseTemplate};

    use super::*;
    use crate::auth::StaticTokenProvider;
    use crate::client::Client;
    use crate::config::Config;
    use crate::error::ErrorCode;

    #[tokio::test]
    async fn reply_sends_the_chosen_acting_sender_untouched() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/entries/456/replies.json"))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({ "notice": "sent" })))
            .mount(&server)
            .await;

        client(&server)
            .entries()
            .reply(456, &prefilled_reply())
            .await
            .unwrap();

        let body = sent_json(&server).await;
        assert_eq!(body["acting_sender_id"], 314);
        assert_eq!(
            body["message"],
            json!({ "subject": "Re: From the support address", "content": "Reply text" })
        );
        assert_eq!(
            body["entry"],
            json!({ "addressed": { "directly": ["someone@example.com"] } })
        );
    }

    #[tokio::test]
    async fn reply_asks_hey_to_bubble_the_thread_up_if_no_reply() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/entries/456/replies.json"))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({ "notice": "sent" })))
            .mount(&server)
            .await;
        let reply = ReplyContent {
            bubble_up_on: Some("2026-12-20".to_string()),
            ..prefilled_reply()
        };

        client(&server).entries().reply(456, &reply).await.unwrap();

        let body = sent_json(&server).await;
        assert_eq!(
            body["entry"],
            json!({
                "addressed": { "directly": ["someone@example.com"] },
                "scheduled_bubble_up": "true",
                "scheduled_bubble_up_on": "2026-12-20"
            })
        );
    }

    #[tokio::test]
    async fn reply_asks_hey_to_mark_the_thread_done_and_pop_it() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/entries/456/replies.json"))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({ "notice": "sent" })))
            .mount(&server)
            .await;
        let reply = ReplyContent {
            mark_done: true,
            pop: true,
            ..prefilled_reply()
        };

        client(&server).entries().reply(456, &reply).await.unwrap();

        let body = sent_json(&server).await;
        assert_eq!(
            body["entry"],
            json!({
                "addressed": { "directly": ["someone@example.com"] },
                "mark_done": "true",
                "pop": "true"
            })
        );
    }

    #[tokio::test]
    async fn reply_refuses_a_reply_addressed_to_nobody() {
        let server = MockServer::start().await;
        let reply = ReplyContent {
            to: Vec::new(),
            ..prefilled_reply()
        };

        let error = client(&server)
            .entries()
            .reply(456, &reply)
            .await
            .unwrap_err();

        assert_eq!(error.code(), ErrorCode::Usage);
        assert!(server.received_requests().await.unwrap().is_empty());
    }

    #[tokio::test]
    async fn reply_draft_saves_it_drafted_and_answers_the_entry_id() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/entries/456/replies.json"))
            .respond_with(
                ResponseTemplate::new(204)
                    .insert_header("Location", "https://app.hey.com/messages/777"),
            )
            .mount(&server)
            .await;
        let reply = ReplyContent {
            to: Vec::new(),
            content: "Draft text".to_string(),
            ..prefilled_reply()
        };

        let entry_id = client(&server)
            .entries()
            .reply_draft(456, &reply)
            .await
            .unwrap();

        assert_eq!(entry_id, 777);
        let body = sent_json(&server).await;
        assert_eq!(body["acting_sender_id"], 314);
        assert_eq!(body["message"]["subject"], "Re: From the support address");
        assert_eq!(
            body["entry"],
            json!({
                "addressed": { "directly": [], "copied": [], "blindcopied": [] },
                "status": "drafted"
            })
        );
    }

    #[tokio::test]
    async fn a_reply_without_a_subject_leaves_it_off_the_wire() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/entries/456/replies.json"))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({ "notice": "sent" })))
            .mount(&server)
            .await;
        let reply = ReplyContent {
            subject: String::new(),
            ..prefilled_reply()
        };

        client(&server).entries().reply(456, &reply).await.unwrap();

        let body = sent_json(&server).await;
        assert_eq!(body["message"], json!({ "content": "Reply text" }));
    }

    #[tokio::test]
    async fn reply_answers_the_thread_it_landed_on() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/entries/456/replies.json"))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({
                "id": 2202, "topic_id": 881, "subject": "Re: From the support address", "delayed": false
            })))
            .mount(&server)
            .await;

        let sent = client(&server)
            .entries()
            .reply(456, &prefilled_reply())
            .await
            .unwrap();

        assert_eq!(sent.id, Some(2202));
        assert_eq!(sent.topic_id, Some(881));
        assert_eq!(
            sent.subject.as_deref(),
            Some("Re: From the support address")
        );
        assert_eq!(sent.delayed, Some(false));
    }

    #[tokio::test]
    async fn reply_answers_without_ids_from_a_hey_that_serves_none() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/entries/456/replies.json"))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({})))
            .mount(&server)
            .await;

        let sent = client(&server)
            .entries()
            .reply(456, &prefilled_reply())
            .await
            .unwrap();

        assert_eq!(sent, SentMessage::default());
    }

    async fn redirecting(server: &MockServer, verb: &str, at: &str, status: u16, location: &str) {
        Mock::given(method(verb))
            .and(path(at.to_string()))
            .respond_with(ResponseTemplate::new(status).insert_header("Location", location))
            .mount(server)
            .await;
        // A followed redirect would land here and read as a success.
        Mock::given(method("GET"))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({})))
            .mount(server)
            .await;
    }

    // Capturing redirects is not taking the redirect of a route that follows none: a token
    // route's 302 stays its error however the caller asked.
    #[tokio::test]
    async fn a_captured_redirect_on_a_token_route_is_still_its_error() {
        let server = MockServer::start().await;
        redirecting(&server, "DELETE", "/oauth/tokens.json", 302, "/topics/9").await;
        let client = client(&server);
        let mut operation = client.operation(&crate::routes::REVOKE_TOKEN, &[]);
        operation.capture_redirects();

        let error = client.execute(operation).await.unwrap_err();

        assert_eq!(error.http_status(), Some(302));
        assert_eq!(server.received_requests().await.unwrap().len(), 1);
    }

    #[tokio::test]
    async fn restore_entry_answers_the_thread_it_redirects_to() {
        for status in [302, 303] {
            let server = MockServer::start().await;
            redirecting(
                &server,
                "PUT",
                "/entries/77/status/active.json",
                status,
                "/topics/9",
            )
            .await;

            let topic_id = client(&server).entries().restore_entry(77).await.unwrap();

            assert_eq!(topic_id, 9);
            assert_eq!(server.received_requests().await.unwrap().len(), 1);
        }
    }

    #[tokio::test]
    async fn restore_entry_tells_a_redirect_that_restored_nothing() {
        for (location, says) in [
            (
                "/messages/77/edit",
                "could not send the message Undo Send holds",
            ),
            ("/topics/9?expanded_draft=77", "not the entry's thread"),
            ("/accounts/5/family_reactivations/new", "family organizer"),
            ("/somewhere/else", "not the entry's thread"),
        ] {
            let server = MockServer::start().await;
            redirecting(
                &server,
                "PUT",
                "/entries/77/status/active.json",
                302,
                location,
            )
            .await;

            let error = client(&server)
                .entries()
                .restore_entry(77)
                .await
                .unwrap_err();

            assert_eq!(error.code(), ErrorCode::Api, "{location}");
            assert_eq!(error.http_status(), Some(302), "{location}");
            assert!(error.to_string().contains(says), "{location}: {error}");
            assert!(!error.to_string().contains(location), "{location}: {error}");
            assert_eq!(
                server.received_requests().await.unwrap().len(),
                1,
                "{location}"
            );
        }
    }

    #[tokio::test]
    async fn restore_entry_neither_follows_nor_resends_a_307() {
        let server = MockServer::start().await;
        redirecting(
            &server,
            "PUT",
            "/entries/77/status/active.json",
            307,
            "/topics/9",
        )
        .await;

        let error = client(&server)
            .entries()
            .restore_entry(77)
            .await
            .unwrap_err();

        assert_eq!(error.http_status(), Some(307));
        assert_eq!(server.received_requests().await.unwrap().len(), 1);
    }

    #[tokio::test]
    async fn mark_spam_takes_a_redirect_as_no_mark() {
        let server = MockServer::start().await;
        redirecting(
            &server,
            "PUT",
            "/entries/77/status/spam.json",
            302,
            "/messages/77/edit",
        )
        .await;

        let error = client(&server).entries().mark_spam(77).await.unwrap_err();

        assert_eq!(error.http_status(), Some(302));
        assert_eq!(server.received_requests().await.unwrap().len(), 1);
    }

    #[tokio::test]
    async fn spam_restore_and_ham_are_not_resent_after_a_failure() {
        let server = MockServer::start().await;
        Mock::given(method("PUT"))
            .respond_with(ResponseTemplate::new(503))
            .mount(&server)
            .await;
        let client = Client::builder(Config::default().with_base_url(server.uri()))
            .token_provider(StaticTokenProvider::new("t"))
            .max_retries(3)
            .build()
            .unwrap();

        client.entries().mark_spam(77).await.unwrap_err();
        client.entries().restore_entry(77).await.unwrap_err();
        client.topics().mark_ham(9).await.unwrap_err();

        assert_eq!(server.received_requests().await.unwrap().len(), 3);
    }

    #[test]
    fn restored_topic_id_reads_the_thread_alone() {
        for (location, want) in [
            ("/topics/9", 9),
            ("https://app.hey.com/topics/9", 9),
            ("/topics/9/", 9),
            ("/topics/9?notice=Restored", 9),
        ] {
            assert_eq!(restored_topic_id(location), Some(want), "{location}");
        }
        for location in [
            "",
            "/topics",
            "/topics/0",
            "/topics/-1",
            "/topics/abc",
            "/topics/9/entries",
            "/topics/9?expanded_draft=77",
            "/messages/77/edit",
            "/accounts/5/family_reactivations/new",
        ] {
            assert_eq!(restored_topic_id(location), None, "{location}");
        }
    }

    #[tokio::test]
    async fn send_again_posts_to_the_give_up_notes_redelivery_and_a_204_is_pressed() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/entries/600/redelivery.json"))
            .respond_with(ResponseTemplate::new(204))
            .mount(&server)
            .await;

        let sent_again = client(&server).entries().send_again(600).await.unwrap();

        assert_eq!(sent_again, SentAgain::Pressed);
        let requests = server.received_requests().await.unwrap();
        assert_eq!(requests.len(), 1);
        assert_eq!(requests[0].url.path(), "/entries/600/redelivery.json");
    }

    #[tokio::test]
    async fn send_again_answers_a_422_as_refused_and_a_404_as_no_such_message() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/entries/600/redelivery.json"))
            .respond_with(ResponseTemplate::new(422))
            .mount(&server)
            .await;
        Mock::given(method("POST"))
            .and(path("/entries/601/redelivery.json"))
            .respond_with(
                ResponseTemplate::new(404)
                    .set_body_json(json!({ "status": 404, "error": "Not Found" })),
            )
            .mount(&server)
            .await;
        let client = client(&server);

        assert_eq!(
            client.entries().send_again(600).await.unwrap(),
            SentAgain::Refused
        );
        assert_eq!(
            client.entries().send_again(601).await.unwrap(),
            SentAgain::NoSuchMessage
        );
    }

    #[tokio::test]
    async fn send_again_is_sent_once_and_any_other_failure_is_the_error() {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/entries/600/redelivery.json"))
            .respond_with(ResponseTemplate::new(503))
            .mount(&server)
            .await;
        let client = Client::builder(Config::default().with_base_url(server.uri()))
            .token_provider(StaticTokenProvider::new("t"))
            .max_retries(3)
            .max_delay(std::time::Duration::from_millis(1))
            .build()
            .unwrap();

        let error = client.entries().send_again(600).await.unwrap_err();

        assert_eq!(error.http_status(), Some(503));
        assert_eq!(error.code(), ErrorCode::Api);
        assert_eq!(
            server.received_requests().await.unwrap().len(),
            1,
            "a press that may have gone through is not pressed again"
        );
    }

    fn prefilled_reply() -> ReplyContent {
        ReplyContent {
            acting_sender_id: 314,
            subject: "Re: From the support address".to_string(),
            content: "Reply text".to_string(),
            to: vec!["someone@example.com".to_string()],
            ..ReplyContent::default()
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
