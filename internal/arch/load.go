package arch

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/tung-dnt/goraph/internal/yamlx"
)

// File is the repository-relative path of the architecture policy.
const File = ".goraph/architecture.yaml"

//go:embed profiles/*.yaml
var profiles embed.FS

// stdlibBindings is what the standard library does, shipped once: every profile includes it.
//
//go:embed bindings/stdlib.yaml
var stdlibBindings []byte

// ConfigError is a configuration problem: exit 2 (ADR 0012).
type ConfigError struct{ Msg string }

func (e *ConfigError) Error() string { return e.Msg }

func configErr(format string, args ...any) error { return &ConfigError{fmt.Sprintf(format, args...)} }

// document is a policy file as written, schemas/architecture.schema.json. A profile is the same document.
type document struct {
	Version            int                 `yaml:"version"`
	Extends            string              `yaml:"extends"`
	Strict             *bool               `yaml:"strict"`
	Exclude            []string            `yaml:"exclude"`
	Layers             map[string]layerDoc `yaml:"layers"`
	Domains            map[string][]string `yaml:"domains"`
	Forbid             []forbidDoc         `yaml:"forbid"`
	CapabilityBindings []bindingDoc        `yaml:"capability_bindings"`

	exclude []Pattern // Exclude parsed, in the document it was written in, so that an error names the right index
}

type layerDoc struct {
	Match        []string          `yaml:"match"`
	Except       []string          `yaml:"except,omitempty"`
	AllowImports []string          `yaml:"allow_imports,omitempty"`
	DenyImports  []string          `yaml:"deny_imports,omitempty"`
	Required     bool              `yaml:"required,omitempty"`
	Capabilities map[string]string `yaml:"capabilities"`
	DelegateTo   []string          `yaml:"delegate_to"`
	Owner        string            `yaml:"owner,omitempty"`
}

type forbidDoc struct {
	Prefix string   `yaml:"prefix"`
	OnlyIn []string `yaml:"only_in"`
	Reason string   `yaml:"reason"`
}

type bindingDoc struct {
	Package      string   `yaml:"package"`
	Symbol       string   `yaml:"symbol,omitempty"`
	Capabilities []string `yaml:"capabilities"`
}

var (
	layerName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	stdPath   = regexp.MustCompile(`^[a-z0-9/._-]+$`)
	pathChars = regexp.MustCompile(`^[A-Za-z0-9/._~-]+$`)
	owners    = []string{"compiler", "implementation", "integration", "sqlc", "maintainer"}
)

// ProfileNames lists the built-in profiles, sorted.
func ProfileNames() []string {
	files, _ := fs.Glob(profiles, "profiles/*.yaml") // the pattern is constant, so it cannot be malformed
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = strings.TrimSuffix(path.Base(f), ".yaml")
	}
	return names
}

// Load resolves the policy of the module at root: root/.goraph/architecture.yaml, or the built-in profile when the
// file is absent. A file together with a profile, or neither, is ambiguous and a *ConfigError.
func Load(root, profileName string) (*Policy, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(File)))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if profileName == "" {
			return nil, configErr("no architecture policy: add %s, or pass --profile with one of %s", File, strings.Join(ProfileNames(), ", "))
		}
		doc, err := profile(profileName)
		if err != nil {
			return nil, err
		}
		return doc.build(profileName + " profile")
	case err != nil:
		return nil, err
	case profileName != "":
		return nil, configErr("%s exists and --profile %s was given: write extends: %s in the file, or drop the flag", File, profileName, profileName)
	}
	return parse(File, data)
}

// parse builds the policy a file describes, on top of the profile it extends.
func parse(name string, data []byte) (*Policy, error) {
	doc, err := decode(name, data)
	if err != nil {
		return nil, err
	}
	if doc.Extends != "" {
		base, err := profile(doc.Extends)
		if err != nil {
			return nil, configErr("%s: extends: %v", name, err)
		}
		doc = merge(base, doc)
	}
	return doc.build(name)
}

func profile(name string) (*document, error) {
	data, err := profiles.ReadFile("profiles/" + name + ".yaml")
	if err != nil {
		return nil, configErr("unknown profile %q: the built-in profiles are %s", name, strings.Join(ProfileNames(), ", "))
	}
	doc, err := decode(name+" profile", data)
	if err != nil {
		return nil, err
	}
	if doc.Extends != "" {
		return nil, configErr("%s profile extends %s: a repository extends at most one profile", name, doc.Extends)
	}
	std, err := stdlib()
	if err != nil {
		return nil, err
	}
	doc.CapabilityBindings = slices.Concat(std, doc.CapabilityBindings)
	return doc, nil
}

