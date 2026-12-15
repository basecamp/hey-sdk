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

// Discoverer fetches OAuth 2.0 server configuration from discovery endpoints.
type Discoverer struct {
	httpClient *http.Client
	config     *hey.Config
	timeout    time.Duration
}

// DiscovererOption configures a Discoverer at construction.
type DiscovererOption func(*Discoverer)

// WithDiscovererTimeout bounds each discovery request, its answer read included, at d
// instead of DefaultTimeout, as WithExchangerTimeout does for token requests.
func WithDiscovererTimeout(d time.Duration) DiscovererOption {
	return func(dd *Discoverer) { dd.timeout = d }
}

// ConfiguredBy is the discoverer letting plain HTTP through to the base URL of cfg, for the
// issuer and the endpoints its metadata names, when cfg.AllowPlainHTTP is set. Every other
// endpoint must still be HTTPS.
func (d *Discoverer) ConfiguredBy(cfg *hey.Config) *Discoverer {
	configured := *d
	configured.config = cfg
	return &configured
}

// NewDiscoverer creates a Discoverer with the given HTTP client, or http.DefaultClient's
// settings. Either way the discoverer follows no redirect: the metadata names the endpoints
// a code, its verifier, the client secret and refresh tokens go to, and a redirect would take
// them from whatever answered it. The issuer fixes the metadata's URL, so a 3xx is an error.
// The caller's client is copied, not changed. Each request is bounded by DefaultTimeout
// unless WithDiscovererTimeout says otherwise.
func NewDiscoverer(httpClient *http.Client, opts ...DiscovererOption) *Discoverer {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	unredirected := *httpClient
	unredirected.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	d := &Discoverer{httpClient: &unredirected}
	for _, opt := range opts {
		opt(d)
	}
	return d
}

// Discover fetches the metadata the issuer at baseURL publishes (RFC 8414). The issuer must be
// HTTPS, with no query, fragment or credentials, and is refused before anything is sent. The
// metadata is used only when it names that same issuer and HTTPS endpoints for it. A
// discoverer ConfiguredBy a hey.Config that sets AllowPlainHTTP also takes plain HTTP for the
// issuer and endpoints on the config's base URL, and nowhere else.
//
// HEY publishes its metadata only at its canonical origin (https://app.hey.com), and answers
// 404 on any other host; the endpoints it names are /oauth/authorizations/new and /oauth/tokens.
func (d *Discoverer) Discover(ctx context.Context, baseURL string) (*Config, error) {
	issuer, ok := plainURL(baseURL)
	if !ok {
		// The issuer stays out of the error, which is logged, as it may carry a password.
		return nil, fmt.Errorf("OAuth issuer must be an absolute URL without a query, fragment or credentials")
	}
	if err := d.config.RequireSecureEndpoint(baseURL); err != nil {
		return nil, fmt.Errorf("OAuth issuer validation failed: %w", err)
	}
	// The well-known path goes between the host and the issuer's own path (RFC 8414 §3.1),
	// which keeps its escapes: only a literal trailing slash is dropped, not an escaped one.
	escaped := "/.well-known/oauth-authorization-server" + strings.TrimSuffix(issuer.EscapedPath(), "/")
	path, err := url.PathUnescape(escaped)
	if err != nil {
		return nil, fmt.Errorf("OAuth issuer must be an absolute URL without a query, fragment or credentials")
	}
	discoveryURL := url.URL{Scheme: issuer.Scheme, Host: issuer.Host, Path: path, RawPath: escaped}

	ctx, cancel := context.WithTimeout(ctx, boundedTimeout(d.timeout))
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", discoveryURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("creating discovery request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("discovery request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("discovery failed with status %d: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading discovery response: %w", err)
	}
	if int64(len(body)) > maxTokenResponseBytes {
		return nil, fmt.Errorf("discovery response body exceeds %d byte limit", maxTokenResponseBytes)
	}

	var config Config
	if err := json.Unmarshal(body, &config); err != nil {
		return nil, fmt.Errorf("parsing discovery response: %w", err)
	}
	if err := config.validate(baseURL, d.config); err != nil {
		return nil, err
	}

	return &config, nil
}

// plainURL parses rawURL when it is absolute, with a host, and carries no credentials, query
// or fragment, an empty one included.
func plainURL(rawURL string) (*url.URL, bool) {
	u, err := url.Parse(rawURL)
	ok := err == nil && u.Host != "" && u.User == nil && u.RawQuery == "" && !u.ForceQuery && !strings.Contains(rawURL, "#")
	return u, ok
}

// validate holds the metadata to RFC 8414 §3.3: it names the issuer it was asked for, or it
// is not used, which keeps one server from answering for another. Endpoints may sit on other
// hosts, but every one must be HTTPS, or plain HTTP on a base URL config allows it to, with
// no credentials or fragment, and the three a client needs must be there.
func (c *Config) validate(issuer string, config *hey.Config) error {
	if c.Issuer == "" || c.AuthorizationEndpoint == "" || c.TokenEndpoint == "" {
		return fmt.Errorf("incomplete discovery response: issuer, authorization_endpoint and token_endpoint are required")
	}
	endpoints := []string{c.Issuer, c.AuthorizationEndpoint, c.TokenEndpoint}
	if c.RegistrationEndpoint != "" {
		endpoints = append(endpoints, c.RegistrationEndpoint)
	}
	for _, endpoint := range endpoints {
		if parsed, err := url.Parse(endpoint); err != nil || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
			return fmt.Errorf("invalid discovery response: an endpoint is not an absolute URL without credentials or fragment")
		}
		if err := config.RequireSecureEndpoint(endpoint); err != nil {
			return fmt.Errorf("invalid discovery response: %w", err)
		}
	}
	if c.Issuer != issuer {
		return fmt.Errorf("discovery issuer %q does not match %q", c.Issuer, issuer)
	}
	return nil
}
