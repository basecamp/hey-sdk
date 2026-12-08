//! The one answer a hand-written form write takes as success.
//!
//! HEY answers a form write by redirecting to the page the browser would show next, and it
//! answers the writes it turns away the same way: an account guard sends every write to the
//! reactivation, closed-account, family-reactivation, setup or suspension page before the
//! action runs, and a few actions send a refusal somewhere else (an undo that came too late
//! goes to `/`). So a 302 or 303 proves nothing on its own; only the redirect to the write's
//! own destination does. Every convenience over a form declares its [`FormSuccess`] and sends
//! through [`Client::submit_form`] (or [`Client::submit_form_quietly`] inside an operation of
//! its own), which turns any other redirect or 2xx into an API error carrying HEY's status and request
//! id, not retryable and not followed.
//!
//! [`Client::form`] with [`Client::send_form`], and the raw verbs over them, stay the raw
//! escape hatch: they hand back any 302 or 303 and leave the reading to their caller.

use percent_encoding::percent_decode_str;
use url::Url;

use crate::client::{Client, Response};
use crate::error::Error;
use crate::http::StatusCode;
use crate::operation::Operation;

/// What a form write takes as success: a 2xx document, or a 302 or 303 to one of a few paths.
#[derive(Debug, Clone, PartialEq, Eq)]
pub(crate) struct FormSuccess {
    /// A write HEY answers with a 2xx (a `.json` path, a Turbo Stream, a 204). Any 3xx is
    /// then an error.
    document: bool,
    /// The paths a 302 or 303 may point to, as segments.
    destinations: Vec<Vec<Segment>>,
}

/// One segment of a destination.
#[derive(Debug, Clone, PartialEq, Eq)]
enum Segment {
    /// Must match exactly.
    Literal(String),
    /// `*`: any one non-empty segment.
    Any,
    /// `#`: a positive integer.
    Id,
    /// `{hex}`: one or more lowercase hexadecimal digits, as a World post token.
    Hex,
}

impl FormSuccess {
    /// The success of a write HEY answers with a 2xx.
    pub(crate) fn answers_document() -> FormSuccess {
        FormSuccess {
            document: true,
            destinations: Vec::new(),
        }
    }

    /// The success of a write HEY answers with a 302 or 303 to one of `paths`, written as
    /// templates: a `*` segment stands for any one non-empty segment, a `#` segment for a
    /// positive integer, and a `{hex}` segment for one or more lowercase hexadecimal digits. Only the path is compared: the origin is not, and neither is the
    /// query string, so a native app's notice parameters still match. A trailing slash is
    /// ignored. A template holds only the SDK's own text and integer ids; a value the caller
    /// supplied goes through [`FormSuccess::redirects_to_exactly`], so it is never read as a
    /// wildcard.
    pub(crate) fn redirects_to(paths: &[&str]) -> FormSuccess {
        FormSuccess {
            document: false,
            destinations: paths
                .iter()
                .map(|path| {
                    path_segments(path)
                        .into_iter()
                        .map(|text| match text {
                            "*" => Segment::Any,
                            "#" => Segment::Id,
                            "{hex}" => Segment::Hex,
                            literal => Segment::Literal(literal.to_string()),
                        })
                        .collect()
                })
                .collect(),
        }
    }

    /// The success of a write HEY answers with a 302 or 303 to the one path whose segments
    /// are `segments`, each matched literally.
    pub(crate) fn redirects_to_exactly(segments: &[&str]) -> FormSuccess {
        FormSuccess {
            document: false,
            destinations: vec![
                segments
                    .iter()
                    .map(|text| Segment::Literal((*text).to_string()))
                    .collect(),
            ],
        }
    }

    /// Whether HEY's answer is this success. `location` is resolved against `base`, the URL
    /// the request went to, so a relative one reads as a browser would read it.
    pub(crate) fn matches(&self, status: StatusCode, location: Option<&str>, base: &Url) -> bool {
        if status.is_success() {
            self.document
        } else if status == StatusCode::FOUND || status == StatusCode::SEE_OTHER {
            redirect_segments(location, base).is_some_and(|segments| {
                self.destinations
                    .iter()
                    .any(|destination| segments_match(destination, &segments))
            })
        } else {
            false
        }
    }
}

fn path_segments(path: &str) -> Vec<&str> {
    path.trim_matches('/').split('/').collect()
}

