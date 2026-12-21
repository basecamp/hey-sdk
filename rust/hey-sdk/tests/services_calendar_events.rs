//! Wire-level tests for the `calendar_events` service: what each call sends and how it reads what HEY answers, against literal bodies.

mod support;

use std::time::Duration;

use hey_sdk::services::{
    CalendarEventUpdate, Countdown, CountdownUnit, CreateCalendarEventParams, EventContent,
    OccurrenceId, OccurrenceScope, Repeat, RepeatFrequency, RepeatUntil, UpdateCalendarEventParams,
    UpdateOccurrenceParams,
};
use hey_sdk::types::Date;
use serde_json::{Value, json};
use wiremock::matchers::{method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::client;

#[tokio::test]
async fn creating_a_timed_event_carries_the_clock_times_and_the_zone_they_are_written_in() {
    let server = MockServer::start().await;
    mock_create(&server, ResponseTemplate::new(201).set_body_json(event())).await;

    let recording = client(&server)
        .calendar_events()
        .create(&CreateCalendarEventParams {
            calendar_id: 1,
            title: "Meeting".to_string(),
            starts_at: "2026-04-06".to_string(),
            start_time: "10:00".to_string(),
            end_time: "11:00".to_string(),
            start_time_zone: "America/New_York".to_string(),
            end_time_zone: "America/New_York".to_string(),
            ..CreateCalendarEventParams::default()
        })
        .await
        .unwrap();

    assert_eq!(recording.id, Some(99));
    assert_eq!(recording.title.as_deref(), Some("Meeting"));
    assert_eq!(recording.r#type, "Calendar::Event");
    assert_eq!(recording.calendar.unwrap().id, 1);
    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[calendar_id]=1",
            "calendar_event[summary]=Meeting",
            "calendar_event[starts_at]=2026-04-06",
            "calendar_event[ends_at]=2026-04-06",
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
            "calendar_event[all_day]=0",
            "calendar_event[starts_at_time]=10:00:00",
            "calendar_event[ends_at_time]=11:00:00",
            "calendar_event[set_time_zone]=1",
            "calendar_event[starts_at_time_zone_name]=America/New_York",
            "calendar_event[ends_at_time_zone_name]=America/New_York",
        ]
    );
}

/// The `.json` create answers a 201 with the recording; a redirect, even to the event, is no
/// confirmation (an account guard redirects a write before it runs), and is not followed.
#[tokio::test]
async fn a_create_that_redirects_is_an_error() {
    let server = MockServer::start().await;
    mock_create(
        &server,
        ResponseTemplate::new(302)
            .insert_header("Location", "/calendar/events/99")
            .insert_header("X-Request-Id", "req-create"),
    )
    .await;

    let refused = client(&server)
        .calendar_events()
        .create(&CreateCalendarEventParams {
            calendar_id: 1,
            title: "Meeting".to_string(),
            starts_at: "2026-04-06".to_string(),
            start_time: "10:00".to_string(),
            end_time: "11:00".to_string(),
            ..CreateCalendarEventParams::default()
        })
        .await
        .unwrap_err();

    assert_eq!(refused.code(), hey_sdk::ErrorCode::Api);
    assert_eq!(refused.http_status(), Some(302));
    assert_eq!(refused.request_id(), Some("req-create"));
    assert!(!refused.is_retryable());
    assert_eq!(server.received_requests().await.unwrap().len(), 1);
}

/// A 2xx with no recording in it is one whose body did not arrive: an error carrying the
/// status and request id, not a recording made of nothing.
#[tokio::test]
async fn a_create_answered_with_no_recording_is_an_error() {
    let server = MockServer::start().await;
    mock_create(
        &server,
        ResponseTemplate::new(201).insert_header("X-Request-Id", "req-empty"),
    )
    .await;

    let refused = client(&server)
        .calendar_events()
        .create(&CreateCalendarEventParams {
            calendar_id: 1,
            title: "Meeting".to_string(),
            starts_at: "2026-04-06".to_string(),
            ..CreateCalendarEventParams::default()
        })
        .await
        .unwrap_err();

    assert_eq!(refused.code(), hey_sdk::ErrorCode::Api);
    assert_eq!(refused.http_status(), Some(201));
    assert_eq!(refused.request_id(), Some("req-empty"));
}

