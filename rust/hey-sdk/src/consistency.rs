//! docs/write-consistency.md "Read-your-writes tokens" and "Idempotency keys": the
//! per-client state a write leaves for the calls after it.
//!
//! A write's response may carry `Fresh-After: <token>`; the client keeps it in its jar for
//! 15 s and sends the live tokens on every read it makes, so the server can answer the
//! read from a replica that has applied the write (or say it could not, with
//! `Freshness`). Against a server that sends no tokens nothing here changes a request.
//!
//! A create (a POST the model does not mark idempotent) carries an `Idempotency-Key`, and is
//! retried only while the client's API origin has said it honours keys. Against a server
//! that ignores the header, the header goes out, and a client that has seen no 2xx yet sends
//! one `GetIdentity` after a create's lost response to find out. An open-world operation
//! (mail sent, an invitation answered) carries a key but is never resent.

use std::collections::VecDeque;
use std::fmt::{self, Write as _};
use std::sync::atomic::{AtomicU8, Ordering};
use std::sync::{Arc, Mutex, PoisonError};
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

use crate::error::Error;
use crate::http::{HeaderMap, HeaderValue, StatusCode};

/// How long a captured token stays live in the jar (`FRESH_AFTER_TTL`).
pub const FRESH_AFTER_TTL: Duration = Duration::from_secs(15);
/// The jar's capacity, and the most tokens a read's `Fresh-After` carries
/// (`FRESH_AFTER_MAX_TOKENS`).
pub const FRESH_AFTER_MAX_TOKENS: usize = 4;
/// The longest token the SDK captures or absorbs, in characters
/// (`FRESH_AFTER_MAX_TOKEN_LENGTH`).
pub const FRESH_AFTER_MAX_TOKEN_LENGTH: usize = 512;
/// The longest request `Fresh-After` the SDK sends, in bytes; the oldest tokens are left
/// off until it fits (`FRESH_AFTER_MAX_HEADER_BYTES`).
pub const FRESH_AFTER_MAX_HEADER_BYTES: usize = 2048;

pub(crate) const FRESH_AFTER: &str = "fresh-after";
pub(crate) const FRESHNESS: &str = "freshness";
pub(crate) const IDEMPOTENCY_KEY: &str = "idempotency-key";
pub(crate) const IDEMPOTENCY_KEY_HONORED: &str = "idempotency-key-honored";

/// A call's freshness mode (docs/write-consistency.md "Freshness mode"), set with
/// [`RequestOptions::freshness`](crate::RequestOptions::freshness).
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Hash)]
#[non_exhaustive]
pub enum FreshnessMode {
    /// The default: the jar's live tokens are attached to every read, and the response's
    /// `Freshness` changes nothing about the call.
    #[default]
    Automatic,
    /// Tokens are attached, and a GET or HEAD whose response maps to success (a 2xx, or a
    /// 304 the cache resolved) fails with
    /// [`ErrorCode::NotConfirmed`](crate::ErrorCode::NotConfirmed) unless that response
    /// carries `Freshness: fresh`. Never resent. For a walk, every page must be fresh. A
    /// response that maps to an error surfaces that error. Ignored on any other method.
    /// Against a server that sends no tokens it always fails: it is opt-in for that reason.
    Require,
    /// No tokens are attached; tokens a response carries are still captured. For a
    /// background poller that does not need its reads confirmed.
    Omit,
}

/// What a response's `Freshness` said about the tokens its request carried: what a
/// [`ErrorCode::NotConfirmed`](crate::ErrorCode::NotConfirmed) error reports.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
#[non_exhaustive]
pub enum Freshness {
    /// What the server read reflects every write the tokens it could read name.
    Fresh,
    /// It does not.
    Stale,
    /// The server could read none of the tokens (expired, unreadable, another app's).
    Invalid,
    /// No answer: no `Freshness` header, a value the SDK does not know, or a server from
    /// before tokens existed.
    Unknown,
}

