// Package spec decodes goraph.yaml and specs/**.yaml, keeping a source position for every node.
package spec

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/tung-dnt/goraph/internal/arch"
	"github.com/tung-dnt/goraph/internal/yamlx"
)

// Pos is a source position, relative to the workspace root.
type Pos struct {
	File      string
	Line, Col int
}

func (p Pos) String() string { return fmt.Sprintf("%s:%d:%d", p.File, p.Line, p.Col) }

// Error is one spec problem at a position.
type Error struct {
	Pos Pos
	Msg string
}

func (e Error) Error() string { return e.Pos.String() + ": " + e.Msg }

// List collects errors in source order.
type List []Error

// Add records an error at p.
func (l *List) Add(p Pos, format string, args ...any) {
	*l = append(*l, Error{p, fmt.Sprintf(format, args...)})
}

// Err returns the errors sorted by position, or nil.
func (l List) Err() error {
	if len(l) == 0 {
		return nil
	}
	sort.SliceStable(l, func(i, j int) bool {
		a, b := l[i].Pos, l[j].Pos
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Col < b.Col
	})
	errs := make([]error, len(l))
	for i, e := range l {
		errs[i] = e
	}
	return errors.Join(errs...)
}

// Workspace is every decoded spec, before resolution.
type Workspace struct {
	Module     string
	Records    []Record
	Features   []Feature
	Leaves     []Leaf
	Operations []Operation
	Workflows  []Workflow

	// Architecture is the architecture: section of goraph.yaml, checked; nil when it has none.
	Architecture *arch.Section
}

// Config is goraph.yaml.
type Config struct {
	Module       string    `yaml:"module"`
	Template     Template  `yaml:"template"`
	Architecture yaml.Node `yaml:"architecture"` // what goraph generate adds to the architecture policy, see arch.Section
}

// Template records the template repository that goraph init cloned.
type Template struct {
	URL    string `yaml:"url"`
	Commit string `yaml:"commit"`
}

// Record is specs/records/<record>.yaml.
type Record struct {
	Pos    Pos     `yaml:"-"`
	ID     string  `yaml:"id"`
	Fields []Field `yaml:"fields"`
}

// Field is one record field.
type Field struct {
	Name string `yaml:"name"`
	Type string `yaml:"type"`
}

// Feature is specs/features/<feature>/feature.yaml.
type Feature struct {
	Pos        Pos        `yaml:"-"`
	Dir        string     `yaml:"-"`
	ID         string     `yaml:"id"`
	Owner      string     `yaml:"owner"`
	Domain     string     `yaml:"domain"`
	Operations []string   `yaml:"operations"`
	Errors     []ErrorDef `yaml:"errors"`
	Acceptance []string   `yaml:"acceptance"`
}

// ErrorDef declares a business error in feature.yaml.
type ErrorDef struct {
	ID      string `yaml:"id"`
	Message string `yaml:"message"`
}

// Leaf is one entry of leaves.yaml.
type Leaf struct {
	Pos    Pos      `yaml:"-"`
	ID     string   `yaml:"id"`
	Kind   string   `yaml:"kind"`
	Input  string   `yaml:"input"`
	Output string   `yaml:"output"`
	Errors []string `yaml:"errors"`
	// Repository gives the leaf the context and the sqlc queries of the workspace (gen.Repository).
	Repository bool `yaml:"repository"`
}

// Operation is specs/features/<feature>/operations/<operation>.yaml.
type Operation struct {
	Pos        Pos         `yaml:"-"`
	ID         string      `yaml:"id"`
	Kind       string      `yaml:"kind"`
	Input      string      `yaml:"input"`
	Output     string      `yaml:"output"`
	Errors     []string    `yaml:"errors"`
	Permission string      `yaml:"permission"`
	Entry      string      `yaml:"entry"`
	Steps      []Step      `yaml:"-"`
	RawSteps   []yaml.Node `yaml:"steps"`
}

