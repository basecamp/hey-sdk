package oauth

import (
	"fmt"
	"log/slog"
	"strings"
)

// SECURITY.md "Bearer members render redacted": the tokens a grant answers, and the
// code, verifier, refresh token and client secret a request trades, render as
// [REDACTED] under every fmt verb and in slog. The member keeps its type and value, so
// reading it, sending it and comparing are unchanged.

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
		out = strings.Replace(out, "oauth.plain{", "oauth."+publicName+"{", 1)
	}
	_, _ = fmt.Fprint(f, out)
}

func (v Token) redacted() Token {
	v.AccessToken = redactedMember(v.AccessToken)
	v.RefreshToken = redactedMember(v.RefreshToken)
	return v
}

// Format renders AccessToken and RefreshToken as [REDACTED].
func (v Token) Format(f fmt.State, verb rune) {
	type plain Token
	formatRedacted(f, verb, "Token", plain(v.redacted()))
}

// LogValue renders AccessToken and RefreshToken as [REDACTED] in slog.
func (v Token) LogValue() slog.Value {
	type plain Token
	return slog.AnyValue(plain(v.redacted()))
}

func (v ExchangeRequest) redacted() ExchangeRequest {
	v.Code = redactedMember(v.Code)
	v.CodeVerifier = redactedMember(v.CodeVerifier)
	v.ClientSecret = redactedMember(v.ClientSecret)
	return v
}

// Format renders Code, CodeVerifier and ClientSecret as [REDACTED].
func (v ExchangeRequest) Format(f fmt.State, verb rune) {
	type plain ExchangeRequest
	formatRedacted(f, verb, "ExchangeRequest", plain(v.redacted()))
}

// LogValue renders Code, CodeVerifier and ClientSecret as [REDACTED] in slog.
func (v ExchangeRequest) LogValue() slog.Value {
	type plain ExchangeRequest
	return slog.AnyValue(plain(v.redacted()))
}

func (v RefreshRequest) redacted() RefreshRequest {
	v.RefreshToken = redactedMember(v.RefreshToken)
	v.ClientSecret = redactedMember(v.ClientSecret)
	return v
}

// Format renders RefreshToken and ClientSecret as [REDACTED].
func (v RefreshRequest) Format(f fmt.State, verb rune) {
	type plain RefreshRequest
	formatRedacted(f, verb, "RefreshRequest", plain(v.redacted()))
}

// LogValue renders RefreshToken and ClientSecret as [REDACTED] in slog.
func (v RefreshRequest) LogValue() slog.Value {
	type plain RefreshRequest
	return slog.AnyValue(plain(v.redacted()))
}
