//! The URL resolver against the shared conformance vectors
//! (conformance/vectors/url-resolution.json, docs/url-resolution.md "Conformance").

mod support;

use std::path::Path;

use hey_sdk::{
    Client, Config, ErrorCode, ResolvedUrl, ResourceKind, ResourceParamValue, StaticTokenProvider,
};
use serde_json::Value;

use support::http_client;

fn client(base_url: &str) -> Client {
    Client::builder(Config::default().with_base_url(base_url))
        .token_provider(StaticTokenProvider::new("test"))
        .http_client(http_client())
        .build()
        .unwrap()
}

/// The shared vectors, or `None` from the published crate, which carries the tests but not the
/// repository's conformance directory. In the repository (where `openapi.json` sits two levels
/// up) a missing file is a failure, not a skip.
fn vectors() -> Option<Value> {
    let root = Path::new(env!("CARGO_MANIFEST_DIR")).join("../..");
    let path = root.join("conformance/vectors/url-resolution.json");
    match std::fs::read_to_string(&path) {
        Ok(text) => Some(serde_json::from_str(&text).unwrap()),
        Err(e) if root.join("openapi.json").exists() => panic!("{}: {e}", path.display()),
        Err(_) => None,
    }
}

fn check(client: &Client, case: &Value) -> Result<(), String> {
    let url = case["url"].as_str().ok_or("no url")?;
    let origins: Vec<&str> = case["origins"]
        .as_array()
        .map(|a| a.iter().map(|o| o.as_str().unwrap()).collect())
        .unwrap_or_default();
    let expect = &case["expect"];
    let got = client.resolve_url(url, &origins);
    if let Some(error) = expect["error"].as_str() {
        assert_eq!(error, "usage");
        return match got {
            Err(e) if e.code() == ErrorCode::Usage => Ok(()),
            other => Err(format!("want a usage error, got {other:?}")),
        };
    }
    let got = got.map_err(|e| format!("unexpected error: {e}"))?;
    let outcome = expect["outcome"].as_str().ok_or("no outcome")?;
    if got.outcome() != outcome {
        return Err(format!(
            "outcome = {}, want {outcome} ({got:?})",
            got.outcome()
        ));
    }
    let ResolvedUrl::Resource(r) = got else {
        return Ok(());
    };
    if r.kind.as_str() != expect["kind"] || r.operation != expect["operation"] {
        return Err(format!(
            "kind, operation = {} {}, want {} {}",
            r.kind.as_str(),
            r.operation,
            expect["kind"],
            expect["operation"]
        ));
    }
    if r.anchor != expect["anchor"].as_i64() {
        return Err(format!(
            "anchor = {:?}, want {}",
            r.anchor, expect["anchor"]
        ));
    }
    let want = expect["params"].as_array().ok_or("no params")?;
    let got_params: Vec<Value> = r
        .params
        .iter()
        .map(|p| match &p.value {
            ResourceParamValue::Id(id) => serde_json::json!({"name": p.name, "value": id}),
            ResourceParamValue::Date(d) => serde_json::json!({"name": p.name, "value": d}),
            other => panic!("unknown value {other:?}"),
        })
        .collect();
    if &got_params != want {
        return Err(format!("params = {got_params:?}, want {want:?}"));
    }
    Ok(())
}

#[test]
fn every_conformance_vector_resolves_as_written() {
    let Some(v) = vectors() else {
        eprintln!("the conformance vectors are not in the package; they run in the repository");
        return;
    };
    let client = client(v["config"]["base_url"].as_str().unwrap());
    let cases = v["cases"].as_array().unwrap();
    assert!(cases.len() > 200, "only {} cases", cases.len());
    let mut ran = 0;
    let failures: Vec<String> = cases
        .iter()
        .filter_map(|case| {
            ran += 1;
            check(&client, case)
                .err()
                .map(|e| format!("{}: {e}", case["name"]))
        })
        .collect();
    assert_eq!(ran, cases.len());
    assert!(
        failures.is_empty(),
        "{} of {} failed:\n{}",
        failures.len(),
        ran,
        failures.join("\n")
    );
}

#[test]
fn a_plain_http_base_url_is_its_own_origin() {
    let client = Client::builder(
        Config::default()
            .with_base_url("http://hey.internal.example:3000")
            .with_plain_http_allowed(true),
    )
    .token_provider(StaticTokenProvider::new("test"))
    .http_client(http_client())
    .build()
    .unwrap();
    let got = client
        .resolve_url(
            "http://hey.internal.example:3000/topics/1000008#__entry_1000011",
            &[],
        )
        .unwrap();
    let r = got.resource().unwrap();
    assert_eq!(r.kind, ResourceKind::Topic);
    assert_eq!(r.id("topicId"), Some(1_000_008));
    assert_eq!(r.anchor, Some(1_000_011));
    assert_eq!(
        client
            .resolve_url("https://app.hey.com/topics/1000008", &[])
            .unwrap(),
        ResolvedUrl::Foreign
    );
}

#[test]
fn the_base_origin_counts_as_configured_and_as_parsed() {
    let client = client("http://127.1:3000");
    for url in [
        "http://127.1:3000/topics/42",
        "http://127.0.0.1:3000/topics/42",
    ] {
        assert!(
            client.resolve_url(url, &[]).unwrap().resource().is_some(),
            "{url}"
        );
    }
    assert_eq!(
        client
            .resolve_url("http://127.0.0.2:3000/topics/42", &[])
            .unwrap(),
        ResolvedUrl::Foreign
    );
}

#[test]
fn a_date_label_reads_as_a_date_and_not_an_id() {
    let client = client("https://app.hey.com");
    let got = client
        .resolve_url(
            "https://app.hey.com/calendar/days/2026-12-08/journal_entry",
            &[],
        )
        .unwrap();
    let r = got.resource().unwrap();
    assert_eq!(r.date("day"), Some("2026-12-08"));
    assert_eq!(r.id("day"), None);
}
