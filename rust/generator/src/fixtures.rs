//! Small models put through the generator whole, so a wrong answer is caught here rather
//! than in the checked-in output. The drift check only proves `src/generated` matches what
//! the generator emits; these prove the generator emits the right thing.

use std::collections::BTreeMap;
use std::path::PathBuf;

use serde_json::{Value, json};

use crate::model::{Model, ResourceTypes};
use crate::naming::Naming;

const NAMES: &str =
    "[type_names]\nBox = \"Mailbox\"\n\n[resource_types]\nboxes = \"box\"\nstages = \"stage\"\n";

/// The `token_scope` a fixture's signed operation carries when the case is not about scopes.
fn read_scope() -> Value {
    json!({ "any_of": [{ "scopes": ["read"] }], "requires": [], "summary": "OAuth scope: `read`." })
}

fn behavior(operations: &[&str]) -> Value {
    let mut entries = serde_json::Map::new();
    for id in operations {
        entries.insert(
            (*id).to_string(),
            json!({ "readonly": true, "retry": { "max": 3, "base_delay_ms": 1000, "retry_on": [429, 503] }, "token_scope": read_scope() }),
        );
    }
    json!({ "operations": entries })
}

fn openapi(paths: Value, schemas: Value) -> Value {
    let mut document = json!({
        "openapi": "3.1.0",
        "info": { "version": "2026-01-01" },
        "components": {},
    });
    document["paths"] = paths;
    document["components"]["schemas"] = schemas;
    document
}

fn read(id: &str, tag: &str, path_params: &[&str], response: &Value) -> Value {
    let parameters: Vec<Value> = path_params
        .iter()
        .map(|name| json!({ "name": name, "in": "path", "required": true, "schema": { "type": "integer", "format": "int64" } }))
        .collect();
    json!({ "get": {
        "operationId": id,
        "tags": [tag],
        "parameters": parameters,
        "responses": { "200": response },
    } })
}

fn json_body(schema: &str) -> Value {
    json!({ "content": { "application/json": { "schema": { "$ref": format!("#/components/schemas/{schema}") } } } })
}

/// A bodiless write on one record, with whatever `x-hey-idempotent` the case needs: `null`
/// for none, which leaves the model and the verb to decide.
fn write(verb: &str, id: &str, tag: &str, idempotent: Value) -> Value {
    let mut operation = json!({
        "operationId": id,
        "tags": [tag],
        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "integer", "format": "int64" } }],
        "responses": { "200": { "description": "done" } },
    });
    if !idempotent.is_null() {
        operation["x-hey-idempotent"] = idempotent;
    }
    json!({ verb: operation })
}

/// A behavior-model entry for a write: not read-only, resent on the usual statuses, and
/// called idempotent only when the case says so.
fn write_semantics(idempotent: Option<bool>) -> Value {
    let mut entry = json!({ "readonly": false, "retry": { "max": 2, "base_delay_ms": 1000, "retry_on": [429, 503] }, "token_scope": read_scope() });
    if let Some(idempotent) = idempotent {
        entry["idempotent"] = json!(idempotent);
    }
    entry
}

/// A behavior-model entry with its `token_scope` taken off, as an unsigned operation's is.
fn unsigned(mut entry: Value) -> Value {
    entry.as_object_mut().unwrap().remove("token_scope");
    entry
}

fn build(paths: Value, schemas: Value, operations: &[&str]) -> Result<Model, String> {
    build_under(paths, schemas, &behavior(operations))
}

fn build_under(paths: Value, schemas: Value, behavior: &Value) -> Result<Model, String> {
    let naming = Naming::parse(NAMES).unwrap();
    let resource_types = ResourceTypes::parse(NAMES).unwrap();
    Model::build(&openapi(paths, schemas), behavior, &naming, &resource_types)
}

fn generate(paths: Value, schemas: Value, operations: &[&str]) -> BTreeMap<PathBuf, String> {
    crate::render(&build(paths, schemas, operations).unwrap())
}

fn generate_under(paths: Value, schemas: Value, behavior: &Value) -> BTreeMap<PathBuf, String> {
    crate::render(&build_under(paths, schemas, behavior).unwrap())
}

fn file<'a>(files: &'a BTreeMap<PathBuf, String>, name: &str) -> &'a str {
    &files[&PathBuf::from(name)]
}

/// The emitted `Route` static for one operation, so an assertion reads that route's own
/// fields and not another's.
fn route<'a>(routes: &'a str, constant: &str) -> &'a str {
    let start = routes
        .find(&format!("pub static {constant}: Route = Route {{"))
        .unwrap_or_else(|| panic!("{constant} is not in routes.rs"));
    let end = routes[start..].find("};\n").unwrap() + start;
    &routes[start..end]
}

