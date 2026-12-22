use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use async_trait::async_trait;
use hey_sdk::cache::InMemoryCache;
use hey_sdk::services::{
    CalendarEventUpdate, DraftContent, MessageContent, OccurrenceId, OccurrenceScope, ReplyContent,
    UpdateOccurrenceParams,
};
use hey_sdk::services::{
    boxes, calendar_events, calendars, clearances, collections, contacts, entries, folders,
    journal, postings, search, stickies, time_tracks, topics, world,
};
use hey_sdk::{
    Client, Config, Date, Error, FreshnessMode, Page, RequestOptions, SensitiveString,
    TokenProvider, models,
};
use serde::Serialize;
use serde::de::DeserializeOwned;
use serde_json::Value;

use crate::fixtures::{
    Params, TestCase, bool_ptr_param, date_time_param, gated_int32_param, gated_int64_param,
    gated_string_param, int32_list_param, int32_param, int64_list_param, int64_param,
    non_empty_string_param, optional_string_list_param, string_list_param, string_param,
    string_ptr_param,
};

const CONFORMANCE_TOKEN: &str = "conformance-test-token";
const REFRESHED_TOKEN: &str = "conformance-refreshed-token";

/// What an operation answered, in a shape the assertions can read: the parsed model as
/// JSON, plus the pagination metadata a `Page` carries.
pub enum Outcome {
    Unit,
    Json(Value),
    Page {
        value: Value,
        next_page: Option<String>,
        total_count: Option<u64>,
        next_url_check: Option<Result<(), Error>>,
    },
}

impl Outcome {
    pub fn body(&self) -> Option<&Value> {
        match self {
            Outcome::Unit => None,
            Outcome::Json(value) => Some(value),
            Outcome::Page { value, .. } => Some(value),
        }
    }
}

/// Builds the client the case asks for and runs its operation, as many times as
/// `repeatOperation` says, and answers what the last run did. A case at the generated
/// layer goes on past a run that failed with a status HEY answered, since the Go runner's
/// generated client counts such a run as answered rather than failed and goes on the same
/// way; any other failure ends the case, as every failure does at the HEY layer there.
/// Beside the outcome it answers how many times the client asked for a refresh.
///
/// The case's `priorCalls` run first, in order, on the same client, each under its own
/// options; one that fails fails the case, which is the `Err` here.
///
/// `received` is the mock server's count of the requests it has received, which the
/// credentials read for `configOverrides.signingFailsAfter`.
pub async fn execute_case(
    case: &TestCase,
    base_url: &str,
    received: Arc<AtomicUsize>,
) -> Result<(Result<Outcome, Error>, usize), String> {
    let refreshes = Arc::new(AtomicUsize::new(0));
    let outcome = execute_runs(case, base_url, &refreshes, received).await?;
    Ok((outcome, refreshes.load(Ordering::SeqCst)))
}

async fn execute_runs(
    case: &TestCase,
    base_url: &str,
    refreshes: &Arc<AtomicUsize>,
    received: Arc<AtomicUsize>,
) -> Result<Result<Outcome, Error>, String> {
    let base = match client_for(case, base_url, refreshes, received).await {
        Ok(client) => client,
        Err(error) => return Ok(Err(error)),
    };
    for call in &case.prior_calls {
        let prior = case.prior(call);
        let outcome = match with_request_options(&base, &prior) {
            Ok(client) => execute(&client, &prior).await,
            Err(error) => Err(error),
        };
        if let Err(error) = outcome {
            return Err(format!("prior call {} failed: {error}", call.operation));
        }
    }
    // A caller's key the SDK refuses is the case's answer, before anything is sent.
    let client = match with_request_options(&base, case) {
        Ok(client) => client,
        Err(error) => return Ok(Err(error)),
    };
    Ok(execute_repeated(&client, case).await)
}

async fn execute_repeated(client: &Client, case: &TestCase) -> Result<Outcome, Error> {
    let mut outcome = Ok(Outcome::Unit);
    for _ in 0..case.runs() {
        outcome = execute(client, case).await;
        let answered = !case.is_hey_layer()
            && outcome
                .as_ref()
                .is_err_and(|error| error.http_status().is_some());
        if outcome.is_err() && !answered {
            break;
        }
    }
    outcome
}

/// The client scoped to the case's request options, so every operation it runs, and every
/// request each one makes, carries them. A caller's `idempotencyKey` goes on a client of
/// its own, which refuses a key no header can carry.
fn with_request_options(client: &Client, case: &TestCase) -> Result<Client, Error> {
    let requested = &case.request_options;
    let mut options = RequestOptions::new();
    if requested.no_cache {
        options = options.no_cache();
    }
    if requested.no_retry {
        options = options.no_retry();
    }
    match requested.freshness.as_deref() {
        None | Some("automatic") => {}
        Some("require") => options = options.freshness(FreshnessMode::Require),
        Some("omit") => options = options.freshness(FreshnessMode::Omit),
        Some(other) => {
            return Err(Error::usage(format!("unknown freshness mode {other:?}")));
        }
    }
    let client = client.with_request_options(options);
    match &requested.idempotency_key {
        Some(key) => client.with_idempotency_key(key),
        None => Ok(client),
    }
}

/// The client layer the case exercises. An account-scoped client checks the account
/// against the identity as it is derived, so that read is the case's first request and its
/// failure is the case's error.
async fn client_for(
    case: &TestCase,
    base_url: &str,
    refreshes: &Arc<AtomicUsize>,
    received: Arc<AtomicUsize>,
) -> Result<Client, Error> {
    let config = Config::default().with_base_url(base_url);
    let credentials = ConformanceCredentials {
        token: Mutex::new(CONFORMANCE_TOKEN.to_string()),
        refreshable: case.config_overrides.refreshable_credentials,
        refreshes: Arc::clone(refreshes),
        fails_after: case.config_overrides.signing_fails_after,
        received,
    };
    // `timeoutMs` is the client's own per-request timeout: `ClientBuilder::timeout`, which
    // bounds each request the shipped HTTP client sends, rather than
    // `ClientBuilder::operation_timeout`, which bounds a whole operation across its attempts.
    let timeout = case.config_overrides.timeout_ms.map(Duration::from_millis);
    let builder = |config: Config| {
        let builder = Client::builder(config).token_provider(credentials);
        match timeout {
            Some(timeout) => builder.timeout(timeout),
            None => builder,
        }
    };
    if case.is_hey_layer() {
        // The client's own retry settings are a ceiling over each operation's policy, and a
        // case that exercises the ceiling says where it sits; any other case runs with no
        // resends.
        let mut builder =
            builder(config).max_retries(case.config_overrides.max_retries.unwrap_or(0));
        if let Some(base_delay_ms) = case.config_overrides.base_delay_ms {
            builder = builder.base_delay(Duration::from_millis(base_delay_ms));
        }
        if case.config_overrides.cache_enabled {
            builder = builder.cache(InMemoryCache::new());
        }
        builder.build()
    } else if let Some(account_id) = case.config_overrides.account_id {
        let client = builder(config).max_retries(0).build()?;
        client.for_account(account_id).await
    } else {
        builder(config)
            .max_retries(3)
            .base_delay(Duration::from_secs(1))
            .max_delay(Duration::from_secs(30))
            .build()
    }
}

/// The token every request goes out with. A case that marks its credentials refreshable
/// has a 401 answered by swapping in the refreshed token; for any other case the refresh
/// fails and the 401 stands. Every refresh asked for is counted, whether or not it succeeds.
///
/// A case's `signingFailsAfter` makes the credentials fail every signing once the mock
/// server has received that many requests, with the retryable network error a transport
/// fails with: the count is of requests received, not of tokens asked for.
struct ConformanceCredentials {
    token: Mutex<String>,
    refreshable: bool,
    refreshes: Arc<AtomicUsize>,
    fails_after: Option<usize>,
    received: Arc<AtomicUsize>,
}

