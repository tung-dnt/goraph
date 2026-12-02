// Package diag is the one diagnostic model every Goraph check reports in (ADR 0011).
package diag

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
)

// SchemaVersion is the version of schemas/diagnostic.schema.json this package writes.
const SchemaVersion = 1

// Status is the outcome of one diagnostic or validator.
type Status string

// Statuses of proposal v3 §12.
const (
	Pass      Status = "PASS"
	Fail      Status = "FAIL"
	Unknown   Status = "UNKNOWN"
	Skipped   Status = "SKIPPED"
	Exempt    Status = "EXEMPT"
	Baselined Status = "BASELINED"
	Error     Status = "ERROR"
)

// Severity says whether a failing diagnostic blocks: only error does.
type Severity string

// Severities.
const (
	SevError   Severity = "error"
	SevWarning Severity = "warning"
	SevInfo    Severity = "info"
)

// Location points at source; File is slash-separated and relative to the repository root.
type Location struct {
	File   string `json:"file"`
	Line   int    `json:"line,omitempty"`
	Column int    `json:"column,omitempty"`
	Symbol string `json:"symbol,omitempty"`
}

// Evidence names the detector and what it saw.
type Evidence struct {
	Detector   string   `json:"detector"`
	CallPath   []string `json:"call_path,omitempty"`
	ToolOutput string   `json:"tool_output,omitempty"`
}

// Remediation says who fixes a finding and how.
type Remediation struct {
	Strategy    string `json:"strategy"`
	Instruction string `json:"instruction,omitempty"`
}

// Diagnostic is one finding, or one passing check, of one rule.
type Diagnostic struct {
	RuleID      string       `json:"rule_id"`
	Severity    Severity     `json:"severity"`
	Status      Status       `json:"status"`
	Message     string       `json:"message"`
	Location    *Location    `json:"location,omitempty"`
	Capability  string       `json:"capability,omitempty"`
	Expected    string       `json:"expected,omitempty"`
	Actual      string       `json:"actual,omitempty"`
	Evidence    *Evidence    `json:"evidence,omitempty"`
	Remediation *Remediation `json:"remediation,omitempty"`
	Fingerprint string       `json:"fingerprint"`
}

// Validator records one tool or analyzer run, so a tool that failed is visible without findings.
type Validator struct {
	ID         string `json:"id"`
	Version    string `json:"version,omitempty"`
	Status     Status `json:"status"`
	DurationMS int64  `json:"duration_ms,omitempty"`
	Message    string `json:"message,omitempty"`
}

// Tool identifies the reporting program.
type Tool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Report is a whole run.
type Report struct {
	SchemaVersion int          `json:"schema_version"`
	Tool          Tool         `json:"tool"`
	Validators    []Validator  `json:"validators,omitempty"`
	Diagnostics   []Diagnostic `json:"diagnostics"`

	seen map[string]bool // fingerprints already added
}

// NewReport returns an empty report for the given Goraph version.
func NewReport(version string) *Report {
	return &Report{SchemaVersion: SchemaVersion, Tool: Tool{Name: "goraph", Version: version}, Diagnostics: []Diagnostic{}}
}

// Fingerprint identifies a finding independently of line numbers: rule, file, enclosing symbol, and the
// offending source text with whitespace collapsed.
func Fingerprint(ruleID, file, symbol, text string) string {
	h := sha256.New()
	for _, part := range []string{ruleID, file, symbol, strings.Join(strings.Fields(text), " ")} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Add appends d unless a diagnostic with the same fingerprint is already present.
func (r *Report) Add(d Diagnostic) {
	if r.seen == nil {
		r.seen = make(map[string]bool, len(r.Diagnostics))
		for _, x := range r.Diagnostics {
			r.seen[x.Fingerprint] = true
		}
	}
	if r.seen[d.Fingerprint] {
		return
	}
	r.seen[d.Fingerprint] = true
	r.Diagnostics = append(r.Diagnostics, d)
}

// Sort orders diagnostics by file, line, column, rule, then fingerprint, and validators by ID.
func (r *Report) Sort() {
	slices.SortStableFunc(r.Diagnostics, func(a, b Diagnostic) int {
		la, lb := loc(a), loc(b)
		if c := strings.Compare(la.File, lb.File); c != 0 {
			return c
		}
		if la.Line != lb.Line {
			return la.Line - lb.Line
		}
		if la.Column != lb.Column {
			return la.Column - lb.Column
		}
		if c := strings.Compare(a.RuleID, b.RuleID); c != 0 {
			return c
		}
		return strings.Compare(a.Fingerprint, b.Fingerprint)
	})
	slices.SortStableFunc(r.Validators, func(a, b Validator) int { return strings.Compare(a.ID, b.ID) })
}

func loc(d Diagnostic) Location {
	if d.Location == nil {
		return Location{}
	}
	return *d.Location
}

// Exit codes of ADR 0012.
const (
	ExitPass      = 0
	ExitViolation = 1
	ExitConfig    = 2
	ExitValidator = 3
)

// ExitCode resolves the report to ADR 0012's exit code: 3 when a validator or a required diagnostic is ERROR,
// else 1 when a required diagnostic is FAIL or UNKNOWN, else 0.
func (r *Report) ExitCode() int {
	code := ExitPass
	for _, v := range r.Validators {
		if v.Status == Error {
			return ExitValidator
		}
	}
	for _, d := range r.Diagnostics {
		if d.Severity != SevError {
			continue
		}
		switch d.Status {
		case Error:
			return ExitValidator
		case Fail, Unknown:
			code = ExitViolation
		}
	}
	return code
}