fn box_schema() -> Value {
    json!({ "Box": { "type": "object", "properties": { "id": { "type": "integer", "format": "int64" } }, "required": ["id"] } })
}

#[test]
fn an_unsupported_representation_fails_generation() {
    let response = json!({ "content": { "image/png": { "schema": { "type": "string", "contentEncoding": "byte" } } } });
    let error = build(
        json!({ "/boxes/{id}/badge": read("GetBoxBadge", "Boxes", &["id"], &response) }),
        box_schema(),
        &["GetBoxBadge"],
    )
    .err()
    .unwrap();

    assert_eq!(
        error,
        "GetBoxBadge answers 200 as image/png, which the generator has no representation for; it emits application/json and text/html"
    );
}

#[test]
fn more_than_one_representation_fails_generation() {
    let response = json!({ "content": {
        "application/json": { "schema": { "$ref": "#/components/schemas/Box" } },
        "text/html": { "schema": { "$ref": "#/components/schemas/Page" } },
    } });
    let error = build(
        json!({ "/boxes/{id}": read("GetBox", "Boxes", &["id"], &response) }),
        json!({ "Box": box_schema()["Box"], "Page": { "type": "string" } }),
        &["GetBox"],
    )
    .err()
    .unwrap();

    assert_eq!(
        error,
        "GetBox answers 200 in 2 representations (application/json, text/html); the generator emits one"
    );
}

#[test]
fn an_inline_response_schema_fails_generation() {
    let response = json!({ "content": { "application/json": { "schema": { "type": "object" } } } });
    let error = build(
        json!({ "/boxes/{id}": read("GetBox", "Boxes", &["id"], &response) }),
        box_schema(),
        &["GetBox"],
    )
    .err()
    .unwrap();

    assert_eq!(
        error,
        "GetBox answers 200 as application/json with a schema that is not a $ref to components.schemas"
    );
}

#[test]
fn an_html_response_has_to_be_a_string_schema() {
    let response =
        json!({ "content": { "text/html": { "schema": { "$ref": "#/components/schemas/Box" } } } });
    let error = build(
        json!({ "/boxes/{id}": read("GetBox", "Boxes", &["id"], &response) }),
        box_schema(),
        &["GetBox"],
    )
    .err()
    .unwrap();

    assert_eq!(
        error,
        "GetBox answers text/html as Mailbox, which is not a string schema; an HTML page is handed back as a String"
    );
}

#[test]
fn a_second_success_status_answered_differently_fails_generation() {
    let mut operation = read("GetBox", "Boxes", &["id"], &json_body("Box"));
    operation["get"]["responses"]["202"] =
        json!({ "content": { "image/png": { "schema": { "$ref": "#/components/schemas/Box" } } } });
    let error = build(
        json!({ "/boxes/{id}": operation }),
        box_schema(),
        &["GetBox"],
    )
    .err()
    .unwrap();
    assert_eq!(
        error,
        "GetBox answers 202 as image/png, which the generator has no representation for; it emits application/json and text/html"
    );

    let mut operation = read("GetBox", "Boxes", &["id"], &json_body("Box"));
    operation["get"]["responses"]["204"] = json!({ "description": "nothing" });
    let error = build(
        json!({ "/boxes/{id}": operation }),
        box_schema(),
        &["GetBox"],
    )
    .err()
    .unwrap();
    assert_eq!(
        error,
        "GetBox answers 200 and 204 differently (Mailbox as JSON and no body); the generator emits one representation per operation"
    );
}

#[test]
fn a_referenced_response_fails_generation() {
    let response = json!({ "$ref": "#/components/responses/Stage" });
    let error = build(
        json!({ "/stages/{id}": read("GetStage", "Stages", &["id"], &response) }),
        box_schema(),
        &["GetStage"],
    )
    .err()
    .unwrap();

    assert_eq!(
        error,
        "GetStage answers 200 through a $ref response, which the generator does not resolve; write the response inline"
    );
}

#[test]
fn a_reference_outside_the_documents_schemas_fails_generation() {
    let response = json!({ "content": { "application/json": { "schema": { "$ref": "types.json#/components/schemas/Box" } } } });
    let error = build(
        json!({ "/boxes/{id}": read("GetBox", "Boxes", &["id"], &response) }),
        box_schema(),
        &["GetBox"],
    )
    .err()
    .unwrap();
    assert_eq!(
        error,
        "$ref types.json#/components/schemas/Box does not point into #/components/schemas/; the generator resolves nothing else"
    );

    let error = build(
        json!({ "/boxes/{id}": read("GetBox", "Boxes", &["id"], &json_body("Crate")) }),
        box_schema(),
        &["GetBox"],
    )
    .err()
    .unwrap();
    assert_eq!(
        error,
        "GetBox refers to Crate, which is not in components.schemas"
    );

    let error = build(
        json!({}),
        json!({ "Box": { "type": "object", "properties": { "owner": { "$ref": "#/components/schemas/Owner" } } } }),
        &[],
    )
    .err()
    .unwrap();
    assert_eq!(
        error,
        "Mailbox refers to Owner, which is not in components.schemas"
    );
}

