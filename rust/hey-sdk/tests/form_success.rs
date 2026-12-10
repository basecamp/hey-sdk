//! Every hand-written form write takes only its own success answer as success.
//!
//! HEY answers a form write with a redirect to the next page, and its account guards
//! (inactive, closed, family reactivation, pending setup, suspended domain) answer a form
//! write with a 303 to an account page before the action runs (a `.json` write with a 404 or
//! a redirect). So each convenience declares the
//! answer that is its success — a 2xx document, or a redirect to its own destination — and any
//! other answer is an API error carrying HEY's status and request id, not followed.

mod support;

use std::future::Future;
use std::pin::Pin;
use std::sync::Arc;

use hey_sdk::services::{
    CalendarEventUpdate, CreateCalendarEventParams, CreateCollectionParams, CreateExtenzionParams,
    OccurrenceId, OccurrenceScope, UpdateCalendarEventParams, UpdateExtenzionParams,
    UpdateOccurrenceParams,
};
use hey_sdk::{Client, Error, ErrorCode};
use serde_json::json;
use wiremock::matchers::{any, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::{Outcomes, builder, client};

type Call = for<'a> fn(&'a Client) -> Pin<Box<dyn Future<Output = Result<(), Error>> + Send + 'a>>;

/// One hand-written form convenience and the answers HEY gives it.
struct FormWrite {
    name: &'static str,
    call: Call,
    /// The status HEY answers the write with when it goes through.
    success_status: u16,
    /// Where that answer redirects; `None` for a 2xx document.
    success: Option<&'static str>,
    /// Redirects that look like success but are not: another record's page, or the page an
    /// action sends a refusal to.
    elsewhere: &'static [&'static str],
    /// A write that makes a second request once the first succeeds, whose success has a test
    /// of its own.
    refusals_only: bool,
}

macro_rules! call {
    (|$client:ident| $body:expr) => {{
        fn call<'a>(
            $client: &'a Client,
        ) -> Pin<Box<dyn Future<Output = Result<(), Error>> + Send + 'a>> {
            Box::pin(async move { $body.map(|_| ()) })
        }
        call as Call
    }};
}

