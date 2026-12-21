//! Only `Response::answer_error` (src/client.rs) makes an error of an answer a convenience reads
//! itself, so every such error carries the request id and the create's key the answer records.
//!
//! What this holds, in every non-comment line of `src/services/**/*.rs` above its test module: no read of an answer's
//! `x-request-id`, no `with_request_id`, no `keyed` or `with_idempotency_key` of an error, and
//! no `Error::api` whose status is read off an answer (`.status`). What it cannot see: an error
//! built with a status held in a local of another name, one built in another module and
//! returned through a service, or a line split so the call and its status argument part.

use std::path::Path;

const FORBIDDEN: &[(&str, &str)] = &[
    ("x-request-id", "reads an answer's request id"),
    ("with_request_id(", "sets a request id by hand"),
    (".keyed(", "keys an error by hand"),
    ("with_idempotency_key(", "keys an error by hand"),
];

fn scan(dir: &Path, found: &mut Vec<String>) {
    for entry in std::fs::read_dir(dir).unwrap() {
        let path = entry.unwrap().path();
        if path.is_dir() {
            scan(&path, found);
            continue;
        }
        if path.extension().is_none_or(|extension| extension != "rs") {
            continue;
        }
        let source = std::fs::read_to_string(&path).unwrap();
        for (number, line) in source.lines().enumerate() {
            let code = line.trim_start();
            // A file's own test module, last in it by this crate's habit, is no convenience.
            if code.starts_with("#[cfg(") && code.contains("test") {
                break;
            }
            if code.starts_with("//") {
                continue;
            }
            let lower = code.to_ascii_lowercase();
            for (pattern, what) in FORBIDDEN {
                if lower.contains(pattern) {
                    found.push(format!("{}:{}: {what}", path.display(), number + 1));
                }
            }
            if let Some(at) = code.find("Error::api(") {
                let status = code[at + "Error::api(".len()..]
                    .split(',')
                    .next()
                    .unwrap_or_default();
                if status.contains(".status") {
                    found.push(format!(
                        "{}:{}: builds an API error from an answer's status",
                        path.display(),
                        number + 1
                    ));
                }
            }
        }
    }
}

#[test]
fn only_answer_error_keys_an_answer() {
    let services = Path::new(env!("CARGO_MANIFEST_DIR")).join("src/services");
    let mut found = Vec::new();
    scan(&services, &mut found);
    assert!(
        found.is_empty(),
        "make the error through Response::answer_error or Response::api_error:\n{}",
        found.join("\n")
    );
}