#[test]
fn an_html_response_may_reach_its_string_through_an_alias() {
    let response = json!({ "content": { "text/html": { "schema": { "$ref": "#/components/schemas/StagePage" } } } });
    let files = generate(
        json!({ "/stages/{id}": read("GetStage", "Stages", &["id"], &response) }),
        json!({
            "StagePage": { "$ref": "#/components/schemas/PageText" },
            "PageText": { "type": "string" },
        }),
        &["GetStage"],
    );

    assert!(file(&files, "types.rs").contains("pub type StagePage = PageText;\n"));
    assert!(file(&files, "services/stages.rs").contains("self.client.send_text(operation).await"));
}

#[test]
fn an_operation_the_generator_does_not_emit_fails_generation() {
    let mut item = read("GetBox", "Boxes", &["id"], &json_body("Box"));
    item["head"] = item["get"].clone();
    item["head"]["operationId"] = json!("HeadBox");
    let error = build(
        json!({ "/boxes/{id}": item }),
        box_schema(),
        &["GetBox", "HeadBox"],
    )
    .err()
    .unwrap();

    assert_eq!(
        error,
        "/boxes/{id} has a head operation, which the generator does not emit"
    );
}

#[test]
fn an_html_page_is_read_as_text_from_the_path_as_written() {
    let response = json!({ "content": { "text/html": { "schema": { "$ref": "#/components/schemas/StagePage" } } } });
    let files = generate(
        json!({ "/stages/{id}": read("GetStage", "Stages", &["id"], &response) }),
        json!({ "StagePage": { "type": "string", "contentEncoding": "byte" } }),
        &["GetStage"],
    );

    let service = file(&files, "services/stages.rs");
    assert!(service.contains("pub async fn get(&self, id: i64) -> Result<StagePage, Error> {"));
    assert!(service.contains("self.client.send_text(operation).await"));
    let stage = route(file(&files, "routes.rs"), "GET_STAGE");
    assert!(stage.contains("    path: \"/stages/{id}\",\n"));
    assert!(stage.contains("    html: true,\n"));
    assert!(file(&files, "types.rs").contains("pub type StagePage = String;\n"));
}

#[test]
fn json_and_empty_responses_take_their_own_send() {
    let files = generate(
        json!({
            "/boxes/{id}.json": read("GetBox", "Boxes", &["id"], &json_body("Box")),
            "/boxes/{id}/seen.json": read("GetBoxSeen", "Boxes", &["id"], &json!({ "description": "nothing" })),
        }),
        box_schema(),
        &["GetBox", "GetBoxSeen"],
    );

    let service = file(&files, "services/boxes.rs");
    assert!(service.contains(
        "    pub async fn get(&self, id: i64) -> Result<Mailbox, Error> {\n        let mut operation = self.client.operation(&routes::GET_BOX, &[&id]);\n        operation.resource_id(id);\n        self.client.send(operation).await\n    }\n"
    ));
    assert!(service.contains(
        "    pub async fn get_seen(&self, id: i64) -> Result<(), Error> {\n        let mut operation = self.client.operation(&routes::GET_BOX_SEEN, &[&id]);\n        operation.resource_id(id);\n        self.client.send_unit(operation).await\n    }\n"
    ));
    let routes = file(&files, "routes.rs");
    assert!(route(routes, "GET_BOX").contains("    html: false,\n"));
    assert!(route(routes, "GET_BOX_SEEN").contains("    html: false,\n"));
}

/// A PATCH is resent only when the model calls the operation idempotent, since the verb
/// alone promises nothing; the explicit `x-hey-idempotent.natural` has the last word either
/// way, so a PUT the spec says is not idempotent is sent once whatever the model adds.
#[test]
fn idempotency_is_read_from_the_model_before_the_verb() {
    let files = generate_under(
        json!({
            "/boxes/{id}": write("patch", "UpdateBox", "Boxes", Value::Null),
            "/boxes/{id}/name": write("patch", "RenameBox", "Boxes", Value::Null),
            "/boxes/{id}/body": write("put", "ReplaceBox", "Boxes", json!({ "natural": false })),
        }),
        box_schema(),
        &json!({ "operations": {
            "UpdateBox": write_semantics(Some(true)),
            "RenameBox": write_semantics(None),
            "ReplaceBox": write_semantics(Some(true)),
        } }),
    );

    let routes = file(&files, "routes.rs");
    assert!(route(routes, "UPDATE_BOX").contains("    idempotent: true,\n"));
    assert!(route(routes, "RENAME_BOX").contains("    idempotent: false,\n"));
    assert!(route(routes, "REPLACE_BOX").contains("    idempotent: false,\n"));
}

