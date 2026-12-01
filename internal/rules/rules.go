// Package rules is the rule registry: one YAML file per rule under catalog/, following schemas/rule.schema.json.
package rules

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/yamlx"
)

//go:embed catalog/*.yaml
var catalog embed.FS

// Rule is one registry entry.
type Rule struct {
	ID          string        `yaml:"id"`
	Name        string        `yaml:"name"`
	Category    string        `yaml:"category"`
	Severity    diag.Severity `yaml:"severity"`
	Status      string        `yaml:"status"`
	Detector    Detector      `yaml:"detector"`
	Capability  string        `yaml:"capability"`
	Execution   Execution     `yaml:"execution"`
	Remediation *Remediation  `yaml:"remediation"`
	Limitations []string      `yaml:"limitations"`
	Exceptions  Exceptions    `yaml:"exceptions"`
	Fixtures    *Fixtures     `yaml:"fixtures"`
}

// Detector names the engine and analyzer that find violations of a rule.
type Detector struct {
	Engine     string `yaml:"engine"`
	Analyzer   string `yaml:"analyzer"`
	VersionPin string `yaml:"version_pin"`
}

// Execution lists the tiers a rule runs in.
type Execution struct {
	Tiers []string `yaml:"tiers"`
}

// Remediation says who fixes a violation.
type Remediation struct {
	Strategy string `yaml:"strategy"`
	Guidance string `yaml:"guidance"`
}

// Exceptions says whether and how a rule may be exempted.
type Exceptions struct {
	Allowed            bool `yaml:"allowed"`
	ApprovalRequired   bool `yaml:"approval_required"`
	ExpirationRequired bool `yaml:"expiration_required"`
}

// Fixtures name the cases that prove a detector, required for implemented rules.
type Fixtures struct {
	Positive      string `yaml:"positive"`
	Negative      string `yaml:"negative"`
	Boundary      string `yaml:"boundary"`
	FalsePositive string `yaml:"false_positive"`
}

// Registry is the loaded catalog, sorted by ID.
type Registry struct {
	Rules []Rule
}

var load = sync.OnceValues(func() (*Registry, error) { return Parse(catalog) })

// Load returns the embedded registry.
func Load() (*Registry, error) { return load() }

// Parse reads every catalog/*.yaml of fsys.
func Parse(fsys fs.FS) (*Registry, error) {
	files, err := fs.Glob(fsys, "catalog/*.yaml")
	if err != nil {
		return nil, err
	}
	r := &Registry{}
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}
		var rule Rule
		if err := yamlx.LoadFile(f, data, &rule); err != nil {
			return nil, err
		}
		if want := rule.ID + ".yaml"; path.Base(f) != want {
			return nil, fmt.Errorf("%s: rule %s must live in %s", f, rule.ID, want)
		}
		if rule.Status == "implemented" && rule.Fixtures == nil {
			return nil, fmt.Errorf("%s: an implemented rule needs fixtures", f)
		}
		r.Rules = append(r.Rules, rule)
	}
	slices.SortFunc(r.Rules, func(a, b Rule) int { return strings.Compare(a.ID, b.ID) })
	return r, nil
}

// Get returns the rule with id; a missing ID is a programming error in a detector.
func (r *Registry) Get(id string) Rule {
	i, ok := slices.BinarySearchFunc(r.Rules, id, func(x Rule, id string) int { return strings.Compare(x.ID, id) })
	if !ok {
		panic("rules: unknown rule " + id)
	}
	return r.Rules[i]
}

// ForLinter maps a golangci-lint finding to its rule: a rule whose analyzer is "<linter>/<check>" matches
// when the finding's text starts with "<check>:", one whose analyzer is "<linter>" matches the linter,
// and QUA-000 takes everything else.
func (r *Registry) ForLinter(linter, text string) Rule {
	var byLinter *Rule
	for i, rule := range r.Rules {
		if rule.Detector.Engine != "golangci-lint" {
			continue
		}
		l, check, hasCheck := strings.Cut(rule.Detector.Analyzer, "/")
		if l != linter {
			continue
		}
		if hasCheck && strings.HasPrefix(text, check+":") {
			return rule
		}
		if !hasCheck {
			byLinter = &r.Rules[i]
		}
	}
	if byLinter != nil {
		return *byLinter
	}
	return r.Get("QUA-000")
}
