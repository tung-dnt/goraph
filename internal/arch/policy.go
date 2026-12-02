// Package arch classifies the packages of a Go module into declared layers, judges every import by the identity of the
// imported package, never by its alias (ADR 0013), and judges what the code of every layer does, found with go/types,
// against the capabilities the layer lists. It imports nothing from the compiler (ADR 0010).
package arch

import (
	"fmt"
	"slices"
	"strings"
)

// The rules a policy emits.
const (
	ruleForbiddenImport = "ARC-002"
	ruleCrossDomain     = "ARC-003"
	ruleUnapproved      = "ARC-010"
	ruleUnclassified    = "ARC-016"
	ruleAmbiguous       = "ARC-017"
	ruleSharedPackage   = "ARC-018"
)

// Policy is the architecture of one module: its layers, its domains with the edges between them, the import paths
// that are banned or reserved to some layers, and what a call of some symbols does. Build one with Load; Classify
// and Judge are pure.
type Policy struct {
	Layers   []Layer             // sorted by name
	Exclude  []Pattern           // packages outside the policy
	Domains  map[string][]string // every domain, with the domains it may import (ARC-003); {domain} binds only these names
	Forbid   []Forbid
	Bindings []Binding // the symbols whose calls have capabilities: the standard library's, the profile's and the repository's
	Strict   bool      // unclassified and ambiguous packages fail; otherwise they are UNKNOWN
}

// Layer is a set of packages that share one rule for what they may import, and for what their code may do.
type Layer struct {
	Name     string
	Match    []Pattern   // the packages of the layer
	Except   []Pattern   // packages Match claims that belong to another layer, such as internal/server/paths in internal/server/**
	Allow    []ImportRef // what the layer may import; empty means the standard library only
	Deny     []ImportRef // imports refused even where Allow admits them, such as net/http under an Allow of the whole standard library
	Required bool        // every domain has a package in this layer
	Owner    string      // who edits the layer's files; read by ARC-020, not by Judge

	// Capabilities is what the layer's own code may do, itself or through a call it does not delegate: a capability
	// that is not listed, or is listed false, is denied. It is never nil after Load. (Allow, above, is about imports.)
	Capabilities map[Capability]bool
	DelegateTo   []string // layers whose effects stop at a call from this layer: authorized delegation
}

// ImportRef says which imports an Allow or Deny entry covers. It is sealed: Stdlib, Self, Any, Module or ThirdParty.
type ImportRef interface {
	fmt.Stringer
	covers(from Class, to Target) bool
}

// Stdlib covers one standard library package, or all of them when Path is empty.
type Stdlib struct{ Path string }

// Self covers the packages of a layer in the importing package's own domain.
type Self struct{ Layer string }

// Any covers the packages of a layer in any domain, where the Domains edges allow it (ARC-003).
type Any struct{ Layer string }

// Module covers an import path and everything below it, whether it names a module of the repository, another
// module or the standard library.
type Module struct{ Prefix string }

// ThirdParty covers every import outside this module and the standard library.
type ThirdParty struct{}

func (r Stdlib) covers(_ Class, to Target) bool { return to.Std && (r.Path == "" || to.Path == r.Path) }
func (r Self) covers(from Class, to Target) bool {
	return to.Class != nil && to.Class.Layer == r.Layer && to.Class.Domain == from.Domain
}
func (r Any) covers(_ Class, to Target) bool      { return to.Class != nil && to.Class.Layer == r.Layer }
func (r Module) covers(_ Class, to Target) bool   { return pathUnder(to.Path, r.Prefix) }
func (ThirdParty) covers(_ Class, to Target) bool { return !to.Std && to.Class == nil }

func (r Stdlib) String() string {
	if r.Path == "" {
		return "stdlib"
	}
	return "stdlib:" + r.Path
}
func (r Self) String() string     { return "self." + r.Layer }
func (r Any) String() string      { return "any." + r.Layer }
func (r Module) String() string   { return "module:" + r.Prefix }
func (ThirdParty) String() string { return "thirdparty" }

// Forbid bans an import path and everything below it, except in the layers listed in OnlyIn.
type Forbid struct {
	Prefix string
	OnlyIn []string // empty: banned everywhere (ARC-010); else only these layers may import it (ARC-018)
	Reason string
}

// Class is where one package sits: its layer, and the domain {domain} bound ("" in a layer without one).
type Class struct{ Layer, Domain string }

