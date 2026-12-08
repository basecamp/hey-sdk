use std::collections::BTreeMap;

use heck::{ToPascalCase, ToSnakeCase};
use serde::Deserialize;

#[derive(Deserialize, Default)]
pub(crate) struct Naming {
    #[serde(default)]
    services: BTreeMap<String, String>,
    #[serde(default)]
    operation_services: BTreeMap<String, String>,
    #[serde(default)]
    operation_methods: BTreeMap<String, String>,
    #[serde(default)]
    type_names: BTreeMap<String, String>,
    #[serde(default)]
    service_names: BTreeMap<String, String>,
}

const KEYWORDS: &[&str] = &[
    "abstract", "as", "async", "await", "become", "box", "break", "const", "continue", "crate",
    "do", "dyn", "else", "enum", "extern", "false", "final", "fn", "for", "gen", "if", "impl",
    "in", "let", "loop", "macro", "match", "mod", "move", "mut", "override", "priv", "pub", "ref",
    "return", "self", "static", "struct", "super", "trait", "true", "try", "type", "typeof",
    "unsafe", "unsized", "use", "virtual", "where", "while", "yield",
];

impl Naming {
    pub(crate) fn parse(source: &str) -> Result<Naming, String> {
        toml::from_str(source).map_err(|error| format!("names.toml: {error}"))
    }

    pub(crate) fn service_for(&self, operation_id: &str, tag: &str) -> String {
        if let Some(service) = self.operation_services.get(operation_id) {
            service.clone()
        } else if let Some(service) = self.services.get(tag) {
            service.clone()
        } else {
            tag.to_snake_case()
        }
    }

    pub(crate) fn method_for(&self, operation_id: &str, service: &str) -> Result<String, String> {
        let method = if let Some(method) = self.operation_methods.get(operation_id) {
            method.clone()
        } else {
            let service_words: Vec<String> = service.split('_').map(singular).collect();
            let words: Vec<String> = camel_words(operation_id)
                .into_iter()
                .map(|word| word.to_lowercase())
                .filter(|word| !service_words.contains(&singular(word)))
                .collect();
            words.join("_")
        };
        if method.is_empty() || KEYWORDS.contains(&method.as_str()) {
            Err(format!(
                "{operation_id} becomes `{method}` in {service}; add an [operation_methods] override to names.toml"
            ))
        } else {
            Ok(method)
        }
    }

    /// The type a service's handle is, which is also the service the hooks hear: the
    /// `PascalCase` of its name, unless that would fold an acronym the SDKs keep whole —
    /// `oauth` is `OAuth`, not `Oauth`.
    pub(crate) fn service_name(&self, service: &str) -> String {
        self.service_names
            .get(service)
            .cloned()
            .unwrap_or_else(|| struct_name(service))
    }

    /// What a schema is called in Rust. A shape whose Smithy name collides with something
    /// the language already has is renamed here; the wire is untouched, since a type name
    /// never serializes.
    pub(crate) fn type_for(&self, schema: &str) -> String {
        self.type_names
            .get(schema)
            .cloned()
            .unwrap_or_else(|| schema.to_string())
    }
}

fn struct_name(service: &str) -> String {
    service.to_pascal_case()
}

pub(crate) fn field_ident(wire_name: &str) -> String {
    let ident = wire_name
        .replace(['[', ']'], "_")
        .trim_end_matches('_')
        .to_snake_case();
    if KEYWORDS.contains(&ident.as_str()) {
        format!("r#{ident}")
    } else {
        ident
    }
}

pub(crate) fn constant_name(operation_id: &str) -> String {
    operation_id.to_snake_case().to_uppercase()
}

/// The Rust variant an enum value becomes: `twenty_four_hour` -> `TwentyFourHour`, and a
/// value that would start with a digit gains a `V`.
pub(crate) fn variant_name(value: &str) -> String {
    let name = value.to_pascal_case();
    if name.chars().next().is_some_and(|c| c.is_ascii_digit()) {
        format!("V{name}")
    } else {
        name
    }
}

pub(crate) fn variant_method(variant: &str) -> String {
    format!("is_{}", variant.to_snake_case())
}

fn camel_words(source: &str) -> Vec<String> {
    let mut words = Vec::new();
    let mut current = String::new();
    for character in source.chars() {
        if character.is_uppercase() && !current.is_empty() {
            words.push(std::mem::take(&mut current));
        }
        current.push(character);
    }
    if !current.is_empty() {
        words.push(current);
    }
    words
}

fn singular(word: &str) -> String {
    if let Some(stem) = word.strip_suffix("ies") {
        format!("{stem}y")
    } else if word.ends_with("ses")
        || word.ends_with("xes")
        || word.ends_with("ches")
        || word.ends_with("shes")
    {
        word[..word.len() - 2].to_string()
    } else if word.ends_with('s') && !word.ends_with("ss") {
        word[..word.len() - 1].to_string()
    } else {
        word.to_string()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn methods_drop_the_service_noun() {
        let naming = Naming::default();
        assert_eq!(naming.method_for("ListBoxes", "boxes").unwrap(), "list");
        assert_eq!(
            naming
                .method_for("GetBoxPostingChanges", "postings")
                .unwrap(),
            "get_box_changes"
        );
        assert_eq!(
            naming.method_for("GetTopicEntries", "topics").unwrap(),
            "get_entries"
        );
        assert_eq!(
            naming
                .method_for("ListTimeTrackCategories", "time_tracks")
                .unwrap(),
            "list_categories"
        );
        assert_eq!(
            naming
                .method_for("GetOngoingTimeTrack", "time_tracks")
                .unwrap(),
            "get_ongoing"
        );
        assert_eq!(
            naming.method_for("CreateSticky", "stickies").unwrap(),
            "create"
        );
        assert_eq!(
            naming
                .method_for("UpdateContactClearance", "contacts")
                .unwrap(),
            "update_clearance"
        );
        assert_eq!(
            naming
                .method_for("UpdateMyClearance", "clearances")
                .unwrap(),
            "update_my"
        );
    }

    #[test]
    fn variant_methods_drop_the_ruby_namespace_separator() {
        assert_eq!(variant_method("Calendar::Event"), "is_calendar_event");
        assert_eq!(
            variant_method("Calendar::JournalEntry"),
            "is_calendar_journal_entry"
        );
        assert_eq!(
            variant_method("Calendar::Habit::Completion"),
            "is_calendar_habit_completion"
        );
        assert_eq!(variant_method("bundle"), "is_bundle");
    }

    #[test]
    fn type_names_are_the_models_own_unless_overridden() {
        let naming = Naming::parse("[type_names]\nBox = \"Mailbox\"\n").unwrap();

        assert_eq!(naming.type_for("Box"), "Mailbox");
        assert_eq!(naming.type_for("BoxGroup"), "BoxGroup");
        assert_eq!(Naming::default().type_for("Box"), "Box");
    }

    #[test]
    fn fields_escape_keywords_and_brackets() {
        assert_eq!(field_ident("type"), "r#type");
        assert_eq!(field_ident("box"), "r#box");
        assert_eq!(field_ident("boxId"), "box_id");
        assert_eq!(field_ident("refine[from]"), "refine_from");
    }
}