#[allow(clippy::too_many_lines)] // one row per convenience, as Go's table has
fn form_writes() -> Vec<FormWrite> {
    vec![
        FormWrite {
            name: "Snippets.create",
            call: call!(|c| c.snippets().create("Sig", "Thanks").await),
            success_status: 303,
            success: Some("/snippets"),
            elsewhere: &[],
            refusals_only: false,
        },
        FormWrite {
            name: "Snippets.update",
            call: call!(|c| c.snippets().update(7, "Sig", "").await),
            success_status: 303,
            success: Some("/snippets"),
            elsewhere: &["/snippets/7"],
            refusals_only: false,
        },
        FormWrite {
            name: "Snippets.delete",
            call: call!(|c| c.snippets().delete(7).await),
            success_status: 303,
            success: Some("/snippets"),
            elsewhere: &[],
            refusals_only: false,
        },
        FormWrite {
            name: "Collections.create",
            call: call!(|c| c
                .collections()
                .create(&CreateCollectionParams {
                    name: "Kitchen".to_string(),
                    ..CreateCollectionParams::default()
                })
                .await),
            success_status: 303,
            success: Some("/collections"),
            elsewhere: &["/collections/12"],
            refusals_only: false,
        },
        FormWrite {
            name: "Collections.delete",
            call: call!(|c| c.collections().delete(12).await),
            success_status: 303,
            success: Some("/collections"),
            elsewhere: &["/collections/12"],
            refusals_only: false,
        },
        FormWrite {
            name: "Collections.add_topic",
            call: call!(|c| c.collections().add_topic(41, 12).await),
            success_status: 303,
            success: Some("/topics/41"),
            elsewhere: &["/topics/42", "/topics/41/collecting/new"],
            refusals_only: false,
        },
        FormWrite {
            name: "Collections.remove_topic",
            call: call!(|c| c.collections().remove_topic(41, 12).await),
            success_status: 303,
            success: Some("/topics/41"),
            elsewhere: &["/topics/42"],
            refusals_only: false,
        },
        FormWrite {
            name: "Clips.create",
            call: call!(|c| c.clips().create(5512, "Tuesday").await),
            success_status: 200,
            success: None,
            elsewhere: &["/clips"],
            refusals_only: false,
        },
        FormWrite {
            name: "Clips.delete",
            call: call!(|c| c.clips().delete(9182).await),
            success_status: 200,
            success: None,
            elsewhere: &["/clips"],
            refusals_only: false,
        },
        FormWrite {
            name: "BulkReplies.undo",
            call: call!(|c| c.bulk_replies().undo(77).await),
            success_status: 303,
            success: Some("/bulk_replies/77?notice=Undone&native_undo=true"),
            elsewhere: &["/", "/bulk_replies/78"],
            refusals_only: false,
        },
        FormWrite {
            name: "Publications.unpublish",
            call: call!(|c| c.publications().unpublish(41).await),
            success_status: 303,
            success: Some("/topics/41"),
            elsewhere: &["/topics/42"],
            refusals_only: false,
        },
        FormWrite {
            name: "Workflows.create",
            call: call!(|c| c.workflows().create("Hiring", None).await),
            success_status: 303,
            success: Some("/workflows"),
            elsewhere: &[],
            refusals_only: false,
        },
        FormWrite {
            name: "Workflows.update",
            call: call!(|c| c.workflows().update(8801, "Hiring").await),
            success_status: 303,
            success: Some("/workflows/8801"),
            elsewhere: &["/workflows/8802", "/workflows"],
            refusals_only: false,
        },
        FormWrite {
            name: "Workflows.delete",
            call: call!(|c| c.workflows().delete(8801).await),
            success_status: 303,
            success: Some("/workflows"),
            elsewhere: &[],
            refusals_only: false,
        },
        FormWrite {
            name: "Workflows.create_stage",
            call: call!(|c| c.workflows().create_stage(8801).await),
            success_status: 204,
            success: None,
            elsewhere: &["/workflows/8801"],
            refusals_only: false,
        },
        FormWrite {
            name: "Workflows.update_stage",
            call: call!(|c| c.workflows().update_stage(8801, 5512, "Applied").await),
            success_status: 303,
            success: Some("/workflows/8801/stages/5512"),
            elsewhere: &["/workflows/8801/stages/5513", "/workflows/8802/stages/5512"],
            refusals_only: false,
        },
        FormWrite {
            name: "Workflows.delete_stage",
            call: call!(|c| c.workflows().delete_stage(8801, 5512).await),
            success_status: 204,
            success: None,
            elsewhere: &["/workflows/8801"],
            refusals_only: false,
        },
        FormWrite {
            name: "Workflows.move_topic_to_stage",
            call: call!(|c| c.workflows().move_topic_to_stage(41, 8801, 5512).await),
            success_status: 303,
            success: Some("/topics/41/workflows"),
            elsewhere: &["/topics/42/workflows", "/topics/41"],
            refusals_only: false,
        },
        FormWrite {
            name: "Workflows.unstage_topic",
            call: call!(|c| c.workflows().unstage_topic(41, 8801).await),
            success_status: 303,
            success: Some("/topics/41/workflows"),
            elsewhere: &["/topics/42/workflows", "/topics/42"],
            refusals_only: false,
        },
        FormWrite {
            name: "Workflows.unstage_topic on a mobile app",
            call: call!(|c| c.workflows().unstage_topic(41, 8801).await),
            success_status: 303,
            success: Some("/topics/41"),
            elsewhere: &[],
            refusals_only: false,
        },
        FormWrite {
            name: "TimeTracks.create_category",
            call: call!(|c| c.time_tracks().create_category("Deep work").await),
            success_status: 303,
            success: Some("/calendar/time_tracks/categories"),
            elsewhere: &[],
            refusals_only: false,
        },
        FormWrite {
            name: "TimeTracks.update_category",
            call: call!(|c| c.time_tracks().update_category(31, "Deep work").await),
            success_status: 303,
            success: Some("/calendar/time_tracks/categories/31"),
            elsewhere: &[
                "/calendar/time_tracks/categories/32",
                "/calendar/time_tracks/categories",
            ],
            refusals_only: false,
        },
        FormWrite {
            name: "TimeTracks.delete_category",
            call: call!(|c| c.time_tracks().delete_category(31).await),
            success_status: 303,
            success: Some("/calendar/time_tracks/categories"),
            elsewhere: &[],
            refusals_only: false,
        },
        FormWrite {
            name: "World.update_post",
            call: call!(|c| c.world().update_post("a1b2c3d4", "Hello", "").await),
            success_status: 303,
            success: Some("/world/posts/a1b2c3d4"),
            elsewhere: &["/world/posts/ffffffff"],
            refusals_only: false,
        },
        FormWrite {
            name: "World.delete_post",
            call: call!(|c| c.world().delete_post("a1b2c3d4").await),
            success_status: 303,
            success: Some("/world/lists/david"),
            elsewhere: &["/world/lists", "/world/posts/a1b2c3d4"],
            refusals_only: false,
        },
        FormWrite {
            name: "World.delete_post from a native app",
            call: call!(|c| c.world().delete_post("a1b2c3d4").await),
            success_status: 303,
            success: Some("/recede_historical_location"),
            elsewhere: &[
                "/recede_historical_location/1",
                "/resume_historical_location",
            ],
            refusals_only: false,
        },
        FormWrite {
            name: "World.import_subscribers",
            call: call!(|c| c
                .world()
                .import_subscribers("david@example.com", "subscribers.csv", b"email_address\n")
                .await),
            success_status: 303,
            success: Some("/world/lists/david@example.com/imports/12"),
            elsewhere: &["/world/lists/david@example.com/imports/new"],
            refusals_only: false,
        },
        FormWrite {
            name: "World.publish",
            call: call!(|c| c.world().publish("Hello", "World").await),
            success_status: 303,
            success: Some("/world/posts/a1b2c3d4"),
            elsewhere: &[
                "/messages/5/edit",
                "/topics/5?expanded_draft=6",
                "/world/posts/new",
                "/world/posts/A1B2C3D4",
            ],
            refusals_only: false,
        },
        FormWrite {
            name: "CalendarEvents.create",
            call: call!(|c| c
                .calendar_events()
                .create(&CreateCalendarEventParams {
                    calendar_id: 1,
                    title: "Standup".to_string(),
                    starts_at: "2026-04-06".to_string(),
                    all_day: true,
                    ..CreateCalendarEventParams::default()
                })
                .await),
            success_status: 201,
            success: None,
            elsewhere: &["/calendar/events/99"],
            refusals_only: false,
        },
        FormWrite {
            name: "CalendarEvents.update_event",
            call: call!(|c| c
                .calendar_events()
                .update_event(99, &UpdateCalendarEventParams::default())
                .await),
            success_status: 200,
            success: None,
            elsewhere: &["/calendar/events/99"],
            refusals_only: false,
        },
        FormWrite {
            name: "CalendarEvents.update",
            call: call!(|c| c
                .calendar_events()
                .update(99, &CalendarEventUpdate::default())
                .await),
            success_status: 200,
            success: None,
            elsewhere: &["/calendar/events/99"],
            refusals_only: false,
        },
        FormWrite {
            name: "CalendarEvents.update_occurrence",
            call: call!(|c| c
                .calendar_events()
                .update_occurrence(
                    &"99_2026-04-06".parse::<OccurrenceId>()?,
                    OccurrenceScope::ThisOnly,
                    &UpdateOccurrenceParams::default(),
                )
                .await),
            success_status: 200,
            success: None,
            elsewhere: &["/calendar/events/99", "/calendar/cover"],
            refusals_only: false,
        },
        FormWrite {
            name: "Extenzions.create",
            call: call!(|c| c
                .extenzions()
                .create(
                    1,
                    &CreateExtenzionParams {
                        name: "sales".to_string(),
                        ..CreateExtenzionParams::default()
                    },
                )
                .await),
            success_status: 201,
            success: None,
            elsewhere: &["/accounts/1/domains/extenzions"],
            refusals_only: false,
        },
        FormWrite {
            name: "Extenzions.update",
            call: call!(|c| c
                .extenzions()
                .update(
                    1,
                    99,
                    &UpdateExtenzionParams {
                        name: Some("sales".to_string()),
                        ..UpdateExtenzionParams::default()
                    },
                )
                .await),
            success_status: 200,
            success: None,
            elsewhere: &["/accounts/1/domains/extenzions/99"],
            refusals_only: false,
        },
        FormWrite {
            name: "Publications.publish",
            call: call!(|c| c.publications().publish(41).await),
            success_status: 303,
            success: Some("/topics/41/publication/edit"),
            elsewhere: &["/topics/41", "/topics/42/publication/edit"],
            refusals_only: true,
        },
        FormWrite {
            name: "Workflows.stage_topic",
            call: call!(|c| c.workflows().stage_topic(41, 8801, 5512).await),
            success_status: 303,
            success: Some("/topics/41/workflows"),
            elsewhere: &["/topics/42/workflows"],
            refusals_only: true,
        },
    ]
}

