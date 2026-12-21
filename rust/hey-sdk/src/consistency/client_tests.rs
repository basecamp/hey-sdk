#![allow(clippy::unwrap_used, clippy::expect_used)]

use std::collections::VecDeque;
use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use async_trait::async_trait;
use bytes::Bytes;
use serde_json::Value;

use super::tests_support::ManualClock;
use super::*;
use crate::auth::StaticTokenProvider;
use crate::cache::InMemoryCache;
use crate::generated::routes;
use crate::http::{Body, HttpClient, Method, Request, Response as HttpResponse};
use crate::{Client, Config, ErrorCode, RequestOptions, TokenProvider};

const ORIGIN: &str = "https://hey.test";
const UNSUPPORTED: &str = r#"{"error": "no keys here", "code": "idempotency_unsupported"}"#;
const HONOURED: (&str, &str) = ("Idempotency-Key-Honored", "?1");

type Answer = (u16, Vec<(&'static str, &'static str)>, &'static str);

/// Status 0 answers with a response lost after the request went out; status 2 with a
/// request that never left (a refused connection).
const LOST: u16 = 0;
const NEVER_SENT: u16 = 2;

/// What one request carried.
struct Sent {
    method: Method,
    url: String,
    headers: HeaderMap,
}

impl Sent {
    fn path(&self) -> &str {
        self.url
            .strip_prefix(ORIGIN)
            .unwrap_or(&self.url)
            .split('?')
            .next()
            .unwrap()
    }

    fn header(&self, name: &str) -> Option<String> {
        let values: Vec<_> = self.headers.get_all(name).iter().collect();
        assert!(values.len() <= 1, "{name} sent {} times", values.len());
        values
            .first()
            .map(|value| value.to_str().unwrap().to_string())
    }
}

/// Answers each request with the next scripted answer, a 500 past the end.
#[derive(Default)]
struct Script {
    answers: Mutex<VecDeque<Answer>>,
    sent: Mutex<Vec<Sent>>,
}

impl Script {
    fn new(answers: Vec<Answer>) -> Arc<Script> {
        Arc::new(Script {
            answers: Mutex::new(answers.into()),
            sent: Mutex::new(Vec::new()),
        })
    }

    fn push(&self, answers: impl IntoIterator<Item = Answer>) {
        self.answers.lock().unwrap().extend(answers);
    }

    fn sent(&self) -> std::sync::MutexGuard<'_, Vec<Sent>> {
        self.sent.lock().unwrap()
    }

    fn paths(&self) -> Vec<String> {
        self.sent()
            .iter()
            .map(|sent| sent.path().to_string())
            .collect()
    }

    fn keys(&self) -> Vec<Option<String>> {
        self.sent()
            .iter()
            .map(|sent| sent.header("idempotency-key"))
            .collect()
    }
}

fn answer((status, headers, body): Answer) -> HttpResponse<Body> {
    let mut response = HttpResponse::new(Body::from(Bytes::from_static(body.as_bytes())));
    *response.status_mut() = StatusCode::from_u16(status).unwrap();
    for (name, value) in headers {
        response
            .headers_mut()
            .append(name, HeaderValue::from_static(value));
    }
    response
}

#[async_trait]
impl HttpClient for Script {
    async fn send(&self, request: Request<Bytes>) -> Result<HttpResponse<Body>, Error> {
        self.sent.lock().unwrap().push(Sent {
            method: request.method().clone(),
            url: request.uri().to_string(),
            headers: request.headers().clone(),
        });
        let next = self.answers.lock().unwrap().pop_front();
        match next.unwrap_or((500, vec![], "{}")) {
            (LOST, _, _) => Err(Error::network(std::io::Error::other("connection reset"))),
            (NEVER_SENT, _, _) => {
                Err(Error::network(std::io::Error::other("connection refused")).never_sent())
            }
            next => Ok(answer(next)),
        }
    }
}

/// A transport the test keeps a handle on.
struct Kept<T>(Arc<T>);

#[async_trait]
impl<T: HttpClient> HttpClient for Kept<T> {
    async fn send(&self, request: Request<Bytes>) -> Result<HttpResponse<Body>, Error> {
        self.0.send(request).await
    }
}

fn builder<T: HttpClient + 'static>(
    transport: Arc<T>,
    clock: &ManualClock,
) -> crate::ClientBuilder {
    Client::builder(Config::default().with_base_url(ORIGIN))
        .token_provider(StaticTokenProvider::new("token"))
        .http_client(Kept(transport))
        .max_retries(3)
        .base_delay(Duration::from_millis(1))
        .max_jitter(Duration::ZERO)
        .fresh_after_clock(clock.clock())
}

fn client<T: HttpClient + 'static>(transport: Arc<T>, clock: &ManualClock) -> Client {
    builder(transport, clock).build().unwrap()
}

/// `CreateHabit`: a create, not open-world, two sends on 429 and 503.
async fn create(client: &Client) -> Result<crate::Response, Error> {
    client
        .execute(client.operation(&routes::CREATE_HABIT, &[]))
        .await
}

/// `CreateMessage`: a create HEY delivers to the open world.
async fn create_message(client: &Client) -> Result<crate::Response, Error> {
    client
        .execute(client.operation(&routes::CREATE_MESSAGE, &[]))
        .await
}

