package main

import (
	"flag"
	"fmt"
	"io"
	"runtime/debug"

	"github.com/tung-dnt/goraph/internal/scaffold"
	"github.com/tung-dnt/goraph/internal/workspace"
)

// initWorkspace runs "goraph init": clone the template, then write the empty workspace's .goraph files.
func initWorkspace(args []string, stderr io.Writer) int {
	fl := flag.NewFlagSet("init", flag.ContinueOnError)
	fl.SetOutput(stderr)
	template := fl.String("template", scaffold.DefaultTemplate, "git URL or path of the Lean Go template")
	ref := fl.String("ref", "", "template branch or tag (default: its default branch)")
	version := fl.String("goraph-version", selfVersion(), `goraph version to pin as a Go tool; "" skips it`)
	if err := fl.Parse(args); err != nil || fl.NArg() != 2 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	dir := fl.Arg(1)
	opts := scaffold.Options{Module: fl.Arg(0), Dir: dir, Template: *template, Ref: *ref, GoraphVersion: *version}
	if err := scaffold.Init(opts); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	_, plan, err := workspace.Plan(dir)
	if err == nil {
		err = workspace.Write(dir, plan)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// selfVersion is the module version of this binary, or "latest" for a local build.
func selfVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "latest"
}
