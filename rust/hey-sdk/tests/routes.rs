//! The route table: filling and recognizing paths, and every modelled operation listed once.

use std::collections::HashSet;

use hey_sdk::routes::{self, ROUTES, ScopeGrant, ScopeRequirement, TokenScope};
use hey_sdk::url::router;

#[test]
fn filling_a_route_substitutes_and_encodes_its_parameters() {
    assert_eq!(routes::GET_BOX.fill(&[&123]), "/boxes/123");
    assert_eq!(
        routes::GET_BOX_GROUP.fill(&[&24090, &9]),
        "/boxes/24090/groups/9"
    );
    assert_eq!(
        routes::GET_JOURNAL_ENTRY.fill(&[&"2026-03-04"]),
        "/calendar/days/2026-03-04/journal_entry"
    );
    assert_eq!(
        routes::GET_JOURNAL_ENTRY.fill(&[&"a day off"]),
        "/calendar/days/a%20day%20off/journal_entry"
    );
}

#[test]
fn the_router_names_the_operation_a_pasted_url_refers_to() {
    let matched = router()
        .recognize("https://app.hey.com/boxes/24090/groups/9")
        .unwrap();

    assert_eq!(matched.operation(), "GetBoxGroup");
    assert_eq!(matched.resource, "Boxes");
    assert_eq!(matched.pattern, "/boxes/{boxId}/groups/{groupId}");
    assert_eq!(
        matched.params,
        [("boxId", "24090".to_string()), ("groupId", "9".to_string())]
    );
    assert_eq!(matched.resource_id(), Some("9"));
}

#[test]
fn every_modelled_route_is_listed_once() {
    let ids: HashSet<&str> = ROUTES.iter().map(|route| route.id).collect();

    assert_eq!(ids.len(), ROUTES.len());
    match modelled_operations() {
        Some(modelled) => assert_eq!(ROUTES.len(), modelled),
        None => eprintln!(
            "openapi.json is not in the package; the route count is checked in the repository"
        ),
    }
}

/// How many operations `openapi.json` models: one per HTTP method under each path. `None`
/// from the published crate, which carries the tests but not the model they were generated
/// from; in the repository the file is always there.
fn modelled_operations() -> Option<usize> {
    let path = concat!(env!("CARGO_MANIFEST_DIR"), "/../../openapi.json");
    let openapi: serde_json::Value =
        serde_json::from_str(&std::fs::read_to_string(path).ok()?).unwrap();
    Some(
        openapi["paths"]
            .as_object()
            .unwrap()
            .values()
            .flat_map(|item| item.as_object().unwrap().keys())
            .filter(|method| matches!(method.as_str(), "get" | "post" | "put" | "patch" | "delete"))
            .count(),
    )
}

/// Every route's token scope is the one `behavior-model.json` states for its operation,
/// grant for grant in the model's order, and an operation the model gives none is one HEY
/// takes unsigned.
#[test]
fn every_routes_token_scope_is_the_behavior_models() {
    let Some(behavior) = behavior_model() else {
        eprintln!(
            "behavior-model.json is not in the package; token scopes are checked in the repository"
        );
        return;
    };
    let mut scoped = 0;
    for route in ROUTES {
        let semantics = &behavior["operations"][route.id];
        assert!(
            semantics.is_object(),
            "{} is not in behavior-model.json",
            route.id
        );
        let scope = &semantics["token_scope"];
        if scope.is_null() {
            assert!(
                route.unsigned,
                "{} is signed but has no token scope",
                route.id
            );
            assert_eq!(
                route.token_scope,
                TokenScope {
                    any_of: &[],
                    requires: &[]
                },
                "{}",
                route.id
            );
        } else {
            scoped += 1;
            assert!(
                !route.unsigned,
                "{} is unsigned but has a token scope",
                route.id
            );
            assert_eq!(
                grants(&route.token_scope),
                model_grants(scope),
                "{}",
                route.id
            );
            assert_eq!(
                requirements(&route.token_scope),
                model_requirements(scope),
                "{}",
                route.id
            );
        }
    }
    assert!(scoped > 0, "no route carries a token scope");
}

type Grant = (Vec<String>, Option<String>);

fn grants(scope: &TokenScope) -> Vec<Grant> {
    scope
        .any_of
        .iter()
        .map(|ScopeGrant { scopes, since }| {
            (
                scopes.iter().map(ToString::to_string).collect(),
                since.map(str::to_string),
            )
        })
        .collect()
}

fn model_grants(scope: &serde_json::Value) -> Vec<Grant> {
    scope["any_of"]
        .as_array()
        .unwrap()
        .iter()
        .map(|grant| {
            (
                grant["scopes"]
                    .as_array()
                    .unwrap()
                    .iter()
                    .map(|scope| scope.as_str().unwrap().to_string())
                    .collect(),
                grant["since"].as_str().map(str::to_string),
            )
        })
        .collect()
}

fn requirements(scope: &TokenScope) -> Vec<(String, String)> {
    scope
        .requires
        .iter()
        .map(|ScopeRequirement { scope, when }| ((*scope).to_string(), (*when).to_string()))
        .collect()
}

fn model_requirements(scope: &serde_json::Value) -> Vec<(String, String)> {
    scope["requires"]
        .as_array()
        .unwrap()
        .iter()
        .map(|requirement| {
            (
                requirement["scope"].as_str().unwrap().to_string(),
                requirement["when"].as_str().unwrap().to_string(),
            )
        })
        .collect()
}

/// `behavior-model.json`, which the repository has beside `openapi.json` and the published
/// crate does not.
fn behavior_model() -> Option<serde_json::Value> {
    let path = concat!(env!("CARGO_MANIFEST_DIR"), "/../../behavior-model.json");
    Some(serde_json::from_str(&std::fs::read_to_string(path).ok()?).unwrap())
}
