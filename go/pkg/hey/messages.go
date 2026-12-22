package hey

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// MessagesService handles message operations.
type MessagesService struct {
	client *Client
}

// NewMessagesService creates a new MessagesService.
func NewMessagesService(client *Client) *MessagesService {
	return &MessagesService{client: client}
}

// Get returns a specific message by ID.
func (s *MessagesService) Get(ctx context.Context, messageID int64) (result *generated.Message, err error) {
	op := OperationInfo{
		Service: "Messages", Operation: "GetMessage",
		ResourceType: "message", IsMutation: false, ResourceID: messageID,
	}
	if gater, ok := s.client.hooks.(GatingHooks); ok {
		if ctx, err = gater.OnOperationGate(ctx, op); err != nil {
			return
		}
	}
	start := time.Now()
	ctx = s.client.hooks.OnOperationStart(ctx, op)
	defer func() { s.client.hooks.OnOperationEnd(ctx, op, err, time.Since(start)) }()

	s.client.initGeneratedClient()
	resp, err := s.client.gen.GetMessageWithResponse(ctx, messageID)
	if err != nil {
		return nil, err
	}
	if err = CheckResponse(resp.HTTPResponse); err != nil {
		return nil, err
	}
	return resp.JSON200, nil
}

// DownloadOriginal writes a message's original email, its whole RFC 822 source, to
// destination as it arrives, and returns how many bytes it wrote. A message that was never
// emailed, such as a sign-up welcome, has no original and is a not-found error.
//
// It is bounded as Client.DownloadBlob is: wherever no bytes move, never as a whole. A
// failure before any byte reaches destination is resent on the operation's policy; once
// bytes have, nothing is resent and the error is not retryable.
func (s *MessagesService) DownloadOriginal(ctx context.Context, messageID int64, destination io.Writer) (written int64, err error) {
	if destination == nil {
		return 0, ErrUsage("downloading a message's original needs a destination")
	}
	op := OperationInfo{
		Service: "Messages", Operation: "DownloadMessageOriginal",
		ResourceType: "message", IsMutation: false, ResourceID: messageID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		req, err := generated.NewDownloadMessageOriginalRequest(strings.TrimSuffix(s.client.cfg.BaseURL, "/")+"/", messageID)
		if err != nil {
			return err
		}
		ctx = contextWithAccept(ctx, "message/rfc822")
		ctx = contextWithoutCache(ctx)
		ctx = markProjectedRequest(ctx)
		ctx = markStorageTransfer(ctx)
		ctx, stream := contextWithStreamDestination(ctx, destination)
		_, err = s.client.doRequestURLWithBudget(ctx, http.MethodGet, req.URL.String(), nil, s.client.operationBudget(op.Operation))
		written = stream.written
		return err
	})
	return written, err
}

// ListAttachments lists the files attached to a message, in the order they appear in its
// content, each with its number: the attachment GetAttachment and GetAttachmentPage take.
// Numbers count from 1 and can have gaps, since a file that can't be served keeps its number
// and is left out, so read each item's Attachment, never its index. A received or sent
// message's numbers don't change; a draft's do as it's edited. A message from a sender the caller hasn't screened in, or one in Spam, is forbidden.
func (s *MessagesService) ListAttachments(ctx context.Context, messageID int64) (result []generated.MessageAttachment, err error) {
	op := OperationInfo{
		Service: "Messages", Operation: "ListMessageAttachments",
		ResourceType: "message", IsMutation: false, ResourceID: messageID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().ListMessageAttachmentsWithResponse(ctx, messageID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the attachments of message %d", resp.StatusCode(), messageID)))
		}
		result = *resp.JSON200
		return nil
	})
	return result, err
}

