//! Wire-level tests for the operations HEY's native apps call: the family plan, the storefront,
//! a message's calendar files, note typing and send again. Several answer JSON only to a
//! HEY-Native User-Agent, so those tests send one and check it went out.

mod support;

use hey_sdk::ErrorCode;
use hey_sdk::models::{AttendanceStatus, CalendarKind, FamilyRelationKind, IcalEventState};
use hey_sdk::services::calendar_events::ListEntryIcalEventsParams;
use serde_json::{Value, json};
use wiremock::matchers::{method, path, query_param, query_param_is_missing};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::{builder, client};

/// A HEY-Native User-Agent, as haystack's `ApplicationPlatform::HeyNative` reads one.
fn native_user_agent() -> String {
    format!(
        "HEY-Native/2.0.1 (Email; iOS; build 318) {}",
        hey_sdk::version::default_user_agent()
    )
}

fn ical_event(id: i64, state: &str) -> Value {
    json!({
        "id": id, "entry_id": 7, "method": "REQUEST", "invitation": true, "state": state,
        "summary": "Lunch", "starts_at": "2026-12-12T12:00:00Z", "ends_at": "2026-12-12T13:00:00Z",
        "all_day": false, "organizer": { "email_address": "ann@example.com", "name": "Ann" },
        "attendees": [
            { "email_address": "ann@example.com", "name": "Ann", "status": "accepted" },
            { "email_address": "me@hey.com", "name": "Me", "status": "needs_action" }
        ],
        "calendars": [
            { "id": 5, "name": "Home", "color": "blue", "kind": "normal" },
            { "id": 6, "name": null, "color": null, "kind": "maybe" }
        ],
        "calendar_id": 5
    })
}

/// The family plan answers JSON only to a HEY-Native app; the SDK's own User-Agent would get
/// the web's redirect.
#[tokio::test]
async fn the_family_is_read_as_the_native_app_says() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/accounts/42/families.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "organizer": true, "open_slots": 3,
            "relations": [
                { "kind": "membership", "organizer": true, "account_name": "Jo", "email_address": "jo@hey.com" },
                { "kind": "invitation", "organizer": false, "account_name": null, "email_address": "sam@example.com" },
                { "kind": "guardianship", "organizer": false, "account_name": "Kit", "email_address": "kit@hey.com" }
            ]
        })))
        .expect(1)
        .mount(&server)
        .await;
    let client = builder(&server)
        .user_agent(native_user_agent())
        .build()
        .unwrap();

    let family = client.accounts().get_family(42).await.unwrap();

    let requests = server.received_requests().await.unwrap();
    assert_eq!(
        requests[0]
            .headers
            .get("user-agent")
            .unwrap()
            .to_str()
            .unwrap(),
        native_user_agent()
    );
    assert!(family.organizer);
    assert_eq!(family.open_slots, 3);
    assert_eq!(family.relations[0].kind, FamilyRelationKind::Membership);
    assert_eq!(family.relations[1].kind, FamilyRelationKind::Invitation);
    assert_eq!(
        family.relations[1].account_name, None,
        "an invitation to an address with no account"
    );
    assert_eq!(
        family.relations[2].kind.as_str(),
        "guardianship",
        "a kind HEY adds later still reads"
    );
    assert!(!family.relations[2].kind.is_known());
    assert_eq!(family.relations[0].email_address.expose(), "jo@hey.com");
    assert!(!format!("{:?}", family.relations[0]).contains("jo@hey.com"));
}

/// With the native User-Agent, an account in no family is HEY's 404 and a refused account its
/// 403; neither is sent again.
#[tokio::test]
async fn a_native_apps_family_refusals_are_not_found_and_forbidden() {
    for (status, code) in [(404, ErrorCode::NotFound), (403, ErrorCode::Forbidden)] {
        let server = MockServer::start().await;
        Mock::given(method("GET"))
            .and(path("/accounts/42/families.json"))
            .respond_with(ResponseTemplate::new(status).set_body_json(json!({ "error": "no" })))
            .mount(&server)
            .await;
        let client = builder(&server)
            .user_agent(native_user_agent())
            .build()
            .unwrap();

        let refused = client.accounts().get_family(42).await.unwrap_err();

        assert_eq!(refused.code(), code, "{status}");
        assert_eq!(refused.http_status(), Some(status), "{status}");
        assert_eq!(
            server.received_requests().await.unwrap().len(),
            1,
            "{status}"
        );
    }
}

