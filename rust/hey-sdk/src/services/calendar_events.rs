//! Writing calendar events, and reaching one day of a repeating one. HEY's calendar writes
//! are Rails form posts rather than JSON, so everything here is form-encoded under
//! `calendar_event[...]`.
//!
//! [`CalendarEvents::create`], [`CalendarEvents::update_event`] and
//! [`CalendarEvents::update_occurrence`] post to the `.json` path, so a current server
//! answers the written recording while one without the JSON branch redirects and only the
//! id comes back. Listing events is [`crate::services::calendars::Calendars`]' job.

use std::fmt;
use std::str::FromStr;
use std::time::Duration;

use crate::client::Response;
use crate::error::Error;
use crate::form_success::FormSuccess;
use crate::generated::routes;
use crate::generated::types::{
    CalendarEventReply, EntryIcalEventReply, Recording, ReplyToCalendarEventRequestContent,
    ReplyToEntryIcalEventRequestContent,
};
use crate::http::Method;
use crate::observability::OperationInfo;
use crate::services::entries::{against_any_origin, location, segments};
use crate::services::write_info;
use crate::types::Date;

pub use crate::generated::services::calendar_events::*;

const ATTENDEES: &str = "calendar_event[attendance_email_addresses][]";
const ALL_DAY_REMINDERS: &str = "all_day_reminder_durations[]";
const TIMED_REMINDERS: &str = "timed_reminder_durations[]";

/// An event's content, which is a replacement rather than a patch.
///
/// HEY reads these four out of the submitted parameters and then defaults every one of them
/// to nothing, so a write that says nothing about a field clears it. There is no way to send
/// a subset: the fields left empty here are the fields the event loses. An update therefore
/// has to read the event first and pass back whatever it means to keep — including through
/// [`CalendarEvents::update_occurrence`], which takes the same parameters.
///
/// The title is not in here, and that is not an oversight: HEY leaves the summary alone when
/// it is not submitted, so it stays a partial field like the rest of a partial write.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct EventContent {
    /// HEY's `calendar_event[description]` — Trix rich text, so HTML going in.
    ///
    /// It does not round-trip. HEY serves the notes back as plain text and omits the key
    /// entirely when they are blank, so echoing a read back flattens the markup rather than
    /// preserving it. Keeping formatted notes through an update means holding the HTML the
    /// caller sent, not the text HEY answered.
    pub notes: String,
    /// A plain string. HEY truncates it at 3900 characters rather than refusing it.
    pub location: String,
    /// Validated as a URL and capped at 2500 characters, so a malformed one is a 422 rather
    /// than a silent drop.
    ///
    /// It is not the `join_link` on a read. HEY derives that by scanning the notes, the
    /// location and this for a known meeting service, and it is response-only — there is
    /// nothing to submit it with.
    pub link: Option<String>,
    /// The email attached to the event, HEY's `calendar_event[entry_id]`. A read serves the
    /// attachment back as `attached_entry`, so a caller keeping one passes that entry's id.
    pub entry_id: Option<i64>,
}

/// A countdown's unit, written as the number of seconds HEY's own form submits and the only
/// form it reads.
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq)]
#[non_exhaustive]
pub enum CountdownUnit {
    /// A day: 86,400 seconds.
    #[default]
    Days = 86_400,
    /// A week: 604,800 seconds.
    Weeks = 604_800,
    /// A month as HEY averages one: 2,629,746 seconds.
    Months = 2_629_746,
}

/// The countdown HEY runs up to an event.
///
/// Like [`EventContent`] it is resend-or-lose-it: HEY reads the pair on every editable write
/// and a missing value deletes the countdown, so a zero `value` means the event has none
/// once the write lands. A countdown is a child recording of its own rather than a field on
/// the event, so it is not on the event's JSON and cannot be read back from one. 1 through 30
/// is what the web app offers.
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq)]
pub struct Countdown {
    /// How many units. Zero is no countdown.
    pub value: u32,
    /// What the value counts in.
    pub unit: CountdownUnit,
}

/// How often an event repeats. HEY has no day-of-week parameter, so
/// [`RepeatFrequency::EveryWeekday`] — a hardcoded Monday to Friday — is the only weekday
/// set that can be expressed.
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq)]
#[non_exhaustive]
pub enum RepeatFrequency {
    /// Every day.
    EveryDay,
    /// Monday to Friday.
    EveryWeekday,
    /// The same day every week.
    EveryWeek,
    /// The same day every other week.
    EveryOtherWeek,
    /// The same date every month.
    EveryDayOfMonth,
    /// The same date every year.
    EveryYear,
    /// Keeps whatever schedule the event already has instead of naming a new one. It is how
    /// a write says the recurrence is none of its business.
    #[default]
    Custom,
}

/// When a recurrence stops.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum RepeatUntil {
    /// The event never stops repeating.
    Forever,
    /// It stops after [`Repeat::until_date`].
    Date,
    /// It stops after [`Repeat::count`] occurrences.
    Count,
}

/// An event's recurrence.
///
/// `Repeat::default()` is [`RepeatFrequency::Custom`] with no end, which says "keep the
/// schedule the event already has". On an occurrence update that makes
/// `Some(Repeat::default())` and `None` mean the same thing — leave the series' schedule
/// alone — since [`CalendarEvents::update_occurrence`] sends `Custom` for a `None` one
/// anyway. Everywhere else the two differ: a `None` writes no recurrence field at all.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Repeat {
    /// How often the event repeats.
    pub frequency: RepeatFrequency,
    /// When it stops. `None` says nothing about an end.
    pub until: Option<RepeatUntil>,
    /// Read only when `until` is [`RepeatUntil::Date`].
    pub until_date: Option<Date>,
    /// Read only when `until` is [`RepeatUntil::Count`].
    pub count: Option<u32>,
}

