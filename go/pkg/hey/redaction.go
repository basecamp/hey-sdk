package hey

import (
	"fmt"
	"log/slog"
	"strings"
)

// SECURITY.md "Bearer members render redacted": a token the SDK holds renders as
// [REDACTED] under every fmt verb and in slog, as the generated types render the bearer
// members the spec marks, and as Rust's, Kotlin's and Swift's SensitiveString print. The
// member keeps its type and value, so reading it, encoding it as JSON (the credential
// store's file and keyring) and comparing are unchanged. TestBearerMembersRenderRedacted
// holds every type here to it.

// redactedText is what a bearer member renders as.
const redactedText = "[REDACTED]"

// redactedMember is a bearer member's stand-in: [REDACTED], or the value itself when it
// is empty, since whether it is set is not the secret.
func redactedMember(v string) string {
	if v == "" {
		return v
	}
	return redactedText
}

// formatRedacted writes v, a redacted copy typed as a method-less local type, under the
// verb and flags fmt called Format with. Under %#v it names the public type rather than
// the local one.
func formatRedacted(f fmt.State, verb rune, publicName string, v any) {
	out := fmt.Sprintf(fmt.FormatString(f, verb), v)
	if verb == 'v' && f.Flag('#') {
		out = strings.Replace(out, "hey.plain{", "hey."+publicName+"{", 1)
	}
	_, _ = fmt.Fprint(f, out)
}

func (v Credentials) redacted() Credentials {
	v.AccessToken = redactedMember(v.AccessToken)
	v.RefreshToken = redactedMember(v.RefreshToken)
	return v
}

// Format renders AccessToken and RefreshToken as [REDACTED].
func (v Credentials) Format(f fmt.State, verb rune) {
	type plain Credentials
	formatRedacted(f, verb, "Credentials", plain(v.redacted()))
}

// LogValue renders AccessToken and RefreshToken as [REDACTED] in slog.
func (v Credentials) LogValue() slog.Value {
	type plain Credentials
	return slog.AnyValue(plain(v.redacted()))
}
