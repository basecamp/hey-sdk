package hey

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// EntriesService handles draft and reply operations.
type EntriesService struct {
	client *Client
}

// NewEntriesService creates a new EntriesService.
func NewEntriesService(client *Client) *EntriesService {
	return &EntriesService{client: client}
}

// ListDrafts returns all draft messages.
func (s *EntriesService) ListDrafts(ctx context.Context, params *generated.ListDraftsParams) (result *generated.ListDraftsResponseContent, err error) {
	op := OperationInfo{
		Service: "Entries", Operation: "ListDrafts",
		ResourceType: "draft", IsMutation: false,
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
	resp, err := s.client.gen.ListDraftsWithResponse(ctx, params)
	if err != nil {
		return nil, err
	}
	if err = CheckResponse(resp.HTTPResponse); err != nil {
		return nil, err
	}
	return resp.JSON200, nil
}

// CreateReply replies to an entry (POST /entries/{entryId}/replies.json) and delivers it.
//
// ActingSenderID is the identity the reply goes out as. HEY resolves a reply's sender
// from the thread — on a shared or alternate address (a HEY for Work support address,
// an extension, a forwarded external account) that is not the account default — and
// hands it back as NewReply's Sender, or names none when the reply goes out as the
// acting user's own contact, the prefill's Creator. Pass ReplySentAs(prefill).Id, which
// reads both; zero falls back to the account's default sender, which on such a thread
// is the wrong identity, and need not be the person's own address either.
//
// Subject is the reply's own subject line — HEY does not derive one, so pass the
// prefilled "Re: …" that NewReply hands back. Empty leaves it off the wire.
//
// Recipients are required. HEY does not reply-all on the caller's behalf: a reply
// posted without entry.addressed is saved as a draft (the server answers with a
// redirect to the thread with the draft expanded) rather than delivered. Callers
// resolve the thread's recipients first — hey-cli reads them from the topic page.
//
// Any redirect sent nothing, and is an API error whose HTTPStatus is the redirect's; the
// redirect is not followed. HEY enters a reply as a draft before it delivers it, and answers
// so for one it then keeps unsent (addressed to no one it could deliver to, the account at
// its sending limit, or a delivery it could not queue): that draft stays in Drafts, so
// replying again makes a second one.
//
// It answers what HEY said about the delivery, as MessagesService.Send does. TopicId is
// the thread the reply landed on: the one replied to, or — for a reply that breaks out
// into a thread of its own on a Domains account — the new one.
func (s *EntriesService) CreateReply(ctx context.Context, entryID, actingSenderID int64, subject, content string, to, cc, bcc []string) (sent *generated.SentMessage, err error) {
	return s.CreateReplyWithTriage(ctx, entryID, actingSenderID, subject, content, to, cc, bcc, ReplyTriage{})
}

// ReplyTriage is what HEY does to the sender's own posting of the thread once a reply
// is delivered.
type ReplyTriage struct {
	// MarkDone moves the posting to the Imbox: HEY's "Send & Mark Done" for a thread
	// in Reply Later or Set Aside.
	MarkDone bool

	// Pop cancels the posting's bubble up: HEY's "Send & Pop" for a bubbled-up thread.
	Pop bool

	// BubbleUpOn bubbles the thread up on that day unless someone replies by then:
	// YYYY-MM-DD, "today" or "tomorrow". HEY's "Send & Bubble Up if no reply"; empty asks
	// nothing.
	BubbleUpOn string
}

// CreateReplyWithTriage replies to an entry as CreateReply does, and asks HEY to triage
// the sender's own posting of the thread once the reply is delivered.
func (s *EntriesService) CreateReplyWithTriage(ctx context.Context, entryID, actingSenderID int64, subject, content string, to, cc, bcc []string, triage ReplyTriage) (sent *generated.SentMessage, err error) {
	if len(to)+len(cc)+len(bcc) == 0 {
		return nil, ErrUsage("a reply needs at least one recipient (to, cc or bcc); HEY saves an unaddressed reply as a draft")
	}
	op := OperationInfo{
		Service: "Entries", Operation: "CreateReply",
		ResourceType: "reply", IsMutation: true, ResourceID: entryID,
	}
	if gater, ok := s.client.hooks.(GatingHooks); ok {
		if ctx, err = gater.OnOperationGate(ctx, op); err != nil {
			return
		}
	}
	start := time.Now()
	ctx = s.client.hooks.OnOperationStart(ctx, op)
	defer func() { s.client.hooks.OnOperationEnd(ctx, op, err, time.Since(start)) }()

	senderID, err := s.client.resolveActingSenderID(ctx, actingSenderID)
	if err != nil {
		return nil, err
	}

	body := generated.CreateReplyRequestContent{
		ActingSenderId: senderID,
		Message:        generated.ReplyMessagePayload{Subject: subject, Content: content},
		Entry:          replyEntryPayload(to, cc, bcc, triage),
	}

	// CreateReply follows no redirect, so a redirect is HEY's answer rather than a page read in
	// its place: followed, one to the thread of a reply HEY kept unsent reads as a send.
	resp, err := s.client.genClient().CreateReply(ctx, entryID, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if isRedirectStatus(resp) {
		return nil, entryWriteRedirected(resp, resp.Header.Get("Location"), entryID, false, "sent", sendRedirectedMessage("the reply"))
	}
	if err := CheckResponse(resp); err != nil {
		return nil, err
	}
	return readSentMessage(resp)
}

func replyEntryPayload(to, cc, bcc []string, triage ReplyTriage) *generated.MessageEntryPayload {
	entry := entryPayload(to, cc, bcc)
	if triage.MarkDone {
		entry.MarkDone = "true"
	}
	if triage.Pop {
		entry.Pop = "true"
	}
	return scheduleBubbleUp(entry, triage.BubbleUpOn)
}

// MarkSpam marks an entry as spam, and its thread with it. When the thread was active HEY
// drops the mail-analysis exceptions its sender had earned, and it screens the sender out
// for the acting user when every thread from them that the user can see is spam.
//
// HEY first sends on an entry Undo Send still holds, as before every entry status change,
// so marking a message the caller has just sent delivers it now; Topics().UndoSend calls a
// send back. It is never sent twice.
//
// HEY acknowledges the mark with a 204 alone. When it cannot hand the held message to
// delivery it marks nothing and redirects to the draft's editor, and an account waiting on
// its family organizer is redirected too: either is an API error whose HTTPStatus is the
// redirect's, never a mark, and the redirect is not followed.
func (s *EntriesService) MarkSpam(ctx context.Context, entryID int64) error {
	op := OperationInfo{
		Service: "Entries", Operation: "MarkEntrySpam",
		ResourceType: "entry", IsMutation: true, ResourceID: entryID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		// The raw request, so a redirect is read before its body, which may fail to arrive.
		resp, err := s.client.genClient().MarkEntrySpam(contextWithRedirectAsAnswer(ctx), entryID)
		if err != nil {
			return err
		}
		if location, redirected := redirectAnswer(resp); redirected {
			_ = resp.Body.Close()
			return entryWriteRedirected(resp, location, entryID, true, "marked as spam",
				"HEY answered with a redirect rather than marking the entry as spam")
		}
		parsed, perr := generated.ParseMarkEntrySpamResponse(resp)
		if perr != nil {
			return perr
		}
		return CheckResponse(parsed.HTTPResponse)
	})
}

// Restore brings an entry back: active again if it was ever sent or received, a draft
// otherwise, whatever status it is in. A trashed message returns to its thread, a trashed
// draft is a draft again, and an entry in spam comes back the same way, entered into its
// thread again as when it first arrived. Only the entry's status changes, not its
// thread's.
//
// HEY first sends on an entry Undo Send still holds, as before every entry status change,
// so this calls no send back; Topics().UndoSend does. HEY sends only a draft, though: a
// held message Messages().Delete trashed is not sent, its pending send is dropped, and it
// comes back an unsent draft. A restored draft keeps its schedule, so a scheduled one goes
// when it comes due. It is never sent twice.
//
// Only the entry is restored. A draft that was its topic's only entry took the topic to
// the trash with it (DeleteDraft); restore that one with Topics().Restore, which brings
// back the topic and the draft together, since the entry alone would be a draft on a
// trashed topic, emptied from the trash with the rest. This is for a draft trashed out of
// a thread that stayed, which Topics().Restore leaves in the trash.
//
// HEY answers a restore with a redirect to the entry's thread, /topics/{id}, and the SDK
// takes that redirect as the answer rather than follow it. Any other redirect is HEY
// restoring nothing, and is an API error whose HTTPStatus is the redirect's: one to the
// draft's editor when it could not hand a held message to delivery (the message is still
// held), one to the family reactivation page when the account's family organizer has to
// reactivate it.
func (s *EntriesService) Restore(ctx context.Context, entryID int64) error {
	op := OperationInfo{
		Service: "Entries", Operation: "RestoreEntry",
		ResourceType: "entry", IsMutation: true, ResourceID: entryID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		// The raw request, so the redirect is read before its body, which may fail to arrive.
		resp, err := s.client.genClient().RestoreEntry(contextWithRedirectAsAnswer(ctx), entryID)
		if err != nil {
			return err
		}
		if location, redirected := redirectAnswer(resp); redirected {
			_ = resp.Body.Close()
			if _, restored := RestoredTopicID(location); restored {
				return nil
			}
			return entryWriteRedirected(resp, location, entryID, true, "restored",
				"HEY answered with a redirect that is not the entry's thread, so nothing is known to be restored")
		}
		// Anything else is read by the generated parser, as UndoSend's is.
		parsed, perr := generated.ParseRestoreEntryResponse(resp)
		if perr != nil {
			return perr
		}
		return CheckResponse(parsed.HTTPResponse)
	})
}

