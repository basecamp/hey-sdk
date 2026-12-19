use std::borrow::Cow;
use std::fmt::Display;

use crate::http::Method;
use bytes::Bytes;
use serde::Serialize;
use url::Url;

use crate::error::Error;
use crate::observability::OperationInfo;
use crate::route::Route;

/// A request the client has not sent yet. Generated service methods build one from a
/// [`Route`]; [`crate::Client::request`] builds one for anything the model does not cover.
#[derive(Clone)]
#[allow(clippy::struct_excessive_bools)] // each flag is one independent choice about the send
pub struct Operation {
    pub(crate) id: Cow<'static, str>,
    pub(crate) info: OperationInfo,
    /// The modelled route this sends, whose retry policy the client honours. A path the
    /// caller wrote has none, and gets the client's own defaults.
    pub(crate) route: Option<&'static Route>,
    pub(crate) method: Method,
    pub(crate) path: String,
    pub(crate) url: Option<Url>,
    pub(crate) query: Vec<(String, String)>,
    pub(crate) body: Option<Body>,
    pub(crate) idempotent: bool,
    pub(crate) empty_on: &'static [u16],
    pub(crate) accept: &'static str,
    /// HEY answers JSON to paths that end in `.json`, so a modelled route gets one put
    /// back on. A raw path is sent as the caller wrote it.
    pub(crate) json_suffix: bool,
    pub(crate) no_cache: bool,
    pub(crate) capture_redirects: bool,
    /// Captures a redirect even on a route that follows none, whose 3xx is otherwise its
    /// error: only a convenience that reads where the route's redirect points sets it
    /// ([`Operation::take_refused_redirect`]). [`Operation::capture_redirects`] alone leaves
    /// that refusal standing.
    pub(crate) takes_refused_redirect: bool,
    /// One request inside another operation rather than an operation of its own. See
    /// [`Operation::quiet`].
    pub(crate) quiet: bool,
    /// A blob read: its hops are storage hops, bounded by phase rather than by the client's
    /// timeout. Only [`crate::Client::get_blob`] and [`crate::Client::download_blob`] set it.
    pub(crate) storage: bool,
    /// The idempotency probe (docs/write-consistency.md "Probe on ambiguity"): it carries no
    /// key and no `Fresh-After`, and its answer counts for nothing but the origin's support.
    pub(crate) probe: bool,
}

#[derive(Clone)]
pub(crate) struct Body {
    pub(crate) content_type: String,
    pub(crate) bytes: Bytes,
}

/// An operation prints what it is and where it goes, not what it carries: the path
/// without any query the caller wrote into it, the query's names without their values, the
/// body's shape without its bytes. A `{:?}` is the kind of thing that lands in a log, and
/// the values are the caller's data.
impl std::fmt::Debug for Operation {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        let query: Vec<&str> = self.query.iter().map(|(name, _)| name.as_str()).collect();
        let without_query =
            |value: &str| -> String { value.split('?').next().unwrap_or_default().to_string() };
        f.debug_struct("Operation")
            .field("id", &without_query(&self.id))
            .field("method", &self.method)
            .field("path", &without_query(&self.path))
            .field("query", &query)
            .field("body", &self.body)
            .field("idempotent", &self.idempotent)
            .field("quiet", &self.quiet)
            .finish_non_exhaustive()
    }
}

/// A body prints as its type and its size, never its bytes: a `{:?}` of an operation is
/// the kind of thing that lands in a log, and the body is the caller's data.
impl std::fmt::Debug for Body {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("Body")
            .field("content_type", &self.content_type)
            .field("len", &self.bytes.len())
            .finish()
    }
}

/// The two redirects HEY's form-backed endpoints answer with, which
/// [`Operation::capture_redirects`] takes for an answer rather than a failure.
const REDIRECTS: &[u16] = &[302, 303];

