//! Uploading an outgoing attachment, which takes two requests: HEY reserves an Active
//! Storage blob and names a storage URL, and the bytes then go to that URL rather than to
//! HEY.

use base64::Engine;
use base64::engine::general_purpose::STANDARD;
use bytes::Bytes;
use url::Url;

use crate::client::{Client, MAX_RESPONSE_BODY_BYTES, read_body};
use crate::error::Error;
use crate::generated::types::{
    CreateDirectUploadRequestContent, DirectUpload, DirectUploadBlob, DirectUploadTarget,
};
use crate::http::header::AUTHORIZATION;
use crate::http::{HeaderMap, HeaderName, HeaderValue, Method, Request};
use crate::security::require_secure_endpoint_or;
use crate::storage::{Hop, Transfer};

pub use crate::generated::services::attachments::*;

/// What an attachment is taken to be when the caller names no content type.
const DEFAULT_CONTENT_TYPE: &str = "application/octet-stream";

impl Attachments<'_> {
    /// Reserves an Active Storage blob and uploads the bytes to the storage URL HEY named.
    /// The answer's `attachable_sgid` is what embeds the attachment in Trix rich text.
    ///
    /// Empty content is an empty attachment rather than a mistake, so only a missing
    /// filename is refused.
    ///
    /// The bytes' trip to the storage service is bounded wherever no bytes move, never as a
    /// whole, so a large file on a slow link still goes; [`crate::ClientBuilder::timeout`]
    /// bounds the reservation and not the upload. On the HTTP client the SDK ships, the PUT
    /// gets 30 seconds to connect (the TCP dial, the TLS handshake and any proxy's CONNECT
    /// together), and fails once two minutes pass with the transport taking none of the
    /// file, or with no answer once it has all gone. On an [`crate::http::HttpClient`] of the
    /// caller's own, its timeouts bound the PUT, since the SDK cannot see the bytes it takes.
    /// A bound lapsing is a retryable [`crate::ErrorCode::Network`] error naming the phase,
    /// and the PUT is not sent again. [`crate::ClientBuilder::operation_timeout`] still bounds
    /// the whole upload.
    pub async fn upload(
        &self,
        filename: &str,
        content_type: Option<&str>,
        content: impl Into<Bytes>,
    ) -> Result<DirectUpload, Error> {
        if filename.is_empty() {
            return Err(Error::usage("an attachment needs a filename"));
        }

        let content = content.into();
        #[allow(clippy::cast_possible_wrap)]
        // An allocation never exceeds isize::MAX bytes, so the length fits.
        let body = CreateDirectUploadRequestContent {
            blob: DirectUploadBlob {
                filename: filename.to_string(),
                byte_size: content.len() as i64,
                checksum: STANDARD.encode(md5::compute(&content).0),
                content_type: content_type.unwrap_or(DEFAULT_CONTENT_TYPE).to_string(),
            },
        };
        // Two requests, one operation: one limit over the reservation and the bytes.
        self.client()
            .within_limit(Box::pin(async move {
                let upload = reserved(self.create_direct_upload(&body).await?)?;
                store(self.client(), &upload.direct_upload, content).await?;
                Ok(upload)
            }))
            .await
    }
}

/// The blob HEY reserved, once it carries everything the upload needs. HEY answers 200 with
/// a payload rather than a status when it has nothing to give, so the fields are what say
/// whether there is an upload to make.
fn reserved(upload: DirectUpload) -> Result<DirectUpload, Error> {
    if upload.signed_id.is_empty()
        || upload.attachable_sgid.is_empty()
        || upload.direct_upload.url.is_empty()
    {
        Err(Error::api(
            0,
            "HEY returned an empty attachment upload response",
        ))
    } else {
        Ok(upload)
    }
}

/// Puts the bytes to the storage service.
///
/// This is the one request the SDK makes outside the HEY API. The storage URL
/// authenticates itself and takes exactly the headers HEY named — including any
/// `Authorization` the storage service wants, which is why the HEY credentials must not
/// ride along. Going through [`crate::Client::execute`] would attach them, so the request
/// is built here and sent as a storage hop ([`Client::send_to_storage`]): bounded by phase
/// rather than by the client's timeout, on the storage client the SDK ships beside its own,
/// or on the caller's [`crate::http::HttpClient`] when one was supplied. It is sent once.
///
/// The status is the answer: a 2xx means the bytes are stored. The body after it is read to
/// its end under [`MAX_RESPONSE_BODY_BYTES`] and the stall bound, so the connection goes
/// back to the pool, and a body that stalls or says too much changes nothing about the
/// status. Any other status is the error as soon as it comes, its body dropped unread, so the
/// operation's limit cannot lapse on the body and take the status's place. The error carries
/// its status alone, never the document, which can echo the signature it refused.
async fn store(client: &Client, target: &DirectUploadTarget, content: Bytes) -> Result<(), Error> {
    let url = Url::parse(&target.url)?;
    require_secure_endpoint_or(&url, client.plain_http_to())
        .map_err(|error| Error::usage(format!("unsafe attachment upload target: {error}")))?;

    // A refusal names the request by the storage service's origin: it signs the path as
    // readily as the query.
    let named = url.origin().ascii_serialization();
    let mut request = Request::builder()
        .method(Method::PUT)
        .uri(url.as_str())
        .body(content)
        .map_err(Error::from_std)?;
    *request.headers_mut() = storage_headers(target)?;
    let hop = Hop {
        transfer: Transfer::Upload,
        to_hey: false,
        origin: &named,
    };
    // The storage service's answer is held to the operation's deadline like HEY's own.
    let (status, headers) = client
        .within_deadline(client.deadline(), async {
            let answered = client.send_to_storage(request, &hop).await?;
            let status = answered.status();
            let headers = answered.headers().clone();
            if status.is_success() {
                // Read only to free the connection: the status has already said how it went.
                let _drained = read_body(
                    answered.into_body(),
                    MAX_RESPONSE_BODY_BYTES,
                    &Method::PUT,
                    &named,
                )
                .await;
            }
            Ok((status, headers))
        })
        .await?;
    if status.is_success() {
        Ok(())
    } else {
        // The storage service's refusal is a document of its own, and one that echoes the
        // signature it refused would carry it into the error: its status says it all.
        Err(Error::from_response(status, &Method::PUT, &headers, &[]))
    }
}

/// The headers HEY named, with any `Authorization` among them dropped: the SDK's own
/// credentials never reach the storage service, and neither does a stale one HEY echoed.
fn storage_headers(target: &DirectUploadTarget) -> Result<HeaderMap, Error> {
    let mut headers = HeaderMap::new();
    for (name, value) in target.headers.iter().flatten() {
        let name = HeaderName::from_bytes(name.as_bytes())
            .map_err(|_| Error::api(0, format!("{name:?} is not a valid header name")))?;
        let value = HeaderValue::from_str(value)
            .map_err(|_| Error::api(0, format!("{name} carries an unsendable value")))?;
        headers.insert(name, value);
    }
    headers.remove(AUTHORIZATION);
    Ok(headers)
}
