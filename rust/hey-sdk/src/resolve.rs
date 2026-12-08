//! Resolving a HEY URL to the modeled read it addresses (docs/url-resolution.md).
//!
//! [`Client::resolve_url`] answers one question about a HEY URL from outside the program (a
//! tapped link, a notification's target, an `app_url`): which modeled read does it address?
//! It is offline and never guesses. The paths it knows come from the generated route table
//! (`resource_routes_gen.rs`, emitted from the spec's `@heyResourceRoute` traits); this
//! module is only the matching algorithm, a port of Go's `Client.ResolveURL`. It sends
//! nothing, reads nothing and calls no hook.
//!
//! This is separate from [`crate::url::Router`], which recognizes any modelled path; the
//! resolver answers only for the reads the route table marks, by the shared contract every
//! SDK runs the same conformance vectors against.

use std::collections::HashSet;

use crate::client::Client;
use crate::error::Error;
pub use crate::resource_routes_gen::ResourceKind;
use crate::resource_routes_gen::{RESOURCE_ROUTES, ResourceLabel};

/// What a URL turned out to be. Every outcome is a value; only a malformed origin passed to
/// [`Client::resolve_url`] is an error.
#[derive(Debug, Clone, PartialEq, Eq)]
#[non_exhaustive]
pub enum ResolvedUrl {
    /// The URL addresses a modeled read.
    Resource(ResourceRef),
    /// This client's HEY, but no modeled read.
    Unrecognized,
    /// Not one of this client's HEY origins.
    Foreign,
    /// Not a URL the resolver will read.
    Invalid,
}

impl ResolvedUrl {
    /// The outcome's name as docs/url-resolution.md writes it: `resource`, `unrecognized`,
    /// `foreign` or `invalid`.
    #[must_use]
    pub fn outcome(&self) -> &'static str {
        match self {
            Self::Resource(_) => "resource",
            Self::Unrecognized => "unrecognized",
            Self::Foreign => "foreign",
            Self::Invalid => "invalid",
        }
    }

    /// The resource reference, for [`ResolvedUrl::Resource`] only.
    #[must_use]
    pub fn resource(&self) -> Option<&ResourceRef> {
        match self {
            Self::Resource(resource) => Some(resource),
            _ => None,
        }
    }
}

/// A modeled read and the ids it takes. It is the address the URL spells, not a promise that
/// the record exists: the read finds out.
#[derive(Debug, Clone, PartialEq, Eq)]
#[non_exhaustive]
pub struct ResourceRef {
    /// The resource the read returns.
    pub kind: ResourceKind,
    /// The generated operation id, e.g. `GetTopic`.
    pub operation: &'static str,
    /// The operation's path labels, in the operation's order, named as the operation names
    /// them.
    pub params: Vec<ResourceParam>,
    /// The entry the page was opened scrolled to (`#__entry_<id>`): an unverified focus id
    /// of unknown kind. `None` when the URL has none.
    pub anchor: Option<i64>,
}

impl ResourceRef {
    /// The integer label `name`, when the reference has it.
    #[must_use]
    pub fn id(&self, name: &str) -> Option<i64> {
        self.params.iter().find_map(|param| match &param.value {
            ResourceParamValue::Id(id) if param.name == name => Some(*id),
            _ => None,
        })
    }

    /// The date label `name` (`YYYY-MM-DD`), when the reference has it.
    #[must_use]
    pub fn date(&self, name: &str) -> Option<&str> {
        self.params.iter().find_map(|param| match &param.value {
            ResourceParamValue::Date(date) if param.name == name => Some(date.as_str()),
            _ => None,
        })
    }
}

/// One label of a [`ResourceRef`].
#[derive(Debug, Clone, PartialEq, Eq)]
#[non_exhaustive]
pub struct ResourceParam {
    /// The label's name, as the operation names it: `topicId`.
    pub name: &'static str,
    /// Its value.
    pub value: ResourceParamValue,
}

/// The value of a [`ResourceParam`].
#[derive(Debug, Clone, PartialEq, Eq)]
#[non_exhaustive]
pub enum ResourceParamValue {
    /// An integer id, 1 to 2^63 - 1.
    Id(i64),
    /// A calendar read's day, week or year: a real date written `YYYY-MM-DD`.
    Date(String),
}

