// Package verify checks hand-written leaves and package boundaries against the IR.
//
// It reads syntax only, so it reports on code that does not build. The compiler-owned
// operations/leaves_contract.go makes the Go build itself fail when a leaf signature drifts.
package verify

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tung-dnt/goraph/internal/gen"
	"github.com/tung-dnt/goraph/internal/ir"
	"github.com/tung-dnt/goraph/internal/obligation"
)

// leafStd is the standard library a leaf may import.
var leafStd = []string{"errors", "fmt", "maps", "math", "slices", "sort", "strconv", "strings", "time", "unicode", "unicode/utf8"}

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

type layout struct {
	p   *ir.Program
	dom string
}

func newLayout(p *ir.Program) layout          { return layout{p, p.Features[0].Domain} }
func (l layout) dir(pkg string) string        { return "internal/" + l.dom + "/" + pkg }
func (l layout) importPath(pkg string) string { return l.p.Module + "/" + l.dir(pkg) }
func leafPkg(k ir.LeafKind) string {
	return map[ir.LeafKind]string{ir.LeafCommand: "commands", ir.LeafQuery: "queries"}[k]
}
func (l layout) leafPath(leaf ir.Leaf) string {
	return l.dir(leafPkg(leaf.Kind)) + "/" + leaf.ID.FileName()
}
func ev(s source, p token.Pos, msg string) obligation.Evidence {
	return obligation.Evidence{Path: s.path, Line: s.line(p), Message: msg}
}

// Implementation checks every leaf: signature, placeholder markers, exported names, orphans.
func Implementation(root string, p *ir.Program, plan *gen.Plan) ([]obligation.Obligation, error) {
	if len(p.Features) == 0 {
		return nil, nil
	}
	l := newLayout(p)
	var out []obligation.Obligation
	for _, pkg := range []string{"commands", "queries"} {
		files, err := pkgFiles(root, l.dir(pkg))
		if err != nil {
			return nil, err
		}
		byPath := map[string]source{}
		for _, s := range files {
			byPath[s.path] = s
		}
		declared := map[string]bool{}
		for _, leaf := range p.Leaves {
			if leafPkg(leaf.Kind) != pkg {
				continue
			}
			declared[leaf.ID.FuncName()] = true
			s, ok := byPath[l.leafPath(leaf)]
			if !ok {
				miss := []obligation.Evidence{{Path: l.leafPath(leaf), Message: "missing; run goraph generate"}}
				out = append(out, obligation.New("leaf.signature", string(leaf.ID), miss), obligation.New("leaf.implemented", string(leaf.ID), miss))
				continue
			}
			out = append(out,
				obligation.New("leaf.signature", string(leaf.ID), l.signature(s, leaf)),
				obligation.New("leaf.implemented", string(leaf.ID), placeholders(s)))
		}

		var undeclared []obligation.Evidence
		for _, s := range files {
			for name, pos := range exported(s.file) {
				if !declared[name] {
					undeclared = append(undeclared, ev(s, pos, "exports "+name+", which no "+strings.TrimSuffix(pkg, "s")+" leaf in the IR declares"))
				}
			}
		}
		sortEvidence(undeclared)
		out = append(out, obligation.New("leaf.declared", pkg, undeclared))

		for _, s := range files {
			if !slices.ContainsFunc(plan.Files, func(f gen.File) bool { return f.Path == s.path }) {
				o := obligation.New("leaf.orphan", s.path, []obligation.Evidence{{Path: s.path, Message: "no leaf in the IR owns this file"}})
				o.Severity = obligation.Advisory
				out = append(out, o)
			}
		}
	}
	obligation.Sort(out)
	return out, nil
}

func (l layout) signature(s source, leaf ir.Leaf) []obligation.Evidence {
	name := leaf.ID.FuncName()
	want := "func(domain." + leaf.Input.TypeName() + ") (domain." + leaf.Output.TypeName() + ", error)"
	for _, d := range s.file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != name || fn.Recv != nil {
			continue
		}
		got := shape(fn.Type)
		if got != want {
			return []obligation.Evidence{ev(s, fn.Pos(), "signature is "+got+", want "+want)}
		}
		if local := importName(s.file, l.importPath("domain")); local != "domain" {
			return []obligation.Evidence{ev(s, fn.Pos(), `"domain" must name `+l.importPath("domain"))}
		}
		return nil
	}
	return []obligation.Evidence{{Path: s.path, Message: "function " + name + " is missing"}}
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

