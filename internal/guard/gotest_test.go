package guard

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/rules"
	"github.com/tung-dnt/goraph/internal/schematest"
)

const gotestFixtures = "../../testdata/guard/gotest"

// failReport is one ci-tier run of the fail fixture, shared by the tests that read it.
var failReport = sync.OnceValues(func() (*diag.Report, error) {
	return Check(context.Background(), gotestFixtures+"/fail", "test", Options{Tier: TierCI})
})

// goModule writes a module with the given files (slash-separated paths) and returns its directory.
func goModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "go.mod"), "module example.com/gen\n\ngo 1.27\n")
	for name, content := range files {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), content)
	}
	return dir
}

// goTest runs the go-test validator alone, the way Check runs it at the ci tier.
func goTest(t *testing.T, dir string, cfg *Config) *diag.Report {
	t.Helper()
	reg, err := rules.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg == nil {
		cfg = &Config{}
	}
	if cfg.validatorTimeout == 0 {
		cfg.validatorTimeout = time.Minute
	}
	rep := diag.NewReport("test")
	if err := runGoTest(context.Background(), dir, cfg, reg, rep); err != nil {
		t.Fatal(err)
	}
	rep.Sort()
	return rep
}

func validatorOf(t *testing.T, rep *diag.Report, id string) diag.Validator {
	t.Helper()
	for _, v := range rep.Validators {
		if v.ID == id {
			return v
		}
	}
	t.Fatalf("no validator %s in %+v", id, rep.Validators)
	return diag.Validator{}
}

// lineOf returns the 1-based line of file that holds substr.
func lineOf(t *testing.T, file, substr string) int {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range strings.Split(string(data), "\n") {
		if strings.Contains(l, substr) {
			return i + 1
		}
	}
	t.Fatalf("%s has no line with %q", file, substr)
	return 0
}

// found lists the failing diagnostics as "rule file symbol", sorted.
func found(rep *diag.Report) []string {
	var out []string
	for _, d := range rep.Diagnostics {
		if d.Status == diag.Fail {
			out = append(out, d.RuleID+" "+d.Location.File+" "+d.Location.Symbol)
		}
	}
	slices.Sort(out)
	return out
}

func schemaValid(t *testing.T, rep *diag.Report) {
	t.Helper()
	var buf bytes.Buffer
	if err := diag.WriteJSON(&buf, rep); err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if err := schematest.Validate(t, "diagnostic.schema.json", doc); err != nil {
		t.Fatalf("report does not follow the schema: %v\n%s", err, buf.String())
	}
}

// TestGoTestFixtures runs the ci tier on the fixtures of the three go-test rules. Each fixture is a package of its
// own, so that a leaked goroutine or a failing test cannot reach another.
func TestGoTestFixtures(t *testing.T) {
	t.Run("fail", func(t *testing.T) {
		t.Parallel()
		rep, err := failReport()
		if err != nil {
			t.Fatal(err)
		}
		want := []string{
			"CON-001 con001/positive/positive.go con001/positive.Positive",
			"CON-004 con004/positive/positive.go con004/positive.Positive",
			"CON-004 con004/testmain/positive.go con004/testmain.Positive",
			"QUA-012 qua012/positive/positive_test.go qua012/positive.TestPositive",
		}
		if got := found(rep); !slices.Equal(got, want) {
			t.Fatalf("failing %q\nwant %q", got, want)
		}
		if len(rep.Diagnostics) != len(want) {
			t.Errorf("%d diagnostics, want only the failing ones: %+v", len(rep.Diagnostics), rep.Diagnostics)
		}
		if code := rep.ExitCode(); code != diag.ExitViolation {
			t.Errorf("exit %d, want 1", code)
		}
		if v := validatorOf(t, rep, "go-test-race"); v.Status != diag.Fail || v.Message != "4 packages, 4 failed" {
			t.Errorf("go-test-race validator %+v", v)
		}
		if v := validatorOf(t, rep, "golangci-lint"); v.Status != diag.Pass {
			t.Errorf("golangci-lint validator %+v: the fixtures must be lint-clean", v)
		}
		for _, d := range rep.Diagnostics {
			if d.RuleID == "CON-001" {
				// The racy statement, not the test that runs it.
				if want := lineOf(t, gotestFixtures+"/fail/"+d.Location.File, "counter++"); d.Location.Line != want {
					t.Errorf("CON-001 at line %d, want %d", d.Location.Line, want)
				}
				if d.Evidence == nil || d.Evidence.Detector != "go-test/race" || d.Remediation == nil {
					t.Errorf("CON-001 evidence %+v remediation %+v", d.Evidence, d.Remediation)
				}
			}
		}
		schemaValid(t, rep)
	})

	t.Run("pass", func(t *testing.T) {
		t.Parallel()
		rep := checkTier(t, gotestFixtures+"/pass", TierCI)
		if len(rep.Diagnostics) != 0 || rep.ExitCode() != diag.ExitPass {
			t.Fatalf("exit %d, diagnostics %+v; the bounded, unexercised, ordered and skipped cases must all pass", rep.ExitCode(), rep.Diagnostics)
		}
		if v := validatorOf(t, rep, "go-test-race"); v.Status != diag.Pass || v.Message != "9 packages, 0 failed" {
			t.Errorf("go-test-race validator %+v", v)
		}
	})
}

