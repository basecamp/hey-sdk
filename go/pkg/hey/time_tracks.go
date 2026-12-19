package hey

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// TimeTracksService handles time tracking operations.
type TimeTracksService struct {
	client *Client
}

// NewTimeTracksService creates a new TimeTracksService.
func NewTimeTracksService(client *Client) *TimeTracksService {
	return &TimeTracksService{client: client}
}

// TimeTrackPage is one page of tracked time: the completed tracks, the calendar's
// categories, and the cursor for the page after this one.
//
// Categories is the whole category list rather than the ones this page happens to use,
// because the index serves it for the filter — so a caller offering the filter never
// needs Categories() as well.
type TimeTrackPage struct {
	TimeTracks []generated.Recording         `json:"time_tracks"`
	Categories []generated.TimeTrackCategory `json:"categories"`
	NextPage   string                        `json:"next_page"`
}

// List returns a page of tracked time: completed tracks only, newest-ended first, with
// the calendar's categories alongside them. Pass nil params for the first page, or set
// CategoryId to narrow the list to one category — an id the calendar has no category for
// is a 404.
//
// A running track is not in this list; GetOngoing answers that.
//
// List drops the cursor for the next page. Walk the list with ListPage instead.
func (s *TimeTracksService) List(ctx context.Context, params *generated.ListTimeTracksParams) (result *generated.TrackedTime, err error) {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "ListTimeTracks",
		ResourceType: "time_track", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		result, _, err = s.list(ctx, params)
		return err
	})
	return result, err
}

// ListPage returns the same page as List along with the cursor for the page after it, so
// a caller walking the list is told when it has reached the end of it.
//
// An empty NextPage means there is no page after this one: geared_pagination only sends
// the Link header while there is more to read, so the last page carries no cursor and
// that is not an error. An empty page ends the list whatever cursor came with it.
func (s *TimeTracksService) ListPage(ctx context.Context, params *generated.ListTimeTracksParams) (result *TimeTrackPage, err error) {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "ListTimeTracks",
		ResourceType: "time_track", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		tracked, next, lerr := s.list(ctx, params)
		if lerr != nil {
			return lerr
		}
		result = &TimeTrackPage{NextPage: next}
		if tracked != nil {
			result.TimeTracks = tracked.TimeTracks
			result.Categories = tracked.Categories
		}
		return nil
	})
	return result, err
}

// list is the shared GET for List and ListPage: same request, same response handling.
// It hands back the payload untouched so List can answer it without rebuilding it.
func (s *TimeTracksService) list(ctx context.Context, params *generated.ListTimeTracksParams) (*generated.TrackedTime, string, error) {
	resp, err := s.client.genClient().ListTimeTracksWithResponse(ctx, params)
	if err != nil {
		return nil, "", err
	}
	if err = CheckResponse(resp.HTTPResponse); err != nil {
		return nil, "", err
	}
	next := ""
	if resp.HTTPResponse != nil {
		next = gearedPageFromLink(resp.HTTPResponse.Header.Get("Link"))
	}
	return resp.JSON200, next, nil
}

// GetOngoing returns the ongoing time track, or nil if none is active.
// Per ADR-004, a 404 response is treated as "no active track" rather than an error.
func (s *TimeTracksService) GetOngoing(ctx context.Context) (result *generated.Recording, err error) {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "GetOngoingTimeTrack",
		ResourceType: "time_track", IsMutation: false,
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
	resp, err := s.client.gen.GetOngoingTimeTrackWithResponse(ctx)
	if err != nil {
		return nil, err
	}
	// ADR-004: 404 means no ongoing time track — return nil, nil
	if err = checkResponseEmptyOn(resp.HTTPResponse, []int{http.StatusNotFound}); err != nil {
		return nil, err
	}
	if resp.HTTPResponse.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	return resp.JSON200, nil
}

