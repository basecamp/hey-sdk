// Package main provides a conformance test runner for the HEY Go SDK.
//
// This runner reads the shared JSON test definitions from conformance/tests/
// and executes them against the SDK using a mock HTTP server.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
	"github.com/basecamp/hey-sdk/go/pkg/hey"
)

// TestCase represents a single conformance test.
type TestCase struct {
	Name            string                 `json:"name"`
	Description     string                 `json:"description"`
	Operation       string                 `json:"operation"`
	Method          string                 `json:"method"`
	Path            string                 `json:"path"`
	PathParams      map[string]interface{} `json:"pathParams"`
	QueryParams     map[string]interface{} `json:"queryParams"`
	RequestBody     map[string]interface{} `json:"requestBody"`
	MockResponses   []MockResponse         `json:"mockResponses"`
	Assertions      []Assertion            `json:"assertions"`
	Tags            []string               `json:"tags"`
	ConfigOverrides map[string]interface{} `json:"configOverrides"`
	// RepeatOperation invokes the operation this many times against one client, for
	// behavior that only shows across calls — a cached read revalidating, say. Zero
	// means once.
	RepeatOperation int `json:"repeatOperation"`
	// RequestOptions are the per-call options every run of the operation is made with,
	// carried on its context as hey.WithRequestOptions carries them. freshness and
	// idempotencyKey decode straight into hey.RequestOptions' Freshness and IdempotencyKey.
	RequestOptions hey.RequestOptions `json:"requestOptions"`
	// PriorCalls are made, in order, on the same client before the case's own operation,
	// each taking its answers from the front of mockResponses. A prior call that fails
	// fails the case.
	PriorCalls []PriorCall `json:"priorCalls"`
}

// PriorCall is one call a case makes before its own operation.
type PriorCall struct {
	Operation      string                 `json:"operation"`
	Method         string                 `json:"method"`
	Path           string                 `json:"path"`
	PathParams     map[string]interface{} `json:"pathParams"`
	QueryParams    map[string]interface{} `json:"queryParams"`
	RequestBody    map[string]interface{} `json:"requestBody"`
	RequestOptions hey.RequestOptions     `json:"requestOptions"`
}

// writeConsistency reports a case of docs/write-consistency.md's: one that makes prior
// calls, or is tagged for read-your-writes tokens or idempotency keys. It runs on one
// hey.Client, which carries the jar and the key handling, with the client's own retry
// settings unless the case says where they sit.
func (tc TestCase) writeConsistency() bool {
	return len(tc.PriorCalls) > 0 || slices.Contains(tc.Tags, "read-your-writes") || slices.Contains(tc.Tags, "idempotency-key")
}

// MockResponse defines a single mock HTTP response.
type MockResponse struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	Body    interface{}       `json:"body"`
	Delay   int               `json:"delay"`
	// NetworkError has the server read the request and close the connection unanswered.
	NetworkError bool `json:"networkError"`
}

// Assertion defines what to verify after the test.
type Assertion struct {
	Type     string      `json:"type"`
	Expected interface{} `json:"expected"`
	Min      float64     `json:"min"`
	Max      float64     `json:"max"`
	Path     string      `json:"path"`
	// Index picks one request, 0-based across the whole run, negative from the end. Without
	// it each assertion keeps its old meaning.
	Index *int `json:"index"`
	// OtherIndex is requestHeaderSame's second request.
	OtherIndex *int `json:"otherIndex"`
}

// TestResult captures the outcome of a test case.
type TestResult struct {
	Name    string
	Passed  bool
	Message string
}

func main() {
	testsDir := filepath.Join("..", "..", "tests")

	files, err := filepath.Glob(filepath.Join(testsDir, "*.json"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error finding test files: %v\n", err)
		os.Exit(1)
	}

	if len(files) == 0 {
		fmt.Println("No test files found in", testsDir)
		os.Exit(0)
	}

	// CONFORMANCE_ONLY=<part of a file name> runs only the files whose name holds it.
	if only := os.Getenv("CONFORMANCE_ONLY"); only != "" {
		files = slices.DeleteFunc(files, func(file string) bool {
			return !strings.Contains(filepath.Base(file), only)
		})
		if len(files) == 0 {
			fmt.Fprintf(os.Stderr, "No test file name contains CONFORMANCE_ONLY=%q\n", only)
			os.Exit(1)
		}
	}

	var results []TestResult
	passed, failed := 0, 0

	for _, file := range files {
		tests, err := loadTests(file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading %s: %v\n", file, err)
			continue
		}

		fmt.Printf("\n=== %s ===\n", filepath.Base(file))

		for _, tc := range tests {
			result := runTest(tc)
			results = append(results, result)

			if result.Passed {
				passed++
				fmt.Printf("  PASS: %s\n", tc.Name)
			} else {
				failed++
				fmt.Printf("  FAIL: %s\n        %s\n", tc.Name, result.Message)
			}
		}
	}

	fmt.Printf("\n=== Summary ===\n")
	fmt.Printf("Passed: %d, Failed: %d, Total: %d\n", passed, failed, passed+failed)

	if failed > 0 {
		os.Exit(1)
	}
}

func loadTests(filename string) ([]TestCase, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var tests []TestCase
	dec := json.NewDecoder(f)
	dec.UseNumber()
	if err := dec.Decode(&tests); err != nil {
		return nil, err
	}

	return tests, nil
}

func runTest(tc TestCase) TestResult {
	// Handle configOverrides for security tests (e.g. HTTPS enforcement)
	if baseURL, ok := tc.ConfigOverrides["baseUrl"]; ok {
		return runConfigOverrideTest(tc, baseURL.(string))
	}

	// Track request count, timing, paths, and headers with mutex protection
	var mu sync.Mutex
	var requestCount int
	var requestTimes []time.Time
	var requestPaths []string
	var requestMethods []string
	var requestQueries []url.Values
	var requestBodies [][]byte
	var requestReadErr error
	var requestHeaders []http.Header
	var responseStatuses []int

	// Create mock server that serves responses in sequence
	responseIndex := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The conformance server serves API operation routes; HEY has no root operation.
		if r.URL.Path == "/" {
			http.NotFound(w, r)
			return
		}

		mu.Lock()
		requestCount++
		requestTimes = append(requestTimes, time.Now())
		requestPaths = append(requestPaths, r.URL.Path)
		requestMethods = append(requestMethods, r.Method)
		requestQueries = append(requestQueries, r.URL.Query())
		body, readErr := io.ReadAll(r.Body)
		if readErr != nil && requestReadErr == nil {
			requestReadErr = fmt.Errorf("reading request body: %w", readErr)
		}
		requestBodies = append(requestBodies, body)
		requestHeaders = append(requestHeaders, r.Header.Clone())
		idx := responseIndex
		responseIndex++
		mu.Unlock()

		if idx >= len(tc.MockResponses) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error": "No more mock responses"}`))
			return
		}

		resp := tc.MockResponses[idx]

		// Apply delay if specified
		if resp.Delay > 0 {
			time.Sleep(time.Duration(resp.Delay) * time.Millisecond)
		}

		// The request has been read; the connection closes with no answer.
		if resp.NetworkError {
			if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
				_ = conn.Close()
			}
			return
		}

		// Set headers
		for k, v := range resp.Headers {
			w.Header().Set(k, v)
		}

		// Set Content-Type if not already set
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", "application/json")
		}

		// Track response status
		status := resp.Status
		mu.Lock()
		responseStatuses = append(responseStatuses, status)
		mu.Unlock()

		// Set status code
		w.WriteHeader(status)

		// Write body. HTML fixtures are already wire text; JSON fixtures are structured values.
		if resp.Body != nil {
			if strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
				if html, ok := resp.Body.(string); ok {
					_, _ = io.WriteString(w, html)
					return
				}
			}
			bodyBytes, _ := json.Marshal(resp.Body)
			_, _ = w.Write(bodyBytes)
		}
	}))
	defer server.Close()

	// Create generated client pointing to mock server with auth header
	credentials := newConformanceCredentials(tc, func() int {
		mu.Lock()
		defer mu.Unlock()
		return requestCount
	})
	client, err := generated.NewClient(server.URL,
		generated.WithAuthRefresher(credentials.refresh),
		// As hey.Client wires it: a call made with NoRetry is sent once.
		generated.WithSendOnce(func(ctx context.Context) bool {
			opts, _ := hey.RequestOptionsFromContext(ctx)
			return opts.NoRetry
		}),
		generated.WithRequestEditorFn(func(ctx context.Context, req *http.Request) error {
			token, _ := credentials.AccessToken(ctx)
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("User-Agent", "hey-sdk-go/conformance")
			return nil
		}),
	)
	if err != nil {
		return TestResult{
			Name:    tc.Name,
			Passed:  false,
			Message: fmt.Sprintf("Failed to create SDK client: %v", err),
		}
	}

	// Execute the operation. Cases for SDK-layer behavior exercise the hand-written client;
	// the remaining cases exercise generated Smithy operations.
	ctx := hey.WithRequestOptions(context.Background(), tc.RequestOptions)
	var sdkResp *http.Response
	var sdkErr error
	var heyResult interface{}
	// A hand-written page carries its pagination state beside the value, read off the
	// headers the SDK answered with — the cached ones, when a 304 confirmed the page.
	var heyPage *pageMeta
	// An operation HEY takes unsigned runs through the HEY client too: whether it goes out
	// signed is that client's to decide, and the generated one signs with whatever editors
	// it is handed, as this runner's own does.
	layer, _ := tc.ConfigOverrides["clientLayer"].(string)
	// A typed-values case asserts what the SDK decoded, re-encoded; the generated client
	// hands back the raw body, so those cases read through the HEY client's typed result.
	if meta, _ := generated.GetOperationMetadata(tc.Operation); layer == "hey" || meta.Unsigned || slices.Contains(tc.Tags, "typed-values") || tc.writeConsistency() {
		// The HEY client's own retry settings are a ceiling over each operation's policy,
		// and a case that exercises the ceiling says where it sits (configOverrides
		// maxRetries, baseDelayMs); any other case runs with no resends, but a write
		// consistency case, whose keyed retries and probe run on the client's defaults.
		var options []hey.ClientOption
		if _, set := tc.ConfigOverrides["maxRetries"]; set || !tc.writeConsistency() {
			options = append(options, hey.WithMaxRetries(int(getInt64Param(tc.ConfigOverrides, "maxRetries"))))
		}
		if _, set := tc.ConfigOverrides["baseDelayMs"]; set {
			options = append(options, hey.WithBaseDelay(time.Duration(getInt64Param(tc.ConfigOverrides, "baseDelayMs"))*time.Millisecond))
		}
		// The client's own timeout bounds each request (configOverrides timeoutMs).
		if _, set := tc.ConfigOverrides["timeoutMs"]; set {
			options = append(options, hey.WithTimeout(time.Duration(getInt64Param(tc.ConfigOverrides, "timeoutMs"))*time.Millisecond))
		}
		if enabled, _ := tc.ConfigOverrides["cacheEnabled"].(bool); enabled {
			cacheDir, tmpErr := os.MkdirTemp("", "hey-conformance-cache")
			if tmpErr != nil {
				return TestResult{
					Name:    tc.Name,
					Passed:  false,
					Message: fmt.Sprintf("Failed to create cache dir: %v", tmpErr),
				}
			}
			defer func() { _ = os.RemoveAll(cacheDir) }()
			options = append(options, hey.WithCache(hey.NewCache(cacheDir)))
		}
		rootClient := hey.NewClient(
			&hey.Config{BaseURL: server.URL},
			credentials,
			options...,
		)
		for i, prior := range tc.PriorCalls {
			priorCtx := hey.WithRequestOptions(context.Background(), prior.RequestOptions)
			if _, priorErr := executeHEYOperation(rootClient, priorCtx, prior.testCase()); priorErr != nil {
				result := fail(tc.Name, "prior call %d (%s) failed: %v", i, prior.Operation, priorErr)
				fmt.Printf("  FAIL: %s\n        %s\n", tc.Name, result.Message)
				return result
			}
		}
		for range max(tc.RepeatOperation, 1) {
			heyResult, sdkErr = executeHEYOperation(rootClient, ctx, tc)
			if sdkErr != nil {
				break
			}
		}
		if page, ok := heyResult.(*hey.CollectionPage); ok && page != nil {
			heyPage = &pageMeta{nextPage: page.NextPage, totalCount: page.TotalCount}
			heyResult = page.Collection
		}
	} else if _, scoped := tc.ConfigOverrides["accountId"]; scoped {
		accountID := getInt64Param(tc.ConfigOverrides, "accountId")
		rootClient := hey.NewClient(
			&hey.Config{BaseURL: server.URL},
			credentials,
			hey.WithMaxRetries(0),
		)
		scopedClient, accountErr := rootClient.ForAccount(ctx, accountID)
		if accountErr != nil {
			sdkErr = accountErr
		} else {
			sdkErr = executeAccountScopedOperation(scopedClient, ctx, tc)
		}
	} else {
		for range max(tc.RepeatOperation, 1) {
			if sdkResp != nil && sdkResp.Body != nil {
				_ = sdkResp.Body.Close()
			}
			sdkResp, sdkErr = executeOperation(client, ctx, tc)
			if sdkErr != nil {
				break
			}
		}
	}

	// Capture response body for responseBody assertions
	var responseBodyBytes []byte
	// A failed read hands back a typed nil, which is a non-nil interface: only a
	// successful operation's result is a response body.
	if sdkErr == nil && heyResult != nil {
		responseBodyBytes, _ = json.Marshal(heyResult)
	}
	if sdkResp != nil && sdkResp.Body != nil {
		var readErr error
		responseBodyBytes, readErr = io.ReadAll(sdkResp.Body)
		if readErr != nil {
			responseBodyBytes = nil
		}
		_ = sdkResp.Body.Close()
		sdkResp.Body = io.NopCloser(bytes.NewReader(responseBodyBytes))
	}

	// Convert HTTP response to SDK error for error assertions. A read HEY did not confirm
	// fresh is its own type in Go; its code is not_confirmed here.
	var sdkError *hey.Error
	var freshness string
	var notConfirmed *hey.NotConfirmedError
	if errors.As(sdkErr, &notConfirmed) {
		sdkError = &hey.Error{Code: "not_confirmed", HTTPStatus: notConfirmed.HTTPStatus, Cause: sdkErr}
		freshness = notConfirmed.Freshness
	} else if sdkErr != nil {
		sdkError = hey.AsError(sdkErr)
	} else if sdkResp != nil && sdkResp.StatusCode >= 400 {
		checkErr := hey.CheckResponse(sdkResp)
		if checkErr != nil {
			sdkError = hey.AsError(checkErr)
		}
	}

	// Determine the actual HTTP status code for statusCode assertions
	var lastStatus int
	mu.Lock()
	if len(responseStatuses) > 0 {
		lastStatus = responseStatuses[len(responseStatuses)-1]
	}
	mu.Unlock()

	// If we have a successful response, use its status
	if sdkResp != nil && sdkResp.StatusCode > 0 {
		lastStatus = sdkResp.StatusCode
	}

	// A request body that failed to read would make body assertions lie, so fail
	// the case outright rather than assert against a partial body.
	if requestReadErr != nil {
		result := fail(tc.Name, "%v", requestReadErr)
		fmt.Printf("  FAIL: %s\n        %s\n", tc.Name, result.Message)
		return result
	}

	// Run assertions
	for _, assertion := range tc.Assertions {
		result := checkAssertion(tc.Name, assertion, checkState{
			operation:         tc.Operation,
			requestCount:      requestCount,
			refreshCount:      credentials.refreshCount(),
			requestTimes:      requestTimes,
			requestPaths:      requestPaths,
			requestMethods:    requestMethods,
			requestQueries:    requestQueries,
			requestBodies:     requestBodies,
			requestHeaders:    requestHeaders,
			lastStatus:        lastStatus,
			sdkErr:            sdkErr,
			sdkError:          sdkError,
			freshness:         freshness,
			sdkResp:           sdkResp,
			heyPage:           heyPage,
			responseBodyBytes: responseBodyBytes,
		})
		if !result.Passed {
			return result
		}
	}

	return TestResult{
		Name:    tc.Name,
		Passed:  true,
		Message: "All assertions passed",
	}
}