/// A 2xx document naming no id or type is no recording either: an error carrying the status
/// and request id, never a recording with id 0.
#[tokio::test]
async fn a_create_answered_with_a_document_naming_no_recording_is_an_error() {
    for body in [
        json!({}),
        json!({ "id": 0, "type": "" }),
        json!({ "title": "Meeting" }),
        // An unsaved recording is an occurrence update's answer alone; a create that answered
        // one made nothing it can name.
        json!({ "id": null, "type": "Calendar::Event" }),
    ] {
        let server = MockServer::start().await;
        mock_create(
            &server,
            ResponseTemplate::new(201)
                .insert_header("X-Request-Id", "req-empty-doc")
                .set_body_json(body.clone()),
        )
        .await;

        let refused = client(&server)
            .calendar_events()
            .create(&CreateCalendarEventParams {
                calendar_id: 1,
                title: "Meeting".to_string(),
                starts_at: "2026-04-06".to_string(),
                ..CreateCalendarEventParams::default()
            })
            .await
            .unwrap_err();

        assert_eq!(refused.code(), hey_sdk::ErrorCode::Api, "{body}");
        assert_eq!(refused.http_status(), Some(201), "{body}");
        assert_eq!(refused.request_id(), Some("req-empty-doc"), "{body}");
    }
}

#[tokio::test]
async fn an_all_day_create_carries_no_clock_times_and_files_its_reminders_as_all_day_ones() {
    let server = MockServer::start().await;
    mock_create(
        &server,
        ResponseTemplate::new(201).set_body_json(
            json!({ "id": 100, "title": "Holiday", "type": "Calendar::Event", "all_day": true }),
        ),
    )
    .await;

    let recording = client(&server)
        .calendar_events()
        .create(&CreateCalendarEventParams {
            calendar_id: 1,
            title: "Holiday".to_string(),
            starts_at: "2026-04-06".to_string(),
            all_day: true,
            reminders: vec![Duration::from_secs(24 * 60 * 60)],
            ..CreateCalendarEventParams::default()
        })
        .await
        .unwrap();

    assert_eq!(recording.id, Some(100));
    assert_eq!(recording.all_day, Some(true));
    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[calendar_id]=1",
            "calendar_event[summary]=Holiday",
            "calendar_event[starts_at]=2026-04-06",
            "calendar_event[ends_at]=2026-04-06",
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
            "calendar_event[all_day]=1",
            "all_day_reminder_durations[]=86400",
        ]
    );
}

/// The deprecated single time zone names both ends, and carries the flag that makes HEY read
/// it.
#[tokio::test]
async fn one_time_zone_stands_in_for_both_ends() {
    let server = MockServer::start().await;
    mock_create(&server, ResponseTemplate::new(201).set_body_json(event())).await;

    client(&server)
        .calendar_events()
        .create(&CreateCalendarEventParams {
            calendar_id: 1,
            title: "Meeting".to_string(),
            starts_at: "2026-04-06".to_string(),
            start_time: "10:00".to_string(),
            end_time: "11:00".to_string(),
            time_zone: "America/New_York".to_string(),
            ..CreateCalendarEventParams::default()
        })
        .await
        .unwrap();

    let form = sent_form(&server).await;
    assert!(form.contains(&"calendar_event[set_time_zone]=1".to_string()));
    assert!(
        form.contains(&"calendar_event[starts_at_time_zone_name]=America/New_York".to_string())
    );
    assert!(form.contains(&"calendar_event[ends_at_time_zone_name]=America/New_York".to_string()));
}

#[tokio::test]
async fn a_create_carries_its_content_guests_countdown_and_recurrence() {
    let server = MockServer::start().await;
    mock_create(&server, ResponseTemplate::new(201).set_body_json(event())).await;

    client(&server)
        .calendar_events()
        .create(&CreateCalendarEventParams {
            calendar_id: 1,
            title: "Quarterly roadmap review".to_string(),
            starts_at: "2026-09-10".to_string(),
            all_day: true,
            content: EventContent {
                notes: "<div>Bring the <strong>roadmap</strong>.</div>".to_string(),
                location: "Meeting Room 2".to_string(),
                link: Some("https://meet.google.com/abc-defg-hij".to_string()),
                entry_id: Some(884_213),
            },
            attendees: Some(vec![
                "marta.kowalska@example.com".to_string(),
                "yusuf.demir@example.org".to_string(),
            ]),
            highlighted: Some(true),
            countdown: Countdown {
                value: 2,
                unit: CountdownUnit::Weeks,
            },
            repeat: Some(Repeat {
                frequency: RepeatFrequency::EveryOtherWeek,
                until: Some(RepeatUntil::Date),
                until_date: Date::new(2026, 12, 18),
                count: Some(9),
            }),
            ..CreateCalendarEventParams::default()
        })
        .await
        .unwrap();

    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[calendar_id]=1",
            "calendar_event[summary]=Quarterly roadmap review",
            "calendar_event[starts_at]=2026-09-10",
            "calendar_event[ends_at]=2026-09-10",
            "calendar_event[description]=<div>Bring the <strong>roadmap</strong>.</div>",
            "calendar_event[location]=Meeting Room 2",
            "calendar_event[url]=https://meet.google.com/abc-defg-hij",
            "calendar_event[entry_id]=884213",
            "calendar_event[attendance_email_addresses][]=marta.kowalska@example.com",
            "calendar_event[attendance_email_addresses][]=yusuf.demir@example.org",
            "calendar_event[highlighted]=1",
            "calendar_event[highlight_id]=",
            "countdown_interval_duration_value=2",
            "countdown_interval_duration_unit=604800",
            "repeat_frequency=every_other_week",
            "calendar_recurrence_schedule[recurs_until_type]=date",
            "calendar_recurrence_schedule[recurs_until_date]=2026-12-18",
            "calendar_event[all_day]=1",
        ]
    );
}

