package arch

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tung-dnt/goraph/internal/diag"
)

// leanGoCommit is origin/main of Lean Go when the lean-go profile was written.
const leanGoCommit = "fbee63d9dc9ed59437d86b445f7cb80adf0e432c"

// plant is one violation of a rule of Lean Go's internal/architecture_test.go, planted in a copy of Lean Go: a new
// file zz_plant.go in dir that imports imports. The architecture test and arch check must both fail, and arch check
// must say what want says. A plant with no want is a control: both must pass.
type plant struct {
	rule    string // the rule, with its line in architecture_test.go at leanGoCommit
	dir     string
	imports []string
	remove  []string // files to delete from the copy
	domains string   // the edges under domains, when the plant needs one listed in both places
	want    []string
}

func in(parts ...string) []string { return parts }

// planted lists a violation of every rule of architecture_test.go that is about Go packages, and the controls that
// keep each from passing for the wrong reason.
func planted() []plant {
	m := leanGoModule + "/"
	return []plant{
		// misplaced (:245-264) and every domain is a package (:116-118)
		{rule: "misplaced :256 a sub-package of a domain", dir: "internal/note/services", want: in("fail ARC-016 internal/note/services")},
		{rule: "misplaced :256 a sub-package of adapters", dir: "internal/note/adapters/nested", want: in("fail ARC-016 internal/note/adapters/nested")},
		{rule: "misplaced :256 a sub-package of domain", dir: "internal/note/domain/nested", want: in("fail ARC-016 internal/note/domain/nested")},
		{rule: "misplaced :263 an unlisted package under internal", dir: "internal/other", want: in("fail ARC-016 internal/other")},
		{rule: ":117 a domain is a package", remove: in("internal/note/note.go"), want: in("fail ARC-016 domains.note")},
		// layerForbidden: the business root and the rules import no presentation (:357-361)
		{rule: ":359 root imports net/http", dir: "internal/note", imports: in("net/http"), want: in("fail ARC-002 internal/note")},
		{rule: ":359 root imports gomponents", dir: "internal/note", imports: in("maragu.dev/gomponents/html"), want: in("fail ARC-002 internal/note")},
		{rule: ":359 root imports internal/server/paths", dir: "internal/note", imports: in(m + "internal/server/paths"), want: in("fail ARC-002 internal/note")},
		{rule: ":359 root imports internal/ui", dir: "internal/note", imports: in(m + "internal/ui/layouts"), want: in("fail ARC-002 internal/note")},
		{rule: ":359 root imports pkg/session", dir: "internal/note", imports: in(m + "pkg/session"), want: in("fail ARC-002 internal/note")},
		{rule: ":359 root imports pkg/httperr", dir: "internal/note", imports: in(m + "pkg/httperr"), want: in("fail ARC-002 internal/note")},
		{rule: ":359 rules import net/http", dir: "internal/note/domain", imports: in("net/http"), want: in("fail ARC-002 internal/note/domain")},
		{rule: ":359 rules import pkg/middleware", dir: "internal/note/domain", imports: in(m + "pkg/middleware"), want: in("fail ARC-002 internal/note/domain")},
		// layerForbidden: no adapters under the business root or the rules (:362-364)
		{rule: ":363 root imports adapters", dir: "internal/note", imports: in(m + "internal/note/adapters"), want: in("fail ARC-002 internal/note")},
		{rule: ":363 rules import the adapters of another domain", dir: "internal/note/domain", imports: in(m + "internal/auth/adapters"), want: in("fail ARC-002 internal/note/domain")},
		// layerForbidden: the rules are pure (:368-375)
		{rule: ":370 rules import encoding/json", dir: "internal/note/domain", imports: in("encoding/json/v2"), want: in("fail ARC-002 internal/note/domain")},
		{rule: ":372 rules import internal/external", dir: "internal/note/domain", imports: in(m + "internal/external/db"), want: in("fail ARC-002 internal/note/domain")},
		{rule: ":374 rules import the business root", dir: "internal/note/domain", imports: in(m + "internal/note"), want: in("fail ARC-002 internal/note/domain")},
		// the edges between domains (:306-308)
		{rule: ":307 adapters import the adapters of a domain with no edge", dir: "internal/note/adapters", imports: in(m + "internal/auth/adapters"), want: in("fail ARC-003 internal/note/adapters")},
		{rule: ":307 root imports the root of a domain with no edge", dir: "internal/note", imports: in(m + "internal/auth"), want: in("fail ARC-003 internal/note")},
		{rule: ":307 control: the edge auth -> note is listed in both places", dir: "internal/auth/adapters", imports: in(m + "internal/note/adapters"), domains: "{auth: [note], note: []}"},
		// a domain imports nothing of internal/server but its paths (:303-305)
		{rule: ":304 adapters import internal/server", dir: "internal/note/adapters", imports: in(m + "internal/server"), want: in("fail ARC-002 internal/note/adapters")},
		{rule: ":304 control: adapters import internal/server/paths", dir: "internal/note/adapters", imports: in(m + "internal/server/paths")},
		// internal/server/paths is a leaf (:298-299)
		{rule: ":299 paths imports pkg/log", dir: "internal/server/paths", imports: in(m + "pkg/log"), want: in("fail ARC-002 internal/server/paths")},
		{rule: ":299 control: paths imports the standard library", dir: "internal/server/paths", imports: in("net/http", "strings")},
		// pkg and internal/external import no domain, no internal/server, no internal/ui (:290-293)
		{rule: ":292 pkg imports a domain", dir: "pkg/form", imports: in(m + "internal/note/domain"), want: in("fail ARC-002 pkg/form")},
		{rule: ":292 pkg imports internal/server", dir: "pkg/log", imports: in(m + "internal/server"), want: in("fail ARC-002 pkg/log")},
		{rule: ":292 pkg imports internal/server/paths", dir: "pkg/pager", imports: in(m + "internal/server/paths"), want: in("fail ARC-002 pkg/pager")},
		{rule: ":292 pkg imports internal/ui", dir: "pkg/htmx", imports: in(m + "internal/ui"), want: in("fail ARC-002 pkg/htmx")},
		{rule: ":292 external imports a domain", dir: "internal/external/db", imports: in(m + "internal/auth"), want: in("fail ARC-002 internal/external/db")},
		{rule: ":292 external imports internal/ui", dir: "internal/external/db", imports: in(m + "internal/ui"), want: in("fail ARC-002 internal/external/db")},
		{rule: ":292 control: pkg imports internal/external", dir: "pkg/form", imports: in(m + "internal/external/db")},
		// internal/ui imports no domain and nothing of internal/server but its paths (:295-296)
		{rule: ":296 ui imports a domain", dir: "internal/ui/cache", imports: in(m + "internal/note/domain"), want: in("fail ARC-002 internal/ui/cache")},
		{rule: ":296 ui imports internal/server", dir: "internal/ui", imports: in(m + "internal/server"), want: in("fail ARC-002 internal/ui")},
		{rule: ":296 control: ui imports internal/server/paths", dir: "internal/ui/icons", imports: in(m + "internal/server/paths")},
		// only internal/server imports the domains (:310-311)
		{rule: ":311 a package outside the layers imports a domain", dir: "public", imports: in(m + "internal/note/domain"), want: in("fail ARC-002 public")},
		// cmd/* imports only internal/server, pkg and internal/external, plus cmdAllowed (:41, :319-330)
		{rule: ":329 cmd imports internal/ui", dir: "cmd/web", imports: in(m + "internal/ui"), want: in("fail ARC-002 cmd/web")},
		{rule: ":329 cmd imports public", dir: "cmd/admin", imports: in(m + "public"), want: in("fail ARC-002 cmd/admin")},
		{rule: ":329 cmd/web has no edge of its own to a domain", dir: "cmd/web", imports: in(m + "internal/auth/domain"), want: in("fail ARC-002 cmd/web")},
		{rule: ":329 cmd/admin reaches the rules of auth only", dir: "cmd/admin", imports: in(m + "internal/note/domain"), want: in("fail ARC-002 cmd/admin")},
		{rule: ":329 cmd/admin does not reach the business root of auth", dir: "cmd/admin", imports: in(m + "internal/auth"), want: in("fail ARC-002 cmd/admin")},
		{rule: ":329 cmd/admin does not reach the adapters of auth", dir: "cmd/admin", imports: in(m + "internal/auth/adapters"), want: in("fail ARC-002 cmd/admin")},
		{rule: ":329 control: cmd imports internal/server, pkg and internal/external", dir: "cmd/web", imports: in(m+"internal/server", m+"pkg/log", m+"internal/external/db")},
		// bannedLibraries (:44-49, :272-276)
		{rule: ":274 echo", dir: "internal/server", imports: in("github.com/labstack/echo/v4"), want: in("fail ARC-010 internal/server")},
		{rule: ":274 gorilla", dir: "pkg/session", imports: in("github.com/gorilla/mux"), want: in("fail ARC-010 pkg/session")},
		{rule: ":274 go-playground/validator", dir: "internal/note/adapters", imports: in("github.com/go-playground/validator/v10"), want: in("fail ARC-010 internal/note/adapters")},
		{rule: ":274 chi", dir: "cmd/web", imports: in("github.com/go-chi/chi/v5"), want: in("fail ARC-010 cmd/web")},
		// sdkPrefixes (:52, :277-281)
		{rule: ":279 an SDK outside internal/external", dir: "internal/note", imports: in("github.com/aws/aws-sdk-go-v2/aws"), want: in("fail ARC-018 internal/note")},
		{rule: ":279 an SDK in pkg", dir: "pkg/form", imports: in("github.com/aws/aws-sdk-go-v2/service/s3"), want: in("fail ARC-018 pkg/form")},
		{rule: ":279 control: an SDK under internal/external", dir: "internal/external/aws", imports: in("github.com/aws/aws-sdk-go-v2/aws")},
	}
}