impl Operation {
    pub(crate) fn for_route(route: &'static Route, params: &[&dyn Display]) -> Operation {
        Operation {
            id: Cow::Borrowed(route.id),
            route: Some(route),
            info: OperationInfo {
                service: Cow::Borrowed(route.service),
                operation: Cow::Borrowed(route.id),
                resource_type: Cow::Borrowed(route.resource_type),
                is_mutation: !route.readonly,
                resource_id: None,
            },
            method: route.method.clone(),
            path: route.fill(params),
            url: None,
            query: Vec::new(),
            body: None,
            idempotent: route.idempotent,
            empty_on: route.empty_on,
            accept: match (route.download, route.html) {
                (Some(media_type), _) => media_type,
                (None, true) => "text/html",
                (None, false) => "application/json",
            },
            json_suffix: !route.html && route.download.is_none(),
            no_cache: route.download.is_some(),
            capture_redirects: false,
            takes_refused_redirect: false,
            quiet: false,
            storage: route.download.is_some(),
            probe: false,
        }
    }

    pub(crate) fn raw(method: Method, path: String) -> Operation {
        let idempotent = matches!(
            method,
            Method::GET | Method::HEAD | Method::PUT | Method::DELETE
        );
        let id = format!("{method} {path}");
        let info = OperationInfo {
            service: Cow::Borrowed("Raw"),
            operation: Cow::Owned(id.clone()),
            resource_type: Cow::Borrowed("raw"),
            is_mutation: method != Method::GET,
            resource_id: None,
        };
        Operation {
            id: Cow::Owned(id),
            route: None,
            info,
            method,
            path,
            url: None,
            query: Vec::new(),
            body: None,
            idempotent,
            empty_on: &[],
            accept: "application/json",
            json_suffix: true,
            no_cache: false,
            capture_redirects: false,
            takes_refused_redirect: false,
            quiet: false,
            storage: false,
            probe: false,
        }
    }

    pub(crate) fn at(method: Method, url: Url) -> Operation {
        let mut operation = Operation::raw(method, url.path().to_string());
        operation.url = Some(url);
        operation
    }

    /// The operation as the model names it, or `METHOD /path` for one built by hand.
    pub fn id(&self) -> &str {
        &self.id
    }

    /// What an error or a log calls the operation: the name the model or a wrapper gave
    /// it, or the method alone for a path the caller wrote, since that path — and whatever
    /// query it carries — is the caller's.
    pub(crate) fn label(&self) -> &str {
        if self.info.service == "Raw" {
            self.method.as_str()
        } else {
            &self.info.operation
        }
    }

    /// The HTTP method the operation is sent with.
    pub fn method(&self) -> &Method {
        &self.method
    }

    /// The path the operation is sent to, parameters already filled in.
    pub fn path(&self) -> &str {
        &self.path
    }

    /// Adds a query parameter. The same name may be added more than once.
    pub fn query(&mut self, name: &str, value: impl Display) -> &mut Operation {
        self.query.push((name.to_string(), value.to_string()));
        self
    }

    /// Adds a query parameter when there is a value for it, and nothing otherwise.
    pub fn query_optional<T: Display>(&mut self, name: &str, value: Option<&T>) -> &mut Operation {
        if let Some(value) = value {
            self.query(name, value);
        }
        self
    }

    /// A JSON body, which is what every modelled write sends.
    pub fn json<T: Serialize + ?Sized>(&mut self, body: &T) -> Result<&mut Operation, Error> {
        self.body_bytes("application/json", Bytes::from(serde_json::to_vec(body)?));
        Ok(self)
    }

    /// A form-encoded body, as a browser would post it.
    pub fn form(&mut self, fields: &[(&str, &str)]) -> &mut Operation {
        let encoded = url::form_urlencoded::Serializer::new(String::new())
            .extend_pairs(fields)
            .finish();
        self.body_bytes("application/x-www-form-urlencoded", Bytes::from(encoded))
    }

    /// A multipart body the caller assembled, boundary and all. The content type has to
    /// name that same boundary for HEY to read the parts.
    pub fn multipart(&mut self, content_type: String, body: Bytes) -> &mut Operation {
        self.body_bytes(content_type, body)
    }

