use std::fmt;

use serde::de::DeserializeOwned;

use crate::consistency::Freshness;
use crate::http::{HeaderMap, Method, StatusCode};

/// The call succeeded.
pub const EXIT_OK: i32 = 0;
/// Invalid arguments or flags.
pub const EXIT_USAGE: i32 = 1;
/// Resource not found.
pub const EXIT_NOT_FOUND: i32 = 2;
/// Not authenticated.
pub const EXIT_AUTH: i32 = 3;
/// Access denied, usually a scope the token does not carry.
pub const EXIT_FORBIDDEN: i32 = 4;
/// Rate limited (429).
pub const EXIT_RATE_LIMIT: i32 = 5;
/// Connection, DNS or timeout failure.
pub const EXIT_NETWORK: i32 = 6;
/// The server returned an error.
pub const EXIT_API: i32 = 7;
/// A name matched more than one record.
pub const EXIT_AMBIGUOUS: i32 = 8;
/// The server rejected the contents of the request (422), or the request conflicts with
/// the state the server already holds (409).
pub const EXIT_VALIDATION: i32 = 9;

/// The most of a failure's body an error keeps, mirroring Go's `MaxErrorBodyBytes`. A body
/// past it is kept up to the bound and no further: an error is diagnostic, and a server
/// answering a refusal with a megabyte of anything has said everything useful long before.
pub const MAX_ERROR_BODY_BYTES: usize = 1 << 20;

/// The most of a server's own message an error's hint carries, mirroring Go's
/// `MaxErrorMessageBytes`. A longer one is cut and ends in `...`.
pub const MAX_ERROR_MESSAGE_BYTES: usize = 500;

/// One reason HEY gave for refusing what was sent (422): the field it objected to, when it
/// named one, and what it said. See [`Error::field_errors`].
///
/// HEY answers a 422 with `{"errors": ["Subject can't be blank", ...]}`, the model's own full
/// messages, which name no field apart from the message, so `field` is `None` for those. An
/// entry that is an object, `{"field": "subject", "message": "can't be blank"}` (`attribute`
/// is read as well), carries both.
#[derive(Debug, Clone, PartialEq, Eq)]
#[non_exhaustive]
pub struct FieldError {
    /// The field HEY objected to, when it named one.
    pub field: Option<String>,
    /// What HEY said about it.
    pub message: String,
}

impl fmt::Display for FieldError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match &self.field {
            Some(field) => write!(f, "{field}: {}", self.message),
            None => f.write_str(&self.message),
        }
    }
}

/// Machine-readable error categories, shared with the other HEY SDKs.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
#[non_exhaustive]
pub enum ErrorCode {
    /// The call was asked for wrongly: a bad argument, a URL that will not parse.
    Usage,
    /// There is no such record.
    NotFound,
    /// HEY wants credentials the call did not carry, or refused the ones it did.
    Auth,
    /// The credentials are good but do not reach this far.
    Forbidden,
    /// Too many calls, whether HEY said so with a 429 or the client's own limiter refused it.
    RateLimit,
    /// No answer came at all: a connection, DNS or timeout failure.
    Network,
    /// HEY answered with a failure the other categories do not name.
    Api,
    /// HEY refused the contents of the request.
    Validation,
    /// A name matched more than one record.
    Ambiguous,
    /// The request conflicts with what HEY already holds.
    Conflict,
    /// The scope's circuit breaker is open, so the SDK refused the call itself. See
    /// [`crate::resilience`].
    CircuitOpen,
    /// The scope already has as many calls in flight as its bulkhead allows.
    BulkheadFull,
    // Last, so no variant before it changes its discriminant.
    /// HEY wants the person's password again before this: a 403 whose body is
    /// `{"error": "sudo_required"}`. Enter sudo with `identity().create_sudo_session` and make
    /// the call again. Every other 403 is [`ErrorCode::Forbidden`]; both leave with
    /// [`EXIT_FORBIDDEN`].
    SudoRequired,
    /// A read made under [`FreshnessMode::Require`](crate::FreshnessMode::Require) succeeded,
    /// but its response did not carry `Freshness: fresh`: what it read may predate the
    /// caller's write. [`Error::freshness`] says what the response did carry. Never
    /// retryable; leaves with [`EXIT_API`].
    NotConfirmed,
    /// HEY could not say whether a keyed create happened: a 409 `idempotency_outcome_unknown`
    /// or `idempotency_unreplayable`, or a 410 `idempotency_key_expired`.
    /// [`Error::idempotency_key`] names the key. Never retryable; leaves with [`EXIT_API`].
    OutcomeUnknown,
}

