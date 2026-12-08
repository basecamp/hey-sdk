//! Generates the Rust HEY SDK's types, services and route table.
//!
//! Reads `openapi.json` and `behavior-model.json` from the repository root and writes
//! `rust/hey-sdk/src/generated/`. With `--check` it writes nothing and exits non-zero when
//! the checked-in files differ from what it would generate.
//!
//! Beside the Rust it writes a byte-for-byte copy of `openapi.json`, which the crate compiles
//! in as `OPENAPI_JSON`, so the published crate carries the contract it was built from and a
//! stale copy fails `--check` like any stale generated file.

mod emit;
#[cfg(test)]
mod fixtures;
mod model;
mod naming;
mod open_enum;

use std::collections::BTreeMap;
use std::path::{Path, PathBuf};
use std::process::{Command, ExitCode};
use std::sync::atomic::{AtomicUsize, Ordering};
use std::{env, fs};

use model::{Model, ResourceTypes};
use naming::Naming;

fn main() -> ExitCode {
    match run() {
        Ok(()) => ExitCode::SUCCESS,
        Err(error) => {
            eprintln!("error: {error}");
            ExitCode::FAILURE
        }
    }
}

fn run() -> Result<(), String> {
    let mut check = false;
    let mut root = default_root();
    let mut arguments = env::args().skip(1);
    while let Some(argument) = arguments.next() {
        match argument.as_str() {
            "--check" => check = true,
            "--root" => root = PathBuf::from(arguments.next().ok_or("--root needs a path")?),
            other => return Err(format!("unknown argument {other}")),
        }
    }

    let openapi_path = root.join("openapi.json");
    let contract = read(&openapi_path)?;
    let openapi = serde_json::from_str(&contract)
        .map_err(|error| format!("{}: {error}", openapi_path.display()))?;
    let behavior = read_json(&root.join("behavior-model.json"))?;
    let names = read(&root.join("rust/generator/names.toml"))?;
    let naming = Naming::parse(&names)?;
    let resource_types = ResourceTypes::parse(&names)?;
    let model = Model::build(&openapi, &behavior, &naming, &resource_types)?;
    let files = render_with_contract(&model, contract);

    let target = root.join("rust/hey-sdk/src/generated");
    if check {
        verify(&target, &files)
    } else {
        write(&target, &files)
    }
}

/// The copy of `openapi.json` in the generated directory, written as read: never parsed and
/// re-serialized, never formatted.
const CONTRACT: &str = "openapi.json";

/// Everything the generated directory holds: the Rust, and the contract it came from.
fn render_with_contract(model: &Model, contract: String) -> BTreeMap<PathBuf, String> {
    let mut files = render(model);
    files.insert(PathBuf::from(CONTRACT), contract);
    files
}

fn render(model: &Model) -> BTreeMap<PathBuf, String> {
    let mut files = BTreeMap::new();
    files.insert(PathBuf::from("mod.rs"), render_mod(model));
    files.insert(PathBuf::from("types.rs"), emit::types::render(model));
    files.insert(PathBuf::from("routes.rs"), emit::routes::render(model));
    files.insert(
        PathBuf::from("services/mod.rs"),
        emit::services::render_mod(model),
    );
    for service in &model.services {
        files.insert(
            PathBuf::from(format!("services/{}.rs", service.name)),
            emit::services::render_service(service),
        );
    }
    files
}

fn render_mod(model: &Model) -> String {
    format!(
        "{}pub mod routes;\npub mod services;\npub mod types;\n\n/// The HEY API version this SDK was generated against.\npub const API_VERSION: &str = \"{}\";\n\n{}",
        emit::HEADER,
        model.api_version,
        OPENAPI_JSON_ITEM
    )
}