/// `x-hey-lenient-success` marks a write whose work is done once HEY answers a success; the
/// route carries it so the client reads an unreadable 2xx as no body, and a route without it
/// says so too.
#[test]
fn a_lenient_success_is_carried_onto_the_route() {
    let mut delivering = write("post", "DeliverBox", "Boxes", Value::Null);
    delivering["post"]["x-hey-lenient-success"] = json!({});
    let files = generate_under(
        json!({
            "/boxes/{id}/deliver": delivering,
            "/boxes/{id}/name": write("patch", "RenameBox", "Boxes", Value::Null),
        }),
        box_schema(),
        &json!({ "operations": {
            "DeliverBox": write_semantics(None),
            "RenameBox": write_semantics(None),
        } }),
    );

    let routes = file(&files, "routes.rs");
    assert!(route(routes, "DELIVER_BOX").contains("    lenient_success: true,\n"));
    assert!(route(routes, "RENAME_BOX").contains("    lenient_success: false,\n"));
}

#[test]
fn two_operations_collapsing_to_one_method_fail_generation() {
    let error = build(
        json!({
            "/boxes/{id}.json": read("GetBox", "Boxes", &["id"], &json_body("Box")),
            "/boxes/{id}/box.json": read("GetBoxBox", "Boxes", &["id"], &json_body("Box")),
        }),
        box_schema(),
        &["GetBox", "GetBoxBox"],
    )
    .err()
    .unwrap();

    assert_eq!(
        error,
        "GetBox and GetBoxBox both become boxes::get; add an [operation_methods] override to names.toml"
    );
}

#[test]
fn a_method_named_after_a_keyword_fails_generation() {
    let error = build(
        json!({ "/boxes/{id}/match.json": read("MatchBox", "Boxes", &["id"], &json_body("Box")) }),
        box_schema(),
        &["MatchBox"],
    )
    .err()
    .unwrap();

    assert_eq!(
        error,
        "MatchBox becomes `match` in boxes; add an [operation_methods] override to names.toml"
    );
}

#[test]
fn an_override_naming_a_keyword_fails_generation_too() {
    let naming = Naming::parse("[operation_methods]\nGetBox = \"match\"\n").unwrap();

    assert_eq!(
        naming.method_for("GetBox", "boxes").unwrap_err(),
        "GetBox becomes `match` in boxes; add an [operation_methods] override to names.toml"
    );
}

#[test]
fn required_and_optional_fields_read_as_the_model_says() {
    let files = generate(
        json!({}),
        json!({ "Sticky": {
            "type": "object",
            "description": "A sticky note",
            "properties": {
                "id": { "type": "integer", "format": "int64" },
                "created_at": { "type": "string", "format": "date-time" },
                "due_on": { "type": "string", "format": "date" },
                "note": { "type": "string", "description": "What it says" },
                "box": { "$ref": "#/components/schemas/Box" },
                "type": { "type": "string" },
            },
            "required": ["id", "created_at", "box"],
        }, "Box": box_schema()["Box"] }),
        &[],
    );

    let expected = "/// A sticky note
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[non_exhaustive]
pub struct Sticky {
    #[serde(default, deserialize_with = \"crate::types::null_as_default::deserialize\")]
    pub id: i64,
    pub created_at: DateTime,
    #[serde(default, with = \"crate::types::optional_date\", skip_serializing_if = \"Option::is_none\")]
    pub due_on: Option<Date>,
    /// What it says
    #[serde(default, skip_serializing_if = \"Option::is_none\")]
    pub note: Option<String>,
    #[serde(default)]
    pub r#box: Mailbox,
    #[serde(default, skip_serializing_if = \"Option::is_none\")]
    pub r#type: Option<String>,
}

";
    assert!(
        file(&files, "types.rs").contains(expected),
        "{}",
        file(&files, "types.rs")
    );
}

