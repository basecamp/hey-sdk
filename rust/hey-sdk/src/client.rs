use std::fmt::Display;
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::time::{Duration, Instant};

use bytes::Bytes;
use serde::de::DeserializeOwned;
use tokio::sync::Mutex;
use url::Url;

use crate::auth::{AuthStrategy, BearerAuth, TokenProvider};
use crate::cache::{
    CachedResponse, FileCache, ResponseCache, cache_key, revalidated_headers, storable_headers,
};
use crate::config::Config;
use crate::consistency::{
    FRESH_AFTER, FreshAfterJar, Freshness, FreshnessMode, IDEMPOTENCY_KEY, IdempotencySupport,
    MAX_IDEMPOTENCY_KEY_LENGTH, REFUSAL_IN_PROGRESS, REFUSAL_UNSUPPORTED, error_body_code,
    is_idempotency_key, mint_idempotency_key, refuses_outcome_unknown,
};
use crate::error::{Error, ErrorCode, retry_after_seconds};
use crate::generated::routes::OPEN_WORLD;
use crate::http::header::{
    ACCEPT, AUTHORIZATION, CACHE_CONTROL, CONTENT_TYPE, COOKIE, IF_NONE_MATCH, PROXY_AUTHORIZATION,
    USER_AGENT,
};
use crate::http::{
    Body, HeaderMap, HeaderValue, HttpClient, Method, Request, Response as HttpResponse, StatusCode,
};
use crate::observability::{
    Hooks, NoopHooks, OperationInfo, OperationState, RequestInfo, RequestResult,
};
use crate::operation::Operation;
use crate::pagination::Page;
use crate::request_options::RequestOptions;
use crate::route::Route;
use crate::security::{is_same_origin, require_secure_endpoint_or};
use crate::services::boxes::BoxKinds;
use crate::storage::{
    Hop, STORAGE_CONNECT_TIMEOUT, STORAGE_STALL_TIMEOUT, Storage, Transfer, with_first_piece,
};
#[cfg(feature = "tracing")]
use crate::trace::label;
use crate::trace::{AttemptSpan, OperationSpan};
use crate::version::default_user_agent;

/// How long the HTTP client the SDK ships gives an answer to arrive.
pub const DEFAULT_TIMEOUT: Duration = Duration::from_secs(30);
/// How many times an idempotent operation is resent after a transient failure.
pub const DEFAULT_MAX_RETRIES: u32 = 3;
/// The wait before the first resend; each one after doubles it.
pub const DEFAULT_BASE_DELAY: Duration = Duration::from_secs(1);
/// The longest the client waits between attempts, however many it has made.
///
/// This is a deliberate divergence from Go, whose backoff doubles without a ceiling: by the
/// fourth attempt there it is already eight seconds, and a caller who raised
/// [`ClientBuilder::max_retries`] would be waiting minutes on a scope that is never coming
/// back. The circuit breaker is what should give up on that scope; the backoff's job is to
/// stop hammering, and thirty seconds does it. Move it with [`ClientBuilder::max_delay`].
pub const DEFAULT_MAX_DELAY: Duration = Duration::from_secs(30);
/// The most added at random to each wait, so resends from many clients do not land
/// together.
pub const DEFAULT_MAX_JITTER: Duration = Duration::from_millis(100);
/// How many pages a walk reads before it stops.
pub const DEFAULT_MAX_PAGES: usize = 10_000;
/// The most a JSON or HTML answer may deliver before the client refuses to hold it.
pub const DEFAULT_MAX_RESPONSE_BODY_BYTES: usize = 16 << 20;

/// The most the client buffers of an answer the configurable cap leaves alone: a blob, an
/// export, whatever a form request answered. Only [`Client::download_blob`], which writes
/// to the caller's destination as the bytes arrive, reads without a bound.
pub const MAX_RESPONSE_BODY_BYTES: usize = 50 << 20;

/// The statuses a request the model says nothing about — a path the caller wrote — is
/// resent on. A modelled route is resent on the statuses its own policy names.
const RETRYABLE_STATUSES: &[u16] = &[429, 500, 502, 503, 504];
const ACCOUNT_FILTER_PARAMETER: &str = "filtered_account_id";
/// How many redirects one request may go through before the client gives up on it, which
/// is what reqwest allowed when it was the one following them.
const MAX_REDIRECTS: usize = 10;

tokio::task_local! {
    /// The deadline the operation in progress on this task is held to, so that every
    /// request a convenience or a walk makes inside it is held to the same one rather
    /// than each starting a limit of its own.
    static DEADLINE: Option<Instant>;

    /// The span of the operation a convenience is running its requests inside with
    /// [`Client::as_operation`], so that a quiet send made there records its answer on
    /// that span rather than on none.
    static ENCLOSING: OperationSpan;
}

/// A HEY client: one authenticated identity, presenting mail from All Accounts unless
/// derived for one linked account with [`Client::for_account`].
///
/// Clients are cheap to clone and share their connection pool, credentials and cache.
#[derive(Clone)]
pub struct Client {
    pub(crate) shared: Arc<Shared>,
    pub(crate) account_id: Option<i64>,
    pub(crate) scope: Arc<ScopeState>,
    /// How every call made through this client is sent ([`Client::with_request_options`]).
    pub(crate) options: RequestOptions,
    /// The `Idempotency-Key` every create sent through this client carries in place of one
    /// the SDK mints ([`Client::with_idempotency_key`]).
    pub(crate) idempotency_key: Option<HeaderValue>,
}

pub(crate) struct Shared {
    pub(crate) config: Config,
    pub(crate) base_url: Url,
    pub(crate) http: Arc<dyn HttpClient>,
    /// Where the storage hops go: a storage client of the SDK's own beside the one it ships,
    /// or [`Shared::http`] when the caller supplied that.
    pub(crate) storage: Storage,
    pub(crate) auth: Arc<dyn AuthStrategy>,
    /// Whether [`Shared::auth`] is the SDK's own bearer strategy over a token provider, as
    /// [`ClientBuilder::token_provider`] builds it. Only then is the bearer a signing put on
    /// read for a renewal. Known from how the client was built rather than from anything on
    /// a request, since a strategy of the caller's may sign through [`BearerAuth`] and then
    /// rewrite the header — a per-request signature, say — and would otherwise have every
    /// signing taken for a renewal and its refresh never asked for.
    pub(crate) bearer_auth: bool,
    pub(crate) user_agent: String,
    pub(crate) max_retries: u32,
    pub(crate) base_delay: Option<Duration>,
    pub(crate) max_delay: Duration,
    pub(crate) max_jitter: Duration,
    pub(crate) max_pages: usize,
    pub(crate) max_response_body_bytes: usize,
    pub(crate) cache: Option<Arc<dyn ResponseCache>>,
    pub(crate) hooks: Arc<dyn Hooks>,
    pub(crate) operation_timeout: Option<Duration>,
    /// How many times the credentials have been refreshed. A request remembers the count it
    /// was signed under, so a 401 answered after someone else refreshed is resent on the
    /// new credentials rather than refreshing again.
    pub(crate) refreshes: AtomicU64,
    /// How many refreshes have run to an answer, renewed or not. A request remembers this
    /// count too, so a 401 on credentials a refresh already failed to renew shares that
    /// failure rather than asking the token endpoint again for the same credentials.
    pub(crate) refresh_runs: AtomicU64,
    /// One refresh at a time, and none while a request is being signed: the 401s a stale
    /// credential earns all arrive together, and only the first of them should cost a
    /// round trip to the token endpoint. Signing takes this for reading, so a signing
    /// never waits on a refresh's turn being queued behind it; a refresh takes it for
    /// writing, so the counts a request is signed under are those of the credentials it
    /// carries. Taken before [`Shared::signing`], always: a signing holds the read half
    /// and then the mutex, a refresh holds the write half — which no signer holds a read
    /// under — and then the mutex, so the two locks can never be waited for in the other
    /// order.
    pub(crate) refreshing: tokio::sync::RwLock<()>,
    /// The bearer the SDK's own strategy last signed with, and the lock every signing runs
    /// under: the token is taken from the provider, compared with this, and the counts read
    /// in one critical section, so the order the counts record is the order the provider
    /// issued in. Concurrent signers otherwise let a token issued first be recorded second
    /// — a request that came out with the newer token reads the counts of the older, and a
    /// genuine 401 on the newer is taken for one already answered and merely resent. A
    /// token other than the one here is a renewal the provider made of its own accord, and
    /// moves the counts as a refresh would. `None` until a signing, and again after a
    /// refresh, whose renewal is counted once, by the refresh: the first signing after it
    /// carries the new token and is not counted again. Only the SDK's own [`BearerAuth`]
    /// is read this way, as [`Shared::bearer_auth`] says; a strategy of the caller's may sign
    /// every request differently, so it is never compared, though its signings take the
    /// lock too, which costs it nothing a single signer at a time does not.
    pub(crate) signing: Mutex<Option<HeaderValue>>,
    /// How many times an `UpdateDefaultSender` through this client, or any client derived
    /// from it, has succeeded. A default sender cached under an earlier count is stale.
    pub(crate) default_sender_changes: AtomicU64,
    /// The read-your-writes tokens this client's writes earned, shared by every client
    /// derived from it ([`Client::fresh_after`]).
    pub(crate) fresh_after: FreshAfterJar,
    /// What the API origin has said about `Idempotency-Key`, shared the same way.
    pub(crate) idempotency: IdempotencySupport,
}

impl Shared {
    /// The credentials a request is signed under, as the counts at its signing. Read under
    /// [`Shared::refreshing`] and [`Shared::signing`], so no refresh and no other signing
    /// moves either between the two.
    fn generation(&self) -> Generation {
        Generation {
            refreshes: self.refreshes.load(Ordering::Acquire),
            runs: self.refresh_runs.load(Ordering::Acquire),
        }
    }

    /// What the SDK's own bearer strategy would sign with now, asked by signing a request
    /// that goes nowhere: a refresh checks it against the bearer a 401 came back on before
    /// spending the provider's refresh on a token it has already replaced. Asked only of
    /// the SDK's own bearer strategy, so a strategy of the caller's is never asked to sign
    /// for nothing. An error is the provider failing to hand over any token at all — often
    /// its own renewal failing — and is the refresh's answer, not a reason to ask again.
    async fn bearer_now(&self) -> Result<Option<HeaderValue>, Error> {
        let mut probe = Request::new(Bytes::new());
        self.auth.authenticate(&mut probe).await?;
        Ok(probe.headers().get(AUTHORIZATION).cloned())
    }
}

/// What a client works out about the identity it presents and keeps for as long as it
/// lives. A client derived with [`Client::for_account`] starts an empty one of its own,
/// since none of it means the same thing under another account.
#[derive(Default)]
pub(crate) struct ScopeState {
    /// The default sender, with [`Shared::default_sender_changes`] as it stood when the
    /// identity it came from was read.
    pub(crate) default_sender_id: Mutex<Option<(u64, i64)>>,
    pub(crate) account_user_id: Mutex<Option<i64>>,
    pub(crate) box_kinds: Mutex<Option<BoxKinds>>,
}

/// What came back from HEY, before it is decoded.
#[derive(Debug, Clone)]
#[non_exhaustive]
pub struct Response {
    /// What HEY answered.
    pub status: StatusCode,
    /// The headers that came with it.
    pub headers: HeaderMap,
    /// The body, read whole; empty, and never read, for a redirect the route takes as its
    /// answer (`empty` is set), whose status and `Location` are the whole of it.
    pub body: Bytes,
    /// Where the answer came from, once any redirects were followed.
    pub url: Url,
    /// The body came out of the response cache: HEY answered 304 and the SDK read the
    /// entry it was holding.
    pub from_cache: bool,
    /// The operation takes this status for "nothing there" or for its whole answer: a 404
    /// or a 204 its route lists as empty, or the redirect a form request went out to collect.
    pub empty: bool,
    /// Why the body is empty when HEY answered a request for a path the model does not
    /// cover — a POST, PUT, PATCH or DELETE through [`Client::request`] or the raw helpers
    /// — with a success, and its body was then lost mid-read or ran past the size limit.
    /// The request took effect, so the call answers the success it was, with an empty
    /// `body` and the read failure here, rather than an error a caller would answer by
    /// sending it again. A GET whose body cannot be read is still an error: it changed
    /// nothing, and can simply be repeated. [`Response::json`] answers this error. Read it
    /// through [`Response::body_error`].
    body_error: Option<UnreadBody>,
    /// The `Idempotency-Key` the keyed create this answers went out with, so a body that
    /// will not decode fails carrying it too (docs/write-consistency.md "The key on other
    /// errors"). `None` for anything but a keyed create.
    idempotency_key: Option<String>,
}

/// A success answer's read failure, as a [`Response`] holds it. An [`Error`] can carry a
/// source that is not unwind-safe, but this one is never changed once the response is
/// built, so holding it keeps `Response` as unwind-safe as it was.
#[derive(Debug, Clone)]
struct UnreadBody(Arc<Error>);

impl std::panic::UnwindSafe for UnreadBody {}
impl std::panic::RefUnwindSafe for UnreadBody {}

impl Response {
    /// A redirect the route takes for its answer, its body left unread.
    fn unread_redirect(status: StatusCode, headers: HeaderMap, url: Url) -> Response {
        Response {
            status,
            headers,
            body: Bytes::new(),
            url,
            from_cache: false,
            empty: true,
            body_error: None,
            idempotency_key: None,
        }
    }

    /// Why the body is empty, when HEY answered a write to a path the model does not cover
    /// with a success and its body could not then be read in full (lost mid-read, or past
    /// the size limit). The request took effect; see the field's notes on [`Response`].
    pub fn body_error(&self) -> Option<&Error> {
        self.body_error.as_ref().map(|unread| unread.0.as_ref())
    }

    /// Decodes the body as JSON. A body that will not decode is an error that still says
    /// what HEY answered: the status, and the request id when the answer named one.
    ///
    /// The answer to a keyed create fails carrying the key it went out with, as every error
    /// that create fails with does.
    pub fn json<T: DeserializeOwned>(&self) -> Result<T, Error> {
        if let Some(UnreadBody(unread)) = &self.body_error {
            Err(self.keyed(Error::unread_body(self.status.as_u16(), unread)))
        } else if self.body.is_empty() {
            let error = Error::api(self.status.as_u16(), "empty response body");
            Err(self.keyed(match self.header("x-request-id") {
                Some(request_id) => error.with_request_id(request_id),
                None => error,
            }))
        } else {
            serde_json::from_slice(&self.body).map_err(|error| {
                self.keyed(Error::decoding(
                    self.status.as_u16(),
                    self.header("x-request-id"),
                    error,
                ))
            })
        }
    }

    /// The one way a convenience makes an error of an answer it reads itself — a redirect it
    /// takes as a refusal, an answer that names nothing it can read: `error`, built for this
    /// call, gains the request id HEY answered with (when it names none) and, when this answers
    /// a keyed create, the key the create went out with ([`Response::keyed`]). The key is the
    /// call's, recorded on the answer, so it does not depend on where in the call the error is
    /// built (docs/write-consistency.md, "The key on other errors"). Only this file reads an
    /// answer's request id: `only_answer_error_keys_an_answer` holds `src/services` to it.
    pub(crate) fn answer_error(&self, error: Error) -> Error {
        let mut error = error;
        if error.request_id().is_none()
            && let Some(request_id) = self.header("x-request-id")
        {
            error = error.with_request_id(request_id);
        }
        self.keyed(error)
    }

    /// [`Response::answer_error`] for an API error with this answer's status and `message`.
    pub(crate) fn api_error(&self, message: impl Into<String>) -> Error {
        self.answer_error(Error::api(self.status.as_u16(), message))
    }

    /// An error reading this answer, carrying the key its create went out with.
    pub(crate) fn keyed(&self, error: Error) -> Error {
        match &self.idempotency_key {
            Some(key) => keyed(key, error),
            None => error,
        }
    }

