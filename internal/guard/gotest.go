package guard

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/rules"
)

// The rules the go-test validator reports.
const (
	ruleRace        = "CON-001"
	ruleLeak        = "CON-004"
	ruleFailingTest = "QUA-012"
)

const (
	goleakModule = "go.uber.org/goleak"
	raceMarker   = "race detected during execution of test" // testing prints it on every test a race fails
	leakMarker   = "found unexpected goroutines"            // goleak prints it for VerifyNone and for VerifyTestMain
)

// testEvent is one line of go test -json: an event of cmd/test2json, or a build event that go test adds to the stream.
type testEvent struct {
	Action      string
	Package     string
	Test        string
	Output      string
	ImportPath  string // build-output and build-fail events name what they build here, not in Package
	FailedBuild string // on the failing event of a package that did not build: the ImportPath whose build failed
}

type outputLine struct{ test, text string }

// testPackage is what go test reported about one package until it passes, when it is dropped, so that a large green
// suite costs no memory.
type testPackage struct {
	lines       []outputLine
	failedTests []string
	failed      bool
	failedBuild string
}

// testRun is a parsed go test -json stream.
type testRun struct {
	packages map[string]*testPackage // packages that have not passed, by import path
	build    map[string][]string     // build output by import path
	events   int
	ran      int // packages that passed or failed; a package without test files is neither
}

func parseTestStream(r io.Reader) (*testRun, error) {
	run := &testRun{packages: map[string]*testPackage{}, build: map[string][]string{}}
	dec := json.NewDecoder(r)
	for {
		var ev testEvent
		if err := dec.Decode(&ev); errors.Is(err, io.EOF) {
			return run, nil
		} else if err != nil {
			return nil, fmt.Errorf("unparseable go test output after %d events: %w", run.events, err)
		}
		run.events++
		if ev.Action == "build-output" {
			run.build[ev.ImportPath] = append(run.build[ev.ImportPath], ev.Output)
		}
		if ev.Package == "" {
			continue
		}
		p := run.packages[ev.Package]
		if p == nil {
			p = &testPackage{}
			run.packages[ev.Package] = p
		}
		switch {
		case ev.Action == "output":
			p.lines = append(p.lines, outputLine{ev.Test, ev.Output})
		case ev.Action == "fail" && ev.Test != "":
			p.failedTests = append(p.failedTests, ev.Test)
		case ev.Action == "fail":
			p.failed, p.failedBuild = true, ev.FailedBuild
			run.ran++
		case ev.Action == "pass" && ev.Test == "":
			run.ran++
			delete(run.packages, ev.Package)
		case ev.Action == "skip" && ev.Test == "":
			delete(run.packages, ev.Package)
		}
	}
}

// failedPackages lists the import paths of the packages that failed, in order.
func (r *testRun) failedPackages() []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(r.packages)) {
		if r.packages[name].failed {
			out = append(out, name)
		}
	}
	return out
}

