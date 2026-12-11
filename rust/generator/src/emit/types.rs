use std::collections::BTreeSet;
use std::fmt::Write;

use crate::emit::{HEADER, doc_comment};
use crate::model::{FieldType, Model, Schema, Shape};
use crate::naming::{field_ident, variant_method, variant_name};

pub(crate) fn render(model: &Model) -> String {
    let mut out = String::from(HEADER);
    out.push_str("use std::collections::BTreeMap;\n\n");
    out.push_str("use serde::{Deserialize, Serialize};\n\n");
    out.push_str("use crate::types::{Date, DateTime, SensitiveString};\n\n");
    let enums = enum_names(model);
    for schema in &model.schemas {
        render_schema(&mut out, schema, &enums);
    }
    out
}

/// The schemas emitted as open enums, which a field naming one reads like the string it
/// stands for: `null` as the empty, unknown value.
fn enum_names(model: &Model) -> BTreeSet<String> {
    model
        .schemas
        .iter()
        .filter(|schema| matches!(schema.shape, Shape::Enum(_)))
        .map(|schema| schema.name.clone())
        .collect()
}

fn render_schema(out: &mut String, schema: &Schema, enums: &BTreeSet<String>) {
    out.push_str(&doc_comment(schema.description.as_deref(), ""));
    match &schema.shape {
        Shape::Enum(values) => render_enum(out, &schema.name, values),
        Shape::Alias(kind) => {
            writeln!(
                out,
                "pub type {} = {};\n",
                schema.name,
                rust_type(kind, false)
            )
            .unwrap();
        }
        Shape::Struct(shape) => {
            out.push_str("#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]\n");
            // What HEY answers is read, never built: a field the model adds to it is then
            // an addition rather than a break for every caller. What a caller sends stays
            // literal, `..Default::default()` included.
            if !schema.request_side {
                out.push_str("#[non_exhaustive]\n");
            }
            writeln!(out, "pub struct {} {{", schema.name).unwrap();
            for field in &shape.fields {
                out.push_str(&doc_comment(field.description.as_deref(), "    "));
                let ident = field_ident(&field.wire_name);
                if ident.trim_start_matches("r#") != field.wire_name {
                    writeln!(out, "    #[serde(rename = \"{}\")]", field.wire_name).unwrap();
                }
                let kind = rust_type(&field.kind, field.recursive);
                // A required field HEY leaves out — or blanks with null, which Go's
                // encoding/json reads into a non-pointer as a no-op — reads as its zero
                // value rather than failing the whole response.
                //
                // A moment has no zero value worth having: an omitted DateTime or Date
                // would read as the epoch, which is a wrong answer rather than an empty
                // one, so those carry no default and a response missing one fails.
                if field.required {
                    match required_default(&field.kind, enums) {
                        RequiredDefault::NullOrMissing => out.push_str("    #[serde(default, deserialize_with = \"crate::types::null_as_default::deserialize\")]\n"),
                        RequiredDefault::Missing => out.push_str("    #[serde(default)]\n"),
                        RequiredDefault::None => {}
                    }
                    writeln!(out, "    pub {ident}: {kind},").unwrap();
                } else {
                    // HEY blanks a date it has nothing for rather than leaving it out, and
                    // "" is not a date, so an optional one is read through a reader that
                    // takes both that and null as "no date".
                    if field.kind == FieldType::Date {
                        out.push_str("    #[serde(default, with = \"crate::types::optional_date\", skip_serializing_if = \"Option::is_none\")]\n");
                    } else {
                        out.push_str(
                            "    #[serde(default, skip_serializing_if = \"Option::is_none\")]\n",
                        );
                    }
                    writeln!(out, "    pub {ident}: Option<{kind}>,").unwrap();
                }
            }
            out.push_str("}\n\n");
            if let Some(polymorphic) = &shape.polymorphic {
                writeln!(out, "impl {} {{", schema.name).unwrap();
                let discriminator = field_ident(&polymorphic.discriminator);
                for variant in &polymorphic.variants {
                    writeln!(
                        out,
                        "    pub fn {}(&self) -> bool {{",
                        variant_method(&variant.name)
                    )
                    .unwrap();
                    if let [value] = variant.values.as_slice() {
                        writeln!(out, "        self.{discriminator} == {value:?}").unwrap();
                    } else {
                        let accepted = variant
                            .values
                            .iter()
                            .map(|value| format!("{value:?}"))
                            .collect::<Vec<_>>()
                            .join(" | ");
                        out.push_str("        matches!(\n");
                        writeln!(out, "            self.{discriminator}.as_str(),").unwrap();
                        writeln!(out, "            {accepted}").unwrap();
                        out.push_str("        )\n");
                    }
                    out.push_str("    }\n\n");
                }
                out.push_str("}\n\n");
            }
        }
    }
}