impl Client {
    /// Resolves `url` to the modeled read it addresses, by docs/url-resolution.md's
    /// algorithm, offline: it sends nothing and calls no hook.
    ///
    /// The base URL's origin is always accepted; `origins` adds more whose URLs count as
    /// this client's HEY (a staging or local HEY's, say). Each must be a scheme and an
    /// authority with no path, and use https unless its host is `localhost`, `127.0.0.1`
    /// or under `.localhost`.
    ///
    /// ```no_run
    /// # fn run(client: &hey_sdk::Client) -> Result<(), hey_sdk::Error> {
    /// use hey_sdk::{ResolvedUrl, ResourceKind};
    ///
    /// if let ResolvedUrl::Resource(r) = client.resolve_url("https://app.hey.com/topics/42", &[])? {
    ///     assert_eq!(r.kind, ResourceKind::Topic);
    ///     assert_eq!(r.id("topicId"), Some(42));
    /// }
    /// # Ok(())
    /// # }
    /// ```
    ///
    /// # Errors
    ///
    /// A [`crate::ErrorCode::Usage`] error when an origin is malformed; every outcome for
    /// `url` itself is a value.
    pub fn resolve_url(&self, url: &str, origins: &[&str]) -> Result<ResolvedUrl, Error> {
        // The base URL as configured and as the transport parsed it: both name this client's
        // origin (a configured http://127.1:3000 is sent to 127.0.0.1:3000).
        let parsed = self.base_url().origin().ascii_serialization();
        let accepted = accepted_origins(&[&self.config().base_url, &parsed], origins)?;
        Ok(resolve_raw_url(url, &accepted))
    }
}

/// acceptedOrigins: the base URL's origin and the caller's origins, each validated.
fn accepted_origins(bases: &[&str], extra: &[&str]) -> Result<HashSet<String>, Error> {
    let mut accepted = HashSet::new();
    for authority in bases.iter().filter_map(|base| split_authority(base)) {
        accepted.insert(authority.origin_key());
    }
    for raw in extra {
        let authority = split_authority(raw)
            .filter(|a| (a.rest.is_empty() || a.rest == "/") && !has_forbidden_byte(raw))
            .ok_or_else(|| {
                Error::usage(
                    "resolver origin refused: it is not a scheme and authority with no path",
                )
            })?;
        if authority.scheme != "https" && !is_local_host(authority.host) {
            return Err(Error::usage(
                "resolver origin refused: plain http is allowed only for localhost",
            ));
        }
        accepted.insert(authority.origin_key());
    }
    Ok(accepted)
}

/// A host plain http may reach: `localhost`, `127.0.0.1`, or a name under `.localhost`.
fn is_local_host(host: &str) -> bool {
    let host = host.to_ascii_lowercase();
    host == "localhost" || host == "127.0.0.1" || host.ends_with(".localhost")
}

fn has_forbidden_byte(s: &str) -> bool {
    s.bytes().any(|b| b <= 0x20 || b >= 0x7f || b == b'\\')
}

/// Step 1b: a string's lowercased scheme, its host and optional port as written, and what
/// follows the authority.
struct Authority<'a> {
    scheme: &'static str,
    host: &'a str,
    port: Option<&'a str>,
    rest: &'a str,
}

impl Authority<'_> {
    /// The origin with its scheme and host lowercased and its port always written.
    fn origin_key(&self) -> String {
        let port = match self.port {
            // A valid port is 1 to 5 digits, so it always parses.
            Some(port) => port
                .parse::<u32>()
                .map_or_else(|_| port.to_owned(), |n| n.to_string()),
            None if self.scheme == "https" => "443".to_owned(),
            None => "80".to_owned(),
        };
        format!(
            "{}://{}:{}",
            self.scheme,
            self.host.to_ascii_lowercase(),
            port
        )
    }
}

fn strip_prefix_ignore_ascii_case<'a>(s: &'a str, prefix: &str) -> Option<&'a str> {
    let head = s.get(..prefix.len())?;
    if head.eq_ignore_ascii_case(prefix) {
        s.get(prefix.len()..)
    } else {
        None
    }
}

