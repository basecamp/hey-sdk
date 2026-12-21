use std::collections::BTreeMap;

use hey_sdk::DateTime;
use hey_sdk::routes::ROUTES;
use serde::Deserialize;
use serde_json::{Map, Value};

pub type Params = Map<String, Value>;

/// One conformance case, as `conformance/tests/*.json` writes it. Keys the runner does
/// not read are ignored.
#[derive(Debug, Default, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct TestCase {
    pub name: String,
    pub description: String,
    pub operation: String,
    pub method: String,
    pub path: String,
    pub path_params: Params,
    pub query_params: Params,
    pub request_body: Params,
    pub mock_responses: Vec<MockResponse>,
    pub assertions: Vec<Assertion>,
    pub tags: Vec<String>,
    pub config_overrides: ConfigOverrides,
    /// Invokes the operation this many times against one client, for behavior that only
    /// shows across calls — a cached read revalidating, say. Zero means once.
    pub repeat_operation: u32,
    /// The per-call options every run of the operation is made with.
    pub request_options: CaseRequestOptions,
    /// Calls made, in order, on the same client before the case's own operation, each
    /// taking its answers from the front of `mockResponses`. One that fails fails the case.
    pub prior_calls: Vec<PriorCall>,
}

/// One of a case's `priorCalls`: an operation with its own parameters and options.
#[derive(Debug, Default, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct PriorCall {
    pub operation: String,
    pub method: String,
    pub path: String,
    pub path_params: Params,
    pub query_params: Params,
    pub request_body: Params,
    pub request_options: CaseRequestOptions,
}

/// A case's `requestOptions`: `noCache` and `noRetry` when true, the `freshness` mode
/// (`automatic`, `require`, `omit`) and a caller's `idempotencyKey`.
#[derive(Debug, Default, Clone, Deserialize)]
#[serde(default, rename_all = "camelCase", deny_unknown_fields)]
pub struct CaseRequestOptions {
    pub no_cache: bool,
    pub no_retry: bool,
    pub freshness: Option<String>,
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Default, Clone, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct ConfigOverrides {
    pub base_url: Option<String>,
    pub client_layer: Option<String>,
    pub cache_enabled: bool,
    pub refreshable_credentials: bool,
    pub account_id: Option<i64>,
    pub max_retries: Option<u32>,
    pub base_delay_ms: Option<u64>,
    /// Once the mock server has received this many requests, the credentials fail every
    /// later signing with the SDK's own retryable network error. `0` fails the first.
    pub signing_fails_after: Option<usize>,
    /// The client's own per-request timeout ([`hey_sdk::ClientBuilder::timeout`]).
    pub timeout_ms: Option<u64>,
}

#[derive(Debug, Default, Clone, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct MockResponse {
    pub status: u16,
    pub headers: BTreeMap<String, String>,
    pub body: Option<Value>,
    pub delay: u64,
    /// The server reads the request and closes the connection unanswered.
    pub network_error: bool,
}

impl MockResponse {
    pub fn content_type(&self) -> Option<&str> {
        self.headers
            .iter()
            .find(|(name, _)| name.eq_ignore_ascii_case("content-type"))
            .map(|(_, value)| value.as_str())
    }

    pub fn serves_html(&self) -> bool {
        self.content_type()
            .is_some_and(|value| value.starts_with("text/html"))
    }
}

#[derive(Debug, Default, Deserialize)]
#[serde(default)]
pub struct Assertion {
    #[serde(rename = "type")]
    pub kind: String,
    pub expected: Value,
    pub min: f64,
    pub max: f64,
    pub path: String,
    /// The request an assertion reads, 0-based and negative from the end.
    pub index: Option<i64>,
    /// The second request `requestHeaderSame` reads.
    #[serde(rename = "otherIndex")]
    pub other_index: Option<i64>,
}

/// The hand-written form conveniences the HEY layer runs (`execute_hey_operation`). Each
/// sends to HEY's browser path as written, with no `.json` suffix.
const FORM_CONVENIENCES: &[&str] = &[
    "CreateContactImport",
    "UndoBulkReplySend",
    "UpdateTimeTrackCategory",
];

impl TestCase {
    pub fn is_hey_layer(&self) -> bool {
        self.config_overrides.client_layer.as_deref() == Some("hey")
    }

    pub fn runs(&self) -> u32 {
        self.repeat_operation.max(1)
    }