impl Freshness {
    /// The value as the wire and every SDK spell it: `fresh`, `stale`, `invalid`,
    /// `unknown`.
    pub fn as_str(&self) -> &'static str {
        match self {
            Freshness::Fresh => "fresh",
            Freshness::Stale => "stale",
            Freshness::Invalid => "invalid",
            Freshness::Unknown => "unknown",
        }
    }

    /// A response's `Freshness`, compared case-sensitively; anything but exactly one of
    /// the three known values is unknown.
    pub(crate) fn of(headers: &HeaderMap) -> Freshness {
        let mut values = headers.get_all(FRESHNESS).iter();
        match (values.next(), values.next()) {
            (Some(value), None) => match value.as_bytes() {
                b"fresh" => Freshness::Fresh,
                b"stale" => Freshness::Stale,
                b"invalid" => Freshness::Invalid,
                _ => Freshness::Unknown,
            },
            _ => Freshness::Unknown,
        }
    }
}

impl fmt::Display for Freshness {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(self.as_str())
    }
}

/// The clock the jar ages its entries by: monotonic, and replaceable in this crate's own
/// tests.
pub(crate) type Clock = Arc<dyn Fn() -> Instant + Send + Sync>;

/// One client's read-your-writes tokens (docs/write-consistency.md "The jar"), shared by
/// every client derived from it ([`Client::with_request_options`](crate::Client::with_request_options),
/// [`Client::for_account`](crate::Client::for_account),
/// [`Client::with_idempotency_key`](crate::Client::with_idempotency_key)). Reach it with
/// [`Client::fresh_after`](crate::Client::fresh_after), to carry a token to or from
/// traffic the SDK does not send.
///
/// It holds at most [`FRESH_AFTER_MAX_TOKENS`] tokens, each live for [`FRESH_AFTER_TTL`]
/// after it arrived, in memory only. It is safe to use from concurrent calls.
pub struct FreshAfterJar {
    state: Mutex<JarState>,
    clock: Clock,
}

#[derive(Default)]
struct JarState {
    /// Held entries, lowest `index` first: the order they arrived in.
    entries: VecDeque<Entry>,
    /// How many tokens the jar has ever received: the next entry's `index`.
    received: u64,
}

struct Entry {
    token: String,
    received_at: Instant,
    index: u64,
}

/// What a read carried: the request's `Fresh-After` and the entries it named.
pub(crate) struct Attached {
    pub(crate) header: HeaderValue,
    pub(crate) indices: Vec<u64>,
}

impl FreshAfterJar {
    pub(crate) fn new() -> FreshAfterJar {
        FreshAfterJar::with_clock(Arc::new(Instant::now))
    }

    pub(crate) fn with_clock(clock: Clock) -> FreshAfterJar {
        FreshAfterJar {
            state: Mutex::new(JarState::default()),
            clock,
        }
    }