#[tokio::test]
async fn an_update_answers_the_recording_it_wrote() {
    let server = MockServer::start().await;
    mock_update(
        &server,
        ResponseTemplate::new(200).set_body_json(
            json!({ "id": 99, "title": "Updated Meeting", "type": "Calendar::Event" }),
        ),
    )
    .await;

    let recording = client(&server)
        .calendar_events()
        .update_event(
            99,
            &UpdateCalendarEventParams {
                title: Some("Updated Meeting".to_string()),
                ..UpdateCalendarEventParams::default()
            },
        )
        .await
        .unwrap();

    assert_eq!(recording.id, Some(99));
    assert_eq!(recording.title.as_deref(), Some("Updated Meeting"));
    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[summary]=Updated Meeting",
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
        ]
    );
}

/// The `.json` update answers a 200 with the recording; a redirect is an error.
#[tokio::test]
async fn an_update_that_redirects_is_an_error() {
    let server = MockServer::start().await;
    mock_update(
        &server,
        ResponseTemplate::new(302).insert_header("Location", "/calendar/events/99"),
    )
    .await;

    let refused = client(&server)
        .calendar_events()
        .update_event(
            99,
            &UpdateCalendarEventParams {
                title: Some("Updated Meeting".to_string()),
                ..UpdateCalendarEventParams::default()
            },
        )
        .await
        .unwrap_err();

    assert_eq!(refused.http_status(), Some(302));
    assert_eq!(server.received_requests().await.unwrap().len(), 1);
}

/// HEY defaults all four content fields to nothing on every write, so an update that only
/// means to move an event still has to say what its notes are.
#[tokio::test]
async fn an_update_sends_the_whole_content_every_time() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update_event(
            99,
            &UpdateCalendarEventParams {
                starts_at: Some("2026-09-11".to_string()),
                ..UpdateCalendarEventParams::default()
            },
        )
        .await
        .unwrap();

    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[starts_at]=2026-09-11",
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
        ]
    );
}

/// An all-day update carries dates without clock times, matching an all-day create.
#[tokio::test]
async fn an_all_day_update_omits_the_clock_times() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update_event(
            99,
            &UpdateCalendarEventParams {
                title: Some("Sarah's birthday".to_string()),
                starts_at: Some("2026-09-02".to_string()),
                ends_at: Some("2026-09-02".to_string()),
                all_day: Some(true),
                start_time: Some(String::new()),
                end_time: Some(String::new()),
                ..UpdateCalendarEventParams::default()
            },
        )
        .await
        .unwrap();

    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[summary]=Sarah's birthday",
            "calendar_event[starts_at]=2026-09-02",
            "calendar_event[ends_at]=2026-09-02",
            "calendar_event[all_day]=1",
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
        ]
    );
}

/// HEY reads the reminder list matching the event's all-day flag as it stands after the
/// write, and unschedules every reminder when that list is absent. An update that leaves the
/// flag alone cannot know which list that is, so it sends both; the one HEY does not read is
/// ignored.
#[tokio::test]
async fn an_update_that_leaves_all_day_alone_files_its_reminders_under_both_lists() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update_event(99, &reminders_only(None))
        .await
        .unwrap();

    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
            "all_day_reminder_durations[]=600",
            "all_day_reminder_durations[]=86400",
            "timed_reminder_durations[]=600",
            "timed_reminder_durations[]=86400",
        ]
    );
}

