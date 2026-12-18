//! The service handles a [`crate::Client`] hands out, one per resource. Their methods are
//! generated from the model; the modules here add the hand-written conveniences on top and
//! re-export the generated service they extend.
//!
//! A hand-written method keeps its plain name where the generated service leaves it free.
//! Where the generated method already holds that name, the hand-written one takes the name
//! the model gives the operation it sends: `MarkPostingsSeen` is
//! [`postings::Postings::mark_postings_seen`], which takes the posting ids, alongside the
//! generated `mark_seen`, which takes the request body.
//!
//! A convenience that changes the shape of the call — different arguments, a different
//! result, or a refusal the generated method leaves to HEY — may take a descriptive name
//! instead, since the two are not the same call under one name.
//! [`time_tracks::TimeTracks::start_tracking`] answers a running track's 409 as a conflict
//! the caller can branch on; [`calendars::Calendars::toggle_selection`] answers the
//! selection rather than the payload holding it; [`messages::Messages::send`] takes a
//! message rather than a request body; [`identity::Identity::set_first_week_day`] and
//! [`identity::Identity::set_time_format`] take and answer the setting itself, and
//! [`identity::Identity::set_default_sender`] takes the sender, `None` being the last used
//! address, which the generated request type has no way to send.
//!
//! The parts of HEY with no JSON surface go out as browser forms, built with
//! [`crate::Client::form`]. The model describes none of those paths, so such a call says what
//! it means with [`write_info`]. Each convenience here declares the one answer it takes as
//! success — a 2xx document, or a redirect to its own destination — and anything else is an
//! API error carrying HEY's status and request id, not followed: HEY's account guards answer
//! a form write with a redirect to an account page before it runs (a `.json` write with a
//! 404 or a redirect), so a 302 or 303 alone confirms nothing. [`crate::Client::send_form`] is the raw form send, which hands back any
//! redirect for its caller to check.
//!
//! A convenience whose answer is not what HEY answered — a changes feed's 409 that comes
//! back as `full_sync_required`, a refusal reworded from the body it arrived in — marks its
//! send [`quiet`](crate::Operation::quiet) and runs the send and the conversion together
//! with `Client::as_operation`, under the operation's own info. The hooks then hear one
//! operation that ends the way the caller sees it, and the request hooks still hear what
//! HEY answered, as they do in Go. [`postings::Postings::changes`],
//! [`calendars::Calendars::recording_changes`],
//! [`time_tracks::TimeTracks::start_tracking`], [`topics::Topics::undo_topic_send`] and the
//! contact writes do this.

pub mod attachments;
pub mod boxes;
pub mod bulk_replies;
pub mod calendar_changes;
pub mod calendar_events;
pub mod calendar_periods;
pub mod calendar_todos;
pub mod calendars;
pub mod clearances;
pub mod clips;
pub mod collections;
pub mod contacts;
pub mod designations;
pub mod entries;
pub mod extenzions;
pub mod habits;
pub mod identity;
pub mod journal;
pub mod messages;
pub mod postings;
pub mod publications;
pub mod search;
pub mod snippets;
pub mod stickies;
pub mod time_tracks;
pub mod topics;
pub mod workflows;
pub mod world;

use std::borrow::Cow;

use crate::observability::OperationInfo;

pub use crate::generated::services::*;
pub use boxes::{BoxKind, BoxKinds};
pub use bulk_replies::undo_send_id;
pub use calendar_changes::{
    CalendarChanges, CalendarChangesCursor, DeletedCalendar, DeletedRecording, RecordingChanges,
};
pub use calendar_events::{
    CalendarEventUpdate, Countdown, CountdownUnit, CreateCalendarEventParams, EventContent,
    OccurrenceId, OccurrenceScope, Repeat, RepeatFrequency, RepeatUntil, UpdateCalendarEventParams,
    UpdateOccurrenceParams, calendar_event_replied, entry_ical_event_answered,
};
pub use calendar_todos::TodoChanges;
pub use calendars::{CalendarList, ListedCalendar, ical_file_imported};
pub use clearances::{ClearanceStatus, ScreenOptions};
pub use collections::{CreateCollectionParams, UpdateCollectionParams};
pub use contacts::{AddressableRecipient, ContactConflict, ContactParams};
pub use entries::ReplyContent;
pub use extenzions::{CreateExtenzionParams, Extenzion, UpdateExtenzionParams};
pub use habits::HabitParams;
pub use identity::TimeFormat;
pub use messages::{DeliverySchedule, DraftContent, MessageContent};
pub use postings::{BubbleUpSlot, PostingChanges, PostingChangesCursor};
pub use search::{SearchParams, SearchResults};
pub use stickies::{MAX_STICKIES_LIMIT, MAX_STICKY_POSITION, StickySize};
pub use topics::undone_entry_id;
pub use workflows::{WorkflowStageTopic, WorkflowStageView};
pub use world::WORLD_ADDRESS;

/// What a write to a path outside the model announces itself as. Build the request itself
/// with [`crate::Client::form`] and hand it one of these with
/// [`crate::Operation::info`]. [`crate::Client::send_form`] hands back whatever redirect HEY
/// answered, an account guard's included, so check its `Location` against the write's own
/// destination.
///
/// ```no_run
/// # use hey_sdk::services::write_info;
/// # use hey_sdk::http::Method;
/// # async fn rename(client: &hey_sdk::Client, workflow_id: i64) -> Result<(), hey_sdk::Error> {
/// let mut operation = client.form(Method::PATCH, &format!("/workflows/{workflow_id}"))?;
/// operation.info(write_info(
///     "Workflows",
///     "UpdateWorkflow",
///     "workflow",
///     Some(workflow_id),
/// ));
/// operation.form(&[("workflow[name]", "Launch")]);
/// let answered = client.send_form(operation).await?;
/// let expected = format!("/workflows/{workflow_id}");
/// // HEY's Location is often absolute (https://app.hey.com/workflows/8801), sometimes a bare
/// // path: resolve it against the account's origin and compare only the path.
/// let landed = answered
///     .location
///     .as_deref()
///     .and_then(|location| url::Url::parse("https://app.hey.com/").ok()?.join(location).ok());
/// let path = landed.as_ref().map(|url| url.path().trim_end_matches('/'));
/// if path != Some(expected.as_str()) {
///     return Err(hey_sdk::Error::api(answered.status.as_u16(), "the rename was not confirmed"));
/// }
/// # Ok(())
/// # }
/// ```
pub fn write_info(
    service: &'static str,
    operation: &'static str,
    resource_type: &'static str,
    resource_id: Option<i64>,
) -> OperationInfo {
    OperationInfo {
        service: Cow::Borrowed(service),
        operation: Cow::Borrowed(operation),
        resource_type: Cow::Borrowed(resource_type),
        is_mutation: true,
        resource_id,
    }
}