// RestoredTopicID reads the thread a restore's redirect names, for a caller holding that
// Location: /topics/{id}, the thread alone, is a restore, and ok is false for anything
// else. A thread with a draft expanded in it (?expanded_draft=) is not: that is where HEY
// sends a draft it could not send.
func RestoredTopicID(location string) (topicID int64, ok bool) {
	parsed, err := url.Parse(location)
	if err != nil || parsed.Query().Has("expanded_draft") {
		return 0, false
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 2 || parts[0] != "topics" {
		return 0, false
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// entryWriteRedirected is the error for a redirect HEY answered an entry write with in place
// of making it. done says in the past tense what the write would have done ("restored"),
// and otherwise is the message for a redirect the SDK has no reading of. flushes says the
// write first sends what Undo Send holds, so a redirect to the draft's editor is that send
// failing. The redirect's own status is the error's, so a caller can tell it from a
// refusal HEY gave in JSON.
func entryWriteRedirected(resp *http.Response, location string, entryID int64, flushes bool, done, otherwise string) *Error {
	message := otherwise
	switch {
	case flushes && isDraftEditor(location, entryID):
		message = fmt.Sprintf("HEY could not send the message Undo Send holds for entry %d, so nothing was %s; the message is still held", entryID, done)
	case isFamilyReactivation(location):
		message = "the account is inactive until its family organizer reactivates it, so nothing was " + done
	}
	// The write's own key goes with it, as on any other failure of a keyed create.
	e := answerError(resp, ErrAPI(resp.StatusCode, message))
	if done == "sent" && (resp.StatusCode == http.StatusFound || resp.StatusCode == http.StatusSeeOther) {
		e.KeptDraftID = keptDraftID(location)
	}
	return e
}

// keptDraftID is the draft a send's redirect names as the one HEY kept it as: the draft's
// editor, /messages/{id}/edit, or its thread with that draft expanded,
// /topics/{id}?expanded_draft={id} (haystack's EntryResponses: respond_to_not_addressed_entry,
// respond_to_delivery_not_allowed_for_entry, respond_to_delivery_not_enqueued_for_entry).
// These are the Locations an undo send answers with, so UndoneEntryID reads them. Zero for
// any other Location: the thread alone, where HEY sends a message sent and since trashed,
// names no draft. A reply on a collection's comment thread has the second form at
// /collections/{id}?expanded_draft={id}, since topic_entry routes a shadowed topic there.
func keptDraftID(location string) int64 {
	id, _ := UndoneEntryID(location)
	return id
}

// isDraftEditor reports a Location naming the entry's draft editor, /messages/{id}/edit,
// where HEY sends an entry write whose held message it could not hand to delivery.
func isDraftEditor(location string, entryID int64) bool {
	parts := locationSegments(location)
	return len(parts) == 3 && parts[0] == "messages" && parts[1] == strconv.FormatInt(entryID, 10) && parts[2] == "edit"
}

// isFamilyReactivation reports a Location naming an account's family reactivation page,
// /accounts/{id}/family_reactivations/new, where HEY sends every request from a family
// member whose organizer has to reactivate the account, before it does anything.
func isFamilyReactivation(location string) bool {
	parts := locationSegments(location)
	return len(parts) == 4 && parts[0] == "accounts" && parts[2] == "family_reactivations" && parts[3] == "new"
}

// locationSegments is a Location's path split into its segments; nil when it will not parse.
func locationSegments(location string) []string {
	parsed, err := url.Parse(location)
	if err != nil {
		return nil
	}
	return strings.Split(strings.Trim(parsed.Path, "/"), "/")
}

// DraftPage is one page of drafts along with the cursor for the page after it. The
// index pages by geared_pagination's opaque cursor out of the Link header — a page
// number is answered with the first page forever — so NextPage is the only way to walk
// it; empty means the last page.
type DraftPage struct {
	Drafts   []generated.DraftMessage `json:"drafts"`
	NextPage string                   `json:"next_page"`
}

// ListDraftsPage answers the same drafts as ListDrafts along with the cursor for the
// page after them.
func (s *EntriesService) ListDraftsPage(ctx context.Context, page string) (result *DraftPage, err error) {
	op := OperationInfo{
		Service: "Entries", Operation: "ListDrafts",
		ResourceType: "draft", IsMutation: false,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.ListDraftsParams{}
		if page != "" {
			params.Page = &page
		}

		resp, rerr := s.client.genClient().ListDraftsWithResponse(ctx, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &DraftPage{}
		if resp.JSON200 != nil {
			result.Drafts = *resp.JSON200
		}
		if resp.HTTPResponse != nil {
			result.NextPage = gearedPageFromLink(resp.HTTPResponse.Header.Get("Link"))
		}
		return nil
	})
	return result, err
}

// DeleteDraft trashes a draft by its entry id, as ListDrafts reports it.
func (s *EntriesService) DeleteDraft(ctx context.Context, entryID int64) error {
	op := OperationInfo{
		Service: "Entries", Operation: "DeleteDraft",
		ResourceType: "draft", IsMutation: true, ResourceID: entryID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteDraftWithResponse(ctx, entryID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// DeleteAllDrafts trashes all unsent drafts in the account (DELETE /entries/drafts/all.json).
func (s *EntriesService) DeleteAllDrafts(ctx context.Context) error {
	op := OperationInfo{
		Service: "Entries", Operation: "DeleteAllDrafts",
		ResourceType: "draft", IsMutation: true,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteAllDraftsWithResponse(ctx)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// CreateReplyDraft saves a reply to an entry as a draft instead of delivering it, and
// answers the draft's entry id. Unlike CreateReply it needs no recipients — HEY keeps
// whatever the draft carries.
//
// ActingSenderID works as it does on CreateReply: pass ReplySentAs of NewReply's
// prefill so the draft is saved under the identity HEY resolved for the thread; zero
// falls back to the account's default sender.
//
// Subject matters here: HEY does not derive one, and a reply draft saved without it
// shows as "No subject" in Drafts. Pass the prefilled "Re: …" from NewReply. Empty
// leaves it off the wire.
//
// HEY answers a saved draft with a 204 and its Location. A redirect is no save it can
// name, and is an API error whose HTTPStatus is the redirect's; it is not followed.
func (s *EntriesService) CreateReplyDraft(ctx context.Context, entryID, actingSenderID int64, subject, content string, to, cc, bcc []string) (draftEntryID int64, err error) {
	return s.CreateReplyDraftWithOptions(ctx, entryID, DraftContent{
		Subject:        subject,
		Content:        content,
		To:             to,
		CC:             cc,
		BCC:            bcc,
		ActingSenderID: actingSenderID,
	})
}

// CreateReplyDraftWithOptions saves a reply to an entry as a draft with full
// DraftContent options (including Schedule and Autodraft) and returns the draft's
// entry id.
func (s *EntriesService) CreateReplyDraftWithOptions(ctx context.Context, entryID int64, draft DraftContent) (draftEntryID int64, err error) {
	op := OperationInfo{
		Service: "Entries", Operation: "CreateReply",
		ResourceType: "draft", IsMutation: true, ResourceID: entryID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		senderID, serr := s.client.resolveDraftSenderID(ctx, draft)
		if serr != nil {
			return serr
		}

		body := generated.CreateReplyRequestContent{
			ActingSenderId: senderID,
			Message:        generated.ReplyMessagePayload{Subject: draft.Subject, Content: draft.Content},
			Entry:          draftEntryPayload(draft),
		}

		var (
			resp *generated.CreateReplyResponse
			rerr error
		)
		if draft.Autodraft {
			data, merr := json.Marshal(struct {
				ActingSenderID int64                          `json:"acting_sender_id,omitempty"`
				Autodraft      string                         `json:"autodraft,omitempty"`
				Entry          *generated.MessageEntryPayload `json:"entry,omitempty"`
				Message        generated.ReplyMessagePayload  `json:"message"`
			}{
				ActingSenderID: body.ActingSenderId,
				Autodraft:      "true",
				Entry:          body.Entry,
				Message:        body.Message,
			})
			if merr != nil {
				return merr
			}
			resp, rerr = s.client.genClient().CreateReplyWithBodyWithResponse(ctx, entryID, "application/json", bytes.NewReader(data))
		} else {
			resp, rerr = s.client.genClient().CreateReplyWithResponse(ctx, entryID, body)
		}
		if rerr != nil {
			return rerr
		}
		if isRedirectStatus(resp.HTTPResponse) {
			return entryWriteRedirected(resp.HTTPResponse, resp.HTTPResponse.Header.Get("Location"), entryID, false, "saved",
				"HEY did not save the reply draft: it answered with a redirect, not the draft's Location")
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		draftEntryID, rerr = draftEntryIDFromLocation(resp.HTTPResponse)
		return rerr
	})
	return draftEntryID, err
}

// NewReply returns a prefilled reply to an entry: the quoted body; in Addressed, the
// recipients a reply goes to as HEY computes them — the entry's sender moved onto the
// To line and the acting user's own addresses, aliases and catch-alls excluded; and in
// Sender, the identity HEY resolved for the reply from the thread's own to and from
// addresses, present only when it differs from the acting user, whose contact is
// Creator. This is the recipient list CreateReply should be handed, and ReplySentAs
// reads its acting sender.
func (s *EntriesService) NewReply(ctx context.Context, entryID int64) (result *generated.MessageDraft, err error) {
	op := OperationInfo{
		Service: "Entries", Operation: "NewEntryReply",
		ResourceType: "entry", IsMutation: false, ResourceID: entryID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().NewEntryReplyWithResponse(ctx, entryID)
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

// NewForward returns a prefilled forward of an entry: the "Fwd:" subject, the quoted body and
// blank recipients. Fill in the recipients and send it with MessagesService.Send, with
// ActingSenderID ReplySentAs(prefill).Id: a forward is a new thread, sent from the address the
// original came to (Create sends from the default sender). Its content names each of the
// original's files as a Trix attachment, which Send delivers with it; remove one's <figure> to
// leave that file out.
func (s *EntriesService) NewForward(ctx context.Context, entryID int64) (result *generated.MessageDraft, err error) {
	op := OperationInfo{
		Service: "Entries", Operation: "NewEntryForward",
		ResourceType: "entry", IsMutation: false, ResourceID: entryID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().NewEntryForwardWithResponse(ctx, entryID)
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

// SentAgain is what Send it again (EntriesService.SendAgain) came to, as HEY answers it. Each
// is an answer, not a failure: a person pressed a button and this is what the press did.
type SentAgain string

const (
	// SentAgainPressed is the press taken, now or before and still on its way: the message
	// goes again (a 204).
	SentAgainPressed SentAgain = "pressed"
	// SentAgainRefused is the press refused: the person is not the message's writer, the
	// note is not the newest DeliveryError answering it, the message or its thread is no
	// longer held (thrown away, or in the Trash), the account may not send, or the message
	// is not failed, as when it went on a try after the note was written (a 422).
	SentAgainRefused SentAgain = "refused"
	// SentAgainNoSuchMessage is no entry the person may read by that id, or no
	// DeliveryError answering a message HEY mails (a 404).
	SentAgainNoSuchMessage SentAgain = "no_such_message"
)

// SendAgain is Send it again on a message HEY gave up delivering: it sends the message the
// DeliveryError note deliveryErrorID answers again, by its writer, under the same Message-ID
// and Date. The id is the note's, the DeliveryError entry HEY wrote when it gave up, never
// the message's own.
//
// HEY's 204, 422 and 404 are each the SentAgain they mean rather than an error, as a person
// pressed a button and this is what the press did; any other success is SentAgainPressed,
// and any other failure is the error the SDK's other calls answer. It is sent once, never
// resent on a timeout or a 5xx: HEY takes a second press while the first is on its way as
// the same press, but one that arrives after the message went out again and failed meets a
// newer note and is refused, which would tell the person something that did not happen.
func (s *EntriesService) SendAgain(ctx context.Context, deliveryErrorID int64) (sentAgain SentAgain, err error) {
	op := OperationInfo{
		Service: "Entries", Operation: "SendEntryAgain",
		ResourceType: "entry", IsMutation: true, ResourceID: deliveryErrorID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().SendEntryAgainWithResponse(ctx, deliveryErrorID)
		if rerr != nil {
			return rerr
		}
		switch resp.StatusCode() {
		case http.StatusUnprocessableEntity:
			sentAgain = SentAgainRefused
			return nil
		case http.StatusNotFound:
			sentAgain = SentAgainNoSuchMessage
			return nil
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		sentAgain = SentAgainPressed
		return nil
	})
	return sentAgain, err
}
