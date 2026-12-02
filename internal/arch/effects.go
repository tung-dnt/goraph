package arch

import (
	"cmp"
	"context"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/rules"
)

// ruleUndeclaredEffect judges an effect that no catalog rule names the capability of.
const ruleUndeclaredEffect = "ARC-014"

// Effect is something one function does to the world, itself or through what it calls.
type Effect struct {
	Cap     Capability
	Unknown bool           // a call that cannot be resolved may have it: the capability cannot be ruled out
	Site    token.Position // the call, the reference or the go statement in the judged function
	Path    []string       // the call path from the judged function, which comes first, to what has the effect
}

type effectKey struct {
	cap     Capability
	unknown bool
}

// better is a total order on the effects a function may have for one key: the shortest path, then the earliest site,
// then the path itself. Summaries keep the least, so that a run says the same thing every time.
func better(a, b Effect) bool {
	if c := cmp.Compare(len(a.Path), len(b.Path)); c != 0 {
		return c < 0
	}
	c := cmp.Or(strings.Compare(a.Site.Filename, b.Site.Filename), cmp.Compare(a.Site.Line, b.Site.Line), cmp.Compare(a.Site.Column, b.Site.Column))
	if c != 0 {
		return c < 0
	}
	return slices.Compare(a.Path, b.Path) < 0
}

// node is one function of the module that has a body, or the initialization of the variables of a package.
type node struct {
	sym   string // module-relative package path, a dot, then Func or Type.Method
	rel   string // module-relative path of its package
	layer string // "" for a package that no layer claims or that the policy leaves alone
	pos   token.Position
	edges []edge
	dyn   []dynSite
	sum   map[effectKey]Effect // what it does, itself or through what it calls
}

// edge is a call, or a reference that may become one, of another function of the module.
type edge struct {
	to   *node
	site token.Position
	via  string // set when the target is one of several a dynamic call may reach: what the call went through
}

// dynSite is a call of an interface method of the module (m), or of a function value (sig), whose target is not known.
type dynSite struct {
	site token.Position
	m    *types.Func
	sig  *types.Signature
}

func (n *node) add(e Effect) bool {
	k := effectKey{e.Cap, e.Unknown}
	if old, ok := n.sum[k]; ok && !better(e, old) {
		return false
	}
	n.sum[k] = e
	return true
}

type implKey struct {
	recv types.Type
	name string
}

// graph is the static call graph of the module, with what every function does.
type graph struct {
	fset    *token.FileSet
	module  string
	bound   map[string][]Binding // by import path
	nodes   map[*types.Func]*node
	order   []*node // by position, so that every walk of the graph is the same
	pkgs    map[string]bool
	named   []*types.Named
	taken   map[*node][]types.Type // the module functions used as values, with the type of the value
	impls   map[implKey][]*node
	targets map[string][]*node
	policy  *Policy
}

// loadTyped loads the packages of the module at root with syntax and types, tests excluded, as goList does. The
// dependencies come from export data, so that only the files of the module are parsed. Type errors are not this
// check's to report (go build does), and an import that does not resolve is not one either: it judges what resolved.
func loadTyped(ctx context.Context, root string) ([]*packages.Package, error) {
	cfg := &packages.Config{
		Context:    ctx,
		Dir:        root,
		BuildFlags: []string{"-mod=readonly"},
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports |
			packages.NeedTypes | packages.NeedSyntax | packages.NeedTypesInfo,
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("loading types timed out: %w", ctx.Err())
		}
		return nil, fmt.Errorf("go/packages ./...: %w", err)
	}
	slices.SortFunc(pkgs, func(a, b *packages.Package) int { return strings.Compare(a.PkgPath, b.PkgPath) })
	return pkgs, nil
}

// rel is the module-relative path of a package of the module, or the import path as written for another.
func (g *graph) rel(importPath string) string {
	switch {
	case importPath == g.module:
		return g.module
	case g.pkgs[importPath]:
		return strings.TrimPrefix(importPath, g.module+"/")
	}
	return importPath
}