    fn state(&self) -> std::sync::MutexGuard<'_, JarState> {
        // Nothing under the lock can panic halfway through a change that matters: a
        // poisoned jar is still a jar.
        self.state.lock().unwrap_or_else(PoisonError::into_inner)
    }

    /// The live tokens, oldest first.
    pub fn tokens(&self) -> Vec<String> {
        let now = (self.clock)();
        let mut state = self.state();
        state.expire(now);
        state
            .entries
            .iter()
            .map(|entry| entry.token.clone())
            .collect()
    }

    /// Adds a token received elsewhere (an app's own networking, a `WebView`, another
    /// process) as if it arrived now. It supersedes nothing, since nothing says what it
    /// covers. A value outside the token grammar (1 to 512 characters of
    /// `[A-Za-z0-9._-]`) is refused with `usage`.
    pub fn absorb(&self, token: impl AsRef<str>) -> Result<(), Error> {
        let token = token.as_ref();
        if !is_token(token.as_bytes()) {
            return Err(Error::usage(
                "a Fresh-After token is 1 to 512 characters of A-Z, a-z, 0-9, '.', '_' and '-'",
            ));
        }
        let now = (self.clock)();
        let mut state = self.state();
        state.expire(now);
        state.add(token.to_string(), now);
        Ok(())
    }

    /// Drops every entry.
    pub fn clear(&self) {
        self.state().entries.clear();
    }

    /// How many tokens the jar has received: what a request remembers from when it was
    /// built, for the supersession rule.
    pub(crate) fn received(&self) -> u64 {
        self.state().received
    }

    /// The request `Fresh-After` for the live entries, oldest first, joined by `", "`, the
    /// oldest left off until it fits in [`FRESH_AFTER_MAX_HEADER_BYTES`]; `None` when no
    /// entry is live.
    pub(crate) fn attach(&self) -> Option<Attached> {
        let now = (self.clock)();
        let mut state = self.state();
        state.expire(now);
        let mut kept: Vec<&Entry> = Vec::new();
        let mut length = 0;
        for entry in state.entries.iter().rev() {
            let added = entry.token.len() + if kept.is_empty() { 0 } else { 2 };
            if length + added > FRESH_AFTER_MAX_HEADER_BYTES {
                break;
            }
            length += added;
            kept.push(entry);
        }
        kept.reverse();
        let joined = kept
            .iter()
            .map(|entry| entry.token.as_str())
            .collect::<Vec<_>>()
            .join(", ");
        let header = HeaderValue::from_str(&joined).ok()?;
        (!kept.is_empty()).then(|| Attached {
            header,
            indices: kept.iter().map(|entry| entry.index).collect(),
        })
    }

    /// "Capture": `token` answered a request built when the jar had received
    /// `started_with` tokens.
    pub(crate) fn capture(&self, token: &str, started_with: u64) {
        let now = (self.clock)();
        let mut state = self.state();
        state.expire(now);
        state
            .entries
            .retain(|entry| entry.index >= started_with && entry.token != token);
        state.add(token.to_string(), now);
    }

    /// A response to a request built when the jar had received `started_with` tokens and
    /// carrying the entries `carried`: an `invalid` answer drops those, and the token it
    /// earned, if any, is captured.
    pub(crate) fn record(&self, started_with: u64, carried: &[u64], headers: &HeaderMap) {
        if !carried.is_empty() && Freshness::of(headers) == Freshness::Invalid {
            self.drop_carried(carried);
        }
        if let Some(token) = response_token(headers) {
            self.capture(token, started_with);
        }
    }

    /// The request headers a read carries ("Attach"): `Fresh-After` and
    /// `Cache-Control: no-cache` when a token is live, set only where the request has no
    /// `Cache-Control` of its own. Answers the entries carried.
    pub(crate) fn attach_to(&self, headers: &mut HeaderMap) -> Vec<u64> {
        match self.attach() {
            Some(attached) => {
                headers.insert(FRESH_AFTER, attached.header);
                headers
                    .entry(crate::http::header::CACHE_CONTROL)
                    .or_insert(HeaderValue::from_static("no-cache"));
                attached.indices
            }
            None => Vec::new(),
        }
    }

    /// `Freshness: invalid`: the server could use none of the tokens the request carried.
    pub(crate) fn drop_carried(&self, indices: &[u64]) {
        self.state()
            .entries
            .retain(|entry| !indices.contains(&entry.index));
    }
}

impl JarState {
    fn expire(&mut self, now: Instant) {
        self.entries
            .retain(|entry| now.saturating_duration_since(entry.received_at) < FRESH_AFTER_TTL);
    }

    fn add(&mut self, token: String, now: Instant) {
        self.entries.retain(|entry| entry.token != token);
        self.entries.push_back(Entry {
            token,
            received_at: now,
            index: self.received,
        });
        self.received += 1;
        while self.entries.len() > FRESH_AFTER_MAX_TOKENS {
            self.entries.pop_front();
        }
    }
}

/// Names how many tokens it holds, never the tokens.
impl fmt::Debug for FreshAfterJar {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.debug_struct("FreshAfterJar")
            .field("entries", &self.state().entries.len())
            .finish_non_exhaustive()
    }
}

/// The token grammar: 1 to [`FRESH_AFTER_MAX_TOKEN_LENGTH`] characters of
/// `[A-Za-z0-9._-]`.
fn is_token(value: &[u8]) -> bool {
    !value.is_empty()
        && value.len() <= FRESH_AFTER_MAX_TOKEN_LENGTH
        && value
            .iter()
            .all(|byte| byte.is_ascii_alphanumeric() || matches!(byte, b'.' | b'_' | b'-'))
}

