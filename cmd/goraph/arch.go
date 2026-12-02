package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/tung-dnt/goraph/internal/arch"
	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/gen"
)

var archUsage = `usage: goraph [-C dir] arch check [--profile name] [--format terminal|json]

Classifies every package of the Go module in dir into a layer and judges every import by the policy in
` + arch.File + `, changing nothing. Without that file, --profile selects a built-in policy
(` + strings.Join(arch.ProfileNames(), ", ") + `); with it, --profile is an error: write extends: in the file.
A policy lists its domains under domains: ({domain} in a layer pattern binds only those names).
Exit 0 pass, 1 violations, 2 configuration error, 3 the Go tool failed.
`

// archCmd runs "goraph arch <subcommand>".
func archCmd(dir string, args []string, stdout, stderr io.Writer) int {
	usage := func() int {
		_, _ = fmt.Fprint(stderr, archUsage)
		return diag.ExitConfig
	}
	if len(args) == 0 || args[0] != "check" {
		return usage()
	}
	fl := flag.NewFlagSet("arch check", flag.ContinueOnError)
	fl.SetOutput(stderr)
	profile := fl.String("profile", "", "built-in profile, when the module has no "+arch.File)
	format := fl.String("format", "terminal", "terminal or json")
	if err := fl.Parse(args[1:]); err != nil || fl.NArg() > 0 {
		return usage()
	}
	write := map[string]func(io.Writer, *diag.Report) error{"terminal": diag.WriteTerminal, "json": diag.WriteJSON}[*format]
	if write == nil {
		return usage()
	}

	rep, err := arch.Check(context.Background(), dir, gen.Version, arch.Options{Profile: *profile})
	var ce *arch.ConfigError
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