// TestLeanGoAgreement is ADR 0013's check that arch check and Lean Go's own architecture test agree. It extracts
// Lean Go at leanGoCommit from the clone GORAPH_LEANGO names (never modified), adds the one file a Lean Go
// repository needs, and requires 0 findings; then, for every plant, that both tools fail and arch check names the
// rule. It is skipped without GORAPH_LEANGO. GORAPH_LEANGO_REPORT, if set, receives the table of results.
func TestLeanGoAgreement(t *testing.T) {
	repo := os.Getenv("GORAPH_LEANGO")
	if repo == "" {
		t.Skip("set GORAPH_LEANGO to a Lean Go clone to compare arch check with its architecture_test.go")
	}
	base := extractLeanGo(t, repo)

	run := func(t *testing.T, tree string) (string, bool, []string) {
		t.Helper()
		cmd := exec.Command("go", "test", "./internal", "-run", "Architecture", "-count=1")
		cmd.Dir = tree
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		rep := check(t, tree, Options{})
		if v := rep.Validators[0]; v.Status == diag.Error {
			t.Errorf("arch check did not run: %s", v.Message)
		}
		return string(out), err != nil, verdicts(rep)
	}

	t.Run("unchanged", func(t *testing.T) {
		tree := leanGoCopy(t, base, "{auth: [], note: []}")
		out, failed, got := run(t, tree)
		if failed || len(got) != 0 {
			t.Fatalf("Lean Go itself: architecture test failed %v, arch check findings %q\n%s", failed, got, out)
		}
	})

	sem := make(chan struct{}, 4)
	var mu sync.Mutex
	var table []string
	for _, p := range planted() {
		t.Run(p.rule, func(t *testing.T) {
			t.Parallel()
			sem <- struct{}{}
			defer func() { <-sem }()
			domains := p.domains
			if domains == "" {
				domains = "{auth: [], note: []}"
			}
			tree := leanGoCopy(t, base, domains)
			if p.domains != "" { // the architecture test keeps its edges in a table of its own
				edit(t, filepath.Join(tree, "internal/architecture_test.go"), `"auth": nil,`, `"auth": {"note"},`)
			}
			for _, f := range p.remove {
				if err := os.Remove(filepath.Join(tree, filepath.FromSlash(f))); err != nil {
					t.Fatal(err)
				}
			}
			if p.dir != "" {
				plantFile(t, tree, p)
			}

			out, failed, got := run(t, tree)
			if want := len(p.want) > 0; failed != want {
				t.Errorf("architecture test failed = %v, want %v\n%s", failed, want, out)
			}
			if !slices.Equal(got, p.want) {
				t.Errorf("arch check findings %q, want %q", got, p.want)
			}
			mu.Lock()
			table = append(table, fmt.Sprintf("| %s | %s | %s | %s |", p.rule, describe(p), leanVerdict(out, failed), archVerdict(got)))
			mu.Unlock()
		})
	}
	t.Cleanup(func() {
		slices.Sort(table)
		report := "| Lean Go rule (architecture_test.go) | planted | `go test ./internal -run Architecture` | `arch check` |\n|---|---|---|---|\n" + strings.Join(table, "\n") + "\n"
		t.Log("\n" + report)
		if file := os.Getenv("GORAPH_LEANGO_REPORT"); file != "" {
			if err := os.WriteFile(file, []byte(report), 0o600); err != nil {
				t.Error(err)
			}
		}
	})
}

