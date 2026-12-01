package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tung-dnt/goraph/internal/obligation"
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

func TestExampleConforms(t *testing.T) {
	if code, out := goraph(t, "-C", example, "report"); code != 0 {
		t.Fatalf("report on examples/hrm: exit %d\n%s", code, out)
	}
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

// TestRejectionSuite applies each testdata/reject/<case> overlay to a copy of examples/hrm.
// expect lines: "delete <path>", "fail <obligation>", "advisory <obligation>", "build",
// "test <TestName>", or "validate <message>". The failing obligations must be exactly the expected ones.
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
			wantFail, wantAdvisory := map[string]bool{}, map[string]bool{}
			var build bool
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
				case "advisory":
					wantAdvisory[arg] = true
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

			if validate != "" {
				if code, out := goraph(t, "-C", dir, "validate"); code != 1 || !strings.Contains(out, validate) {
					t.Fatalf("validate: exit %d, want 1 and %q in\n%s", code, validate, out)
				}
				return
			}

			var out bytes.Buffer
			code := run([]string{"-C", dir, "report", "--format", "json"}, &out, &out)
			var obs []obligation.Obligation
			if err := json.Unmarshal(out.Bytes(), &obs); err != nil {
				t.Fatalf("report output: %v\n%s", err, out.String())
			}
			gotFail, gotAdvisory := map[string]bool{}, map[string]bool{}
			for _, o := range obs {
				if o.Status != obligation.Pass {
					if o.Severity == obligation.Required {
						gotFail[o.ID] = true
					} else {
						gotAdvisory[o.ID] = true
					}
				}
			}
			if !maps.Equal(gotFail, wantFail) || !maps.Equal(gotAdvisory, wantAdvisory) {
				t.Fatalf("failing obligations %v, advisories %v; want %v, %v", gotFail, gotAdvisory, wantFail, wantAdvisory)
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
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := specsOnly(t)
			p := filepath.Join(dir, op)
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(src, []byte(tc.old)) {
				t.Fatalf("fixture lacks %q", tc.old)
			}
			if err := os.WriteFile(p, bytes.Replace(src, []byte(tc.old), []byte(tc.new), 1), 0o644); err != nil {
				t.Fatal(err)
			}
			code, out := goraph(t, "-C", dir, "validate")
			if code != 1 || !strings.Contains(out, tc.want) {
				t.Fatalf("exit %d, want 1 and %q in\n%s", code, tc.want, out)
			}
			if code, _ := goraph(t, "-C", dir, "generate"); code != 1 {
				t.Fatal("generate succeeded on an invalid spec")
			}
			if _, err := os.Stat(filepath.Join(dir, ".goraph")); err == nil {
				t.Fatal("generate wrote files for an invalid spec")
			}
		})
	}
}