const (
	conformanceToken          = "conformance-test-token"
	conformanceRefreshedToken = "conformance-refreshed-token"
)

// conformanceCredentials is the token every request goes out with. A case that marks
// its credentials refreshable (configOverrides.refreshableCredentials) has a 401
// answered by swapping in the refreshed token; for any other case the refresh fails
// and the 401 stands. Every refresh asked for is counted, whether or not it succeeds.
// A case that sets configOverrides.signingFailsAfter to N has every signing fail, with
// the SDK's own retryable network error, once the mock server has received N requests.
type conformanceCredentials struct {
	mu          sync.Mutex
	token       string
	refreshable bool
	refreshes   int
	// failsAfter is signingFailsAfter, or -1 when the case does not set it; received is
	// how many requests the mock server has received.
	failsAfter int
	received   func() int
}

func newConformanceCredentials(tc TestCase, received func() int) *conformanceCredentials {
	refreshable, _ := tc.ConfigOverrides["refreshableCredentials"].(bool)
	failsAfter := -1
	if _, set := tc.ConfigOverrides["signingFailsAfter"]; set {
		failsAfter = int(getInt64Param(tc.ConfigOverrides, "signingFailsAfter"))
	}
	return &conformanceCredentials{token: conformanceToken, refreshable: refreshable, failsAfter: failsAfter, received: received}
}

func (c *conformanceCredentials) AccessToken(context.Context) (string, error) {
	if c.failsAfter >= 0 && c.received() >= c.failsAfter {
		return "", hey.ErrNetwork(errors.New("conformance: signing failed"))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token, nil
}

func (c *conformanceCredentials) Refresh(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refreshes++
	if !c.refreshable {
		return fmt.Errorf("credentials are not refreshable")
	}
	c.token = conformanceRefreshedToken
	return nil
}

func (c *conformanceCredentials) refresh(ctx context.Context) bool {
	return c.Refresh(ctx) == nil
}

func (c *conformanceCredentials) refreshCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.refreshes
}

// runConfigOverrideTest handles tests that override client configuration
// (e.g. HTTPS enforcement with a non-localhost HTTP URL).
func runConfigOverrideTest(tc TestCase, baseURL string) TestResult {
	var configErr error

	// Try to create a generated client with the overridden base URL.
	// The generated client itself doesn't enforce HTTPS, so we test
	// the hey.Client layer which panics on non-HTTPS non-localhost URLs.
	func() {
		defer func() {
			if r := recover(); r != nil {
				configErr = fmt.Errorf("%v", r)
			}
		}()
		cfg := &hey.Config{BaseURL: baseURL}
		_ = hey.NewClient(cfg, &hey.StaticTokenProvider{Token: "test-token"})
	}()

	for _, assertion := range tc.Assertions {
		switch assertion.Type {
		case "requestCount":
			expected, err := toInt(assertion.Expected)
			if err != nil {
				return TestResult{
					Name:    tc.Name,
					Passed:  false,
					Message: fmt.Sprintf("requestCount: %v", err),
				}
			}
			if expected != 0 {
				return TestResult{
					Name:    tc.Name,
					Passed:  false,
					Message: fmt.Sprintf("Expected 0 requests for config override test, got expectation of %d", expected),
				}
			}
		case "errorCode":
			if configErr == nil {
				return TestResult{
					Name:    tc.Name,
					Passed:  false,
					Message: "Expected configuration error, but client was created successfully",
				}
			}
		case "noError":
			if configErr != nil {
				return TestResult{
					Name:    tc.Name,
					Passed:  false,
					Message: fmt.Sprintf("Expected no error, got: %v", configErr),
				}
			}
		}
	}

	return TestResult{
		Name:    tc.Name,
		Passed:  true,
		Message: "All assertions passed",
	}
}

type checkState struct {
	operation         string
	requestCount      int
	refreshCount      int
	requestTimes      []time.Time
	requestPaths      []string
	requestMethods    []string
	requestQueries    []url.Values
	requestBodies     [][]byte
	requestHeaders    []http.Header
	lastStatus        int
	sdkErr            error
	sdkError          *hey.Error
	freshness         string
	sdkResp           *http.Response
	heyPage           *pageMeta
	responseBodyBytes []byte
}

// pageMeta is the pagination state a hand-written page answered with.
type pageMeta struct {
	nextPage   string
	totalCount int
}

// emptyOnOperations maps operations to status codes that should be treated as
// "empty" (no result) rather than error. See ADR-004.
var emptyOnOperations = map[string][]int{
	"GetOngoingTimeTrack": {404},
}

func isEmptyOnStatus(operation string, statusCode int) bool {
	for _, c := range emptyOnOperations[operation] {
		if c == statusCode {
			return true
		}
	}
	return false
}

