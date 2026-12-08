//! Reads `openapi.json`'s open enums back as one enum.
//!
//! `openapi.json` writes an open enum as `anyOf: [{type, enum}, {type}]` beside
//! `x-hey-open-enum: true`, the form generators outside this repo decode a new value with.
//! This generator reads the document through [`collapse_open_enums`], so what it emits does
//! not depend on which of the two forms the document uses. The contract every generator's
//! collapse meets is `spec/open-enum-collapse.json`; `scripts/collapse-open-enums` is Go's.

use serde_json::{Map, Value};

const OPEN_ENUM: &str = "x-hey-open-enum";

/// The document with every component open enum collapsed to `{type, …, enum,
/// x-hey-open-enum}`; an error names the first malformed wrapper.
pub(crate) fn collapse_open_enums(mut spec: Value) -> Result<Value, String> {
    if let Some(schemas) = spec
        .get_mut("components")
        .and_then(|components| components.get_mut("schemas"))
        .and_then(Value::as_object_mut)
    {
        for (name, schema) in schemas.iter_mut() {
            *schema = collapse_open_enum(name, schema)?;
        }
    }
    Ok(spec)
}

/// One schema read back as one enum. A schema that is not a wrapper comes back as it was;
/// a wrapper that is malformed, or one not marked open, is refused by name.
pub(crate) fn collapse_open_enum(name: &str, schema: &Value) -> Result<Value, String> {
    let Some(object) = schema.as_object() else {
        return Ok(schema.clone());
    };
    if object.get(OPEN_ENUM) != Some(&Value::Bool(true)) {
        return if is_wrapper(object.get("anyOf")) {
            Err(format!(
                "{name}: anyOf [enum, string] without {OPEN_ENUM}: true"
            ))
        } else {
            Ok(schema.clone())
        };
    }
    let Some(any_of) = object.get("anyOf") else {
        return Ok(schema.clone());
    };
    if object.contains_key("enum") || object.contains_key("type") || !is_wrapper(Some(any_of)) {
        return Err(format!(
            "{name}: {OPEN_ENUM} wrapper must be exactly anyOf [{{type, enum}}, {{type}}] of one type, with no type or enum beside it"
        ));
    }
    let known = &any_of[0];
    let mut collapsed = Map::new();
    collapsed.insert("type".into(), known["type"].clone());
    for (key, value) in object {
        if key != "anyOf" && key != OPEN_ENUM {
            collapsed.insert(key.clone(), value.clone());
        }
    }
    collapsed.insert("enum".into(), known["enum"].clone());
    collapsed.insert(OPEN_ENUM.into(), Value::Bool(true));
    Ok(Value::Object(collapsed))
}

/// `[{type, enum}, {type}]`: the known values, then any string of the same type.
fn is_wrapper(any_of: Option<&Value>) -> bool {
    let Some([known, open]) = any_of.and_then(Value::as_array).map(Vec::as_slice) else {
        return false;
    };
    let (Some(known), Some(open)) = (known.as_object(), open.as_object()) else {
        return false;
    };
    let mut keys: Vec<&str> = known.keys().map(String::as_str).collect();
    keys.sort_unstable();
    keys == ["enum", "type"]
        && known["type"].is_string()
        && known["enum"]
            .as_array()
            .is_some_and(|values| !values.is_empty())
        && open.len() == 1
        && open.get("type") == Some(&known["type"])
}

#[cfg(test)]
mod tests {
    use super::*;

    fn contract() -> Value {
        let path = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("../../spec/open-enum-collapse.json");
        serde_json::from_str(&std::fs::read_to_string(path).unwrap()).unwrap()
    }

    // Compared as strings: `Value` equality ignores key order, and the contract fixes it.
    fn text(value: &Value) -> String {
        serde_json::to_string(value).unwrap()
    }

    #[test]
    fn reads_the_any_of_wrapper_back_as_one_enum() {
        let contract = contract();
        assert_eq!(
            text(&collapse_open_enums(contract["wrapped"].clone()).unwrap()),
            text(&contract["collapsed"])
        );
    }

    #[test]
    fn leaves_the_collapsed_form_as_it_is() {
        let contract = contract();
        assert_eq!(
            text(&collapse_open_enums(contract["collapsed"].clone()).unwrap()),
            text(&contract["collapsed"])
        );
    }

    #[test]
    fn refuses_every_malformed_wrapper_by_name() {
        let contract = contract();
        let refused = contract["refused"].as_array().unwrap();
        assert!(!refused.is_empty());
        for entry in refused {
            let why = entry["why"].as_str().unwrap();
            let error = collapse_open_enum("Bad", &entry["schema"]).expect_err(why);
            assert!(error.contains("Bad"), "{why}: {error}");
            // Through the whole document too, which is the path the generator takes.
            let document =
                serde_json::json!({ "components": { "schemas": { "Bad": entry["schema"] } } });
            let error = collapse_open_enums(document).expect_err(why);
            assert!(error.contains("Bad"), "{why}: {error}");
        }
    }
}