// Start starts a new time track and returns it as a recording.
//
// It takes no parameters: HEY ignores the request body here and starts a track with
// defaults. Notes and a category come later, with Update or StopAndFile, both of which
// also stop the track. A 409 means a track is already ongoing.
func (s *TimeTracksService) Start(ctx context.Context) (result *generated.Recording, err error) {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "StartTimeTrack",
		ResourceType: "time_track", IsMutation: true,
	}
	if gater, ok := s.client.hooks.(GatingHooks); ok {
		if ctx, err = gater.OnOperationGate(ctx, op); err != nil {
			return
		}
	}
	start := time.Now()
	ctx = s.client.hooks.OnOperationStart(ctx, op)
	defer func() { s.client.hooks.OnOperationEnd(ctx, op, err, time.Since(start)) }()

	resp, err := s.client.genClient().StartTimeTrackWithResponse(ctx)
	if err != nil {
		return nil, err
	}
	if resp.JSON409 != nil {
		// A keyed start's 409 may refuse the key rather than the write.
		key := sentIdempotencyKey(resp.HTTPResponse.Request)
		if unknown := outcomeUnknown(resp.HTTPResponse, key); key != "" && unknown != nil {
			return nil, unknown
		}
		// A track is already running; hand back the server's message so the
		// caller can branch on CodeConflict rather than parse a generic error.
		conflict := ErrConflict(resp.JSON409.Error)
		conflict.IdempotencyKey = key
		return nil, conflict
	}
	if err = CheckResponse(resp.HTTPResponse); err != nil {
		return nil, err
	}
	return resp.JSON200, nil
}

// Update updates an existing time track.
//
// The body already carries the {calendar_time_track: {...}} wrapper the API expects.
//
// Every update completes the track, whether or not the body sets ends_at, so there is
// no adjusting a running track: updating one stops it. Set CategoryTitle to file the
// track under a category; the Category field is ignored by the server. An empty Notes is
// left alone; to clear the notes, use UpdateWithParams.
func (s *TimeTracksService) Update(ctx context.Context, timeTrackID int64, body generated.UpdateTimeTrackJSONRequestBody) (result *generated.Recording, err error) {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "UpdateTimeTrack",
		ResourceType: "time_track", IsMutation: true, ResourceID: timeTrackID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		result, err = s.update(ctx, timeTrackID, body, false)
		return err
	})
	return result, err
}

// UpdateTimeTrackParams is what an edit changes about a time track: Changes as Update takes
// them, and a flag for the clear that Changes can't spell. An empty Notes is left alone,
// since "" is Go's unset marker there, so ClearNotes clears.
type UpdateTimeTrackParams struct {
	Changes generated.UpdateTimeTrackPayload
	// ClearNotes clears the notes: they go on the wire as "", which HEY stores. It wins over
	// Changes.Notes when both are set.
	ClearNotes bool
}

// UpdateWithParams updates an existing time track, as Update does, and also clears the
// notes when params flags them, in the same request. Like every update, it completes the
// track: clearing the notes of a running track stops it.
func (s *TimeTracksService) UpdateWithParams(ctx context.Context, timeTrackID int64, params UpdateTimeTrackParams) (result *generated.Recording, err error) {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "UpdateTimeTrack",
		ResourceType: "time_track", IsMutation: true, ResourceID: timeTrackID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateTimeTrackJSONRequestBody{CalendarTimeTrack: params.Changes}
		result, err = s.update(ctx, timeTrackID, body, params.ClearNotes)
		return err
	})
	return result, err
}

// Stop stops an ongoing time track by setting ends_at to the current time.
// It reports itself to hooks as StopTimeTrack, distinct from UpdateTimeTrack,
// so a gating policy can allow one without the other; the request itself is
// the same PUT that Update sends.
func (s *TimeTracksService) Stop(ctx context.Context, timeTrackID int64) error {
	return s.StopAndFile(ctx, timeTrackID, "")
}

// StopAndFile stops a time track and files it under a category in the one request,
// creating the category if HEY has none by that name. An empty categoryTitle stops the
// track without filing it, which is what Stop does.
//
// Filing is only ever part of stopping: the server completes a track on every update,
// so there is no such thing as setting a category on a track that keeps running.
func (s *TimeTracksService) StopAndFile(ctx context.Context, timeTrackID int64, categoryTitle string) error {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "StopTimeTrack",
		ResourceType: "time_track", IsMutation: true, ResourceID: timeTrackID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		now := time.Now().UTC()
		_, err := s.update(ctx, timeTrackID, generated.UpdateTimeTrackJSONRequestBody{
			CalendarTimeTrack: generated.UpdateTimeTrackPayload{
				EndsAt:        &now,
				CategoryTitle: categoryTitle,
			},
		}, false)
		return err
	})
}

