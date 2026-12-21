//! Wire-level tests for importing a calendar file and for answering or syncing one a message
//! carried: each answer is HEY's redirect, taken as the answer and never followed.

mod support;

use hey_sdk::services::{entry_ical_event_answered, ical_file_imported};
use serde_json::{Value, json};
use wiremock::matchers::{method, path, query_param};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::client;

fn reply(status: &str, calendar_id: Option<i64>) -> hey_sdk::models::EntryIcalEventReply {
    hey_sdk::models::EntryIcalEventReply {
        status: status.to_string(),
        sender_email_address: "jo@example.com".to_string(),
        calendar_id,
    }
}

async fn answer(server: &MockServer, route: &str, response: ResponseTemplate) {
    Mock::given(method("POST"))
        .and(path(route))
        .respond_with(response)
        .mount(server)
        .await;
    // A followed redirect would land here.
    Mock::given(method("GET"))
        .respond_with(ResponseTemplate::new(404))
        .mount(server)
        .await;
}

#[tokio::test]
async fn an_import_is_the_redirect_to_the_calendars_weeks_not_followed() {
    for location in ["/calendar/weeks", "https://app.hey.com/calendar/weeks"] {
        let server = MockServer::start().await;
        answer(
            &server,
            "/calendar/ical/file_uploads.json",
            ResponseTemplate::new(302).insert_header("Location", location),
        )
        .await;

        client(&server)
            .calendars()
            .import_ical_file("signed-id", 5)
            .await
            .unwrap();

        let requests = server.received_requests().await.unwrap();
        assert_eq!(requests.len(), 1, "{location}");
        let body: Value = serde_json::from_slice(&requests[0].body).unwrap();
        assert_eq!(
            body,
            json!({ "calendar_ical_upload_file": { "ical_file": "signed-id", "destination_calendar_id": 5 } })
        );
    }
}

#[tokio::test]
async fn a_reply_and_a_sync_are_the_redirect_to_the_calendar_file_not_followed() {
    let server = MockServer::start().await;
    answer(
        &server,
        "/entries/7/ical_events/31/outbound_replies.json",
        ResponseTemplate::new(302).insert_header("Location", "/entries/7/ical_events/31"),
    )
    .await;
    Mock::given(method("POST"))
        .and(path("/entries/7/ical_events/31/sync.json"))
        .and(query_param("calendar_id", "5"))
        .respond_with(
            ResponseTemplate::new(303)
                .insert_header("Location", "https://app.hey.com/entries/7/ical_events/31"),
        )
        .mount(&server)
        .await;

    let events = client(&server);
    events
        .calendar_events()
        .reply_to_entry_ical_event(7, 31, &reply("accepted", Some(5)))
        .await
        .unwrap();
    events
        .calendar_events()
        .sync_entry_ical_event(7, 31, Some(5))
        .await
        .unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(requests.len(), 2);
    let body: Value = serde_json::from_slice(&requests[0].body).unwrap();
    assert_eq!(
        body,
        json!({ "calendar_event_outbound_reply": { "status": "accepted", "sender_email_address": "jo@example.com", "calendar_id": 5 } })
    );
}

#[tokio::test]
async fn a_calendar_write_redirected_anywhere_else_did_nothing() {
    for (location, says) in [
        ("/accounts/5/family_reactivations/new", "family organizer"),
        ("/entries/8/ical_events/31", "is known to be"),
        ("/calendar/weeks/2026-12-07", "is known to be"),
    ] {
        let server = MockServer::start().await;
        let redirect = ResponseTemplate::new(303)
            .insert_header("Location", location)
            .insert_header("X-Request-Id", "req-1");
        answer(
            &server,
            "/calendar/ical/file_uploads.json",
            redirect.clone(),
        )
        .await;
        answer(
            &server,
            "/entries/7/ical_events/31/outbound_replies.json",
            redirect.clone(),
        )
        .await;
        answer(&server, "/entries/7/ical_events/31/sync.json", redirect).await;

        let hey = client(&server);
        let errors = [
            hey.calendars()
                .import_ical_file("signed-id", 5)
                .await
                .unwrap_err(),
            hey.calendar_events()
                .reply_to_entry_ical_event(7, 31, &reply("declined", None))
                .await
                .unwrap_err(),
            hey.calendar_events()
                .sync_entry_ical_event(7, 31, None)
                .await
                .unwrap_err(),
        ];
        let requests = server.received_requests().await.unwrap();
        assert_eq!(requests.len(), 3);
        for (error, request) in errors.iter().zip(&requests) {
            assert_eq!(error.code(), hey_sdk::ErrorCode::Api, "{location}");
            assert_eq!(error.http_status(), Some(303), "{location}");
            assert!(!error.is_retryable(), "{location}");
            assert_eq!(error.request_id(), Some("req-1"), "{location}");
            assert!(error.to_string().contains(says), "{location}: {error}");
            // Each is a keyed create, and its error names the key it went out with
            // (`Response::answer_error`).
            let sent = request
                .headers
                .get("idempotency-key")
                .map(|key| key.to_str().unwrap());
            assert!(sent.is_some(), "{location}: {}", request.url);
            assert_eq!(error.idempotency_key(), sent, "{location}: {}", request.url);
        }
    }
}

#[tokio::test]
async fn a_reply_to_a_calendar_file_is_never_resent() {
    let server = MockServer::start().await;
    answer(
        &server,
        "/entries/7/ical_events/31/outbound_replies.json",
        ResponseTemplate::new(503),
    )
    .await;

    let error = support::builder(&server)
        .max_retries(3)
        .build()
        .unwrap()
        .calendar_events()
        .reply_to_entry_ical_event(7, 31, &reply("accepted", None))
        .await
        .unwrap_err();

    assert_eq!(error.http_status(), Some(503));
    assert_eq!(server.received_requests().await.unwrap().len(), 1);
}

#[test]
fn the_locations_those_writes_answer_with_read_as_they_should() {
    assert!(ical_file_imported("/calendar/weeks"));
    assert!(ical_file_imported("https://app.hey.com/calendar/weeks/"));
    for location in [
        "",
        "/calendar",
        "/calendar/weeks/2026-12-07",
        "/accounts/5/family_reactivations/new",
    ] {
        assert!(!ical_file_imported(location), "{location}");
    }
    assert!(entry_ical_event_answered(
        "/entries/7/ical_events/31",
        7,
        31
    ));
    assert!(entry_ical_event_answered(
        "https://app.hey.com/entries/7/ical_events/31",
        7,
        31
    ));
    for location in [
        "",
        "/entries/8/ical_events/31",
        "/entries/7/ical_events/32",
        "/entries/7/ical_events/31/edit",
        "/entries/7/ical_events",
    ] {
        assert!(!entry_ical_event_answered(location, 7, 31), "{location}");
    }
}
