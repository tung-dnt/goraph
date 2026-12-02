package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	"github.com/tung-dnt/goraph/internal/schematest"
)

func TestCatalogFollowsTheSchema(t *testing.T) {
	files, err := filepath.Glob("catalog/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("catalog: %v, %d files", err, len(files))
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := yaml.Unmarshal(data, &doc); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if err := schematest.Validate(t, "rule.schema.json", doc); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

// TestFixturesExist holds every implemented rule to its four fixtures (proposal v3 §7).
func TestFixturesExist(t *testing.T) {
	reg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	root := schematest.Root(t)
	for _, r := range reg.Rules {
		if r.Status != "implemented" {
			continue
		}
		for kind, ref := range map[string]string{"positive": r.Fixtures.Positive, "negative": r.Fixtures.Negative, "boundary": r.Fixtures.Boundary, "false_positive": r.Fixtures.FalsePositive} {
			file, _, _ := strings.Cut(ref, ":") // "path:TestName/case" names a test case in a file
			if _, err := os.Stat(filepath.Join(root, file)); err != nil {
				t.Errorf("%s %s fixture %q: %v", r.ID, kind, ref, err)
			}
		}
	}
}

func TestForLinter(t *testing.T) {
	reg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ linter, text, want string }{
		{"errcheck", "Error return value of `os.Remove` is not checked", "QUA-002"},
		{"govet", "copylocks: passes lock by value: example.com/m.Counter contains sync.Mutex", "CON-006"},
		{"govet", "printf: fmt.Sprintf format %d has arg s of wrong type string", "QUA-000"},
		{"ineffassign", "ineffectual assignment to x", "QUA-000"},
		{"bodyclose", "response body must be closed", "MEM-006"},
		{"sqlclosecheck", "Rows/Stmt/NamedStmt was not closed", "MEM-007"},
		{"rowserrcheck", "rows.Err must be checked", "MEM-008"},
		{"govet", "lostcancel: the cancel function returned by context.WithTimeout should be called, not discarded, to avoid a context leak", "CTX-001"},
		{"contextcheck", "Non-inherited new context, use function like `context.WithXXX` instead", "CTX-002"},
	}
	for _, c := range cases {
		if got := reg.ForLinter(c.linter, c.text).ID; got != c.want {
			t.Errorf("ForLinter(%q, %q) = %s, want %s", c.linter, c.text, got, c.want)
		}
	}
}