const OPENAPI_JSON_ITEM: &str = "\
/// The OpenAPI document this SDK was generated from, byte for byte: the HTTP contract whose
/// `info.version` is [`API_VERSION`]. A server or a tool can check its answers against exactly
/// the contract this crate version was built from, the fields it marks required among them.
pub const OPENAPI_JSON: &str = include_str!(\"openapi.json\");
";

fn write(target: &Path, files: &BTreeMap<PathBuf, String>) -> Result<(), String> {
    if target.exists() {
        fs::remove_dir_all(target).map_err(|error| format!("{}: {error}", target.display()))?;
    }
    let paths = write_all(target, files)?;
    format(&paths)?;
    println!("Generated {} files in {}", paths.len(), target.display());
    Ok(())
}

fn verify(target: &Path, files: &BTreeMap<PathBuf, String>) -> Result<(), String> {
    static RUN: AtomicUsize = AtomicUsize::new(0);
    let scratch = env::temp_dir().join(format!(
        "hey-sdk-generator-{}-{}",
        std::process::id(),
        RUN.fetch_add(1, Ordering::Relaxed)
    ));
    let paths = write_all(&scratch, files)?;
    let formatted = format(&paths);
    let mut stale = Vec::new();
    for relative in files.keys() {
        let expected = fs::read_to_string(scratch.join(relative)).unwrap_or_default();
        let actual = fs::read_to_string(target.join(relative)).unwrap_or_default();
        if expected != actual {
            stale.push(relative.display().to_string());
        }
    }
    for existing in list_files(target, target) {
        if !files.contains_key(&existing) {
            stale.push(format!("{} (unexpected)", existing.display()));
        }
    }
    let _ = fs::remove_dir_all(&scratch);
    formatted?;
    if stale.is_empty() {
        println!("{} is up to date", target.display());
        Ok(())
    } else {
        Err(format!(
            "{} is out of date. Run `make rs-generate`. Stale files:\n  {}",
            target.display(),
            stale.join("\n  ")
        ))
    }
}

fn write_all(target: &Path, files: &BTreeMap<PathBuf, String>) -> Result<Vec<PathBuf>, String> {
    let mut paths = Vec::new();
    for (relative, content) in files {
        let path = target.join(relative);
        if let Some(parent) = path.parent() {
            fs::create_dir_all(parent).map_err(|error| format!("{}: {error}", parent.display()))?;
        }
        fs::write(&path, content).map_err(|error| format!("{}: {error}", path.display()))?;
        paths.push(path);
    }
    Ok(paths)
}

/// Formats the Rust among `paths`; anything else, the contract's copy, is left as written.
fn format(paths: &[PathBuf]) -> Result<(), String> {
    let rust: Vec<&PathBuf> = paths
        .iter()
        .filter(|path| path.extension().is_some_and(|extension| extension == "rs"))
        .collect();
    if rust.is_empty() {
        return Ok(());
    }
    let status = Command::new("rustfmt")
        .arg("--edition")
        .arg("2024")
        .args(rust)
        .status()
        .map_err(|error| format!("rustfmt: {error}"))?;
    if status.success() {
        Ok(())
    } else {
        Err("rustfmt failed".into())
    }
}

fn list_files(root: &Path, directory: &Path) -> Vec<PathBuf> {
    let mut files = Vec::new();
    if let Ok(entries) = fs::read_dir(directory) {
        for entry in entries.flatten() {
            let path = entry.path();
            if path.is_dir() {
                files.extend(list_files(root, &path));
            } else {
                files.push(path.strip_prefix(root).unwrap().to_path_buf());
            }
        }
    }
    files
}

fn default_root() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR"))
        .join("../..")
        .canonicalize()
        .expect("repository root")
}

fn read(path: &Path) -> Result<String, String> {
    fs::read_to_string(path).map_err(|error| format!("{}: {error}", path.display()))
}

fn read_json(path: &Path) -> Result<serde_json::Value, String> {
    serde_json::from_str(&read(path)?).map_err(|error| format!("{}: {error}", path.display()))
}