/// A response's `Fresh-After`, when it is exactly one value in the token grammar; anything
/// else (a list, a parameter, an empty or over-long value, two lines) is ignored.
pub(crate) fn response_token(headers: &HeaderMap) -> Option<&str> {
    let mut values = headers.get_all(FRESH_AFTER).iter();
    match (values.next(), values.next()) {
        (Some(value), None) if is_token(value.as_bytes()) => value.to_str().ok(),
        _ => None,
    }
}

/// What a client knows about its API origin's handling of `Idempotency-Key`
/// (docs/write-consistency.md "Support, per origin"): unknown until a response says, for the
/// client's lifetime, shared by every client derived from it, never persisted.
#[derive(Default)]
pub(crate) struct IdempotencySupport(AtomicU8);

const SUPPORT_UNKNOWN: u8 = 0;
const SUPPORT_HONOURED: u8 = 1;
const SUPPORT_NOT_HONOURED: u8 = 2;

impl IdempotencySupport {
    pub(crate) fn honoured(&self) -> bool {
        self.0.load(Ordering::SeqCst) == SUPPORT_HONOURED
    }

    pub(crate) fn unknown(&self) -> bool {
        self.0.load(Ordering::SeqCst) == SUPPORT_UNKNOWN
    }

    /// Reads one API-origin response: `Idempotency-Key-Honored: ?1`, at any status, makes the
    /// origin honoured; a 2xx without it makes it not honoured. Nothing else changes it. It
    /// reads the wire response, never a cache's answer.
    pub(crate) fn observe(&self, status: StatusCode, headers: &HeaderMap) {
        if advertises_keys(headers) {
            self.0.store(SUPPORT_HONOURED, Ordering::SeqCst);
        } else if status.is_success() {
            self.0.store(SUPPORT_NOT_HONOURED, Ordering::SeqCst);
        }
    }
}

/// Whether a response carries `Idempotency-Key-Honored: ?1`, the structured-field true,
/// exactly once.
pub(crate) fn advertises_keys(headers: &HeaderMap) -> bool {
    let mut values = headers.get_all(IDEMPOTENCY_KEY_HONORED).iter();
    match (values.next(), values.next()) {
        (Some(value), None) => value.as_bytes().trim_ascii() == b"?1",
        _ => false,
    }
}

/// Refusal codes a server that honours keys answers with ("Refusals"), read from
/// the error body's top-level `code`.
pub(crate) const REFUSAL_IN_PROGRESS: &str = "idempotency_in_progress";
pub(crate) const REFUSAL_OUTCOME_UNKNOWN: &str = "idempotency_outcome_unknown";
pub(crate) const REFUSAL_UNREPLAYABLE: &str = "idempotency_unreplayable";
pub(crate) const REFUSAL_KEY_EXPIRED: &str = "idempotency_key_expired";
pub(crate) const REFUSAL_UNSUPPORTED: &str = "idempotency_unsupported";

/// The top-level `code` string of an error body, when it has one.
pub(crate) fn error_body_code(body: &[u8]) -> Option<String> {
    serde_json::from_slice::<serde_json::Value>(body)
        .ok()?
        .get("code")?
        .as_str()
        .map(str::to_string)
}

/// Whether a keyed create's refusal says the create may or may not have happened: a 409
/// `idempotency_outcome_unknown` or `idempotency_unreplayable`, or a 410
/// `idempotency_key_expired`.
pub(crate) fn refuses_outcome_unknown(status: u16, code: Option<&str>) -> bool {
    matches!(
        (status, code),
        (409, Some(REFUSAL_OUTCOME_UNKNOWN | REFUSAL_UNREPLAYABLE))
            | (410, Some(REFUSAL_KEY_EXPIRED))
    )
}

/// The longest caller key a header carries: 255 characters between a pair of quotes.
pub(crate) const MAX_IDEMPOTENCY_KEY_LENGTH: usize = 257;

