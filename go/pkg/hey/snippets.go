package hey

import (
	"context"
	"fmt"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// SnippetsService handles snippets — reusable bits of text for the composer.
type SnippetsService struct {
	client *Client
}

// NewSnippetsService creates a new SnippetsService.
func NewSnippetsService(client *Client) *SnippetsService {
	return &SnippetsService{client: client}
}

// List returns the snippets, alphabetically, with their content as text and as HTML.
func (s *SnippetsService) List(ctx context.Context) (result []generated.Snippet, err error) {
	op := OperationInfo{
		Service: "Snippets", Operation: "ListSnippets",
		ResourceType: "snippet", IsMutation: false,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().ListSnippetsWithResponse(ctx)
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

// Create adds a snippet and returns it.
func (s *SnippetsService) Create(ctx context.Context, name, content string) (result *generated.Snippet, err error) {
	op := OperationInfo{
		Service: "Snippets", Operation: "CreateSnippet",
		ResourceType: "snippet", IsMutation: true,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.CreateSnippetJSONRequestBody{Snippet: generated.SnippetParams{Name: name, Content: content}}
		resp, rerr := s.client.genClient().CreateSnippetWithResponse(ctx, body)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON201 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the new snippet", resp.StatusCode())))
		}
		result = resp.JSON201
		return nil
	})
	return result, err
}

// Update edits a snippet. Empty fields are left alone; to clear the content, use
// UpdateWithParams.
func (s *SnippetsService) Update(ctx context.Context, snippetID int64, name, content string) error {
	return s.UpdateWithParams(ctx, snippetID, UpdateSnippetParams{Name: name, Content: content})
}

// UpdateSnippetParams is what an edit changes about a snippet. An empty field is left
// alone: "" is Go's unset marker here, so ClearContent clears.
//
// The name has no clear: HEY names a snippet "Snippet" whenever it is saved blank.
type UpdateSnippetParams struct {
	Name string
	// Content is rich-text HTML or plain text.
	Content string
	// ClearContent empties the snippet: the content goes on the wire as "", which HEY
	// stores. It wins over Content when both are set.
	ClearContent bool
}

// UpdateWithParams edits a snippet, setting the fields params sets and clearing the ones
// it flags, in one request.
func (s *SnippetsService) UpdateWithParams(ctx context.Context, snippetID int64, params UpdateSnippetParams) error {
	op := OperationInfo{
		Service: "Snippets", Operation: "UpdateSnippet",
		ResourceType: "snippet", IsMutation: true, ResourceID: snippetID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body, err := clearingBody(
			generated.UpdateSnippetJSONRequestBody{Snippet: generated.OptionalSnippetParams{Name: params.Name, Content: params.Content}},
			map[string]bool{"content": params.ClearContent},
		)
		if err != nil {
			return err
		}
		resp, err := s.client.genClient().UpdateSnippetWithBodyWithResponse(ctx, snippetID, "application/json", body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// Delete throws a snippet away.
func (s *SnippetsService) Delete(ctx context.Context, snippetID int64) error {
	op := OperationInfo{
		Service: "Snippets", Operation: "DeleteSnippet",
		ResourceType: "snippet", IsMutation: true, ResourceID: snippetID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteSnippetWithResponse(ctx, snippetID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}
