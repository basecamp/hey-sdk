package hey

import (
	"context"
	"fmt"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// AttendableContact is one person a calendar event's attendee field suggests.
type AttendableContact struct {
	EmailAddress string `json:"email_address"`
	Name         string `json:"name"` // the address itself when the contact has no name
}

// Attendable returns the people a calendar event's attendee field suggests: every approved
// contact the identity can reach, by name. includeSelf asks for the identity's own addresses
// too.
//
// HEY answers bare [email_address, name] rows. A row with fewer than two strings, or with no
// address, is skipped rather than failing the read.
func (s *ContactsService) Attendable(ctx context.Context, includeSelf bool) (result []AttendableContact, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "ListAttendableContacts",
		ResourceType: "contact", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		var params *generated.ListAttendableContactsParams
		if includeSelf {
			params = &generated.ListAttendableContactsParams{IncludeSelf: &includeSelf}
		}
		resp, rerr := s.client.genClient().ListAttendableContactsWithResponse(ctx, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = []AttendableContact{}
		if resp.JSON200 != nil {
			for _, row := range *resp.JSON200 {
				if len(row) < 2 || row[0] == "" {
					continue
				}
				result = append(result, AttendableContact{EmailAddress: row[0], Name: row[1]})
			}
		}
		return nil
	})
	return result, err
}

// ListedAttachmentsPage is one page of the files a contact or a domain sent, newest first, and
// the opaque cursor for the next page (empty on the last page). A page can hold fewer files
// than its size: HEY leaves out a file whose upload is gone.
type ListedAttachmentsPage struct {
	Attachments []generated.ListedAttachment `json:"attachments"`
	NextPage    string                       `json:"next_page"`
}

// ListAttachments returns one page of the files a contact sent, from the contact or any
// address HEY matches to them, as the contact's files page lists them. An empty page argument
// reads the first page. CodeNotFound for a contact the person cannot reach.
func (s *ContactsService) ListAttachments(ctx context.Context, contactID int64, page string) (result *ListedAttachmentsPage, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "ListContactAttachments",
		ResourceType: "contact", IsMutation: false, ResourceID: contactID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.ListContactAttachmentsParams{}
		if page != "" {
			params.Page = &page
		}
		resp, rerr := s.client.genClient().ListContactAttachmentsWithResponse(ctx, contactID, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the files", resp.StatusCode())))
		}
		result = &ListedAttachmentsPage{
			Attachments: *resp.JSON200,
			NextPage:    gearedPageFromLink(resp.HTTPResponse.Header.Get("Link")),
		}
		return nil
	})
	return result, err
}

// ListDomainAttachments returns one page of the files approved senders at a domain sent, one
// for each distinct content, as the domain's files page lists them. An empty page argument
// reads the first page. CodeNotFound for a domain the person cannot reach.
func (s *ContactsService) ListDomainAttachments(ctx context.Context, domainID int64, page string) (result *ListedAttachmentsPage, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "ListDomainAttachments",
		ResourceType: "contact", IsMutation: false, ResourceID: domainID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.ListDomainAttachmentsParams{}
		if page != "" {
			params.Page = &page
		}
		resp, rerr := s.client.genClient().ListDomainAttachmentsWithResponse(ctx, domainID, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the files", resp.StatusCode())))
		}
		result = &ListedAttachmentsPage{
			Attachments: *resp.JSON200,
			NextPage:    gearedPageFromLink(resp.HTTPResponse.Header.Get("Link")),
		}
		return nil
	})
	return result, err
}

// CorrespondedEntriesPage is one page of the messages from or to a contact, newest first, and
// the opaque cursor for the next page (empty on the last page).
type CorrespondedEntriesPage struct {
	Entries  []generated.CorrespondedEntry `json:"entries"`
	NextPage string                        `json:"next_page"`
}

// ListEmailsFrom returns one page of the messages a contact sent the person, from the contact
// or any address HEY matches to them, as the contact's "Just emails from" page lists them. An
// empty page argument reads the first page. CodeNotFound for a contact the person cannot reach.
func (s *ContactsService) ListEmailsFrom(ctx context.Context, contactID int64, page string) (result *CorrespondedEntriesPage, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "ListContactEmailsFrom",
		ResourceType: "contact", IsMutation: false, ResourceID: contactID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.ListContactEmailsFromParams{}
		if page != "" {
			params.Page = &page
		}
		resp, rerr := s.client.genClient().ListContactEmailsFromWithResponse(ctx, contactID, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the emails", resp.StatusCode())))
		}
		result = &CorrespondedEntriesPage{
			Entries:  *resp.JSON200,
			NextPage: gearedPageFromLink(resp.HTTPResponse.Header.Get("Link")),
		}
		return nil
	})
	return result, err
}

// ListEmailsTo returns one page of the messages the person sent a contact, to the contact or
// any address HEY matches to them, as the contact's "Just emails to" page lists them. An empty
// page argument reads the first page. CodeNotFound for a contact the person cannot reach.
func (s *ContactsService) ListEmailsTo(ctx context.Context, contactID int64, page string) (result *CorrespondedEntriesPage, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "ListContactEmailsTo",
		ResourceType: "contact", IsMutation: false, ResourceID: contactID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.ListContactEmailsToParams{}
		if page != "" {
			params.Page = &page
		}
		resp, rerr := s.client.genClient().ListContactEmailsToWithResponse(ctx, contactID, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the emails", resp.StatusCode())))
		}
		result = &CorrespondedEntriesPage{
			Entries:  *resp.JSON200,
			NextPage: gearedPageFromLink(resp.HTTPResponse.Header.Get("Link")),
		}
		return nil
	})
	return result, err
}
