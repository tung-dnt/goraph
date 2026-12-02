package arch

import (
	"fmt"
	"slices"
	"testing"
)

const leanGoModule = "github.com/tung-dnt/lean-go"

// leanGoPolicy is the .goraph/architecture.yaml a Lean Go repository adds: its domains, cmd/admin's edge to the rules
// of auth (architecture_test.go: domains and cmdAllowed), and the sqlc Queries of internal/external/db, which the
// profile cannot name without the module path. domains is YAML. A layer replaces the profile's whole, so cmd and
// cmd_admin say again what the profile gives cmd: what they may do, and that what the server does is not theirs.
func leanGoPolicy(module, domains string) string {
	db := module + "/internal/external/db"
	return fmt.Sprintf(`version: 1
extends: lean-go
domains: %[2]s
layers:
  cmd:
    match: [cmd/**]
    except: [cmd/admin]
    allow_imports: [stdlib, thirdparty, any.server, any.paths, any.pkg, any.pkg_web, any.external]
    capabilities: {environment.read: allow}
    delegate_to: [server]
  cmd_admin:
    match: [cmd/admin]
    allow_imports: [stdlib, thirdparty, any.server, any.paths, any.pkg, any.pkg_web, any.external,
                    "module:%[1]s/internal/auth/domain"]
    capabilities: {environment.read: allow, database.write: allow}
    delegate_to: [server]
capability_bindings:
  - {package: %[3]s, symbol: "Queries.Create*", capabilities: [database.write]}
  - {package: %[3]s, symbol: "Queries.Update*", capabilities: [database.write]}
  - {package: %[3]s, symbol: "Queries.Delete*", capabilities: [database.write]}
  - {package: %[3]s, symbol: "Queries.Get*", capabilities: [database.read]}
  - {package: %[3]s, symbol: "Queries.List*", capabilities: [database.read]}
  - {package: %[3]s, symbol: "Queries.Count*", capabilities: [database.read]}
`, module, domains, db)
}

