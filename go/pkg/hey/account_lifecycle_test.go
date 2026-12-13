package hey

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// lifecycleBody decodes a request's JSON body, failing the test when it is not JSON.
func lifecycleBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Fatalf("request body: %v", err)
	}
	return body
}

func TestAccountsService_GetPaidStatus(t *testing.T) {
	client, hooks := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/accounts/7/paid_status.json" {
			t.Errorf("request = %s %s, want GET /accounts/7/paid_status.json", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"billed_by":"apple","paid_until":"2027-01-01","store_retrying_until":null,
			"second_store_subscription":false,"family":"organizer","store_token":null}`)
	})

	status, err := client.Accounts().GetPaidStatus(context.Background(), 7)
	if err != nil {
		t.Fatalf("paid status: %v", err)
	}
	if status.BilledBy == nil || *status.BilledBy != "apple" {
		t.Errorf("billed_by = %v, want apple", status.BilledBy)
	}
	if status.PaidUntil == nil || status.PaidUntil.String() != "2027-01-01" {
		t.Errorf("paid_until = %v, want the day 2027-01-01", status.PaidUntil)
	}
	if status.StoreRetryingUntil != nil || status.StoreToken != nil {
		t.Errorf("store fields = %v, %v, want null kept as null", status.StoreRetryingUntil, status.StoreToken)
	}
	if status.Family != generated.AccountFamilyRole("organizer") {
		t.Errorf("family = %q, want organizer", status.Family)
	}
	if want := []string{"Accounts.GetAccountPaidStatus"}; !reflect.DeepEqual(hooks.starts, want) {
		t.Errorf("hooks = %v, want %v", hooks.starts, want)
	}
}

func TestAccountsService_Exports(t *testing.T) {
	var creates atomic.Int32
	client, hooks := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/accounts/7/exports.json":
			_, _ = io.WriteString(w, `{"exports":[{"id":3,"kind":"emails","status":"processing","created_at":"2026-12-10T09:00:00Z"}],
				"exporting":["emails"],"domains":false}`)
		case r.Method == http.MethodPost && r.URL.Path == "/accounts/7/exports.json":
			if got := lifecycleBody(t, r)["kind"]; got != "contacts" {
				t.Errorf("kind = %v, want contacts", got)
			}
			if creates.Add(1) == 1 {
				w.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(w, `{"export":{"id":4,"kind":"contacts","status":"pending","created_at":"2026-12-11T09:00:00Z"}}`)
				return
			}
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"error":"There’s already a contacts export in progress."}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	})
	ctx := context.Background()

	list, err := client.Accounts().ListExports(ctx, 7)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list.Exports) != 1 || list.Exports[0].Status != generated.AccountExportStatus("processing") || list.Exporting[0] != generated.AccountExportKind("emails") {
		t.Errorf("list = %+v, want the processing emails export", list)
	}

	export, err := client.Accounts().CreateExport(ctx, 7, "contacts")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if export.Id != 4 || export.Status != generated.AccountExportStatus("pending") {
		t.Errorf("export = %+v, want the pending export 4 unwrapped from `export`", export)
	}

	_, err = client.Accounts().CreateExport(ctx, 7, "contacts")
	var sdkError *Error
	if !errors.As(err, &sdkError) || sdkError.Code != CodeConflict || sdkError.Message != "There’s already a contacts export in progress." {
		t.Errorf("create while one runs: %#v, want CodeConflict with HEY's sentence", err)
	}
	if got := creates.Load(); got != 2 {
		t.Errorf("creates = %d, want each sent once", got)
	}
	if want := []string{"Accounts.ListAccountExports", "Accounts.CreateAccountExport", "Accounts.CreateAccountExport"}; !reflect.DeepEqual(hooks.starts, want) {
		t.Errorf("hooks = %v, want %v", hooks.starts, want)
	}
}

func TestAccountsService_GetExportDownloadURL(t *testing.T) {
	var requests atomic.Int32
	client, _ := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/accounts/7/exports/3/download.json" {
			t.Errorf("request = %s %s, want GET /accounts/7/exports/3/download.json", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		if requests.Add(1) == 1 {
			_, _ = io.WriteString(w, `{"url":"https://storage.example/export.zip?sig=abc"}`)
			return
		}
		w.WriteHeader(http.StatusGone)
		_, _ = io.WriteString(w, `{"error":"expired"}`)
	})
	ctx := context.Background()

	url, err := client.Accounts().GetExportDownloadURL(ctx, 7, 3)
	if err != nil || url != "https://storage.example/export.zip?sig=abc" {
		t.Fatalf("download = %q, %v, want the signed address", url, err)
	}
	_, err = client.Accounts().GetExportDownloadURL(ctx, 7, 3)
	var sdkError *Error
	if !errors.As(err, &sdkError) || sdkError.HTTPStatus != http.StatusGone {
		t.Errorf("expired download: %#v, want HEY's 410", err)
	}
}

func TestAccountsService_FamilyInvitation(t *testing.T) {
	var accepts atomic.Int32
	client, hooks := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/accounts/7/family_invitation_acceptances/new.json":
			_, _ = io.WriteString(w, `{"id":12,"organizer":{"name":"Jo","email_address":"jo@hey.com"},
				"will_stop_paying":true,"renewing_store":"apple"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/accounts/7/family_invitation_acceptances.json":
			if got := lifecycleBody(t, r)["invitation_id"]; got != float64(12) {
				t.Errorf("invitation_id = %v, want 12", got)
			}
			if accepts.Add(1) == 1 {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"error":"invitation_id"}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	})
	ctx := context.Background()

	invitation, err := client.Accounts().GetFamilyInvitation(ctx, 7)
	if err != nil {
		t.Fatalf("invitation: %v", err)
	}
	if invitation.Id != 12 || invitation.Organizer.Name != "Jo" || invitation.RenewingStore != generated.AppStore("apple") {
		t.Errorf("invitation = %+v, want Jo's, renewing through Apple", invitation)
	}

	if err := client.Accounts().AcceptFamilyInvitation(ctx, 7, invitation.Id); err != nil {
		t.Fatalf("accept: %v", err)
	}
	err = client.Accounts().AcceptFamilyInvitation(ctx, 7, invitation.Id)
	var sdkError *Error
	if !errors.As(err, &sdkError) || sdkError.Code != CodeConflict {
		t.Errorf("accept a replaced invitation: %#v, want CodeConflict", err)
	}
	if got := accepts.Load(); got != 2 {
		t.Errorf("accepts = %d, want each sent once", got)
	}
	want := []string{"Accounts.GetAccountFamilyInvitation", "Accounts.CreateAccountFamilyInvitationAcceptance", "Accounts.CreateAccountFamilyInvitationAcceptance"}
	if !reflect.DeepEqual(hooks.starts, want) {
		t.Errorf("hooks = %v, want %v", hooks.starts, want)
	}
}