impl ErrorCode {
    /// The category's name as the other HEY SDKs spell it: `not_found`, `rate_limit`.
    pub fn as_str(&self) -> &'static str {
        match self {
            ErrorCode::Usage => "usage",
            ErrorCode::NotFound => "not_found",
            ErrorCode::Auth => "auth_required",
            ErrorCode::Forbidden => "forbidden",
            ErrorCode::SudoRequired => "sudo_required",
            ErrorCode::RateLimit => "rate_limit",
            ErrorCode::Network => "network",
            ErrorCode::Api => "api_error",
            ErrorCode::Validation => "validation",
            ErrorCode::Ambiguous => "ambiguous",
            ErrorCode::Conflict => "conflict",
            ErrorCode::CircuitOpen => "circuit_open",
            ErrorCode::BulkheadFull => "bulkhead_full",
            ErrorCode::NotConfirmed => "not_confirmed",
            ErrorCode::OutcomeUnknown => "outcome_unknown",
        }
    }

    /// The process exit status a command should end with for this category. A conflict
    /// leaves with [`EXIT_VALIDATION`]: both mean the server refused what was asked of it.
    /// A call the SDK refused for itself leaves with [`EXIT_API`], which is where Go's
    /// `ExitCodeFor` sends the codes it does not name.
    pub fn exit_code(&self) -> i32 {
        match self {
            ErrorCode::Usage => EXIT_USAGE,
            ErrorCode::NotFound => EXIT_NOT_FOUND,
            ErrorCode::Auth => EXIT_AUTH,
            ErrorCode::Forbidden | ErrorCode::SudoRequired => EXIT_FORBIDDEN,
            ErrorCode::RateLimit => EXIT_RATE_LIMIT,
            ErrorCode::Network => EXIT_NETWORK,
            ErrorCode::Validation | ErrorCode::Conflict => EXIT_VALIDATION,
            ErrorCode::Ambiguous => EXIT_AMBIGUOUS,
            ErrorCode::Api
            | ErrorCode::CircuitOpen
            | ErrorCode::BulkheadFull
            | ErrorCode::NotConfirmed
            | ErrorCode::OutcomeUnknown => EXIT_API,
        }
    }
}

impl fmt::Display for ErrorCode {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(self.as_str())
    }
}

/// The error every SDK call can answer with.
#[derive(Debug)]
pub struct Error {
    code: ErrorCode,
    message: String,
    hint: Option<String>,
    http_status: Option<u16>,
    retryable: bool,
    request_id: Option<String>,
    source: Option<Box<dyn std::error::Error + Send + Sync>>,
    response_too_large: bool,
    /// What HEY answered the failure with, kept whole so a caller can read the model's own
    /// account of the refusal. See [`Error::body`]. A boxed slice rather than a
    /// [`bytes::Bytes`]: an error is never cloned, so there is nothing for the sharing to
    /// buy, and half the width keeps every `Result` in the crate under clippy's
    /// `result_large_err` bound.
    body: Option<Box<[u8]>>,
    /// A network failure the transport says happened before any of the request was sent (it
    /// never connected), so a create it carried cannot have happened.
    never_sent: bool,
    /// What only a few errors carry, boxed: inline it would widen every `Result` in the
    /// crate past clippy's `result_large_err` bound.
    extras: Option<Box<Extras>>,
}

/// See [`Error::kept_draft_id`], [`Error::freshness`] and [`Error::idempotency_key`].
#[derive(Debug, Default)]
struct Extras {
    /// The draft HEY kept a send as instead of sending it.
    kept_draft_id: Option<std::num::NonZeroI64>,
    freshness: Option<Freshness>,
    idempotency_key: Option<String>,
}

impl Error {
    /// An error of the given category, with nothing but its message so far.
    pub fn new(code: ErrorCode, message: impl Into<String>) -> Error {
        Error {
            code,
            message: message.into(),
            hint: None,
            http_status: None,
            retryable: false,
            request_id: None,
            source: None,
            response_too_large: false,
            body: None,
            never_sent: false,
            extras: None,
        }
    }

    /// The call was asked for wrongly.
    pub fn usage(message: impl Into<String>) -> Error {
        Error::new(ErrorCode::Usage, message)
    }

    /// The call was asked for wrongly, with a word on how to ask instead.
    pub fn usage_with_hint(message: impl Into<String>, hint: impl Into<String>) -> Error {
        Error::usage(message).with_hint(hint)
    }

    /// No `resource` answers to `identifier`. It reads `box not found: 42`.
    pub fn not_found(resource: &str, identifier: impl fmt::Display) -> Error {
        Error::new(
            ErrorCode::NotFound,
            format!("{resource} not found: {identifier}"),
        )
        .with_status(404)
    }

    /// No `resource` answers to `identifier`, with a word on where else to look.
    pub fn not_found_with_hint(
        resource: &str,
        identifier: impl fmt::Display,
        hint: impl Into<String>,
    ) -> Error {
        Error::not_found(resource, identifier).with_hint(hint)
    }

    /// HEY wants credentials the call did not carry, or refused the ones it did.
    pub fn auth(message: impl Into<String>) -> Error {
        Error::new(ErrorCode::Auth, message).with_status(401)
    }

    /// The credentials are good but do not reach this far.
    pub fn forbidden(message: impl Into<String>) -> Error {
        Error::new(ErrorCode::Forbidden, message).with_status(403)
    }