// TestLeanGoProfileJudgesLikeItsTest replays what Lean Go's architecture test asserts of its judging functions
// (TestArchitecture__DomainEdgesAreJudged, :153-220) and what its walk of the imports enforces (forbidden, :268-316),
// on the lean-go profile. Each row is a pair the test judges: want is "" where the test allows it.
func TestLeanGoProfileJudgesLikeItsTest(t *testing.T) {
	mod := func(p string) string { return leanGoModule + "/" + p }
	web := []string{"pkg/htmx", "pkg/httperr", "pkg/middleware", "pkg/msg", "pkg/redirect", "pkg/session"}
	type row struct {
		from, imp string
		want      string
	}
	var rows []row
	add := func(from, want string, imps ...string) {
		for _, imp := range imps {
			rows = append(rows, row{from, imp, want})
		}
	}
	modAll := func(paths ...string) []string {
		out := make([]string, len(paths))
		for i, p := range paths {
			out[i] = mod(p)
		}
		return out
	}

	// "what the adapters may import" (:154-164)
	add("internal/note/adapters", "", "net/http", "maragu.dev/gomponents/html", "encoding/json/v2")
	add("internal/note/adapters", "", modAll("internal/note", "internal/note/domain", "internal/external/db", "internal/server/paths", "internal/ui/layouts")...)
	add("internal/note/adapters", "", modAll(web...)...)
	// "what the business root may import" (:166-181)
	add("internal/note", "", "encoding/json/v2")
	add("internal/note", "", modAll("internal/note/domain", "internal/external/db", "pkg/pager", "pkg/workflow")...)
	add("internal/note", ruleForbiddenImport, "net/http", "maragu.dev/gomponents/html")
	add("internal/note", ruleForbiddenImport, modAll("internal/note/adapters", "internal/server/paths", "internal/ui/layouts")...)
	add("internal/note", ruleForbiddenImport, modAll(web...)...)
	// "what the domain rules may import" (:183-193)
	add("internal/note/domain", "", "strings")
	add("internal/note/domain", "", modAll("pkg/form", "internal/note/domain")...)
	add("internal/note/domain", ruleForbiddenImport, "net/http", "maragu.dev/gomponents", "encoding/json/v2")
	add("internal/note/domain", ruleForbiddenImport, modAll("internal/external/db", "internal/note", "internal/note/adapters", "pkg/session")...)
	// "what a command may import of a domain" (:214-219)
	add("cmd/admin", "", mod("internal/auth/domain"))
	add("cmd/admin", ruleForbiddenImport, modAll("internal/auth", "internal/auth/adapters")...)
	add("cmd/web", ruleForbiddenImport, mod("internal/auth/domain"))
	// forbidden(), which the walk applies to every import of every package (:268-316)
	add("cmd/web", "", modAll("internal/server", "internal/server/paths", "pkg/log", "pkg/session", "internal/external/db")...)
	add("cmd/web", ruleForbiddenImport, modAll("internal/ui", "public", "internal/note/domain", "internal/note")...)
	add("cmd/admin", "", modAll("pkg/config", "internal/external/db")...)
	add("pkg/form", "", modAll("pkg/log", "pkg/httperr", "internal/external/db", "public")...)
	add("pkg/form", ruleForbiddenImport, modAll("internal/note/domain", "internal/note", "internal/auth/adapters", "internal/server", "internal/server/paths", "internal/server/servertest", "internal/ui", "internal/ui/layouts")...)
	add("pkg/session", "", "net/http", "github.com/some/lib")
	add("internal/external/db", "", modAll("pkg/log", "public")...)
	add("internal/external/db", ruleForbiddenImport, modAll("internal/note/domain", "internal/server", "internal/server/paths", "internal/ui")...)
	add("internal/ui", "", modAll("internal/server/paths", "internal/external/db", "pkg/session", "pkg/log", "internal/ui/components", "public")...)
	add("internal/ui/layouts", ruleForbiddenImport, modAll("internal/server", "internal/server/servertest", "internal/note", "internal/note/domain", "internal/note/adapters")...)
	add("internal/server/paths", "", "net/http", "github.com/some/lib")
	add("internal/server/paths", ruleForbiddenImport, modAll("pkg/log", "internal/ui", "internal/server", "internal/note/domain")...)
	add("internal/server", "", modAll("internal/server/paths", "internal/note", "internal/note/domain", "internal/note/adapters", "internal/ui", "internal/ui/layouts", "internal/external/db", "pkg/session", "public")...)
	add("internal/server/servertest", "", modAll("internal/server", "internal/note/adapters", "pkg/testdb")...)
	add("internal/note/adapters", "", modAll("internal/server/paths")...)
	add("internal/note/adapters", ruleForbiddenImport, modAll("internal/server", "internal/server/servertest")...)
	add("internal/note/domain", ruleForbiddenImport, mod("internal/server/paths")) // a presentation import, which only the adapters make
	add("public", "", modAll("pkg/log", "internal/ui", "internal/server")...)
	add("public", ruleForbiddenImport, modAll("internal/note", "internal/note/domain", "internal/note/adapters")...)
	// the domains edges (:306-308): note lists none
	add("internal/note/adapters", ruleCrossDomain, mod("internal/auth/adapters"), mod("internal/auth"), mod("internal/auth/domain"))
	add("internal/note", ruleCrossDomain, mod("internal/auth"), mod("internal/auth/domain"))
	add("internal/note/domain", ruleCrossDomain, mod("internal/auth/domain"))
	add("internal/note", ruleForbiddenImport, mod("internal/auth/adapters")) // a layer rule, not an edge
	// bannedLibraries (:44-49) and sdkPrefixes (:52)
	for _, from := range []string{"internal/note", "internal/note/domain", "internal/note/adapters", "internal/server", "pkg/form", "cmd/web", "public"} {
		add(from, ruleUnapproved, "github.com/labstack/echo/v4", "github.com/gorilla/mux", "github.com/go-playground/validator/v10", "github.com/go-chi/chi/v5")
		add(from, ruleSharedPackage, "github.com/aws/aws-sdk-go-v2/aws")
	}
	add("internal/external/db", "", "github.com/aws/aws-sdk-go-v2/aws", "github.com/aws/aws-sdk-go-v2/service/s3")
	add("internal/external/db", ruleUnapproved, "github.com/labstack/echo/v4")

	noEdges := mustParse(t, leanGoPolicy(leanGoModule, "{auth: [], note: []}"))
	for _, r := range rows {
		if rule, why := judgeIn(t, noEdges, leanGoModule, r.from, r.imp); rule != r.want {
			t.Errorf("%s imports %s: rule %q (%s), want %q", r.from, r.imp, rule, why, r.want)
		}
	}

	// With the edge note -> auth listed, the layers alone judge the rest (:195-203).
	withEdge := mustParse(t, leanGoPolicy(leanGoModule, "{auth: [], note: [auth]}"))
	for _, r := range []row{
		{"internal/note/domain", mod("internal/auth/domain"), ""},                  // rules import rules of another domain
		{"internal/note/domain", mod("internal/auth"), ruleForbiddenImport},        // and nothing else of it
		{"internal/note", mod("internal/auth"), ""},                                // the root imports the root of another domain
		{"internal/note", mod("internal/auth/domain"), ""},                         // and its rules
		{"internal/note", mod("internal/auth/adapters"), ruleForbiddenImport},      // but not its adapters
		{"internal/note/adapters", mod("internal/auth/adapters"), ""},              // adapters import anything the edges allow
		{"internal/auth/adapters", mod("internal/note/adapters"), ruleCrossDomain}, // an edge is directed
		{"internal/auth/domain", mod("internal/note/domain"), ruleCrossDomain},
	} {
		if rule, why := judgeIn(t, withEdge, leanGoModule, r.from, r.imp); rule != r.want {
			t.Errorf("with note -> auth: %s imports %s: rule %q (%s), want %q", r.from, r.imp, rule, why, r.want)
		}
	}
}

