package arch

import (
	"slices"
	"strings"
	"testing"
)

// leanRef is the judging logic of Lean Go's internal/architecture_test.go at leanGoCommit, ported as written there
// (misplaced :245-264, forbidden :268-316, cmdForbidden :319-330, layerOf :335-345, layerForbidden :351-378,
// isServer :385-387, isUnder :390-392, domainOf :395-406) with the module and the domains table as fields. It is the
// reference the lean-go profile is held to by TestLeanGoProfileAgreesWithItsReference.
type leanRef struct {
	module  string
	domains map[string][]string
}

var (
	refCmdAllowed = map[string][]string{"cmd/admin": {"internal/auth/domain"}}
	refCmdRoots   = []string{"internal/server", "pkg", "internal/external"}
	refBanned     = []string{"github.com/labstack/echo", "github.com/gorilla/", "github.com/go-playground/validator", "github.com/go-chi/"}
	refSDKs       = []string{"github.com/aws/aws-sdk-go-v2"}
	refPresented  = []string{"net/http", "maragu.dev/gomponents", "internal/server/paths", "internal/ui", "pkg/htmx", "pkg/httperr", "pkg/middleware", "pkg/msg", "pkg/redirect", "pkg/session"}
)

const refPathsPkg = "internal/server/paths"

func refUnder(pkg, root string) bool { return pkg == root || strings.HasPrefix(pkg, root+"/") }
func refIsServer(pkg string) bool    { return refUnder(pkg, "internal/server") && pkg != refPathsPkg }

func (r leanRef) domainOf(pkg string) string {
	rest, ok := strings.CutPrefix(pkg, "internal/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	if _, ok := r.domains[name]; ok {
		return name
	}
	return ""
}

func (r leanRef) layerOf(pkg string) string {
	if r.domainOf(pkg) == "" {
		return ""
	}
	_, sub, _ := strings.Cut(strings.TrimPrefix(pkg, "internal/"), "/")
	if sub == "" {
		return "root"
	}
	return sub
}

func (r leanRef) misplaced(pkg string) string {
	rest, ok := strings.CutPrefix(pkg, "internal/")
	if !ok {
		return ""
	}
	top, sub, _ := strings.Cut(rest, "/")
	if _, ok := r.domains[top]; ok {
		switch sub {
		case "", "domain", "adapters":
			return ""
		}
		return "a domain is its business root plus the flat domain/ and adapters/ packages: no other sub-package"
	}
	switch top {
	case "server", "ui", "pkg", "external":
		return ""
	}
	return "a package under internal/ is internal/server, internal/ui, pkg, internal/external or a domain listed in architecture_test.go"
}

func (r leanRef) layerForbidden(pkg, dep string) string {
	layer := r.layerOf(pkg)
	if layer == "" || layer == "adapters" {
		return ""
	}
	local := strings.TrimPrefix(dep, r.module+"/")
	for _, presentation := range refPresented {
		if refUnder(local, presentation) {
			return "presentation"
		}
	}
	if r.layerOf(local) == "adapters" {
		return "adapters"
	}
	if layer != "domain" {
		return ""
	}
	switch {
	case refUnder(local, "encoding/json"):
		return "json"
	case refUnder(local, "internal/external"):
		return "external"
	case r.layerOf(local) == "root":
		return "root"
	}
	return ""
}

func (r leanRef) cmdForbidden(pkg, dep string) string {
	if slices.Contains(refCmdAllowed[pkg], dep) {
		return ""
	}
	for _, root := range refCmdRoots {
		if refUnder(dep, root) {
			return ""
		}
	}
	return "cmd"
}

// forbidden says "" when the test allows the import, else a word for the rule that refuses it.
func (r leanRef) forbidden(pkg, dep string) string {
	if why := r.layerForbidden(pkg, dep); why != "" {
		return why
	}
	for _, lib := range refBanned {
		if strings.HasPrefix(dep, lib) {
			return "banned"
		}
	}
	for _, sdk := range refSDKs {
		if strings.HasPrefix(dep, sdk) && !refUnder(pkg, "internal/external") {
			return "sdk"
		}
	}
	if !strings.HasPrefix(dep, r.module+"/") {
		return ""
	}
	dep = strings.TrimPrefix(dep, r.module+"/")

	switch {
	case strings.HasPrefix(pkg, "cmd/"):
		return r.cmdForbidden(pkg, dep)
	case refUnder(pkg, "pkg") || refUnder(pkg, "internal/external"):
		if r.domainOf(dep) != "" || refUnder(dep, "internal/server") || refUnder(dep, "internal/ui") {
			return "pkg"
		}
	case refUnder(pkg, "internal/ui"):
		if r.domainOf(dep) != "" || refIsServer(dep) {
			return "ui"
		}
	case pkg == refPathsPkg:
		return "paths"
	case refUnder(pkg, "internal/server"):
		return ""
	case r.domainOf(pkg) != "":
		if refIsServer(dep) {
			return "server"
		}
		if other := r.domainOf(dep); other != "" && other != r.domainOf(pkg) && !slices.Contains(r.domains[r.domainOf(pkg)], other) {
			return "edge"
		}
	default:
		if r.domainOf(dep) != "" {
			return "domains"
		}
	}
	return ""
}