    /// The token does not carry the scope a write needs, which a fresh sign-in would fix.
    pub fn forbidden_scope() -> Error {
        Error::forbidden("Access denied: insufficient scope")
            .with_hint("Re-authenticate with full scope")
    }

    /// The rate-limit error a caller raises for itself, worded the way the other SDKs word
    /// theirs: "Rate limited". A 429 that came back from HEY reads "rate limited - try
    /// again later" instead — see [`Error::from_response`].
    pub fn rate_limit(retry_after: Option<u64>) -> Error {
        Error::new(ErrorCode::RateLimit, "Rate limited")
            .with_hint(retry_hint(retry_after))
            .with_status(429)
            .retryable()
    }

    /// The client's own rate limiter refused a call, so nothing was sent. It shares
    /// [`ErrorCode::RateLimit`] with a 429 from HEY and is told apart by carrying no HTTP
    /// status; Go keeps the two apart with a sentinel instead.
    pub fn rate_limited() -> Error {
        Error::new(ErrorCode::RateLimit, "rate limit exceeded")
    }

    /// The scope's circuit breaker is open, so the SDK refused the call itself.
    pub fn circuit_open() -> Error {
        Error::new(ErrorCode::CircuitOpen, "circuit breaker is open")
    }

    /// The caller dropped the future before it finished — a `tokio::time::timeout` that
    /// expired, a `select!` that took another branch. Nobody is waiting for this error: it
    /// is what the operation hooks are told the call ended as, so the bookkeeping every
    /// layer keeps per operation is closed out rather than left open.
    ///
    /// It is a [`ErrorCode::Network`] because that is what a call that never got an answer
    /// is — and it counts against the scope's circuit breaker like any other, since a call
    /// the caller had to give up waiting for says the same thing about HEY as one that
    /// timed out on its own. It is not retryable: there is nobody left to answer.
    pub fn cancelled() -> Error {
        Error::new(ErrorCode::Network, "operation cancelled")
    }

    /// The scope already has as many calls in flight as its bulkhead allows.
    pub fn bulkhead_full() -> Error {
        Error::new(ErrorCode::BulkheadFull, "bulkhead is full")
    }

    /// No answer came at all. The transport's own account of it is the hint. It is marked
    /// retryable because the request can be sent again, not because it never arrived: a
    /// timeout or a broken body can follow a write HEY has already made, so a resend is only
    /// safe for an operation the model calls idempotent, which is the only kind the client
    /// resends on its own.
    pub fn network(source: impl std::error::Error + Send + Sync + 'static) -> Error {
        Error::new(ErrorCode::Network, "Network error")
            .with_hint(source.to_string())
            .retryable()
            .with_source(source)
    }

    /// HEY answered `status` with a failure no other category names.
    pub fn api(status: u16, message: impl Into<String>) -> Error {
        Error::new(ErrorCode::Api, message).with_status(status)
    }

    /// The request conflicts with what HEY already holds: a time track already running.
    pub fn conflict(message: impl Into<String>) -> Error {
        Error::new(ErrorCode::Conflict, message).with_status(409)
    }

    /// A body the client refused to read, because reading it whole is what the caller
    /// would have gone on to do. It carries no HTTP status of its own: the answer never
    /// arrived in full, so there is nothing to report about it but the refusal.
    pub fn response_too_large(limit: usize, method: &Method, path: &str) -> Error {
        Error {
            response_too_large: true,
            ..Error::api(
                0,
                format!("{method} {path}: response body exceeds {limit} bytes"),
            )
        }
    }

    /// The error a success answer's unread body stands for when the caller goes on to read
    /// it ([`crate::Response::body_error`]): the same category and refusal, with the status
    /// HEY answered, and the read failure itself as the source.
    pub(crate) fn unread_body(status: u16, unread: &std::sync::Arc<Error>) -> Error {
        Error {
            response_too_large: unread.response_too_large,
            hint: unread.hint.clone(),
            request_id: unread.request_id.clone(),
            ..Error::new(unread.code, "the success answer's body could not be read")
                .with_status(status)
                .with_source(std::sync::Arc::clone(unread))
        }
    }

    /// Puts a refusal behind the error a status maps to, so a body too large to read on a
    /// non-2xx answer still reports the status the answer carried.
    pub(crate) fn refusing(mut self, refusal: Error) -> Error {
        self.response_too_large = refusal.response_too_large;
        if self.hint.is_none() {
            self.hint = Some(refusal.to_string());
        }
        self.with_source(refusal)
    }

    /// The messages the model itself produced, joined. With none of them the error still
    /// says something: "validation error".
    pub fn validation(messages: &[String]) -> Error {
        let mut message = messages.join("; ");
        if message.is_empty() {
            message = "validation error".to_string();
        }
        Error::new(ErrorCode::Validation, message).with_status(422)
    }

