package hey

import (
	"context"
	"crypto/md5" //nolint:gosec // Active Storage requires a base64-encoded MD5 integrity checksum.
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// AttachmentsService handles outgoing attachment uploads.
type AttachmentsService struct {
	client *Client
}

// NewAttachmentsService creates an AttachmentsService.
func NewAttachmentsService(client *Client) *AttachmentsService {
	return &AttachmentsService{client: client}
}

// CreateDirectUpload creates an Active Storage blob and returns the target for
// uploading its bytes. The target URL is self-authenticating and must be used
// with the exact headers returned by HEY.
func (s *AttachmentsService) CreateDirectUpload(ctx context.Context, body generated.CreateDirectUploadRequestContent) (result *generated.DirectUpload, err error) {
	op := OperationInfo{
		Service: "Attachments", Operation: "CreateDirectUpload",
		ResourceType: "attachment", IsMutation: true,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, requestErr := s.client.genClient().CreateDirectUploadWithResponse(ctx, body)
		if requestErr != nil {
			return requestErr
		}
		if responseErr := CheckResponse(resp.HTTPResponse); responseErr != nil {
			return responseErr
		}
		if resp.JSON200 == nil || resp.JSON200.SignedId == "" || resp.JSON200.AttachableSgid == "" || resp.JSON200.DirectUpload.Url == "" {
			return fmt.Errorf("HEY returned an empty attachment upload response")
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// Upload reserves an Active Storage blob and uploads the supplied bytes to its
// self-authenticating storage URL. The returned attachment can be embedded in
// rich text with its AttachableSgid.
//
// The PUT to storage is bounded wherever no bytes move, never as a whole, so a
// large file on a slow link still goes: 40 seconds to get a connection (the dial,
// a proxy's CONNECT and the TLS handshake together; the process's own transport
// bounds, such as http.DefaultTransport's 30 s dial and 10 s handshake, can end
// it sooner), and two minutes in which
// the transport takes no byte of the file, the storage service doesn't answer
// once the file is sent, or its answer delivers no byte. A stall, or any of
// those bounds lapsing, fails the upload as a retryable CodeNetwork error
// naming the phase, whose cause is a net.Error with Timeout true (neither
// context.Canceled nor context.DeadlineExceeded). The PUT is sent once, as any
// failure of it is. A stall in the answer's body, once its status has come,
// ends the read and leaves the status standing. Time spent reading content is
// not counted. WithTimeout bounds the reservation, not the PUT; a deadline on
// ctx bounds both.
func (s *AttachmentsService) Upload(ctx context.Context, filename, contentType string, content io.ReadSeeker) (*generated.DirectUpload, error) {
	if filename == "" {
		return nil, ErrUsage("an attachment needs a filename")
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	if content == nil {
		return nil, ErrUsage("an attachment needs content")
	}

	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("seek attachment: %w", err)
	}
	hash := md5.New() //nolint:gosec // Active Storage requires MD5 for its Content-MD5 check.
	byteSize, err := io.Copy(hash, content)
	if err != nil {
		return nil, fmt.Errorf("checksum attachment: %w", err)
	}
	checksum := base64.StdEncoding.EncodeToString(hash.Sum(nil))
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("rewind attachment: %w", err)
	}

	upload, err := s.CreateDirectUpload(ctx, generated.CreateDirectUploadRequestContent{
		Blob: generated.DirectUploadBlob{
			Filename:    filename,
			ByteSize:    byteSize,
			Checksum:    checksum,
			ContentType: contentType,
		},
	})
	if err != nil {
		return nil, err
	}
	if upload == nil || upload.DirectUpload.Url == "" {
		return nil, fmt.Errorf("HEY returned an empty attachment upload target")
	}
	if err := s.client.cfg.RequireSecureEndpoint(upload.DirectUpload.Url); err != nil {
		return nil, fmt.Errorf("unsafe attachment upload target: %w", err)
	}
	if target, err := url.Parse(upload.DirectUpload.Url); err == nil && target.User != nil {
		// net/http would send userinfo as Basic Authorization, a credential the storage
		// host does not get and the hooks would render. The URL is not quoted: it is signed.
		return nil, ErrAPI(0, "HEY returned an attachment upload target carrying userinfo")
	}

	// The upload URL is signed: the hooks see it projected, never whole. The PUT leaves
	// the HEY origin from its first byte, so it starts as a chain that already has: it
	// carries none of HEY's credentials and goes on a transport the SDK builds, never one
	// of the caller's, which could add its own.
	ctx, state := contextWithRedirectState(markStorageTransfer(markProjectedRequest(ctx)))
	state.unauthenticated = true
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, upload.DirectUpload.Url, content)
	if err != nil {
		return nil, fmt.Errorf("create attachment upload request: %w", err)
	}
	req.ContentLength = byteSize
	for name, value := range upload.DirectUpload.Headers {
		req.Header.Set(name, value)
	}
	// The upload URL authenticates the storage request; HEY credentials stay on HEY.
	req.Header.Del("Authorization")

	// Sent once, as ever: a stall is a network error like any other failure of the PUT,
	// and, like one, it is not resent here.
	resp, err := s.client.storageClient(hopUpload).Do(req)
	if err != nil {
		if bound := storageTimeout(err, func() string { return projectURL(failedURL(err, req), false) }, true); bound != nil {
			return nil, bound
		}
		return nil, ErrNetwork(err)
	}
	defer func() { _ = resp.Body.Close() }()
	// The storage service's refusal is a document of its own, which can echo the signature
	// it refused: its status says it all, whatever the transport left on resp.Request.
	if err := statusError(resp); err != nil {
		return nil, err
	}
	// The status is the answer, and a 2xx means storage has the file: a stall in the
	// body after it ends the drain and leaves the answer standing.
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		var bound *storageTimeoutError
		if !errors.As(err, &bound) {
			return nil, fmt.Errorf("drain attachment upload response: %w", err)
		}
	}
	return upload, nil
}
