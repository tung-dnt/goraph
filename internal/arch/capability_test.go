package arch

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/rules"
	"github.com/tung-dnt/goraph/internal/schematest"
)

// billingPolicy is the layout of most of these tests: queries read, commands write, delivery calls both and is not
// charged with what they do, shared is a library that may do both, and only the server spawns. store is what an SDK
// would be; its symbols are bound.
const billingPolicy = `version: 1
domains: {billing: []}
layers:
  queries:
    match: ["internal/{domain}/queries"]
    allow_imports: [stdlib, self.store, self.shared]
    capabilities: {database.read: allow, database.write: deny}
  commands:
    match: ["internal/{domain}/commands"]
    allow_imports: [stdlib, self.store, self.queries, self.shared]
    capabilities: {database.read: allow, database.write: allow}
    delegate_to: [queries]
  delivery:
    match: ["internal/{domain}/delivery"]
    allow_imports: [stdlib, self.commands, self.queries, self.store, self.shared]
    capabilities: {}
    delegate_to: [commands, queries]
  shared:
    match: ["internal/{domain}/shared"]
    allow_imports: [stdlib, self.store]
    capabilities: {database.read: allow, database.write: allow, concurrency.spawn: allow, database.raw_sql: allow}
  store:
    match: ["internal/{domain}/store"]
    allow_imports: [stdlib]
    capabilities: {database.read: allow, database.write: allow, database.raw_sql: allow}
  server:
    match: [internal/server]
    allow_imports: [stdlib, any.delivery]
    capabilities: {concurrency.spawn: allow}
    delegate_to: [delivery]
capability_bindings:
  - {package: example.com/fx/internal/billing/store, symbol: "Store.Save*", capabilities: [database.write]}
  - {package: example.com/fx/internal/billing/store, symbol: "Store.Load*", capabilities: [database.read]}
  - {package: example.com/fx/internal/billing/store, symbol: "Store.Exec", capabilities: [database.raw_sql]}
  - {package: example.com/fx/internal/billing/store, symbol: "Put", capabilities: [database.write]}
  - {package: example.com/fx/internal/billing/store, symbol: "Box.*", capabilities: [database.write]}
`

const billingStore = `package store

// Store is what an SDK would be.
type Store struct{ balances map[string]int }

// LoadBalance reads.
func (s *Store) LoadBalance(id string) int { return s.balances[id] }

// SaveBalance writes.
func (s *Store) SaveBalance(id string, v int) { s.balances[id] = v }

// Exec runs SQL as it is given.
func (s *Store) Exec(q string) { _ = q }

// Put writes a value of any type.
func Put[T any](s *Store, id string, v T) { _, _, _ = s, id, v }

// Box is a generic type with a bound method.
type Box[T any] struct{ v T }

// Keep writes.
func (b *Box[T]) Keep(v T) { b.v = v }

// Ledger is what a caller that does not know the Store posts to.
type Ledger interface{ Post(id string) }

// Post is the Ledger's, and writes.
func (s *Store) Post(id string) { s.SaveBalance(id, 1) }
`

// billing checks the module of files, which gets billingPolicy and billingStore unless the files say otherwise.
func billing(t *testing.T, files map[string]string) *diag.Report {
	t.Helper()
	for name, content := range map[string]string{File: billingPolicy, "internal/billing/store/store.go": billingStore} {
		if _, ok := files[name]; !ok {
			files[name] = content
		}
	}
	return check(t, writeModule(t, files), Options{})
}

// with copies files and sets the files of changes over them.
func with(files, changes map[string]string) map[string]string {
	out := maps.Clone(files)
	maps.Copy(out, changes)
	return out
}

func only(t *testing.T, rep *diag.Report) diag.Diagnostic {
	t.Helper()
	if len(rep.Diagnostics) != 1 {
		t.Fatalf("findings %q, want one", verdicts(rep))
	}
	return rep.Diagnostics[0]
}

func TestQueryCallingABoundWriteFailsARC005(t *testing.T) {
	t.Parallel()
	rep := billing(t, map[string]string{"internal/billing/queries/q.go": `package queries

import "example.com/fx/internal/billing/store"

func Balance(s *store.Store) int {
	v := s.LoadBalance("a")
	s.SaveBalance("a", v)
	return v
}
`})
	d := only(t, rep)
	if d.RuleID != "ARC-005" || d.Status != diag.Fail || d.Capability != "database.write" || d.Severity != diag.SevError {
		t.Errorf("finding %+v", d)
	}
	if want := []string{"internal/billing/queries.Balance", "internal/billing/store.Store.SaveBalance"}; !slices.Equal(d.Evidence.CallPath, want) {
		t.Errorf("call path %q, want %q", d.Evidence.CallPath, want)
	}
	if loc := *d.Location; loc.File != "internal/billing/queries/q.go" || loc.Line != 7 || loc.Symbol != "internal/billing/queries.Balance" {
		t.Errorf("location %+v, want the call on line 7 of the query: the read on line 6 is allowed", loc)
	}
	if d.Remediation == nil || rep.ExitCode() != diag.ExitViolation {
		t.Errorf("remediation %+v, exit %d", d.Remediation, rep.ExitCode())
	}
}

