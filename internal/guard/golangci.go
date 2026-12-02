package guard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/rules"
	"github.com/tung-dnt/goraph/internal/yamlx"
)

// Goraph's built-in pin (ADR 0014): the version Lean Go's CI uses.
const (
	golangciModule  = "github.com/golangci/golangci-lint/v2/cmd/golangci-lint"
	golangciVersion = "v2.14.0"
)

// toolsLock is .goraph/tools.lock.
type toolsLock struct {
	Tools map[string]struct {
		Module  string `yaml:"module"`
		Version string `yaml:"version"`
	} `yaml:"tools"`
}

// golangciCommand resolves golangci-lint: the module's tool directive, then tools.lock, then the built-in pin.
// It never looks at PATH. The returned version is "go.mod tool" when the module pins it.
func golangciCommand(ctx context.Context, root string, cfg *Config) (argv []string, version string, err error) {
	mod, err := readGoMod(ctx, root)
	if err != nil {
		return nil, "", &ConfigError{err.Error()}
	}
	if slices.ContainsFunc(mod.Tool, func(t struct{ Path string }) bool { return t.Path == golangciModule }) {
		return []string{"go", "tool", "golangci-lint"}, "go.mod tool", nil
	}
	lockPath := cfg.Tools.Lock
	if lockPath == "" {
		lockPath = ".goraph/tools.lock"
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(lockPath)))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return []string{"go", "run", golangciModule + "@" + golangciVersion}, golangciVersion, nil
	case err != nil:
		return nil, "", err
	}
	var lock toolsLock
	if err := yamlx.LoadFile(lockPath, data, &lock); err != nil {
		return nil, "", &ConfigError{err.Error()}
	}
	pin, ok := lock.Tools["golangci-lint"]
	if !ok {
		return []string{"go", "run", golangciModule + "@" + golangciVersion}, golangciVersion, nil
	}
	if pin.Module != golangciModule || pin.Version == "" {
		return nil, "", configErr("%s: tools.golangci-lint must pin module %s with a version", lockPath, golangciModule)
	}
	return []string{"go", "run", pin.Module + "@" + pin.Version}, pin.Version, nil
}

type golangciReport struct {
	Issues []struct {
		FromLinter  string
		Text        string
		SourceLines []string
		Pos         struct {
			Filename     string
			Line, Column int
		}
	}
	Report struct {
		Error string
	}
}

