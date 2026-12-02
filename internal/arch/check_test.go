package arch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/rules"
	"github.com/tung-dnt/goraph/internal/schematest"
)

// writeModule makes a module of the files (go.mod included unless given) and returns its root.
func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if _, ok := files["go.mod"]; !ok {
		files["go.mod"] = "module " + testModule + "\n\ngo 1.27\n"
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func check(t *testing.T, dir string, opts Options) *diag.Report {
	t.Helper()
	rep, err := Check(context.Background(), dir, "test", opts)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

// verdicts lists the diagnostics that are not PASS as "<status> <rule> <symbol>", the form of an expect file.
func verdicts(rep *diag.Report) []string {
	var out []string
	for _, d := range rep.Diagnostics {
		if d.Status != diag.Pass {
			out = append(out, strings.ToLower(string(d.Status))+" "+d.RuleID+" "+d.Location.Symbol)
		}
	}
	slices.Sort(out)
	return out
}

func readExpect(t *testing.T, dir string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "expect"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) == "pass" {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	slices.Sort(lines)
	return lines
}

// TestFixtures runs every testdata/arch/<rule>/<kind> module, which holds its own policy and an expect file:
// "pass", or one "fail <rule> <package>" or "unknown <rule> <package>" line per finding, where a finding of
// the capability checks names a function (internal/queries.Refresh) instead of a package. A positive fixture must
// fail its own rule, a negative and a false-positive one must pass.
func TestFixtures(t *testing.T) {
	root := schematest.Root(t)
	dirs, err := filepath.Glob(filepath.Join(root, "testdata/arch/*/*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("fixtures: %v, %d dirs", err, len(dirs))
	}
	ran := map[string]bool{}
	for _, dir := range dirs {
		rule, kind := filepath.Base(filepath.Dir(dir)), filepath.Base(dir)
		ran[rule+"/"+kind] = true
		t.Run(rule+"/"+kind, func(t *testing.T) {
			t.Parallel()
			want := readExpect(t, dir)
			switch kind {
			case "positive":
				if len(want) == 0 {
					t.Fatal("a positive fixture must fail")
				}
			case "negative", "false_positive":
				if len(want) != 0 {
					t.Fatal("a negative and a false-positive fixture must pass")
				}
			}
			for _, line := range want {
				if !strings.HasPrefix(line, "fail "+rule+" ") && !strings.HasPrefix(line, "unknown "+rule+" ") {
					t.Errorf("expect line %q is not a failure of %s", line, rule)
				}
			}

			rep := check(t, dir, Options{})
			if got := verdicts(rep); !slices.Equal(got, want) {
				t.Fatalf("findings %q, want %q", got, want)
			}
			wantExit := diag.ExitPass
			if len(want) > 0 {
				wantExit = diag.ExitViolation
			}
			if got := rep.ExitCode(); got != wantExit {
				t.Errorf("exit %d, want %d", got, wantExit)
			}
			var buf bytes.Buffer
			if err := diag.WriteJSON(&buf, rep); err != nil {
				t.Fatal(err)
			}
			var doc any
			if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
			if err := schematest.Validate(t, "diagnostic.schema.json", doc); err != nil {
				t.Fatalf("report does not follow the schema: %v\n%s", err, buf.String())
			}
		})
	}

	reg, err := rules.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range reg.Rules {
		if !strings.HasPrefix(r.Detector.Analyzer, "arch-") {
			continue
		}
		for kind, ref := range map[string]string{"positive": r.Fixtures.Positive, "negative": r.Fixtures.Negative, "boundary": r.Fixtures.Boundary, "false_positive": r.Fixtures.FalsePositive} {
			if want := "testdata/arch/" + r.ID + "/" + kind; ref != want || !ran[r.ID+"/"+kind] {
				t.Errorf("%s %s fixture is %q, want %q, a module this test runs", r.ID, kind, ref, want)
			}
		}
	}
}

func TestFindingsPointAtTheImportAndKeepTheirFingerprint(t *testing.T) {
	src := func(pad int) map[string]string {
		return map[string]string{
			".goraph/architecture.yaml": "version: 1\nlayers:\n  a: {match: [a]}\n  b: {match: [b]}\n",
			"a/a.go":                    "package a\n" + strings.Repeat("\n// padding\n", pad) + "\nimport (\n\t\"fmt\"\n\talias \"" + testModule + "/b\"\n)\n\nvar _ = fmt.Sprint\nvar _ = alias.X\n",
			"b/b.go":                    "package b\n\nvar X int\n",
		}
	}
	first := check(t, writeModule(t, src(0)), Options{})
	moved := check(t, writeModule(t, src(5)), Options{})
	if len(first.Diagnostics) != 1 || len(moved.Diagnostics) != 1 {
		t.Fatalf("diagnostics %+v and %+v, want one each", first.Diagnostics, moved.Diagnostics)
	}
	d, m := first.Diagnostics[0], moved.Diagnostics[0]
	if d.RuleID != "ARC-002" || d.Status != diag.Fail || d.Severity != diag.SevError {
		t.Errorf("diagnostic %+v", d)
	}
	if d.Location.File != "a/a.go" || d.Location.Line != 5 || d.Location.Column != 2 || d.Location.Symbol != "a" {
		t.Errorf("the finding is at %+v, want a/a.go:5:2 (a), the import with its alias", *d.Location)
	}
	if d.Remediation == nil || d.Evidence == nil || d.Evidence.Detector != "goraph-arch" {
		t.Errorf("remediation %+v, evidence %+v", d.Remediation, d.Evidence)
	}
	if m.Location.Line != d.Location.Line+10 {
		t.Errorf("padding moved the import to line %d, want %d", m.Location.Line, d.Location.Line+10)
	}
	if m.Fingerprint != d.Fingerprint {
		t.Error("a finding must keep its fingerprint when the import moves down the file")
	}
	if first.Validators[0].ID != "goraph-arch" || first.Validators[0].Status != diag.Fail {
		t.Errorf("validators %+v", first.Validators)
	}
}

func TestRequiredLayerNeedsAPackagePerDomain(t *testing.T) {
	files := map[string]string{
		".goraph/architecture.yaml": "version: 1\ndomains: {auth: [], note: []}\nlayers:\n  root: {match: [\"internal/{domain}\"], required: true}\n  rules: {match: [\"internal/{domain}/domain\"]}\n",
		"internal/note/note.go":     "package note\n",
		"internal/note/domain/d.go": "package domain\n",
		"internal/auth/domain/d.go": "package domain\n", // the rules without their business root
	}
	rep := check(t, writeModule(t, files), Options{})
	if got, want := verdicts(rep), []string{"fail ARC-016 domains.auth"}; !slices.Equal(got, want) {
		t.Fatalf("findings %q, want %q", got, want)
	}
	if msg := rep.Diagnostics[0].Message; !strings.Contains(msg, "domain auth has no package in layer root") {
		t.Errorf("message %q", msg)
	}
	files["internal/auth/auth.go"] = "package auth\n"
	if got := verdicts(check(t, writeModule(t, files), Options{})); len(got) != 0 {
		t.Errorf("with the root package: %q", got)
	}
}

func TestLaxModeReportsUnknownAndStillBlocks(t *testing.T) {
	rep := check(t, writeModule(t, map[string]string{
		".goraph/architecture.yaml": "version: 1\nstrict: false\nlayers:\n  a: {match: [a]}\n  also: {match: [a]}\n",
		"a/a.go":                    "package a\n",
		"c/c.go":                    "package c\n",
	}), Options{})
	if got, want := verdicts(rep), []string{"unknown ARC-016 c", "unknown ARC-017 a"}; !slices.Equal(got, want) {
		t.Fatalf("findings %q, want %q", got, want)
	}
	if code := rep.ExitCode(); code != diag.ExitViolation {
		t.Errorf("exit %d: an UNKNOWN required rule still blocks", code)
	}
}

func TestPackagesTheCheckCannotPlaceAreReportedOnceAndTheirEdgesSkipped(t *testing.T) {
	rep := check(t, writeModule(t, map[string]string{
		".goraph/architecture.yaml": "version: 1\nexclude: [gen/**]\nlayers:\n  a: {match: [a]}\n",
		"a/a.go":                    "package a\n\nimport (\n\t_ \"" + testModule + "/unplaced\"\n\t_ \"" + testModule + "/gen/x\"\n)\n",
		"unplaced/u.go":             "package unplaced\n",
		"gen/x/x.go":                "package x\n",
	}), Options{})
	if got, want := verdicts(rep), []string{"fail ARC-016 unplaced"}; !slices.Equal(got, want) {
		t.Fatalf("findings %q, want %q: an edge to an unplaced or excluded package has no layer to be judged against", got, want)
	}
}

func TestCgoPseudoImportIsNotAnImport(t *testing.T) {
	rep := check(t, writeModule(t, map[string]string{
		".goraph/architecture.yaml": "version: 1\nlayers:\n  a: {match: [a]}\n",
		"a/a.go":                    "package a\n\nimport \"C\"\nimport \"unsafe\"\n\nvar _ unsafe.Pointer\n",
	}), Options{})
	if got := verdicts(rep); len(got) != 0 {
		t.Errorf("findings %q: C is not a package, and unsafe is the standard library", got)
	}
}

func TestProfileAloneHintsAtTheDomainsTable(t *testing.T) {
	dir := writeModule(t, map[string]string{"internal/note/note.go": "package note\n"})
	rep := check(t, dir, Options{Profile: "lean-go"})
	if got, want := verdicts(rep), []string{"fail ARC-016 internal/note"}; !slices.Equal(got, want) {
		t.Fatalf("findings %q, want %q", got, want)
	}
	if msg := rep.Diagnostics[0].Message; !strings.Contains(msg, "if note is a domain, list it under domains in .goraph/architecture.yaml") {
		t.Errorf("message %q", msg)
	}
}

func TestToolFailuresAreErrorsAndConfigurationIsExit2(t *testing.T) {
	rep := check(t, writeModule(t, map[string]string{
		".goraph/architecture.yaml": "version: 1\nlayers:\n  a: {match: [a]}\n",
		"a/a.go":                    "package a\n\nimport (\n",
	}), Options{})
	if rep.ExitCode() != diag.ExitValidator || rep.Validators[0].Status != diag.Error || !strings.Contains(rep.Validators[0].Message, "a/a.go:") {
		t.Errorf("a package that does not parse: exit %d, validators %+v", rep.ExitCode(), rep.Validators)
	}

	rep = check(t, writeModule(t, map[string]string{".goraph/architecture.yaml": "version: 1\nlayers:\n  a: {match: [a]}\n"}), Options{})
	if rep.ExitCode() != diag.ExitValidator || !strings.Contains(rep.Validators[0].Message, "no package with Go source files") {
		t.Errorf("a module without packages: exit %d, validators %+v", rep.ExitCode(), rep.Validators)
	}

	rep = check(t, writeModule(t, map[string]string{
		".goraph/architecture.yaml": "version: 1\nlayers:\n  a: {match: [a]}\n",
		"go.mod":                    "this is not a go.mod\n",
		"a/a.go":                    "package a\n",
	}), Options{})
	if rep.ExitCode() != diag.ExitValidator || !strings.Contains(rep.Validators[0].Message, "go.mod") {
		t.Errorf("a go.mod that does not parse: exit %d, validators %+v", rep.ExitCode(), rep.Validators)
	}

	_, err := Check(context.Background(), t.TempDir(), "test", Options{Profile: "lean-go"})
	var ce *ConfigError
	if !errors.As(err, &ce) || !strings.Contains(err.Error(), "has no go.mod") {
		t.Errorf("a directory without go.mod: %v", err)
	}
}

// goraph-native is the layout the compiler generates: the profile accepts examples/hrm, and refuses a leaf that
// reaches past its allowlist.
func TestGoraphNativeProfileOnTheExample(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "hrm")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(schematest.Root(t), "examples/hrm"))); err != nil {
		t.Fatal(err)
	}
	policy := filepath.Join(dir, filepath.FromSlash(File))
	if err := os.MkdirAll(filepath.Dir(policy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(policy, []byte("version: 1\nextends: goraph-native\ndomains: {hrm: []}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rep := check(t, dir, Options{}); len(rep.Diagnostics) != 0 || rep.ExitCode() != diag.ExitPass {
		t.Fatalf("examples/hrm under goraph-native: %q, exit %d", verdicts(rep), rep.ExitCode())
	}

	leaf := filepath.Join(dir, "internal/hrm/commands/deduct_balance.go")
	src, err := os.ReadFile(leaf)
	if err != nil {
		t.Fatal(err)
	}
	broken := strings.Replace(string(src), "import ", "import _ \"net/http\"\nimport ", 1)
	if err := os.WriteFile(leaf, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, want := verdicts(check(t, dir, Options{})), []string{"fail ARC-002 internal/hrm/commands"}; !slices.Equal(got, want) {
		t.Errorf("a leaf that imports net/http: %q, want %q", got, want)
	}
}