// Step is one step of an operation.
type Step struct {
	Pos        Pos               `yaml:"-"`
	ValuePos   map[string]Pos    `yaml:"-"` // position of each key's value, for expressions and references
	ID         string            `yaml:"id"`
	Kind       string            `yaml:"kind"`
	Next       string            `yaml:"next"`
	Permission string            `yaml:"permission"`
	Expr       string            `yaml:"expr"`
	OnTrue     string            `yaml:"on_true"`
	OnFalse    string            `yaml:"on_false"`
	Leaf       string            `yaml:"leaf"`
	Bind       map[string]string `yaml:"bind"`
	Value      string            `yaml:"value"`
	Error      string            `yaml:"error"`
}

// At returns the position of key's value, or the step position.
func (s Step) At(key string) Pos {
	if p, ok := s.ValuePos[key]; ok {
		return p
	}
	return s.Pos
}

// Workflow is specs/features/<feature>/workflows/<workflow>.yaml: a leanflow state machine whose entities carry one
// record. A state is idle (it waits for an event), final, or transient (it moves on by itself); the failed state is
// implicit.
type Workflow struct {
	Pos            Pos          `yaml:"-"`
	ID             string       `yaml:"id"`
	Entity         string       `yaml:"entity"`
	Initial        string       `yaml:"initial"`
	Idle           []string     `yaml:"idle"`
	Final          []string     `yaml:"final"`
	Transitions    []Transition `yaml:"-"`
	RawTransitions []yaml.Node  `yaml:"transitions"`
}

// Transition is one edge of a workflow: an event names an edge out of an idle state, and when guards one out of a
// transient state.
type Transition struct {
	Pos   Pos    `yaml:"-"`
	From  string `yaml:"from"`
	To    string `yaml:"to"`
	Event string `yaml:"event"`
	When  string `yaml:"when"`
}