/// `ListBoxes`, read once.
async fn read(client: &Client) -> Result<crate::Response, Error> {
    client
        .execute(client.operation(&routes::LIST_BOXES, &[]))
        .await
}

/// A read that hears the origin advertise keys.
async fn advertise(client: &Client, script: &Script) {
    script
        .answers
        .lock()
        .unwrap()
        .push_front((200, vec![HONOURED], "[]"));
    read(client).await.unwrap();
}

#[tokio::test]
async fn a_written_token_rides_on_reads_until_it_expires() {
    let script = Script::new(vec![
        (201, vec![("Fresh-After", "v1.tok-a")], "{}"),
        (200, vec![], "[]"),
        (200, vec![], "[]"),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    create(&client).await.unwrap();
    clock.advance(Duration::from_millis(14_999));
    read(&client).await.unwrap();
    clock.advance(Duration::from_millis(1));
    read(&client).await.unwrap();
    let sent = script.sent();
    assert_eq!(sent[0].header("fresh-after"), None);
    assert_eq!(sent[0].header("cache-control"), None);
    assert_eq!(sent[1].header("fresh-after").as_deref(), Some("v1.tok-a"));
    assert_eq!(sent[1].header("cache-control").as_deref(), Some("no-cache"));
    assert_eq!(sent[2].header("fresh-after"), None);
    assert_eq!(sent[2].header("cache-control"), None);
}

/// Two writes in flight at once, the second answered first: neither covers the other, so
/// the read carries both.
struct Overlapping {
    posts: AtomicUsize,
    first_sent: tokio::sync::Notify,
    second_answered: tokio::sync::Notify,
    reads: Script,
}

#[async_trait]
impl HttpClient for Overlapping {
    async fn send(&self, request: Request<Bytes>) -> Result<HttpResponse<Body>, Error> {
        if request.method() != Method::POST {
            return self.reads.send(request).await;
        }
        if self.posts.fetch_add(1, Ordering::SeqCst) == 0 {
            self.first_sent.notify_one();
            self.second_answered.notified().await;
            Ok(answer((201, vec![("Fresh-After", "v1.first")], "{}")))
        } else {
            self.second_answered.notify_one();
            Ok(answer((201, vec![("Fresh-After", "v1.second")], "{}")))
        }
    }
}

#[tokio::test]
async fn overlapping_writes_answered_in_reverse_order_keep_both_tokens() {
    let transport = Arc::new(Overlapping {
        posts: AtomicUsize::new(0),
        first_sent: tokio::sync::Notify::new(),
        second_answered: tokio::sync::Notify::new(),
        reads: Script::default(),
    });
    transport.reads.push([(200, vec![], "[]")]);
    let clock = ManualClock::new();
    let client = client(transport.clone(), &clock);
    let first = create(&client);
    let second = async {
        transport.first_sent.notified().await;
        create(&client).await
    };
    let (first, second) = tokio::join!(first, second);
    first.unwrap();
    second.unwrap();
    assert_eq!(client.fresh_after().tokens(), ["v1.second", "v1.first"]);
    read(&client).await.unwrap();
    assert_eq!(
        transport.reads.sent()[0].header("fresh-after").as_deref(),
        Some("v1.second, v1.first")
    );
}

#[tokio::test]
async fn every_page_of_a_walk_carries_the_token() {
    let script = Script::new(vec![
        (
            200,
            vec![("Link", "<https://hey.test/boxes.json?page=2>; rel=\"next\"")],
            "[]",
        ),
        (
            200,
            vec![("Link", "<https://hey.test/boxes.json?page=3>; rel=\"next\"")],
            "[]",
        ),
        (200, vec![], "[]"),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    client.fresh_after().absorb("v1.a").unwrap();
    let first = client.boxes().list().await.unwrap();
    let mut pages = 0;
    client
        .each_page(first, |_| {
            pages += 1;
            true
        })
        .await
        .unwrap();
    assert_eq!(pages, 3);
    let sent = script.sent();
    assert_eq!(sent.len(), 3);
    for request in sent.iter() {
        assert_eq!(request.header("fresh-after").as_deref(), Some("v1.a"));
        assert_eq!(request.header("cache-control").as_deref(), Some("no-cache"));
    }
}

#[tokio::test]
async fn require_on_a_walk_fails_on_the_first_page_not_fresh() {
    let script = Script::new(vec![
        (
            200,
            vec![
                ("Freshness", "fresh"),
                ("Link", "<https://hey.test/boxes.json?page=2>; rel=\"next\""),
            ],
            "[]",
        ),
        (
            200,
            vec![
                ("Freshness", "stale"),
                ("Link", "<https://hey.test/boxes.json?page=3>; rel=\"next\""),
            ],
            "[]",
        ),
        (200, vec![("Freshness", "fresh")], "[]"),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    client.fresh_after().absorb("v1.a").unwrap();
    let require =
        client.with_request_options(RequestOptions::new().freshness(FreshnessMode::Require));
    let first = require.boxes().list().await.unwrap();
    let error = require.each_page(first, |_| true).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::NotConfirmed);
    assert_eq!(error.freshness(), Some(Freshness::Stale));
    assert_eq!(error.http_status(), Some(200));
    assert!(!error.is_retryable());
    assert_eq!(
        script.sent().len(),
        2,
        "the walk ends at the first page not fresh"
    );
}

#[tokio::test]
async fn require_surfaces_an_error_status_as_itself() {
    let script = Script::new(vec![(404, vec![], "{}")]);
    let clock = ManualClock::new();
    let require = client(script, &clock)
        .with_request_options(RequestOptions::new().freshness(FreshnessMode::Require));
    let error = read(&require).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::NotFound);
}

#[tokio::test]
async fn the_jar_keeps_four_tokens_and_the_header_its_newest_under_2048_bytes() {
    let script = Script::new(vec![(200, vec![], "[]"), (200, vec![], "[]")]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    for token in ["v1.a", "v1.b", "v1.c", "v1.d", "v1.e"] {
        client.fresh_after().absorb(token).unwrap();
    }
    assert_eq!(
        client.fresh_after().tokens(),
        ["v1.b", "v1.c", "v1.d", "v1.e"]
    );
    read(&client).await.unwrap();
    client.fresh_after().clear();
    let long = |fill: char| format!("v1.{}", fill.to_string().repeat(509));
    for fill in ['w', 'x', 'y', 'z'] {
        client.fresh_after().absorb(long(fill)).unwrap();
    }
    read(&client).await.unwrap();
    let sent = script.sent();
    assert_eq!(
        sent[0].header("fresh-after").as_deref(),
        Some("v1.b, v1.c, v1.d, v1.e")
    );
    // Four 512-byte tokens joined run to 2,054 bytes: the oldest, w, is left off.
    let header = sent[1].header("fresh-after").unwrap();
    assert!(
        header.len() <= FRESH_AFTER_MAX_HEADER_BYTES,
        "{}",
        header.len()
    );
    assert_eq!(header, [long('x'), long('y'), long('z')].join(", "));
}

#[tokio::test]
async fn absorb_and_clear_go_through_the_handle_every_derived_client_shares() {
    let script = Script::new(vec![
        (
            200,
            vec![],
            r#"{"id": 1, "accounts": [{"id": 42, "status": "active"}]}"#,
        ),
        (200, vec![], "[]"),
        (201, vec![("Fresh-After", "v1.scoped")], "{}"),
        (200, vec![], "[]"),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    let derived = client.with_request_options(RequestOptions::new().no_cache());
    derived.fresh_after().absorb("v1.absorbed").unwrap();
    assert_eq!(client.fresh_after().tokens(), ["v1.absorbed"]);
    assert!(derived.fresh_after().absorb("not a token").is_err());
    let scoped = client.for_account(42).await.unwrap();
    read(&scoped).await.unwrap();
    // A write through the scoped client lands in the jar every client of this one reads.
    create(&scoped).await.unwrap();
    assert_eq!(client.fresh_after().tokens(), ["v1.absorbed", "v1.scoped"]);
    derived.fresh_after().clear();
    assert!(scoped.fresh_after().tokens().is_empty());
    read(&client).await.unwrap();
    let sent = script.sent();
    assert_eq!(
        sent[1].header("fresh-after").as_deref(),
        Some("v1.absorbed")
    );
    assert_eq!(sent[3].header("fresh-after"), None);
}

#[tokio::test]
async fn the_omit_mode_sends_nothing_and_still_captures() {
    let script = Script::new(vec![(200, vec![("Fresh-After", "v1.b")], "[]")]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    client.fresh_after().absorb("v1.a").unwrap();
    let omit = client.with_request_options(RequestOptions::new().freshness(FreshnessMode::Omit));
    read(&omit).await.unwrap();
    assert_eq!(script.sent()[0].header("fresh-after"), None);
    assert_eq!(script.sent()[0].header("cache-control"), None);
    // Captured beside v1.a, which a newer token never replaces.
    assert_eq!(client.fresh_after().tokens(), ["v1.a", "v1.b"]);
}

#[tokio::test]
async fn an_off_origin_answer_is_not_captured_and_gets_no_token() {
    let script = Script::new(vec![
        (
            302,
            vec![
                ("Location", "https://elsewhere.test/boxes"),
                ("Fresh-After", "v1.hop"),
            ],
            "",
        ),
        (
            200,
            vec![
                ("Fresh-After", "v1.foreign"),
                ("Freshness", "fresh"),
                HONOURED,
            ],
            "[]",
        ),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    client.fresh_after().absorb("v1.a").unwrap();
    let require =
        client.with_request_options(RequestOptions::new().freshness(FreshnessMode::Require));
    let error = read(&require).await.unwrap_err();
    // Another origin's answer cannot vouch for HEY's reads.
    assert_eq!(error.code(), ErrorCode::NotConfirmed);
    assert_eq!(error.freshness(), Some(Freshness::Unknown));
    // The hop on HEY's origin was captured beside v1.a; the foreign answer was not, nor
    // did its header say anything about keys.
    assert_eq!(client.fresh_after().tokens(), ["v1.a", "v1.hop"]);
    assert!(client.shared.idempotency.unknown());
    let sent = script.sent();
    assert_eq!(sent[1].url, "https://elsewhere.test/boxes");
    assert_eq!(sent[1].header("fresh-after"), None);
    assert_eq!(sent[1].header("cache-control"), None);
}

#[tokio::test]
async fn a_hop_on_the_origin_carries_the_token_the_redirect_brought() {
    let script = Script::new(vec![
        (
            302,
            vec![("Location", "/boxes/elsewhere"), ("Fresh-After", "v1.b")],
            "",
        ),
        (200, vec![], "[]"),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    client.fresh_after().absorb("v1.a").unwrap();
    read(&client).await.unwrap();
    let sent = script.sent();
    assert_eq!(sent.len(), 2);
    assert_eq!(sent[0].header("fresh-after").as_deref(), Some("v1.a"));
    assert_eq!(sent[1].path(), "/boxes/elsewhere");
    // The hop carries what the jar holds now, the redirect's own token included.
    assert_eq!(sent[1].header("fresh-after").as_deref(), Some("v1.a, v1.b"));
    assert_eq!(sent[1].header("cache-control").as_deref(), Some("no-cache"));
}

#[tokio::test]
async fn a_stale_answer_is_not_stored_and_the_old_entry_stays() {
    let script = Script::new(vec![
        (
            200,
            vec![("ETag", "\"a\""), ("Freshness", "fresh")],
            r#"[{"id": 1}]"#,
        ),
        (
            200,
            vec![("ETag", "\"b\""), ("Freshness", "stale")],
            r#"[{"id": 2}]"#,
        ),
        (304, vec![("ETag", "\"a\"")], ""),
        // Under require, a 304 the stored headers call fresh is not confirmed: the wire
        // said nothing.
        (304, vec![("ETag", "\"a\"")], ""),
    ]);
    let clock = ManualClock::new();
    let client = builder(script.clone(), &clock)
        .cache(InMemoryCache::new())
        .build()
        .unwrap();
    let body = |response: crate::Response| response.json::<Value>().unwrap();
    assert_eq!(body(read(&client).await.unwrap())[0]["id"], 1);
    assert_eq!(body(read(&client).await.unwrap())[0]["id"], 2);
    let third = read(&client).await.unwrap();
    assert!(third.from_cache);
    assert_eq!(body(third)[0]["id"], 1);
    let require =
        client.with_request_options(RequestOptions::new().freshness(FreshnessMode::Require));
    let error = read(&require).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::NotConfirmed);
    assert_eq!(error.freshness(), Some(Freshness::Unknown));
    let sent = script.sent();
    assert_eq!(sent[2].header("if-none-match").as_deref(), Some("\"a\""));
}

#[test]
fn a_minted_key_is_a_quoted_uuidv7_off_the_injected_clock() {
    let key = mint_idempotency_key_at(Duration::from_millis(0x0190_1234_5678), [0xff; 10]);
    let text = key.to_str().unwrap();
    assert!(is_idempotency_key(text.as_bytes()));
    let uuid = text.trim_matches('"');
    assert_eq!(text.len(), 38);
    assert_eq!(&uuid[..13], "01901234-5678");
    assert_eq!(&uuid[14..15], "7", "version 7");
    assert!(matches!(&uuid[19..20], "8" | "9" | "a" | "b"), "variant");
    assert_eq!(uuid, uuid.to_lowercase());
}

#[tokio::test]
async fn a_create_carries_one_key_a_read_none() {
    let script = Script::new(vec![
        (201, vec![], "{}"),
        (200, vec![], "[]"),
        (201, vec![], "{}"),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    create(&client).await.unwrap();
    read(&client).await.unwrap();
    create(&client).await.unwrap();
    let keys = script.keys();
    assert!(is_idempotency_key(keys[0].as_ref().unwrap().as_bytes()));
    assert_eq!(keys[1], None);
    assert_ne!(keys[0], keys[2], "a key per call");
}

#[tokio::test]
async fn a_callers_key_rides_as_given_and_a_bad_one_is_refused() {
    let script = Script::new(vec![(201, vec![], "{}"), (200, vec![], "[]")]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    let keyed = client.with_idempotency_key("\"k-1\"").unwrap();
    assert_eq!(keyed.idempotency_key(), Some("\"k-1\""));
    create(&keyed).await.unwrap();
    read(&keyed).await.unwrap();
    assert_eq!(script.keys(), [Some("\"k-1\"".to_string()), None]);
    for bad in [
        "",
        "café",
        "tab\there",
        &"k".repeat(MAX_IDEMPOTENCY_KEY_LENGTH + 1),
    ] {
        let error = client.with_idempotency_key(bad).err().unwrap();
        assert_eq!(error.code(), ErrorCode::Usage, "{bad:?}");
    }
}

#[tokio::test(start_paused = true)]
async fn an_honoured_origin_resends_a_create_under_its_one_key() {
    let script = Script::new(vec![
        (503, vec![HONOURED], "{}"),
        (201, vec![HONOURED], "{}"),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    advertise(&client, &script).await;
    create(&client).await.unwrap();
    let keys = script.keys();
    assert_eq!(keys.len(), 3);
    assert!(keys[1].is_some());
    assert_eq!(keys[1], keys[2]);
}

#[tokio::test(start_paused = true)]
async fn a_409_in_progress_is_retried_and_any_other_409_is_final() {
    let script = Script::new(vec![
        (
            409,
            vec![HONOURED],
            r#"{"error": "busy", "code": "idempotency_in_progress"}"#,
        ),
        (201, vec![HONOURED], "{}"),
        (409, vec![HONOURED], r#"{"error": "taken"}"#),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    advertise(&client, &script).await;
    create(&client).await.unwrap();
    let error = create(&client).await.unwrap_err();
    assert_eq!(error.http_status(), Some(409));
    assert!(!error.is_retryable());
    let keys = script.keys();
    assert_eq!(keys.len(), 4);
    assert_eq!(keys[1], keys[2], "the retry carries the call's key");
    assert_ne!(keys[2], keys[3]);
    assert_eq!(error.idempotency_key(), keys[3].as_deref());
}

#[tokio::test(start_paused = true)]
async fn no_retry_sends_a_keyed_create_once_even_on_an_honoured_origin() {
    let script = Script::new(vec![(503, vec![HONOURED], "{}"), (LOST, vec![], "")]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    advertise(&client, &script).await;
    let once = client.with_request_options(RequestOptions::new().no_retry());
    assert_eq!(create(&once).await.unwrap_err().http_status(), Some(503));
    let error = create(&once).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::Network);
    assert!(error.idempotency_key().is_some());
    assert_eq!(script.sent().len(), 3, "no resend and no probe");
}

#[tokio::test(start_paused = true)]
async fn an_open_world_create_is_never_resent() {
    let script = Script::new(vec![
        (503, vec![HONOURED], "{}"),
        (LOST, vec![], ""),
        (429, vec![HONOURED], "{}"),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    advertise(&client, &script).await;
    assert_eq!(
        create_message(&client).await.unwrap_err().http_status(),
        Some(503)
    );
    assert_eq!(
        create_message(&client).await.unwrap_err().code(),
        ErrorCode::Network
    );
    assert_eq!(
        create_message(&client).await.unwrap_err().http_status(),
        Some(429)
    );
    let sent = script.sent();
    assert_eq!(sent.len(), 4, "each open-world create went once, unprobed");
    // It still carries a key: HEY may use it, the SDK does not lean on it.
    assert!(sent[1].header("idempotency-key").is_some());
    assert!(routes::OPEN_WORLD.contains(&"CreateMessage"));
}

struct Refreshing(AtomicBool);

#[async_trait]
impl TokenProvider for Refreshing {
    async fn access_token(&self) -> Result<String, Error> {
        Ok(if self.0.load(Ordering::SeqCst) {
            "renewed"
        } else {
            "expired"
        }
        .to_string())
    }

    async fn refresh(&self) -> bool {
        self.0.store(true, Ordering::SeqCst);
        true
    }
}

#[tokio::test]
async fn the_key_is_minted_once_across_a_401_replay() {
    let script = Script::new(vec![(401, vec![], "{}"), (201, vec![], "{}")]);
    let clock = ManualClock::new();
    let client = builder(script.clone(), &clock)
        .token_provider(Refreshing(AtomicBool::new(false)))
        .build()
        .unwrap();
    create(&client).await.unwrap();
    let keys = script.keys();
    assert_eq!(keys.len(), 2);
    assert!(keys[0].is_some());
    assert_eq!(keys[0], keys[1]);
}

#[tokio::test(start_paused = true)]
async fn support_is_shared_by_derived_clients_and_withdrawn_by_a_plain_2xx() {
    let script = Script::new(vec![(503, vec![], "{}"), (201, vec![], "{}")]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    let other = client.with_request_options(RequestOptions::new().no_cache());
    // Unknown: a create's 503 is final.
    assert_eq!(create(&client).await.unwrap_err().http_status(), Some(503));
    // A 201 without the header leaves the origin not honouring keys.
    create(&client).await.unwrap();
    script.sent().clear();
    advertise(&client, &script).await;
    script.push([(503, vec![], "{}"), (201, vec![HONOURED], "{}")]);
    create(&other).await.unwrap();
    // A 2xx without the header, to any request, withdraws it.
    script.push([(200, vec![], "[]"), (503, vec![], "{}")]);
    read(&other).await.unwrap();
    assert_eq!(create(&client).await.unwrap_err().http_status(), Some(503));
    assert_eq!(
        script.paths(),
        [
            "/boxes.json",
            "/calendar/habits.json",
            "/calendar/habits.json",
            "/boxes.json",
            "/calendar/habits.json",
        ]
    );
}

#[tokio::test(start_paused = true)]
async fn the_probe_carries_no_key_or_token_keeps_only_support_and_the_create_resends() {
    let script = Script::new(vec![
        (LOST, vec![], ""),
        (
            200,
            vec![("Fresh-After", "v1.probe"), HONOURED],
            r#"{"id": 1}"#,
        ),
        (201, vec![], "{}"),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    client.fresh_after().absorb("v1.a").unwrap();
    create(&client).await.unwrap();
    let sent = script.sent();
    assert_eq!(sent.len(), 3);
    let probe = &sent[1];
    assert_eq!(probe.method, Method::GET);
    assert_eq!(probe.path(), "/identity.json");
    assert_eq!(probe.header("fresh-after"), None);
    assert_eq!(probe.header("cache-control"), None);
    assert_eq!(probe.header("idempotency-key"), None);
    assert_eq!(
        sent[0].header("idempotency-key"),
        sent[2].header("idempotency-key")
    );
    // Its token is not the create's to keep.
    assert_eq!(client.fresh_after().tokens(), ["v1.a"]);
}

#[tokio::test(start_paused = true)]
async fn the_probe_goes_out_once_per_call_and_only_while_support_is_unknown() {
    let script = Script::new(vec![
        (LOST, vec![], ""),
        // The probe fails too: its failure is discarded, and support stays unknown.
        (LOST, vec![], ""),
        (LOST, vec![], ""),
        (200, vec![], r#"{"id": 1}"#),
        (LOST, vec![], ""),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    for _ in 0..3 {
        let error = create(&client).await.unwrap_err();
        assert_eq!(error.code(), ErrorCode::Network);
        assert!(!error.is_retryable());
        assert!(error.idempotency_key().is_some());
    }
    // The second probe's plain 200 left the origin not honouring keys: the third lost
    // answer probes nothing.
    assert_eq!(
        script.paths(),
        [
            "/calendar/habits.json",
            "/identity.json",
            "/calendar/habits.json",
            "/identity.json",
            "/calendar/habits.json",
        ]
    );
}

#[tokio::test(start_paused = true)]
async fn no_probe_where_the_create_could_not_be_resent_or_was_never_sent() {
    let clock = ManualClock::new();
    // A client capped at one attempt.
    let script = Script::new(vec![(LOST, vec![], "")]);
    let single = builder(script.clone(), &clock)
        .max_retries(0)
        .build()
        .unwrap();
    assert_eq!(
        create(&single).await.unwrap_err().code(),
        ErrorCode::Network
    );
    assert_eq!(script.sent().len(), 1);
    // noRetry.
    let script = Script::new(vec![(LOST, vec![], "")]);
    let once =
        client(script.clone(), &clock).with_request_options(RequestOptions::new().no_retry());
    assert_eq!(create(&once).await.unwrap_err().code(), ErrorCode::Network);
    assert_eq!(script.sent().len(), 1);
    // An open-world create.
    let script = Script::new(vec![(LOST, vec![], "")]);
    assert_eq!(
        create_message(&client(script.clone(), &clock))
            .await
            .unwrap_err()
            .code(),
        ErrorCode::Network
    );
    assert_eq!(script.sent().len(), 1);
    // A request that never left: nothing is ambiguous.
    let script = Script::new(vec![(NEVER_SENT, vec![], "")]);
    let error = create(&client(script.clone(), &clock)).await.unwrap_err();
    assert!(error.is_never_sent());
    assert_eq!(script.sent().len(), 1);
    // Support already known, either way.
    let script = Script::new(vec![(201, vec![], "{}"), (LOST, vec![], "")]);
    let known = client(script.clone(), &clock);
    create(&known).await.unwrap();
    assert_eq!(create(&known).await.unwrap_err().code(), ErrorCode::Network);
    assert_eq!(script.sent().len(), 2);
    // A status is an answer, a 5xx too.
    for status in [500, 502, 504, 429, 503, 422, 409] {
        let script = Script::new(vec![(status, vec![], "{}")]);
        let error = create(&client(script.clone(), &clock)).await.unwrap_err();
        assert_eq!(error.http_status(), Some(status));
        assert_eq!(script.sent().len(), 1, "{status}");
    }
}

#[tokio::test]
async fn a_refused_minted_key_is_resent_once_without_it_and_a_callers_never() {
    let script = Script::new(vec![
        (400, vec![], UNSUPPORTED),
        (400, vec![], UNSUPPORTED),
        (400, vec![], UNSUPPORTED),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    let error = create(&client).await.unwrap_err();
    assert_eq!(error.http_status(), Some(400));
    assert_eq!(error.idempotency_key(), None);
    let keys = script.keys();
    assert!(keys[0].is_some());
    assert_eq!(keys[1], None);
    let keyed = client.with_idempotency_key("mine-1").unwrap();
    let error = create(&keyed).await.unwrap_err();
    assert_eq!(error.http_status(), Some(400));
    assert_eq!(error.idempotency_key(), Some("mine-1"));
    assert_eq!(script.sent().len(), 3);
}

#[tokio::test]
async fn an_outcome_unknown_refusal_names_the_key_and_status() {
    let clock = ManualClock::new();
    for (status, code) in [
        (409, "idempotency_outcome_unknown"),
        (409, "idempotency_unreplayable"),
        (410, "idempotency_key_expired"),
    ] {
        let body = Box::leak(
            format!(r#"{{"error": "may have happened", "code": "{code}"}}"#).into_boxed_str(),
        );
        let script = Script::new(vec![(
            status,
            vec![HONOURED, ("X-Request-Id", "req-9")],
            body,
        )]);
        let keyed = client(script.clone(), &clock)
            .with_idempotency_key("\"k-7\"")
            .unwrap();
        let error = create(&keyed).await.unwrap_err();
        assert_eq!(error.code(), ErrorCode::OutcomeUnknown, "{code}");
        assert_eq!(error.code().as_str(), "outcome_unknown");
        assert_eq!(error.http_status(), Some(status));
        assert_eq!(error.idempotency_key(), Some("\"k-7\""));
        assert!(!error.is_retryable());
        assert_eq!(error.request_id(), Some("req-9"));
        assert_eq!(script.sent().len(), 1);
    }
}

#[tokio::test]
async fn a_keyed_creates_errors_carry_its_key_and_other_requests_none() {
    let script = Script::new(vec![(422, vec![], "{}"), (404, vec![], "{}")]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    let error = create(&client).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::Validation);
    assert_eq!(error.idempotency_key(), script.keys()[0].as_deref());
    let error = read(&client).await.unwrap_err();
    assert_eq!(error.idempotency_key(), None);
}

#[tokio::test(start_paused = true)]
async fn a_scoped_clients_probe_reads_the_identity_unscoped() {
    let script = Script::new(vec![(LOST, vec![], ""), (200, vec![], r#"{"id": 1}"#)]);
    let clock = ManualClock::new();
    // Built by hand: `for_account` reads the identity first, and that plain 200 would leave
    // the origin not honouring keys, with nothing left to probe.
    let scoped = Client {
        account_id: Some(42),
        ..client(script.clone(), &clock)
    };
    assert_eq!(
        create(&scoped).await.unwrap_err().code(),
        ErrorCode::Network
    );
    let sent = script.sent();
    assert_eq!(sent.len(), 2);
    assert!(
        sent[0].url.contains("filtered_account_id=42"),
        "{}",
        sent[0].url
    );
    assert_eq!(sent[1].url, "https://hey.test/identity.json");
}

#[tokio::test]
async fn a_refused_minted_key_on_an_open_world_create_is_not_resent() {
    let script = Script::new(vec![
        (400, vec![], UNSUPPORTED),
        (400, vec![], UNSUPPORTED),
        (400, vec![], UNSUPPORTED),
    ]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    let error = create_message(&client).await.unwrap_err();
    assert_eq!(error.http_status(), Some(400));
    assert_eq!(script.sent().len(), 1, "no keyless resend of a message");
    // The key went out and was never dropped, so the error still carries it.
    assert_eq!(error.idempotency_key(), script.keys()[0].as_deref());
    assert!(error.idempotency_key().is_some());
    // A create that is not open-world still goes once more, keyless.
    let error = create(&client).await.unwrap_err();
    assert_eq!(error.http_status(), Some(400));
    assert_eq!(script.keys()[2], None);
}

/// `GetOngoingTimeTrack`, whose 404 is "no ongoing track".
async fn ongoing(client: &Client) -> Result<crate::Response, Error> {
    client
        .execute(client.operation(&routes::GET_ONGOING_TIME_TRACK, &[]))
        .await
}

#[tokio::test]
async fn require_holds_an_empty_answer_to_freshness_too() {
    let clock = ManualClock::new();
    let not_found = r#"{"error": "Not found"}"#;
    for (headers, freshness) in [
        (vec![], Freshness::Unknown),
        (vec![("Freshness", "stale")], Freshness::Stale),
    ] {
        let script = Script::new(vec![(404, headers, not_found)]);
        let require = client(script.clone(), &clock)
            .with_request_options(RequestOptions::new().freshness(FreshnessMode::Require));
        let error = ongoing(&require).await.unwrap_err();
        assert_eq!(error.code(), ErrorCode::NotConfirmed);
        assert_eq!(error.freshness(), Some(freshness));
        assert_eq!(error.http_status(), Some(404));
        assert!(!error.is_retryable());
        assert_eq!(script.sent().len(), 1, "never resent");
    }
    let script = Script::new(vec![
        (404, vec![("Freshness", "fresh")], not_found),
        (404, vec![], not_found),
    ]);
    let plain = client(script.clone(), &clock);
    let require =
        plain.with_request_options(RequestOptions::new().freshness(FreshnessMode::Require));
    assert!(ongoing(&require).await.unwrap().empty, "fresh and empty");
    assert!(ongoing(&plain).await.unwrap().empty, "automatic ignores it");
}

#[tokio::test]
async fn a_keyed_creates_answer_that_will_not_decode_carries_its_key() {
    let script = Script::new(vec![(201, vec![], "{not json"), (200, vec![], "{not json")]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    // Through `send`, which decodes after the answer is in: `execute` alone never decodes.
    let error = client
        .send::<Value>(client.operation(&routes::CREATE_HABIT, &[]))
        .await
        .unwrap_err();
    assert_eq!(error.code(), ErrorCode::Api);
    assert_eq!(error.http_status(), Some(201));
    assert!(error.idempotency_key().is_some());
    assert_eq!(error.idempotency_key(), script.keys()[0].as_deref());
    let error = client
        .send::<Value>(client.operation(&routes::LIST_BOXES, &[]))
        .await
        .unwrap_err();
    assert_eq!(error.code(), ErrorCode::Api);
    assert_eq!(error.idempotency_key(), None);
}

/// Records each request, then never answers.
#[derive(Default)]
struct Hang(Mutex<Vec<Option<String>>>);

#[async_trait]
impl HttpClient for Hang {
    async fn send(&self, request: Request<Bytes>) -> Result<HttpResponse<Body>, Error> {
        self.0.lock().unwrap().push(
            request
                .headers()
                .get("idempotency-key")
                .map(|value| value.to_str().unwrap().to_string()),
        );
        std::future::pending().await
    }
}

#[tokio::test(start_paused = true)]
async fn a_create_past_the_operation_timeout_fails_carrying_its_key() {
    let hang = Arc::new(Hang::default());
    let clock = ManualClock::new();
    let client = builder(hang.clone(), &clock)
        .operation_timeout(Duration::from_secs(1))
        .build()
        .unwrap();

    let error = create(&client).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::Network);
    assert!(!error.is_retryable(), "a blind resend duplicates");
    let sent = hang.0.lock().unwrap().clone();
    assert_eq!(sent.len(), 1, "no resend and no probe");
    assert!(sent[0].is_some());
    assert_eq!(error.idempotency_key(), sent[0].as_deref());

    // Decoding goes the same way.
    let error = client
        .send::<Value>(client.operation(&routes::CREATE_HABIT, &[]))
        .await
        .unwrap_err();
    assert_eq!(
        error.idempotency_key(),
        hang.0.lock().unwrap()[1].as_deref()
    );

    // Inside a convenience, whose own deadline is the same instant.
    let mut operation = client.operation(&routes::CREATE_HABIT, &[]);
    operation.quiet();
    let info = operation.info.clone();
    let error = client
        .as_operation(&info, Box::pin(client.execute(operation)))
        .await
        .unwrap_err();
    assert!(!error.is_retryable());
    assert_eq!(
        error.idempotency_key(),
        hang.0.lock().unwrap()[2].as_deref()
    );

    // A read that times out is the retryable network error it was.
    let error = read(&client).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::Network);
    assert!(error.is_retryable());
    assert_eq!(error.idempotency_key(), None);
}

#[tokio::test]
async fn the_keyless_resends_lost_answer_is_not_retryable_and_names_no_key() {
    let script = Script::new(vec![(400, vec![], UNSUPPORTED), (LOST, vec![], "")]);
    let clock = ManualClock::new();
    let client = client(script.clone(), &clock);
    let error = create(&client).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::Network);
    assert!(
        !error.is_retryable(),
        "the keyless resend may have created it"
    );
    assert_eq!(error.idempotency_key(), None);
    let keys = script.keys();
    assert_eq!(keys.len(), 2, "no probe or further resend");
    assert!(keys[0].is_some());
    assert_eq!(keys[1], None);

    // A read's lost answer stays retryable.
    script.push([
        (LOST, vec![], ""),
        (LOST, vec![], ""),
        (LOST, vec![], ""),
        (LOST, vec![], ""),
    ]);
    let error = read(&client).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::Network);
    assert!(error.is_retryable());
}

struct Unreachable;

#[async_trait]
impl TokenProvider for Unreachable {
    async fn access_token(&self) -> Result<String, Error> {
        Err(Error::network(std::io::Error::other("issuer unreachable")))
    }
}

#[tokio::test]
async fn a_signing_failure_before_anything_went_out_is_left_as_it_was() {
    let script = Script::new(vec![]);
    let clock = ManualClock::new();
    let client = builder(script.clone(), &clock)
        .token_provider(Unreachable)
        .build()
        .unwrap()
        .with_idempotency_key("key-unsent")
        .unwrap();
    let error = create(&client).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::Network);
    assert!(error.is_retryable(), "nothing went out");
    assert_eq!(error.idempotency_key(), None);
    assert!(script.sent().is_empty());
}

/// Refuses the first request's key as unsupported, then never answers.
#[derive(Default)]
struct RefuseThenHang(Hang);

#[async_trait]
impl HttpClient for RefuseThenHang {
    async fn send(&self, request: Request<Bytes>) -> Result<HttpResponse<Body>, Error> {
        if self.0.0.lock().unwrap().is_empty() {
            self.0.0.lock().unwrap().push(
                request
                    .headers()
                    .get("idempotency-key")
                    .map(|value| value.to_str().unwrap().to_string()),
            );
            Ok(answer((400, vec![], UNSUPPORTED)))
        } else {
            self.0.send(request).await
        }
    }
}

/// The operation timeout drops the keyless resend from outside the work, where only the
/// record can say what went out: a create did, and its key was refused, so the timeout is
/// not retryable and names no key.
#[tokio::test(start_paused = true)]
async fn the_keyless_resend_past_the_operation_timeout_is_not_retryable_and_names_no_key() {
    let transport = Arc::new(RefuseThenHang::default());
    let clock = ManualClock::new();
    let client = builder(transport.clone(), &clock)
        .operation_timeout(Duration::from_secs(1))
        .build()
        .unwrap();

    let error = create(&client).await.unwrap_err();
    assert_eq!(error.code(), ErrorCode::Network);
    assert!(
        !error.is_retryable(),
        "the keyless resend may have created it"
    );
    assert_eq!(error.idempotency_key(), None);
    let keys = transport.0.0.lock().unwrap().clone();
    assert_eq!(keys.len(), 2, "the keyed request and the keyless resend");
    assert!(keys[0].is_some());
    assert_eq!(keys[1], None);
}
