// Package workspace applies a plan to disk and compares a plan with disk.
package workspace

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/tung-dnt/goraph/internal/compile"
	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/gen"
	"github.com/tung-dnt/goraph/internal/ir"
	"github.com/tung-dnt/goraph/internal/rules"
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
	plan, err := gen.Generate(p, ws.Architecture)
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

// Check compares compiler-owned files with disk (GRF-009), without writing. A graph node, or a shared file,
// gets one PASS when every file of it matches, and a FAIL per file that does not. A protected directory gets
// one PASS when it holds only planned files, and a FAIL per extra file. The order is unspecified; sort the report.
// It reads the disk, not git, so an untracked file in a protected directory fails.
func Check(root string, plan *gen.Plan) ([]diag.Diagnostic, error) {
	reg, err := rules.Load()
	if err != nil {
		return nil, err
	}
	rule := reg.Get("GRF-009")
	var out []diag.Diagnostic
	add := func(status diag.Status, file string, line int, symbol, msg string) {
		text := msg
		if status == diag.Pass {
			text = "PASS"
		}
		d := diag.Diagnostic{
			RuleID:      rule.ID,
			Severity:    rule.Severity,
			Status:      status,
			Message:     msg,
			Location:    &diag.Location{File: file, Line: line, Symbol: symbol},
			Capability:  rule.Capability,
			Evidence:    &diag.Evidence{Detector: "goraph/" + rule.Detector.Analyzer},
			Fingerprint: diag.Fingerprint(rule.ID, file, symbol, text),
		}
		if rule.Remediation != nil {
			d.Remediation = &diag.Remediation{Strategy: rule.Remediation.Strategy, Instruction: rule.Remediation.Guidance}
		}
		out = append(out, d)
	}

	type node struct {
		file, symbol string // where the PASS points (the Go file if the node has one), and the graph node (empty for a shared file)
		failed       bool
	}
	nodes := map[string]*node{}
	planned := map[string]bool{}
	for _, f := range plan.Files {
		planned[f.Path] = true
		if f.Owner != gen.Compiler {
			continue
		}
		key := cmp.Or(string(f.Node), f.Path)
		n := nodes[key]
		if n == nil {
			n = &node{symbol: string(f.Node)}
			nodes[key] = n
		}
		if n.file == "" || filepath.Ext(f.Path) == ".go" {
			n.file = f.Path
		}
		disk, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.Path)))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			n.failed = true
			add(diag.Fail, f.Path, 0, n.symbol, "missing; run goraph generate")
		case err != nil:
			return nil, err
		case !bytes.Equal(disk, f.Data):
			n.failed = true
			add(diag.Fail, f.Path, firstDiff(disk, f.Data), n.symbol, differs(f.Path, disk, f.Data))
		}
	}
	for _, n := range nodes {
		if !n.failed {
			add(diag.Pass, n.file, 0, n.symbol, "unchanged from the generation plan")
		}
	}

	protected := plan.ProtectedDirs()
	for _, dir := range protected {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		clean := true
		for _, e := range entries {
			p := dir + "/" + e.Name()
			if !planned[p] && (!e.IsDir() || !slices.Contains(protected, p)) {
				clean = false
				add(diag.Fail, p, 0, dir, "not in the generation plan")
			}
		}
		if clean {
			add(diag.Pass, dir, 0, dir, "holds only planned files")
		}
	}
	return out, nil
}

// differs says why a compiler-owned file drifted. A lock that differs in its Go version names both, since go/format
// output may change between Go releases (risk R6).
func differs(path string, disk, want []byte) string {
	if path == ".goraph/generation.lock" {
		var d, w struct {
			Go string `json:"go"`
		}
		if json.Unmarshal(disk, &d) == nil && json.Unmarshal(want, &w) == nil && d.Go != w.Go {
			return fmt.Sprintf("generated with %s, checked with %s; run under %s, or run goraph generate", d.Go, w.Go, d.Go)
		}
	}
	return "differs from the generated file"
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