// TestLeanGoProfilePlacesPackagesLikeItsTest replays misplaced (:245-264) and the domains check (:116-118).
func TestLeanGoProfilePlacesPackagesLikeItsTest(t *testing.T) {
	p := mustParse(t, leanGoPolicy(leanGoModule, "{auth: [], note: []}"))
	for _, rel := range []string{
		"internal/note", "internal/note/domain", "internal/note/adapters", "internal/server/paths", // :206-208
		"internal/server", "internal/server/servertest", "internal/ui", "internal/ui/icons", "internal/external/db",
		"internal/auth", "cmd/web", "cmd/admin", "pkg/form", "pkg/session", "pkg/workflow", "public",
	} {
		if got := classes(p, rel); len(got) != 1 {
			t.Errorf("%s is in %v, want one layer", rel, got)
		}
	}
	for _, rel := range []string{
		"internal/note/services", "internal/note/adapters/nested", "internal/note/domain/nested", "internal/other", // :209-211
		"internal/pkg/x", // the test accepts it (:259); the profile does not, see its header
		"scripts/gen",
	} {
		if got := classes(p, rel); len(got) != 0 {
			t.Errorf("%s is in %v, want no layer", rel, got)
		}
	}
	for rel, want := range map[string]string{
		"internal/server/paths":      "paths",
		"internal/server":            "server",
		"internal/server/servertest": "server",
		"pkg/session":                "pkg_web",
		"pkg/session/deeper":         "pkg_web",
		"pkg/form":                   "pkg",
		"pkg/sessions":               "pkg",
		"internal/note/domain":       "rules/note",
		"internal/note":              "root/note",
		"internal/note/adapters":     "adapters/note",
	} {
		if got := classes(p, rel); len(got) != 1 || got[0] != want {
			t.Errorf("%s is in %v, want %s", rel, got, want)
		}
	}
	for _, rel := range []string{"node_modules/x", "tmp/main", "dbs/x"} {
		if !p.Excluded(rel) {
			t.Errorf("%s is skipped by the test's walk (:420) and must be excluded", rel)
		}
	}
}

// Every domain is a package (:116-118): a domain with its rules and adapters but no business root fails.
func TestLeanGoProfileNeedsABusinessRootPerDomain(t *testing.T) {
	dir := writeModule(t, map[string]string{
		File:                          leanGoPolicy(testModule, "{note: []}"),
		"internal/note/domain/d.go":   "package domain\n",
		"internal/note/adapters/a.go": "package adapters\n",
	})
	if got, want := verdicts(check(t, dir, Options{})), []string{"fail ARC-016 domains.note"}; !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q", got, want)
	}
}