// symbol names a function for a finding: its package, then Func or Type.Method.
func (g *graph) symbol(f *types.Func) string {
	name := f.Name()
	if recv, isMethod := recvName(f); isMethod && recv != "" {
		name = recv + "." + name
	}
	if f.Pkg() == nil {
		return name
	}
	return g.rel(f.Pkg().Path()) + "." + name
}

// buildGraph reads every function body of pkgs, finds what each does itself, and joins the functions into a graph;
// layerOf says which layer claims a package, by import path.
func buildGraph(pkgs []*packages.Package, module string, pol *Policy, layerOf func(importPath string) string) *graph {
	g := &graph{
		module:  module,
		bound:   map[string][]Binding{},
		nodes:   map[*types.Func]*node{},
		pkgs:    map[string]bool{},
		taken:   map[*node][]types.Type{},
		impls:   map[implKey][]*node{},
		targets: map[string][]*node{},
		policy:  pol,
	}
	for _, b := range pol.Bindings {
		g.bound[b.Package] = append(g.bound[b.Package], b)
	}
	for _, p := range pkgs {
		if p.Types != nil && p.TypesInfo != nil {
			g.pkgs[p.PkgPath] = true
			g.fset = p.Fset
		}
	}
	if g.fset == nil {
		return g // nothing loaded far enough to read
	}

	type body struct {
		n    *node
		p    *packages.Package
		root ast.Node
	}
	var bodies []body
	for _, p := range pkgs {
		if !g.pkgs[p.PkgPath] {
			continue
		}
		layer := layerOf(p.PkgPath)
		g.collectTypes(p.Types)
		var vars *node
		for _, f := range p.Syntax {
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					fn, ok := p.TypesInfo.Defs[d.Name].(*types.Func)
					if !ok || d.Body == nil {
						continue
					}
					n := g.newNode(g.symbol(fn), p.PkgPath, layer, d.Name.Pos())
					g.nodes[fn] = n
					bodies = append(bodies, body{n, p, d.Body})
				case *ast.GenDecl:
					if d.Tok != token.VAR {
						continue
					}
					if vars == nil {
						vars = g.newNode(g.rel(p.PkgPath)+".init", p.PkgPath, layer, d.Pos())
					}
					bodies = append(bodies, body{vars, p, d})
				}
			}
		}
	}
	for _, b := range bodies {
		g.scan(b.n, b.p.TypesInfo, b.root)
	}
	slices.SortFunc(g.order, func(a, b *node) int {
		return cmp.Or(strings.Compare(a.pos.Filename, b.pos.Filename), cmp.Compare(a.pos.Line, b.pos.Line), cmp.Compare(a.pos.Column, b.pos.Column), strings.Compare(a.sym, b.sym))
	})
	g.resolve()
	g.solve()
	return g
}

func (g *graph) newNode(sym, pkgPath, layer string, pos token.Pos) *node {
	n := &node{sym: sym, rel: g.rel(pkgPath), layer: layer, pos: g.fset.Position(pos), sum: map[effectKey]Effect{}}
	g.order = append(g.order, n)
	return n
}

// collectTypes remembers the named types declared at the top of a package: the candidates of a call through an interface.
func (g *graph) collectTypes(pkg *types.Package) {
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || tn.IsAlias() {
			continue
		}
		if n, ok := tn.Type().(*types.Named); ok && n.TypeParams().Len() == 0 && !types.IsInterface(n) {
			g.named = append(g.named, n)
		}
	}
}

// scan finds what the code under root does itself, and which functions it uses. A function literal belongs to the
// function that holds it, whether it is called there or not: its effects are the holder's.
func (g *graph) scan(n *node, info *types.Info, root ast.Node) {
	called := map[*ast.Ident]bool{} // the names that a call of a function goes through
	var visit func(ast.Node) bool
	visit = func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.GoStmt:
			n.add(Effect{Cap: ConcurrencySpawn, Site: g.fset.Position(x.Pos()), Path: []string{n.sym, "go statement"}})
		case *ast.CallExpr:
			g.call(n, info, x, called)
		case *ast.SelectorExpr:
			if f, ok := info.Uses[x.Sel].(*types.Func); ok {
				g.use(n, f, x.Sel.Pos(), called[x.Sel], info.TypeOf(x))
				ast.Inspect(x.X, visit)
				return false
			}
		case *ast.Ident:
			if f, ok := info.Uses[x].(*types.Func); ok {
				g.use(n, f, x.Pos(), called[x], info.TypeOf(x))
			}
		}
		return true
	}
	ast.Inspect(root, visit)
}