/// Whether a header can carry a caller's `Idempotency-Key` as a key ("The key."):
/// 1 to 257 characters, all from `0x20`–`0x7E`. Bare or quoted, it is sent as given; the
/// SDK neither quotes nor unquotes it.
pub(crate) fn is_idempotency_key(value: &[u8]) -> bool {
    (1..=MAX_IDEMPOTENCY_KEY_LENGTH).contains(&value.len())
        && value.iter().all(|byte| (0x20..=0x7E).contains(byte))
}

/// A new key, minted now: see [`mint_idempotency_key_at`].
pub(crate) fn mint_idempotency_key() -> HeaderValue {
    let now = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap_or_default();
    mint_idempotency_key_at(now, rand::random())
}

/// A lowercase version 7 UUID (RFC 9562) as a structured-field string, the UUID between
/// double quotes: the first 48 bits are `since_epoch` in Unix milliseconds, then the version,
/// 12 random bits, the variant and 62 more random bits, all taken from `random`.
pub(crate) fn mint_idempotency_key_at(since_epoch: Duration, random: [u8; 10]) -> HeaderValue {
    let mut bytes = [0u8; 16];
    let millis = u64::try_from(since_epoch.as_millis()).unwrap_or(u64::MAX);
    bytes[..6].copy_from_slice(&millis.to_be_bytes()[2..]);
    bytes[6..].copy_from_slice(&random);
    bytes[6] = (bytes[6] & 0x0F) | 0x70;
    bytes[8] = (bytes[8] & 0x3F) | 0x80;
    let hex = bytes
        .iter()
        .fold(String::with_capacity(32), |mut hex, byte| {
            let _ = write!(hex, "{byte:02x}");
            hex
        });
    let key = format!(
        "\"{}-{}-{}-{}-{}\"",
        &hex[0..8],
        &hex[8..12],
        &hex[12..16],
        &hex[16..20],
        &hex[20..32]
    );
    HeaderValue::from_str(&key).unwrap_or_else(|_| HeaderValue::from_static("\"\""))
}

#[cfg(test)]
pub(crate) mod tests_support {
    #![allow(clippy::unwrap_used)]

    use super::*;

    /// A clock a test moves by hand.
    #[derive(Clone)]
    pub(crate) struct ManualClock {
        start: Instant,
        offset: Arc<Mutex<Duration>>,
    }

    impl ManualClock {
        pub(crate) fn new() -> ManualClock {
            ManualClock {
                start: Instant::now(),
                offset: Arc::new(Mutex::new(Duration::ZERO)),
            }
        }

        pub(crate) fn advance(&self, by: Duration) {
            *self.offset.lock().unwrap() += by;
        }

        pub(crate) fn clock(&self) -> Clock {
            let this = self.clone();
            Arc::new(move || this.start + *this.offset.lock().unwrap())
        }
    }
}

#[cfg(test)]
mod tests {
    #![allow(clippy::unwrap_used)]

    use super::tests_support::ManualClock;
    use super::*;

    fn jar() -> (FreshAfterJar, ManualClock) {
        let clock = ManualClock::new();
        (FreshAfterJar::with_clock(clock.clock()), clock)
    }

    fn header(jar: &FreshAfterJar) -> Option<String> {
        jar.attach()
            .map(|attached| attached.header.to_str().unwrap().to_string())
    }

    #[test]
    fn a_token_expires_fifteen_seconds_after_it_arrived() {
        let (jar, clock) = jar();
        jar.capture("v1.a", 0);
        clock.advance(Duration::from_millis(14_999));
        assert_eq!(header(&jar).as_deref(), Some("v1.a"));
        assert_eq!(jar.tokens(), ["v1.a"]);
        clock.advance(Duration::from_millis(1));
        assert_eq!(header(&jar), None);
        assert!(jar.tokens().is_empty());
    }

    #[test]
    fn serial_writes_keep_the_newest_token() {
        let (jar, _) = jar();
        let first = jar.received();
        jar.capture("v1.a", first);
        let second = jar.received();
        jar.capture("v1.b", second);
        assert_eq!(jar.tokens(), ["v1.b"]);
    }

