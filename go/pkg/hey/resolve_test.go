package hey

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The URL resolver's shared conformance vectors (docs/url-resolution.md "Conformance").
type resolutionVectors struct {
	Config struct {
		BaseURL string `json:"base_url"`
	} `json:"config"`
	Cases []struct {
		Name    string   `json:"name"`
		URL     string   `json:"url"`
		Origins []string `json:"origins"`
		Expect  struct {
			Error     string `json:"error"`
			Outcome   string `json:"outcome"`
			Kind      string `json:"kind"`
			Operation string `json:"operation"`
			Params    []struct {
				Name  string          `json:"name"`
				Value json.RawMessage `json:"value"`
			} `json:"params"`
			Anchor *int64 `json:"anchor"`
		} `json:"expect"`
	} `json:"cases"`
}

// readResolutionVectors reads the shared vectors. A downloaded module carries this test but
// not the repository's conformance directory, so outside the repository (no openapi.json
// three levels up) the test skips; inside it, a missing file fails.
func readResolutionVectors(t *testing.T) []byte {
	t.Helper()
	root := filepath.Join("..", "..", "..")
	data, err := os.ReadFile(filepath.Join(root, "conformance", "vectors", "url-resolution.json"))
	if err != nil {
		if _, statErr := os.Stat(filepath.Join(root, "openapi.json")); statErr != nil {
			t.Skip("the conformance vectors are not in the module; they run in the repository")
		}
		t.Fatal(err)
	}
	return data
}

func TestResolveURLConformance(t *testing.T) {
	data := readResolutionVectors(t)
	var v resolutionVectors
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Cases) == 0 {
		t.Fatal("no cases")
	}
	cfg := DefaultConfig()
	cfg.BaseURL = v.Config.BaseURL
	client := NewClient(cfg, &StaticTokenProvider{Token: "test"})

	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			got, err := client.ResolveURL(c.URL, WithOrigins(c.Origins...))
			if c.Expect.Error != "" {
				var apiErr *Error
				if !errors.As(err, &apiErr) || apiErr.Code != CodeUsage {
					t.Fatalf("want a usage error, got %v (%+v)", err, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(got.Outcome) != c.Expect.Outcome {
				t.Fatalf("outcome = %q, want %q (%+v)", got.Outcome, c.Expect.Outcome, got.Resource)
			}
			if c.Expect.Outcome != "resource" {
				if got.Resource != nil {
					t.Errorf("resource = %+v, want none", got.Resource)
				}
				return
			}
			r := got.Resource
			if string(r.Kind) != c.Expect.Kind || r.Operation != c.Expect.Operation {
				t.Errorf("kind, operation = %s %s, want %s %s", r.Kind, r.Operation, c.Expect.Kind, c.Expect.Operation)
			}
			if !reflect.DeepEqual(r.Anchor, c.Expect.Anchor) {
				t.Errorf("anchor = %v, want %v", optionalResolvedID(r.Anchor), optionalResolvedID(c.Expect.Anchor))
			}
			want := []ResourceParam{}
			for _, p := range c.Expect.Params {
				var id int64
				var date string
				if json.Unmarshal(p.Value, &id) != nil {
					if err := json.Unmarshal(p.Value, &date); err != nil {
						t.Fatalf("param %s: %s", p.Name, p.Value)
					}
				}
				want = append(want, ResourceParam{Name: p.Name, ID: id, Date: date})
			}
			if !reflect.DeepEqual(r.Params, want) {
				t.Errorf("params = %+v, want %+v", r.Params, want)
			}
		})
	}
}

func optionalResolvedID(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

// Every kind in the table is reachable by at least one vector, so a kind added
// without one fails here rather than ships untested.
func TestResolveURLVectorsCoverEveryKind(t *testing.T) {
	data := readResolutionVectors(t)
	var v resolutionVectors
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, c := range v.Cases {
		covered[c.Expect.Kind] = true
	}
	for _, r := range resourceRoutes {
		if !covered[string(r.kind)] {
			t.Errorf("no vector resolves to %s", r.kind)
		}
	}
}

func TestResolveURLPlainHTTPBaseURL(t *testing.T) {
	cfg := DefaultConfig()
	cfg.BaseURL = "http://hey.internal.example:3000"
	cfg.AllowPlainHTTP = true
	client := NewClient(cfg, &StaticTokenProvider{Token: "test"})
	got, err := client.ResolveURL("http://hey.internal.example:3000/topics/1000008#__entry_1000011")
	if err != nil {
		t.Fatal(err)
	}
	if got.Outcome != ResolvedResource || got.Resource.Kind != ResourceKindTopic {
		t.Fatalf("got %+v", got)
	}
	if id, ok := got.Resource.ID("topicId"); !ok || id != 1000008 {
		t.Fatalf("topicId = %d, %v", id, ok)
	}
	if got.Resource.Anchor == nil || *got.Resource.Anchor != 1000011 {
		t.Fatalf("anchor = %v", got.Resource.Anchor)
	}
	if got, _ := client.ResolveURL("https://app.hey.com/topics/1000008"); got.Outcome != ResolvedForeign {
		t.Fatalf("the default origin resolved for a client on another base URL: %+v", got)
	}
}

func TestResolveURLBaseOriginAsParsed(t *testing.T) {
	cfg := DefaultConfig()
	cfg.BaseURL = "https://example.test:"
	client := NewClient(cfg, &StaticTokenProvider{Token: "test"})
	got, err := client.ResolveURL("https://example.test/topics/42")
	if err != nil {
		t.Fatal(err)
	}
	if got.Outcome != ResolvedResource {
		t.Fatalf("the base URL's parsed origin was refused: %+v", got)
	}
}

func TestResolveURLDateAccessor(t *testing.T) {
	client := NewClient(DefaultConfig(), &StaticTokenProvider{Token: "test"})
	got, err := client.ResolveURL("https://app.hey.com/calendar/days/2026-12-08/journal_entry")
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := got.Resource.Date("day"); !ok || d != "2026-12-08" {
		t.Fatalf("day = %q, %v", d, ok)
	}
	if _, ok := got.Resource.ID("day"); ok {
		t.Fatal("a date label read as an id")
	}
}
