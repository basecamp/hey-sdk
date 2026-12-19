//! Each route's own retry policy: how many attempts it allows, from which delay, on which
//! statuses, and how the client's own settings bound it.

mod support;

use std::time::{Duration, Instant};

use hey_sdk::http::Method;
use hey_sdk::models::CreateMessageRequestContent;
use hey_sdk::routes::{self, Pagination, Retry, Route};
use hey_sdk::{Client, Config, StaticTokenProvider};
use serde_json::{Value, json};
use wiremock::matchers::{method, path, query_param};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::{builder, client};

/// A route of the test's own, with whatever policy the case needs: the model only ever
/// says `max: 3` or `max: 2` on `[429, 503]`, and the client has to be right about the
/// rest of what a policy can say.
const fn route(retry: Retry) -> Route {
    Route {
        id: "ReadThing",
        service: "Things",
        method: Method::GET,
        path: "/things",
        pattern: "/things",
        resource: "Things",
        resource_type: "thing",
        params: &[],
        idempotent: true,
        readonly: true,
        html: false,
        download: None,
        empty_on: &[],
        lenient_success: false,
        unsigned: false,
        no_redirect: false,
        pagination: Pagination::None,
        retry,
    }
}

static ONLY_ON_503: Route = route(Retry {
    max: 3,
    base_delay_ms: 10,
    retry_on: &[503],
});

static NO_POLICY: Route = route(Retry {
    max: 0,
    base_delay_ms: 1000,
    retry_on: &[],
});

static SLOW_TO_RESEND: Route = route(Retry {
    max: 2,
    base_delay_ms: 1500,
    retry_on: &[503],
});

async fn always(server: &MockServer, verb: &str, route: &str, response: ResponseTemplate) {
    Mock::given(method(verb))
        .and(path(route))
        .respond_with(response)
        .mount(server)
        .await;
}

async fn first(server: &MockServer, route: &str, times: u64, response: ResponseTemplate) {
    Mock::given(method("GET"))
        .and(path(route))
        .respond_with(response)
        .up_to_n_times(times)
        .mount(server)
        .await;
}

async fn requests(server: &MockServer) -> usize {
    server.received_requests().await.unwrap().len()
}

/// `ListBoxes` is modelled with `max: 3`: three sends in all, whatever the client would
/// allow beyond that.
#[tokio::test]
async fn a_route_is_sent_as_many_times_as_its_policy_allows() {
    let server = MockServer::start().await;
    always(&server, "GET", "/boxes.json", ResponseTemplate::new(503)).await;

    let error = builder(&server)
        .max_retries(10)
        .build()
        .unwrap()
        .boxes()
        .list()
        .await
        .unwrap_err();

    assert_eq!(error.http_status(), Some(503));
    assert_eq!(requests(&server).await, 3);
}

#[tokio::test]
async fn the_client_setting_only_lowers_what_the_policy_allows() {
    let server = MockServer::start().await;
    always(&server, "GET", "/boxes.json", ResponseTemplate::new(503)).await;

    builder(&server)
        .max_retries(1)
        .build()
        .unwrap()
        .boxes()
        .list()
        .await
        .unwrap_err();
    assert_eq!(requests(&server).await, 2);

    server.reset().await;
    always(&server, "GET", "/boxes.json", ResponseTemplate::new(503)).await;
    builder(&server)
        .max_retries(0)
        .build()
        .unwrap()
        .boxes()
        .list()
        .await
        .unwrap_err();
    assert_eq!(requests(&server).await, 1);
}

/// `DeleteBoxDesignation` is modelled with `max: 2`, one fewer than a read.
#[tokio::test]
async fn each_route_brings_its_own_count() {
    let server = MockServer::start().await;
    always(
        &server,
        "DELETE",
        "/boxes/12345/designations/67890.json",
        ResponseTemplate::new(503),
    )
    .await;

    client(&server)
        .designations()
        .delete(12345, 67890)
        .await
        .unwrap_err();

    assert_eq!(requests(&server).await, 2);
}

/// The model names 429 and 503. A 500 is not on the list, so it is the answer.
#[tokio::test]
async fn a_status_the_policy_does_not_name_is_not_resent() {
    let server = MockServer::start().await;
    always(&server, "GET", "/boxes.json", ResponseTemplate::new(500)).await;

    let error = client(&server).boxes().list().await.unwrap_err();

    assert_eq!(error.http_status(), Some(500));
    assert_eq!(requests(&server).await, 1);
}

/// The same 500 on a path the caller wrote is resent: no policy covers it, so the
/// client's own list of transient statuses does.
#[tokio::test]
async fn a_path_the_caller_wrote_runs_on_the_client_settings() {
    let server = MockServer::start().await;
    always(&server, "GET", "/custom", ResponseTemplate::new(500)).await;

    builder(&server)
        .max_retries(1)
        .build()
        .unwrap()
        .get("/custom")
        .await
        .unwrap_err();

    assert_eq!(requests(&server).await, 2);
}