    /// One header's value, when HEY sent it and it is text.
    pub fn header(&self, name: &str) -> Option<&str> {
        self.headers.get(name).and_then(|value| value.to_str().ok())
    }
}

/// How a [`Client`] is put together: credentials, the HTTP client, the retry budget, the
/// cache and the hooks, each with a default a caller can move.
pub struct ClientBuilder {
    config: Config,
    auth: Option<Arc<dyn AuthStrategy>>,
    bearer_auth: bool,
    http: Option<Arc<dyn HttpClient>>,
    user_agent: String,
    timeout: Duration,
    max_retries: u32,
    base_delay: Option<Duration>,
    max_delay: Duration,
    max_jitter: Duration,
    max_pages: usize,
    max_response_body_bytes: usize,
    cache: Option<Arc<dyn ResponseCache>>,
    pub(crate) hooks: Arc<dyn Hooks>,
    operation_timeout: Option<Duration>,
    /// The storage hops' connect and stall bounds, shortened for a test.
    #[cfg(test)]
    storage_bounds: Option<(Duration, Duration)>,
    /// The clock the jar ages its tokens by, moved by hand in a test.
    #[cfg(test)]
    fresh_after_clock: Option<crate::consistency::Clock>,
}

impl ClientBuilder {
    /// A builder for `config`, at the defaults and without credentials.
    pub fn new(config: Config) -> ClientBuilder {
        ClientBuilder {
            config,
            auth: None,
            bearer_auth: false,
            http: None,
            user_agent: default_user_agent(),
            timeout: DEFAULT_TIMEOUT,
            max_retries: DEFAULT_MAX_RETRIES,
            base_delay: None,
            max_delay: DEFAULT_MAX_DELAY,
            max_jitter: DEFAULT_MAX_JITTER,
            max_pages: DEFAULT_MAX_PAGES,
            max_response_body_bytes: DEFAULT_MAX_RESPONSE_BODY_BYTES,
            cache: None,
            hooks: Arc::new(NoopHooks),
            operation_timeout: None,
            #[cfg(test)]
            storage_bounds: None,
            #[cfg(test)]
            fresh_after_clock: None,
        }
    }

    /// Authenticates with a bearer token drawn from `provider` for each request.
    #[must_use]
    pub fn token_provider(self, provider: impl TokenProvider + 'static) -> ClientBuilder {
        let mut builder = self.auth_strategy(BearerAuth::new(provider));
        builder.bearer_auth = true;
        builder
    }

    /// Authenticates however `strategy` does: the way in for anything but a bearer token.
    #[must_use]
    pub fn auth_strategy(mut self, strategy: impl AuthStrategy + 'static) -> ClientBuilder {
        self.auth = Some(Arc::new(strategy));
        self.bearer_auth = false;
        self
    }

    /// Replaces the HTTP client every request goes out on, including the attachment bytes
    /// that go to the storage service and every hop of a blob read. The one supplied must not
    /// follow redirects; see [`HttpClient`]. The timeout set on the builder is then ignored —
    /// a timeout belongs to the client that can enforce it. Its timeouts bound the storage
    /// hops too, since the SDK cannot see the bytes it takes; the SDK still fails an answer's
    /// body that stops for two minutes, and a storage hop's wait for its answer past that.
    #[must_use]
    pub fn http_client(mut self, http: impl HttpClient + 'static) -> ClientBuilder {
        self.http = Some(Arc::new(http));
        self
    }

    /// What the client calls itself in `User-Agent`.
    #[must_use]
    pub fn user_agent(mut self, user_agent: impl Into<String>) -> ClientBuilder {
        self.user_agent = user_agent.into();
        self
    }

    /// How long the HTTP client the SDK ships gives an answer to arrive. It has no effect on
    /// one supplied with [`ClientBuilder::http_client`]. This bounds one request on the
    /// wire; the whole of an operation is bounded by [`ClientBuilder::operation_timeout`].
    ///
    /// It does not bound a storage transfer — the attachment bytes' trip to the storage
    /// service, or the file a blob read brings back — which is bounded by phase instead, so a
    /// large file on a slow link still goes: 30 seconds to connect, and two minutes with no
    /// bytes moving. A blob read's request to HEY keeps this timeout until HEY answers. See
    /// [`crate::services::attachments::Attachments::upload`] and [`Client::get_blob`].
    #[must_use]
    pub fn timeout(mut self, timeout: Duration) -> ClientBuilder {
        self.timeout = timeout;
        self
    }

    /// The most an operation may take from the call to its answer, everything the client
    /// waits for included: waiting at the gate, fetching credentials, every attempt, every
    /// wait between them, the resend after a refresh, and reading the body. Past it the
    /// operation ends as a retryable network error, and whatever it was doing is dropped —
    /// a permit it held goes back, and the hooks hear it end. Decoding the answer into the
    /// caller's type comes after, on the caller's own thread, and is not waited for. None
    /// by default: an operation may then take as long as its attempts and waits add up to,
    /// each attempt bounded only by the HTTP client's own [`ClientBuilder::timeout`].
    #[must_use]
    pub fn operation_timeout(mut self, limit: Duration) -> ClientBuilder {
        self.operation_timeout = Some(limit);
        self
    }

    /// The most times any operation is resent after a transient failure. A modelled
    /// route is resent as many times as its own policy allows and no more; this only
    /// lowers that. A path the caller wrote, which no policy covers, is resent this many
    /// times when its method is idempotent.
    #[must_use]
    pub fn max_retries(mut self, max_retries: u32) -> ClientBuilder {
        self.max_retries = max_retries;
        self
    }

    /// The least the client waits before the first resend. A modelled route starts from
    /// the delay its own policy names when that is longer; a path the caller wrote starts
    /// from this, or from [`DEFAULT_BASE_DELAY`] when it is not set. Each wait after the
    /// first is double the one before. [`ClientBuilder::max_delay`] holds every wait down,
    /// this one included.
    #[must_use]
    pub fn base_delay(mut self, base_delay: Duration) -> ClientBuilder {
        self.base_delay = Some(base_delay);
        self
    }

    /// The most the client waits between attempts, jitter included, whatever the policy,
    /// the backoff or [`ClientBuilder::base_delay`] asks for. The wait a `Retry-After`
    /// names is honoured as given.
    #[must_use]
    pub fn max_delay(mut self, max_delay: Duration) -> ClientBuilder {
        self.max_delay = max_delay;
        self
    }

    /// The most added at random to each wait, so resends from many clients do not land
    /// together.
    #[must_use]
    pub fn max_jitter(mut self, max_jitter: Duration) -> ClientBuilder {
        self.max_jitter = max_jitter;
        self
    }

    /// How many pages [`Client::each_page`] reads before it stops. Zero is refused by
    /// [`ClientBuilder::build`].
    #[must_use]
    pub fn max_pages(mut self, max_pages: usize) -> ClientBuilder {
        self.max_pages = max_pages;
        self
    }

    /// The most a JSON or HTML answer may deliver before the client refuses to hold it.
    /// Zero asks for the default: the cap cannot be lifted, only moved.
    #[must_use]
    pub fn max_response_body_bytes(mut self, bytes: usize) -> ClientBuilder {
        self.max_response_body_bytes = bytes;
        self
    }

    /// Caches JSON reads by `ETag`. Without this, `config.cache_enabled` decides whether a
    /// [`FileCache`] in `config.cache_dir` is used.
    #[must_use]
    pub fn cache(mut self, cache: impl ResponseCache + 'static) -> ClientBuilder {
        self.cache = Some(Arc::new(cache));
        self
    }

    /// Reports every operation and every request the client makes. Several sets of hooks
    /// go on as one with [`crate::observability::ChainHooks`].
    #[must_use]
    pub fn hooks(mut self, hooks: impl Hooks + 'static) -> ClientBuilder {
        self.hooks = Arc::new(hooks);
        self
    }

    /// Shortens the storage hops' connect and stall bounds, so a test need not wait them out.
    #[cfg(all(test, feature = "reqwest"))]
    pub(crate) fn storage_bounds(mut self, connect: Duration, stall: Duration) -> ClientBuilder {
        self.storage_bounds = Some((connect, stall));
        self
    }

    /// Ages the jar's tokens by `clock` rather than the system's monotonic clock.
    #[cfg(test)]
    pub(crate) fn fresh_after_clock(mut self, clock: crate::consistency::Clock) -> ClientBuilder {
        self.fresh_after_clock = Some(clock);
        self
    }

    /// The client, or a usage error for a builder without credentials, with no timeout, or
    /// with no pages to read.
    pub fn build(self) -> Result<Client, Error> {
        let base_url = parse_base_url(&self.config)?;
        let auth = self.auth.ok_or_else(|| {
            Error::usage_with_hint(
                "a token provider or auth strategy is required",
                "a client for the operations HEY takes unsigned is built with NoCredentials",
            )
        })?;
        if self.timeout.is_zero() {
            return Err(Error::usage("timeout must be greater than zero"));
        }
        if self.max_pages == 0 {
            return Err(Error::usage("max pages must be greater than zero"));
        }
        if self.operation_timeout.is_some_and(|limit| limit.is_zero()) {
            return Err(Error::usage("operation timeout must be greater than zero"));
        }
        if self
            .operation_timeout
            .is_some_and(|limit| Instant::now().checked_add(limit).is_none())
        {
            return Err(Error::usage(
                "operation timeout is too long to keep time by",
            ));
        }
        #[cfg(test)]
        let (connect, stall) = self
            .storage_bounds
            .unwrap_or((STORAGE_CONNECT_TIMEOUT, STORAGE_STALL_TIMEOUT));
        #[cfg(not(test))]
        let (connect, stall) = (STORAGE_CONNECT_TIMEOUT, STORAGE_STALL_TIMEOUT);
        let storage = Storage::new(self.http.is_some(), self.timeout, connect, stall)?;
        let http = match self.http {
            Some(http) => http,
            None => shipped_http_client(self.timeout)?,
        };
        let cache =
            match (self.cache, self.config.cache_enabled) {
                (Some(cache), _) => Some(cache),
                (None, true) => Some(Arc::new(FileCache::new(self.config.cache_dir.clone()))
                    as Arc<dyn ResponseCache>),
                (None, false) => None,
            };
        let max_response_body_bytes = match self.max_response_body_bytes {
            0 => DEFAULT_MAX_RESPONSE_BODY_BYTES,
            bytes => bytes,
        };
        #[cfg(test)]
        let fresh_after = match self.fresh_after_clock {
            Some(clock) => FreshAfterJar::with_clock(clock),
            None => FreshAfterJar::new(),
        };
        #[cfg(not(test))]
        let fresh_after = FreshAfterJar::new();
        let shared = Shared {
            config: self.config,
            base_url,
            http,
            storage,
            auth,
            bearer_auth: self.bearer_auth,
            user_agent: self.user_agent,
            max_retries: self.max_retries,
            base_delay: self.base_delay,
            max_delay: self.max_delay,
            max_jitter: self.max_jitter,
            max_pages: self.max_pages,
            max_response_body_bytes,
            cache,
            hooks: self.hooks,
            operation_timeout: self.operation_timeout,
            refreshes: AtomicU64::new(0),
            refresh_runs: AtomicU64::new(0),
            refreshing: tokio::sync::RwLock::new(()),
            signing: Mutex::new(None),
            default_sender_changes: AtomicU64::new(0),
            fresh_after,
            idempotency: IdempotencySupport::default(),
        };
        Ok(Client {
            shared: Arc::new(shared),
            account_id: None,
            scope: Arc::default(),
            options: RequestOptions::default(),
            idempotency_key: None,
        })
    }
}

impl Client {
    /// A [`ClientBuilder`] for `config`, at the defaults.
    pub fn builder(config: Config) -> ClientBuilder {
        ClientBuilder::new(config)
    }

    /// A client with the default settings and a bearer token, on the HTTP client the SDK
    /// ships. Without the `reqwest` feature there is no such client, and a
    /// [`ClientBuilder`] with an [`HttpClient`] of the application's own is the way in.
    #[cfg(feature = "reqwest")]
    #[cfg_attr(docsrs, doc(cfg(feature = "reqwest")))]
    pub fn new(config: Config, provider: impl TokenProvider + 'static) -> Result<Client, Error> {
        Client::builder(config).token_provider(provider).build()
    }

    /// The configuration this client was built from.
    pub fn config(&self) -> &Config {
        &self.shared.config
    }

    /// Where HEY is, with the trailing slash every path is joined to.
    pub fn base_url(&self) -> &Url {
        &self.shared.base_url
    }

    /// The base URL when the config lets credentials go to it over plain HTTP.
    pub(crate) fn plain_http_to(&self) -> Option<&Url> {
        if self.config().allow_plain_http {
            Some(self.base_url())
        } else {
            None
        }
    }

    /// A client like this one — the same identity, account, connection pool, credentials and
    /// cache — that sends every call made through it under `options`, added to any this one
    /// carries: an option already set stays set. This client is left as it was, and so are
    /// pages read on from an answer: they go out under the options of the client that reads
    /// them.
    ///
    /// ```no_run
    /// # async fn run(client: hey_sdk::Client) -> Result<(), hey_sdk::Error> {
    /// let once = client.with_request_options(hey_sdk::RequestOptions::new().no_retry());
    /// # let _ = once;
    /// # Ok(())
    /// # }
    /// ```
    #[must_use]
    pub fn with_request_options(&self, options: RequestOptions) -> Client {
        Client {
            options: self.options.and(options),
            ..self.clone()
        }
    }

    /// The options every call made through this client is sent under.
    pub fn request_options(&self) -> RequestOptions {
        self.options
    }

    /// A client like this one that sends `key` as the `Idempotency-Key` of every create made
    /// through it, exactly as given on every attempt, in place of the key the SDK would mint
    /// for each call (docs/write-consistency.md "The key."). Derive one per create: an app
    /// that queues a write mints its own key (a `UUIDv7`) at the first send, keeps it with the
    /// pending record, and sends every later try under it.
    ///
    /// A create is the `POST` of a modelled operation that is not idempotent and not unsigned;
    /// every other request goes out as it would have, without the key. The key is refused
    /// with `usage` before anything is sent when it is empty, longer than 257 characters, or
    /// holds a character outside `0x20`–`0x7E`.
    ///
    /// ```no_run
    /// # async fn run(client: hey_sdk::Client, key: String) -> Result<(), hey_sdk::Error> {
    /// let keyed = client.with_idempotency_key(&key)?;
    /// # let _ = keyed;
    /// # Ok(())
    /// # }
    /// ```
    pub fn with_idempotency_key(&self, key: impl AsRef<str>) -> Result<Client, Error> {
        let key = key.as_ref();
        if !is_idempotency_key(key.as_bytes()) {
            return Err(Error::usage(format!(
                "an Idempotency-Key is 1 to {MAX_IDEMPOTENCY_KEY_LENGTH} characters from 0x20 to 0x7E"
            )));
        }
        let key = HeaderValue::from_str(key)
            .map_err(|_| Error::usage("the Idempotency-Key is not a header value"))?;
        Ok(Client {
            idempotency_key: Some(key),
            ..self.clone()
        })
    }

    /// The `Idempotency-Key` [`Client::with_idempotency_key`] set, if any.
    pub fn idempotency_key(&self) -> Option<&str> {
        self.idempotency_key
            .as_ref()
            .and_then(|key| key.to_str().ok())
    }

    /// This client's read-your-writes tokens (docs/write-consistency.md "The jar"), shared by
    /// every client derived from it: for carrying a token to or from traffic the SDK does not
    /// send — a web view, an app's own networking, another process.
    pub fn fresh_after(&self) -> &FreshAfterJar {
        &self.shared.fresh_after
    }

    /// The linked account this client presents, or `None` for All Accounts.
    pub fn account_id(&self) -> Option<i64> {
        self.account_id
    }

