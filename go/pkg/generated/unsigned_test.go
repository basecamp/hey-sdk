package generated

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
)

var (
	tokenGrant = CreateTokenRequestContent{
		GrantType: "refresh_token", ClientId: "client-1", InstallId: "install-1", RefreshToken: "refresh-1",
	}
	tokenRevocation = RevokeTokenRequestContent{ClientId: "client-1", Token: "token-1"}
)

// The model marks HEY's token endpoint, and nothing else, unsigned, and the metadata carries
// what it marks: an ordinary operation read as unsigned would go out without the caller's
// credentials. The token endpoint follows no redirect, nor do the two entry writes whose
// redirect says what they did or did not do.
func TestOnlyTheTokenOperationsAreUnsignedOrFollowNoRedirect(t *testing.T) {
	var unsigned, noRedirect []string
	for operation, meta := range operationMetadata {
		if meta.Unsigned {
			unsigned = append(unsigned, operation)
		}
		if meta.NoRedirect {
			noRedirect = append(noRedirect, operation)
		}
	}
	slices.Sort(unsigned)
	slices.Sort(noRedirect)
	wantUnsigned := []string{"CreateToken", "RevokeToken"}
	wantNoRedirect := []string{
		"ClearWorkflowStage",
		"CreateClip",
		"CreateCollection",
		"CreateIcalFileUpload",
		"CreateMessage",
		"CreateReply",
		"CreateSnippet",
		"CreateSudoSession",
		"CreateToken",
		"CreateTopicCollecting",
		"CreateWorkflow",
		"CreateWorkflowStage",
		"CreateWorkflowStaging",
		"CreateWorldPostPin",
		"DeleteClip",
		"DeleteCollection",
		"DeleteMessage",
		"DeleteSnippet",
		"DeleteSpamTopic",
		"DeleteTopicCollecting",
		"DeleteWorkflow",
		"DeleteWorkflowStage",
		"DeleteWorkflowStaging",
		"DeleteWorldPost",
		"DeleteWorldPostPin",
		"GetAccountExportDownload",
		"MarkEntrySpam",
		"MergeContacts",
		"MoveWorkflowStage",
		"MoveWorkflowStaging",
		"RenameTopic",
		"ReplyToCalendarEvent",
		"ReplyToEntryIcalEvent",
		"RepositionWorkflowStaging",
		"RestoreEntry",
		"RevokeToken",
		"SyncEntryIcalEvent",
		"UpdateMessage",
		"UpdateSnippet",
		"UpdateWorkflow",
		"UpdateWorkflowStage",
		"UpdateWorldPost",
	}
	if !slices.Equal(unsigned, wantUnsigned) || !slices.Equal(noRedirect, wantNoRedirect) {
		t.Errorf("unsigned %v, no-redirect %v; want %v and %v", unsigned, noRedirect, wantUnsigned, wantNoRedirect)
	}
}

// An unsigned operation's 401 judges what its body carries, not the client's credentials,
// so the AuthRefresher is never asked about it and the 401 is the answer, sent once. Any
// other operation still asks and is sent again.
func TestUnsignedOperationsNeverAskTheAuthRefresher(t *testing.T) {
	for name, send := range map[string]func(*ClientWithResponses) (int, error){
		"CreateToken": func(c *ClientWithResponses) (int, error) {
			resp, err := c.CreateTokenWithResponse(context.Background(), tokenGrant)
			if err != nil {
				return 0, err
			}
			return resp.StatusCode(), nil
		},
		"RevokeToken": func(c *ClientWithResponses) (int, error) {
			resp, err := c.RevokeTokenWithResponse(context.Background(), tokenRevocation)
			if err != nil {
				return 0, err
			}
			return resp.StatusCode(), nil
		},
		"GetIdentity": func(c *ClientWithResponses) (int, error) {
			resp, err := c.GetIdentityWithResponse(context.Background())
			if err != nil {
				return 0, err
			}
			return resp.StatusCode(), nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if requests.Add(1) == 1 {
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
					return
				}
				_, _ = io.WriteString(w, `{"access_token":"a","token_type":"bearer","id":1}`)
			}))
			t.Cleanup(server.Close)
			var asked atomic.Int32
			client, err := NewClientWithResponses(server.URL, WithAuthRefresher(func(context.Context) bool {
				asked.Add(1)
				return true
			}))
			if err != nil {
				t.Fatal(err)
			}

			status, err := send(client)
			if err != nil {
				t.Fatal(err)
			}
			unsigned := operationMetadata[name].Unsigned
			if unsigned && (status != 401 || requests.Load() != 1 || asked.Load() != 0) {
				t.Errorf("%s answered %d after %d sends, refresher asked %d times; want the 401, one send, never asked",
					name, status, requests.Load(), asked.Load())
			}
			if !unsigned && (status != 200 || requests.Load() != 2 || asked.Load() != 1) {
				t.Errorf("%s answered %d after %d sends, refresher asked %d times; want 200 after a refreshed resend",
					name, status, requests.Load(), asked.Load())
			}
		})
	}
}

