//! The model's typed values: open enums and dates.
//!
//! Every enum value the contract declares is read from the `OPENAPI_JSON` the crate was
//! generated from, so a value added to the spec is covered the moment the crate is
//! regenerated, and one that decoded as `Unknown` — which a bare round-trip would hide,
//! since `Unknown` re-encodes as sent too — fails by name.

#![allow(clippy::unwrap_used, clippy::expect_used)]

use std::collections::BTreeSet;

use hey_sdk::models::{
    Account, AccountExportKind, AccountExportStatus, AccountFamilyRole, AccountPurpose,
    AccountStatus, AppStore, Attendance, AttendanceStatus, AutoResponderAudience, BillingClose,
    BillingDuration, BillingFrequency, BillingState, CalendarKind, CalendarTodoPayload,
    ClearanceStatus, CreateCalendarTodoRequestContent, FamilyRelationKind, IcalEventState,
    RecyclerPeriod, TimeFormat, TimeFormatPreference,
};
use hey_sdk::{Date, DateTime, OPENAPI_JSON};
use serde_json::{Value, json};

fn openapi() -> Value {
    serde_json::from_str(OPENAPI_JSON).unwrap()
}

// The contract writes each open enum as anyOf [{type, enum: known}, {type}], so generators
// outside this repo admit a new value; the known values are the first branch's.
fn declared(openapi: &Value, schema: &str) -> Vec<String> {
    let any_of = &openapi["components"]["schemas"][schema]["anyOf"];
    assert_eq!(
        any_of[1],
        json!({"type": "string"}),
        "{schema}: the second branch must admit any string"
    );
    any_of[0]["enum"]
        .as_array()
        .unwrap_or_else(|| panic!("{schema} declares no enum"))
        .iter()
        .map(|value| value.as_str().unwrap().to_string())
        .collect()
}

/// Every declared value of `$ty` decodes as a known variant of its own, spells itself back
/// and round-trips through serde; the default is no declared value.
macro_rules! every_value_is_known {
    ($openapi:expr, $checked:expr, $($ty:ident),+ $(,)?) => {$(
        let values = declared($openapi, stringify!($ty));
        let mut variants = BTreeSet::new();
        for value in &values {
            let decoded: $ty = serde_json::from_value(json!(value)).unwrap();
            assert!(decoded.is_known(), "{}: {value:?} decoded as Unknown", stringify!($ty));
            assert_eq!(decoded, $ty::from(value.as_str()));
            assert_eq!(decoded, $ty::from(value.clone()));
            assert_eq!(decoded.as_str(), value);
            assert_eq!(decoded.to_string(), *value);
            assert_eq!(serde_json::to_value(&decoded).unwrap(), json!(value));
            assert!(
                variants.insert(format!("{decoded:?}")),
                "{}: {value:?} shares a variant with another value",
                stringify!($ty)
            );
        }
        assert_eq!(variants.len(), values.len());
        assert_eq!($ty::default(), $ty::Unknown(String::new()), "{}", stringify!($ty));
        assert_eq!(serde_json::to_value($ty::default()).unwrap(), json!(""));
        assert!(!$ty::default().is_known());
        assert!(!$ty::from(String::from("not-a-declared-value")).is_known());
        $checked.insert(stringify!($ty).to_string());
    )+};
}

#[test]
fn every_declared_enum_value_decodes_as_its_own_known_variant() {
    let openapi = openapi();
    let mut checked = BTreeSet::new();
    every_value_is_known!(
        &openapi,
        checked,
        AccountExportKind,
        AccountExportStatus,
        AccountFamilyRole,
        AccountPurpose,
        AccountStatus,
        AppStore,
        AttendanceStatus,
        AutoResponderAudience,
        BillingClose,
        BillingDuration,
        BillingFrequency,
        BillingState,
        CalendarKind,
        ClearanceStatus,
        FamilyRelationKind,
        IcalEventState,
        RecyclerPeriod,
        TimeFormat,
    );
    // Every open enum in the contract is covered: one added to the spec without a line here
    // fails rather than going unchecked.
    let in_spec: BTreeSet<String> = openapi["components"]["schemas"]
        .as_object()
        .unwrap()
        .iter()
        .filter(|(_, schema)| schema["x-hey-open-enum"] == json!(true))
        .map(|(name, _)| name.clone())
        .collect();
    assert_eq!(in_spec, checked);
}