#[tokio::test]
async fn an_update_that_makes_the_event_all_day_files_its_reminders_as_all_day_ones() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update_event(99, &reminders_only(Some(true)))
        .await
        .unwrap();

    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[all_day]=1",
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
            "all_day_reminder_durations[]=600",
            "all_day_reminder_durations[]=86400",
        ]
    );
}

#[tokio::test]
async fn an_update_that_makes_the_event_timed_files_its_reminders_as_timed_ones() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update_event(99, &reminders_only(Some(false)))
        .await
        .unwrap();

    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[all_day]=0",
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
            "timed_reminder_durations[]=600",
            "timed_reminder_durations[]=86400",
        ]
    );
}

/// An update naming two reminders and nothing else but the all-day flag.
fn reminders_only(all_day: Option<bool>) -> UpdateCalendarEventParams {
    UpdateCalendarEventParams {
        all_day,
        reminders: vec![Duration::from_secs(600), Duration::from_secs(86400)],
        ..UpdateCalendarEventParams::default()
    }
}

/// An event can start in one zone and finish in another, which is what a flight is.
#[tokio::test]
async fn an_event_can_start_in_one_zone_and_finish_in_another() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update_event(
            99,
            &UpdateCalendarEventParams {
                start_time_zone: Some("Europe/Zagreb".to_string()),
                end_time_zone: Some("America/New_York".to_string()),
                ..UpdateCalendarEventParams::default()
            },
        )
        .await
        .unwrap();

    let form = sent_form(&server).await;
    assert!(form.contains(&"calendar_event[set_time_zone]=1".to_string()));
    assert!(form.contains(&"calendar_event[starts_at_time_zone_name]=Europe/Zagreb".to_string()));
    assert!(form.contains(&"calendar_event[ends_at_time_zone_name]=America/New_York".to_string()));
}

/// Empty zones say the times are UTC, and put the event back to having no zones of its own.
#[tokio::test]
async fn clearing_the_zones_sends_the_flag_off_and_names_neither_end() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update_event(
            99,
            &UpdateCalendarEventParams {
                start_time_zone: Some(String::new()),
                end_time_zone: Some(String::new()),
                ..UpdateCalendarEventParams::default()
            },
        )
        .await
        .unwrap();

    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
            "calendar_event[set_time_zone]=0",
        ]
    );
}

/// Turning the circle off needs the empty `highlight_id`: without it HEY reads highlighted=0
/// as a request to build a highlight, which turns the circle on.
#[tokio::test]
async fn circling_and_uncircling_both_carry_the_empty_highlight_id() {
    for (circled, flag) in [(true, "1"), (false, "0")] {
        let server = MockServer::start().await;
        mock_update(&server, updated()).await;

        client(&server)
            .calendar_events()
            .update_event(
                99,
                &UpdateCalendarEventParams {
                    highlighted: Some(circled),
                    ..UpdateCalendarEventParams::default()
                },
            )
            .await
            .unwrap();

        let form = sent_form(&server).await;
        assert!(form.contains(&format!("calendar_event[highlighted]={flag}")));
        assert!(form.contains(&"calendar_event[highlight_id]=".to_string()));
    }
}

/// Nothing about the circle, the countdown, the guests or the recurrence goes out when
/// nobody asked: HEY reads each of those only when it is submitted, and an update that says
/// nothing must not change them.
#[tokio::test]
async fn an_update_that_asks_for_nothing_sends_only_the_content_it_has_to() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update_event(99, &UpdateCalendarEventParams::default())
        .await
        .unwrap();

    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
        ]
    );
}

/// A countdown with no unit named is counted in days, which is the web app's own default.
#[tokio::test]
async fn a_countdown_with_no_unit_is_counted_in_days() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update_event(
            99,
            &UpdateCalendarEventParams {
                countdown: Countdown {
                    value: 10,
                    ..Countdown::default()
                },
                ..UpdateCalendarEventParams::default()
            },
        )
        .await
        .unwrap();

    let form = sent_form(&server).await;
    assert!(form.contains(&"countdown_interval_duration_value=10".to_string()));
    assert!(form.contains(&"countdown_interval_duration_unit=86400".to_string()));
}

/// An empty guest list clears the roster, and needs a blank value on the wire to say so
/// since a form cannot carry an empty array.
#[tokio::test]
async fn an_empty_guest_list_goes_out_as_one_blank_address() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update_event(
            99,
            &UpdateCalendarEventParams {
                attendees: Some(Vec::new()),
                ..UpdateCalendarEventParams::default()
            },
        )
        .await
        .unwrap();

    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
            "calendar_event[attendance_email_addresses][]=",
        ]
    );
}

