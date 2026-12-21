package hey

import (
	"context"
	"fmt"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// ClipsService handles clips — snippets of a message you saved for later.
type ClipsService struct {
	client *Client
}

// NewClipsService creates a new ClipsService.
func NewClipsService(client *Client) *ClipsService {
	return &ClipsService{client: client}
}

// ClipsPage is one page of clips, newest first, and the opaque cursor for the next page
// (empty on the last page).
type ClipsPage struct {
	Clips    []generated.Clip `json:"clips"`
	NextPage string           `json:"next_page"`
}

// List returns the newest page of clips (content, who wrote the entry they were taken
// from, and the topic). Use ListPage to read past it.
func (s *ClipsService) List(ctx context.Context) ([]generated.Clip, error) {
	page, err := s.ListPage(ctx, "")
	if err != nil {
		return nil, err
	}
	return page.Clips, nil
}

// ListPage returns one page of clips, newest first. An empty page argument reads the
// first page.
func (s *ClipsService) ListPage(ctx context.Context, page string) (result *ClipsPage, err error) {
	op := OperationInfo{
		Service: "Clips", Operation: "ListClips",
		ResourceType: "clip", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.ListClipsParams{}
		if page != "" {
			params.Page = &page
		}
		resp, rerr := s.client.genClient().ListClipsWithResponse(ctx, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &ClipsPage{NextPage: gearedPageFromLink(resp.HTTPResponse.Header.Get("Link"))}
		if resp.JSON200 != nil {
			result.Clips = *resp.JSON200
		}
		return nil
	})
	return result, err
}

// Create clips part of an entry and returns the clip.
func (s *ClipsService) Create(ctx context.Context, entryID int64, content string) (result *generated.Clip, err error) {
	op := OperationInfo{
		Service: "Clips", Operation: "CreateClip",
		ResourceType: "clip", IsMutation: true, ResourceID: entryID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.CreateClipJSONRequestBody{Clip: generated.ClipParams{EntryId: entryID, Content: content}}
		resp, rerr := s.client.genClient().CreateClipWithResponse(ctx, body)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON201 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the new clip", resp.StatusCode())))
		}
		result = resp.JSON201
		return nil
	})
	return result, err
}

// Delete throws a clip away.
func (s *ClipsService) Delete(ctx context.Context, clipID int64) error {
	op := OperationInfo{
		Service: "Clips", Operation: "DeleteClip",
		ResourceType: "clip", IsMutation: true, ResourceID: clipID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteClipWithResponse(ctx, clipID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}