#[test]
fn what_a_caller_sends_stays_literal_and_what_hey_answers_does_not() {
    let mut create = read("CreateBox", "Boxes", &[], &json_body("Box"));
    create["get"]["requestBody"] = json!({ "content": { "application/json": { "schema": { "$ref": "#/components/schemas/CreateBoxRequestContent" } } } });
    let files = generate(
        json!({ "/boxes.json": create }),
        json!({
            "CreateBoxRequestContent": { "type": "object", "properties": { "box": { "$ref": "#/components/schemas/BoxPayload" } } },
            "BoxPayload": { "type": "object", "properties": { "name": { "type": "string" } } },
            "Box": { "type": "object", "properties": { "id": { "type": "integer", "format": "int64" }, "owner": { "$ref": "#/components/schemas/Owner" } } },
            "Owner": { "type": "object", "properties": { "name": { "type": "string" } } },
        }),
        &["CreateBox"],
    );

    let types = file(&files, "types.rs");
    assert!(types.contains("#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]\npub struct CreateBoxRequestContent {"));
    assert!(types.contains("#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]\npub struct BoxPayload {"));
    assert!(types.contains("#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]\n#[non_exhaustive]\npub struct Mailbox {"));
    assert!(types.contains("#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]\n#[non_exhaustive]\npub struct Owner {"));
}

#[test]
fn polymorphic_helpers_accept_modeled_aliases_and_fall_back_to_variant_names() {
    let files = generate(
        json!({}),
        json!({
            "Recording": {
                "type": "object",
                "x-hey-polymorphic": {
                    "discriminator": "type",
                    "variants": {
                        "Calendar::Habit": ["days"],
                        "Calendar::Todo": ["position"]
                    },
                    "discriminatorValues": {
                        "Calendar::Todo": ["CalendarTodo", "Calendar::Todo"]
                    }
                },
                "properties": {
                    "type": { "type": "string" },
                    "days": { "type": "array", "items": { "type": "integer" } },
                    "position": { "type": "integer" }
                },
                "required": ["type"]
            }
        }),
        &[],
    );

    let types = file(&files, "types.rs");
    assert!(types.contains(
        "pub fn is_calendar_todo(&self) -> bool {\n        matches!(\n            self.r#type.as_str(),\n            \"CalendarTodo\" | \"Calendar::Todo\"\n        )\n    }"
    ));
    assert!(types.contains(
        "pub fn is_calendar_habit(&self) -> bool {\n        self.r#type == \"Calendar::Habit\"\n    }"
    ));
}

#[test]
fn a_shape_that_mentions_itself_is_boxed_and_a_renamed_one_reaches_every_field() {
    let files = generate(
        json!({}),
        json!({
            "Box": { "type": "object", "properties": { "parent": { "$ref": "#/components/schemas/Box" }, "children": { "type": "array", "items": { "$ref": "#/components/schemas/Box" } } } },
            "Folder": { "type": "object", "properties": { "box": { "$ref": "#/components/schemas/Box" }, "boxes_by_name": { "type": "object", "additionalProperties": { "$ref": "#/components/schemas/Box" } } } },
            "Boxes": { "type": "array", "items": { "$ref": "#/components/schemas/Box" } },
        }),
        &[],
    );

    let types = file(&files, "types.rs");
    assert!(types.contains("pub struct Mailbox {"));
    assert!(types.contains("    pub parent: Option<::std::boxed::Box<Mailbox>>,"));
    assert!(types.contains("    pub children: Option<Vec<Mailbox>>,"));
    assert!(types.contains("    pub r#box: Option<Mailbox>,"));
    assert!(types.contains("    pub boxes_by_name: Option<BTreeMap<String, Mailbox>>,"));
    assert!(types.contains("pub type Boxes = Vec<Mailbox>;"));
    assert!(!types.contains("struct Box "));
}

/// `x-hey-unsigned` and `x-hey-no-redirect` mark an operation that goes out without the
/// client's credentials and takes a 3xx for its answer; the route carries each so the client
/// can honour it, and a route without them says so too.
#[test]
fn unsigned_and_no_redirect_are_carried_onto_the_route() {
    let mut granting = write("post", "GrantBox", "Boxes", Value::Null);
    granting["post"]["x-hey-unsigned"] = json!({});
    granting["post"]["x-hey-no-redirect"] = json!({});
    let mut unsigned_only = write("post", "PeekBox", "Boxes", Value::Null);
    unsigned_only["post"]["x-hey-unsigned"] = json!({});
    let files = generate_under(
        json!({
            "/boxes/{id}/grant": granting,
            "/boxes/{id}/peek": unsigned_only,
            "/boxes/{id}/name": write("patch", "RenameBox", "Boxes", Value::Null),
        }),
        box_schema(),
        &json!({ "operations": {
            "GrantBox": unsigned(write_semantics(None)),
            "PeekBox": unsigned(write_semantics(None)),
            "RenameBox": write_semantics(None),
        } }),
    );

    let routes = file(&files, "routes.rs");
    assert!(route(routes, "GRANT_BOX").contains("    unsigned: true,\n"));
    assert!(route(routes, "GRANT_BOX").contains("    no_redirect: true,\n"));
    assert!(route(routes, "PEEK_BOX").contains("    unsigned: true,\n"));
    assert!(route(routes, "PEEK_BOX").contains("    no_redirect: false,\n"));
    assert!(route(routes, "RENAME_BOX").contains("    unsigned: false,\n"));
    assert!(route(routes, "RENAME_BOX").contains("    no_redirect: false,\n"));
}