// stdlib reads the bindings of the standard library, which every profile starts with.
func stdlib() ([]bindingDoc, error) {
	var file struct {
		Bindings []bindingDoc `yaml:"capability_bindings"`
	}
	if err := yamlx.LoadFile("bindings/stdlib.yaml", stdlibBindings, &file); err != nil {
		return nil, &ConfigError{err.Error()}
	}
	return file.Bindings, nil
}

func decode(name string, data []byte) (*document, error) {
	var doc document
	if err := yamlx.LoadFile(name, data, &doc); err != nil {
		return nil, &ConfigError{err.Error()}
	}
	if doc.Version != 1 {
		return nil, configErr("%s: version must be 1, got %d", name, doc.Version)
	}
	for i, s := range doc.Exclude {
		pat, err := ParsePattern(s)
		if err != nil {
			return nil, configErr("%s: exclude[%d]: %v", name, i, err)
		}
		doc.exclude = append(doc.exclude, pat)
	}
	for i, f := range doc.Forbid {
		if !pathChars.MatchString(f.Prefix) || strings.Trim(f.Prefix, "/") != f.Prefix {
			return nil, configErr("%s: forbid[%d].prefix: %q is not an import path prefix", name, i, f.Prefix)
		}
	}
	return &doc, nil
}

// merge lays over on base: a layer of over replaces the layer of that name, and exclude, forbid, capability
// bindings and the edges of every domain add up.
func merge(base, over *document) *document {
	out := &document{
		Version: 1,
		Strict:  base.Strict,
		exclude: slices.Concat(base.exclude, over.exclude),
		Layers:  map[string]layerDoc{},
		Domains: map[string][]string{},
		Forbid:  slices.Concat(base.Forbid, over.Forbid),

		CapabilityBindings: slices.Concat(base.CapabilityBindings, over.CapabilityBindings),
	}
	maps.Copy(out.Layers, base.Layers)
	maps.Copy(out.Layers, over.Layers)
	if over.Strict != nil {
		out.Strict = over.Strict
	}
	for _, domains := range []map[string][]string{base.Domains, over.Domains} {
		for name, edges := range domains {
			out.Domains[name] = append(out.Domains[name], edges...)
		}
	}
	return out
}

// build checks the document and turns it into a Policy. Every error names the key it is about.
func (d *document) build(name string) (*Policy, error) {
	fail := func(key, format string, args ...any) error {
		return configErr("%s: %s: %s", name, key, fmt.Sprintf(format, args...))
	}
	if len(d.Layers) == 0 {
		return nil, fail("layers", "declare a layer, or extend a profile")
	}
	p := &Policy{Strict: d.Strict == nil || *d.Strict, Domains: map[string][]string{}}

	for _, dom := range slices.Sorted(maps.Keys(d.Domains)) {
		if dom == "" || dom == "." || dom == ".." || strings.ContainsAny(dom, "/*{}") {
			return nil, fail("domains."+dom, "a domain is one path segment")
		}
		edges := slices.Compact(slices.Sorted(slices.Values(d.Domains[dom])))
		for _, to := range edges {
			if _, ok := d.Domains[to]; !ok {
				return nil, fail("domains."+dom, "%q is not a declared domain", to)
			}
		}
		p.Domains[dom] = edges
	}

	p.Exclude = d.exclude

	for _, n := range slices.Sorted(maps.Keys(d.Layers)) {
		l, err := d.Layers[n].build(n, fail)
		if err != nil {
			return nil, err
		}
		p.Layers = append(p.Layers, l)
	}
	for _, l := range p.Layers {
		for field, refs := range map[string][]ImportRef{"allow_imports": l.Allow, "deny_imports": l.Deny} {
			for i, r := range refs {
				var named string
				switch r := r.(type) {
				case Self:
					named = r.Layer
				case Any:
					named = r.Layer
				default:
					continue
				}
				if _, ok := p.layer(named); !ok {
					return nil, fail(fmt.Sprintf("layers.%s.%s[%d]", l.Name, field, i), "%s names the unknown layer %q", r, named)
				}
			}
		}
	}
	for _, l := range p.Layers {
		for i, to := range l.DelegateTo {
			if _, ok := p.layer(to); !ok {
				return nil, fail(fmt.Sprintf("layers.%s.delegate_to[%d]", l.Name, i), "unknown layer %q", to)
			}
		}
	}

	for i, b := range d.CapabilityBindings {
		bind, err := b.build(fmt.Sprintf("capability_bindings[%d]", i), fail)
		if err != nil {
			return nil, err
		}
		p.Bindings = append(p.Bindings, bind)
	}

	for _, f := range d.Forbid {
		for _, in := range f.OnlyIn {
			if _, ok := p.layer(in); !ok {
				return nil, fail("forbid["+f.Prefix+"].only_in", "unknown layer %q", in)
			}
		}
		p.Forbid = append(p.Forbid, Forbid(f))
	}
	return p, nil
}