/// A new calendar event.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct CreateCalendarEventParams {
    /// The calendar the event is filed on.
    pub calendar_id: i64,
    /// The event's title, HEY's summary.
    pub title: String,
    /// `YYYY-MM-DD`.
    pub starts_at: String,
    /// `YYYY-MM-DD`. Defaults to `starts_at`.
    pub ends_at: String,
    /// Whether the event takes the whole day rather than a clock time.
    pub all_day: bool,
    /// `HH:MM`, required unless the event is all-day.
    pub start_time: String,
    /// `HH:MM`, required unless the event is all-day.
    pub end_time: String,
    /// The IANA names of the zones the clock times are written in — `Europe/Zagreb`,
    /// `America/New_York`. Leave them empty and the times are read in UTC, which is the zone
    /// HEY parses an API request in. HEY keeps a zone per end, as its own form offers, so an
    /// event can start in one and finish in another.
    pub start_time_zone: String,
    /// The zone the end is written in, read as `start_time_zone` is.
    pub end_time_zone: String,
    /// One zone for both ends.
    ///
    /// Deprecated: use `start_time_zone` and `end_time_zone`. It stands in for whichever of
    /// them is empty, so a caller that only ever wanted one zone keeps working.
    pub time_zone: String,
    /// How long before the event each reminder goes out. HEY takes several in one write and
    /// de-duplicates them, and accepts any duration rather than only the presets the web app
    /// offers. Only the list matching the event's all-day flag is read, and an empty list is
    /// an event with no reminders.
    pub reminders: Vec<Duration>,
    /// The notes, location, link and attached entry. Nothing exists to lose on a create, so
    /// the default is simply an event with none of them.
    pub content: EventContent,
    /// The guest list. Submitting one makes the caller the organizer and sends invitations.
    pub attendees: Option<Vec<String>>,
    /// Circles the event. HEY reads it only when it is submitted, so `None` is "not circled"
    /// on a create.
    pub highlighted: Option<bool>,
    /// Counts down to the event. The default creates none.
    pub countdown: Countdown,
    /// Makes the event recurring. `None` is a one-off.
    pub repeat: Option<Repeat>,
}

/// A revision of a calendar event. The optional fields are a partial update: only the ones
/// named are sent, and the rest are left as they are.
///
/// The rest are not, and the reason is on HEY's side. It reads the zones, the content
/// fields, the reminders and the countdown out of the submitted parameters on every write
/// and defaults each of them to nothing, so an update saying nothing about one clears it. A
/// caller keeping any of them has to read the event and send them back.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct UpdateCalendarEventParams {
    /// Moves the event to another calendar, which is how the web app's calendar select
    /// relocates one.
    ///
    /// It has to be a calendar the identity can file on — one it owns or shares, and not a
    /// subscription. The personal calendar is the one that catches you out: it is in the
    /// list the identity serves, and filing on it answers 404 all the same.
    pub calendar_id: Option<i64>,
    /// A new title.
    pub title: Option<String>,
    /// `YYYY-MM-DD`.
    pub starts_at: Option<String>,
    /// `YYYY-MM-DD`.
    pub ends_at: Option<String>,
    /// Makes the event all-day, or timed.
    pub all_day: Option<bool>,
    /// `HH:MM`. Clock times belong to a timed event, so an all-day revision leaves them off
    /// however they are set here.
    pub start_time: Option<String>,
    /// `HH:MM`.
    pub end_time: Option<String>,
    /// The zones the clock times are written in, as on a create. Empty strings say the times
    /// are UTC and clear the zones the event was saved with; `None` leaves them out of the
    /// request, which HEY also reads as clearing them.
    pub start_time_zone: Option<String>,
    /// The zone the end is written in, read as `start_time_zone` is.
    pub end_time_zone: Option<String>,
    /// One zone for both ends.
    ///
    /// Deprecated: use `start_time_zone` and `end_time_zone`. It stands in for whichever of
    /// them is `None`.
    pub time_zone: Option<String>,
    /// Resend-or-lose-it, like the zones: HEY reads the list on every write and unschedules
    /// everything when it is empty, so an update that leaves it out removes the reminders the
    /// event had.
    pub reminders: Vec<Duration>,
    /// The notes, location, link and attached entry, and a replacement rather than a patch —
    /// every field left empty is cleared on the event. Read [`EventContent`] before using it.
    pub content: EventContent,
    /// Replaces the guest list. `None` leaves it alone; an empty list removes every guest.
    pub attendees: Option<Vec<String>>,
    /// Circles or uncircles the event, HEY's "Circle event". `None` leaves it as it is.
    pub highlighted: Option<bool>,
    /// Resend-or-lose-it too: a zero value deletes the event's countdown, because that is
    /// what HEY does with a write that names no countdown value.
    pub countdown: Countdown,
    /// Changes the recurrence. `None` leaves it untouched on a whole-event update — but not
    /// on an occurrence update; see [`UpdateOccurrenceParams`].
    pub repeat: Option<Repeat>,
}

/// A revision of one day of a repeating event. They are a whole-event update's parameters,
/// read the same way but for `repeat`.
///
/// A `None` repeat leaves a whole event's recurrence alone. Here it would end it: HEY reads
/// an occurrence update that names no frequency as "stop repeating", drops the series'
/// schedule and cancels every other occurrence. So [`CalendarEvents::update_occurrence`]
/// sends [`RepeatFrequency::Custom`] for a `None` one, which keeps the schedule the series
/// already has — the recurrence is not usually the business of an update to one day of it.
/// Naming a repeat means changing the series' schedule on purpose.
pub type UpdateOccurrenceParams = UpdateCalendarEventParams;

