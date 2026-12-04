package lint

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func run(t *testing.T, leaf []string, pkgs ...string) {
	t.Helper()
	a, err := NewAnalyzer(leaf)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	analysistest.Run(t, dir, a, pkgs...)
}

func TestDefaultLeafPackages(t *testing.T) {
	const app = "example.com/app/internal/"
	run(t, nil,
		app+"statevar/commands",   // package-level vars, single and grouped
		app+"queryvar/queries",    // queries are leaves too
		app+"initfn/commands",     // init function
		app+"linkname/commands",   // //go:linkname
		app+"pkgconst/commands",   // consts are fine
		app+"localvar/commands",   // local vars are fine
		app+"initmethod/commands", // a method named init is fine
		app+"nonleaf/domain",      // not a leaf: init and vars allowed
		app+"gen/commands",        // generated file skipped
		app+"withtest/commands",   // _test.go skipped
	)
}

func TestCustomLeafPackages(t *testing.T) {
	run(t, []string{`/custom/leafy$`}, "example.com/app/internal/custom/leafy")
}

func TestInvalidLeafPackages(t *testing.T) {
	if _, err := New(map[string]any{"leaf_packages": []string{"("}}); err == nil {
		t.Fatal("want an error for an invalid regex")
	}
	if _, err := New(map[string]any{"leaf_package": []string{"x"}}); err == nil {
		t.Fatal("want an error for an unknown setting")
	}
}