// Target is an imported package: a package of this module with its class, a standard library package, or another
// module's package.
type Target struct {
	Path  string // the import path as written
	Std   bool
	Class *Class // set for a package of this module
}

func (p *Policy) isDomain(name string) bool {
	_, ok := p.Domains[name]
	return ok
}

// Classify returns the class of the package at module-relative path rel in every layer that claims it: none means
// ARC-016, more than one ARC-017. Excluded packages are not asked (Excluded).
func (p *Policy) Classify(rel string) []Class {
	path := segments(rel)
	var out []Class
	for _, l := range p.Layers {
		if domain, ok := l.claims(path, p.isDomain); ok {
			out = append(out, Class{Layer: l.Name, Domain: domain})
		}
	}
	return out
}

func (l Layer) claims(path []string, isDomain func(string) bool) (string, bool) {
	for _, x := range l.Except {
		if _, ok := x.match(path, isDomain); ok {
			return "", false
		}
	}
	for _, m := range l.Match {
		if domain, ok := m.match(path, isDomain); ok {
			return domain, true
		}
	}
	return "", false
}

// Excluded reports whether the policy leaves the package at rel alone.
func (p *Policy) Excluded(rel string) bool {
	path := segments(rel)
	return slices.ContainsFunc(p.Exclude, func(x Pattern) bool {
		_, ok := x.match(path, p.isDomain)
		return ok
	})
}

// undeclaredDomain finds the name that would make rel a package of some layer if it were a declared domain.
func (p *Policy) undeclaredDomain(rel string) string {
	path := segments(rel)
	for _, l := range p.Layers {
		for _, m := range l.Match {
			if domain, ok := m.match(path, func(string) bool { return true }); ok && domain != "" && !p.isDomain(domain) {
				return domain
			}
		}
	}
	return ""
}

func (p *Policy) layer(name string) (Layer, bool) {
	i, ok := slices.BinarySearchFunc(p.Layers, name, func(l Layer, name string) int { return strings.Compare(l.Name, name) })
	if !ok {
		return Layer{}, false
	}
	return p.Layers[i], true
}

// Judge says whether a package of class from may import to: it returns "" when it may, else the ID of the rule the
// import breaks and why, worded to follow "<package> imports <path>:". from must come from Classify of this policy:
// an unknown layer is a programming error.
func (p *Policy) Judge(from Class, to Target) (rule, why string) {
	for _, f := range p.Forbid {
		if !pathUnder(to.Path, f.Prefix) {
			continue
		}
		reason := ""
		if f.Reason != "" {
			reason = ": " + f.Reason
		}
		switch {
		case len(f.OnlyIn) == 0:
			return ruleUnapproved, "banned everywhere" + reason
		case !slices.Contains(f.OnlyIn, from.Layer):
			return ruleSharedPackage, fmt.Sprintf("only layer %s may import it, not layer %s%s", strings.Join(f.OnlyIn, " or "), from.Layer, reason)
		}
	}

	layer, ok := p.layer(from.Layer)
	if !ok {
		panic("arch: unknown layer " + from.Layer)
	}
	for _, r := range layer.Deny {
		if r.covers(from, to) {
			return ruleForbiddenImport, fmt.Sprintf("layer %s denies %s", from.Layer, r)
		}
	}
	allow := layer.Allow
	if len(allow) == 0 {
		allow = []ImportRef{Stdlib{}}
	}
	crossDomain := false
	for _, r := range allow {
		if !r.covers(from, to) {
			continue
		}
		if _, viaAny := r.(Any); viaAny && !p.mayImportDomain(from.Domain, to.Class.Domain) {
			crossDomain = true
			continue
		}
		return "", ""
	}
	if crossDomain {
		return ruleCrossDomain, fmt.Sprintf("domain %s may not import domain %s: list %s under domains.%s", from.Domain, to.Class.Domain, to.Class.Domain, from.Domain)
	}
	if to.Class != nil {
		return ruleForbiddenImport, fmt.Sprintf("layer %s may not import layer %s", from.Layer, to.Class.Layer)
	}
	return ruleForbiddenImport, fmt.Sprintf("layer %s may not import it", from.Layer)
}

// mayImportDomain applies the Domains edges; a package outside every domain, or inside the same one, is not bound by them.
func (p *Policy) mayImportDomain(from, to string) bool {
	return from == "" || to == "" || from == to || slices.Contains(p.Domains[from], to)
}