    /// How many pages a walk reads before it stops.
    pub fn max_pages(&self) -> usize {
        self.shared.max_pages
    }

    /// Sends one storage hop — the attachment bytes to the storage service the direct upload
    /// named, or a hop of a blob read — bounded by phase rather than by the client's timeout
    /// (see the `storage` module): on the storage client the SDK ships beside its own, or on
    /// the caller's [`HttpClient`] when one was supplied. It carries no credentials of its
    /// own; those go on per request. The answer's body comes back unread, held to the stall
    /// bound.
    pub(crate) async fn send_to_storage(
        &self,
        request: Request<Bytes>,
        hop: &Hop<'_>,
    ) -> Result<HttpResponse<Body>, Error> {
        self.shared
            .storage
            .send(self.shared.http.as_ref(), request, hop)
            .await
    }

    /// Starts a request for one of the modelled routes. Generated service methods call
    /// this; reach for it directly only to add headers or query parameters they do not
    /// expose.
    pub fn operation(&self, route: &'static Route, params: &[&dyn Display]) -> Operation {
        Operation::for_route(route, params)
    }

    /// Starts a request for a path the model does not cover. The path is relative to the
    /// base URL and gets the same credentials, `.json` suffix, account scope and retry
    /// treatment as a modelled one.
    pub fn request(&self, method: Method, path: impl Into<String>) -> Operation {
        Operation::raw(method, path.into())
    }

    /// Sends an operation and decodes its JSON body.
    ///
    /// A route whose work is done once HEY answers a success ([`Route::lenient_success`]) —
    /// a message HEY has delivered — answers what an empty JSON object decodes to when a 2xx
    /// body is empty, cannot be read or does not decode, rather than an error.
    pub async fn send<T: DeserializeOwned>(&self, operation: Operation) -> Result<T, Error> {
        let label = operation.label().to_string();
        let lenient = lenient_success(&operation);
        let response = self.execute(operation).await?;
        match response.json() {
            Ok(value) => Ok(value),
            Err(error) if lenient && response.status.is_success() => {
                serde_json::from_slice(b"{}").map_err(|_| error.about(&label))
            }
            Err(error) => Err(error.about(&label)),
        }
    }

    /// Sends an operation whose answer carries no body worth reading.
    ///
    /// A 302 or 303 the operation captured ([`Operation::capture_redirects`]) answers `Ok`
    /// here, whatever it points to, and is not a confirmed write: HEY answers a write it turned
    /// away with a 302 or 303 too (an account guard sends a browser's write to an account page
    /// before it runs). Use the service's own convenience, which declares the answer that is
    /// its success, or send with [`Client::send_form`] or [`Client::execute`] and check the
    /// `Location` against where the write's success points.
    pub async fn send_unit(&self, operation: Operation) -> Result<(), Error> {
        self.execute(operation).await.map(|_| ())
    }

    /// Sends an operation and reads its body as text: the HTML page a route serves no
    /// JSON for.
    ///
    /// A request whose success answer could not be read ([`Response::body_error`]) answers
    /// that error, since the text asked for never arrived; [`Client::send_unit`] and
    /// [`Client::execute`] answer it as the success it was.
    pub async fn send_text(&self, operation: Operation) -> Result<String, Error> {
        let response = self.execute(operation).await?;
        match &response.body_error {
            Some(UnreadBody(unread)) => {
                Err(response.keyed(Error::unread_body(response.status.as_u16(), unread)))
            }
            None => Ok(String::from_utf8_lossy(&response.body).into_owned()),
        }
    }

    /// Sends an operation that answers a status meaning "nothing there" with `None`.
    pub async fn send_optional<T: DeserializeOwned>(
        &self,
        operation: Operation,
    ) -> Result<Option<T>, Error> {
        let label = operation.label().to_string();
        let response = self.execute(operation).await?;
        if response.empty {
            Ok(None)
        } else {
            response
                .json()
                .map(Some)
                .map_err(|error| error.about(&label))
        }
    }

    /// Sends a paginated read and keeps the cursor HEY answered with.
    pub async fn send_page<T: DeserializeOwned>(
        &self,
        operation: Operation,
    ) -> Result<Page<T>, Error> {
        let label = operation.label().to_string();
        let info = operation.info.clone();
        let route = operation.route;
        let response = self.execute(operation).await?;
        let value = response.json().map_err(|error| error.about(&label))?;
        Ok(Page::new(value, &response, info, route))
    }

    /// Reads the page after the given one, or `None` when HEY named no next page. A
    /// `Link` header pointing off the HEY origin is refused rather than followed. The read
    /// announces itself as the operation the first page came from, so a whole walk shows
    /// up as one thing rather than as a list read followed by anonymous requests, and it
    /// is resent under that operation's retry policy.
    pub async fn next_page<T: DeserializeOwned>(
        &self,
        page: &Page<T>,
    ) -> Result<Option<Page<T>>, Error> {
        match page.next_url() {
            None => Ok(None),
            Some(next) if !is_same_origin(next, &self.shared.base_url) => Err(Error::usage(
                format!("pagination Link header points to a different origin: {next}"),
            )),
            Some(next) => {
                let mut operation = Operation::at(Method::GET, next.clone());
                operation.info(page.info().clone());
                operation.route = page.route();
                self.send_page(operation).await.map(Some)
            }
        }
    }

    /// Reads every page after the first, calling `visit` with each one. Stops early when
    /// `visit` answers `false`. A walk that reaches the client's page limit with pages
    /// still to read stops there and says so, as [`Error::pagination_capped`]: the pages
    /// visited stand, and the caller knows they were not all of them.
    pub async fn each_page<T: DeserializeOwned>(
        &self,
        first: Page<T>,
        mut visit: impl FnMut(&Page<T>) -> bool,
    ) -> Result<(), Error> {
        self.within_limit(Box::pin(async move {
            let mut page = first;
            let mut count = 1;
            while visit(&page) {
                if !page.has_next() {
                    break;
                }
                if count >= self.shared.max_pages {
                    return Err(Error::pagination_capped(self.shared.max_pages));
                }
                match self.next_page(&page).await? {
                    Some(next) => page = next,
                    None => break,
                }
                count += 1;
            }
            Ok(())
        }))
        .await
    }

    /// Sends an operation: asks the hooks whether it may run, applies credentials and
    /// account scope, retries transient failures when the operation is idempotent,
    /// resends once after a refreshed 401, and answers a cached body on 304. Non-2xx
    /// statuses become errors unless the operation treats them as empty.
    pub async fn execute(&self, operation: Operation) -> Result<Response, Error> {
        let deadline = self.deadline();
        let span = span_for(&operation);
        let changes_default_sender = operation
            .route
            .is_some_and(|route| route.id == crate::generated::routes::UPDATE_DEFAULT_SENDER.id);
        let sent = SentKey::default();
        let response = span
            .wrap(self.instrument(
                &operation,
                deadline,
                &sent,
                self.dispatch(&operation, &span, &sent),
            ))
            .await?;
        if changes_default_sender && response.status.is_success() {
            self.shared
                .default_sender_changes
                .fetch_add(1, Ordering::SeqCst);
        }
        Ok(response)
    }

    /// Sends an operation and hands back the answer with its body unread, for a caller
    /// that writes it somewhere rather than holding it. Everything up to the answer is
    /// [`Client::execute`]'s doing — the gate, the credentials, the account scope, the
    /// retries, the resend after a refreshed 401 — and nothing is resent once the answer
    /// is in hand, since its bytes may already be on their way out. The deadline is the
    /// caller's to hold, so the bytes it goes on to read can be held to the same one.
    pub(crate) async fn stream(
        &self,
        operation: Operation,
        deadline: Option<Instant>,
    ) -> Result<HttpResponse<Body>, Error> {
        let span = span_for(&operation);
        let sent = SentKey::default();
        span.wrap(self.instrument(
            &operation,
            deadline,
            &sent,
            self.streamed(&operation, &span, &sent),
        ))
        .await
    }

    /// When the operation in progress has to be over: the deadline of the operation this
    /// task is already inside, when it is inside one, or else
    /// [`ClientBuilder::operation_timeout`] from now; `None` when there is no limit.
    pub(crate) fn deadline(&self) -> Option<Instant> {
        match DEADLINE.try_with(|deadline| *deadline) {
            Ok(inherited) => inherited,
            Err(_) => self
                .shared
                .operation_timeout
                .and_then(|limit| Instant::now().checked_add(limit)),
        }
    }

    /// Holds some work to [`ClientBuilder::operation_timeout`] as one operation: every
    /// request made inside it — a convenience's follow-up, a walk's later pages — shares
    /// the one deadline rather than starting a limit of its own.
    pub(crate) async fn within_limit<T>(
        &self,
        work: impl Future<Output = Result<T, Error>>,
    ) -> Result<T, Error> {
        let deadline = self.deadline();
        DEADLINE
            .scope(deadline, self.within_deadline(deadline, work))
            .await
    }

    /// Holds some work to a deadline. Past it the work is dropped where it stands — which
    /// is what makes the guards report the ends they owe, and the resilience layer give
    /// back what the operation held — and the caller gets a network error naming the
    /// limit.
    pub(crate) async fn within_deadline<T>(
        &self,
        deadline: Option<Instant>,
        work: impl Future<Output = Result<T, Error>>,
    ) -> Result<T, Error> {
        match (deadline, self.shared.operation_timeout) {
            (Some(deadline), Some(limit)) => {
                match tokio::time::timeout_at(deadline.into(), work).await {
                    Ok(outcome) => outcome,
                    Err(_) => Err(Error::timed_out(limit)),
                }
            }
            _ => work.await,
        }
    }

    /// Runs some work as one operation: the gate, the span, the start, and the end with
    /// the work's outcome. For a hand-written convenience whose answer is not what HEY
    /// answered — a changes feed's 409 that comes back as a full-sync answer, a refusal
    /// reworded from the body it arrived in — so that the hooks hear the operation end the
    /// way the caller sees it. The sends inside are marked [`Operation::quiet`], which
    /// leaves the request hooks firing for each one and announces no operation of their
    /// own; a quiet send made in here records its answer on this operation's span.
    ///
    /// The work is held to the one deadline [`Client::execute`] would hold it to, and
    /// every send inside inherits that deadline rather than starting one of its own, so an
    /// operation that runs out of time ends with the same [`Error::timed_out`] whichever
    /// side notices first.
    pub(crate) async fn as_operation<T>(
        &self,
        info: &OperationInfo,
        work: impl Future<Output = Result<T, Error>>,
    ) -> Result<T, Error> {
        let deadline = self.deadline();
        let span = OperationSpan::announced(info);
        span.wrap(ENCLOSING.scope(
            span.clone(),
            DEADLINE.scope(
                deadline,
                self.announced(info, deadline, &SentKey::default(), work),
            ),
        ))
        .await
    }

    /// Runs one operation inside the hook lifecycle every call shares. A quiet operation is
    /// one request inside another and skips that lifecycle — see [`Operation::quiet`].
    /// The `tracing` span around all of this is the caller's to put on, so that the gate and
    /// the end hook are inside it too.
    ///
    /// `sent` is the key the operation's create last went out with, read when the deadline
    /// drops the work: a create that may have happened fails as a keyed create, not as a
    /// network error a caller would answer by sending it again.
    async fn instrument<T>(
        &self,
        operation: &Operation,
        deadline: Option<Instant>,
        sent: &SentKey,
        work: impl Future<Output = Result<T, Error>>,
    ) -> Result<T, Error> {
        if operation.quiet {
            self.within_deadline(deadline, work)
                .await
                .map_err(|error| sent.decorate(error))
        } else {
            self.announced(&operation.info, deadline, sent, work).await
        }
    }

    /// The hook lifecycle itself: the gate, the start, the work, and the end with how the
    /// work went.
    ///
    /// The deadline is applied in here, to the gate and to the work, so that the hooks hear
    /// an operation that ran out of time end with the same [`Error::timed_out`] the caller
    /// gets. The end is reported from a drop guard rather than after the await all the
    /// same, because the await may never return: a caller's own `tokio::time::timeout` or
    /// `select!` can drop the future mid-flight, and a start with no end leaves the
    /// bulkhead a permit short and the circuit breaker a call short for the life of the
    /// client. Dropped that way, the operation ends as [`Error::cancelled`].
    async fn announced<T>(
        &self,
        info: &OperationInfo,
        deadline: Option<Instant>,
        sent: &SentKey,
        work: impl Future<Output = Result<T, Error>>,
    ) -> Result<T, Error> {
        let hooks = &self.shared.hooks;
        self.within_deadline(deadline, hooks.on_operation_gate(info))
            .await?;

        let mut running = Running {
            hooks,
            info,
            state: Some(hooks.on_operation_start(info)),
            started: Instant::now(),
        };
        let outcome = self
            .within_deadline(deadline, work)
            .await
            .map_err(|error| sent.decorate(error));
        running.finished(outcome.as_ref().map(|_| ()));
        outcome
    }

    /// Reads the answer the retry loop settled on, and tells the hooks how it turned out
    /// once its body has been dealt with.
    async fn dispatch(
        &self,
        operation: &Operation,
        span: &OperationSpan,
        sent: &SentKey,
    ) -> Result<Response, Error> {
        let url = self.url_for(operation)?;
        let bound = self.buffer_bound(operation);
        let mut call = self.call_for(operation, sent);
        let mut answered = match self.attempt(operation, &url, Some(bound), &mut call).await {
            Ok(answered) => answered,
            Err(error) => return Err(Client::keyed_error(&call, error)),
        };
        let status = answered.response.status();
        span.answered(status, request_id(answered.response.headers()));
        let freshness = self.freshness_of(&answered.url, answered.response.headers());
        let finished = self
            .finish(
                operation,
                &url,
                answered.url,
                answered.redirected,
                answered.response,
                answered.cached,
            )
            .await
            .and_then(|response| {
                self.confirm(operation, freshness, status, response.status)
                    .map(|()| response)
            })
            .map(|response| Response {
                idempotency_key: call
                    .key
                    .as_ref()
                    .and_then(|key| key.to_str().ok())
                    .map(str::to_string),
                ..response
            })
            .map_err(|error| Client::keyed_error(&call, error));
        answered.sending.end(&RequestResult {
            status: Some(status),
            duration: answered.duration,
            error: finished.as_ref().err(),
            from_cache: finished.as_ref().is_ok_and(|response| response.from_cache),
            retryable: answered.retryable,
            retry_after: answered.retry_after,
        });
        finished
    }

    /// Hands the answer over unread, once its status says there is a body worth reading.
    async fn streamed(
        &self,
        operation: &Operation,
        span: &OperationSpan,
        sent: &SentKey,
    ) -> Result<HttpResponse<Body>, Error> {
        let url = self.url_for(operation)?;
        let mut call = self.call_for(operation, sent);
        let mut answered = match self.attempt(operation, &url, None, &mut call).await {
            Ok(answered) => answered,
            Err(error) => return Err(Client::keyed_error(&call, error)),
        };
        let status = answered.response.status();
        span.answered(status, request_id(answered.response.headers()));
        let freshness = self.freshness_of(&answered.url, answered.response.headers());
        let failure = if status.is_success() {
            self.confirm(operation, freshness, status, status).err()
        } else {
            Some(Error::from_response(
                status,
                &operation.method,
                answered.response.headers(),
                &[],
            ))
        }
        .map(|error| Client::keyed_error(&call, error));
        answered.sending.end(&RequestResult {
            status: Some(status),
            duration: answered.duration,
            error: failure.as_ref(),
            from_cache: false,
            retryable: answered.retryable,
            retry_after: answered.retry_after,
        });
        match failure {
            Some(error) => Err(error),
            None => Ok(answered.response),
        }
    }

