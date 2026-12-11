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
			return ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the new snippet", resp.StatusCode()))
		}
		result = resp.JSON201
		return nil
	})
	return result, err
}

// Update edits a snippet. Empty fields are left alone.
func (s *SnippetsService) Update(ctx context.Context, snippetID int64, name, content string) error {
	op := OperationInfo{
		Service: "Snippets", Operation: "UpdateSnippet",
		ResourceType: "snippet", IsMutation: true, ResourceID: snippetID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateSnippetJSONRequestBody{Snippet: generated.OptionalSnippetParams{Name: name, Content: content}}
		resp, err := s.client.genClient().UpdateSnippetWithResponse(ctx, snippetID, body)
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
