// Package schematest validates documents against the JSON schemas in schemas/, for tests.
package schematest

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Root returns the repository root: the nearest ancestor of the working directory holding schemas/.
func Root(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "schemas")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("schemas/ not found above the working directory")
		}
		dir = parent
	}
}

// Validate checks doc (decoded JSON or YAML: maps, slices, strings, numbers) against schemas/<name>.
func Validate(t testing.TB, name string, doc any) error {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(Root(t), "schemas", name))
	if err != nil {
		t.Fatal(err)
	}
	schemaDoc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(name, schemaDoc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile(name)
	if err != nil {
		t.Fatal(err)
	}
	// Round-trip through JSON so YAML-decoded ints and maps have the types the validator expects.
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return s.Validate(inst)
}
