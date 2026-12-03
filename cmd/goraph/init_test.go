package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fixtureTemplate is a git repository shaped like the Lean Go template, in the parts goraph init edits.
func fixtureTemplate(t *testing.T, justfile string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":                     "module github.com/tung-dnt/lean-go\n\ngo 1.27\n",
		"main.go":                    "package main\n\nimport \"github.com/tung-dnt/lean-go/pkg/x\"\n\nfunc main() { x.Hi() }\n",
		"pkg/x/x.go":                 "package x\n\n// Module is the module path.\nconst Module = \"github.com/tung-dnt/lean-go\"\n\n// Hi does nothing.\nfunc Hi() {}\n",
		"internal/note/note.go":      "package note\n",
		"internal/server/server.go":  "package server\n",
		"README.md":                  "Built on the [lean-go](https://github.com/tung-dnt/lean-go) template.\n",
		"config/config.yaml":         "app:\n  name: \"leango\"\n",
		"docker-compose.yml":         "services:\n  db:\n    container_name: leango-postgres\n",
		"justfile":                   justfile,
		".github/workflows/test.yml": "jobs:\n  test:\n    env:\n      POSTGRES_USER: leango\n    steps:\n    - name: Lint\n      run: just lint\n",
	}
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

const leanJustfile = "lint:\n    echo lint\n\n# Everything CI and a finished task must pass\ncheck: lint\n"

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInit(t *testing.T) {
	tmpl := fixtureTemplate(t, leanJustfile)
	dir := filepath.Join(t.TempDir(), "hrm")
	if code, out := goraph(t, "init", "--template", tmpl, "--goraph-version", "", "example.com/acme/hrm-app", dir); code != 0 {
		t.Fatalf("init: exit %d\n%s", code, out)
	}

	checks := []struct{ file, want string }{
		{"go.mod", "module example.com/acme/hrm-app\n"},
		{"main.go", `"example.com/acme/hrm-app/pkg/x"`},
		{"pkg/x/x.go", `const Module = "example.com/acme/hrm-app"`},
		{"README.md", "https://github.com/tung-dnt/lean-go"},
		{"config/config.yaml", `name: "hrmapp"`},
		{"docker-compose.yml", "container_name: hrmapp-postgres"},
		{".github/workflows/test.yml", "POSTGRES_USER: hrmapp\n    steps:\n    - name: Goraph\n      if: ${{ !cancelled() }}\n      run: just graph\n\n    - name: Lint\n"},
		{"justfile", "graph:\n    go tool goraph validate\n    go tool goraph report\n\n# Everything CI and a finished task must pass\ncheck: graph lint\n"},
		{"goraph.yaml", "module: example.com/acme/hrm-app\ntemplate:\n  url: \"" + tmpl + "\"\n  commit: "},
		{"goraph.yaml", "architecture:\n  exclude: [\"cmd/**\", \"pkg/**\", \"public/**\", \"internal/server/servertest\", \"internal/note/**\"]\n"},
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
	tmpl := fixtureTemplate(t, leanJustfile)
	full := t.TempDir()
	if err := os.WriteFile(filepath.Join(full, "keep.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	drifted := fixtureTemplate(t, "lint:\n    echo lint\n")

	cases := []struct {
		name, tmpl, module, dir, want string
	}{
		{"non-empty-dir", tmpl, "example.com/hrm", full, "is not empty"},
		{"bad-module", tmpl, "Not A Module", filepath.Join(t.TempDir(), "x"), "is not a module path"},
		{"template-drift", drifted, "example.com/hrm", filepath.Join(t.TempDir(), "x"), "update goraph init for the new template"},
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