    #[test]
    fn overlapping_writes_answered_in_reverse_order_keep_both() {
        let (jar, _) = jar();
        // Both writes start before either answers.
        let a = jar.received();
        let b = jar.received();
        jar.capture("v1.b", b);
        jar.capture("v1.a", a);
        assert_eq!(jar.tokens(), ["v1.b", "v1.a"]);
        // A write that started after both arrived covers them.
        let c = jar.received();
        jar.capture("v1.c", c);
        assert_eq!(jar.tokens(), ["v1.c"]);
    }

    #[test]
    fn the_jar_holds_four_tokens_dropping_the_oldest() {
        let (jar, _) = jar();
        for token in ["v1.a", "v1.b", "v1.c", "v1.d", "v1.e"] {
            jar.capture(token, 0);
        }
        assert_eq!(jar.tokens(), ["v1.b", "v1.c", "v1.d", "v1.e"]);
        assert_eq!(header(&jar).as_deref(), Some("v1.b, v1.c, v1.d, v1.e"));
    }

    #[test]
    fn a_repeated_token_moves_to_the_newest() {
        let (jar, _) = jar();
        jar.capture("v1.a", 0);
        jar.capture("v1.b", 0);
        jar.capture("v1.a", 0);
        assert_eq!(jar.tokens(), ["v1.b", "v1.a"]);
    }

    #[test]
    fn the_header_is_capped_at_2048_bytes_dropping_the_oldest() {
        let (jar, _) = jar();
        let long = |c: char| c.to_string().repeat(FRESH_AFTER_MAX_TOKEN_LENGTH);
        for c in ['a', 'b', 'c', 'd'] {
            jar.absorb(long(c)).unwrap();
        }
        // Four 512-character tokens and three separators are 2,054 bytes: the oldest
        // goes.
        let attached = jar.attach().unwrap();
        let sent = attached.header.to_str().unwrap();
        assert_eq!(sent, [long('b'), long('c'), long('d')].join(", "));
        assert!(sent.len() <= FRESH_AFTER_MAX_HEADER_BYTES);
        assert_eq!(attached.indices, [1, 2, 3]);
        // The jar still holds all four: only the header leaves one off.
        assert_eq!(jar.tokens().len(), 4);
    }

    #[test]
    fn exactly_2048_bytes_fits() {
        let (jar, _) = jar();
        // 512 + 512 + 510 + 510 and three separators is 2,050 bytes: the oldest goes.
        jar.absorb("a".repeat(512)).unwrap();
        jar.absorb("b".repeat(512)).unwrap();
        jar.absorb("c".repeat(510)).unwrap();
        jar.absorb("d".repeat(510)).unwrap();
        let sent = header(&jar).unwrap();
        assert_eq!(sent.len(), 512 + 510 + 510 + 4);
        jar.clear();
        jar.absorb("a".repeat(512)).unwrap();
        jar.absorb("b".repeat(512)).unwrap();
        jar.absorb("c".repeat(512)).unwrap();
        jar.absorb("d".repeat(506)).unwrap();
        assert_eq!(header(&jar).unwrap().len(), 2048);
    }

    #[test]
    fn absorb_supersedes_nothing_and_refuses_a_bad_token() {
        let (jar, clock) = jar();
        jar.capture("v1.a", 0);
        clock.advance(Duration::from_secs(10));
        jar.absorb("v1.b").unwrap();
        assert_eq!(jar.tokens(), ["v1.a", "v1.b"]);
        clock.advance(Duration::from_secs(5));
        // The absorbed token arrived later, and lives its own 15 s.
        assert_eq!(jar.tokens(), ["v1.b"]);
        for bad in ["", "v1.a, v1.b", "v1 a", "v1;a", "ü", &"a".repeat(513)] {
            let error = jar.absorb(bad).unwrap_err();
            assert_eq!(error.code(), crate::ErrorCode::Usage, "{bad:?}");
        }
        assert_eq!(jar.tokens(), ["v1.b"]);
        jar.clear();
        assert!(jar.tokens().is_empty());
        assert!(jar.attach().is_none());
    }