/// A count-limited recurrence sends the count and no until-date, since HEY reads only the
/// one matching the type.
#[tokio::test]
async fn a_count_limited_recurrence_names_no_until_date() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update_event(
            99,
            &UpdateCalendarEventParams {
                repeat: Some(Repeat {
                    frequency: RepeatFrequency::EveryWeekday,
                    until: Some(RepeatUntil::Count),
                    count: Some(12),
                    ..Repeat::default()
                }),
                ..UpdateCalendarEventParams::default()
            },
        )
        .await
        .unwrap();

    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
            "repeat_frequency=every_weekday",
            "calendar_recurrence_schedule[recurs_until_type]=count",
            "calendar_recurrence_schedule[recurs_count]=12",
        ]
    );
}

#[tokio::test]
async fn an_occurrence_update_names_the_day_and_keeps_the_series_repeating() {
    let server = MockServer::start().await;
    mock_occurrence_update(&server).await;
    let occurrence: OccurrenceId = "153688907_2026-08-21".parse().unwrap();

    let recording = client(&server)
        .calendar_events()
        .update_occurrence(
            &occurrence,
            OccurrenceScope::ThisOnly,
            &UpdateOccurrenceParams {
                title: Some("Summer Friday".to_string()),
                ..UpdateOccurrenceParams::default()
            },
        )
        .await
        .unwrap();

    assert_eq!(recording.id, Some(153_688_908));
    let requests = server.received_requests().await.unwrap();
    assert_eq!(
        requests[0].url.path(),
        "/calendar/events/153688907/occurrences/2026-08-21.json"
    );
    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[summary]=Summer Friday",
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
            "apply_to_future=0",
            "repeat_frequency=custom",
        ]
    );
}

/// Naming a recurrence on an occurrence update changes the series' schedule on purpose, and
/// the wider scope splits the series at this day.
#[tokio::test]
async fn an_occurrence_update_can_reschedule_the_series_from_this_day_on() {
    let server = MockServer::start().await;
    mock_occurrence_update(&server).await;
    let occurrence: OccurrenceId = "153688907_2026-08-21".parse().unwrap();

    client(&server)
        .calendar_events()
        .update_occurrence(
            &occurrence,
            OccurrenceScope::ThisAndFollowing,
            &UpdateOccurrenceParams {
                start_time: Some("10:30".to_string()),
                repeat: Some(Repeat {
                    frequency: RepeatFrequency::EveryWeek,
                    ..Repeat::default()
                }),
                ..UpdateOccurrenceParams::default()
            },
        )
        .await
        .unwrap();

    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[starts_at_time]=10:30:00",
            "calendar_event[description]=",
            "calendar_event[location]=",
            "calendar_event[url]=",
            "calendar_event[entry_id]=",
            "repeat_frequency=every_week",
            "apply_to_future=1",
        ]
    );
}