func checkAssertion(testName string, a Assertion, s checkState) TestResult {
	switch a.Type {
	case "requestCount":
		expected, err := toInt(a.Expected)
		if err != nil {
			return fail(testName, "requestCount: %v", err)
		}
		if s.requestCount != expected {
			return fail(testName, "Expected %d requests, got %d", expected, s.requestCount)
		}

	case "refreshCount":
		expected, err := toInt(a.Expected)
		if err != nil {
			return fail(testName, "refreshCount: %v", err)
		}
		if s.refreshCount != expected {
			return fail(testName, "Expected %d credential refreshes, got %d", expected, s.refreshCount)
		}

	case "delayBetweenRequests":
		if len(s.requestTimes) >= 2 {
			delay := s.requestTimes[1].Sub(s.requestTimes[0])
			minDelay := time.Duration(a.Min) * time.Millisecond
			if delay < minDelay {
				return fail(testName, "Expected delay >= %v, got %v", minDelay, delay)
			}
		}

	case "noError":
		// For the generated client, a non-2xx response is not an error --
		// the error only occurs for transport failures.
		// So check that both transport error is nil and response is 2xx.
		// Exception: empty-on operations (ADR-004) treat specific status codes as success.
		if s.sdkErr != nil {
			return fail(testName, "Expected no error, got: %v", s.sdkErr)
		}
		if s.sdkResp != nil && s.sdkResp.StatusCode >= 400 && !isEmptyOnStatus(s.operation, s.sdkResp.StatusCode) {
			return fail(testName, "Expected success, got HTTP %d", s.sdkResp.StatusCode)
		}

	case "errorCode":
		expected, ok := a.Expected.(string)
		if !ok {
			return fail(testName, "errorCode: expected a string value, got %T", a.Expected)
		}
		// For transport errors or non-2xx responses, check the SDK error code
		if s.sdkError == nil {
			return fail(testName, "Expected error code %q, but got no error", expected)
		}
		if s.sdkError.Code != expected {
			return fail(testName, "Expected error code %q, got %q", expected, s.sdkError.Code)
		}

	case "errorMessageContains":
		expected, ok := a.Expected.(string)
		if !ok {
			return fail(testName, "errorMessageContains: expected a string value, got %T", a.Expected)
		}
		if s.sdkError == nil {
			return fail(testName, "Expected an error whose message contains %q, but got no error", expected)
		}
		if got := s.sdkError.Error(); !strings.Contains(got, expected) {
			return fail(testName, "Expected the error message to contain %q, got %q", expected, got)
		}

	case "errorField":
		if s.sdkError == nil {
			return fail(testName, "Expected error field %q, but got no error", a.Path)
		}
		switch a.Path {
		case "httpStatus":
			expected, err := toInt(a.Expected)
			if err != nil {
				return fail(testName, "errorField.httpStatus: %v", err)
			}
			if s.sdkError.HTTPStatus != expected {
				return fail(testName, "Expected error httpStatus %d, got %d", expected, s.sdkError.HTTPStatus)
			}
		case "retryable":
			expected, ok := a.Expected.(bool)
			if !ok {
				return fail(testName, "errorField.retryable: expected a bool value, got %T", a.Expected)
			}
			if s.sdkError.Retryable != expected {
				return fail(testName, "Expected error retryable=%v, got %v", expected, s.sdkError.Retryable)
			}
		case "requestId":
			expected, ok := a.Expected.(string)
			if !ok {
				return fail(testName, "errorField.requestId: expected a string value, got %T", a.Expected)
			}
			if s.sdkError.RequestID != expected {
				return fail(testName, "Expected error requestId %q, got %q", expected, s.sdkError.RequestID)
			}
		case "keptDraftId":
			// 0 is no draft named.
			expected, err := toInt(a.Expected)
			if err != nil {
				return fail(testName, "errorField.keptDraftId: %v", err)
			}
			if s.sdkError.KeptDraftID != int64(expected) {
				return fail(testName, "Expected error keptDraftId %d, got %d", expected, s.sdkError.KeptDraftID)
			}
		case "idempotencyKey":
			// null is no key: the error carries none.
			expected, ok := a.Expected.(string)
			if !ok && a.Expected != nil {
				return fail(testName, "errorField.idempotencyKey: expected a string value or null, got %T", a.Expected)
			}
			if s.sdkError.IdempotencyKey != expected {
				return fail(testName, "Expected error idempotencyKey %q, got %q", expected, s.sdkError.IdempotencyKey)
			}
		case "freshness":
			expected, ok := a.Expected.(string)
			if !ok {
				return fail(testName, "errorField.freshness: expected a string value, got %T", a.Expected)
			}
			if s.freshness != expected {
				return fail(testName, "Expected error freshness %q, got %q", expected, s.freshness)
			}
		case "fieldErrors":
			expected, err := expectedFieldErrors(a.Expected)
			if err != nil {
				return fail(testName, "errorField.fieldErrors: %v", err)
			}
			if actual := s.sdkError.FieldErrors(); !slices.Equal(actual, expected) {
				return fail(testName, "Expected error fieldErrors %+v, got %+v", expected, actual)
			}
		default:
			return fail(testName, "Unknown error field: %s", a.Path)
		}

	case "statusCode":
		expected, err := toInt(a.Expected)
		if err != nil {
			return fail(testName, "statusCode: %v", err)
		}
		if s.lastStatus != expected {
			return fail(testName, "Expected status code %d, got %d", expected, s.lastStatus)
		}

	case "requestPath":
		expected, ok := a.Expected.(string)
		if !ok {
			return fail(testName, "requestPath: expected a string value, got %T", a.Expected)
		}
		i, err := requestIndex(a.Index, len(s.requestPaths))
		if err != nil {
			return fail(testName, "requestPath: %v", err)
		}
		if s.requestPaths[i] != expected {
			return fail(testName, "Expected request %d's path %q, got %q", i, expected, s.requestPaths[i])
		}

	case "lastRequestPath":
		expected, ok := a.Expected.(string)
		if !ok {
			return fail(testName, "lastRequestPath: expected a string value, got %T", a.Expected)
		}
		if len(s.requestPaths) == 0 {
			return fail(testName, "Expected a request, but none were recorded")
		}
		if got := s.requestPaths[len(s.requestPaths)-1]; got != expected {
			return fail(testName, "Expected last request path %q, got %q", expected, got)
		}

	case "requestMethod":
		expected, ok := a.Expected.(string)
		if !ok {
			return fail(testName, "requestMethod: expected a string value, got %T", a.Expected)
		}
		if len(s.requestMethods) == 0 {
			return fail(testName, "Expected a request, but none were recorded")
		}
		if s.requestMethods[0] != expected {
			return fail(testName, "Expected request method %q, got %q", expected, s.requestMethods[0])
		}

	case "requestQuery":
		// expected: {"param": "value", "absent": null} — a null value asserts the
		// parameter is NOT sent (guards optional params that must be omitted).
		expected, ok := a.Expected.(map[string]interface{})
		if !ok {
			return fail(testName, "requestQuery: expected an object, got %T", a.Expected)
		}
		if len(s.requestQueries) == 0 {
			return fail(testName, "Expected a request, but none were recorded")
		}
		q := s.requestQueries[0]
		for k, v := range expected {
			if v == nil {
				if q.Has(k) {
					return fail(testName, "Expected query param %q to be absent, got %q", k, q.Get(k))
				}
				continue
			}
			if got := q.Get(k); got != fmt.Sprint(v) {
				return fail(testName, "Expected query param %s=%v, got %q", k, v, got)
			}
		}

	case "lastRequestQuery":
		expected, ok := a.Expected.(map[string]interface{})
		if !ok {
			return fail(testName, "lastRequestQuery: expected an object, got %T", a.Expected)
		}
		if len(s.requestQueries) == 0 {
			return fail(testName, "Expected a request, but none were recorded")
		}
		q := s.requestQueries[len(s.requestQueries)-1]
		for k, v := range expected {
			if v == nil {
				if q.Has(k) {
					return fail(testName, "Expected last query param %q to be absent, got %q", k, q.Get(k))
				}
				continue
			}
			if got := q.Get(k); got != fmt.Sprint(v) {
				return fail(testName, "Expected last query param %s=%v, got %q", k, v, got)
			}
		}

	case "requestBody":
		// expected: {"json.path": value, ...}; a null value asserts the key is absent.
		// Paths are dot-separated; array elements by index (e.g. "posting_ids.0").
		expected, ok := a.Expected.(map[string]interface{})
		if !ok {
			return fail(testName, "requestBody: expected an object, got %T", a.Expected)
		}
		if len(s.requestBodies) == 0 {
			return fail(testName, "Expected a request, but none were recorded")
		}
		var body interface{}
		if len(s.requestBodies[0]) > 0 {
			if err := json.Unmarshal(s.requestBodies[0], &body); err != nil {
				return fail(testName, "requestBody: request body is not JSON: %v", err)
			}
		}
		for path, want := range expected {
			got, present := lookupJSONPath(body, path)
			if want == nil {
				if present {
					return fail(testName, "Expected body key %q to be absent, got %v", path, got)
				}
				continue
			}
			if !present {
				return fail(testName, "Expected body key %q = %v, but it is absent", path, want)
			}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				return fail(testName, "Expected body key %q = %v, got %v", path, want, got)
			}
		}

	case "requestForm", "lastRequestForm":
		// expected: {"field": value, ...}; a null value asserts the field is absent.
		// requestForm reads the first request's body, lastRequestForm the last's.
		expected, ok := a.Expected.(map[string]interface{})
		if !ok {
			return fail(testName, "%s: expected an object, got %T", a.Type, a.Expected)
		}
		if len(s.requestBodies) == 0 {
			return fail(testName, "Expected a request, but none were recorded")
		}
		body := s.requestBodies[0]
		if a.Type == "lastRequestForm" {
			body = s.requestBodies[len(s.requestBodies)-1]
		}
		if err := matchFormFields(body, expected); err != nil {
			return fail(testName, "%s: %v", a.Type, err)
		}

	case "headerPresent":
		headerName := a.Path
		i, err := requestIndex(a.Index, len(s.requestHeaders))
		if err != nil {
			return fail(testName, "headerPresent: %v", err)
		}
		if s.requestHeaders[i].Get(headerName) == "" {
			return fail(testName, "Expected header %q to be present on request %d, but it was not", headerName, i)
		}

	case "headerAbsent":
		// No request may carry the header, under any spelling of its name: net/http
		// canonicalizes the names it records, and Values reads them the same way. With an
		// index, only that request.
		if a.Index != nil {
			i, err := requestIndex(a.Index, len(s.requestHeaders))
			if err != nil {
				return fail(testName, "headerAbsent: %v", err)
			}
			if values := s.requestHeaders[i].Values(a.Path); len(values) > 0 {
				return fail(testName, "Expected header %q to be absent, but request %d carried %q", a.Path, i, values)
			}
			break
		}
		for i, header := range s.requestHeaders {
			if values := header.Values(a.Path); len(values) > 0 {
				return fail(testName, "Expected header %q to be absent, but request %d carried %q", a.Path, i+1, values)
			}
		}

	case "requestHeaderValue":
		expected, ok := a.Expected.(string)
		if !ok {
			return fail(testName, "requestHeaderValue: expected a string value, got %T", a.Expected)
		}
		i, err := requestIndex(a.Index, len(s.requestHeaders))
		if err != nil {
			return fail(testName, "requestHeaderValue: %v", err)
		}
		if values := s.requestHeaders[i].Values(a.Path); len(values) != 1 || values[0] != expected {
			return fail(testName, "Expected request %d to carry %s: %q once, got %q", i, a.Path, expected, values)
		}

	case "requestHeaderSame":
		expected, ok := a.Expected.(bool)
		if !ok {
			return fail(testName, "requestHeaderSame: expected a bool value, got %T", a.Expected)
		}
		i, err := requestIndex(a.Index, len(s.requestHeaders))
		if err != nil {
			return fail(testName, "requestHeaderSame: %v", err)
		}
		j, err := requestIndex(a.OtherIndex, len(s.requestHeaders))
		if err != nil {
			return fail(testName, "requestHeaderSame: %v", err)
		}
		first, other := s.requestHeaders[i].Values(a.Path), s.requestHeaders[j].Values(a.Path)
		if len(first) != 1 || len(other) != 1 {
			return fail(testName, "Expected requests %d and %d to carry %s once each, got %q and %q", i, j, a.Path, first, other)
		}
		if (first[0] == other[0]) != expected {
			return fail(testName, "Expected requests %d and %d's %s to be the same: %v, got %q and %q", i, j, a.Path, expected, first[0], other[0])
		}

	case "lastRequestHeader":
		headerName := a.Path
		expected, ok := a.Expected.(string)
		if !ok {
			return fail(testName, "lastRequestHeader: expected a string value, got %T", a.Expected)
		}
		if len(s.requestHeaders) == 0 {
			return fail(testName, "Expected request with header %q, but no requests were recorded", headerName)
		}
		if got := s.requestHeaders[len(s.requestHeaders)-1].Get(headerName); got != expected {
			return fail(testName, "Expected last request header %q = %q, got %q", headerName, expected, got)
		}

	case "responseMeta":
		if s.sdkResp == nil && s.heyPage != nil {
			return checkPageMeta(testName, a, *s.heyPage)
		}
		switch a.Path {
		case "totalCount":
			if s.sdkResp == nil {
				return fail(testName, "No HTTP response to check X-Total-Count header")
			}
			header := s.sdkResp.Header.Get("X-Total-Count")
			if header == "" {
				return fail(testName, "X-Total-Count header not present in response")
			}
			expected, err := toInt(a.Expected)
			if err != nil {
				return fail(testName, "responseMeta.totalCount: %v", err)
			}
			actual, err := strconv.Atoi(header)
			if err != nil {
				return fail(testName, "X-Total-Count header %q is not a valid integer", header)
			}
			if actual != expected {
				return fail(testName, "Expected X-Total-Count=%d, got %d", expected, actual)
			}
		case "nextPage":
			if s.sdkResp == nil {
				return fail(testName, "No HTTP response to check Link header")
			}
			next := extractNextLinkURL(s.sdkResp.Header.Get("Link"))
			parsed, err := url.Parse(next)
			if err != nil || next == "" {
				return fail(testName, "Link header does not contain a valid next URL")
			}
			expected, ok := a.Expected.(string)
			if !ok {
				return fail(testName, "responseMeta.nextPage: expected a string, got %T", a.Expected)
			}
			if actual := parsed.Query().Get("page"); actual != expected {
				return fail(testName, "Expected next page %q, got %q", expected, actual)
			}
		default:
			return fail(testName, "Unknown responseMeta path: %s", a.Path)
		}

	case "urlOrigin":
		expected, ok := a.Expected.(string)
		if !ok {
			return fail(testName, "urlOrigin: expected a string value, got %T", a.Expected)
		}
		if expected == "rejected" {
			if s.sdkResp == nil {
				return fail(testName, "No HTTP response to check Link header origin")
			}
			linkHeader := s.sdkResp.Header.Get("Link")
			if linkHeader == "" {
				return fail(testName, "No Link header in response to validate origin")
			}
			nextURL := extractNextLinkURL(linkHeader)
			if nextURL == "" {
				return fail(testName, "No next URL found in Link header: %s", linkHeader)
			}
			serverURL := s.sdkResp.Request.URL
			linkParsed, err := url.Parse(nextURL)
			if err != nil {
				return fail(testName, "Failed to parse Link URL %q: %v", nextURL, err)
			}
			if linkParsed.IsAbs() && !strings.EqualFold(linkParsed.Host, serverURL.Host) {
				// Cross-origin Link URL confirms the test scenario for rejection
			} else if !linkParsed.IsAbs() {
				return fail(testName, "Expected cross-origin Link URL for rejection test, but got relative URL: %s", nextURL)
			} else if strings.EqualFold(linkParsed.Scheme, serverURL.Scheme) {
				return fail(testName, "Expected cross-origin Link URL for rejection test, but %s has same origin as server", nextURL)
			}
		} else {
			return fail(testName, "urlOrigin: unsupported expected value %q (only \"rejected\" is supported)", expected)
		}

	case "responseBody":
		fieldPath := a.Path
		if len(s.responseBodyBytes) == 0 {
			return fail(testName, "Expected responseBody.%s, but no response body captured", fieldPath)
		}
		var responseBody interface{}
		dec := json.NewDecoder(bytes.NewReader(s.responseBodyBytes))
		dec.UseNumber()
		if err := dec.Decode(&responseBody); err != nil {
			return fail(testName, "Failed to decode response body for responseBody assertion: %v", err)
		}
		actual, ok := lookupJSONPath(responseBody, fieldPath)
		if !ok {
			return fail(testName, "Expected responseBody.%s, but field not present", fieldPath)
		}
		if result := compareValues(testName, fmt.Sprintf("responseBody.%s", fieldPath), a.Expected, actual); result != nil {
			return *result
		}

	default:
		return fail(testName, "Unknown assertion type: %s", a.Type)
	}

	return TestResult{Name: testName, Passed: true}
}

// compareValues compares expected and actual values with precision-safe numeric handling.
func compareValues(testName, label string, expected, actual interface{}) *TestResult {
	// Timestamps are compared as instants: the SDK decodes an RFC 3339 date-time to a
	// time.Time and re-encodes it in its own spelling (no trailing zero fraction), so an
	// equal moment passes and a dropped offset or fraction fails.
	if expInstant, ok := parseInstant(expected); ok {
		if actInstant, ok := parseInstant(actual); ok {
			if !actInstant.Equal(expInstant) {
				r := fail(testName, "Expected %s = %v, got %v", label, expected, actual)
				return &r
			}
			return nil
		}
	}
	switch exp := expected.(type) {
	case json.Number:
		if expInt, err := exp.Int64(); err == nil {
			switch act := actual.(type) {
			case json.Number:
				if actInt, err := act.Int64(); err == nil {
					if actInt != expInt {
						r := fail(testName, "Expected %s = %d, got %d", label, expInt, actInt)
						return &r
					}
					return nil
				}
			case int64:
				if act != expInt {
					r := fail(testName, "Expected %s = %d, got %d", label, expInt, act)
					return &r
				}
				return nil
			case float64:
				if int64(act) != expInt {
					r := fail(testName, "Expected %s = %d, got %v", label, expInt, act)
					return &r
				}
				return nil
			}
		}
		if expFloat, err := exp.Float64(); err == nil {
			switch act := actual.(type) {
			case json.Number:
				if actFloat, err := act.Float64(); err == nil {
					if actFloat != expFloat {
						r := fail(testName, "Expected %s = %v, got %v", label, expFloat, actFloat)
						return &r
					}
					return nil
				}
			case float64:
				if act != expFloat {
					r := fail(testName, "Expected %s = %v, got %v", label, expFloat, act)
					return &r
				}
				return nil
			}
		}
		if fmt.Sprintf("%v", actual) != exp.String() {
			r := fail(testName, "Expected %s = %s, got %v", label, exp.String(), actual)
			return &r
		}
	case float64:
		switch act := actual.(type) {
		case json.Number:
			if actFloat, err := act.Float64(); err == nil {
				if actFloat != exp {
					r := fail(testName, "Expected %s = %v, got %v", label, exp, actFloat)
					return &r
				}
				return nil
			}
		case float64:
			if act != exp {
				r := fail(testName, "Expected %s = %v, got %v", label, exp, act)
				return &r
			}
			return nil
		case int64:
			if float64(act) != exp {
				r := fail(testName, "Expected %s = %v, got %d", label, exp, act)
				return &r
			}
			return nil
		}
	case bool:
		if actual != exp {
			r := fail(testName, "Expected %s = %v, got %v", label, exp, actual)
			return &r
		}
	case string:
		if fmt.Sprintf("%v", actual) != exp {
			r := fail(testName, "Expected %s = %q, got %q", label, exp, actual)
			return &r
		}
	default:
		r := fail(testName, "Unsupported type combination for %s: expected %T, actual %T", label, expected, actual)
		return &r
	}
	return nil
}

// matchFormFields checks a form-encoded body against expected fields; a nil expectation
// asserts the field is absent.
func matchFormFields(body []byte, expected map[string]interface{}) error {
	values, err := url.ParseQuery(string(body))
	if err != nil {
		return fmt.Errorf("request body is not form encoded: %w", err)
	}
	for field, want := range expected {
		switch {
		case want == nil && values.Has(field):
			return fmt.Errorf("expected form field %q to be absent, got %q", field, values.Get(field))
		case want == nil:
		case !values.Has(field):
			return fmt.Errorf("expected form field %q = %v, but it is absent", field, want)
		case values.Get(field) != fmt.Sprint(want):
			return fmt.Errorf("expected form field %q = %v, got %q", field, want, values.Get(field))
		}
	}
	return nil
}

