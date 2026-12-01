// Package yamlx decodes YAML strictly: unknown and duplicate keys are errors that keep their line.
package yamlx

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Options are the strict decoding options every Goraph file uses.
var Options = []yaml.Option{yaml.WithKnownFields(), yaml.WithUniqueKeys()}

// LineError is one decoding problem; Line is 1 when the decoder gave none.
type LineError struct {
	Line int
	Msg  string
}

// Load decodes data into out strictly.
func Load(data []byte, out any) error { return yaml.Load(data, out, Options...) }

// Lines splits a yaml error into one entry per problem, keeping the line the decoder reports.
func Lines(err error) []LineError {
	var out []LineError
	for _, line := range strings.Split(err.Error(), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "yaml:"))
		line = strings.TrimSpace(strings.TrimPrefix(line, "construct errors:"))
		if line == "" || strings.HasPrefix(line, "unmarshal errors") {
			continue
		}
		var n int
		if _, scanErr := fmt.Sscanf(line, "line %d:", &n); scanErr == nil {
			_, msg, _ := strings.Cut(line, ":")
			out = append(out, LineError{n, strings.TrimSpace(msg)})
			continue
		}
		out = append(out, LineError{1, line})
	}
	return out
}

// LoadFile decodes data strictly and reports every problem as "file:line: message".
func LoadFile(file string, data []byte, out any) error {
	err := Load(data, out)
	if err == nil {
		return nil
	}
	var msgs []string
	for _, e := range Lines(err) {
		msgs = append(msgs, fmt.Sprintf("%s:%d: %s", file, e.Line, e.Msg))
	}
	return fmt.Errorf("%s", strings.Join(msgs, "\n"))
}
