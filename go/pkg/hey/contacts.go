package hey

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// ContactsService handles contact operations.
type ContactsService struct {
	client *Client
}

// NewContactsService creates a new ContactsService.
func NewContactsService(client *Client) *ContactsService {
	return &ContactsService{client: client}
}

// List returns all contacts.
func (s *ContactsService) List(ctx context.Context, params *generated.ListContactsParams) (result *generated.ListContactsResponseContent, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "ListContacts",
		ResourceType: "contact", IsMutation: false,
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
	resp, err := s.client.gen.ListContactsWithResponse(ctx, params)
	if err != nil {
		return nil, err
	}
	if err = CheckResponse(resp.HTTPResponse); err != nil {
		return nil, err
	}
	return resp.JSON200, nil
}

// Get returns a specific contact by ID.
func (s *ContactsService) Get(ctx context.Context, contactID int64) (result *generated.ContactDetail, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "GetContact",
		ResourceType: "contact", IsMutation: false, ResourceID: contactID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		result, err = s.get(ctx, contactID)
		return err
	})
	return result, err
}

// get is the un-instrumented read shared by Get and Update.
func (s *ContactsService) get(ctx context.Context, contactID int64) (*generated.ContactDetail, error) {
	resp, err := s.client.genClient().GetContactWithResponse(ctx, contactID, nil)
	if err != nil {
		return nil, err
	}
	if err = CheckResponse(resp.HTTPResponse); err != nil {
		return nil, err
	}
	return resp.JSON200, nil
}

// ContactPage is one page of a contact and the threads they are on: the cursor for the
// page below is empty on the last page.
type ContactPage struct {
	Contact  *generated.ContactDetail `json:"contact"`
	NextPage string                   `json:"next_page"`
}

// ThreadsPage reads a contact with one page of the threads they are on — what HEY heads
// "All threads with …" (the contact's entries_title). An empty cursor starts at the top;
// the next page's cursor comes back on the page before it.
func (s *ContactsService) ThreadsPage(ctx context.Context, contactID int64, cursor string) (result *ContactPage, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "GetContact",
		ResourceType: "contact", IsMutation: false, ResourceID: contactID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.GetContactParams{}
		if cursor != "" {
			params.Page = &cursor
		}
		resp, rerr := s.client.genClient().GetContactWithResponse(ctx, contactID, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &ContactPage{Contact: resp.JSON200}
		if resp.HTTPResponse != nil {
			result.NextPage = gearedPageFromLink(resp.HTTPResponse.Header.Get("Link"))
		}
		return nil
	})
	return result, err
}

// --- Recipient autocomplete ---

// AddressableRecipient is one suggestion from HEY's recipient autocomplete list.
type AddressableRecipient struct {
	Value  string `json:"value"`  // one address, or a comma-separated list for a group / "Everyone at …"
	Label  string `json:"label"`  // the name to show
	Detail string `json:"detail"` // e.g. "@example.com" or "Contact group with 3 people"; empty for a person
}

// Addressable returns the recipients HEY suggests in a composer's To, Cc and Bcc fields,
// in HEY's order: the contacts the identity recently addressed, then every other contact
// by name, then "Everyone at …" for each active account with a domain, then the
// identity's contact groups. includeSelf asks for the identity's own addresses too, as
// the web composer does.
//
// HEY answers bare [value, label] and [value, label, detail] rows. A row with fewer than
// two strings is skipped rather than failing the read, and so is one with no address in
// it: "Everyone at …" for an account nobody else is on, or a contact group with no
// members.
func (s *ContactsService) Addressable(ctx context.Context, includeSelf bool) (result []AddressableRecipient, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "ListAddressableContacts",
		ResourceType: "contact", IsMutation: false,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		var params *generated.ListAddressableContactsParams
		if includeSelf {
			params = &generated.ListAddressableContactsParams{IncludeSelf: &includeSelf}
		}
		resp, rerr := s.client.genClient().ListAddressableContactsWithResponse(ctx, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 != nil {
			result = addressableRecipients(*resp.JSON200)
		}
		return nil
	})
	return result, err
}