// update is the shared PUT for Update and Stop: same request, same response
// handling; only the announced operation differs. clearNotes sends notes as "".
func (s *TimeTracksService) update(ctx context.Context, timeTrackID int64, body generated.UpdateTimeTrackJSONRequestBody, clearNotes bool) (*generated.Recording, error) {
	reader, err := clearingBody(body, map[string]bool{"notes": clearNotes})
	if err != nil {
		return nil, err
	}
	resp, err := s.client.genClient().UpdateTimeTrackWithBodyWithResponse(ctx, timeTrackID, "application/json", reader)
	if err != nil {
		return nil, err
	}
	if err = CheckResponse(resp.HTTPResponse); err != nil {
		return nil, err
	}
	return resp.JSON200, nil
}

// Create records a stretch of time that has already finished.
//
// JSON callers send the fields flat; the server wraps them itself.
func (s *TimeTracksService) Create(ctx context.Context, body generated.CreateTimeTrackJSONRequestBody) (result *generated.Recording, err error) {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "CreateTimeTrack",
		ResourceType: "time_track", IsMutation: true,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().CreateTimeTrackWithResponse(ctx, body)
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

// Delete throws a time track away. timeTrackID is the recording's id.
func (s *TimeTracksService) Delete(ctx context.Context, timeTrackID int64) error {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "DeleteTimeTrack",
		ResourceType: "time_track", IsMutation: true, ResourceID: timeTrackID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteTimeTrackWithResponse(ctx, timeTrackID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// --- Categories and exports ---

// Categories returns the calendar's time track categories, alphabetically.
func (s *TimeTracksService) Categories(ctx context.Context) (result []generated.TimeTrackCategory, err error) {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "ListTimeTrackCategories",
		ResourceType: "category", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().ListTimeTrackCategoriesWithResponse(ctx)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 != nil {
			result = *resp.JSON200
		}
		return nil
	})
	return result, err
}

// CreateCategory adds a time track category. HEY answers it with a redirect to
// /calendar/time_tracks/categories, which is the success. Any other redirect or 2xx, including a
// redirect anywhere else (HEY's account guards send a write to an account page before it runs),
// is an API error carrying the status and request id, and is not followed.
func (s *TimeTracksService) CreateCategory(ctx context.Context, title string) error {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "CreateTimeTrackCategory",
		ResourceType: "category", IsMutation: true,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		_, err := s.client.submitForm(ctx, "POST", "/calendar/time_tracks/categories", categoryForm(title), redirectsTo("/calendar/time_tracks/categories"))
		return err
	})
}

// UpdateCategory renames a time track category. HEY answers it with a redirect to the category,
// /calendar/time_tracks/categories/{categoryID}, which is the success. Any other redirect or 2xx,
// including a redirect anywhere else (HEY's account guards send a write to an account page
// before it runs), is an API error carrying the status and request id, and is not followed.
func (s *TimeTracksService) UpdateCategory(ctx context.Context, categoryID int64, title string) error {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "UpdateTimeTrackCategory",
		ResourceType: "category", IsMutation: true, ResourceID: categoryID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		_, err := s.client.submitForm(ctx, "PATCH", fmt.Sprintf("/calendar/time_tracks/categories/%d", categoryID), categoryForm(title), redirectsTo(fmt.Sprintf("/calendar/time_tracks/categories/%d", categoryID)))
		return err
	})
}

// DeleteCategory removes a time track category. The tracks filed under it stay, uncategorized.
// HEY answers it with a redirect to /calendar/time_tracks/categories, which is the success.
// Any other redirect or 2xx, including a redirect anywhere else (HEY's account guards send a
// write to an account page before it runs), is an API error carrying the status and request
// id, and is not followed.
func (s *TimeTracksService) DeleteCategory(ctx context.Context, categoryID int64) error {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "DeleteTimeTrackCategory",
		ResourceType: "category", IsMutation: true, ResourceID: categoryID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		_, err := s.client.submitForm(ctx, "DELETE", fmt.Sprintf("/calendar/time_tracks/categories/%d", categoryID), nil, redirectsTo("/calendar/time_tracks/categories"))
		return err
	})
}

// Export returns every completed time track as CSV, newest first, with the columns
// Start, End, Duration, Category and Notes.
func (s *TimeTracksService) Export(ctx context.Context) (result []byte, err error) {
	op := OperationInfo{
		Service: "TimeTracks", Operation: "ExportTimeTracks",
		ResourceType: "time_track", IsMutation: false,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.GetCSV(ctx, "/calendar/time_tracks/exports")
		if rerr != nil {
			return rerr
		}
		result = resp.Data
		return nil
	})
	return result, err
}

// categoryForm renders a category title as the nested form the server expects.
func categoryForm(title string) url.Values {
	values := url.Values{}
	values.Set("category[title]", title)
	return values
}
