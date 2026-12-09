//! The storage hops: the attachment upload's PUT to the signed storage URL HEY named, and
//! every hop of a blob read (`Client::get_blob`, `Client::download_blob`), whose answer
//! HEY either sends itself or hands to a signed storage URL.
//!
//! A storage hop is bounded wherever no bytes move and never as a whole, so a large file on a
//! slow link still goes. On the client the SDK ships, a hop goes on a storage client of its
//! own: reqwest with no whole-request `timeout` and no `read_timeout` (reqwest 0.13.5's
//! `read_timeout` is never re-armed before the answer's head, so it caps the upload), a
//! `connect_timeout` of [`STORAGE_CONNECT_TIMEOUT`] that covers the TCP dial, the TLS
//! handshake and a proxy's CONNECT together (reqwest wraps the whole connector in it), and
//! on Linux a `TCP_USER_TIMEOUT` no shorter than the stall bound in place of reqwest's 30
//! seconds. The stall bound, [`STORAGE_STALL_TIMEOUT`], is a watchdog of the SDK's own:
//! armed before the connection is made, re-armed by each slice of the request body the
//! transport takes, held past the body's end until the answer arrives, and then re-armed by
//! each piece of the answer's body the transport delivers. Time the caller spends taking a
//! piece is not counted.
//!
//! A hop to HEY itself — the first hop of a blob read, or a redirect that stays on HEY's
//! origin — keeps the client's timeout until HEY answers, as every API request does, and
//! only its body, which can be the file when HEY sends it itself, is held to the stall bound.
//!
//! On an [`HttpClient`] the caller supplied, the hops go on it, and its own timeouts bound
//! what the SDK cannot see: the SDK hands it the whole body at once and has no view of the
//! bytes it takes. The answer's body is held to the stall bound all the same, and so is the
//! wait for the answer of a hop off HEY's origin that carries no body.

use std::fmt;
use std::time::Duration;

use bytes::Bytes;
use futures_util::{StreamExt, stream};

use crate::error::{Error, ErrorCode};
use crate::http::{Body, HttpClient, Request, Response};

/// How long a storage hop's connection may take to make: the TCP dial, the TLS handshake and
/// a proxy's CONNECT, as one budget.
pub(crate) const STORAGE_CONNECT_TIMEOUT: Duration = Duration::from_secs(30);

/// How long a storage hop may go with no bytes moving before it fails as a network timeout:
/// no request-body bytes taken by the transport, no answer once the request is sent, or no
/// answer-body bytes delivered.
pub(crate) const STORAGE_STALL_TIMEOUT: Duration = Duration::from_secs(120);

/// How far a hop has got. Phases only advance.
#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord)]
#[cfg_attr(not(feature = "reqwest"), allow(dead_code))] // the first two are seen only on the shipped client
enum Phase {
    Connecting,
    Sending,
    Awaiting,
    Receiving,
}

/// Which transfer a hop belongs to, for the phases' names and the error's.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum Transfer {
    Upload,
    Download,
}

impl Phase {
    fn describe(self, transfer: Transfer) -> &'static str {
        match (self, transfer) {
            (Phase::Connecting, _) => "connecting to the storage service",
            (Phase::Sending, Transfer::Upload) => "sending the file",
            (Phase::Sending, Transfer::Download) => "sending the request",
            (Phase::Awaiting, _) => "waiting for the storage service to answer",
            (Phase::Receiving, Transfer::Upload) => "reading the storage service's answer",
            (Phase::Receiving, Transfer::Download) => "receiving the file",
        }
    }
}

/// Which bound ended a hop.
#[derive(Clone, Copy, Debug)]
#[cfg_attr(not(feature = "reqwest"), allow(dead_code))] // the last two are the shipped client's
enum Bound {
    /// No bytes moved for this long.
    Stall(Duration),
    /// One of the transport's own bounds: the connect budget.
    Transport,
    /// HEY did not answer within the client's timeout.
    Api(Duration),
}

/// Why a storage hop was given up: the source of the network error the caller gets. It names
/// the phase and the bound, never the URL, which carries the signature.
#[derive(Debug)]
struct Lapsed {
    phase: Phase,
    transfer: Transfer,
    bound: Bound,
}

impl fmt::Display for Lapsed {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self.bound {
            Bound::Api(after) => write!(f, "timed out: HEY did not answer within {}", span(after)),
            Bound::Stall(after) => write!(
                f,
                "stalled: no bytes moved for {} while {}",
                span(after),
                self.phase.describe(self.transfer)
            ),
            Bound::Transport => write!(f, "timed out while {}", self.phase.describe(self.transfer)),
        }
    }
}

impl std::error::Error for Lapsed {}

