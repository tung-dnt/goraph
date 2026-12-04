package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// templateGoraphYaml is the part of the template's goraph.yaml that init must keep.
const templateGoraphYaml = "module: github.com/tung-dnt/goraph-template\narchitecture:\n  domains: [note]\n  exclude: [\"cmd/**\", \"pkg/**\"]\n"

// fixtureTemplate is a git repository shaped like the goraph template, in the parts goraph init edits.
// A file named in omit is left out.
func fixtureTemplate(t *testing.T, omit string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":                    "module github.com/tung-dnt/goraph-template\n\ngo 1.27\n",
		"goraph.yaml":               templateGoraphYaml,
		"cmd/app/main.go":           "package main\n\nimport \"github.com/tung-dnt/goraph-template/pkg/x\"\n\nfunc main() { x.Hi() }\n",
		"pkg/x/x.go":                "package x\n\n// Module is the module path.\nconst Module = \"github.com/tung-dnt/goraph-template\"\n\n// Hi does nothing.\nfunc Hi() {}\n",
		"internal/note/domain/n.go": "package domain\n",
		"README.md":                 "Built on the [goraph-template](https://github.com/tung-dnt/goraph-template) template.\n",
		"config/config.yaml":        "app:\n  name: \"goraphtemplate\"\n",
		"docker-compose.yml":        "services:\n  db:\n    container_name: goraphtemplate-postgres\n",
		"justfile":                  "check: graph\n    echo goraphtemplate\n",
		".github/workflows/ci.yml":  "env:\n  POSTGRES_USER: goraphtemplate\n",
	}
	delete(files, omit)
	for rel, content := range files {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "template"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInit(t *testing.T) {
	tmpl := fixtureTemplate(t, "")
	dir := filepath.Join(t.TempDir(), "hrm")
	if code, out := goraph(t, "init", "--template", tmpl, "--goraph-version", "", "example.com/acme/hrm-app", dir); code != 0 {
		t.Fatalf("init: exit %d\n%s", code, out)
	}

	checks := []struct{ file, want string }{
		{"go.mod", "module example.com/acme/hrm-app\n"},
		{"cmd/app/main.go", `"example.com/acme/hrm-app/pkg/x"`},
		{"pkg/x/x.go", `const Module = "example.com/acme/hrm-app"`},
		{"README.md", "https://github.com/tung-dnt/goraph-template"},
		{"config/config.yaml", `name: "hrmapp"`},
		{"docker-compose.yml", "container_name: hrmapp-postgres"},
		{"justfile", "echo hrmapp"},
		{".github/workflows/ci.yml", "POSTGRES_USER: hrmapp\n"},
		{"goraph.yaml", "module: example.com/acme/hrm-app\ntemplate:\n  url: \"" + tmpl + "\"\n  commit: "},
		{"goraph.yaml", "architecture:\n  domains: [note]\n  exclude: [\"cmd/**\", \"pkg/**\"]\n"},
		{".goraph/ir.json", `"module": "example.com/acme/hrm-app"`},
	}
	for _, c := range checks {
		if got := read(t, filepath.Join(dir, c.file)); !strings.Contains(got, c.want) {
			t.Errorf("%s lacks %q:\n%s", c.file, c.want, got)
		}
	}
	if out, err := exec.Command("git", "-C", dir, "log").CombinedOutput(); err == nil {
		t.Errorf("the workspace kept the template history:\n%s", out)
	}
	if code, out := goraph(t, "-C", dir, "report"); code != 0 {
		t.Errorf("report on the new workspace: exit %d\n%s", code, out)
	}
	if out, err := goCmd(dir, "build", "./..."); err != nil {
		t.Errorf("go build: %v\n%s", err, out)
	}
}

func TestInitRefuses(t *testing.T) {
	tmpl := fixtureTemplate(t, "")
	full := t.TempDir()
	if err := os.WriteFile(filepath.Join(full, "keep.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	drifted := fixtureTemplate(t, "goraph.yaml")

	cases := []struct {
		name, tmpl, module, dir, want string
	}{
		{"non-empty-dir", tmpl, "example.com/hrm", full, "is not empty"},
		{"bad-module", tmpl, "Not A Module", filepath.Join(t.TempDir(), "x"), "is not a module path"},
		{"template-drift", drifted, "example.com/hrm", filepath.Join(t.TempDir(), "x"), "template file goraph.yaml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, out := goraph(t, "init", "--template", tc.tmpl, "--goraph-version", "", tc.module, tc.dir)
			if code != 1 || !strings.Contains(out, tc.want) {
				t.Fatalf("exit %d, want 1 and %q in\n%s", code, tc.want, out)
			}
			entries, _ := os.ReadDir(filepath.Dir(tc.dir))
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), ".goraph-init-") {
					t.Errorf("left the temporary clone %s", e.Name())
				}
			}
			if tc.name != "non-empty-dir" {
				if _, err := os.Stat(tc.dir); err == nil {
					t.Errorf("created %s after a failure", tc.dir)
				}
			}
		})
	}
	if read(t, filepath.Join(full, "keep.txt")) != "mine" {
		t.Error("init touched a non-empty directory")
	}
}