// requestIndex resolves an assertion's request index against the n requests recorded:
// 0-based, negative from the end, the first when there is none.
func requestIndex(index *int, n int) (int, error) {
	i := 0
	if index != nil {
		i = *index
	}
	if i < 0 {
		i += n
	}
	if i < 0 || i >= n {
		return 0, fmt.Errorf("no request %v of the %d recorded", index, n)
	}
	return i, nil
}

// testCase is a prior call as the case executeHEYOperation dispatches.
func (p PriorCall) testCase() TestCase {
	return TestCase{
		Operation:   p.Operation,
		Method:      p.Method,
		Path:        p.Path,
		PathParams:  p.PathParams,
		QueryParams: p.QueryParams,
		RequestBody: p.RequestBody,
	}
}

func fail(testName, format string, args ...interface{}) TestResult {
	return TestResult{
		Name:    testName,
		Passed:  false,
		Message: fmt.Sprintf(format, args...),
	}
}

// lookupJSONPath walks a decoded JSON value by a dot-separated path, using
// integer segments as array indexes. It reports whether the path resolved.
func lookupJSONPath(v interface{}, path string) (interface{}, bool) {
	cur := v
	for _, seg := range strings.Split(path, ".") {
		switch node := cur.(type) {
		case map[string]interface{}:
			next, ok := node[seg]
			if !ok {
				return nil, false
			}
			cur = next
		case []interface{}:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil, false
			}
			cur = node[idx]
		default:
			return nil, false
		}
	}
	return cur, true
}

// toInt safely converts an interface{} (typically from JSON) to int.
func toInt(v interface{}) (int, error) {
	switch n := v.(type) {
	case float64:
		if n != float64(int(n)) {
			return 0, fmt.Errorf("float64 %v is not an integer", n)
		}
		return int(n), nil
	case int:
		return n, nil
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return 0, fmt.Errorf("cannot convert json.Number %q to int: %w", n.String(), err)
		}
		return int(i), nil
	case string:
		i, err := strconv.Atoi(n)
		if err != nil {
			return 0, fmt.Errorf("cannot convert string %q to int: %w", n, err)
		}
		return i, nil
	default:
		return 0, fmt.Errorf("unsupported type %T for integer conversion", v)
	}
}

// extractNextLinkURL parses a Link header to find the URL with rel="next".
// Instead of splitting on commas (which breaks if URLs contain commas), we
// scan for <...> blocks and inspect the following parameters for rel="next".
func extractNextLinkURL(linkHeader string) string {
	remaining := linkHeader
	for len(remaining) > 0 {
		start := strings.Index(remaining, "<")
		if start < 0 {
			break
		}
		end := strings.Index(remaining[start:], ">")
		if end < 0 {
			break
		}
		end += start // adjust to absolute index
		uri := remaining[start+1 : end]

		// Find the parameters after ">", up to the next "<" or end of string
		rest := remaining[end+1:]
		nextLink := strings.Index(rest, "<")
		var params string
		if nextLink >= 0 {
			params = rest[:nextLink]
		} else {
			params = rest
		}

		if strings.Contains(params, `rel="next"`) {
			return uri
		}

		if nextLink >= 0 {
			remaining = rest[nextLink:]
		} else {
			break
		}
	}
	return ""
}

// checkPageMeta reads a responseMeta assertion against a hand-written page's state.
func checkPageMeta(testName string, a Assertion, page pageMeta) TestResult {
	switch a.Path {
	case "totalCount":
		expected, err := toInt(a.Expected)
		if err != nil {
			return fail(testName, "responseMeta.totalCount: %v", err)
		}
		if page.totalCount != expected {
			return fail(testName, "Expected X-Total-Count=%d, got %d", expected, page.totalCount)
		}
	case "nextPage":
		expected, ok := a.Expected.(string)
		if !ok {
			return fail(testName, "responseMeta.nextPage: expected a string, got %T", a.Expected)
		}
		if page.nextPage != expected {
			return fail(testName, "Expected next page %q, got %q", expected, page.nextPage)
		}
	default:
		return fail(testName, "Unknown responseMeta path: %s", a.Path)
	}
	return TestResult{Name: testName, Passed: true}
}