/// A server that answers every form write with `status` and `location`, and the identity
/// read a publish makes first with a default sender.
async fn form_write_server(status: u16, location: Option<&str>) -> MockServer {
    let server = MockServer::start().await;
    Mock::given(path("/identity.json"))
        .respond_with(
            ResponseTemplate::new(200)
                .set_body_json(json!({ "id": 1, "senders": [{ "id": 42, "default": true }] })),
        )
        .with_priority(1)
        .mount(&server)
        .await;
    let mut answer = ResponseTemplate::new(status).insert_header("X-Request-Id", "req-guarded");
    if let Some(location) = location {
        answer = answer.insert_header("Location", location);
    }
    if (200..300).contains(&status) && status != 204 {
        answer = answer.set_body_json(json!({
            "id": 99,
            "type": "Calendar::Event",
            "name": "sales",
            "app_url": "https://app.hey.com/contacts/4821",
        }));
    }
    Mock::given(any()).respond_with(answer).mount(&server).await;
    server
}

/// The writes the server saw, leaving out the identity read a publish makes first.
async fn writes(server: &MockServer) -> usize {
    server
        .received_requests()
        .await
        .unwrap()
        .iter()
        .filter(|request| request.url.path() != "/identity.json")
        .count()
}

fn assert_refused(name: &str, error: &Error, status: u16) {
    assert_eq!(error.code(), ErrorCode::Api, "{name}: {error}");
    assert_eq!(error.http_status(), Some(status), "{name}: {error}");
    assert!(!error.is_retryable(), "{name}: {error}");
}

