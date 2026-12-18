package hey

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// clearCase is one update and the exact body it must put on the wire.
type clearCase struct {
	name   string
	method string
	path   string
	status int
	resp   string
	call   func(context.Context, *Client) error
	want   string
}

func runClearCases(t *testing.T, cases []clearCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var body string
			client := newRequestTestClient(t, tc.method, tc.path, func(t *testing.T, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				body = string(raw)
				if ct := r.Header.Get("Content-Type"); ct != "application/json" {
					t.Errorf("Content-Type = %q, want application/json", ct)
				}
			}, tc.status, tc.resp)
			if err := tc.call(context.Background(), client); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if body != tc.want {
				t.Errorf("body = %s\nwant   %s", body, tc.want)
			}
		})
	}
}

func TestUpdateClearFlagsSendEmptyString(t *testing.T) {
	recording := `{"id":1,"type":"TimeTrack"}`
	runClearCases(t, []clearCase{
		{
			name: "collection summary", method: "PATCH", path: "/collections/%s.json", status: 204,
			call: func(ctx context.Context, c *Client) error {
				return c.Collections().Update(ctx, 3, UpdateCollectionParams{Name: "Kitchen", ClearSummary: true})
			},
			want: `{"collection":{"name":"Kitchen","summary":""}}`,
		},
		{
			name: "world post subject", method: "PATCH", path: "/world/posts/%s.json", status: 200, resp: `{}`,
			call: func(ctx context.Context, c *Client) error {
				return c.World().UpdateWithParams(ctx, "a1b2c3d4", UpdateWorldPostParams{Content: "Body", ClearSubject: true})
			},
			want: `{"world_post":{"content":"Body","subject":""}}`,
		},
		{
			name: "world post content", method: "PATCH", path: "/world/posts/%s.json", status: 200, resp: `{}`,
			call: func(ctx context.Context, c *Client) error {
				return c.World().UpdateWithParams(ctx, "a1b2c3d4", UpdateWorldPostParams{Subject: "Less", ClearContent: true})
			},
			want: `{"world_post":{"content":"","subject":"Less"}}`,
		},
		{
			name: "world post both", method: "PATCH", path: "/world/posts/%s.json", status: 200, resp: `{}`,
			call: func(ctx context.Context, c *Client) error {
				return c.World().UpdateWithParams(ctx, "a1b2c3d4", UpdateWorldPostParams{ClearSubject: true, ClearContent: true})
			},
			want: `{"world_post":{"content":"","subject":""}}`,
		},
		{
			name: "sticky body", method: "PATCH", path: "/stickies/%s.json", status: 200, resp: `{"id":1}`,
			call: func(ctx context.Context, c *Client) error {
				_, err := c.Stickies().UpdateWithParams(ctx, 1, UpdateStickyParams{Size: "large", ClearBody: true})
				return err
			},
			want: `{"sticky":{"body":"","size":"large"}}`,
		},
		{
			name: "snippet content", method: "PATCH", path: "/snippets/%s.json", status: 204,
			call: func(ctx context.Context, c *Client) error {
				return c.Snippets().UpdateWithParams(ctx, 44, UpdateSnippetParams{Name: "Scheduling", ClearContent: true})
			},
			want: `{"snippet":{"content":"","name":"Scheduling"}}`,
		},
		{
			name: "time track notes", method: "PUT", path: "/calendar/time_tracks/%s.json", status: 200, resp: recording,
			call: func(ctx context.Context, c *Client) error {
				_, err := c.TimeTracks().UpdateWithParams(ctx, 1, UpdateTimeTrackParams{
					Changes: generated.UpdateTimeTrackPayload{CategoryTitle: "Writing"}, ClearNotes: true,
				})
				return err
			},
			want: `{"calendar_time_track":{"category_title":"Writing","notes":""}}`,
		},
		{
			name: "device name", method: "PATCH", path: "/devices/%s.json", status: 204,
			call: func(ctx context.Context, c *Client) error {
				return c.Devices().UpdateWithParams(ctx, "abc123", UpdateDeviceParams{
					Changes: generated.UpdateDevicePayload{Token: "def456"}, ClearName: true,
				})
			},
			want: `{"device":{"name":"","token":"def456"}}`,
		},
	})
}

// A clear flag wins over a value set beside it: the field is cleared, not set.
func TestUpdateClearFlagsWinOverValues(t *testing.T) {
	runClearCases(t, []clearCase{
		{
			name: "collection summary", method: "PATCH", path: "/collections/%s.json", status: 204,
			call: func(ctx context.Context, c *Client) error {
				return c.Collections().Update(ctx, 3, UpdateCollectionParams{Summary: "Quotes", ClearSummary: true})
			},
			want: `{"collection":{"summary":""}}`,
		},
		{
			name: "world post", method: "PATCH", path: "/world/posts/%s.json", status: 200, resp: `{}`,
			call: func(ctx context.Context, c *Client) error {
				return c.World().UpdateWithParams(ctx, "a1b2c3d4", UpdateWorldPostParams{
					Subject: "Less", Content: "Body", ClearSubject: true, ClearContent: true,
				})
			},
			want: `{"world_post":{"content":"","subject":""}}`,
		},
		{
			name: "sticky body", method: "PATCH", path: "/stickies/%s.json", status: 200, resp: `{"id":1}`,
			call: func(ctx context.Context, c *Client) error {
				_, err := c.Stickies().UpdateWithParams(ctx, 1, UpdateStickyParams{Body: "Call", ClearBody: true})
				return err
			},
			want: `{"sticky":{"body":""}}`,
		},
		{
			name: "snippet content", method: "PATCH", path: "/snippets/%s.json", status: 204,
			call: func(ctx context.Context, c *Client) error {
				return c.Snippets().UpdateWithParams(ctx, 44, UpdateSnippetParams{Content: "Tuesday?", ClearContent: true})
			},
			want: `{"snippet":{"content":""}}`,
		},
		{
			name: "time track notes", method: "PUT", path: "/calendar/time_tracks/%s.json", status: 200, resp: `{"id":1,"type":"TimeTrack"}`,
			call: func(ctx context.Context, c *Client) error {
				_, err := c.TimeTracks().UpdateWithParams(ctx, 1, UpdateTimeTrackParams{
					Changes: generated.UpdateTimeTrackPayload{Notes: "Drafting"}, ClearNotes: true,
				})
				return err
			},
			want: `{"calendar_time_track":{"notes":""}}`,
		},
		{
			name: "device name", method: "PATCH", path: "/devices/%s.json", status: 204,
			call: func(ctx context.Context, c *Client) error {
				return c.Devices().UpdateWithParams(ctx, "abc123", UpdateDeviceParams{
					Changes: generated.UpdateDevicePayload{Name: "Phone"}, ClearName: true,
				})
			},
			want: `{"device":{"name":""}}`,
		},
	})
}

