// Package workspace applies a plan to disk and compares a plan with disk.
package workspace

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/tung-dnt/goraph/internal/compile"
	"github.com/tung-dnt/goraph/internal/gen"
	"github.com/tung-dnt/goraph/internal/ir"
	"github.com/tung-dnt/goraph/internal/obligation"
	"github.com/tung-dnt/goraph/internal/spec"
)

// Plan loads the specs under root and builds the in-memory plan.
func Plan(root string) (*ir.Program, *gen.Plan, error) {
	ws, err := spec.Load(root)
	if err != nil {
		return nil, nil, err
	}
	p, err := compile.Compile(ws)
	if err != nil {
		return nil, nil, err
	}
	plan, err := gen.Generate(p)
	return p, plan, err
}

// Write writes every compiler file, and each implementation file only when it does not exist yet.
func Write(root string, plan *gen.Plan) error {
	for _, f := range plan.Files {
		path := filepath.Join(root, filepath.FromSlash(f.Path))
		if f.Owner != gen.Compiler {
			if _, err := os.Stat(path); err == nil {
				continue
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, f.Data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Check compares compiler-owned files with disk, without writing.
// It reads the disk, not git, so an untracked file in a protected directory fails.
func Check(root string, plan *gen.Plan) ([]obligation.Obligation, error) {
	byNode := map[string][]obligation.Evidence{}
	var nodes []string
	planned := map[string]bool{}
	for _, f := range plan.Files {
		planned[f.Path] = true
		if f.Owner != gen.Compiler {
			continue
		}
		node := string(f.Node)
		if node == "" {
			node = f.Path
		}
		if _, seen := byNode[node]; !seen {
			nodes = append(nodes, node)
			byNode[node] = nil
		}
		disk, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.Path)))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			byNode[node] = append(byNode[node], obligation.Evidence{Path: f.Path, Message: "missing; run goraph generate"})
		case err != nil:
			return nil, err
		case !bytes.Equal(disk, f.Data):
			byNode[node] = append(byNode[node], obligation.Evidence{Path: f.Path, Line: firstDiff(disk, f.Data), Message: "differs from the generated file"})
		}
	}
	var out []obligation.Obligation
	for _, n := range nodes {
		out = append(out, obligation.New("generated.unchanged", n, byNode[n]))
	}

	for _, dir := range plan.ProtectedDirs() {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		var extra []obligation.Evidence
		for _, e := range entries {
			p := dir + "/" + e.Name()
			if !planned[p] && (!e.IsDir() || !slices.Contains(plan.ProtectedDirs(), p)) {
				extra = append(extra, obligation.Evidence{Path: p, Message: "not in the generation plan"})
			}
		}
		out = append(out, obligation.New("generated.no-extra-files", dir, extra))
	}
	obligation.Sort(out)
	return out, nil
}

// firstDiff returns the 1-based line of the first differing byte.
func firstDiff(a, b []byte) int {
	line := 1
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return line
		}
		if a[i] == '\n' {
			line++
		}
	}
	return line
}