    /// A body the caller encoded, for the representations the model does not describe.
    pub fn body_bytes(&mut self, content_type: impl Into<String>, bytes: Bytes) -> &mut Operation {
        self.body = Some(Body {
            content_type: content_type.into(),
            bytes,
        });
        self
    }

    /// Replaces the whole of what the operation announces itself as to the client's
    /// [`crate::observability::Hooks`].
    pub fn info(&mut self, info: OperationInfo) -> &mut Operation {
        self.info = info;
        self
    }

    /// Announces the operation as something other than the route it sends: HEY stops a
    /// time track by updating one, and a wrapper that does so says `StopTimeTrack`.
    pub fn operation_name(&mut self, name: impl Into<Cow<'static, str>>) -> &mut Operation {
        self.info.operation = name.into();
        self
    }

    /// Names the kind of record the operation acts on, in `snake_case`: `box_group`.
    pub fn resource_type(&mut self, resource_type: impl Into<Cow<'static, str>>) -> &mut Operation {
        self.info.resource_type = resource_type.into();
        self
    }

    /// Names the record the operation acts on. Generated methods set this from the path
    /// parameter that names it.
    pub fn resource_id(&mut self, resource_id: i64) -> &mut Operation {
        self.info.resource_id = Some(resource_id);
        self
    }

    /// Marks the operation as safe to resend, or not, regardless of its HTTP method.
    pub fn idempotent(&mut self, idempotent: bool) -> &mut Operation {
        self.idempotent = idempotent;
        self
    }

    /// The representation to ask HEY for, sent as `Accept`.
    pub fn accept(&mut self, media_type: &'static str) -> &mut Operation {
        self.accept = media_type;
        self
    }

    /// Sends the path as it stands. A modelled route gets a `.json` suffix put back on the
    /// paths Smithy cannot spell it into; a path the caller wrote needs no such repair.
    pub fn without_json_suffix(&mut self) -> &mut Operation {
        self.json_suffix = false;
        self
    }

    /// Reads past the response cache for this send, so the answer is HEY's own. A blob is
    /// read this way: the cache is for JSON documents.
    pub fn no_cache(&mut self) -> &mut Operation {
        self.no_cache = true;
        self
    }

    /// Treats a redirect as the answer rather than following it. HEY's form-backed
    /// endpoints answer a 302 or 303 naming what they created, and that `Location` is the
    /// whole of what the request was for.
    pub fn capture_redirects(&mut self) -> &mut Operation {
        self.capture_redirects = true;
        self.empty_on = REDIRECTS;
        self
    }

    /// Captures the 302 or 303 of a route that follows no redirect, for a convenience that
    /// answers by where it points (`RestoreEntry`'s thread).
    pub(crate) fn take_refused_redirect(&mut self) -> &mut Operation {
        self.capture_redirects();
        self.takes_refused_redirect = true;
        self
    }

    /// Asks for the HTML representation a form-backed endpoint serves: no `.json` suffix,
    /// and no preference about what comes back.
    pub fn form_representation(&mut self) -> &mut Operation {
        self.without_json_suffix().accept("*/*")
    }

    /// Sends this without announcing an operation: no gate, no start, no end. For a request
    /// made inside another operation — the read-back a write needs to answer with the record
    /// it wrote — so the hooks hear about that operation once rather than twice. The
    /// conveniences whose answer is not what HEY answered send the same way, inside an
    /// operation of their own that ends the way the caller sees it: a changes feed's 409
    /// ends as the full-sync answer it becomes, and a refusal reworded for the caller ends
    /// as the rewording.
    ///
    /// The request hooks still fire, so every send the SDK makes is still reported. So is
    /// every layer the announced operation went through: a quiet send is inside its
    /// bulkhead permit and under its circuit breaker, not beside them.
    pub fn quiet(&mut self) -> &mut Operation {
        self.quiet = true;
        self
    }
}
