// Command goraph compiles a feature graph into Go code and checks that the code still matches it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/tung-dnt/goraph/internal/arch"
	"github.com/tung-dnt/goraph/internal/compile"
	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/gen"
	"github.com/tung-dnt/goraph/internal/ir"
	"github.com/tung-dnt/goraph/internal/spec"
	"github.com/tung-dnt/goraph/internal/verify"
	"github.com/tung-dnt/goraph/internal/workspace"
)

const usage = `usage: goraph [-C dir] <command>

commands:
  init [--template url] [--ref ref] [--goraph-version v] <module> <dir>
                                 clone the Lean Go template into dir as a new Goraph workspace
  validate                       parse, resolve, and validate specs
  generate                       write protected files (the architecture policy among them), missing leaves, manifest, and lock
  generate --check               compare the generation plan with disk, without writing
  verify-implementation          check leaf signatures, placeholders, and exported names
  verify-conformance             check imports and effects by the architecture policy, leaf purity, and acceptance files
  report [--format markdown|json]  run every check and print all diagnostics
  guard check [--tier commit|ci] [--format terminal|json]  run the guardrails (ci adds go test -race) on the Go module, changing nothing
  arch check [--profile name] [--format terminal|json]  classify packages into layers, judge imports and effects, changing nothing

Every command except generate exits 1 when a required diagnostic is not PASS.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// check adds what it finds to the report. An error stops the run.
type check func(root string, p *ir.Program, plan *gen.Plan, report *diag.Report) error

// findings adapts a check that returns diagnostics only.
func findings(f func(root string, p *ir.Program, plan *gen.Plan) ([]diag.Diagnostic, error)) check {
	return func(root string, p *ir.Program, plan *gen.Plan, report *diag.Report) error {
		ds, err := f(root, p, plan)
		for _, d := range ds {
			report.Add(d)
		}
		return err
	}
}

var (
	generated = findings(func(root string, _ *ir.Program, plan *gen.Plan) ([]diag.Diagnostic, error) {
		return workspace.Check(root, plan)
	})
	implementation = findings(verify.Implementation)
	conformance    = findings(func(root string, p *ir.Program, _ *gen.Plan) ([]diag.Diagnostic, error) {
		return verify.Conformance(root, p)
	})
)

// architecture judges the module by the policy that generate wrote from the IR: every import (ARC-002 and the other
// policy rules) and every effect (CON-002, ARC-005, ARC-014). The findings join the report, deduplicated by fingerprint,
// and so does the check's validator record. A workspace without features has no generated layout and no policy, just
// as verify.Conformance has nothing to read there.
func architecture(root string, p *ir.Program, _ *gen.Plan, report *diag.Report) error {
	if len(p.Features) == 0 {
		return nil
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(arch.File))); errors.Is(err, fs.ErrNotExist) {
		return &arch.ConfigError{Msg: arch.File + " is missing; run goraph generate"}
	}
	rep, err := arch.Check(context.Background(), root, gen.Version, arch.Options{})
	if err != nil {
		return err
	}
	for _, d := range rep.Diagnostics {
		report.Add(d)
	}
	report.Validators = append(report.Validators, rep.Validators...)
	return nil
}

func run(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("goraph", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.Usage = func() { _, _ = fmt.Fprint(stderr, usage) }
	dir := fl.String("C", ".", "workspace directory")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if fl.NArg() == 0 {
		fl.Usage()
		return 2
	}
	cmd := fl.Arg(0)
	if cmd == "init" {
		return initWorkspace(fl.Args()[1:], stderr)
	}
	if cmd == "guard" {
		return guardCmd(*dir, fl.Args()[1:], stdout, stderr)
	}
	if cmd == "arch" {
		return archCmd(*dir, fl.Args()[1:], stdout, stderr)
	}
	sub := flag.NewFlagSet(cmd, flag.ContinueOnError)
	sub.SetOutput(stderr)
	checkOnly := sub.Bool("check", false, "compare with disk instead of writing")
	format := sub.String("format", "markdown", "markdown or json")
	if err := sub.Parse(fl.Args()[1:]); err != nil || sub.NArg() > 0 {
		fl.Usage()
		return 2
	}
	fail := func(err error) int {
		_, _ = fmt.Fprintln(stderr, err)
		var ce *arch.ConfigError
		if errors.As(err, &ce) {
			return diag.ExitConfig
		}
		return 1
	}

	if cmd == "validate" {
		ws, err := spec.Load(*dir)
		if err == nil {
			_, err = compile.Compile(ws)
		}
		if err != nil {
			return fail(err)
		}
		return 0
	}

	var checks []check
	write := diag.WriteTerminal
	switch {
	case cmd == "generate" && !*checkOnly:
	case cmd == "generate":
		checks = []check{generated}
	case cmd == "verify-implementation":
		checks = []check{implementation}
	case cmd == "verify-conformance":
		checks = []check{conformance, architecture}
	case cmd == "report" && (*format == "markdown" || *format == "json"):
		checks = []check{generated, implementation, conformance, architecture}
		write = diag.WriteMarkdown
		if *format == "json" {
			write = diag.WriteJSON
		}
	default:
		fl.Usage()
		return 2
	}

	p, plan, err := workspace.Plan(*dir)
	if err != nil {
		return fail(err)
	}
	if checks == nil {
		if err := workspace.Write(*dir, plan); err != nil {
			return fail(err)
		}
		return 0
	}
	report := diag.NewReport(gen.Version)
	for _, c := range checks {
		if err := c(*dir, p, plan, report); err != nil {
			return fail(err)
		}
	}
	report.Sort()
	if err := write(stdout, report); err != nil {
		return fail(err)
	}
	return report.ExitCode()
}