/// The path of a redirect's `Location`, relative or absolute, as decoded segments, or
/// `None` when there is none to read.
pub(crate) fn redirect_segments(location: Option<&str>, base: &Url) -> Option<Vec<String>> {
    let location = location.filter(|location| !location.is_empty())?;
    let target = base.join(location).ok()?;
    Some(
        path_segments(target.path())
            .into_iter()
            .map(|segment| percent_decode_str(segment).decode_utf8_lossy().into_owned())
            .collect(),
    )
}

fn segments_match(pattern: &[Segment], segments: &[String]) -> bool {
    pattern.len() == segments.len()
        && pattern.iter().zip(segments).all(|(want, got)| match want {
            Segment::Literal(text) => got == text,
            Segment::Any => !got.is_empty(),
            Segment::Id => got.parse::<i64>().is_ok_and(|id| id > 0),
            Segment::Hex => {
                !got.is_empty()
                    && got
                        .bytes()
                        .all(|byte| matches!(byte, b'0'..=b'9' | b'a'..=b'f'))
            }
        })
}

/// `Ok` when `response` is the success `want` declared, and otherwise the API error the
/// caller gets: HEY's status and request id, not retryable, with the redirect's `Location`
/// named by its path alone — no origin, userinfo, query or fragment — so a caller can tell
/// an account guard from a refusal.
pub(crate) fn check_form_answer(response: &Response, want: &FormSuccess) -> Result<(), Error> {
    let location = response.header("location");
    if want.matches(response.status, location, &response.url) {
        return Ok(());
    }
    let status = response.status.as_u16();
    let message = match location
        .filter(|location| !location.is_empty())
        .and_then(|location| response.url.join(location).ok())
        .map(|resolved| resolved.path().to_string())
    {
        Some(location) => format!(
            "HEY answered HTTP {status} to {location}, not this write's success answer, so the write is not confirmed"
        ),
        None => format!(
            "HEY answered HTTP {status}, not this write's success answer, so the write is not confirmed"
        ),
    };
    let error = Error::api(status, message);
    Err(match response.header("x-request-id") {
        Some(request_id) => error.with_request_id(request_id),
        None => error,
    })
}

impl Client {
    /// Sends a form write as one operation and answers HEY's answer only when it is the
    /// success `want` declares. The send is [quiet](Operation::quiet) inside an operation of
    /// its own, so the hooks hear the operation end with the error the caller gets. Every
    /// hand-written form convenience sends through this or [`Client::submit_form_quietly`].
    pub(crate) async fn submit_form(
        &self,
        mut operation: Operation,
        want: &FormSuccess,
    ) -> Result<Response, Error> {
        operation.quiet();
        let info = operation.info.clone();
        self.as_operation(&info, Box::pin(self.submit_form_quietly(operation, want)))
            .await
    }

    /// [`Client::submit_form`] with a read of the success answer inside the same operation,
    /// so a body that will not read ends the operation with the error the caller gets rather
    /// than as a success.
    pub(crate) async fn submit_form_reading<T>(
        &self,
        mut operation: Operation,
        want: &FormSuccess,
        read: impl FnOnce(&Response) -> Result<T, Error>,
    ) -> Result<T, Error> {
        operation.quiet();
        let info = operation.info.clone();
        self.as_operation(
            &info,
            Box::pin(async move {
                let answered = self.submit_form_quietly(operation, want).await?;
                read(&answered)
            }),
        )
        .await
    }

