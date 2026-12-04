// Package lint is a golangci-lint module plugin with goraph's per-package rules.
package lint

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

const defaultLeaf = `/internal/[^/]+/(commands|queries)$`

func init() {
	register.Plugin("goraph", New)
}

// Settings are the plugin settings under linters.settings.custom.goraph.settings.
type Settings struct {
	// LeafPackages are regexes matched against the package import path.
	LeafPackages []string `json:"leaf_packages"`
}

type plugin struct{ analyzer *analysis.Analyzer }

// New builds the plugin from its golangci-lint settings.
func New(settings any) (register.LinterPlugin, error) {
	s, err := register.DecodeSettings[Settings](settings)
	if err != nil {
		return nil, err
	}
	a, err := NewAnalyzer(s.LeafPackages)
	if err != nil {
		return nil, err
	}
	return plugin{a}, nil
}

func (p plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{p.analyzer}, nil
}

// Types are needed for the package import path: pass.Pkg is nil in syntax mode.
func (plugin) GetLoadMode() string { return register.LoadModeTypesInfo }

// NewAnalyzer returns leafpurity for packages matching any leaf regex; none means the default.
func NewAnalyzer(leafPackages []string) (*analysis.Analyzer, error) {
	if len(leafPackages) == 0 {
		leafPackages = []string{defaultLeaf}
	}
	res := make([]*regexp.Regexp, len(leafPackages))
	for i, expr := range leafPackages {
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil, fmt.Errorf("leaf_packages[%d]: %w", i, err)
		}
		res[i] = re
	}
	return &analysis.Analyzer{
		Name: "leafpurity",
		Doc:  "reports init functions, //go:linkname and package-level variables in leaf packages (ARC-021, CON-008)",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, re := range res {
				if re.MatchString(pass.Pkg.Path()) {
					for _, f := range pass.Files {
						if !skip(pass, f) {
							check(pass, f)
						}
					}
					break
				}
			}
			return nil, nil
		},
	}, nil
}

func skip(pass *analysis.Pass, f *ast.File) bool {
	return ast.IsGenerated(f) || strings.HasSuffix(pass.Fset.File(f.Pos()).Name(), "_test.go")
}

func check(pass *analysis.Pass, f *ast.File) {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name.Name == "init" {
				pass.Reportf(d.Pos(), "ARC-021: leaf package declares an init function")
			}
		case *ast.GenDecl:
			if d.Tok == token.VAR {
				pass.Reportf(d.Pos(), "CON-008: leaf package declares package-level variables")
			}
		}
	}
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			if strings.HasPrefix(c.Text, "//go:linkname") {
				pass.Reportf(c.Pos(), "ARC-021: leaf package uses //go:linkname")
			}
		}
	}
}