func executeOperation(client *generated.Client, ctx context.Context, tc TestCase) (*http.Response, error) {
	switch tc.Operation {
	// Identity
	case "GetIdentity":
		return client.GetIdentity(ctx)
	case "GetNavigation":
		return client.GetNavigation(ctx)

	// Boxes
	case "ListBoxes":
		return client.ListBoxes(ctx)
	case "GetBox":
		boxId := getInt64Param(tc.PathParams, "boxId")
		return client.GetBox(ctx, boxId, nil)
	case "GetBoxPostingChanges":
		boxId := getInt64Param(tc.PathParams, "boxId")
		params := &generated.GetBoxPostingChangesParams{Since: getStringParam(tc.QueryParams, "since")}
		if version := getStringParam(tc.QueryParams, "v"); version != "" {
			params.V = &version
		}
		if page := getStringParam(tc.QueryParams, "page"); page != "" {
			params.Page = &page
		}
		return client.GetBoxPostingChanges(ctx, boxId, params)
	case "GetImbox":
		return client.GetImbox(ctx, nil)
	case "GetFeedbox":
		return client.GetFeedbox(ctx, nil)
	case "GetTrailbox":
		return client.GetTrailbox(ctx, nil)
	case "GetAsidebox":
		return client.GetAsidebox(ctx, nil)
	case "GetLaterbox":
		return client.GetLaterbox(ctx, nil)
	case "GetBubblebox":
		return client.GetBubblebox(ctx, nil)

	// Topics
	case "RenameTopic":
		return client.RenameTopic(ctx, getInt64Param(tc.PathParams, "topicId"), generated.RenameTopicJSONRequestBody{
			Topic: generated.TopicNamePayload{Name: getStringParam(tc.RequestBody, "name")},
		})
	case "GetTopic":
		topicId := getInt64Param(tc.PathParams, "topicId")
		return client.GetTopic(ctx, topicId)
	case "GetTopicNotificationBell":
		return client.GetTopicNotificationBell(ctx, getInt64Param(tc.PathParams, "topicId"))
	case "EnableTopicNotificationBell":
		return client.EnableTopicNotificationBell(ctx, getInt64Param(tc.PathParams, "topicId"))
	case "DisableTopicNotificationBell":
		return client.DisableTopicNotificationBell(ctx, getInt64Param(tc.PathParams, "topicId"))
	case "GetTopicEntries":
		topicId := getInt64Param(tc.PathParams, "topicId")
		return client.GetTopicEntries(ctx, topicId, nil)
	case "GetTopicCommentAudience":
		return client.GetTopicCommentAudience(ctx, getInt64Param(tc.PathParams, "topicId"))
	case "CreateTopicComment":
		topicId := getInt64Param(tc.PathParams, "topicId")
		body := generated.CreateTopicCommentJSONRequestBody{
			Comment: generated.TopicCommentPayload{Content: getStringParam(tc.RequestBody, "content")},
		}
		return client.CreateTopicComment(ctx, topicId, body)
	case "GetSentTopics":
		return client.GetSentTopics(ctx, nil)
	case "GetSpamTopics":
		return client.GetSpamTopics(ctx, nil)
	case "GetScreenedOutTopics":
		return client.GetScreenedOutTopics(ctx, nil)
	case "GetTrashTopics":
		return client.GetTrashTopics(ctx, nil)
	case "GetEverythingTopics":
		return client.GetEverythingTopics(ctx, nil)
	case "GetCatchall":
		return client.GetCatchall(ctx, getInt64Param(tc.PathParams, "accountId"))
	case "ToggleCatchall":
		return client.ToggleCatchall(ctx, getInt64Param(tc.PathParams, "accountId"))

	case "GetTopicNettings":
		return client.GetTopicNettings(ctx, &generated.GetTopicNettingsParams{
			After: getStringPtrParam(tc.QueryParams, "after"),
		})

	// Messages
	case "GetMessage":
		messageId := getInt64Param(tc.PathParams, "messageId")
		return client.GetMessage(ctx, messageId)
	case "ListMessageAttachments":
		return client.ListMessageAttachments(ctx, getInt64Param(tc.PathParams, "messageId"))
	case "GetMessageAttachment":
		return client.GetMessageAttachment(ctx, getInt64Param(tc.PathParams, "messageId"), getInt32Param(tc.PathParams, "attachment"))
	case "GetMessageAttachmentPage":
		return client.GetMessageAttachmentPage(ctx, getInt64Param(tc.PathParams, "messageId"), getInt32Param(tc.PathParams, "attachment"), getInt32Param(tc.PathParams, "page"))
	case "CreateMessage":
		body := generated.CreateMessageJSONRequestBody{
			Message: generated.MessagePayload{
				Subject: getStringParam(tc.RequestBody, "subject"),
				Content: getStringParam(tc.RequestBody, "content"),
			},
		}
		return client.CreateMessage(ctx, body)
	case "UpdateMessage":
		messageId := getInt64Param(tc.PathParams, "messageId")
		body := generated.UpdateMessageJSONRequestBody{
			Message: generated.MessagePayload{
				Subject: getStringParam(tc.RequestBody, "subject"),
				Content: getStringParam(tc.RequestBody, "content"),
			},
		}
		return client.UpdateMessage(ctx, messageId, body)
	case "DeleteMessage":
		return client.DeleteMessage(ctx, getInt64Param(tc.PathParams, "messageId"))
	case "DownloadMessageOriginal":
		return client.DownloadMessageOriginal(ctx, getInt64Param(tc.PathParams, "messageId"))
	case "GetMessageEdit":
		messageId := getInt64Param(tc.PathParams, "messageId")
		return client.GetMessageEdit(ctx, messageId)
	case "CreateDirectUpload":
		body := generated.CreateDirectUploadJSONRequestBody{
			Blob: generated.DirectUploadBlob{
				Filename:    getStringParam(tc.RequestBody, "filename"),
				ByteSize:    getInt64Param(tc.RequestBody, "byte_size"),
				Checksum:    getStringParam(tc.RequestBody, "checksum"),
				ContentType: getStringParam(tc.RequestBody, "content_type"),
			},
		}
		return client.CreateDirectUpload(ctx, body)
	case "ListDrafts":
		return client.ListDrafts(ctx, nil)
	case "DeleteDraft":
		entryId := getInt64Param(tc.PathParams, "entryId")
		return client.DeleteDraft(ctx, entryId)
	case "NewEntryReply":
		entryId := getInt64Param(tc.PathParams, "entryId")
		return client.NewEntryReply(ctx, entryId)
	case "CreateReply":
		entryId := getInt64Param(tc.PathParams, "entryId")
		body := generated.CreateReplyJSONRequestBody{
			ActingSenderId: getInt64Param(tc.RequestBody, "acting_sender_id"),
			Message: generated.ReplyMessagePayload{
				Subject: getStringParam(tc.RequestBody, "subject"),
				Content: getStringParam(tc.RequestBody, "content"),
			},
		}
		return client.CreateReply(ctx, entryId, body)

	// Contacts
	case "ListContacts":
		return client.ListContacts(ctx, nil)
	case "GetContact":
		contactId := getInt64Param(tc.PathParams, "contactId")
		return client.GetContact(ctx, contactId, &generated.GetContactParams{
			Page: getStringPtrParam(tc.QueryParams, "page"),
		})
	case "ListAddressableContacts":
		return client.ListAddressableContacts(ctx, &generated.ListAddressableContactsParams{
			IncludeSelf: getBoolPtrParam(tc.QueryParams, "include_self"),
		})

	// Calendars
	case "ListCalendars":
		return client.ListCalendars(ctx)
	case "GetCalendarRecordings":
		calendarId := getInt64Param(tc.PathParams, "calendarId")
		params := &generated.GetCalendarRecordingsParams{
			StartsOn: getStringParam(tc.QueryParams, "starts_on"),
			EndsOn:   getStringParam(tc.QueryParams, "ends_on"),
			Page:     getStringPtrParam(tc.QueryParams, "page"),
		}
		return client.GetCalendarRecordings(ctx, calendarId, params)

	// Calendar Todos
	case "CreateCalendarTodo":
		body := generated.CreateCalendarTodoJSONRequestBody{
			CalendarTodo: generated.CalendarTodoPayload{
				Title: getStringParam(tc.RequestBody, "title"),
			},
		}
		return client.CreateCalendarTodo(ctx, body)
	case "CompleteCalendarTodo":
		todoId := getInt64Param(tc.PathParams, "todoId")
		return client.CompleteCalendarTodo(ctx, todoId)
	case "UncompleteCalendarTodo":
		todoId := getInt64Param(tc.PathParams, "todoId")
		return client.UncompleteCalendarTodo(ctx, todoId)
	case "DeleteCalendarTodo":
		todoId := getInt64Param(tc.PathParams, "todoId")
		return client.DeleteCalendarTodo(ctx, todoId)

	// Habits
	case "CompleteHabit":
		day := getStringParam(tc.PathParams, "day")
		habitId := getInt64Param(tc.PathParams, "habitId")
		return client.CompleteHabit(ctx, day, habitId)
	case "UncompleteHabit":
		day := getStringParam(tc.PathParams, "day")
		habitId := getInt64Param(tc.PathParams, "habitId")
		return client.UncompleteHabit(ctx, day, habitId)

	// Time Tracks
	case "GetOngoingTimeTrack":
		return client.GetOngoingTimeTrack(ctx)
	case "StartTimeTrack":
		return client.StartTimeTrack(ctx)
	case "UpdateTimeTrack":
		timeTrackId := getInt64Param(tc.PathParams, "timeTrackId")
		body := generated.UpdateTimeTrackJSONRequestBody{
			CalendarTimeTrack: generated.UpdateTimeTrackPayload{},
		}
		return client.UpdateTimeTrack(ctx, timeTrackId, body)

	// Journal
	case "ListJournalEntries":
		return client.ListJournalEntries(ctx, nil)
	case "GetJournalEntry":
		day := getStringParam(tc.PathParams, "day")
		return client.GetJournalEntry(ctx, day)
	case "UpdateJournalEntry":
		day := getStringParam(tc.PathParams, "day")
		body := generated.UpdateJournalEntryJSONRequestBody{
			CalendarJournalEntry: generated.JournalEntryPayload{
				Content: getStringParam(tc.RequestBody, "body"),
			},
		}
		return client.UpdateJournalEntry(ctx, day, body)

	// Search
	case "GetAdvancedSearchFilters":
		return client.GetAdvancedSearchFilters(ctx)
	case "AdvancedSearch":
		params := &generated.AdvancedSearchParams{}
		if q := getStringParam(tc.QueryParams, "q"); q != "" {
			params.Q = &q
		}
		if from := getStringParam(tc.QueryParams, "refine[from]"); from != "" {
			params.RefineFrom = &from
		}
		return client.AdvancedSearch(ctx, params)

	// Reads that used to be scraped
	case "ListClips":
		return client.ListClips(ctx, nil)
	case "ListSnippets":
		return client.ListSnippets(ctx)
	case "GetWorkflow":
		return client.GetWorkflow(ctx, getInt64Param(tc.PathParams, "workflowId"))
	case "GetWorkflowStage":
		return client.GetWorkflowStage(ctx, getInt64Param(tc.PathParams, "workflowId"), getInt64Param(tc.PathParams, "stageId"))
	case "CreateFolder":
		return client.CreateFolder(ctx, generated.CreateFolderJSONRequestBody{Folder: generated.FolderParams{Name: getStringParam(tc.RequestBody, "name")}})
	case "CreateCollection":
		return client.CreateCollection(ctx, generated.CreateCollectionJSONRequestBody{
			AccountId:  getInt64Param(tc.RequestBody, "account_id"),
			Collection: generated.CollectionParams{Name: getStringParam(tc.RequestBody, "name")},
		})
	case "UpdateSnippet":
		return client.UpdateSnippet(ctx, getInt64Param(tc.PathParams, "snippetId"), generated.UpdateSnippetJSONRequestBody{
			Snippet: generated.OptionalSnippetParams{Name: getStringParam(tc.RequestBody, "name")},
		})
	case "ListWorldLists":
		return client.ListWorldLists(ctx)
	case "GetWorldList":
		params := &generated.GetWorldListParams{}
		if _, ok := tc.QueryParams["page"]; ok {
			page := getStringParam(tc.QueryParams, "page")
			params.Page = &page
		}
		return client.GetWorldList(ctx, getStringParam(tc.PathParams, "listId"), params)
	case "GetWorldPost":
		return client.GetWorldPost(ctx, getStringParam(tc.PathParams, "postToken"))
	case "GetWorldPostEdit":
		return client.GetWorldPostEdit(ctx, getStringParam(tc.PathParams, "postToken"))
	case "UpdateWorldPost":
		return client.UpdateWorldPost(ctx, getStringParam(tc.PathParams, "postToken"), generated.UpdateWorldPostJSONRequestBody{
			WorldPost: generated.WorldPostParams{Subject: getStringParam(tc.RequestBody, "subject")},
		})
	case "DeleteWorldPost":
		return client.DeleteWorldPost(ctx, getStringParam(tc.PathParams, "postToken"))
	case "CreateWorldPostPin":
		return client.CreateWorldPostPin(ctx, getStringParam(tc.PathParams, "postToken"))
	case "DeleteWorldPostPin":
		return client.DeleteWorldPostPin(ctx, getStringParam(tc.PathParams, "postToken"))
	case "DeleteSnippet":
		return client.DeleteSnippet(ctx, getInt64Param(tc.PathParams, "snippetId"))
	case "DeleteTopicCollecting":
		return client.DeleteTopicCollecting(ctx, getInt64Param(tc.PathParams, "topicId"),
			&generated.DeleteTopicCollectingParams{CollectionId: getInt64Param(tc.QueryParams, "collection_id")})
	case "DeleteClip":
		return client.DeleteClip(ctx, getInt64Param(tc.PathParams, "clipId"))
	case "CreateSnippet":
		return client.CreateSnippet(ctx, generated.CreateSnippetJSONRequestBody{Snippet: generated.SnippetParams{
			Name: getStringParam(tc.RequestBody, "name"), Content: getStringParam(tc.RequestBody, "content"),
		}})
	case "CreateTopicCollecting":
		return client.CreateTopicCollecting(ctx, getInt64Param(tc.PathParams, "topicId"),
			&generated.CreateTopicCollectingParams{CollectionId: getInt64Param(tc.QueryParams, "collection_id")})
	case "CreateClip":
		return client.CreateClip(ctx, generated.CreateClipJSONRequestBody{Clip: generated.ClipParams{
			EntryId: getInt64Param(tc.RequestBody, "entry_id"), Content: getStringParam(tc.RequestBody, "content"),
		}})
	case "CreateWorkflowStaging":
		return client.CreateWorkflowStaging(
			ctx,
			getInt64Param(tc.PathParams, "topicId"),
			getInt64Param(tc.PathParams, "workflowId"),
			generated.CreateWorkflowStagingJSONRequestBody{},
		)
	case "UpdateWorkflow":
		body := generated.UpdateWorkflowJSONRequestBody{Workflow: generated.WorkflowParams{Name: getStringParam(tc.RequestBody, "name")}}
		return client.UpdateWorkflow(ctx, getInt64Param(tc.PathParams, "workflowId"), body)
	case "UpdateWorkflowStage":
		body := generated.UpdateWorkflowStageJSONRequestBody{WorkflowStage: generated.WorkflowStageParams{Name: getStringParam(tc.RequestBody, "name")}}
		return client.UpdateWorkflowStage(ctx, getInt64Param(tc.PathParams, "workflowId"), getInt64Param(tc.PathParams, "stageId"), body)
	case "CreateWorkflowStage":
		return client.CreateWorkflowStage(ctx, getInt64Param(tc.PathParams, "workflowId"), generated.CreateWorkflowStageJSONRequestBody{})
	case "DeleteWorkflowStaging":
		return client.DeleteWorkflowStaging(ctx, getInt64Param(tc.PathParams, "topicId"), getInt64Param(tc.PathParams, "workflowId"))
	case "MoveWorkflowStaging":
		body := generated.MoveWorkflowStagingJSONRequestBody{
			WorkflowStaging: generated.WorkflowStagingPayload{
				WorkflowStageId: getInt64Param(tc.RequestBody, "workflow_stage_id"),
			},
		}
		return client.MoveWorkflowStaging(
			ctx,
			getInt64Param(tc.PathParams, "topicId"),
			getInt64Param(tc.PathParams, "workflowId"),
			body,
		)
	case "ListTimeTracks":
		return client.ListTimeTracks(ctx, nil)
	case "ListTimeTrackCategories":
		return client.ListTimeTrackCategories(ctx)
	case "GetTopicPublication":
		return client.GetTopicPublication(ctx, getInt64Param(tc.PathParams, "topicId"))

	// Postings
	case "MarkPostingsSeen":
		body := generated.MarkPostingsSeenJSONRequestBody{
			PostingIds: getInt64SliceParam(tc.RequestBody, "posting_ids"),
		}
		return client.MarkPostingsSeen(ctx, body)
	case "MarkPostingsUnseen":
		body := generated.MarkPostingsUnseenJSONRequestBody{
			PostingIds: getInt64SliceParam(tc.RequestBody, "posting_ids"),
		}
		return client.MarkPostingsUnseen(ctx, body)
	case "MovePostings":
		body := generated.MovePostingsJSONRequestBody{
			PostingIds: getInt64SliceParam(tc.RequestBody, "posting_ids"),
			BoxId:      getInt64Param(tc.RequestBody, "box_id"),
		}
		return client.MovePostings(ctx, body)
	case "TrashPostings":
		body := generated.TrashPostingsJSONRequestBody{
			PostingIds: getInt64SliceParam(tc.RequestBody, "posting_ids"),
		}
		return client.TrashPostings(ctx, body)
	case "MutePostings":
		body := generated.MutePostingsJSONRequestBody{
			PostingIds: getInt64SliceParam(tc.RequestBody, "posting_ids"),
		}
		return client.MutePostings(ctx, body)
	case "UnmutePostings":
		params := &generated.UnmutePostingsParams{PostingIds: getStringParam(tc.QueryParams, "posting_ids")}
		return client.UnmutePostings(ctx, params)
	case "GetBundleUnseenPostings":
		postingId := getInt64Param(tc.PathParams, "postingId")
		params := &generated.GetBundleUnseenPostingsParams{
			Page: getStringPtrParam(tc.QueryParams, "page"),
		}
		return client.GetBundleUnseenPostings(ctx, postingId, params)
	case "MarkPostingsSpam":
		body := generated.MarkPostingsSpamJSONRequestBody{
			PostingIds: getInt64SliceParam(tc.RequestBody, "posting_ids"),
		}
		return client.MarkPostingsSpam(ctx, body)
	case "AddPostingsToBoxGroup":
		body := generated.AddPostingsToBoxGroupJSONRequestBody{
			PostingIds: getInt64SliceParam(tc.RequestBody, "posting_ids"),
			BoxId:      getInt64Param(tc.RequestBody, "box_id"),
			BoxGroupId: getInt64Param(tc.RequestBody, "box_group_id"),
		}
		return client.AddPostingsToBoxGroup(ctx, body)
	case "RemovePostingsFromBoxGroup":
		params := &generated.RemovePostingsFromBoxGroupParams{PostingIds: getStringParam(tc.QueryParams, "posting_ids")}
		return client.RemovePostingsFromBoxGroup(ctx, params)
	case "FilePostings":
		body := generated.FilePostingsJSONRequestBody{
			PostingIds: getInt64SliceParam(tc.RequestBody, "posting_ids"),
			FolderId:   getInt64Param(tc.RequestBody, "folder_id"),
		}
		return client.FilePostings(ctx, body)
	case "UnfilePostings":
		params := &generated.UnfilePostingsParams{
			PostingIds: getStringParam(tc.QueryParams, "posting_ids"),
		}
		if _, ok := tc.QueryParams["folder_id"]; ok {
			folderID := getInt64Param(tc.QueryParams, "folder_id")
			params.FolderId = &folderID
		}
		return client.UnfilePostings(ctx, params)
	case "CreateFolderForPostings":
		body := generated.CreateFolderForPostingsJSONRequestBody{
			PostingIds: getInt64SliceParam(tc.RequestBody, "posting_ids"),
			Folder:     generated.FolderPayload{Name: getStringParam(tc.RequestBody, "name")},
		}
		return client.CreateFolderForPostings(ctx, body)
	case "CancelPostingsBubbleUp":
		params := &generated.CancelPostingsBubbleUpParams{PostingIds: getStringParam(tc.QueryParams, "posting_ids")}
		return client.CancelPostingsBubbleUp(ctx, params)
	case "SchedulePostingsBubbleUp":
		body := generated.SchedulePostingsBubbleUpJSONRequestBody{
			PostingIds: getInt64SliceParam(tc.RequestBody, "posting_ids"),
			Slot:       getStringParam(tc.RequestBody, "slot"),
			Date:       getStringParam(tc.RequestBody, "date"),
		}
		return client.SchedulePostingsBubbleUp(ctx, body)
	case "BubbleUpPostingsNow":
		body := generated.BubbleUpPostingsNowJSONRequestBody{
			PostingIds: getInt64SliceParam(tc.RequestBody, "posting_ids"),
		}
		return client.BubbleUpPostingsNow(ctx, body)

	// Topic status and moves
	case "TrashTopic":
		topicId := getInt64Param(tc.PathParams, "topicId")
		params := &generated.TrashTopicParams{}
		if _, ok := tc.QueryParams["confirm_destroy"]; ok {
			confirm := getStringParam(tc.QueryParams, "confirm_destroy")
			params.ConfirmDestroy = &confirm
		}
		return client.TrashTopic(ctx, topicId, params)
	case "RestoreTopic":
		topicId := getInt64Param(tc.PathParams, "topicId")
		return client.RestoreTopic(ctx, topicId)
	case "UndoTopicSend":
		topicId := getInt64Param(tc.PathParams, "topicId")
		return client.UndoTopicSend(ctx, topicId)
	case "MarkTopicHam":
		topicId := getInt64Param(tc.PathParams, "topicId")
		return client.MarkTopicHam(ctx, topicId)
	case "EmptyTrash":
		return client.EmptyTrash(ctx)
	case "DeleteSpamTopic":
		return client.DeleteSpamTopic(ctx, getInt64Param(tc.PathParams, "topicId"))
	case "EmptySpam":
		return client.EmptySpam(ctx)
	case "EraseScreenedOut":
		return client.EraseScreenedOut(ctx)
	case "JoinSpamCorps":
		return client.JoinSpamCorps(ctx)
	case "GetAccountBilling":
		return client.GetAccountBilling(ctx, getInt64Param(tc.PathParams, "accountId"))
	case "GetAccountInvoice":
		return client.GetAccountInvoice(ctx, getInt64Param(tc.PathParams, "accountId"), getInt64Param(tc.PathParams, "invoiceId"))
	case "CreateAccountCancellation":
		return client.CreateAccountCancellation(ctx, getInt64Param(tc.PathParams, "accountId"))

	// Account lifecycle
	case "GetAccountPaidStatus":
		return client.GetAccountPaidStatus(ctx, getInt64Param(tc.PathParams, "accountId"))
	case "ListAccountExports":
		return client.ListAccountExports(ctx, getInt64Param(tc.PathParams, "accountId"))
	case "CreateAccountExport":
		return client.CreateAccountExport(ctx, getInt64Param(tc.PathParams, "accountId"),
			generated.CreateAccountExportJSONRequestBody{Kind: getStringParam(tc.RequestBody, "kind")})
	case "GetAccountExportDownload":
		return client.GetAccountExportDownload(ctx, getInt64Param(tc.PathParams, "accountId"), getInt64Param(tc.PathParams, "exportId"))
	case "GetAccountFamilyInvitation":
		return client.GetAccountFamilyInvitation(ctx, getInt64Param(tc.PathParams, "accountId"))
	case "CreateAccountFamilyInvitationAcceptance":
		return client.CreateAccountFamilyInvitationAcceptance(ctx, getInt64Param(tc.PathParams, "accountId"),
			generated.CreateAccountFamilyInvitationAcceptanceJSONRequestBody{InvitationId: getInt64Param(tc.RequestBody, "invitation_id")})
	case "GetClosedAccount":
		return client.GetClosedAccount(ctx, getInt64Param(tc.PathParams, "accountId"))
	case "CreateAccountDeletion":
		return client.CreateAccountDeletion(ctx, getInt64Param(tc.PathParams, "accountId"),
			generated.CreateAccountDeletionJSONRequestBody{ConfirmationPhrase: getStringParam(tc.RequestBody, "confirmation_phrase")})

	// Devices
	case "CreateDevice":
		return client.CreateDevice(ctx, generated.CreateDeviceJSONRequestBody{Device: generated.CreateDevicePayload{
			Token:    getStringParam(tc.RequestBody, "token"),
			Platform: getStringParam(tc.RequestBody, "platform"),
			Name:     getStringParam(tc.RequestBody, "name"),
			Silent:   getBoolPtrParam(tc.RequestBody, "silent"),
			App:      getStringParam(tc.RequestBody, "app"),
		}})
	case "UpdateDevice":
		return client.UpdateDevice(ctx, getStringParam(tc.PathParams, "deviceId"), generated.UpdateDeviceJSONRequestBody{Device: generated.UpdateDevicePayload{
			Token:    getStringParam(tc.RequestBody, "token"),
			Platform: getStringParam(tc.RequestBody, "platform"),
			Name:     getStringParam(tc.RequestBody, "name"),
			Silent:   getBoolPtrParam(tc.RequestBody, "silent"),
			App:      getStringParam(tc.RequestBody, "app"),
		}})
	case "DestroyDevice":
		return client.DestroyDevice(ctx, getStringParam(tc.PathParams, "deviceId"))
	case "CreateSudoSession":
		return client.CreateSudoSession(ctx, generated.CreateSudoSessionJSONRequestBody{Password: getStringParam(tc.RequestBody, "password")})
	case "GetAccountFamily":
		return client.GetAccountFamily(ctx, getInt64Param(tc.PathParams, "accountId"))
	case "GetStorefrontLocation":
		return client.GetStorefrontLocation(ctx, getInt64Param(tc.PathParams, "userId"))
	case "ListEntryIcalEvents":
		params := &generated.ListEntryIcalEventsParams{Page: getStringPtrParam(tc.QueryParams, "page")}
		if _, ok := tc.QueryParams["recently_selected_calendar_id"]; ok {
			calendarID := getInt64Param(tc.QueryParams, "recently_selected_calendar_id")
			params.RecentlySelectedCalendarId = &calendarID
		}
		return client.ListEntryIcalEvents(ctx, getInt64Param(tc.PathParams, "entryId"), params)
	case "CreateContactNoteTyping":
		return client.CreateContactNoteTyping(ctx, getInt64Param(tc.PathParams, "contactId"))
	case "SendEntryAgain":
		return client.SendEntryAgain(ctx, getInt64Param(tc.PathParams, "entryId"))
	case "LeaveSpamCorps":
		return client.LeaveSpamCorps(ctx)
	case "MoveTopic":
		topicId := getInt64Param(tc.PathParams, "topicId")
		body := generated.MoveTopicJSONRequestBody{BoxId: getInt64Param(tc.RequestBody, "box_id")}
		return client.MoveTopic(ctx, topicId, body)

	// Entry status and forwards
	case "MarkEntrySpam":
		entryId := getInt64Param(tc.PathParams, "entryId")
		return client.MarkEntrySpam(ctx, entryId)
	case "RestoreEntry":
		entryId := getInt64Param(tc.PathParams, "entryId")
		return client.RestoreEntry(ctx, entryId)
	case "ReplyToCalendarEvent":
		return client.ReplyToCalendarEvent(ctx, getInt64Param(tc.PathParams, "eventId"), generated.ReplyToCalendarEventJSONRequestBody{
			CalendarEventOutboundReply: calendarEventReply(tc.RequestBody),
		})
	case "GetBoxGlance":
		return client.GetBoxGlance(ctx, getInt64Param(tc.PathParams, "boxId"))
	case "RecordBoxGlance":
		return client.RecordBoxGlance(ctx, getInt64Param(tc.PathParams, "boxId"))
	case "CreateIcalFileUpload":
		return client.CreateIcalFileUpload(ctx, generated.CreateIcalFileUploadJSONRequestBody{
			CalendarIcalUploadFile: icalFileUpload(tc.RequestBody),
		})
	case "ListAttendableContacts":
		return client.ListAttendableContacts(ctx, &generated.ListAttendableContactsParams{
			IncludeSelf: getBoolPtrParam(tc.QueryParams, "include_self"),
		})
	case "ListContactAttachments":
		return client.ListContactAttachments(ctx, getInt64Param(tc.PathParams, "contactId"),
			&generated.ListContactAttachmentsParams{Page: getStringPtrParam(tc.QueryParams, "page")})
	case "ListDomainAttachments":
		return client.ListDomainAttachments(ctx, getInt64Param(tc.PathParams, "domainId"),
			&generated.ListDomainAttachmentsParams{Page: getStringPtrParam(tc.QueryParams, "page")})
	case "ListContactEmailsFrom":
		return client.ListContactEmailsFrom(ctx, getInt64Param(tc.PathParams, "contactId"),
			&generated.ListContactEmailsFromParams{Page: getStringPtrParam(tc.QueryParams, "page")})
	case "ListContactEmailsTo":
		return client.ListContactEmailsTo(ctx, getInt64Param(tc.PathParams, "contactId"),
			&generated.ListContactEmailsToParams{Page: getStringPtrParam(tc.QueryParams, "page")})
	case "ReplyToEntryIcalEvent":
		return client.ReplyToEntryIcalEvent(ctx, getInt64Param(tc.PathParams, "entryId"), getInt64Param(tc.PathParams, "icalEventId"),
			generated.ReplyToEntryIcalEventJSONRequestBody{CalendarEventOutboundReply: entryIcalEventReply(tc.RequestBody)})
	case "SyncEntryIcalEvent":
		params := &generated.SyncEntryIcalEventParams{}
		if _, ok := tc.QueryParams["calendar_id"]; ok {
			calendarID := getInt64Param(tc.QueryParams, "calendar_id")
			params.CalendarId = &calendarID
		}
		return client.SyncEntryIcalEvent(ctx, getInt64Param(tc.PathParams, "entryId"), getInt64Param(tc.PathParams, "icalEventId"), params)
	case "NewEntryForward":
		entryId := getInt64Param(tc.PathParams, "entryId")
		return client.NewEntryForward(ctx, entryId)

	// Bulk reply
	case "NewBulkReply":
		return client.NewBulkReply(ctx, &generated.NewBulkReplyParams{
			PostingIds: getStringParam(tc.QueryParams, "posting_ids"),
		})
	case "CreateBulkReply":
		body := generated.CreateBulkReplyJSONRequestBody{
			EntryIds: getInt64SliceParam(tc.RequestBody, "entry_ids"),
			Message:  generated.BulkReplyMessagePayload{Content: getStringParam(tc.RequestBody, "content")},
		}
		return client.CreateBulkReply(ctx, body)

	// Contact bundles and screening
	case "BundleContact":
		contactId := getInt64Param(tc.PathParams, "contactId")
		return client.BundleContact(ctx, contactId)
	case "UnbundleContact":
		contactId := getInt64Param(tc.PathParams, "contactId")
		return client.UnbundleContact(ctx, contactId)
	case "UpdateContactClearance":
		contactId := getInt64Param(tc.PathParams, "contactId")
		body := generated.UpdateContactClearanceJSONRequestBody{Status: getStringParam(tc.RequestBody, "status")}
		return client.UpdateContactClearance(ctx, contactId, body)
	case "GetClearances":
		return client.GetClearances(ctx, &generated.GetClearancesParams{})
	case "UpdateClearance":
		clearanceId := getInt64Param(tc.PathParams, "clearanceId")
		body := generated.UpdateClearanceJSONRequestBody{Status: getStringParam(tc.RequestBody, "status")}
		return client.UpdateClearance(ctx, clearanceId, body)
	case "BulkUpdateClearances":
		body := generated.BulkUpdateClearancesJSONRequestBody{
			Ids:    getStringParam(tc.RequestBody, "ids"),
			Status: getStringParam(tc.RequestBody, "status"),
		}
		return client.BulkUpdateClearances(ctx, body)
	case "PuntClearances":
		return client.PuntClearances(ctx)
	case "GetMyClearances":
		return client.GetMyClearances(ctx, &generated.GetMyClearancesParams{})
	case "UpdateMyClearance":
		clearanceId := getInt64Param(tc.PathParams, "clearanceId")
		body := generated.UpdateMyClearanceJSONRequestBody{Status: getStringParam(tc.RequestBody, "status")}
		return client.UpdateMyClearance(ctx, clearanceId, body)

	// Contact writing and notes
	case "CreateContact":
		return client.CreateContact(ctx, generated.CreateContactRequestContent{
			ActingUserId: getInt64Param(tc.RequestBody, "acting_user_id"),
			Contact:      contactBody(tc).Contact,
		})
	case "UpdateContact":
		contactId := getInt64Param(tc.PathParams, "contactId")
		return client.UpdateContact(ctx, contactId, contactBody(tc))
	case "HideContact":
		contactId := getInt64Param(tc.PathParams, "contactId")
		return client.HideContact(ctx, contactId)
	case "RevealContact":
		contactId := getInt64Param(tc.PathParams, "contactId")
		return client.RevealContact(ctx, contactId)
	case "UpdateContactAvatar":
		contactId := getInt64Param(tc.PathParams, "contactId")
		body := generated.UpdateContactAvatarJSONRequestBody{
			Contact: generated.ContactAvatarPayload{UploadedAvatar: getStringParam(tc.RequestBody, "uploaded_avatar")},
		}
		return client.UpdateContactAvatar(ctx, contactId, body)
	case "DeleteContactAvatar":
		contactId := getInt64Param(tc.PathParams, "contactId")
		return client.DeleteContactAvatar(ctx, contactId)
	case "GetContactNote":
		contactId := getInt64Param(tc.PathParams, "contactId")
		return client.GetContactNote(ctx, contactId)
	case "MergeContacts":
		contactId := getInt64Param(tc.PathParams, "contactId")
		body := generated.MergeContactsJSONRequestBody{MergingContactIds: getInt64SliceParam(tc.RequestBody, "merging_contact_ids")}
		return client.MergeContacts(ctx, contactId, body)
	case "GetContactImport":
		return client.GetContactImport(ctx, getInt64Param(tc.PathParams, "importId"))
	case "UpdateContactNote":
		contactId := getInt64Param(tc.PathParams, "contactId")
		body := generated.UpdateContactNoteJSONRequestBody{
			Contact: generated.ContactNotePayload{Note: getStringParam(tc.RequestBody, "note")},
		}
		return client.UpdateContactNote(ctx, contactId, body)
	case "DeleteContactNote":
		contactId := getInt64Param(tc.PathParams, "contactId")
		return client.DeleteContactNote(ctx, contactId)

	// Box designations, groups and observation
	case "CreateBoxDesignation":
		boxId := getInt64Param(tc.PathParams, "boxId")
		body := generated.CreateBoxDesignationJSONRequestBody{ContactId: getInt64Param(tc.RequestBody, "contact_id")}
		return client.CreateBoxDesignation(ctx, boxId, body)
	case "DeleteBoxDesignation":
		boxId := getInt64Param(tc.PathParams, "boxId")
		designationId := getInt64Param(tc.PathParams, "designationId")
		return client.DeleteBoxDesignation(ctx, boxId, designationId)
	case "ListBoxGroups":
		boxId := getInt64Param(tc.PathParams, "boxId")
		return client.ListBoxGroups(ctx, boxId)
	case "GetBoxGroup":
		boxId := getInt64Param(tc.PathParams, "boxId")
		groupId := getInt64Param(tc.PathParams, "groupId")
		return client.GetBoxGroup(ctx, boxId, groupId, nil)
	case "CreateBoxGroup":
		boxId := getInt64Param(tc.PathParams, "boxId")
		body := generated.CreateBoxGroupJSONRequestBody{
			PostingIds: getInt64SliceParam(tc.RequestBody, "posting_ids"),
		}
		return client.CreateBoxGroup(ctx, boxId, body)
	case "DeleteBoxGroup":
		boxId := getInt64Param(tc.PathParams, "boxId")
		groupId := getInt64Param(tc.PathParams, "groupId")
		return client.DeleteBoxGroup(ctx, boxId, groupId)
	case "MarkBoxSeen":
		boxId := getInt64Param(tc.PathParams, "boxId")
		return client.MarkBoxSeen(ctx, boxId)

	// Folders
	case "GetFolder":
		folderId := getInt64Param(tc.PathParams, "folderId")
		return client.GetFolder(ctx, folderId, nil)

	// Collections
	case "ListCollections":
		return client.ListCollections(ctx)
	case "GetCollection":
		collectionId := getInt64Param(tc.PathParams, "collectionId")
		params := &generated.GetCollectionParams{}
		if _, ok := tc.QueryParams["page"]; ok {
			page := getStringParam(tc.QueryParams, "page")
			params.Page = &page
		}
		return client.GetCollection(ctx, collectionId, params)
	case "UpdateCollection":
		collectionId := getInt64Param(tc.PathParams, "collectionId")
		body := generated.UpdateCollectionJSONRequestBody{
			Collection: generated.CollectionPayload{
				Name:    getStringParam(tc.RequestBody, "name"),
				Summary: getStringParam(tc.RequestBody, "summary"),
			},
		}
		return client.UpdateCollection(ctx, collectionId, body)

	// Stickies
	case "ListStickies":
		params := &generated.ListStickiesParams{}
		if _, ok := tc.QueryParams["limit"]; ok {
			limit := getInt32Param(tc.QueryParams, "limit")
			params.Limit = &limit
		}
		return client.ListStickies(ctx, params)
	case "CreateSticky":
		return client.CreateSticky(ctx, stickyBody(tc))
	case "UpdateSticky":
		stickyId := getInt64Param(tc.PathParams, "stickyId")
		return client.UpdateSticky(ctx, stickyId, stickyBody(tc))
	case "DeleteCollection":
		return client.DeleteCollection(ctx, getInt64Param(tc.PathParams, "collectionId"))
	case "DeleteSticky":
		stickyId := getInt64Param(tc.PathParams, "stickyId")
		return client.DeleteSticky(ctx, stickyId)
	case "MoveSticky":
		body := generated.MoveStickyJSONRequestBody{
			Id:       getInt64Param(tc.RequestBody, "id"),
			Position: getInt32Param(tc.RequestBody, "position"),
		}
		return client.MoveSticky(ctx, body)

	// Time track writes
	case "CreateTimeTrack":
		body := generated.CreateTimeTrackJSONRequestBody{
			StartsAt:      getTimeParam(tc.RequestBody, "starts_at"),
			EndsAt:        getTimeParam(tc.RequestBody, "ends_at"),
			CategoryTitle: getStringParam(tc.RequestBody, "category_title"),
			Notes:         getStringParam(tc.RequestBody, "notes"),
		}
		return client.CreateTimeTrack(ctx, body)
	case "DeleteTimeTrack":
		timeTrackId := getInt64Param(tc.PathParams, "timeTrackId")
		return client.DeleteTimeTrack(ctx, timeTrackId)

	// Habit CRUD
	case "CreateHabit":
		return client.CreateHabit(ctx, habitBody(tc))
	case "UpdateHabit":
		habitId := getInt64Param(tc.PathParams, "habitId")
		return client.UpdateHabit(ctx, habitId, habitBody(tc))
	case "DeleteHabit":
		habitId := getInt64Param(tc.PathParams, "habitId")
		return client.DeleteHabit(ctx, habitId)
	case "StopHabit":
		habitId := getInt64Param(tc.PathParams, "habitId")
		return client.StopHabit(ctx, habitId)
	case "ResumeHabit":
		habitId := getInt64Param(tc.PathParams, "habitId")
		return client.ResumeHabit(ctx, habitId)

	default:
		return nil, fmt.Errorf("unknown operation: %s", tc.Operation)
	}
}