#[tokio::test]
async fn form_writes_succeed_on_their_own_answer() {
    for write in form_writes().iter().filter(|write| !write.refusals_only) {
        let server = form_write_server(write.success_status, write.success).await;
        let outcome = (write.call)(&client(&server)).await;
        assert!(outcome.is_ok(), "{}: {outcome:?}", write.name);
        assert_eq!(writes(&server).await, 1, "{}", write.name);
    }
}

/// HEY's account guards answer a write with a 303 to an account page before the action runs.
#[tokio::test]
async fn an_account_guard_redirect_is_an_api_error() {
    let guards = [
        "/accounts/1/reactivation/new",
        "/accounts/1/closed",
        "/accounts/1/family_reactivations/new",
        "/accounts/1/suspension",
        "/accounts",
    ];
    for write in &form_writes() {
        for status in [302, 303] {
            for guard in guards {
                let server = form_write_server(status, Some(guard)).await;
                let error = (write.call)(&client(&server)).await.unwrap_err();
                assert_refused(write.name, &error, status);
                assert_eq!(error.request_id(), Some("req-guarded"), "{}", write.name);
                assert!(error.message().contains(guard), "{}: {error}", write.name);
                assert_eq!(writes(&server).await, 1, "{}: followed {guard}", write.name);
            }
        }
    }
}

#[tokio::test]
async fn a_redirect_elsewhere_is_an_api_error() {
    for write in &form_writes() {
        for location in write.elsewhere {
            let server = form_write_server(303, Some(location)).await;
            let error = (write.call)(&client(&server)).await.unwrap_err();
            assert_refused(write.name, &error, 303);
            assert_eq!(
                writes(&server).await,
                1,
                "{}: followed {location}",
                write.name
            );
        }
    }
}

/// A write that redirects on success takes no 2xx for one, nor any 3xx but a 302 or 303; a
/// write answered with a document takes no 3xx at all. A 302 or 303 with no `Location` is
/// no destination.
#[tokio::test]
async fn any_other_answer_is_an_api_error() {
    for write in &form_writes() {
        let location = write.success.unwrap_or("/clips");
        let mut answers = vec![
            (301, Some(location)),
            (307, Some(location)),
            (308, Some(location)),
        ];
        if write.success.is_some() {
            answers.extend([(200, Some(location)), (303, None)]);
        }
        for (status, location) in answers {
            let server = form_write_server(status, location).await;
            let error = (write.call)(&client(&server)).await.unwrap_err();
            assert_refused(write.name, &error, status);
            assert_eq!(writes(&server).await, 1, "{}: HTTP {status}", write.name);
        }
    }
}

