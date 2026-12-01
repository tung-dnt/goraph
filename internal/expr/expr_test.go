package expr

import (
	"strings"
	"testing"

	"github.com/tung-dnt/goraph/internal/ir"
)

func scope() Scope {
	p := &ir.Program{Records: []ir.Record{{ID: "t.rec", Fields: []ir.Field{
		{Name: "n", Type: "int"}, {Name: "ok", Type: "bool"}, {Name: "s", Type: "string"}, {Name: "at", Type: "time"},
	}}}}
	return Scope{Program: p, Vars: map[string]Var{"input": {Go: "in", Type: "t.rec"}}}
}

func TestCompile(t *testing.T) {
	cases := map[string]string{
		`input.n >= 3`:                           `in.N >= 3`,
		`input.ok && input.s == "a\"b"`:          `in.Ok && in.S == "a\"b"`,
		`!(input.ok || input.n < 2) && input.ok`: `!(in.Ok || in.N < 2) && in.Ok`,
		`(input.ok && input.ok) || input.ok`:     `in.Ok && in.Ok || in.Ok`,
		`input.ok && (input.ok || input.ok)`:     `in.Ok && (in.Ok || in.Ok)`,
		`input.n != 0 == input.ok`:               `in.N != 0 == in.Ok`,
	}
	for src, want := range cases {
		got, _, err := Compile(src, scope())
		if err != nil || got != want {
			t.Errorf("Compile(%q) = %q, %v; want %q", src, got, err, want)
		}
	}
}

func TestCompileRejects(t *testing.T) {
	cases := map[string]string{
		`input.n + 1 > 2`:         "unsupported operation",
		`size(input.s) > 0`:       "unsupported operation",
		`input.s.startsWith("a")`: "unsupported operation",
		`[1, 2]`:                  "unsupported expression",
		`1.5 > 1.0`:               "unsupported literal",
		`input.at == input.at`:    "cannot compare time",
		`input.n == "1"`:          "one type",
		`input.ok < input.ok`:     "cannot order bool",
		`other.n > 1`:             `unknown name "other"`,
		`input.n.x`:               `cannot select "x"`,
		`input.n >`:               "invalid expression",
	}
	for src, want := range cases {
		_, _, err := Compile(src, scope())
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Compile(%q) error = %v, want %q", src, err, want)
		}
	}
}