// call tells a call of a function by name, which use handles, from a call of a function value, whose target is unknown.
func (g *graph) call(n *node, info *types.Info, call *ast.CallExpr, called map[*ast.Ident]bool) {
	fun := ast.Unparen(call.Fun)
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = ast.Unparen(f.X)
	case *ast.IndexListExpr:
		fun = ast.Unparen(f.X)
	}
	var name *ast.Ident
	switch f := fun.(type) {
	case *ast.FuncLit:
		return // its body is scanned in place
	case *ast.Ident:
		name = f
	case *ast.SelectorExpr:
		name = f.Sel
	}
	switch typeutil.Callee(info, call).(type) {
	case *types.Func:
		called[name] = true
		return
	case *types.Builtin:
		return
	}
	if tv, ok := info.Types[call.Fun]; ok && tv.IsType() {
		return // a conversion
	}
	if sig, ok := typeOf(info, call.Fun).(*types.Signature); ok {
		n.dyn = append(n.dyn, dynSite{site: g.fset.Position(call.Pos()), sig: sig})
	}
}

func typeOf(info *types.Info, e ast.Expr) types.Type {
	if t := info.TypeOf(e); t != nil {
		return t.Underlying()
	}
	return nil
}

// use records what a use of f in n does. A function is used when it is called and when it is only referred to, since
// a method value or expression, or a function passed to another, is a call that has not happened yet.
func (g *graph) use(n *node, f *types.Func, pos token.Pos, isCall bool, valueType types.Type) {
	f = f.Origin()
	site := g.fset.Position(pos)
	for _, c := range g.capsOf(f) {
		n.add(Effect{Cap: c, Site: site, Path: []string{n.sym, g.symbol(f)}})
	}
	if to, ok := g.nodes[f]; ok {
		n.edges = append(n.edges, edge{to: to, site: site})
		if !isCall {
			if valueType == nil {
				valueType = f.Type()
			}
			if !slices.ContainsFunc(g.taken[to], func(t types.Type) bool { return types.Identical(t, valueType) }) {
				g.taken[to] = append(g.taken[to], valueType)
			}
		}
		return
	}
	if sig, ok := f.Type().(*types.Signature); ok && sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) && f.Pkg() != nil && g.pkgs[f.Pkg().Path()] {
		n.dyn = append(n.dyn, dynSite{site: site, m: f})
	}
}

// capsOf is what the bindings say a use of f does.
func (g *graph) capsOf(f *types.Func) []Capability {
	if f.Pkg() == nil {
		return nil
	}
	var out []Capability
	for _, b := range g.bound[f.Pkg().Path()] {
		if b.matches(f) {
			for _, c := range b.Caps {
				if !slices.Contains(out, c) {
					out = append(out, c)
				}
			}
		}
	}
	return out
}

// resolve turns the dynamic calls into edges to every function that may be their target: for an interface method of
// the module, the methods of the module's types that implement the interface; for a function value, the functions of
// the module that are used as values and have its type.
func (g *graph) resolve() {
	for _, n := range g.order {
		for _, d := range n.dyn {
			var via string
			var targets []*node
			if d.m != nil {
				via, targets = g.symbol(d.m)+" (interface)", g.implementers(d.m)
			} else {
				via, targets = types.TypeString(d.sig, func(p *types.Package) string { return p.Name() })+" (function value)", g.valueTargets(d.sig)
			}
			for _, to := range targets {
				n.edges = append(n.edges, edge{to: to, site: d.site, via: via})
			}
		}
	}
}

