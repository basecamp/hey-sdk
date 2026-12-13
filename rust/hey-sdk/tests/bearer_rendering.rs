//! Bearer members render redacted (SECURITY.md "Bearer members render redacted"; ported
//! from basecamp-sdk#1234). Rust redacts wider than the bearer set: every member whose
//! `x-hey-sensitive` says redact is a `SensitiveString`, so `{:?}` and `{:#?}` print
//! `[REDACTED]` wherever the value sits, and serde keeps it. These tests hold the bearer
//! members among them, read from the spec the crate embeds, and hold that no hook argument
//! carries one.
#![allow(clippy::unwrap_used, clippy::expect_used)]

mod support;

use std::collections::BTreeSet;
use std::fmt::Write as _;
use std::sync::{Arc, Mutex};

use hey_sdk::models::{
    CreateSudoSessionRequestContent, CreateTokenRequestContent,
    GetAccountExportDownloadResponseContent, GetAccountInvoiceResponseContent,
    GetStorefrontLocationResponseContent, OAuthToken, RevokeTokenRequestContent,
};
use hey_sdk::oauth::{ExchangeRequest, RefreshRequest, Token};
use hey_sdk::observability::{Hooks, OperationInfo, OperationState, RequestInfo, RequestResult};
use hey_sdk::{Error, OPENAPI_JSON, SensitiveString};
use serde::Serialize;
use serde::de::DeserializeOwned;
use serde_json::{Value, json};
use wiremock::matchers::{method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

/// Every (schema, member) whose `x-hey-sensitive` marks it bearer.
fn bearer_members() -> BTreeSet<(String, String)> {
    let spec: Value = serde_json::from_str(OPENAPI_JSON).unwrap();
    let mut out = BTreeSet::new();
    for (name, schema) in spec["components"]["schemas"].as_object().unwrap() {
        let Some(properties) = schema["properties"].as_object() else {
            continue;
        };
        for (member, property) in properties {
            if property["x-hey-sensitive"]["bearer"] == Value::Bool(true) {
                out.insert((name.clone(), member.clone()));
            }
        }
    }
    out
}

fn canary(schema: &str, member: &str) -> String {
    format!("canary-{schema}-{member}-7f3a")
}

/// A wire value of the schema with every bearer member set to its canary, the rest of
/// what it requires filled with plain values.
fn wire(schema: &str, members: &[&str]) -> Value {
    let mut value = match schema {
        "CreateTokenRequestContent" => {
            json!({"grant_type": "authorization_code", "client_id": "client", "install_id": "install"})
        }
        "OAuthToken" => json!({"token_type": "Bearer", "expires_in": 3600}),
        "RevokeTokenRequestContent" => json!({"client_id": "client"}),
        _ => json!({}),
    };
    for member in members {
        value[*member] = Value::from(canary(schema, member));
    }
    value
}

fn renderings<T: std::fmt::Debug>(value: &T) -> Vec<String> {
    vec![
        format!("{value:?}"),
        format!("{value:#?}"),
        format!("{:?}", vec![value]),
        format!("{:?}", Some(value)),
        format!("{:?}", (value, 1)),
    ]
}

fn assert_redacts<T: std::fmt::Debug>(value: &T, secrets: &[String]) {
    for text in renderings(value) {
        for secret in secrets {
            assert!(!text.contains(secret.as_str()), "renders {secret}: {text}");
        }
        assert!(text.contains("[REDACTED]"), "no [REDACTED]: {text}");
    }
}

/// Decodes the schema's canary-filled wire value as `T`, holds that every printing of it
/// redacts each bearer member, and that serde puts the value back on the wire.
fn check<T: std::fmt::Debug + DeserializeOwned + Serialize>(schema: &str, members: &[&str]) {
    let wire = wire(schema, members);
    let value: T = serde_json::from_value(wire.clone()).unwrap();
    let secrets: Vec<String> = members.iter().map(|m| canary(schema, m)).collect();
    assert_redacts(&value, &secrets);
    let back = serde_json::to_value(&value).unwrap();
    for member in members {
        assert_eq!(
            back[*member], wire[*member],
            "{schema}.{member} on the wire"
        );
    }
}

/// The bearer members this file renders: a member the spec marks bearer and no test here
/// renders fails, so a new one is a test to write rather than a gap.
const RENDERED: &[(&str, &[&str])] = &[
    ("CreateSudoSessionRequestContent", &["password"]),
    (
        "CreateTokenRequestContent",
        &["code", "code_verifier", "refresh_token"],
    ),
    ("GetAccountExportDownloadResponseContent", &["url"]),
    ("GetAccountInvoiceResponseContent", &["url"]),
    ("GetStorefrontLocationResponseContent", &["url"]),
    ("OAuthToken", &["access_token", "refresh_token"]),
    ("RevokeTokenRequestContent", &["token"]),
];

#[test]
fn the_spec_marks_bearer_exactly_the_members_rendered_here() {
    let rendered: BTreeSet<(String, String)> = RENDERED
        .iter()
        .flat_map(|(schema, members)| {
            members
                .iter()
                .map(|member| ((*schema).to_owned(), (*member).to_owned()))
        })
        .collect();
    assert_eq!(bearer_members(), rendered);
}

#[test]
fn every_generated_type_with_a_bearer_member_prints_it_redacted() {
    for (schema, members) in RENDERED {
        match *schema {
            "CreateSudoSessionRequestContent" => {
                check::<CreateSudoSessionRequestContent>(schema, members);
            }
            "CreateTokenRequestContent" => check::<CreateTokenRequestContent>(schema, members),
            "GetAccountExportDownloadResponseContent" => {
                check::<GetAccountExportDownloadResponseContent>(schema, members);
            }
            "GetAccountInvoiceResponseContent" => {
                check::<GetAccountInvoiceResponseContent>(schema, members);
            }
            "GetStorefrontLocationResponseContent" => {
                check::<GetStorefrontLocationResponseContent>(schema, members);
            }
            "OAuthToken" => {
                check::<OAuthToken>(schema, members);
                // The hand-written token the OAuth flow answers stands for the same schema.
                check::<Token>(schema, members);
            }
            "RevokeTokenRequestContent" => check::<RevokeTokenRequestContent>(schema, members),
            other => panic!("no type renders {other}"),
        }
    }
}

#[test]
fn the_oauth_requests_print_their_credentials_redacted() {
    let exchange = ExchangeRequest {
        token_endpoint: "https://hey.test/oauth/tokens".into(),
        code: SensitiveString::from("canary-code-7f3a"),
        redirect_uri: "app://callback".into(),
        client_id: "client".into(),
        client_secret: Some(SensitiveString::from("canary-secret-7f3a")),
        code_verifier: SensitiveString::from("canary-verifier-7f3a"),
        ..Default::default()
    };
    assert_redacts(
        &exchange,
        &[
            "canary-code-7f3a".into(),
            "canary-secret-7f3a".into(),
            "canary-verifier-7f3a".into(),
        ],
    );
    let refresh = RefreshRequest {
        token_endpoint: "https://hey.test/oauth/tokens".into(),
        refresh_token: SensitiveString::from("canary-refresh-7f3a"),
        client_id: "client".into(),
        client_secret: Some(SensitiveString::from("canary-secret-7f3a")),
        ..Default::default()
    };
    assert_redacts(
        &refresh,
        &["canary-refresh-7f3a".into(), "canary-secret-7f3a".into()],
    );
}

/// Everything the SDK hands a hook, as a hook that logs it would render it.
#[derive(Default)]
struct Recording(Mutex<Vec<String>>);

impl Recording {
    fn push(&self, line: String) {
        self.0.lock().unwrap().push(line);
    }
}

fn chain(error: Option<&Error>) -> String {
    let mut text = String::new();
    let mut next: Option<&dyn std::error::Error> = error.map(|e| e as &dyn std::error::Error);
    while let Some(e) = next {
        let _ = write!(text, "{e} {e:?} ");
        next = e.source();
    }
    text
}

impl Hooks for Recording {
    fn on_operation_start(&self, op: &OperationInfo) -> OperationState {
        self.push(format!("{op:?}"));
        None
    }
    fn on_operation_end(
        &self,
        op: &OperationInfo,
        _state: OperationState,
        outcome: Result<(), &Error>,
        _duration: std::time::Duration,
    ) {
        self.push(format!("{op:?} {outcome:?} {}", chain(outcome.err())));
    }
    fn on_request_start(&self, info: &RequestInfo) {
        self.push(format!("{info:?}"));
    }
    fn on_request_end(&self, info: &RequestInfo, result: &RequestResult<'_>) {
        self.push(format!("{info:?} {result:?} {}", chain(result.error)));
    }
    fn on_retry(&self, info: &RequestInfo, next: u32, cause: &Error) {
        self.push(format!("{info:?} {next} {}", chain(Some(cause))));
    }
}

const PASSWORD: &str = "canary-password-7f3a";
const ACCESS: &str = "canary-access-7f3a";
const REFRESH: &str = "canary-refresh-7f3a";
const SIGNED: &str = "canary-signature-7f3a";

#[tokio::test]
async fn hooks_never_carry_a_bearer_value_on_success_or_failure() {
    let server = MockServer::start().await;
    Mock::given(method("POST"))
        .and(path("/oauth/tokens.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "access_token": ACCESS, "token_type": "Bearer", "refresh_token": REFRESH, "expires_in": 3600
        })))
        .mount(&server)
        .await;
    // Failure: a 422 whose body echoes the password.
    Mock::given(method("POST"))
        .and(path("/sessions/sudo.json"))
        .respond_with(
            ResponseTemplate::new(422)
                .set_body_json(json!({"error": "Invalid password", "password": PASSWORD})),
        )
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/accounts/5/invoices/7.json"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "url": format!("https://storage.example.com/invoice.pdf?X-Signature={SIGNED}")
        })))
        .mount(&server)
        .await;
    let recording = Arc::new(Recording::default());
    let client = support::builder(&server)
        .hooks(recording.clone())
        .build()
        .unwrap();

    let body: CreateTokenRequestContent = serde_json::from_value(json!({
        "grant_type": "refresh_token", "client_id": "client", "install_id": "install",
        "refresh_token": REFRESH
    }))
    .unwrap();
    client.oauth().create_token(&body).await.unwrap();
    let sudo: CreateSudoSessionRequestContent =
        serde_json::from_value(json!({ "password": PASSWORD })).unwrap();
    let refused = client
        .identity()
        .create_sudo_session(&sudo)
        .await
        .unwrap_err();
    assert_eq!(refused.http_status(), Some(422));
    client.accounts().get_invoice(5, 7).await.unwrap();

    let lines = recording.0.lock().unwrap();
    assert!(lines.len() >= 9, "{lines:?}");
    for line in lines.iter() {
        for canary in [PASSWORD, ACCESS, REFRESH, SIGNED] {
            assert!(!line.contains(canary), "a hook carries {canary}: {line}");
        }
    }
}