    /// A name that matched more than one record. Up to five matches are named in the hint;
    /// beyond that the only useful advice is to narrow the search.
    ///
    /// Go renders the matches with `%v`, as `Did you mean: [Alice Bob]`. Here they read as
    /// a list — `Did you mean: Alice, Bob` — which is what a Rust caller printing the hint
    /// would expect.
    pub fn ambiguous(resource: &str, matches: &[String]) -> Error {
        let hint = match matches.len() {
            1..=5 => format!("Did you mean: {}", matches.join(", ")),
            _ => "Be more specific".to_string(),
        };
        Error::new(ErrorCode::Ambiguous, format!("Ambiguous {resource}")).with_hint(hint)
    }

    /// Wraps an error from outside the SDK as an API error that reads the way the original
    /// did, for the callers that have to answer with this type and nothing better fits.
    pub fn from_std(source: impl std::error::Error + Send + Sync + 'static) -> Error {
        Error::new(ErrorCode::Api, source.to_string()).with_source(source)
    }

    /// Maps a non-2xx response onto the SDK's error vocabulary. The hint carries whatever
    /// message the server put in the body, when it sent one, and the body itself is kept on
    /// the error for a caller that needs more of it than a hint — see [`Error::body`].
    pub fn from_response(
        status: StatusCode,
        method: &Method,
        headers: &HeaderMap,
        body: &[u8],
    ) -> Error {
        let error = match status.as_u16() {
            401 => Error::auth("authentication required"),
            403 if asks_for_sudo(body) => {
                Error::new(ErrorCode::SudoRequired, "sudo required").with_status(403)
            }
            403 if method != Method::GET => Error::forbidden_scope(),
            403 => Error::forbidden("access denied"),
            404 => Error::new(ErrorCode::NotFound, "resource not found").with_status(404),
            422 => Error::new(ErrorCode::Validation, "validation error").with_status(422),
            429 => Error::new(ErrorCode::RateLimit, "rate limited - try again later")
                .with_hint(retry_hint(retry_after_seconds(headers)))
                .with_status(429)
                .retryable(),
            code => {
                let error = Error::api(code, format!("API error: {status}"));
                if status.is_server_error() {
                    error.retryable()
                } else {
                    error
                }
            }
        };
        let mut error = match headers
            .get("x-request-id")
            .and_then(|value| value.to_str().ok())
        {
            Some(request_id) => error.with_request_id(request_id),
            None => error,
        };
        // A 422's hint is its field errors joined, so the two never disagree, unless the body
        // says why in an OAuth description, which is read first: HEY's 422s carry none.
        let said = if status == StatusCode::UNPROCESSABLE_ENTITY {
            reasons_text(body)
        } else {
            server_message(body)
        };
        let mut error = match (oauth_refusal(body), error.hint.is_none(), said) {
            // The token endpoint says why in a sentence for a person, and that is what the
            // error reads as, ahead of any advice the status brings — a 429's wait, a 403's
            // re-authentication. Its code stays in the body, for a client to act on.
            (Some(refusal), _, _) => {
                let hint = match error.hint.take() {
                    Some(advice) => format!("{refusal}; {advice}"),
                    None => refusal,
                };
                error.with_hint(hint)
            }
            (None, true, Some(message)) => error.with_hint(message),
            (None, _, _) => error,
        };
        if !body.is_empty() {
            let kept = body.len().min(MAX_ERROR_BODY_BYTES);
            error.body = Some(Box::from(&body[..kept]));
        }
        error
    }

    /// Adds a word on what to do about it, printed after the message.
    #[must_use]
    pub fn with_hint(mut self, hint: impl Into<String>) -> Error {
        self.hint = Some(hint.into());
        self
    }

    /// Records the HTTP status the failure came with.
    #[must_use]
    pub fn with_status(mut self, status: u16) -> Error {
        self.http_status = Some(status);
        self
    }

    /// Records the `X-Request-Id` HEY answered with, which is how support looks a call up.
    #[must_use]
    pub fn with_request_id(mut self, request_id: impl Into<String>) -> Error {
        self.request_id = Some(request_id.into());
        self
    }

    /// Keeps the error underneath this one, for `std::error::Error::source`.
    #[must_use]
    pub fn with_source(mut self, source: impl std::error::Error + Send + Sync + 'static) -> Error {
        self.source = Some(Box::new(source));
        self
    }

    /// The same error, not retryable: a failure after a write's success, which resending would
    /// repeat.
    #[must_use]
    pub(crate) fn not_retryable(mut self) -> Error {
        self.retryable = false;
        self
    }

    /// Marks the call as worth sending again.
    #[must_use]
    pub fn retryable(mut self) -> Error {
        self.retryable = true;
        self
    }

    /// The category the error falls in.
    pub fn code(&self) -> ErrorCode {
        self.code
    }

    /// Whether the error falls in the given category.
    pub fn is_code(&self, code: ErrorCode) -> bool {
        self.code == code
    }

    /// The process exit status a command should end with for this error.
    pub fn exit_code(&self) -> i32 {
        self.code.exit_code()
    }

    /// What went wrong, in a line.
    pub fn message(&self) -> &str {
        &self.message
    }

    /// What to do about it, when there is a word to say: HEY's own message, or when to try
    /// again.
    pub fn hint(&self) -> Option<&str> {
        self.hint.as_deref()
    }

