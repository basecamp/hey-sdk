//! How the calls made through one client are sent, without building a client of their own.
//!
//! ```no_run
//! # async fn run(client: hey_sdk::Client) -> Result<(), hey_sdk::Error> {
//! use hey_sdk::RequestOptions;
//!
//! // Read the box list past the cache: nothing looked up, no validator sent, nothing stored.
//! let uncached = client.with_request_options(RequestOptions::new().no_cache());
//! let boxes = uncached.boxes().list().await?;
//! # let _ = boxes;
//! # Ok(())
//! # }
//! ```

use crate::consistency::FreshnessMode;

/// How the calls made through a client are sent: set with
/// [`Client::with_request_options`](crate::Client::with_request_options), which hands back a
/// client that sends every call — each generated operation, each convenience and each raw
/// request, every attempt, the resend after a refreshed 401 and every page a walk reads — under
/// them, and leaves the client it came from as it was.
///
/// Each option can only take something away from how the client would send a call, never add
/// to it: no option makes the client resend a request it would not have resent, or answer from a
/// cache it would not have consulted. [`RequestOptions::freshness`] with
/// [`FreshnessMode::Require`] goes furthest, turning an answer the SDK cannot vouch for into an
/// error. The default changes nothing.
///
/// A caller's `Idempotency-Key` is a `String`, which this `Copy` type cannot hold: it goes on a
/// client of its own, [`Client::with_idempotency_key`](crate::Client::with_idempotency_key).
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
#[non_exhaustive]
pub struct RequestOptions {
    pub(crate) no_cache: bool,
    pub(crate) no_retry: bool,
    pub(crate) freshness: FreshnessMode,
}

impl RequestOptions {
    /// No options: calls are sent as the client is configured.
    #[must_use]
    pub fn new() -> RequestOptions {
        RequestOptions::default()
    }

    /// Keeps the reads away from the response cache: nothing is looked up, no
    /// `If-None-Match` is sent from it, and nothing read is stored. For a read whose `ETag`
    /// covers less than the body it answers, which a 304 must not answer from what the cache
    /// holds. A client without a cache is unchanged by it.
    #[must_use]
    pub fn no_cache(mut self) -> RequestOptions {
        self.no_cache = true;
        self
    }

    /// Sends each request once on a failure the client would otherwise resend: a retryable
    /// status (429, 503 and the like) or no answer at all. A 401 that a credential refresh
    /// answered is still sent once more, since HEY did not act on it. For a write that must
    /// not go out twice even where its operation's policy would resend it.
    #[must_use]
    pub fn no_retry(mut self) -> RequestOptions {
        self.no_retry = true;
        self
    }

    /// How reads treat the client's read-your-writes tokens (docs/write-consistency.md
    /// "Freshness mode"): [`FreshnessMode::Automatic`] by default; [`FreshnessMode::Require`]
    /// to have a read confirm a write, failing with
    /// [`ErrorCode::NotConfirmed`](crate::ErrorCode::NotConfirmed) unless every response is
    /// `Freshness: fresh`; [`FreshnessMode::Omit`] to send no tokens.
    ///
    /// ```no_run
    /// # async fn run(client: hey_sdk::Client) -> Result<(), hey_sdk::Error> {
    /// use hey_sdk::{FreshnessMode, RequestOptions};
    ///
    /// let confirming = client.with_request_options(RequestOptions::new().freshness(FreshnessMode::Require));
    /// let boxes = confirming.boxes().list().await?;
    /// # let _ = boxes;
    /// # Ok(())
    /// # }
    /// ```
    #[must_use]
    pub fn freshness(mut self, mode: FreshnessMode) -> RequestOptions {
        self.freshness = mode;
        self
    }

    /// The freshness mode [`RequestOptions::freshness`] set.
    #[must_use]
    pub fn freshness_mode(&self) -> FreshnessMode {
        self.freshness
    }

    /// Whether [`RequestOptions::no_cache`] is set.
    #[must_use]
    pub fn skips_cache(&self) -> bool {
        self.no_cache
    }

    /// Whether [`RequestOptions::no_retry`] is set.
    #[must_use]
    pub fn skips_retry(&self) -> bool {
        self.no_retry
    }

    /// Every option either set; a freshness mode `other` sets replaces this one's.
    pub(crate) fn and(self, other: RequestOptions) -> RequestOptions {
        RequestOptions {
            no_cache: self.no_cache || other.no_cache,
            no_retry: self.no_retry || other.no_retry,
            freshness: match other.freshness {
                FreshnessMode::Automatic => self.freshness,
                mode => mode,
            },
        }
    }
}
