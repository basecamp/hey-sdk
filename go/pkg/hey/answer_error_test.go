package hey

import (
	"context"
	"errors"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// Every convenience that makes an error of a keyed create's answer itself, rather than through
// CheckResponse, fails carrying the key the create went out with (answerError): a redirect it
// takes as a refusal, a 409 it words, a 400 it reads as "nothing to undo", a success that
// names nothing it can read.
func TestConvenienceErrorsCarryTheCreatesKey(t *testing.T) {
	family := func(w http.ResponseWriter) {
		w.Header().Set("Location", "/accounts/7/family_reactivations/new")
		w.WriteHeader(http.StatusSeeOther)
	}
	// A success that names nothing the convenience can read: no label, no snippet.
	created := func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusCreated)
	}
	reply := generated.CalendarEventReply{SenderEmailAddress: "me@hey.com", Status: "accepted"}
	cases := []struct {
		name    string
		respond func(w http.ResponseWriter)
		call    func(ctx context.Context, c *Client) error
		code    string
	}{
		{"CalendarEvents.Reply", family, func(ctx context.Context, c *Client) error {
			_, err := c.CalendarEvents().Reply(ctx, 5, reply)
			return err
		}, CodeAPI},
		{"CalendarEvents.ReplyToEntryIcalEvent", family, func(ctx context.Context, c *Client) error {
			return c.CalendarEvents().ReplyToEntryIcalEvent(ctx, 3, 4, generated.EntryIcalEventReply{SenderEmailAddress: "me@hey.com", Status: "accepted"})
		}, CodeAPI},
		{"CalendarEvents.SyncEntryIcalEvent", family, func(ctx context.Context, c *Client) error {
			return c.CalendarEvents().SyncEntryIcalEvent(ctx, 3, 4, 9)
		}, CodeAPI},
		{"Calendars.ImportIcalFile", family, func(ctx context.Context, c *Client) error {
			return c.Calendars().ImportIcalFile(ctx, "signed", 9)
		}, CodeAPI},
		{"TimeTracks.Start", func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"a time track is already running"}`))
		}, func(ctx context.Context, c *Client) error {
			_, err := c.TimeTracks().Start(ctx)
			return err
		}, CodeConflict},
		{"Folders.Create", created, func(ctx context.Context, c *Client) error {
			_, err := c.Folders().Create(ctx, "Receipts")
			return err
		}, CodeAPI},
		{"Snippets.Create", created, func(ctx context.Context, c *Client) error {
			_, err := c.Snippets().Create(ctx, "Thanks", "Thank you")
			return err
		}, CodeAPI},
		{"Topics.UndoSend", func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{}`))
		}, func(ctx context.Context, c *Client) error {
			_, err := c.Topics().UndoSend(ctx, 8)
			return err
		}, CodeAPI},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newConsistencyServer(t, func(w http.ResponseWriter, r *http.Request, n int) {
				w.Header().Set("X-Request-Id", "req-1")
				tc.respond(w)
			})
			ctx := WithRequestOptions(context.Background(), RequestOptions{IdempotencyKey: "key-conv"})
			err := tc.call(ctx, consistencyClient(s))
			var sdkErr *Error
			if !errors.As(err, &sdkErr) {
				t.Fatalf("err = %v, want an *Error", err)
			}
			if sdkErr.IdempotencyKey != "key-conv" || sdkErr.RequestID != "req-1" || sdkErr.Code != tc.code {
				t.Fatalf("err = %+v, want %s under key-conv with request id req-1", sdkErr, tc.code)
			}
			if got := s.recorded()[0].Header.Get("Idempotency-Key"); got != "key-conv" {
				t.Fatalf("the create went out under %q, want key-conv", got)
			}
		})
	}
}

// core is the files that may read a response's request id or a request's key, and write
// either onto an *Error: CheckResponse and answerError, the keying itself, the transport, and
// the error type's own constructors.
var core = map[string]bool{"helpers.go": true, "idempotency.go": true, "client.go": true, "errors.go": true}