// runGoTest runs go test -race -json ./... on the module at root and maps what fails to CON-001 (data race),
// CON-004 (goroutine leak, where the repository uses goleak) and QUA-012 (anything else that fails). Exit 1 with a
// stream that names a failed package is a result. A run that cannot start, crashes without a stream, times out, or
// prints something unparseable is ERROR.
func runGoTest(ctx context.Context, root string, cfg *Config, reg *rules.Registry, rep *diag.Report) error {
	v := diag.Validator{ID: "go-test-race"}
	start := time.Now()
	defer func() {
		v.DurationMS = time.Since(start).Milliseconds()
		rep.Validators = append(rep.Validators, v)
	}()
	fail := func(format string, args ...any) error {
		v.Status, v.Message = diag.Error, fmt.Sprintf(format, args...)
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, cfg.validatorTimeout)
	defer cancel()
	abs, err := filepath.Abs(root)
	if err != nil {
		return fail("%v", err)
	}
	mod, err := readGoMod(ctx, abs)
	if ctx.Err() != nil {
		return fail("timed out after %s", cfg.validatorTimeout)
	}
	if err != nil {
		return fail("%v", err)
	}

	// -timeout bounds each test binary by the same deadline: killing go test on timeout does not stop the binaries it
	// started.
	cmd := exec.CommandContext(ctx, "go", "test", "-race", "-json", "-timeout", cfg.validatorTimeout.String(), "./...") //nolint:gosec // G204: fixed go test argv; the timeout is a parsed duration
	cmd.Dir = abs
	var stdout, stderr bytes.Buffer // shortcut: the whole stream is held in memory; read it from a pipe when a suite's output outgrows that
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return fail("timed out after %s", cfg.validatorTimeout)
	}
	run, err := parseTestStream(&stdout)
	if err != nil {
		return fail("%v", err)
	}
	failed := run.failedPackages()
	var exit *exec.ExitError
	// go test exits 1 for a failing package and for a run that never started, so only a stream that names a failed
	// package is a result.
	findings := errors.As(runErr, &exit) && exit.ExitCode() == 1 && len(failed) > 0
	if runErr != nil && !findings {
		return fail("go test -race -json ./...: %v: %s", runErr, tail(stderr.String()))
	}

	j := &testJudge{
		root: root, roots: []string{abs}, module: mod.Module.Path,
		goleak: mod.requiresDirectly(goleakModule), // shortcut: an untidy go.mod that marks goleak indirect reads as not using it
		reg:    reg, cfg: cfg, rep: rep, files: map[string]parsedFile{},
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil && resolved != abs {
		j.roots = append(j.roots, resolved)
	}
	j.judge(run)
	if !j.goleak {
		rule := reg.Get(ruleLeak)
		if sev, enabled := cfg.apply(rule); enabled {
			rep.Add(diag.Diagnostic{RuleID: ruleLeak, Severity: sev, Status: diag.Skipped, Message: "repository does not use goleak",
				Fingerprint: diag.Fingerprint(ruleLeak, "", "", "skipped")})
		}
	}
	v.Status = diag.Pass
	if j.failed {
		v.Status = diag.Fail
	}
	v.Message = fmt.Sprintf("%d packages, %d failed", run.ran, len(failed))
	return nil
}

// testJudge turns the failed packages of a run into diagnostics.
type testJudge struct {
	root   string   // as given: file paths in the report are relative to it
	roots  []string // the absolute forms of root that a stack trace may name
	module string
	goleak bool // the repository uses goleak
	reg    *rules.Registry
	cfg    *Config
	rep    *diag.Report
	files  map[string]parsedFile
	failed bool // a finding of error severity was added
}

func (j *testJudge) judge(run *testRun) {
	for _, name := range run.failedPackages() {
		p := run.packages[name]
		dir := j.dir(name)
		if p.failedBuild != "" {
			j.buildFailure(name, dir, run.build[p.failedBuild])
			continue
		}
		// A rule that is off explains nothing: a test that fails for its sake is a failing test again. Neither does
		// a marker in the output of a test when no report of the race or leak was found next to it.
		raceOn, leakOn := j.enabled(ruleRace), j.goleak && j.enabled(ruleLeak)
		racy, leaky, reported := false, false, false
		if raceOn {
			for _, block := range sections(p.lines, isRaceStart, isRaceEnd) {
				j.located(ruleRace, "data race detected by go test -race", dir, block, "data race")
				racy = true
			}
		}
		if leakOn {
			for _, block := range sections(p.lines, isLeakStart, isLeakEnd) {
				j.located(ruleLeak, "goroutine leak detected by goleak", dir, block, "goroutine leak")
				leaky = true
			}
		}
		for _, test := range leaves(p.failedTests) {
			own := linesOf(p.lines, test)
			if racy && explainedBy(own, raceMarker) || leaky && explainedBy(own, leakMarker) {
				continue // reported as CON-001 or CON-004
			}
			j.failingTest(dir, test, own)
			reported = true
		}
		if !reported && !racy && !leaky {
			j.packageFailure(name, dir, p.lines)
		}
	}
}

func isRaceStart(s string) bool { return s == "WARNING: DATA RACE" }
func isRaceEnd(s string) bool   { return s == "==================" }
func isLeakStart(s string) bool { return strings.Contains(s, leakMarker) }
func isLeakEnd(s string) bool   { return strings.TrimSpace(s) == "]" }

// sections returns, for each line that start accepts, the lines after it up to the first that end accepts.
func sections(lines []outputLine, start, end func(string) bool) [][]string {
	var out [][]string
	var cur []string
	open := false
	for _, l := range lines {
		s := strings.TrimRight(l.text, "\r\n")
		switch {
		case open && end(s):
			out = append(out, cur)
			cur, open = nil, false
		case open:
			cur = append(cur, s)
		case start(s):
			open = true
		}
	}
	if open {
		out = append(out, cur)
	}
	return out
}