// TestLeanGoProfileAgreesWithItsReference holds the lean-go profile to Lean Go's own functions, port above, on every
// pair of a universe of packages and imports: the same verdict, and the rule that matches the reason. Where it must
// differ, the profile is stricter on purpose and the difference is listed here, so that it cannot grow unseen.
func TestLeanGoProfileAgreesWithItsReference(t *testing.T) {
	ref := leanRef{module: leanGoModule, domains: map[string][]string{"auth": nil, "note": {"auth"}}}
	p := mustParse(t, leanGoPolicy(leanGoModule, "{auth: [], note: [auth]}"))

	pkgs := []string{
		"cmd/web", "cmd/admin", "cmd/web/sub", "cmd/worker",
		"internal/server", "internal/server/paths", "internal/server/paths/sub", "internal/server/servertest", "internal/server/x/y",
		"internal/ui", "internal/ui/cache", "internal/ui/x/y",
		"internal/external/db", "internal/external/aws/s3", "internal/external",
		"pkg/form", "pkg/htmx", "pkg/htmx/sub", "pkg/httperr", "pkg/middleware", "pkg/msg", "pkg/redirect", "pkg/session", "pkg/sessions", "pkg/x/y",
		"public", "public/static",
	}
	for _, d := range []string{"auth", "note"} {
		pkgs = append(pkgs, "internal/"+d, "internal/"+d+"/domain", "internal/"+d+"/adapters",
			"internal/"+d+"/services", "internal/"+d+"/domain/x", "internal/"+d+"/adapters/x")
	}
	// where the profile is stricter than the test, on purpose (see the header of lean-go.yaml)
	stricterPlacement := map[string]bool{
		"internal":       true, // the test never asks about it: it has no trailing-slash prefix
		"internal/pkg":   true, // misplaced accepts top == "pkg" (:259), most likely a slip for the top-level pkg
		"internal/pkg/x": true,
		"scripts/gen":    true, // a package outside cmd, internal, pkg and public: the default branch (:309-312) lets it import anything but a domain
	}
	pkgs = append(pkgs, "internal", "internal/other", "internal/other/x", "internal/pkg", "internal/pkg/x", "scripts/gen")

	// A package main cannot be imported, so no layer allows it and the profile says nothing about imports of cmd/*.
	deps := slices.DeleteFunc(slices.Clone(pkgs), func(p string) bool { return strings.HasPrefix(p, "cmd/") })
	deps = append(deps,
		"fmt", "strings", "net/http", "net/http/httptest", "encoding/json", "encoding/json/v2", "encoding/xml", "unsafe",
		"maragu.dev/gomponents", "maragu.dev/gomponents/html", "maragu.dev/gomponentsx", "github.com/jackc/pgx/v5",
		"github.com/labstack/echo/v4", "github.com/labstack/echo", "github.com/labstack/echo-contrib/session", "github.com/gorilla/mux", "github.com/gorillaz/x",
		"github.com/go-playground/validator/v10", "github.com/go-chi/chi/v5",
		"github.com/aws/aws-sdk-go-v2/aws", "github.com/aws/aws-sdk-go/aws")
	// where the profile matches whole path elements and the test a plain string prefix (:273, :278): the test bans
	// echo-contrib with echo, the profile does not. The imports are not stricter than the test but looser.
	stricterPrefix := map[string]bool{"github.com/labstack/echo-contrib/session": true}

	ruleOf := map[string]string{
		"banned": ruleUnapproved, "sdk": ruleSharedPackage, "edge": ruleCrossDomain,
		"presentation": ruleForbiddenImport, "adapters": ruleForbiddenImport, "json": ruleForbiddenImport, "external": ruleForbiddenImport,
		"root": ruleForbiddenImport, "cmd": ruleForbiddenImport, "pkg": ruleForbiddenImport, "ui": ruleForbiddenImport,
		"paths": ruleForbiddenImport, "server": ruleForbiddenImport, "domains": ruleForbiddenImport,
	}

	judged := 0
	for _, pkg := range pkgs {
		classified := len(p.Classify(pkg)) == 1
		if got, want := classified, ref.misplaced(pkg) == ""; got != want && !stricterPlacement[pkg] {
			t.Errorf("%s: classified %v, the test places it %v", pkg, got, want)
		}
		if stricterPlacement[pkg] && classified {
			t.Errorf("%s is listed as stricter than the test but the profile places it", pkg)
		}
		if !classified {
			continue
		}
		for _, dep := range deps {
			full := dep
			if slices.Contains(pkgs, dep) {
				if len(p.Classify(dep)) != 1 {
					continue // an edge to a package the policy cannot place is not judged: that package is reported itself
				}
				full = leanGoModule + "/" + dep
			}
			want := ref.forbidden(pkg, full)
			rule, why := judgeIn(t, p, leanGoModule, pkg, full)
			judged++
			switch {
			case stricterPrefix[full]:
				if (want == "") == (rule == "") {
					t.Errorf("%s imports %s: listed as a difference in prefix matching, but both say %q", pkg, dep, want)
				}
			case (want == "") != (rule == ""):
				t.Errorf("%s imports %s: the test says %q, the profile %q (%s)", pkg, dep, want, rule, why)
			case want != "" && rule != ruleOf[want]:
				t.Errorf("%s imports %s: the test refuses it as %q, the profile under %s (%s)", pkg, dep, want, rule, why)
			}
		}
	}
	if judged < 1000 {
		t.Errorf("only %d pairs judged: the universe shrank", judged)
	}
	t.Logf("%d (package, import) pairs judged the same by the test's functions and by the profile", judged)
}
