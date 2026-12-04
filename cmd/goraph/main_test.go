package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tung-dnt/goraph/internal/arch"
	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/rules"
	"github.com/tung-dnt/goraph/internal/schematest"
)

const example = "../../examples/hrm"

func goraph(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := run(args, &out, &out)
	return code, out.String()
}

// specsOnly copies goraph.yaml, go.mod and specs/ of the example: a workspace that was never generated.
func specsOnly(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	for _, name := range []string{"goraph.yaml", "go.mod"} {
		data, err := os.ReadFile(filepath.Join(example, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.CopyFS(filepath.Join(dst, "specs"), os.DirFS(filepath.Join(example, "specs"))); err != nil {
		t.Fatal(err)
	}
	return dst
}

func fullCopy(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "hrm")
	if err := os.CopyFS(dst, os.DirFS(example)); err != nil {
		t.Fatal(err)
	}
	return dst
}

func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	fsys := os.DirFS(root)
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// jsonReport runs "report --format json" on dir, requires the output to follow schemas/diagnostic.schema.json,
// and returns the exit code and the decoded report.
func jsonReport(t *testing.T, dir string) (int, diag.Report) {
	t.Helper()
	var out bytes.Buffer
	code := run([]string{"-C", dir, "report", "--format", "json"}, &out, &out)
	var doc any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("report output: %v\n%s", err, out.String())
	}
	if err := schematest.Validate(t, "diagnostic.schema.json", doc); err != nil {
		t.Fatalf("report output breaks the diagnostic schema: %v\n%s", err, out.String())
	}
	var rep diag.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	return code, rep
}

func TestExampleConforms(t *testing.T) {
	if code, out := goraph(t, "-C", example, "report"); code != 0 {
		t.Fatalf("report on examples/hrm: exit %d\n%s", code, out)
	}
	code, rep := jsonReport(t, example)
	if code != 0 {
		t.Fatalf("report --format json on examples/hrm: exit %d", code)
	}
	reg, err := rules.Load()
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, r := range reg.Rules {
		known[r.ID] = true
	}
	passed := map[string]bool{}
	for _, d := range rep.Diagnostics {
		if d.Status != diag.Pass {
			t.Errorf("%s %s: %s", d.Status, d.RuleID, d.Message)
		}
		if !known[d.RuleID] {
			t.Errorf("rule %s is not in the registry", d.RuleID)
		}
		passed[d.RuleID] = true
	}
	// The compiler's own checks say so with a PASS per node. ARC-002 and CON-002 are judged by arch, which reports
	// findings and one validator record, not a PASS per node.
	for _, id := range []string{"ARC-020", "ARC-022", "GRF-002", "GRF-003", "GRF-007", "GRF-009"} {
		if !passed[id] {
			t.Errorf("report has no PASS for %s", id)
		}
	}
	if !slices.ContainsFunc(rep.Validators, func(v diag.Validator) bool { return v.ID == "goraph-arch" && v.Status == diag.Pass }) {
		t.Errorf("report has no passing goraph-arch validator, which judges ARC-002 and CON-002: %+v", rep.Validators)
	}
}

// A leaf that breaks one rule twice gets two diagnostics: identical findings of one file must not merge.
func TestRepeatedEvidenceStaysDistinct(t *testing.T) {
	dir := fullCopy(t)
	leaf := "package commands\n\nimport \"example.com/hrm/internal/hrm/domain\"\n\n" +
		"// DeductBalance implements hrm.leave.deduct-balance.\n" +
		"func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {\n" +
		"\t// TODO(goraph): first\n\t// TODO(goraph): second\n\treturn in.Balance, nil\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "internal/hrm/commands/deduct_balance.go"), []byte(leaf), 0o644); err != nil {
		t.Fatal(err)
	}
	_, rep := jsonReport(t, dir)
	var lines []int
	for _, d := range rep.Diagnostics {
		if d.RuleID == "GRF-002" && d.Status == diag.Fail {
			lines = append(lines, d.Location.Line)
		}
	}
	if !slices.Equal(lines, []int{7, 8}) {
		t.Fatalf("GRF-002 findings at lines %v, want [7 8]", lines)
	}
}

