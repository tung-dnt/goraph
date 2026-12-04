// Package scaffold creates a new Goraph workspace from the goraph template.
//
// It does the template's "Start a project" steps that a program can do safely: rename the module and its import
// paths, rename the local app name, record which template commit the workspace came from, and start fresh git
// history. The template already carries goraph.yaml, the graph gate, and its Go tooling config. Removing the
// example note domain stays a manual step.
package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// DefaultTemplate is the goraph template repository.
const DefaultTemplate = "https://github.com/tung-dnt/goraph-template.git"

// templateModule is the module path of the template, replaced by the new module.
const templateModule = "github.com/tung-dnt/goraph-template"

// Options configure Init.
type Options struct {
	Module   string // Go module path of the new workspace
	Dir      string // target directory; must not exist or be empty
	Template string // git URL or path of the template
	Ref      string // branch or tag to clone; empty is the default branch
	// GoraphVersion pins cmd/goraph as a Go tool of the workspace ("go get -tool"); empty skips it.
	GoraphVersion string
}

var (
	moduleRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(/[A-Za-z0-9_.-]+)+$`)
	appWord  = regexp.MustCompile(`\bgoraphtemplate\b`)
	// The template path is a prefix of every import, so match it only before a quote, a slash or a line end.
	templateRe = regexp.MustCompile(`(?m)` + regexp.QuoteMeta(templateModule) + `(["/]|$)`)
)

// appFiles hold the template's app name "goraphtemplate": database settings, Docker Compose, justfile, and CI.
var appFiles = []string{"config/config.yaml", "docker-compose.yml", "justfile", ".github/workflows/ci.yml"}

// Init clones the template into a temporary sibling of opts.Dir and moves it into place only when every step worked.
func Init(opts Options) (err error) {
	if !moduleRe.MatchString(opts.Module) {
		return fmt.Errorf("module %q is not a module path such as github.com/acme/hrm", opts.Module)
	}
	if entries, err := os.ReadDir(opts.Dir); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s is not empty", opts.Dir)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	parent := filepath.Dir(filepath.Clean(opts.Dir))
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".goraph-init-")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(tmp)
		}
	}()

	args := []string{"clone", "--quiet", "--depth", "1"}
	if opts.Ref != "" {
		args = append(args, "--branch", opts.Ref)
	}
	if _, err := git(parent, append(args, "--", opts.Template, tmp)...); err != nil {
		return err
	}
	commit, err := git(tmp, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(tmp, ".git")); err != nil {
		return err
	}

	// Every edit goes through root, so a symlink in the template cannot redirect a write outside the workspace.
	root, err := os.OpenRoot(tmp)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	app := appName(opts.Module)
	steps := []func() error{
		func() error { return renameModule(root, opts.Module) },
		func() error { return renameApp(root, app) },
		func() error { return addGoraph(root, opts, strings.TrimSpace(commit)) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	if opts.GoraphVersion != "" {
		cmd := exec.Command("go", "get", "-tool", "github.com/tung-dnt/goraph/cmd/goraph@"+opts.GoraphVersion) //nolint:gosec // G204: the version is the user's own flag, passed as one argument
		if _, err := output(tmp, cmd); err != nil {
			return err
		}
	}
	if _, err := git(tmp, "init", "--quiet"); err != nil {
		return err
	}
	_ = os.Remove(opts.Dir) // an empty target directory
	return os.Rename(tmp, opts.Dir)
}

func git(dir string, args ...string) (string, error) {
	return output(dir, exec.Command("git", args...)) //nolint:gosec // G204: fixed git verbs; the template URL follows "--"
}

func output(dir string, cmd *exec.Cmd) (string, error) {
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s: %w\n%s", strings.Join(cmd.Args, " "), err, out)
	}
	return string(out), nil
}

// appName turns the last module segment into a lowercase identifier for databases and containers.
func appName(module string) string {
	last := module[strings.LastIndexByte(module, '/')+1:]
	var b strings.Builder
	for _, r := range strings.ToLower(last) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' && b.Len() > 0 {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "app"
	}
	return b.String()
}

// renameModule rewrites go.mod, goraph.yaml, and every Go import of the template module, then gofmts the changed files.
func renameModule(root *os.Root, module string) error {
	return fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || (d.Name() != "go.mod" && d.Name() != "goraph.yaml" && filepath.Ext(path) != ".go") {
			return nil
		}
		data, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		out := templateRe.ReplaceAll(data, []byte(module+"$1"))
		if bytes.Equal(out, data) {
			return nil
		}
		if filepath.Ext(path) == ".go" {
			if out, err = format.Source(out); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
		return root.WriteFile(path, out, 0o644)
	})
}

func renameApp(root *os.Root, app string) error {
	for _, rel := range appFiles {
		if err := edit(root, rel, func(b []byte) ([]byte, error) { return appWord.ReplaceAll(b, []byte(app)), nil }); err != nil {
			return err
		}
	}
	return nil
}

// edit rewrites one template file; a missing file means the template changed, so it fails.
func edit(root *os.Root, rel string, fn func([]byte) ([]byte, error)) error {
	data, err := root.ReadFile(rel)
	if err != nil {
		return fmt.Errorf("template file %s: %w", rel, err)
	}
	out, err := fn(data)
	if err != nil {
		return fmt.Errorf("template file %s: %w", rel, err)
	}
	return root.WriteFile(rel, out, 0o644)
}

// moduleLine is goraph.yaml's module key; the template block goes right after it.
var moduleLine = regexp.MustCompile(`(?m)^module:.*\n`)

// addGoraph records the template origin in the template's own goraph.yaml, keeping its architecture section.
func addGoraph(root *os.Root, opts Options, commit string) error {
	for _, dir := range []string{"specs/records", "specs/features"} {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := root.WriteFile(dir+"/.gitkeep", nil, 0o644); err != nil {
			return err
		}
	}
	return edit(root, "goraph.yaml", func(b []byte) ([]byte, error) {
		loc := moduleLine.FindIndex(b)
		if loc == nil {
			return nil, errors.New("no module line; update goraph init for the new template")
		}
		block := fmt.Sprintf("template:\n  url: %q\n  commit: %s\n", opts.Template, commit)
		return append(b[:loc[1]:loc[1]], append([]byte(block), b[loc[1]:]...)...), nil
	})
}
