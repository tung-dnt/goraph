package arch

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	"github.com/tung-dnt/goraph/internal/schematest"
)

func schemaErr(t *testing.T, data string) error {
	t.Helper()
	var doc any
	if err := yaml.Unmarshal([]byte(data), &doc); err != nil {
		t.Fatal(err)
	}
	return schematest.Validate(t, "architecture.schema.json", doc)
}

// Every profile and every fixture policy follows the schema and builds a policy: the schema and the decoder agree.
func TestPoliciesFollowTheSchema(t *testing.T) {
	root := schematest.Root(t)
	files, err := filepath.Glob(filepath.Join(root, "testdata/arch/*/*/.goraph/architecture.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("fixtures: %v, %d files", err, len(files))
	}
	for _, name := range ProfileNames() {
		data, err := profiles.ReadFile("profiles/" + name + ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		if err := schemaErr(t, string(data)); err != nil {
			t.Errorf("profile %s: %v", name, err)
		}
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := schemaErr(t, string(data)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if _, err := parse(f, data); err != nil {
			t.Errorf("%s: the schema accepts it and the decoder does not: %v", f, err)
		}
	}
}

func TestSchemaRejectsWhatTheDecoderRejects(t *testing.T) {
	for name, yaml := range map[string]string{
		"neither layers nor extends": "version: 1\n",
		"unknown key":                "version: 1\nlayers: {a: {match: [x]}}\nlayer: {}\n",
		"unknown layer key":          "version: 1\nlayers: {a: {match: [x], allow: []}}\n",
		"unknown profile":            "version: 1\nextends: nope\n",
		"bad import ref":             "version: 1\nlayers: {a: {match: [x], allow_imports: [everything]}}\n",
		"forbid without prefix":      "version: 1\nlayers: {a: {match: [x]}}\nforbid: [{reason: why}]\n",
		"bad owner":                  "version: 1\nlayers: {a: {match: [x], owner: me}}\n",
	} {
		if schemaErr(t, yaml) == nil {
			t.Errorf("the schema accepts %s", name)
		}
	}
	if err := schemaErr(t, "version: 1\nextends: lean-go\ndomains: {auth: []}\n"); err != nil {
		t.Errorf("a repository that extends a profile and lists its domains is valid: %v", err)
	}
}

func TestBuildErrors(t *testing.T) {
	cases := []struct{ name, yaml, want string }{
		{"unknown key", "version: 1\nlayers: {a: {match: [x]}}\nlayer: {}\n", "test.yaml:3: field layer not found"},
		{"unknown layer key", "version: 1\nlayers:\n  a:\n    match: [x]\n    allow: []\n", "test.yaml:5: field allow not found"},
		{"duplicate layer", "version: 1\nlayers:\n  a: {match: [x]}\n  a: {match: [y]}\n", "test.yaml:4:"},
		{"version", "version: 2\nlayers: {a: {match: [x]}}\n", "version must be 1, got 2"},
		{"no layers", "version: 1\n", "layers: declare a layer, or extend a profile"},
		{"unknown profile", "version: 1\nextends: nope\n", `extends: unknown profile "nope"`},
		{"no match", "version: 1\nlayers: {a: {allow_imports: [stdlib]}}\n", "layers.a.match: a layer needs at least one pattern"},
		{"bad pattern", "version: 1\nlayers: {a: {match: [\"x//y\"]}}\n", "layers.a.match[0]"},
		{"bad except", "version: 1\nlayers: {a: {match: [x], except: [\"y*\"]}}\n", "layers.a.except[0]"},
		{"bad layer name", "version: 1\nlayers: {Bad-Name: {match: [x]}}\n", "layers.Bad-Name"},
		{"unknown import ref", "version: 1\nlayers: {a: {match: [x], allow_imports: [everything]}}\n", `layers.a.allow_imports[0]: "everything" is not stdlib`},
		{"unknown self layer", "version: 1\nlayers: {a: {match: [x], allow_imports: [self.b]}}\n", `layers.a.allow_imports[0]: self.b names the unknown layer "b"`},
		{"unknown any layer in deny", "version: 1\nlayers: {a: {match: [x], deny_imports: [any.b]}}\n", `layers.a.deny_imports[0]: any.b names the unknown layer "b"`},
		{"approved group", "version: 1\nlayers: {a: {match: [x], allow_imports: [approved.transport]}}\n", "approved groups arrive with V3"},
		{"capabilities", "version: 1\nlayers: {a: {match: [x], capabilities: {database.read: deny}}}\n", "layers.a.capabilities: capability checks arrive with V3"},
		{"capability bindings", "version: 1\nlayers: {a: {match: [x]}}\ncapability_bindings: [{package: p, capabilities: [database.read]}]\n", "capability_bindings: capability checks arrive with V3"},
		{"bad owner", "version: 1\nlayers: {a: {match: [x], owner: me}}\n", `layers.a.owner: "me" is not one of`},
		{"required without domain", "version: 1\nlayers: {a: {match: [x], required: true}}\n", "layers.a.required: every match pattern needs {domain}"},
		{"domain edge to nowhere", "version: 1\nlayers: {a: {match: [x]}}\ndomains: {auth: [ghost]}\n", `domains.auth: "ghost" is not a declared domain`},
		{"domain with a slash", "version: 1\nlayers: {a: {match: [x]}}\ndomains: {\"a/b\": []}\n", "domains.a/b: a domain is one path segment"},
		{"forbid prefix", "version: 1\nlayers: {a: {match: [x]}}\nforbid: [{prefix: \"/bad\"}]\n", `forbid[0].prefix: "/bad" is not an import path prefix`},
		{"forbid only_in", "version: 1\nlayers: {a: {match: [x]}}\nforbid: [{prefix: p, only_in: [b]}]\n", `forbid[p].only_in: unknown layer "b"`},
		{"bad exclude", "version: 1\nextends: lean-go\nlayers: {a: {match: [x]}}\nexclude: [\"a//b\"]\n", "exclude[0]"},
	}
	for _, c := range cases {
		_, err := parse("test.yaml", []byte(c.yaml))
		var ce *ConfigError
		if !errors.As(err, &ce) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want a ConfigError containing %q", c.name, err, c.want)
		}
	}
}

func TestLoadPicksTheFileOrTheProfile(t *testing.T) {
	write := func(dir, yaml string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, ".goraph"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, File), []byte(yaml), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	wantConfigErr := func(dir, profile, want string) {
		t.Helper()
		_, err := Load(dir, profile)
		var ce *ConfigError
		if !errors.As(err, &ce) || !strings.Contains(err.Error(), want) {
			t.Errorf("Load(%q): %v, want a ConfigError containing %q", profile, err, want)
		}
	}

	empty := t.TempDir()
	wantConfigErr(empty, "", "no architecture policy: add .goraph/architecture.yaml, or pass --profile with one of domain-cqrs, goraph-native, lean-go")
	wantConfigErr(empty, "nope", `unknown profile "nope"`)
	wantConfigErr(empty, "../x", `unknown profile "../x"`)
	if p, err := Load(empty, "lean-go"); err != nil || len(p.Layers) == 0 {
		t.Errorf("--profile lean-go without a file: %v", err)
	}

	withFile := t.TempDir()
	write(withFile, "version: 1\nextends: lean-go\ndomains: {auth: []}\n")
	if p, err := Load(withFile, ""); err != nil || !p.isDomain("auth") {
		t.Errorf("a file that extends lean-go: %v", err)
	}
	wantConfigErr(withFile, "lean-go", "exists and --profile lean-go was given")
}

func TestDomainCQRSIsGoraphNativeWithoutOwners(t *testing.T) {
	load := func(name string) []Layer {
		doc, err := profile(name)
		if err != nil {
			t.Fatal(err)
		}
		p, err := doc.build(name)
		if err != nil {
			t.Fatal(err)
		}
		return p.Layers
	}
	native, cqrs := load("goraph-native"), load("domain-cqrs")
	owned := 0
	for i := range native {
		if native[i].Owner != "" {
			owned++
		}
		native[i].Owner = ""
	}
	if owned == 0 {
		t.Error("goraph-native names the owner of its generated layers")
	}
	for _, l := range cqrs {
		if l.Owner != "" {
			t.Errorf("domain-cqrs layer %s has owner %s", l.Name, l.Owner)
		}
	}
	if !reflect.DeepEqual(native, cqrs) {
		t.Error("domain-cqrs and goraph-native differ in more than the owners: keep the two files in step")
	}
}

// TestIndependentOfCompiler keeps arch usable on repositories without a graph (ADR 0010): no package of the
// compiler is in arch's transitive dependencies.
func TestIndependentOfCompiler(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range strings.Fields(string(out)) {
		for _, pkg := range []string{"compile", "gen", "ir", "spec", "verify", "workspace", "scaffold"} {
			if dep == "github.com/tung-dnt/goraph/internal/"+pkg {
				t.Errorf("internal/arch depends on %s", dep)
			}
		}
	}
	if !slices.Contains(strings.Fields(string(out)), "github.com/tung-dnt/goraph/internal/diag") {
		t.Error("the check no longer reports through internal/diag")
	}
}
