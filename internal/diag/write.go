package diag

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// WriteJSON prints the report as indented JSON that follows schemas/diagnostic.schema.json.
func WriteJSON(w io.Writer, r *Report) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "\t")
	return enc.Encode(r)
}

func where(d Diagnostic) string {
	if d.Location == nil {
		return ""
	}
	s := d.Location.File
	if d.Location.Line > 0 {
		s += fmt.Sprintf(":%d", d.Location.Line)
		if d.Location.Column > 0 {
			s += fmt.Sprintf(":%d", d.Location.Column)
		}
	}
	if d.Location.Symbol != "" && d.Location.Symbol != d.Location.File {
		s += " (" + d.Location.Symbol + ")"
	}
	return s
}

// WriteTerminal prints one line per validator problem and per diagnostic, then a summary.
func WriteTerminal(w io.Writer, r *Report) error {
	var b strings.Builder
	for _, v := range r.Validators {
		if v.Status == Error || v.Status == Skipped {
			fmt.Fprintf(&b, "%-9s validator %s: %s\n", v.Status, v.ID, v.Message)
		}
	}
	counts := map[Status]int{}
	for _, d := range r.Diagnostics {
		counts[d.Status]++
		fmt.Fprintf(&b, "%-9s %s %s", d.Status, d.RuleID, d.Message)
		if at := where(d); at != "" {
			b.WriteString("\n          " + at)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "%d diagnostics: %d FAIL, %d UNKNOWN, %d ERROR, %d PASS\n",
		len(r.Diagnostics), counts[Fail], counts[Unknown], counts[Error], counts[Pass])
	_, err := io.WriteString(w, b.String())
	return err
}

// WriteMarkdown prints a summary line, one line per validator, and one table row per diagnostic.
func WriteMarkdown(w io.Writer, r *Report) error {
	counts := map[Status]int{}
	for _, d := range r.Diagnostics {
		counts[d.Status]++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Goraph diagnostics\n\n%d PASS, %d FAIL, %d UNKNOWN, %d ERROR. Verified rules are not proof that the program is correct.\n\n",
		counts[Pass], counts[Fail], counts[Unknown], counts[Error])
	for _, v := range r.Validators {
		fmt.Fprintf(&b, "- Validator `%s`: %s", v.ID, v.Status)
		if v.Message != "" {
			b.WriteString(", " + strings.Join(strings.Fields(v.Message), " "))
		}
		b.WriteString("\n")
	}
	if len(r.Validators) > 0 {
		b.WriteString("\n")
	}
	b.WriteString("| Status | Rule | Severity | Location | Message |\n|---|---|---|---|---|\n")
	for _, d := range r.Diagnostics {
		fmt.Fprintf(&b, "| %s | %s | %s | `%s` | %s |\n", d.Status, d.RuleID, d.Severity, where(d), strings.ReplaceAll(d.Message, "|", `\|`))
	}
	_, err := io.WriteString(w, b.String())
	return err
}
