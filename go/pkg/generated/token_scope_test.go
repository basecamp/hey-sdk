package generated

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// unsignedScopeLine is what scripts/merge-behavior-model writes for an operation HEY takes
// without credentials.
const unsignedScopeLine = "OAuth scope: none; HEY takes it without credentials."

// methodSuffix is what a generated method adds to its operation's id: the raw-body form,
// a typed body form, and either of those or the bare id with WithResponse after it.
var methodSuffix = regexp.MustCompile(`^(With\w*Body)?(WithResponse)?$`)

// Every generated method of Client and ClientWithResponses says, in its doc comment, which
// token scope its operation needs: the behavior model's summary, or for an unsigned
// operation that it needs none. The line is read from client.gen.go's own comments, as a
// caller's editor shows them.
func TestEveryOperationMethodDocumentsItsTokenScope(t *testing.T) {
	want := expectedScopeLines(t)

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "client.gen.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}

	operations := make([]string, 0, len(operationMetadata))
	for operation := range operationMetadata {
		operations = append(operations, operation)
	}
	// Longest first, so CreateBoxDesignation is not read as CreateBox plus a suffix.
	slices.SortFunc(operations, func(a, b string) int { return len(b) - len(a) })

	covered := map[string]map[string]bool{"Client": {}, "ClientWithResponses": {}}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || !fn.Name.IsExported() {
			continue
		}
		receiver := receiverName(fn)
		if covered[receiver] == nil {
			continue
		}
		operation := operationOf(fn.Name.Name, operations)
		if operation == "" {
			continue
		}
		line, ok := want[operation]
		if !ok {
			t.Errorf("%s has no entry in behavior-model.json", operation)
			continue
		}
		if !slices.Contains(docLines(fn.Doc), line) {
			t.Errorf("(*%s).%s doc comment lacks %q:\n%s", receiver, fn.Name.Name, line, fn.Doc.Text())
		}
		covered[receiver][operation] = true
	}

	for receiver, seen := range covered {
		if len(seen) != len(operationMetadata) {
			t.Errorf("%s methods cover %d of %d operations", receiver, len(seen), len(operationMetadata))
		}
	}
}

// One signed and one unsigned operation, written out, so a regression that empties or
// garbles every line at once still fails against text a person wrote.
func TestKnownOperationsCarryTheirTokenScopeLine(t *testing.T) {
	src, err := os.ReadFile("client.gen.go")
	if err != nil {
		t.Fatal(err)
	}
	for method, line := range map[string]string{
		"func (c *Client) ListBoxes(":                            "// OAuth scope: `read`.",
		"func (c *ClientWithResponses) ListBoxesWithResponse(":   "// OAuth scope: `read`.",
		"func (c *Client) CreateToken(":                          "// " + unsignedScopeLine,
		"func (c *ClientWithResponses) CreateTokenWithResponse(": "// " + unsignedScopeLine,
	} {
		before, _, found := strings.Cut(string(src), method)
		if !found {
			t.Fatalf("client.gen.go has no %s", method)
		}
		lines := strings.Split(strings.TrimRight(before, "\n"), "\n")
		if last := lines[len(lines)-1]; last != line {
			t.Errorf("%s is preceded by %q, want %q", method, last, line)
		}
	}
}

func expectedScopeLines(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../../../behavior-model.json")
	if err != nil {
		t.Fatal(err)
	}
	var model struct {
		Operations map[string]struct {
			Unsigned   bool `json:"unsigned"`
			TokenScope *struct {
				Summary string `json:"summary"`
			} `json:"token_scope"`
		} `json:"operations"`
	}
	if err := json.Unmarshal(raw, &model); err != nil {
		t.Fatal(err)
	}
	lines := make(map[string]string, len(model.Operations))
	for operation, semantics := range model.Operations {
		switch {
		case semantics.Unsigned:
			lines[operation] = unsignedScopeLine
		case semantics.TokenScope != nil && semantics.TokenScope.Summary != "":
			lines[operation] = semantics.TokenScope.Summary
		default:
			t.Errorf("%s is signed but has no token_scope summary", operation)
		}
	}
	return lines
}

func receiverName(fn *ast.FuncDecl) string {
	if star, ok := fn.Recv.List[0].Type.(*ast.StarExpr); ok {
		if ident, ok := star.X.(*ast.Ident); ok {
			return ident.Name
		}
	}
	return ""
}

func operationOf(method string, operations []string) string {
	for _, operation := range operations {
		if rest, ok := strings.CutPrefix(method, operation); ok && methodSuffix.MatchString(rest) {
			return operation
		}
	}
	return ""
}

func docLines(doc *ast.CommentGroup) []string {
	if doc == nil {
		return nil
	}
	return strings.Split(doc.Text(), "\n")
}