func describe(p plant) string {
	switch {
	case len(p.remove) > 0:
		return "delete " + strings.Join(p.remove, ", ")
	case len(p.imports) == 0:
		return "a package at " + p.dir
	}
	return fmt.Sprintf("%s imports %s", p.dir, strings.Join(p.imports, ", "))
}

var (
	failLine    = regexp.MustCompile(`architecture_test\.go:\d+: (.+)`) // t.Errorf
	failMessage = regexp.MustCompile(`Messages:\s+(.+)`)                // a testify assertion
)

func leanVerdict(out string, failed bool) string {
	if !failed {
		return "pass"
	}
	for _, re := range []*regexp.Regexp{failLine, failMessage} {
		if m := re.FindStringSubmatch(out); m != nil {
			return "FAIL: " + strings.TrimSpace(m[1])
		}
	}
	return "FAIL"
}

func archVerdict(got []string) string {
	if len(got) == 0 {
		return "pass"
	}
	for i, g := range got {
		status, rest, _ := strings.Cut(g, " ")
		got[i] = strings.ToUpper(status) + " " + rest
	}
	return strings.Join(got, "; ")
}

// extractLeanGo is "git archive <commit> | tar -x" of the clone into a temporary directory.
func extractLeanGo(t *testing.T, repo string) string {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", "archive", "--format=tar", leanGoCommit)
	cmd.Dir = repo
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git archive %s in %s: %v: %s", leanGoCommit, repo, err, stderr.String())
	}
	dir := t.TempDir()
	tr := tar.NewReader(bytes.NewReader(out))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return dir
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		dst := filepath.Join(dir, filepath.FromSlash(h.Name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.CopyN(f, tr, h.Size); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// leanGoCopy copies the extracted tree and adds .goraph/architecture.yaml, the only file a Lean Go repository needs.
func leanGoCopy(t *testing.T, base, domains string) string {
	t.Helper()
	tree := filepath.Join(t.TempDir(), "lean-go")
	if err := os.CopyFS(tree, os.DirFS(base)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tree, ".goraph"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, filepath.FromSlash(File)), []byte(leanGoPolicy(leanGoModule, domains)), 0o600); err != nil {
		t.Fatal(err)
	}
	return tree
}

func edit(t *testing.T, file, old, replacement string) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s has no %q", file, old)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(string(data), old, replacement, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
}

