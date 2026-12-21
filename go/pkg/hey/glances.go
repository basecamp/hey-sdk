package hey

import (
	"context"
	"fmt"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// GetGlance returns when The Feed or Paper Trail was last glanced at, for the account the
// client is scoped to: the moment its "New since you last visited" line stands at, nil if
// never, and the line's words. Any other box, or a demo account's, is CodeNotFound.
func (s *BoxesService) GetGlance(ctx context.Context, boxID int64) (result *generated.GetBoxGlanceResponseContent, err error) {
	op := OperationInfo{
		Service: "Boxes", Operation: "GetBoxGlance",
		ResourceType: "box", IsMutation: false, ResourceID: boxID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetBoxGlanceWithResponse(ctx, boxID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the glance", resp.StatusCode())))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// RecordGlance records a glance at The Feed or Paper Trail, as each visit does on the web, for
// the account the client is scoped to: the line moves to just after the box's newest posting,
// and a box with no postings is left as it is. Any other box, or a demo account's, is
// CodeNotFound.
func (s *BoxesService) RecordGlance(ctx context.Context, boxID int64) error {
	op := OperationInfo{
		Service: "Boxes", Operation: "RecordBoxGlance",
		ResourceType: "box", IsMutation: true, ResourceID: boxID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().RecordBoxGlanceWithResponse(ctx, boxID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}
