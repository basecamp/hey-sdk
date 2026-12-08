package hey

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// URL resolution (docs/url-resolution.md).
//
// ResolveURL answers one question about a HEY URL from outside the program (a
// tapped link, a notification's target, an app_url): which modeled read does it
// address? It is offline and never guesses. The paths it knows come from the
// generated route table (resource_routes_gen.go, emitted from the spec's
// @heyResourceRoute traits); this file is only the matching algorithm. It sends
// nothing, reads nothing and calls no hook.

// ResourceKind names a resource the resolver can address, one per read
// operation. The constants are generated (ResourceKindTopic, ...).
type ResourceKind string

// ResolveOutcome says what a URL turned out to be.
type ResolveOutcome string

const (
	// ResolvedResource: the URL addresses a modeled read; Resource names it.
	ResolvedResource ResolveOutcome = "resource"
	// ResolvedUnrecognized: this client's HEY, but no modeled read.
	ResolvedUnrecognized ResolveOutcome = "unrecognized"
	// ResolvedForeign: not one of this client's HEY origins.
	ResolvedForeign ResolveOutcome = "foreign"
	// ResolvedInvalid: not a URL the resolver will read.
	ResolvedInvalid ResolveOutcome = "invalid"
)

// ResolvedURL is the result of ResolveURL. Every outcome is a value; only a
// malformed WithOrigins argument is an error.
type ResolvedURL struct {
	Outcome ResolveOutcome `json:"outcome"`
	// Resource is set for ResolvedResource only.
	Resource *ResourceRef `json:"resource,omitempty"`
}

// ResourceRef names a modeled read and the ids it takes. It is the address the
// URL spells, not a promise that the record exists: the read finds out.
type ResourceRef struct {
	Kind ResourceKind `json:"kind"`
	// Operation is the generated operation id, e.g. "GetTopic".
	Operation string `json:"operation"`
	// Params are the operation's path labels, in the operation's order, named
	// as the operation names them.
	Params []ResourceParam `json:"params"`
	// Anchor is the entry the page was opened scrolled to ("#__entry_<id>"):
	// an unverified focus id of unknown kind. Nil when the URL has none.
	Anchor *int64 `json:"anchor,omitempty"`
}

// ResourceParam is one label of a ResourceRef: an integer id, or for a
// calendar read's day, week or year a date written YYYY-MM-DD.
type ResourceParam struct {
	Name string `json:"name"`
	ID   int64  `json:"id,omitempty"`
	Date string `json:"date,omitempty"`
}

// ID returns the integer label name, and whether the reference has it.
func (r *ResourceRef) ID(name string) (int64, bool) {
	for _, p := range r.Params {
		if p.Name == name && p.Date == "" {
			return p.ID, true
		}
	}
	return 0, false
}

// Date returns the date label name (YYYY-MM-DD), and whether the reference
// has it.
func (r *ResourceRef) Date(name string) (string, bool) {
	for _, p := range r.Params {
		if p.Name == name && p.Date != "" {
			return p.Date, true
		}
	}
	return "", false
}

// ResolveOption configures one ResolveURL call.
type ResolveOption func(*resolveOptions)

type resolveOptions struct {
	origins []string
}

// WithOrigins adds origins whose URLs count as this client's HEY, beyond the
// base URL's own: a staging or local HEY's, say. Each must be a scheme and an
// authority with no path, and use https unless its host is localhost,
// 127.0.0.1 or under .localhost.
func WithOrigins(origins ...string) ResolveOption {
	return func(o *resolveOptions) { o.origins = append(o.origins, origins...) }
}

// maxResolvedID is 2^53 - 1, the largest id every SDK's generated reads take
// without rounding.
const maxResolvedID = 1<<53 - 1

type resourceLabel struct {
	name string
	date bool
}

type resourceRoute struct {
	kind      ResourceKind
	operation string
	labels    []resourceLabel
	paths     []string
}

// ResolveURL resolves rawURL to the modeled read it addresses, by
// docs/url-resolution.md's algorithm. The error is non-nil only for a
// malformed WithOrigins origin.
func (c *Client) ResolveURL(rawURL string, opts ...ResolveOption) (ResolvedURL, error) {
	var o resolveOptions
	for _, opt := range opts {
		opt(&o)
	}
	accepted, err := c.resolverOrigins(o.origins)
	if err != nil {
		return ResolvedURL{}, err
	}
	return resolveRawURL(rawURL, accepted), nil
}