// The architecture check needs the policy that generate writes, and a failure of its tools is as visible in the
// Markdown report as it is in the JSON one.
func TestArchitectureCheckProblemsAreSaid(t *testing.T) {
	t.Run("missing policy", func(t *testing.T) {
		dir := fullCopy(t)
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(arch.File))); err != nil {
			t.Fatal(err)
		}
		code, out := goraph(t, "-C", dir, "verify-conformance")
		if code != diag.ExitConfig || !strings.Contains(out, arch.File+" is missing; run goraph generate") {
			t.Fatalf("exit %d, want %d and a request to run generate in\n%s", code, diag.ExitConfig, out)
		}
	})
	t.Run("go list fails", func(t *testing.T) {
		dir := fullCopy(t)
		if err := os.WriteFile(filepath.Join(dir, "internal/hrm/domain/domain.go"), []byte("package domain\n\nimport (\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		code, out := goraph(t, "-C", dir, "report")
		if code != diag.ExitValidator || !strings.Contains(out, "Validator `goraph-arch`: ERROR") {
			t.Fatalf("exit %d, want %d and the failed validator in\n%s", code, diag.ExitValidator, out)
		}
	})
}

func TestGenerateIsDeterministic(t *testing.T) {
	a, b := specsOnly(t), specsOnly(t)
	for _, dir := range []string{a, b} {
		if code, out := goraph(t, "-C", dir, "generate"); code != 0 {
			t.Fatalf("generate: exit %d\n%s", code, out)
		}
	}
	ta, tb := tree(t, a), tree(t, b)
	if len(ta) != len(tb) {
		t.Fatalf("file count differs: %d and %d", len(ta), len(tb))
	}
	for path, data := range ta {
		if tb[path] != data {
			t.Errorf("%s differs between two runs", path)
		}
	}
}

func TestGenerateKeepsImplementedLeaf(t *testing.T) {
	dir := fullCopy(t)
	leaf := filepath.Join(dir, "internal/hrm/commands/deduct_balance.go")
	before, err := os.ReadFile(leaf)
	if err != nil {
		t.Fatal(err)
	}
	if code, out := goraph(t, "-C", dir, "generate"); code != 0 {
		t.Fatalf("generate: exit %d\n%s", code, out)
	}
	after, _ := os.ReadFile(leaf)
	if !bytes.Equal(before, after) {
		t.Fatal("generate rewrote an implemented leaf")
	}
}

// Two domains generate side by side, each with a leaf and an operation named like the other's, under a policy that
// lists both; the command of one calls a query leaf of its domain through the queries package. The workspace builds
// and passes every check.
func TestTwoDomains(t *testing.T) {
	dir := fullCopy(t)
	if err := copyOver(dir, "../../testdata/two-domains"); err != nil {
		t.Fatal(err)
	}
	if code, out := goraph(t, "-C", dir, "generate"); code != 0 {
		t.Fatalf("generate: exit %d\n%s", code, out)
	}
	if got := read(t, filepath.Join(dir, ".goraph/architecture.yaml")); !strings.Contains(got, "domains:\n  hrm: []\n  pay: []\n") {
		t.Errorf("the policy does not list both domains:\n%s", got)
	}
	for _, f := range []string{"internal/pay/domain/domain.go", "internal/pay/commands/approve.go", "internal/pay/queries/preview.go", "internal/hrm/commands/approve.go"} {
		if !exists(filepath.Join(dir, f)) {
			t.Errorf("%s was not generated", f)
		}
	}
	if got := read(t, filepath.Join(dir, "internal/pay/commands/approve.go")); !strings.Contains(got, "queries.BalanceOf(domain.Amount{Days: in.Days})") || !strings.Contains(got, " DeductBalance(domain.Amount{") {
		t.Errorf("the pay command does not call its query leaf through queries and its command leaf as it is:\n%s", got)
	}
	if code, rep := jsonReport(t, dir); code != 0 {
		for _, d := range rep.Diagnostics {
			if d.Status != diag.Pass {
				t.Errorf("%s %s %s: %s", d.Status, d.RuleID, d.Location.File, d.Message)
			}
		}
	}
	if out, err := goCmd(dir, "build", "./..."); err != nil {
		t.Errorf("go build: %v\n%s", err, out)
	}
}

// A repository leaf receives ctx and the sqlc queries; the action that calls it takes the queries and passes them
// on, and a leaf that drops them breaks its signature.
func TestRepositoryLeaf(t *testing.T) {
	dir := fullCopy(t)
	if err := copyOver(dir, "../../testdata/repository-leaf"); err != nil {
		t.Fatal(err)
	}
	if code, out := goraph(t, "-C", dir, "generate"); code != 0 {
		t.Fatalf("generate: exit %d\n%s", code, out)
	}
	op := read(t, filepath.Join(dir, "internal/hrm/commands/approve.go"))
	for _, want := range []string{"auth domain.Authorizer, q *db.Queries, in domain.ApproveInput", " DeductBalance(ctx, q, domain.DeductInput{"} {
		if !strings.Contains(op, want) {
			t.Errorf("commands/approve.go lacks %q:\n%s", want, op)
		}
	}
	if code, rep := jsonReport(t, dir); code != 0 {
		for _, d := range rep.Diagnostics {
			if d.Status != diag.Pass {
				t.Errorf("%s %s %s: %s", d.Status, d.RuleID, d.Location.File, d.Message)
			}
		}
	}
	if out, err := goCmd(dir, "build", "./..."); err != nil {
		t.Errorf("go build: %v\n%s", err, out)
	}

	pure, err := os.ReadFile("../../examples/hrm/internal/hrm/commands/deduct_balance.go")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "internal/hrm/commands/deduct_balance.go"), pure, 0o644); err != nil {
		t.Fatal(err)
	}
	_, rep := jsonReport(t, dir)
	if !slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool {
		return d.RuleID == "GRF-003" && d.Status == diag.Fail && strings.Contains(d.Message, "want func(context.Context, *db.Queries, domain.DeductInput)")
	}) {
		t.Error("a repository leaf without ctx and queries passes GRF-003")
	}
}