/// A duration the way the errors write it: `2m`, `30s`, `300ms`.
fn span(duration: Duration) -> String {
    let millis = duration.as_millis();
    if millis >= 60_000 && millis.is_multiple_of(60_000) {
        format!("{}m", millis / 60_000)
    } else if millis >= 1000 && millis.is_multiple_of(1000) {
        format!("{}s", millis / 1000)
    } else {
        format!("{millis}ms")
    }
}

/// One hop of a storage transfer, as the bounds see it.
pub(crate) struct Hop<'a> {
    pub(crate) transfer: Transfer,
    /// A hop to HEY's own origin, before any hop has left it.
    pub(crate) to_hey: bool,
    /// What the error names the far end by: the origin, never the signed URL.
    pub(crate) origin: &'a str,
}

impl Hop<'_> {
    /// The network error for this hop, given up in `phase` on `bound`: retryable, since
    /// the request can be sent again, which the caller decides.
    fn lapsed(&self, phase: Phase, bound: Bound) -> Error {
        let lapsed = Lapsed {
            phase,
            transfer: self.transfer,
            bound,
        };
        let what = match self.transfer {
            Transfer::Upload => "The upload to",
            Transfer::Download => "The download from",
        };
        Error::new(ErrorCode::Network, "Network timeout")
            .with_hint(format!("{what} {} {lapsed}", self.origin))
            .retryable()
            .with_source(lapsed)
    }
}

/// Where the storage hops go, and how long they may stall.
pub(crate) struct Storage {
    /// The shipped storage client, when the client is on the one the SDK ships; `None` when
    /// the caller supplied an [`HttpClient`], which the hops then go on.
    #[cfg(feature = "reqwest")]
    shipped: Option<shipped::Shipped>,
    stall: Duration,
}

impl Storage {
    /// The storage side of a client built with `api_timeout` on its own HTTP client, or on
    /// one the caller supplied.
    #[cfg_attr(not(feature = "reqwest"), allow(clippy::unnecessary_wraps))] // only building reqwest fails
    pub(crate) fn new(
        caller_supplied: bool,
        api_timeout: Duration,
        connect: Duration,
        stall: Duration,
    ) -> Result<Storage, Error> {
        #[cfg(feature = "reqwest")]
        let shipped = if caller_supplied {
            None
        } else {
            Some(shipped::Shipped::new(
                reqwest::Client::builder(),
                api_timeout,
                connect,
                stall,
            )?)
        };
        #[cfg(not(feature = "reqwest"))]
        let _ = (caller_supplied, api_timeout, connect);
        Ok(Storage {
            #[cfg(feature = "reqwest")]
            shipped,
            stall,
        })
    }

    /// Sends one storage hop and answers with its response, the body still unread and held
    /// to the stall bound.
    pub(crate) async fn send(
        &self,
        caller: &dyn HttpClient,
        request: Request<Bytes>,
        hop: &Hop<'_>,
    ) -> Result<Response<Body>, Error> {
        #[cfg(feature = "reqwest")]
        if let Some(shipped) = &self.shipped {
            let response = shipped.send(request, hop).await?;
            return Ok(self.bounded(response, hop));
        }
        // The caller's client takes the whole body at once, so the SDK has no view of the
        // bytes it sends: a bound around a send that carries one would be a cap on the
        // whole upload, and its own timeouts are what bound it. A hop off HEY's origin that
        // carries none is only waiting for an answer.
        let response = if hop.to_hey || !request.body().is_empty() {
            caller.send(request).await?
        } else {
            tokio::time::timeout(self.stall, caller.send(request))
                .await
                .map_err(|_| hop.lapsed(Phase::Awaiting, Bound::Stall(self.stall)))??
        };
        Ok(self.bounded(response, hop))
    }

    /// The response with its body held to the stall bound: each piece of bytes the transport
    /// delivers re-arms it, and the time the caller spends between asking for pieces is not
    /// counted, since the clock runs only while a piece is awaited. An empty piece moves no
    /// bytes: it is dropped and the wait for the next goes on under the same deadline, so a
    /// body that only ever yields empty pieces still stalls.
    fn bounded(&self, response: Response<Body>, hop: &Hop<'_>) -> Response<Body> {
        let stall = self.stall;
        let lapsed = hop.lapsed(Phase::Receiving, Bound::Stall(stall));
        let hint = lapsed.hint().unwrap_or_default().to_string();
        response.map(|body| {
            let length = body.content_length();
            let pieces = stream::unfold(Some(body), move |body| {
                let hint = hint.clone();
                async move {
                    let mut body = body?;
                    let deadline = tokio::time::Instant::now() + stall;
                    loop {
                        match tokio::time::timeout_at(deadline, body.chunk()).await {
                            // An empty piece ready at once would win every poll over the
                            // timer: judge the deadline here, and yield so a body that is
                            // always ready cannot hold the executor.
                            Ok(Ok(Some(piece))) if piece.is_empty() => {
                                if tokio::time::Instant::now() >= deadline {
                                    return Some((Err(stalled_body(hint, stall)), None));
                                }
                                tokio::task::yield_now().await;
                            }
                            Ok(Ok(Some(piece))) => return Some((Ok(piece), Some(body))),
                            Ok(Ok(None)) => return None,
                            Ok(Err(error)) => return Some((Err(error), None)),
                            Err(_) => return Some((Err(stalled_body(hint, stall)), None)),
                        }
                    }
                }
            });
            Body::from_stream(pieces, length)
        })
    }
}