func linesOf(lines []outputLine, test string) []outputLine {
	var out []outputLine
	for _, l := range lines {
		if l.test == test {
			out = append(out, l)
		}
	}
	return out
}

func explainedBy(lines []outputLine, marker string) bool {
	return slices.ContainsFunc(lines, func(l outputLine) bool { return strings.Contains(l.text, marker) })
}

// leaves keeps the failed tests that have no failed subtest: a parent fails because its subtest did.
func leaves(failed []string) []string {
	var out []string
	for _, t := range failed {
		if !slices.ContainsFunc(failed, func(u string) bool { return strings.HasPrefix(u, t+"/") }) {
			out = append(out, t)
		}
	}
	return out
}

// dir is the module-relative directory of a package, from its import path ("pkg [pkg.test]" names the test build).
func (j *testJudge) dir(pkg string) string {
	pkg, _, _ = strings.Cut(pkg, " ")
	rest, ok := strings.CutPrefix(pkg, j.module)
	switch {
	case ok && rest == "":
		return "."
	case ok && rest[0] == '/':
		return rest[1:]
	}
	return pkg
}

func (j *testJudge) enabled(id string) bool {
	_, ok := j.cfg.apply(j.reg.Get(id))
	return ok
}

// add reports a failure of rule id. fpFile stands for the location's file in the fingerprint, so that a finding
// identified by package and test name does not change when a test moves between files.
func (j *testJudge) add(id, message string, loc *diag.Location, fpFile, fpText string) {
	rule := j.reg.Get(id)
	sev, enabled := j.cfg.apply(rule)
	if !enabled {
		return
	}
	if sev == diag.SevError {
		j.failed = true
	}
	j.rep.Add(finding(rule, sev, message, loc, rule.Detector.Engine+"/"+rule.Detector.Analyzer,
		diag.Fingerprint(id, fpFile, loc.Symbol, fpText)))
}

// located reports a race or leak at the frame of its report that is inside the module, or at the package when none is.
// The fingerprint reads the source line there, so a second race in the same function is a second finding.
func (j *testJudge) located(id, message, dir string, report []string, text string) {
	f, ok := j.site(report)
	if !ok {
		j.add(id, message, &diag.Location{File: dir, Symbol: dir}, dir, text)
		return
	}
	loc := &diag.Location{File: f.file, Line: f.line, Symbol: enclosing(j.root, f.file, f.line, j.files)}
	j.add(id, message, loc, f.file, sourceLine(j.root, f.file, f.line))
}

func (j *testJudge) failingTest(dir, test string, own []outputLine) {
	file, line := testFunc(j.root, dir, test)
	loc := &diag.Location{File: cmp.Or(file, dir), Line: line, Symbol: dir + "." + test}
	msg := test + " failed"
	if why := reason(own, own); why != "" {
		msg += ": " + why
	}
	j.add(ruleFailingTest, msg, loc, dir, "")
}

func (j *testJudge) packageFailure(pkg, dir string, lines []outputLine) {
	msg := pkg + " failed"
	if why := reason(lines, linesOf(lines, "")); why != "" {
		msg += ": " + why
	}
	j.add(ruleFailingTest, msg, &diag.Location{File: dir, Symbol: dir}, dir, "package failed")
}

var compilerError = regexp.MustCompile(`^(\S.*?\.go):(\d+):(\d+): (.+)$`)

// buildFailure reports a package that did not build or load at the first error of its build output.
func (j *testJudge) buildFailure(pkg, dir string, output []string) {
	msg := ""
	for _, l := range output {
		if s := strings.TrimSpace(l); s != "" && !strings.HasPrefix(s, "#") {
			msg = s
			break
		}
	}
	loc, text := &diag.Location{File: dir, Symbol: dir}, msg
	if m := compilerError.FindStringSubmatch(msg); m != nil {
		if file := path.Clean(filepath.ToSlash(m[1])); filepath.IsLocal(file) {
			if _, err := os.Stat(filepath.Join(j.root, filepath.FromSlash(file))); err == nil {
				line, _ := strconv.Atoi(m[2])
				col, _ := strconv.Atoi(m[3])
				loc = &diag.Location{File: file, Line: line, Column: col, Symbol: enclosing(j.root, file, line, j.files)}
				text = m[4]
			}
		}
	}
	j.add(ruleFailingTest, strings.TrimSpace(pkg+" does not build: "+msg), loc, loc.File, text)
}

