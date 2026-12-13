package hey

import (
	"context"
	"fmt"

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
			return ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the billing", resp.StatusCode()))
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
			return ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the invoice's address", resp.StatusCode()))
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
			return ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the family", resp.StatusCode()))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}