func TestAdapterCallingACommandThatWritesPassesThroughDelegateTo(t *testing.T) {
	t.Parallel()
	files := func() map[string]string {
		return map[string]string{
			"internal/billing/commands/c.go": `package commands

import "example.com/fx/internal/billing/store"

func Approve(s *store.Store) { s.SaveBalance("a", 1) }
`,
			"internal/billing/delivery/d.go": `package delivery

import (
	"example.com/fx/internal/billing/commands"
	"example.com/fx/internal/billing/store"
)

func Handle(s *store.Store) { commands.Approve(s) }
`,
		}
	}
	if got := verdicts(billing(t, files())); len(got) != 0 {
		t.Errorf("delivery delegates to commands: %q", got)
	}

	// Without the delegation the same call is the adapter's own write.
	policy := strings.Replace(billingPolicy, "delegate_to: [commands, queries]", "delegate_to: [queries]", 1)
	f := files()
	f[File] = policy
	rep := billing(t, f)
	d := only(t, rep)
	if want := []string{"internal/billing/delivery.Handle", "internal/billing/commands.Approve", "internal/billing/store.Store.SaveBalance"}; d.RuleID != "ARC-005" || !slices.Equal(d.Evidence.CallPath, want) {
		t.Errorf("without delegate_to: %s over %q, want ARC-005 over %q", d.RuleID, d.Evidence.CallPath, want)
	}
}

func TestWrapperInAnotherLayerDoesNotBypassTheRule(t *testing.T) {
	t.Parallel()
	rep := billing(t, map[string]string{
		"internal/billing/shared/s.go": `package shared

import "example.com/fx/internal/billing/store"

// Persist and Flush may write: shared allows it.
func Persist(s *store.Store) { Flush(s) }

func Flush(s *store.Store) { s.SaveBalance("a", 1) }
`,
		"internal/billing/queries/w.go": `package queries

import (
	"example.com/fx/internal/billing/shared"
	"example.com/fx/internal/billing/store"
)

func Hidden(s *store.Store) { shared.Persist(s) }
`,
	})
	// The finding is Hidden, with the two functions of shared on its path.
	var hidden []diag.Diagnostic
	for _, d := range rep.Diagnostics {
		if d.Location.Symbol == "internal/billing/queries.Hidden" {
			hidden = append(hidden, d)
		}
	}
	if len(hidden) != 1 {
		t.Fatalf("findings %q, want one on Hidden", verdicts(rep))
	}
	want := []string{"internal/billing/queries.Hidden", "internal/billing/shared.Persist", "internal/billing/shared.Flush", "internal/billing/store.Store.SaveBalance"}
	if d := hidden[0]; d.RuleID != "ARC-005" || d.Status != diag.Fail || !slices.Equal(d.Evidence.CallPath, want) {
		t.Errorf("finding %s %s over %q, want ARC-005 FAIL over %q", d.RuleID, d.Status, d.Evidence.CallPath, want)
	}
	for _, v := range verdicts(rep) {
		if strings.Contains(v, "/shared.") {
			t.Errorf("shared may write, and is judged on its own code: %q", v)
		}
	}
}

func TestGoStatementInABusinessLayerFailsAndTheServerMaySpawn(t *testing.T) {
	t.Parallel()
	rep := billing(t, map[string]string{
		"internal/billing/queries/q.go": `package queries

func Direct(done chan<- int) { go func() { done <- 1 }() }

func InAClosure(done chan<- int) {
	f := func() { go func() { done <- 2 }() }
	f()
}
`,
		"internal/billing/shared/s.go": `package shared

func Background(done chan<- int) { go func() { done <- 3 }() }
`,
		"internal/billing/commands/c.go": `package commands

import "example.com/fx/internal/billing/shared"

func Kick(done chan<- int) { shared.Background(done) }
`,
		"internal/server/server.go": `package server

func Start(done chan<- int) { go func() { done <- 4 }() }
`,
	})
	want := []string{
		"fail CON-002 internal/billing/commands.Kick", // a wrapper: the spawn is shared's, and shared is not delegated to
		"fail CON-002 internal/billing/queries.Direct",
		"fail CON-002 internal/billing/queries.InAClosure",
	}
	if got := verdicts(rep); !slices.Equal(got, want) {
		t.Fatalf("findings %q, want %q: the server layer may spawn, and so may shared", got, want)
	}
	for _, d := range rep.Diagnostics {
		if d.Capability != "concurrency.spawn" || d.Status != diag.Fail {
			t.Errorf("finding %+v", d)
		}
		if d.Location.Symbol == "internal/billing/queries.Direct" && !slices.Equal(d.Evidence.CallPath, []string{"internal/billing/queries.Direct", "go statement"}) {
			t.Errorf("call path %q", d.Evidence.CallPath)
		}
	}
}