// watchedBody is a 3xx's body that records whether it was read and closed.
type watchedBody struct {
	reads  int
	closed bool
}

func (b *watchedBody) Read([]byte) (int, error) {
	b.reads++
	return 0, io.EOF
}

func (b *watchedBody) Close() error {
	b.closed = true
	return nil
}

// redirectingDoer answers every request with a 307 whose body it watches, as a Doer that
// follows no redirect hands one back.
type redirectingDoer struct{ body *watchedBody }

func (d redirectingDoer) Do(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusTemporaryRedirect,
		Status:     "307 Temporary Redirect",
		Header:     http.Header{"Location": {"https://elsewhere.example/oauth/tokens.json"}},
		Body:       d.body,
		Request:    req,
	}, nil
}

// A no-redirect operation's 3xx is its answer, and the body that came with it is not
// read: it is closed and the response handed back with its status.
func TestNoRedirectOperationsLeaveA3xxBodyUnread(t *testing.T) {
	for name, send := range map[string]func(*ClientWithResponses) (*http.Response, error){
		"CreateToken": func(c *ClientWithResponses) (*http.Response, error) {
			resp, err := c.CreateTokenWithResponse(context.Background(), tokenGrant)
			if err != nil {
				return nil, err
			}
			return resp.HTTPResponse, nil
		},
		"RevokeToken": func(c *ClientWithResponses) (*http.Response, error) {
			resp, err := c.RevokeTokenWithResponse(context.Background(), tokenRevocation)
			if err != nil {
				return nil, err
			}
			return resp.HTTPResponse, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			body := &watchedBody{}
			client, err := NewClientWithResponses("https://app.hey.com", WithHTTPClient(redirectingDoer{body}))
			if err != nil {
				t.Fatal(err)
			}
			resp, err := send(client)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != http.StatusTemporaryRedirect {
				t.Errorf("status = %d, want 307", resp.StatusCode)
			}
			if body.reads != 0 || !body.closed {
				t.Errorf("the 3xx's body was read %d times, closed %v; want unread and closed", body.reads, body.closed)
			}
			if rest, _ := io.ReadAll(resp.Body); len(rest) != 0 {
				t.Errorf("the response handed back a body %q, want none", rest)
			}
		})
	}
}

// The generated client handed a plain *http.Client, the default included, follows no
// redirect for a no-redirect operation either: the 3xx is the answer and nothing goes to the
// Location. Any other operation still follows its redirects as the client's policy says.
func TestBareClientFollowsNoRedirectForNoRedirectOperations(t *testing.T) {
	for _, supplied := range []bool{false, true} {
		for name, send := range map[string]func(*ClientWithResponses) (int, error){
			"CreateToken": func(c *ClientWithResponses) (int, error) {
				resp, err := c.CreateTokenWithResponse(context.Background(), tokenGrant)
				if err != nil {
					return 0, err
				}
				return resp.StatusCode(), nil
			},
			"RevokeToken": func(c *ClientWithResponses) (int, error) {
				resp, err := c.RevokeTokenWithResponse(context.Background(), tokenRevocation)
				if err != nil {
					return 0, err
				}
				return resp.StatusCode(), nil
			},
			"GetIdentity": func(c *ClientWithResponses) (int, error) {
				resp, err := c.GetIdentityWithResponse(context.Background())
				if err != nil {
					return 0, err
				}
				return resp.StatusCode(), nil
			},
		} {
			t.Run(fmt.Sprintf("%s/supplied=%v", name, supplied), func(t *testing.T) {
				var redirected, elsewhere atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					if r.URL.Path == "/elsewhere" {
						elsewhere.Add(1)
						_, _ = io.WriteString(w, `{"access_token":"a","token_type":"bearer","id":1}`)
						return
					}
					redirected.Add(1)
					w.Header().Set("Location", "/elsewhere")
					w.WriteHeader(http.StatusTemporaryRedirect)
				}))
				t.Cleanup(server.Close)
				var opts []ClientOption
				if supplied {
					opts = append(opts, WithHTTPClient(&http.Client{}))
				}
				client, err := NewClientWithResponses(server.URL, opts...)
				if err != nil {
					t.Fatal(err)
				}

				status, err := send(client)
				if err != nil {
					t.Fatal(err)
				}
				if operationMetadata[name].NoRedirect {
					if status != http.StatusTemporaryRedirect || redirected.Load() != 1 || elsewhere.Load() != 0 {
						t.Errorf("%s answered %d; Location sent %d requests; want the 307 and none", name, status, elsewhere.Load())
					}
				} else if status != http.StatusOK || elsewhere.Load() != 1 {
					t.Errorf("%s answered %d; Location sent %d requests; want the redirect followed", name, status, elsewhere.Load())
				}
			})
		}
	}
}
