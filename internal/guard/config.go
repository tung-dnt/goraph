// Package guard runs standalone Go guardrails on a repository and reports diagnostics. It imports nothing from
// the compiler (ADR 0010).
package guard

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/rules"
	"github.com/tung-dnt/goraph/internal/yamlx"
)

// ConfigFile is the repository-relative path of the guard configuration.
const ConfigFile = ".goraph/guard.yaml"

// ConfigError is a configuration problem: exit 2 (ADR 0012).
type ConfigError struct{ Msg string }

func (e *ConfigError) Error() string { return e.Msg }

func configErr(format string, args ...any) error { return &ConfigError{fmt.Sprintf(format, args...)} }

// Config is .goraph/guard.yaml, schemas/guard.schema.json. Keys the schema defines for later milestones are
// decoded so that a valid file never fails on an unknown key, and rejected with the milestone that adds them.
type Config struct {
	Version            int                     `yaml:"version"`
	Profiles           []string                `yaml:"profiles"`
	OrganizationPolicy string                  `yaml:"organization_policy"`
	Modules            []string                `yaml:"modules"`
	Architecture       map[string]any          `yaml:"architecture"`
	Rules              map[string]RuleOverride `yaml:"rules"`
	Tools              Tools                   `yaml:"tools"`
	Baseline           map[string]any          `yaml:"baseline"`
	Exceptions         string                  `yaml:"exceptions"`
	Timeouts           Timeouts                `yaml:"timeouts"`
	Agent              map[string]any          `yaml:"agent"`

	validatorTimeout time.Duration
}

// RuleOverride changes one rule for this repository.
type RuleOverride struct {
	Enabled  *bool         `yaml:"enabled"`
	Severity diag.Severity `yaml:"severity"`
	Tiers    []string      `yaml:"tiers"`
}

// Tools locates the tool pins and the repository's own golangci-lint configuration.
type Tools struct {
	Lock               string `yaml:"lock"`
	GolangciLintConfig string `yaml:"golangci_lint_config"`
}

// Timeouts bound each validator and the whole run.
type Timeouts struct {
	Validator string `yaml:"validator"`
	Total     string `yaml:"total"`
}

// LoadConfig reads root/.goraph/guard.yaml; without the file the go-standard profile applies.
func LoadConfig(root string) (*Config, error) {
	cfg := &Config{Version: 1, Profiles: []string{"go-standard"}}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ConfigFile)))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		cfg = &Config{}
		if err := yamlx.LoadFile(ConfigFile, data, cfg); err != nil {
			return nil, &ConfigError{err.Error()}
		}
	}
	return cfg, cfg.validate()
}

func (c *Config) validate() error {
	if c.Version != 1 {
		return configErr("%s: version must be 1, got %d", ConfigFile, c.Version)
	}
	if len(c.Profiles) != 1 || c.Profiles[0] != "go-standard" {
		// shortcut: V1 resolves only go-standard; the other profiles of the schema arrive with V2 (layout) to V6 (database).
		return configErr("%s: profiles %v: this version resolves only [go-standard]", ConfigFile, c.Profiles)
	}
	later := []struct {
		key string
		set bool
	}{
		{"organization_policy (V5)", c.OrganizationPolicy != ""}, {"modules (V8)", len(c.Modules) > 0},
		{"architecture (V2)", c.Architecture != nil}, {"baseline (V5)", c.Baseline != nil},
		{"exceptions (V5)", c.Exceptions != ""}, {"agent (V5)", c.Agent != nil}, {"timeouts.total (V5)", c.Timeouts.Total != ""},
	}
	for _, l := range later {
		if l.set {
			return configErr("%s: %s is not supported by this version yet", ConfigFile, l.key)
		}
	}
	reg, err := rules.Load()
	if err != nil {
		return err
	}
	for id, o := range c.Rules {
		if _, ok := find(reg, id); !ok {
			return configErr("%s: rules: unknown rule %s", ConfigFile, id)
		}
		if len(o.Tiers) > 0 {
			return configErr("%s: rules.%s.tiers: per-rule tier overrides arrive with V5; choose the tier with goraph guard check --tier", ConfigFile, id)
		}
		switch o.Severity {
		case "", diag.SevError, diag.SevWarning, diag.SevInfo:
		default:
			return configErr("%s: rules.%s.severity: %q is not error, warning or info", ConfigFile, id, o.Severity)
		}
	}
	c.validatorTimeout = 10 * time.Minute
	if c.Timeouts.Validator != "" {
		d, err := time.ParseDuration(c.Timeouts.Validator)
		if err != nil || d <= 0 {
			return configErr("%s: timeouts.validator: %q is not a duration such as 10m", ConfigFile, c.Timeouts.Validator)
		}
		c.validatorTimeout = d
	}
	return nil
}

func find(reg *rules.Registry, id string) (rules.Rule, bool) {
	for _, r := range reg.Rules {
		if r.ID == id {
			return r, true
		}
	}
	return rules.Rule{}, false
}

// apply returns the rule's severity after overrides, and false when the repository disabled it.
func (c *Config) apply(r rules.Rule) (diag.Severity, bool) {
	o := c.Rules[r.ID]
	if o.Enabled != nil && !*o.Enabled {
		return "", false
	}
	if o.Severity != "" {
		return o.Severity, true
	}
	return r.Severity, true
}