/// The storefront's address carries a sign-in token: it is handed over whole, and never
/// printed.
#[tokio::test]
async fn the_storefront_address_is_handed_over_but_never_printed() {
    let server = MockServer::start().await;
    let url = "https://app.hey.com/storefront/trial_upgrade/new?token=secret";
    Mock::given(method("GET"))
        .and(path("/storefront/users/1000/location.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({ "url": url })))
        .expect(1)
        .mount(&server)
        .await;

    let location = client(&server)
        .identity()
        .get_storefront_location(1000)
        .await
        .unwrap();

    assert_eq!(location.url.expose(), url);
    assert!(!format!("{location:?}").contains("secret"), "{location:?}");
}

/// The storefront refuses a token whose client does not stand in for the person's browser
/// (the macOS app's, the CLI's), whatever the User-Agent: Forbidden, unretried.
#[tokio::test]
async fn the_storefront_refusing_a_token_is_forbidden() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/storefront/users/1000/location.json"))
        .respond_with(ResponseTemplate::new(403))
        .expect(1)
        .mount(&server)
        .await;
    let client = builder(&server)
        .user_agent("HEY-Native/2.0.1 (Suite; macOS; build 12)")
        .build()
        .unwrap();

    let refused = client
        .identity()
        .get_storefront_location(1000)
        .await
        .unwrap_err();

    assert_eq!(refused.code(), ErrorCode::Forbidden);
}

/// HEY pages a message's calendar files 50 at a time, the next page named in the Link header.
#[tokio::test]
async fn a_messages_calendar_files_are_paged_by_the_link_header() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/entries/7/ical_events.json"))
        .and(query_param("recently_selected_calendar_id", "5"))
        .and(query_param_is_missing("page"))
        .respond_with(
            ResponseTemplate::new(200)
                .insert_header(
                    "Link",
                    r#"</entries/7/ical_events.json?recently_selected_calendar_id=5&page=2>; rel="next""#,
                )
                .set_body_json(json!([ical_event(1, "not_on_calendar")])),
        )
        .expect(1)
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/entries/7/ical_events.json"))
        .and(query_param("recently_selected_calendar_id", "5"))
        .and(query_param("page", "2"))
        .respond_with(
            ResponseTemplate::new(200).set_body_json(json!([ical_event(2, "rsvp_pending")])),
        )
        .expect(1)
        .mount(&server)
        .await;
    let client = client(&server);

    let first = client
        .calendar_events()
        .list_for_entry(
            7,
            &ListEntryIcalEventsParams {
                recently_selected_calendar_id: Some(5),
                page: None,
            },
        )
        .await
        .unwrap();
    let event = &first.value()[0];
    assert_eq!(first.value().len(), 1);
    assert_eq!(event.state, IcalEventState::NotOnCalendar);
    assert_eq!(event.attendees[1].status, AttendanceStatus::NeedsAction);
    assert_eq!(event.calendars[1].kind, CalendarKind::Maybe);
    assert_eq!(event.calendars[1].name, None);
    assert_eq!(event.calendar_id, Some(5));
    assert_eq!(first.next_page(), Some("2"));

    let second = client
        .calendar_events()
        .list_for_entry(
            7,
            &ListEntryIcalEventsParams {
                recently_selected_calendar_id: Some(5),
                page: first.next_page().map(str::to_string),
            },
        )
        .await
        .unwrap();
    assert_eq!(
        second.value()[0].state.as_str(),
        "rsvp_pending",
        "a state HEY adds later still reads"
    );
    assert_eq!(second.next_page(), None);
}

#[tokio::test]
async fn note_typing_posts_once_and_reads_no_body() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/contacts/88/note/typing.json"))
        .respond_with(ResponseTemplate::new(204))
        .expect(1)
        .mount(&server)
        .await;

    client(&server)
        .contacts()
        .create_note_typing(88)
        .await
        .unwrap();
}

/// Send again delivers mail, so a refusal and a 503 alike go out once.
#[tokio::test]
async fn send_entry_again_posts_once_whatever_hey_answers() {
    for (status, code) in [
        (204, None),
        (422, Some(ErrorCode::Validation)),
        (404, Some(ErrorCode::NotFound)),
        (503, Some(ErrorCode::Api)),
    ] {
        let server = MockServer::start().await;
        Mock::given(method("POST"))
            .and(path("/entries/9/redelivery.json"))
            .respond_with(ResponseTemplate::new(status))
            .mount(&server)
            .await;

        let sent = client(&server).entries().send_entry_again(9).await;

        assert_eq!(
            sent.as_ref().err().map(hey_sdk::Error::code),
            code,
            "{status}"
        );
        assert_eq!(
            server.received_requests().await.unwrap().len(),
            1,
            "{status}"
        );
    }
}
