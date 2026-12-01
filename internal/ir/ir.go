// Package ir holds the typed, resolved, versioned program that the compiler builds from specs.
package ir

import (
	"bytes"
	"encoding/json"
)

const Schema = "goraph.ir/v1"

// ID is a stable dotted identifier such as "hrm.leave.approve".
type ID string

// StepID names a step inside one operation.
type StepID string

type Program struct {
	Schema     string      `json:"schema"`
	Module     string      `json:"module"`
	Features   []Feature   `json:"features"`
	Records    []Record    `json:"records"`
	Errors     []Error     `json:"errors"`
	Leaves     []Leaf      `json:"leaves"`
	Operations []Operation `json:"operations"`
}

type Feature struct {
	ID         ID       `json:"id"`
	Owner      string   `json:"owner"`
	Domain     string   `json:"domain"`
	Operations []ID     `json:"operations"`
	Acceptance []string `json:"acceptance"`
}

type Record struct {
	ID     ID      `json:"id"`
	Fields []Field `json:"fields"`
}

// Field.Type is a scalar name (string, bool, int, uuid, time) or a record ID.
type Field struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type Error struct {
	ID      ID     `json:"id"`
	Message string `json:"message"`
}

type LeafKind string

const (
	LeafCommand LeafKind = "command"
	LeafQuery   LeafKind = "query"
)

type Leaf struct {
	ID     ID       `json:"id"`
	Kind   LeafKind `json:"kind"`
	Input  ID       `json:"input"`
	Output ID       `json:"output"`
	Errors []ID     `json:"errors"`
}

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

type Authorize struct {
	ID, Next   StepID
	Permission string
}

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

type Binding struct {
	Field string `json:"field"`
	Expr  string `json:"expr"`
}

type Return struct {
	ID    StepID
	Value string
}

type Fail struct {
	ID    StepID
	Error ID
}

func (s Authorize) StepID() StepID { return s.ID }
func (s Condition) StepID() StepID { return s.ID }
func (s Call) StepID() StepID      { return s.ID }
func (s Return) StepID() StepID    { return s.ID }
func (s Fail) StepID() StepID      { return s.ID }

func (Authorize) step() {}
func (Condition) step() {}
func (Call) step()      {}
func (Return) step()    {}
func (Fail) step()      {}

func (s Authorize) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind       string `json:"kind"`
		ID         StepID `json:"id"`
		Next       StepID `json:"next"`
		Permission string `json:"permission"`
	}{"authorize", s.ID, s.Next, s.Permission})
}

func (s Condition) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind    string `json:"kind"`
		ID      StepID `json:"id"`
		Expr    string `json:"expr"`
		OnTrue  StepID `json:"on_true"`
		OnFalse StepID `json:"on_false"`
	}{"condition", s.ID, s.Expr, s.OnTrue, s.OnFalse})
}

func (s Call) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind string    `json:"kind"`
		ID   StepID    `json:"id"`
		Leaf ID        `json:"leaf"`
		Bind []Binding `json:"bind"`
		Next StepID    `json:"next"`
	}{"call", s.ID, s.Leaf, s.Bind, s.Next})
}

func (s Return) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind  string `json:"kind"`
		ID    StepID `json:"id"`
		Value string `json:"value"`
	}{"return", s.ID, s.Value})
}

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

func (p *Program) Record(id ID) (Record, bool) {
	return find(p.Records, id, func(r Record) ID { return r.ID })
}
func (p *Program) Leaf(id ID) (Leaf, bool) {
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