func TestInterfaceCallWithAWritingImplementerIsUnknown(t *testing.T) {
	t.Parallel()
	query := map[string]string{"internal/billing/queries/q.go": `package queries

import "example.com/fx/internal/billing/store"

func Balance(l store.Ledger) { l.Post("a") }
`}
	rep := billing(t, with(query, nil))
	d := only(t, rep)
	want := []string{"internal/billing/queries.Balance", "internal/billing/store.Ledger.Post (interface)", "internal/billing/store.Store.Post", "internal/billing/store.Store.SaveBalance"}
	if d.RuleID != "ARC-005" || d.Status != diag.Unknown || !slices.Equal(d.Evidence.CallPath, want) {
		t.Errorf("finding %s %s over %q, want ARC-005 UNKNOWN over %q", d.RuleID, d.Status, d.Evidence.CallPath, want)
	}
	if rep.ExitCode() != diag.ExitViolation {
		t.Errorf("exit %d: UNKNOWN blocks", rep.ExitCode())
	}

	// The same call, where the implementer's layer is delegated to, or where no type of the module implements the
	// interface, or where the implementer does not write, is not a finding.
	policy := strings.Replace(billingPolicy, "capabilities: {database.read: allow, database.write: deny}\n", "capabilities: {database.read: allow, database.write: deny}\n    delegate_to: [store]\n", 1)
	if got := verdicts(billing(t, with(query, map[string]string{File: policy}))); len(got) != 0 {
		t.Errorf("queries delegates to store: %q", got)
	}
	quiet := strings.Replace(billingStore, "func (s *Store) Post(id string) { s.SaveBalance(id, 1) }", "func (s *Store) Post(id string) { _ = s.LoadBalance(id) }", 1)
	if got := verdicts(billing(t, with(query, map[string]string{"internal/billing/store/store.go": quiet}))); len(got) != 0 {
		t.Errorf("the implementer only reads: %q", got)
	}
	none := strings.Replace(billingStore, "func (s *Store) Post(id string) { s.SaveBalance(id, 1) }", "", 1)
	if got := verdicts(billing(t, with(query, map[string]string{"internal/billing/store/store.go": none}))); len(got) != 0 {
		t.Errorf("nothing implements the interface: %q", got)
	}
}

func TestFunctionValueCallIsUnknownForWhatAFunctionUsedAsAValueDoes(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"internal/billing/shared/s.go": `package shared

import "example.com/fx/internal/billing/store"

func Persist(s *store.Store) { s.SaveBalance("a", 1) }

func Quiet(s *store.Store) {}
`,
		"internal/billing/commands/c.go": `package commands

import (
	"example.com/fx/internal/billing/shared"
	"example.com/fx/internal/billing/store"
)

func Pick() func(*store.Store) { return shared.Persist }
`,
		"internal/billing/queries/q.go": `package queries

import "example.com/fx/internal/billing/store"

func Apply(f func(*store.Store), s *store.Store) { f(s) }

func ApplyString(f func(string) string) string { return f("a") }
`,
	}
	rep := billing(t, files)
	// commands.Pick has no finding: referring to Persist is the effect of Persist, which commands may have.
	want := []string{"unknown ARC-005 internal/billing/queries.Apply"}
	if got := verdicts(rep); !slices.Equal(got, want) {
		t.Fatalf("findings %q, want %q: Apply calls a function value that Persist, which writes, may be; ApplyString has no candidate", got, want)
	}
}

func TestGenericInstantiationOfABoundFunctionIsCaught(t *testing.T) {
	t.Parallel()
	rep := billing(t, map[string]string{"internal/billing/queries/q.go": `package queries

import "example.com/fx/internal/billing/store"

func Explicit(s *store.Store) { store.Put[int](s, "a", 1) }

func Inferred(s *store.Store) { store.Put(s, "a", "x") }

func Method(b *store.Box[string]) { b.Keep("x") }
`})
	want := []string{"fail ARC-005 internal/billing/queries.Explicit", "fail ARC-005 internal/billing/queries.Inferred", "fail ARC-005 internal/billing/queries.Method"}
	if got := verdicts(rep); !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q", got, want)
	}
	for _, d := range rep.Diagnostics {
		if d.Location.Symbol == "internal/billing/queries.Method" && d.Evidence.CallPath[1] != "internal/billing/store.Box.Keep" {
			t.Errorf("an instance of a generic method is reported as its origin: %q", d.Evidence.CallPath)
		}
	}
}

// What a generic function or a method of a generic type does reaches the callers of every instance of it.
func TestEffectsPassThroughGenericFunctionsOfTheModule(t *testing.T) {
	t.Parallel()
	rep := billing(t, map[string]string{
		"internal/billing/shared/s.go": `package shared

import "example.com/fx/internal/billing/store"

// Persist writes whatever it is given.
func Persist[T any](s *store.Store, v T) { s.SaveBalance("a", 1) }

// Bag is a generic type with a method that writes.
type Bag[T any] struct{ items []T }

// Flush writes.
func (b *Bag[T]) Flush(s *store.Store) { s.SaveBalance("b", len(b.items)) }
`,
		"internal/billing/queries/q.go": `package queries

import (
	"example.com/fx/internal/billing/shared"
	"example.com/fx/internal/billing/store"
)

func Function(s *store.Store) { shared.Persist[int](s, 1) }

func Method(s *store.Store, b *shared.Bag[string]) { b.Flush(s) }
`,
	})
	want := []string{"fail ARC-005 internal/billing/queries.Function", "fail ARC-005 internal/billing/queries.Method"}
	if got := verdicts(rep); !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q", got, want)
	}
}