/// A tag that is an acronym snake-cases into `o_auth`, which is no accessor. `[services]`
/// names the handle's module and accessor, `oauth`, and `[service_names]` the type it is and
/// the service the hooks hear, where `PascalCase` of the accessor would fold the acronym into
/// `Oauth`.
#[test]
fn a_service_type_keeps_an_acronym_the_accessor_folds() {
    let names = "[services]\n\"OAuth\" = \"oauth\"\n\n[type_names]\nBox = \"Mailbox\"\n\n[service_names]\noauth = \"OAuth\"\n\n[resource_types]\noauth = \"token\"\n";
    let mut granting = json!({ "post": {
        "operationId": "CreateToken",
        "tags": ["OAuth"],
        "responses": { "200": json_body("Box") },
    } });
    granting["post"]["x-hey-unsigned"] = json!({});
    let naming = Naming::parse(names).unwrap();
    let resource_types = ResourceTypes::parse(names).unwrap();
    let model = Model::build(
        &openapi(json!({ "/oauth/tokens.json": granting }), box_schema()),
        &json!({ "operations": { "CreateToken": unsigned(write_semantics(None)) } }),
        &naming,
        &resource_types,
    )
    .unwrap();
    let files = crate::render(&model);

    assert!(file(&files, "services/mod.rs").contains(
        "    pub fn oauth(&self) -> oauth::OAuth<'_> {\n        oauth::OAuth::new(self)\n"
    ));
    let service = file(&files, "services/oauth.rs");
    assert!(service.contains("pub struct OAuth<'a> {"));
    assert!(service.contains("    pub async fn create_token(&self) -> Result<Mailbox, Error> {"));
    let routes = file(&files, "routes.rs");
    assert!(route(routes, "CREATE_TOKEN").contains("    service: \"OAuth\",\n"));
    assert!(route(routes, "CREATE_TOKEN").contains("    resource_type: \"token\",\n"));
}

#[test]
fn the_marked_account_filter_is_left_to_the_transport_but_an_unmarked_one_is_not() {
    let filter = |marked: bool| {
        let mut parameter = json!({ "name": "filtered_account_id", "in": "query", "schema": { "type": "integer", "format": "int64" } });
        if marked {
            parameter["x-hey-account-scope"] = json!(true);
        }
        parameter
    };
    let mut boxes = read("ListBoxes", "Boxes", &[], &json_body("Box"));
    boxes["get"]["parameters"] =
        json!([{ "name": "page", "in": "query", "schema": { "type": "string" } }, filter(true)]);
    let mut stages = read("ListStages", "Stages", &[], &json_body("Box"));
    stages["get"]["parameters"] = json!([filter(false)]);
    let paths = json!({ "/boxes.json": boxes, "/stages.json": stages });

    let model = build(paths.clone(), box_schema(), &["ListBoxes", "ListStages"]).unwrap();
    let query = |id: &str| -> Vec<String> {
        let operation = model
            .services
            .iter()
            .flat_map(|s| &s.operations)
            .find(|o| o.id == id)
            .unwrap();
        operation
            .query_params
            .iter()
            .map(|p| p.wire_name.clone())
            .collect()
    };
    assert_eq!(
        query("ListBoxes"),
        ["page"],
        "an unmarked query parameter stays, the marked one goes"
    );
    assert_eq!(
        query("ListStages"),
        ["filtered_account_id"],
        "the marker decides, not the name"
    );

    let files = generate(paths, box_schema(), &["ListBoxes", "ListStages"]);
    assert!(!file(&files, "services/boxes.rs").contains("filtered_account_id"));
    assert!(file(&files, "services/stages.rs").contains("filtered_account_id"));
}

/// The contract goes into the generated directory as written, whitespace and all, and a copy
/// that no longer matches it fails `--check` by name.
#[test]
fn the_contract_is_copied_as_written_and_a_stale_copy_fails_the_check() {
    let model = build(
        json!({ "/boxes": read("ListBoxes", "Boxes", &[], &json_body("Box")) }),
        box_schema(),
        &["ListBoxes"],
    )
    .unwrap();
    // Spacing serde_json would never write, so a parse and re-serialize would show.
    let contract = "{ \"info\":{\"version\" : \"2026-01-01\"} }\n".to_string();
    let files = crate::render_with_contract(&model, contract.clone());
    assert!(
        file(&files, "mod.rs")
            .contains("pub const OPENAPI_JSON: &str = include_str!(\"openapi.json\");")
    );

    let target =
        std::env::temp_dir().join(format!("hey-sdk-generator-fixture-{}", std::process::id()));
    crate::write(&target, &files).unwrap();
    let written = std::fs::read_to_string(target.join("openapi.json")).unwrap();
    assert_eq!(written, contract, "the copy is the contract byte for byte");
    crate::verify(&target, &files).unwrap();

    std::fs::write(
        target.join("openapi.json"),
        contract.replace("2026-01-01", "2026-01-02"),
    )
    .unwrap();
    let stale = crate::verify(&target, &files).unwrap_err();
    let _ = std::fs::remove_dir_all(&target);
    assert!(stale.contains("openapi.json"), "{stale}");
}

