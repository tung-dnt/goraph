package arch

import (
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/rules"
)

// Options picks the policy of a module that has no .goraph/architecture.yaml: a built-in profile by name.
type Options struct{ Profile string }

const listTimeout = 5 * time.Minute

// Check classifies every package of the module at root, judges every import against the policy, and judges what the
// code of every layer does against what the layer allows. It changes nothing in the repository. A *ConfigError means
// exit 2; a tool failure is an ERROR validator inside the report.
func Check(ctx context.Context, root, version string, opts Options) (*diag.Report, error) {
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		// shortcut: one module at the repository root, as guard does; go.work and nested modules arrive with V8.
		return nil, configErr("%s has no go.mod: this version validates one module at the repository root", root)
	}
	pol, err := Load(root, opts.Profile)
	if err != nil {
		return nil, err
	}
	reg, err := rules.Load()
	if err != nil {
		return nil, err
	}

	rep := diag.NewReport(version)
	v := diag.Validator{ID: "goraph-arch"}
	start := time.Now()
	defer func() {
		v.DurationMS = time.Since(start).Milliseconds()
		rep.Validators = append(rep.Validators, v)
	}()

	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	module, pkgs, err := goList(ctx, root)
	if err != nil {
		v.Status, v.Message = diag.Error, err.Error()
		return rep, nil
	}

	c := &checker{pol: pol, reg: reg, rep: rep, root: root, module: module, classified: map[string][]Class{}}
	c.run(pkgs)
	if err := c.effects(ctx); err != nil {
		v.Status, v.Message = diag.Error, err.Error()
		return rep, nil
	}

	v.Status = diag.Pass
	for _, d := range rep.Diagnostics {
		if d.Severity == diag.SevError && (d.Status == diag.Fail || d.Status == diag.Unknown) {
			v.Status = diag.Fail
		}
	}
	v.Message = fmt.Sprintf("%d packages, %d imports judged, %d functions analyzed", len(pkgs), c.judged, c.functions)
	rep.Sort()
	return rep, nil
}

type checker struct {
	pol        *Policy
	reg        *rules.Registry
	rep        *diag.Report
	root       string
	module     string
	classified map[string][]Class // by module-relative path
	judged     int
	functions  int
}

func (c *checker) classes(rel string) []Class {
	cs, ok := c.classified[rel]
	if !ok {
		cs = c.pol.Classify(rel)
		c.classified[rel] = cs
	}
	return cs
}

func (c *checker) run(pkgs []pkg) {
	filled := map[Class]bool{}
	for _, p := range pkgs {
		if c.pol.Excluded(p.rel) {
			continue
		}
		classes := c.classes(p.rel)
		for _, cl := range classes {
			filled[cl] = true
		}
		switch len(classes) {
		case 0:
			c.unclassified(p)
		case 1:
			c.judge(p, classes[0])
		default:
			c.ambiguous(p, classes)
		}
	}
	for _, l := range c.pol.Layers {
		if !l.Required {
			continue
		}
		for _, domain := range slices.Sorted(maps.Keys(c.pol.Domains)) {
			if !filled[Class{Layer: l.Name, Domain: domain}] {
				where := diag.Location{File: File, Symbol: "domains." + domain}
				c.finding(ruleUnclassified, diag.Fail, fmt.Sprintf("domain %s has no package in layer %s", domain, l.Name), where, File, "layer "+l.Name)
			}
		}
	}
}

func (c *checker) unclassified(p pkg) {
	msg := p.rel + " is in no layer"
	if domain := c.pol.undeclaredDomain(p.rel); domain != "" {
		msg += fmt.Sprintf("; if %s is a domain, list it under domains in %s", domain, File)
	}
	c.finding(ruleUnclassified, c.unknownIfLax(), msg, diag.Location{File: p.file(p.files[0]), Symbol: p.rel}, p.rel, p.rel)
}