#[async_trait]
impl TokenProvider for ConformanceCredentials {
    async fn access_token(&self) -> Result<String, Error> {
        if let Some(limit) = self.fails_after
            && self.received.load(Ordering::SeqCst) >= limit
        {
            return Err(Error::network(std::io::Error::other(
                "conformance: signing failed",
            )));
        }
        let token = self.token.lock().unwrap().clone();
        Ok(token)
    }

    async fn refresh(&self) -> bool {
        self.refreshes.fetch_add(1, Ordering::SeqCst);
        if self.refreshable {
            REFRESHED_TOKEN.clone_into(&mut self.token.lock().unwrap());
            true
        } else {
            false
        }
    }
}

async fn execute(client: &Client, case: &TestCase) -> Result<Outcome, Error> {
    if case.is_hey_layer() {
        execute_hey_operation(client, case).await
    } else if case.config_overrides.account_id.is_some() {
        execute_account_scoped_operation(client, case).await
    } else {
        execute_operation(client, case).await
    }
}

async fn execute_operation(client: &Client, case: &TestCase) -> Result<Outcome, Error> {
    let path = &case.path_params;
    let query = &case.query_params;
    let body = &case.request_body;
    let follow = case.follows_next_page();

    match case.operation.as_str() {
        "GetIdentity" => json(client.identity().get().await?),
        "GetNavigation" => json(client.identity().get_navigation().await?),

        "ListBoxes" => page(client, client.boxes().list().await?, follow).await,
        "GetBox" => {
            let result = client
                .boxes()
                .get(int64_param(path, "boxId"), &boxes::GetBoxParams::default())
                .await?;
            page(client, result, follow).await
        }
        "GetBoxPostingChanges" => {
            let params = postings::GetBoxPostingChangesParams {
                v: non_empty_string_param(query, "v"),
                page: non_empty_string_param(query, "page"),
                per_page: None,
            };
            let result = client
                .postings()
                .get_box_changes(
                    int64_param(path, "boxId"),
                    &string_param(query, "since"),
                    &params,
                )
                .await?;
            page(client, result, follow).await
        }
        "GetImbox" => json(
            client
                .boxes()
                .get_imbox(&boxes::GetImboxParams::default())
                .await?,
        ),
        "GetFeedbox" => json(
            client
                .boxes()
                .get_feedbox(&boxes::GetFeedboxParams::default())
                .await?,
        ),
        "GetTrailbox" => json(
            client
                .boxes()
                .get_trailbox(&boxes::GetTrailboxParams::default())
                .await?,
        ),
        "GetAsidebox" => json(
            client
                .boxes()
                .get_asidebox(&boxes::GetAsideboxParams::default())
                .await?,
        ),
        "GetLaterbox" => json(
            client
                .boxes()
                .get_laterbox(&boxes::GetLaterboxParams::default())
                .await?,
        ),
        "GetBubblebox" => json(
            client
                .boxes()
                .get_bubblebox(&boxes::GetBubbleboxParams::default())
                .await?,
        ),

        "RenameTopic" => {
            client
                .topics()
                .rename(
                    int64_param(path, "topicId"),
                    &models::RenameTopicRequestContent {
                        topic: models::TopicNamePayload {
                            name: string_param(body, "name"),
                        },
                    },
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "GetTopic" => json(client.topics().get(int64_param(path, "topicId")).await?),
        "GetTopicNotificationBell" => json(
            client
                .topics()
                .get_notification_bell(int64_param(path, "topicId"))
                .await?,
        ),
        "EnableTopicNotificationBell" => {
            client
                .topics()
                .enable_notification_bell(int64_param(path, "topicId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "DisableTopicNotificationBell" => {
            client
                .topics()
                .disable_notification_bell(int64_param(path, "topicId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "GetTopicEntries" => {
            let result = client
                .topics()
                .get_entries(
                    int64_param(path, "topicId"),
                    &topics::GetTopicEntriesParams::default(),
                )
                .await?;
            page(client, result, follow).await
        }
        "GetTopicCommentAudience" => json(
            client
                .topics()
                .get_comment_audience(int64_param(path, "topicId"))
                .await?,
        ),
        "CreateTopicComment" => {
            let request = models::CreateTopicCommentRequestContent {
                comment: models::TopicCommentPayload {
                    content: string_param(body, "content"),
                },
            };
            json(
                client
                    .topics()
                    .create_comment(int64_param(path, "topicId"), &request)
                    .await?,
            )
        }
        "GetSentTopics" => {
            page(
                client,
                client
                    .topics()
                    .get_sent(&topics::GetSentTopicsParams::default())
                    .await?,
                follow,
            )
            .await
        }
        "GetScreenedOutTopics" => {
            page(
                client,
                client
                    .contacts()
                    .get_screened_out_topics(&contacts::GetScreenedOutTopicsParams::default())
                    .await?,
                follow,
            )
            .await
        }
        "GetSpamTopics" => {
            page(
                client,
                client
                    .topics()
                    .get_spam(&topics::GetSpamTopicsParams::default())
                    .await?,
                follow,
            )
            .await
        }
        "GetCatchall" => json(
            client
                .accounts()
                .get_catchall(int64_param(path, "accountId"))
                .await?,
        ),
        "ToggleCatchall" => json(
            client
                .accounts()
                .toggle_catchall(int64_param(path, "accountId"))
                .await?,
        ),
        "GetTopicNettings" => {
            let params = topics::GetTopicNettingsParams {
                after: string_ptr_param(query, "after"),
            };
            json(client.topics().get_nettings(&params).await?)
        }
        "GetTrashTopics" => {
            page(
                client,
                client
                    .topics()
                    .get_trash(&topics::GetTrashTopicsParams::default())
                    .await?,
                follow,
            )
            .await
        }
        "GetEverythingTopics" => {
            page(
                client,
                client
                    .topics()
                    .get_everything(&topics::GetEverythingTopicsParams::default())
                    .await?,
                follow,
            )
            .await
        }

        "GetMessage" => json(
            client
                .messages()
                .get(int64_param(path, "messageId"))
                .await?,
        ),
        "ListMessageAttachments" => json(
            client
                .messages()
                .list_attachments(int64_param(path, "messageId"))
                .await?,
        ),
        "GetMessageAttachment" => json(
            client
                .messages()
                .get_attachment(
                    int64_param(path, "messageId"),
                    int32_param(path, "attachment"),
                )
                .await?,
        ),
        "GetMessageAttachmentPage" => json(
            client
                .messages()
                .get_attachment_page(
                    int64_param(path, "messageId"),
                    int32_param(path, "attachment"),
                    int32_param(path, "page"),
                )
                .await?,
        ),
        "CreateMessage" => json(client.messages().create(&message_body(body)).await?),
        "UpdateMessage" => json(
            client
                .messages()
                .update(int64_param(path, "messageId"), &message_body(body))
                .await?,
        ),
        "DeleteMessage" => {
            client
                .messages()
                .delete(int64_param(path, "messageId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "DownloadMessageOriginal" => {
            client
                .messages()
                .download_original(int64_param(path, "messageId"), &mut tokio::io::sink())
                .await?;
            Ok(Outcome::Unit)
        }
        "GetMessageEdit" => json(
            client
                .messages()
                .get_edit(int64_param(path, "messageId"))
                .await?,
        ),
        "CreateDirectUpload" => {
            let request = models::CreateDirectUploadRequestContent {
                blob: models::DirectUploadBlob {
                    filename: string_param(body, "filename"),
                    byte_size: int64_param(body, "byte_size"),
                    checksum: string_param(body, "checksum"),
                    content_type: string_param(body, "content_type"),
                },
            };
            json(client.attachments().create_direct_upload(&request).await?)
        }
        "ListDrafts" => {
            page(
                client,
                client
                    .entries()
                    .list_drafts(&entries::ListDraftsParams::default())
                    .await?,
                follow,
            )
            .await
        }
        "DeleteDraft" => {
            client
                .entries()
                .delete_draft(int64_param(path, "entryId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "NewEntryReply" => json(
            client
                .entries()
                .new_reply(int64_param(path, "entryId"))
                .await?,
        ),
        "CreateReply" => {
            let request = models::CreateReplyRequestContent {
                acting_sender_id: int64_param(body, "acting_sender_id"),
                message: models::ReplyMessagePayload {
                    subject: Some(string_param(body, "subject")),
                    content: string_param(body, "content"),
                },
                entry: None,
            };
            json(
                client
                    .entries()
                    .create_reply(int64_param(path, "entryId"), &request)
                    .await?,
            )
        }

        "ListContacts" => {
            page(
                client,
                client
                    .contacts()
                    .list(&contacts::ListContactsParams::default())
                    .await?,
                follow,
            )
            .await
        }
        "GetContact" => {
            let params = contacts::GetContactParams {
                page: string_ptr_param(query, "page"),
            };
            page(
                client,
                client
                    .contacts()
                    .get(int64_param(path, "contactId"), &params)
                    .await?,
                follow,
            )
            .await
        }
        "ListAddressableContacts" => {
            let params = contacts::ListAddressableContactsParams {
                include_self: bool_ptr_param(query, "include_self"),
            };
            json(client.contacts().list_addressable(&params).await?)
        }

        "ListCalendars" => json(client.calendars().list().await?),
        "GetCalendarRecordings" => {
            let params = calendars::GetCalendarRecordingsParams {
                page: string_ptr_param(query, "page"),
            };
            let result = client
                .calendars()
                .get_recordings(
                    int64_param(path, "calendarId"),
                    &string_param(query, "starts_on"),
                    &string_param(query, "ends_on"),
                    &params,
                )
                .await?;
            page(client, result, follow).await
        }

        "CreateCalendarTodo" => {
            let request = models::CreateCalendarTodoRequestContent {
                calendar_todo: models::CalendarTodoPayload {
                    title: string_param(body, "title"),
                    // A bare day (format: date), which is what the typed-values case checks
                    // goes on the wire.
                    starts_at: non_empty_string_param(body, "starts_at")
                        .map(|day| Date::parse(&day))
                        .transpose()?,
                },
            };
            json(client.calendar_todos().create(&request).await?)
        }
        "CompleteCalendarTodo" => json(
            client
                .calendar_todos()
                .complete(int64_param(path, "todoId"))
                .await?,
        ),
        "UncompleteCalendarTodo" => json(
            client
                .calendar_todos()
                .uncomplete(int64_param(path, "todoId"))
                .await?,
        ),
        "DeleteCalendarTodo" => {
            client
                .calendar_todos()
                .delete(int64_param(path, "todoId"))
                .await?;
            Ok(Outcome::Unit)
        }

        "CompleteHabit" => json(
            client
                .habits()
                .complete(&string_param(path, "day"), int64_param(path, "habitId"))
                .await?,
        ),
        "UncompleteHabit" => json(
            client
                .habits()
                .uncomplete(&string_param(path, "day"), int64_param(path, "habitId"))
                .await?,
        ),

        "GetOngoingTimeTrack" => match client.time_tracks().get_ongoing().await? {
            Some(track) => json(track),
            None => Ok(Outcome::Unit),
        },
        "StartTimeTrack" => json(client.time_tracks().start().await?),
        "UpdateTimeTrack" => {
            let request = models::UpdateTimeTrackRequestContent {
                calendar_time_track: models::UpdateTimeTrackPayload {
                    notes: string_ptr_param(body, "notes"),
                    ..Default::default()
                },
            };
            json(
                client
                    .time_tracks()
                    .update(int64_param(path, "timeTrackId"), &request)
                    .await?,
            )
        }

        "ListJournalEntries" => {
            page(
                client,
                client
                    .journal()
                    .list_entries(&journal::ListJournalEntriesParams::default())
                    .await?,
                follow,
            )
            .await
        }
        "GetJournalEntry" => match client
            .journal()
            .get_entry(&string_param(path, "day"))
            .await?
        {
            Some(entry) => json(entry),
            None => Ok(Outcome::Unit),
        },
        "UpdateJournalEntry" => {
            let request = models::UpdateJournalEntryRequestContent {
                calendar_journal_entry: models::JournalEntryPayload {
                    content: string_param(body, "body"),
                },
            };
            json(
                client
                    .journal()
                    .update_entry(&string_param(path, "day"), &request)
                    .await?,
            )
        }

        "GetAdvancedSearchFilters" => json(client.search().get_advanced_filters().await?),
        "AdvancedSearch" => {
            let params = search::AdvancedSearchParams {
                q: non_empty_string_param(query, "q"),
                refine_from: non_empty_string_param(query, "refine[from]"),
                ..Default::default()
            };
            page(client, client.search().advanced(&params).await?, follow).await
        }

        "ListClips" => {
            page(
                client,
                client.clips().list(&Default::default()).await?,
                follow,
            )
            .await
        }
        "ListSnippets" => json(client.snippets().list().await?),
        "GetWorkflow" => json(
            client
                .workflows()
                .get(int64_param(path, "workflowId"))
                .await?,
        ),
        "CreateFolder" => json(
            client
                .folders()
                .create(&models::CreateFolderRequestContent {
                    folder: models::FolderParams {
                        name: string_param(body, "name"),
                    },
                })
                .await?,
        ),
        "CreateCollection" => json(
            client
                .collections()
                .create(&models::CreateCollectionRequestContent {
                    account_id: Some(int64_param(body, "account_id")).filter(|id| *id != 0),
                    collection: models::CollectionParams {
                        name: string_param(body, "name"),
                        summary: None,
                    },
                })
                .await?,
        ),
        "UpdateSnippet" => {
            // Through the convenience, so update-clears.json proves its "" reaches the wire.
            client
                .snippets()
                .update_snippet(
                    int64_param(path, "snippetId"),
                    string_ptr_param(body, "name").as_deref(),
                    string_ptr_param(body, "content").as_deref(),
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "ListWorldLists" => json(client.world().list_lists().await?),
        "GetWorldList" => {
            let params = world::GetWorldListParams {
                page: gated_string_param(query, "page"),
            };
            page(
                client,
                client
                    .world()
                    .get_list(&string_param(path, "listId"), &params)
                    .await?,
                follow,
            )
            .await
        }
        "GetWorldPost" => json(
            client
                .world()
                .get_post(&string_param(path, "postToken"))
                .await?,
        ),
        "GetWorldPostEdit" => json(
            client
                .world()
                .get_post_edit(&string_param(path, "postToken"))
                .await?,
        ),
        "UpdateWorldPost" => {
            client
                .world()
                .update_post(
                    &string_param(path, "postToken"),
                    &models::UpdateWorldPostRequestContent {
                        world_post: models::WorldPostParams {
                            subject: Some(string_param(body, "subject")),
                            content: string_ptr_param(body, "content"),
                        },
                    },
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "DeleteWorldPost" => {
            client
                .world()
                .delete_post(&string_param(path, "postToken"))
                .await?;
            Ok(Outcome::Unit)
        }
        "CreateWorldPostPin" => {
            client
                .world()
                .pin_post(&string_param(path, "postToken"))
                .await?;
            Ok(Outcome::Unit)
        }
        "DeleteWorldPostPin" => {
            client
                .world()
                .unpin_post(&string_param(path, "postToken"))
                .await?;
            Ok(Outcome::Unit)
        }
        "DeleteSnippet" => {
            client
                .snippets()
                .delete(int64_param(path, "snippetId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "DeleteTopicCollecting" => {
            client
                .collections()
                .delete_topic_collecting(
                    int64_param(path, "topicId"),
                    int64_param(query, "collection_id"),
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "DeleteClip" => {
            client.clips().delete(int64_param(path, "clipId")).await?;
            Ok(Outcome::Unit)
        }
        "CreateSnippet" => json(
            client
                .snippets()
                .create(&models::CreateSnippetRequestContent {
                    snippet: models::SnippetParams {
                        name: string_param(body, "name"),
                        content: string_param(body, "content"),
                    },
                })
                .await?,
        ),
        "CreateTopicCollecting" => {
            client
                .collections()
                .create_topic_collecting(
                    int64_param(path, "topicId"),
                    int64_param(query, "collection_id"),
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "CreateClip" => json(
            client
                .clips()
                .create(&models::CreateClipRequestContent {
                    clip: models::ClipParams {
                        entry_id: int64_param(body, "entry_id"),
                        content: string_param(body, "content"),
                    },
                })
                .await?,
        ),
        "CreateWorkflowStaging" => {
            client
                .workflows()
                .create_staging(
                    int64_param(path, "topicId"),
                    int64_param(path, "workflowId"),
                    &models::CreateWorkflowStagingRequestContent::default(),
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "UpdateWorkflow" => {
            let request = models::UpdateWorkflowRequestContent {
                workflow: models::WorkflowParams {
                    name: string_param(body, "name"),
                },
            };
            client
                .workflows()
                .update(int64_param(path, "workflowId"), &request)
                .await?;
            Ok(Outcome::Unit)
        }
        "UpdateWorkflowStage" => {
            let request = models::UpdateWorkflowStageRequestContent {
                workflow_stage: models::WorkflowStageParams {
                    name: string_param(body, "name"),
                },
            };
            client
                .workflows()
                .update_stage(
                    int64_param(path, "workflowId"),
                    int64_param(path, "stageId"),
                    &request,
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "CreateWorkflowStage" => json(
            client
                .workflows()
                .create_stage(
                    int64_param(path, "workflowId"),
                    &models::CreateWorkflowStageRequestContent::default(),
                )
                .await?,
        ),
        "DeleteWorkflowStaging" => {
            client
                .workflows()
                .delete_staging(
                    int64_param(path, "topicId"),
                    int64_param(path, "workflowId"),
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "MoveWorkflowStaging" => {
            let request = models::MoveWorkflowStagingRequestContent {
                workflow_staging: models::WorkflowStagingPayload {
                    workflow_stage_id: int64_param(body, "workflow_stage_id"),
                },
            };
            client
                .workflows()
                .move_staging(
                    int64_param(path, "topicId"),
                    int64_param(path, "workflowId"),
                    &request,
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "ListTimeTracks" => {
            page(
                client,
                client
                    .time_tracks()
                    .list(&time_tracks::ListTimeTracksParams::default())
                    .await?,
                follow,
            )
            .await
        }
        "ListTimeTrackCategories" => json(client.time_tracks().list_categories().await?),
        "GetTopicPublication" => json(
            client
                .publications()
                .get(int64_param(path, "topicId"))
                .await?,
        ),

        "MarkPostingsSeen" => {
            client.postings().mark_seen(&posting_ids_body(body)).await?;
            Ok(Outcome::Unit)
        }
        "MarkPostingsUnseen" => {
            client
                .postings()
                .mark_unseen(&posting_ids_body(body))
                .await?;
            Ok(Outcome::Unit)
        }
        "MovePostings" => {
            let request = models::MovePostingsRequestContent {
                posting_ids: int64_list_param(body, "posting_ids"),
                box_id: int64_param(body, "box_id"),
            };
            client.postings().move_postings(&request).await?;
            Ok(Outcome::Unit)
        }
        "TrashPostings" => {
            let request = models::TrashPostingsRequestContent {
                posting_ids: int64_list_param(body, "posting_ids"),
                remove_access: None,
            };
            client.postings().trash(&request).await?;
            Ok(Outcome::Unit)
        }
        "MutePostings" => {
            client.postings().mute(&posting_ids_body(body)).await?;
            Ok(Outcome::Unit)
        }
        "UnmutePostings" => {
            client
                .postings()
                .unmute(&string_param(query, "posting_ids"))
                .await?;
            Ok(Outcome::Unit)
        }
        "GetBundleUnseenPostings" => {
            let params = postings::GetBundleUnseenPostingsParams {
                page: string_ptr_param(query, "page"),
            };
            let result = client
                .postings()
                .get_bundle_unseen(int64_param(path, "postingId"), &params)
                .await?;
            page(client, result, follow).await
        }
        "MarkPostingsSpam" => {
            client.postings().mark_spam(&posting_ids_body(body)).await?;
            Ok(Outcome::Unit)
        }
        "AddPostingsToBoxGroup" => {
            let request = models::AddPostingsToBoxGroupRequestContent {
                posting_ids: int64_list_param(body, "posting_ids"),
                box_id: int64_param(body, "box_id"),
                box_group_id: int64_param(body, "box_group_id"),
            };
            client.postings().add_to_box_group(&request).await?;
            Ok(Outcome::Unit)
        }
        "RemovePostingsFromBoxGroup" => {
            client
                .postings()
                .remove_from_box_group(&string_param(query, "posting_ids"))
                .await?;
            Ok(Outcome::Unit)
        }
        "FilePostings" => {
            let request = models::FilePostingsRequestContent {
                posting_ids: int64_list_param(body, "posting_ids"),
                folder_id: int64_param(body, "folder_id"),
            };
            client.postings().file(&request).await?;
            Ok(Outcome::Unit)
        }
        "UnfilePostings" => {
            let params = postings::UnfilePostingsParams {
                folder_id: gated_int64_param(query, "folder_id"),
            };
            client
                .postings()
                .unfile(&string_param(query, "posting_ids"), &params)
                .await?;
            Ok(Outcome::Unit)
        }
        "CreateFolderForPostings" => {
            let request = models::CreateFolderForPostingsRequestContent {
                posting_ids: int64_list_param(body, "posting_ids"),
                folder: models::FolderPayload {
                    name: string_param(body, "name"),
                    status: None,
                },
            };
            client.postings().create_folder(&request).await?;
            Ok(Outcome::Unit)
        }
        "CancelPostingsBubbleUp" => {
            client
                .postings()
                .cancel_bubble_up(&string_param(query, "posting_ids"))
                .await?;
            Ok(Outcome::Unit)
        }
        "SchedulePostingsBubbleUp" => {
            let request = models::SchedulePostingsBubbleUpRequestContent {
                posting_ids: int64_list_param(body, "posting_ids"),
                slot: string_param(body, "slot"),
                date: non_empty_string_param(body, "date"),
            };
            client.postings().schedule_bubble_up(&request).await?;
            Ok(Outcome::Unit)
        }
        "BubbleUpPostingsNow" => {
            client
                .postings()
                .bubble_up_now(&posting_ids_body(body))
                .await?;
            Ok(Outcome::Unit)
        }

        "TrashTopic" => {
            let params = topics::TrashTopicParams {
                confirm_destroy: gated_string_param(query, "confirm_destroy"),
            };
            client
                .topics()
                .trash(int64_param(path, "topicId"), &params)
                .await?;
            Ok(Outcome::Unit)
        }
        "RestoreTopic" => {
            client
                .topics()
                .restore(int64_param(path, "topicId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "UndoTopicSend" => {
            client
                .topics()
                .undo_send(int64_param(path, "topicId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "MarkTopicHam" => {
            client
                .topics()
                .mark_ham(int64_param(path, "topicId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "EmptyTrash" => {
            client.topics().empty_trash().await?;
            Ok(Outcome::Unit)
        }
        "DeleteSpamTopic" => {
            client
                .topics()
                .delete_spam(int64_param(path, "topicId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "EmptySpam" => {
            client.topics().empty_spam().await?;
            Ok(Outcome::Unit)
        }
        "EraseScreenedOut" => {
            client.contacts().erase_screened_out().await?;
            Ok(Outcome::Unit)
        }
        "JoinSpamCorps" => {
            client.identity().join_spam_corps().await?;
            Ok(Outcome::Unit)
        }
        "GetCalendarDay" => json(
            client
                .calendar_periods()
                .get_day(&string_param(path, "day"))
                .await?,
        ),
        "GetCalendarWeek" => json(
            client
                .calendar_periods()
                .get_week(&string_param(path, "week"))
                .await?,
        ),
        "GetAccountBilling" => json(
            client
                .accounts()
                .get_billing(int64_param(path, "accountId"))
                .await?,
        ),
        "GetAccountInvoice" => json(
            client
                .accounts()
                .get_invoice(
                    int64_param(path, "accountId"),
                    int64_param(path, "invoiceId"),
                )
                .await?,
        ),
        "GetAccountFamily" => json(
            client
                .accounts()
                .get_family(int64_param(path, "accountId"))
                .await?,
        ),
        "GetStorefrontLocation" => json(
            client
                .identity()
                .get_storefront_location(int64_param(path, "userId"))
                .await?,
        ),
        "ListEntryIcalEvents" => {
            let params = calendar_events::ListEntryIcalEventsParams {
                recently_selected_calendar_id: query
                    .get("recently_selected_calendar_id")
                    .and_then(Value::as_i64),
                page: string_ptr_param(query, "page"),
            };
            let result = client
                .calendar_events()
                .list_for_entry(int64_param(path, "entryId"), &params)
                .await?;
            page(client, result, follow).await
        }
        "CreateContactNoteTyping" => {
            client
                .contacts()
                .create_note_typing(int64_param(path, "contactId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "SendEntryAgain" => {
            client
                .entries()
                .send_entry_again(int64_param(path, "entryId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "CreateAccountCancellation" => {
            client
                .accounts()
                .create_cancellation(int64_param(path, "accountId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "GetAccountPaidStatus" => json(
            client
                .accounts()
                .get_paid_status(int64_param(path, "accountId"))
                .await?,
        ),
        "ListAccountExports" => json(
            client
                .accounts()
                .list_exports(int64_param(path, "accountId"))
                .await?,
        ),
        "CreateAccountExport" => {
            let request = models::CreateAccountExportRequestContent {
                kind: string_param(body, "kind"),
            };
            json(
                client
                    .accounts()
                    .create_export(int64_param(path, "accountId"), &request)
                    .await?,
            )
        }
        "GetAccountExportDownload" => json(
            client
                .accounts()
                .get_export_download(
                    int64_param(path, "accountId"),
                    int64_param(path, "exportId"),
                )
                .await?,
        ),
        "GetAccountFamilyInvitation" => json(
            client
                .accounts()
                .get_family_invitation(int64_param(path, "accountId"))
                .await?,
        ),
        "CreateAccountFamilyInvitationAcceptance" => {
            let request = models::CreateAccountFamilyInvitationAcceptanceRequestContent {
                invitation_id: int64_param(body, "invitation_id"),
            };
            client
                .accounts()
                .create_family_invitation_acceptance(int64_param(path, "accountId"), &request)
                .await?;
            Ok(Outcome::Unit)
        }
        "GetClosedAccount" => json(
            client
                .accounts()
                .get_closed(int64_param(path, "accountId"))
                .await?,
        ),
        "CreateAccountDeletion" => {
            let request = models::CreateAccountDeletionRequestContent {
                confirmation_phrase: string_param(body, "confirmation_phrase"),
            };
            client
                .accounts()
                .create_deletion(int64_param(path, "accountId"), &request)
                .await?;
            Ok(Outcome::Unit)
        }
        "CreateDevice" => {
            let request = models::CreateDeviceRequestContent {
                device: models::CreateDevicePayload {
                    token: string_param(body, "token"),
                    platform: string_param(body, "platform"),
                    name: string_ptr_param(body, "name"),
                    silent: bool_ptr_param(body, "silent"),
                    app: string_ptr_param(body, "app"),
                },
            };
            json(client.devices().create(&request).await?)
        }
        "UpdateDevice" => {
            let request = models::UpdateDeviceRequestContent {
                device: models::UpdateDevicePayload {
                    token: string_ptr_param(body, "token"),
                    platform: string_ptr_param(body, "platform"),
                    name: string_ptr_param(body, "name"),
                    silent: bool_ptr_param(body, "silent"),
                    app: string_ptr_param(body, "app"),
                },
            };
            client
                .devices()
                .update(&string_param(path, "deviceId"), &request)
                .await?;
            Ok(Outcome::Unit)
        }
        "DestroyDevice" => {
            client
                .devices()
                .destroy(&string_param(path, "deviceId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "CreateSudoSession" => {
            let request = models::CreateSudoSessionRequestContent {
                password: string_param(body, "password").into(),
            };
            client.identity().create_sudo_session(&request).await?;
            Ok(Outcome::Unit)
        }
        "LeaveSpamCorps" => {
            client.identity().leave_spam_corps().await?;
            Ok(Outcome::Unit)
        }
        "MoveTopic" => {
            let request = models::MoveTopicRequestContent {
                box_id: int64_param(body, "box_id"),
            };
            client
                .topics()
                .move_topic(int64_param(path, "topicId"), &request)
                .await?;
            Ok(Outcome::Unit)
        }

        "MarkEntrySpam" => {
            client
                .entries()
                .mark_spam(int64_param(path, "entryId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "RestoreEntry" => {
            client
                .entries()
                .restore(int64_param(path, "entryId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "ReplyToCalendarEvent" => {
            client
                .calendar_events()
                .reply(
                    int64_param(path, "eventId"),
                    &models::ReplyToCalendarEventRequestContent {
                        calendar_event_outbound_reply: calendar_event_reply(body),
                    },
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "GetBoxGlance" => json(
            client
                .boxes()
                .get_glance(int64_param(path, "boxId"))
                .await?,
        ),
        "RecordBoxGlance" => {
            client
                .boxes()
                .record_glance(int64_param(path, "boxId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "CreateIcalFileUpload" => {
            client
                .calendars()
                .create_ical_file_upload(&models::CreateIcalFileUploadRequestContent {
                    calendar_ical_upload_file: ical_file_upload(body),
                })
                .await?;
            Ok(Outcome::Unit)
        }
        "ListAttendableContacts" => {
            let params = contacts::ListAttendableContactsParams {
                include_self: bool_ptr_param(query, "include_self"),
            };
            json(client.contacts().list_attendable(&params).await?)
        }
        "ListContactAttachments" => {
            let params = contacts::ListContactAttachmentsParams {
                page: string_ptr_param(query, "page"),
            };
            let result = client
                .contacts()
                .list_attachments(int64_param(path, "contactId"), &params)
                .await?;
            page(client, result, follow).await
        }
        "ListDomainAttachments" => {
            let params = contacts::ListDomainAttachmentsParams {
                page: string_ptr_param(query, "page"),
            };
            let result = client
                .contacts()
                .list_domain_attachments(int64_param(path, "domainId"), &params)
                .await?;
            page(client, result, follow).await
        }
        "ListContactEmailsFrom" => {
            let params = contacts::ListContactEmailsFromParams {
                page: string_ptr_param(query, "page"),
            };
            let result = client
                .contacts()
                .list_emails_from(int64_param(path, "contactId"), &params)
                .await?;
            page(client, result, follow).await
        }
        "ListContactEmailsTo" => {
            let params = contacts::ListContactEmailsToParams {
                page: string_ptr_param(query, "page"),
            };
            let result = client
                .contacts()
                .list_emails_to(int64_param(path, "contactId"), &params)
                .await?;
            page(client, result, follow).await
        }
        "ReplyToEntryIcalEvent" => {
            client
                .calendar_events()
                .reply_to_ical_event(
                    int64_param(path, "entryId"),
                    int64_param(path, "icalEventId"),
                    &models::ReplyToEntryIcalEventRequestContent {
                        calendar_event_outbound_reply: entry_ical_event_reply(body),
                    },
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "SyncEntryIcalEvent" => {
            let params = hey_sdk::services::calendar_events::SyncEntryIcalEventParams {
                calendar_id: query.get("calendar_id").and_then(Value::as_i64),
            };
            client
                .calendar_events()
                .sync_ical_event(
                    int64_param(path, "entryId"),
                    int64_param(path, "icalEventId"),
                    &params,
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "NewEntryForward" => json(
            client
                .entries()
                .new_forward(int64_param(path, "entryId"))
                .await?,
        ),

        "NewBulkReply" => json(
            client
                .bulk_replies()
                .new_bulk_reply(&string_param(query, "posting_ids"))
                .await?,
        ),
        "CreateBulkReply" => {
            let request = models::BulkReplyRequestContent {
                entry_ids: int64_list_param(body, "entry_ids"),
                message: models::BulkReplyMessagePayload {
                    content: string_param(body, "content"),
                },
            };
            json(client.bulk_replies().create(&request).await?)
        }

        "BundleContact" => {
            client
                .contacts()
                .bundle(int64_param(path, "contactId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "UnbundleContact" => {
            client
                .contacts()
                .unbundle(int64_param(path, "contactId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "UpdateContactClearance" => {
            let request = models::UpdateContactClearanceRequestContent {
                status: string_param(body, "status"),
            };
            client
                .contacts()
                .update_clearance(int64_param(path, "contactId"), &request)
                .await?;
            Ok(Outcome::Unit)
        }
        "GetClearances" => {
            page(
                client,
                client
                    .clearances()
                    .get(&clearances::GetClearancesParams::default())
                    .await?,
                follow,
            )
            .await
        }
        "UpdateClearance" => {
            let request = models::UpdateClearanceRequestContent {
                status: string_param(body, "status"),
                ..Default::default()
            };
            json(
                client
                    .clearances()
                    .update(int64_param(path, "clearanceId"), &request)
                    .await?,
            )
        }
        "BulkUpdateClearances" => {
            let request = models::BulkUpdateClearancesRequestContent {
                ids: string_param(body, "ids"),
                status: string_param(body, "status"),
                spam: None,
            };
            json(client.clearances().bulk_update(&request).await?)
        }
        "PuntClearances" => {
            client.clearances().punt().await?;
            Ok(Outcome::Unit)
        }
        "GetMyClearances" => {
            page(
                client,
                client
                    .clearances()
                    .get_my(&clearances::GetMyClearancesParams::default())
                    .await?,
                follow,
            )
            .await
        }
        "UpdateMyClearance" => {
            let request = models::UpdateMyClearanceRequestContent {
                status: string_param(body, "status"),
            };
            json(
                client
                    .clearances()
                    .update_my(int64_param(path, "clearanceId"), &request)
                    .await?,
            )
        }

        "CreateContact" => {
            let request = models::CreateContactRequestContent {
                acting_user_id: gated_int64_param(body, "acting_user_id"),
                contact: contact_payload(body),
            };
            json(client.contacts().create(&request).await?)
        }
        "UpdateContact" => {
            let request = models::ContactRequestContent {
                contact: contact_payload(body),
            };
            json(
                client
                    .contacts()
                    .update(int64_param(path, "contactId"), &request)
                    .await?,
            )
        }
        "HideContact" => {
            client
                .contacts()
                .hide(int64_param(path, "contactId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "RevealContact" => json(
            client
                .contacts()
                .reveal(int64_param(path, "contactId"))
                .await?,
        ),
        "UpdateContactAvatar" => {
            let request = models::ContactAvatarRequestContent {
                contact: models::ContactAvatarPayload {
                    uploaded_avatar: string_param(body, "uploaded_avatar"),
                },
            };
            json(
                client
                    .contacts()
                    .update_avatar(int64_param(path, "contactId"), &request)
                    .await?,
            )
        }
        "DeleteContactAvatar" => {
            client
                .contacts()
                .delete_avatar(int64_param(path, "contactId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "MergeContacts" => {
            let request = models::MergeContactsRequestContent {
                merging_contact_ids: int64_list_param(body, "merging_contact_ids"),
            };
            json(
                client
                    .contacts()
                    .merge(int64_param(path, "contactId"), &request)
                    .await?,
            )
        }
        "GetContactImport" => json(
            client
                .contacts()
                .get_import(int64_param(path, "importId"))
                .await?,
        ),
        "GetContactNote" => json(
            client
                .contacts()
                .get_note(int64_param(path, "contactId"))
                .await?,
        ),
        "UpdateContactNote" => {
            let request = models::ContactNoteRequestContent {
                contact: models::ContactNotePayload {
                    note: string_param(body, "note"),
                },
            };
            json(
                client
                    .contacts()
                    .update_note(int64_param(path, "contactId"), &request)
                    .await?,
            )
        }
        "DeleteContactNote" => {
            client
                .contacts()
                .delete_note(int64_param(path, "contactId"))
                .await?;
            Ok(Outcome::Unit)
        }

        "CreateBoxDesignation" => {
            let request = models::CreateBoxDesignationRequestContent {
                contact_id: int64_param(body, "contact_id"),
            };
            client
                .designations()
                .create(int64_param(path, "boxId"), &request)
                .await?;
            Ok(Outcome::Unit)
        }
        "DeleteBoxDesignation" => {
            client
                .designations()
                .delete(
                    int64_param(path, "boxId"),
                    int64_param(path, "designationId"),
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "ListBoxGroups" => json(
            client
                .boxes()
                .list_groups(int64_param(path, "boxId"))
                .await?,
        ),
        "GetBoxGroup" => {
            let params = boxes::GetBoxGroupParams::default();
            let result = client
                .boxes()
                .get_group(
                    int64_param(path, "boxId"),
                    int64_param(path, "groupId"),
                    &params,
                )
                .await?;
            page(client, result, follow).await
        }
        "CreateBoxGroup" => {
            let request = models::CreateBoxGroupRequestContent {
                posting_ids: int64_list_param(body, "posting_ids"),
            };
            json(
                client
                    .boxes()
                    .create_group(int64_param(path, "boxId"), &request)
                    .await?,
            )
        }
        "DeleteBoxGroup" => {
            client
                .boxes()
                .delete_group(int64_param(path, "boxId"), int64_param(path, "groupId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "MarkBoxSeen" => {
            client.boxes().mark_seen(int64_param(path, "boxId")).await?;
            Ok(Outcome::Unit)
        }

        "GetFolder" => {
            let params = folders::GetFolderParams::default();
            page(
                client,
                client
                    .folders()
                    .get(int64_param(path, "folderId"), &params)
                    .await?,
                follow,
            )
            .await
        }

        "ListCollections" => json(client.collections().list().await?),
        "GetCollection" => {
            let params = collections::GetCollectionParams {
                page: gated_string_param(query, "page"),
            };
            page(
                client,
                client
                    .collections()
                    .get(int64_param(path, "collectionId"), &params)
                    .await?,
                follow,
            )
            .await
        }
        "UpdateCollection" => {
            // Through the convenience, so update-clears.json proves its "" reaches the wire.
            let params = collections::UpdateCollectionParams {
                name: string_ptr_param(body, "name"),
                summary: string_ptr_param(body, "summary"),
            };
            client
                .collections()
                .update_collection(int64_param(path, "collectionId"), &params)
                .await?;
            Ok(Outcome::Unit)
        }

        "ListStickies" => {
            let params = stickies::ListStickiesParams {
                limit: gated_int32_param(query, "limit"),
            };
            json(client.stickies().list(&params).await?)
        }
        "CreateSticky" => json(client.stickies().create(&sticky_body(body)).await?),
        "UpdateSticky" => {
            // Through the convenience, so update-clears.json proves its "" reaches the wire.
            let size = non_empty_string_param(body, "size")
                .map(|size| size.parse::<stickies::StickySize>())
                .transpose()?;
            json(
                client
                    .stickies()
                    .update_sticky(
                        int64_param(path, "stickyId"),
                        string_ptr_param(body, "body").as_deref(),
                        size,
                    )
                    .await?,
            )
        }
        "DeleteCollection" => {
            client
                .collections()
                .delete(int64_param(path, "collectionId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "DeleteSticky" => {
            client
                .stickies()
                .delete(int64_param(path, "stickyId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "MoveSticky" => {
            let request = models::MoveStickyRequestContent {
                id: int64_param(body, "id"),
                position: int32_param(body, "position"),
            };
            client.stickies().move_sticky(&request).await?;
            Ok(Outcome::Unit)
        }

        "CreateTimeTrack" => {
            let request = models::TimeTrackRequestContent {
                starts_at: date_time_param(body, "starts_at"),
                ends_at: date_time_param(body, "ends_at"),
                category_title: non_empty_string_param(body, "category_title"),
                notes: non_empty_string_param(body, "notes"),
            };
            json(client.time_tracks().create(&request).await?)
        }
        "DeleteTimeTrack" => {
            client
                .time_tracks()
                .delete(int64_param(path, "timeTrackId"))
                .await?;
            Ok(Outcome::Unit)
        }

        "CreateHabit" => json(client.habits().create(&habit_body(body)).await?),
        "UpdateHabit" => json(
            client
                .habits()
                .update(int64_param(path, "habitId"), &habit_body(body))
                .await?,
        ),
        "DeleteHabit" => {
            client.habits().delete(int64_param(path, "habitId")).await?;
            Ok(Outcome::Unit)
        }
        "StopHabit" => {
            client.habits().stop(int64_param(path, "habitId")).await?;
            Ok(Outcome::Unit)
        }
        "ResumeHabit" => {
            client.habits().resume(int64_param(path, "habitId")).await?;
            Ok(Outcome::Unit)
        }

        "CreateToken" => json(
            client
                .oauth()
                .create_token(&models::CreateTokenRequestContent {
                    grant_type: string_param(body, "grant_type"),
                    client_id: string_param(body, "client_id"),
                    install_id: string_param(body, "install_id"),
                    code: string_ptr_param(body, "code").map(SensitiveString::new),
                    redirect_uri: string_ptr_param(body, "redirect_uri"),
                    code_verifier: string_ptr_param(body, "code_verifier")
                        .map(SensitiveString::new),
                    refresh_token: string_ptr_param(body, "refresh_token")
                        .map(SensitiveString::new),
                })
                .await?,
        ),
        "RevokeToken" => {
            client
                .oauth()
                .revoke_token(&models::RevokeTokenRequestContent {
                    client_id: string_param(body, "client_id"),
                    token: SensitiveString::new(string_param(body, "token")),
                })
                .await?;
            Ok(Outcome::Unit)
        }

        operation => Err(Error::usage(format!("unknown operation: {operation}"))),
    }
}

/// A HEY-layer operation, the hand-written conveniences the generated methods sit under.
async fn execute_hey_operation(client: &Client, case: &TestCase) -> Result<Outcome, Error> {
    let path = &case.path_params;
    let body = &case.request_body;

    match case.operation.as_str() {
        // Generated operations, sent through the client a HEY-layer case configures.
        "DeleteMessage"
        | "DownloadMessageOriginal"
        | "GetAccountInvoice"
        | "RenameTopic"
        | "GetCollection"
        | "CreateCalendarTodo"
        | "DeleteCollection"
        | "UpdateWorkflow"
        | "CreateSnippet"
        | "CreateTopicCollecting"
        | "CreateClip"
        | "CreateCollection"
        | "CreateFolder"
        | "UpdateSnippet"
        | "UpdateCollection"
        | "UpdateWorldPost"
        | "UpdateSticky"
        | "UpdateTimeTrack"
        | "UpdateDevice"
        | "DeleteSnippet"
        | "DeleteTopicCollecting"
        | "DeleteClip"
        // A write before a cached read (read-your-writes.json).
        | "CreateHabit" => execute_operation(client, case).await,
        // A null contact_id is the last used address, which only the convenience can send.
        "UpdateDefaultSender" => {
            client
                .identity()
                .set_default_sender(body.get("contact_id").and_then(Value::as_i64))
                .await?;
            Ok(Outcome::Unit)
        }
        // The restore convenience answers the thread; Go's answers nothing, so the cases read
        // only whether it went through.
        "RestoreEntry" => {
            client
                .entries()
                .restore_entry(int64_param(path, "entryId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "UndoSend" => json(serde_json::json!({
            "entry_id": client
                .topics()
                .undo_topic_send(int64_param(path, "topicId"))
                .await?,
        })),
        "ListBoxes" => {
            page(
                client,
                client.boxes().list().await?,
                case.follows_next_page(),
            )
            .await
        }
        // The form conveniences, each taking only its own success answer (form-success.json).
        "UndoBulkReplySend" => {
            client
                .bulk_replies()
                .undo(int64_param(path, "bulkReplyId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "UpdateTimeTrackCategory" => {
            client
                .time_tracks()
                .update_category(
                    int64_param(path, "categoryId"),
                    &string_param(body, "title"),
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "GetWorkflowStage" => json(
            client
                .workflows()
                .stage(
                    int64_param(path, "workflowId"),
                    int64_param(path, "stageId"),
                )
                .await?,
        ),
        "UpdateCalendarEvent" => {
            client
                .calendar_events()
                .update(int64_param(path, "eventId"), &calendar_event_update(body))
                .await?;
            Ok(Outcome::Unit)
        }
        "DeleteCalendarEvent" => {
            client
                .calendar_events()
                .delete(int64_param(path, "eventId"))
                .await?;
            Ok(Outcome::Unit)
        }
        "ReplyToCalendarEvent" => json(serde_json::json!({
            "event_deleted": client
                .calendar_events()
                .reply_to_calendar_event(int64_param(path, "eventId"), &calendar_event_reply(body))
                .await?,
        })),
        "CreateIcalFileUpload" => {
            let upload = ical_file_upload(body);
            client
                .calendars()
                .import_ical_file(&upload.ical_file, upload.destination_calendar_id)
                .await?;
            Ok(Outcome::Unit)
        }
        "ReplyToEntryIcalEvent" => {
            client
                .calendar_events()
                .reply_to_entry_ical_event(
                    int64_param(path, "entryId"),
                    int64_param(path, "icalEventId"),
                    &entry_ical_event_reply(body),
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "SyncEntryIcalEvent" => {
            client
                .calendar_events()
                .sync_entry_ical_event(
                    int64_param(path, "entryId"),
                    int64_param(path, "icalEventId"),
                    case.query_params.get("calendar_id").and_then(Value::as_i64),
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "DeleteCalendarEventOccurrence" => {
            let occurrence: OccurrenceId = string_param(path, "occurrenceId").parse()?;
            let scope: OccurrenceScope = string_param(body, "scope").parse()?;
            client
                .calendar_events()
                .delete_occurrence_scoped(&occurrence, scope)
                .await?;
            Ok(Outcome::Unit)
        }
        "UpdateCalendarEventOccurrence" => {
            let occurrence: OccurrenceId = string_param(path, "occurrenceId").parse()?;
            let scope: OccurrenceScope = string_param(body, "scope").parse()?;
            json(
                client
                    .calendar_events()
                    .update_occurrence(
                        &occurrence,
                        scope,
                        &UpdateOccurrenceParams {
                            start_time: Some(string_param(body, "start_time")),
                            ..UpdateOccurrenceParams::default()
                        },
                    )
                    .await?,
            )
        }
        "DeleteExtenzion" => {
            client
                .extenzions()
                .delete(
                    int64_param(path, "accountId"),
                    int64_param(path, "extenzionId"),
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "CreateReply" => json(
            client
                .entries()
                .reply(int64_param(path, "entryId"), &reply_content(body))
                .await?,
        ),
        "CreateReplyDraft" => {
            client
                .entries()
                .reply_draft(int64_param(path, "entryId"), &reply_content(body))
                .await?;
            Ok(Outcome::Unit)
        }
        "CreateDraft" => {
            client.messages().create_draft(&draft_content(body)).await?;
            Ok(Outcome::Unit)
        }
        "UpdateDraft" => {
            client
                .messages()
                .update_draft(int64_param(path, "entryId"), &draft_content(body))
                .await?;
            Ok(Outcome::Unit)
        }
        "SendDraft" => json(
            client
                .messages()
                .send_draft(int64_param(path, "entryId"), &draft_content(body))
                .await?,
        ),
        "SendMessage" => {
            let draft = draft_content(body);
            json(
                client
                    .messages()
                    .send(&MessageContent {
                        subject: draft.subject,
                        content: draft.content,
                        to: draft.to,
                        cc: draft.cc,
                        bcc: draft.bcc,
                        acting_sender_id: draft.acting_sender_id,
                        bubble_up_on: None,
                    })
                    .await?,
            )
        }
        "CreateContactImport" => {
            client
                .contacts()
                .create_import(
                    &string_param(body, "filename"),
                    string_param(body, "vcard").as_bytes(),
                )
                .await?;
            Ok(Outcome::Unit)
        }
        "ImportWorldSubscribers" => {
            client
                .world()
                .import_subscribers(
                    &string_param(body, "list_email_address"),
                    &string_param(body, "filename"),
                    string_param(body, "csv").as_bytes(),
                )
                .await?;
            Ok(Outcome::Unit)
        }
        operation => Err(Error::usage(format!("unknown operation: {operation}"))),
    }
}

async fn execute_account_scoped_operation(
    client: &Client,
    case: &TestCase,
) -> Result<Outcome, Error> {
    match case.operation.as_str() {
        "DeleteMessage" => execute_operation(client, case).await,
        "ListBoxes" => {
            page(
                client,
                client.boxes().list().await?,
                case.follows_next_page(),
            )
            .await
        }
        operation => Err(Error::usage(format!("unknown operation: {operation}"))),
    }
}

fn json(value: impl Serialize) -> Result<Outcome, Error> {
    Ok(Outcome::Json(serde_json::to_value(value)?))
}

/// A page's parsed body, its cursor and total count. The next page is only read when the
/// case asks what the SDK does with the `Link` header.
async fn page<T: Serialize + DeserializeOwned>(
    client: &Client,
    result: Page<T>,
    follow: bool,
) -> Result<Outcome, Error> {
    let next_page = result.next_page().map(str::to_string);
    let total_count = result.total_count();
    let next_url_check = if follow {
        Some(client.next_page(&result).await.map(|_| ()))
    } else {
        None
    };
    Ok(Outcome::Page {
        value: serde_json::to_value(result.value())?,
        next_page,
        total_count,
        next_url_check,
    })
}

fn message_body(body: &Params) -> models::CreateMessageRequestContent {
    models::CreateMessageRequestContent {
        acting_sender_id: int64_param(body, "acting_sender_id"),
        message: models::MessagePayload {
            subject: string_param(body, "subject"),
            content: string_param(body, "content"),
        },
        entry: None,
    }
}

fn posting_ids_body(body: &Params) -> models::MarkPostingsRequestContent {
    models::MarkPostingsRequestContent {
        posting_ids: int64_list_param(body, "posting_ids"),
    }
}

fn contact_payload(body: &Params) -> models::ContactPayload {
    models::ContactPayload {
        name: string_param(body, "name"),
        email_address: non_empty_string_param(body, "email_address").map(SensitiveString::new),
        alias_email_addresses: optional_string_list_param(body, "alias_email_addresses"),
    }
}

fn sticky_body(body: &Params) -> models::StickyRequestContent {
    models::StickyRequestContent {
        sticky: models::StickyPayload {
            body: string_ptr_param(body, "body"),
            size: non_empty_string_param(body, "size"),
        },
    }
}

fn habit_body(body: &Params) -> models::HabitRequestContent {
    models::HabitRequestContent {
        calendar_habit: models::HabitPayload {
            name: non_empty_string_param(body, "name"),
            icon: non_empty_string_param(body, "icon"),
            color: non_empty_string_param(body, "color"),
            days: int32_list_param(body, "days"),
        },
    }
}

fn calendar_event_update(body: &Params) -> CalendarEventUpdate {
    CalendarEventUpdate {
        title: string_ptr_param(body, "title"),
        starts_at: string_ptr_param(body, "starts_at"),
        ends_at: string_ptr_param(body, "ends_at"),
        all_day: bool_ptr_param(body, "all_day"),
        start_time: string_ptr_param(body, "start_time"),
        end_time: string_ptr_param(body, "end_time"),
    }
}

fn reply_content(body: &Params) -> ReplyContent {
    ReplyContent {
        acting_sender_id: int64_param(body, "acting_sender_id"),
        subject: string_param(body, "subject"),
        content: string_param(body, "content"),
        to: string_list_param(body, "to"),
        cc: string_list_param(body, "cc"),
        bcc: string_list_param(body, "bcc"),
        mark_done: bool_ptr_param(body, "mark_done").unwrap_or_default(),
        pop: bool_ptr_param(body, "pop").unwrap_or_default(),
        bubble_up_on: string_ptr_param(body, "bubble_up_on"),
    }
}

/// The draft a lifecycle case sends, acting sender included — the wire behavior the
/// HEY-layer draft cases exist to pin down. A case that names no sender leaves it to the
/// client to resolve.
fn draft_content(body: &Params) -> DraftContent {
    DraftContent {
        acting_sender_id: gated_int64_param(body, "acting_sender_id"),
        subject: string_param(body, "subject"),
        content: string_param(body, "content"),
        to: string_list_param(body, "to"),
        cc: string_list_param(body, "cc"),
        bcc: string_list_param(body, "bcc"),
        schedule: None,
        mark_done: body
            .get("mark_done")
            .and_then(Value::as_bool)
            .unwrap_or(false),
        pop: body.get("pop").and_then(Value::as_bool).unwrap_or(false),
        bubble_up_on: string_ptr_param(body, "bubble_up_on"),
    }
}

/// The reply a fixture sends under `calendar_event_outbound_reply`.
fn calendar_event_reply(body: &Params) -> models::CalendarEventReply {
    let reply = body
        .get("calendar_event_outbound_reply")
        .and_then(Value::as_object);
    let field = |key: &str| {
        reply
            .and_then(|reply| reply.get(key))
            .and_then(Value::as_str)
            .unwrap_or_default()
            .to_string()
    };
    models::CalendarEventReply {
        status: field("status"),
        sender_email_address: field("sender_email_address"),
    }
}

/// The reply to a message's calendar file a fixture sends under `calendar_event_outbound_reply`.
fn entry_ical_event_reply(body: &Params) -> models::EntryIcalEventReply {
    let reply = body
        .get("calendar_event_outbound_reply")
        .and_then(Value::as_object);
    let field = |key: &str| {
        reply
            .and_then(|reply| reply.get(key))
            .and_then(Value::as_str)
            .unwrap_or_default()
            .to_string()
    };
    models::EntryIcalEventReply {
        status: field("status"),
        sender_email_address: field("sender_email_address"),
        calendar_id: reply
            .and_then(|reply| reply.get("calendar_id"))
            .and_then(Value::as_i64),
    }
}

/// The calendar file a fixture imports under `calendar_ical_upload_file`.
fn ical_file_upload(body: &Params) -> models::IcalFileUpload {
    let upload = body
        .get("calendar_ical_upload_file")
        .and_then(Value::as_object);
    models::IcalFileUpload {
        ical_file: upload
            .and_then(|upload| upload.get("ical_file"))
            .and_then(Value::as_str)
            .unwrap_or_default()
            .to_string(),
        destination_calendar_id: upload
            .and_then(|upload| upload.get("destination_calendar_id"))
            .and_then(Value::as_i64)
            .unwrap_or_default(),
    }
}
