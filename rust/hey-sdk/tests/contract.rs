//! The crate carries the contract it was generated from, as `OPENAPI_JSON`.

use hey_sdk::{API_VERSION, OPENAPI_JSON};

#[test]
fn the_carried_contract_is_the_one_api_version_names() {
    let contract: serde_json::Value =
        serde_json::from_str(OPENAPI_JSON).expect("OPENAPI_JSON is JSON");
    assert_eq!(contract["info"]["version"], API_VERSION);
    assert!(
        contract["paths"]
            .as_object()
            .is_some_and(|paths| !paths.is_empty()),
        "the contract has its operations"
    );
}