/// A partial revision of an event: only the fields named are sent, and HEY leaves the
/// rest as they are.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct CalendarEventUpdate {
    /// A new title.
    pub title: Option<String>,
    /// `YYYY-MM-DD`.
    pub starts_at: Option<String>,
    /// `YYYY-MM-DD`.
    pub ends_at: Option<String>,
    /// Makes the event all-day, or timed.
    pub all_day: Option<bool>,
    /// `HH:MM`. Clock times belong to a timed event, so an all-day revision leaves them
    /// off however they are set here.
    pub start_time: Option<String>,
    /// `HH:MM`.
    pub end_time: Option<String>,
}

/// One day of a repeating event.
///
/// A repeating event's days are served as virtual occurrences: they carry a null id, the
/// series in `parent_id`, and their only handle in `occurrence_id`, which reads
/// `<event id>_<YYYY-MM-DD>`. So an occurrence is addressed by the series it belongs to
/// plus the day it falls on, and the writes that take an id cannot touch one.
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq)]
pub struct OccurrenceId {
    /// The series the day belongs to.
    pub event_id: i64,
    /// The day it falls on.
    pub date: Date,
}

/// How much of a repeating event a write to one of its occurrences reaches. Either way the
/// series' earlier days are left alone.
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq)]
pub enum OccurrenceScope {
    /// The named day alone, which HEY records as an exception in the series' schedule.
    /// Written `this_event`.
    #[default]
    ThisOnly,
    /// The named day and every one after it. On an update HEY splits the series: it records
    /// a new repeating event starting at this day, cancels the occurrences from here on, and
    /// either truncates the old series to the day before or destroys it if this was its
    /// first day. The answer is still the old occurrence as the request addressed it, not the
    /// new series, so a caller wanting the new event has to read the period again. That
    /// occurrence is gone by then: its `id` is `None` when the day had never been realized, and
    /// when it had, the id names a recording HEY has just deleted, so neither is an id to
    /// write to. Written `this_and_following`.
    ThisAndFollowing,
}