#[tokio::test]
async fn a_rate_limit_the_policy_does_not_name_is_not_waited_out() {
    let server = MockServer::start().await;
    always(
        &server,
        "GET",
        "/things.json",
        ResponseTemplate::new(429).insert_header("Retry-After", "5"),
    )
    .await;
    let client = client(&server);

    let started = Instant::now();
    let error = client
        .send_unit(client.operation(&ONLY_ON_503, &[]))
        .await
        .unwrap_err();

    assert_eq!(error.http_status(), Some(429));
    assert_eq!(requests(&server).await, 1);
    assert!(started.elapsed() < Duration::from_secs(1));
}

#[tokio::test]
async fn a_route_the_model_gives_no_policy_is_sent_once() {
    let server = MockServer::start().await;
    always(&server, "GET", "/things.json", ResponseTemplate::new(503)).await;
    let client = builder(&server).max_retries(5).build().unwrap();

    client
        .send_unit(client.operation(&NO_POLICY, &[]))
        .await
        .unwrap_err();

    assert_eq!(requests(&server).await, 1);
}

#[tokio::test]
async fn a_mutation_is_sent_once_whatever_its_policy_says() {
    let server = MockServer::start().await;
    always(&server, "GET", "/things.json", ResponseTemplate::new(503)).await;
    let client = client(&server);

    let mut operation = client.operation(&ONLY_ON_503, &[]);
    operation.idempotent(false);
    client.send_unit(operation).await.unwrap_err();

    assert_eq!(requests(&server).await, 1);
}

fn unpaced(server: &MockServer) -> hey_sdk::ClientBuilder {
    Client::builder(Config::default().with_base_url(server.uri()))
        .token_provider(StaticTokenProvider::new("t"))
        .http_client(support::http_client())
        .max_jitter(Duration::ZERO)
}

/// The first wait is the policy's, unless the client asked for a longer one.
#[tokio::test]
async fn the_first_wait_is_the_policy_s_and_the_client_can_only_lengthen_it() {
    let server = MockServer::start().await;
    first(&server, "/things.json", 1, ResponseTemplate::new(503)).await;
    always(&server, "GET", "/things.json", ResponseTemplate::new(200)).await;
    let client = unpaced(&server).build().unwrap();

    let started = Instant::now();
    client
        .send_unit(client.operation(&SLOW_TO_RESEND, &[]))
        .await
        .unwrap();
    let waited = started.elapsed();

    assert_eq!(requests(&server).await, 2);
    assert!(waited >= Duration::from_millis(1500), "waited {waited:?}");

    server.reset().await;
    first(&server, "/things.json", 1, ResponseTemplate::new(503)).await;
    always(&server, "GET", "/things.json", ResponseTemplate::new(200)).await;
    let client = unpaced(&server)
        .base_delay(Duration::from_millis(2000))
        .build()
        .unwrap();

    let started = Instant::now();
    client
        .send_unit(client.operation(&SLOW_TO_RESEND, &[]))
        .await
        .unwrap();
    let waited = started.elapsed();

    assert!(waited >= Duration::from_millis(2000), "waited {waited:?}");
}

/// A shorter wait than the policy's is not a floor the client can set, but the ceiling
/// still holds: a test suite that winds the backoff down keeps its speed.
#[tokio::test]
async fn the_longest_wait_holds_the_policy_s_wait_down() {
    let server = MockServer::start().await;
    first(&server, "/things.json", 1, ResponseTemplate::new(503)).await;
    always(&server, "GET", "/things.json", ResponseTemplate::new(200)).await;
    let client = unpaced(&server)
        .max_delay(Duration::from_millis(20))
        .build()
        .unwrap();

    let started = Instant::now();
    client
        .send_unit(client.operation(&SLOW_TO_RESEND, &[]))
        .await
        .unwrap();

    assert!(started.elapsed() < Duration::from_millis(1500));
}

#[tokio::test]
async fn a_rate_limit_the_policy_names_is_waited_out_as_the_date_asks() {
    let server = MockServer::start().await;
    always(
        &server,
        "GET",
        "/boxes.json",
        ResponseTemplate::new(200).set_body_json(json!([])),
    )
    .await;
    let client = client(&server);
    let in_two_seconds = (jiff::Timestamp::now() + jiff::SignedDuration::from_secs(2))
        .strftime("%a, %d %b %Y %H:%M:%S GMT")
        .to_string();
    Mock::given(method("GET"))
        .and(path("/boxes.json"))
        .respond_with(
            ResponseTemplate::new(429).insert_header("Retry-After", in_two_seconds.as_str()),
        )
        .up_to_n_times(1)
        .with_priority(1)
        .mount(&server)
        .await;

    let started = Instant::now();
    client.boxes().list().await.unwrap();
    let waited = started.elapsed();

    assert_eq!(requests(&server).await, 2);
    assert!(
        waited >= Duration::from_secs(1),
        "resent after only {waited:?}"
    );
}