// Only the core reads a response's X-Request-Id or a request's Idempotency-Key, or writes
// either onto an *Error, so every other file of the package — every convenience — makes an
// error of a response through answerError (or formAnswerError), which reads both.
//
// What it holds: in the package's non-test files outside core, no call of sentIdempotencyKey,
// no Header.Get of X-Request-Id, and no assignment or composite-literal field of an *Error's
// RequestID or IdempotencyKey, by the type checker's reading; and no error constructor
// (ErrAPI, ErrConflict and the rest) given an answer's status — an argument that reads a
// StatusCode or a local named status — outside an answerError or formAnswerError call. What
// it cannot see: an error built from an answer whose status it holds under another name, or
// without its status at all; a wrapper defined in core that a convenience calls in
// answerError's place; or code outside this package.
func TestOnlyAnswerErrorKeysAResponse(t *testing.T) {
	fset := token.NewFileSet()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Types: map[ast.Expr]types.TypeAndValue{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	pkg, err := conf.Check("github.com/basecamp/hey-sdk/go/pkg/hey", fset, files, info)
	if err != nil {
		t.Fatal(err)
	}
	errorType := pkg.Scope().Lookup("Error").Type()
	guarded := func(field string) bool { return field == "RequestID" || field == "IdempotencyKey" }
	isError := func(t types.Type) bool {
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		return types.Identical(t, errorType)
	}
	var found []string
	report := func(n ast.Node, what string) {
		found = append(found, fset.Position(n.Pos()).String()+": "+what)
	}
	readsStatus := func(e ast.Expr) bool {
		reads := false
		ast.Inspect(e, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				reads = reads || n.Sel.Name == "StatusCode"
			case *ast.Ident:
				reads = reads || n.Name == "status"
			}
			return !reads
		})
		return reads
	}
	for _, f := range files {
		if core[filepath.Base(fset.Position(f.Pos()).Filename)] {
			continue
		}
		answered := map[ast.Node]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if id, ok := call.Fun.(*ast.Ident); ok && (id.Name == "answerError" || id.Name == "formAnswerError") {
					for _, arg := range call.Args {
						answered[arg] = true
					}
				}
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if id, ok := n.Fun.(*ast.Ident); ok && strings.HasPrefix(id.Name, "Err") && !answered[n] && len(n.Args) > 0 && readsStatus(n.Args[0]) {
					report(n, "makes an error of an answer's status outside answerError")
				}
				if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "sentIdempotencyKey" {
					report(n, "reads a request's key")
				}
				if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Get" && len(n.Args) == 1 {
					if lit, ok := n.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if v, _ := strconv.Unquote(lit.Value); strings.EqualFold(v, "X-Request-Id") {
							report(n, "reads a response's request id")
						}
					}
				}
			case *ast.AssignStmt:
				for _, lhs := range n.Lhs {
					if sel, ok := lhs.(*ast.SelectorExpr); ok && guarded(sel.Sel.Name) && isError(info.Types[sel.X].Type) {
						report(n, "writes *Error."+sel.Sel.Name)
					}
				}
			case *ast.CompositeLit:
				if tv, ok := info.Types[n]; ok && isError(tv.Type) {
					for _, elt := range n.Elts {
						if kv, ok := elt.(*ast.KeyValueExpr); ok {
							if key, ok := kv.Key.(*ast.Ident); ok && guarded(key.Name) {
								report(n, "writes Error."+key.Name)
							}
						}
					}
				}
			}
			return true
		})
	}
	if len(found) > 0 {
		t.Fatalf("make the error through answerError (helpers.go), not by hand:\n%s", strings.Join(found, "\n"))
	}
	if _, err := os.Stat("helpers.go"); err != nil {
		t.Fatal("answerError's file is gone, so the guard guards nothing")
	}
}