// TestRejectionSuite applies each testdata/reject/<case> overlay to a copy of examples/hrm.
// expect lines: "delete <path>", "fail <rule> <symbol-or-file>", "warn <rule> <symbol-or-file>", "pass", "build",
// "test <TestName>", or "validate <message>". A diagnostic is named by its rule and its symbol, or its file when it
// has no symbol. The diagnostics that are not PASS must be exactly the named ones: "fail" for rules whose severity
// is error, "warn" for the others. "pass" says there are none.
func TestRejectionSuite(t *testing.T) {
	cases, err := os.ReadDir("../../testdata/reject")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name(), func(t *testing.T) {
			t.Parallel()
			src := filepath.Join("../../testdata/reject", c.Name())
			dir := fullCopy(t)
			if files := filepath.Join(src, "files"); exists(files) {
				if err := copyOver(dir, files); err != nil {
					t.Fatal(err)
				}
			}
			raw, err := os.ReadFile(filepath.Join(src, "expect"))
			if err != nil {
				t.Fatal(err)
			}
			wantFail, wantWarn := map[string]bool{}, map[string]bool{}
			var pass, build bool
			var test, validate string
			for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
				verb, arg, _ := strings.Cut(line, " ")
				switch verb {
				case "delete":
					if err := os.Remove(filepath.Join(dir, arg)); err != nil {
						t.Fatal(err)
					}
				case "fail":
					wantFail[arg] = true
				case "warn":
					wantWarn[arg] = true
				case "pass":
					pass = true
				case "build":
					build = true
				case "test":
					test = arg
				case "validate":
					validate = arg
				default:
					t.Fatalf("bad expect line %q", line)
				}
			}
			if validate == "" && pass != (len(wantFail)+len(wantWarn) == 0) {
				t.Fatal("expect needs either pass or fail and warn lines")
			}

			if validate != "" {
				if code, out := goraph(t, "-C", dir, "validate"); code != 1 || !strings.Contains(out, validate) {
					t.Fatalf("validate: exit %d, want 1 and %q in\n%s", code, validate, out)
				}
				return
			}

			code, rep := jsonReport(t, dir)
			gotFail, gotWarn := map[string]bool{}, map[string]bool{}
			for _, d := range rep.Diagnostics {
				if d.Status == diag.Pass {
					continue
				}
				key := d.RuleID + " " + cmp.Or(d.Location.Symbol, d.Location.File)
				if d.Severity == diag.SevError {
					gotFail[key] = true
				} else {
					gotWarn[key] = true
				}
			}
			if !maps.Equal(gotFail, wantFail) || !maps.Equal(gotWarn, wantWarn) {
				t.Fatalf("failing diagnostics %v, warnings %v; want %v, %v", gotFail, gotWarn, wantFail, wantWarn)
			}
			if wantCode := map[bool]int{true: 1, false: 0}[len(wantFail) > 0]; code != wantCode {
				t.Fatalf("report exit %d, want %d", code, wantCode)
			}

			if build {
				if outB, err := goCmd(dir, "build", "./..."); err == nil {
					t.Fatalf("go build succeeded, want failure\n%s", outB)
				}
			}
			if test != "" {
				outT, err := goCmd(dir, "test", "./...")
				if err == nil || !strings.Contains(outT, "--- FAIL: "+test) {
					t.Fatalf("go test: err %v, want %s to fail\n%s", err, test, outT)
				}
			}
		})
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func copyOver(dst, src string) error {
	fsys := os.DirFS(src)
	return fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func goCmd(dir string, args ...string) (string, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestValidateReportsSpecErrors(t *testing.T) {
	const op = "specs/features/leave-management/operations/approve.yaml"
	cases := []struct {
		name, old, new, want string
	}{
		{"unknown-field", "input.balance.available_days >=", "input.balance.vacation_days >=",
			op + `:12:24: step check-balance: input.balance.vacation_days >= input.request.requested_days: unknown field "vacation_days" on hrm.leave-balance`},
		{"arithmetic", "input.balance.available_days >= input.request.requested_days", "input.balance.available_days - 1 >= 0",
			"unsupported operation _-_"},
		{"type-mismatch", "days: input.request.requested_days", "days: input.request.status",
			"has type string, want int"},
		{"missing-binding", "      days: input.request.requested_days\n", "",
			`does not bind field "days" of hrm.deduct-input`},
		{"undeclared-error", "error: hrm.insufficient-balance}", "error: hrm.no-such-error}",
			`fails with "hrm.no-such-error", which operation hrm.leave.approve does not declare`},
		{"merge", "on_false: insufficient", "on_false: done",
			"version 1 graphs must be trees"},
		{"unknown-key", "on_true: deduct", "on_true: deduct\n    retries: 3",
			op + ":14:1: field retries not found"},
		{"key-of-other-kind", "on_true: deduct", "on_true: deduct\n    leaf: hrm.leave.deduct-balance",
			`a condition step has no "leaf"`},
		{"duplicate-key", "on_true: deduct", "on_true: deduct\n    on_true: done",
			"already defined"},
		{"permission-not-enforced", "entry: authorize\nsteps:\n  - {id: authorize, kind: authorize, next: check-balance}\n", "entry: check-balance\nsteps:\n",
			`operation hrm.leave.approve declares permission "hrm.leave.approve", but no authorize step enforces it`},
	}
	const wf = "specs/features/leave-management/workflows/lifecycle.yaml"
	workflowCases := []struct {
		name, old, new, want string
	}{
		{"workflow-unreachable", "idle: [draft, pending]", "idle: [draft, pending, limbo]",
			"workflow hrm.leave.lifecycle: state limbo is unreachable from draft"},
		{"workflow-dead-end", "{from: pending, to: approved, event: approve}", "{from: pending, to: archived, event: approve}",
			"transient state archived has no edge out"},
		{"workflow-two-unguarded", "to: pending, when: entity.requested_days > 0}\n  - {from: checking, to: rejected, when: entity.requested_days <= 0}",
			"to: pending}\n  - {from: checking, to: rejected}", "transient state checking has 2 unguarded edges out"},
		{"workflow-no-event", "{from: pending, to: approved, event: approve}", "{from: pending, to: approved}",
			"leaves idle state pending, so it needs an event"},
		{"workflow-duplicate-event", "{from: pending, to: rejected, event: reject}", "{from: pending, to: rejected, event: approve}",
			"idle state pending has two edges for event approve"},
		{"workflow-final-left", "{from: pending, to: approved, event: approve}", "{from: pending, to: approved, event: approve}\n  - {from: approved, to: pending}",
			"final state approved cannot be left"},
		{"workflow-guard-type", "when: entity.requested_days > 0", "when: entity.requested_days",
			"when entity.requested_days has type int, want bool"},
		{"workflow-failed-reserved", "final: [approved, rejected]", "final: [approved, failed]",
			`state "failed" is the implicit failed state`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { validateFails(t, op, tc.old, tc.new, tc.want) })
	}
	for _, tc := range workflowCases {
		t.Run(tc.name, func(t *testing.T) { validateFails(t, wf, tc.old, tc.new, tc.want) })
	}
}

// validateFails replaces before with after in file of a copy of the example's specs, and wants validate and generate
// to fail with want, writing nothing.
func validateFails(t *testing.T, file, before, after, want string) {
	t.Helper()
	dir := specsOnly(t)
	p := filepath.Join(dir, file)
	src, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(src, []byte(before)) {
		t.Fatalf("fixture lacks %q", before)
	}
	if err := os.WriteFile(p, bytes.Replace(src, []byte(before), []byte(after), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := goraph(t, "-C", dir, "validate")
	if code != 1 || !strings.Contains(out, want) {
		t.Fatalf("exit %d, want 1 and %q in\n%s", code, want, out)
	}
	if code, _ := goraph(t, "-C", dir, "generate"); code != 1 {
		t.Fatal("generate succeeded on an invalid spec")
	}
	if _, err := os.Stat(filepath.Join(dir, ".goraph")); err == nil {
		t.Fatal("generate wrote files for an invalid spec")
	}
}

const bindSave = `{package: example.com/hrm/internal/external/store, symbol: "Store.Save*", capabilities: [database.write]}`

// The architecture: section of goraph.yaml is merged into the generated policy, so that generate --check sees the
// section and a hand edit of the file alike.
func TestArchitectureSectionIsMergedIntoThePolicy(t *testing.T) {
	dir := fullCopy(t)
	yamlPath := filepath.Join(dir, "goraph.yaml")
	src, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatal(err)
	}
	section := "\narchitecture:\n  domains: [note]\n  exclude: [tools/**]\n  layers:\n    server:\n      delegate_to: [commands]\n  capability_bindings:\n    - " + bindSave + "\n"
	if err := os.WriteFile(yamlPath, append(src, section...), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, _ := goraph(t, "-C", dir, "generate", "--check"); code != 1 {
		t.Fatalf("generate --check passed before generate, with a policy that lacks the section: exit %d", code)
	}
	if code, out := goraph(t, "-C", dir, "generate"); code != 0 {
		t.Fatalf("generate: exit %d\n%s", code, out)
	}
	policy := filepath.Join(dir, filepath.FromSlash(arch.File))
	got, err := os.ReadFile(policy)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"extends: goraph-native", "domains:\n  hrm: []\n  note: []\n", "exclude:\n- tools/**", "capability_bindings:", "symbol: Store.Save*", "database.write", "  server:\n"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("policy lacks %q:\n%s", want, got)
		}
	}
	p, err := arch.Load(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	var delegates []string
	for _, l := range p.Layers {
		if l.Name == "server" {
			delegates = l.DelegateTo
		}
	}
	if want := []string{"adapters", "commands", "external"}; !slices.Equal(slices.Sorted(slices.Values(delegates)), want) {
		t.Errorf("server delegates to %v, want the profile's and the section's: %v", delegates, want)
	}
	if code, out := goraph(t, "-C", dir, "generate", "--check"); code != 0 {
		t.Fatalf("generate --check after generate: exit %d\n%s", code, out)
	}
	if code, out := goraph(t, "-C", dir, "verify-conformance"); code != 0 {
		t.Fatalf("verify-conformance with the merged policy: exit %d\n%s", code, out)
	}

	if err := os.WriteFile(policy, append(got, "forbid: []\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := goraph(t, "-C", dir, "generate", "--check"); code != 1 || !strings.Contains(out, arch.File) {
		t.Fatalf("generate --check after a hand edit: exit %d, want 1 naming %s\n%s", code, arch.File, out)
	}
}

// What the section may not say is a configuration error (exit 2) that names goraph.yaml, the line and the key.
func TestArchitectureSectionRejectsWhatItMayNotSay(t *testing.T) {
	cases := []struct{ name, section, want string }{
		{"unknown key", "architecture:\n  forbid: []\n", "goraph.yaml:3: architecture: field forbid not found"},
		{"layer key", "architecture:\n  layers:\n    server:\n      allow_imports: [stdlib]\n", "goraph.yaml:5: architecture: field allow_imports not found"},
		{"generated layer", "architecture:\n  layers:\n    adapters:\n      delegate_to: [commands]\n", "goraph.yaml:4: architecture.layers.adapters: layer adapters is generated (owner compiler)"},
		{"unknown layer", "architecture:\n  layers:\n    mystery:\n      delegate_to: []\n", "goraph.yaml:4: architecture.layers.mystery: not a layer of goraph-native"},
		{"unknown target", "architecture:\n  layers:\n    server:\n      delegate_to: [mystery]\n", `goraph.yaml:5: architecture.layers.server.delegate_to[0]: unknown layer "mystery"`},
		{"exclude generated", "architecture:\n  exclude:\n    - tools/**\n    - internal/**\n", "goraph.yaml:5: architecture.exclude[1]:"},
		{"bad capability", "architecture:\n  capability_bindings:\n    - {package: example.com/x, capabilities: [database.write, teleport]}\n", "goraph.yaml:4: architecture.capability_bindings[0].capabilities[1]:"},
		{"bad symbol", "architecture:\n  capability_bindings:\n    - {package: example.com/x, symbol: \"A.B.C\", capabilities: [database.write]}\n", "goraph.yaml:4: architecture.capability_bindings[0].symbol:"},
		{"domain name", "architecture:\n  domains: [Note]\n", `goraph.yaml:3: architecture.domains[0]: domain "Note" must match`},
		{"domain is a package of the workspace", "architecture:\n  domains: [server]\n", `goraph.yaml:3: architecture.domains[0]: domain "server" is the package internal/server of the workspace`},
		{"domain of a feature", "architecture:\n  domains: [hrm]\n", "goraph.yaml:3: architecture.domains[0]: domain hrm is already the domain of a feature"},
		{"domain twice", "architecture:\n  domains: [note, note]\n", "goraph.yaml:3: architecture.domains[1]: domain note is listed twice"},
		{"exclude hand-written", "architecture:\n  domains: [note]\n  exclude: [internal/note/commands]\n", "goraph.yaml:4: architecture.exclude[0]: \"internal/note/commands\" excludes internal/note/commands, which is layer commands"},
		{"exclude adapters", "architecture:\n  exclude: [internal/hrm/adapters]\n", "goraph.yaml:3: architecture.exclude[0]: \"internal/hrm/adapters\" excludes internal/hrm/adapters, which is layer adapters"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := specsOnly(t)
			base, err := os.ReadFile(filepath.Join(dir, "goraph.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "goraph.yaml"), append(bytes.TrimRight(base, "\n"), []byte("\n"+tc.section)...), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, cmd := range []string{"validate", "generate"} {
				code, out := goraph(t, "-C", dir, cmd)
				if code != diag.ExitConfig || !strings.Contains(out, tc.want) {
					t.Errorf("%s: exit %d, want %d and %q in\n%s", cmd, code, diag.ExitConfig, tc.want, out)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, ".goraph")); err == nil {
				t.Error("generate wrote files for an invalid section")
			}
		})
	}
}

// A hand-written domain that architecture.domains lists is judged by the generated policy although no feature names it:
// generate writes the policy for a workspace without a feature, and report runs the check.
func TestHandWrittenDomain(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"goraph.yaml":                    "module: example.com/note\narchitecture:\n  domains: [note]\n",
		"go.mod":                         "module example.com/note\n\ngo 1.27\n",
		"internal/note/domain/domain.go": "package domain\n\n// Note is a note.\ntype Note struct{ Title string }\n",
		"internal/note/commands/create.go": "package commands\n\nimport \"example.com/note/internal/note/domain\"\n\n" +
			"// Create makes a note.\nfunc Create(title string) domain.Note { return domain.Note{Title: title} }\n",
		"internal/note/adapters/httpapi/handler.go": "package httpapi\n\nimport \"example.com/note/internal/note/commands\"\n\n" +
			"// Create handles a request.\nfunc Create(title string) string { return commands.Create(title).Title }\n",
	}
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if code, out := goraph(t, "-C", dir, "generate"); code != 0 {
		t.Fatalf("generate: exit %d\n%s", code, out)
	}
	if got := read(t, filepath.Join(dir, filepath.FromSlash(arch.File))); !strings.Contains(got, "domains:\n  note: []\n") {
		t.Errorf("the policy does not list the hand-written domain:\n%s", got)
	}
	if code, out := goraph(t, "-C", dir, "generate", "--check"); code != 0 {
		t.Fatalf("generate --check: exit %d\n%s", code, out)
	}
	code, rep := jsonReport(t, dir)
	if code != 0 || !slices.ContainsFunc(rep.Validators, func(v diag.Validator) bool { return v.ID == "goraph-arch" && v.Status == diag.Pass }) {
		t.Fatalf("report: exit %d, want 0 with a passing goraph-arch validator: %+v", code, rep)
	}

	breaking := filepath.Join(dir, "internal/note/commands/create.go")
	reaching := strings.Replace(files["internal/note/commands/create.go"], "import ", "import _ \"net/http\"\nimport ", 1)
	if err := os.WriteFile(breaking, []byte(reaching), 0o644); err != nil {
		t.Fatal(err)
	}
	_, rep = jsonReport(t, dir)
	if !slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool {
		return d.RuleID == "ARC-002" && d.Status == diag.Fail && d.Location.Symbol == "internal/note/commands"
	}) {
		t.Errorf("a hand-written command that imports net/http passes the architecture check: %+v", rep.Diagnostics)
	}
}
