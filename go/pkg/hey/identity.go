package hey

import (
	"context"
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
		return CheckResponse(resp.HTTPResponse)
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

// ListAutoResponders returns the auto responder of every account the identity can reach.
func (s *IdentityService) ListAutoResponders(ctx context.Context) (result []generated.AutoResponder, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "ListAutoResponders",
		ResourceType: "auto_responder", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().ListAutoRespondersWithResponse(ctx)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = resp.JSON200.AutoResponders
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

// ListNotificationBells returns what notifies the identity: the Imbox, and every thread,
// contact and box with its bell on.
func (s *IdentityService) ListNotificationBells(ctx context.Context) (result *generated.NotificationBellsResponse, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "ListNotificationBells",
		ResourceType: "notification_bell", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().ListNotificationBellsWithResponse(ctx)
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

// ListRecyclables returns what an account recycles: the Feed, the contacts and boxes with a
// recycler, and the heavy senders HEY suggests recycling.
func (s *IdentityService) ListRecyclables(ctx context.Context, accountID int64) (result *generated.RecyclablesResponse, err error) {
	op := OperationInfo{
		Service: "Identity", Operation: "ListRecyclables",
		ResourceType: "recycler", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().ListRecyclablesWithResponse(ctx, accountID)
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