/// How far a required field's absence is forgiven.
enum RequiredDefault {
    /// The type has a zero value HEY's own clients would read, so both a missing field and
    /// an explicit `null` land on it.
    NullOrMissing,
    /// A missing field lands on the type's default; a `null` still fails.
    Missing,
    /// Neither is forgiven.
    None,
}

fn required_default(kind: &FieldType, enums: &BTreeSet<String>) -> RequiredDefault {
    match kind {
        // An open enum stands where a string stood, and reads a `null` the same way: as the
        // empty, unknown value, never as a value the model declares.
        FieldType::Named(name) if enums.contains(name) => RequiredDefault::NullOrMissing,
        FieldType::String
        | FieldType::SensitiveString
        | FieldType::Bool
        | FieldType::Int32
        | FieldType::Int64
        | FieldType::Float64
        | FieldType::List(_)
        | FieldType::Map(_) => RequiredDefault::NullOrMissing,
        FieldType::DateTime | FieldType::Date => RequiredDefault::None,
        FieldType::Json | FieldType::Named(_) => RequiredDefault::Missing,
    }
}

/// An open enum: one variant per declared value, and `Unknown(String)` for any value HEY
/// sends that the model did not declare, kept as sent so a read-modify-write sends back what
/// it read. `#[serde(other)]` would drop the value, so serde goes through the string.
fn render_enum(out: &mut String, name: &str, values: &[String]) {
    out.push_str("#[derive(Debug, Clone, PartialEq, Eq, Hash)]\n#[non_exhaustive]\n");
    writeln!(out, "pub enum {name} {{").unwrap();
    for value in values {
        writeln!(out, "    /// `{value}`.\n    {},", variant_name(value)).unwrap();
    }
    out.push_str("    /// A value this SDK does not know, kept as HEY sent it so a read-modify-write\n    /// round-trips it.\n    Unknown(String),\n}\n\n");

    writeln!(out, "impl {name} {{").unwrap();
    out.push_str("    /// The value as HEY spells it.\n    pub fn as_str(&self) -> &str {\n        match self {\n");
    for value in values {
        writeln!(
            out,
            "            {name}::{} => {value:?},",
            variant_name(value)
        )
        .unwrap();
    }
    writeln!(out, "            {name}::Unknown(value) => value,").unwrap();
    out.push_str("        }\n    }\n\n");
    out.push_str("    /// Whether this is a value the SDK knows: false only for `Unknown`. Every declared\n    /// value decodes, and converts, to its own variant, so an `Unknown` holding a declared\n    /// spelling arises only by building one by hand.\n");
    writeln!(
        out,
        "    pub fn is_known(&self) -> bool {{\n        !matches!(self, {name}::Unknown(_))\n    }}\n}}\n"
    )
    .unwrap();

    writeln!(out, "impl From<&str> for {name} {{").unwrap();
    out.push_str("    fn from(value: &str) -> Self {\n        match value {\n");
    for value in values {
        writeln!(
            out,
            "            {value:?} => {name}::{},",
            variant_name(value)
        )
        .unwrap();
    }
    writeln!(
        out,
        "            other => {name}::Unknown(other.to_string()),"
    )
    .unwrap();
    out.push_str("        }\n    }\n}\n\n");

    // An owned string becomes an unknown value without a second allocation.
    writeln!(out, "impl From<String> for {name} {{").unwrap();
    out.push_str("    fn from(value: String) -> Self {\n        match value.as_str() {\n");
    for value in values {
        writeln!(
            out,
            "            {value:?} => {name}::{},",
            variant_name(value)
        )
        .unwrap();
    }
    writeln!(out, "            _ => {name}::Unknown(value),").unwrap();
    out.push_str("        }\n    }\n}\n\n");

    // No declared value is a better default than another, and the first would go out as if
    // the caller had chosen it: the default is the empty unknown value, Go's zero value "".
    writeln!(
        out,
        "impl Default for {name} {{\n    /// The empty, unknown value (`\"\"`), not any value HEY declares.\n    fn default() -> Self {{\n        Self::Unknown(String::new())\n    }}\n}}\n"
    )
    .unwrap();
    writeln!(
        out,
        "impl std::fmt::Display for {name} {{\n    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {{\n        f.write_str(self.as_str())\n    }}\n}}\n"
    )
    .unwrap();
    writeln!(
        out,
        "impl Serialize for {name} {{\n    fn serialize<S: serde::Serializer>(&self, serializer: S) -> Result<S::Ok, S::Error> {{\n        serializer.serialize_str(self.as_str())\n    }}\n}}\n"
    )
    .unwrap();
    writeln!(
        out,
        "impl<'de> Deserialize<'de> for {name} {{\n    fn deserialize<D: serde::Deserializer<'de>>(deserializer: D) -> Result<Self, D::Error> {{\n        Ok(Self::from(String::deserialize(deserializer)?))\n    }}\n}}\n"
    )
    .unwrap();
}