fn split_authority(s: &str) -> Option<Authority<'_>> {
    let (scheme, after) = if let Some(after) = strip_prefix_ignore_ascii_case(s, "https://") {
        ("https", after)
    } else {
        ("http", strip_prefix_ignore_ascii_case(s, "http://")?)
    };
    let (authority, rest) = match after.find(['/', '?', '#']) {
        Some(i) => after.split_at(i),
        None => (after, ""),
    };
    let (host, port) = match authority.split_once(':') {
        Some((host, port)) => {
            if !valid_port(port) {
                return None;
            }
            (host, Some(port))
        }
        None => (authority, None),
    };
    valid_host(host).then_some(Authority {
        scheme,
        host,
        port,
        rest,
    })
}

fn valid_port(p: &str) -> bool {
    !p.is_empty()
        && p.len() <= 5
        && all_ascii_digits(p)
        && p.parse::<u32>().is_ok_and(|n| (1..=65535).contains(&n))
}

fn valid_host(h: &str) -> bool {
    !h.is_empty()
        && h.split('.').all(|label| {
            !label.is_empty()
                && !label.starts_with('-')
                && !label.ends_with('-')
                && label
                    .bytes()
                    .all(|c| c.is_ascii_alphanumeric() || c == b'-')
        })
}

fn all_ascii_digits(s: &str) -> bool {
    s.bytes().all(|b| b.is_ascii_digit())
}

/// Steps 1 to 7.
fn resolve_raw_url(raw: &str, accepted: &HashSet<String>) -> ResolvedUrl {
    // Step 1.
    if has_forbidden_byte(raw) {
        return ResolvedUrl::Invalid;
    }
    let Some(authority) = split_authority(raw) else {
        return ResolvedUrl::Invalid;
    };
    let (path, fragment) = authority
        .rest
        .split_once('#')
        .unwrap_or((authority.rest, ""));
    let path = path.split_once('?').map_or(path, |(path, _)| path);
    let bytes = path.as_bytes();
    let bad_escape = bytes.iter().enumerate().any(|(i, &b)| {
        b == b'%'
            && !(bytes.get(i + 1).is_some_and(u8::is_ascii_hexdigit)
                && bytes.get(i + 2).is_some_and(u8::is_ascii_hexdigit))
    });
    if bad_escape {
        return ResolvedUrl::Invalid;
    }

    // Step 2.
    if !accepted.contains(&authority.origin_key()) {
        return ResolvedUrl::Foreign;
    }

    // Step 3.
    let mut segments: Vec<&str> = Vec::new();
    if !path.is_empty() && path != "/" {
        let trimmed = path.strip_suffix('/').unwrap_or(path);
        segments = trimmed
            .strip_prefix('/')
            .unwrap_or(trimmed)
            .split('/')
            .collect();
        let refused = segments.iter().any(|seg| {
            let lower = seg.to_ascii_lowercase();
            let dots = lower.replace("%2e", ".");
            seg.is_empty()
                || dots == "."
                || dots == ".."
                || lower.contains("%2f")
                || lower.contains("%5c")
        });
        if refused {
            return ResolvedUrl::Invalid;
        }
    }

    // Step 4.
    if let Some(last) = segments.last_mut()
        && let Some(stem) = last.strip_suffix(".json")
    {
        if stem.is_empty() {
            return ResolvedUrl::Unrecognized;
        }
        *last = stem;
    }

    // Step 5.
    for route in RESOURCE_ROUTES {
        for pattern in route.paths {
            let Some(params) = match_path(pattern, &segments, route.labels) else {
                continue;
            };
            // Step 6.
            let anchor = fragment.strip_prefix("__entry_").and_then(parse_id);
            return ResolvedUrl::Resource(ResourceRef {
                kind: route.kind,
                operation: route.operation,
                params,
                anchor,
            });
        }
    }
    ResolvedUrl::Unrecognized
}

/// Matches segments against one table path (step 5), returning the labels' values in the
/// operation's order.
fn match_path(
    pattern: &str,
    segments: &[&str],
    labels: &'static [ResourceLabel],
) -> Option<Vec<ResourceParam>> {
    let parts: Vec<&str> = if pattern == "/" {
        Vec::new()
    } else {
        pattern
            .strip_prefix('/')
            .unwrap_or(pattern)
            .split('/')
            .collect()
    };
    if parts.len() != segments.len() {
        return None;
    }
    let mut values: Vec<ResourceParam> = Vec::with_capacity(labels.len());
    for (part, seg) in parts.iter().zip(segments) {
        let Some(name) = part.strip_prefix('{').and_then(|p| p.strip_suffix('}')) else {
            if part != seg {
                return None;
            }
            continue;
        };
        let label = labels.iter().find(|l| l.name == name)?;
        let value = if label.date {
            ResourceParamValue::Date(parse_date(seg)?)
        } else {
            ResourceParamValue::Id(parse_id(seg)?)
        };
        values.push(ResourceParam {
            name: label.name,
            value,
        });
    }
    labels
        .iter()
        .map(|l| values.iter().find(|v| v.name == l.name).cloned())
        .collect()
}