// executeHEYOperation runs a HEY-layer operation. A read hands back what it parsed so a
// responseBody assertion can see it; a mutation hands back nil.
func executeHEYOperation(client *hey.Client, ctx context.Context, tc TestCase) (interface{}, error) {
	switch tc.Operation {
	case "DeleteMessage":
		return nil, client.Messages().Delete(ctx, getInt64Param(tc.PathParams, "messageId"))
	case "DownloadMessageOriginal":
		_, err := client.Messages().DownloadOriginal(ctx, getInt64Param(tc.PathParams, "messageId"), io.Discard)
		return nil, err
	case "GetAccountInvoice":
		return client.Accounts().GetInvoiceURL(ctx, getInt64Param(tc.PathParams, "accountId"), getInt64Param(tc.PathParams, "invoiceId"))
	case "GetClosedAccount":
		return client.Accounts().GetClosed(ctx, getInt64Param(tc.PathParams, "accountId"))
	case "RenameTopic":
		return nil, client.Topics().Rename(ctx, getInt64Param(tc.PathParams, "topicId"), getStringParam(tc.RequestBody, "name"))
	case "UpdateDefaultSender":
		// A null contact_id is the last used address, sent as an explicit null.
		var contactID *int64
		if tc.RequestBody["contact_id"] != nil {
			id := getInt64Param(tc.RequestBody, "contact_id")
			contactID = &id
		}
		return nil, client.Identity().UpdateDefaultSender(ctx, contactID)
	case "DeleteCollection":
		return nil, client.Collections().Delete(ctx, getInt64Param(tc.PathParams, "collectionId"))
	case "CreateFolder":
		return client.Folders().Create(ctx, getStringParam(tc.RequestBody, "name"))
	case "CreateCollection":
		return client.Collections().Create(ctx, hey.CreateCollectionParams{
			Name: getStringParam(tc.RequestBody, "name"), AccountID: getInt64Param(tc.RequestBody, "account_id"),
		})
	case "UpdateSnippet":
		return nil, client.Snippets().UpdateWithParams(ctx, getInt64Param(tc.PathParams, "snippetId"), hey.UpdateSnippetParams{
			Name: getStringParam(tc.RequestBody, "name"), Content: getStringParam(tc.RequestBody, "content"),
			ClearContent: clearsParam(tc.RequestBody, "content"),
		})
	// The update-clears cases: a member the case sends as "" goes through its Clear flag.
	case "UpdateCollection":
		return nil, client.Collections().Update(ctx, getInt64Param(tc.PathParams, "collectionId"), hey.UpdateCollectionParams{
			Name: getStringParam(tc.RequestBody, "name"), Summary: getStringParam(tc.RequestBody, "summary"),
			ClearSummary: clearsParam(tc.RequestBody, "summary"),
		})
	case "UpdateWorldPost":
		return nil, client.World().UpdateWithParams(ctx, getStringParam(tc.PathParams, "postToken"), hey.UpdateWorldPostParams{
			Subject: getStringParam(tc.RequestBody, "subject"), Content: getStringParam(tc.RequestBody, "content"),
			ClearSubject: clearsParam(tc.RequestBody, "subject"), ClearContent: clearsParam(tc.RequestBody, "content"),
		})
	case "UpdateSticky":
		return client.Stickies().UpdateWithParams(ctx, getInt64Param(tc.PathParams, "stickyId"), hey.UpdateStickyParams{
			Body: getStringParam(tc.RequestBody, "body"), Size: getStringParam(tc.RequestBody, "size"),
			ClearBody: clearsParam(tc.RequestBody, "body"),
		})
	case "GetOngoingTimeTrack":
		// The HEY client answers the 404 as no ongoing track (ADR-004).
		return client.TimeTracks().GetOngoing(ctx)
	case "UpdateTimeTrack":
		return client.TimeTracks().UpdateWithParams(ctx, getInt64Param(tc.PathParams, "timeTrackId"), hey.UpdateTimeTrackParams{
			Changes:    generated.UpdateTimeTrackPayload{Notes: getStringParam(tc.RequestBody, "notes")},
			ClearNotes: clearsParam(tc.RequestBody, "notes"),
		})
	case "UpdateDevice":
		return nil, client.Devices().UpdateWithParams(ctx, getStringParam(tc.PathParams, "deviceId"), hey.UpdateDeviceParams{
			Changes: generated.UpdateDevicePayload{
				Token: getStringParam(tc.RequestBody, "token"), Name: getStringParam(tc.RequestBody, "name"),
			},
			ClearName: clearsParam(tc.RequestBody, "name"),
		})
	case "DeleteSnippet":
		return nil, client.Snippets().Delete(ctx, getInt64Param(tc.PathParams, "snippetId"))
	case "DeleteTopicCollecting":
		return nil, client.Collections().RemoveTopic(ctx, getInt64Param(tc.PathParams, "topicId"), getInt64Param(tc.QueryParams, "collection_id"))
	case "DeleteClip":
		return nil, client.Clips().Delete(ctx, getInt64Param(tc.PathParams, "clipId"))
	case "CreateSnippet":
		return client.Snippets().Create(ctx, getStringParam(tc.RequestBody, "name"), getStringParam(tc.RequestBody, "content"))
	case "CreateTopicCollecting":
		return nil, client.Collections().AddTopic(ctx, getInt64Param(tc.PathParams, "topicId"), getInt64Param(tc.QueryParams, "collection_id"))
	case "CreateClip":
		return client.Clips().Create(ctx, getInt64Param(tc.RequestBody, "entry_id"), getStringParam(tc.RequestBody, "content"))
	case "UpdateWorkflow":
		return nil, client.Workflows().Update(ctx, getInt64Param(tc.PathParams, "workflowId"), getStringParam(tc.RequestBody, "name"))
	case "UndoSend":
		// The entry HEY called back, as the other runners answer it: null when the redirect
		// named none, which Go's wrapper answers as 0.
		entryID, err := client.Topics().UndoSend(ctx, getInt64Param(tc.PathParams, "topicId"))
		if err != nil {
			return nil, err
		}
		if entryID == 0 {
			return map[string]any{"entry_id": nil}, nil
		}
		return map[string]any{"entry_id": entryID}, nil
	case "RestoreEntry":
		return nil, client.Entries().Restore(ctx, getInt64Param(tc.PathParams, "entryId"))
	case "GetIdentity":
		return client.Identity().GetIdentity(ctx)
	case "CreateHabit":
		return client.Habits().Create(ctx, hey.HabitParams{
			Name:  getStringParam(tc.RequestBody, "name"),
			Icon:  getStringParam(tc.RequestBody, "icon"),
			Color: getStringParam(tc.RequestBody, "color"),
			Days:  getInt32SliceParam(tc.RequestBody, "days"),
		})
	case "CompleteHabit":
		return client.Habits().Complete(ctx, getStringParam(tc.PathParams, "day"), getInt64Param(tc.PathParams, "habitId"))
	case "CreateMessage":
		return client.Messages().Send(ctx, hey.MessageContent{
			ActingSenderID: getInt64Param(tc.RequestBody, "acting_sender_id"),
			Subject:        getStringParam(tc.RequestBody, "subject"),
			Content:        getStringParam(tc.RequestBody, "content"),
			To:             getStringSliceParam(tc.RequestBody, "to"),
			CC:             getStringSliceParam(tc.RequestBody, "cc"),
			BCC:            getStringSliceParam(tc.RequestBody, "bcc"),
		})
	case "GetCalendarDay":
		return client.CalendarPeriods().Day(ctx, getStringParam(tc.PathParams, "day"))
	case "GetCalendarWeek":
		return client.CalendarPeriods().Week(ctx, getStringParam(tc.PathParams, "week"))
	case "ListCalendars":
		return client.Calendars().List(ctx)
	case "GetCalendarRecordings":
		return client.Calendars().GetRecordings(ctx, getInt64Param(tc.PathParams, "calendarId"), &generated.GetCalendarRecordingsParams{
			StartsOn: getStringParam(tc.QueryParams, "starts_on"),
			EndsOn:   getStringParam(tc.QueryParams, "ends_on"),
			Page:     getStringPtrParam(tc.QueryParams, "page"),
		})
	case "CreateCalendarTodo":
		return client.CalendarTodos().Create(ctx, getStringParam(tc.RequestBody, "title"), getStringParam(tc.RequestBody, "starts_at"))
	case "ListBoxes":
		return client.Boxes().List(ctx)
	case "GetCollection":
		return client.Collections().GetPage(ctx, getInt64Param(tc.PathParams, "collectionId"), nil)
	case "GetWorkflowStage":
		return client.Workflows().GetStage(ctx, getInt64Param(tc.PathParams, "workflowId"), getInt64Param(tc.PathParams, "stageId"))
	case "UpdateCalendarEvent":
		eventID := getInt64Param(tc.PathParams, "eventId")
		_, err := client.CalendarEvents().Update(ctx, eventID, hey.UpdateCalendarEventParams{
			Title:     getStringPtrParam(tc.RequestBody, "title"),
			StartsAt:  getStringPtrParam(tc.RequestBody, "starts_at"),
			EndsAt:    getStringPtrParam(tc.RequestBody, "ends_at"),
			AllDay:    getBoolPtrParam(tc.RequestBody, "all_day"),
			StartTime: getStringPtrParam(tc.RequestBody, "start_time"),
			EndTime:   getStringPtrParam(tc.RequestBody, "end_time"),
		})
		return nil, err
	case "DeleteCalendarEvent":
		return nil, client.CalendarEvents().Delete(ctx, getInt64Param(tc.PathParams, "eventId"))
	case "ReplyToCalendarEvent":
		deleted, err := client.CalendarEvents().Reply(ctx, getInt64Param(tc.PathParams, "eventId"), calendarEventReply(tc.RequestBody))
		if err != nil {
			return nil, err
		}
		return map[string]any{"event_deleted": deleted}, nil
	case "CreateIcalFileUpload":
		upload := icalFileUpload(tc.RequestBody)
		return nil, client.Calendars().ImportIcalFile(ctx, upload.IcalFile, upload.DestinationCalendarId)
	case "ReplyToEntryIcalEvent":
		return nil, client.CalendarEvents().ReplyToEntryIcalEvent(ctx, getInt64Param(tc.PathParams, "entryId"),
			getInt64Param(tc.PathParams, "icalEventId"), entryIcalEventReply(tc.RequestBody))
	case "SyncEntryIcalEvent":
		var calendarID int64
		if _, ok := tc.QueryParams["calendar_id"]; ok {
			calendarID = getInt64Param(tc.QueryParams, "calendar_id")
		}
		return nil, client.CalendarEvents().SyncEntryIcalEvent(ctx, getInt64Param(tc.PathParams, "entryId"),
			getInt64Param(tc.PathParams, "icalEventId"), calendarID)
	case "DeleteCalendarEventOccurrence":
		occurrence, err := hey.ParseOccurrenceID(getStringParam(tc.PathParams, "occurrenceId"))
		if err != nil {
			return nil, err
		}
		return nil, client.CalendarEvents().DeleteOccurrence(ctx, occurrence, hey.OccurrenceScope(getStringParam(tc.RequestBody, "scope")))
	case "UpdateCalendarEventOccurrence":
		occurrence, err := hey.ParseOccurrenceID(getStringParam(tc.PathParams, "occurrenceId"))
		if err != nil {
			return nil, err
		}
		return client.CalendarEvents().UpdateOccurrence(ctx, occurrence, hey.OccurrenceScope(getStringParam(tc.RequestBody, "scope")),
			hey.UpdateCalendarEventOccurrenceParams{UpdateCalendarEventParams: hey.UpdateCalendarEventParams{
				StartTime: getStringPtrParam(tc.RequestBody, "start_time"),
			}})
	case "DeleteExtenzion":
		return nil, client.Extenzions().Delete(ctx, getInt64Param(tc.PathParams, "accountId"), getInt64Param(tc.PathParams, "extenzionId"))
	case "CreateReply":
		entryID := getInt64Param(tc.PathParams, "entryId")
		return client.Entries().CreateReplyWithTriage(ctx, entryID,
			getInt64Param(tc.RequestBody, "acting_sender_id"),
			getStringParam(tc.RequestBody, "subject"),
			getStringParam(tc.RequestBody, "content"),
			getStringSliceParam(tc.RequestBody, "to"),
			getStringSliceParam(tc.RequestBody, "cc"),
			getStringSliceParam(tc.RequestBody, "bcc"),
			hey.ReplyTriage{
				MarkDone:   getBoolParam(tc.RequestBody, "mark_done"),
				Pop:        getBoolParam(tc.RequestBody, "pop"),
				BubbleUpOn: getStringParam(tc.RequestBody, "bubble_up_on"),
			})
	case "CreateReplyDraft":
		entryID := getInt64Param(tc.PathParams, "entryId")
		_, err := client.Entries().CreateReplyDraft(ctx, entryID,
			getInt64Param(tc.RequestBody, "acting_sender_id"),
			getStringParam(tc.RequestBody, "subject"),
			getStringParam(tc.RequestBody, "content"),
			getStringSliceParam(tc.RequestBody, "to"),
			getStringSliceParam(tc.RequestBody, "cc"),
			getStringSliceParam(tc.RequestBody, "bcc"))
		return nil, err
	case "CreateDraft":
		_, err := client.Messages().CreateDraft(ctx, draftContentParam(tc.RequestBody))
		return nil, err
	case "UpdateDraft":
		entryID := getInt64Param(tc.PathParams, "entryId")
		return nil, client.Messages().UpdateDraft(ctx, entryID, draftContentParam(tc.RequestBody))
	case "SendDraft":
		entryID := getInt64Param(tc.PathParams, "entryId")
		return client.Messages().SendDraft(ctx, entryID, draftContentParam(tc.RequestBody))
	case "SendMessage":
		draft := draftContentParam(tc.RequestBody)
		return client.Messages().Send(ctx, hey.MessageContent{
			Subject: draft.Subject, Content: draft.Content, To: draft.To, CC: draft.CC, BCC: draft.BCC,
			ActingSenderID: draft.ActingSenderID,
		})
	case "CreateContactImport":
		return client.Contacts().CreateImport(ctx, getStringParam(tc.RequestBody, "filename"), []byte(getStringParam(tc.RequestBody, "vcard")))
	case "ImportWorldSubscribers":
		return nil, client.World().ImportSubscribers(ctx, getStringParam(tc.RequestBody, "list_email_address"),
			getStringParam(tc.RequestBody, "filename"), []byte(getStringParam(tc.RequestBody, "csv")))
	case "UndoBulkReplySend":
		return nil, client.BulkReplies().Undo(ctx, getInt64Param(tc.PathParams, "bulkReplyId"))
	case "UpdateTimeTrackCategory":
		return nil, client.TimeTracks().UpdateCategory(ctx, getInt64Param(tc.PathParams, "categoryId"), getStringParam(tc.RequestBody, "title"))
	case "CreateToken":
		return client.OAuth().CreateToken(ctx, generated.CreateTokenRequestContent{
			GrantType:    getStringParam(tc.RequestBody, "grant_type"),
			ClientId:     getStringParam(tc.RequestBody, "client_id"),
			InstallId:    getStringParam(tc.RequestBody, "install_id"),
			Code:         getStringParam(tc.RequestBody, "code"),
			RedirectUri:  getStringParam(tc.RequestBody, "redirect_uri"),
			CodeVerifier: getStringParam(tc.RequestBody, "code_verifier"),
			RefreshToken: getStringParam(tc.RequestBody, "refresh_token"),
		})
	case "RevokeToken":
		return nil, client.OAuth().RevokeToken(ctx, generated.RevokeTokenRequestContent{
			ClientId: getStringParam(tc.RequestBody, "client_id"),
			Token:    getStringParam(tc.RequestBody, "token"),
		})
	default:
		return nil, fmt.Errorf("HEY client conformance does not support operation: %s", tc.Operation)
	}
}