pub(crate) fn rust_type(kind: &FieldType, recursive: bool) -> String {
    match kind {
        FieldType::String => "String".into(),
        FieldType::SensitiveString => "SensitiveString".into(),
        FieldType::DateTime => "DateTime".into(),
        FieldType::Date => "Date".into(),
        FieldType::Bool => "bool".into(),
        FieldType::Int32 => "i32".into(),
        FieldType::Int64 => "i64".into(),
        FieldType::Float64 => "f64".into(),
        FieldType::Json => "serde_json::Value".into(),
        FieldType::Named(name) if recursive => format!("::std::boxed::Box<{name}>"),
        FieldType::Named(name) => name.clone(),
        FieldType::List(inner) => format!("Vec<{}>", rust_type(inner, false)),
        FieldType::Map(inner) => format!("BTreeMap<String, {}>", rust_type(inner, false)),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::model::{Field, FieldType, Struct};

    fn schema(name: &str, request_side: bool) -> Schema {
        Schema {
            name: name.to_string(),
            description: None,
            request_side,
            shape: Shape::Struct(Struct {
                fields: vec![Field {
                    wire_name: "id".to_string(),
                    description: None,
                    kind: FieldType::Int64,
                    required: true,
                    recursive: false,
                }],
                polymorphic: None,
            }),
        }
    }

    #[test]
    fn what_hey_answers_is_non_exhaustive_and_what_a_caller_sends_is_not() {
        let mut out = String::new();
        render_schema(&mut out, &schema("Box", false), &BTreeSet::new());
        render_schema(
            &mut out,
            &schema("CreateBoxRequestContent", true),
            &BTreeSet::new(),
        );

        assert!(out.contains(
            "#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]\n#[non_exhaustive]\npub struct Box {"
        ));
        assert!(out.contains(
            "#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]\npub struct CreateBoxRequestContent {"
        ));
    }
}