// plantFile writes zz_plant.go into p.dir, in the package that directory already holds.
func plantFile(t *testing.T, tree string, p plant) {
	t.Helper()
	dir := filepath.Join(tree, filepath.FromSlash(p.dir))
	name := path.Base(p.dir)
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	files = slices.DeleteFunc(files, func(f string) bool { return strings.HasSuffix(f, "_test.go") })
	if len(files) > 0 {
		src, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`(?m)^package (\w+)`).FindSubmatch(src)
		if m == nil {
			t.Fatalf("%s has no package clause", files[0])
		}
		name = string(m[1])
	}
	var b strings.Builder
	b.WriteString("package " + name + "\n")
	if len(p.imports) > 0 {
		b.WriteString("\nimport (\n")
		for _, imp := range p.imports {
			b.WriteString("\t_ \"" + imp + "\"\n")
		}
		b.WriteString(")\n")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "zz_plant.go"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// effectPlant is a violation of the capabilities of the lean-go profile, planted in a copy of Lean Go as files with
// bodies, which the architecture test does not look at: the rules of internal/architecture_test.go are about imports.
type effectPlant struct {
	name   string
	files  map[string]string
	policy func(string) string // changes the repository's policy
	want   []string
}

// TestLeanGoCapabilities holds the capabilities of the lean-go profile to Lean Go at leanGoCommit: with the policy
// a Lean Go repository adds (leanGoPolicy) its code has no finding, the goroutine of the server (run.go) allowed,
// and a goroutine in a domain, a database write in a layer that denies it, and a wrapper that reaches a write
// through a layer that may write each fail with the rule that names them. The server's goroutine is allowed by the
// profile, not missed: a policy that denies the server layer to spawn fails it. It is skipped without GORAPH_LEANGO.
func TestLeanGoCapabilities(t *testing.T) {
	repo := os.Getenv("GORAPH_LEANGO")
	if repo == "" {
		t.Skip("set GORAPH_LEANGO to a Lean Go clone to check its capabilities")
	}
	base := extractLeanGo(t, repo)
	m := leanGoModule + "/"
	const domains = "{auth: [], note: []}"

	t.Run("unchanged", func(t *testing.T) {
		tree := leanGoCopy(t, base, domains)
		start := time.Now()
		rep := check(t, tree, Options{})
		t.Logf("arch check on Lean Go: %s, %s", time.Since(start).Round(time.Millisecond), rep.Validators[0].Message)
		if rep.Validators[0].Status == diag.Error {
			t.Fatalf("arch check did not run: %s", rep.Validators[0].Message)
		}
		if got := verdicts(rep); len(got) != 0 {
			t.Fatalf("Lean Go itself: %q", got)
		}
	})

	serverMaySpawnNot := func(policy string) string {
		return strings.Replace(policy, "capability_bindings:", `  server:
    match: [internal/server/**]
    except: [internal/server/paths]
    allow_imports: [stdlib, thirdparty, any.server, any.paths, any.ui, any.external, any.pkg, any.pkg_web, any.public,
                    any.root, any.rules, any.adapters]
    capabilities: {database.read: allow, database.write: allow, environment.read: allow, network.inbound: allow,
                   network.outbound: allow}
    delegate_to: [adapters, external, paths, pkg, pkg_web, public, root, rules, ui]
capability_bindings:`, 1)
	}
	for _, p := range []effectPlant{
		{
			name:  "a goroutine in a domain",
			files: map[string]string{"internal/note/zz_plant.go": "package note\n\nfunc plantGoroutine() { go func() {}() }\n"},
			want:  in("fail CON-002 internal/note.plantGoroutine"),
		},
		{
			name: "a database write, and a read, in the adapters, which reach the database through the business root",
			files: map[string]string{"internal/note/adapters/zz_plant.go": `package adapters

import (
	"context"

	"` + m + `internal/external/db"
)

func plantWrite(ctx context.Context, q *db.Queries) { _, _ = q.DeleteNote(ctx, 1) }

func plantRead(ctx context.Context, q *db.Queries) { _, _ = q.GetNote(ctx, 1) }
`},
			want: in("fail ARC-005 internal/note/adapters.plantWrite", "fail ARC-014 internal/note/adapters.plantRead"),
		},
		{
			name: "a wrapper: the ui calls a helper of internal/external that writes",
			files: map[string]string{
				"internal/external/db/zz_plant.go": "package db\n\nimport \"context\"\n\nfunc Purge(ctx context.Context, q *Queries) error { _, err := q.DeleteNote(ctx, 1); return err }\n",
				"internal/ui/zz_plant.go":          "package ui\n\nimport (\n\t\"context\"\n\n\t\"" + m + "internal/external/db\"\n)\n\nfunc plantWrapper(ctx context.Context, q *db.Queries) error { return db.Purge(ctx, q) }\n",
			},
			want: in("fail ARC-005 internal/ui.plantWrapper"),
		},
		{
			name:  "the environment, read by the business root",
			files: map[string]string{"internal/note/zz_plant.go": "package note\n\nimport \"os\"\n\nfunc plantEnv() string { return os.Getenv(\"X\") }\n"},
			want:  in("fail ARC-014 internal/note.plantEnv"),
		},
		{
			name:   "control: the server's goroutine, where the server layer may not spawn",
			policy: serverMaySpawnNot,
			want: in("fail CON-002 internal/server.Run", "fail CON-002 internal/server.serve", "fail CON-002 internal/server/servertest.Main",
				"fail CON-002 internal/server/servertest.Start", "fail CON-002 internal/server/servertest.start"),
		},
	} {
		t.Run(p.name, func(t *testing.T) {
			tree := leanGoCopy(t, base, domains)
			if p.policy != nil {
				file := filepath.Join(tree, filepath.FromSlash(File))
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(p.policy(string(data))), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for name, src := range p.files {
				file := filepath.Join(tree, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			rep := check(t, tree, Options{})
			if got := verdicts(rep); !slices.Equal(got, slices.Sorted(slices.Values(p.want))) {
				t.Errorf("findings %q, want %q", got, p.want)
			}
			if rep.ExitCode() != diag.ExitViolation {
				t.Errorf("exit %d, want %d", rep.ExitCode(), diag.ExitViolation)
			}
		})
	}
}