// draftContentParam builds the DraftContent a lifecycle case sends, acting sender
// included — the wire behavior the HEY-layer draft cases exist to pin down.
func draftContentParam(requestBody map[string]interface{}) hey.DraftContent {
	return hey.DraftContent{
		ActingSenderID: getInt64Param(requestBody, "acting_sender_id"),
		Subject:        getStringParam(requestBody, "subject"),
		Content:        getStringParam(requestBody, "content"),
		To:             getStringSliceParam(requestBody, "to"),
		CC:             getStringSliceParam(requestBody, "cc"),
		BCC:            getStringSliceParam(requestBody, "bcc"),
		Triage: hey.ReplyTriage{
			MarkDone: getBoolParam(requestBody, "mark_done"),
			Pop:      getBoolParam(requestBody, "pop"),
		},
	}
}

func executeAccountScopedOperation(client *hey.Client, ctx context.Context, tc TestCase) error {
	switch tc.Operation {
	case "DeleteMessage":
		return client.Messages().Delete(ctx, getInt64Param(tc.PathParams, "messageId"))
	case "ListBoxes":
		_, err := client.Boxes().List(ctx)
		return err
	default:
		return fmt.Errorf("account-scoped conformance does not support operation: %s", tc.Operation)
	}
}

// getInt64Param extracts an int64 parameter from a map.
// Handles both json.Number (from UseNumber) and float64 (legacy).
func getInt64Param(params map[string]interface{}, key string) int64 {
	if val, ok := params[key]; ok {
		switch v := val.(type) {
		case json.Number:
			if i, err := v.Int64(); err == nil {
				return i
			}
		case float64:
			return int64(v)
		}
	}
	return 0
}