func TestMethodValueAndMethodExpressionAreCaught(t *testing.T) {
	t.Parallel()
	rep := billing(t, map[string]string{"internal/billing/queries/q.go": `package queries

import "example.com/fx/internal/billing/store"

// A method value and a method expression are calls that have not happened yet.
func Value(s *store.Store) func(string, int) { return s.SaveBalance }

func Expression() func(*store.Store, string, int) { return (*store.Store).SaveBalance }

func Read(s *store.Store) func(string) int { return s.LoadBalance }
`})
	want := []string{"fail ARC-005 internal/billing/queries.Expression", "fail ARC-005 internal/billing/queries.Value"}
	if got := verdicts(rep); !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q: only the value and the expression of the write", got, want)
	}
}

func TestStdlibBindingsAreCaughtUnderARC014(t *testing.T) {
	t.Parallel()
	dir := writeModule(t, map[string]string{
		// time.AfterFunc is bound to concurrency.spawn by the standard library's bindings, and a spawn is judged by CON-002.
		File: "version: 1\nextends: domain-cqrs\ndomains: {hrm: []}\n",
		"internal/hrm/workflows/w.go": `package workflows

import (
	"net/http"
	"os"
	"os/exec"
	"time"
)

func Write() error { return os.WriteFile("x", nil, 0o600) }

func Remove() error { return os.Remove("x") }

func Env() string { return os.Getenv("X") }

func Run() error { return exec.Command("true").Run() }

func Get() error { _, err := http.Get("http://localhost"); return err }

func Do(c *http.Client, r *http.Request) error { _, err := c.Do(r); return err }

func Later() { time.AfterFunc(time.Second, func() {}) }

func Read() ([]byte, error) { return os.ReadFile("x") }
`,
	})
	rep := check(t, dir, Options{})
	want := map[string]string{
		"internal/hrm/workflows.Write":  "ARC-014 filesystem.write",
		"internal/hrm/workflows.Remove": "ARC-014 filesystem.write",
		"internal/hrm/workflows.Env":    "ARC-014 environment.read",
		"internal/hrm/workflows.Run":    "ARC-014 process.execute",
		"internal/hrm/workflows.Get":    "ARC-014 network.outbound",
		"internal/hrm/workflows.Do":     "ARC-014 network.outbound",
		"internal/hrm/workflows.Later":  "CON-002 concurrency.spawn",
	}
	got := map[string]string{}
	for _, d := range rep.Diagnostics {
		got[d.Location.Symbol] = d.RuleID + " " + d.Capability
		if d.Status != diag.Fail {
			t.Errorf("%s is %s", d.Location.Symbol, d.Status)
		}
	}
	if len(got) != len(want) {
		t.Errorf("findings %v, want %v: reading a file is not bound", got, want)
	}
	for sym, w := range want {
		if got[sym] != w {
			t.Errorf("%s: %q, want %q", sym, got[sym], w)
		}
	}

	// A policy that extends no profile has no standard library bindings, only a go statement is an effect there.
	plain := writeModule(t, map[string]string{
		File:              "version: 1\nlayers:\n  w: {match: [internal/w], allow_imports: [stdlib]}\n",
		"internal/w/w.go": "package w\n\nimport \"os\"\n\nfunc Write() error { return os.WriteFile(\"x\", nil, 0o600) }\n\nfunc Go() { go Write() }\n",
	})
	if got, want := verdicts(check(t, plain, Options{})), []string{"fail CON-002 internal/w.Go"}; !slices.Equal(got, want) {
		t.Errorf("without a profile: %q, want %q", got, want)
	}
}

func TestCyclesDoNotHideWhatAMemberDoes(t *testing.T) {
	t.Parallel()
	rep := billing(t, map[string]string{
		"internal/billing/shared/s.go": `package shared

import "example.com/fx/internal/billing/store"

// A and B call each other, and only A writes: B writes through A, however the walk of the graph starts.
func A(s *store.Store, n int) {
	if n > 0 {
		B(s, n-1)
	}
	s.SaveBalance("a", n)
}

func B(s *store.Store, n int) { A(s, n) }
`,
		"internal/billing/queries/q.go": `package queries

import (
	"example.com/fx/internal/billing/shared"
	"example.com/fx/internal/billing/store"
)

func Reads(s *store.Store) { shared.B(s, 1) }
`,
	})
	d := only(t, rep)
	want := []string{"internal/billing/queries.Reads", "internal/billing/shared.B", "internal/billing/shared.A", "internal/billing/store.Store.SaveBalance"}
	if !slices.Equal(d.Evidence.CallPath, want) {
		t.Errorf("call path %q, want %q", d.Evidence.CallPath, want)
	}
}

