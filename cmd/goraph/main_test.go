package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		rel, _ := filepath.Rel(root, path)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestExampleIsUpToDate(t *testing.T) {
	if code, out := goraph(t, "-C", example, "generate", "--check"); code != 0 {
		t.Fatalf("generate --check on examples/hrm: exit %d\n%s", code, out)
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

func TestCheckRejectsTampering(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(dir string) error
		want   string
	}{
		{"protected-edit", func(dir string) error {
			p := filepath.Join(dir, "internal/hrm/operations/approve.go")
			src, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			src = bytes.Replace(src, []byte("in.Balance.AvailableDays >= in.Request.RequestedDays"), []byte("true"), 1)
			return os.WriteFile(p, src, 0o644)
		}, "FAIL    generated.unchanged/hrm.leave.approve"},
		{"protected-extra-file", func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "internal/hrm/operations/extra.go"), []byte("package operations\n"), 0o644)
		}, "FAIL    generated.no-extra-files/internal/hrm/operations"},
		{"protected-missing", func(dir string) error {
			return os.Remove(filepath.Join(dir, "internal/hrm/domain/domain.go"))
		}, "FAIL    generated.unchanged/internal/hrm/domain/domain.go"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := fullCopy(t)
			if err := tc.mutate(dir); err != nil {
				t.Fatal(err)
			}
			code, out := goraph(t, "-C", dir, "generate", "--check")
			if code != 1 || !strings.Contains(out, tc.want) {
				t.Fatalf("exit %d, want 1 and %q in\n%s", code, tc.want, out)
			}
			if n := strings.Count(out, "FAIL"); n != 1 {
				t.Fatalf("%d failures, want exactly 1:\n%s", n, out)
			}
		})
	}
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