// getInt64SliceParam extracts a []int64 parameter from a map.
func getInt64SliceParam(params map[string]interface{}, key string) []int64 {
	val, ok := params[key]
	if !ok {
		return nil
	}
	arr, ok := val.([]interface{})
	if !ok {
		return nil
	}
	result := make([]int64, 0, len(arr))
	for _, v := range arr {
		switch n := v.(type) {
		case json.Number:
			if i, err := n.Int64(); err == nil {
				result = append(result, i)
			}
		case float64:
			result = append(result, int64(n))
		}
	}
	return result
}

// getInt32Param extracts an int32 parameter from a map, for the wire fields the API
// carries as 32-bit integers.
func getInt32Param(params map[string]interface{}, key string) int32 {
	value := getInt64Param(params, key)
	if value < math.MinInt32 || value > math.MaxInt32 {
		return 0
	}
	return int32(value)
}

// getInt32SliceParam extracts a []int32 parameter from a map.
func getInt32SliceParam(params map[string]interface{}, key string) []int32 {
	values := getInt64SliceParam(params, key)
	if values == nil {
		return nil
	}
	result := make([]int32, 0, len(values))
	for _, v := range values {
		if v < math.MinInt32 || v > math.MaxInt32 {
			continue
		}
		result = append(result, int32(v))
	}
	return result
}

// getTimeParam extracts an RFC 3339 timestamp from a map.
// parseInstant reads an RFC 3339 date-time; a bare date or any other string is not one.
func parseInstant(v interface{}) (time.Time, bool) {
	s, ok := v.(string)
	if !ok || !strings.Contains(s, "T") {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

func getTimeParam(params map[string]interface{}, key string) time.Time {
	parsed, err := time.Parse(time.RFC3339, getStringParam(params, key))
	if err != nil {
		return time.Time{}
	}
	return parsed
}

// stickyBody builds the {sticky: {body, size}} wire payload the stickies writes share.
func stickyBody(tc TestCase) generated.StickyRequestContent {
	return generated.StickyRequestContent{
		Sticky: generated.StickyPayload{
			Body: getStringParam(tc.RequestBody, "body"),
			Size: getStringParam(tc.RequestBody, "size"),
		},
	}
}

// habitBody builds the {calendar_habit: {...}} wire payload the habit writes share.
func habitBody(tc TestCase) generated.HabitRequestContent {
	return generated.HabitRequestContent{
		CalendarHabit: generated.HabitPayload{
			Name:  getStringParam(tc.RequestBody, "name"),
			Icon:  getStringParam(tc.RequestBody, "icon"),
			Color: getStringParam(tc.RequestBody, "color"),
			Days:  getInt32SliceParam(tc.RequestBody, "days"),
		},
	}
}

func contactBody(tc TestCase) generated.ContactRequestContent {
	return generated.ContactRequestContent{
		Contact: generated.ContactPayload{
			Name:                getStringParam(tc.RequestBody, "name"),
			EmailAddress:        getStringParam(tc.RequestBody, "email_address"),
			AliasEmailAddresses: getStringSliceParam(tc.RequestBody, "alias_email_addresses"),
		},
	}
}

// getStringSliceParam extracts a []string parameter from a map.
func getStringSliceParam(params map[string]interface{}, key string) []string {
	val, ok := params[key]
	if !ok {
		return nil
	}
	arr, ok := val.([]interface{})
	if !ok {
		return nil
	}
	result := make([]string, 0, len(arr))
	for _, v := range arr {
		if s, ok := v.(string); ok {
			result = append(result, s)
		}
	}
	return result
}

// getStringParam extracts a string parameter from a map.
// entryIcalEventReply is the reply to a message's calendar file a fixture sends under
// calendar_event_outbound_reply.
func entryIcalEventReply(body map[string]interface{}) generated.EntryIcalEventReply {
	reply, _ := body["calendar_event_outbound_reply"].(map[string]interface{})
	result := generated.EntryIcalEventReply{
		Status:             getStringParam(reply, "status"),
		SenderEmailAddress: getStringParam(reply, "sender_email_address"),
	}
	if _, ok := reply["calendar_id"]; ok {
		result.CalendarId = getInt64Param(reply, "calendar_id")
	}
	return result
}

// icalFileUpload is the calendar file a fixture imports under calendar_ical_upload_file.
func icalFileUpload(body map[string]interface{}) generated.IcalFileUpload {
	upload, _ := body["calendar_ical_upload_file"].(map[string]interface{})
	return generated.IcalFileUpload{
		IcalFile:              getStringParam(upload, "ical_file"),
		DestinationCalendarId: getInt64Param(upload, "destination_calendar_id"),
	}
}

// calendarEventReply is the reply a fixture sends under calendar_event_outbound_reply.
func calendarEventReply(body map[string]interface{}) generated.CalendarEventReply {
	reply, _ := body["calendar_event_outbound_reply"].(map[string]interface{})
	return generated.CalendarEventReply{
		Status:             getStringParam(reply, "status"),
		SenderEmailAddress: getStringParam(reply, "sender_email_address"),
	}
}

// clearsParam reports whether a case sends key as "", which the HEY layer spells with a
// Clear flag because its plain string fields read "" as unset.
func clearsParam(params map[string]interface{}, key string) bool {
	value, ok := params[key].(string)
	return ok && value == ""
}

func getStringParam(params map[string]interface{}, key string) string {
	if val, ok := params[key]; ok {
		if s, ok := val.(string); ok {
			return s
		}
	}
	return ""
}

// getStringPtrParam extracts a *string parameter from a map.
func getStringPtrParam(params map[string]interface{}, key string) *string {
	if val, ok := params[key]; ok {
		if s, ok := val.(string); ok {
			return &s
		}
	}
	return nil
}

// getBoolPtrParam extracts a *bool parameter from a map.
func getBoolParam(params map[string]interface{}, key string) bool {
	b, _ := params[key].(bool)
	return b
}

func getBoolPtrParam(params map[string]interface{}, key string) *bool {
	if val, ok := params[key]; ok {
		if b, ok := val.(bool); ok {
			return &b
		}
	}
	return nil
}

// expectedFieldErrors reads a fieldErrors assertion's list: each entry a message, and the
// field when the reason names one.
func expectedFieldErrors(value any) ([]hey.FieldError, error) {
	entries, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("expected a list, got %T", value)
	}
	reasons := make([]hey.FieldError, 0, len(entries))
	for _, entry := range entries {
		object, ok := entry.(map[string]any)
		message, isString := object["message"].(string)
		if !ok || !isString {
			return nil, fmt.Errorf("expected {field?, message} entries, got %v", entry)
		}
		field, _ := object["field"].(string)
		reasons = append(reasons, hey.FieldError{Field: field, Message: message})
	}
	return reasons, nil
}
