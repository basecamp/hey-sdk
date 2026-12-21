package hey

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// AccountsService reads and changes an account's own settings, such as its Catch-all, reads its
// plan and invoices, and closes it.
//
// Billing is behind HEY's sudo. Out of it, calls fail with an *Error whose Code is
// CodeSudoRequired; IdentityService.CreateSudoSession with the person's password opens it,
// and the call is made again. A client that doesn't act in a session of its own (an old CLI
// token riding the browser's session) gets a plain CodeForbidden instead.
type AccountsService struct {
	client *Client
}

// NewAccountsService creates a new AccountsService.
func NewAccountsService(client *Client) *AccountsService {
	return &AccountsService{client: client}
}

// Catchall says whether the account's Catch-all is on. Only the account's owner can read it,
// and only on an account that can have one or still has one on; anyone else gets a
// forbidden error.
func (s *AccountsService) Catchall(ctx context.Context, accountID int64) (result *generated.CatchallSetting, err error) {
	op := OperationInfo{
		Service: "Accounts", Operation: "GetCatchall",
		ResourceType: "catchall", IsMutation: false, ResourceID: accountID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetCatchallWithResponse(ctx, accountID)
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

// ToggleCatchall flips the account's Catch-all, as HEY web's toggle does, and returns its
// state after. Turning it on needs an account on its own domain; that, and anyone but the
// owner, is a forbidden error.
func (s *AccountsService) ToggleCatchall(ctx context.Context, accountID int64) (result *generated.CatchallSetting, err error) {
	op := OperationInfo{
		Service: "Accounts", Operation: "ToggleCatchall",
		ResourceType: "catchall", IsMutation: true, ResourceID: accountID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().ToggleCatchallWithResponse(ctx, accountID)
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

// GetBilling returns the plan an account is on, its card, HEY for Families and its invoices.
// Account owner, in sudo.
func (s *AccountsService) GetBilling(ctx context.Context, accountID int64) (result *generated.GetAccountBillingResponseContent, err error) {
	op := OperationInfo{
		Service: "Accounts", Operation: "GetAccountBilling",
		ResourceType: "billing", IsMutation: false, ResourceID: accountID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().GetAccountBillingWithResponse(ctx, accountID)
		if err != nil {
			return err
		}
		if err := CheckResponse(resp.HTTPResponse); err != nil {
			return err
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the billing", resp.StatusCode())))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// GetInvoiceURL returns the signed address an invoice is read at. Account owner.
func (s *AccountsService) GetInvoiceURL(ctx context.Context, accountID, invoiceID int64) (result string, err error) {
	op := OperationInfo{
		Service: "Accounts", Operation: "GetAccountInvoice",
		ResourceType: "invoice", IsMutation: false, ResourceID: invoiceID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().GetAccountInvoiceWithResponse(ctx, accountID, invoiceID)
		if err != nil {
			return err
		}
		if err := CheckResponse(resp.HTTPResponse); err != nil {
			return err
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the invoice's address", resp.StatusCode())))
		}
		result = resp.JSON200.Url
		return nil
	})
	return result, err
}

// Close closes the account, as HEY web's cancellation page does. A paid account whose HEY
// renewal is running is an error with HTTPStatus 409 and nothing changed: the renewal is
// canceled on the web first, at GetBilling's Urls.Renewal. Account owner, in sudo.
func (s *AccountsService) Close(ctx context.Context, accountID int64) error {
	op := OperationInfo{
		Service: "Accounts", Operation: "CreateAccountCancellation",
		ResourceType: "cancellation", IsMutation: true, ResourceID: accountID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().CreateAccountCancellationWithResponse(ctx, accountID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// GetFamily returns the account's HEY for Families plan: whether this account organizes it,
// who is in it and who is invited, and how many places are left. HEY answers JSON only to a
// HEY-Native app's User-Agent (WithUserAgent); for one, an account in no family is
// CodeNotFound and an account HEY refuses (not subscribed, or HEY for Domains) CodeForbidden.
// Any other client is redirected to the web page, which is an error here.
func (s *AccountsService) GetFamily(ctx context.Context, accountID int64) (result *generated.GetAccountFamilyResponseContent, err error) {
	op := OperationInfo{
		Service: "Accounts", Operation: "GetAccountFamily",
		ResourceType: "family", IsMutation: false, ResourceID: accountID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetAccountFamilyWithResponse(ctx, accountID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the family", resp.StatusCode())))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// GetPaidStatus returns who bills the account and until when, as the apps' billing screens
// show it, from what HEY last heard from billing. The account's owner alone (CodeForbidden
// otherwise); a closed account answers too, a deleted or suspended one is CodeNotFound. No
// sudo.
func (s *AccountsService) GetPaidStatus(ctx context.Context, accountID int64) (result *generated.GetAccountPaidStatusResponseContent, err error) {
	op := OperationInfo{
		Service: "Accounts", Operation: "GetAccountPaidStatus",
		ResourceType: "paid_status", IsMutation: false, ResourceID: accountID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetAccountPaidStatusWithResponse(ctx, accountID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the paid status", resp.StatusCode())))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// ListExports returns the person's own exports of the account that have not expired, newest
// first, the kinds being exported now and whether the account is a HEY for Domains one. Any
// user of the account, in sudo.
func (s *AccountsService) ListExports(ctx context.Context, accountID int64) (result *generated.ListAccountExportsResponseContent, err error) {
	op := OperationInfo{
		Service: "Accounts", Operation: "ListAccountExports",
		ResourceType: "export", IsMutation: false, ResourceID: accountID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().ListAccountExportsWithResponse(ctx, accountID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the exports", resp.StatusCode())))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// CreateExport starts an export of one kind ("calendars", "contacts" or "emails"), which HEY
// prepares in the background and emails the person about, and returns it. One of that kind
// still pending or processing is CodeConflict, with no second started; a kind HEY does not
// export is an error with HTTPStatus 400. Any user of the account, in sudo. Never retried.
func (s *AccountsService) CreateExport(ctx context.Context, accountID int64, kind string) (result *generated.AccountExport, err error) {
	op := OperationInfo{
		Service: "Accounts", Operation: "CreateAccountExport",
		ResourceType: "export", IsMutation: true, ResourceID: accountID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().CreateAccountExportWithResponse(ctx, accountID, generated.CreateAccountExportJSONRequestBody{Kind: kind})
		if rerr != nil {
			return rerr
		}
		if cerr := checkConflict(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON201 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the export", resp.StatusCode())))
		}
		result = &resp.JSON201.Export
		return nil
	})
	return result, err
}

// GetExportDownloadURL returns the signed storage address a processed export is downloaded
// from, good for 24 hours. HEY answers it only to a HEY-Native app's User-Agent
// (WithUserAgent); for one, an expired export is an error with HTTPStatus 410 and one whose
// file is gone CodeNotFound. Any other client is redirected to the file, which is an error
// here.
func (s *AccountsService) GetExportDownloadURL(ctx context.Context, accountID, exportID int64) (result string, err error) {
	op := OperationInfo{
		Service: "Accounts", Operation: "GetAccountExportDownload",
		ResourceType: "export", IsMutation: false, ResourceID: accountID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetAccountExportDownloadWithResponse(ctx, accountID, exportID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the export's address", resp.StatusCode())))
		}
		result = resp.JSON200.Url
		return nil
	})
	return result, err
}

// GetFamilyInvitation returns the HEY for Families invitation waiting on the account: who
// sent it, whether joining ends what the account pays for itself, and the app store still
// renewing it. For a HEY-Native app's User-Agent (WithUserAgent) an account with no
// invitation is CodeNotFound; any other client is redirected, which is an error here.
func (s *AccountsService) GetFamilyInvitation(ctx context.Context, accountID int64) (result *generated.GetAccountFamilyInvitationResponseContent, err error) {
	op := OperationInfo{
		Service: "Accounts", Operation: "GetAccountFamilyInvitation",
		ResourceType: "family_invitation", IsMutation: false, ResourceID: accountID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetAccountFamilyInvitationWithResponse(ctx, accountID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the invitation", resp.StatusCode())))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// AcceptFamilyInvitation accepts the account's HEY for Families invitation, the one
// GetFamilyInvitation answered as invitationID: the account joins the family and the
// organizer is emailed. HEY answers it only to a HEY-Native app's User-Agent (WithUserAgent);
// for one, an invitationID that is no longer the account's invitation is CodeConflict with
// nothing written, and a refusal CodeValidation. Never retried.
func (s *AccountsService) AcceptFamilyInvitation(ctx context.Context, accountID, invitationID int64) error {
	op := OperationInfo{
		Service: "Accounts", Operation: "CreateAccountFamilyInvitationAcceptance",
		ResourceType: "family_invitation", IsMutation: true, ResourceID: accountID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().CreateAccountFamilyInvitationAcceptanceWithResponse(ctx, accountID,
			generated.CreateAccountFamilyInvitationAcceptanceJSONRequestBody{InvitationId: invitationID})
		if err != nil {
			return err
		}
		return checkConflict(resp.HTTPResponse)
	})
}

// GetClosed returns a closed account as HEY's closed page shows it: when it and its backups
// are deleted, whether it may be deleted now, and the web pages it is reopened and forwarded
// from. An open account is redirected, which is an error here.
func (s *AccountsService) GetClosed(ctx context.Context, accountID int64) (result *generated.GetClosedAccountResponseContent, err error) {
	op := OperationInfo{
		Service: "Accounts", Operation: "GetClosedAccount",
		ResourceType: "account", IsMutation: false, ResourceID: accountID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetClosedAccountWithResponse(ctx, accountID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the closed account", resp.StatusCode())))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// Delete deletes the account for good and ends the session, as HEY's deletion page does.
// confirmationPhrase is "DELETE", typed by the person; any other is CodeValidation. The
// account's owner alone. An open account is closed first, which needs sudo
// (CodeSudoRequired) and cancels a running card renewal. HEY answers it only to a
// HEY-Native app's User-Agent (WithUserAgent); any other client is redirected, which is an
// error here. Never retried.
func (s *AccountsService) Delete(ctx context.Context, accountID int64, confirmationPhrase string) error {
	op := OperationInfo{
		Service: "Accounts", Operation: "CreateAccountDeletion",
		ResourceType: "deletion", IsMutation: true, ResourceID: accountID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().CreateAccountDeletionWithResponse(ctx, accountID,
			generated.CreateAccountDeletionJSONRequestBody{ConfirmationPhrase: confirmationPhrase})
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// checkConflict is CheckResponse with HEY's 409 as CodeConflict, carrying the {"error": ...}
// HEY answered it with: a write HEY refused for the state it found, not a failure to retry.
func checkConflict(resp *http.Response) error {
	if resp == nil || resp.StatusCode != http.StatusConflict || !answeredByHEY(resp) {
		return CheckResponse(resp)
	}
	// A keyed create's 409 may refuse the key rather than the write (answerError).
	return conflictError(resp)
}

// conflictError is HEY's 409 as CodeConflict, carrying the {"error": ...} it came with.
func conflictError(resp *http.Response) *Error {
	var body struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(peekErrorBody(resp), &body)
	msg := body.Error
	if msg == "" {
		// A 409 without HEY's sentence still says why it failed.
		msg = "HEY refused this for the state it found"
	}
	return answerError(resp, ErrConflict(msg))
}
