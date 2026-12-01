// Package obligation models checkable claims about a workspace and prints them.
package obligation

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
)

type Status string

const (
	Pass    Status = "PASS"
	Fail    Status = "FAIL"
	Unknown Status = "UNKNOWN"
)

type Severity string

const Required Severity = "required"

type Evidence struct {
	Path    string `json:"path"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

type Obligation struct {
	ID       string     `json:"id"` // "<rule>/<node>"
	Rule     string     `json:"rule"`
	Node     string     `json:"node"`
	Severity Severity   `json:"severity"`
	Status   Status     `json:"status"`
	Evidence []Evidence `json:"evidence,omitempty"`
}

// New returns a required obligation that passes unless evidence of failure is added.
func New(rule, node string, failures []Evidence) Obligation {
	o := Obligation{ID: rule + "/" + node, Rule: rule, Node: node, Severity: Required, Status: Pass, Evidence: failures}
	if len(failures) > 0 {
		o.Status = Fail
	}
	return o
}

// Blocking reports whether any required obligation is not PASS.
func Blocking(os []Obligation) bool {
	for _, o := range os {
		if o.Severity == Required && o.Status != Pass {
			return true
		}
	}
	return false
}

func Sort(os []Obligation) { sort.Slice(os, func(i, j int) bool { return os[i].ID < os[j].ID }) }

func WriteJSON(w io.Writer, os []Obligation) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "\t")
	return enc.Encode(os)
}

// WriteText prints one line per obligation and one indented line per piece of evidence.
func WriteText(w io.Writer, os []Obligation) error {
	for _, o := range os {
		if _, err := fmt.Fprintf(w, "%-7s %s\n", o.Status, o.ID); err != nil {
			return err
		}
		for _, e := range o.Evidence {
			loc := e.Path
			if e.Line > 0 {
				loc = fmt.Sprintf("%s:%d", e.Path, e.Line)
			}
			if _, err := fmt.Fprintf(w, "        %s: %s\n", loc, e.Message); err != nil {
				return err
			}
		}
	}
	return nil
}
