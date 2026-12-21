package hey

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/url"
	"strings"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// WorldService handles HEY World — the blog you write by sending an email.
//
// A post is created by emailing world@hey.com, and the subscriber list is a CSV stream; the
// lists and posts are read, edited, deleted and pinned in JSON. A person HEY doesn't let
// publish gets a forbidden error from the lists.
type WorldService struct {
	client *Client
}

// NewWorldService creates a new WorldService.
func NewWorldService(client *Client) *WorldService {
	return &WorldService{client: client}
}

// WorldAddress is the recipient that turns a message into a HEY World post.
const WorldAddress = "world@hey.com"

// Publish writes a HEY World post by sending a message to world@hey.com, and returns the
// post's token. HEY answers a publish with a redirect to the post, /world/posts/{token}, which
// is the success and is not followed. Any other redirect or 2xx, including a redirect to a draft HEY
// kept unsent or to an account page, is an API error carrying the status and request id.
func (s *WorldService) Publish(ctx context.Context, subject, content string) (token string, err error) {
	op := OperationInfo{
		Service: "World", Operation: "PublishWorldPost",
		ResourceType: "world_post", IsMutation: true,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		senderID, serr := s.client.DefaultSenderID(ctx)
		if serr != nil {
			return serr
		}

		values := url.Values{}
		values.Set("acting_sender_id", fmt.Sprintf("%d", senderID))
		values.Set("message[subject]", subject)
		values.Set("message[content]", content)
		values.Set("entry[addressed][directly]", WorldAddress)
		values.Set("entry[status]", "active")

		resp, perr := s.client.submitForm(ctx, "POST", "/messages", values, redirectsTo("/world/posts/{hex}"))
		if perr != nil {
			return perr
		}

		segments, _ := redirectSegments(resp.Location)
		token = segments[len(segments)-1]
		return nil
	})
	return token, err
}

// Update edits a published post. An empty subject or content is left as it was; to clear
// one, use UpdateWithParams. HEY World shows the change to anyone, so the edit is never
// sent twice.
func (s *WorldService) Update(ctx context.Context, token, subject, content string) error {
	return s.UpdateWithParams(ctx, token, UpdateWorldPostParams{Subject: subject, Content: content})
}

// UpdateWorldPostParams is what an edit changes about a published post. An empty field is
// left as it was: "" is Go's unset marker here, so the Clear flags clear.
type UpdateWorldPostParams struct {
	Subject string
	// Content is the post's body as editor HTML.
	Content string
	// ClearSubject clears the subject: it goes on the wire as "", which HEY stores. It wins
	// over Subject when both are set.
	ClearSubject bool
	// ClearContent clears the body: it goes on the wire as "", which HEY stores. It wins
	// over Content when both are set.
	ClearContent bool
}

// UpdateWithParams edits a published post, setting the fields params sets and clearing
// the ones it flags, in one request. HEY World shows the change to anyone, so the edit is
// never sent twice.
func (s *WorldService) UpdateWithParams(ctx context.Context, token string, params UpdateWorldPostParams) error {
	op := OperationInfo{
		Service: "World", Operation: "UpdateWorldPost",
		ResourceType: "world_post", IsMutation: true,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body, err := clearingBody(
			generated.UpdateWorldPostJSONRequestBody{WorldPost: generated.WorldPostParams{Subject: params.Subject, Content: params.Content}},
			map[string]bool{"subject": params.ClearSubject, "content": params.ClearContent},
		)
		if err != nil {
			return err
		}
		resp, err := s.client.genClient().UpdateWorldPostWithBodyWithResponse(ctx, token, "application/json", body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// Delete takes a post off HEY World.
func (s *WorldService) Delete(ctx context.Context, token string) error {
	op := OperationInfo{
		Service: "World", Operation: "DeleteWorldPost",
		ResourceType: "world_post", IsMutation: true,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteWorldPostWithResponse(ctx, token)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// WorldListPage is a page of a HEY World list: the list, its pinned posts, a page of the rest,
// and the page after it, empty on the last.
type WorldListPage struct {
	List     generated.WorldListDetail `json:"list"`
	Pinned   []generated.WorldPostRow  `json:"pinned"`
	Posts    []generated.WorldPostRow  `json:"posts"`
	NextPage string                    `json:"next_page"`
}

// Lists returns the person's HEY World lists.
func (s *WorldService) Lists(ctx context.Context) (result []generated.WorldListSummary, err error) {
	op := OperationInfo{Service: "World", Operation: "ListWorldLists", ResourceType: "world_list"}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().ListWorldListsWithResponse(ctx)
		if err != nil {
			return err
		}
		if err := CheckResponse(resp.HTTPResponse); err != nil {
			return err
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the lists", resp.StatusCode())))
		}
		result = resp.JSON200.Lists
		return nil
	})
	return result, err
}

// List returns one page of a HEY World list, named by its author's address. An empty page
// argument reads the first page.
func (s *WorldService) List(ctx context.Context, listID, page string) (result *WorldListPage, err error) {
	op := OperationInfo{Service: "World", Operation: "GetWorldList", ResourceType: "world_list"}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.GetWorldListParams{}
		if page != "" {
			params.Page = &page
		}
		resp, err := s.client.genClient().GetWorldListWithResponse(ctx, listID, params)
		if err != nil {
			return err
		}
		if err := CheckResponse(resp.HTTPResponse); err != nil {
			return err
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the list", resp.StatusCode())))
		}
		result = &WorldListPage{
			List:     resp.JSON200.List,
			Pinned:   resp.JSON200.Pinned,
			Posts:    resp.JSON200.Posts,
			NextPage: gearedPageFromLink(resp.HTTPResponse.Header.Get("Link")),
		}
		return nil
	})
	return result, err
}

// Post returns one of the person's posts, with its content as HEY World shows it.
func (s *WorldService) Post(ctx context.Context, token string) (result *generated.WorldPost, err error) {
	op := OperationInfo{Service: "World", Operation: "GetWorldPost", ResourceType: "world_post"}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().GetWorldPostWithResponse(ctx, token)
		if err != nil {
			return err
		}
		if err := CheckResponse(resp.HTTPResponse); err != nil {
			return err
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the post", resp.StatusCode())))
		}
		result = &resp.JSON200.Post
		return nil
	})
	return result, err
}