    /// What the retry loop may spend on one operation. A modelled route brings its own
    /// policy from the model — how many sends it gets in all, which statuses earn another,
    /// and how long the first wait is — and the client's settings only make that gentler:
    /// [`ClientBuilder::max_retries`] caps the sends, [`ClientBuilder::base_delay`] holds
    /// the wait up and [`ClientBuilder::max_delay`] holds it down. A route the model gives
    /// no policy is sent once. A path the caller wrote has no policy to bring, so it runs
    /// on the client's settings alone. Whether the call may spend it is decided at each
    /// failure ([`Client::resendable`]): an operation that is not idempotent is sent once
    /// unless it is a create keyed to an origin that honours keys, and every operation of a
    /// client made with [`RequestOptions::no_retry`] is sent once.
    fn budget(&self, operation: &Operation) -> Budget {
        let shared = &self.shared;
        let ceiling = shared.max_retries.saturating_add(1);
        let (attempts, retry_on, delay) = match operation.route.map(|route| &route.retry) {
            Some(policy) if policy.max > 0 => (
                policy.max.min(ceiling),
                policy.retry_on,
                Duration::from_millis(policy.base_delay_ms)
                    .max(shared.base_delay.unwrap_or(Duration::ZERO)),
            ),
            Some(_) => (1, &[][..], DEFAULT_BASE_DELAY),
            None => (
                ceiling,
                RETRYABLE_STATUSES,
                shared.base_delay.unwrap_or(DEFAULT_BASE_DELAY),
            ),
        };
        Budget {
            attempts,
            retry_on,
            delay: delay.min(shared.max_delay),
        }
    }

    /// Sends the operation as many times as its retry budget and HEY's answers call for,
    /// and hands back the answer it stopped on with the body still unread. `bound` is what
    /// the answer's body will be read whole up to, or `None` when it is streamed out.
    #[allow(clippy::too_many_lines)] // one loop, read as one: every way out of an attempt is in view
    async fn attempt(
        &self,
        operation: &Operation,
        url: &Url,
        bound: Option<usize>,
        call: &mut Call<'_>,
    ) -> Result<Answered, Error> {
        let hooks = &self.shared.hooks;
        let budget = self.budget(operation);
        let mut attempts = budget.attempts;
        let mut attempt = 1;
        let mut delay = budget.delay;
        let mut refreshed = false;
        // Looked up once and carried across the attempts: a resend would find the same
        // entry, and the cache the SDK ships reads it off disk.
        let mut cached = None;

        loop {
            // Signed and counted under the read half of the refresh lock, so no refresh
            // lands between the two: the counts say exactly which credentials went out. An
            // unsigned request carries no credentials for a refresh to change, and does not
            // wait its turn: a refresh that trades its token through this same client sends
            // one from inside the write half.
            let (mut request, signed) = if unsigned(operation) {
                self.prepare(operation, url, &mut cached).await?
            } else {
                let _no_refresh = self.shared.refreshing.read().await;
                self.prepare(operation, url, &mut cached).await?
            };
            if self.attaches_tokens(operation, url) {
                self.shared.fresh_after.attach_to(request.headers_mut());
            }
            if let Some(key) = &call.key {
                request.headers_mut().insert(IDEMPOTENCY_KEY, key.clone());
            }
            // From here the request may reach HEY, so a deadline that ends the call answers
            // as this key's create.
            if call.creates {
                call.sent.record(call.key.as_ref());
            }
            let mut sending = Sending::start(
                hooks.clone(),
                RequestInfo {
                    method: operation.method.clone(),
                    url: url.clone(),
                    attempt,
                },
            );
            let started = Instant::now();
            // The attempt span closes here, before any refresh or backoff: it is the send.
            let sent = {
                let span = AttemptSpan::new(attempt);
                let sent = span
                    .wrap(self.transmit(operation, url.clone(), request, bound))
                    .await;
                if let Ok(received) = &sent {
                    span.answered(received.response.status());
                }
                sent
            };
            let duration = started.elapsed();

            match sent {
                Err(error) => {
                    sending.end(&RequestResult {
                        status: None,
                        duration,
                        error: Some(&error),
                        from_cache: false,
                        retryable: true,
                        retry_after: None,
                    });
                    let mut resend = self.resendable(operation, call) && attempt < attempts;
                    // A create's lost answer, on an origin not yet known to honour keys: one
                    // probe finds out whether resending under the same key is safe.
                    if !resend && self.probes(operation, call, &error, attempt, attempts) {
                        call.probed = true;
                        self.probe().await;
                        resend = self.resendable(operation, call);
                    }
                    if resend {
                        crate::trace::debug!(operation = label(operation), attempt, error = %error.code(), "request failed, retrying");
                        hooks.on_retry(&sending.info, attempt + 1, &error);
                        self.wait(delay).await;
                        delay = self.next_delay(delay);
                        attempt += 1;
                    } else {
                        return Err(error);
                    }
                }
                Ok(mut received) => {
                    let status = received.response.status();
                    // A keyed create's refusal is read from its body's `code`, which is kept
                    // for the error the answer may still become.
                    let refusal = if call.key.is_some()
                        && matches!(status, StatusCode::BAD_REQUEST | StatusCode::CONFLICT)
                    {
                        let body = std::mem::replace(received.response.body_mut(), Body::empty());
                        let bytes = read_prefix(body, crate::error::MAX_ERROR_BODY_BYTES)
                            .await
                            .unwrap_or_default();
                        let code = error_body_code(&bytes);
                        *received.response.body_mut() = Body::from(bytes);
                        code
                    } else {
                        None
                    };
                    let in_progress = status == StatusCode::CONFLICT
                        && refusal.as_deref() == Some(REFUSAL_IN_PROGRESS);
                    // An open-world create is never resent, not even without its key.
                    let unsupported = status == StatusCode::BAD_REQUEST
                        && call.minted
                        && !call.open_world
                        && call.key.is_some()
                        && refusal.as_deref() == Some(REFUSAL_UNSUPPORTED);
                    let retryable = budget.retry_on.contains(&status.as_u16()) || in_progress;
                    let retry_after = retry_after_asked(retryable, received.response.headers());
                    // A 401 from a hop that carried no credentials rejected none of HEY's:
                    // there is nothing to refresh, and nothing a resend would change.
                    let renewed = status == StatusCode::UNAUTHORIZED
                        && received.authenticated
                        && !refreshed
                        && self
                            .refresh_credentials(signed.under, signed.bearer.clone())
                            .await;
                    // A followed redirect is a read's alone (`follows_redirects`), so a 401
                    // here is never a hop of a write that already went through.
                    if renewed {
                        let cause = Error::auth("Token refreshed").retryable();
                        sending.end(&RequestResult {
                            status: Some(status),
                            duration,
                            error: Some(&cause),
                            from_cache: false,
                            retryable,
                            retry_after,
                        });
                        crate::trace::debug!(
                            operation = label(operation),
                            "credentials refreshed, resending"
                        );
                        hooks.on_retry(&sending.info, attempt + 1, &cause);
                        refreshed = true;
                        attempt += 1;
                        attempts = attempts.max(attempt);
                    } else if unsupported {
                        // A server that refuses keys outright took nothing: the create goes
                        // once more without the key the SDK minted, and is never resent after.
                        let cause = Error::from_response(
                            status,
                            &operation.method,
                            received.response.headers(),
                            &[],
                        );
                        sending.end(&RequestResult {
                            status: Some(status),
                            duration,
                            error: Some(&cause),
                            from_cache: false,
                            retryable,
                            retry_after,
                        });
                        crate::trace::debug!(
                            operation = label(operation),
                            "idempotency key refused, resending without it"
                        );
                        hooks.on_retry(&sending.info, attempt + 1, &cause);
                        call.key = None;
                        call.sent.drop_key();
                        attempt += 1;
                        attempts = attempts.max(attempt);
                    } else if retryable
                        && self.resendable(operation, call)
                        && attempt < attempts
                        && !past_ceiling(retry_after)
                    {
                        let cause = Error::from_response(
                            status,
                            &operation.method,
                            received.response.headers(),
                            &[],
                        );
                        sending.end(&RequestResult {
                            status: Some(status),
                            duration,
                            error: Some(&cause),
                            from_cache: false,
                            retryable,
                            retry_after,
                        });
                        crate::trace::debug!(operation = label(operation), attempt, %status, "retryable status, retrying");
                        hooks.on_retry(&sending.info, attempt + 1, &cause);
                        // A `Retry-After` on any status that earns a resend: a 503 says how
                        // long the outage is expected to last as plainly as a 429 says how
                        // long to back off. One that asks for nothing, or that could not be
                        // read, leaves the backoff to decide.
                        match retry_after {
                            Some(seconds) if seconds > 0 => {
                                self.wait_as_asked(Duration::from_secs(seconds)).await;
                            }
                            _ => self.wait(delay).await,
                        }
                        delay = self.next_delay(delay);
                        attempt += 1;
                    } else {
                        // An answer reached through a redirect is another resource's: the
                        // entry looked up for the URL asked for neither satisfies its 304
                        // nor takes its body.
                        let cached = if received.redirected {
                            None
                        } else {
                            cached.take()
                        };
                        return Ok(Answered {
                            url: received.url,
                            response: received.response,
                            redirected: received.redirected,
                            cached,
                            sending,
                            duration,
                            retryable,
                            retry_after,
                        });
                    }
                }
            }
        }
    }

    /// Answers a 401 with fresh credentials, once for all the requests the stale ones
    /// earned it on. Refreshes go one at a time, and a request that was signed before the
    /// last refresh is simply resent: the credentials it will pick up are already the new
    /// ones, and asking the token endpoint again would only spend a round trip — or, with
    /// a rotating refresh token, burn the one just issued. A refresh that fails is shared
    /// the same way: every request signed with the credentials it could not renew takes
    /// the failure as its answer rather than refreshing again, since its credentials are
    /// the very ones the token endpoint just declined to renew, so an outage there costs
    /// one call per set of credentials rather than one per request. Only a request signed
    /// after the failure asks again: its 401 is news.
    ///
    /// A renewal the provider made of its own accord is a refresh too. Before the SDK's own
    /// bearer strategy is asked to refresh, it is asked what it would sign with now, and a
    /// token other than the `rejected` one — the bearer the 401 came back on — is a renewal
    /// already made: the counts move as for a refresh, the request is resent with it, and
    /// the provider is not asked, since a refresh token it was just issued would be spent
    /// again over the top of the token it issued. Only a token the provider would still sign
    /// with is refreshed. A provider that cannot hand over a token at all when asked is
    /// taken as the refresh failing, shared like any other failure, and its refresh is not
    /// asked for on top. A strategy of the caller's leaves no `rejected` bearer and is asked
    /// outright.
    ///
    /// The refresh runs on a task of its own, which holds the turn, so a caller that gives
    /// up waiting — its [`ClientBuilder::operation_timeout`] running out, say — does not
    /// abandon a refresh the token endpoint may already have honoured: the provider still
    /// gets to keep what it was handed, the count still moves, and the next caller waits
    /// its turn rather than refreshing again over the top of it.
    /// A caller gone before its refresh got the turn does not have one started on its
    /// behalf: a queue of stale requests whose limits ran out while an earlier refresh
    /// held the turn would otherwise each refresh in turn, for nobody.
    async fn refresh_credentials(
        &self,
        signed_under: Generation,
        rejected: Option<HeaderValue>,
    ) -> bool {
        let shared = self.shared.clone();
        let interest = Interest::new();
        let wanted = interest.wanted.clone();
        let refresh = tokio::spawn(async move {
            // Every 401 gets a task and a turn of its own, and each reads the counts
            // against the generation its own request was signed under only once it holds
            // the turn — there is no refresh in flight to join, and no answer to take but
            // the one worked out here, now. So a request that came out of its signing
            // under a newer generation than a refresh running for an older one cannot be
            // handed that refresh's answer: its turn comes after, and finds the counts the
            // older refresh left, which say whether its own credentials were renewed.
            let _turn = shared.refreshing.write().await;
            if shared.refreshes.load(Ordering::Acquire) != signed_under.refreshes {
                // Renewed since the signing, by someone else's refresh or by the provider
                // on its own: resend on them.
                true
            } else if shared.refresh_runs.load(Ordering::Acquire) != signed_under.runs
                || !wanted.load(Ordering::Acquire)
            {
                // A refresh of these very credentials already ran and failed, so its
                // answer is this request's too — or the caller is gone, and a refresh
                // started now would be for nobody.
                false
            } else {
                let renewed = match rejected {
                    Some(rejected) => match shared.bearer_now().await {
                        // The provider has replaced the rejected token already: that is
                        // the renewal, and asking for another would spend it.
                        Ok(Some(now)) if now != rejected => true,
                        Ok(_) => shared.auth.refresh().await,
                        // The provider could not hand over a token at all — its own
                        // renewal failing, as often as not — so that is this refresh's
                        // answer, shared like any other, rather than a second attempt.
                        Err(_) => false,
                    },
                    None => shared.auth.refresh().await,
                };
                if renewed {
                    shared.refreshes.fetch_add(1, Ordering::AcqRel);
                    // The next signing carries the renewed token; that is this refresh,
                    // already counted, not another. No signer holds the mutex, since the
                    // write half is held here.
                    *shared.signing.lock().await = None;
                }
                shared.refresh_runs.fetch_add(1, Ordering::AcqRel);
                renewed
            }
        });
        let refreshed = refresh.await.unwrap_or(false);
        drop(interest);
        refreshed
    }

    pub(crate) fn url_for(&self, operation: &Operation) -> Result<Url, Error> {
        let mut url = if let Some(url) = &operation.url {
            url.clone()
        } else {
            let mut path = operation.path.clone();
            if operation.json_suffix {
                path = with_json_extension(&path);
            }
            self.shared.base_url.join(path.trim_start_matches('/'))?
        };
        if !operation.query.is_empty() {
            url.query_pairs_mut().extend_pairs(&operation.query);
        }
        // An unsigned request goes out as no identity at all, so there is no account of its
        // to filter to.
        if let Some(account_id) = self.account_id
            && !unsigned(operation)
            && is_same_origin(&url, &self.shared.base_url)
        {
            let others: Vec<(String, String)> = url
                .query_pairs()
                .filter(|(name, _)| name != ACCOUNT_FILTER_PARAMETER)
                .map(|(name, value)| (name.into_owned(), value.into_owned()))
                .collect();
            url.query_pairs_mut()
                .clear()
                .extend_pairs(others)
                .append_pair(ACCOUNT_FILTER_PARAMETER, &account_id.to_string());
        }
        Ok(url)
    }

    /// Builds the request for one attempt, signs it unless its route is unsigned, and looks
    /// the response cache up the first time it is asked for a key. `cached` carries the
    /// entry — or the empty stand-in that says "cacheable, nothing stored" — from one attempt
    /// to the next. A request it signs is prepared under the read half of
    /// [`Shared::refreshing`], so the counts the signing reads are those of the credentials
    /// it put on; an unsigned one carries no credentials and is prepared without it.
    async fn prepare(
        &self,
        operation: &Operation,
        url: &Url,
        cached: &mut Option<(String, CachedResponse)>,
    ) -> Result<(Request<Bytes>, Signed), Error> {
        let mut request = Request::builder()
            .method(operation.method.clone())
            .uri(url.as_str())
            .body(Bytes::new())
            .map_err(Error::from_std)?;
        let headers = request.headers_mut();
        headers.insert(USER_AGENT, header_value(&self.shared.user_agent)?);
        headers.insert(ACCEPT, HeaderValue::from_static(operation.accept));
        if let Some(body) = &operation.body {
            headers.insert(CONTENT_TYPE, header_value(&body.content_type)?);
            *request.body_mut() = body.bytes.clone();
        }
        // A route HEY takes unsigned goes out as built, whatever the client holds: the
        // strategy is not asked, so it neither signs it nor refuses it.
        let signed = if unsigned(operation) {
            Signed {
                under: self.shared.generation(),
                bearer: None,
            }
        } else {
            self.sign(&mut request).await?
        };

        let key = match self.cacheable(operation) {
            None => None,
            Some(cache) => match request
                .headers()
                .get(AUTHORIZATION)
                .and_then(|value| value.to_str().ok())
            {
                None => None,
                Some(credential) => {
                    let key = cache_key(url.as_str(), credential);
                    if cached.as_ref().is_none_or(|(held, _)| *held != key) {
                        *cached = self.look_up(cache, &key).await;
                    }
                    Some(key)
                }
            },
        };
        // A refreshed credential gives the read a new key, and whatever was held under the
        // old one belongs to somebody else's reading.
        if key.is_none() {
            *cached = None;
        }
        if let Some((_, entry)) = cached.as_ref()
            && !entry.etag.is_empty()
        {
            let validator = header_value(&entry.etag)?;
            request.headers_mut().insert(IF_NONE_MATCH, validator);
        }
        Ok((request, signed))
    }

