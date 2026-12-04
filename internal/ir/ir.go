// Package ir holds the typed, resolved, versioned program that the compiler builds from specs.
package ir

import (
	"bytes"
	"encoding/json"
	"slices"
)

// Schema is the IR version written to .goraph/ir.json.
const Schema = "goraph.ir/v1"

// Failed is the state a workflow fails to; it is implicit in every workflow.
const Failed = "failed"

// ID is a stable dotted identifier such as "hrm.leave.approve".
type ID string

// StepID names a step inside one operation.
type StepID string

// Program is the whole resolved workspace.
type Program struct {
	Schema     string      `json:"schema"`
	Module     string      `json:"module"`
	Features   []Feature   `json:"features"`
	Records    []Record    `json:"records"`
	Errors     []Error     `json:"errors"`
	Leaves     []Leaf      `json:"leaves"`
	Operations []Operation `json:"operations"`
	// Workflows is omitted when empty, so a program without one keeps its canonical bytes.
	Workflows []Workflow `json:"workflows,omitempty"`
}

// Feature groups operations under one owner and domain.
type Feature struct {
	ID         ID       `json:"id"`
	Owner      string   `json:"owner"`
	Domain     string   `json:"domain"`
	Operations []ID     `json:"operations"`
	Acceptance []string `json:"acceptance"` // test files, relative to the workspace root
}

// Record is a value type: an input, an output, or an entity.
type Record struct {
	ID     ID      `json:"id"`
	Fields []Field `json:"fields"`
}

// Field is one record field. Type is a scalar name (string, bool, int, uuid, time) or a record ID.
type Field struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Error is a declared business error; it becomes a domain sentinel.
type Error struct {
	ID      ID     `json:"id"`
	Message string `json:"message"`
}

// LeafKind says whether a leaf or operation mutates state.
type LeafKind string

// Leaf and operation kinds.
const (
	LeafCommand LeafKind = "command"
	LeafQuery   LeafKind = "query"
)

// Package is the package of a domain that holds the leaves and the operations of this kind, which share one layer.
func (k LeafKind) Package() string {
	if k == LeafQuery {
		return "queries"
	}
	return "commands"
}

// Leaf is a hand-written function with a signature fixed by the IR.
type Leaf struct {
	ID     ID       `json:"id"`
	Kind   LeafKind `json:"kind"`
	Input  ID       `json:"input"`
	Output ID       `json:"output"`
	Errors []ID     `json:"errors"`
	// Repository leaves take ctx and *db.Queries before their input.
	Repository bool `json:"repository,omitempty"`
}

// Workflow is a leanflow state machine whose entities carry the record Entity. Idle states wait for an event, final
// states end it, and every other state is transient; the failed state is implicit.
type Workflow struct {
	ID          ID           `json:"id"`
	Entity      ID           `json:"entity"`
	Initial     string       `json:"initial"`
	Idle        []string     `json:"idle"`
	Final       []string     `json:"final"`
	Transitions []Transition `json:"transitions"`
}

// Transition is one edge: Event names an edge out of an idle state, When guards one out of a transient state.
type Transition struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Event string `json:"event,omitempty"`
	When  string `json:"when,omitempty"`
}

// Operation is a processing tree that the compiler writes in full, as a file of the package of its kind.
type Operation struct {
	ID         ID       `json:"id"`
	Kind       LeafKind `json:"kind"`
	Input      ID       `json:"input"`
	Output     ID       `json:"output"`
	Errors     []ID     `json:"errors"`
	Permission string   `json:"permission"`
	Entry      StepID   `json:"entry"`
	Steps      []Step   `json:"steps"`
}

// Step is sealed: each kind holds only the fields it uses.
type Step interface {
	StepID() StepID
	step()
}

// Authorize requires a permission, then continues to Next.
type Authorize struct {
	ID, Next   StepID
	Permission string
}

// Condition branches on a boolean expression.
type Condition struct {
	ID              StepID
	Expr            string
	OnTrue, OnFalse StepID
}