// GetAttachment describes a file attached to a message: its name, media type, size, page
// count (nil for a file that is neither a PDF nor an image) and, for text/plain and text/csv,
// its first 256 KB of text. attachment is the file's number, as ListAttachments gives
// it; one it doesn't list is a not-found error. A file HEY can't read is a validation error
// (password_protected, unreadable or too_large). A message from a sender the caller hasn't screened in, or one in Spam, is forbidden.
func (s *MessagesService) GetAttachment(ctx context.Context, messageID int64, attachment int32) (result *generated.GetMessageAttachmentResponseContent, err error) {
	op := OperationInfo{
		Service: "Messages", Operation: "GetMessageAttachment",
		ResourceType: "attachment", IsMutation: false, ResourceID: int64(attachment),
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		if attachment < 1 {
			return ErrUsage(fmt.Sprintf("attachments count from 1, not %d", attachment))
		}
		resp, rerr := s.client.genClient().GetMessageAttachmentWithResponse(ctx, messageID, attachment)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without attachment %d of message %d", resp.StatusCode(), attachment, messageID)))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// GetAttachmentPage renders one page of a message's attachment as a JPEG no larger than
// 1568 pixels on its long edge, base64-encoded in the result's Image. attachment is the
// file's number, as GetAttachment takes it; page counts from 1 and must be no more than
// the page count GetAttachment reports, and an image has one page. A file HEY can't render
// is a validation error whose reason is the one HEY gives (password_protected, unreadable,
// unsupported or too_large).
func (s *MessagesService) GetAttachmentPage(ctx context.Context, messageID int64, attachment, page int32) (result *generated.GetMessageAttachmentPageResponseContent, err error) {
	op := OperationInfo{
		Service: "Messages", Operation: "GetMessageAttachmentPage",
		ResourceType: "attachment_page", IsMutation: false, ResourceID: int64(page),
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		if attachment < 1 || page < 1 {
			return ErrUsage(fmt.Sprintf("attachments and pages count from 1, not attachment %d page %d", attachment, page))
		}
		resp, rerr := s.client.genClient().GetMessageAttachmentPageWithResponse(ctx, messageID, attachment, page)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without page %d of attachment %d of message %d", resp.StatusCode(), page, attachment, messageID)))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// Delete trashes one message by its entry ID, as Get or Topics().GetEntries reports
// it. Other active messages remain in the thread. The thread goes to the trash too
// when the message is its only entry, or when the thread is active and this was its
// last active message; a thread in Spam with other messages stays in Spam. On a
// shared thread the message is trashed for everyone with access. This does not
// recall mail already delivered to recipients.
//
// Destructive: deleting a message Undo Send still holds cancels the send, and no
// restore gives it back. Entries().Restore brings it back as an unsent draft and
// drops the pending send; only a new send delivers it. When the delete also trashed
// the thread, call Entries().Restore before Topics().Restore, which does not drop
// the pending send and, called first while the hold lasts, lets HEY send it.
//
// Entries().Restore brings a message back while its thread remains active;
// Topics().Restore brings back a trashed thread. Unlike Entries().DeleteDraft,
// this accepts sent and received messages as well as drafts.
func (s *MessagesService) Delete(ctx context.Context, messageID int64) error {
	op := OperationInfo{
		Service: "Messages", Operation: "DeleteMessage",
		ResourceType: "message", IsMutation: true, ResourceID: messageID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteMessageWithResponse(ctx, messageID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// MessageContent is a message to deliver: the subject, the Trix HTML body and the
// recipients per kind. ActingSenderID selects the identity the message goes out as;
// zero resolves the client's default sender.
type MessageContent struct {
	Subject string
	Content string
	To      []string
	CC      []string
	BCC     []string

	ActingSenderID int64

	// BubbleUpOn bubbles the new thread up on that day unless someone replies by then:
	// YYYY-MM-DD, "today" or "tomorrow". HEY's "Send & Bubble Up if no reply"; empty asks
	// nothing.
	BubbleUpOn string
}

// Create creates and delivers a new message using the client's default sender, and
// answers what HEY said about it — see Send.
func (s *MessagesService) Create(ctx context.Context, subject, content string, to, cc, bcc []string) (*generated.SentMessage, error) {
	return s.Send(ctx, MessageContent{Subject: subject, Content: content, To: to, CC: cc, BCC: bcc})
}

// Send creates and delivers a new message using its selected sender, and answers what
// HEY said about it: the entry that went out and the thread it started, its subject, and
// whether Undo Send is holding it back (readSentMessage). A HEY that predates the ids
// answers without them, so a caller checks for a zero Id or TopicId before using one.
//
// Wire format (MessagesController#create): {acting_sender_id, message: {subject, content},
// entry: {addressed: {directly: [...], copied: [...], blindcopied: [...]}}}.
// Recipient lists are JSON arrays; haystack applies Array() to each kind.
//
// A message addressed to HEY World alone is published there rather than mailed: HEY answers
// with a redirect to the post, which is the send, and the answer is an empty SentMessage.
// Publishing takes a session-equivalent token: under a scoped one HEY refuses the message
// with an `insufficient_scope` error and writes nothing. An author HEY does not let publish
// gets an ordinary delivery.
// Any other redirect sent nothing, and is an API error whose HTTPStatus is the redirect's;
// the redirect is not followed. HEY enters a new message as a draft before it delivers it,
// and answers so for one it then keeps unsent (addressed to no one it could deliver to, the
// account at its sending limit, or a delivery it could not queue): that draft stays in
// Drafts, so sending the message again makes a second one.
func (s *MessagesService) Send(ctx context.Context, message MessageContent) (sent *generated.SentMessage, err error) {
	if len(message.To)+len(message.CC)+len(message.BCC) == 0 {
		return nil, ErrUsage("a message needs at least one recipient (to, cc or bcc)")
	}
	op := OperationInfo{
		Service: "Messages", Operation: "CreateMessage",
		ResourceType: "message", IsMutation: true,
	}
	if gater, ok := s.client.hooks.(GatingHooks); ok {
		if ctx, err = gater.OnOperationGate(ctx, op); err != nil {
			return
		}
	}
	start := time.Now()
	ctx = s.client.hooks.OnOperationStart(ctx, op)
	defer func() { s.client.hooks.OnOperationEnd(ctx, op, err, time.Since(start)) }()

	senderID, err := s.client.resolveActingSenderID(ctx, message.ActingSenderID)
	if err != nil {
		return nil, err
	}

	body := generated.CreateMessageRequestContent{
		ActingSenderId: senderID,
		Message:        generated.MessagePayload{Subject: message.Subject, Content: message.Content},
		Entry:          scheduleBubbleUp(entryPayload(message.To, message.CC, message.BCC), message.BubbleUpOn),
	}

	// CreateMessage follows no redirect, so a redirect is HEY's answer rather than a page read
	// in its place: followed, one to the editor of a draft HEY kept unsent reads as a send.
	resp, err := s.client.genClient().CreateMessage(ctx, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if location, redirected := redirectAnswer(resp); redirected && isWorldPost(location) {
		return &generated.SentMessage{}, nil
	}
	if isRedirectStatus(resp) {
		return nil, entryWriteRedirected(resp, resp.Header.Get("Location"), 0, false, "sent", sendRedirectedMessage("the message"))
	}
	if err := CheckResponse(resp); err != nil {
		return nil, err
	}
	return readSentMessage(resp)
}

// sendRedirectedMessage is the error message for a redirect HEY answered a new message or a
// reply with in place of the sent message.
func sendRedirectedMessage(what string) string {
	return "HEY did not send " + what + ": it answered with a redirect, not the sent message, as it does when it keeps it as an unsent draft (addressed to no one it could deliver to, the account at its sending limit, or a delivery it could not queue)"
}

// isRedirectStatus reports a 3xx, which an operation that follows no redirect hands back as
// its answer.
func isRedirectStatus(resp *http.Response) bool {
	return resp.StatusCode >= 300 && resp.StatusCode < 400
}

// readSentMessage reads what HEY answered for a message it has just delivered — a new
// message, a reply or a sent draft (entries/_sent.jbuilder). By the time it runs the
// message has gone out, so an answer that cannot be read — one that does not decode, or
// one past the client's response body limit, which is refused as it is read here — costs
// the ids rather than the send: a caller told the send failed would send it again. That
// is why the delivering wrappers read the raw response here instead of through the
// generated parser, which fails the call on a body it cannot decode.
//
// A HEY that predates the ids answers {} — or, while Undo Send holds the delivery back,
// only notice, undo_action and undo_timeout. Where HEY leaves delayed out, it is read
// from undo_action, since an undo is only offered while the delivery is delayed; where
// HEY does state it, its value stands. The generated field cannot tell false from absent,
// so whether HEY stated it is read on its own.
//
// The one read error it does not absorb is the caller's own: a cancellation or a deadline
// that ends the read is returned as it is, so a cancelled send is not reported delivered.
func readSentMessage(resp *http.Response) (*generated.SentMessage, error) {
	sent := &generated.SentMessage{}
	var said struct {
		Delayed *bool `json:"delayed"`
	}
	data, err := io.ReadAll(resp.Body)
	switch {
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		return nil, err
	case err != nil:
		// A body past the size limit or lost mid-stream is no body.
		data = nil
	}
	if !decodesInto(data, sent, &said) {
		return &generated.SentMessage{}, nil
	}
	if said.Delayed == nil && sent.UndoAction != "" {
		sent.Delayed = true
	}
	return sent, nil
}

// decodesInto reports whether data decodes as JSON into every one of targets.
func decodesInto(data []byte, targets ...any) bool {
	for _, target := range targets {
		if json.Unmarshal(data, target) != nil {
			return false
		}
	}
	return true
}

// entryPayload builds entry.addressed for a message or reply. Callers guarantee at
// least one recipient; it still returns nil for none so the "entry" key is omitted
// rather than sent as an empty hash.
// scheduleBubbleUp asks HEY to bubble the thread up on a day unless someone replies by then:
// HEY's "Send & Bubble Up if no reply". An empty day asks nothing.
func scheduleBubbleUp(entry *generated.MessageEntryPayload, on string) *generated.MessageEntryPayload {
	if on != "" {
		entry.ScheduledBubbleUp = "true"
		entry.ScheduledBubbleUpOn = on
	}
	return entry
}

func entryPayload(to, cc, bcc []string) *generated.MessageEntryPayload {
	if len(to)+len(cc)+len(bcc) == 0 {
		return nil
	}
	return &generated.MessageEntryPayload{
		Addressed: &generated.MessageAddressed{Directly: to, Copied: cc, Blindcopied: bcc},
	}
}

// DraftContent is the whole of what a draft carries: the subject, the Trix HTML body,
// the recipients per kind and any scheduled delivery. HEY revises a draft from the
// whole of it — see UpdateDraft — so a caller edits by reading the draft (GetEdit),
// changing fields and sending everything back.
type DraftContent struct {
	Subject string
	Content string
	To      []string
	CC      []string
	BCC     []string

	// ActingSenderID is the sender the draft is saved — and ultimately delivered —
	// as. Zero means the account's default sender. HEY revises a draft from the
	// whole of what is sent, so an update or send carries the identity the draft
	// was saved as, or a zero here hands it to the default identity: build the
	// revision with DraftContentFromEdit, which reads that identity from the edit
	// state (DraftSentAs).
	ActingSenderID int64

	// Schedule delivers the draft at an hour of a day. Nil means no scheduled
	// delivery — and on an update, clears one already set.
	Schedule *DraftSchedule

	// BubbleUpOn bubbles the thread up on that day unless someone replies by then:
	// YYYY-MM-DD, "today" or "tomorrow". HEY's "Send & Bubble Up if no reply"; only
	// SendDraft sends it, and empty asks nothing.
	BubbleUpOn string

	// Autodraft marks a draft save as an automatic revision so the server preserves
	// existing embedded attachments and ignores stale delayed revisions.
	//
	// When Autodraft is true, omitted metadata is preserved on update rather than
	// overwritten: a zero ActingSenderID omits acting_sender_id, and nil To/CC/BCC
	// slices omit entry.addressed. Pass a non-nil empty slice (e.g. To: []string{})
	// to explicitly clear recipients during an autosave.
	Autodraft bool

	// Triage is what HEY does to the sender's own posting of the thread once SendDraft
	// delivers a reply drafted in it: Send & Mark Done or Send & Pop, as a reply sent
	// straight away has with CreateReplyWithTriage. Saving a draft ignores it.
	Triage ReplyTriage
}

// DraftSchedule names a delivery time to the hour, read in UTC: HEY's API reads
// every JSON request's times in UTC, whatever zone the identity keeps. HEY schedules
// to the hour; there are no minutes.
type DraftSchedule struct {
	// Date is YYYY-MM-DD, "today" or "tomorrow".
	Date string
	// Hour is 0 through 23.
	Hour int
}

// entryStatusDrafted is what entry.status carries to keep an entry a draft. Any other
// value — or omitting the status — has the server deliver the entry.
const entryStatusDrafted = "drafted"

// draftEntryPayload builds the entry payload that keeps a message drafted. Unlike
// entryPayload, a non-autodraft revision always carries addressed, empty lists
// included: a draft with no recipients yet is the normal case, and on an update an
// empty addressed is how recipients are removed (HEY replaces the recipient set with
// what is sent). When Autodraft is true, nil To/CC/BCC slices omit addressed so
// content-only autosaves preserve existing recipients; passing any non-nil slice
// (including an empty slice) sends addressed to replace or clear them.
func draftEntryPayload(draft DraftContent) *generated.MessageEntryPayload {
	entry := &generated.MessageEntryPayload{
		Status: entryStatusDrafted,
	}
	if !draft.Autodraft || draft.To != nil || draft.CC != nil || draft.BCC != nil {
		entry.Addressed = &generated.MessageAddressed{Directly: draft.To, Copied: draft.CC, Blindcopied: draft.BCC}
	}
	if draft.Schedule != nil {
		entry.ScheduledDelivery = "true"
		entry.ScheduledDeliveryAtDate = draft.Schedule.Date
		entry.ScheduledDeliveryAtHour = strconv.Itoa(draft.Schedule.Hour)
	}
	return entry
}

// resolveDraftSenderID resolves acting_sender_id for a draft save. When Autodraft is
// true and ActingSenderID is zero, it returns 0 so acting_sender_id is omitted from
// the JSON payload and the draft's current sender is preserved.
func (c *Client) resolveDraftSenderID(ctx context.Context, draft DraftContent) (int64, error) {
	if draft.Autodraft && draft.ActingSenderID == 0 {
		return 0, nil
	}
	return c.resolveActingSenderID(ctx, draft.ActingSenderID)
}

func messageRequestBody(senderID int64, draft DraftContent, entry *generated.MessageEntryPayload) generated.CreateMessageRequestContent {
	return generated.CreateMessageRequestContent{
		ActingSenderId: senderID,
		Message:        generated.MessagePayload{Subject: draft.Subject, Content: draft.Content},
		Entry:          entry,
	}
}

// autodraftMessagePayload mirrors generated.CreateMessageRequestContent with an
// omitempty acting_sender_id and autodraft flag so autosaves can omit the sender
// and signal autodraft without changing the generated request schema.
type autodraftMessagePayload struct {
	ActingSenderID int64                          `json:"acting_sender_id,omitempty"`
	Autodraft      string                         `json:"autodraft,omitempty"`
	Entry          *generated.MessageEntryPayload `json:"entry,omitempty"`
	Message        generated.MessagePayload       `json:"message"`
}

func marshalAutodraftMessageBody(body generated.CreateMessageRequestContent) (io.Reader, error) {
	data, err := json.Marshal(autodraftMessagePayload{
		ActingSenderID: body.ActingSenderId,
		Autodraft:      "true",
		Entry:          body.Entry,
		Message:        body.Message,
	})
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}

// draftEntryIDFromLocation reads the draft's entry id out of the Location header a
// draft save answers with (204 No Content, Location: …/messages/{entry_id}) — the
// draft path serves no body, so the header is the only place the id is named.
func draftEntryIDFromLocation(resp *http.Response) (int64, error) {
	location := resp.Header.Get("Location")
	if location == "" {
		return 0, fmt.Errorf("draft saved but the response named no Location; cannot report the draft's id")
	}
	parsed, err := url.Parse(location)
	if err != nil {
		return 0, fmt.Errorf("draft saved but its Location %q is unreadable: %w", location, err)
	}
	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	id, err := strconv.ParseInt(segments[len(segments)-1], 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("draft saved but its Location %q names no entry id", location)
	}
	return id, nil
}

// CreateDraft saves a new message as a draft instead of delivering it, and answers the
// draft's entry id — the id GetEdit, UpdateDraft, SendDraft and DeleteDraft take. A
// draft needs no recipients; whatever it carries is kept for the send.
//
// HEY answers a saved draft, scheduled or not, with a 204 and its Location. A redirect is
// no save it can name, and is an API error whose HTTPStatus is the redirect's; it is not
// followed.
func (s *MessagesService) CreateDraft(ctx context.Context, draft DraftContent) (entryID int64, err error) {
	op := OperationInfo{
		Service: "Messages", Operation: "CreateMessage",
		ResourceType: "draft", IsMutation: true,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		senderID, serr := s.client.resolveDraftSenderID(ctx, draft)
		if serr != nil {
			return serr
		}

		body := messageRequestBody(senderID, draft, draftEntryPayload(draft))

		var (
			resp *generated.CreateMessageResponse
			rerr error
		)
		if draft.Autodraft {
			reader, merr := marshalAutodraftMessageBody(body)
			if merr != nil {
				return merr
			}
			resp, rerr = s.client.genClient().CreateMessageWithBodyWithResponse(ctx, "application/json", reader)
		} else {
			resp, rerr = s.client.genClient().CreateMessageWithResponse(ctx, body)
		}
		if rerr != nil {
			return rerr
		}
		if isRedirectStatus(resp.HTTPResponse) {
			return entryWriteRedirected(resp.HTTPResponse, resp.HTTPResponse.Header.Get("Location"), 0, false, "saved",
				"HEY did not save the draft: it answered with a redirect, not the draft's Location")
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		entryID, rerr = draftEntryIDFromLocation(resp.HTTPResponse)
		return rerr
	})
	return entryID, err
}

// UpdateDraft revises a draft in place from the whole of draft: the subject, the body
// and the recipients are replaced with what is sent (empty recipients remove them),
// and the scheduled delivery is rewritten too — a nil Schedule clears one already set.
// A trashed draft that was never sent is restored by the revision. Start draft from
// DraftContentFromEdit(GetEdit(…)) so what isn't being changed, the sending identity
// included, is sent back as it was.
//
// HEY answers a saved draft with a 204 alone. An entry that is no longer a draft it can
// revise is answered otherwise, and nothing is saved: one sent and since trashed is
// redirected to where it was, which is an API error whose HTTPStatus is the redirect's,
// and the redirect is not followed; one sent and still active, or held by Undo Send, is a
// 422 saying it was already sent.
func (s *MessagesService) UpdateDraft(ctx context.Context, entryID int64, draft DraftContent) error {
	op := OperationInfo{
		Service: "Messages", Operation: "UpdateMessage",
		ResourceType: "draft", IsMutation: true, ResourceID: entryID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		senderID, serr := s.client.resolveDraftSenderID(ctx, draft)
		if serr != nil {
			return serr
		}

		body := messageRequestBody(senderID, draft, draftEntryPayload(draft))

		// The raw request, so a redirect is the answer rather than a page read in its place:
		// followed, one to the thread of a message sent and since trashed reads as a 200.
		var (
			resp *http.Response
			rerr error
		)
		if draft.Autodraft {
			reader, merr := marshalAutodraftMessageBody(body)
			if merr != nil {
				return merr
			}
			resp, rerr = s.client.genClient().UpdateMessageWithBody(contextWithRedirectAsAnswer(ctx), entryID, "application/json", reader)
		} else {
			resp, rerr = s.client.genClient().UpdateMessage(contextWithRedirectAsAnswer(ctx), entryID, body)
		}
		if rerr != nil {
			return rerr
		}
		if location, redirected := redirectAnswer(resp); redirected {
			_ = resp.Body.Close()
			return entryWriteRedirected(resp, location, entryID, false, "saved",
				fmt.Sprintf("HEY did not save the draft: entry %d is not a draft it can revise (a message sent and since trashed)", entryID))
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			// Any other redirect saved nothing either, and its body, which could break off
			// mid-read and take the status with it, is no part of the answer.
			_ = resp.Body.Close()
			return entryWriteRedirected(resp, resp.Header.Get("Location"), entryID, false, "saved",
				fmt.Sprintf("HEY did not save the draft: it answered with a redirect (%d)", resp.StatusCode))
		}
		parsed, perr := generated.ParseUpdateMessageResponse(resp)
		if perr != nil {
			return perr
		}
		// A 422 answers with HEY's reasons (CheckResponse).
		return CheckResponse(parsed.HTTPResponse)
	})
}

// SendDraft delivers a draft through HEY's undo-delay window. The revision and the
// delivery are one request, so the draft's final state rides along: subject, body and
// recipients are replaced with what is sent, exactly as UpdateDraft replaces them,
// so draft starts from DraftContentFromEdit as an update's does.
// Delivery needs somebody to deliver to, so at least one recipient is required.
//
// The request is never retried, despite the PUT: it triggers a delivery, and a retry
// after an ambiguous first attempt could send the message twice. An ambiguous failure
// is the caller's to resolve — read the draft (or the thread) before trying again.
//
// It answers what HEY said about the delivery, as Send does. The entry that went out is
// normally the draft itself; a draft that breaks out into a thread of its own on a
// Domains account goes out as a new entry, and Id names that one. A draft addressed to
// HEY World alone is published there rather than mailed: HEY answers with a redirect to
// the post, which is the send, and the answer is an empty SentMessage.
// Publishing takes a session-equivalent token: under a scoped one HEY refuses the message
// with an `insufficient_scope` error and writes nothing. An author HEY does not let publish
// gets an ordinary delivery.
//
// Any other redirect sent nothing, and is an API error whose HTTPStatus is the
// redirect's; the redirect is not followed. HEY answers so for an entry it will not
// revise (a message sent and since trashed) and for a draft it kept unsent (addressed to
// no one it could deliver to, the account at its sending limit, or a delivery it could
// not queue).
func (s *MessagesService) SendDraft(ctx context.Context, entryID int64, draft DraftContent) (sent *generated.SentMessage, err error) {
	if len(draft.To)+len(draft.CC)+len(draft.BCC) == 0 {
		return nil, ErrUsage("sending a draft needs at least one recipient (to, cc or bcc)")
	}
	op := OperationInfo{
		Service: "Messages", Operation: "UpdateMessage",
		ResourceType: "message", IsMutation: true, ResourceID: entryID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		senderID, serr := s.client.resolveActingSenderID(ctx, draft.ActingSenderID)
		if serr != nil {
			return serr
		}

		entry := entryPayload(draft.To, draft.CC, draft.BCC)
		if draft.Schedule != nil {
			entry = draftEntryPayload(draft)
		}
		if draft.Triage.MarkDone {
			entry.MarkDone = "true"
		}
		if draft.Triage.Pop {
			entry.Pop = "true"
		}
		entry = scheduleBubbleUp(entry, draft.BubbleUpOn)
		body := messageRequestBody(senderID, draft, entry)

		// The raw request, so a redirect is the answer rather than a page read in its place:
		// followed, one to the thread of a message sent and since trashed reads as a send.
		resp, rerr := s.client.genClient().UpdateMessage(contextWithRedirectAsAnswer(ctx), entryID, body)
		if rerr != nil {
			return rerr
		}
		defer resp.Body.Close()
		if location, redirected := redirectAnswer(resp); redirected && isWorldPost(location) {
			sent = &generated.SentMessage{}
			return nil
		}
		if isRedirectStatus(resp) {
			return entryWriteRedirected(resp, resp.Header.Get("Location"), entryID, false, "sent",
				fmt.Sprintf("HEY did not send entry %d: it answered with a redirect, not the sent message (a message sent and since trashed, or a draft HEY kept unsent)", entryID))
		}
		// A 422 answers with HEY's reasons (CheckResponse).
		if cerr := CheckResponse(resp); cerr != nil {
			return cerr
		}
		if draft.Schedule != nil && resp.StatusCode == http.StatusNoContent {
			sent = &generated.SentMessage{Id: entryID}
			return nil
		}
		sent, rerr = readSentMessage(resp)
		return rerr
	})
	return sent, err
}

// isWorldPost reports a Location naming a HEY World post, /world/posts/{token}, where HEY
// sends a message it has just published to HEY World rather than mailed.
func isWorldPost(location string) bool {
	parts := locationSegments(location)
	return len(parts) == 3 && parts[0] == "world" && parts[1] == "posts" && isPostToken(parts[2])
}

// isPostToken reports a HEY World post's token: lowercase hex (SecureRandom.hex), so
// /world/posts/new, the composer, is no post. Its length is not pinned, so a longer token
// still reads as the send.
func isPostToken(token string) bool {
	if token == "" {
		return false
	}
	for _, c := range token {
		isHex := '0' <= c && c <= '9' || 'a' <= c && c <= 'f'
		if !isHex {
			return false
		}
	}
	return true
}

// GetEdit answers a draft's editable state — the subject, the Trix HTML body, the
// recipients per kind and any scheduled delivery, as the composer would load them.
func (s *MessagesService) GetEdit(ctx context.Context, entryID int64) (result *generated.MessageEditState, err error) {
	op := OperationInfo{
		Service: "Messages", Operation: "GetMessageEdit",
		ResourceType: "draft", IsMutation: false, ResourceID: entryID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetMessageEditWithResponse(ctx, entryID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}