// TestCommitTierDoesNotRunGoTest holds the fixture that fails at the ci tier to exit 0 at the commit tier, which
// is also the default.
func TestCommitTierDoesNotRunGoTest(t *testing.T) {
	for _, tier := range []string{"", TierCommit} {
		t.Run("tier="+tier, func(t *testing.T) {
			t.Parallel()
			rep := checkTier(t, gotestFixtures+"/fail", tier)
			if len(rep.Validators) != 1 || rep.Validators[0].ID != "golangci-lint" || len(rep.Diagnostics) != 0 || rep.ExitCode() != diag.ExitPass {
				t.Fatalf("exit %d, validators %+v, diagnostics %+v", rep.ExitCode(), rep.Validators, rep.Diagnostics)
			}
		})
	}
}

// TestRulesOfAValidatorDecideIfItRuns: a repository that disables every rule go test backs does not pay for go test.
func TestRulesOfAValidatorDecideIfItRuns(t *testing.T) {
	dir := goModule(t, map[string]string{
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { t.Fatal(\"fails\") }\n",
		ConfigFile:    "version: 1\nprofiles: [go-standard]\nrules: {CON-001: {enabled: false}, CON-004: {enabled: false}, QUA-012: {enabled: false}}\n",
	})
	rep := checkTier(t, dir, TierCI)
	if len(rep.Validators) != 1 || rep.Validators[0].ID != "golangci-lint" || len(rep.Diagnostics) != 0 {
		t.Fatalf("validators %+v, diagnostics %+v", rep.Validators, rep.Diagnostics)
	}
}

// TestGoTestFingerprintsSurviveLineMoves moves every positive 10 lines down: each finding keeps its fingerprint and
// follows the code, the failing test included.
func TestGoTestFingerprintsSurviveLineMoves(t *testing.T) {
	t.Parallel()
	first, err := failReport()
	if err != nil {
		t.Fatal(err)
	}
	before := fingerprints(first)
	dir := copyModule(t, gotestFixtures+"/fail")
	for file, marker := range map[string]string{
		"con001/positive/positive.go":      "// Positive",
		"con004/positive/positive.go":      "// Positive",
		"con004/testmain/positive.go":      "// Positive",
		"qua012/positive/positive_test.go": "func TestPositive",
	} {
		p := filepath.Join(dir, filepath.FromSlash(file))
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		write(t, p, strings.Replace(string(src), "\n"+marker, strings.Repeat("\n// moved", 10)+"\n"+marker, 1))
	}
	after := fingerprints(checkTier(t, dir, TierCI))
	if len(before) != 4 || len(after) != len(before) {
		t.Fatalf("%d findings after the move, %d before, want 4", len(after), len(before))
	}
	for fp, line := range before {
		if after[fp] != line+10 {
			t.Errorf("fingerprint %s: line %d before, %d after (want the same fingerprint 10 lines down)", fp[:12], line, after[fp])
		}
	}
}

func TestGoleakIsSkippedWhereTheRepositoryDoesNotUseIt(t *testing.T) {
	dir := goModule(t, map[string]string{"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n"})
	rep := goTest(t, dir, nil)
	if len(rep.Diagnostics) != 1 {
		t.Fatalf("diagnostics %+v", rep.Diagnostics)
	}
	if d := rep.Diagnostics[0]; d.RuleID != "CON-004" || d.Status != diag.Skipped || d.Message != "repository does not use goleak" {
		t.Errorf("diagnostic %+v, want CON-004 SKIPPED for the reason 'repository does not use goleak'", d)
	}
	if code := rep.ExitCode(); code != diag.ExitPass {
		t.Errorf("exit %d: goleak is optional", code)
	}
	schemaValid(t, rep)
}

// buildSource is a test file that does not compile, at line 5.
const buildSource = "package build\n\nimport \"testing\"\n\nfunc TestBuild(t *testing.T) { undefinedThing() }\n"

// TestFailingTests covers the ways a package fails that are not a race or a leak: each is QUA-012 at the test, or at
// the package when nothing narrower exists, with a reason in the message.
func TestFailingTests(t *testing.T) {
	dir := goModule(t, map[string]string{
		"plain/plain_test.go": `package plain

import "testing"

func TestPlain(t *testing.T) { t.Fatalf("plain failure %d", 1) }

func TestParent(t *testing.T) {
	t.Run("child_a", func(t *testing.T) { t.Error("child a broke") })
	t.Run("child_b", func(t *testing.T) {})
}

func TestSkipped(t *testing.T) { t.Skip("needs docker") }

func TestLogsFailure(t *testing.T) { t.Log("FAIL: panic: only text") }
`,
		"panics/panics_test.go": "package panics\n\nimport \"testing\"\n\nfunc TestPanics(t *testing.T) { panic(\"boom\") }\n",
		"goroutine/goroutine_test.go": `package goroutine

import (
	"testing"
	"time"
)

func TestGoroutine(t *testing.T) {
	go func() { panic("in goroutine") }()
	time.Sleep(time.Minute)
}
`,
		"exits/exits_test.go": `package exits

import (
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	fmt.Println("docker is not available")
	os.Exit(1)
}

func TestX(t *testing.T) {}
`,
		"build/build_test.go": buildSource,
		"setup/setup.go":      "package setup\n\nimport _ \"example.com/doesnotexist/pkg\"\n",
		"setup/setup_test.go": "package setup\n\nimport \"testing\"\n\nfunc TestSetup(t *testing.T) {}\n",
		"mixed/mixed_test.go": `package mixed

import "testing"

func TestRacy(t *testing.T) {
	counter := 0
	done := make(chan struct{})
	for range 2 {
		go func() {
			counter++
			done <- struct{}{}
		}()
	}
	<-done
	<-done
}

func TestOther(t *testing.T) { t.Fatal("other failure") }
`,
	})
	rep := goTest(t, dir, nil)
	want := []string{
		"CON-001 mixed/mixed_test.go mixed.TestRacy",
		"QUA-012 build/build_test.go build.TestBuild",
		"QUA-012 exits exits",
		"QUA-012 goroutine goroutine",
		"QUA-012 mixed/mixed_test.go mixed.TestOther",
		"QUA-012 panics/panics_test.go panics.TestPanics",
		"QUA-012 plain/plain_test.go plain.TestParent/child_a",
		"QUA-012 plain/plain_test.go plain.TestPlain",
		"QUA-012 setup/setup.go setup",
	}
	if got := found(rep); !slices.Equal(got, want) {
		t.Fatalf("failing %q\nwant    %q", got, want)
	}
	buildCol := strings.Index(strings.Split(buildSource, "\n")[4], "undefinedThing") + 1
	reasons := map[string]string{
		"plain.TestPlain":          "TestPlain failed: plain_test.go:5: plain failure 1",
		"plain.TestParent/child_a": "TestParent/child_a failed: plain_test.go:8: child a broke",
		"panics.TestPanics":        "TestPanics failed: panic: boom",
		"goroutine":                "panic: in goroutine",
		"exits":                    "docker is not available",
		"build.TestBuild":          fmt.Sprintf("example.com/gen/build does not build: build/build_test.go:5:%d: undefined: undefinedThing", buildCol),
		"setup":                    "no required module provides package example.com/doesnotexist/pkg",
		"mixed.TestOther":          "TestOther failed: mixed_test.go:",
		"mixed.TestRacy":           "data race",
	}
	for _, d := range rep.Diagnostics {
		if d.Status != diag.Fail {
			continue
		}
		if want := reasons[d.Location.Symbol]; !strings.Contains(d.Message, want) {
			t.Errorf("%s %s: message %q, want it to contain %q", d.RuleID, d.Location.Symbol, d.Message, want)
		}
		if d.Location.Symbol == "build.TestBuild" && (d.Location.Line != 5 || d.Location.Column != buildCol) {
			t.Errorf("a build error is located at its line and column (5:%d), got %+v", buildCol, d.Location)
		}
		if strings.HasSuffix(d.Location.File, "_test.go") && d.RuleID == "QUA-012" && d.Location.Line == 0 && d.Location.Symbol != "build.TestBuild" {
			t.Errorf("%s has no line: a failing test is located at its function", d.Location.Symbol)
		}
	}
	if v := validatorOf(t, rep, "go-test-race"); v.Status != diag.Fail || v.Message != "7 packages, 7 failed" {
		t.Errorf("go-test-race validator %+v", v)
	}
	if code := rep.ExitCode(); code != diag.ExitViolation {
		t.Errorf("exit %d, want 1", code)
	}
}

// TestRaceDisabledStillFailsItsTest: a repository that turns CON-001 off has not turned its failing tests off.
func TestRaceDisabledStillFailsItsTest(t *testing.T) {
	t.Parallel()
	off := false
	rep := goTest(t, copyModule(t, gotestFixtures+"/fail"), &Config{Rules: map[string]RuleOverride{"CON-001": {Enabled: &off}}})
	want := []string{
		"CON-004 con004/positive/positive.go con004/positive.Positive",
		"CON-004 con004/testmain/positive.go con004/testmain.Positive",
		"QUA-012 con001/positive/positive_test.go con001/positive.TestPositive",
		"QUA-012 qua012/positive/positive_test.go qua012/positive.TestPositive",
	}
	if got := found(rep); !slices.Equal(got, want) {
		t.Fatalf("failing %q\nwant    %q", got, want)
	}
}

func TestGoTestThatCannotRunIsError(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(t *testing.T) string
		timeout time.Duration
		want    string
	}{
		{name: "timeout", timeout: time.Second, want: "timed out after 1s", prepare: func(t *testing.T) string {
			return goModule(t, map[string]string{"a/a_test.go": "package a\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestSlow(t *testing.T) { time.Sleep(2 * time.Second) }\n"})
		}},
		{name: "crash without a stream", want: "requires go >= 1.99", prepare: func(t *testing.T) string {
			t.Setenv("GOTOOLCHAIN", "local")
			dir := goModule(t, map[string]string{"a/a.go": "package a\n"})
			write(t, filepath.Join(dir, "go.mod"), "module example.com/gen\n\ngo 1.99\n")
			return dir
		}},
		{name: "no go", want: "executable file not found", prepare: func(t *testing.T) string {
			dir := goModule(t, map[string]string{"a/a.go": "package a\n"})
			t.Setenv("PATH", t.TempDir())
			return dir
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := c.prepare(t)
			rep := goTest(t, dir, &Config{validatorTimeout: c.timeout})
			if v := validatorOf(t, rep, "go-test-race"); v.Status != diag.Error || !strings.Contains(v.Message, c.want) {
				t.Errorf("validator %+v, want ERROR containing %q", v, c.want)
			}
			if code := rep.ExitCode(); code != diag.ExitValidator || len(rep.Diagnostics) != 0 {
				t.Errorf("exit %d, diagnostics %+v, want 3 and no diagnostics", code, rep.Diagnostics)
			}
		})
	}
}

// TestGoTestExitThatIsNoResultIsError holds the decision tree after a run to the cases a real go cannot be made to
// produce: output that is not JSON, and an exit 1 whose stream names no failed package, are ERROR, never PASS.
func TestGoTestExitThatIsNoResultIsError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for go is a shell script")
	}
	cases := []struct{ name, test, want string }{
		{"not json", "echo 'this is not json'; exit 1", "unparseable go test output after 0 events"},
		{"exit 1 without a failed package", `echo '{"Action":"start","Package":"example.com/gen/a"}'; echo 'something went wrong' >&2; exit 1`, "exit status 1: something went wrong"},
		{"exit 2", `echo '{"Action":"pass","Package":"example.com/gen/a"}'; exit 2`, "exit status 2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := goModule(t, map[string]string{"a/a.go": "package a\n"})
			bin := t.TempDir()
			script := "#!/bin/sh\nif [ \"$1\" = mod ]; then echo '{\"Module\":{\"Path\":\"example.com/gen\"}}'; exit 0; fi\n" + c.test + "\n"
			if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			rep := goTest(t, dir, nil)
			if v := validatorOf(t, rep, "go-test-race"); v.Status != diag.Error || !strings.Contains(v.Message, c.want) {
				t.Errorf("validator %+v, want ERROR containing %q", v, c.want)
			}
			if code := rep.ExitCode(); code != diag.ExitValidator || len(rep.Diagnostics) != 0 {
				t.Errorf("exit %d, diagnostics %+v, want 3 and no diagnostics", code, rep.Diagnostics)
			}
		})
	}
}

