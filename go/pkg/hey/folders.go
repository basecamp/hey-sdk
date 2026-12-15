package hey

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// FoldersService reads folders — the labels you file threads under.
type FoldersService struct {
	client *Client
}

// NewFoldersService creates a new FoldersService.
func NewFoldersService(client *Client) *FoldersService {
	return &FoldersService{client: client}
}

// FolderPage contains one page of a folder and its pagination state.
type FolderPage struct {
	Folder     *generated.FolderWithPostings `json:"folder"`
	NextPage   string                        `json:"next_page"`
	TotalCount int                           `json:"total_count"`
}

// Get returns a folder and the postings filed in its requested page.
func (s *FoldersService) Get(ctx context.Context, folderID int64, params *generated.GetFolderParams) (*generated.FolderWithPostings, error) {
	page, err := s.GetPage(ctx, folderID, params)
	if err != nil || page == nil {
		return nil, err
	}
	return page.Folder, nil
}

// GetPage returns a folder page with its next cursor and total posting count.
func (s *FoldersService) GetPage(ctx context.Context, folderID int64, params *generated.GetFolderParams) (result *FolderPage, err error) {
	op := OperationInfo{
		Service: "Folders", Operation: "GetFolder",
		ResourceType: "folder", IsMutation: false, ResourceID: folderID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetFolderWithResponse(ctx, folderID, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &FolderPage{Folder: resp.JSON200}
		if resp.HTTPResponse != nil {
			result.TotalCount, _ = strconv.Atoi(resp.HTTPResponse.Header.Get("X-Total-Count"))
			result.NextPage = gearedPageFromLink(resp.HTTPResponse.Header.Get("Link"))
		}
		return nil
	})
	return result, err
}

// Create makes a folder (label) on its own, with nothing filed in it, and returns it. A name
// that's already a label returns that label rather than making a second.
func (s *FoldersService) Create(ctx context.Context, name string) (result *generated.Folder, err error) {
	op := OperationInfo{
		Service: "Folders", Operation: "CreateFolder",
		ResourceType: "folder", IsMutation: true,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.CreateFolderJSONRequestBody{Folder: generated.FolderParams{Name: name}}
		resp, rerr := s.client.genClient().CreateFolderWithResponse(ctx, body)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		// HEY answers 201 with a new label and 200 with the one a taken name already names; the
		// generated client decodes only the 201, so both are read from the body here.
		var folder generated.Folder
		status := resp.StatusCode()
		if (status != http.StatusCreated && status != http.StatusOK) || json.Unmarshal(resp.Body, &folder) != nil || folder.Id == 0 {
			return ErrAPI(status, fmt.Sprintf("HEY answered HTTP %d without the label", status))
		}
		result = &folder
		return nil
	})
	return result, err
}

// Update renames a folder (label) and returns it. A name that's already another label, or one
// past the length limit, is a validation error carrying HEY's reason, and the label keeps its
// old name.
func (s *FoldersService) Update(ctx context.Context, folderID int64, name string) (result *generated.Folder, err error) {
	op := OperationInfo{
		Service: "Folders", Operation: "UpdateFolder",
		ResourceType: "folder", IsMutation: true, ResourceID: folderID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateFolderJSONRequestBody{Folder: generated.FolderParams{Name: name}}
		resp, rerr := s.client.genClient().UpdateFolderWithResponse(ctx, folderID, body)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil || resp.JSON200.Id == 0 {
			return ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the label", resp.StatusCode()))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}