#[test]
fn an_unknown_value_decodes_and_re_encodes_as_sent() {
    for raw in ["suspended", "Active", "active ", ""] {
        let decoded: AccountStatus = serde_json::from_value(json!(raw)).unwrap();
        assert_eq!(decoded, AccountStatus::Unknown(raw.to_string()), "{raw:?}");
        assert!(!decoded.is_known());
        assert_eq!(decoded.as_str(), raw);
        assert_eq!(serde_json::to_value(&decoded).unwrap(), json!(raw));
    }
    // Not a string at all is still a malformed body.
    assert!(serde_json::from_value::<AccountStatus>(json!(7)).is_err());
}

/// A read-modify-write of a record carrying a value HEY added after this SDK shipped sends
/// the value back as it was read.
#[test]
fn an_unknown_value_survives_a_record_round_trip() {
    let read = json!({
        "id": 10,
        "status": "suspended",
        "purpose": "work",
        "trial_ends_on": "2024-02-29",
    });
    let account: Account = serde_json::from_value(read.clone()).unwrap();
    assert_eq!(
        account.status,
        Some(AccountStatus::Unknown("suspended".into()))
    );
    assert_eq!(account.purpose, Some(AccountPurpose::Work));
    assert_eq!(account.trial_ends_on, Date::new(2024, 2, 29));
    assert_eq!(serde_json::to_value(&account).unwrap(), read);

    let attendance: Attendance =
        serde_json::from_value(json!({"id": 1, "status": "counter_proposed"})).unwrap();
    assert_eq!(
        attendance.status,
        Some(AttendanceStatus::from("counter_proposed"))
    );
    assert_eq!(
        serde_json::to_value(&attendance).unwrap()["status"],
        json!("counter_proposed")
    );
}

/// A required member HEY blanks with `null` reads as the empty, unknown value, as the
/// string it replaced did, never as a declared value the caller did not get.
#[test]
fn a_required_enum_reads_a_null_as_the_empty_unknown_value() {
    let blanked: TimeFormatPreference =
        serde_json::from_value(json!({"time_format": null})).unwrap();
    assert_eq!(blanked.time_format, TimeFormat::Unknown(String::new()));
    let absent: TimeFormatPreference = serde_json::from_value(json!({})).unwrap();
    assert_eq!(absent.time_format, TimeFormat::default());
    let set: TimeFormatPreference =
        serde_json::from_value(json!({"time_format": "twenty_four_hour"})).unwrap();
    assert_eq!(set.time_format, TimeFormat::TwentyFourHour);
}

/// `starts_at` on a calendar to-do is a bare day (`format: date`), whatever its suffix
/// suggests: it goes out as `YYYY-MM-DD`, never as an instant.
#[test]
fn a_calendar_todo_day_is_sent_as_a_bare_date() {
    let body = CreateCalendarTodoRequestContent {
        calendar_todo: CalendarTodoPayload {
            title: "Buy milk".into(),
            starts_at: Date::new(2024, 2, 29),
        },
    };
    assert_eq!(
        serde_json::to_value(&body).unwrap(),
        json!({"calendar_todo": {"title": "Buy milk", "starts_at": "2024-02-29"}})
    );
}

/// Instants read with or without a fraction, in Z or at an offset, and name the same moment
/// whatever spelling they arrived in.
#[test]
fn an_instant_reads_in_any_rfc_3339_spelling() {
    let read = |text: &str| -> DateTime { serde_json::from_value(json!(text)).unwrap() };
    assert_eq!(
        read("2026-01-02T03:04:05.678+05:30"),
        read("2026-01-01T21:34:05.678Z")
    );
    assert_eq!(
        read("2026-08-03T15:00:00.000Z"),
        read("2026-08-03T15:00:00Z")
    );
    assert!(serde_json::from_value::<DateTime>(json!("2026-08-03")).is_err());
    assert!(serde_json::from_value::<Date>(json!("2026-08-03T15:00:00Z")).is_err());
}