func TestParseTestStream(t *testing.T) {
	_, err := parseTestStream(strings.NewReader(`{"Action":"start","Package":"p"}` + "\nnot json\n"))
	if err == nil || !strings.Contains(err.Error(), "unparseable go test output after 1 events") {
		t.Errorf("garbage after one event: %v", err)
	}
	run, err := parseTestStream(strings.NewReader(strings.Join([]string{
		`{"Action":"build-output","ImportPath":"p/b [p/b.test]","Output":"p/b/b.go:3:1: boom\n"}`,
		`{"Action":"build-fail","ImportPath":"p/b [p/b.test]"}`,
		`{"Action":"output","Package":"p/ok","Test":"TestOK","Output":"=== RUN   TestOK\n"}`,
		`{"Action":"pass","Package":"p/ok","Test":"TestOK"}`,
		`{"Action":"pass","Package":"p/ok"}`,
		`{"Action":"skip","Package":"p/none"}`,
		`{"Action":"fail","Package":"p/b","FailedBuild":"p/b [p/b.test]"}`,
	}, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	if got := run.failedPackages(); !slices.Equal(got, []string{"p/b"}) || run.ran != 2 || len(run.packages) != 1 {
		t.Errorf("failed %v, ran %d, kept %v: a package that passes or has no tests is dropped", got, run.ran, slices.Collect(maps.Keys(run.packages)))
	}
	if p := run.packages["p/b"]; p.failedBuild != "p/b [p/b.test]" || len(run.build[p.failedBuild]) != 1 {
		t.Errorf("package %+v, build output %v", p, run.build)
	}
}

// TestSiteDoesNotDependOnStackOrder: the race detector lists the access it saw second first, and which one that is
// changes from run to run. The finding, and so its fingerprint, must not.
func TestSiteDoesNotDependOnStackOrder(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "x/y.go"), "package x\n")
	j := &testJudge{root: root, roots: []string{root}, module: "example.com/m"}
	report := func(first, second string) []string {
		return []string{
			"Write at 0x00c000012408 by goroutine 8:",
			"  runtime.mapassign()",
			"      /usr/local/go/src/runtime/map.go:10 +0x1",
			"  example.com/m.Writer()",
			"      " + first + " +0x30",
			"",
			"Previous read at 0x00c000012408 by goroutine 7:",
			"  example.com/m.Reader()",
			"      " + second + " +0x40",
			"",
			"Goroutine 8 (running) created at:",
			"  example.com/m.Start()",
			"      " + root + "/start.go:3 +0x5c",
		}
	}
	a, b := root+"/a.go:20", root+"/b.go:5"
	for _, c := range []struct {
		name   string
		report []string
		want   frame
		ok     bool
	}{
		{"one order", report(a, b), frame{"a.go", 20}, true},
		{"the other order", report(b, a), frame{"a.go", 20}, true},
		{"same file", report(root+"/a.go:30", root+"/a.go:7"), frame{"a.go", 7}, true},
		{"vendored code is not the module's", report(root+"/vendor/dep/d.go:1", root+"/vendor/dep/e.go:2"), frame{"start.go", 3}, true},
		{"-trimpath names a frame by module path", report("example.com/m/x/y.go:4", "/elsewhere/z.go:1"), frame{"x/y.go", 4}, true},
		{"a module path that is no file here", report("example.com/m/nope.go:4", "/elsewhere/z.go:1"), frame{"start.go", 3}, true},
		{"no frame in the module", []string{"Write at 0x1 by goroutine 8:", "  runtime.f()", "      /usr/local/go/src/runtime/f.go:1 +0x1"}, frame{}, false},
	} {
		got, ok := j.site(c.report)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: %+v, %v; want %+v, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}