/// An integer label: ASCII digits, no leading zero, 1 to 2^63 - 1, the `i64` every generated
/// read takes. A larger one fails to parse and is refused, never clamped.
fn parse_id(s: &str) -> Option<i64> {
    if s.is_empty() || s.len() > 19 || s.starts_with('0') || !all_ascii_digits(s) {
        return None;
    }
    s.parse::<i64>().ok()
}

/// A date label: `YYYY-MM-DD` naming a real proleptic Gregorian date in years 0001 to 9999.
fn parse_date(s: &str) -> Option<String> {
    let bytes = s.as_bytes();
    if bytes.len() != 10 || bytes.get(4) != Some(&b'-') || bytes.get(7) != Some(&b'-') {
        return None;
    }
    let number = |range: std::ops::Range<usize>| -> Option<u32> {
        let digits = s.get(range)?;
        if all_ascii_digits(digits) {
            digits.parse().ok()
        } else {
            None
        }
    };
    let (year, month, day) = (number(0..4)?, number(5..7)?, number(8..10)?);
    let leap = year % 4 == 0 && (year % 100 != 0 || year % 400 == 0);
    let days_in_month = match month {
        1 | 3 | 5 | 7 | 8 | 10 | 12 => 31,
        4 | 6 | 9 | 11 => 30,
        2 if leap => 29,
        2 => 28,
        _ => return None,
    };
    (year >= 1 && (1..=days_in_month).contains(&day)).then(|| s.to_owned())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn dates_are_real_gregorian_days() {
        assert_eq!(parse_date("2024-02-29").as_deref(), Some("2024-02-29"));
        assert_eq!(parse_date("2023-02-29"), None);
        assert_eq!(parse_date("1900-02-29"), None);
        assert_eq!(parse_date("2000-02-29").as_deref(), Some("2000-02-29"));
        assert_eq!(parse_date("0000-01-01"), None);
        assert_eq!(parse_date("2026-13-01"), None);
        assert_eq!(parse_date("2026-1-001"), None);
        assert_eq!(parse_date("+026-01-01"), None);
    }

    // Every kind in the table is reachable by at least one vector, so a kind added without
    // one fails here rather than ships untested.
    #[test]
    fn the_vectors_cover_every_kind() {
        let root = concat!(env!("CARGO_MANIFEST_DIR"), "/../..");
        let path = concat!(
            env!("CARGO_MANIFEST_DIR"),
            "/../../conformance/vectors/url-resolution.json"
        );
        // The published crate carries this test but not the repository's vectors; in the
        // repository a missing file fails.
        let text = match std::fs::read_to_string(path) {
            Ok(text) => text,
            Err(e) if std::path::Path::new(root).join("openapi.json").exists() => {
                panic!("{path}: {e}")
            }
            Err(_) => return,
        };
        let vectors: serde_json::Value = serde_json::from_str(&text).unwrap();
        let covered: HashSet<&str> = vectors["cases"]
            .as_array()
            .unwrap()
            .iter()
            .filter_map(|case| case["expect"]["kind"].as_str())
            .collect();
        for route in RESOURCE_ROUTES {
            assert!(
                covered.contains(route.kind.as_str()),
                "no vector resolves to {}",
                route.kind.as_str()
            );
        }
    }

    #[test]
    fn ids_run_to_the_end_of_i64() {
        assert_eq!(parse_id("9007199254740993"), Some(9_007_199_254_740_993));
        assert_eq!(parse_id("9223372036854775807"), Some(i64::MAX));
        assert_eq!(parse_id("9223372036854775808"), None);
        assert_eq!(parse_id("10000000000000000000"), None);
        assert_eq!(parse_id("01"), None);
        assert_eq!(parse_id("+1"), None);
    }
}
