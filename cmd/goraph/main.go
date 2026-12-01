// Command goraph compiles a feature graph into Go code and checks that the code still matches it.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/tung-dnt/goraph/internal/compile"
	"github.com/tung-dnt/goraph/internal/obligation"
	"github.com/tung-dnt/goraph/internal/spec"
	"github.com/tung-dnt/goraph/internal/workspace"
)

const usage = `usage: goraph [-C dir] <command>

commands:
  validate          parse, resolve, and validate specs
  generate          write protected files, missing leaves, manifest, and lock
  generate --check  compare the generation plan with disk, without writing
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("goraph", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.Usage = func() { fmt.Fprint(stderr, usage) }
	dir := fl.String("C", ".", "workspace directory")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if fl.NArg() == 0 {
		fl.Usage()
		return 2
	}
	cmd, rest := fl.Arg(0), fl.Args()[1:]

	switch cmd {
	case "validate":
		if len(rest) > 0 {
			fl.Usage()
			return 2
		}
		ws, err := spec.Load(*dir)
		if err == nil {
			_, err = compile.Compile(ws)
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	case "generate":
		gf := flag.NewFlagSet("generate", flag.ContinueOnError)
		gf.SetOutput(stderr)
		check := gf.Bool("check", false, "compare with disk instead of writing")
		if err := gf.Parse(rest); err != nil || gf.NArg() > 0 {
			return 2
		}
		plan, err := workspace.Plan(*dir)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if !*check {
			if err := workspace.Write(*dir, plan); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			return 0
		}
		obs, err := workspace.Check(*dir, plan)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := obligation.WriteText(stdout, obs); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if obligation.Blocking(obs) {
			return 1
		}
		return 0
	}
	fl.Usage()
	return 2
}
