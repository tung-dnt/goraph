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
