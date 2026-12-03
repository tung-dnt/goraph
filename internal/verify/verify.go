// Package verify checks hand-written leaves and package boundaries against the IR.
//
// It reads syntax only, so it reports on code that does not build. The compiler-owned
// operations/leaves_contract.go makes the Go build itself fail when a leaf signature drifts.
//
// Every check reports diagnostics of the rule registry: one PASS per rule and graph node when nothing
// fails, and one FAIL per piece of failing evidence. The order is unspecified; sort the report.
package verify

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/gen"
	"github.com/tung-dnt/goraph/internal/ir"
	"github.com/tung-dnt/goraph/internal/rules"
)

type source struct {
	path string // slash-separated, relative to the workspace root
	file *ast.File
	fset *token.FileSet
}

func (s source) line(p token.Pos) int { return s.fset.Position(p).Line }

// pkgFiles parses the non-test Go files of one workspace directory.
func pkgFiles(root, dir string) ([]source, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []source
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		path := dir + "/" + n
		f, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(path)), nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		out = append(out, source{path, f, fset})
	}
	return out, nil
}

// dir is the package pkg of domain dom.
func dir(dom, pkg string) string { return "internal/" + dom + "/" + pkg }
func leafPkg(k ir.LeafKind) string {
	return map[ir.LeafKind]string{ir.LeafCommand: "commands", ir.LeafQuery: "queries"}[k]
}
func leafPath(leaf ir.Leaf) string {
	return dir(leaf.ID.Domain(), leafPkg(leaf.Kind)) + "/" + leaf.ID.FileName()
}

// evidence is one piece of failing source.
type evidence struct {
	rule string // set only by impurities, whose findings belong to two rules
	path string
	line int
	msg  string
}

func ev(s source, p token.Pos, msg string) evidence {
	return evidence{path: s.path, line: s.line(p), msg: msg}
}

// verdicts collects the diagnostics of one check.
type verdicts struct {
	reg *rules.Registry
	out []diag.Diagnostic
}

// check records one rule at one graph node (symbol): a PASS pointing at file when fails is empty,
// else one FAIL per piece of evidence. The fingerprint of a FAIL covers its message, so a finding survives
// line moves; a repeat of one message in one file counts up, so each piece of evidence stays its own finding.
// The PASS of a node has one fingerprint per rule.
func (v *verdicts) check(rule, symbol, file, ok string, fails []evidence) {
	if len(fails) == 0 {
		v.add(rule, diag.Pass, diag.Location{File: file, Symbol: symbol}, ok, "PASS")
		return
	}
	seen := map[[2]string]int{}
	for _, f := range fails {
		k := [2]string{f.path, f.msg}
		seen[k]++
		text := f.msg
		if seen[k] > 1 {
			text += " #" + strconv.Itoa(seen[k])
		}
		v.add(rule, diag.Fail, diag.Location{File: f.path, Line: f.line, Symbol: symbol}, f.msg, text)
	}
}

// add builds a diagnostic of rule with the registry's severity, capability, and remediation.
// fingerprintText is the finding's text: a message for a FAIL, "PASS" for a PASS.
func (v *verdicts) add(id string, status diag.Status, loc diag.Location, msg, fingerprintText string) {
	rule := v.reg.Get(id)
	d := diag.Diagnostic{
		RuleID:      rule.ID,
		Severity:    rule.Severity,
		Status:      status,
		Message:     msg,
		Location:    &loc,
		Capability:  rule.Capability,
		Evidence:    &diag.Evidence{Detector: "goraph/" + rule.Detector.Analyzer},
		Fingerprint: diag.Fingerprint(rule.ID, loc.File, loc.Symbol, fingerprintText),
	}
	if rule.Remediation != nil {
		d.Remediation = &diag.Remediation{Strategy: rule.Remediation.Strategy, Instruction: rule.Remediation.Guidance}
	}
	v.out = append(v.out, d)
}

// Implementation checks every leaf: signature (GRF-003), placeholder markers (GRF-002), exported names
// (ARC-020), and orphaned files (ARC-022).
func Implementation(root string, p *ir.Program, plan *gen.Plan) ([]diag.Diagnostic, error) {
	if len(p.Features) == 0 {
		return nil, nil
	}
	reg, err := rules.Load()
	if err != nil {
		return nil, err
	}
	v := &verdicts{reg: reg}
	for _, dom := range p.Domains() {
		for _, pkg := range []string{"commands", "queries"} {
			if err := implementation(v, root, p, plan, dom, pkg); err != nil {
				return nil, err
			}
		}
	}
	return v.out, nil
}