// reason says in one line why a test or a package failed: the first panic or fatal error among panics, else the last
// line of plain that is not go test's own framing.
func reason(panics, plain []outputLine) string {
	for _, l := range panics {
		if s := strings.TrimSpace(l.text); strings.HasPrefix(s, "panic:") || strings.HasPrefix(s, "fatal error:") {
			return clip(s)
		}
	}
	for _, l := range slices.Backward(plain) {
		if s := strings.TrimSpace(l.text); s != "" && !framing(s) {
			return clip(s)
		}
	}
	return ""
}

func framing(s string) bool {
	return strings.HasPrefix(s, "=== ") || strings.HasPrefix(s, "--- ") || strings.HasPrefix(s, "FAIL\t") ||
		strings.HasPrefix(s, "ok  \t") || strings.HasPrefix(s, "exit status ") || s == "FAIL" || s == "PASS"
}

func clip(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return s
}

type frame struct {
	file string // module-relative, slash-separated
	line int
}

// frameLine matches the file line of a stack frame, in a race report and in a goroutine dump alike.
var frameLine = regexp.MustCompile(`^\s+(\S.*\.go):(\d+)(?: \+0x[0-9a-fA-F]+)?\s*$`)

// site picks the frame inside the module that a race or leak report points at. Each stack gives its first frame in
// the module, and the smallest (file, line) of them wins, so the result does not depend on which goroutine the report
// listed first. The stacks that only say where a goroutine was created decide when no other stack enters the module.
func (j *testJudge) site(report []string) (frame, bool) {
	var access, created []frame
	inStack, isCreation := false, false
	var top *frame
	flush := func() {
		switch {
		case top == nil:
		case isCreation:
			created = append(created, *top)
		default:
			access = append(access, *top)
		}
		inStack, top = false, nil
	}
	for _, l := range report {
		m := frameLine.FindStringSubmatch(l)
		switch {
		case strings.TrimSpace(l) == "":
			flush()
		case !inStack:
			inStack, isCreation = true, strings.Contains(l, " created at")
		case m != nil && top == nil:
			if rel, ok := j.rel(m[1]); ok {
				n, _ := strconv.Atoi(m[2])
				top = &frame{rel, n}
			}
		}
	}
	flush()
	frames := access
	if len(frames) == 0 {
		frames = created
	}
	if len(frames) == 0 {
		return frame{}, false
	}
	return slices.MinFunc(frames, func(a, b frame) int { return cmp.Or(strings.Compare(a.file, b.file), a.line-b.line) }), true
}

// rel makes the file of a stack frame relative to the module. A build with -trimpath names a frame by module path
// instead of by directory. Code under vendor/ is not the module's.
func (j *testJudge) rel(file string) (string, bool) {
	for _, root := range j.roots {
		if rest, ok := strings.CutPrefix(file, root+string(filepath.Separator)); ok {
			rest = filepath.ToSlash(rest)
			return rest, !strings.HasPrefix(rest, "vendor/")
		}
	}
	if rest, ok := strings.CutPrefix(file, j.module+"/"); ok && j.module != "" {
		if _, err := os.Stat(filepath.Join(j.root, filepath.FromSlash(rest))); err == nil {
			return rest, !strings.HasPrefix(rest, "vendor/")
		}
	}
	return "", false
}

// sourceLine returns line (1-based) of file, or "" when it cannot be read.
func sourceLine(root, file string, line int) string {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return ""
	}
	lines := strings.Split(string(data), "\n")
	if line < 1 || line > len(lines) {
		return ""
	}
	return lines[line-1]
}

// testFunc finds the top-level function that test runs ("TestX/case" belongs to TestX) in the _test.go files of dir.
func testFunc(root, dir, test string) (string, int) {
	name, _, _ := strings.Cut(test, "/")
	entries, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		file := path.Join(dir, e.Name())
		fset := token.NewFileSet()
		f, _ := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(file)), nil, parser.SkipObjectResolution)
		if f == nil {
			continue
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
				return file, fset.Position(fn.Pos()).Line
			}
		}
	}
	return "", 0
}