    #[test]
    fn an_invalid_answer_drops_only_what_the_read_carried() {
        let (jar, _) = jar();
        jar.capture("v1.a", 0);
        let carried = jar.attach().unwrap().indices;
        jar.capture("v1.b", 0);
        jar.drop_carried(&carried);
        assert_eq!(jar.tokens(), ["v1.b"]);
    }

    #[test]
    fn only_a_single_token_value_is_read_from_a_response() {
        let mut headers = HeaderMap::new();
        assert_eq!(response_token(&headers), None);
        headers.insert(FRESH_AFTER, HeaderValue::from_static("v1.tok-a"));
        assert_eq!(response_token(&headers), Some("v1.tok-a"));
        for bad in ["v1.a, v1.b", "v1.a;p=1", "", "a b"] {
            headers.insert(FRESH_AFTER, HeaderValue::from_str(bad).unwrap());
            assert_eq!(response_token(&headers), None, "{bad:?}");
        }
        headers.insert(FRESH_AFTER, HeaderValue::from_static("v1.a"));
        headers.append(FRESH_AFTER, HeaderValue::from_static("v1.b"));
        assert_eq!(response_token(&headers), None);
    }

    #[test]
    fn freshness_is_read_case_sensitively() {
        let mut headers = HeaderMap::new();
        assert_eq!(Freshness::of(&headers), Freshness::Unknown);
        for (value, read) in [
            ("fresh", Freshness::Fresh),
            ("stale", Freshness::Stale),
            ("invalid", Freshness::Invalid),
            ("Fresh", Freshness::Unknown),
            ("fresh ", Freshness::Unknown),
        ] {
            headers.insert(FRESHNESS, HeaderValue::from_str(value).unwrap());
            assert_eq!(Freshness::of(&headers), read, "{value:?}");
        }
    }

    #[test]
    fn a_minted_key_is_a_quoted_lowercase_version_7_uuid_of_its_mint_time() {
        // 0x0190f3c27b1e ms after the epoch: 2024-07-22T18:37:47.166Z.
        let at = Duration::from_millis(0x0190_f3c2_7b1e);
        let ones = mint_idempotency_key_at(at, [0xFF; 10]);
        assert_eq!(
            ones.to_str().unwrap(),
            "\"0190f3c2-7b1e-7fff-bfff-ffffffffffff\""
        );
        let zeros = mint_idempotency_key_at(at, [0; 10]);
        assert_eq!(
            zeros.to_str().unwrap(),
            "\"0190f3c2-7b1e-7000-8000-000000000000\""
        );
        // The random bits land where RFC 9562 puts them, around the version and variant.
        let mixed = mint_idempotency_key_at(at, [0xAB, 0xCD, 0x12, 0x34, 5, 6, 7, 8, 9, 10]);
        assert_eq!(
            mixed.to_str().unwrap(),
            "\"0190f3c2-7b1e-7bcd-9234-05060708090a\""
        );
        assert!(is_idempotency_key(mixed.as_bytes()));
        // The epoch and the last millisecond 48 bits hold.
        assert_eq!(
            mint_idempotency_key_at(Duration::ZERO, [0; 10])
                .to_str()
                .unwrap(),
            "\"00000000-0000-7000-8000-000000000000\""
        );
        assert_eq!(
            mint_idempotency_key_at(Duration::from_millis((1 << 48) - 1), [0; 10])
                .to_str()
                .unwrap(),
            "\"ffffffff-ffff-7000-8000-000000000000\""
        );
    }

    #[test]
    fn a_key_minted_now_carries_now_and_differs_each_time() {
        let millis = |key: &HeaderValue| {
            let hex: String = key.to_str().unwrap()[1..14].replace('-', "");
            u64::from_str_radix(&hex, 16).unwrap()
        };
        let now = || {
            u64::try_from(
                SystemTime::now()
                    .duration_since(UNIX_EPOCH)
                    .unwrap()
                    .as_millis(),
            )
            .unwrap()
        };
        let before = now();
        let key = mint_idempotency_key();
        let after = now();
        assert!((before..=after).contains(&millis(&key)), "{key:?}");
        assert_ne!(mint_idempotency_key(), key);
    }