func TestPackagesNoLayerClaimsDoNotHideEffects(t *testing.T) {
	t.Parallel()
	policy := billingPolicy + "exclude: [internal/legacy]\n"
	rep := billing(t, map[string]string{
		File: policy,
		"internal/legacy/l.go": `package legacy

import "example.com/fx/internal/billing/store"

func Save(s *store.Store) { s.SaveBalance("a", 1) }
`,
		"internal/billing/queries/q.go": `package queries

import "example.com/fx/internal/legacy"

func Balance() { legacy.Save(nil) }
`,
	})
	if got, want := verdicts(rep), []string{"fail ARC-005 internal/billing/queries.Balance"}; !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q: leaving a package out of the policy is not a way around the layers of its callers", got, want)
	}
}

func TestEffectOfAPackageVariableInitializerIsThePackages(t *testing.T) {
	t.Parallel()
	rep := billing(t, map[string]string{"internal/billing/queries/q.go": `package queries

import "example.com/fx/internal/billing/store"

var seeded = seed()

func seed() int {
	(&store.Store{}).SaveBalance("a", 1)
	return 1
}
`})
	want := []string{"fail ARC-005 internal/billing/queries.init", "fail ARC-005 internal/billing/queries.seed"}
	if got := verdicts(rep); !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q", got, want)
	}
}

func TestEachDeniedCapabilityIsJudgedByTheRuleThatNamesIt(t *testing.T) {
	t.Parallel()
	rep := billing(t, map[string]string{"internal/billing/queries/q.go": `package queries

import "example.com/fx/internal/billing/store"

func Write(s *store.Store) { s.SaveBalance("a", 1) }

func Raw(s *store.Store) { s.Exec("drop table") }

func Spawn() { go func() {}() }
`})
	want := []string{"fail ARC-005 internal/billing/queries.Write", "fail ARC-014 internal/billing/queries.Raw", "fail CON-002 internal/billing/queries.Spawn"}
	if got := verdicts(rep); !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q: database.raw_sql has no rule of its own", got, want)
	}

	reg, err := rules.Load()
	if err != nil {
		t.Fatal(err)
	}
	table := capabilityRules(reg)
	if table["database.write"] != "ARC-005" || table[ConcurrencySpawn] != "CON-002" || table["concurrency.lock"] != "" {
		t.Errorf("capability rules %v: CON-006 is a linter's and judges no effect", table)
	}
	seen := map[string]string{}
	for _, r := range reg.Rules {
		if r.Capability == "" || r.Detector.Engine == "golangci-lint" {
			continue
		}
		if _, err := ParseCapability(r.Capability); err != nil {
			t.Errorf("%s: %v", r.ID, err)
		}
		if other, dup := seen[r.Capability]; dup {
			t.Errorf("%s and %s both name %s: one rule judges a capability", other, r.ID, r.Capability)
		}
		seen[r.Capability] = r.ID
	}
}

func TestFindingsKeepTheirFingerprintAndSayTheSameEveryRun(t *testing.T) {
	t.Parallel()
	src := func(pad int) map[string]string {
		return map[string]string{"internal/billing/queries/q.go": `package queries

import "example.com/fx/internal/billing/store"

` + strings.Repeat("// padding\n", pad) + `func Save(s *store.Store) {
	// Two routes of the same length: the earlier call is the one that is reported.
	first(s)
	second(s)
}

func first(s *store.Store) { s.SaveBalance("a", 1) }

func second(s *store.Store) { s.SaveBalance("b", 2) }
`}
	}
	a := billing(t, src(0))
	b := billing(t, src(7))
	if len(a.Diagnostics) != 3 || len(b.Diagnostics) != 3 {
		t.Fatalf("findings %q and %q, want Save, first and second", verdicts(a), verdicts(b))
	}
	for i := range a.Diagnostics {
		if a.Diagnostics[i].Fingerprint != b.Diagnostics[i].Fingerprint || b.Diagnostics[i].Location.Line != a.Diagnostics[i].Location.Line+7 {
			t.Errorf("moved down 7 lines: %+v became %+v", a.Diagnostics[i], b.Diagnostics[i])
		}
	}
	var save diag.Diagnostic
	for _, d := range a.Diagnostics {
		if d.Location.Symbol == "internal/billing/queries.Save" {
			save = d
		}
	}
	if want := []string{"internal/billing/queries.Save", "internal/billing/queries.first", "internal/billing/store.Store.SaveBalance"}; !slices.Equal(save.Evidence.CallPath, want) {
		t.Errorf("call path %q, want %q", save.Evidence.CallPath, want)
	}
	first, err := json.Marshal(a.Diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		again, err := json.Marshal(billing(t, src(0)).Diagnostics)
		if err != nil {
			t.Fatal(err)
		}
		if string(again) != string(first) {
			t.Fatal("two runs on the same module say different things")
		}
	}
}

