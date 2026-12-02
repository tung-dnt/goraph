package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/gen"
	"github.com/tung-dnt/goraph/internal/guard"
)

const guardUsage = `usage: goraph [-C dir] guard check [--tier commit|ci] [--format terminal|json]

Runs the guardrails on the Go module in dir and changes nothing. --tier commit (the default) runs golangci-lint with
the repository's own configuration. --tier ci adds go test -race, which reports data races, goroutine leaks where the
repository uses goleak, and failing tests. Exit 0 pass, 1 violations, 2 configuration error, 3 a required validator failed.
`

// guardCmd runs "goraph guard <subcommand>".
func guardCmd(dir string, args []string, stdout, stderr io.Writer) int {
	usage := func() int {
		_, _ = fmt.Fprint(stderr, guardUsage)
		return diag.ExitConfig
	}
	if len(args) == 0 || args[0] != "check" {
		return usage()
	}
	fl := flag.NewFlagSet("guard check", flag.ContinueOnError)
	fl.SetOutput(stderr)
	format := fl.String("format", "terminal", "terminal or json")
	tier := fl.String("tier", guard.TierCommit, guard.TierCommit+" or "+guard.TierCI)
	if err := fl.Parse(args[1:]); err != nil || fl.NArg() > 0 {
		return usage()
	}
	write := map[string]func(io.Writer, *diag.Report) error{"terminal": diag.WriteTerminal, "json": diag.WriteJSON}[*format]
	if write == nil {
		return usage()
	}

	rep, err := guard.Check(context.Background(), dir, gen.Version, guard.Options{Tier: *tier})
	var ce *guard.ConfigError
	switch {
	case errors.As(err, &ce):
		_, _ = fmt.Fprintln(stderr, err)
		return diag.ExitConfig
	case err != nil:
		_, _ = fmt.Fprintln(stderr, err)
		return diag.ExitValidator
	}
	if err := write(stdout, rep); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return diag.ExitValidator
	}
	return rep.ExitCode()
}
