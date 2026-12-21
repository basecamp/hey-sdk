package hey

import (
	"context"
	"fmt"
	"strconv"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// CollectionsService handles collections — shared threads gathered under one name.
type CollectionsService struct {
	client *Client
}

// NewCollectionsService creates a new CollectionsService.
func NewCollectionsService(client *Client) *CollectionsService {
	return &CollectionsService{client: client}
}

// CreateCollectionParams contains the parameters for creating a collection.
type CreateCollectionParams struct {
	// Name is what the collection is called.
	Name string
	// Summary is the optional blurb shown under the name.
	Summary string
	// AccountID picks which account owns it. Zero leaves the server to pick your first.
	AccountID int64
}

// UpdateCollectionParams contains the parameters for editing a collection.
// Empty fields are left alone: "" is Go's unset marker here, so ClearSummary clears.
type UpdateCollectionParams struct {
	Name    string
	Summary string
	// ClearSummary clears the summary: it goes on the wire as "", which HEY stores. It wins
	// over Summary when both are set.
	ClearSummary bool
}

// CollectionPage contains one page of a collection and its pagination state.
type CollectionPage struct {
	Collection *generated.CollectionWithPostings `json:"collection"`
	NextPage   string                            `json:"next_page"`
	TotalCount int                               `json:"total_count"`
}

// List returns your collections.
func (s *CollectionsService) List(ctx context.Context) (result *generated.ListCollectionsResponseContent, err error) {
	op := OperationInfo{
		Service: "Collections", Operation: "ListCollections",
		ResourceType: "collection", IsMutation: false,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().ListCollectionsWithResponse(ctx)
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

// Get returns a collection and the active, accessible threads in its requested page.
func (s *CollectionsService) Get(ctx context.Context, collectionID int64, params *generated.GetCollectionParams) (*generated.CollectionWithPostings, error) {
	page, err := s.GetPage(ctx, collectionID, params)
	if err != nil || page == nil {
		return nil, err
	}
	return page.Collection, nil
}

// GetPage returns a collection page with its next cursor and total posting count.
func (s *CollectionsService) GetPage(ctx context.Context, collectionID int64, params *generated.GetCollectionParams) (result *CollectionPage, err error) {
	op := OperationInfo{
		Service: "Collections", Operation: "GetCollection",
		ResourceType: "collection", IsMutation: false, ResourceID: collectionID,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetCollectionWithResponse(ctx, collectionID, params)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = &CollectionPage{Collection: resp.JSON200}
		if resp.HTTPResponse != nil {
			result.TotalCount, _ = strconv.Atoi(resp.HTTPResponse.Header.Get("X-Total-Count"))
			result.NextPage = gearedPageFromLink(resp.HTTPResponse.Header.Get("Link"))
		}
		return nil
	})
	return result, err
}

// Update renames a collection or changes its summary. ClearSummary clears the summary.
func (s *CollectionsService) Update(ctx context.Context, collectionID int64, params UpdateCollectionParams) error {
	op := OperationInfo{
		Service: "Collections", Operation: "UpdateCollection",
		ResourceType: "collection", IsMutation: true, ResourceID: collectionID,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		// Empty strings are omitted by the payload's omitempty tags, so unset
		// fields are left alone server-side; a clear flag sends its member as "".
		body, err := clearingBody(generated.UpdateCollectionRequestContent{
			Collection: generated.CollectionPayload{Name: params.Name, Summary: params.Summary},
		}, map[string]bool{"summary": params.ClearSummary})
		if err != nil {
			return err
		}
		resp, err := s.client.genClient().UpdateCollectionWithBodyWithResponse(ctx, collectionID, "application/json", body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// Create makes a new collection and returns it. Without an AccountID, HEY uses your first
// account.
func (s *CollectionsService) Create(ctx context.Context, params CreateCollectionParams) (result *generated.Collection, err error) {
	op := OperationInfo{
		Service: "Collections", Operation: "CreateCollection",
		ResourceType: "collection", IsMutation: true,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.CreateCollectionJSONRequestBody{
			AccountId:  params.AccountID,
			Collection: generated.CollectionParams{Name: params.Name, Summary: params.Summary},
		}
		resp, rerr := s.client.genClient().CreateCollectionWithResponse(ctx, body)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON201 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the new collection", resp.StatusCode())))
		}
		result = resp.JSON201
		return nil
	})
	return result, err
}

// Delete removes a collection. The threads in it are left alone.
func (s *CollectionsService) Delete(ctx context.Context, collectionID int64) error {
	op := OperationInfo{
		Service: "Collections", Operation: "DeleteCollection",
		ResourceType: "collection", IsMutation: true, ResourceID: collectionID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteCollectionWithResponse(ctx, collectionID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// AddTopic files a topic into a collection.
func (s *CollectionsService) AddTopic(ctx context.Context, topicID int64, collectionID int64) error {
	op := OperationInfo{
		Service: "Collections", Operation: "CreateTopicCollecting",
		ResourceType: "collecting", IsMutation: true, ResourceID: topicID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.CreateTopicCollectingParams{CollectionId: collectionID}
		resp, err := s.client.genClient().CreateTopicCollectingWithResponse(ctx, topicID, params)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// RemoveTopic takes a topic back out of a collection. A shadowed topic is left alone.
func (s *CollectionsService) RemoveTopic(ctx context.Context, topicID int64, collectionID int64) error {
	op := OperationInfo{
		Service: "Collections", Operation: "DeleteTopicCollecting",
		ResourceType: "collecting", IsMutation: true, ResourceID: topicID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.DeleteTopicCollectingParams{CollectionId: collectionID}
		resp, err := s.client.genClient().DeleteTopicCollectingWithResponse(ctx, topicID, params)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}
