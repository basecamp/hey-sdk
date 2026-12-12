// Package generate provides code generation directives for the HEY SDK.
//
// Run `go generate ./...` from the go directory to regenerate the client code.
//
// The generator reads openapi.json with each operation's idempotency decided from
// the x-hey-idempotent override, behavior-model.json and the verb, written onto the
// operation as x-go-idempotent by scripts/merge-behavior-model, which also writes the
// token scope line each method's doc comment carries as x-go-token-scope. The merged document is
// a build intermediate and is not checked in. scripts/collapse-open-enums then reads its
// open enums (anyOf [known values, string] beside x-hey-open-enum) back as one enum, so
// oapi-codegen writes a named string type with known-value constants, not a union.
//
//go:generate ../scripts/merge-behavior-model ../openapi.json ../behavior-model.json openapi.behavior.json
//go:generate ../scripts/collapse-open-enums openapi.behavior.json openapi.behavior.json
//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.behavior.json
package generate
