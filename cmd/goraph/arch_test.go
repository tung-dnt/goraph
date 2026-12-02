package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tung-dnt/goraph/internal/arch"
	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/schematest"
)

const archFixtures = "../../testdata/arch"

func TestArchCheckExitCodes(t *testing.T) {
	if code, out := goraph(t, "-C", archFixtures+"/ARC-018/negative", "arch", "check"); code != diag.ExitPass || !strings.Contains(out, "0 diagnostics") {
		t.Errorf("a clean module: exit %d\n%s", code, out)
	}
	code, out := goraph(t, "-C", archFixtures+"/ARC-018/positive", "arch", "check")
	if code != diag.ExitViolation || !strings.Contains(out, "FAIL      ARC-018 internal/domain imports github.com/aws/aws-sdk-go-v2/aws") || !strings.Contains(out, "internal/domain/domain.go:4:2") {
		t.Errorf("a violation: exit %d\n%s", code, out)
	}

	var stdout bytes.Buffer
	if code := run([]string{"-C", archFixtures + "/ARC-018/positive", "arch", "check", "--format", "json"}, &stdout, &stdout); code != diag.ExitViolation {
		t.Errorf("json: exit %d", code)
	}
	var doc any
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if err := schematest.Validate(t, "diagnostic.schema.json", doc); err != nil {
		t.Errorf("the report does not follow the schema: %v\n%s", err, stdout.String())
	}
	var rep diag.Report
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Diagnostics) != 1 || rep.Diagnostics[0].RuleID != "ARC-018" || rep.Validators[0].ID != "goraph-arch" {
		t.Errorf("report %+v", rep)
	}
}

func TestArchCheckConfigurationErrorsExit2(t *testing.T) {
	policy := func(yaml string) string {
		dir := t.TempDir()
		for name, content := range map[string]string{"go.mod": "module example.com/fx\n\ngo 1.27\n", "a/a.go": "package a\n", arch.File: yaml} {
			p := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	noFile := policy("")
	if err := os.Remove(filepath.Join(noFile, filepath.FromSlash(arch.File))); err != nil {
		t.Fatal(err)
	}
	withFile := policy("version: 1\nlayers: {a: {match: [a]}}\n")
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no go.mod", []string{"-C", t.TempDir(), "arch", "check", "--profile", "lean-go"}, "has no go.mod"},
		{"neither file nor profile", []string{"-C", noFile, "arch", "check"}, "no architecture policy"},
		{"unknown profile", []string{"-C", noFile, "arch", "check", "--profile", "nope"}, `unknown profile "nope"`},
		{"file and profile", []string{"-C", withFile, "arch", "check", "--profile", "lean-go"}, "exists and --profile lean-go was given"},
		{"unknown key", []string{"-C", policy("version: 1\nlayers: {a: {match: [a]}}\nlayer: {}\n"), "arch", "check"}, ".goraph/architecture.yaml:3: field layer not found"},
		{"bad format", []string{"-C", withFile, "arch", "check", "--format", "xml"}, "usage: goraph [-C dir] arch check"},
		{"no subcommand", []string{"-C", withFile, "arch"}, "usage: goraph [-C dir] arch check"},
		{"extra argument", []string{"-C", withFile, "arch", "check", "extra"}, "usage: goraph [-C dir] arch check"},
	}
	for _, c := range cases {
		if code, out := goraph(t, c.args...); code != diag.ExitConfig || !strings.Contains(out, c.want) {
			t.Errorf("%s: exit %d, want 2 and %q\n%s", c.name, code, c.want, out)
		}
	}
}

func TestArchCheckProfileAndToolFailure(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"go.mod": "module example.com/fx\n\ngo 1.27\n", "internal/note/note.go": "package note\n\nimport (\n"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if code, out := goraph(t, "-C", dir, "arch", "check", "--profile", "lean-go"); code != diag.ExitValidator || !strings.Contains(out, "ERROR     validator goraph-arch: go list") {
		t.Errorf("a package that does not parse: exit %d, want 3\n%s", code, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "internal/note/note.go"), []byte("package note\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := goraph(t, "-C", dir, "arch", "check", "--profile", "lean-go")
	if code != diag.ExitViolation || !strings.Contains(out, "internal/note is in no layer; if note is a domain, list it under domains in .goraph/architecture.yaml") {
		t.Errorf("a profile without domains: exit %d\n%s", code, out)
	}
}
