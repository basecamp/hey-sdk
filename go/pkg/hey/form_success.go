package hey

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// formSuccess is the one answer a hand-written form write takes as success. HEY answers a
// form write by redirecting to the page the browser would show next, and it answers the
// writes it turns away the same way: an account guard sends every write to the
// reactivation, closed-account, family-reactivation, setup or suspension page before the
// action runs, and a few actions send a refusal somewhere else (an undo that came too late
// goes to /). So a 302 or 303 proves nothing on its own; only the redirect to the write's own
// destination does. Every convenience over the form helpers declares its formSuccess, and
// checkFormAnswer turns any other redirect or 2xx into an API error carrying the status and the
// request id, not retryable and not followed.
type formSuccess struct {
	// document is a write HEY answers with a 2xx (a .json path, a Turbo Stream, a 204).
	// Any 3xx is then an error.
	document bool
	// destinations are the paths a 302 or 303 may point to, as segments.
	destinations [][]pathSegment
}

// pathSegment is one segment of a destination: a wildcard ("*" for any one non-empty
// segment, "#" for a positive integer) or a literal that must match exactly.
type pathSegment struct {
	text    string
	literal bool
}

// answersDocument is the formSuccess of a write HEY answers with a 2xx.
func answersDocument() formSuccess {
	return formSuccess{document: true}
}

// redirectsTo is the formSuccess of a write HEY answers with a 302 or 303 to one of paths,
// written as templates: a "*" segment stands for any one non-empty segment, a "#" segment
// for a positive integer, and a "{hex}" segment for lowercase hexadecimal digits (a World
// post's token). Only the path is compared: the origin is not, and neither is the
// query string, so a native app's notice parameters still match. A trailing slash is ignored.
// A template holds only the SDK's own text and integer ids; a value the caller supplied goes
// through redirectsToExactly, so it is never read as a wildcard.
func redirectsTo(paths ...string) formSuccess {
	destinations := make([][]pathSegment, len(paths))
	for i, path := range paths {
		for _, text := range pathSegments(path) {
			destinations[i] = append(destinations[i], pathSegment{text: text, literal: text != "*" && text != "#" && text != "{hex}"})
		}
	}
	return formSuccess{destinations: destinations}
}

// redirectsToExactly is the formSuccess of a write HEY answers with a 302 or 303 to the one
// path whose segments are segments, each matched literally.
func redirectsToExactly(segments ...string) formSuccess {
	destination := make([]pathSegment, len(segments))
	for i, text := range segments {
		destination[i] = pathSegment{text: text, literal: true}
	}
	return formSuccess{destinations: [][]pathSegment{destination}}
}

func pathSegments(path string) []string {
	return strings.Split(strings.Trim(path, "/"), "/")
}

// redirectSegments reads the path of a redirect's Location, relative or absolute, as
// segments, or reports that there is none to read.
func redirectSegments(location string) ([]string, bool) {
	if location == "" {
		return nil, false
	}
	target, err := url.Parse(location)
	if err != nil {
		return nil, false
	}
	return pathSegments(target.Path), true
}

// matches reports whether resp is the success this write declared.
func (s formSuccess) matches(resp *FormResponse) bool {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return s.document
	}
	if resp.StatusCode != http.StatusFound && resp.StatusCode != http.StatusSeeOther {
		return false
	}
	segments, ok := redirectSegments(resp.Location)
	if !ok {
		return false
	}
	for _, destination := range s.destinations {
		if segmentsMatch(destination, segments) {
			return true
		}
	}
	return false
}

func segmentsMatch(pattern []pathSegment, segments []string) bool {
	if len(pattern) != len(segments) {
		return false
	}
	for i, want := range pattern {
		got := segments[i]
		switch {
		case want.literal:
			if got != want.text {
				return false
			}
		case want.text == "*":
			if got == "" {
				return false
			}
		case want.text == "{hex}":
			if !isLowerHex(got) {
				return false
			}
		default:
			id, err := strconv.ParseInt(got, 10, 64)
			if err != nil || id <= 0 {
				return false
			}
		}
	}
	return true
}

// checkFormAnswer answers resp when it is the success declared, and otherwise the API error
// the caller gets: HEY's status and request id, not retryable, with the redirect's Location
// named so a caller can tell an account guard from a refusal.
func checkFormAnswer(resp *FormResponse, want formSuccess) (*FormResponse, error) {
	if want.matches(resp) {
		return resp, nil
	}
	message := fmt.Sprintf("HEY answered HTTP %d, not this write's success answer, so the write is not confirmed", resp.StatusCode)
	// Only the path is named: a Location's userinfo, query or fragment stays out of an error
	// that callers and hooks log.
	if target, err := url.Parse(resp.Location); resp.Location != "" && err == nil && target.Path != "" {
		message = fmt.Sprintf("HEY answered HTTP %d to %s, not this write's success answer, so the write is not confirmed", resp.StatusCode, target.EscapedPath())
	}
	apiErr := ErrAPI(resp.StatusCode, message)
	apiErr.RequestID = resp.RequestID
	return nil, apiErr
}

// submitForm sends a form write, with values form-encoded (nil sends no body), and answers
// HEY's answer only when it is the success want declares. It is what every hand-written form
// convenience sends through; the exported PostForm and its neighbours hand back whatever
// redirect HEY answered and leave the reading to their caller.
func (c *Client) submitForm(ctx context.Context, method, path string, values url.Values, want formSuccess) (*FormResponse, error) {
	resp, err := c.doFormRequest(ctx, method, path, values)
	if err != nil {
		return nil, err
	}
	return checkFormAnswer(resp, want)
}

// formDocumentError is the API error for a 2xx form answer that does not carry the document
// the write answers with: HEY's status and request id, not retryable, with the cause kept.
func formDocumentError(resp *FormResponse, msg string, cause error) *Error {
	apiErr := ErrAPI(resp.StatusCode, msg)
	apiErr.RequestID = resp.RequestID
	apiErr.Cause = cause
	return apiErr
}

// submitMultipart is submitForm for a multipart upload.
func (c *Client) submitMultipart(ctx context.Context, path, contentType string, body []byte, want formSuccess) (*FormResponse, error) {
	resp, err := c.doBodyRequest(ctx, "POST", path, contentType, body)
	if err != nil {
		return nil, err
	}
	return checkFormAnswer(resp, want)
}

// checkRedirectAnswer is checkFormAnswer for a generated write sent with
// contextWithRedirectAsAnswer and the form representation, whose redirect is its answer
// rather than a hop to take. An error status maps as CheckResponse maps it. The caller closes
// the body.
func checkRedirectAnswer(resp *http.Response, want formSuccess) error {
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return CheckResponse(resp)
	}
	_, err := checkFormAnswer(&FormResponse{
		Location:   resp.Header.Get("Location"),
		StatusCode: resp.StatusCode,
		RequestID:  resp.Header.Get("X-Request-Id"),
	}, want)
	return err
}

func isLowerHex(segment string) bool {
	if segment == "" {
		return false
	}
	for _, r := range segment {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