    /// Puts the credentials on a request and says what it went out under: the strategy is
    /// asked, its answer compared with the last, and the counts read, all under
    /// [`Shared::signing`], so no other signing comes between the taking of the token and
    /// the counts it is recorded against. A bearer the SDK's own strategy put on that is
    /// not the one it last put on is a renewal the provider made on its own, and moves the
    /// counts before they are read: the request goes out under the renewed credentials, and
    /// every request signed with the old bearer is resent rather than refreshed.
    async fn sign(&self, request: &mut Request<Bytes>) -> Result<Signed, Error> {
        let mut last = self.shared.signing.lock().await;
        self.shared.auth.authenticate(request).await?;
        let bearer = if self.shared.bearer_auth {
            request.headers().get(AUTHORIZATION).cloned()
        } else {
            None
        };
        if let Some(now) = &bearer {
            if last.as_ref().is_some_and(|before| before != now) {
                // A renewal that ran to an answer, as much as a refresh that did.
                self.shared.refreshes.fetch_add(1, Ordering::AcqRel);
                self.shared.refresh_runs.fetch_add(1, Ordering::AcqRel);
            }
            *last = Some(now.clone());
        }
        Ok(Signed {
            under: self.shared.generation(),
            bearer,
        })
    }

    /// Keeps a success for the next read to revalidate, or drops what was held for it: a
    /// success that cannot be revalidated — an empty answer, or one with no validator — has
    /// replaced what was held, so the old entry goes rather than being sent back as a
    /// validator a later 304 would answer with it.
    async fn remember(
        &self,
        operation: &Operation,
        cached: Option<(String, CachedResponse)>,
        headers: &HeaderMap,
        body: &Bytes,
        empty: bool,
    ) {
        if let (Some((key, held)), Some(cache)) = (cached, self.cacheable(operation)) {
            match headers.get("etag").and_then(|value| value.to_str().ok()) {
                Some(etag) if !empty => {
                    cache_set(
                        cache,
                        &key,
                        CachedResponse {
                            etag: etag.to_string(),
                            body: body.clone(),
                            headers: storable_headers(headers),
                        },
                    )
                    .await;
                }
                _ if !held.etag.is_empty() => cache_invalidate(cache, &key).await,
                _ => {}
            }
        }
    }

    /// What the cache holds for a key, as the attempt should carry it: the stored entry, an
    /// empty stand-in when there is nothing stored, and nothing at all when what is stored
    /// is longer than the client would hold — which is thrown away on the way past.
    async fn look_up(
        &self,
        cache: &Arc<dyn ResponseCache>,
        key: &str,
    ) -> Option<(String, CachedResponse)> {
        match cache_get(cache, key).await {
            Some(entry) if entry.body.len() <= self.shared.max_response_body_bytes => {
                Some((key.to_string(), entry))
            }
            Some(_) => {
                cache_invalidate(cache, key).await;
                None
            }
            None => Some((
                key.to_string(),
                CachedResponse {
                    etag: String::new(),
                    body: Bytes::new(),
                    headers: HeaderMap::new(),
                },
            )),
        }
    }

    /// The cache the operation reads and writes, when there is one to use. Cached bodies
    /// are held per identity, so a request that goes out without credentials — an
    /// [`AuthStrategy`] that signs some other way, or none at all — is not cached: there
    /// would be nothing to tell one caller's copy from another's.
    fn cacheable(&self, operation: &Operation) -> Option<&Arc<dyn ResponseCache>> {
        if !operation.no_cache
            && !self.options.no_cache
            && operation.method == Method::GET
            && operation.accept == "application/json"
        {
            self.shared.cache.as_ref()
        } else {
            None
        }
    }

    /// Sends one request and follows the redirects it is answered with, up to
    /// [`MAX_REDIRECTS`] hops, unless the operation is one that takes the redirect for its
    /// answer or its route follows none. Hands back the answer with the URL it came from,
    /// whether a redirect was followed on the way, and whether the hop it came from carried
    /// the credentials — which an unsigned request never does.
    ///
    /// Credentials stay on the origin they were meant for: a hop to another origin goes out
    /// without the `Authorization`, the way a browser would send it, which is how a blob
    /// request ends up at the storage service without HEY's token. Only a read is followed:
    /// a write's redirect is its answer.
    async fn transmit(
        &self,
        operation: &Operation,
        mut url: Url,
        mut request: Request<Bytes>,
        bound: Option<usize>,
    ) -> Result<Received, Error> {
        let mut hops = 0;
        let mut authenticated = !unsigned(operation);
        // A blob read's hops are storage hops, bounded by phase rather than by the client's
        // timeout; those to HEY's origin, until a hop leaves it, keep that timeout until HEY
        // answers.
        let mut to_hey = true;
        loop {
            let outgoing = (
                request.method().clone(),
                request.headers().clone(),
                request.body().clone(),
            );
            let mut response = if operation.storage {
                let origin = url.origin().ascii_serialization();
                let hop = Hop {
                    transfer: Transfer::Download,
                    to_hey,
                    origin: &origin,
                };
                // Boxed: the storage send is the larger future, and only blob reads take it.
                Box::pin(self.send_to_storage(request, &hop)).await?
            } else {
                self.shared.http.send(request).await?
            };
            // Every answer from the API origin is read for what it leaves the next call,
            // before anything else looks at it: a hop off the origin leaves nothing.
            if is_same_origin(&url, &self.shared.base_url) {
                self.observe(operation, &response);
            }
            // A hop from https down to plain http is never taken, on any hop of the chain: a
            // 307 or 308 would resend the body in the clear. The 3xx is the answer, an error
            // carrying its status, as for a route that follows no redirect, and its body goes
            // unread, so a stalled or cut-off one cannot stand in for that answer.
            let target = if operation.capture_redirects || !follows_redirects(operation) {
                None
            } else {
                redirect_target(&url, &response)
            };
            let downgrade = target.as_ref().is_some_and(|next| is_downgrade(&url, next));
            // A blob read that has left HEY's origin is at the storage service HEY signed it
            // to, and goes no further (basecamp-sdk#809): a redirect from there is the
            // answer, as a downgrade is, and its Location is never asked.
            let off_storage = operation.storage && !to_hey && target.is_some();
            if downgrade || off_storage {
                *response.body_mut() = Body::empty();
            }
            let next = target.filter(|_| !downgrade && !off_storage);
            match next {
                None => {
                    // A blob's answer is not handed on until its first byte is in: a body
                    // that stalls before one fails this send, inside the retry loop, which
                    // sends it again as it would a stall before the answer. After a byte, a
                    // failure is the read's own and is never resent. A body to be read whole
                    // that declares more than the read holds is not waited on: the read
                    // refuses it on that length at once.
                    let declared_past = bound.is_some_and(|bound| {
                        response
                            .body()
                            .content_length()
                            .is_some_and(|length| length > bound as u64)
                    });
                    if operation.storage && response.status().is_success() && !declared_past {
                        response = Box::pin(with_first_piece(response)).await?;
                    }
                    return Ok(Received {
                        url,
                        response,
                        redirected: hops > 0,
                        authenticated,
                    });
                }
                Some(_) if hops == MAX_REDIRECTS => {
                    return Err(Error::new(
                        ErrorCode::Network,
                        format!(
                            "{} redirected more than {MAX_REDIRECTS} times",
                            operation.label()
                        ),
                    )
                    .retryable());
                }
                Some(next) => {
                    require_secure_endpoint_or(&next, self.plain_http_to())?;
                    // The credentials come off on the way to another origin and do not go
                    // back on for a hop that returns: from here on nothing is signed.
                    if !is_same_origin(&next, &url) {
                        authenticated = false;
                        to_hey = false;
                    }
                    request = redirected(outgoing, &url, &next)?;
                    url = next;
                    hops += 1;
                    // A hop that stays on the API origin carries the jar's tokens as they
                    // are now, not as the request before it did: the answer it left may
                    // have brought one, and a read carries every live token.
                    if to_hey && self.attaches_tokens(operation, &url) {
                        self.shared.fresh_after.reattach_to(request.headers_mut());
                    }
                }
            }
        }
    }

    /// The most of an answer to this operation the client will hold. An answer it asked
    /// for as a document it goes on to parse is held to the configured cap; anything else
    /// — a blob, an export, whatever a form request answered — to the fixed
    /// [`MAX_RESPONSE_BODY_BYTES`]. What the server labels the answer does not come into
    /// it: a JSON body sent as a PNG is still capped, and an attachment that turns out to
    /// be text is still not.
    fn buffer_bound(&self, operation: &Operation) -> usize {
        if is_parsed(operation.accept) {
            self.shared.max_response_body_bytes
        } else {
            MAX_RESPONSE_BODY_BYTES
        }
    }

    /// Answers a 304 from the entry the request went out conditional on. The 304 answers
    /// the page as it was first read — the stored headers, updated by what the 304 carried
    /// (RFC 9111 §4.3.4) — and the entry keeps the update.
    async fn answer_not_modified(
        &self,
        operation: &Operation,
        cached: Option<(String, CachedResponse)>,
        not_modified: &HeaderMap,
        final_url: Url,
    ) -> Result<Response, Error> {
        match cached {
            Some((key, entry)) if !entry.etag.is_empty() => {
                let headers = revalidated_headers(&entry.headers, not_modified);
                if let Some(cache) = self.cacheable(operation) {
                    let etag = not_modified
                        .get("etag")
                        .and_then(|value| value.to_str().ok())
                        .filter(|etag| !etag.is_empty())
                        .map_or_else(|| entry.etag.clone(), str::to_string);
                    cache_revalidate(cache, &key, entry.etag, etag, storable_headers(&headers))
                        .await;
                }
                Ok(Response {
                    status: StatusCode::OK,
                    headers,
                    body: entry.body,
                    url: final_url,
                    from_cache: true,
                    empty: false,
                    body_error: None,
                    idempotency_key: None,
                })
            }
            _ => Err(Error::api(
                304,
                "304 received but no cached response available",
            )),
        }
    }

    async fn finish(
        &self,
        operation: &Operation,
        url: &Url,
        final_url: Url,
        redirected: bool,
        response: HttpResponse<Body>,
        cached: Option<(String, CachedResponse)>,
    ) -> Result<Response, Error> {
        let status = response.status();
        let headers = response.headers().clone();

        if status == StatusCode::NOT_MODIFIED {
            return self
                .answer_not_modified(operation, cached, &headers, final_url)
                .await;
        }

        // A redirect the route takes for its answer is answered by its status and Location,
        // so its body goes unread: one cut off or past the cap would otherwise report a write
        // that went through as failed, and an undo sent again calls back the next held message.
        if answered_redirect(operation, status) {
            return Ok(Response::unread_redirect(status, headers, final_url));
        }

        // A route that follows no redirect takes the 3xx for its answer, an error with its
        // status, and reads nothing it carries: the body is no answer to the request.
        if refused_redirect(operation, status) {
            return Err(Error::from_response(
                status,
                &operation.method,
                &headers,
                &[],
            ));
        }

        let bound = self.buffer_bound(operation);
        // A failure's body is diagnostic: its first MAX_ERROR_BODY_BYTES are read, and the
        // rest is never waited on, so a refusal that streams on is still its status's error.
        // A client bound below that refuses a body past it, as it does a success's.
        let read = if status.is_success() || bound < crate::error::MAX_ERROR_BODY_BYTES {
            read_body(response.into_body(), bound, &operation.method, url.path()).await
        } else {
            read_prefix(response.into_body(), crate::error::MAX_ERROR_BODY_BYTES).await
        };
        let body = match read {
            Ok(body) => body,
            // A route whose work is done once HEY answers a success reads a 2xx body it
            // could not hold as no body at all: the write went through either way.
            Err(_) if status.is_success() && lenient_success(operation) => Bytes::new(),
            // A write to a path the model does not cover has taken effect once HEY answers a
            // success, so a body lost after it is the success with the loss attached.
            Err(refusal) if status.is_success() && raw_write(operation) => {
                crate::trace::warning!(
                    operation = label(operation),
                    status = status.as_u16(),
                    reason = if refusal.is_response_too_large() {
                        "too_large"
                    } else {
                        "network"
                    },
                    "success answer could not be read; the request took effect"
                );
                return Ok(Response {
                    status,
                    headers,
                    body: Bytes::new(),
                    url: final_url,
                    from_cache: false,
                    empty: false,
                    body_error: Some(UnreadBody(Arc::new(refusal.not_retryable()))),
                    idempotency_key: None,
                });
            }
            Err(refusal) if status.is_success() => return Err(refusal),
            // The status is what matters about a failure, and a body the client would not
            // read is no reason to lose it.
            Err(refusal) => {
                return Err(
                    Error::from_response(status, &operation.method, &headers, &[])
                        .refusing(refusal),
                );
            }
        };

        if status.is_success() {
            // A success the route lists as empty (a 204 for a day with no journal entry) is
            // "nothing there", not a body to decode, and nothing to hold for a later 304.
            let empty = operation.empty_on.contains(&status.as_u16());
            // A stale answer is handed back but never stored, and what was held stays: the
            // next read revalidates the fresher entry, not this one.
            if Freshness::of(&headers) != Freshness::Stale {
                self.remember(operation, cached, &headers, &body, empty)
                    .await;
            }
            Ok(Response {
                status,
                headers,
                body,
                url: final_url,
                from_cache: false,
                empty,
                body_error: None,
                idempotency_key: None,
            })
        } else if operation.empty_on.contains(&status.as_u16()) {
            Ok(Response {
                status,
                headers,
                body,
                url: final_url,
                from_cache: false,
                empty: true,
                body_error: None,
                idempotency_key: None,
            })
        } else {
            // A hop's refusal is a document from wherever the redirect pointed — a storage
            // service, which can echo the signature it refused — so it carries its status alone,
            // even when the redirect led back to the URL asked for.
            Err(Error::from_response(
                status,
                &operation.method,
                &headers,
                if redirected { &[] } else { &body },
            ))
        }
    }

