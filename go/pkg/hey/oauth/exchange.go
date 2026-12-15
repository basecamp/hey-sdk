package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/hey"
)

// Exchanger handles OAuth 2.0 token exchange and refresh operations. Each token request,
// its answer read included, is bounded by WithExchangerTimeout's deadline (DefaultTimeout,
// 30 seconds, unless set).
type Exchanger struct {
	httpClient *http.Client
	config     *hey.Config
	timeout    time.Duration
}

// DefaultTimeout bounds each token-endpoint and discovery request, its answer read
// included, when no timeout is set.
const DefaultTimeout = 30 * time.Second

// MaxTimeout is the longest timeout WithExchangerTimeout and WithDiscovererTimeout take; a
// longer one, or one that is not positive, is DefaultTimeout.
const MaxTimeout = time.Hour

// ExchangerOption configures an Exchanger at construction.
type ExchangerOption func(*Exchanger)

// WithExchangerTimeout bounds each token request at d instead of DefaultTimeout. A value
// that is not positive, or is past MaxTimeout, is DefaultTimeout. The bound is a deadline
// on the request's context, not a change to the client, so it holds on a client the caller
// supplied too; a caller's context with a sooner deadline, or a client Timeout shorter
// than it, still wins.
func WithExchangerTimeout(d time.Duration) ExchangerOption {
	return func(e *Exchanger) { e.timeout = d }
}

// boundedTimeout is d, or DefaultTimeout when d is not positive or is past MaxTimeout.
func boundedTimeout(d time.Duration) time.Duration {
	if d <= 0 || d > MaxTimeout {
		return DefaultTimeout
	}
	return d
}

// ConfiguredBy is the exchanger letting plain HTTP through to the base URL of cfg, when
// cfg.AllowPlainHTTP is set. Every other token endpoint must still be HTTPS.
func (e *Exchanger) ConfiguredBy(cfg *hey.Config) *Exchanger {
	configured := *e
	configured.config = cfg
	return &configured
}

// NewExchanger creates an Exchanger with the given HTTP client, or http.DefaultClient's
// settings. Either way the exchanger follows no redirect: its form carries the authorization
// code with its verifier, or the refresh token, and the client secret, which a 307 or 308 keeps,
// and a token endpoint never redirects, so a 3xx is an error. The caller's client is copied, not
// changed. Each request is bounded by DefaultTimeout unless WithExchangerTimeout says
// otherwise.
func NewExchanger(httpClient *http.Client, opts ...ExchangerOption) *Exchanger {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	unredirected := *httpClient
	unredirected.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	e := &Exchanger{httpClient: &unredirected}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

// Exchange exchanges an authorization code for access and refresh tokens.
func (e *Exchanger) Exchange(ctx context.Context, req ExchangeRequest) (*Token, error) {
	if req.TokenEndpoint == "" {
		return nil, fmt.Errorf("token endpoint is required")
	}
	if req.Code == "" {
		return nil, fmt.Errorf("authorization code is required")
	}
	if req.RedirectURI == "" {
		return nil, fmt.Errorf("redirect URI is required")
	}
	if req.ClientID == "" {
		return nil, fmt.Errorf("client ID is required")
	}
	if req.InstallID == "" {
		return nil, fmt.Errorf("install ID is required")
	}

	data := url.Values{}
	data.Set("grant_type", "authorization_code")
	data.Set("code", req.Code)
	data.Set("redirect_uri", req.RedirectURI)
	data.Set("client_id", req.ClientID)
	if req.ClientSecret != "" {
		data.Set("client_secret", req.ClientSecret)
	}
	if req.CodeVerifier != "" {
		data.Set("code_verifier", req.CodeVerifier)
	}
	data.Set("install_id", req.InstallID)

	return e.doTokenRequest(ctx, req.TokenEndpoint, data)
}

// Refresh exchanges a refresh token for a new access token.
func (e *Exchanger) Refresh(ctx context.Context, req RefreshRequest) (*Token, error) {
	if req.TokenEndpoint == "" {
		return nil, fmt.Errorf("token endpoint is required")
	}
	if req.RefreshToken == "" {
		return nil, fmt.Errorf("refresh token is required")
	}
	if req.InstallID == "" {
		return nil, fmt.Errorf("install ID is required")
	}

	data := url.Values{}
	data.Set("grant_type", "refresh_token")
	data.Set("refresh_token", req.RefreshToken)
	if req.ClientID != "" {
		data.Set("client_id", req.ClientID)
	}
	if req.ClientSecret != "" {
		data.Set("client_secret", req.ClientSecret)
	}
	data.Set("install_id", req.InstallID)

	return e.doTokenRequest(ctx, req.TokenEndpoint, data)
}

const maxTokenResponseBytes int64 = 1 * 1024 * 1024
const maxErrorMessageLen = 500

func (e *Exchanger) doTokenRequest(ctx context.Context, tokenEndpoint string, data url.Values) (*Token, error) {
	if err := e.config.RequireSecureEndpoint(tokenEndpoint); err != nil {
		return nil, fmt.Errorf("token endpoint validation failed for %q: %w", tokenEndpoint, err)
	}

	ctx, cancel := context.WithTimeout(ctx, boundedTimeout(e.timeout))
	defer cancel()
	httpReq, err := http.NewRequestWithContext(ctx, "POST", tokenEndpoint, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("creating token request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := e.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("token request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	lr := io.LimitReader(resp.Body, maxTokenResponseBytes+1)
	body, err := io.ReadAll(lr)
	if err != nil {
		return nil, fmt.Errorf("reading token response: %w", err)
	}
	if int64(len(body)) > maxTokenResponseBytes {
		return nil, fmt.Errorf("token response body exceeds %d byte limit", maxTokenResponseBytes)
	}

	if resp.StatusCode != http.StatusOK {
		var errResp struct {
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
		}
		if json.Unmarshal(body, &errResp) == nil && errResp.Error != "" {
			desc := errResp.ErrorDescription
			if len(desc) > maxErrorMessageLen {
				desc = desc[:maxErrorMessageLen-3] + "..."
			}
			if desc != "" {
				return nil, fmt.Errorf("token error: %s - %s", errResp.Error, desc)
			}
			return nil, fmt.Errorf("token error: %s", errResp.Error)
		}
		bodyStr := string(body)
		if len(bodyStr) > maxErrorMessageLen {
			bodyStr = bodyStr[:maxErrorMessageLen-3] + "..."
		}
		return nil, fmt.Errorf("token request failed with status %d: %s", resp.StatusCode, bodyStr)
	}

	var token Token
	if err := json.Unmarshal(body, &token); err != nil {
		return nil, fmt.Errorf("parsing token response: %w", err)
	}

	if token.ExpiresIn > 0 {
		token.ExpiresAt = time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
	}

	return &token, nil
}