// implementation checks the leaf package pkg of domain dom.
func implementation(v *verdicts, root string, p *ir.Program, plan *gen.Plan, dom, pkg string) error {
	pkgDir := dir(dom, pkg)
	files, err := pkgFiles(root, pkgDir)
	if err != nil {
		return err
	}
	byPath := map[string]source{}
	for _, s := range files {
		byPath[s.path] = s
	}
	declared := map[string]bool{}
	for _, leaf := range p.Leaves {
		if leafPkg(leaf.Kind) != pkg || leaf.ID.Domain() != dom {
			continue
		}
		declared[leaf.ID.FuncName()] = true
		node, path := string(leaf.ID), leafPath(leaf)
		s, ok := byPath[path]
		if !ok {
			miss := []evidence{{path: path, msg: "missing; run goraph generate"}}
			v.check("GRF-003", node, path, "signature matches the IR", miss)
			v.check("GRF-002", node, path, "no placeholder left", miss)
			continue
		}
		v.check("GRF-003", node, path, "signature matches the IR", signature(p.Module, s, leaf))
		v.check("GRF-002", node, path, "no placeholder left", placeholders(s))
	}

	var undeclared []evidence
	for _, s := range files {
		for name, pos := range exported(s.file) {
			if !declared[name] {
				undeclared = append(undeclared, ev(s, pos, "exports "+name+", which no "+strings.TrimSuffix(pkg, "s")+" leaf in the IR declares"))
			}
		}
	}
	sortEvidence(undeclared)
	v.check("ARC-020", pkgDir, pkgDir, "exports only declared leaves", undeclared)

	var orphans []evidence
	for _, s := range files {
		if !slices.ContainsFunc(plan.Files, func(f gen.File) bool { return f.Path == s.path }) {
			orphans = append(orphans, evidence{path: s.path, msg: "no leaf in the IR owns this file"})
		}
	}
	v.check("ARC-022", "", pkgDir, "every file belongs to a leaf", orphans)
	return nil
}

func signature(module string, s source, leaf ir.Leaf) []evidence {
	names := map[string]string{"domain": module + "/" + dir(leaf.ID.Domain(), "domain")} // the names the signature uses
	if leaf.Repository {
		names["db"], names["context"] = module+"/"+gen.Repository, "context"
	}
	name := leaf.ID.FuncName()
	want := gen.LeafType(leaf)
	for _, d := range s.file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != name || fn.Recv != nil {
			continue
		}
		got := shape(fn.Type)
		if got != want {
			return []evidence{ev(s, fn.Pos(), "signature is "+got+", want "+want)}
		}
		for _, n := range slices.Sorted(maps.Keys(names)) {
			if importName(s.file, names[n]) != n {
				return []evidence{ev(s, fn.Pos(), `"`+n+`" must name `+names[n])}
			}
		}
		return nil
	}
	return []evidence{{path: s.path, msg: "function " + name + " is missing"}}
}

// shape renders a function type without parameter names.
func shape(ft *ast.FuncType) string {
	list := func(fl *ast.FieldList) []string {
		var out []string
		if fl == nil {
			return out
		}
		for _, f := range fl.List {
			for range max(len(f.Names), 1) {
				out = append(out, types.ExprString(f.Type))
			}
		}
		return out
	}
	params, results := list(ft.Params), list(ft.Results)
	res := strings.Join(results, ", ")
	if len(results) > 1 {
		res = "(" + res + ")"
	}
	tp := ""
	if ft.TypeParams != nil {
		tp = "[…]"
	}
	return strings.TrimSpace("func" + tp + "(" + strings.Join(params, ", ") + ") " + res)
}

func importName(f *ast.File, path string) string {
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		if p != path {
			continue
		}
		if im.Name != nil {
			return im.Name.Name
		}
		return p[strings.LastIndexByte(p, '/')+1:]
	}
	return ""
}