    /// What a call carries across its attempts for docs/write-consistency.md: the
    /// `Idempotency-Key` a create goes out with — the caller's, or one minted here, once, before
    /// the first attempt and outside the retry and 401 loops — and whether it is open-world.
    fn call_for<'a>(&self, operation: &Operation, sent: &'a SentKey) -> Call<'a> {
        let creates = operation.method == Method::POST
            && !operation.storage
            && !operation.probe
            && operation
                .route
                .is_some_and(|route| !route.idempotent && !route.unsigned);
        let (key, minted) = match (creates, &self.idempotency_key) {
            (false, _) => (None, false),
            (true, Some(key)) => (Some(key.clone()), false),
            (true, None) => (Some(mint_idempotency_key()), true),
        };
        Call {
            creates,
            key,
            minted,
            open_world: operation
                .route
                .is_some_and(|route| OPEN_WORLD.contains(&route.id)),
            probed: false,
            sent,
        }
    }

    /// Whether a failed attempt may be sent again, read at each failure since a create's
    /// eligibility can change mid-call: an idempotent operation, or a keyed create on an origin
    /// that honours keys and that is not open-world; never under [`RequestOptions::no_retry`].
    fn resendable(&self, operation: &Operation, call: &Call<'_>) -> bool {
        !self.options.no_retry
            && (operation.idempotent
                || (call.key.is_some() && !call.open_world && self.shared.idempotency.honoured()))
    }

    /// Whether a keyed create's lost answer earns the probe (docs/write-consistency.md "Probe
    /// on ambiguity"): once per call, only while the origin is unknown, never for an
    /// open-world operation, and never where the SDK would not resend the failure on an
    /// honoured origin — one attempt in its policy, `noRetry`, or a request that never went
    /// out. The caller's cancellation or deadline drops the call before it gets here.
    fn probes(
        &self,
        operation: &Operation,
        call: &Call<'_>,
        error: &Error,
        attempt: u32,
        attempts: u32,
    ) -> bool {
        call.key.is_some()
            && !call.probed
            && !call.open_world
            && !self.options.no_retry
            && !operation.probe
            && attempt < attempts
            && error.code() == ErrorCode::Network
            && !error.is_never_sent()
            && self.shared.idempotency.unknown()
    }

    /// The probe: one `GetIdentity` through this client, carrying no key and no
    /// `Fresh-After`, sent once, past the cache, quietly inside the create. Its answer is
    /// read for the origin's support and nothing else, and its failure is not the create's.
    fn probe(&self) -> std::pin::Pin<Box<dyn Future<Output = ()> + Send + '_>> {
        Box::pin(async move {
            let mut operation = Operation::for_route(&crate::generated::routes::GET_IDENTITY, &[]);
            operation.quiet().no_cache();
            operation.probe = true;
            let probing = Client {
                options: self.options.and(
                    RequestOptions::new()
                        .no_retry()
                        .freshness(FreshnessMode::Omit),
                ),
                idempotency_key: None,
                // `GET /identity.json` as written: the identity is the whole login's, read
                // unscoped as `for_account` reads it.
                account_id: None,
                ..self.clone()
            };
            let _ = probing.execute(operation).await;
        })
    }

    /// Whether a request carries the jar's tokens: a GET or HEAD to the API origin, unless the
    /// call is in the omit mode or is the probe.
    fn attaches_tokens(&self, operation: &Operation, url: &Url) -> bool {
        is_read(&operation.method)
            && !operation.probe
            && self.options.freshness != FreshnessMode::Omit
            && is_same_origin(url, &self.shared.base_url)
    }

    /// Reads an answer from the API origin, before anything else does: the origin's support
    /// for keys from any answer, and, from any answer but the probe's, the `Fresh-After` it
    /// earned.
    fn observe(&self, operation: &Operation, response: &HttpResponse<Body>) {
        self.shared
            .idempotency
            .observe(response.status(), response.headers());
        if !operation.probe {
            self.shared.fresh_after.record(response.headers());
        }
    }

    /// What an answer's `Freshness` said, read off the wire rather than from what a cache
    /// merged into a 304: unknown for an answer from another origin, which cannot vouch for
    /// HEY's reads.
    fn freshness_of(&self, url: &Url, headers: &HeaderMap) -> Freshness {
        if is_same_origin(url, &self.shared.base_url) {
            Freshness::of(headers)
        } else {
            Freshness::Unknown
        }
    }

    /// Under [`FreshnessMode::Require`], a GET or HEAD whose answer maps to success — a 2xx,
    /// a 304 the cache resolved, or a status the operation answers as empty (`GetOngoingTimeTrack`'s
    /// 404) — is an error unless HEY answered `Freshness: fresh`.
    fn confirm(
        &self,
        operation: &Operation,
        freshness: Freshness,
        answered: StatusCode,
        mapped: StatusCode,
    ) -> Result<(), Error> {
        if self.options.freshness == FreshnessMode::Require
            && is_read(&operation.method)
            && maps_to_success(operation, mapped)
            && freshness != Freshness::Fresh
        {
            Err(Error::not_confirmed(freshness, answered.as_u16()))
        } else {
            Ok(())
        }
    }

    /// A keyed create's error, as docs/write-consistency.md has it surface: a refusal that
    /// leaves the outcome unknown becomes [`ErrorCode::OutcomeUnknown`]; anything else keeps
    /// its code and carries the key, and a network error is not retryable, since a blind
    /// resend duplicates on a server that does not honour keys.
    fn keyed_error(call: &Call<'_>, error: Error) -> Error {
        call.sent.keyed(error)
    }

    /// Sleeps the backoff's wait plus a little jitter, held under the longest wait the
    /// client allows.
    async fn wait(&self, delay: Duration) {
        tokio::time::sleep((delay + self.jitter()).min(self.shared.max_delay)).await;
    }

    /// Sleeps the wait HEY asked for, which the client's ceiling does not shorten: the
    /// server said when it will answer again, and resending sooner only earns another
    /// refusal.
    async fn wait_as_asked(&self, delay: Duration) {
        tokio::time::sleep(delay + self.jitter()).await;
    }

    fn jitter(&self) -> Duration {
        match self.shared.max_jitter.as_millis() {
            0 => Duration::ZERO,
            millis => Duration::from_millis(rand::random_range(
                0..u64::try_from(millis).unwrap_or(u64::MAX),
            )),
        }
    }

    fn next_delay(&self, delay: Duration) -> Duration {
        (delay * 2).min(self.shared.max_delay)
    }
}

/// An operation the hooks have been told the start of and are still owed the end of. It
/// reports the end whichever way the operation leaves: [`Running::finished`] with the
/// outcome, or the drop that comes instead when the caller abandons the future.
struct Running<'a> {
    hooks: &'a Arc<dyn Hooks>,
    info: &'a OperationInfo,
    state: Option<OperationState>,
    started: Instant,
}

impl Running<'_> {
    fn finished(&mut self, outcome: Result<(), &Error>) {
        if let Some(state) = self.state.take() {
            self.hooks
                .on_operation_end(self.info, state, outcome, self.started.elapsed());
        }
    }
}

impl Drop for Running<'_> {
    fn drop(&mut self) {
        // A state still here is one `finished` never took, which means the future was
        // dropped before the work returned.
        if self.state.is_some() {
            self.finished(Err(&Error::cancelled()));
        }
    }
}

/// What one call carries across its attempts for write consistency.
#[allow(clippy::struct_excessive_bools)] // independent facts about the call, not a state machine
struct Call<'a> {
    /// The `Idempotency-Key` the call's create goes out with; `None` for anything but a create,
    /// and once a minted key was refused.
    key: Option<HeaderValue>,
    /// Whether the call is a create, a request for which may make what it sends.
    creates: bool,
    /// Whether the SDK minted [`Call::key`] rather than the caller giving it.
    minted: bool,
    /// Whether the operation's effect reaches beyond HEY, so it is never resent.
    open_world: bool,
    /// Whether the call has sent its one probe.
    probed: bool,
    /// Where the key the create last went out with is kept for the deadline to read.
    sent: &'a SentKey,
}

/// The `Idempotency-Key` a call's create last went out with, kept outside the work a
/// deadline drops: past [`ClientBuilder::operation_timeout`] the work is gone, and with it
/// the [`Call`] that knew the key, while the create it sent may have happened. Set as each
/// attempt goes out, to no key once a refused key is dropped, so it is only ever the key
/// of a request that may have reached HEY; and it remembers that a request went out at
/// all, since the resend without a refused key may have created what it sent too.
#[derive(Default)]
struct SentKey(std::sync::Mutex<Sent>);

/// Whether a create's request has gone out, and the key the last one carried.
#[derive(Default, Clone)]
struct Sent {
    went_out: bool,
    key: Option<HeaderValue>,
}

impl SentKey {
    fn record(&self, key: Option<&HeaderValue>) {
        *self
            .0
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner) = Sent {
            went_out: true,
            key: key.cloned(),
        };
    }

    /// Notes that the refused key is dropped: the resend that follows goes out without one.
    fn drop_key(&self) {
        self.0
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner)
            .key = None;
    }

    fn sent(&self) -> Sent {
        self.0
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner)
            .clone()
    }

    /// A keyed create's error, once a request for it may have gone out: under the key the
    /// last one carried ([`keyed`]); after the resend without a refused key, keyless but, as
    /// a network error, not retryable. An error from before anything went out — a first
    /// signing that failed — is left as it is.
    fn keyed(&self, error: Error) -> Error {
        let sent = self.sent();
        match sent.key.as_ref().and_then(|key| key.to_str().ok()) {
            Some(key) => keyed(key, error),
            None if sent.went_out && error.code() == ErrorCode::Network => error.not_retryable(),
            None => error,
        }
    }

    /// An error the operation ended with outside the work — the deadline's — as the keyed
    /// create's error it is, once a request may have gone out. An error the work already
    /// keyed is left as it is.
    fn decorate(&self, error: Error) -> Error {
        if error.idempotency_key().is_some() {
            error
        } else {
            self.keyed(error)
        }
    }
}

/// A keyed create's error, as docs/write-consistency.md has it surface, whichever layer it
/// comes from — an attempt, the decoding of its answer, or the deadline: a refusal that
/// leaves the outcome unknown becomes [`ErrorCode::OutcomeUnknown`]; anything else keeps
/// its code and carries the key, and a network error (a timeout among them) is not
/// retryable, since a blind resend duplicates on a server that does not honour keys.
fn keyed(key: &str, error: Error) -> Error {
    let code = error.body().and_then(error_body_code);
    match error.http_status() {
        Some(status) if refuses_outcome_unknown(status, code.as_deref()) => {
            Error::outcome_unknown(key, status, error.request_id())
        }
        _ if error.code() == ErrorCode::Network => error.not_retryable().with_idempotency_key(key),
        _ => error.with_idempotency_key(key),
    }
}

/// What one operation may spend on being resent: the sends it gets in all, the statuses
/// that earn another, and the wait before the first resend.
struct Budget {
    attempts: u32,
    retry_on: &'static [u16],
    delay: Duration,
}

/// The credentials a request went out with, as the counts at its signing: how many
/// refreshes had renewed them, and how many had run at all. The first says whether a 401
/// is already answered by someone else's refresh; the second whether a refresh of these
/// very credentials already ran and failed, in which case its answer is this request's too.
#[derive(Clone, Copy)]
struct Generation {
    refreshes: u64,
    runs: u64,
}

/// How a request went out: the counts at its signing, and the bearer the SDK's own
/// strategy put on it — `None` under a strategy of the caller's, whose headers are not
/// read — for a 401 to be checked against what the provider would sign with now.
struct Signed {
    under: Generation,
    bearer: Option<HeaderValue>,
}

/// Whether the caller that asked for a refresh is still there to want it. Dropped when
/// that caller's future is — its limit running out, a `select!` taking another branch —
/// so a refresh that has not yet had its turn can stand down.
struct Interest {
    wanted: Arc<AtomicBool>,
}

impl Interest {
    fn new() -> Interest {
        Interest {
            wanted: Arc::new(AtomicBool::new(true)),
        }
    }
}

impl Drop for Interest {
    fn drop(&mut self) {
        self.wanted.store(false, Ordering::Release);
    }
}

/// A request the hooks have been told the start of and are still owed the end of, the
/// way [`Running`] is for an operation. It reports the end from [`Sending::end`] with how
/// the request turned out, or from the drop that comes instead when the future is
/// abandoned mid-request — an operation limit running out, a caller's `select!` — so a
/// hook counting requests in flight is never left one short.
struct Sending {
    hooks: Arc<dyn Hooks>,
    info: RequestInfo,
    started: Instant,
    owed: bool,
}

impl Sending {
    fn start(hooks: Arc<dyn Hooks>, info: RequestInfo) -> Sending {
        hooks.on_request_start(&info);
        Sending {
            hooks,
            info,
            started: Instant::now(),
            owed: true,
        }
    }

    fn end(&mut self, result: &RequestResult<'_>) {
        self.owed = false;
        self.hooks.on_request_end(&self.info, result);
    }
}

impl Drop for Sending {
    fn drop(&mut self) {
        if self.owed {
            self.end(&RequestResult {
                status: None,
                duration: self.started.elapsed(),
                error: Some(&Error::cancelled()),
                from_cache: false,
                retryable: false,
                retry_after: None,
            });
        }
    }
}

/// What one send came back with: the answer, the URL it came from once any redirects were
/// followed, whether any were, and whether the hop that answered went out with the
/// credentials — which it did not once any hop left the origin, since they do not come
/// back for one that returns.
struct Received {
    url: Url,
    response: HttpResponse<Body>,
    redirected: bool,
    authenticated: bool,
}

/// One answer from HEY with its body unread: what the retry loop settled on, the URL it
/// came from once any redirects were followed, and what the hooks still have to be told
/// about it once the body has been dealt with.
struct Answered {
    url: Url,
    response: HttpResponse<Body>,
    /// Whether a redirect was followed to reach the answer, even back to the URL asked for.
    redirected: bool,
    cached: Option<(String, CachedResponse)>,
    sending: Sending,
    duration: Duration,
    retryable: bool,
    retry_after: Option<u64>,
}

/// The cache is whatever the caller supplied, and the one the SDK ships keeps its entries in
/// files. So every read and write of it goes to the blocking pool: a file read on the
/// runtime's own thread stalls every other task sharing that thread. A cache that cannot be
/// reached — the pool shutting down under it — is a miss, which is what any other failure to
/// read it is too.
async fn cache_get(cache: &Arc<dyn ResponseCache>, key: &str) -> Option<CachedResponse> {
    let cache = cache.clone();
    let key = key.to_string();
    tokio::task::spawn_blocking(move || cache.get(&key))
        .await
        .ok()
        .flatten()
}

async fn cache_set(cache: &Arc<dyn ResponseCache>, key: &str, response: CachedResponse) {
    let cache = cache.clone();
    let key = key.to_string();
    let _ = tokio::task::spawn_blocking(move || cache.set(&key, response)).await;
}

async fn cache_revalidate(
    cache: &Arc<dyn ResponseCache>,
    key: &str,
    validated: String,
    etag: String,
    headers: HeaderMap,
) {
    let cache = cache.clone();
    let key = key.to_string();
    let _ = tokio::task::spawn_blocking(move || cache.revalidate(&key, &validated, etag, headers))
        .await;
}

async fn cache_invalidate(cache: &Arc<dyn ResponseCache>, key: &str) {
    let cache = cache.clone();
    let key = key.to_string();
    let _ = tokio::task::spawn_blocking(move || cache.invalidate(&key)).await;
}

#[cfg(feature = "reqwest")]
fn shipped_http_client(timeout: Duration) -> Result<Arc<dyn HttpClient>, Error> {
    Ok(Arc::new(crate::http::ReqwestClient::with_timeout(timeout)?))
}

#[cfg(not(feature = "reqwest"))]
fn shipped_http_client(_timeout: Duration) -> Result<Arc<dyn HttpClient>, Error> {
    Err(Error::usage(
        "no HTTP client: supply one with ClientBuilder::http_client, or enable the reqwest feature",
    ))
}

/// Whether a hop from `from` to `next` leaves https for plain http, which a redirect never
/// may.
fn is_downgrade(from: &Url, next: &Url) -> bool {
    from.scheme() == "https" && next.scheme() == "http"
}

/// Where a redirect points, when the answer is one and says where. A 3xx without a
/// `Location`, or with one that is not a URL, is handed back as the answer it is.
fn redirect_target(url: &Url, response: &HttpResponse<Body>) -> Option<Url> {
    let status = response.status();
    if status.is_redirection() && status != StatusCode::NOT_MODIFIED {
        response
            .headers()
            .get("location")
            .and_then(|value| value.to_str().ok())
            .and_then(|location| url.join(location).ok())
    } else {
        None
    }
}

