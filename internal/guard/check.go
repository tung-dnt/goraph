package guard

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/rules"
)

// Execution tiers (proposal v3 §14). A rule runs in the tiers its catalog entry lists.
const (
	TierCommit = "commit"
	TierCI     = "ci"
)

// Options selects what Check runs.
type Options struct {
	// Tier is TierCommit, the default, or TierCI.
	Tier string
}

// validator is one tool run. It runs when an implemented, enabled rule that engine detects lists the selected tier.
type validator struct {
	engine string
	run    func(ctx context.Context, root string, cfg *Config, reg *rules.Registry, rep *diag.Report) error
}

var validators = []validator{
	{"golangci-lint", runGolangci},
	{"go-test", runGoTest},
}

func (v validator) runsIn(reg *rules.Registry, cfg *Config, tier string) bool {
	return slices.ContainsFunc(reg.Rules, func(r rules.Rule) bool {
		_, enabled := cfg.apply(r)
		return enabled && r.Status == "implemented" && r.Detector.Engine == v.engine && slices.Contains(r.Execution.Tiers, tier)
	})
}

// Check runs the guard validators of the selected tier on the module at root. It changes nothing in the repository.
// A *ConfigError means exit 2; tool failures are ERROR validators inside the report.
func Check(ctx context.Context, root, version string, opts Options) (*diag.Report, error) {
	tier := cmp.Or(opts.Tier, TierCommit)
	if tier != TierCommit && tier != TierCI {
		return nil, configErr("tier %q: want %s or %s", tier, TierCommit, TierCI)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		// shortcut: one module at the repository root; go.work and nested modules arrive with V8.
		return nil, configErr("%s has no go.mod: this version validates one module at the repository root", root)
	}
	cfg, err := LoadConfig(root)
	if err != nil {
		return nil, err
	}
	reg, err := rules.Load()
	if err != nil {
		return nil, err
	}
	rep := diag.NewReport(version)
	for _, v := range validators {
		if !v.runsIn(reg, cfg, tier) {
			continue
		}
		if err := v.run(ctx, root, cfg, reg, rep); err != nil {
			return nil, err
		}
	}
	rep.Sort()
	return rep, nil
}

// goMod is the part of "go mod edit -json" that the validators read.
type goMod struct {
	Module  struct{ Path string }
	Require []modRequire
	Tool    []struct{ Path string }
}

type modRequire struct {
	Path     string
	Indirect bool
}

// requiresDirectly reports whether the module lists path as a requirement of its own, not as an indirect one.
func (m *goMod) requiresDirectly(path string) bool {
	return slices.ContainsFunc(m.Require, func(r modRequire) bool { return r.Path == path && !r.Indirect })
}

func readGoMod(ctx context.Context, root string) (*goMod, error) {
	cmd := exec.CommandContext(ctx, "go", "mod", "edit", "-json")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go mod edit -json in %s: %w", root, err)
	}
	var mod goMod
	if err := json.Unmarshal(out, &mod); err != nil {
		return nil, fmt.Errorf("go mod edit -json in %s: %w", root, err)
	}
	return &mod, nil
}