/// The hooks hear the operation end with the error the caller gets, not as a success.
#[tokio::test]
async fn the_hooks_hear_the_refusal() {
    for write in &form_writes() {
        let server = form_write_server(303, Some("/accounts/1/reactivation/new")).await;
        let outcomes = Arc::new(Outcomes::default());
        let client = builder(&server).hooks(outcomes.clone()).build().unwrap();
        (write.call)(&client).await.unwrap_err();
        // One operation, ending once, with the error: a publish's sender read is quiet inside.
        assert_eq!(
            outcomes.statuses(),
            [Some(303)],
            "{}: {:?}",
            write.name,
            outcomes.statuses()
        );
    }
}

/// A publish is one operation to its caller: the default sender read and the message are
/// both quiet inside it.
#[tokio::test]
async fn a_publish_is_one_operation_with_its_sender_read_inside() {
    let server = form_write_server(303, Some("/world/posts/a1b2c3d4")).await;
    let operations = Arc::new(support::Operations::default());
    let client = builder(&server).hooks(operations.clone()).build().unwrap();

    client.world().publish("Hello", "World").await.unwrap();

    assert_eq!(operations.started(), ["World.PublishWorldPost"]);
}

/// The publish passes the operation gate once: a limiter with one token lets it through, the
/// cold sender read included, rather than spending the token on the publish and refusing the
/// read inside it.
#[tokio::test]
async fn a_publish_passes_a_one_token_limiter() {
    let server = form_write_server(303, Some("/world/posts/a1b2c3d4")).await;
    let client = builder(&server)
        .rate_limit(hey_sdk::resilience::RateLimitConfig {
            requests_per_second: 0.0001,
            burst_size: 1,
            ..hey_sdk::resilience::RateLimitConfig::default()
        })
        .build()
        .unwrap();

    let token = client.world().publish("Hello", "World").await.unwrap();

    assert_eq!(token, "a1b2c3d4");
    assert_eq!(server.received_requests().await.unwrap().len(), 2);
}

/// A 2xx whose body will not read is refused inside the operation, so the hooks hear it end
/// with the error the caller gets, not as a success.
#[tokio::test]
async fn the_hooks_hear_a_success_answer_that_will_not_read() {
    let server = MockServer::start().await;
    Mock::given(any())
        .respond_with(ResponseTemplate::new(201).insert_header("X-Request-Id", "req-empty"))
        .mount(&server)
        .await;
    let outcomes = Arc::new(Outcomes::default());
    let client = builder(&server).hooks(outcomes.clone()).build().unwrap();

    let error = client
        .calendar_events()
        .create(&CreateCalendarEventParams {
            calendar_id: 1,
            title: "Standup".to_string(),
            starts_at: "2026-04-06".to_string(),
            all_day: true,
            ..CreateCalendarEventParams::default()
        })
        .await
        .unwrap_err();

    assert_eq!(error.http_status(), Some(201));
    assert_eq!(outcomes.statuses(), [Some(201)]);
}

/// Publishing a post answers the token its redirect names, read as the path decodes.
#[tokio::test]
async fn a_publish_answers_the_token_of_the_post_it_landed_on() {
    let server =
        form_write_server(303, Some("https://world.hey.com/world/posts/a1b2c3d4?x=1")).await;
    let token = client(&server)
        .world()
        .publish("Hello", "World")
        .await
        .unwrap();
    assert_eq!(token, "a1b2c3d4");
}

/// The refusal names where HEY sent the write by its path alone: an absolute `Location`'s
/// userinfo, host, query and fragment stay out of the message.
#[tokio::test]
async fn a_refusal_names_only_the_path_it_was_sent_to() {
    let server = form_write_server(
        303,
        Some("https://user:secret@app.hey.com/accounts/1/reactivation/new?token=abc#top"),
    )
    .await;
    let error = client(&server).snippets().delete(7).await.unwrap_err();
    let message = error.message();
    assert!(
        message.contains(" to /accounts/1/reactivation/new,"),
        "{message}"
    );
    for leaked in ["user", "secret", "app.hey.com", "token", "abc", "#top"] {
        assert!(!message.contains(leaked), "{leaked} in {message}");
    }
}

/// A staging HEY turned away makes no second request, and a staging that went through but
/// whose stage selection redirects elsewhere is an error after both.
#[tokio::test]
async fn staging_a_topic_checks_each_request_on_its_own() {
    let server = MockServer::start().await;
    Mock::given(wiremock::matchers::method("POST"))
        .respond_with(ResponseTemplate::new(303).insert_header("Location", "/topics/41"))
        .mount(&server)
        .await;
    Mock::given(wiremock::matchers::method("PATCH"))
        .respond_with(
            ResponseTemplate::new(303)
                .insert_header("Location", "/topics/41")
                .insert_header("X-Request-Id", "req-move"),
        )
        .mount(&server)
        .await;

    let error = client(&server)
        .workflows()
        .stage_topic(41, 8801, 5512)
        .await
        .unwrap_err();

    assert_refused("stage_topic", &error, 303);
    assert_eq!(error.request_id(), Some("req-move"));
    assert_eq!(writes(&server).await, 2);
}