/// HEY makes a "this and following" edit by recording a new series, and then renders the
/// occurrence the request addressed. When that day was never realized HEY never saved it, so
/// the answer's id is `null`. The edit was made: the update is a success, read with no id, not
/// an API error that invites sending the edit again.
#[tokio::test]
async fn an_occurrence_update_answered_with_an_unsaved_occurrence_is_a_success() {
    let server = MockServer::start().await;
    Mock::given(method("PATCH"))
        .and(path(
            "/calendar/events/153688907/occurrences/2026-08-21.json",
        ))
        .respond_with(ResponseTemplate::new(200).set_body_json(unsaved_occurrence()))
        .mount(&server)
        .await;
    let occurrence: OccurrenceId = "153688907_2026-08-21".parse().unwrap();

    let recording = client(&server)
        .calendar_events()
        .update_occurrence(
            &occurrence,
            OccurrenceScope::ThisAndFollowing,
            &UpdateOccurrenceParams {
                start_time: Some("10:30".to_string()),
                ..UpdateOccurrenceParams::default()
            },
        )
        .await
        .unwrap();

    assert_eq!(recording.id, None);
    assert_eq!(recording.r#type, "Calendar::Event");
    assert_eq!(
        recording.occurrence_id.as_deref(),
        Some("153688907_2026-08-21")
    );
}

/// Only an explicit `null` id with its type is an unsaved occurrence. An answer that leaves
/// the id out, writes it as 0 or names no type is still no recording.
#[tokio::test]
async fn an_occurrence_update_answered_with_no_recording_is_still_an_error() {
    for body in [
        json!({}),
        json!({ "type": "Calendar::Event" }),
        json!({ "id": 0, "type": "Calendar::Event" }),
        json!({ "id": null, "type": "" }),
        json!({ "id": null }),
        Value::Null,
    ] {
        let server = MockServer::start().await;
        Mock::given(method("PATCH"))
            .and(path(
                "/calendar/events/153688907/occurrences/2026-08-21.json",
            ))
            .respond_with(
                ResponseTemplate::new(200)
                    .insert_header("X-Request-Id", "req-occurrence-doc")
                    .set_body_json(body.clone()),
            )
            .mount(&server)
            .await;
        let occurrence: OccurrenceId = "153688907_2026-08-21".parse().unwrap();

        let refused = client(&server)
            .calendar_events()
            .update_occurrence(
                &occurrence,
                OccurrenceScope::ThisAndFollowing,
                &UpdateOccurrenceParams::default(),
            )
            .await
            .unwrap_err();

        assert_eq!(refused.code(), hey_sdk::ErrorCode::Api, "{body}");
        assert_eq!(refused.http_status(), Some(200), "{body}");
        assert_eq!(refused.request_id(), Some("req-occurrence-doc"), "{body}");
    }
}

/// The occurrence HEY renders after an edit that left the day unrealized, as it renders a
/// recording it has not saved.
fn unsaved_occurrence() -> Value {
    json!({
        "id": null,
        "parent_id": 153_688_907,
        "title": "Standup",
        "all_day": false,
        "recurring": false,
        "starts_at": "2026-08-21T16:30:00Z",
        "ends_at": "2026-08-21T17:00:00Z",
        "type": "Calendar::Event",
        "occurrence_id": "153688907_2026-08-21"
    })
}

/// The delete asks for the JSON representation HEY serves it in — the `.json` path with a
/// JSON `Accept` — rather than the redirect its web form answers with.
#[tokio::test]
async fn deleting_an_event_asks_for_json() {
    let server = MockServer::start().await;
    Mock::given(method("DELETE"))
        .and(path("/calendar/events/99.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;

    client(&server).calendar_events().delete(99).await.unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests[0].headers["accept"], "application/json");
}

/// A zero entry id names no entry, so it goes out blank rather than as `0` — which HEY
/// would look up and refuse.
#[tokio::test]
async fn a_zero_entry_id_attaches_nothing_rather_than_entry_zero() {
    let server = MockServer::start().await;
    mock_create(&server, ResponseTemplate::new(201).set_body_json(event())).await;

    client(&server)
        .calendar_events()
        .create(&CreateCalendarEventParams {
            calendar_id: 21,
            title: "Standup".to_string(),
            starts_at: "2026-09-02".to_string(),
            all_day: true,
            content: EventContent {
                entry_id: Some(0),
                ..EventContent::default()
            },
            ..CreateCalendarEventParams::default()
        })
        .await
        .unwrap();

    let sent = sent_form(&server).await;
    assert!(
        sent.contains(&"calendar_event[entry_id]=".to_string()),
        "{sent:?}"
    );
}

#[tokio::test]
async fn only_the_wider_scope_asks_for_the_days_after_an_occurrence() {
    let server = MockServer::start().await;
    Mock::given(method("DELETE"))
        .and(path(
            "/calendar/events/153688907/occurrences/2026-08-21.json",
        ))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;
    let occurrence: OccurrenceId = "153688907_2026-08-21".parse().unwrap();
    let client = client(&server);

    client
        .calendar_events()
        .delete_occurrence_scoped(&occurrence, OccurrenceScope::ThisOnly)
        .await
        .unwrap();
    client
        .calendar_events()
        .delete_occurrence_scoped(&occurrence, OccurrenceScope::ThisAndFollowing)
        .await
        .unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests[0].url.query(), Some("apply_to_future=false"));
    assert_eq!(requests[1].url.query(), Some("apply_to_future=true"));
}

#[tokio::test]
async fn the_narrow_revision_carries_dates_without_clock_times_when_it_is_all_day() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update(
            99,
            &CalendarEventUpdate {
                title: Some("Sarah's birthday".to_string()),
                starts_at: Some("2026-09-02".to_string()),
                ends_at: Some("2026-09-02".to_string()),
                all_day: Some(true),
                start_time: Some("09:00".to_string()),
                end_time: Some("10:00".to_string()),
            },
        )
        .await
        .unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests[0].url.path(), "/calendar/events/99.json");
    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[summary]=Sarah's birthday",
            "calendar_event[starts_at]=2026-09-02",
            "calendar_event[ends_at]=2026-09-02",
            "calendar_event[all_day]=1",
        ]
    );
}