/// A member is a date or an instant because the model declares its `format`, never because
/// of its name: a format-less `starts_at` or `due_on` is a string, and a declared
/// `format: date` on a `*_at` member is a bare day.
#[test]
fn dates_and_instants_are_typed_from_the_declared_format_alone() {
    let files = generate(
        json!({}),
        json!({ "Todo": {
            "type": "object",
            "properties": {
                "starts_at": { "type": "string", "format": "date" },
                "ends_at": { "type": "string" },
                "due_on": { "type": "string" },
                "seen": { "type": "string", "format": "date-time" },
            },
        } }),
        &[],
    );

    let types = file(&files, "types.rs");
    assert!(types.contains("    #[serde(default, with = \"crate::types::optional_date\", skip_serializing_if = \"Option::is_none\")]\n    pub starts_at: Option<Date>,\n"), "{types}");
    assert!(
        types.contains("    pub ends_at: Option<String>,\n"),
        "{types}"
    );
    assert!(
        types.contains("    pub due_on: Option<String>,\n"),
        "{types}"
    );
    assert!(
        types.contains("    pub seen: Option<DateTime>,\n"),
        "{types}"
    );
}

fn open_enum(values: &[&str]) -> Value {
    json!({
        "description": "Where an account stands.",
        "anyOf": [{ "type": "string", "enum": values }, { "type": "string" }],
        "x-hey-open-enum": true,
    })
}

/// The document's open enum, written as `anyOf` [known values, any string], reads back as
/// one Rust enum: a variant per declared value and `Unknown(String)` for the rest, with
/// serde through the string so an unknown value is kept as sent. A required member naming
/// one reads a `null` as the empty unknown value, as the string it replaces did.
#[test]
fn an_open_enum_becomes_an_enum_that_keeps_an_unknown_value() {
    let files = generate(
        json!({}),
        json!({
            "AccountStatus": open_enum(&["active", "twenty_four_hour", "2fa"]),
            "Account": {
                "type": "object",
                "properties": {
                    "status": { "$ref": "#/components/schemas/AccountStatus" },
                    "was": { "$ref": "#/components/schemas/AccountStatus", "description": "Before." },
                },
                "required": ["status"],
            },
        }),
        &[],
    );

    let types = file(&files, "types.rs");
    assert!(types.contains("/// Where an account stands.\n#[derive(Debug, Clone, PartialEq, Eq, Hash)]\n#[non_exhaustive]\npub enum AccountStatus {\n    /// `active`.\n    Active,\n    /// `twenty_four_hour`.\n    TwentyFourHour,\n    /// `2fa`.\n    V2fa,\n"), "{types}");
    assert!(types.contains("    Unknown(String),\n}"), "{types}");
    assert!(types.contains("            \"twenty_four_hour\" => AccountStatus::TwentyFourHour,\n"));
    assert!(types.contains("            other => AccountStatus::Unknown(other.to_string()),\n"));
    assert!(types.contains("            AccountStatus::Unknown(value) => value,\n"));
    assert!(types.contains("        Self::Unknown(String::new())\n"));
    assert!(types.contains("        Ok(Self::from(String::deserialize(deserializer)?))\n"));
    assert!(types.contains("    #[serde(default, deserialize_with = \"crate::types::null_as_default::deserialize\")]\n    pub status: AccountStatus,\n"), "{types}");
    assert!(types.contains("    /// Before.\n    #[serde(default, skip_serializing_if = \"Option::is_none\")]\n    pub was: Option<AccountStatus>,\n"), "{types}");
}