/// The request to send to `next` on the way there from `from`: the same one, less the
/// cache validator and less the credentials when the origin changes. Only a read is ever
/// redirected ([`follows_redirects`]), and every redirect status keeps a GET or a HEAD as
/// it was.
fn redirected(
    (method, mut headers, body): (Method, HeaderMap, Bytes),
    from: &Url,
    next: &Url,
) -> Result<Request<Bytes>, Error> {
    // The validator was the resource asked for's; the one pointed to has its own.
    headers.remove(IF_NONE_MATCH);
    if !is_same_origin(next, from) {
        headers.remove(AUTHORIZATION);
        headers.remove(COOKIE);
        headers.remove(PROXY_AUTHORIZATION);
        // The read-your-writes tokens are the API origin's, and so is the `no-cache` that
        // rides with them: the SDK sets no other `Cache-Control`.
        headers.remove(FRESH_AFTER);
        headers.remove(CACHE_CONTROL);
    }
    let mut request = Request::builder()
        .method(method)
        .uri(next.as_str())
        .body(body)
        .map_err(Error::from_std)?;
    *request.headers_mut() = headers;
    Ok(request)
}

fn parse_base_url(config: &Config) -> Result<Url, Error> {
    let base_url = &config.base_url;
    let mut url = Url::parse(base_url)
        .map_err(|error| Error::usage(format!("base URL {base_url}: {error}")))?;
    require_secure_endpoint_or(&url, config.plain_http_to().as_ref()).map_err(|error| {
        error.with_hint("allow_plain_http, or HEY_ALLOW_PLAIN_HTTP, lets a base URL be plain HTTP")
    })?;
    if !url.path().ends_with('/') {
        url.set_path(&format!("{}/", url.path()));
    }
    Ok(url)
}

/// HEY answers JSON to paths that end in `.json`. The model leaves the extension off
/// paths that end in a parameter, since Smithy cannot express `{id}.json`, so it is put
/// back here unless the last segment already carries an extension.
pub(crate) fn with_json_extension(path: &str) -> String {
    let last_segment = path.rsplit('/').next().unwrap_or_default();
    if path.is_empty() || path.ends_with('/') || last_segment.contains('.') {
        path.to_string()
    } else {
        format!("{path}.json")
    }
}

/// The span an operation runs in: one of its own, or for a quiet send — one request inside
/// another operation — that operation's own span when it is running inside
/// [`Client::as_operation`], and otherwise none, so it runs in whatever span its caller is in.
fn span_for(operation: &Operation) -> OperationSpan {
    if operation.quiet {
        ENCLOSING
            .try_with(Clone::clone)
            .unwrap_or_else(|_| OperationSpan::none())
    } else {
        OperationSpan::new(operation)
    }
}

/// HEY's own id for the request, when the answer names one.
fn request_id(headers: &HeaderMap) -> Option<&str> {
    headers
        .get("x-request-id")
        .and_then(|value| value.to_str().ok())
}

/// The longest `Retry-After` the client waits out. A longer one is not slept on or
/// resent: the answer that named it is the result, mapped to its error, and no retry hook
/// is told.
const RETRY_AFTER_CEILING: Duration = Duration::from_secs(60);

fn past_ceiling(retry_after: Option<u64>) -> bool {
    retry_after.is_some_and(|seconds| Duration::from_secs(seconds) > RETRY_AFTER_CEILING)
}

/// The wait HEY asked for, on a status that earns a resend. A `Retry-After` on any other
/// answer is not a wait the client will take, so it is not one it reports.
fn retry_after_asked(retryable: bool, headers: &HeaderMap) -> Option<u64> {
    if retryable {
        retry_after_seconds(headers)
    } else {
        None
    }
}

fn header_value(value: &str) -> Result<HeaderValue, Error> {
    HeaderValue::from_str(value)
        .map_err(|_| Error::usage(format!("{value:?} is not a valid header value")))
}

/// Whether the answer to a request that asked for this is a document the SDK buffers and
/// parses. Anything it did not ask for as JSON or HTML — a blob's `*/*`, an export's
/// `text/csv` — it streams or holds under its own bound instead.
fn is_parsed(accept: &str) -> bool {
    accept.is_empty()
        || accept.split(',').any(|part| {
            let media_type = part.split(';').next().unwrap_or_default().trim();
            media_type == "application/json"
                || media_type.ends_with("+json")
                || media_type == "text/html"
        })
}

/// Whether the operation's route has done its work once HEY answers a success, so that a 2xx
/// it cannot read is no body rather than an error ([`Route::lenient_success`]).
fn lenient_success(operation: &Operation) -> bool {
    operation.route.is_some_and(|route| route.lenient_success)
}

/// Whether the operation's route is one HEY takes without the caller's credentials
/// ([`Route::unsigned`]): it is sent as built, and its 401 is the answer.
fn unsigned(operation: &Operation) -> bool {
    operation.route.is_some_and(|route| route.unsigned)
}

/// Whether the client follows the redirects the operation is answered with. A route that
/// follows none ([`Route::no_redirect`]) takes the 3xx for its answer, and so does every
/// write, on any origin (basecamp-sdk SPEC §13 "Redirect Handling"): HEY redirects a shared
/// topic's trash to a confirmation page, whose page would read as the write's answer though
/// nothing was written, and a 307 or 308 would send the write again wherever it points.
fn follows_redirects(operation: &Operation) -> bool {
    !operation.route.is_some_and(|route| route.no_redirect) && is_read(operation.method())
}

/// Whether a request is a read, the only kind whose redirect is followed.
/// Whether an answer the call returns maps to success for [`FreshnessMode::Require`]: a 2xx
/// (a 304 the cache resolved arrives as its entry's 200), or a status the operation answers
/// as empty. A redirect the operation captures is not among them: it answers where to go,
/// not what is there.
fn maps_to_success(operation: &Operation, mapped: StatusCode) -> bool {
    mapped.is_success()
        || (!mapped.is_redirection() && operation.empty_on.contains(&mapped.as_u16()))
}

fn is_read(method: &Method) -> bool {
    method == Method::GET || method == Method::HEAD
}

/// Whether the answer is a redirect the operation's route does not follow, which is an
/// error. A 304 is the cache's business, not a redirect.
/// Whether a redirect is the operation's answer: one it captures, unless its route follows
/// no redirect, whose 3xx stays its error however the caller asked. Only a convenience that
/// reads where such a route's redirect points (`RestoreEntry`'s thread) takes it.
fn answered_redirect(operation: &Operation, status: StatusCode) -> bool {
    status.is_redirection()
        && operation.empty_on.contains(&status.as_u16())
        && (operation.takes_refused_redirect || !refused_redirect(operation, status))
}

/// A redirect the operation neither follows nor went out to collect is an error carrying
/// its status: a route's that follows none, and a write's that does not capture it (a form
/// request takes its redirect for the answer).
fn refused_redirect(operation: &Operation, status: StatusCode) -> bool {
    let refuses = operation.route.is_some_and(|route| route.no_redirect)
        || (!is_read(operation.method()) && !operation.capture_redirects);
    refuses && status.is_redirection() && status != StatusCode::NOT_MODIFIED
}

/// Whether the operation is a write to a path the model does not cover: one with no route,
/// whose method is not a read. Its 2xx answer is the write having happened, so a body it
/// cannot read is attached to the success rather than made the error ([`Response::body_error`]).
fn raw_write(operation: &Operation) -> bool {
    operation.route.is_none() && !matches!(operation.method, Method::GET | Method::HEAD)
}

/// Reads a body up to the bound and refuses it on the first byte past. A body exactly at
/// the bound reads whole; one declared past it never starts.
pub(crate) async fn read_body(
    body: Body,
    limit: usize,
    method: &Method,
    path: &str,
) -> Result<Bytes, Error> {
    body.collect(limit, || Error::response_too_large(limit, method, path))
        .await
}

/// Reads a body's first `limit` bytes and stops there, leaving the rest unread.
async fn read_prefix(mut body: Body, limit: usize) -> Result<Bytes, Error> {
    let mut kept = bytes::BytesMut::new();
    while kept.len() < limit {
        match body.chunk().await? {
            Some(chunk) => {
                let room = limit - kept.len();
                kept.extend_from_slice(&chunk[..chunk.len().min(room)]);
            }
            None => break,
        }
    }
    Ok(kept.freeze())
}

#[cfg(test)]
mod tests {
    use std::sync::Mutex;
    use std::sync::atomic::AtomicUsize;

    use async_trait::async_trait;
    use serde_json::Value;

    use super::*;
    use crate::auth::StaticTokenProvider;
    use crate::cache::InMemoryCache;

    /// An [`HttpClient`] with no network behind it: it answers each request from a closure
    /// and keeps what it was sent. This is the second implementation the trait exists for,
    /// so the client is exercised here with no `reqwest` in the picture.
    struct Canned {
        answer: Box<Answer>,
        sent: Mutex<Vec<(Method, String, HeaderMap, Bytes)>>,
    }

    type Answer = dyn Fn(&Request<Bytes>) -> HttpResponse<Body> + Send + Sync;

    impl Canned {
        fn new(
            answer: impl Fn(&Request<Bytes>) -> HttpResponse<Body> + Send + Sync + 'static,
        ) -> Arc<Canned> {
            Arc::new(Canned {
                answer: Box::new(answer),
                sent: Mutex::new(Vec::new()),
            })
        }

        fn sent(&self) -> Vec<(Method, String, HeaderMap, Bytes)> {
            self.sent.lock().unwrap().clone()
        }
    }

    #[async_trait]
    impl HttpClient for Arc<Canned> {
        async fn send(&self, request: Request<Bytes>) -> Result<HttpResponse<Body>, Error> {
            self.sent.lock().unwrap().push((
                request.method().clone(),
                request.uri().to_string(),
                request.headers().clone(),
                request.body().clone(),
            ));
            Ok((self.answer)(&request))
        }
    }

    fn answer(status: u16, body: &'static str) -> HttpResponse<Body> {
        let mut response = HttpResponse::new(Body::from(body));
        *response.status_mut() = StatusCode::from_u16(status).unwrap();
        response
    }

    fn redirect(location: &str) -> HttpResponse<Body> {
        redirect_with(302, location)
    }

    fn redirect_with(status: u16, location: &str) -> HttpResponse<Body> {
        let mut response = answer(status, "");
        response
            .headers_mut()
            .insert("location", HeaderValue::from_str(location).unwrap());
        response
    }

    fn tagged(body: &'static str, etag: &str) -> HttpResponse<Body> {
        let mut response = answer(200, body);
        response
            .headers_mut()
            .insert("etag", HeaderValue::from_str(etag).unwrap());
        response
    }

    fn not_modified(etag: &str) -> HttpResponse<Body> {
        let mut response = answer(304, "");
        response
            .headers_mut()
            .insert("etag", HeaderValue::from_str(etag).unwrap());
        response
    }

    fn client_over(http: Arc<Canned>) -> Client {
        client_with(http, StaticTokenProvider::new("secret"))
    }

    fn client_with(http: Arc<Canned>, provider: impl TokenProvider + 'static) -> Client {
        Client::builder(Config::default().with_base_url("https://hey.test"))
            .token_provider(provider)
            .http_client(http)
            .max_retries(0)
            .build()
            .unwrap()
    }

    fn caching_client_over(http: Arc<Canned>) -> Client {
        Client::builder(Config::default().with_base_url("https://hey.test"))
            .token_provider(StaticTokenProvider::new("secret"))
            .http_client(http)
            .cache(InMemoryCache::new())
            .max_retries(0)
            .build()
            .unwrap()
    }

    /// A provider whose token can be renewed, and which counts how often it was asked to.
    struct Renewing {
        token: Mutex<String>,
        refreshes: AtomicUsize,
    }

    impl Renewing {
        fn new() -> Arc<Renewing> {
            Arc::new(Renewing {
                token: Mutex::new("stale".to_string()),
                refreshes: AtomicUsize::new(0),
            })
        }

        fn refreshes(&self) -> usize {
            self.refreshes.load(Ordering::SeqCst)
        }
    }

    #[async_trait]
    impl TokenProvider for Renewing {
        async fn access_token(&self) -> Result<String, Error> {
            Ok(self.token.lock().unwrap().clone())
        }

        async fn refresh(&self) -> bool {
            self.refreshes.fetch_add(1, Ordering::SeqCst);
            *self.token.lock().unwrap() = "fresh".to_string();
            true
        }
    }

