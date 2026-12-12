use std::fmt::Write;

use crate::emit::HEADER;
use crate::model::{Model, Operation, Pagination, ParamKind, ParamRole, Response};
use crate::naming::constant_name;

pub(crate) fn render(model: &Model) -> String {
    let mut out = String::from(HEADER);
    out.push_str("use crate::http::Method;\n");
    out.push_str(
        "use crate::route::{\n    Pagination, ParamKind, ParamRole, Retry, Route, RouteParam, ScopeGrant, ScopeRequirement,\n    TokenScope,\n};\n\n",
    );

    let mut operations: Vec<&Operation> = model
        .services
        .iter()
        .flat_map(|service| &service.operations)
        .collect();
    operations.sort_by(|a, b| a.id.cmp(&b.id));

    for operation in &operations {
        render_route(&mut out, operation);
    }

    out.push_str("/// Every route the SDK knows, one per operation.\n");
    out.push_str("pub static ROUTES: &[&Route] = &[\n");
    for operation in &operations {
        writeln!(out, "    &{},", constant_name(&operation.id)).unwrap();
    }
    out.push_str("];\n");
    out
}

fn render_route(out: &mut String, operation: &Operation) {
    let pattern = operation.path.trim_end_matches(".json");
    writeln!(
        out,
        "pub static {}: Route = Route {{",
        constant_name(&operation.id)
    )
    .unwrap();
    writeln!(out, "    id: \"{}\",", operation.id).unwrap();
    writeln!(out, "    service: \"{}\",", operation.service).unwrap();
    writeln!(out, "    method: Method::{},", operation.http_method).unwrap();
    writeln!(out, "    path: \"{}\",", operation.path).unwrap();
    writeln!(out, "    pattern: \"{pattern}\",").unwrap();
    writeln!(out, "    resource: \"{}\",", operation.resource).unwrap();
    writeln!(out, "    resource_type: \"{}\",", operation.resource_type).unwrap();
    out.push_str("    params: &[\n");
    for param in &operation.path_params {
        writeln!(
            out,
            "        RouteParam {{ name: \"{}\", role: ParamRole::{}, kind: ParamKind::{} }},",
            param.wire_name,
            param_role(param.role),
            param_kind(param.kind)
        )
        .unwrap();
    }
    out.push_str("    ],\n");
    writeln!(out, "    idempotent: {},", operation.idempotent).unwrap();
    writeln!(out, "    readonly: {},", operation.readonly).unwrap();
    writeln!(
        out,
        "    html: {},",
        matches!(operation.response, Response::Html(_))
    )
    .unwrap();
    writeln!(out, "    empty_on: &{:?},", operation.empty_on).unwrap();
    writeln!(out, "    lenient_success: {},", operation.lenient_success).unwrap();
    writeln!(out, "    unsigned: {},", operation.unsigned).unwrap();
    writeln!(out, "    no_redirect: {},", operation.no_redirect).unwrap();
    let pagination = match operation.pagination {
        Pagination::None => "None",
        Pagination::Link => "Link",
        Pagination::Window => "Window",
    };
    writeln!(out, "    pagination: Pagination::{pagination},").unwrap();
    writeln!(
        out,
        "    retry: Retry {{ max: {}, base_delay_ms: {}, retry_on: &{:?} }},",
        operation.retry.max, operation.retry.base_delay_ms, operation.retry.on
    )
    .unwrap();
    writeln!(out, "    token_scope: {},", token_scope(operation)).unwrap();
    out.push_str("};\n\n");
}

/// The route's `TokenScope` literal: the model's grants and requirements as written, and
/// none of either for an unsigned operation.
fn token_scope(operation: &Operation) -> String {
    let Some(scope) = &operation.token_scope else {
        return "TokenScope { any_of: &[], requires: &[] }".to_string();
    };
    let grants: Vec<String> = scope
        .any_of
        .iter()
        .map(|grant| {
            let since = match &grant.since {
                Some(since) => format!("Some({since:?})"),
                None => "None".to_string(),
            };
            format!(
                "ScopeGrant {{ scopes: &{:?}, since: {since} }}",
                grant.scopes
            )
        })
        .collect();
    let requirements: Vec<String> = scope
        .requires
        .iter()
        .map(|requirement| {
            format!(
                "ScopeRequirement {{ scope: {:?}, when: {:?} }}",
                requirement.scope, requirement.when
            )
        })
        .collect();
    format!(
        "TokenScope {{ any_of: &[{}], requires: &[{}] }}",
        grants.join(", "),
        requirements.join(", ")
    )
}

fn param_role(role: ParamRole) -> &'static str {
    match role {
        ParamRole::Parent => "Parent",
        ParamRole::Recording => "Recording",
    }
}

fn param_kind(kind: ParamKind) -> &'static str {
    match kind {
        ParamKind::String => "String",
        ParamKind::Bool => "Bool",
        ParamKind::Int32 => "Int32",
        ParamKind::Int64 => "Int64",
    }
}