    #[test]
    fn support_is_set_by_an_advertisement_and_withdrawn_only_by_a_2xx() {
        let support = IdempotencySupport::default();
        let honored = |value: &'static str| {
            let mut headers = HeaderMap::new();
            headers.insert(IDEMPOTENCY_KEY_HONORED, HeaderValue::from_static(value));
            headers
        };
        let none = HeaderMap::new();
        assert!(support.unknown());
        // An error without the header and a 304 say nothing.
        support.observe(StatusCode::INTERNAL_SERVER_ERROR, &none);
        support.observe(StatusCode::NOT_MODIFIED, &none);
        assert!(support.unknown());
        // Any status advertising, a failure or a 304 included.
        support.observe(StatusCode::CONFLICT, &honored("?1"));
        assert!(support.honoured());
        support.observe(StatusCode::NOT_MODIFIED, &none);
        support.observe(StatusCode::SERVICE_UNAVAILABLE, &none);
        assert!(support.honoured());
        support.observe(StatusCode::CREATED, &none);
        assert!(!support.honoured() && !support.unknown());
        support.observe(StatusCode::NOT_MODIFIED, &honored("?1"));
        assert!(support.honoured());
        // Anything but exactly one `?1` is not an advertisement.
        for other in ["?0", "1", "true"] {
            support.observe(StatusCode::OK, &honored(other));
            assert!(!support.honoured(), "{other}");
        }
        let mut twice = honored("?1");
        twice.append(IDEMPOTENCY_KEY_HONORED, HeaderValue::from_static("?1"));
        assert!(!advertises_keys(&twice));
        assert!(advertises_keys(&honored(" ?1 ")));
    }

    #[test]
    fn refusal_codes_are_read_from_the_top_level_code_string() {
        assert_eq!(
            error_body_code(br#"{"error": "x", "code": "idempotency_in_progress"}"#).as_deref(),
            Some(REFUSAL_IN_PROGRESS)
        );
        for body in [
            &br#"{"error": {"code": "idempotency_in_progress"}}"#[..],
            br#"{"code": 409}"#,
            br#"["idempotency_in_progress"]"#,
            b"not json",
            b"",
        ] {
            assert_eq!(
                error_body_code(body),
                None,
                "{}",
                String::from_utf8_lossy(body)
            );
        }
        assert!(refuses_outcome_unknown(409, Some(REFUSAL_OUTCOME_UNKNOWN)));
        assert!(refuses_outcome_unknown(409, Some(REFUSAL_UNREPLAYABLE)));
        assert!(refuses_outcome_unknown(410, Some(REFUSAL_KEY_EXPIRED)));
        assert!(!refuses_outcome_unknown(410, Some(REFUSAL_OUTCOME_UNKNOWN)));
        assert!(!refuses_outcome_unknown(409, Some(REFUSAL_KEY_EXPIRED)));
        assert!(!refuses_outcome_unknown(409, Some(REFUSAL_IN_PROGRESS)));
        assert!(!refuses_outcome_unknown(409, None));
    }

    #[test]
    fn a_key_is_refused_only_when_no_header_can_carry_it() {
        for good in [
            "k",
            "key-4",
            "8c1f2a4e-1b2c-4d5e-8f90-123456789abc",
            "\"k\"",
            "\"\"",
            "\"a\"b\\c ~",
            &"x".repeat(257),
            &format!("\"{}\"", "x".repeat(255)),
        ] {
            assert!(is_idempotency_key(good.as_bytes()), "{good}");
        }
        for bad in [
            &b""[..],
            b"a\tb",
            b"a\x7fb",
            "caf\u{e9}".as_bytes(),
            "x".repeat(258).as_bytes(),
        ] {
            assert!(!is_idempotency_key(bad), "{}", String::from_utf8_lossy(bad));
        }
    }
}

/// The jar and key support as a client uses them: what goes on the wire, and what an answer
/// leaves for the next call.
#[cfg(test)]
mod client_tests;