    /// A prior call as a case of its own on this case's client layer, for the dispatch to
    /// run: its operation, parameters and options, and this case's configuration.
    pub fn prior(&self, call: &PriorCall) -> TestCase {
        TestCase {
            name: format!("{} (prior call {})", self.name, call.operation),
            operation: call.operation.clone(),
            method: call.method.clone(),
            path: call.path.clone(),
            path_params: call.path_params.clone(),
            query_params: call.query_params.clone(),
            request_body: call.request_body.clone(),
            config_overrides: self.config_overrides.clone(),
            request_options: call.request_options.clone(),
            ..TestCase::default()
        }
    }

    /// Whether the case's operation reads a page HEY serves as HTML, or a file it downloads,
    /// which the SDK asks for as written rather than with a `.json` suffix. The route says so,
    /// whatever the mock answers: an error case for such an operation mocks JSON and still
    /// goes there.
    pub fn asks_as_written(&self) -> bool {
        ROUTES
            .iter()
            .any(|route| route.id == self.operation && (route.html || route.download.is_some()))
    }

    /// Whether the case's operation is a hand-written form convenience, which posts to HEY's
    /// browser path as written: a form write has no `.json` twin.
    pub fn sends_a_form(&self) -> bool {
        self.is_hey_layer() && FORM_CONVENIENCES.contains(&self.operation.as_str())
    }

    /// Whether the case looks at what the SDK does with the `Link` header. Following it
    /// otherwise would ask the mock server for a response it does not have.
    pub fn follows_next_page(&self) -> bool {
        self.assertions
            .iter()
            .any(|assertion| assertion.kind == "urlOrigin")
    }
}

pub fn int64_param(params: &Params, key: &str) -> i64 {
    params.get(key).and_then(Value::as_i64).unwrap_or_default()
}

pub fn int32_param(params: &Params, key: &str) -> i32 {
    i32::try_from(int64_param(params, key)).unwrap_or_default()
}

pub fn int64_list_param(params: &Params, key: &str) -> Vec<i64> {
    value_list(params, key)
        .iter()
        .filter_map(Value::as_i64)
        .collect()
}

pub fn int32_list_param(params: &Params, key: &str) -> Option<Vec<i32>> {
    let values = params.get(key)?.as_array()?;
    Some(
        values
            .iter()
            .filter_map(Value::as_i64)
            .filter_map(|value| i32::try_from(value).ok())
            .collect(),
    )
}

pub fn string_param(params: &Params, key: &str) -> String {
    params
        .get(key)
        .and_then(Value::as_str)
        .unwrap_or_default()
        .to_string()
}

pub fn string_list_param(params: &Params, key: &str) -> Vec<String> {
    value_list(params, key)
        .iter()
        .filter_map(Value::as_str)
        .map(str::to_string)
        .collect()
}

pub fn optional_string_list_param(params: &Params, key: &str) -> Option<Vec<String>> {
    let values = params.get(key)?.as_array()?;
    Some(
        values
            .iter()
            .filter_map(Value::as_str)
            .map(str::to_string)
            .collect(),
    )
}

/// The value when the key carries a string, as the Go runner's `getStringPtrParam` reads it.
pub fn string_ptr_param(params: &Params, key: &str) -> Option<String> {
    params.get(key).and_then(Value::as_str).map(str::to_string)
}

pub fn bool_ptr_param(params: &Params, key: &str) -> Option<bool> {
    params.get(key).and_then(Value::as_bool)
}

/// The value when it is a non-empty string, for the wire fields an empty string omits.
pub fn non_empty_string_param(params: &Params, key: &str) -> Option<String> {
    string_ptr_param(params, key).filter(|value| !value.is_empty())
}

/// The value when the key is there at all, for the optional parameters a case sends by
/// naming them and omits by leaving them out.
pub fn gated_string_param(params: &Params, key: &str) -> Option<String> {
    if params.contains_key(key) {
        Some(string_param(params, key))
    } else {
        None
    }
}

pub fn gated_int64_param(params: &Params, key: &str) -> Option<i64> {
    if params.contains_key(key) {
        Some(int64_param(params, key))
    } else {
        None
    }
}

pub fn gated_int32_param(params: &Params, key: &str) -> Option<i32> {
    if params.contains_key(key) {
        Some(int32_param(params, key))
    } else {
        None
    }
}

pub fn date_time_param(params: &Params, key: &str) -> DateTime {
    serde_json::from_value(Value::String(string_param(params, key))).unwrap_or_default()
}

fn value_list<'a>(params: &'a Params, key: &str) -> &'a [Value] {
    params
        .get(key)
        .and_then(Value::as_array)
        .map(Vec::as_slice)
        .unwrap_or_default()
}
