package hey

import (
	"encoding/json"
	"testing"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// An open enum decodes a value HEY adds after this SDK shipped, keeps it, and sends it
// back unchanged; a known value is one of the generated constants.
func TestOpenEnumKeepsAnUnknownValue(t *testing.T) {
	var account generated.Account
	if err := json.Unmarshal([]byte(`{"id":1,"status":"suspended","purpose":"domains","trial_ends_on":"2024-02-29"}`), &account); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if account.Status.Valid() || account.Status != "suspended" {
		t.Fatalf("status = %q (known: %v), want the unknown \"suspended\"", account.Status, account.Status.Valid())
	}
	if account.Purpose != generated.AccountPurposeDomains || !account.Purpose.Valid() {
		t.Fatalf("purpose = %q, want the known AccountPurposeDomains", account.Purpose)
	}
	if got := account.TrialEndsOn.String(); got != "2024-02-29" {
		t.Fatalf("trial_ends_on = %q, want 2024-02-29", got)
	}
	out, err := json.Marshal(account)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var back map[string]any
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatalf("re-decode: %v", err)
	}
	if back["status"] != "suspended" || back["trial_ends_on"] != "2024-02-29" {
		t.Fatalf("re-encoded %s, want status suspended and trial_ends_on 2024-02-29", out)
	}
}