// addressableRecipients reads HEY's autocomplete rows in order, skipping any row too short
// to name both a value and a label, and any whose value is empty and so names nobody to
// address.
func addressableRecipients(rows [][]string) []AddressableRecipient {
	recipients := make([]AddressableRecipient, 0, len(rows))
	for _, row := range rows {
		if len(row) < 2 || row[0] == "" {
			continue
		}
		recipient := AddressableRecipient{Value: row[0], Label: row[1]}
		if len(row) > 2 {
			recipient.Detail = row[2]
		}
		recipients = append(recipients, recipient)
	}
	return recipients
}

// --- Bundling and screening ---

// Bundle groups a contact's mail together in the box instead of listing every thread.
func (s *ContactsService) Bundle(ctx context.Context, contactID int64) error {
	op := OperationInfo{
		Service: "Contacts", Operation: "BundleContact",
		ResourceType: "contact", IsMutation: true, ResourceID: contactID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().BundleContactWithResponse(ctx, contactID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// Unbundle stops grouping a contact's mail.
func (s *ContactsService) Unbundle(ctx context.Context, contactID int64) error {
	op := OperationInfo{
		Service: "Contacts", Operation: "UnbundleContact",
		ResourceType: "contact", IsMutation: true, ResourceID: contactID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().UnbundleContactWithResponse(ctx, contactID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// ClearanceApproved and ClearanceDenied are the two screener decisions the API accepts.
const (
	ClearanceApproved = generated.ClearanceStatusApproved
	ClearanceDenied   = generated.ClearanceStatusDenied
)

// Screen answers the screener for a contact. Status is ClearanceApproved or ClearanceDenied.
func (s *ContactsService) Screen(ctx context.Context, contactID int64, status generated.ClearanceStatus) error {
	op := OperationInfo{
		Service: "Contacts", Operation: "UpdateContactClearance",
		ResourceType: "clearance", IsMutation: true, ResourceID: contactID,
	}

	if status != ClearanceApproved && status != ClearanceDenied {
		return &Error{Code: CodeValidation, Message: fmt.Sprintf("clearance status must be %q or %q, got %q", ClearanceApproved, ClearanceDenied, status)}
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().UpdateContactClearanceWithResponse(ctx, contactID, generated.UpdateContactClearanceRequestContent{Status: string(status)})
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// Clearances returns the screener summary — how many senders are waiting to be screened.
//
// Deprecated: use Client.Clearances(). PendingCount answers the same count, and Pending
// answers the senders themselves.
func (s *ContactsService) Clearances(ctx context.Context) (result *generated.ClearanceSummary, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "GetClearances",
		ResourceType: "clearance", IsMutation: false,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetClearancesWithResponse(ctx, &generated.GetClearancesParams{})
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

// --- Contact CRUD and notes ---

// ContactConflictError is returned when a contact write submits an email address that
// already belongs to another contact. HEY's web sends you to a merge form at that point;
// ConflictingContactIDs are the contacts it would have offered to merge with.
//
// A create that clashes still creates the contact — the merge happens afterwards — so
// ContactID is the contact that was written, not a contact that failed to be.
//
// It wraps the SDK's conflict error, so errors.As still finds a *hey.Error with
// CodeConflict for callers that only care that the write was refused.
type ContactConflictError struct {
	ContactID             int64
	ConflictingContactIDs []int64

	err *Error
}

// Error implements the error interface.
func (e *ContactConflictError) Error() string { return e.err.Error() }

// Unwrap returns the underlying conflict error.
func (e *ContactConflictError) Unwrap() error { return e.err }

// ContactParams describes a contact.
type ContactParams struct {
	// Name is the contact's display name.
	Name string
	// EmailAddress is their main address.
	EmailAddress string
	// AliasEmailAddresses are other addresses that belong to the same person.
	AliasEmailAddresses []string
	// AccountUserID picks the account the contact belongs to, on Create. One identity can
	// hold several accounts, each with its own contacts; this is the identity's user on
	// the one you mean, which Identity returns in all_users alongside its account_id.
	// Left zero, HEY files the contact under the first account. Update ignores it.
	AccountUserID int64
}

// Create adds a contact and returns it.
func (s *ContactsService) Create(ctx context.Context, params ContactParams) (contact *generated.Contact, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "CreateContact",
		ResourceType: "contact", IsMutation: true,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		if accountID, scoped := s.client.AccountID(); scoped {
			accountUserID, rerr := s.client.AccountUserID(ctx)
			if rerr != nil {
				return rerr
			}
			if params.AccountUserID != 0 && params.AccountUserID != accountUserID {
				return ErrUsage(fmt.Sprintf("account user %d does not belong to selected account %d", params.AccountUserID, accountID))
			}
			params.AccountUserID = accountUserID
		}

		resp, rerr := s.client.genClient().CreateContactWithResponse(ctx, createContactBody(params))
		if rerr != nil {
			return rerr
		}
		if cerr := contactWriteError(resp.JSON409, resp.HTTPResponse); cerr != nil {
			return cerr
		}
		contact = resp.JSON201
		return nil
	})
	return contact, err
}

// Update edits a contact and returns it. Empty fields are left alone, except
// AliasEmailAddresses, which replaces the whole list when it is non-nil.
//
// HEY's update is a full replacement (Contact::Ingress::Revise rewrites name, email and
// removes any alias not submitted), so the current contact is read first and unset
// fields are filled in from it before the write. That read-then-write is not atomic: a
// change made to the contact in between is overwritten with what was read. Pass every
// field explicitly when that matters.
//
// The contact that comes back is not always the one addressed: promoting an alias to the
// main address makes the alias the primary contact, and that is the one returned.
func (s *ContactsService) Update(ctx context.Context, contactID int64, params ContactParams) (contact *generated.Contact, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "UpdateContact",
		ResourceType: "contact", IsMutation: true, ResourceID: contactID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		current, rerr := s.get(ctx, contactID)
		if rerr != nil {
			return rerr
		}
		merged := params
		if merged.Name == "" {
			merged.Name = current.Name
		}
		if merged.EmailAddress == "" {
			merged.EmailAddress = current.EmailAddress
		}
		if merged.AliasEmailAddresses == nil {
			for _, alias := range current.Aliases {
				merged.AliasEmailAddresses = append(merged.AliasEmailAddresses, alias.EmailAddress)
			}
		}

		resp, rerr := s.client.genClient().UpdateContactWithResponse(ctx, contactID, contactBody(merged))
		if rerr != nil {
			return rerr
		}
		if cerr := contactWriteError(resp.JSON409, resp.HTTPResponse); cerr != nil {
			return cerr
		}
		contact = resp.JSON200
		return nil
	})
	return contact, err
}

// UpdateAvatar sets a contact's avatar from an uploaded blob's signed ID.
// Pass DirectUpload.SignedId returned by Attachments.Upload or CreateDirectUpload.
func (s *ContactsService) UpdateAvatar(ctx context.Context, contactID int64, signedBlobID string) (contact *generated.Contact, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "UpdateContactAvatar",
		ResourceType: "contact", IsMutation: true, ResourceID: contactID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.ContactAvatarRequestContent{
			Contact: generated.ContactAvatarPayload{UploadedAvatar: signedBlobID},
		}

		resp, rerr := s.client.genClient().UpdateContactAvatarWithResponse(ctx, contactID, body)
		if rerr != nil {
			return rerr
		}
		if cerr := contactWriteError(nil, resp.HTTPResponse); cerr != nil {
			return cerr
		}
		contact = resp.JSON200
		return nil
	})
	return contact, err
}

// DeleteAvatar removes a contact's uploaded avatar and returns them to their default avatar.
func (s *ContactsService) DeleteAvatar(ctx context.Context, contactID int64) error {
	op := OperationInfo{
		Service: "Contacts", Operation: "DeleteContactAvatar",
		ResourceType: "contact", IsMutation: true, ResourceID: contactID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteContactAvatarWithResponse(ctx, contactID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// Hide takes a contact out of the contact list. Nothing is deleted — Reveal brings them back.
func (s *ContactsService) Hide(ctx context.Context, contactID int64) error {
	op := OperationInfo{
		Service: "Contacts", Operation: "HideContact",
		ResourceType: "contact", IsMutation: true, ResourceID: contactID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().HideContactWithResponse(ctx, contactID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// Reveal puts a hidden contact back in the contact list and returns it.
func (s *ContactsService) Reveal(ctx context.Context, contactID int64) (contact *generated.Contact, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "RevealContact",
		ResourceType: "contact", IsMutation: true, ResourceID: contactID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().RevealContactWithResponse(ctx, contactID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		contact = resp.JSON200
		return nil
	})
	return contact, err
}

// Note returns the private note kept on a contact. Its fields are empty strings when
// there is no note.
func (s *ContactsService) Note(ctx context.Context, contactID int64) (note *generated.ContactNote, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "GetContactNote",
		ResourceType: "note", IsMutation: false, ResourceID: contactID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetContactNoteWithResponse(ctx, contactID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		note = resp.JSON200
		return nil
	})
	return note, err
}

// SetNote writes the private note you keep on a contact, replacing whatever was there,
// and returns the note as it now reads.
func (s *ContactsService) SetNote(ctx context.Context, contactID int64, note string) (result *generated.ContactNote, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "UpdateContactNote",
		ResourceType: "note", IsMutation: true, ResourceID: contactID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateContactNoteJSONRequestBody{
			Contact: generated.ContactNotePayload{Note: note},
		}

		resp, rerr := s.client.genClient().UpdateContactNoteWithResponse(ctx, contactID, body)
		if rerr != nil {
			return rerr
		}
		if cerr := contactWriteError(nil, resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// DeleteNote clears the private note on a contact.
func (s *ContactsService) DeleteNote(ctx context.Context, contactID int64) error {
	op := OperationInfo{
		Service: "Contacts", Operation: "DeleteContactNote",
		ResourceType: "note", IsMutation: true, ResourceID: contactID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteContactNoteWithResponse(ctx, contactID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// contactBody renders the contact params as the nested body the server expects. The
// contact key is always present because the server requires it, even on a partial write.
func contactBody(params ContactParams) generated.ContactRequestContent {
	return generated.ContactRequestContent{
		Contact: contactPayload(params),
	}
}

// createContactBody is contactBody plus the account to file the contact under.
func createContactBody(params ContactParams) generated.CreateContactRequestContent {
	return generated.CreateContactRequestContent{
		ActingUserId: params.AccountUserID,
		Contact:      contactPayload(params),
	}
}

func contactPayload(params ContactParams) generated.ContactPayload {
	return generated.ContactPayload{
		Name:                params.Name,
		EmailAddress:        params.EmailAddress,
		AliasEmailAddresses: params.AliasEmailAddresses,
	}
}

// conflictMessage reads the server's own words out of a 409. Contact writes answer the
// {"errors": [...]} list the other error paths use; elsewhere a 409 is a single message.
func conflictMessage(conflict *generated.ConflictErrorResponseContent) string {
	if len(conflict.Errors) > 0 {
		return strings.Join(conflict.Errors, "; ")
	}
	if conflict.Error != "" {
		return conflict.Error
	}
	// A 409 whose body we do not recognise still has to read as something.
	return "the contact conflicts with one that already exists"
}

// contactWriteError turns an email address that belongs to someone else into a typed
// ContactConflictError, and maps anything else by status: a contact the model itself
// rejected answers with HEY's reasons (CheckResponse).
func contactWriteError(conflict *generated.ConflictErrorResponseContent, resp *http.Response) error {
	var key string
	if resp != nil {
		key = sentIdempotencyKey(resp.Request)
	}
	if key != "" {
		if unknown := outcomeUnknown(resp, key); unknown != nil {
			return unknown
		}
	}
	if conflict != nil {
		e := ErrConflict(conflictMessage(conflict))
		e.IdempotencyKey = key
		return &ContactConflictError{
			ContactID:             conflict.ContactId,
			ConflictingContactIDs: conflict.ConflictingContactIds,
			err:                   e,
		}
	}
	return CheckResponse(resp)
}

// ContactGroupsPage is one page of the caller's contact groups in an account, by name, and
// the opaque cursor for the next page (empty on the last page).
type ContactGroupsPage struct {
	ContactGroups []generated.ContactGroup `json:"contact_groups"`
	NextPage      string                   `json:"next_page"`
}

// ListGroups returns one page of the caller's contact groups in an account. Each carries the
// number of its contacts; ListGroupContacts lists them. An empty page argument reads the first
// page.
func (s *ContactsService) ListGroups(ctx context.Context, accountID int64, page string) (result *ContactGroupsPage, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "ListContactGroups",
		ResourceType: "contact_group", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.ListContactGroupsParams{}
		if page != "" {
			params.Page = &page
		}
		resp, rerr := s.client.genClient().ListContactGroupsWithResponse(ctx, accountID, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &ContactGroupsPage{
			ContactGroups: resp.JSON200.ContactGroups,
			NextPage:      gearedPageFromLink(resp.HTTPResponse.Header.Get("Link")),
		}
		return nil
	})
	return result, err
}

// GetGroup returns one of the caller's contact groups.
func (s *ContactsService) GetGroup(ctx context.Context, accountID, contactGroupID int64) (result *generated.ContactGroup, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "GetContactGroup",
		ResourceType: "contact_group", IsMutation: false, ResourceID: contactGroupID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetContactGroupWithResponse(ctx, accountID, contactGroupID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &resp.JSON200.ContactGroup
		return nil
	})
	return result, err
}

// ContactGroupContactsPage is one page of a contact group's contacts, in the order they were
// added, and the opaque cursor for the next page (empty on the last page).
type ContactGroupContactsPage struct {
	Contacts []generated.Contact `json:"contacts"`
	NextPage string              `json:"next_page"`
}

// ListGroupContacts returns one page of a contact group's contacts. An empty page argument
// reads the first page.
func (s *ContactsService) ListGroupContacts(ctx context.Context, accountID, contactGroupID int64, page string) (result *ContactGroupContactsPage, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "ListContactGroupContacts",
		ResourceType: "contact_group", IsMutation: false, ResourceID: contactGroupID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.ListContactGroupContactsParams{}
		if page != "" {
			params.Page = &page
		}
		resp, rerr := s.client.genClient().ListContactGroupContactsWithResponse(ctx, accountID, contactGroupID, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &ContactGroupContactsPage{
			Contacts: resp.JSON200.Contacts,
			NextPage: gearedPageFromLink(resp.HTTPResponse.Header.Get("Link")),
		}
		return nil
	})
	return result, err
}

// CreateGroup adds a contact group and returns it. Contacts are email addresses, at most 1,000:
// HEY refuses more with a 422 and looks up none of them. A group without a name is called
// "New group".
func (s *ContactsService) CreateGroup(ctx context.Context, accountID int64, params generated.ContactGroupParams) (result *generated.ContactGroup, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "CreateContactGroup",
		ResourceType: "contact_group", IsMutation: true,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.CreateContactGroupJSONRequestBody{ContactGroup: params}
		resp, rerr := s.client.genClient().CreateContactGroupWithResponse(ctx, accountID, body)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &resp.JSON201.ContactGroup
		return nil
	})
	return result, err
}

// UpdateGroup changes the fields of a contact group that changes sets. Contacts, when not nil,
// replace the group's contacts: a pointer to an empty slice empties the group, and more than
// 1,000 is refused with a 422.
func (s *ContactsService) UpdateGroup(ctx context.Context, accountID, contactGroupID int64, changes generated.ContactGroupParams) error {
	op := OperationInfo{
		Service: "Contacts", Operation: "UpdateContactGroup",
		ResourceType: "contact_group", IsMutation: true, ResourceID: contactGroupID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateContactGroupJSONRequestBody{ContactGroup: changes}
		resp, err := s.client.genClient().UpdateContactGroupWithResponse(ctx, accountID, contactGroupID, body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// DeleteGroup deletes a contact group for good. Its contacts stay.
func (s *ContactsService) DeleteGroup(ctx context.Context, accountID, contactGroupID int64) error {
	op := OperationInfo{
		Service: "Contacts", Operation: "DeleteContactGroup",
		ResourceType: "contact_group", IsMutation: true, ResourceID: contactGroupID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteContactGroupWithResponse(ctx, accountID, contactGroupID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// GetUser returns the name and name tag of the user in the caller's account a contact
// belongs to.
func (s *ContactsService) GetUser(ctx context.Context, contactID int64) (result *generated.ContactUserResponse, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "GetContactUser",
		ResourceType: "contact", IsMutation: false, ResourceID: contactID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetContactUserWithResponse(ctx, contactID)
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

// UpdateUser changes the name or name tag of the user a contact belongs to. HEY refuses a
// name change it blocks with a validation error, and then changes nothing.
func (s *ContactsService) UpdateUser(ctx context.Context, contactID int64, changes generated.ContactUserParams) error {
	op := OperationInfo{
		Service: "Contacts", Operation: "UpdateContactUser",
		ResourceType: "contact", IsMutation: true, ResourceID: contactID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateContactUserJSONRequestBody{User: changes}
		resp, err := s.client.genClient().UpdateContactUserWithResponse(ctx, contactID, body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// NoteTyping tells HEY the person is editing the contact's note right now, as HEY's page does
// while they type: HEY shows "<name> is editing this note right now." to whoever has the note
// open. CodeNotFound for a contact the person cannot reach.
func (s *ContactsService) NoteTyping(ctx context.Context, contactID int64) error {
	op := OperationInfo{
		Service: "Contacts", Operation: "CreateContactNoteTyping",
		ResourceType: "note", IsMutation: true, ResourceID: contactID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().CreateContactNoteTypingWithResponse(ctx, contactID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// GetScreenedOut returns Screened Out: the threads of the senders you screened out.
func (s *ContactsService) GetScreenedOut(ctx context.Context, params *generated.GetScreenedOutTopicsParams) (*generated.TopicListResponse, error) {
	response, _, err := s.getScreenedOut(ctx, params)
	return response, err
}

// GetScreenedOutPage returns one page of Screened Out with the next-page cursor from the Link
// header and the total count. An empty page argument reads the first page.
func (s *ContactsService) GetScreenedOutPage(ctx context.Context, page string) (*TopicListPage, error) {
	response, header, err := s.getScreenedOut(ctx, &generated.GetScreenedOutTopicsParams{Page: topicListCursor(page)})
	if err != nil {
		return nil, err
	}
	return newTopicListPage(response, header), nil
}

func (s *ContactsService) getScreenedOut(ctx context.Context, params *generated.GetScreenedOutTopicsParams) (result *generated.TopicListResponse, header http.Header, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "GetScreenedOutTopics",
		ResourceType: "topic", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetScreenedOutTopicsWithResponse(ctx, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = resp.JSON200
		if resp.HTTPResponse != nil {
			header = resp.HTTPResponse.Header
		}
		return nil
	})
	return result, header, err
}

// EraseScreenedOut deletes every thread from the senders you screened out. HEY deletes them in
// the background, so they can take a little while to go.
func (s *ContactsService) EraseScreenedOut(ctx context.Context) error {
	op := OperationInfo{
		Service: "Contacts", Operation: "EraseScreenedOut",
		ResourceType: "topic", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().EraseScreenedOutWithResponse(ctx)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// Merge merges contacts into this one: each merged contact becomes an alias of it, and its
// email address and mail go with it. HEY merges up to three at a time and answers the others
// as unmerged, so a caller merging more asks again with what came back unmerged. A 422 merged
// nobody: none of the contacts can be merged into this one. HEY has no unmerge.
func (s *ContactsService) Merge(ctx context.Context, contactID int64, mergingContactIDs []int64) (result *generated.MergeContactsResponseContent, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "MergeContacts",
		ResourceType: "contact", IsMutation: true, ResourceID: contactID,
	}
	if len(mergingContactIDs) == 0 {
		return nil, &Error{Code: CodeValidation, Message: "merging needs at least one contact to merge"}
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, merr := s.client.genClient().MergeContactsWithResponse(ctx, contactID, generated.MergeContactsRequestContent{MergingContactIds: mergingContactIDs})
		if merr != nil {
			return merr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// CreateImport uploads a vCard (.vcf) file of contacts and answers the import's id. HEY reads
// the file in the background: poll GetImport for its progress. On a client scoped to an account
// the contacts are imported into that account, as its user; otherwise HEY imports them into the
// identity's first account.
//
// HEY answers an upload it took with a redirect to the import, /contacts/imports/{id}/edit. One
// made while the last import is still being read is turned away with a redirect to /contacts:
// that is CodeConflict, and nothing was imported. A file that isn't a vCard is sent back to the
// upload form, /contacts/imports/new, which is an API error with its status.
func (s *ContactsService) CreateImport(ctx context.Context, filename string, vcard []byte) (importID int64, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "CreateContactImport",
		ResourceType: "contact_import", IsMutation: true,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		var actingUserID int64
		if _, scoped := s.client.AccountID(); scoped {
			var uerr error
			if actingUserID, uerr = s.client.AccountUserID(ctx); uerr != nil {
				return uerr
			}
		}
		body, contentType, berr := contactImportBody(filename, vcard, actingUserID)
		if berr != nil {
			return berr
		}
		resp, perr := s.client.submitMultipart(ctx, "/contacts/imports", contentType, body, redirectsTo("/contacts/imports/#/edit", "/contacts"))
		if perr != nil {
			return perr
		}
		segments, _ := redirectSegments(resp.Location)
		if len(segments) == 1 {
			return &Error{Code: CodeConflict, Message: "HEY is still importing the last contacts file; nothing was imported", HTTPStatus: resp.StatusCode, RequestID: resp.RequestID}
		}
		importID, err = strconv.ParseInt(segments[2], 10, 64)
		return err
	})
	return importID, err
}

// contactImportBody wraps the vCard in the multipart form HEY's import page sends, with the user
// importing it when one is chosen.
func contactImportBody(filename string, vcard []byte, actingUserID int64) ([]byte, string, error) {
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)

	if actingUserID != 0 {
		if err := writer.WriteField("acting_user_id", strconv.FormatInt(actingUserID, 10)); err != nil {
			return nil, "", err
		}
	}

	if filename == "" {
		filename = "contacts.vcf"
	}

	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="import[file]"; filename=%q`, filename))
	header.Set("Content-Type", "text/vcard")
	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, "", err
	}
	if _, err = part.Write(vcard); err != nil {
		return nil, "", err
	}
	if err = writer.Close(); err != nil {
		return nil, "", err
	}
	return buffer.Bytes(), writer.FormDataContentType(), nil
}

// GetImport answers how far HEY got reading an import's vCard file: its status ("pending",
// "processing", "processed" or "failed") and how many of its cards it has read.
func (s *ContactsService) GetImport(ctx context.Context, importID int64) (result *generated.ContactImport, err error) {
	op := OperationInfo{
		Service: "Contacts", Operation: "GetContactImport",
		ResourceType: "contact_import", IsMutation: false, ResourceID: importID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, gerr := s.client.genClient().GetContactImportWithResponse(ctx, importID)
		if gerr != nil {
			return gerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}