    /// The HTTP status the failure came with, when HEY answered at all.
    pub fn http_status(&self) -> Option<u16> {
        self.http_status
    }

    /// Whether the call is worth sending again: a 429, a 5xx, a network failure.
    pub fn is_retryable(&self) -> bool {
        self.retryable
    }

    /// The `X-Request-Id` HEY answered with, when it did.
    pub fn request_id(&self) -> Option<&str> {
        self.request_id.as_deref()
    }

    /// The draft HEY kept a send as instead of sending it: a new message (`Messages::send`),
    /// a reply (`Entries::reply`) or a draft sent (`Messages::send_draft`) that HEY
    /// answered with a 302 or 303 to that draft's editor, `/messages/{id}/edit`, or to its
    /// thread with the draft expanded, `/topics/{id}?expanded_draft={id}` (the account at its
    /// sending limit, nobody it could deliver to, a delivery it could not queue). It names the
    /// draft to send later, where sending the message again would make a second draft. `None`
    /// for any other error, a send's redirect to anywhere else included. A reply's draft on a
    /// collection's comment thread is at `/collections/{id}?expanded_draft={id}` instead.
    pub fn kept_draft_id(&self) -> Option<i64> {
        self.extras
            .as_ref()?
            .kept_draft_id
            .map(std::num::NonZeroI64::get)
    }

    /// Records the draft a send's redirect named as the one HEY kept it as.
    #[must_use]
    pub(crate) fn with_kept_draft_id(
        mut self,
        kept_draft_id: Option<std::num::NonZeroI64>,
    ) -> Error {
        if kept_draft_id.is_some() || self.extras.is_some() {
            self.extras_mut().kept_draft_id = kept_draft_id;
        }
        self
    }

    /// The answer was longer than the client will hold in memory, whether that refusal is
    /// the error itself or sits behind the status the answer carried.
    pub fn is_response_too_large(&self) -> bool {
        self.response_too_large
    }

    /// What HEY answered the failure with, up to [`MAX_ERROR_BODY_BYTES`]. Several
    /// endpoints describe a refusal in the body rather than in the status alone — the
    /// contacts a clashing write collided with, the fields a 422 objected to — and this is
    /// where that account is kept. It is `None` when the answer carried no body, when the
    /// SDK raised the error itself, and when the body was too long to read.
    pub fn body(&self) -> Option<&[u8]> {
        self.body.as_deref()
    }

    /// The failure body read as `T`, or `None` when there is no body or it does not read as
    /// one.
    ///
    /// ```no_run
    /// # use hey_sdk::Error;
    /// # use serde::Deserialize;
    /// #[derive(Deserialize)]
    /// struct Refusal {
    ///     errors: Vec<String>,
    /// }
    ///
    /// # fn report(error: &Error) {
    /// if let Some(refusal) = error.body_json::<Refusal>() {
    ///     println!("{}", refusal.errors.join("; "));
    /// }
    /// # }
    /// ```
    pub fn body_json<T: DeserializeOwned>(&self) -> Option<T> {
        serde_json::from_slice(self.body()?).ok()
    }

    /// Each reason HEY gave for a 422, in the order it gave them: the entries of the body's
    /// `errors` list, or its single `error` or `message` when the list is absent or gives no
    /// usable reason (so `{"errors":[],"message":"Invalid"}` gives one). The hint joins
    /// the same reasons for display. Empty for any other error, and for a 422 whose body is
    /// missing or names no reason.
    ///
    /// ```no_run
    /// # fn report(error: &hey_sdk::Error) {
    /// for reason in error.field_errors() {
    ///     match &reason.field {
    ///         Some(field) => println!("{field}: {}", reason.message),
    ///         None => println!("{}", reason.message),
    ///     }
    /// }
    /// # }
    /// ```
    pub fn field_errors(&self) -> Vec<FieldError> {
        match (self.code, self.http_status) {
            (ErrorCode::Validation, Some(422)) => self.body().map(reasons).unwrap_or_default(),
            _ => Vec::new(),
        }
    }

    /// The same error with HEY's own words as its message, keeping everything else HEY
    /// answered: a service restating a refusal in the model's words loses none of it. The
    /// hint goes, since what it said is the message now.
    pub(crate) fn reworded(mut self, message: impl Into<String>) -> Error {
        self.message = message.into();
        self.hint = None;
        self
    }
}

impl fmt::Display for Error {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match &self.hint {
            Some(hint) => write!(f, "{}: {hint}", self.message),
            None => f.write_str(&self.message),
        }
    }
}