/// The answer with its first piece of body already in hand, so that a body that stalls or
/// fails before a byte of it arrives fails the hop rather than the read after it, and the
/// retry loop can send the request again: nothing has reached the caller yet. A piece that
/// did arrive is handed on ahead of the rest, and an error after it is the read's, never
/// resent. A body with nothing in it ends here.
pub(crate) async fn with_first_piece(response: Response<Body>) -> Result<Response<Body>, Error> {
    let (parts, mut body) = response.into_parts();
    let length = body.content_length();
    let mut first = None;
    while let Some(piece) = body.chunk().await? {
        if !piece.is_empty() {
            first = Some(piece);
            break;
        }
    }
    let body = match first {
        None => Body::from_stream(stream::empty(), length),
        Some(first) => {
            let rest = stream::unfold(Some(body), |body| async move {
                let mut body = body?;
                match body.chunk().await {
                    Ok(Some(piece)) => Some((Ok(piece), Some(body))),
                    Ok(None) => None,
                    Err(error) => Some((Err(error), None)),
                }
            });
            Body::from_stream(stream::once(async move { Ok(first) }).chain(rest), length)
        }
    };
    Ok(Response::from_parts(parts, body))
}

/// The error a body that stalled ends in, rebuilt from the hop's hint each time, since an
/// [`Error`] does not clone.
fn stalled_body(hint: String, stall: Duration) -> Error {
    Error::new(ErrorCode::Network, "Network timeout")
        .with_hint(hint)
        .retryable()
        .with_source(StalledBody(stall))
}

/// The source of a body's stall: no bytes for this long while the answer's body was awaited.
#[derive(Debug)]
struct StalledBody(Duration);

impl fmt::Display for StalledBody {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "stalled: no bytes moved for {}", span(self.0))
    }
}

impl std::error::Error for StalledBody {}

/// The storage client the SDK ships, and the watchdog its hops run under.
#[cfg(feature = "reqwest")]
pub(crate) mod shipped {
    use std::convert::Infallible;
    use std::pin::Pin;
    use std::sync::{Arc, Mutex, PoisonError};
    use std::task::{Context, Poll};
    use std::time::Duration;

    use bytes::Bytes;
    use http_body::{Frame, SizeHint};
    use reqwest::redirect::Policy;
    use tokio::time::{Instant, Sleep};

    use super::{Bound, Hop, Phase};
    use crate::error::Error;
    use crate::http::reqwest::{network, response};
    use crate::http::{Body, Request, Response};

    /// The most of the request body handed to the transport at once: each slice it takes
    /// re-arms the watchdog.
    const SLICE: usize = 64 << 10;

    pub(crate) struct Shipped {
        http: reqwest::Client,
        api_timeout: Duration,
        stall: Duration,
    }

    impl Shipped {
        /// The storage client over `builder`: no whole-request or read timeout, the connect
        /// budget, no redirects (the SDK follows them), and on Linux a `TCP_USER_TIMEOUT`
        /// at the stall bound rather than reqwest's 30 seconds.
        pub(crate) fn new(
            builder: reqwest::ClientBuilder,
            api_timeout: Duration,
            connect: Duration,
            stall: Duration,
        ) -> Result<Shipped, Error> {
            let builder = builder.connect_timeout(connect).redirect(Policy::none());
            #[cfg(any(target_os = "android", target_os = "fuchsia", target_os = "linux"))]
            let builder = builder.tcp_user_timeout(super::STORAGE_STALL_TIMEOUT);
            let http = builder
                .build()
                .map_err(|error| Error::usage(format!("storage HTTP client: {error}")))?;
            Ok(Shipped {
                http,
                api_timeout,
                stall,
            })
        }

