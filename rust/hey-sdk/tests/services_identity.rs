//! Wire-level tests for the `identity` service: what each call sends and how it reads what HEY answers, against literal bodies.

mod support;

use hey_sdk::services::TimeFormat;
use jiff::civil::Weekday;
use serde_json::{Value, json};
use wiremock::matchers::{method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

use support::client;

// HEY reads a null contact_id as "the last used address" and answers 400 when the key is
// missing, so None has to go out as an explicit null rather than be left out. The raw bytes
// are compared, since a decoded map can read a missing key and a null alike.
#[tokio::test]
async fn the_default_sender_goes_out_as_a_contact_or_an_explicit_null() {
    let server = MockServer::start().await;
    Mock::given(method("PUT"))
        .and(path("/identity/default_sender.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;
    let client = client(&server);

    client
        .identity()
        .set_default_sender(Some(315))
        .await
        .unwrap();
    client.identity().set_default_sender(None).await.unwrap();

    let requests = server.received_requests().await.unwrap();
    let bodies: Vec<&str> = requests
        .iter()
        .map(|r| std::str::from_utf8(&r.body).unwrap())
        .collect();
    assert_eq!(
        bodies,
        vec![
            r#"{"identity_default_sender":{"contact_id":315}}"#,
            r#"{"identity_default_sender":{"contact_id":null}}"#,
        ]
    );
}

// The convenience sends the generated route, so the client forgets the default sender it
// remembered just as the generated method makes it.
#[tokio::test]
async fn choosing_the_last_used_address_forgets_the_remembered_sender() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/identity.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "id": 1,
            "senders": [{ "id": 314, "default": true }]
        })))
        .mount(&server)
        .await;
    Mock::given(method("PUT"))
        .and(path("/identity/default_sender.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;
    let client = client(&server);

    assert_eq!(client.default_sender_id().await.unwrap(), 314);
    client.identity().set_default_sender(None).await.unwrap();
    assert_eq!(client.default_sender_id().await.unwrap(), 314);

    let identity_reads = server
        .received_requests()
        .await
        .unwrap()
        .iter()
        .filter(|r| r.url.path() == "/identity.json")
        .count();
    assert_eq!(identity_reads, 2);
}

// HEY takes the day by name and answers it as the index the identity carries, where 0 is
// Sunday.
#[tokio::test]
async fn the_first_week_day_goes_out_as_a_name_and_comes_back_as_a_day() {
    let server = MockServer::start().await;
    Mock::given(method("PUT"))
        .and(path("/calendar/identity/first_week_day.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({ "first_week_day": 1 })))
        .mount(&server)
        .await;

    let stored = client(&server)
        .identity()
        .set_first_week_day(Weekday::Monday)
        .await
        .unwrap();

    assert_eq!(stored, Weekday::Monday);
    assert_eq!(
        sent_json(&server, 0).await,
        json!({ "identity_preference": { "first_week_day": "monday" } })
    );
}

#[tokio::test]
async fn the_time_format_goes_out_as_the_web_toggles_it() {
    let server = MockServer::start().await;
    Mock::given(method("PUT"))
        .and(path("/identity/time_format.json"))
        .respond_with(
            ResponseTemplate::new(200).set_body_json(json!({ "time_format": "twenty_four_hour" })),
        )
        .up_to_n_times(1)
        .mount(&server)
        .await;
    Mock::given(method("PUT"))
        .and(path("/identity/time_format.json"))
        .respond_with(
            ResponseTemplate::new(200).set_body_json(json!({ "time_format": "twelve_hour" })),
        )
        .mount(&server)
        .await;
    let client = client(&server);

    let twenty_four = client
        .identity()
        .set_time_format(TimeFormat::TwentyFourHour)
        .await
        .unwrap();
    let twelve = client
        .identity()
        .set_time_format(TimeFormat::TwelveHour)
        .await
        .unwrap();

    assert_eq!(twenty_four, TimeFormat::TwentyFourHour);
    assert_eq!(twelve, TimeFormat::TwelveHour);
    assert_eq!(
        sent_json(&server, 0).await,
        json!({ "twenty_four_hour_time_format": true })
    );
    assert_eq!(
        sent_json(&server, 1).await,
        json!({ "twenty_four_hour_time_format": false })
    );
}

#[tokio::test]
async fn a_time_format_reads_back_from_its_name() {
    assert_eq!(
        "twelve_hour".parse::<TimeFormat>().unwrap(),
        TimeFormat::TwelveHour
    );
    assert_eq!(
        "twenty_four_hour".parse::<TimeFormat>().unwrap(),
        TimeFormat::TwentyFourHour
    );
    assert!("military".parse::<TimeFormat>().is_err());
}

async fn sent_json(server: &MockServer, index: usize) -> Value {
    let requests = server.received_requests().await.unwrap();
    serde_json::from_slice(&requests[index].body).unwrap()
}

// Joining and leaving the Spam Corps send nothing and read nothing back: HEY answers 204.
#[tokio::test]
async fn joining_and_leaving_the_spam_corps_answer_no_content() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/my/spam_spotter.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;
    Mock::given(method("DELETE"))
        .and(path("/my/spam_spotter.json"))
        .respond_with(ResponseTemplate::new(204))
        .mount(&server)
        .await;

    client(&server).identity().join_spam_corps().await.unwrap();
    client(&server).identity().leave_spam_corps().await.unwrap();

    let requests = server.received_requests().await.unwrap();
    let sent: Vec<String> = requests
        .iter()
        .map(|r| format!("{} {}", r.method, r.url.path()))
        .collect();
    assert_eq!(
        sent,
        vec![
            "POST /my/spam_spotter.json".to_string(),
            "DELETE /my/spam_spotter.json".to_string()
        ]
    );
    assert!(requests.iter().all(|r| r.body.is_empty()));
}