// With no flag set, an empty field stays off the wire, and the positional Update methods
// send what they always did.
func TestUpdateWithoutClearFlagsLeavesEmptyFieldsOut(t *testing.T) {
	runClearCases(t, []clearCase{
		{
			name: "collection", method: "PATCH", path: "/collections/%s.json", status: 204,
			call: func(ctx context.Context, c *Client) error {
				return c.Collections().Update(ctx, 3, UpdateCollectionParams{Name: "Kitchen"})
			},
			want: `{"collection":{"name":"Kitchen"}}`,
		},
		{
			name: "world post", method: "PATCH", path: "/world/posts/%s.json", status: 200, resp: `{}`,
			call: func(ctx context.Context, c *Client) error {
				return c.World().Update(ctx, "a1b2c3d4", "Less", "")
			},
			want: `{"world_post":{"subject":"Less"}}`,
		},
		{
			name: "world post params", method: "PATCH", path: "/world/posts/%s.json", status: 200, resp: `{}`,
			call: func(ctx context.Context, c *Client) error {
				return c.World().UpdateWithParams(ctx, "a1b2c3d4", UpdateWorldPostParams{})
			},
			want: `{"world_post":{}}`,
		},
		{
			name: "sticky", method: "PATCH", path: "/stickies/%s.json", status: 200, resp: `{"id":1}`,
			call: func(ctx context.Context, c *Client) error {
				_, err := c.Stickies().Update(ctx, 1, "", "small")
				return err
			},
			want: `{"sticky":{"size":"small"}}`,
		},
		{
			name: "snippet", method: "PATCH", path: "/snippets/%s.json", status: 204,
			call: func(ctx context.Context, c *Client) error {
				return c.Snippets().UpdateWithParams(ctx, 44, UpdateSnippetParams{Name: "Scheduling"})
			},
			want: `{"snippet":{"name":"Scheduling"}}`,
		},
		{
			name: "time track", method: "PUT", path: "/calendar/time_tracks/%s.json", status: 200, resp: `{"id":1,"type":"TimeTrack"}`,
			call: func(ctx context.Context, c *Client) error {
				_, err := c.TimeTracks().Update(ctx, 1, generated.UpdateTimeTrackJSONRequestBody{
					CalendarTimeTrack: generated.UpdateTimeTrackPayload{CategoryTitle: "Writing"},
				})
				return err
			},
			want: `{"calendar_time_track":{"category_title":"Writing"}}`,
		},
		{
			name: "device", method: "PATCH", path: "/devices/%s.json", status: 204,
			call: func(ctx context.Context, c *Client) error {
				return c.Devices().Update(ctx, "abc123", generated.UpdateDevicePayload{Token: "def456"})
			},
			want: `{"device":{"token":"def456"}}`,
		},
	})
}

// Each clear flag writes a key the generated request schema has, so a rename in the spec
// fails here rather than sending a key HEY ignores. The keys are the ones the wrappers pass
// to clearingBody.
func TestUpdateClearKeysMatchGeneratedSchema(t *testing.T) {
	for _, tc := range []struct {
		payload any
		keys    []string
	}{
		{generated.CollectionPayload{}, []string{"summary"}},
		{generated.WorldPostParams{}, []string{"subject", "content"}},
		{generated.StickyPayload{}, []string{"body"}},
		{generated.OptionalSnippetParams{}, []string{"content"}},
		{generated.UpdateTimeTrackPayload{}, []string{"notes"}},
		{generated.UpdateDevicePayload{}, []string{"name"}},
	} {
		typ := reflect.TypeOf(tc.payload)
		tags := map[string]reflect.Kind{}
		for i := range typ.NumField() {
			field := typ.Field(i)
			tags[strings.Split(field.Tag.Get("json"), ",")[0]] = field.Type.Kind()
		}
		for _, key := range tc.keys {
			kind, ok := tags[key]
			if !ok {
				t.Errorf("%s has no %q member", typ.Name(), key)
			} else if kind != reflect.String {
				t.Errorf("%s.%s is a %s; the clear flag exists because a plain string can't send \"\"", typ.Name(), key, kind)
			}
		}
	}
}

func TestClearingBodyRefusesAnUnwrappedBody(t *testing.T) {
	if _, err := clearingBody(generated.StickyPayload{Body: "x", Size: "small"}, nil); err == nil {
		t.Fatal("expected an error for a body with more than one top-level key")
	}
}