func TestAccountsService_ClosedAndDelete(t *testing.T) {
	client, hooks := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/accounts/7/closed.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"purpose":"home","domain":null,"purged":false,"marked_for_full_deletion":false,
				"deleted_by":"2027-01-10","backups_deleted_by":"2027-02-09","owner":true,"can_delete":true,
				"allow_outbound_forwarding":false,
				"urls":{"reopening":"https://app.hey.com/accounts/7/reopening/new","forwarding":"https://app.hey.com/my/accounts/7/forwardings/outbound"}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/accounts/7/deletion.json":
			if got := lifecycleBody(t, r)["confirmation_phrase"]; got != "DELETE" {
				t.Errorf("confirmation_phrase = %v, want DELETE", got)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	})
	ctx := context.Background()

	closed, err := client.Accounts().GetClosed(ctx, 7)
	if err != nil {
		t.Fatalf("closed: %v", err)
	}
	if closed.DeletedBy == nil || closed.DeletedBy.String() != "2027-01-10" || !closed.CanDelete {
		t.Errorf("closed = %+v, want deletable, deleted by 2027-01-10", closed)
	}
	if err := client.Accounts().Delete(ctx, 7, "DELETE"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if want := []string{"Accounts.GetClosedAccount", "Accounts.CreateAccountDeletion"}; !reflect.DeepEqual(hooks.starts, want) {
		t.Errorf("hooks = %v, want %v", hooks.starts, want)
	}
}

func TestDevicesService(t *testing.T) {
	var requests []string
	client, hooks := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		switch r.Method {
		case http.MethodPost:
			body := lifecycleBody(t, r)
			device, _ := body["device"].(map[string]any)
			if device["token"] != "abc123" || device["platform"] != "ios" || device["app"] != "email" {
				t.Errorf("create body = %v, want the device wrapped in `device`", body)
			}
			if _, sent := device["name"]; sent {
				t.Errorf("create body = %v, want no name when none is set", body)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":5,"session_id":9,"identity_id":1,"name":null,"platform":"ios","token":"abc123",
				"silent":false,"app":"email","created_at":"2026-12-11T09:00:00Z","updated_at":"2026-12-11T09:00:00Z"}`)
		case http.MethodPatch:
			body := lifecycleBody(t, r)
			if device, _ := body["device"].(map[string]any); device["token"] != "def456" || len(device) != 1 {
				t.Errorf("update body = %v, want only the new token", body)
			}
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	ctx := context.Background()

	device, err := client.Devices().Create(ctx, generated.CreateDevicePayload{Token: "abc123", Platform: "ios", App: "email"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if device.Id != 5 || device.App != "email" || device.Name != nil {
		t.Errorf("device = %+v, want device 5 of the email app, unnamed", device)
	}
	if err := client.Devices().Update(ctx, "abc123", generated.UpdateDevicePayload{Token: "def456"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := client.Devices().Destroy(ctx, "def456"); err != nil {
		t.Fatalf("destroy: %v", err)
	}

	wantRequests := []string{"POST /devices.json", "PATCH /devices/abc123.json", "DELETE /devices/def456.json"}
	if !reflect.DeepEqual(requests, wantRequests) {
		t.Errorf("requests = %v, want %v", requests, wantRequests)
	}
	if want := []string{"Devices.CreateDevice", "Devices.UpdateDevice", "Devices.DestroyDevice"}; !reflect.DeepEqual(hooks.starts, want) {
		t.Errorf("hooks = %v, want %v", hooks.starts, want)
	}
}

// A 409 HEY sends without its {"error": ...} sentence is still a conflict that says why.
func TestBodylessConflictStillSaysWhy(t *testing.T) {
	client, _ := accountsTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
	})
	_, err := client.Devices().Create(context.Background(), generated.CreateDevicePayload{Token: "abc123", Platform: "ios", App: "email"})
	var sdkError *Error
	if !errors.As(err, &sdkError) || sdkError.Code != CodeConflict || sdkError.Message == "" || err.Error() == "" {
		t.Errorf("bodyless 409: %#v, want CodeConflict with a message", err)
	}
}
