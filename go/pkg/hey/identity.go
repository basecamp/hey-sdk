package hey

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// TimeFormat is the clock HEY renders times in: the generated type itself, so a value read
// off a generated model (TimeFormatPreference.TimeFormat) is one, with no conversion.
type TimeFormat = generated.TimeFormat

const (
	TimeFormatTwelveHour     = generated.TimeFormatTwelveHour
	TimeFormatTwentyFourHour = generated.TimeFormatTwentyFourHour
)

// IdentityService handles identity and navigation operations.
type IdentityService struct {
	client *Client
}

// NewIdentityService creates a new IdentityService.
func NewIdentityService(client *Client) *IdentityService {
	return &IdentityService{client: client}
}

// GetIdentity returns the current user's identity.
func (s *IdentityService) GetIdentity(ctx context.Context) (result *generated.Identity, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "GetIdentity",
		ResourceType: "identity", IsMutation: false,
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
	resp, err := s.client.gen.GetIdentityWithResponse(ctx)
	if err != nil {
		return nil, err
	}
	if err = CheckResponse(resp.HTTPResponse); err != nil {
		return nil, err
	}
	return resp.JSON200, nil
}

// UpdateFirstWeekDay sets which day the current identity's calendar weeks start on, and
// returns the day HEY stored.
func (s *IdentityService) UpdateFirstWeekDay(ctx context.Context, day time.Weekday) (result time.Weekday, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "UpdateFirstWeekDay",
		ResourceType: "identity", IsMutation: true,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateFirstWeekDayJSONRequestBody{
			IdentityPreference: generated.FirstWeekDayParams{FirstWeekDay: strings.ToLower(day.String())},
		}
		resp, rerr := s.client.genClient().UpdateFirstWeekDayWithResponse(ctx, body)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = time.Weekday(resp.JSON200.FirstWeekDay)
		return nil
	})
	return result, err
}

// UpdateTimeFormat sets whether HEY renders times on a 12-hour or 24-hour clock, and
// returns the format HEY stored.
func (s *IdentityService) UpdateTimeFormat(ctx context.Context, format TimeFormat) (result TimeFormat, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "UpdateTimeFormat",
		ResourceType: "identity", IsMutation: true,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateTimeFormatJSONRequestBody{
			TwentyFourHourTimeFormat: format == TimeFormatTwentyFourHour,
		}
		resp, rerr := s.client.genClient().UpdateTimeFormatWithResponse(ctx, body)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = resp.JSON200.TimeFormat
		return nil
	})
	return result, err
}