    /// [`Client::submit_form`] for one request inside an operation already running: a
    /// convenience that makes two requests runs both inside its own `as_operation`.
    ///
    /// The redirect is captured whatever the operation is, so a generated route sent with the
    /// form representation takes it for the answer rather than following it to whatever page
    /// it names.
    pub(crate) async fn submit_form_quietly(
        &self,
        mut operation: Operation,
        want: &FormSuccess,
    ) -> Result<Response, Error> {
        operation.capture_redirects().quiet();
        let response = self.execute(operation).await?;
        check_form_answer(&response, want)?;
        Ok(response)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn base() -> Url {
        Url::parse("https://app.hey.com/workflows/8801").unwrap()
    }

    fn redirect(want: &FormSuccess, location: &str) -> bool {
        want.matches(StatusCode::SEE_OTHER, Some(location), &base())
    }

    #[test]
    fn only_the_path_is_compared() {
        let want = FormSuccess::redirects_to(&["/workflows/8801"]);
        for location in [
            "/workflows/8801",
            "/workflows/8801/",
            "/workflows/8801?notice=Saved",
            "https://app.hey.com/workflows/8801",
            "https://elsewhere.example/workflows/8801#top",
        ] {
            assert!(redirect(&want, location), "{location}");
        }
        for location in [
            "",
            "/workflows/88010",
            "/workflows/8801/edit",
            "/workflows",
            "/",
            "::",
        ] {
            assert!(!redirect(&want, location), "{location}");
        }
        assert!(!want.matches(StatusCode::SEE_OTHER, None, &base()));
    }

    #[test]
    fn a_redirect_success_takes_only_a_302_or_303() {
        let want = FormSuccess::redirects_to(&["/workflows"]);
        assert!(want.matches(StatusCode::FOUND, Some("/workflows"), &base()));
        assert!(want.matches(StatusCode::SEE_OTHER, Some("/workflows"), &base()));
        for status in [200, 201, 204, 301, 307, 308] {
            let status = StatusCode::from_u16(status).unwrap();
            assert!(
                !want.matches(status, Some("/workflows"), &base()),
                "{status}"
            );
        }
    }

    #[test]
    fn a_document_success_takes_only_a_2xx() {
        let want = FormSuccess::answers_document();
        for status in [200, 201, 204] {
            let status = StatusCode::from_u16(status).unwrap();
            assert!(want.matches(status, None, &base()), "{status}");
        }
        for status in [301, 302, 303, 307, 308] {
            let status = StatusCode::from_u16(status).unwrap();
            assert!(!want.matches(status, Some("/clips"), &base()), "{status}");
        }
    }

    #[test]
    fn a_wildcard_stands_for_one_segment_and_a_hash_for_a_positive_id() {
        let imports = FormSuccess::redirects_to(&["/world/lists/*/imports/#"]);
        for (location, ok) in [
            ("/world/lists/david@example.com/imports/12", true),
            ("/world/lists/david%40example.com/imports/12", true),
            ("https://app.hey.com/world/lists/david/imports/12?x=1", true),
            ("/world/lists//imports/12", false),
            ("/world/lists/david/imports/0", false),
            ("/world/lists/david/imports/-3", false),
            ("/world/lists/david/imports/new", false),
            ("/world/lists/david/imports", false),
        ] {
            assert_eq!(redirect(&imports, location), ok, "{location}");
        }
    }

    #[test]
    fn a_hex_segment_takes_only_lowercase_hexadecimal_digits() {
        let posts = FormSuccess::redirects_to(&["/world/posts/{hex}"]);
        for (location, ok) in [
            ("/world/posts/a1b2c3d4", true),
            ("https://app.hey.com/world/posts/0f?notice=1", true),
            ("/world/posts/new", false),
            ("/world/posts/A1B2C3D4", false),
            ("/world/posts/a1b2-c3d4", false),
            ("/world/posts/", false),
            ("/world/posts/a1b2c3d4/edit", false),
        ] {
            assert_eq!(redirect(&posts, location), ok, "{location}");
        }
        // `{hex}` from a caller's value is literal there.
        let exact = FormSuccess::redirects_to_exactly(&["world", "posts", "{hex}"]);
        assert!(!redirect(&exact, "/world/posts/a1b2c3d4"));
    }

    #[test]
    fn any_of_several_destinations_is_the_success() {
        let want = FormSuccess::redirects_to(&["/topics/41/workflows", "/topics/41"]);
        assert!(redirect(&want, "/topics/41/workflows"));
        assert!(redirect(&want, "/topics/41"));
        assert!(!redirect(&want, "/topics/42"));
        assert!(!redirect(&want, "/topics/42/workflows"));
    }

    /// A caller's value is literal, whatever it holds.
    #[test]
    fn an_exact_segment_is_never_a_wildcard() {
        for token in ["*", "#"] {
            let exact = FormSuccess::redirects_to_exactly(&["world", "posts", token]);
            assert!(!redirect(&exact, "/world/posts/a1b2c3d4"), "{token}");
            let escaped =
                percent_encoding::utf8_percent_encode(token, percent_encoding::NON_ALPHANUMERIC);
            assert!(
                redirect(&exact, &format!("/world/posts/{escaped}")),
                "{token}"
            );
        }
        let exact = FormSuccess::redirects_to_exactly(&["world", "posts", "a1b2c3d4"]);
        assert!(redirect(&exact, "/world/posts/a1b2c3d4"));
        assert!(!redirect(&exact, "/world/posts/ffffffff"));
    }

    #[test]
    fn a_relative_location_resolves_against_the_request() {
        let want = FormSuccess::redirects_to(&["/workflows/8802"]);
        assert!(redirect(&want, "8802"));
    }
}
