package arch

import (
	"reflect"
	"strings"
	"testing"
)

const testModule = "example.com/fx"

func mustParse(t *testing.T, yaml string) *Policy {
	t.Helper()
	p, err := parse("test.yaml", []byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// classes names the classes of rel as "layer" or "layer/domain".
func classes(p *Policy, rel string) []string {
	var out []string
	for _, c := range p.Classify(rel) {
		if c.Domain != "" {
			out = append(out, c.Layer+"/"+c.Domain)
		} else {
			out = append(out, c.Layer)
		}
	}
	return out
}

func TestClassify(t *testing.T) {
	p := mustParse(t, `
version: 1
domains: {auth: [], note: []}
exclude: [tools/**]
layers:
  cmd:    {match: [cmd/*]}
  server: {match: [internal/server/**], except: [internal/server/paths]}
  paths:  {match: [internal/server/paths]}
  root:   {match: ["internal/{domain}"]}
  rules:  {match: ["internal/{domain}/domain"]}
  http:   {match: ["internal/{domain}/delivery/**", "internal/{domain}/api/**"]}
  shared: {match: ["internal/{domain}/*"]}
`)
	for rel, want := range map[string][]string{
		"cmd/web":                       {"cmd"},
		"cmd/web/x":                     nil, // * is one segment
		"cmd":                           nil,
		"internal/server":               {"server"},
		"internal/server/servertest":    {"server"},
		"internal/server/paths":         {"paths"},  // except carves it out of server
		"internal/server/paths/deeper":  {"server"}, // except names one package, not its subtree
		"internal/auth":                 {"root/auth"},
		"internal/note/domain":          {"rules/note", "shared/note"}, // two layers: ambiguous
		"internal/note/other":           {"shared/note"},
		"internal/note/delivery":        {"http/note", "shared/note"},
		"internal/note/delivery/http":   {"http/note"}, // ** reaches below, shared's * does not
		"internal/note/api/v1":          {"http/note"},
		"internal/other":                nil, // other is not a declared domain
		"internal/other/domain":         nil,
		"internal/note/deep/er/package": nil,
		"pkg/form":                      nil,
		".":                             nil,
	} {
		if got := classes(p, rel); !reflect.DeepEqual(got, want) {
			t.Errorf("Classify(%q) = %v, want %v", rel, got, want)
		}
	}
	if !p.Excluded("tools/gen") || !p.Excluded("tools") || p.Excluded("internal/note") {
		t.Error("exclude tools/** must leave out tools and below, and nothing else")
	}
}

func TestUndeclaredDomainNamesTheDomainToDeclare(t *testing.T) {
	p := mustParse(t, `
version: 1
domains: {auth: []}
layers:
  root: {match: ["internal/{domain}"]}
  rules: {match: ["internal/{domain}/domain"]}
`)
	for rel, want := range map[string]string{
		"internal/note":        "note",
		"internal/note/domain": "note",
		"internal/auth":        "", // declared: nothing to add
		"internal/note/other":  "", // no domain would place it
		"cmd/web":              "",
	} {
		if got := p.undeclaredDomain(rel); got != want {
			t.Errorf("undeclaredDomain(%q) = %q, want %q", rel, got, want)
		}
	}
}

// A repository layer replaces the profile's layer of that name entirely, allow list included.
func TestRemapReplacesTheProfileLayer(t *testing.T) {
	base := mustParse(t, "version: 1\nextends: lean-go\ndomains: {auth: []}\n")
	if got := classes(base, "cmd/admin"); !reflect.DeepEqual(got, []string{"cmd"}) {
		t.Fatalf("lean-go classifies cmd/admin as %v", got)
	}
	if rule, why := judge(t, base, "cmd/admin", testModule+"/internal/server"); rule != "" {
		t.Fatalf("lean-go lets cmd import the server, got %s: %s", rule, why)
	}

	p := mustParse(t, `
version: 1
extends: lean-go
domains: {auth: []}
layers:
  cmd:
    match: [cmd/web]
  cmd_admin:
    match: [cmd/admin]
    allow_imports: [stdlib, any.server]
`)
	if got := classes(p, "cmd/web"); !reflect.DeepEqual(got, []string{"cmd"}) {
		t.Errorf("cmd/web is %v", got)
	}
	if got := classes(p, "cmd/admin"); !reflect.DeepEqual(got, []string{"cmd_admin"}) {
		t.Errorf("cmd/admin is %v: the replaced cmd layer must not claim it", got)
	}
	// The remapped cmd layer has no allow_imports of its own: the profile's list went with the profile's matcher.
	if rule, _ := judge(t, p, "cmd/web", testModule+"/internal/server"); rule != ruleForbiddenImport {
		t.Errorf("remapped cmd imports the server: %q", rule)
	}
	if rule, _ := judge(t, p, "cmd/admin", testModule+"/internal/server"); rule != "" {
		t.Errorf("cmd_admin imports the server: %q", rule)
	}
}

func TestMergeAddsUpExcludeForbidAndDomains(t *testing.T) {
	p := mustParse(t, `
version: 1
extends: lean-go
strict: false
exclude: [scripts/**]
domains: {auth: [], note: [auth]}
forbid:
  - {prefix: github.com/foo/bar}
`)
	base, err := profile("lean-go")
	if err != nil {
		t.Fatal(err)
	}
	if want := len(base.Exclude) + 1; len(p.Exclude) != want {
		t.Errorf("%d excludes, want the profile's %d and one more", len(p.Exclude), want)
	}
	if want := len(base.Forbid) + 1; len(p.Forbid) != want || p.Forbid[len(p.Forbid)-1].Prefix != "github.com/foo/bar" {
		t.Errorf("forbid %v, want the profile's entries and github.com/foo/bar last", p.Forbid)
	}
	if !reflect.DeepEqual(p.Domains, map[string][]string{"auth": nil, "note": {"auth"}}) {
		t.Errorf("domains %v", p.Domains)
	}
	if p.Strict {
		t.Error("strict: false of the repository must win over the profile")
	}
}

// judge asks Judge about an import of the package at rel, as Check does.
func judge(t *testing.T, p *Policy, rel, imp string) (rule, why string) {
	t.Helper()
	return judgeIn(t, p, testModule, rel, imp)
}

func judgeIn(t *testing.T, p *Policy, module, rel, imp string) (rule, why string) {
	t.Helper()
	from := p.Classify(rel)
	if len(from) != 1 {
		t.Fatalf("%s is in %d layers, want 1", rel, len(from))
	}
	c := &checker{pol: p, module: module, classified: map[string][]Class{}}
	to, ok := c.target(imp)
	if !ok {
		t.Fatalf("%s has no target", imp)
	}
	return p.Judge(from[0], to)
}

func TestJudgeImportRefs(t *testing.T) {
	p := mustParse(t, `
version: 1
domains: {billing: [ledger], ledger: []}
layers:
  app:
    match: ["internal/{domain}/app"]
    allow_imports: [stdlib:fmt, stdlib:errors, stdlib:net, thirdparty, self.model, any.api, "module:example.com/fx/internal/shared"]
    deny_imports: ["module:github.com/evil", "module:encoding/json"]
  model:
    match: ["internal/{domain}/model"]
  api:
    match: ["internal/{domain}/api"]
  shared:
    match: [internal/shared]
    allow_imports: [stdlib, thirdparty]
  free:
    match: [internal/free]
    allow_imports: [stdlib, any.model, any.app]
forbid:
  - {prefix: github.com/banned, reason: gone for good}
  - {prefix: github.com/sdk, only_in: [shared], reason: only shared talks to it}
`)
	cases := []struct {
		from, imp string
		want      string // the rule, "" when allowed
	}{
		// Stdlib: one package alone, or all of them
		{"internal/billing/app", "fmt", ""},
		{"internal/billing/app", "net", ""},
		{"internal/billing/app", "net/http", ruleForbiddenImport}, // stdlib:net is net, not net/http
		{"internal/billing/app", "os", ruleForbiddenImport},
		{"internal/shared", "os", ""},
		{"internal/shared", "net/http/httptest", ""},
		// ThirdParty, and Deny winning over it
		{"internal/billing/app", "github.com/some/lib", ""},
		{"internal/billing/app", "github.com/evil/lib", ruleForbiddenImport},
		{"internal/billing/app", "encoding/json", ruleForbiddenImport},
		{"internal/billing/app", "encoding/json/v2", ruleForbiddenImport}, // module: covers everything below
		{"internal/billing/app", "encoding/xml", ruleForbiddenImport},     // not allowed anyway
		// Self is the same domain, Any every domain along the edges
		{"internal/billing/app", testModule + "/internal/billing/model", ""},
		{"internal/billing/app", testModule + "/internal/ledger/model", ruleForbiddenImport}, // self.model only
		{"internal/billing/app", testModule + "/internal/billing/api", ""},
		{"internal/billing/app", testModule + "/internal/ledger/api", ""},              // billing: [ledger]
		{"internal/ledger/app", testModule + "/internal/ledger/api", ""},               // same domain needs no edge
		{"internal/ledger/app", testModule + "/internal/billing/api", ruleCrossDomain}, // edges are directed
		{"internal/billing/model", testModule + "/internal/billing/api", ruleForbiddenImport},
		// Module names a package of this module by its full path
		{"internal/billing/app", testModule + "/internal/shared", ""},
		{"internal/ledger/app", testModule + "/internal/shared", ""},
		// a layer without allow_imports may import the standard library only
		{"internal/billing/model", "fmt", ""},
		{"internal/billing/model", "github.com/some/lib", ruleForbiddenImport},
		// a package outside every domain is not bound by the edges
		{"internal/free", testModule + "/internal/ledger/model", ""},
		{"internal/free", testModule + "/internal/billing/app", ""},
		// forbid: banned everywhere, or reserved to some layers; it speaks before the layers do
		{"internal/billing/app", "github.com/banned/x", ruleUnapproved},
		{"internal/shared", "github.com/banned", ruleUnapproved},
		{"internal/billing/app", "github.com/sdk/s3", ruleSharedPackage},
		{"internal/shared", "github.com/sdk/s3", ""},
		{"internal/shared", "github.com/sdkx/s3", ""}, // whole path elements
	}
	for _, c := range cases {
		rule, why := judge(t, p, c.from, c.imp)
		if rule != c.want {
			t.Errorf("%s imports %s: rule %q (%s), want %q", c.from, c.imp, rule, why, c.want)
		}
		if (rule == "") != (why == "") {
			t.Errorf("%s imports %s: rule %q with why %q", c.from, c.imp, rule, why)
		}
	}

	_, why := judge(t, p, "internal/billing/app", "github.com/banned/x")
	if !strings.Contains(why, "gone for good") {
		t.Errorf("the reason of a forbid is part of the finding: %q", why)
	}
	_, why = judge(t, p, "internal/ledger/app", testModule+"/internal/billing/api")
	if !strings.Contains(why, "domains.ledger") {
		t.Errorf("an ARC-003 finding names the key to approve it under: %q", why)
	}
}

func TestJudgeUnknownLayerIsAProgrammingError(t *testing.T) {
	p := mustParse(t, "version: 1\nlayers:\n  a: {match: [a]}\n")
	defer func() {
		if recover() == nil {
			t.Error("Judge of a class the policy never produced must panic")
		}
	}()
	p.Judge(Class{Layer: "nope"}, Target{Path: "fmt", Std: true})
}

// Deny entries are import references like Allow's, and a finding names the one that refused the import.
func TestDenyNamesTheReferenceThatRefused(t *testing.T) {
	p := mustParse(t, `
version: 1
layers:
  a:
    match: [a]
    allow_imports: [stdlib, thirdparty, any.b]
    deny_imports: [stdlib:unsafe, "module:github.com/evil", self.b]
  b: {match: [b]}
  c:
    match: [c]
    allow_imports: [stdlib, thirdparty]
    deny_imports: [thirdparty]
`)
	for _, c := range []struct{ from, imp, wantWhy string }{
		{"a", "unsafe", "layer a denies stdlib:unsafe"},
		{"a", "github.com/evil/lib", "layer a denies module:github.com/evil"},
		{"a", testModule + "/b", "layer a denies self.b"}, // neither layer has a domain, so they share it
		{"a", "github.com/fine/lib", ""},
		{"a", "net/http", ""},
		{"c", "github.com/some/lib", "layer c denies thirdparty"},
		{"c", "net/http", ""},
	} {
		rule, why := judge(t, p, c.from, c.imp)
		if c.wantWhy == "" && rule != "" || c.wantWhy != "" && (rule != ruleForbiddenImport || why != c.wantWhy) {
			t.Errorf("%s imports %s: %q, %q, want %q", c.from, c.imp, rule, why, c.wantWhy)
		}
	}
}