// Load reads goraph.yaml and every spec under root/specs. A workspace without a specs directory has no spec: it may
// hold only hand-written domains (arch.Section).
func Load(root string) (*Workspace, error) {
	var errs List
	var cfg Config
	decodeFile(root, "goraph.yaml", &cfg, &errs)
	ws := &Workspace{Module: cfg.Module}
	if cfg.Module == "" && len(errs) == 0 {
		errs.Add(Pos{File: "goraph.yaml", Line: 1, Col: 1}, "module is required")
	}

	specs := filepath.Join(root, "specs")
	err := filepath.WalkDir(specs, func(path string, d fs.DirEntry, err error) error {
		if path == specs && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || d.IsDir() || filepath.Ext(path) != ".yaml" {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		parts := strings.Split(rel, "/")
		switch {
		case len(parts) == 3 && parts[1] == "records":
			var r Record
			r.Pos = decodeFile(root, rel, &r, &errs)
			ws.Records = append(ws.Records, r)
		case len(parts) == 4 && parts[1] == "features" && parts[3] == "feature.yaml":
			var f Feature
			f.Pos = decodeFile(root, rel, &f, &errs)
			f.Dir = strings.Join(parts[:3], "/")
			ws.Features = append(ws.Features, f)
		case len(parts) == 4 && parts[1] == "features" && parts[3] == "leaves.yaml":
			var doc struct {
				Leaves []yaml.Node `yaml:"leaves"`
			}
			decodeFile(root, rel, &doc, &errs)
			for i := range doc.Leaves {
				var l Leaf
				l.Pos = decodeNode(rel, &doc.Leaves[i], &l, &errs)
				ws.Leaves = append(ws.Leaves, l)
			}
		case len(parts) == 5 && parts[1] == "features" && parts[3] == "operations":
			var o Operation
			o.Pos = decodeFile(root, rel, &o, &errs)
			for i := range o.RawSteps {
				n := &o.RawSteps[i]
				var s Step
				s.Pos = decodeNode(rel, n, &s, &errs)
				s.ValuePos = valuePositions(rel, n)
				o.Steps = append(o.Steps, s)
			}
			o.RawSteps = nil
			ws.Operations = append(ws.Operations, o)
		case len(parts) == 5 && parts[1] == "features" && parts[3] == "workflows":
			var w Workflow
			w.Pos = decodeFile(root, rel, &w, &errs)
			for i := range w.RawTransitions {
				var t Transition
				t.Pos = decodeNode(rel, &w.RawTransitions[i], &t, &errs)
				w.Transitions = append(w.Transitions, t)
			}
			w.RawTransitions = nil
			ws.Workflows = append(ws.Workflows, w)
		default:
			errs.Add(Pos{File: rel, Line: 1, Col: 1}, "spec file is not in a known location")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	archErr := ws.loadArchitecture(&cfg.Architecture)
	return ws, errors.Join(errs.Err(), archErr)
}

// loadArchitecture decodes the architecture: section strictly and checks it against the domains of the features.
// Every problem is an *arch.ConfigError (exit 2) that names goraph.yaml, the line and the key.
func (ws *Workspace) loadArchitecture(n *yaml.Node) error {
	if n.Kind == 0 || n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return nil
	}
	fail := func(line int, key, msg string) error {
		return &arch.ConfigError{Msg: fmt.Sprintf("goraph.yaml:%d: architecture%s: %s", line, key, msg)}
	}
	var sec arch.Section
	if err := n.Load(&sec, yamlx.Options...); err != nil {
		var errs []error
		for _, e := range yamlx.Lines(err) {
			errs = append(errs, fail(e.Line, "", e.Msg))
		}
		return errors.Join(errs...)
	}
	var domains []string
	for _, f := range ws.Features {
		if !slices.Contains(domains, f.Domain) {
			domains = append(domains, f.Domain)
		}
	}
	var errs []error
	for _, ke := range sec.Check(domains) {
		key := ""
		if ke.Key != "" {
			key = "." + ke.Key
		}
		errs = append(errs, fail(keyLine(n, ke.Key), key, ke.Msg))
	}
	if errs != nil {
		return errors.Join(errs...)
	}
	ws.Architecture = &sec
	return nil
}

// keyLine is the line of the key, or the sequence item, that a path such as layers.server.delegate_to[0] names under n,
// or of the deepest one on its way that exists.
func keyLine(n *yaml.Node, key string) int {
	line := n.Line
	for _, part := range strings.Split(key, ".") {
		name, idx, indexed := strings.Cut(part, "[")
		if name != "" {
			if n.Kind != yaml.MappingNode {
				break
			}
			next := (*yaml.Node)(nil)
			for i := 0; i+1 < len(n.Content); i += 2 {
				if n.Content[i].Value == name {
					next, line = n.Content[i+1], n.Content[i].Line
				}
			}
			if next == nil {
				break
			}
			n = next
		}
		if indexed {
			i, err := strconv.Atoi(strings.TrimSuffix(idx, "]"))
			if err != nil || n.Kind != yaml.SequenceNode || i >= len(n.Content) {
				break
			}
			n = n.Content[i]
			line = n.Line
		}
	}
	return line
}

func decodeFile(root, rel string, out any, errs *List) Pos {
	pos := Pos{File: rel, Line: 1, Col: 1}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		errs.Add(pos, "%v", err)
		return pos
	}
	if err := yamlx.Load(data, out); err != nil {
		addYAMLError(errs, rel, err)
	}
	return pos
}

func decodeNode(rel string, n *yaml.Node, out any, errs *List) Pos {
	pos := Pos{File: rel, Line: n.Line, Col: n.Column}
	if err := n.Load(out, yamlx.Options...); err != nil {
		addYAMLError(errs, rel, err)
	}
	return pos
}

func valuePositions(rel string, n *yaml.Node) map[string]Pos {
	m := map[string]Pos{}
	if n.Kind != yaml.MappingNode {
		return m
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		v := n.Content[i+1]
		m[n.Content[i].Value] = Pos{File: rel, Line: v.Line, Col: v.Column}
	}
	return m
}

// addYAMLError keeps the line that the yaml package reports in its message.
func addYAMLError(errs *List, rel string, err error) {
	for _, e := range yamlx.Lines(err) {
		errs.Add(Pos{File: rel, Line: e.Line, Col: 1}, "%s", e.Msg)
	}
}
