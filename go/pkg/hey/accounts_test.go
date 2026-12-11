package hey

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

func accountsTestClient(t *testing.T, handler http.HandlerFunc) (*Client, *recordingHook) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	hooks := &recordingHook{}
	return NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0), WithHooks(hooks)), hooks
}

func TestAccountsService_GetBilling(t *testing.T) {
	client, hooks := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/accounts/7/billing.json" {
			t.Errorf("request = %s %s, want GET /accounts/7/billing.json", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"account": {"id": 7, "name": "Basecamp", "purpose": "domains"},
			"state": "paid",
			"subscription": {"name": "HEY for Domains", "price": 12, "frequency": "monthly", "duration": "month", "free": false, "premium": false},
			"price": 99.0,
			"users_count": 3,
			"renews_on": "2027-01-01",
			"credit_card": {"brand": "Visa", "last4": "1234", "expires": "03/28"},
			"family": {"organizer": false, "can_switch": false, "organizing_account": null},
			"close": "renewal",
			"invoices": [{"id": 42, "created_on": "2026-10-01"}],
			"urls": {"credit_card": "https://app.hey.com/accounts/7/credit_card/edit", "renewal": "https://app.hey.com/accounts/7/renewal/edit", "families": "https://app.hey.com/accounts/7/families/new", "family_membership": null}
		}`)
	})

	billing, err := client.Accounts().GetBilling(context.Background(), 7)
	if err != nil {
		t.Fatalf("get billing: %v", err)
	}
	if billing.State != generated.BillingStatePaid || billing.Close != generated.BillingCloseRenewal {
		t.Errorf("state, close = %q, %q", billing.State, billing.Close)
	}
	if billing.Price == nil || *billing.Price != 99 || billing.Subscription == nil || billing.Subscription.Price != 12 {
		t.Errorf("prices = %v, %v, want 99 and 12", billing.Price, billing.Subscription.Price)
	}
	if billing.RenewsOn == nil || billing.RenewsOn.String() != "2027-01-01" {
		t.Errorf("renews_on = %v", billing.RenewsOn)
	}
	if len(billing.Invoices) != 1 || billing.Invoices[0].Id != 42 || billing.Invoices[0].CreatedOn.String() != "2026-10-01" {
		t.Errorf("invoices = %+v", billing.Invoices)
	}
	if billing.CreditCard == nil || billing.CreditCard.Last4 != "1234" {
		t.Errorf("credit card = %+v", billing.CreditCard)
	}
	want := []string{"Accounts.GetAccountBilling"}
	if !reflect.DeepEqual(hooks.starts, want) {
		t.Errorf("hooks = %v, want %v", hooks.starts, want)
	}
}

func TestAccountsService_SudoRequiredIsToldApartFromForbidden(t *testing.T) {
	for _, tc := range []struct {
		body string
		code string
	}{
		{`{"error":"sudo_required","sudo_url":"https://app.hey.com/sessions/sudo/new"}`, CodeSudoRequired},
		{``, CodeForbidden},
	} {
		client, _ := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Request-Id", "req-sudo")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, tc.body)
		})

		_, err := client.Accounts().GetBilling(context.Background(), 7)
		var sdkError *Error
		if !errors.As(err, &sdkError) || sdkError.Code != tc.code || sdkError.HTTPStatus != 403 || sdkError.RequestID != "req-sudo" {
			t.Errorf("body %q: error = %#v, want %s", tc.body, err, tc.code)
		}
		if sdkError != nil && sdkError.ExitCode() != ExitForbidden {
			t.Errorf("exit code = %d, want %d", sdkError.ExitCode(), ExitForbidden)
		}
	}
}

func TestIdentityService_CreateSudoSession(t *testing.T) {
	client, hooks := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/sessions/sudo.json" {
			t.Errorf("request = %s %s, want POST /sessions/sudo.json", r.Method, r.URL.Path)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !reflect.DeepEqual(body, map[string]string{"password": "secret123456"}) {
			t.Errorf("body = %v, error = %v, want only the password", body, err)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	if err := client.Identity().CreateSudoSession(context.Background(), "secret123456"); err != nil {
		t.Fatalf("sudo: %v", err)
	}
	want := []string{"Identity.CreateSudoSession"}
	if !reflect.DeepEqual(hooks.starts, want) {
		t.Errorf("hooks = %v, want %v", hooks.starts, want)
	}
}

func TestIdentityService_CreateSudoSessionRefusals(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		code   string
	}{
		{http.StatusUnprocessableEntity, `{"error":"invalid_password"}`, CodeValidation},
		{http.StatusUnprocessableEntity, `{"error":"password_change_required"}`, CodeValidation},
		{http.StatusTooManyRequests, `{"error":"rate_limited"}`, CodeRateLimit},
	} {
		var requests atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, tc.body)
		}))
		client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"})

		err := client.Identity().CreateSudoSession(context.Background(), "wrong")
		srv.Close()
		var sdkError *Error
		if !errors.As(err, &sdkError) || sdkError.Code != tc.code {
			t.Fatalf("%s: error = %#v, want %s", tc.body, err, tc.code)
		}
		if tc.status == http.StatusUnprocessableEntity {
			var reason refusalReason
			_ = json.Unmarshal([]byte(tc.body), &reason)
			if fields := sdkError.FieldErrors(); len(fields) != 1 || fields[0].Message != reason.Error {
				t.Errorf("%s: field errors = %+v", tc.body, fields)
			}
		}
		if got := requests.Load(); got != 1 {
			t.Errorf("%s: requests = %d, want the password sent once, never retried", tc.body, got)
		}
	}
}

type refusalReason struct {
	Error string `json:"error"`
}

func TestAccountsService_GetInvoiceURL(t *testing.T) {
	client, hooks := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method+" "+r.URL.Path == "GET /accounts/7/invoices/42.json" {
			_, _ = io.WriteString(w, `{"url":"https://queenbee.example.com/invoices/42?signature=x"}`)
		} else {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})

	if url, err := client.Accounts().GetInvoiceURL(context.Background(), 7, 42); err != nil || url != "https://queenbee.example.com/invoices/42?signature=x" {
		t.Errorf("invoice = %q, %v", url, err)
	}
	if want := []string{"Accounts.GetAccountInvoice"}; !reflect.DeepEqual(hooks.starts, want) {
		t.Errorf("hooks = %v, want %v", hooks.starts, want)
	}
}

func TestAccountsService_AnAnswerWithoutItsBodyIsAnError(t *testing.T) {
	client, _ := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html></html>")
	})
	ctx := context.Background()
	calls := map[string]func() error{
		"billing": func() error { _, err := client.Accounts().GetBilling(ctx, 7); return err },
		"invoice": func() error { _, err := client.Accounts().GetInvoiceURL(ctx, 7, 42); return err },
	}
	for name, call := range calls {
		var sdkError *Error
		if err := call(); !errors.As(err, &sdkError) || sdkError.Code != CodeAPI {
			t.Errorf("%s: error = %#v, want an API error", name, err)
		}
	}
}

func TestGeneratedSudoRefusalsKeepTheirReason(t *testing.T) {
	for _, reason := range []string{"invalid_password", "password_change_required"} {
		client, _ := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = io.WriteString(w, `{"error":"`+reason+`"}`)
		})
		resp, err := client.genClient().CreateSudoSessionWithResponse(context.Background(), generated.CreateSudoSessionJSONRequestBody{Password: "x"})
		if err != nil {
			t.Fatalf("%s: %v", reason, err)
		}
		if resp.JSON422 == nil || resp.JSON422.Error != reason {
			t.Errorf("%s: JSON422 = %+v, want the reason kept", reason, resp.JSON422)
		}
	}
}

func TestAccountsService_Close(t *testing.T) {
	var requests atomic.Int32
	client, hooks := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/accounts/7/cancellation.json" {
			t.Errorf("request = %s %s, want POST /accounts/7/cancellation.json", r.Method, r.URL.Path)
		}
		if requests.Load() == 1 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"error":"renewal_active"}`)
	})

	if err := client.Accounts().Close(context.Background(), 7); err != nil {
		t.Fatalf("close: %v", err)
	}
	err := client.Accounts().Close(context.Background(), 7)
	var sdkError *Error
	if !errors.As(err, &sdkError) || sdkError.HTTPStatus != http.StatusConflict {
		t.Errorf("close while renewing: %#v, want HEY's 409", err)
	}
	if got := requests.Load(); got != 2 {
		t.Errorf("requests = %d, want each close sent once", got)
	}
	if want := []string{"Accounts.CreateAccountCancellation", "Accounts.CreateAccountCancellation"}; !reflect.DeepEqual(hooks.starts, want) {
		t.Errorf("hooks = %v, want %v", hooks.starts, want)
	}
}