// resolverOrigins is acceptedOrigins: the base URL's origin and the caller's
// origins, each validated.
func (c *Client) resolverOrigins(extra []string) (map[string]bool, error) {
	accepted := map[string]bool{}
	// The base URL as configured and as net/url reads it for a request (which drops an
	// empty port, say): both name this client's origin.
	bases := []string{c.cfg.BaseURL}
	if u, err := url.Parse(c.cfg.BaseURL); err == nil {
		bases = append(bases, u.Scheme+"://"+strings.TrimSuffix(u.Host, ":"))
	}
	for _, base := range bases {
		if scheme, host, port, _, ok := splitResolverAuthority(base); ok {
			accepted[resolverOriginKey(scheme, host, port)] = true
		}
	}
	for _, raw := range extra {
		scheme, host, port, rest, ok := splitResolverAuthority(raw)
		if !ok || (rest != "" && rest != "/") || hasResolverForbiddenByte(raw) {
			return nil, ErrUsage("resolver origin refused: it is not a scheme and authority with no path")
		}
		if scheme != "https" && !isResolverLocalHost(host) {
			return nil, ErrUsage("resolver origin refused: plain http is allowed only for localhost")
		}
		accepted[resolverOriginKey(scheme, host, port)] = true
	}
	return accepted, nil
}

// isResolverLocalHost is a host plain http may reach: localhost, 127.0.0.1, or
// a name under .localhost.
func isResolverLocalHost(host string) bool {
	host = strings.ToLower(host)
	return host == "localhost" || host == "127.0.0.1" || strings.HasSuffix(host, ".localhost")
}

// resolverOriginKey is an origin with its scheme and host lowercased and its
// port always written.
func resolverOriginKey(scheme, host, port string) string {
	if port == "" {
		port = map[string]string{"https": "443", "http": "80"}[scheme]
	}
	if n, err := strconv.Atoi(port); err == nil {
		port = strconv.Itoa(n)
	}
	return scheme + "://" + strings.ToLower(host) + ":" + port
}

func hasResolverForbiddenByte(s string) bool {
	for i := 0; i < len(s); i++ {
		if b := s[i]; b <= 0x20 || b >= 0x7f || b == '\\' {
			return true
		}
	}
	return false
}

// splitResolverAuthority is step 1b: the lowercased scheme, the host and
// optional port of a string as written, and what follows the authority.
func splitResolverAuthority(s string) (scheme, host, port, rest string, ok bool) {
	lower := strings.ToLower(s)
	switch {
	case strings.HasPrefix(lower, "https://"):
		scheme, rest = "https", s[len("https://"):]
	case strings.HasPrefix(lower, "http://"):
		scheme, rest = "http", s[len("http://"):]
	default:
		return "", "", "", "", false
	}
	authority := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority, rest = rest[:i], rest[i:]
	} else {
		rest = ""
	}
	host = authority
	if i := strings.IndexByte(authority, ':'); i >= 0 {
		host, port = authority[:i], authority[i+1:]
		if !validResolverPort(port) {
			return "", "", "", "", false
		}
	}
	if !validResolverHost(host) {
		return "", "", "", "", false
	}
	return scheme, host, port, rest, true
}

func validResolverPort(p string) bool {
	if len(p) == 0 || len(p) > 5 || !allASCIIDigits(p) {
		return false
	}
	n, _ := strconv.Atoi(p)
	return n >= 1 && n <= 65535
}

func validResolverHost(h string) bool {
	if h == "" {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			if !isResolverHostByte(label[i]) {
				return false
			}
		}
	}
	return true
}

func isResolverHostByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-'
}

func allASCIIDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isASCIIHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// resolveRawURL is steps 1 to 7.
func resolveRawURL(raw string, accepted map[string]bool) ResolvedURL {
	invalid := ResolvedURL{Outcome: ResolvedInvalid}
	unrecognized := ResolvedURL{Outcome: ResolvedUnrecognized}

	// Step 1.
	if hasResolverForbiddenByte(raw) {
		return invalid
	}
	scheme, host, port, rest, ok := splitResolverAuthority(raw)
	if !ok {
		return invalid
	}
	path, fragment := rest, ""
	if i := strings.IndexByte(path, '#'); i >= 0 {
		path, fragment = path[:i], path[i+1:]
	}
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	for i := 0; i < len(path); i++ {
		if path[i] == '%' && (i+2 >= len(path) || !isASCIIHex(path[i+1]) || !isASCIIHex(path[i+2])) {
			return invalid
		}
	}

	// Step 2.
	if !accepted[resolverOriginKey(scheme, host, port)] {
		return ResolvedURL{Outcome: ResolvedForeign}
	}

	// Step 3.
	var segments []string
	if path != "" && path != "/" {
		path = strings.TrimSuffix(path, "/")
		segments = strings.Split(path[1:], "/")
		for _, seg := range segments {
			lower := strings.ToLower(seg)
			dots := strings.ReplaceAll(lower, "%2e", ".")
			if seg == "" || dots == "." || dots == ".." || strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") {
				return invalid
			}
		}
	}

	// Step 4.
	if n := len(segments); n > 0 && strings.HasSuffix(segments[n-1], ".json") {
		segments[n-1] = strings.TrimSuffix(segments[n-1], ".json")
		if segments[n-1] == "" {
			return unrecognized
		}
	}

	// Step 5.
	for i := range resourceRoutes {
		route := &resourceRoutes[i]
		for _, pattern := range route.paths {
			params, ok := matchResourcePath(pattern, segments, route.labels)
			if !ok {
				continue
			}
			ref := &ResourceRef{Kind: route.kind, Operation: route.operation, Params: params}
			// Step 6.
			if digits, ok := strings.CutPrefix(fragment, "__entry_"); ok {
				if id, ok := parseResolvedID(digits); ok {
					ref.Anchor = &id
				}
			}
			return ResolvedURL{Outcome: ResolvedResource, Resource: ref}
		}
	}
	return unrecognized
}

// matchResourcePath matches segments against one table path (step 5),
// returning the labels' values in the operation's order.
func matchResourcePath(pattern string, segments []string, labels []resourceLabel) ([]ResourceParam, bool) {
	var parts []string
	if pattern != "/" {
		parts = strings.Split(pattern[1:], "/")
	}
	if len(parts) != len(segments) {
		return nil, false
	}
	isDate := map[string]bool{}
	for _, l := range labels {
		isDate[l.name] = l.date
	}
	values := map[string]ResourceParam{}
	for i, part := range parts {
		seg := segments[i]
		if !strings.HasPrefix(part, "{") {
			if part != seg {
				return nil, false
			}
			continue
		}
		name := part[1 : len(part)-1]
		if isDate[name] {
			d, ok := parseResolvedDate(seg)
			if !ok {
				return nil, false
			}
			values[name] = ResourceParam{Name: name, Date: d}
		} else {
			id, ok := parseResolvedID(seg)
			if !ok {
				return nil, false
			}
			values[name] = ResourceParam{Name: name, ID: id}
		}
	}
	params := make([]ResourceParam, 0, len(labels))
	for _, l := range labels {
		params = append(params, values[l.name])
	}
	return params, true
}

// parseResolvedID reads an integer label: ASCII digits, no leading zero, 1 to
// 2^53 - 1.
func parseResolvedID(s string) (int64, bool) {
	if s == "" || len(s) > 16 || s[0] == '0' || !allASCIIDigits(s) {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n > maxResolvedID {
		return 0, false
	}
	return n, true
}

// parseResolvedDate reads a date label: YYYY-MM-DD naming a real proleptic
// Gregorian date in years 0001 to 9999.
func parseResolvedDate(s string) (string, bool) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' || !allASCIIDigits(s[0:4]+s[5:7]+s[8:10]) {
		return "", false
	}
	yy, _ := strconv.Atoi(s[0:4])
	mm, _ := strconv.Atoi(s[5:7])
	dd, _ := strconv.Atoi(s[8:10])
	if yy < 1 {
		return "", false
	}
	t := time.Date(yy, time.Month(mm), dd, 0, 0, 0, 0, time.UTC)
	if t.Year() != yy || int(t.Month()) != mm || t.Day() != dd {
		return "", false
	}
	return fmt.Sprintf("%04d-%02d-%02d", yy, mm, dd), true
}
