package hey_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
	"github.com/basecamp/hey-sdk/go/pkg/hey"
	"github.com/basecamp/hey-sdk/go/pkg/hey/oauth"
)

// Ported from basecamp-sdk's go/pkg/basecamp/redaction_test.go (basecamp-sdk#1234).

// bearerMembersFromSpec reads openapi.json's bearer members: schema name -> the JSON names
// of its properties whose x-hey-sensitive has bearer true, the predicate every SDK's
// rendering keys on.
func bearerMembersFromSpec(t *testing.T) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "openapi.json"))
	if errors.Is(err, fs.ErrNotExist) {
		// The published module carries no openapi.json; these run in the repository, as
		// the conformance vectors do (readResolutionVectors).
		t.Skip("openapi.json is not in the module; the bearer rendering checks run in the repository")
	}
	if err != nil {
		t.Fatalf("read openapi.json: %v", err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Sensitive *struct {
						Bearer bool `json:"bearer"`
					} `json:"x-hey-sensitive"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse openapi.json: %v", err)
	}
	out := map[string][]string{}
	for name, schema := range doc.Components.Schemas {
		for prop, ps := range schema.Properties {
			if ps.Sensitive != nil && ps.Sensitive.Bearer {
				out[name] = append(out[name], prop)
			}
		}
	}
	for name := range out {
		sort.Strings(out[name])
	}
	if out["OAuthToken"] == nil {
		t.Fatal("openapi.json marks no OAuthToken member bearer; the reader is broken")
	}
	return out
}

// bearerTypes is every Go type that carries a schema with a bearer member: the generated
// type, and each hand-written type standing for the same schema.
var bearerTypes = map[string][]any{
	"CreateSudoSessionRequestContent":         {generated.CreateSudoSessionRequestContent{}},
	"CreateTokenRequestContent":               {generated.CreateTokenRequestContent{}},
	"GetAccountExportDownloadResponseContent": {generated.GetAccountExportDownloadResponseContent{}},
	"GetAccountInvoiceResponseContent":        {generated.GetAccountInvoiceResponseContent{}},
	"GetStorefrontLocationResponseContent":    {generated.GetStorefrontLocationResponseContent{}},
	"OAuthToken":                              {generated.OAuthToken{}, oauth.Token{}, hey.Credentials{}},
	"RevokeTokenRequestContent":               {generated.RevokeTokenRequestContent{}},
}

// handWrittenBearers is every hand-written type holding a credential the spec models no
// schema for, with the fields that hold it.
var handWrittenBearers = map[string]struct {
	value  any
	fields []string
}{
	"oauth.ExchangeRequest": {oauth.ExchangeRequest{}, []string{"Code", "CodeVerifier", "ClientSecret"}},
	"oauth.RefreshRequest":  {oauth.RefreshRequest{}, []string{"RefreshToken", "ClientSecret"}},
}

// fieldsFor names the Go fields of v standing for the wire members given.
func fieldsFor(t *testing.T, v any, members []string) []string {
	t.Helper()
	rt := reflect.TypeOf(v)
	var out []string
	for _, m := range members {
		found := false
		for i := 0; i < rt.NumField(); i++ {
			if strings.Split(rt.Field(i).Tag.Get("json"), ",")[0] == m {
				out = append(out, rt.Field(i).Name)
				found = true
			}
		}
		if !found {
			t.Fatalf("%T has no field for the bearer member %q", v, m)
		}
	}
	return out
}

// filled returns a value of v's type with every string field set to its own canary, and
// the canaries of the bearer fields and of the rest.
func filled(t *testing.T, v any, bearer []string) (any, []string, []string) {
	t.Helper()
	rv := reflect.New(reflect.TypeOf(v)).Elem()
	want := map[string]bool{}
	for _, f := range bearer {
		want[f] = true
	}
	var secret, plain []string
	for i := 0; i < rv.NumField(); i++ {
		f := rv.Type().Field(i)
		if f.Type != reflect.TypeOf("") {
			if want[f.Name] {
				t.Fatalf("%T.%s is bearer but is a %s, not a string", v, f.Name, f.Type)
			}
			continue
		}
		canary := fmt.Sprintf("canary-%s-%s-7f3a", rv.Type().Name(), f.Name)
		rv.Field(i).SetString(canary)
		if want[f.Name] {
			secret = append(secret, canary)
			delete(want, f.Name)
		} else {
			plain = append(plain, canary)
		}
	}
	for f := range want {
		t.Fatalf("%T has no string field %s", v, f)
	}
	return rv.Interface(), secret, plain
}

// renderings is every way a caller prints or logs a value: each fmt verb, on the value, a
// pointer to it, and nested in a slice, a struct and a map; and slog's JSON and text
// handlers, on the value and a pointer, and slog's text handler on a slice. Not slog's
// JSON handler on a slice, map or struct holding one: it encodes those with
// encoding/json, which is the wire encoding and keeps the value (SECURITY.md names this
// limit).
func renderings(v any) map[string]string {
	ptr := reflect.New(reflect.TypeOf(v))
	ptr.Elem().Set(reflect.ValueOf(v))
	slice := reflect.MakeSlice(reflect.SliceOf(reflect.TypeOf(v)), 0, 1)
	slice = reflect.Append(slice, reflect.ValueOf(v))
	nested := struct{ Inner any }{v}
	m := map[string]any{"k": v}
	out := map[string]string{}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%10.3v"} {
		out[verb] = fmt.Sprintf(verb, v)
		out["pointer "+verb] = fmt.Sprintf(verb, ptr.Interface())
		out["slice "+verb] = fmt.Sprintf(verb, slice.Interface())
		out["nested "+verb] = fmt.Sprintf(verb, nested)
		out["map "+verb] = fmt.Sprintf(verb, m)
	}
	out["Sprint"] = fmt.Sprint(v)
	out["Sprintln"] = fmt.Sprintln(v)
	for name, handler := range map[string]func(*bytes.Buffer) slog.Handler{
		"slog json": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
		"slog text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
	} {
		var b bytes.Buffer
		slog.New(handler(&b)).Info("m", "value", v, "pointer", ptr.Interface())
		out[name] = b.String()
	}
	var b bytes.Buffer
	slog.New(slog.NewTextHandler(&b, nil)).Info("m", "slice", slice.Interface(), "nested", nested)
	out["slog text, nested"] = b.String()
	return out
}

func checkRendersRedacted(t *testing.T, v any, bearer []string) {
	t.Helper()
	value, secret, plain := filled(t, v, bearer)
	for how, text := range renderings(value) {
		for _, s := range secret {
			if strings.Contains(text, s) || strings.Contains(strings.ToLower(text), hex.EncodeToString([]byte(s))) {
				t.Errorf("%s renders the bearer value %q: %s", how, s, text)
			}
		}
	}
	var logged bytes.Buffer
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("m", "value", value)
	if got := strings.Count(logged.String(), "[REDACTED]"); got != len(secret) {
		t.Errorf("slog JSON shows %d [REDACTED], want %d: %s", got, len(secret), logged.String())
	}
	shown := fmt.Sprintf("%+v", value)
	for _, p := range plain {
		if !strings.Contains(shown, p) {
			t.Errorf("%%+v drops the member %q, which is not bearer: %s", p, shown)
		}
	}
	if goSyntax := fmt.Sprintf("%#v", value); !strings.HasPrefix(goSyntax, reflect.TypeOf(value).String()+"{") {
		t.Errorf("%%#v does not name the type: %s", goSyntax[:min(len(goSyntax), 60)])
	}
	// The wire, the fields and equality keep the value.
	if _, hasJSON := reflect.TypeOf(value).Field(0).Tag.Lookup("json"); hasJSON {
		wire, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range secret {
			if !bytes.Contains(wire, []byte(s)) {
				t.Errorf("JSON lost the bearer value %q: %s", s, wire)
			}
		}
	}
	again, _, _ := filled(t, v, bearer)
	if !reflect.DeepEqual(value, again) {
		t.Error("two values filled alike are not equal")
	}
}

func TestBearerMembersRenderRedacted(t *testing.T) {
	spec := bearerMembersFromSpec(t)
	for name := range spec {
		if _, ok := bearerTypes[name]; !ok {
			t.Errorf("openapi.json schema %s has bearer members %v but no entry in bearerTypes: give its Go types a redacted rendering and list them", name, spec[name])
		}
	}
	for name := range bearerTypes {
		if _, ok := spec[name]; !ok {
			t.Errorf("bearerTypes lists %s, which openapi.json no longer marks bearer", name)
		}
	}
	for name, values := range bearerTypes {
		for _, v := range values {
			t.Run(fmt.Sprintf("%s/%T", name, v), func(t *testing.T) {
				checkRendersRedacted(t, v, fieldsFor(t, v, spec[name]))
			})
		}
	}
	for name, hw := range handWrittenBearers {
		t.Run(name, func(t *testing.T) { checkRendersRedacted(t, hw.value, hw.fields) })
	}
}

// An empty member renders as itself: whether it is set is not the secret.
func TestBearerMemberEmptyRendersAsItself(t *testing.T) {
	for _, v := range []any{generated.OAuthToken{TokenType: "bearer"}, oauth.Token{TokenType: "bearer"}, hey.Credentials{Scope: "full"}} {
		if got := fmt.Sprintf("%+v", v); !strings.Contains(got, "AccessToken:") || strings.Contains(got, "[REDACTED]") {
			t.Errorf("%T with no token: %s", v, got)
		}
	}
}

// recordingHooks renders everything the SDK hands a hook, as a hook that logs it would:
// every argument, and every error in an error's chain.
type recordingHooks struct{ lines []string }

func renderChain(err error) string {
	var b strings.Builder
	for err != nil {
		fmt.Fprintf(&b, "%v %+v %#v ", err, err, err)
		err = errors.Unwrap(err)
	}
	return b.String()
}

func (h *recordingHooks) OnOperationStart(ctx context.Context, op hey.OperationInfo) context.Context {
	h.lines = append(h.lines, fmt.Sprintf("%+v", op))
	return ctx
}

func (h *recordingHooks) OnOperationEnd(_ context.Context, op hey.OperationInfo, err error, d time.Duration) {
	h.lines = append(h.lines, fmt.Sprintf("%+v %v %s", op, d, renderChain(err)))
}

func (h *recordingHooks) OnRequestStart(ctx context.Context, info hey.RequestInfo) context.Context {
	h.lines = append(h.lines, fmt.Sprintf("%+v", info))
	return ctx
}

func (h *recordingHooks) OnRequestEnd(_ context.Context, info hey.RequestInfo, result hey.RequestResult) {
	h.lines = append(h.lines, fmt.Sprintf("%+v %+v %s", info, result, renderChain(result.Error)))
}

func (h *recordingHooks) OnRetry(_ context.Context, info hey.RequestInfo, attempt int, err error) {
	h.lines = append(h.lines, fmt.Sprintf("%+v %d %s", info, attempt, renderChain(err)))
}

// TestHooksNeverCarryABearerValue holds the SDK's own output: no hook argument, and no
// line its debug logger writes in either slog handler, carries a token, a password or a
// signed URL, on success or on failure.
func TestHooksNeverCarryABearerValue(t *testing.T) {
	const (
		code, verifier  = "code-7f3a-secret", "verifier-7f3a-secret"
		access, refresh = "access-7f3a-secret", "refresh-7f3a-secret"
		password        = "password-7f3a-secret"
		signed          = "sig-7f3a-secret"
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/oauth/tokens"):
			fmt.Fprintf(w, `{"access_token":%q,"token_type":"bearer","expires_in":3600,"refresh_token":%q,"scope":"full"}`, access, refresh)
		case strings.HasPrefix(r.URL.Path, "/sessions/sudo"):
			w.WriteHeader(http.StatusUnprocessableEntity)
			fmt.Fprintf(w, `{"error":"invalid_password","password":%q}`, password)
		case strings.Contains(r.URL.Path, "/invoices/"):
			fmt.Fprintf(w, `{"url":"https://billing.example.com/invoices/9?signature=%s"}`, signed)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	var text, js bytes.Buffer
	debug := &slog.HandlerOptions{Level: slog.LevelDebug}
	recording := &recordingHooks{}
	client := hey.NewClient(&hey.Config{BaseURL: server.URL}, &hey.StaticTokenProvider{Token: "test-token"},
		hey.WithMaxRetries(0),
		hey.WithLogger(slog.New(slog.NewTextHandler(&text, debug))),
		hey.WithHooks(recording))
	jsClient := hey.NewClient(&hey.Config{BaseURL: server.URL}, &hey.StaticTokenProvider{Token: "test-token"},
		hey.WithMaxRetries(0),
		hey.WithLogger(slog.New(slog.NewJSONHandler(&js, debug))),
		hey.WithHooks(recording))
	ctx := context.Background()

	for _, c := range []*hey.Client{client, jsClient} {
		// Success: a code and its verifier go out, and the tokens come back.
		if _, err := c.OAuth().CreateToken(ctx, generated.CreateTokenRequestContent{
			GrantType: "authorization_code", ClientId: "cli", InstallId: "i-1", Code: code, CodeVerifier: verifier, RedirectUri: "app://cb",
		}); err != nil {
			t.Fatal(err)
		}
		// Failure: a 422 whose body carries the password.
		var refused *hey.Error
		if err := c.Identity().CreateSudoSession(ctx, password); !errors.As(err, &refused) || refused.HTTPStatus != http.StatusUnprocessableEntity {
			t.Fatalf("expected the sudo refusal, got %v", err)
		}
		// A signed URL comes back.
		if _, err := c.Accounts().GetInvoiceURL(ctx, 1, 9); err != nil {
			t.Fatal(err)
		}
	}

	if len(recording.lines) < 12 || text.Len() == 0 || js.Len() == 0 {
		t.Fatalf("hooks or logger did not fire: %d lines, %d text bytes, %d json bytes", len(recording.lines), text.Len(), js.Len())
	}
	for _, out := range append(recording.lines, text.String(), js.String()) {
		for _, secret := range []string{code, verifier, access, refresh, password, signed} {
			if strings.Contains(out, secret) {
				t.Errorf("SDK output carries %q: %s", secret, out)
			}
		}
	}
}