#[tokio::test]
async fn the_narrow_revision_carries_the_clock_times_to_the_second() {
    let server = MockServer::start().await;
    mock_update(&server, updated()).await;

    client(&server)
        .calendar_events()
        .update(
            99,
            &CalendarEventUpdate {
                all_day: Some(false),
                start_time: Some("09:00".to_string()),
                end_time: Some("10:30".to_string()),
                ..CalendarEventUpdate::default()
            },
        )
        .await
        .unwrap();

    assert_eq!(
        sent_form(&server).await,
        [
            "calendar_event[all_day]=0",
            "calendar_event[starts_at_time]=09:00:00",
            "calendar_event[ends_at_time]=10:30:00",
        ]
    );
}

#[test]
fn occurrence_ids_round_trip() {
    let occurrence: OccurrenceId = "153688907_2026-08-21".parse().unwrap();

    assert_eq!(occurrence.event_id, 153_688_907);
    assert_eq!(occurrence.date, Date::new(2026, 8, 21).unwrap());
    assert_eq!(occurrence.to_string(), "153688907_2026-08-21");
}

#[test]
fn an_unreadable_occurrence_id_is_refused() {
    for source in [
        "",
        "153688907",
        "153688907_",
        "153688907_2026-08",
        "153688907_2026-13-40",
        "153688907_20260821",
        "_2026-08-21",
        "0_2026-08-21",
        "summer_2026-08-21",
        "153688907_2026-08-21_extra",
    ] {
        assert!(
            source.parse::<OccurrenceId>().is_err(),
            "{source:?} was accepted as an occurrence id"
        );
    }
}

#[test]
fn occurrence_scopes_read_back_from_their_names() {
    assert_eq!(
        "this_event".parse::<OccurrenceScope>().unwrap(),
        OccurrenceScope::ThisOnly
    );
    assert_eq!(
        "this_and_following".parse::<OccurrenceScope>().unwrap(),
        OccurrenceScope::ThisAndFollowing
    );
    assert!("everything".parse::<OccurrenceScope>().is_err());
}

async fn mock_create(server: &MockServer, answer: ResponseTemplate) {
    Mock::given(method("POST"))
        .and(path("/calendar/events.json"))
        .respond_with(answer)
        .mount(server)
        .await;
}

async fn mock_update(server: &MockServer, answer: ResponseTemplate) {
    Mock::given(method("PATCH"))
        .and(path("/calendar/events/99.json"))
        .respond_with(answer)
        .mount(server)
        .await;
}

async fn mock_occurrence_update(server: &MockServer) {
    Mock::given(method("PATCH"))
        .and(path(
            "/calendar/events/153688907/occurrences/2026-08-21.json",
        ))
        .respond_with(
            ResponseTemplate::new(200)
                .set_body_json(json!({ "id": 153_688_908, "type": "Calendar::Event" })),
        )
        .mount(server)
        .await;
}

fn updated() -> ResponseTemplate {
    ResponseTemplate::new(200).set_body_json(json!({ "id": 99, "type": "Calendar::Event" }))
}

fn event() -> Value {
    json!({
        "id": 99,
        "title": "Meeting",
        "type": "Calendar::Event",
        "all_day": false,
        "starts_at": "2026-04-06T14:00:00Z",
        "ends_at": "2026-04-06T15:00:00Z",
        "calendar": { "id": 1, "name": "David Heinemeier Hansson" }
    })
}

/// The form the one request carried, as `name=value` in the order it was written: the
/// repeated keys and the empty values both matter to HEY, and neither survives a map.
async fn sent_form(server: &MockServer) -> Vec<String> {
    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests.len(), 1);
    url::form_urlencoded::parse(&requests[0].body)
        .map(|(name, value)| format!("{name}={value}"))
        .collect()
}

fn rsvp(status: &str) -> hey_sdk::models::CalendarEventReply {
    hey_sdk::models::CalendarEventReply {
        status: status.to_string(),
        sender_email_address: "jason@example.com".to_string(),
    }
}

async fn answer_rsvp(server: &MockServer, answer: ResponseTemplate) {
    Mock::given(method("POST"))
        .and(path("/calendar/events/91/outbound_replies.json"))
        .respond_with(answer)
        .mount(server)
        .await;
    // A followed redirect would land here, and an event a decline deleted would read as a 404.
    Mock::given(method("GET"))
        .respond_with(ResponseTemplate::new(404))
        .mount(server)
        .await;
}