// implementers are the methods that a call of the interface method m may run: those of the types of the module that
// implement the interface m is declared on. Types declared inside a function, and generic ones, are not followed.
func (g *graph) implementers(m *types.Func) []*node {
	recv := m.Type().(*types.Signature).Recv().Type() // the caller checked that m has an interface receiver
	key := implKey{recv, m.Name()}
	if out, ok := g.impls[key]; ok {
		return out
	}
	var out []*node
	if iface, ok := recv.Underlying().(*types.Interface); ok {
		for _, t := range g.named {
			for _, cand := range []types.Type{t, types.NewPointer(t)} { // *T has every method T has: stop at the first that implements
				if !types.Implements(cand, iface) {
					continue
				}
				if sel := types.NewMethodSet(cand).Lookup(m.Pkg(), m.Name()); sel != nil {
					if fn, ok := sel.Obj().(*types.Func); ok {
						if to := g.nodes[fn.Origin()]; to != nil && !slices.Contains(out, to) {
							out = append(out, to)
						}
					}
				}
				break
			}
		}
	}
	g.impls[key] = out
	return out
}

func (g *graph) valueTargets(sig *types.Signature) []*node {
	key := types.TypeString(sig, nil)
	if out, ok := g.targets[key]; ok {
		return out
	}
	var out []*node
	for _, to := range g.order {
		if slices.ContainsFunc(g.taken[to], func(t types.Type) bool { return types.Identical(t, sig) }) {
			out = append(out, to)
		}
	}
	g.targets[key] = out
	return out
}

// delegated says that the effects of to stop at a call from from: from's layer lists to's.
func (g *graph) delegated(from, to *node) bool {
	if from.layer == "" || to.layer == "" {
		return false
	}
	l, ok := g.policy.layer(from.layer)
	return ok && slices.Contains(l.DelegateTo, to.layer)
}

// solve passes what every function does up to the functions that call it, until nothing changes: a cycle of calls
// must not hide what one of its members does from another. Every function ends with the least of the effects it may
// have for each key (better), whatever order the sweeps take.
func (g *graph) solve() {
	for changed := true; changed; {
		changed = false
		for _, n := range g.order {
			for _, e := range n.edges {
				if g.delegated(n, e.to) {
					continue
				}
				for k, eff := range e.to.sum {
					k.unknown = k.unknown || e.via != ""
					length := 1 + len(eff.Path)
					if e.via != "" {
						length++
					}
					if old, ok := n.sum[k]; ok && len(old.Path) < length {
						continue
					}
					p := make([]string, 0, length)
					p = append(p, n.sym)
					if e.via != "" {
						p = append(p, e.via)
					}
					p = append(p, eff.Path...)
					if n.add(Effect{Cap: k.cap, Unknown: k.unknown, Site: e.site, Path: p}) {
						changed = true
					}
				}
			}
		}
	}
}

// capabilityRules says which catalog rule judges a denied effect of each capability: the rule that names it in its
// capability field. A rule whose detector is a linter reports what the linter finds, not effects.
func capabilityRules(reg *rules.Registry) map[Capability]string {
	out := map[Capability]string{}
	for _, r := range reg.Rules {
		if r.Capability != "" && r.Detector.Engine != "golangci-lint" {
			out[Capability(r.Capability)] = r.ID
		}
	}
	return out
}

