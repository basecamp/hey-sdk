package hey

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Config holds the resolved configuration for API access.
type Config struct {
	// BaseURL is the API base URL (e.g., "https://app.hey.com").
	BaseURL string `json:"base_url"`

	// OAuthClientID is the OAuth 2.0 client ID for HEY.
	OAuthClientID string `json:"oauth_client_id"`

	// CacheDir is the directory for HTTP cache storage.
	CacheDir string `json:"cache_dir"`

	// CacheEnabled controls whether HTTP caching is enabled.
	CacheEnabled bool `json:"cache_enabled"`

	// AllowPlainHTTP lets a base URL off this machine be plain HTTP, for a HEY with no
	// certificate to get, such as one reached over a private network. Credentials then go
	// to it unencrypted, and only to it: any other endpoint must still be HTTPS.
	AllowPlainHTTP bool `json:"allow_plain_http"`
}

// Validate reports a Config NewClient would refuse, as a usage error, so a caller holding a
// base URL from a flag or a file can refuse it before building the client rather than
// recover NewClient's panic. A base URL is https, or http on this machine or with
// AllowPlainHTTP; any other scheme, localhost's included, is refused. An empty base URL is
// left to NewClient, which builds a client with none.
func (c *Config) Validate() error {
	if c == nil {
		return ErrUsage("hey: a client needs a Config")
	}
	if c.BaseURL == "" {
		return nil
	}
	if u, err := url.Parse(c.BaseURL); err != nil || u.Hostname() == "" ||
		(!strings.EqualFold(u.Scheme, "https") && !strings.EqualFold(u.Scheme, "http")) {
		return ErrUsageHint("hey: base URL must be an https URL: "+describeOrigin(c.BaseURL),
			"http is taken on this machine, or anywhere with AllowPlainHTTP")
	}
	if err := c.RequireSecureEndpoint(c.BaseURL); err != nil {
		return ErrUsageHint("hey: base URL must use HTTPS: "+describeOrigin(c.BaseURL),
			"plain http is taken on this machine, or anywhere with AllowPlainHTTP")
	}
	return nil
}

// RequireSecureEndpoint is the package's RequireSecureEndpoint letting plain HTTP through to
// the base URL's own origin too, when AllowPlainHTTP is set. A nil Config allows nothing more.
func (c *Config) RequireSecureEndpoint(rawURL string) error {
	return requireSecureEndpointOr(rawURL, c.plainHTTPTo())
}

// plainHTTPTo is where credentials may go over plain HTTP besides this machine: the base
// URL when AllowPlainHTTP is set, and nowhere otherwise.
func (c *Config) plainHTTPTo() string {
	if c != nil && c.AllowPlainHTTP {
		return c.BaseURL
	}
	return ""
}

// DefaultConfig returns a Config with sensible defaults.
func DefaultConfig() *Config {
	cacheDir := os.Getenv("XDG_CACHE_HOME")
	if cacheDir == "" {
		home, _ := os.UserHomeDir()
		cacheDir = filepath.Join(home, ".cache")
	}

	return &Config{
		BaseURL:       "https://app.hey.com",
		OAuthClientID: "khMWSVDVSq78oyKA3KtxmYRv",
		CacheDir:      filepath.Join(cacheDir, "hey"),
		CacheEnabled:  false,
	}
}

// LoadConfig loads configuration from a JSON file.
func LoadConfig(path string) (*Config, error) {
	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

// LoadConfigFromEnv loads configuration from environment variables.
// Environment variables override any values already set in the config.
func (c *Config) LoadConfigFromEnv() {
	if v := os.Getenv("HEY_BASE_URL"); v != "" {
		c.BaseURL = v
	}
	if v := os.Getenv("HEY_OAUTH_CLIENT_ID"); v != "" {
		c.OAuthClientID = v
	}
	if v := os.Getenv("HEY_CACHE_DIR"); v != "" {
		c.CacheDir = v
	}
	if v := os.Getenv("HEY_CACHE_ENABLED"); v != "" {
		c.CacheEnabled = strings.ToLower(v) == "true" || v == "1"
	}
	if v := os.Getenv("HEY_ALLOW_PLAIN_HTTP"); v != "" {
		c.AllowPlainHTTP = strings.ToLower(v) == "true" || v == "1"
	}
}

// NormalizeBaseURL ensures consistent URL format (no trailing slash).
func NormalizeBaseURL(url string) string {
	return strings.TrimSuffix(url, "/")
}

// globalConfigDir returns the global config directory path.
func globalConfigDir() string {
	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" {
		home, _ := os.UserHomeDir()
		configDir = filepath.Join(home, ".config")
	}
	return filepath.Join(configDir, "hey")
}