func placeholders(s source) []evidence {
	var out []evidence
	for _, cg := range s.file.Comments {
		for _, c := range cg.List {
			if strings.Contains(c.Text, "TODO(goraph)") {
				out = append(out, ev(s, c.Pos(), "placeholder comment is still present"))
			}
		}
	}
	ast.Inspect(s.file, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && strings.Contains(lit.Value, "goraph: unimplemented") {
			out = append(out, ev(s, lit.Pos(), "placeholder panic is still present"))
		}
		return true
	})
	return out
}

func exported(f *ast.File) map[string]token.Pos {
	out := map[string]token.Pos{}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name.IsExported() {
				out[d.Name.Name] = d.Pos()
			}
		case *ast.GenDecl:
			for _, sp := range d.Specs {
				switch sp := sp.(type) {
				case *ast.TypeSpec:
					if sp.Name.IsExported() {
						out[sp.Name.Name] = sp.Pos()
					}
				case *ast.ValueSpec:
					for _, n := range sp.Names {
						if n.IsExported() {
							out[n.Name] = n.Pos()
						}
					}
				}
			}
		}
	}
	return out
}

func sortEvidence(es []evidence) {
	slices.SortFunc(es, func(a, b evidence) int {
		if c := strings.Compare(a.path, b.path); c != 0 {
			return c
		}
		return a.line - b.line
	})
}

// purity lists the rules a leaf package's files are checked against, with what a PASS of each says.
var purity = []struct{ rule, ok string }{
	{"ARC-021", "no init function or //go:linkname"},
	{"CON-008", "declares no package-level variable"},
}

// Conformance checks leaf purity (ARC-021, CON-008) and acceptance files (GRF-007). Imports (ARC-002) and
// goroutines (CON-002) are judged by internal/arch, from the workspace's architecture policy, not here.
func Conformance(root string, p *ir.Program) ([]diag.Diagnostic, error) {
	if len(p.Features) == 0 {
		return nil, nil
	}
	reg, err := rules.Load()
	if err != nil {
		return nil, err
	}
	v := &verdicts{reg: reg}
	leafOf := map[string]ir.ID{}
	for _, leaf := range p.Leaves {
		leafOf[leafPath(leaf)] = leaf.ID
	}
	pure := map[string][]evidence{}
	at := map[string]string{} // node -> where its PASS points: the leaf file, or the package directory
	for _, dom := range p.Domains() {
		for _, pkg := range []string{"commands", "queries"} {
			files, err := pkgFiles(root, dir(dom, pkg))
			if err != nil {
				return nil, err
			}
			for _, s := range files {
				node, file := dir(dom, pkg), dir(dom, pkg)
				if id, ok := leafOf[s.path]; ok {
					node, file = string(id), s.path
				}
				pure[node] = append(pure[node], impurities(s)...)
				at[node] = file
			}
		}
	}
	for node, es := range pure { // a missing leaf was not read, so purity has no verdict for it: GRF-002 and GRF-003 fail it
		for _, r := range purity {
			v.check(r.rule, node, at[node], r.ok, slices.DeleteFunc(slices.Clone(es), func(e evidence) bool { return e.rule != r.rule }))
		}
	}
	for _, f := range p.Features {
		var missing []evidence
		for _, a := range f.Acceptance {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(a))); err != nil {
				missing = append(missing, evidence{path: a, msg: "acceptance file is missing"})
			}
		}
		file := "internal/" + f.Domain // a feature without acceptance files has nothing else to point at
		if len(f.Acceptance) > 0 {
			file = f.Acceptance[0]
		}
		v.check("GRF-007", string(f.ID), file, "acceptance files exist", missing)
	}
	return v.out, nil
}

// impurities finds init functions and linkname directives (ARC-021), and package-level variables (CON-008).
func impurities(s source) []evidence {
	var out []evidence
	add := func(rule string, p token.Pos, msg string) {
		e := ev(s, p, msg)
		e.rule = rule
		out = append(out, e)
	}
	for _, d := range s.file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name.Name == "init" {
				add("ARC-021", d.Pos(), "declares an init function")
			}
		case *ast.GenDecl:
			if d.Tok == token.VAR {
				add("CON-008", d.Pos(), "declares package-level variables")
			}
		}
	}
	for _, cg := range s.file.Comments {
		for _, c := range cg.List {
			if strings.HasPrefix(c.Text, "//go:linkname") {
				add("ARC-021", c.Pos(), "uses //go:linkname")
			}
		}
	}
	return out
}