// PostForEditing returns a post's subject and content as its editor takes them.
func (s *WorldService) PostForEditing(ctx context.Context, token string) (result *generated.WorldPostEdit, err error) {
	op := OperationInfo{Service: "World", Operation: "GetWorldPostEdit", ResourceType: "world_post"}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().GetWorldPostEditWithResponse(ctx, token)
		if err != nil {
			return err
		}
		if err := CheckResponse(resp.HTTPResponse); err != nil {
			return err
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the post", resp.StatusCode())))
		}
		result = &resp.JSON200.Post
		return nil
	})
	return result, err
}

// PinPost pins a post to the top of its list on HEY World.
func (s *WorldService) PinPost(ctx context.Context, token string) error {
	op := OperationInfo{Service: "World", Operation: "CreateWorldPostPin", ResourceType: "world_post", IsMutation: true}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().CreateWorldPostPinWithResponse(ctx, token)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// UnpinPost unpins a post on HEY World.
func (s *WorldService) UnpinPost(ctx context.Context, token string) error {
	op := OperationInfo{Service: "World", Operation: "DeleteWorldPostPin", ResourceType: "world_post", IsMutation: true}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteWorldPostPinWithResponse(ctx, token)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// ExportSubscribers returns the confirmed subscribers of a HEY World list as CSV, with the
// columns email_address and subscribed_at. The list is named by its author's email address.
func (s *WorldService) ExportSubscribers(ctx context.Context, listEmailAddress string) (result []byte, err error) {
	op := OperationInfo{
		Service: "World", Operation: "ExportWorldSubscribers",
		ResourceType: "world_list", IsMutation: false,
	}

	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.GetCSV(ctx, fmt.Sprintf("/world/lists/%s/export.csv", url.PathEscape(listEmailAddress)))
		if rerr != nil {
			return rerr
		}
		result = resp.Data
		return nil
	})
	return result, err
}

// ImportSubscribers uploads a CSV of subscribers to a HEY World list. HEY answers an upload it
// accepted with a redirect to the import, /world/lists/{list}/imports/{id}, and processes the file
// in the background: a nil error means HEY accepted the import, not that it added the subscribers,
// and the processing can still fail. Any other redirect or success is not a confirmed import and
// is an API error with its status and request id: HEY sends a file it refuses back to the upload
// form, /world/lists/{list}/imports/new. An error status maps as any form request's does: a 422
// is an API error carrying that status.
func (s *WorldService) ImportSubscribers(ctx context.Context, listEmailAddress, filename string, csv []byte) error {
	op := OperationInfo{
		Service: "World", Operation: "ImportWorldSubscribers",
		ResourceType: "world_list", IsMutation: true,
	}

	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body, contentType, berr := subscriberImportBody(filename, csv)
		if berr != nil {
			return berr
		}

		path := fmt.Sprintf("/world/lists/%s/imports", url.PathEscape(listEmailAddress))
		_, err := s.client.submitMultipart(ctx, path, contentType, body, redirectsTo("/world/lists/*/imports/#"))
		return err
	})
}

// subscriberImportBody wraps the CSV in the multipart form the import endpoint expects.
func subscriberImportBody(filename string, csv []byte) ([]byte, string, error) {
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)

	if filename == "" {
		filename = "subscribers.csv"
	}
	if !strings.HasSuffix(filename, ".csv") {
		filename += ".csv"
	}

	part, err := writer.CreateFormFile("world_list_import[source]", filename)
	if err != nil {
		return nil, "", err
	}
	if _, err = part.Write(csv); err != nil {
		return nil, "", err
	}
	if err = writer.Close(); err != nil {
		return nil, "", err
	}

	return buffer.Bytes(), writer.FormDataContentType(), nil
}