impl CalendarEvents<'_> {
    /// Replies to an event on the person's calendar that they were invited to (RSVP), from
    /// `reply.sender_email_address`, one of the person's own addresses. `accepted`, `tentative`
    /// and `declined` mail the organizer; `needs_action` and `delegated` record the attendance
    /// alone. A decline on a calendar nobody else is on deletes the event, and the answer, `true`
    /// then, says so.
    ///
    /// HEY answers a reply with a redirect to the event, `/calendar/events/{id}`, or to the
    /// calendar, `/calendar/events`, when a decline deleted it, which this takes as the answer
    /// rather than follow ([`calendar_event_replied`]). Any other redirect is HEY recording
    /// nothing, an [`crate::ErrorCode::Api`] error whose `http_status` is the redirect's: one to
    /// the family reactivation page when the account's family organizer has to reactivate it. A
    /// token scoped short of send and read is refused [`crate::ErrorCode::Forbidden`]. The reply
    /// mails the organizer, so it is never sent twice.
    ///
    /// The generated [`CalendarEvents::reply`] follows no redirect, so every answer HEY gives it
    /// is an error carrying the 3xx, a reply's included.
    pub async fn reply_to_calendar_event(
        &self,
        event_id: i64,
        reply: &CalendarEventReply,
    ) -> Result<bool, Error> {
        let mut operation = self
            .client()
            .operation(&routes::REPLY_TO_CALENDAR_EVENT, &[&event_id]);
        operation.resource_id(event_id);
        operation.json(&ReplyToCalendarEventRequestContent {
            calendar_event_outbound_reply: reply.clone(),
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
                    match location(&response)
                        .and_then(|target| calendar_event_replied(target, event_id))
                    {
                        Some(deleted) => Ok(deleted),
                        None => Err(reply_redirected(&response)),
                    }
                }),
            )
            .await
    }
    /// Creates an event and answers it as a recording.
    ///
    /// HEY answers the `.json` create with a 201 and the whole recording, which is the
    /// success. Any redirect is an API error with its status and request id, not followed, so a
    /// redirect never confirms the event was made: HEY's account guards answer a `.json` write
    /// with a 404 or a redirect before it runs.
    pub async fn create(&self, params: &CreateCalendarEventParams) -> Result<Recording, Error> {
        self.write(
            Method::POST,
            "/calendar/events.json".to_string(),
            write_info(
                "CalendarEvents",
                "CreateCalendarEvent",
                "calendar_event",
                None,
            ),
            &create_fields(params),
            recording_from_form_response,
        )
        .await
    }

    /// Revises an event. HEY reads a calendar write out of the submitted form parameters,
    /// so this is a partial update only in what it names: fields left out keep their
    /// value, while the notes, attendees, reminders and countdown a caller says nothing
    /// about are cleared.
    ///
    /// [`CalendarEvents::update_event`] takes those alongside the dates and answers the
    /// recording; this one names the six fields a revision usually means and nothing else.
    ///
    /// It goes to the same `.json` path, which HEY answers with a 2xx; that is the success.
    /// Any redirect is an API error carrying the status and request id, and is not followed, so
    /// a redirect never confirms the event was revised: HEY's account guards answer a `.json`
    /// write with a 404 or a redirect before it runs.
    pub async fn update(&self, event_id: i64, update: &CalendarEventUpdate) -> Result<(), Error> {
        let fields = update_fields(update);
        let mut operation = self
            .client()
            .request(Method::PATCH, format!("/calendar/events/{event_id}"));
        operation
            .info(write_info(
                "CalendarEvents",
                "UpdateCalendarEvent",
                "calendar_event",
                Some(event_id),
            ))
            .form(&borrowed(&fields))
            .accept("application/json");
        self.client()
            .submit_form(operation, &FormSuccess::answers_document())
            .await
            .map(|_| ())
    }

    /// Revises an event from the whole of `params` and answers it as a recording.
    ///
    /// HEY answers the `.json` update with a 200 and the whole recording. Any redirect is an
    /// API error with its status and request id, not followed, as it is for
    /// [`CalendarEvents::create`].
    pub async fn update_event(
        &self,
        event_id: i64,
        params: &UpdateCalendarEventParams,
    ) -> Result<Recording, Error> {
        self.write(
            Method::PATCH,
            format!("/calendar/events/{event_id}.json"),
            write_info(
                "CalendarEvents",
                "UpdateCalendarEvent",
                "calendar_event",
                Some(event_id),
            ),
            &update_event_fields(params),
            recording_from_form_response,
        )
        .await
    }

    /// Revises one day of a repeating event and answers it as a recording.
    ///
    /// A date that is not an occurrence of that series is a 404, as is an event the caller
    /// cannot edit — the occurrence routes want edit rights on both the day and the series,
    /// which is stricter than the whole-event update. HEY answers with a 200 and the
    /// occurrence the request addressed; any redirect is an API error with its status and
    /// request id, not followed, as it is for [`CalendarEvents::create`].
    ///
    /// A recording whose `id` is `None` is a success too: the edit was made, and the occurrence
    /// HEY rendered afterwards is one it never saved, so it has no id. That is the usual
    /// answer to [`OccurrenceScope::ThisAndFollowing`] on a day not yet realized (HEY records
    /// a new series rather than the day), and to a move of the series to another calendar.
    /// Sending the update again would make the edit again; read the
    /// period to see what HEY holds. HEY answering with the new series instead is a change for
    /// HEY to make.
    pub async fn update_occurrence(
        &self,
        occurrence: &OccurrenceId,
        scope: OccurrenceScope,
        params: &UpdateOccurrenceParams,
    ) -> Result<Recording, Error> {
        let mut fields = update_event_fields(params);
        fields.push((
            "apply_to_future",
            checkbox(scope == OccurrenceScope::ThisAndFollowing),
        ));
        if params.repeat.is_none() {
            fields.push(("repeat_frequency", RepeatFrequency::Custom.to_string()));
        }

        self.write(
            Method::PATCH,
            occurrence.path(),
            write_info(
                "CalendarEvents",
                "UpdateCalendarEventOccurrence",
                "calendar_event",
                Some(occurrence.event_id),
            ),
            &fields,
            occurrence_from_form_response,
        )
        .await
    }

    /// Removes one day of a repeating event, or that day and every one after it. The
    /// generated [`CalendarEvents::delete_occurrence`] takes the same request in its
    /// parts; this one takes the occurrence id HEY serves and a scope.
    pub async fn delete_occurrence_scoped(
        &self,
        occurrence: &OccurrenceId,
        scope: OccurrenceScope,
    ) -> Result<(), Error> {
        let params = DeleteCalendarEventOccurrenceParams {
            apply_to_future: Some(apply_to_future(scope)),
        };
        self.delete_occurrence(occurrence.event_id, &occurrence.date.to_string(), &params)
            .await
    }

    /// Posts a calendar write and reads back what it wrote. HEY parses these out of form
    /// parameters, and answers the recording on the `.json` path: a 2xx is the success, and
    /// any redirect is an error.
    async fn write(
        &self,
        method: Method,
        path: String,
        info: OperationInfo,
        fields: &[(&'static str, String)],
        read: fn(&Response) -> Result<Recording, Error>,
    ) -> Result<Recording, Error> {
        let mut operation = self.client().form(method, &path)?;
        operation.info(info);
        operation.form(&borrowed(fields));
        self.client()
            .submit_form_reading(operation, &FormSuccess::answers_document(), read)
            .await
    }
}

fn create_fields(params: &CreateCalendarEventParams) -> Vec<(&'static str, String)> {
    let mut ends_at = params.ends_at.as_str();
    if ends_at.is_empty() {
        ends_at = &params.starts_at;
    }

    let mut fields = vec![
        (
            "calendar_event[calendar_id]",
            params.calendar_id.to_string(),
        ),
        ("calendar_event[summary]", params.title.clone()),
        ("calendar_event[starts_at]", params.starts_at.clone()),
        ("calendar_event[ends_at]", ends_at.to_string()),
    ];
    push_content(&mut fields, &params.content);
    push_attendees(&mut fields, params.attendees.as_deref());
    push_highlighted(&mut fields, params.highlighted);
    push_countdown(&mut fields, params.countdown);
    push_repeat(&mut fields, params.repeat.as_ref());

    if params.all_day {
        fields.push(("calendar_event[all_day]", checkbox(true)));
        push_reminders(&mut fields, ALL_DAY_REMINDERS, &params.reminders);
    } else {
        fields.push(("calendar_event[all_day]", checkbox(false)));
        fields.push((
            "calendar_event[starts_at_time]",
            format!("{}:00", params.start_time),
        ));
        fields.push((
            "calendar_event[ends_at_time]",
            format!("{}:00", params.end_time),
        ));
        push_time_zones(
            &mut fields,
            time_zone_or(&params.start_time_zone, &params.time_zone),
            time_zone_or(&params.end_time_zone, &params.time_zone),
        );
        push_reminders(&mut fields, TIMED_REMINDERS, &params.reminders);
    }
    fields
}

/// Writes the content fields. All four go out every time, because HEY clears the ones it is
/// not sent — see [`EventContent`].
fn push_content(fields: &mut Vec<(&'static str, String)>, content: &EventContent) {
    fields.push(("calendar_event[description]", content.notes.clone()));
    fields.push(("calendar_event[location]", content.location.clone()));
    fields.push((
        "calendar_event[url]",
        content.link.clone().unwrap_or_default(),
    ));
    // A zero id names no entry, so it goes out blank rather than as "0" — which HEY would
    // try to look up and refuse.
    fields.push((
        "calendar_event[entry_id]",
        content
            .entry_id
            .filter(|entry_id| *entry_id != 0)
            .map(|entry_id| entry_id.to_string())
            .unwrap_or_default(),
    ));
}

/// Writes the guest list, which HEY replaces wholesale rather than merging. Existing guests
/// are matched by address and keep the status they answered with; an address HEY cannot parse
/// is dropped without comment. Submitting the list at all also makes the caller the event's
/// organizer and sends iCal invitations, and a read's `manage_attendance` says whether the
/// caller may submit it in the first place.
///
/// `None` leaves the roster alone — HEY only touches it when the parameter is present. An
/// empty list clears it, and needs a blank value on the wire to say so, since a form carries
/// no empty array. That blank is what HEY's own form posts.
fn push_attendees(fields: &mut Vec<(&'static str, String)>, attendees: Option<&[String]>) {
    if let Some(addresses) = attendees {
        if addresses.is_empty() {
            fields.push((ATTENDEES, String::new()));
        } else {
            for address in addresses {
                fields.push((ATTENDEES, address.clone()));
            }
        }
    }
}

/// Circles or uncircles the event. HEY reads the flag only when it is submitted, so `None`
/// leaves the circle as it was.
///
/// The empty `highlight_id` is what makes "off" mean off. HEY builds a new highlight when the
/// flag is off and that key is absent — turning the circle on — and destroys the existing one
/// when the key is there and empty. It is never served on a read, so a caller could not
/// construct the right form from one; sending it unconditionally is how this stays a bool.
fn push_highlighted(fields: &mut Vec<(&'static str, String)>, highlighted: Option<bool>) {
    if let Some(highlighted) = highlighted {
        fields.push(("calendar_event[highlighted]", checkbox(highlighted)));
        fields.push(("calendar_event[highlight_id]", String::new()));
    }
}

fn checkbox(value: bool) -> String {
    if value {
        "1".to_string()
    } else {
        "0".to_string()
    }
}

/// Writes the countdown pair. A zero value sends no value at all, which is how HEY is told to
/// delete the countdown — there is no "leave it alone".
fn push_countdown(fields: &mut Vec<(&'static str, String)>, countdown: Countdown) {
    if countdown.value > 0 {
        fields.push((
            "countdown_interval_duration_value",
            countdown.value.to_string(),
        ));
        fields.push((
            "countdown_interval_duration_unit",
            countdown.unit.seconds().to_string(),
        ));
    }
}

/// Writes the recurrence. Nothing is written for a `None` one, which on a whole-event update
/// leaves the recurrence untouched — unlike the occurrence update, where HEY reads the same
/// silence as "stop repeating".
fn push_repeat(fields: &mut Vec<(&'static str, String)>, repeat: Option<&Repeat>) {
    if let Some(repeat) = repeat {
        fields.push(("repeat_frequency", repeat.frequency.to_string()));
        if let Some(until) = repeat.until {
            fields.push((
                "calendar_recurrence_schedule[recurs_until_type]",
                until.to_string(),
            ));
        }
        if repeat.until == Some(RepeatUntil::Date) {
            fields.push((
                "calendar_recurrence_schedule[recurs_until_date]",
                repeat
                    .until_date
                    .map(|date| date.to_string())
                    .unwrap_or_default(),
            ));
        }
        if repeat.until == Some(RepeatUntil::Count) {
            fields.push((
                "calendar_recurrence_schedule[recurs_count]",
                repeat.count.unwrap_or_default().to_string(),
            ));
        }
    }
}

/// Writes the zones a timed event's clock times are written in, and the flag that makes HEY
/// honour them. The flag is not decoration: without it both names are dropped and the times
/// are read in UTC, so 08:00 sent from Zagreb is stored as 08:00Z.
///
/// Naming no zone is a complete answer rather than an omission — convert to UTC and say
/// nothing. An all-day event does not come through here at all, since a date has no zone.
fn push_time_zones(fields: &mut Vec<(&'static str, String)>, start: &str, end: &str) {
    if start.is_empty() && end.is_empty() {
        fields.push(("calendar_event[set_time_zone]", checkbox(false)));
    } else {
        let mut starts_in = start;
        let mut ends_in = end;
        if starts_in.is_empty() {
            starts_in = ends_in;
        }
        if ends_in.is_empty() {
            ends_in = starts_in;
        }
        fields.push(("calendar_event[set_time_zone]", checkbox(true)));
        fields.push((
            "calendar_event[starts_at_time_zone_name]",
            starts_in.to_string(),
        ));
        fields.push((
            "calendar_event[ends_at_time_zone_name]",
            ends_in.to_string(),
        ));
    }
}

/// Lets the deprecated single time zone stand in for an end the caller did not name.
fn time_zone_or<'a>(zone: &'a str, both: &'a str) -> &'a str {
    if zone.is_empty() { both } else { zone }
}

fn push_reminders(
    fields: &mut Vec<(&'static str, String)>,
    key: &'static str,
    reminders: &[Duration],
) {
    for reminder in reminders {
        fields.push((key, reminder.as_secs().to_string()));
    }
}

fn update_fields(update: &CalendarEventUpdate) -> Vec<(&'static str, String)> {
    let mut fields = Vec::new();
    if let Some(title) = &update.title {
        fields.push(("calendar_event[summary]", title.clone()));
    }
    if let Some(starts_at) = &update.starts_at {
        fields.push(("calendar_event[starts_at]", starts_at.clone()));
    }
    if let Some(ends_at) = &update.ends_at {
        fields.push(("calendar_event[ends_at]", ends_at.clone()));
    }
    if let Some(all_day) = update.all_day {
        fields.push(("calendar_event[all_day]", checkbox(all_day)));
    }
    if update.all_day != Some(true) {
        if let Some(start_time) = &update.start_time {
            fields.push(("calendar_event[starts_at_time]", format!("{start_time}:00")));
        }
        if let Some(end_time) = &update.end_time {
            fields.push(("calendar_event[ends_at_time]", format!("{end_time}:00")));
        }
    }
    fields
}

/// Form-encodes a whole-event update. The occurrence update takes the same fields, so it
/// builds its body from here and adds the two parameters that only mean something to a
/// series.
fn update_event_fields(params: &UpdateCalendarEventParams) -> Vec<(&'static str, String)> {
    let mut fields = Vec::new();
    if let Some(title) = &params.title {
        fields.push(("calendar_event[summary]", title.clone()));
    }
    if let Some(starts_at) = &params.starts_at {
        fields.push(("calendar_event[starts_at]", starts_at.clone()));
    }
    if let Some(ends_at) = &params.ends_at {
        fields.push(("calendar_event[ends_at]", ends_at.clone()));
    }
    if let Some(all_day) = params.all_day {
        fields.push(("calendar_event[all_day]", checkbox(all_day)));
    }
    if params.all_day != Some(true) {
        if let Some(start_time) = &params.start_time {
            fields.push(("calendar_event[starts_at_time]", format!("{start_time}:00")));
        }
        if let Some(end_time) = &params.end_time {
            fields.push(("calendar_event[ends_at_time]", format!("{end_time}:00")));
        }
    }
    if let Some(calendar_id) = params.calendar_id {
        fields.push(("calendar_event[calendar_id]", calendar_id.to_string()));
    }
    push_content(&mut fields, &params.content);
    push_attendees(&mut fields, params.attendees.as_deref());
    push_highlighted(&mut fields, params.highlighted);
    push_countdown(&mut fields, params.countdown);
    push_repeat(&mut fields, params.repeat.as_ref());

    let starts_in = params
        .start_time_zone
        .as_ref()
        .or(params.time_zone.as_ref());
    let ends_in = params.end_time_zone.as_ref().or(params.time_zone.as_ref());
    if starts_in.is_some() || ends_in.is_some() {
        push_time_zones(
            &mut fields,
            starts_in.map(String::as_str).unwrap_or_default(),
            ends_in.map(String::as_str).unwrap_or_default(),
        );
    }

    // HEY reads the list matching the event's all-day flag as it stands after the write. An
    // update that leaves the flag alone cannot know which that is, so it sends both lists:
    // the one HEY does not read is ignored, and the one it does keeps the reminders scheduled.
    let reminders_keys: &[&'static str] = match params.all_day {
        Some(true) => &[ALL_DAY_REMINDERS],
        Some(false) => &[TIMED_REMINDERS],
        None => &[ALL_DAY_REMINDERS, TIMED_REMINDERS],
    };
    for key in reminders_keys {
        push_reminders(&mut fields, key, &params.reminders);
    }
    fields
}

fn borrowed<'a>(fields: &'a [(&'static str, String)]) -> Vec<(&'static str, &'a str)> {
    fields
        .iter()
        .map(|(name, value)| (*name, value.as_str()))
        .collect()
}

/// The recording a JSON write answers with. The write is a 2xx by then (the form check
/// refused anything else), so an answer with no recording in it is one whose body did not
/// arrive: an API error carrying the status and request id, or the read failure itself. A
/// document naming no id or type (a `{}`) is no recording either, never one with no id.
/// [`CalendarEvents::update_occurrence`] alone reads its answer through
/// [`occurrence_from_form_response`], which takes one more shape as success.
fn recording_from_form_response(answered: &Response) -> Result<Recording, Error> {
    read_form_recording(answered, false)
}

/// The recording an occurrence update answers with. HEY renders the occurrence the request
/// addressed once the edit is made, and an occurrence of a series is stored only once
/// something realizes it, so the one it renders can be a recording it never saved: its `id`
/// is `null`. That happens whenever the edit leaves the addressed day unrealized — "this and
/// following" splits the series into a new event instead of saving the day, and moving a
/// series to another calendar saves only its realized days. The edit was made all the same,
/// so that answer is the write's success, read with an `id` of `None`. Every other shape is read as
/// [`recording_from_form_response`] reads it: an absent id, an id of 0 or a missing type is
/// still no recording.
fn occurrence_from_form_response(answered: &Response) -> Result<Recording, Error> {
    read_form_recording(answered, true)
}

fn read_form_recording(answered: &Response, unsaved_occurrence: bool) -> Result<Recording, Error> {
    let recording: Recording = answered.json()?;
    let no_id = matches!(recording.id, None | Some(0));
    let unsaved = unsaved_occurrence && recording.id.is_none() && names_null_id(answered);
    if recording.r#type.is_empty() || (no_id && !unsaved) {
        Err(answered_error(
            answered,
            format!(
                "HEY answered HTTP {} with a recording that names no id or type",
                answered.status.as_u16()
            ),
        ))
    } else {
        Ok(recording)
    }
}

/// Whether the answer writes its `id` as `null`, as HEY renders a record it has not saved —
/// as opposed to leaving the id out, which is no recording at all. The generated
/// [`Recording`] reads both as `None`, so the body itself is asked.
fn names_null_id(answered: &Response) -> bool {
    matches!(
        answered.json::<serde_json::Value>(),
        Ok(serde_json::Value::Object(fields)) if fields.get("id") == Some(&serde_json::Value::Null)
    )
}

/// An API error about what HEY answered, carrying its status and request id.
fn answered_error(answered: &Response, message: String) -> Error {
    let error = Error::api(answered.status.as_u16(), message);
    match answered.header("x-request-id") {
        Some(request_id) => error.with_request_id(request_id),
        None => error,
    }
}

/// Whether the write reaches the following days too.
///
/// The scope goes out either way, as Go's own delete does. HEY reads a missing
/// `apply_to_future` as false, so leaving it off would mean the same thing — but saying it
/// is what makes the request read as the caller's own choice rather than a default.
fn apply_to_future(scope: OccurrenceScope) -> bool {
    scope == OccurrenceScope::ThisAndFollowing
}

impl CountdownUnit {
    /// The unit as HEY's form submits it: its length in seconds.
    pub fn seconds(self) -> u32 {
        self as u32
    }
}

impl RepeatFrequency {
    /// The frequency as HEY's `repeat_frequency` parameter names it.
    pub fn as_str(&self) -> &'static str {
        match self {
            RepeatFrequency::EveryDay => "every_day",
            RepeatFrequency::EveryWeekday => "every_weekday",
            RepeatFrequency::EveryWeek => "every_week",
            RepeatFrequency::EveryOtherWeek => "every_other_week",
            RepeatFrequency::EveryDayOfMonth => "every_day_of_month",
            RepeatFrequency::EveryYear => "every_year",
            RepeatFrequency::Custom => "custom",
        }
    }
}

impl fmt::Display for RepeatFrequency {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(self.as_str())
    }
}

impl RepeatUntil {
    /// The end as HEY's `recurs_until_type` parameter names it.
    pub fn as_str(&self) -> &'static str {
        match self {
            RepeatUntil::Forever => "forever",
            RepeatUntil::Date => "date",
            RepeatUntil::Count => "count",
        }
    }
}

impl fmt::Display for RepeatUntil {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(self.as_str())
    }
}

impl OccurrenceId {
    fn path(&self) -> String {
        format!(
            "/calendar/events/{}/occurrences/{}.json",
            self.event_id, self.date
        )
    }
}

impl FromStr for OccurrenceId {
    type Err = Error;

    fn from_str(source: &str) -> Result<OccurrenceId, Error> {
        let (event, day) = source.split_once('_').ok_or_else(|| {
            Error::usage(format!(
                "occurrence id {source:?} is not <event id>_<YYYY-MM-DD>"
            ))
        })?;
        let event_id = match event.parse() {
            Ok(event_id) if event_id > 0 => event_id,
            _ => {
                return Err(Error::usage(format!(
                    "occurrence id {source:?} names no event"
                )));
            }
        };
        let date = day.parse().map_err(|error| {
            Error::usage(format!("occurrence id {source:?} names no date: {error}"))
        })?;
        Ok(OccurrenceId { event_id, date })
    }
}

impl fmt::Display for OccurrenceId {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{}_{}", self.event_id, self.date)
    }
}

impl FromStr for OccurrenceScope {
    type Err = Error;

    fn from_str(source: &str) -> Result<OccurrenceScope, Error> {
        match source {
            "this_event" => Ok(OccurrenceScope::ThisOnly),
            "this_and_following" => Ok(OccurrenceScope::ThisAndFollowing),
            _ => Err(Error::usage(format!(
                "occurrence scope {source:?} is neither \"this_event\" nor \"this_and_following\""
            ))),
        }
    }
}

/// The reply a calendar event's RSVP redirect names, for a caller holding that `Location` and
/// the event `event_id` the reply went to: the event, `/calendar/events/{event_id}`, is the
/// reply (`Some(false)`), and the calendar, `/calendar/events`, is the reply having deleted the
/// event (`Some(true)`, a decline on a calendar nobody else is on). Anything else is no reply.
pub fn calendar_event_replied(location: &str, event_id: i64) -> Option<bool> {
    let target = against_any_origin(location)?;
    match segments(&target).as_slice() {
        ["calendar", "events"] => Some(true),
        ["calendar", "events", id] if id.parse::<i64>().ok() == Some(event_id) => Some(false),
        _ => None,
    }
}

/// The error for a redirect HEY answered an RSVP with in place of making it. The redirect's
/// own status is the error's, and the `Location` is not quoted.
fn reply_redirected(response: &Response) -> Error {
    let family = location(response)
        .and_then(against_any_origin)
        .is_some_and(|target| {
            matches!(
                segments(&target).as_slice(),
                ["accounts", _, "family_reactivations", "new"]
            )
        });
    let message = if family {
        "the account is inactive until its family organizer reactivates it, so no reply was sent"
    } else {
        "HEY answered with a redirect that is neither the event nor the calendar, so no reply is known to be sent"
    };
    let error = Error::api(response.status.as_u16(), message.to_string());
    match response.header("x-request-id") {
        Some(request_id) => error.with_request_id(request_id),
        None => error,
    }
}

impl CalendarEvents<'_> {
    /// Answers an invitation a message carried (RSVP), from `reply.sender_email_address`, one
    /// of the person's own addresses. `accepted`, `tentative` and `declined` mail the
    /// organizer; `needs_action` and `delegated` record the attendance alone. `accepted` and
    /// `tentative` put the event on `reply.calendar_id`, one of the person's own calendars, or
    /// revise the calendar's copy when it is already on one; a decline takes it off a calendar
    /// nobody else is on, which deletes it.
    ///
    /// HEY answers a reply with a redirect to the calendar file's page,
    /// `/entries/{entry_id}/ical_events/{ical_event_id}`, which this takes as the answer rather
    /// than follow ([`entry_ical_event_answered`]). HEY answers the same redirect having
    /// recorded and sent nothing when the reply is not a decline, names no calendar, and the
    /// file is not on one of the person's calendars yet, so `Ok` says HEY took the request, not
    /// that a reply went out; give `calendar_id` for an invitation not on a calendar. Any other
    /// redirect is HEY recording nothing, an [`crate::ErrorCode::Api`] error whose
    /// `http_status` is the redirect's: one to the family reactivation page when the account's
    /// family organizer has to reactivate it. The reply mails the organizer, so it is never
    /// sent twice.
    ///
    /// The generated [`CalendarEvents::reply_to_ical_event`] follows no redirect, so every
    /// answer HEY gives it is an error carrying the 3xx, a reply's included.
    pub async fn reply_to_entry_ical_event(
        &self,
        entry_id: i64,
        ical_event_id: i64,
        reply: &EntryIcalEventReply,
    ) -> Result<(), Error> {
        let mut operation = self.client().operation(
            &routes::REPLY_TO_ENTRY_ICAL_EVENT,
            &[&entry_id, &ical_event_id],
        );
        operation.resource_id(ical_event_id);
        operation.json(&ReplyToEntryIcalEventRequestContent {
            calendar_event_outbound_reply: reply.clone(),
        })?;
        self.send_entry_ical_event_write(
            operation,
            entry_id,
            ical_event_id,
            "sent",
            "HEY answered with a redirect that is not the calendar file, so no reply is known to be sent",
        )
        .await
    }

    /// Puts a calendar file a message carried on a calendar, or brings the calendar's copy up
    /// to this revision. A file already on one of the person's calendars is revised there,
    /// whatever `calendar_id` says; one that is not goes on `calendar_id`, one of the person's
    /// own calendars, and without it is left as it is. Nothing is mailed.
    ///
    /// HEY answers with a redirect to the calendar file's page,
    /// `/entries/{entry_id}/ical_events/{ical_event_id}`, including when it left the file as it
    /// was, which this takes as the answer rather than follow. Any other redirect is HEY
    /// syncing nothing, an [`crate::ErrorCode::Api`] error whose `http_status` is the
    /// redirect's: one to the family reactivation page when the account's family organizer
    /// has to reactivate it.
    ///
    /// The generated [`CalendarEvents::sync_ical_event`] follows no redirect, so every answer
    /// HEY gives it is an error carrying the 3xx, a sync's included.
    pub async fn sync_entry_ical_event(
        &self,
        entry_id: i64,
        ical_event_id: i64,
        calendar_id: Option<i64>,
    ) -> Result<(), Error> {
        let mut operation = self
            .client()
            .operation(&routes::SYNC_ENTRY_ICAL_EVENT, &[&entry_id, &ical_event_id]);
        operation.resource_id(ical_event_id);
        operation.query_optional("calendar_id", calendar_id.as_ref());
        self.send_entry_ical_event_write(
            operation,
            entry_id,
            ical_event_id,
            "synced",
            "HEY answered with a redirect that is not the calendar file, so nothing is known to be synced",
        )
        .await
    }

    /// Sends a write to a message's calendar file whose answer is HEY's redirect to the file's
    /// page, and makes any other redirect the error inside the operation, so the hooks hear
    /// the error the caller gets.
    async fn send_entry_ical_event_write(
        &self,
        mut operation: crate::operation::Operation,
        entry_id: i64,
        ical_event_id: i64,
        done: &str,
        otherwise: &str,
    ) -> Result<(), Error> {
        operation.take_refused_redirect();
        operation.quiet();
        let info = operation.info.clone();
        self.client()
            .as_operation(
                &info,
                Box::pin(async {
                    let response = self.client().execute(operation).await?;
                    if location(&response).is_some_and(|target| {
                        entry_ical_event_answered(target, entry_id, ical_event_id)
                    }) {
                        Ok(())
                    } else {
                        Err(calendar_write_redirected(&response, done, otherwise))
                    }
                }),
            )
            .await
    }
}

/// Whether the redirect HEY answers a reply to, or a sync of, calendar file `ical_event_id`
/// on message `entry_id` with is HEY taking the request, for a caller holding that `Location`:
/// the calendar file's page, `/entries/{entry_id}/ical_events/{ical_event_id}`, is. HEY answers
/// a reply it refused for want of a calendar with the same page, so `true` does not say a reply
/// was sent.
pub fn entry_ical_event_answered(location: &str, entry_id: i64, ical_event_id: i64) -> bool {
    against_any_origin(location).is_some_and(|target| {
        matches!(
            segments(&target).as_slice(),
            ["entries", entry, "ical_events", event]
                if entry.parse::<i64>().ok() == Some(entry_id)
                    && event.parse::<i64>().ok() == Some(ical_event_id)
        )
    })
}

/// The error for a redirect HEY answered a calendar write with in place of making it. `done`
/// says in the past tense what the write would have done, and `otherwise` is the message for a
/// redirect the SDK has no reading of. The redirect's own status is the error's, and the
/// `Location` is not quoted.
pub(crate) fn calendar_write_redirected(response: &Response, done: &str, otherwise: &str) -> Error {
    let family = location(response)
        .and_then(against_any_origin)
        .is_some_and(|target| {
            matches!(
                segments(&target).as_slice(),
                ["accounts", _, "family_reactivations", "new"]
            )
        });
    let message = if family {
        format!(
            "the account is inactive until its family organizer reactivates it, so nothing was {done}"
        )
    } else {
        otherwise.to_string()
    };
    let error = Error::api(response.status.as_u16(), message);
    match response.header("x-request-id") {
        Some(request_id) => error.with_request_id(request_id),
        None => error,
    }
}
