package arch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"slices"
	"strings"
)

// importCycle is what go list says of a package that is part of a cycle. It still lists the imports of that package,
// and a cycle is usually the symptom of the very import this check exists to name, so it is not a failure.
const importCycle = "import cycle not allowed"

// listed is the part of one "go list -json" entry the check reads.
type listed struct {
	ImportPath string
	GoFiles    []string
	CgoFiles   []string
	Imports    []string
	Module     *struct{ Path string }
	Error      *struct{ Err, Pos string }
}

// pkg is a package of the module with Go source files other than tests.
type pkg struct {
	rel     string   // module-relative path, "." for the module's root package
	files   []string // file names in the package directory, sorted
	imports []string // import paths, sorted
}

// goList loads the packages of the module at root with "go list": paths and imports are all this version reads.
// It sees the packages and files of the host platform's default build, tests excluded. An error is the tool failing,
// not a finding.
func goList(ctx context.Context, root string) (module string, pkgs []pkg, err error) {
	cmd := exec.CommandContext(ctx, "go", "list", "-mod=readonly", "-e", "-json=ImportPath,GoFiles,CgoFiles,Imports,Module,Error", "./...")
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", nil, fmt.Errorf("go list timed out: %w", ctx.Err())
		}
		return "", nil, fmt.Errorf("go list ./...: %w: %s", err, tail(stderr.String()))
	}

	dec := json.NewDecoder(&stdout)
	for {
		var l listed
		if err := dec.Decode(&l); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return "", nil, fmt.Errorf("unparseable go list output: %w", err)
		}
		switch {
		case l.Error != nil && l.Error.Err != importCycle: // files that do not load far enough to know the imports; unresolvable imports are not an error here
			return "", nil, fmt.Errorf("go list: %s: %s", l.ImportPath, strings.TrimSpace(l.Error.Pos+" "+l.Error.Err))
		case l.Module == nil:
			return "", nil, fmt.Errorf("go list: %s belongs to no module", l.ImportPath)
		case module != "" && l.Module.Path != module:
			// shortcut: one module at the repository root; go.work and nested modules arrive with V8.
			return "", nil, fmt.Errorf("go list: packages of two modules, %s and %s", module, l.Module.Path)
		}
		module = l.Module.Path
		if len(l.GoFiles)+len(l.CgoFiles) == 0 { // only tests: nothing imports it
			continue
		}
		rel := "."
		if l.ImportPath != module {
			rel = strings.TrimPrefix(l.ImportPath, module+"/")
		}
		files := slices.Concat(l.GoFiles, l.CgoFiles)
		slices.Sort(files)
		imports := slices.Clone(l.Imports)
		slices.Sort(imports)
		pkgs = append(pkgs, pkg{rel: rel, files: files, imports: imports})
	}
	if len(pkgs) == 0 {
		return "", nil, errors.New("go list ./... found no package with Go source files")
	}
	slices.SortFunc(pkgs, func(a, b pkg) int { return strings.Compare(a.rel, b.rel) })
	return module, pkgs, nil
}

// isStd reports whether an import path is the standard library's: the go command's own test is a first path
// element without a dot.
func isStd(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	return !strings.Contains(first, ".")
}

func tail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 2000 {
		s = "…" + s[len(s)-2000:]
	}
	return s
}

// file is the module-relative path of a source file of p.
func (p pkg) file(name string) string { return path.Join(p.rel, name) }
