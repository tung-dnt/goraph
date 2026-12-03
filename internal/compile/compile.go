// Package compile resolves specs into the IR and enforces the graph rules.
package compile

import (
	"cmp"
	"errors"
	"fmt"
	"go/token"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/tung-dnt/goraph/internal/expr"
	"github.com/tung-dnt/goraph/internal/ir"
	"github.com/tung-dnt/goraph/internal/spec"
)

var (
	idRe     = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+$`)
	stepRe   = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	fieldRe  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	domainRe = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
)

// Names the generated operation body declares; a step variable may not shadow them.
var reserved = map[string]bool{"ctx": true, "auth": true, "in": true, "err": true, "q": true, "db": true, "domain": true, "commands": true, "queries": true, "fmt": true, "context": true}

// Compile builds the IR from ws. It returns every spec error it finds, sorted by position.
func Compile(ws *spec.Workspace) (*ir.Program, error) {
	c := &compiler{p: &ir.Program{Schema: ir.Schema, Module: ws.Module}, ids: map[string]spec.Pos{}}
	c.declare(ws)
	if err := c.errs.Err(); err != nil {
		return nil, err
	}
	c.records(ws.Records)
	c.leaves(ws.Leaves)
	c.features(ws)
	for _, o := range ws.Operations {
		c.operation(o)
	}
	c.workflows(ws.Workflows)
	c.files(ws)
	if err := c.errs.Err(); err != nil {
		return nil, err
	}
	sortByID(c.p.Features, func(x ir.Feature) ir.ID { return x.ID })
	sortByID(c.p.Records, func(x ir.Record) ir.ID { return x.ID })
	sortByID(c.p.Errors, func(x ir.Error) ir.ID { return x.ID })
	sortByID(c.p.Leaves, func(x ir.Leaf) ir.ID { return x.ID })
	sortByID(c.p.Operations, func(x ir.Operation) ir.ID { return x.ID })
	sortByID(c.p.Workflows, func(x ir.Workflow) ir.ID { return x.ID })
	return c.p, nil
}

func sortByID[T any](xs []T, key func(T) ir.ID) {
	sort.Slice(xs, func(i, j int) bool { return key(xs[i]) < key(xs[j]) })
}

type compiler struct {
	p    *ir.Program
	errs spec.List
	ids  map[string]spec.Pos
}

func (c *compiler) id(pos spec.Pos, what, id string) {
	if !idRe.MatchString(id) {
		c.errs.Add(pos, "%s id %q must match %s", what, id, idRe)
		return
	}
	if prev, ok := c.ids[id]; ok {
		c.errs.Add(pos, "%s id %q is already declared at %s", what, id, prev)
		return
	}
	c.ids[id] = pos
}

// declare registers every ID first, so that references resolve regardless of file order.
func (c *compiler) declare(ws *spec.Workspace) {
	for _, r := range ws.Records {
		c.id(r.Pos, "record", r.ID)
	}
	for _, f := range ws.Features {
		c.id(f.Pos, "feature", f.ID)
		for _, e := range f.Errors {
			c.id(f.Pos, "error", e.ID)
			c.p.Errors = append(c.p.Errors, ir.Error{ID: ir.ID(e.ID), Message: e.Message})
		}
	}
	for _, l := range ws.Leaves {
		c.id(l.Pos, "leaf", l.ID)
	}
	for _, o := range ws.Operations {
		c.id(o.Pos, "operation", o.ID)
	}
	for _, w := range ws.Workflows {
		c.id(w.Pos, "workflow", w.ID)
	}
	if len(ws.Features) == 0 && len(ws.Records)+len(ws.Leaves)+len(ws.Operations)+len(ws.Workflows) > 0 {
		c.errs.Add(spec.Pos{File: "specs", Line: 1, Col: 1}, "records, leaves, operations and workflows need a feature that names their domain")
	}
}

// files rejects two IDs that generate one file, and so one function, in one package: generate would write only one.
func (c *compiler) files(ws *spec.Workspace) {
	owner := map[string]string{}
	claim := func(pos spec.Pos, pkg, id string) {
		file := pkg + "/" + ir.ID(id).FileName()
		key := ir.ID(id).Domain() + "/" + file
		prev, ok := owner[key]
		if file == "operations/leaves_contract.go" {
			prev, ok = "the leaf contract", true
		}
		if ok {
			c.errs.Add(pos, "%s generates %s, as %s does: the last segments of their ids must differ", id, file, prev)
			return
		}
		owner[key] = id
	}
	for _, l := range ws.Leaves {
		pkg := "commands"
		if l.Kind == string(ir.LeafQuery) {
			pkg = "queries"
		}
		claim(l.Pos, pkg, l.ID)
	}
	for _, o := range ws.Operations {
		claim(o.Pos, "operations", o.ID)
	}
	for _, w := range ws.Workflows {
		claim(w.Pos, "workflows", w.ID)
	}
}

func (c *compiler) records(rs []spec.Record) {
	for _, r := range rs {
		rec := ir.Record{ID: ir.ID(r.ID)}
		seen := map[string]bool{}
		for _, f := range r.Fields {
			switch {
			case !fieldRe.MatchString(f.Name):
				c.errs.Add(r.Pos, "record %s: field %q must match %s", r.ID, f.Name, fieldRe)
			case seen[f.Name]:
				c.errs.Add(r.Pos, "record %s: field %q is declared twice", r.ID, f.Name)
			case !ir.IsScalar(f.Type) && !c.isRecord(rs, f.Type):
				c.errs.Add(r.Pos, "record %s: field %q has unknown type %q", r.ID, f.Name, f.Type)
			}
			seen[f.Name] = true
			rec.Fields = append(rec.Fields, ir.Field{Name: f.Name, Type: f.Type})
		}
		c.p.Records = append(c.p.Records, rec)
	}
	// A record that contains itself has no Go representation.
	for _, r := range rs {
		if path := cycle(c.p, ir.ID(r.ID), nil); path != nil {
			c.errs.Add(r.Pos, "record %s contains itself: %s", r.ID, strings.Join(path, " -> "))
		}
	}
}

func cycle(p *ir.Program, id ir.ID, path []string) []string {
	if slices.Contains(path, string(id)) {
		return append(path, string(id))
	}
	rec, _ := p.Record(id)
	for _, f := range rec.Fields {
		if !ir.IsScalar(f.Type) {
			if c := cycle(p, ir.ID(f.Type), append(path, string(id))); c != nil {
				return c
			}
		}
	}
	return nil
}

func (c *compiler) isRecord(rs []spec.Record, id string) bool {
	return slices.ContainsFunc(rs, func(r spec.Record) bool { return r.ID == id })
}

func (c *compiler) recordRef(pos spec.Pos, what, id string) {
	if _, ok := c.p.Record(ir.ID(id)); !ok {
		c.errs.Add(pos, "%s refers to unknown record %q", what, id)
	}
}

func (c *compiler) errorRefs(pos spec.Pos, what string, ids []string) []ir.ID {
	out := make([]ir.ID, 0, len(ids))
	for _, id := range ids {
		if _, ok := c.p.Error(ir.ID(id)); !ok {
			c.errs.Add(pos, "%s refers to unknown error %q", what, id)
		}
		out = append(out, ir.ID(id))
	}
	slices.Sort(out)
	return out
}

func kind(k string) (ir.LeafKind, bool) {
	switch ir.LeafKind(k) {
	case ir.LeafCommand, ir.LeafQuery:
		return ir.LeafKind(k), true
	}
	return "", false
}

func (c *compiler) leaves(ls []spec.Leaf) {
	for _, l := range ls {
		k, ok := kind(l.Kind)
		if !ok {
			c.errs.Add(l.Pos, "leaf %s: kind must be command or query, got %q", l.ID, l.Kind)
		}
		c.recordRef(l.Pos, "leaf "+l.ID+" input", l.Input)
		c.recordRef(l.Pos, "leaf "+l.ID+" output", l.Output)
		c.p.Leaves = append(c.p.Leaves, ir.Leaf{
			ID: ir.ID(l.ID), Kind: k, Input: ir.ID(l.Input), Output: ir.ID(l.Output), Repository: l.Repository,
			Errors: c.errorRefs(l.Pos, "leaf "+l.ID, l.Errors),
		})
	}
}

func (c *compiler) features(ws *spec.Workspace) {
	owner := map[string]string{}
	for _, f := range ws.Features {
		switch {
		case !domainRe.MatchString(f.Domain):
			c.errs.Add(f.Pos, "feature %s: domain %q must match %s", f.ID, f.Domain, domainRe)
		case f.Domain == "server" || f.Domain == "external" || f.Domain == "shared":
			c.errs.Add(f.Pos, "feature %s: domain %q is the package internal/%s of the workspace", f.ID, f.Domain, f.Domain)
		}
		feat := ir.Feature{ID: ir.ID(f.ID), Owner: f.Owner, Domain: f.Domain}
		for _, a := range f.Acceptance {
			feat.Acceptance = append(feat.Acceptance, f.Dir+"/"+a)
		}
		slices.Sort(feat.Acceptance)
		for _, op := range f.Operations {
			if !slices.ContainsFunc(ws.Operations, func(o spec.Operation) bool { return o.ID == op }) {
				c.errs.Add(f.Pos, "feature %s refers to unknown operation %q", f.ID, op)
			}
			if prev, ok := owner[op]; ok {
				c.errs.Add(f.Pos, "operation %s belongs to both %s and %s", op, prev, f.ID)
			}
			owner[op] = f.ID
			feat.Operations = append(feat.Operations, ir.ID(op))
		}
		slices.Sort(feat.Operations)
		c.p.Features = append(c.p.Features, feat)
	}
	c.domains(ws)
	for _, o := range ws.Operations {
		if _, ok := owner[o.ID]; !ok {
			c.errs.Add(o.Pos, "operation %s belongs to no feature", o.ID)
		}
	}
}

// domains checks that every id sits in the domain of a feature, and that no id refers to one of another domain: domains
// share nothing, and shared code lives outside them.
func (c *compiler) domains(ws *spec.Workspace) {
	declared := map[string]bool{}
	for _, f := range ws.Features {
		declared[f.Domain] = true
	}
	for id, pos := range c.ids {
		if !declared[ir.ID(id).Domain()] {
			c.errs.Add(pos, "id %q is in no feature's domain", id)
		}
	}
	ref := func(pos spec.Pos, from string, to ...string) {
		for _, t := range to {
			if d := ir.ID(t).Domain(); t != "" && !ir.IsScalar(t) && d != ir.ID(from).Domain() {
				c.errs.Add(pos, "%s refers to %s of domain %s: a domain does not refer to another domain", from, t, d)
			}
		}
	}
	for _, r := range ws.Records {
		for _, f := range r.Fields {
			ref(r.Pos, r.ID, f.Type)
		}
	}
	for _, f := range ws.Features {
		if d := ir.ID(f.ID).Domain(); d != f.Domain {
			c.errs.Add(f.Pos, "feature %s is in domain %s, not its domain %s", f.ID, d, f.Domain)
		}
		ids := slices.Clone(f.Operations)
		for _, e := range f.Errors {
			ids = append(ids, e.ID)
		}
		ref(f.Pos, f.ID, ids...)
	}
	for _, l := range ws.Leaves {
		ref(l.Pos, l.ID, append([]string{l.Input, l.Output}, l.Errors...)...)
	}
	for _, o := range ws.Operations {
		ref(o.Pos, o.ID, append([]string{o.Input, o.Output}, o.Errors...)...)
		for _, s := range o.Steps {
			ref(s.Pos, o.ID, s.Leaf)
		}
	}
	for _, w := range ws.Workflows {
		ref(w.Pos, w.ID, w.Entity)
	}
}

// fields each step kind may set, besides id and kind.
var stepFields = map[string][]string{
	"authorize": {"next", "permission"},
	"condition": {"expr", "on_true", "on_false"},
	"call":      {"leaf", "bind", "next"},
	"return":    {"value"},
	"fail":      {"error"},
}

func (c *compiler) operation(o spec.Operation) {
	k, ok := kind(o.Kind)
	if !ok {
		c.errs.Add(o.Pos, "operation %s: kind must be command or query, got %q", o.ID, o.Kind)
	}
	c.recordRef(o.Pos, "operation "+o.ID+" input", o.Input)
	c.recordRef(o.Pos, "operation "+o.ID+" output", o.Output)
	op := ir.Operation{
		ID: ir.ID(o.ID), Kind: k, Input: ir.ID(o.Input), Output: ir.ID(o.Output),
		Errors: c.errorRefs(o.Pos, "operation "+o.ID, o.Errors), Permission: o.Permission, Entry: ir.StepID(o.Entry),
	}

	steps := map[string]spec.Step{}
	for _, s := range o.Steps {
		if !stepRe.MatchString(s.ID) {
			c.errs.Add(s.Pos, "step id %q must match %s", s.ID, stepRe)
		} else if _, dup := steps[s.ID]; dup {
			c.errs.Add(s.Pos, "step %q is declared twice", s.ID)
		}
		allowed, known := stepFields[s.Kind]
		if !known {
			c.errs.Add(s.At("kind"), "step %s: unknown kind %q", s.ID, s.Kind)
		}
		for key := range s.ValuePos {
			if key != "id" && key != "kind" && known && !slices.Contains(allowed, key) {
				c.errs.Add(s.At(key), "step %s: a %s step has no %q", s.ID, s.Kind, key)
			}
		}
		steps[s.ID] = s
	}
	if _, ok := steps[o.Entry]; !ok {
		c.errs.Add(o.Pos, "operation %s: entry %q is not a step", o.ID, o.Entry)
	}
	if len(c.errs) > 0 {
		return
	}

	w := walker{c: c, op: &op, steps: steps, preds: map[string]string{}}
	w.walk(o.Entry, "", expr.Scope{Program: c.p, Vars: map[string]expr.Var{"input": {Go: "in", Type: o.Input}}})
	for _, s := range o.Steps {
		if _, ok := w.preds[s.ID]; !ok {
			c.errs.Add(s.Pos, "step %s is unreachable from entry %s", s.ID, o.Entry)
		}
	}
	if o.Permission != "" && !slices.ContainsFunc(op.Steps, func(s ir.Step) bool { _, ok := s.(ir.Authorize); return ok }) {
		c.errs.Add(o.Pos, "operation %s declares permission %q, but no authorize step enforces it", o.ID, o.Permission)
	}
	sort.Slice(op.Steps, func(i, j int) bool { return op.Steps[i].StepID() < op.Steps[j].StepID() })
	c.p.Operations = append(c.p.Operations, op)
}

type walker struct {
	c     *compiler
	op    *ir.Operation
	steps map[string]spec.Step
	preds map[string]string // step -> predecessor; "" for the entry
}

// walk visits a processing tree. Every step has one predecessor and every branch ends in return or fail.
func (w *walker) walk(id, from string, scope expr.Scope) {
	s, ok := w.steps[id]
	if !ok {
		w.c.errs.Add(w.steps[from].Pos, "step %s goes to unknown step %q", from, id)
		return
	}
	if prev, seen := w.preds[id]; seen {
		w.c.errs.Add(w.steps[from].Pos, "step %s goes to %s, which already follows %q: version 1 graphs must be trees", from, id, prev)
		return
	}
	w.preds[id] = from
	next := func(to, key string) {
		if to == "" {
			w.c.errs.Add(s.Pos, "step %s needs %s", id, key)
			return
		}
		w.walk(to, id, scope)
	}

	switch s.Kind {
	case "authorize":
		perm := s.Permission
		if perm == "" {
			perm = w.op.Permission
		}
		if perm == "" {
			w.c.errs.Add(s.Pos, "step %s: no permission, and the operation declares none", id)
		}
		w.op.Steps = append(w.op.Steps, ir.Authorize{ID: ir.StepID(id), Next: ir.StepID(s.Next), Permission: perm})
		next(s.Next, "next")
	case "condition":
		w.expr(s, "expr", s.Expr, scope, "bool")
		w.op.Steps = append(w.op.Steps, ir.Condition{ID: ir.StepID(id), Expr: s.Expr, OnTrue: ir.StepID(s.OnTrue), OnFalse: ir.StepID(s.OnFalse)})
		next(s.OnTrue, "on_true")
		next(s.OnFalse, "on_false")
	case "call":
		w.call(s, scope)
		v := ir.Camel(id)
		if reserved[v] || token.IsKeyword(v) {
			w.c.errs.Add(s.Pos, "step id %q collides with the generated name %q", id, v)
		}
		leaf, _ := w.c.p.Leaf(ir.ID(s.Leaf))
		inner := expr.Scope{Program: scope.Program, Vars: map[string]expr.Var{strings.ReplaceAll(id, "-", "_"): {Go: v, Type: string(leaf.Output)}}}
		for k, x := range scope.Vars {
			inner.Vars[k] = x
		}
		if s.Next == "" {
			w.c.errs.Add(s.Pos, "step %s needs next", id)
			return
		}
		w.walk(s.Next, id, inner)
	case "return":
		w.expr(s, "value", s.Value, scope, string(w.op.Output))
		w.op.Steps = append(w.op.Steps, ir.Return{ID: ir.StepID(id), Value: s.Value})
	case "fail":
		if !slices.Contains(w.op.Errors, ir.ID(s.Error)) {
			w.c.errs.Add(s.At("error"), "step %s fails with %q, which operation %s does not declare", id, s.Error, w.op.ID)
		}
		w.op.Steps = append(w.op.Steps, ir.Fail{ID: ir.StepID(id), Error: ir.ID(s.Error)})
	}
}

func (w *walker) call(s spec.Step, scope expr.Scope) {
	leaf, ok := w.c.p.Leaf(ir.ID(s.Leaf))
	if !ok {
		w.c.errs.Add(s.At("leaf"), "step %s calls unknown leaf %q", s.ID, s.Leaf)
		return
	}
	if w.op.Kind == ir.LeafQuery && leaf.Kind == ir.LeafCommand {
		w.c.errs.Add(s.At("leaf"), "query operation %s cannot call command leaf %s", w.op.ID, leaf.ID)
	}
	for _, e := range leaf.Errors {
		if !slices.Contains(w.op.Errors, e) {
			w.c.errs.Add(s.At("leaf"), "leaf %s may fail with %s, which operation %s does not declare", leaf.ID, e, w.op.ID)
		}
	}
	in, _ := w.c.p.Record(leaf.Input)
	call := ir.Call{ID: ir.StepID(s.ID), Next: ir.StepID(s.Next), Leaf: leaf.ID}
	for _, f := range in.Fields {
		src, ok := s.Bind[f.Name]
		if !ok {
			w.c.errs.Add(s.At("bind"), "step %s does not bind field %q of %s", s.ID, f.Name, in.ID)
			continue
		}
		w.expr(s, "bind", src, scope, f.Type)
		call.Bind = append(call.Bind, ir.Binding{Field: f.Name, Expr: src})
	}
	for name := range s.Bind {
		if _, ok := in.FieldType(name); !ok {
			w.c.errs.Add(s.At("bind"), "step %s binds %q, which %s does not have", s.ID, name, in.ID)
		}
	}
	sort.Slice(call.Bind, func(i, j int) bool { return call.Bind[i].Field < call.Bind[j].Field })
	w.op.Steps = append(w.op.Steps, call)
}

func (w *walker) expr(s spec.Step, key, src string, scope expr.Scope, want string) {
	pos := s.At(key)
	_, got, err := expr.Compile(src, scope)
	var ee *expr.Error
	if errors.As(err, &ee) {
		if key != "bind" {
			pos.Col += ee.Col - 1
		}
		w.c.errs.Add(pos, "step %s: %s: %s", s.ID, src, ee.Msg)
		return
	}
	if got != want {
		w.c.errs.Add(pos, "step %s: %s has type %s, want %s", s.ID, src, got, want)
	}
}

// workflows checks each workflow as leanflow's workflow.New does at startup, and what New does not: every state is
// reachable from the initial one; a transient state has an edge out, at most one of them unguarded, and no event; an
// idle state's edges have an event each, distinct events and distinct targets; and an event names one target, since
// it compiles to one function that advances there.
func (c *compiler) workflows(ws []spec.Workflow) {
	for _, w := range ws {
		bad := func(pos spec.Pos, format string, args ...any) {
			c.errs.Add(pos, "workflow %s: %s", w.ID, fmt.Sprintf(format, args...))
		}
		c.recordRef(w.Pos, "workflow "+w.ID+" entity", w.Entity)
		state := func(pos spec.Pos, s string) {
			switch {
			case !stepRe.MatchString(s):
				bad(pos, "state %q must match %s", s, stepRe)
			case s == ir.Failed:
				bad(pos, "state %q is the implicit failed state", s)
			}
		}
		kind := map[string]string{} // idle or final; transient otherwise
		for _, set := range []struct {
			name   string
			states []string
		}{{"idle", w.Idle}, {"final", w.Final}} {
			for _, s := range set.states {
				state(w.Pos, s)
				if kind[s] != "" {
					bad(w.Pos, "state %s is listed as %s and %s", s, kind[s], set.name)
				}
				kind[s] = set.name
			}
		}
		state(w.Pos, w.Initial)
		if kind[w.Initial] == "final" {
			bad(w.Pos, "the initial state %s is final", w.Initial)
		}

		out := map[string][]spec.Transition{}
		states := map[string]bool{w.Initial: true}
		for _, s := range slices.Concat(w.Idle, w.Final) {
			states[s] = true
		}
		for _, t := range w.Transitions {
			state(t.Pos, t.From)
			state(t.Pos, t.To)
			out[t.From] = append(out[t.From], t)
			states[t.From], states[t.To] = true, true
		}

		scope := expr.Scope{Program: c.p, Vars: map[string]expr.Var{"entity": {Go: "p", Type: w.Entity}}}
		target := map[string]string{} // event -> the state it advances to
		for _, s := range slices.Sorted(maps.Keys(states)) {
			edges := out[s]
			switch kind[s] {
			case "final":
				if len(edges) > 0 {
					bad(edges[0].Pos, "final state %s cannot be left", s)
				}
			case "idle":
				events, targets := map[string]bool{}, map[string]bool{}
				for _, t := range edges {
					switch {
					case !stepRe.MatchString(t.Event):
						bad(t.Pos, "the edge %s -> %s leaves idle state %s, so it needs an event matching %s", t.From, t.To, s, stepRe)
					case events[t.Event]:
						bad(t.Pos, "idle state %s has two edges for event %s", s, t.Event)
					case targets[t.To]:
						bad(t.Pos, "idle state %s has two edges to %s", s, t.To)
					case target[t.Event] != "" && target[t.Event] != t.To:
						bad(t.Pos, "event %s goes to %s here and to %s elsewhere", t.Event, t.To, target[t.Event])
					}
					if t.When != "" {
						bad(t.Pos, "the edge %s -> %s leaves idle state %s, which its event decides: it takes no when", t.From, t.To, s)
					}
					events[t.Event], targets[t.To], target[t.Event] = true, true, t.To
				}
			default:
				if len(edges) == 0 {
					bad(w.Pos, "transient state %s has no edge out", s)
				}
				unguarded := 0
				for _, t := range edges {
					if t.Event != "" {
						bad(t.Pos, "the edge %s -> %s leaves transient state %s, which moves by itself: it takes no event", t.From, t.To, s)
					}
					if t.When == "" {
						unguarded++
						continue
					}
					_, got, err := expr.Compile(t.When, scope)
					var ee *expr.Error
					switch {
					case errors.As(err, &ee):
						bad(t.Pos, "when %s: %s", t.When, ee.Msg)
					case err == nil && got != "bool":
						bad(t.Pos, "when %s has type %s, want bool", t.When, got)
					}
				}
				if unguarded > 1 {
					bad(edges[1].Pos, "transient state %s has %d unguarded edges out", s, unguarded)
				}
			}
		}

		reached, todo := map[string]bool{w.Initial: true}, []string{w.Initial}
		for len(todo) > 0 {
			s := todo[0]
			todo = todo[1:]
			for _, t := range out[s] {
				if !reached[t.To] {
					reached[t.To] = true
					todo = append(todo, t.To)
				}
			}
		}
		for _, s := range slices.Sorted(maps.Keys(states)) {
			if !reached[s] {
				bad(w.Pos, "state %s is unreachable from %s", s, w.Initial)
			}
		}

		wf := ir.Workflow{ID: ir.ID(w.ID), Entity: ir.ID(w.Entity), Initial: w.Initial,
			Idle: append([]string{}, slices.Sorted(slices.Values(w.Idle))...), Final: append([]string{}, slices.Sorted(slices.Values(w.Final))...),
			Transitions: []ir.Transition{}}
		for _, t := range w.Transitions {
			wf.Transitions = append(wf.Transitions, ir.Transition{From: t.From, To: t.To, Event: t.Event, When: t.When})
		}
		slices.SortFunc(wf.Transitions, func(a, b ir.Transition) int { return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To)) })
		c.p.Workflows = append(c.p.Workflows, wf)
	}
}