func (c *checker) ambiguous(p pkg, classes []Class) {
	names := make([]string, len(classes))
	for i, cl := range classes {
		names[i] = cl.Layer
	}
	msg := fmt.Sprintf("%s is in more than one layer: %s", p.rel, strings.Join(names, ", "))
	c.finding(ruleAmbiguous, c.unknownIfLax(), msg, diag.Location{File: p.file(p.files[0]), Symbol: p.rel}, p.rel, strings.Join(names, ","))
}

// unknownIfLax is the status of a package the policy cannot place: FAIL in strict mode, else UNKNOWN (ADR 0013).
func (c *checker) unknownIfLax() diag.Status {
	if c.pol.Strict {
		return diag.Fail
	}
	return diag.Unknown
}

func (c *checker) judge(p pkg, from Class) {
	var sites map[string][]diag.Location // by import path, read once a package has a finding
	for _, imp := range p.imports {
		to, ok := c.target(imp)
		if !ok {
			continue
		}
		c.judged++
		rule, why := c.pol.Judge(from, to)
		if rule == "" {
			continue
		}
		if sites == nil {
			sites = c.importSites(p)
		}
		at := sites[imp]
		if len(at) == 0 {
			at = []diag.Location{{File: p.file(p.files[0])}}
		}
		for _, loc := range at {
			loc.Symbol = p.rel
			c.finding(rule, diag.Fail, fmt.Sprintf("%s imports %s: %s", p.rel, imp, why), loc, loc.File, imp)
		}
	}
}

// target describes an import for Judge. A package of this module that the policy cannot place, or leaves alone,
// has no target: it is reported on its own, once.
func (c *checker) target(imp string) (Target, bool) {
	switch {
	case imp == "C": // cgo, not a package
		return Target{}, false
	case pathUnder(imp, c.module):
		rel := "."
		if imp != c.module {
			rel = strings.TrimPrefix(imp, c.module+"/")
		}
		if c.pol.Excluded(rel) {
			return Target{}, false
		}
		classes := c.classes(rel)
		if len(classes) != 1 {
			return Target{}, false
		}
		return Target{Path: imp, Class: &classes[0]}, true
	}
	// shortcut: a module path without a dot in its first element reads as the standard library, as it does for the go command.
	return Target{Path: imp, Std: isStd(imp)}, true
}

// importSites finds where each import of p is written: one location per file that has it.
func (c *checker) importSites(p pkg) map[string][]diag.Location {
	out := map[string][]diag.Location{}
	fset := token.NewFileSet()
	for _, name := range p.files {
		f, err := parser.ParseFile(fset, filepath.Join(c.root, filepath.FromSlash(p.rel), name), nil, parser.ImportsOnly|parser.SkipObjectResolution)
		if err != nil {
			continue // go list read the same files, so this does not happen; the finding then points at the package's first file
		}
		for _, spec := range f.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			pos := fset.Position(spec.Pos())
			out[imp] = append(out[imp], diag.Location{File: p.file(name), Line: pos.Line, Column: pos.Column})
		}
	}
	return out
}

// finding records one diagnostic; its fingerprint is the rule, fpFile, the location's symbol and fpText.
func (c *checker) finding(id string, status diag.Status, message string, loc diag.Location, fpFile, fpText string) {
	c.rep.Add(c.newFinding(id, status, message, loc, fpFile, fpText))
}

func (c *checker) newFinding(id string, status diag.Status, message string, loc diag.Location, fpFile, fpText string) diag.Diagnostic {
	rule := c.reg.Get(id)
	d := diag.Diagnostic{
		RuleID:      id,
		Severity:    rule.Severity,
		Status:      status,
		Message:     message,
		Location:    &loc,
		Evidence:    &diag.Evidence{Detector: "goraph-arch"},
		Fingerprint: diag.Fingerprint(id, fpFile, loc.Symbol, fpText),
	}
	if rule.Remediation != nil {
		d.Remediation = &diag.Remediation{Strategy: rule.Remediation.Strategy, Instruction: rule.Remediation.Guidance}
	}
	return d
}