func TestMatchingBindingsByIdentity(t *testing.T) {
	t.Parallel()
	const src = `package p

type T struct{}

func (T) Create1()   {}
func (*T) Create2()  {}
func (T) Get()       {}
func (T) hidden()    {}
func Create3()       {}
func Get()           {}
func hiddenFunc()    {}
func Gen[V any](v V) {}

type G[V any] struct{}

func (G[V]) Create4() {}

type I interface{ Create5() }
type J interface{ Get() }
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := (&types.Config{}).Check("example.com/p", fset, []*ast.File{f}, nil)
	if err != nil {
		t.Fatal(err)
	}
	funcs := map[string]*types.Func{}
	for _, name := range pkg.Scope().Names() {
		switch obj := pkg.Scope().Lookup(name).(type) {
		case *types.Func:
			funcs[name] = obj
		case *types.TypeName:
			named := obj.Type().(*types.Named)
			for m := range named.Methods() {
				funcs[name+"."+m.Name()] = m
			}
			if iface, ok := named.Underlying().(*types.Interface); ok {
				for m := range iface.Methods() {
					funcs[name+"."+m.Name()] = m
				}
			}
		}
	}
	matched := func(symbol string) []string {
		sym, err := parseSymbol(symbol)
		if err != nil {
			t.Fatalf("%q: %v", symbol, err)
		}
		var out []string
		for name, fn := range funcs {
			if (Binding{Package: "example.com/p", sym: sym}).matches(fn) {
				out = append(out, name)
			}
		}
		slices.Sort(out)
		return out
	}
	for symbol, want := range map[string][]string{
		"Create3":   {"Create3"},
		"Create*":   {"Create3"}, // a function, not a method
		"T.Create1": {"T.Create1"},
		"T.Create2": {"T.Create2"}, // a pointer receiver is the type's
		"T.Create*": {"T.Create1", "T.Create2"},
		"T.*":       {"T.Create1", "T.Create2", "T.Get", "T.hidden"},
		"Get":       {"Get"},
		"J.Get":     {"J.Get"}, // an interface method is a method of the interface
		"Gen":       {"Gen"},   // the generic function, not an instance
		"G.Create4": {"G.Create4"},
		"I.*":       {"I.Create5"},
		"":          {"Create3", "Gen", "Get", "G.Create4", "I.Create5", "J.Get", "T.Create1", "T.Create2", "T.Get"}, // every exported symbol
		"Nope.*":    nil,
		"T.Missing": nil,
	} {
		if got := matched(symbol); !slices.Equal(got, slices.Sorted(slices.Values(want))) {
			t.Errorf("symbol %q matches %q, want %q", symbol, got, want)
		}
	}
	other := Binding{Package: "example.com/other", sym: symbol{all: true}}
	if other.matches(funcs["Get"]) {
		t.Error("a binding names a package whole: the path is not a prefix")
	}
	for _, bad := range []string{"*", "Type.", ".M", "A.B.C", "Create**", "A*.B", "1x", "T.Create-"} {
		if _, err := parseSymbol(bad); err == nil {
			t.Errorf("parseSymbol(%q) accepted it", bad)
		}
	}
}

// Every binding of the standard library names a function that exists, so that a typo cannot go unseen.
func TestStdlibBindingsNameRealFunctions(t *testing.T) {
	std, err := stdlib()
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, b := range std {
		if !slices.Contains(paths, b.Package) {
			paths = append(paths, b.Package)
		}
	}
	pkgs, err := packages.Load(&packages.Config{Mode: packages.NeedName | packages.NeedTypes}, paths...)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]*types.Package{}
	for _, p := range pkgs {
		byPath[p.PkgPath] = p.Types
	}
	for i, doc := range std {
		b, err := doc.build("stdlib", func(key, format string, args ...any) error { return configErr(key+": "+format, args...) })
		if err != nil {
			t.Errorf("binding %d: %v", i, err)
			continue
		}
		pkg := byPath[b.Package]
		if pkg == nil {
			t.Errorf("%s: no such package", b.Package)
			continue
		}
		found := false
		for _, name := range pkg.Scope().Names() {
			switch obj := pkg.Scope().Lookup(name).(type) {
			case *types.Func:
				found = found || b.matches(obj)
			case *types.TypeName:
				if named, ok := obj.Type().(*types.Named); ok {
					for m := range named.Methods() {
						found = found || b.matches(m)
					}
				}
			}
		}
		if !found {
			t.Errorf("binding %s %q matches no function", b.Package, b.Symbol)
		}
	}
}

func TestCapabilityListMatchesTheSchema(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(schematest.Root(t), "schemas/architecture.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Defs struct {
			Capability struct{ Enum []string }
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	var have []string
	for _, c := range capabilities {
		have = append(have, string(c))
	}
	if !slices.Equal(have, schema.Defs.Capability.Enum) {
		t.Errorf("capabilities %q, the schema says %q", have, schema.Defs.Capability.Enum)
	}
}

// What every profile says of its layers is part of the profile: nothing is left to the default, and only the
// process owner spawns (and, in lean-go, the shared library, whose timeout middleware uses time.AfterFunc).
func TestProfileLayersSayWhatTheyMayDo(t *testing.T) {
	t.Parallel()
	for _, name := range ProfileNames() {
		doc, err := profile(name)
		if err != nil {
			t.Fatal(err)
		}
		p, err := doc.build(name)
		if err != nil {
			t.Fatal(err)
		}
		for layer, ld := range doc.Layers {
			if ld.Capabilities == nil || ld.DelegateTo == nil {
				t.Errorf("%s: layer %s does not say its capabilities and delegate_to", name, layer)
			}
		}
		var spawners []string
		for _, l := range p.Layers {
			if l.Capabilities[ConcurrencySpawn] {
				spawners = append(spawners, l.Name)
			}
		}
		want := []string{"server"}
		if name == "lean-go" {
			want = []string{"pkg", "pkg_web", "server"} // pkg/middleware/timeout.go arms a time.AfterFunc
		}
		if !slices.Equal(spawners, want) {
			t.Errorf("%s: layers that may spawn %q, want %q", name, spawners, want)
		}
		if !slices.ContainsFunc(p.Bindings, func(b Binding) bool { return b.Package == "os" && b.Symbol == "WriteFile" }) {
			t.Errorf("%s: the bindings do not include the standard library's", name)
		}
	}

	for _, name := range []string{"goraph-native", "domain-cqrs"} {
		doc, _ := profile(name)
		p, err := doc.build(name)
		if err != nil {
			t.Fatal(err)
		}
		layer := func(n string) Layer { l, _ := p.layer(n); return l }
		if q := layer("queries"); q.Capabilities["database.write"] || q.Capabilities[ConcurrencySpawn] || !q.Capabilities["database.read"] {
			t.Errorf("%s: queries may %v", name, q.Capabilities)
		}
		if c := layer("commands"); c.Capabilities[ConcurrencySpawn] || !c.Capabilities["database.write"] {
			t.Errorf("%s: commands may %v", name, c.Capabilities)
		}
		for layerName, to := range map[string][]string{"adapters": {"commands", "queries", "workflows"}, "workflows": {"commands", "queries", "external"}} {
			for _, want := range to {
				if !slices.Contains(layer(layerName).DelegateTo, want) {
					t.Errorf("%s: %s does not delegate to %s", name, layerName, want)
				}
			}
		}
	}
}

func TestCapabilityConfigurationErrors(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, yaml, want string }{
		{"unknown capability", "version: 1\nlayers: {a: {match: [x], capabilities: {database.reed: allow}}}\n", `layers.a.capabilities: "database.reed" is not a capability: they are database.read,`},
		{"neither allow nor deny", "version: 1\nlayers: {a: {match: [x], capabilities: {database.read: maybe}}}\n", `layers.a.capabilities.database.read: "maybe" is not allow or deny`},
		{"delegate to nowhere", "version: 1\nlayers: {a: {match: [x], delegate_to: [b]}}\n", `layers.a.delegate_to[0]: unknown layer "b"`},
		{"binding without capabilities", "version: 1\nlayers: {a: {match: [x]}}\ncapability_bindings: [{package: p}]\n", "capability_bindings[0].capabilities: name at least one capability"},
		{"binding with an unknown capability", "version: 1\nlayers: {a: {match: [x]}}\ncapability_bindings: [{package: p, capabilities: [database.read, db.write]}]\n", `capability_bindings[0].capabilities[1]: "db.write" is not a capability`},
		{"binding with a bad path", "version: 1\nlayers: {a: {match: [x]}}\ncapability_bindings: [{package: /p, capabilities: [database.read]}]\n", `capability_bindings[0].package: "/p" is not an import path`},
		{"binding with a bad symbol", "version: 1\nlayers: {a: {match: [x]}}\ncapability_bindings: [{package: p, symbol: \"Queries.Create**\", capabilities: [database.read]}]\n", `capability_bindings[0].symbol: "Queries.Create**" is not Func, Type.Method`},
		{"binding without a package", "version: 1\nlayers: {a: {match: [x]}}\ncapability_bindings: [{capabilities: [database.read]}]\n", "capability_bindings[0].package"},
	} {
		_, err := parse("test.yaml", []byte(c.yaml))
		var ce *ConfigError
		if !errors.As(err, &ce) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want a ConfigError containing %q", c.name, err, c.want)
		}
		if err := schemaErr(t, c.yaml); err == nil && c.name != "delegate to nowhere" { // only the decoder knows the layers
			t.Errorf("%s: the decoder rejects it and the schema accepts it", c.name)
		}
	}

	// A policy with the standard library's bindings, the profile's and the repository's: they add up, in that order.
	p := mustParse(t, "version: 1\nextends: domain-cqrs\ndomains: {hrm: []}\ncapability_bindings: [{package: example.com/db, symbol: Exec, capabilities: [database.raw_sql]}]\n")
	std, err := stdlib()
	if err != nil {
		t.Fatal(err)
	}
	if n := len(p.Bindings); n != len(std)+1 || p.Bindings[0].Package != std[0].Package || p.Bindings[n-1].Package != "example.com/db" {
		t.Errorf("%d bindings, want the %d of the standard library and the repository's, in that order", len(p.Bindings), len(std))
	}
	// A layer without capabilities may do nothing, and does not need to say so.
	if l, _ := mustParse(t, "version: 1\nlayers: {a: {match: [x]}}\n").layer("a"); l.Capabilities == nil || len(l.Capabilities) != 0 {
		t.Errorf("capabilities %v", l.Capabilities)
	}
}

// A package that capability_bindings binds and that does not resolve is a package whose calls cannot be seen: the layers
// that deny what it binds cannot be told to pass.
func TestBoundPackageThatDoesNotResolveIsUnknown(t *testing.T) {
	t.Parallel()
	const policy = `version: 1
layers:
  a: {match: [internal/a], allow_imports: [stdlib, thirdparty], capabilities: {%s}}
capability_bindings:
  - {package: github.com/nonexistent/sdk, symbol: Exec, capabilities: [database.write, database.raw_sql]}
`
	files := func(caps string) map[string]string {
		return map[string]string{
			File:              strings.Replace(policy, "%s", caps, 1),
			"internal/a/a.go": "package a\n\nimport \"github.com/nonexistent/sdk\"\n\nfunc Run() { sdk.Exec() }\n",
			"internal/a/b.go": "package a\n\nimport _ \"github.com/nonexistent/other\"\n", // nothing binds it
		}
	}
	rep := check(t, writeModule(t, files("database.read: allow")), Options{})
	want := []string{"unknown ARC-005 internal/a", "unknown ARC-014 internal/a"}
	if got := verdicts(rep); !slices.Equal(got, want) {
		t.Fatalf("findings %q, want %q", got, want)
	}
	if d := rep.Diagnostics[0]; d.Location.File != "internal/a/a.go" || d.Location.Line != 3 || d.Capability == "" || rep.ExitCode() != diag.ExitViolation {
		t.Errorf("finding %+v, exit %d: it points at the import", d, rep.ExitCode())
	}
	if got := verdicts(check(t, writeModule(t, files("database.write: allow, database.raw_sql: allow")), Options{})); len(got) != 0 {
		t.Errorf("the layer allows what the package binds: %q", got)
	}
}

// The goraph-native and domain-cqrs profiles together: a command may write through a port of the domain, a workflow and
// an adapter, in a sub-package too, call it without being charged, and a query or an adapter that writes itself fails.
func TestNativeProfilesJudgeEffectsByLayer(t *testing.T) {
	t.Parallel()
	for _, profile := range []string{"goraph-native", "domain-cqrs"} {
		t.Run(profile, func(t *testing.T) {
			t.Parallel()
			dir := writeModule(t, map[string]string{
				File: "version: 1\nextends: " + profile + "\ndomains: {hrm: []}\ncapability_bindings:\n  - {package: " + testModule + "/internal/hrm/domain, symbol: Ledger.Post, capabilities: [database.write]}\n",
				"internal/hrm/domain/domain.go": `package domain

// Ledger is the port that a command writes through.
type Ledger interface{ Post(id string) error }
`,
				"internal/hrm/commands/c.go": `package commands

import "` + testModule + `/internal/hrm/domain"

func Approve(l domain.Ledger, id string) error { return l.Post(id) }
`,
				"internal/hrm/queries/q.go": `package queries

import "` + testModule + `/internal/hrm/domain"

func Balance(l domain.Ledger, id string) error { return l.Post(id) }
`,
				"internal/hrm/workflows/w.go": `package workflows

import (
	"` + testModule + `/internal/hrm/commands"
	"` + testModule + `/internal/hrm/domain"
)

func Approve(l domain.Ledger, id string) error { return commands.Approve(l, id) }
`,
				"internal/hrm/adapters/a.go": `package adapters

import (
	"` + testModule + `/internal/hrm/commands"
	"` + testModule + `/internal/hrm/domain"
)

func Handle(l domain.Ledger, id string) error { return commands.Approve(l, id) }

func Direct(l domain.Ledger, id string) error { return l.Post(id) }
`,
				"internal/hrm/adapters/httpapi/h.go": `package httpapi

import (
	"` + testModule + `/internal/hrm/adapters"
	"` + testModule + `/internal/hrm/commands"
	"` + testModule + `/internal/hrm/domain"
)

func Handle(l domain.Ledger, id string) error {
	_ = adapters.Handle
	return commands.Approve(l, id)
}

func Direct(l domain.Ledger, id string) error { return l.Post(id) }
`,
			})
			want := []string{"fail ARC-005 internal/hrm/adapters.Direct", "fail ARC-005 internal/hrm/adapters/httpapi.Direct", "fail ARC-005 internal/hrm/queries.Balance"}
			if got := verdicts(check(t, dir, Options{})); !slices.Equal(got, want) {
				t.Errorf("findings %q, want %q", got, want)
			}
		})
	}
}

// A package of the module in an import cycle is not complete either, and that is the cycle's finding (ARC-002 when an
// edge is not allowed), not an unresolved SDK.
func TestImportCycleIsNotAnUnresolvedBinding(t *testing.T) {
	t.Parallel()
	dir := writeModule(t, map[string]string{
		File: `version: 1
layers:
  a: {match: [a], allow_imports: [stdlib], capabilities: {}}
  b: {match: [b], allow_imports: [stdlib, any.a], capabilities: {database.write: allow}}
capability_bindings:
  - {package: ` + testModule + `/b, symbol: Exec, capabilities: [database.write]}
`,
		"a/a.go": "package a\n\nimport \"" + testModule + "/b\"\n\nfunc F() { b.Exec() }\n",
		"b/b.go": "package b\n\nimport \"" + testModule + "/a\"\n\nfunc Exec() { a.F() }\n",
	})
	if got, want := verdicts(check(t, dir, Options{})), []string{"fail ARC-002 a"}; !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q", got, want)
	}
}
