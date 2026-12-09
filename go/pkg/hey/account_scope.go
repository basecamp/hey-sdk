package hey

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

const filteredAccountIDParameter = "filtered_account_id"

// ForAccount returns an immutable client that presents HEY's mail data for one
// accessible linked account. It verifies the account against the authenticated
// identity before returning. The returned client shares transport,
// authentication, hooks, logging, configuration, and HTTP cache with its source
// while maintaining its own generated client, services, and account-sensitive
// caches.
//
// HEY applies account scope to mail-oriented operations. Identity-owned
// operations, including Calendar and Journal, retain their identity-wide
// semantics. Account scope is a presentation and acting-account context, not an
// authorization boundary.
func (c *Client) ForAccount(ctx context.Context, accountID int64) (*Client, error) {
	if accountID <= 0 {
		return nil, ErrUsage(fmt.Sprintf("account ID must be positive, got %d", accountID))
	}

	identityClient := &Client{clientShared: c.clientShared, httpClient: c.rootHTTPClient}
	senderChanges := c.defaultSenderChanges.Load()
	identity, err := identityClient.Identity().GetIdentity(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch identity for account validation: %w", err)
	}
	if identity == nil {
		return nil, ErrAPI(0, "could not fetch identity")
	}
	if !identityHasAccessibleAccount(identity, accountID) {
		return nil, ErrNotFound("accessible account", strconv.FormatInt(accountID, 10))
	}

	client := &Client{
		clientShared: c.clientShared,
		httpClient:   accountScopedHTTPClient(c.rootHTTPClient, c.cfg.BaseURL, accountID),
		accountID:    accountID,
		senderAt:     senderChanges,
	}
	client.seedAccountIdentity(identity)
	return client, nil
}

// AccountID returns the linked account selected for this client. The boolean is
// false for an All Accounts client.
func (c *Client) AccountID() (accountID int64, ok bool) {
	return c.accountID, c.accountID > 0
}

// AccountUserID returns the authenticated identity's user ID in the selected
// linked account.
func (c *Client) AccountUserID(ctx context.Context) (int64, error) {
	if c.accountID == 0 {
		return 0, ErrUsage("account user ID requires an account-scoped client")
	}

	c.accountUserMu.Lock()
	defer c.accountUserMu.Unlock()

	if c.accountUserDone {
		return c.accountUserID, nil
	}

	identity, err := c.Identity().GetIdentity(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to fetch identity for account user ID: %w", err)
	}
	if identity == nil {
		return 0, ErrAPI(0, "could not fetch identity")
	}
	for _, user := range identity.AllUsers {
		if user.AccountId == c.accountID {
			c.accountUserID = user.Id
			c.accountUserDone = true
			return c.accountUserID, nil
		}
	}

	return 0, ErrNotFound("user for account", strconv.FormatInt(c.accountID, 10))
}

func identityHasAccessibleAccount(identity *generated.Identity, accountID int64) bool {
	for _, account := range identity.Accounts {
		if account.Id == accountID && accountIsAccessible(account) {
			return true
		}
	}
	return false
}

func accountIsAccessible(account generated.Account) bool {
	return account.Status == "active" ||
		(account.Status == "inactive" && (account.Purpose == "work" || account.Purpose == "domains"))
}

func (c *Client) seedAccountIdentity(identity *generated.Identity) {
	for _, sender := range identity.Senders {
		if sender.AccountId == c.accountID && sender.Default {
			c.senderID = sender.Id
			c.senderDone = true
			break
		}
	}
	if !c.senderDone {
		for _, sender := range identity.Senders {
			if sender.AccountId == c.accountID {
				c.senderID = sender.Id
				c.senderDone = true
				break
			}
		}
	}
	for _, user := range identity.AllUsers {
		if user.AccountId == c.accountID {
			c.accountUserID = user.Id
			c.accountUserDone = true
			break
		}
	}
}

// prepareAPIRequest applies the client-wide properties shared by generated,
// document, and form requests.
func (c *Client) prepareAPIRequest(ctx context.Context, req *http.Request) error {
	c.applyAccountScope(req.URL)
	before := req.Header.Clone()
	// Signed through the refresh gate, so no request is signed while the credentials are
	// changing hands, the generation read with them is the one they belong to, and a
	// request whose context ends while a refresh runs is refused rather than signed.
	var signedWith string
	signedUnder, err := c.refresh.sign(ctx, func() (string, error) {
		if err := c.authStrategy.Authenticate(ctx, req); err != nil {
			return "", err
		}
		signedWith = c.bearerCredential(req)
		return signedWith, nil
	})
	if err != nil {
		return err
	}
	noteCredentialHeaders(req, before)
	noteSigning(req, signedUnder, signedWith)
	req.Header.Set("User-Agent", c.userAgent)
	return nil
}

func (c *Client) accountScopedURL(rawURL string) (string, error) {
	if c.accountID == 0 {
		return rawURL, nil
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	c.applyAccountScope(parsed)
	return parsed.String(), nil
}

func (c *Client) applyAccountScope(requestURL *url.URL) {
	applyAccountScope(c.cfg.BaseURL, c.accountID, requestURL)
}

func applyAccountScope(baseURL string, accountID int64, requestURL *url.URL) {
	if accountID == 0 || requestURL == nil || baseURL == "" || !isSameOrigin(baseURL, requestURL.String()) {
		return
	}

	query := requestURL.Query()
	query.Set(filteredAccountIDParameter, strconv.FormatInt(accountID, 10))
	requestURL.RawQuery = query.Encode()
}

func accountScopedHTTPClient(source *http.Client, baseURL string, accountID int64) *http.Client {
	client := *source
	transport := source.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	client.Transport = &accountScopedTransport{
		inner:     transport,
		baseURL:   baseURL,
		accountID: accountID,
	}
	if source.Jar != nil {
		client.Jar = &accountScopedCookieJar{inner: source.Jar}
	}
	return &client
}

type accountScopedTransport struct {
	inner     http.RoundTripper
	baseURL   string
	accountID int64
}

func (t *accountScopedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	request := req.Clone(req.Context())
	request.Header = req.Header.Clone()
	// An unsigned request carries no identity, so it has no account to present.
	if !operationMetadataOf(req).Unsigned {
		applyAccountScope(t.baseURL, t.accountID, request.URL)
	}
	removeAccountFilterCookie(request)
	return t.inner.RoundTrip(request)
}

func removeAccountFilterCookie(request *http.Request) {
	cookies := request.Cookies()
	request.Header.Del("Cookie")
	for _, cookie := range cookies {
		if cookie.Name != filteredAccountIDParameter {
			request.AddCookie(cookie)
		}
	}
}

type accountScopedCookieJar struct {
	inner http.CookieJar
}

func (j *accountScopedCookieJar) Cookies(u *url.URL) []*http.Cookie {
	return cookiesWithoutAccountFilter(j.inner.Cookies(u))
}

func (j *accountScopedCookieJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.inner.SetCookies(u, cookiesWithoutAccountFilter(cookies))
}

func cookiesWithoutAccountFilter(cookies []*http.Cookie) []*http.Cookie {
	filtered := make([]*http.Cookie, 0, len(cookies))
	for _, cookie := range cookies {
		if cookie.Name != filteredAccountIDParameter {
			filtered = append(filtered, cookie)
		}
	}
	return filtered
}
