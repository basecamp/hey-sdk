package hey

import (
	"context"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// AccountsService reads and changes an account's own settings, such as its Catch-all.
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