// runGolangci runs golangci-lint once on the module at root with the repository's own configuration, and maps
// every finding to a rule. Exit 0 and 1 with a parseable report are results; anything else is ERROR.
func runGolangci(ctx context.Context, root string, cfg *Config, reg *rules.Registry, rep *diag.Report) error {
	v := diag.Validator{ID: "golangci-lint"}
	start := time.Now()
	defer func() {
		v.DurationMS = time.Since(start).Milliseconds()
		rep.Validators = append(rep.Validators, v)
	}()
	fail := func(format string, args ...any) error {
		v.Status, v.Message = diag.Error, fmt.Sprintf(format, args...)
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, cfg.validatorTimeout)
	defer cancel()
	argv, version, err := golangciCommand(ctx, root, cfg)
	if err != nil {
		return err
	}
	v.Version = version

	tmp, err := os.MkdirTemp("", "goraph-golangci-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	jsonPath := filepath.Join(tmp, "issues.json")
	args := append(argv[1:], "run",
		"--output.json.path", jsonPath, "--output.text.path", filepath.Join(tmp, "issues.txt"),
		// golangci-lint hides issues past 50 per linter and 3 identical ones by default; a gate must see all.
		"--max-issues-per-linter", "0", "--max-same-issues", "0", "--show-stats=false",
		// Another golangci-lint on the same cache (an editor, a parallel test) waits for its lock instead of failing.
		"--allow-serial-runners")
	if cfg.Tools.GolangciLintConfig != "" {
		args = append(args, "--config", cfg.Tools.GolangciLintConfig)
	}
	cmd := exec.CommandContext(ctx, argv[0], append(args, "./...")...) //nolint:gosec // G204: argv is the resolved go tool or go run of a pinned module
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return fail("timed out after %s", cfg.validatorTimeout)
	}
	var exit *exec.ExitError
	// Exit 1 means findings. go run reports 1 for any failing child, so the JSON report below is the real test.
	findings := errors.As(runErr, &exit) && exit.ExitCode() == 1
	if runErr != nil && !findings {
		return fail("%s: %v: %s", strings.Join(argv, " "), runErr, tail(stderr.String()))
	}
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		return fail("no JSON report: %v: %s", err, tail(stderr.String()))
	}
	var out golangciReport
	if err := json.Unmarshal(data, &out); err != nil {
		return fail("unparseable JSON report: %v", err)
	}
	if out.Report.Error != "" {
		return fail("%s", out.Report.Error)
	}

	v.Status = diag.Pass
	files := map[string]parsedFile{}
	for _, is := range out.Issues {
		rule := reg.ForLinter(is.FromLinter, is.Text)
		sev, enabled := cfg.apply(rule)
		if !enabled {
			continue
		}
		file := filepath.ToSlash(filepath.Clean(is.Pos.Filename))
		symbol := enclosing(root, file, is.Pos.Line, files)
		text := strings.Join(is.SourceLines, "\n")
		if text == "" {
			text = is.Text
		}
		rep.Add(finding(rule, sev, is.Text+" ("+is.FromLinter+")",
			&diag.Location{File: file, Line: is.Pos.Line, Column: is.Pos.Column, Symbol: symbol},
			"golangci-lint/"+is.FromLinter, diag.Fingerprint(rule.ID, file, symbol, text)))
		if sev == diag.SevError {
			v.Status = diag.Fail
		}
	}
	return nil
}

// finding is a failing diagnostic of rule, carrying the rule's capability and remediation.
func finding(rule rules.Rule, sev diag.Severity, message string, loc *diag.Location, detector, fingerprint string) diag.Diagnostic {
	d := diag.Diagnostic{
		RuleID:      rule.ID,
		Severity:    sev,
		Status:      diag.Fail,
		Message:     message,
		Location:    loc,
		Capability:  rule.Capability,
		Evidence:    &diag.Evidence{Detector: detector},
		Fingerprint: fingerprint,
	}
	if rule.Remediation != nil {
		d.Remediation = &diag.Remediation{Strategy: rule.Remediation.Strategy, Instruction: rule.Remediation.Guidance}
	}
	return d
}

func tail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 2000 {
		s = "…" + s[len(s)-2000:]
	}
	return s
}

type parsedFile struct {
	fset *token.FileSet
	file *ast.File // nil when the file does not parse
}

// enclosing names the top-level declaration around line in file, as "<package dir>.<Name>" or
// "<package dir>.<Recv>.<Name>", so a fingerprint survives code moving within the file.
func enclosing(root, file string, line int, cache map[string]parsedFile) string {
	p, ok := cache[file]
	if !ok {
		p.fset = token.NewFileSet()
		p.file, _ = parser.ParseFile(p.fset, filepath.Join(root, filepath.FromSlash(file)), nil, parser.SkipObjectResolution)
		cache[file] = p
	}
	dir := path.Dir(file)
	if p.file == nil {
		return dir
	}
	for _, decl := range p.file.Decls {
		if p.fset.Position(decl.Pos()).Line > line || p.fset.Position(decl.End()).Line < line {
			continue
		}
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv != nil && len(d.Recv.List) > 0 {
				return dir + "." + recvName(d.Recv.List[0].Type) + "." + d.Name.Name
			}
			return dir + "." + d.Name.Name
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					return dir + "." + s.Name.Name
				case *ast.ValueSpec:
					return dir + "." + s.Names[0].Name
				}
			}
		}
	}
	return dir
}

func recvName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return recvName(t.X)
	case *ast.IndexExpr:
		return recvName(t.X)
	case *ast.IndexListExpr:
		return recvName(t.X)
	case *ast.Ident:
		return t.Name
	}
	return ""
}