func (ld layerDoc) build(name string, fail func(key, format string, args ...any) error) (Layer, error) {
	key := "layers." + name
	if !layerName.MatchString(name) {
		return Layer{}, fail(key, "a layer name is lower-case letters, digits and underscores, starting with a letter")
	}
	if ld.Owner != "" && !slices.Contains(owners, ld.Owner) {
		return Layer{}, fail(key+".owner", "%q is not one of %s", ld.Owner, strings.Join(owners, ", "))
	}
	if len(ld.Match) == 0 {
		return Layer{}, fail(key+".match", "a layer needs at least one pattern")
	}
	l := Layer{Name: name, Required: ld.Required, Owner: ld.Owner, Capabilities: map[Capability]bool{}, DelegateTo: slices.Clone(ld.DelegateTo)}
	for _, k := range slices.Sorted(maps.Keys(ld.Capabilities)) {
		c, err := ParseCapability(k)
		if err != nil {
			return Layer{}, fail(key+".capabilities", "%v", err)
		}
		switch ld.Capabilities[k] {
		case "allow":
			l.Capabilities[c] = true
		case "deny":
			l.Capabilities[c] = false
		default:
			return Layer{}, fail(key+".capabilities."+k, "%q is not allow or deny", ld.Capabilities[k])
		}
	}
	for _, group := range []struct {
		field string
		src   []string
		dst   *[]Pattern
	}{{"match", ld.Match, &l.Match}, {"except", ld.Except, &l.Except}} {
		for i, s := range group.src {
			pat, err := ParsePattern(s)
			if err != nil {
				return Layer{}, fail(fmt.Sprintf("%s.%s[%d]", key, group.field, i), "%v", err)
			}
			*group.dst = append(*group.dst, pat)
		}
	}
	if l.Required && slices.ContainsFunc(l.Match, func(m Pattern) bool {
		return !slices.ContainsFunc(m.segs, func(s seg) bool { return s.kind == segDomain })
	}) {
		return Layer{}, fail(key+".required", "every match pattern needs {domain}, so that there is one package per domain")
	}
	for _, group := range []struct {
		field string
		src   []string
		dst   *[]ImportRef
	}{{"allow_imports", ld.AllowImports, &l.Allow}, {"deny_imports", ld.DenyImports, &l.Deny}} {
		for i, s := range group.src {
			r, err := parseRef(s)
			if err != nil {
				return Layer{}, fail(fmt.Sprintf("%s.%s[%d]", key, group.field, i), "%v", err)
			}
			*group.dst = append(*group.dst, r)
		}
	}
	return l, nil
}

// parseRef reads stdlib, stdlib:<path>, thirdparty, self.<layer>, any.<layer> or module:<prefix>. Whether a named
// layer exists is for the caller to check.
func parseRef(s string) (ImportRef, error) {
	switch {
	case s == "stdlib":
		return Stdlib{}, nil
	case s == "thirdparty":
		return ThirdParty{}, nil
	case strings.HasPrefix(s, "stdlib:") && stdPath.MatchString(s[len("stdlib:"):]):
		return Stdlib{Path: s[len("stdlib:"):]}, nil
	case strings.HasPrefix(s, "module:") && pathChars.MatchString(s[len("module:"):]) && strings.Trim(s[len("module:"):], "/") == s[len("module:"):]:
		return Module{Prefix: s[len("module:"):]}, nil
	case strings.HasPrefix(s, "self.") && layerName.MatchString(s[len("self."):]):
		return Self{Layer: s[len("self."):]}, nil
	case strings.HasPrefix(s, "any.") && layerName.MatchString(s[len("any."):]):
		return Any{Layer: s[len("any."):]}, nil
	case strings.HasPrefix(s, "approved."):
		return nil, fmt.Errorf("%q: approved groups are not supported", s)
	}
	return nil, fmt.Errorf("%q is not stdlib, stdlib:<path>, thirdparty, self.<layer>, any.<layer> or module:<prefix>", s)
}

// build checks one capability binding; key names it in an error.
func (b bindingDoc) build(key string, fail func(key, format string, args ...any) error) (Binding, error) {
	if !pathChars.MatchString(b.Package) || strings.Trim(b.Package, "/") != b.Package {
		return Binding{}, fail(key+".package", "%q is not an import path", b.Package)
	}
	sym, err := parseSymbol(b.Symbol)
	if err != nil {
		return Binding{}, fail(key+".symbol", "%v", err)
	}
	if len(b.Capabilities) == 0 {
		return Binding{}, fail(key+".capabilities", "name at least one capability")
	}
	out := Binding{Package: b.Package, Symbol: b.Symbol, sym: sym}
	for i, s := range b.Capabilities {
		c, err := ParseCapability(s)
		if err != nil {
			return Binding{}, fail(fmt.Sprintf("%s.capabilities[%d]", key, i), "%v", err)
		}
		out.Caps = append(out.Caps, c)
	}
	return out, nil
}
