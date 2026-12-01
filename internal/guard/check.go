package guard

import (
	"context"
	"os"
	"path/filepath"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/rules"
)

// Check runs every guard validator on the module at root. It changes nothing in the repository.
// A *ConfigError means exit 2; tool failures are ERROR validators inside the report.
func Check(ctx context.Context, root, version string) (*diag.Report, error) {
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
	if err := runGolangci(ctx, root, cfg, reg, rep); err != nil {
		return nil, err
	}
	rep.Sort()
	return rep, nil
}