/// A 503 says how long the outage is expected to last as plainly as a 429 says how long to
/// back off, so its `Retry-After` is waited out the same way.
#[tokio::test]
async fn an_outage_the_policy_names_is_waited_out_as_retry_after_asks() {
    let server = MockServer::start().await;
    first(
        &server,
        "/boxes.json",
        1,
        ResponseTemplate::new(503).insert_header("Retry-After", "2"),
    )
    .await;
    always(
        &server,
        "GET",
        "/boxes.json",
        ResponseTemplate::new(200).set_body_json(json!([])),
    )
    .await;

    let started = Instant::now();
    client(&server).boxes().list().await.unwrap();
    let waited = started.elapsed();

    assert_eq!(requests(&server).await, 2);
    assert!(
        waited >= Duration::from_secs(2),
        "resent after only {waited:?}"
    );
}

/// The pages after the first are read under the policy of the route the first came from,
/// not as anonymous requests with the client's defaults.
#[tokio::test]
async fn a_later_page_is_resent_under_the_first_page_s_policy() {
    let server = MockServer::start().await;
    let boxes: Value = json!([{ "id": 7, "kind": "imbox", "name": "Imbox" }]);
    Mock::given(method("GET"))
        .and(path("/boxes.json"))
        .and(query_param("page", "2"))
        .respond_with(ResponseTemplate::new(503))
        .up_to_n_times(2)
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/boxes.json"))
        .and(query_param("page", "2"))
        .respond_with(ResponseTemplate::new(200).set_body_json(&boxes))
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/boxes.json"))
        .respond_with(
            ResponseTemplate::new(200)
                .insert_header("Link", r#"</boxes.json?page=2>; rel="next""#)
                .set_body_json(&boxes),
        )
        .mount(&server)
        .await;

    let client = client(&server);
    let page = client.boxes().list().await.unwrap();
    let next = client.next_page(&page).await.unwrap().unwrap();
    assert_eq!(next.len(), 1);
    assert_eq!(requests(&server).await, 4);

    server.reset().await;
    Mock::given(method("GET"))
        .and(path("/boxes.json"))
        .and(query_param("page", "2"))
        .respond_with(ResponseTemplate::new(500))
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/boxes.json"))
        .respond_with(
            ResponseTemplate::new(200)
                .insert_header("Link", r#"</boxes.json?page=2>; rel="next""#)
                .set_body_json(&boxes),
        )
        .mount(&server)
        .await;
    let client = builder(&server).max_retries(10).build().unwrap();
    let page = client.boxes().list().await.unwrap();
    let error = client.next_page(&page).await.unwrap_err();

    assert_eq!(error.http_status(), Some(500));
    assert_eq!(requests(&server).await, 2);

    server.reset().await;
    Mock::given(method("GET"))
        .and(path("/boxes.json"))
        .and(query_param("page", "2"))
        .respond_with(ResponseTemplate::new(503))
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/boxes.json"))
        .respond_with(
            ResponseTemplate::new(200)
                .insert_header("Link", r#"</boxes.json?page=2>; rel="next""#)
                .set_body_json(&boxes),
        )
        .mount(&server)
        .await;
    let client = builder(&server).max_retries(1).build().unwrap();
    let page = client.boxes().list().await.unwrap();
    let error = client.next_page(&page).await.unwrap_err();

    assert_eq!(error.http_status(), Some(503));
    assert_eq!(requests(&server).await, 3);
}

/// The policy on the wire is the model's, read off the route table rather than written
/// into the client, so regenerating from a changed model is what changes behaviour.
#[test]
fn the_policy_on_the_wire_is_the_route_table_s() {
    assert_eq!(routes::LIST_BOXES.retry.max, 3);
    assert_eq!(routes::DELETE_BOX_DESIGNATION.retry.max, 2);
    assert_eq!(routes::LIST_BOXES.retry.retry_on, &[429, 503]);
    assert_eq!(routes::CREATE_BULK_REPLY.retry.max, 0);
}

/// The ceiling is a ceiling: a floor set above it does not lift it, and the jitter goes
/// under it too.
#[tokio::test]
async fn the_longest_wait_holds_the_client_s_own_floor_and_jitter_down() {
    let server = MockServer::start().await;
    first(&server, "/boxes.json", 2, ResponseTemplate::new(503)).await;
    always(
        &server,
        "GET",
        "/boxes.json",
        ResponseTemplate::new(200).set_body_json(json!([])),
    )
    .await;
    let client = Client::builder(Config::default().with_base_url(server.uri()))
        .token_provider(StaticTokenProvider::new("t"))
        .http_client(support::http_client())
        .base_delay(Duration::from_millis(600))
        .max_jitter(Duration::from_millis(600))
        .max_delay(Duration::from_millis(20))
        .build()
        .unwrap();

    let started = Instant::now();
    client.boxes().list().await.unwrap();

    assert_eq!(requests(&server).await, 3);
    assert!(started.elapsed() < Duration::from_millis(1000));
}

/// The wait HEY asked for is not shortened by the ceiling: resending sooner only earns
/// another refusal.
#[tokio::test]
async fn the_wait_hey_asked_for_is_not_held_down() {
    let server = MockServer::start().await;
    first(
        &server,
        "/boxes.json",
        1,
        ResponseTemplate::new(429).insert_header("Retry-After", "1"),
    )
    .await;
    always(
        &server,
        "GET",
        "/boxes.json",
        ResponseTemplate::new(200).set_body_json(json!([])),
    )
    .await;

    let started = Instant::now();
    client(&server).boxes().list().await.unwrap();

    assert!(started.elapsed() >= Duration::from_secs(1));
}

/// `UpdateSticky` is a PATCH the model calls idempotent, with `max: 2` on `[429, 503]`: a
/// 503 earns the one resend the policy allows, where the verb alone would have sent it once.
#[tokio::test]
async fn a_patch_the_model_calls_idempotent_is_resent_under_its_policy() {
    let server = MockServer::start().await;
    Mock::given(method("PATCH"))
        .and(path("/stickies/1.json"))
        .respond_with(ResponseTemplate::new(503))
        .up_to_n_times(1)
        .with_priority(1)
        .mount(&server)
        .await;
    always(
        &server,
        "PATCH",
        "/stickies/1.json",
        ResponseTemplate::new(200)
            .set_body_json(json!({ "id": 1, "body": "Call the electrician" })),
    )
    .await;

    let edited = client(&server)
        .stickies()
        .update_sticky(1, Some("Call the electrician"), None)
        .await
        .unwrap();

    assert_eq!(edited.body.as_deref(), Some("Call the electrician"));
    assert_eq!(requests(&server).await, 2);
}

/// `UpdateMessage` is a PUT the spec marks `natural: false`: the verb would promise a
/// resend, and the explicit word overrides it, so a 503 is the answer.
#[tokio::test]
async fn a_put_the_spec_calls_not_idempotent_is_sent_once() {
    let server = MockServer::start().await;
    always(
        &server,
        "PUT",
        "/messages/5.json",
        ResponseTemplate::new(503),
    )
    .await;

    let error = client(&server)
        .messages()
        .update(5, &CreateMessageRequestContent::default())
        .await
        .unwrap_err();

    assert_eq!(error.http_status(), Some(503));
    assert_eq!(requests(&server).await, 1);
}

/// Counts the resends the client announces.
#[derive(Default)]
struct CountingRetries(std::sync::atomic::AtomicUsize);

impl hey_sdk::observability::Hooks for CountingRetries {
    fn on_retry(&self, _: &hey_sdk::observability::RequestInfo, _: u32, _: &hey_sdk::Error) {
        self.0.fetch_add(1, std::sync::atomic::Ordering::SeqCst);
    }
}

/// A `Retry-After` longer than the client's 60-second ceiling is not slept on or resent:
/// the answer that named it is the result, at once, and no retry is announced. A count too
/// long to hold saturates rather than reading as no value, which would resend at once.
#[tokio::test]
async fn a_retry_after_past_the_ceiling_is_not_waited_out() {
    for (status, asked) in [
        (429, "61"),
        (429, "86400"),
        (429, "99999999999999999999999999"),
        (429, "Thu, 31 Dec 9998 23:59:59 GMT"),
        (503, "61"),
        (503, "86400"),
    ] {
        let server = MockServer::start().await;
        first(
            &server,
            "/boxes.json",
            1,
            ResponseTemplate::new(status).insert_header("Retry-After", asked),
        )
        .await;
        always(
            &server,
            "GET",
            "/boxes.json",
            ResponseTemplate::new(200).set_body_json(json!([])),
        )
        .await;
        let retries = std::sync::Arc::new(CountingRetries::default());
        let client = builder(&server).hooks(retries.clone()).build().unwrap();

        let started = Instant::now();
        let error = client.boxes().list().await.unwrap_err();

        assert_eq!(error.http_status(), Some(status), "{status} {asked}");
        assert_eq!(requests(&server).await, 1, "{status} {asked}");
        assert_eq!(
            retries.0.load(std::sync::atomic::Ordering::SeqCst),
            0,
            "{status} {asked}"
        );
        assert!(
            started.elapsed() < Duration::from_secs(5),
            "{status} {asked}"
        );
    }
}