// effects finds what the code of every layer does and reports what its layer does not allow: a capability that
// layers.<name>.capabilities does not list is denied, whether the code has it itself or through a call that the
// layer does not delegate. A call that cannot be resolved is UNKNOWN for what some candidate has.
func (c *checker) effects(ctx context.Context) error {
	pkgs, err := loadTyped(ctx, c.root)
	if err != nil {
		return err
	}
	layerOf := func(importPath string) string {
		rel := "."
		if importPath != c.module {
			rel = strings.TrimPrefix(importPath, c.module+"/")
		}
		if c.pol.Excluded(rel) {
			return ""
		}
		if classes := c.classes(rel); len(classes) == 1 {
			return classes[0].Layer
		}
		return ""
	}
	g := buildGraph(pkgs, c.module, c.pol, layerOf)
	byCap := capabilityRules(c.reg)
	ruleOf := func(capability Capability) string {
		if id, ok := byCap[capability]; ok {
			return id
		}
		return ruleUndeclaredEffect
	}
	c.functions = len(g.order)
	for _, n := range g.order {
		if n.layer == "" {
			continue
		}
		l, _ := c.pol.layer(n.layer)
		for _, k := range slices.SortedFunc(maps.Keys(n.sum), func(a, b effectKey) int {
			return cmp.Or(cmp.Compare(a.cap, b.cap), cmp.Compare(boolInt(a.unknown), boolInt(b.unknown)))
		}) {
			if l.Capabilities[k.cap] {
				continue
			}
			if _, definite := n.sum[effectKey{k.cap, false}]; k.unknown && definite {
				continue // the effect is certain: what might be is not news
			}
			c.effectFinding(ruleOf(k.cap), n, l, n.sum[k])
		}
	}
	for _, p := range pkgs {
		if layer := layerOf(p.PkgPath); layer != "" && p.Types != nil {
			l, _ := c.pol.layer(layer)
			c.unresolvedBindings(p, l, g, ruleOf)
		}
	}
	return nil
}

// unresolvedBindings reports the capabilities a layer denies of a package that p imports, that capability_bindings
// binds, and that did not resolve (a module that is not downloaded): what p calls there cannot be seen, so none of it
// can be ruled out. A package of the module that is incomplete is in an import cycle, which the imports already say.
func (c *checker) unresolvedBindings(p *packages.Package, l Layer, g *graph, ruleOf func(Capability) string) {
	for _, imp := range p.Types.Imports() {
		if imp.Complete() || g.pkgs[imp.Path()] {
			continue
		}
		var denied []Capability
		for _, b := range g.bound[imp.Path()] {
			for _, bound := range b.Caps {
				if !l.Capabilities[bound] && !slices.Contains(denied, bound) {
					denied = append(denied, bound)
				}
			}
		}
		slices.Sort(denied)
		rel := g.rel(p.PkgPath)
		for _, denial := range denied {
			loc := diag.Location{File: rel, Symbol: rel}
			for _, f := range p.Syntax {
				for _, spec := range f.Imports {
					if target, err := strconv.Unquote(spec.Path.Value); err == nil && target == imp.Path() {
						pos := g.fset.Position(spec.Pos())
						loc.File, loc.Line, loc.Column = path.Join(rel, filepath.Base(pos.Filename)), pos.Line, pos.Column
					}
				}
			}
			msg := fmt.Sprintf("%s imports %s, which does not resolve and which capability_bindings binds, so a call of it cannot be seen: layer %s does not allow %s", rel, imp.Path(), l.Name, denial)
			d := c.newFinding(ruleOf(denial), diag.Unknown, msg, loc, loc.File, string(denial)+" "+imp.Path())
			d.Capability = string(denial)
			c.rep.Add(d)
		}
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (c *checker) effectFinding(id string, n *node, l Layer, e Effect) {
	status, verb := diag.Fail, "has"
	if e.Unknown {
		status, verb = diag.Unknown, "may have"
	}
	route := strings.Join(e.Path, " -> ")
	msg := fmt.Sprintf("%s %s the effect %s, which layer %s does not allow: %s", n.sym, verb, e.Cap, l.Name, route)
	if e.Unknown {
		msg += " (the target of a call is not known)"
	}
	loc := diag.Location{File: path.Join(n.rel, filepath.Base(e.Site.Filename)), Line: e.Site.Line, Column: e.Site.Column, Symbol: n.sym}
	if n.rel == c.module {
		loc.File = filepath.Base(e.Site.Filename)
	}
	d := c.newFinding(id, status, msg, loc, loc.File, string(e.Cap)+" "+route)
	d.Capability = string(e.Cap)
	d.Evidence.CallPath = e.Path
	c.rep.Add(d)
}
