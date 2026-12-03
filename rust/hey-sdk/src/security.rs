use url::Url;

use crate::error::Error;
use crate::http::{HeaderMap, HeaderValue};

const SENSITIVE_HEADERS: &[&str] = &["authorization", "cookie", "set-cookie", "x-csrf-token"];

/// Refuses an endpoint that would carry credentials over plain HTTP, unless it is on this
/// machine. [`require_secure_endpoint_or`] also lets through a base URL that allows it.
pub fn require_secure_endpoint(url: &Url) -> Result<(), Error> {
    require_secure_endpoint_or(url, None)
}

/// [`require_secure_endpoint`], letting plain HTTP through to the origin in `plain_http_to`
/// too: [`Config::plain_http_to`](crate::Config::plain_http_to), which
/// [`Config::allow_plain_http`](crate::Config::allow_plain_http) sets. The origin is scheme,
/// host and port, so an HTTPS base URL lets no plain HTTP through, and another port on its
/// host is refused.
pub fn require_secure_endpoint_or(url: &Url, plain_http_to: Option<&Url>) -> Result<(), Error> {
    let plain_http_allowed =
        is_localhost(url) || plain_http_to.is_some_and(|origin| is_same_origin(url, origin));
    if url.scheme() == "https" || (url.scheme() == "http" && plain_http_allowed) {
        Ok(())
    } else {
        Err(Error::usage(format!("{url} must use HTTPS"))
            .with_hint("HEY_ALLOW_PLAIN_HTTP lets plain HTTP through to the base URL"))
    }
}

/// Whether a URL points at this machine: `localhost`, a `.localhost` name, or a loopback
/// address.
pub fn is_localhost(url: &Url) -> bool {
    match url.host_str() {
        Some(host) => {
            let host = host
                .trim_start_matches('[')
                .trim_end_matches(']')
                .to_ascii_lowercase();
            host == "localhost"
                || host == "127.0.0.1"
                || host == "::1"
                || host.ends_with(".localhost")
        }
        None => false,
    }
}

/// Whether two URLs share a scheme, host and port, with default ports treated as equal to
/// their explicit form.
pub fn is_same_origin(a: &Url, b: &Url) -> bool {
    a.scheme().eq_ignore_ascii_case(b.scheme())
        && a.host_str()
            .unwrap_or_default()
            .eq_ignore_ascii_case(b.host_str().unwrap_or_default())
        && a.port_or_known_default() == b.port_or_known_default()
}

/// A copy of the headers with credentials replaced, for logging.
pub fn redact_headers(headers: &HeaderMap) -> HeaderMap {
    let mut redacted = headers.clone();
    for name in SENSITIVE_HEADERS {
        if redacted.contains_key(*name) {
            redacted.insert(*name, HeaderValue::from_static("[REDACTED]"));
        }
    }
    redacted
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_origin_allowed_plain_http_may_use_it_and_no_other() {
        let staging = Url::parse("http://hey2-staging-app-01/").unwrap();
        let secure =
            |url: &str| require_secure_endpoint_or(&Url::parse(url).unwrap(), Some(&staging));

        assert!(secure("http://hey2-staging-app-01/oauth/tokens").is_ok());
        assert!(secure("http://hey2-staging-app-01:8080/oauth/tokens").is_err());
        assert!(secure("http://evil.example.com/oauth/tokens").is_err());
        assert!(secure("ftp://hey2-staging-app-01/oauth/tokens").is_err());
        assert!(secure("https://app.hey.com").is_ok());

        let https = Url::parse("https://app.hey.com/").unwrap();
        assert!(
            require_secure_endpoint_or(&Url::parse("http://app.hey.com/x").unwrap(), Some(&https))
                .is_err(),
            "an HTTPS base URL lets no plain HTTP through to its host"
        );
    }

    #[test]
    fn localhost_may_use_plain_http() {
        assert!(require_secure_endpoint(&Url::parse("http://localhost:3000").unwrap()).is_ok());
        assert!(require_secure_endpoint(&Url::parse("http://127.0.0.1:8080/x").unwrap()).is_ok());
        assert!(require_secure_endpoint(&Url::parse("http://app.localhost").unwrap()).is_ok());
        assert!(require_secure_endpoint(&Url::parse("https://app.hey.com").unwrap()).is_ok());
        assert!(require_secure_endpoint(&Url::parse("http://evil.example.com").unwrap()).is_err());
    }

    #[test]
    fn same_origin_ignores_default_ports_and_case() {
        let a = Url::parse("https://App.HEY.com/boxes").unwrap();
        assert!(is_same_origin(
            &a,
            &Url::parse("HTTPS://app.hey.com:443/other").unwrap()
        ));
        assert!(!is_same_origin(
            &a,
            &Url::parse("http://app.hey.com/other").unwrap()
        ));
        assert!(!is_same_origin(
            &a,
            &Url::parse("https://evil.example.com/boxes").unwrap()
        ));
    }

    #[test]
    fn credentials_are_redacted() {
        let mut headers = HeaderMap::new();
        headers.insert("Authorization", HeaderValue::from_static("Bearer secret"));
        headers.insert("Accept", HeaderValue::from_static("application/json"));
        let redacted = redact_headers(&headers);
        assert_eq!(redacted["authorization"], "[REDACTED]");
        assert_eq!(redacted["accept"], "application/json");
    }
}
