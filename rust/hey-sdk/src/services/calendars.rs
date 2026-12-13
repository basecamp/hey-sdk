//! The calendars index as a live follower needs it, and the selection every period read is
//! scoped to.

use serde::{Deserialize, Serialize};

use crate::error::Error;
use crate::generated::routes;
use crate::generated::types::{Calendar, CreateIcalFileUploadRequestContent, IcalFileUpload};
use crate::services::calendar_events::calendar_write_redirected;
use crate::services::entries::{against_any_origin, location, segments};

pub use crate::generated::services::calendars::*;

/// A calendar as the index serves it, wrapped with what a live follower needs.
///
/// `recording_changes_url` is where the calendar's own recording changes feed starts; read
/// it with [`crate::services::CalendarChangesCursor::from_url`]. `signed_stream_name`
/// subscribes the calendar's stream over Action Cable — a frame arriving there means the
/// calendar changed, and the name is stable for the calendar's life. The calendar changes
/// feed's added bucket carries this same shape, so a calendar learned of either way arrives
/// subscribable.
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[non_exhaustive]
pub struct ListedCalendar {
    /// The calendar itself, as [`Calendars::list`] serves it.
    #[serde(default)]
    pub calendar: Calendar,
    /// Where the calendar's recording changes feed starts.
    #[serde(default)]
    pub recording_changes_url: Option<String>,
    /// The Action Cable stream that announces the calendar's changes.
    #[serde(default)]
    pub signed_stream_name: Option<String>,
}

/// The full calendars index: every calendar with its changes URL and signed stream name,
/// the calendar-level changes feed's own URL, and the calendars the reader has switched on.
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[non_exhaustive]
pub struct CalendarList {
    /// Every calendar the identity sees, each with what a live follower needs.
    #[serde(default)]
    pub calendars: Vec<ListedCalendar>,
    /// Where the calendar-level changes feed starts.
    #[serde(default)]
    pub calendar_changes_url: Option<String>,
    /// The calendars the reader has switched on, which every period read is scoped to.
    #[serde(default)]
    pub selected_calendar_ids: Vec<i64>,
}

impl Calendars<'_> {
    /// Lists the calendars with everything [`Calendars::list`] throws away: each calendar's
    /// recording changes URL and signed stream name, and the calendar changes URL. It is
    /// the same read, decoded into the fuller shape the wire already carries.
    pub async fn list_with_changes(&self) -> Result<CalendarList, Error> {
        let operation = self.client().operation(&routes::LIST_CALENDARS, &[]);
        self.client().send(operation).await
    }

    /// Switches a calendar in or out of the reader's selection and answers the ids the
    /// selection is left holding. Every
    /// [`CalendarPeriods`](crate::services::calendar_periods::CalendarPeriods) read is scoped
    /// to that selection, so this is how a client changes which calendars a day, week or
    /// year is drawn from.
    pub async fn toggle_selection(&self, calendar_id: i64) -> Result<Vec<i64>, Error> {
        Ok(self.toggle(calendar_id).await?.selected_calendar_ids)
    }
}

impl Calendars<'_> {
    /// Imports a calendar file into one of the person's own calendars, `calendar_id`:
    /// `signed_id` is the signed id of a direct upload of a `text/calendar` file. HEY imports it
    /// in the background, so the events arrive as the import makes them. A calendar that is not
    /// the person's, or one that mirrors a feed, is [`crate::ErrorCode::NotFound`]; a file that
    /// is empty or not `text/calendar` is [`crate::ErrorCode::Validation`].
    ///
    /// HEY answers an import with a redirect to the calendar's weeks, `/calendar/weeks`, which
    /// this takes as the answer rather than follow ([`ical_file_imported`]). Any other redirect
    /// is HEY importing nothing, an [`crate::ErrorCode::Api`] error whose `http_status` is the
    /// redirect's: one to the family reactivation page when the account's family organizer has
    /// to reactivate it.
    ///
    /// The generated [`Calendars::create_ical_file_upload`] follows no redirect, so every
    /// answer HEY gives it is an error carrying the 3xx, an import's included.
    pub async fn import_ical_file(&self, signed_id: &str, calendar_id: i64) -> Result<(), Error> {
        let mut operation = self
            .client()
            .operation(&routes::CREATE_ICAL_FILE_UPLOAD, &[]);
        operation.resource_id(calendar_id);
        operation.json(&CreateIcalFileUploadRequestContent {
            calendar_ical_upload_file: IcalFileUpload {
                ical_file: signed_id.to_string(),
                destination_calendar_id: calendar_id,
            },
        })?;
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
                    if location(&response).is_some_and(ical_file_imported) {
                        Ok(())
                    } else {
                        Err(calendar_write_redirected(
                            &response,
                            "imported",
                            "HEY answered with a redirect that is not the calendar, so nothing is known to be imported",
                        ))
                    }
                }),
            )
            .await
    }
}

/// Whether the redirect HEY answers a calendar file import with is the import, for a caller
/// holding that `Location`: the calendar's weeks, `/calendar/weeks`, is, and anything else is
/// no import.
pub fn ical_file_imported(location: &str) -> bool {
    against_any_origin(location)
        .is_some_and(|target| matches!(segments(&target).as_slice(), ["calendar", "weeks"]))
}