impl std::error::Error for Error {
    fn source(&self) -> Option<&(dyn std::error::Error + 'static)> {
        self.source
            .as_deref()
            .map(|source| source as &(dyn std::error::Error + 'static))
    }
}

impl From<serde_json::Error> for Error {
    fn from(error: serde_json::Error) -> Error {
        Error::api(0, "unexpected JSON")
            .with_hint(error.to_string())
            .with_source(error)
    }
}

impl Error {
    /// An answer that would not decode, with what is known about the answer kept: an
    /// operation that got a 200 it cannot read is a different problem from one that got
    /// nothing, and the request id is what HEY needs to find it.
    pub(crate) fn decoding(
        status: u16,
        request_id: Option<&str>,
        error: serde_json::Error,
    ) -> Error {
        let error = Error::new(ErrorCode::Api, "unexpected JSON in the response")
            .with_status(status)
            .with_hint(error.to_string())
            .with_source(error);
        match request_id {
            Some(request_id) => error.with_request_id(request_id),
            None => error,
        }
    }

    /// A read under [`FreshnessMode::Require`](crate::FreshnessMode::Require) whose `status`
    /// success carried `freshness` rather than `fresh`.
    pub(crate) fn not_confirmed(freshness: Freshness, status: u16) -> Error {
        let mut error = Error::new(
            ErrorCode::NotConfirmed,
            format!("the read was not confirmed fresh (Freshness: {freshness})"),
        )
        .with_status(status)
        .with_hint("it may not reflect your latest write; keep the pending state");
        error.extras_mut().freshness = Some(freshness);
        error
    }

    /// A keyed create HEY could not say happened or not, answered `status`.
    pub(crate) fn outcome_unknown(key: &str, status: u16, request_id: Option<&str>) -> Error {
        let error = Error::new(
            ErrorCode::OutcomeUnknown,
            "the create may or may not have happened",
        )
        .with_status(status)
        .with_hint(format!(
            "look for it before creating again; it was sent with Idempotency-Key {key}"
        ))
        .with_idempotency_key(key);
        match request_id {
            Some(request_id) => error.with_request_id(request_id),
            None => error,
        }
    }

    /// The same error, carrying the `Idempotency-Key` the keyed create it failed was sent with.
    #[must_use]
    pub(crate) fn with_idempotency_key(mut self, key: &str) -> Error {
        self.extras_mut().idempotency_key = Some(key.to_string());
        self
    }

    /// A convenience's own wording of `from`, a keyed create's refusal, still naming the key
    /// the create was sent with.
    #[must_use]
    pub(crate) fn keeping_key_of(self, from: &Error) -> Error {
        match from.idempotency_key() {
            Some(key) => self.with_idempotency_key(key),
            None => self,
        }
    }

    fn extras_mut(&mut self) -> &mut Extras {
        self.extras.get_or_insert_with(Box::default)
    }

    /// What the response's `Freshness` said, on a [`ErrorCode::NotConfirmed`] error.
    pub fn freshness(&self) -> Option<Freshness> {
        self.extras.as_ref()?.freshness
    }

    /// The `Idempotency-Key` a keyed create was sent with, on any error that create failed
    /// with: an [`ErrorCode::OutcomeUnknown`], and every other error too (a network error, a
    /// 5xx, retries spent, the operation timeout once the request may have gone out, an
    /// answer that would not decode). Look for the record, or send again under the same key through
    /// [`Client::with_idempotency_key`](crate::Client::with_idempotency_key).
    pub fn idempotency_key(&self) -> Option<&str> {
        self.extras.as_ref()?.idempotency_key.as_deref()
    }

    /// The same network error, marked as failing before any of the request went out: the
    /// transport never connected. The transport the SDK ships marks its connect failures so;
    /// an [`HttpClient`](crate::HttpClient) of the application's own marks its own, and a
    /// create that failed so sends no idempotency probe (docs/write-consistency.md "Probe on
    /// ambiguity"), since it cannot have happened.
    #[must_use]
    pub fn never_sent(mut self) -> Error {
        self.never_sent = true;
        self
    }

    /// Whether the transport said the request never went out ([`Error::never_sent`]).
    pub fn is_never_sent(&self) -> bool {
        self.never_sent
    }

    /// Names the operation an error belongs to, in front of its message.
    pub(crate) fn about(mut self, operation: &str) -> Error {
        self.message = format!("{operation}: {}", self.message);
        self
    }

    /// The operation ran past [`crate::ClientBuilder::operation_timeout`] and was dropped
    /// where it stood. Retryable: nothing says the next call would take as long. A keyed
    /// create that may already have gone out is the exception: its timeout is not
    /// retryable and carries the key ([`Error::idempotency_key`]), since a blind resend
    /// duplicates on a server that does not honour keys.
    pub fn timed_out(limit: std::time::Duration) -> Error {
        Error::new(
            ErrorCode::Network,
            format!("operation timed out after {limit:?}"),
        )
        .retryable()
    }

    /// A walk reached the client's page limit with pages still to read. What was read
    /// stands with the caller; this says it was not all of it. Raise
    /// [`crate::ClientBuilder::max_pages`], or read with a limit.
    pub fn pagination_capped(max_pages: usize) -> Error {
        Error::usage(format!(
            "pagination stopped at the page limit of {max_pages} with more pages to read"
        ))
        .with_hint("raise max_pages on the client, or read with a limit")
    }
}

impl From<url::ParseError> for Error {
    fn from(error: url::ParseError) -> Error {
        Error::usage(format!("invalid URL: {error}")).with_source(error)
    }
}

fn retry_hint(retry_after: Option<u64>) -> String {
    match retry_after {
        Some(seconds) if seconds > 0 => format!("Try again in {seconds} seconds"),
        _ => "Try again later".to_string(),
    }
}

/// Where a `Retry-After` reading saturates: a count too long to hold is still a long wait,
/// and reading it as no value would resend at once.
const MAX_RETRY_AFTER_SECONDS: u64 = i32::MAX as u64;

/// The wait `Retry-After` asks for, in seconds. The header carries either a count of
/// seconds, digits only, or the HTTP-date the wait is over, and a date already past asks for
/// no wait at all. Either saturates at `MAX_RETRY_AFTER_SECONDS`.
pub(crate) fn retry_after_seconds(headers: &HeaderMap) -> Option<u64> {
    let asked = headers.get("retry-after")?.to_str().ok()?.trim();
    if !asked.is_empty() && asked.bytes().all(|byte| byte.is_ascii_digit()) {
        Some(
            asked
                .parse::<u64>()
                .map_or(MAX_RETRY_AFTER_SECONDS, |seconds| {
                    seconds.min(MAX_RETRY_AFTER_SECONDS)
                }),
        )
    } else {
        let until = jiff::fmt::rfc2822::parse(asked).ok()?.timestamp();
        seconds_until(until, jiff::Timestamp::now())
            .map(|seconds| seconds.min(MAX_RETRY_AFTER_SECONDS))
    }
}

/// The whole seconds from `now` until `until`, counting a started second as one: the date
/// names the moment the wait is over, so rounding down would resend before it.
fn seconds_until(until: jiff::Timestamp, now: jiff::Timestamp) -> Option<u64> {
    let left = until.duration_since(now);
    let whole = left.as_secs();
    let started = left > jiff::SignedDuration::from_secs(whole);
    u64::try_from(if started { whole + 1 } else { whole }).ok()
}

/// Whether a 403's body is HEY's `{"error": "sudo_required"}`: the session is out of sudo,
/// rather than the person not being allowed. Only a JSON object's `error` member names it.
fn asks_for_sudo(body: &[u8]) -> bool {
    serde_json::from_slice::<serde_json::Value>(body)
        .ok()
        .and_then(|value| {
            value
                .get("error")
                .and_then(serde_json::Value::as_str)
                .map(|error| error == "sudo_required")
        })
        .unwrap_or(false)
}

/// What a refusal in RFC 6749's shape (§5.2), as HEY's token endpoint sends it, says: its
/// `error_description`, with the `error` code after it when there is one. A body with no
/// description, or an empty one, is not read this way, and reads as HEY's other refusals do.
fn oauth_refusal(body: &[u8]) -> Option<String> {
    let value: serde_json::Value = serde_json::from_slice(body).ok()?;
    let description = value
        .get("error_description")?
        .as_str()
        .filter(|description| !description.trim().is_empty())?;
    let said = match value.get("error").and_then(serde_json::Value::as_str) {
        Some(code) if !code.trim().is_empty() => format!("{description} ({code})"),
        _ => description.to_string(),
    };
    Some(truncate(&said, MAX_ERROR_MESSAGE_BYTES))
}

/// The message a JSON failure body carries: `message`, then `error`, then the `errors` list
/// joined, as the Kotlin and Swift SDKs read it.
fn server_message(body: &[u8]) -> Option<String> {
    let value: serde_json::Value = serde_json::from_slice(body).ok()?;
    let single = ["message", "error"]
        .iter()
        .filter_map(|key| value.get(key)?.as_str())
        .find(|message| !message.trim().is_empty())
        .map(ToString::to_string);
    let message = single.or_else(|| {
        let listed = listed_reasons(&value);
        (!listed.is_empty()).then(|| {
            listed
                .iter()
                .map(ToString::to_string)
                .collect::<Vec<_>>()
                .join("; ")
        })
    })?;
    Some(truncate(&message, MAX_ERROR_MESSAGE_BYTES))
}

/// A 422's reasons joined for its hint, as [`Error::field_errors`] reads them.
fn reasons_text(body: &[u8]) -> Option<String> {
    let reasons = reasons(body);
    (!reasons.is_empty()).then(|| {
        let joined = reasons
            .iter()
            .map(ToString::to_string)
            .collect::<Vec<_>>()
            .join("; ");
        truncate(&joined, MAX_ERROR_MESSAGE_BYTES)
    })
}

/// The reasons a 422's body gives: the `errors` list, or the single `error` or `message`.
fn reasons(body: &[u8]) -> Vec<FieldError> {
    let Ok(value) = serde_json::from_slice::<serde_json::Value>(body) else {
        return Vec::new();
    };
    let listed = listed_reasons(&value);
    if !listed.is_empty() {
        return listed;
    }
    ["error", "message"]
        .iter()
        .filter_map(|key| value.get(key)?.as_str())
        .find(|message| !message.trim().is_empty())
        .map(|message| {
            vec![FieldError {
                field: None,
                message: message.to_string(),
            }]
        })
        .unwrap_or_default()
}

/// The entries of a body's `errors` list: a message, or an object naming the field and the
/// message. An entry that is neither is skipped, so one malformed entry costs the caller none
/// of the rest. Errors given as a map of field to its messages, as Rails renders a record's,
/// are read field by field in name order; any other `errors` member has no entries.
fn reasons_by_field(by_field: &serde_json::Map<String, serde_json::Value>) -> Vec<FieldError> {
    let Some(messages) = by_field
        .iter()
        .map(|(field, messages)| {
            let messages = messages.as_array()?;
            messages
                .iter()
                .map(|message| Some((field.clone(), message.as_str()?.to_string())))
                .collect::<Option<Vec<_>>>()
        })
        .collect::<Option<Vec<_>>>()
    else {
        return Vec::new();
    };
    let mut reasons: Vec<(String, String)> = messages.into_iter().flatten().collect();
    reasons.sort_by(|a, b| a.0.cmp(&b.0));
    reasons
        .into_iter()
        .filter(|(_, message)| !message.trim().is_empty())
        .map(|(field, message)| FieldError {
            field: Some(field),
            message,
        })
        .collect()
}

fn listed_reasons(value: &serde_json::Value) -> Vec<FieldError> {
    if let Some(by_field) = value.get("errors").and_then(serde_json::Value::as_object) {
        return reasons_by_field(by_field);
    }
    let Some(entries) = value.get("errors").and_then(serde_json::Value::as_array) else {
        return Vec::new();
    };
    entries
        .iter()
        .filter_map(|entry| match entry {
            serde_json::Value::String(message) => Some(FieldError {
                field: None,
                message: message.clone(),
            }),
            serde_json::Value::Object(object) => {
                let message = object.get("message")?.as_str()?;
                let field = ["field", "attribute"]
                    .iter()
                    .filter_map(|key| object.get(*key)?.as_str())
                    .find(|field| !field.is_empty());
                Some(FieldError {
                    field: field.map(ToString::to_string),
                    message: message.to_string(),
                })
            }
            _ => None,
        })
        .filter(|reason| !reason.message.trim().is_empty())
        .collect()
}

/// Cuts a message to `limit` characters, saying so with a trailing `...`, the way Go's
/// `truncateString` does.
pub(crate) fn truncate(message: &str, limit: usize) -> String {
    if message.chars().count() <= limit {
        message.to_string()
    } else {
        let kept: String = message.chars().take(limit - 3).collect();
        format!("{kept}...")
    }
}

#[cfg(test)]
mod tests {
    use super::{MAX_RETRY_AFTER_SECONDS, retry_after_seconds, seconds_until};
    use crate::http::{HeaderMap, HeaderValue};
    use jiff::{SignedDuration, Timestamp};

    fn asked(value: &str) -> Option<u64> {
        let mut headers = HeaderMap::new();
        headers.insert("retry-after", HeaderValue::from_str(value).unwrap());
        retry_after_seconds(&headers)
    }

    #[test]
    fn a_retry_after_count_is_digits_and_saturates() {
        assert_eq!(asked("60"), Some(60));
        assert_eq!(asked(" 61 "), Some(61));
        assert_eq!(asked("+5"), None);
        assert_eq!(asked("-5"), None);
        assert_eq!(asked("99999999999"), Some(MAX_RETRY_AFTER_SECONDS));
        assert_eq!(
            asked("99999999999999999999999999"),
            Some(MAX_RETRY_AFTER_SECONDS)
        );
        assert_eq!(
            asked("Thu, 31 Dec 9998 23:59:59 GMT"),
            Some(MAX_RETRY_AFTER_SECONDS)
        );
    }

    fn at(millis: i64) -> Timestamp {
        Timestamp::from_millisecond(1_700_000_000_000 + millis).unwrap()
    }

    #[test]
    fn a_started_second_counts_as_a_whole_one() {
        assert_eq!(seconds_until(at(2_000), at(0)), Some(2));
        assert_eq!(seconds_until(at(2_000), at(50)), Some(2));
        assert_eq!(seconds_until(at(2_000), at(1_050)), Some(1));
        assert_eq!(seconds_until(at(2_000), at(1_999)), Some(1));
        assert_eq!(
            seconds_until(at(2_000), at(0) - SignedDuration::from_nanos(1)),
            Some(3)
        );
        assert_eq!(
            seconds_until(at(2_000), at(2_000) - SignedDuration::from_nanos(1)),
            Some(1)
        );
    }

    #[test]
    fn a_date_already_past_asks_for_no_wait() {
        assert_eq!(seconds_until(at(0), at(0)), Some(0));
        assert_eq!(seconds_until(at(0), at(500)), Some(0));
        assert_eq!(seconds_until(at(0), at(1_500)), None);
        assert_eq!(
            seconds_until(at(0) - SignedDuration::from_hours(1), at(0)),
            None
        );
    }
}