// Call binds every field of the leaf input once; Bind is sorted by field.
type Call struct {
	ID, Next StepID
	Leaf     ID
	Bind     []Binding
}

// Binding sets one field of a leaf input from an expression.
type Binding struct {
	Field string `json:"field"`
	Expr  string `json:"expr"`
}

// Return ends the operation with the value of an expression.
type Return struct {
	ID    StepID
	Value string
}

// Fail ends the operation with a declared error.
type Fail struct {
	ID    StepID
	Error ID
}

// StepID implements Step.
func (s Authorize) StepID() StepID { return s.ID }

// StepID implements Step.
func (s Condition) StepID() StepID { return s.ID }

// StepID implements Step.
func (s Call) StepID() StepID { return s.ID }

// StepID implements Step.
func (s Return) StepID() StepID { return s.ID }

// StepID implements Step.
func (s Fail) StepID() StepID { return s.ID }

func (Authorize) step() {}
func (Condition) step() {}
func (Call) step()      {}
func (Return) step()    {}
func (Fail) step()      {}

// MarshalJSON writes the step with its kind tag.
func (s Authorize) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind       string `json:"kind"`
		ID         StepID `json:"id"`
		Next       StepID `json:"next"`
		Permission string `json:"permission"`
	}{"authorize", s.ID, s.Next, s.Permission})
}

// MarshalJSON writes the step with its kind tag.
func (s Condition) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind    string `json:"kind"`
		ID      StepID `json:"id"`
		Expr    string `json:"expr"`
		OnTrue  StepID `json:"on_true"`
		OnFalse StepID `json:"on_false"`
	}{"condition", s.ID, s.Expr, s.OnTrue, s.OnFalse})
}

// MarshalJSON writes the step with its kind tag.
func (s Call) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind string    `json:"kind"`
		ID   StepID    `json:"id"`
		Leaf ID        `json:"leaf"`
		Bind []Binding `json:"bind"`
		Next StepID    `json:"next"`
	}{"call", s.ID, s.Leaf, s.Bind, s.Next})
}

// MarshalJSON writes the step with its kind tag.
func (s Return) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind  string `json:"kind"`
		ID    StepID `json:"id"`
		Value string `json:"value"`
	}{"return", s.ID, s.Value})
}

// MarshalJSON writes the step with its kind tag.
func (s Fail) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind  string `json:"kind"`
		ID    StepID `json:"id"`
		Error ID     `json:"error"`
	}{"fail", s.ID, s.Error})
}

// Canonical returns the byte-stable JSON encoding of p.
func Canonical(p *Program) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "\t")
	if err := enc.Encode(p); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Domains are the domains of the features, sorted.
func (p *Program) Domains() []string {
	var ds []string
	for _, f := range p.Features {
		ds = append(ds, f.Domain)
	}
	slices.Sort(ds)
	return slices.Compact(ds)
}

// Record finds a record by ID.
func (p *Program) Record(id ID) (Record, bool) {
	return find(p.Records, id, func(r Record) ID { return r.ID })
}

// Leaf finds a leaf by ID.
func (p *Program) Leaf(id ID) (Leaf, bool) {
	// Error finds an error by ID.
	return find(p.Leaves, id, func(l Leaf) ID { return l.ID })
}
func (p *Program) Error(id ID) (Error, bool) {
	return find(p.Errors, id, func(e Error) ID { return e.ID })
}

func find[T any](xs []T, id ID, key func(T) ID) (T, bool) {
	for _, x := range xs {
		if key(x) == id {
			return x, true
		}
	}
	var zero T
	return zero, false
}

// FieldType returns the type of field name in record r.
func (r Record) FieldType(name string) (string, bool) {
	for _, f := range r.Fields {
		if f.Name == name {
			return f.Type, true
		}
	}
	return "", false
}

// IsScalar reports whether t names a built-in scalar type.
func IsScalar(t string) bool {
	switch t {
	case "string", "bool", "int", "uuid", "time":
		return true
	}
	return false
}
