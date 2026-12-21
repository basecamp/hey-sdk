package hey

import (
	"context"
	"fmt"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// DevicesService registers the devices an app pushes to. A device is the person's own,
// found by its push token first and its id after; another person's, or none, is
// CodeNotFound. None of its writes is retried: a second send on the client's own would be
// answered for the first.
type DevicesService struct {
	client *Client
}

// NewDevicesService creates a new DevicesService.
func NewDevicesService(client *Client) *DevicesService {
	return &DevicesService{client: client}
}

// Create registers this app's device for pushes and returns it. A token the person has
// registered already returns that device, now this session's, with nothing else of it
// changed; signing the session out removes it. A missing token or platform, or an app or
// platform HEY has no name for, is CodeValidation; a session ended while the request was
// under way registers nothing and is CodeConflict.
func (s *DevicesService) Create(ctx context.Context, device generated.CreateDevicePayload) (result *generated.Device, err error) {
	op := OperationInfo{
		Service: "Devices", Operation: "CreateDevice",
		ResourceType: "device", IsMutation: true,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().CreateDeviceWithResponse(ctx, generated.CreateDeviceJSONRequestBody{Device: device})
		if rerr != nil {
			return rerr
		}
		if cerr := checkConflict(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the device", resp.StatusCode())))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// Update revises the device deviceID names (its push token, or its id) with the fields set
// in changes, leaving the rest as they are. A token another of the person's devices has, or
// an app or platform HEY has no name for, is CodeValidation. An empty Name is left alone; to
// clear the name, use UpdateWithParams.
func (s *DevicesService) Update(ctx context.Context, deviceID string, changes generated.UpdateDevicePayload) error {
	return s.UpdateWithParams(ctx, deviceID, UpdateDeviceParams{Changes: changes})
}

// UpdateDeviceParams is what an edit changes about a device: Changes as Update takes them,
// and a flag for the clear that Changes can't spell. An empty Name is left alone, since ""
// is Go's unset marker there, so ClearName clears.
type UpdateDeviceParams struct {
	Changes generated.UpdateDevicePayload
	// ClearName clears the device's name: it goes on the wire as "", which HEY stores. It
	// wins over Changes.Name when both are set.
	ClearName bool
}

// UpdateWithParams revises a device as Update does, and also clears its name when params
// flags it, in the same request.
func (s *DevicesService) UpdateWithParams(ctx context.Context, deviceID string, params UpdateDeviceParams) error {
	op := OperationInfo{
		Service: "Devices", Operation: "UpdateDevice",
		ResourceType: "device", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body, err := clearingBody(generated.UpdateDeviceJSONRequestBody{Device: params.Changes}, map[string]bool{"name": params.ClearName})
		if err != nil {
			return err
		}
		resp, err := s.client.genClient().UpdateDeviceWithBodyWithResponse(ctx, deviceID, "application/json", body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// Destroy removes the device deviceID names (its push token, or its id), so HEY pushes to it
// no more.
func (s *DevicesService) Destroy(ctx context.Context, deviceID string) error {
	op := OperationInfo{
		Service: "Devices", Operation: "DestroyDevice",
		ResourceType: "device", IsMutation: true,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DestroyDeviceWithResponse(ctx, deviceID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}
