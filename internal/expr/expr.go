// Package expr compiles the CEL subset of ADR 0004 into Go expressions.
//
// Supported: int, bool and string literals, field selection, ==, !=, <, <=, >, >=, &&, || and !.
// Everything else is rejected with its column.
package expr

import (
	"fmt"
	"strconv"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/operators"
	"cel.dev/cel-go/common/types"

	"github.com/tung-dnt/goraph/internal/ir"
)

// Var is a name visible to an expression.
type Var struct {
	Go   string // Go expression the name compiles to
	Type string // scalar name or record ID
}

// Scope resolves names and record types.
type Scope struct {
	Vars    map[string]Var
	Program *ir.Program
}

// Error reports a problem at a 1-based column of the expression source.
type Error struct {
	Col int
	Msg string
}

func (e *Error) Error() string { return e.Msg }

var env = func() *cel.Env {
	e, err := cel.NewEnv(cel.ClearMacros())
	if err != nil {
		panic(err)
	}
	return e
}()

// Compile type-checks src in scope and returns the Go expression and its type.
func Compile(src string, scope Scope) (string, string, error) {
	parsed, iss := env.Parse(src)
	if iss.Err() != nil {
		col := 1
		if errs := iss.Errors(); len(errs) > 0 {
			col = errs[0].Location.Column() + 1
		}
		return "", "", &Error{col, "invalid expression: " + iss.Errors()[0].Message}
	}
	native := parsed.NativeRep()
	c := compiler{scope: scope, info: native.SourceInfo()}
	return c.compile(native.Expr(), 0)
}

type compiler struct {
	scope Scope
	info  *ast.SourceInfo
}

func (c compiler) fail(e ast.Expr, format string, args ...any) (string, string, error) {
	return "", "", &Error{c.info.GetStartLocation(e.ID()).Column() + 1, fmt.Sprintf(format, args...)}
}

var binary = map[string]string{
	operators.Equals: "==", operators.NotEquals: "!=",
	operators.Less: "<", operators.LessEquals: "<=", operators.Greater: ">", operators.GreaterEquals: ">=",
	operators.LogicalAnd: "&&", operators.LogicalOr: "||",
}

// prec is Go operator precedence; a child of lower precedence than its parent gets parentheses.
var prec = map[string]int{"||": 1, "&&": 2, "==": 3, "!=": 3, "<": 3, "<=": 3, ">": 3, ">=": 3}

func (c compiler) compile(e ast.Expr, parent int) (string, string, error) {
	switch e.Kind() {
	case ast.LiteralKind:
		switch v := e.AsLiteral().(type) {
		case types.Int:
			return strconv.FormatInt(int64(v), 10), "int", nil
		case types.Bool:
			return strconv.FormatBool(bool(v)), "bool", nil
		case types.String:
			return strconv.Quote(string(v)), "string", nil
		}
		return c.fail(e, "unsupported literal %v", e.AsLiteral())
	case ast.IdentKind:
		v, ok := c.scope.Vars[e.AsIdent()]
		if !ok {
			return c.fail(e, "unknown name %q", e.AsIdent())
		}
		return v.Go, v.Type, nil
	case ast.SelectKind:
		sel := e.AsSelect()
		if sel.IsTestOnly() {
			return c.fail(e, "has() is not supported")
		}
		goExpr, typ, err := c.compile(sel.Operand(), 9)
		if err != nil {
			return "", "", err
		}
		rec, ok := c.scope.Program.Record(ir.ID(typ))
		if !ok {
			return c.fail(e, "cannot select %q from %s", sel.FieldName(), typ)
		}
		ft, ok := rec.FieldType(sel.FieldName())
		if !ok {
			return c.fail(e, "unknown field %q on %s", sel.FieldName(), typ)
		}
		return goExpr + "." + ir.Pascal(sel.FieldName()), ft, nil
	case ast.CallKind:
		call := e.AsCall()
		fn := call.FunctionName()
		if fn == operators.LogicalNot && !call.IsMemberFunction() && len(call.Args()) == 1 {
			x, t, err := c.compile(call.Args()[0], 9)
			if err != nil {
				return "", "", err
			}
			if t != "bool" {
				return c.fail(e, "! needs bool, got %s", t)
			}
			return "!" + x, "bool", nil
		}
		op, ok := binary[fn]
		if !ok || call.IsMemberFunction() || len(call.Args()) != 2 {
			return c.fail(e, "unsupported operation %s", fn)
		}
		p := prec[op]
		l, lt, err := c.compile(call.Args()[0], p)
		if err != nil {
			return "", "", err
		}
		r, rt, err := c.compile(call.Args()[1], p+1)
		if err != nil {
			return "", "", err
		}
		if err := checkOperands(op, lt, rt); err != "" {
			return c.fail(e, "%s", err)
		}
		out := l + " " + op + " " + r
		if p < parent {
			out = "(" + out + ")"
		}
		return out, "bool", nil
	}
	return c.fail(e, "unsupported expression")
}

func checkOperands(op, lt, rt string) string {
	if lt != rt {
		return fmt.Sprintf("%s needs operands of one type, got %s and %s", op, lt, rt)
	}
	switch op {
	case "&&", "||":
		if lt != "bool" {
			return fmt.Sprintf("%s needs bool, got %s", op, lt)
		}
	case "==", "!=":
		if !ir.IsScalar(lt) || lt == "time" {
			return fmt.Sprintf("%s cannot compare %s", op, lt)
		}
	default:
		if lt != "int" && lt != "string" {
			return fmt.Sprintf("%s cannot order %s", op, lt)
		}
	}
	return ""
}
