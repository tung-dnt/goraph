// Command goraph compiles a feature graph into Go code and checks that the code still matches it.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/tung-dnt/goraph/internal/compile"
	"github.com/tung-dnt/goraph/internal/gen"
	"github.com/tung-dnt/goraph/internal/ir"
	"github.com/tung-dnt/goraph/internal/obligation"
	"github.com/tung-dnt/goraph/internal/spec"
	"github.com/tung-dnt/goraph/internal/verify"
	"github.com/tung-dnt/goraph/internal/workspace"
)

const usage = `usage: goraph [-C dir] <command>

commands:
  init [--template url] [--ref ref] [--goraph-version v] <module> <dir>
                                 clone the Lean Go template into dir as a new Goraph workspace
  validate                       parse, resolve, and validate specs
  generate                       write protected files, missing leaves, manifest, and lock
  generate --check               compare the generation plan with disk, without writing
  verify-implementation          check leaf signatures, placeholders, and exported names
  verify-conformance             check imports, leaf purity, and acceptance files
  report [--format markdown|json]  run every check and print all obligations

Every command except generate exits 1 when a required obligation is not PASS.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type check func(root string, p *ir.Program, plan *gen.Plan) ([]obligation.Obligation, error)

var (
	generated check = func(root string, _ *ir.Program, plan *gen.Plan) ([]obligation.Obligation, error) {
		return workspace.Check(root, plan)
	}
	implementation check = verify.Implementation
	conformance    check = func(root string, p *ir.Program, _ *gen.Plan) ([]obligation.Obligation, error) {
		return verify.Conformance(root, p)
	}
)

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
	write := obligation.WriteText
	switch {
	case cmd == "generate" && !*checkOnly:
	case cmd == "generate":
		checks = []check{generated}
	case cmd == "verify-implementation":
		checks = []check{implementation}
	case cmd == "verify-conformance":
		checks = []check{conformance}
	case cmd == "report" && (*format == "markdown" || *format == "json"):
		checks = []check{generated, implementation, conformance}
		write = obligation.WriteMarkdown
		if *format == "json" {
			write = obligation.WriteJSON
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
	var all []obligation.Obligation
	for _, c := range checks {
		obs, err := c(*dir, p, plan)
		if err != nil {
			return fail(err)
		}
		all = append(all, obs...)
	}
	obligation.Sort(all)
	if err := write(stdout, all); err != nil {
		return fail(err)
	}
	if obligation.Blocking(all) {
		return 1
	}
	return 0
}