// UpdateUndoSend turns undo send on or off. GetIdentity serves the stored setting as UndoSend.
func (s *IdentityService) UpdateUndoSend(ctx context.Context, enabled bool) error {
	op := OperationInfo{
		Service: "Identity", Operation: "UpdateUndoSend",
		ResourceType: "identity", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateUndoSendJSONRequestBody{UndoSendEnabled: enabled}
		resp, err := s.client.genClient().UpdateUndoSendWithResponse(ctx, body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// CreateSudoSession puts the session in sudo with the person's password, which a
// CodeSudoRequired error asks for; the refused call is then made again. A wrong password,
// or a right one that has been breached, is a CodeValidation error whose FieldErrors name
// invalid_password or password_change_required; too many tries is CodeRateLimit. It is
// never retried, since every try counts against that limit.
func (s *IdentityService) CreateSudoSession(ctx context.Context, password string) error {
	op := OperationInfo{
		Service: "Identity", Operation: "CreateSudoSession",
		ResourceType: "sudo_session", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().CreateSudoSessionWithResponse(ctx, generated.CreateSudoSessionJSONRequestBody{Password: password})
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// GetStorefrontLocation returns where the storefront takes the account owner to pay for HEY:
// an address carrying a sign-in token good for 30 seconds, to open at once. The owner of the
// user's account alone (CodeForbidden otherwise). HEY hands it only to a client that stands in
// for the person's browser: the iPhone app's token does; a token from the macOS app or the CLI
// is CodeForbidden, whatever the User-Agent.
func (s *IdentityService) GetStorefrontLocation(ctx context.Context, userID int64) (result string, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "GetStorefrontLocation",
		ResourceType: "storefront_location", IsMutation: false, ResourceID: userID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetStorefrontLocationWithResponse(ctx, userID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the storefront's address", resp.StatusCode())))
		}
		result = resp.JSON200.Url
		return nil
	})
	return result, err
}

// JoinSpamCorps enlists you in the HEY Spam Corps. Get serves membership as SpamSpotter.
func (s *IdentityService) JoinSpamCorps(ctx context.Context) error {
	op := OperationInfo{
		Service: "Identity", Operation: "JoinSpamCorps",
		ResourceType: "identity", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().JoinSpamCorpsWithResponse(ctx)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// LeaveSpamCorps takes you out of the HEY Spam Corps.
func (s *IdentityService) LeaveSpamCorps(ctx context.Context) error {
	op := OperationInfo{
		Service: "Identity", Operation: "LeaveSpamCorps",
		ResourceType: "identity", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().LeaveSpamCorpsWithResponse(ctx)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// UpdateDefaultSender chooses the address new mail is sent from: contactID names one of
// the identity's senders, and nil sends from the address last used.
func (s *IdentityService) UpdateDefaultSender(ctx context.Context, contactID *int64) error {
	op := OperationInfo{
		Service: "Identity", Operation: "UpdateDefaultSender",
		ResourceType: "identity", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateDefaultSenderJSONRequestBody{
			IdentityDefaultSender: generated.DefaultSenderParams{ContactId: contactID},
		}
		resp, err := s.client.genClient().UpdateDefaultSenderWithResponse(ctx, body)
		if err != nil {
			return err
		}
		if err := CheckResponse(resp.HTTPResponse); err != nil {
			return err
		}
		s.client.defaultSenderChanges.Add(1)
		return nil
	})
}

// UpdateAutoTimeZone turns automatic time zone on or off. A non-empty timeZone stores that
// zone too; an empty one keeps the current zone.
func (s *IdentityService) UpdateAutoTimeZone(ctx context.Context, enabled bool, timeZone string) error {
	op := OperationInfo{
		Service: "Identity", Operation: "UpdateAutoTimeZone",
		ResourceType: "identity", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateAutoTimeZoneJSONRequestBody{
			AutoTimeZoneEnabled: enabled,
			TimeZone:            timeZone,
		}
		resp, err := s.client.genClient().UpdateAutoTimeZoneWithResponse(ctx, body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// GetNavigation returns the navigation structure for the current user.
func (s *IdentityService) GetNavigation(ctx context.Context) (result *generated.NavigationResponse, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "GetNavigation",
		ResourceType: "navigation", IsMutation: false,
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
	resp, err := s.client.gen.GetNavigationWithResponse(ctx)
	if err != nil {
		return nil, err
	}
	if err = CheckResponse(resp.HTTPResponse); err != nil {
		return nil, err
	}
	return resp.JSON200, nil
}

// AutoRespondersPage is one page of the identity's auto responders, newest account first, and
// the opaque cursor for the next page (empty on the last page).
type AutoRespondersPage struct {
	AutoResponders []generated.AutoResponder `json:"auto_responders"`
	NextPage       string                    `json:"next_page"`
}

// ListAutoResponders returns one page of the auto responders of every account the identity can
// reach. An empty page argument reads the first page.
func (s *IdentityService) ListAutoResponders(ctx context.Context, page string) (result *AutoRespondersPage, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "ListAutoResponders",
		ResourceType: "auto_responder", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.ListAutoRespondersParams{}
		if page != "" {
			params.Page = &page
		}
		resp, rerr := s.client.genClient().ListAutoRespondersWithResponse(ctx, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &AutoRespondersPage{
			AutoResponders: resp.JSON200.AutoResponders,
			NextPage:       gearedPageFromLink(resp.HTTPResponse.Header.Get("Link")),
		}
		return nil
	})
	return result, err
}

// GetAutoResponder returns one user's auto responder.
func (s *IdentityService) GetAutoResponder(ctx context.Context, userID int64) (result *generated.AutoResponder, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "GetAutoResponder",
		ResourceType: "auto_responder", IsMutation: false, ResourceID: userID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetAutoResponderWithResponse(ctx, userID)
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

// UpdateAutoResponder changes the fields of a user's auto responder that changes sets. While
// it is active, HEY answers incoming mail with it.
func (s *IdentityService) UpdateAutoResponder(ctx context.Context, userID int64, changes generated.AutoResponderParams) error {
	op := OperationInfo{
		Service: "Identity", Operation: "UpdateAutoResponder",
		ResourceType: "auto_responder", IsMutation: true, ResourceID: userID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateAutoResponderJSONRequestBody{AutoResponder: changes}
		resp, err := s.client.genClient().UpdateAutoResponderWithResponse(ctx, userID, body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// NotificationBellsPage is whether the Imbox notifies the identity, one page of the threads,
// contacts, domains and collections with their bell on (by kind, then newest first), and the
// opaque cursor for the next page (empty on the last page).
type NotificationBellsPage struct {
	Imbox             generated.ImboxNotificationBell `json:"imbox"`
	NotificationBells []generated.NotificationBell    `json:"notification_bells"`
	NextPage          string                          `json:"next_page"`
}

// ListNotificationBells returns one page of what notifies the identity. Every page carries the
// Imbox. An empty page argument reads the first page.
func (s *IdentityService) ListNotificationBells(ctx context.Context, page string) (result *NotificationBellsPage, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "ListNotificationBells",
		ResourceType: "notification_bell", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.ListNotificationBellsParams{}
		if page != "" {
			params.Page = &page
		}
		resp, rerr := s.client.genClient().ListNotificationBellsWithResponse(ctx, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &NotificationBellsPage{
			Imbox:             resp.JSON200.Imbox,
			NotificationBells: resp.JSON200.NotificationBells,
			NextPage:          gearedPageFromLink(resp.HTTPResponse.Header.Get("Link")),
		}
		return nil
	})
	return result, err
}

// EnableNotificationBell turns on push notifications for the notifiable a notifiable_sgid
// from ListNotificationBells names.
func (s *IdentityService) EnableNotificationBell(ctx context.Context, notifiableSGID string) error {
	op := OperationInfo{
		Service: "Identity", Operation: "EnableNotificationBell",
		ResourceType: "notification_bell", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().EnableNotificationBellWithResponse(ctx, notifiableSGID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// DisableNotificationBell turns off push notifications for the notifiable a notifiable_sgid
// from ListNotificationBells names.
func (s *IdentityService) DisableNotificationBell(ctx context.Context, notifiableSGID string) error {
	op := OperationInfo{
		Service: "Identity", Operation: "DisableNotificationBell",
		ResourceType: "notification_bell", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DisableNotificationBellWithResponse(ctx, notifiableSGID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// ToggleNotificationBell flips push notifications for the notifiable a notifiable_sgid from
// ListNotificationBells names.
func (s *IdentityService) ToggleNotificationBell(ctx context.Context, notifiableSGID string) error {
	op := OperationInfo{
		Service: "Identity", Operation: "ToggleNotificationBell",
		ResourceType: "notification_bell", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().ToggleNotificationBellWithResponse(ctx, notifiableSGID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// InboundRedeliveriesPage is one page of the senders whose mail HEY redelivers, newest first,
// and the opaque cursor for the next page (empty on the last page).
type InboundRedeliveriesPage struct {
	InboundRedeliveries []generated.InboundRedelivery `json:"inbound_redeliveries"`
	NextPage            string                        `json:"next_page"`
}

// ListInboundRedeliveries returns one page of the senders whose mail HEY redelivers. An empty
// page argument reads the first page.
func (s *IdentityService) ListInboundRedeliveries(ctx context.Context, page string) (result *InboundRedeliveriesPage, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "ListInboundRedeliveries",
		ResourceType: "inbound_redelivery", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.ListInboundRedeliveriesParams{}
		if page != "" {
			params.Page = &page
		}
		resp, rerr := s.client.genClient().ListInboundRedeliveriesWithResponse(ctx, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &InboundRedeliveriesPage{
			InboundRedeliveries: resp.JSON200.InboundRedeliveries,
			NextPage:            gearedPageFromLink(resp.HTTPResponse.Header.Get("Link")),
		}
		return nil
	})
	return result, err
}

// DeleteInboundRedelivery stops redelivering a sender's mail.
func (s *IdentityService) DeleteInboundRedelivery(ctx context.Context, inboundRedeliveryID int64) error {
	op := OperationInfo{
		Service: "Identity", Operation: "DeleteInboundRedelivery",
		ResourceType: "inbound_redelivery", IsMutation: true, ResourceID: inboundRedeliveryID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteInboundRedeliveryWithResponse(ctx, inboundRedeliveryID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// RecyclablesPage is one page of what an account recycles: the Feed, on every page; the
// contacts and domains with a recycler, newest first; the heavy senders HEY suggests
// recycling, on the first page only; and the opaque cursor for the next page (empty on the
// last page).
type RecyclablesPage struct {
	Feedbox           generated.Recyclable   `json:"feedbox"`
	Recyclers         []generated.Recyclable `json:"recyclers"`
	SuggestedContacts []generated.Recyclable `json:"suggested_contacts,omitempty"`
	NextPage          string                 `json:"next_page"`
}

// ListRecyclables returns one page of what an account recycles. An empty page argument reads
// the first page.
func (s *IdentityService) ListRecyclables(ctx context.Context, accountID int64, page string) (result *RecyclablesPage, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "ListRecyclables",
		ResourceType: "recycler", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.ListRecyclablesParams{}
		if page != "" {
			params.Page = &page
		}
		resp, rerr := s.client.genClient().ListRecyclablesWithResponse(ctx, accountID, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &RecyclablesPage{
			Feedbox:           resp.JSON200.Feedbox,
			Recyclers:         resp.JSON200.Recyclers,
			SuggestedContacts: resp.JSON200.SuggestedContacts,
			NextPage:          gearedPageFromLink(resp.HTTPResponse.Header.Get("Link")),
		}
		return nil
	})
	return result, err
}

// UpdateRecycler recycles a contact's or box's mail after period. recyclableSGID is a
// recyclable_sgid from ListRecyclables.
func (s *IdentityService) UpdateRecycler(ctx context.Context, accountID int64, recyclableSGID string, period generated.RecyclerPeriod) error {
	op := OperationInfo{
		Service: "Identity", Operation: "UpdateRecycler",
		ResourceType: "recycler", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateRecyclerJSONRequestBody{Period: string(period)}
		resp, err := s.client.genClient().UpdateRecyclerWithResponse(ctx, accountID, recyclableSGID, body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// DeleteRecycler stops recycling a contact's or box's mail.
func (s *IdentityService) DeleteRecycler(ctx context.Context, accountID int64, recyclableSGID string) error {
	op := OperationInfo{
		Service: "Identity", Operation: "DeleteRecycler",
		ResourceType: "recycler", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteRecyclerWithResponse(ctx, accountID, recyclableSGID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}