        pub(crate) async fn send(
            &self,
            request: Request<Bytes>,
            hop: &Hop<'_>,
        ) -> Result<Response<Body>, Error> {
            let first = if request.body().is_empty() {
                Phase::Awaiting
            } else {
                Phase::Sending
            };
            let watch = Arc::new(Watch::new(first));
            let request = request.map(|bytes| {
                if bytes.is_empty() {
                    reqwest::Body::from(bytes)
                } else {
                    reqwest::Body::wrap(Progress {
                        rest: bytes,
                        watch: watch.clone(),
                    })
                }
            });
            let request = reqwest::Request::try_from(request).map_err(network)?;
            let sent = self.http.execute(request);
            let answered = if hop.to_hey {
                tokio::time::timeout(self.api_timeout, sent)
                    .await
                    .map_err(|_| hop.lapsed(first, Bound::Api(self.api_timeout)))?
            } else {
                Watched {
                    sent: Box::pin(sent),
                    watch,
                    stall: self.stall,
                    sleep: Box::pin(tokio::time::sleep(self.stall)),
                }
                .await
                .map_err(|phase| hop.lapsed(phase, Bound::Stall(self.stall)))?
            };
            let answered = answered.map_err(|error| {
                if !hop.to_hey && error.is_connect() && error.is_timeout() {
                    hop.lapsed(Phase::Connecting, Bound::Transport)
                } else {
                    network(error)
                }
            })?;
            Ok(response(answered))
        }
    }

    /// When bytes last moved on a hop, and how far it has got.
    struct Watch(Mutex<(Instant, Phase)>);

    impl Watch {
        fn new(phase: Phase) -> Watch {
            Watch(Mutex::new((Instant::now(), phase)))
        }

        fn progress(&self, phase: Phase) {
            let mut state = self.0.lock().unwrap_or_else(PoisonError::into_inner);
            state.0 = Instant::now();
            state.1 = state.1.max(phase);
        }

        /// The watchdog's verdict, judged under the lock progress takes, so no progress can
        /// land between reading when bytes last moved and judging it: the phase the hop
        /// stalled in once the stall bound has passed since then, or else the deadline to
        /// look again at.
        fn judge(&self, stall: Duration) -> Result<Instant, Phase> {
            let state = self.0.lock().unwrap_or_else(PoisonError::into_inner);
            let deadline = state.0 + stall;
            if Instant::now() >= deadline {
                Err(state.1)
            } else {
                Ok(deadline)
            }
        }
    }

    /// The send, given up once no bytes have moved for the stall bound: from before the
    /// connection is made, through the request body, to the answer's head.
    struct Watched<F> {
        sent: Pin<Box<F>>,
        watch: Arc<Watch>,
        stall: Duration,
        sleep: Pin<Box<Sleep>>,
    }

    impl<F: Future> Future for Watched<F> {
        type Output = Result<F::Output, Phase>;

        fn poll(self: Pin<&mut Self>, cx: &mut Context<'_>) -> Poll<Self::Output> {
            let this = self.get_mut();
            if let Poll::Ready(answered) = this.sent.as_mut().poll(cx) {
                return Poll::Ready(Ok(answered));
            }
            loop {
                if this.sleep.as_mut().poll(cx).is_pending() {
                    return Poll::Pending;
                }
                match this.watch.judge(this.stall) {
                    Err(phase) => return Poll::Ready(Err(phase)),
                    Ok(deadline) => this.sleep.as_mut().reset(deadline),
                }
            }
        }
    }

    /// The request body as the transport takes it, a slice at a time. Each slice taken is
    /// progress; once the last is, the hop is waiting for its answer. Its exact length keeps
    /// the request framed by `Content-Length`, which a signed PUT needs.
    struct Progress {
        rest: Bytes,
        watch: Arc<Watch>,
    }

    impl http_body::Body for Progress {
        type Data = Bytes;
        type Error = Infallible;

        fn poll_frame(
            self: Pin<&mut Self>,
            _cx: &mut Context<'_>,
        ) -> Poll<Option<Result<Frame<Bytes>, Infallible>>> {
            let this = self.get_mut();
            if this.rest.is_empty() {
                return Poll::Ready(None);
            }
            let slice = this.rest.split_to(this.rest.len().min(SLICE));
            this.watch.progress(if this.rest.is_empty() {
                Phase::Awaiting
            } else {
                Phase::Sending
            });
            Poll::Ready(Some(Ok(Frame::data(slice))))
        }

        fn is_end_stream(&self) -> bool {
            self.rest.is_empty()
        }

        fn size_hint(&self) -> SizeHint {
            SizeHint::with_exact(self.rest.len() as u64)
        }
    }
}

#[cfg(all(test, feature = "reqwest"))]
#[path = "storage_tests.rs"]
mod tests;
