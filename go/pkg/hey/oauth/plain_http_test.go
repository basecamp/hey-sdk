package oauth

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/basecamp/hey-sdk/go/pkg/hey"
)

// stagingIssuer is a HEY off this machine with no certificate, which every request here
// reaches: the client dials the test server whatever host it asks for.
const stagingIssuer = "http://hey2-staging.test"

// stagingClient answers for stagingIssuer, with metadata naming its own plain HTTP endpoints
// and a token for any form, and counts what it is asked.
func stagingClient(t *testing.T) (*http.Client, *int) {
	t.Helper()
	asked := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/.well-known/") {
			_ = json.NewEncoder(w).Encode(metadataOf(stagingIssuer))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"access","token_type":"Bearer","refresh_token":"refresh"}`))
	}))
	t.Cleanup(server.Close)
	address := server.Listener.Addr().String()
	dialer := net.Dialer{}
	transport := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, address)
	}}
	return &http.Client{Transport: transport}, &asked
}

func stagingConfig(allowed bool) *hey.Config {
	cfg := hey.DefaultConfig()
	cfg.BaseURL = stagingIssuer
	cfg.AllowPlainHTTP = allowed
	return cfg
}

func TestSignInGoesOverPlainHTTPOnlyToTheBaseURLThatAllowsIt(t *testing.T) {
	refresh := RefreshRequest{
		TokenEndpoint: stagingIssuer + "/token", RefreshToken: "refresh", ClientID: "client", InstallID: "install",
	}

	t.Run("refused until allowed", func(t *testing.T) {
		client, asked := stagingClient(t)
		for name, cfg := range map[string]*hey.Config{"unconfigured": nil, "not allowed": stagingConfig(false)} {
			if _, err := NewDiscoverer(client).ConfiguredBy(cfg).Discover(context.Background(), stagingIssuer); err == nil {
				t.Errorf("%s: discovery of a plain HTTP issuer succeeded", name)
			}
			if _, err := NewExchanger(client).ConfiguredBy(cfg).Refresh(context.Background(), refresh); err == nil {
				t.Errorf("%s: a refresh at a plain HTTP token endpoint succeeded", name)
			}
		}
		if *asked != 0 {
			t.Errorf("the issuer was asked %d times, want 0", *asked)
		}
	})

	t.Run("allowed", func(t *testing.T) {
		client, _ := stagingClient(t)
		cfg := stagingConfig(true)

		metadata, err := NewDiscoverer(client).ConfiguredBy(cfg).Discover(context.Background(), stagingIssuer)
		if err != nil {
			t.Fatal(err)
		}
		if metadata.TokenEndpoint != stagingIssuer+"/token" {
			t.Errorf("token endpoint %q", metadata.TokenEndpoint)
		}
		token, err := NewExchanger(client).ConfiguredBy(cfg).Refresh(context.Background(), refresh)
		if err != nil {
			t.Fatal(err)
		}
		if token.AccessToken != "access" {
			t.Errorf("got %+v", token)
		}
	})

	t.Run("elsewhere still needs HTTPS", func(t *testing.T) {
		client, asked := stagingClient(t)
		cfg := stagingConfig(true)
		elsewhere := refresh
		elsewhere.TokenEndpoint = "http://hey2-staging.test:8080/token"

		if _, err := NewExchanger(client).ConfiguredBy(cfg).Refresh(context.Background(), elsewhere); err == nil {
			t.Error("a refresh at another port of the base URL's host succeeded")
		}
		if _, err := NewDiscoverer(client).ConfiguredBy(cfg).Discover(context.Background(), "http://other.test"); err == nil {
			t.Error("discovery of another plain HTTP issuer succeeded")
		}
		if *asked != 0 {
			t.Errorf("asked %d times, want 0", *asked)
		}
	})
}
