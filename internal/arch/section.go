package arch

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Native is the profile that goraph generate extends in .goraph/architecture.yaml.
const Native = "goraph-native"

// Section is the architecture: key of a workspace's goraph.yaml, the part of the policy that the workspace may add to
// the one goraph generate writes (Native, with the domains of the IR). It is a subset of
// schemas/architecture.schema.json, and decoding it strictly rejects every other key.
//
// Merge semantics: the workspace only adds, and nothing generated is removed or loosened.
//   - capability_bindings are appended after the standard library's and the profile's. A binding adds effects to
//     judge, so it can only tighten.
//   - exclude patterns are appended, but one that claims a package of a layer with an owner (the compiler's and the
//     leaf layers, whose packages sit at internal/<domain>/<layer>) is an error: the generated layers stay judged.
//   - layers.<name>.delegate_to is appended to the profile's list for that layer. Only a layer without an owner
//     (server, external) may be named: the delegation of the generated layers is the compiler's. The schema lets a
//     policy replace a layer whole, which would loosen it; the section does not.
type Section struct {
	Exclude            []string                `yaml:"exclude"`
	Layers             map[string]SectionLayer `yaml:"layers"`
	CapabilityBindings []bindingDoc            `yaml:"capability_bindings"`
}

// SectionLayer is what a Section may say of a layer.
type SectionLayer struct {
	DelegateTo []string `yaml:"delegate_to"`
}

// KeyError is a problem with one key of a Section, named by its path below architecture: (layers.server.delegate_to[0]).
type KeyError struct{ Key, Msg string }

func (e KeyError) Error() string { return e.Key + ": " + e.Msg }

func (s *Section) empty() bool {
	return s == nil || len(s.Exclude) == 0 && len(s.Layers) == 0 && len(s.CapabilityBindings) == 0
}

// Check reports everything in s that the policy of a workspace with these domains cannot take, in key order.
func (s *Section) Check(domains []string) []KeyError {
	if s.empty() {
		return nil
	}
	base, err := profile(Native)
	if err != nil {
		return []KeyError{{"", err.Error()}}
	}
	var out []KeyError
	fail := func(key, format string, args ...any) error { return KeyError{key, fmt.Sprintf(format, args...)} }
	keyErr := func(err error) {
		var ke KeyError
		if errors.As(err, &ke) {
			out = append(out, ke)
		}
	}

	for i, b := range s.CapabilityBindings {
		_, err := b.build(fmt.Sprintf("capability_bindings[%d]", i), fail)
		keyErr(err)
	}

	generated := map[string]string{} // concrete package of a layer with an owner -> layer
	for _, d := range domains {
		for _, name := range slices.Sorted(maps.Keys(base.Layers)) {
			if base.Layers[name].Owner == "" {
				continue
			}
			for _, m := range base.Layers[name].Match {
				if pkg := strings.ReplaceAll(m, "{domain}", d); !strings.ContainsAny(pkg, "*{}") {
					generated[pkg] = name
				}
			}
		}
	}
	isDomain := func(name string) bool { return slices.Contains(domains, name) }
	for i, x := range s.Exclude {
		key := fmt.Sprintf("exclude[%d]", i)
		pat, err := ParsePattern(x)
		if err != nil {
			out = append(out, KeyError{key, err.Error()})
			continue
		}
		for _, pkg := range slices.Sorted(maps.Keys(generated)) {
			if _, ok := pat.match(segments(pkg), isDomain); ok {
				out = append(out, KeyError{key, fmt.Sprintf("%q excludes %s, which is layer %s of the generated policy: its packages stay judged", x, pkg, generated[pkg])})
				break
			}
		}
	}

	for _, name := range slices.Sorted(maps.Keys(s.Layers)) {
		key := "layers." + name
		ld, ok := base.Layers[name]
		switch {
		case !ok:
			out = append(out, KeyError{key, fmt.Sprintf("not a layer of %s: they are %s", Native, strings.Join(slices.Sorted(maps.Keys(base.Layers)), ", "))})
			continue
		case ld.Owner != "":
			out = append(out, KeyError{key, fmt.Sprintf("layer %s is generated (owner %s): its delegation is not the workspace's to change", name, ld.Owner)})
			continue
		}
		for i, to := range s.Layers[name].DelegateTo {
			if _, ok := base.Layers[to]; !ok {
				out = append(out, KeyError{fmt.Sprintf("%s.delegate_to[%d]", key, i), fmt.Sprintf("unknown layer %q", to)})
			}
		}
	}
	return out
}

// Render is the text of the keys that s adds to the generated policy, to follow its domains: exclude, then the layers
// it changes, each written whole (a layer replaces the profile's of that name), then capability_bindings. It is
// empty for a Section that adds nothing. Check must have found no error.
func (s *Section) Render() ([]byte, error) {
	if s.empty() {
		return nil, nil
	}
	base, err := profile(Native)
	if err != nil {
		return nil, err
	}
	out := struct {
		Exclude            []string            `yaml:"exclude,omitempty"`
		Layers             map[string]layerDoc `yaml:"layers,omitempty"`
		CapabilityBindings []bindingDoc        `yaml:"capability_bindings,omitempty"`
	}{Exclude: s.Exclude, Layers: map[string]layerDoc{}, CapabilityBindings: s.CapabilityBindings}
	for name, sl := range s.Layers {
		ld := base.Layers[name]
		for _, to := range sl.DelegateTo {
			if !slices.Contains(ld.DelegateTo, to) {
				ld.DelegateTo = append(ld.DelegateTo, to)
			}
		}
		out.Layers[name] = ld
	}
	return yaml.Dump(out, yaml.WithIndent(2))
}