#[tokio::test]
async fn an_rsvp_is_the_redirect_to_the_event_or_to_the_calendar_not_followed() {
    for (status, location, deleted) in [
        (302, "/calendar/events/91", false),
        (303, "https://app.hey.com/calendar/events/91", false),
        (302, "https://app.hey.com/calendar/events", true),
    ] {
        let server = MockServer::start().await;
        answer_rsvp(
            &server,
            ResponseTemplate::new(status).insert_header("Location", location),
        )
        .await;

        let answer = client(&server)
            .calendar_events()
            .reply_to_calendar_event(91, &rsvp("declined"))
            .await
            .unwrap();

        assert_eq!(answer, deleted, "{location}");
        let requests = server.received_requests().await.unwrap();
        assert_eq!(requests.len(), 1, "{location}");
        let body: Value = serde_json::from_slice(&requests[0].body).unwrap();
        assert_eq!(
            body,
            json!({ "calendar_event_outbound_reply": { "status": "declined", "sender_email_address": "jason@example.com" } })
        );
    }
}

#[tokio::test]
async fn an_rsvp_redirected_anywhere_else_replied_to_nothing() {
    for (location, says) in [
        ("/accounts/5/family_reactivations/new", "family organizer"),
        ("/calendar/events/92", "neither the event nor the calendar"),
        (
            "/calendar/events/91/edit",
            "neither the event nor the calendar",
        ),
        ("/somewhere/else", "neither the event nor the calendar"),
    ] {
        let server = MockServer::start().await;
        answer_rsvp(
            &server,
            ResponseTemplate::new(303)
                .insert_header("Location", location)
                .insert_header("X-Request-Id", "req-1"),
        )
        .await;

        let error = client(&server)
            .calendar_events()
            .reply_to_calendar_event(91, &rsvp("accepted"))
            .await
            .unwrap_err();

        assert_eq!(error.code(), hey_sdk::ErrorCode::Api, "{location}");
        assert_eq!(error.http_status(), Some(303), "{location}");
        assert!(!error.is_retryable(), "{location}");
        assert_eq!(error.request_id(), Some("req-1"), "{location}");
        assert!(error.to_string().contains(says), "{location}: {error}");
        let requests = server.received_requests().await.unwrap();
        assert_eq!(requests.len(), 1, "{location}");
        // The reply is a keyed create, and its error names the key it went out with
        // (`Response::answer_error`).
        let sent = requests[0]
            .headers
            .get("idempotency-key")
            .map(|key| key.to_str().unwrap());
        assert!(sent.is_some(), "{location}");
        assert_eq!(error.idempotency_key(), sent, "{location}");
    }
}

#[tokio::test]
async fn an_rsvp_surfaces_a_refusal_and_is_never_resent() {
    for (status, body, code) in [
        (
            403,
            json!({ "error": "insufficient_scope", "error_description": "The access token's scope does not cover this request.", "scope": "send read" }),
            hey_sdk::ErrorCode::Forbidden,
        ),
        (
            404,
            json!({ "error": "Not Found" }),
            hey_sdk::ErrorCode::NotFound,
        ),
        (503, json!({}), hey_sdk::ErrorCode::Api),
    ] {
        let server = MockServer::start().await;
        answer_rsvp(&server, ResponseTemplate::new(status).set_body_json(body)).await;

        let error = support::builder(&server)
            .max_retries(3)
            .build()
            .unwrap()
            .calendar_events()
            .reply_to_calendar_event(91, &rsvp("accepted"))
            .await
            .unwrap_err();

        assert_eq!(error.http_status(), Some(status));
        if status != 503 {
            assert_eq!(error.code(), code, "{status}");
        }
        assert_eq!(
            server.received_requests().await.unwrap().len(),
            1,
            "{status}"
        );
    }
}

#[test]
fn calendar_event_replied_reads_the_event_or_the_calendar() {
    use hey_sdk::services::calendar_event_replied;
    for (location, want) in [
        ("/calendar/events/91", Some(false)),
        ("https://app.hey.com/calendar/events/91", Some(false)),
        ("/calendar/events/91/", Some(false)),
        ("/calendar/events", Some(true)),
        ("/calendar/events/", Some(true)),
        ("/calendar/events/92", None),
        ("/calendar/events/91/edit", None),
        ("/calendar/events/abc", None),
        ("/calendar", None),
        ("/accounts/5/family_reactivations/new", None),
        ("", None),
    ] {
        assert_eq!(calendar_event_replied(location, 91), want, "{location}");
    }
}