/// `send_unit` is unchanged: a captured redirect answers `Ok` there, whatever it points to,
/// and the raw `send_form` hands it back for its caller to check. The conveniences reach
/// neither (`form_conveniences_declare_their_success`).
#[tokio::test]
async fn a_unit_send_still_answers_a_captured_redirect() {
    let server = form_write_server(303, Some("/accounts/1/reactivation/new")).await;
    let client = client(&server);

    let mut operation = client
        .form(hey_sdk::http::Method::POST, "/snippets")
        .unwrap();
    operation.form(&[]);
    client.send_unit(operation).await.unwrap();

    let answered = client.post_form("/snippets", &[]).await.unwrap();
    assert_eq!(
        answered.location.as_deref(),
        Some("/accounts/1/reactivation/new")
    );
}

/// The raw form send hands back any 302 or 303, so a convenience sent through it, or through
/// `execute` or `send_unit` on a form, would take an account guard's redirect for success
/// (or, for `send_unit`, fail on its own success). Every function under `src/services` that
/// builds a form — `Client::form`, or a route sent with `form_representation` — sends it
/// through `submit_form` or `submit_form_quietly`, which make it declare its success answer.
/// A function that only builds the operation (it answers an `Operation`) is left to its
/// callers, which this checks the same way.
#[test]
fn form_conveniences_declare_their_success() {
    let services = std::path::Path::new(env!("CARGO_MANIFEST_DIR")).join("src/services");
    let mut checked = 0;
    for entry in std::fs::read_dir(&services).unwrap() {
        let file = entry.unwrap().path();
        if file.extension().is_none_or(|extension| extension != "rs") {
            continue;
        }
        let source = std::fs::read_to_string(&file).unwrap();
        // Comments, doc examples included, are not code.
        let code: String = source
            .lines()
            .filter(|line| !line.trim_start().starts_with("//"))
            .collect::<Vec<_>>()
            .join("\n");
        for raw in [
            "send_form(",
            "post_form(",
            "patch_form(",
            "delete_form(",
            "post_multipart(",
        ] {
            assert!(
                !code.contains(raw),
                "{} sends a form through the raw {raw}) without declaring its success answer",
                file.display()
            );
        }
        let functions: Vec<String> = code
            .split("fn ")
            .skip(1)
            .map(|function| function.chars().filter(|c| !c.is_whitespace()).collect())
            .collect();
        let builds_form = |compact: &str| {
            compact.contains(".client().form(")
                || compact.contains(".client.form(")
                || compact.contains(".form(Method::")
                || compact.contains("form_representation()")
                || compact.contains(".form(&")
                || compact.contains(".multipart(")
        };
        let builder_only = |compact: &str| {
            compact
                .split_once('{')
                .is_some_and(|(signature, _)| signature.ends_with("->Operation"))
        };
        // A function that only builds a form operation hands it to its callers, which are
        // form sends too.
        let builders: Vec<String> = functions
            .iter()
            .filter(|compact| builds_form(compact) && builder_only(compact))
            .map(|compact| format!(".{}(", compact.split('(').next().unwrap_or_default()))
            .collect();
        for compact in &functions {
            let sends_form = builds_form(compact)
                || builders
                    .iter()
                    .any(|builder| compact.contains(builder.as_str()));
            if !sends_form || builder_only(compact) {
                continue;
            }
            checked += 1;
            let name = compact.split(['(', '<']).next().unwrap_or_default();
            assert!(
                [
                    "submit_form(",
                    "submit_form_quietly(",
                    "submit_form_reading("
                ]
                .iter()
                .any(|submit| compact.contains(submit)),
                "{}: {name} sends a form without declaring its success answer",
                file.display()
            );
            for unchecked in [".execute(", ".send_unit("] {
                assert!(
                    !compact.contains(unchecked),
                    "{}: {name} sends a form through {unchecked}) beside submit_form",
                    file.display()
                );
            }
        }
    }
    // The 31 form-sending functions there are today (the calendar's create and its two
    // revisions share one); fewer means the scan stopped seeing some.
    assert!(checked >= 31, "only {checked} form-sending functions found");
}