func placeholders(s source) []obligation.Evidence {
	var out []obligation.Evidence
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

func sortEvidence(es []obligation.Evidence) {
	slices.SortFunc(es, func(a, b obligation.Evidence) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
}

// allowed returns the import allowlist of one profile package.
func (l layout) allowed(pkg string) []string {
	switch pkg {
	case "domain":
		return []string{"context", "errors", "time"}
	case "operations":
		return []string{"context", "errors", "fmt", l.importPath("domain"), l.importPath("commands"), l.importPath("queries")}
	case "commands", "queries":
		return append(slices.Clone(leafStd), l.importPath("domain"))
	}
	return nil
}

// Conformance checks imports against the profile allowlists, leaf purity, and acceptance files.
func Conformance(root string, p *ir.Program) ([]obligation.Obligation, error) {
	if len(p.Features) == 0 {
		return nil, nil
	}
	l := newLayout(p)
	leafOf := map[string]ir.ID{}
	for _, leaf := range p.Leaves {
		leafOf[l.leafPath(leaf)] = leaf.ID
	}
	imports := map[string][]obligation.Evidence{}
	pure := map[string][]obligation.Evidence{}
	var out []obligation.Obligation
	for _, pkg := range []string{"domain", "operations", "commands", "queries"} {
		files, err := pkgFiles(root, l.dir(pkg))
		if err != nil {
			return nil, err
		}
		allow := l.allowed(pkg)
		leafPackage := pkg == "commands" || pkg == "queries"
		for _, s := range files {
			node := l.dir(pkg)
			if id, ok := leafOf[s.path]; ok {
				node = string(id)
			}
			if _, seen := imports[node]; !seen {
				imports[node] = nil
				if leafPackage {
					pure[node] = nil
				}
			}
			for _, im := range s.file.Imports {
				path, _ := strconv.Unquote(im.Path.Value)
				if !slices.Contains(allow, path) {
					imports[node] = append(imports[node], ev(s, im.Pos(), pkg+" may not import "+path))
				}
			}
			if leafPackage {
				pure[node] = append(pure[node], impurities(s)...)
			}
		}
	}
	for _, leaf := range p.Leaves {
		if _, ok := imports[string(leaf.ID)]; !ok {
			imports[string(leaf.ID)] = []obligation.Evidence{{Path: l.leafPath(leaf), Message: "missing; run goraph generate"}}
			pure[string(leaf.ID)] = nil
		}
	}
	for node, es := range imports {
		out = append(out, obligation.New("imports.allowed", node, es))
	}
	for node, es := range pure {
		out = append(out, obligation.New("leaf.pure", node, es))
	}
	for _, f := range p.Features {
		var missing []obligation.Evidence
		for _, a := range f.Acceptance {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(a))); err != nil {
				missing = append(missing, obligation.Evidence{Path: a, Message: "acceptance file is missing"})
			}
		}
		out = append(out, obligation.New("acceptance.present", string(f.ID), missing))
	}
	obligation.Sort(out)
	return out, nil
}

// impurities finds init functions, package state, goroutines, and linkname directives.
func impurities(s source) []obligation.Evidence {
	var out []obligation.Evidence
	for _, d := range s.file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name.Name == "init" {
				out = append(out, ev(s, d.Pos(), "declares an init function"))
			}
		case *ast.GenDecl:
			if d.Tok == token.VAR {
				out = append(out, ev(s, d.Pos(), "declares package-level variables"))
			}
		}
	}
	ast.Inspect(s.file, func(n ast.Node) bool {
		if g, ok := n.(*ast.GoStmt); ok {
			out = append(out, ev(s, g.Pos(), "starts a goroutine"))
		}
		return true
	})
	for _, cg := range s.file.Comments {
		for _, c := range cg.List {
			if strings.HasPrefix(c.Text, "//go:linkname") {
				out = append(out, ev(s, c.Pos(), "uses //go:linkname"))
			}
		}
	}
	return out
}