    #[tokio::test]
    async fn a_request_goes_out_on_the_supplied_http_client_with_credentials() {
        let http = Canned::new(|_| answer(200, r#"{"ok":true}"#));
        let client = client_over(http.clone());

        let body: Value = client
            .send(client.request(Method::GET, "/boxes"))
            .await
            .unwrap();

        assert_eq!(body, serde_json::json!({ "ok": true }));
        let sent = http.sent();
        assert_eq!(sent.len(), 1);
        assert_eq!(sent[0].0, Method::GET);
        assert_eq!(sent[0].1, "https://hey.test/boxes.json");
        assert_eq!(sent[0].2[AUTHORIZATION], "Bearer secret");
    }

    #[tokio::test]
    async fn a_redirect_on_the_same_origin_is_followed_with_credentials() {
        let http = Canned::new(|request| {
            if request.uri().path() == "/old.json" {
                redirect("/new.json")
            } else {
                answer(200, r#"{"moved":true}"#)
            }
        });
        let client = client_over(http.clone());

        let response = client
            .execute(client.request(Method::GET, "/old"))
            .await
            .unwrap();

        assert_eq!(response.url.as_str(), "https://hey.test/new.json");
        assert_eq!(response.body, r#"{"moved":true}"#);
        let sent = http.sent();
        assert_eq!(sent.len(), 2);
        assert_eq!(sent[1].1, "https://hey.test/new.json");
        assert_eq!(sent[1].2[AUTHORIZATION], "Bearer secret");
    }

    /// A write's redirect is never followed, on its own origin as on any other: the 3xx is
    /// the answer, a non-retryable error carrying its status, and nothing goes to the
    /// `Location` (basecamp-sdk SPEC §13 "Redirect Handling"). Followed, a 301, 302 or 303
    /// would read the page it points at as the write's answer, and a 307 or 308 would send
    /// the write again there.
    #[tokio::test]
    async fn a_writes_redirect_is_its_answer() {
        for method in [Method::POST, Method::PUT, Method::PATCH, Method::DELETE] {
            for status in [301, 302, 303, 307, 308] {
                for location in ["/new.json", "https://elsewhere.test/new.json"] {
                    let http = Canned::new(move |request| {
                        if request.uri().path() == "/old.json" {
                            redirect_with(status, location)
                        } else {
                            answer(200, "{}")
                        }
                    });
                    let client = client_over(http.clone());
                    let mut operation = client.request(method.clone(), "/old");
                    operation
                        .json(&serde_json::json!({ "name": "renamed" }))
                        .unwrap();

                    let error = client.execute(operation).await.unwrap_err();

                    assert_eq!(
                        error.http_status(),
                        Some(status),
                        "{method} {status} {location}"
                    );
                    assert!(!error.is_retryable(), "{method} {status} {location}");
                    assert_eq!(http.sent().len(), 1, "{method} {status} {location}");
                }
            }
        }
    }

    /// A page of the test's own that HEY serves as HTML: no route in the model is one today,
    /// and the client still knows how to ask for one.
    static HTML_PAGE: Route = Route {
        id: "GetThingPage",
        service: "Things",
        method: Method::GET,
        path: "/things/{thingId}/pages/{pageId}",
        pattern: "/things/{thingId}/pages/{pageId}",
        resource: "Things",
        resource_type: "thing_page",
        params: &[
            crate::route::RouteParam {
                name: "thingId",
                role: crate::route::ParamRole::Parent,
                kind: crate::route::ParamKind::Int64,
            },
            crate::route::RouteParam {
                name: "pageId",
                role: crate::route::ParamRole::Recording,
                kind: crate::route::ParamKind::Int64,
            },
        ],
        idempotent: true,
        readonly: true,
        html: true,
        download: None,
        empty_on: &[],
        lenient_success: false,
        unsigned: false,
        no_redirect: false,
        pagination: crate::route::Pagination::None,
        retry: crate::route::Retry {
            max: 1,
            base_delay_ms: 1000,
            retry_on: &[],
        },
    };

    #[tokio::test]
    async fn an_html_read_asks_for_the_page_as_hey_serves_it() {
        let http = Canned::new(|_| answer(200, r#"<section id="page_5512"></section>"#));
        let client = client_over(http.clone());

        let page = client
            .send_text(client.operation(&HTML_PAGE, &[&8801_i64, &5512_i64]))
            .await
            .unwrap();

        assert_eq!(page, r#"<section id="page_5512"></section>"#);
        let sent = http.sent();
        assert_eq!(sent.len(), 1);
        assert_eq!(sent[0].1, "https://hey.test/things/8801/pages/5512");
        assert_eq!(sent[0].2[ACCEPT], "text/html");
        assert_eq!(sent[0].2[AUTHORIZATION], "Bearer secret");
    }

    #[tokio::test]
    async fn a_redirect_off_the_origin_is_followed_without_credentials() {
        let http = Canned::new(|request| {
            if request.uri().host() == Some("hey.test") {
                redirect("https://storage.test/blobs/1")
            } else {
                answer(200, "the bytes")
            }
        });
        let client = client_over(http.clone());

        let response = client.get_blob("/blobs/1").await.unwrap();

        assert_eq!(response.body, "the bytes");
        let sent = http.sent();
        assert_eq!(sent.len(), 2);
        assert_eq!(sent[1].1, "https://storage.test/blobs/1");
        assert!(sent[1].2.get(AUTHORIZATION).is_none());
    }

    /// A hop from https down to plain http is never taken, to this machine or off it: the 3xx
    /// is the answer, so a 307 or 308 never resends the body in the clear.
    #[tokio::test]
    async fn a_redirect_from_https_down_to_plain_http_is_the_answer() {
        for status in [301, 302, 303, 307, 308] {
            for location in [
                "http://evil.test/",
                "http://localhost:3000/thing.json",
                "HTTP://evil.test/",
            ] {
                let http = Canned::new(move |_| redirect_with(status, location));
                let client = client_over(http.clone());

                let error = client.get("/anything").await.unwrap_err();

                assert_eq!(error.code(), ErrorCode::Api, "{status} to {location}");
                assert_eq!(error.http_status(), Some(status));
                assert!(!error.is_retryable());
                assert!(
                    !error.to_string().contains("thing.json")
                        && !error.to_string().contains("evil"),
                    "the error names nothing of the Location: {error}"
                );
                assert_eq!(
                    http.sent().len(),
                    1,
                    "{status} to {location} is never followed"
                );
            }
        }
    }

    #[tokio::test]
    async fn from_a_plain_http_base_on_this_machine_a_hop_stays_http_only_on_this_machine() {
        let local_base = |http: Arc<Canned>| {
            Client::builder(Config::default().with_base_url("http://localhost:3000"))
                .token_provider(StaticTokenProvider::new("secret"))
                .http_client(http)
                .max_retries(0)
                .build()
                .unwrap()
        };
        let http = Canned::new(|request| {
            if request.uri().path() == "/moved" {
                answer(200, "{}")
            } else {
                redirect("http://localhost:3000/moved")
            }
        });
        local_base(http.clone()).get("/anything").await.unwrap();
        assert_eq!(
            http.sent().len(),
            2,
            "http to http on this machine is no downgrade"
        );

        let http = Canned::new(|_| redirect("http://evil.test/"));
        let error = local_base(http.clone()).get("/anything").await.unwrap_err();
        assert_eq!(error.code(), ErrorCode::Usage);
        assert_eq!(http.sent().len(), 1);
    }

    /// The refused downgrade's body is never read, so one that stalls cannot hold the 3xx
    /// answer back until a timeout stands in for it.
    #[tokio::test]
    async fn a_refused_downgrade_reads_nothing_of_its_body() {
        let http = Canned::new(|_| {
            let mut response = redirect_with(307, "http://evil.test/");
            *response.body_mut() = Body::from_stream(
                futures_util::stream::pending::<Result<Bytes, Error>>(),
                Some(1000),
            );
            response
        });
        let client = client_over(http.clone());

        let error = tokio::time::timeout(Duration::from_secs(5), client.get("/anything"))
            .await
            .expect("a stalled body is never waited on")
            .unwrap_err();

        assert_eq!(error.code(), ErrorCode::Api);
        assert_eq!(error.http_status(), Some(307));
        assert_eq!(http.sent().len(), 1);
    }

    #[tokio::test]
    async fn a_downgrade_on_a_later_hop_is_refused_too() {
        let http = Canned::new(|request| {
            if request.uri().host() == Some("hey.test") {
                redirect("https://storage.test/a")
            } else {
                redirect_with(307, "http://storage.test/b")
            }
        });
        let client = client_over(http.clone());

        let error = client.get("/anything").await.unwrap_err();

        assert_eq!(error.http_status(), Some(307));
        assert_eq!(http.sent().len(), 2);
    }

    #[tokio::test]
    async fn a_redirect_loop_is_given_up_on() {
        let http = Canned::new(|_| redirect("/again"));
        let client = client_over(http.clone());

        let error = client.get("/again").await.unwrap_err();

        assert_eq!(error.code(), ErrorCode::Network);
        assert_eq!(http.sent().len(), MAX_REDIRECTS + 1);
    }

    #[tokio::test]
    async fn a_form_request_keeps_its_redirect_rather_than_following_it() {
        let http = Canned::new(|_| redirect("/workflows/8801"));
        let client = client_over(http.clone());

        let created = client
            .post_form("/workflows", &[("workflow[name]", "Launch")])
            .await
            .unwrap();

        assert_eq!(created.location.as_deref(), Some("/workflows/8801"));
        assert_eq!(http.sent().len(), 1);
    }

    #[tokio::test]
    async fn a_redirect_neither_carries_nor_takes_the_cache_entry_of_the_url_asked_for() {
        // /a is answered, then redirected to /b, then answered 304. /b carries the same
        // ETag, so an entry that took b's body under a's key would pass the 304 off as a.
        let reads = Mutex::new(0);
        let http = Canned::new(move |request| {
            if request.uri().path() == "/a.json" {
                let mut reads = reads.lock().unwrap();
                *reads += 1;
                match *reads {
                    1 => tagged(r#"{"which":"a"}"#, "\"x\""),
                    2 => redirect("/b.json"),
                    _ => not_modified("\"x\""),
                }
            } else {
                tagged(r#"{"which":"b"}"#, "\"x\"")
            }
        });
        let client = caching_client_over(http.clone());

        let first = client
            .execute(client.request(Method::GET, "/a"))
            .await
            .unwrap();
        let through = client
            .execute(client.request(Method::GET, "/a"))
            .await
            .unwrap();
        let again = client
            .execute(client.request(Method::GET, "/a"))
            .await
            .unwrap();

        assert_eq!(first.body, r#"{"which":"a"}"#);
        assert_eq!(
            through.body, r#"{"which":"b"}"#,
            "the answer reached through the redirect is b's"
        );
        assert!(!through.from_cache);
        assert_eq!(
            again.body, r#"{"which":"a"}"#,
            "a's entry is still a's, not b's"
        );
        assert!(again.from_cache);
        let sent = http.sent();
        assert_eq!(sent.len(), 4);
        assert_eq!(sent[1].2[IF_NONE_MATCH], "\"x\"");
        assert_eq!(sent[2].1, "https://hey.test/b.json");
        assert!(
            sent[2].2.get(IF_NONE_MATCH).is_none(),
            "b is not asked to validate a's entry"
        );
        assert_eq!(sent[3].2[IF_NONE_MATCH], "\"x\"");
    }

    #[tokio::test]
    async fn a_304_from_a_redirect_target_is_not_answered_from_the_cache() {
        let reads = Mutex::new(0);
        let http = Canned::new(move |request| {
            if request.uri().path() == "/a.json" {
                let mut reads = reads.lock().unwrap();
                *reads += 1;
                if *reads == 1 {
                    tagged(r#"{"which":"a"}"#, "\"x\"")
                } else {
                    redirect("/b.json")
                }
            } else {
                not_modified("\"x\"")
            }
        });
        let client = caching_client_over(http.clone());

        client
            .execute(client.request(Method::GET, "/a"))
            .await
            .unwrap();
        let error = client
            .execute(client.request(Method::GET, "/a"))
            .await
            .unwrap_err();

        assert_eq!(error.http_status(), Some(304));
        assert_eq!(http.sent().len(), 3);
    }

    #[tokio::test]
    async fn a_401_from_a_hop_that_carried_no_credentials_refreshes_nothing() {
        let http = Canned::new(|request| {
            if request.uri().host() == Some("hey.test") {
                redirect("https://files.test/export.json")
            } else {
                answer(401, "")
            }
        });
        let provider = Renewing::new();
        let client = client_with(http.clone(), provider.clone());

        let error = client
            .execute(client.request(Method::GET, "/boxes"))
            .await
            .unwrap_err();

        assert_eq!(error.code(), ErrorCode::Auth);
        assert_eq!(error.http_status(), Some(401));
        assert_eq!(
            provider.refreshes(),
            0,
            "HEY's credentials were not the ones rejected"
        );
        assert_eq!(http.sent().len(), 2, "and nothing is sent again");
    }

    #[tokio::test]
    async fn a_hop_back_to_the_origin_does_not_bring_the_credentials_with_it() {
        let http = Canned::new(|request| match request.uri().host() {
            Some("hey.test") if request.uri().path() == "/boxes.json" => {
                redirect("https://files.test/boxes")
            }
            Some("hey.test") => answer(401, ""),
            _ => redirect("https://hey.test/elsewhere.json"),
        });
        let provider = Renewing::new();
        let client = client_with(http.clone(), provider.clone());

        let error = client
            .execute(client.request(Method::GET, "/boxes"))
            .await
            .unwrap_err();

        assert_eq!(error.code(), ErrorCode::Auth);
        assert_eq!(provider.refreshes(), 0);
        let sent = http.sent();
        assert_eq!(sent.len(), 3);
        assert_eq!(sent[2].1, "https://hey.test/elsewhere.json");
        assert!(sent[2].2.get(AUTHORIZATION).is_none());
    }

    #[tokio::test]
    async fn a_401_on_a_redirect_that_stayed_on_the_origin_is_still_refreshed() {
        let http = Canned::new(|request| {
            if request.uri().path() == "/old.json" {
                redirect("/new.json")
            } else if request
                .headers()
                .get(AUTHORIZATION)
                .is_some_and(|token| token == "Bearer fresh")
            {
                answer(200, r#"{"moved":true}"#)
            } else {
                answer(401, "")
            }
        });
        let provider = Renewing::new();
        let client = client_with(http.clone(), provider.clone());

        let response = client
            .execute(client.request(Method::GET, "/old"))
            .await
            .unwrap();

        assert_eq!(response.body, r#"{"moved":true}"#);
        assert_eq!(provider.refreshes(), 1);
        let sent = http.sent();
        assert_eq!(sent.len(), 4);
        assert_eq!(sent[1].1, "https://hey.test/new.json");
        assert_eq!(sent[1].2[AUTHORIZATION], "Bearer stale");
        assert_eq!(sent[3].1, "https://hey.test/new.json");
        assert_eq!(sent[3].2[AUTHORIZATION], "Bearer fresh");
    }

    #[test]
    fn json_extension_is_added_only_where_missing() {
        assert_eq!(with_json_extension("/boxes/123"), "/boxes/123.json");
        assert_eq!(with_json_extension("/boxes.json"), "/boxes.json");
        assert_eq!(
            with_json_extension("/calendar/days/2026-03-04/journal_entry"),
            "/calendar/days/2026-03-04/journal_entry.json"
        );
        assert_eq!(
            with_json_extension("/rails/active_storage/direct_uploads.json"),
            "/rails/active_storage/direct_uploads.json"
        );
        assert_eq!(with_json_extension("/boxes/"), "/boxes/");
    }

    #[test]
    fn base_url_must_be_https_or_local() {
        let parsed = |base_url: &str| parse_base_url(&Config::default().with_base_url(base_url));

        assert!(parsed("https://app.hey.com").is_ok());
        assert!(parsed("http://127.0.0.1:3000").is_ok());
        assert_eq!(
            parsed("http://evil.example.com").unwrap_err().code(),
            crate::ErrorCode::Usage
        );
    }

    #[test]
    fn a_base_url_off_this_machine_may_be_plain_http_only_when_allowed() {
        let config = Config::default().with_base_url("http://hey2-staging-app-01");

        assert_eq!(
            crate::ErrorCode::Usage,
            parse_base_url(&config).unwrap_err().code()
        );
        assert_eq!(
            "http://hey2-staging-app-01/",
            parse_base_url(&config.with_plain_http_allowed(true))
                .unwrap()
                .as_str()
        );
    }

    fn retrying_client_over(http: Arc<Canned>, provider: impl TokenProvider + 'static) -> Client {
        Client::builder(Config::default().with_base_url("https://hey.test"))
            .token_provider(provider)
            .http_client(http)
            .max_retries(3)
            .max_delay(Duration::ZERO)
            .build()
            .unwrap()
    }

    #[tokio::test]
    async fn no_retry_sends_once_what_the_client_would_resend() {
        let http = Canned::new(|_| answer(503, ""));
        let client = retrying_client_over(http.clone(), StaticTokenProvider::new("secret"));
        let once = client.with_request_options(RequestOptions::new().no_retry());

        let error = once
            .execute(once.request(Method::GET, "/boxes"))
            .await
            .unwrap_err();
        assert_eq!(error.http_status(), Some(503));
        assert_eq!(http.sent().len(), 1, "no_retry: sent once");
        assert!(once.request_options().skips_retry());

        client
            .execute(client.request(Method::GET, "/boxes"))
            .await
            .unwrap_err();
        assert_eq!(
            http.sent().len(),
            5,
            "the client it came from still resends: four more sends"
        );
    }

    #[test]
    fn scoping_again_adds_to_the_options_already_set() {
        let http = Canned::new(|_| answer(200, "[]"));
        let client = client_over(http)
            .with_request_options(RequestOptions::new().no_cache())
            .with_request_options(RequestOptions::new().no_retry());
        assert!(client.request_options().skips_cache());
        assert!(client.request_options().skips_retry());
    }

    #[tokio::test]
    async fn no_retry_still_resends_a_401_a_refresh_answered() {
        let http = Canned::new(|request| {
            if request.headers()["authorization"] == "Bearer fresh" {
                answer(200, "[]")
            } else {
                answer(401, "")
            }
        });
        let provider = Renewing::new();
        let client = retrying_client_over(http.clone(), provider.clone())
            .with_request_options(RequestOptions::new().no_retry());

        client
            .execute(client.request(Method::GET, "/boxes"))
            .await
            .unwrap();
        assert_eq!(provider.refreshes(), 1);
        assert_eq!(http.sent().len(), 2);
    }

    #[tokio::test]
    async fn no_cache_neither_consults_nor_fills_the_cache() {
        let http = Canned::new(|request| {
            if request.headers().contains_key("if-none-match") {
                not_modified("\"v1\"")
            } else {
                tagged("[]", "\"v1\"")
            }
        });
        let client = caching_client_over(http.clone());
        let uncached = client.with_request_options(RequestOptions::new().no_cache());

        for reader in [&uncached, &client, &uncached, &client] {
            reader
                .execute(reader.request(Method::GET, "/boxes"))
                .await
                .unwrap();
        }
        let validators: Vec<bool> = http
            .sent()
            .iter()
            .map(|(_, _, headers, _)| headers.contains_key("if-none-match"))
            .collect();
        assert_eq!(
            validators,
            [false, false, false, true],
            "the uncached reads store nothing and send no validator; the default ones still revalidate"
        );
    }
}
