//! The identity preferences HEY lets a client write: the default sender, the first day of
//! the week and the clock.

use std::str::FromStr;

use jiff::civil::Weekday;

use crate::error::Error;
use crate::generated::routes;
use crate::generated::types::{
    FirstWeekDayParams, UpdateFirstWeekDayRequestContent, UpdateTimeFormatRequestContent,
};

pub use crate::generated::services::identity::*;

/// The clock HEY renders times on.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
#[non_exhaustive]
pub enum TimeFormat {
    /// A 12-hour clock, HEY's `twelve_hour`.
    TwelveHour,
    /// A 24-hour clock, HEY's `twenty_four_hour`.
    TwentyFourHour,
}

impl TimeFormat {
    /// The format as HEY's identity names it.
    pub fn as_str(&self) -> &'static str {
        match self {
            TimeFormat::TwelveHour => "twelve_hour",
            TimeFormat::TwentyFourHour => "twenty_four_hour",
        }
    }
}

impl Identity<'_> {
    /// Chooses the address new mail is sent from: `Some(contact_id)` names one of the
    /// identity's senders (GetIdentity's `senders`), and `None` sends from the address last
    /// used, as Go's `UpdateDefaultSender` takes a nil id.
    ///
    /// HEY reads a `null` `contact_id` as "the last used address" and answers 400 when the
    /// key is missing, so `None` goes out as `{"identity_default_sender":{"contact_id":null}}`
    /// — which the generated [`update_default_sender`](Self::update_default_sender) cannot
    /// spell, its `contact_id` being an `i64`. It sends the same route, so a default sender
    /// the client remembered is forgotten just the same.
    pub async fn set_default_sender(&self, contact_id: Option<i64>) -> Result<(), Error> {
        let mut operation = self
            .client()
            .operation(&routes::UPDATE_DEFAULT_SENDER, &[]);
        operation.json(&serde_json::json!({
            "identity_default_sender": { "contact_id": contact_id },
        }))?;
        self.client().send_unit(operation).await
    }

    /// Sets which day the identity's calendar weeks start on, and answers the day HEY
    /// stored. The write reaches every HEY client — web, mobile and this SDK read the same
    /// identity preference.
    pub async fn set_first_week_day(&self, day: Weekday) -> Result<Weekday, Error> {
        let body = UpdateFirstWeekDayRequestContent {
            identity_preference: FirstWeekDayParams {
                first_week_day: day_name(day).to_string(),
            },
        };
        let stored = self.update_first_week_day(&body).await?;
        weekday_at(stored.first_week_day)
    }

    /// Sets whether HEY renders times on a 12-hour or a 24-hour clock, and answers the
    /// format HEY stored.
    pub async fn set_time_format(&self, format: TimeFormat) -> Result<TimeFormat, Error> {
        let body = UpdateTimeFormatRequestContent {
            twenty_four_hour_time_format: format == TimeFormat::TwentyFourHour,
        };
        self.update_time_format(&body)
            .await?
            .time_format
            .as_str()
            .parse()
    }
}

/// HEY takes the day as its lowercased English name.
fn day_name(day: Weekday) -> &'static str {
    match day {
        Weekday::Monday => "monday",
        Weekday::Tuesday => "tuesday",
        Weekday::Wednesday => "wednesday",
        Weekday::Thursday => "thursday",
        Weekday::Friday => "friday",
        Weekday::Saturday => "saturday",
        Weekday::Sunday => "sunday",
    }
}

/// HEY answers the stored day as an index the way it serves the identity: 0 is Sunday.
fn weekday_at(index: i32) -> Result<Weekday, Error> {
    match index {
        0 => Ok(Weekday::Sunday),
        1 => Ok(Weekday::Monday),
        2 => Ok(Weekday::Tuesday),
        3 => Ok(Weekday::Wednesday),
        4 => Ok(Weekday::Thursday),
        5 => Ok(Weekday::Friday),
        6 => Ok(Weekday::Saturday),
        _ => Err(Error::api(
            0,
            format!("first week day {index} is not a day of the week"),
        )),
    }
}

impl FromStr for TimeFormat {
    type Err = Error;

    fn from_str(source: &str) -> Result<TimeFormat, Error> {
        match source {
            "twelve_hour" => Ok(TimeFormat::TwelveHour),
            "twenty_four_hour" => Ok(TimeFormat::TwentyFourHour),
            _ => Err(Error::usage(format!(
                "time format {source:?} is neither \"twelve_hour\" nor \"twenty_four_hour\""
            ))),
        }
    }
}
