package guard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/schematest"
)

const fixture = "../../testdata/guard/module"

func copyModule(t *testing.T, src string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "module")
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	return dir
}

func copyFixture(t *testing.T) string { return copyModule(t, fixture) }

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, dir string) *diag.Report { return checkTier(t, dir, "") }

func checkTier(t *testing.T, dir, tier string) *diag.Report {
	t.Helper()
	rep, err := Check(context.Background(), dir, "test", Options{Tier: tier})
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func failing(rep *diag.Report) map[string]string {
	got := map[string]string{}
	for _, d := range rep.Diagnostics {
		if d.Status == diag.Fail {
			got[d.Location.File] = d.RuleID
		}
	}
	return got
}

// positives are the fixture files that fail, by the rule that reports each.
var positives = map[string]string{
	"qua000/positive.go": "QUA-000", "qua002/positive.go": "QUA-002", "con006/positive.go": "CON-006",
	"mem006/positive.go": "MEM-006", "mem007/positive.go": "MEM-007", "mem008/positive.go": "MEM-008",
	"ctx001/positive.go": "CTX-001", "ctx002/positive.go": "CTX-002",
}

func without(file string) map[string]string {
	m := maps.Clone(positives)
	delete(m, file)
	return m
}

// TestFixtureModule runs every rule's four fixtures: only the positive ones fail, each under its rule.
func TestFixtureModule(t *testing.T) {
	rep := check(t, fixture)
	want := positives
	if got := failing(rep); !maps.Equal(got, want) {
		t.Fatalf("failing files %v, want %v", got, want)
	}
	if code := rep.ExitCode(); code != diag.ExitViolation {
		t.Fatalf("exit %d, want 1", code)
	}
	if len(rep.Validators) != 1 || rep.Validators[0].Status != diag.Fail || rep.Validators[0].Version != golangciVersion {
		t.Fatalf("validators %+v", rep.Validators)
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
}

func fingerprints(rep *diag.Report) map[string]int {
	out := map[string]int{}
	for _, d := range rep.Diagnostics {
		if d.Location != nil {
			out[d.Fingerprint] = d.Location.Line
		}
	}
	return out
}

func TestFingerprintsSurviveLineMoves(t *testing.T) {
	before := fingerprints(check(t, fixture))
	dir := copyFixture(t)
	for f := range positives {
		p := filepath.Join(dir, f)
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		moved := strings.Replace(string(src), "\n// Positive", strings.Repeat("\n// moved", 10)+"\n// Positive", 1)
		write(t, p, moved)
	}
	after := fingerprints(check(t, dir))
	if len(after) != len(before) {
		t.Fatalf("%d findings after the move, %d before", len(after), len(before))
	}
	for fp, line := range before {
		if after[fp] != line+10 {
			t.Errorf("fingerprint %s: line %d before, %d after (want the same fingerprint 10 lines down)", fp[:12], line, after[fp])
		}
	}
}

func TestUnresolvableToolIsError(t *testing.T) {
	dir := copyFixture(t)
	write(t, filepath.Join(dir, ".goraph/tools.lock"), "tools:\n  golangci-lint:\n    module: "+golangciModule+"\n    version: v2.999.0\n")
	rep := check(t, dir)
	if code := rep.ExitCode(); code != diag.ExitValidator {
		t.Fatalf("exit %d, want 3; validators %+v", code, rep.Validators)
	}
	if v := rep.Validators[0]; v.Status != diag.Error || !strings.Contains(v.Message, "v2.999.0") {
		t.Fatalf("validator %+v, want ERROR naming the version", v)
	}
}

func TestConfiguration(t *testing.T) {
	cases := []struct {
		name, yaml, wantErr string
		wantFail            map[string]string
		wantExit            int
	}{
		{name: "unknown-key", yaml: "version: 1\nprofiles: [go-standard]\nprofile: [go-strict]\n", wantErr: ".goraph/guard.yaml:3: field profile not found"},
		{name: "later-profile", yaml: "version: 1\nprofiles: [go-strict]\n", wantErr: "resolves only [go-standard]"},
		{name: "later-key", yaml: "version: 1\nprofiles: [go-standard]\nbaseline: {mode: no-new-violations}\n", wantErr: "baseline (V5) is not supported"},
		{name: "unknown-rule", yaml: "version: 1\nprofiles: [go-standard]\nrules: {QUA-999: {enabled: false}}\n", wantErr: "unknown rule QUA-999"},
		{name: "disable-rule", yaml: "version: 1\nprofiles: [go-standard]\nrules: {QUA-002: {enabled: false}}\n",
			wantFail: without("qua002/positive.go"), wantExit: 1},
		{name: "lower-severity", yaml: "version: 1\nprofiles: [go-standard]\nrules: {QUA-000: {severity: warning}, QUA-002: {severity: warning}, CON-006: {severity: info}, MEM-006: {severity: warning}, MEM-007: {severity: warning}, MEM-008: {severity: warning}, CTX-001: {severity: warning}, CTX-002: {severity: warning}}\n",
			wantFail: positives, wantExit: 0},
		{name: "rule-tiers", yaml: "version: 1\nprofiles: [go-standard]\nrules: {QUA-000: {tiers: [ci]}}\n", wantErr: "rules.QUA-000.tiers: per-rule tier overrides arrive with V5"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := copyFixture(t)
			write(t, filepath.Join(dir, ConfigFile), c.yaml)
			rep, err := Check(context.Background(), dir, "test", Options{})
			if c.wantErr != "" {
				var ce *ConfigError
				if !errors.As(err, &ce) || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err %v, want a ConfigError containing %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := failing(rep); !maps.Equal(got, c.wantFail) {
				t.Fatalf("failing %v, want %v", got, c.wantFail)
			}
			if code := rep.ExitCode(); code != c.wantExit {
				t.Fatalf("exit %d, want %d", code, c.wantExit)
			}
		})
	}
}

func TestUnknownTierIsConfigurationError(t *testing.T) {
	for _, tier := range []string{"deep", "CI", "nightly"} {
		_, err := Check(context.Background(), fixture, "test", Options{Tier: tier})
		var ce *ConfigError
		if !errors.As(err, &ce) || !strings.Contains(err.Error(), `tier "`+tier+`": want commit or ci`) {
			t.Errorf("tier %q: err %v, want a ConfigError naming the tiers", tier, err)
		}
	}
}

// TestIndependentOfCompiler keeps guard usable on repositories without a graph (ADR 0010): no package of the
// compiler is in guard's transitive dependencies.
func TestIndependentOfCompiler(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range strings.Fields(string(out)) {
		for _, pkg := range []string{"compile", "gen", "ir", "spec", "verify", "workspace", "scaffold"} {
			if dep == "github.com/tung-dnt/goraph/internal/"+pkg {
				t.Errorf("internal/guard depends on %s", dep)
			}
		}
	}
}