/// The collapse runs inside `Model::build`, so a wrapper it refuses fails generation by
/// name, and two values that would become one variant do too.
#[test]
fn a_malformed_open_enum_fails_generation_by_name() {
    let mut unmarked = open_enum(&["a"]);
    unmarked.as_object_mut().unwrap().remove("x-hey-open-enum");
    let error = build(json!({}), json!({ "Kind": unmarked }), &[])
        .err()
        .unwrap();
    assert!(
        error.contains("Kind") && error.contains("without x-hey-open-enum"),
        "{error}"
    );

    let error = build(
        json!({}),
        json!({ "Kind": open_enum(&["day_one", "DayOne"]) }),
        &[],
    )
    .err()
    .unwrap();
    assert!(error.contains("both become DayOne"), "{error}");

    let error = build(json!({}), json!({ "Kind": open_enum(&["unknown"]) }), &[])
        .err()
        .unwrap();
    assert!(error.contains("catch-all"), "{error}");
}

/// A scope with more than one grant, one of them reaching the operation only since an
/// instant, and a requirement for what a request does: the route carries each as the model
/// states it, and the method's doc carries the model's summary as its last line.
#[test]
fn a_token_scope_is_carried_onto_the_route_and_summarized_on_the_method() {
    let summary = "OAuth scope: `write` (authorized since 2026-11-12T00:00:00Z), or `send` + `read`. Also `send` when `delivering_mail`.";
    let mut entry = write_semantics(None);
    entry["token_scope"] = json!({
        "any_of": [
            { "scopes": ["write"], "since": "2026-11-12T00:00:00Z" },
            { "scopes": ["send", "read"] },
        ],
        "requires": [{ "scope": "send", "when": "delivering_mail" }],
        "summary": summary,
    });
    let mut renaming = write("patch", "RenameBox", "Boxes", Value::Null);
    renaming["patch"]["description"] = json!("Renames a box.");
    let files = generate_under(
        json!({ "/boxes/{id}/name": renaming }),
        box_schema(),
        &json!({ "operations": { "RenameBox": entry } }),
    );

    assert!(route(file(&files, "routes.rs"), "RENAME_BOX").contains(
        "    token_scope: TokenScope { any_of: &[ScopeGrant { scopes: &[\"write\"], since: Some(\"2026-11-12T00:00:00Z\") }, ScopeGrant { scopes: &[\"send\", \"read\"], since: None }], requires: &[ScopeRequirement { scope: \"send\", when: \"delivering_mail\" }] },\n"
    ));
    assert!(file(&files, "services/boxes.rs").contains(&format!(
        "    /// Renames a box.\n    ///\n    /// {summary}\n    pub async fn rename("
    )));
}

/// An unsigned operation needs no scope: its route has no grants and no requirements, and
/// its method says HEY takes it without credentials.
#[test]
fn an_unsigned_operation_has_an_empty_scope_and_says_so() {
    let mut peeking = write("post", "PeekBox", "Boxes", Value::Null);
    peeking["post"]["x-hey-unsigned"] = json!({});
    let files = generate_under(
        json!({ "/boxes/{id}/peek": peeking }),
        box_schema(),
        &json!({ "operations": { "PeekBox": unsigned(write_semantics(None)) } }),
    );

    assert!(
        route(file(&files, "routes.rs"), "PEEK_BOX")
            .contains("    token_scope: TokenScope { any_of: &[], requires: &[] },\n")
    );
    assert!(file(&files, "services/boxes.rs").contains(
        "    /// OAuth scope: none; HEY takes it without credentials.\n    pub async fn peek("
    ));
}

/// A signed operation the model gives no scope fails generation, and so does an unsigned
/// one it gives a scope: either would document a token the caller cannot act on.
#[test]
fn a_scope_missing_from_a_signed_operation_or_set_on_an_unsigned_one_fails_generation() {
    let unscoped = build_under(
        json!({ "/boxes/{id}/name": write("patch", "RenameBox", "Boxes", Value::Null) }),
        box_schema(),
        &json!({ "operations": { "RenameBox": unsigned(write_semantics(None)) } }),
    )
    .err()
    .unwrap();
    assert_eq!(
        unscoped,
        "RenameBox has no token_scope in behavior-model.json"
    );

    let mut peeking = write("post", "PeekBox", "Boxes", Value::Null);
    peeking["post"]["x-hey-unsigned"] = json!({});
    let scoped = build_under(
        json!({ "/boxes/{id}/peek": peeking }),
        box_schema(),
        &json!({ "operations": { "PeekBox": write_semantics(None) } }),
    )
    .err()
    .unwrap();
    assert_eq!(
        scoped,
        "PeekBox is unsigned but has a token_scope in behavior-model.json"
    );

    let mut empty = write_semantics(None);
    empty["token_scope"]["any_of"] = json!([]);
    let ungranted = build_under(
        json!({ "/boxes/{id}/name": write("patch", "RenameBox", "Boxes", Value::Null) }),
        box_schema(),
        &json!({ "operations": { "RenameBox": empty } }),
    )
    .err()
    .unwrap();
    assert_eq!(
        ungranted,
        "RenameBox has no any_of grants in its token_scope"
    );
}
