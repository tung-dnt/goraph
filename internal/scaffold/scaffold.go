// Package scaffold creates a new Goraph workspace from the Lean Go template.
//
// It does the template's own "Start a project" steps that a program can do safely (LEANGO.md): rename the
// module and its import paths, rename the local app name, and start fresh git history. It then adds the Goraph
// files and gates. Removing the example note domain stays a manual step.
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

// DefaultTemplate is the Lean Go template repository.
const DefaultTemplate = "https://github.com/tung-dnt/lean-go.git"

// templateModule is the module path of the template, replaced by the new module.
const templateModule = "github.com/tung-dnt/lean-go"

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
	appWord  = regexp.MustCompile(`\bleango\b`)
	// The template path is a prefix of every import, so match it only before a quote, a slash or a line end.
	templateRe = regexp.MustCompile(`(?m)` + regexp.QuoteMeta(templateModule) + `(["/]|$)`)
)

// appFiles hold the template's app name "leango": database settings, Docker Compose, justfile, and CI.
var appFiles = []string{"config/config.yaml", "docker-compose.yml", "justfile", ".github/workflows/test.yml"}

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

// renameModule rewrites go.mod and every Go import of the template module, then gofmts the changed files.
func renameModule(root *os.Root, module string) error {
	return fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "node_modules" {
			return fs.SkipDir
		}
		if !d.Type().IsRegular() || (d.Name() != "go.mod" && filepath.Ext(path) != ".go") {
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

const graphRecipe = `
# Goraph gates: specs valid, generated code unchanged, leaves implemented, boundaries kept
graph:
    go tool goraph validate
    go tool goraph report
`

const graphStep = `    - name: Goraph
      if: ${{ !cancelled() }}
      run: just graph

`

func insertBefore(anchor, text string) func([]byte) ([]byte, error) {
	return func(b []byte) ([]byte, error) {
		i := bytes.Index(b, []byte(anchor))
		if i < 0 {
			return nil, fmt.Errorf("anchor %q not found; update goraph init for the new template", anchor)
		}
		return append(b[:i:i], append([]byte(text), b[i:]...)...), nil
	}
}

// templateExclude lists the template's packages that the generated policy leaves to Lean Go's own architecture test
// (ADR 0013): its commands, shared packages, assets and test harness, and every internal/<d> but server and external,
// which goraph-native judges.
func templateExclude(root *os.Root) ([]string, error) {
	out := []string{"cmd/**", "pkg/**", "public/**", "internal/server/servertest"}
	entries, err := fs.ReadDir(root.FS(), "internal")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() && e.Name() != "server" && e.Name() != "external" {
			out = append(out, "internal/"+e.Name()+"/**")
		}
	}
	return out, nil
}

func addGoraph(root *os.Root, opts Options, commit string) error {
	exclude, err := templateExclude(root)
	if err != nil {
		return err
	}
	files := map[string]string{
		"goraph.yaml": fmt.Sprintf("module: %s\ntemplate:\n  url: %q\n  commit: %s\n", opts.Module, opts.Template, commit) +
			"# Lean Go's architecture test judges the template's packages; goraph judges the domains, server and external.\n" +
			"architecture:\n  exclude: [\"" + strings.Join(exclude, `", "`) + "\"]\n",
		"specs/records/.gitkeep":  "",
		"specs/features/.gitkeep": "",
	}
	for rel, content := range files {
		if err := root.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
			return err
		}
		if err := root.WriteFile(rel, []byte(content), 0o644); err != nil {
			return err
		}
	}
	if err := edit(root, "justfile", func(b []byte) ([]byte, error) {
		b, err := insertBefore("\n# Everything CI and a finished task must pass", graphRecipe)(b)
		if err != nil {
			return nil, err
		}
		if !bytes.Contains(b, []byte("\ncheck: ")) {
			return nil, errors.New(`recipe "check" not found; update goraph init for the new template`)
		}
		return bytes.Replace(b, []byte("\ncheck: "), []byte("\ncheck: graph "), 1), nil
	}); err != nil {
		return err
	}
	return edit(root, ".github/workflows/test.yml", insertBefore("    - name: Lint\n", graphStep))
}
