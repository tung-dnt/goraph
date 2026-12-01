# ADR 0004: Guards and bindings use a CEL subset, compiled to Go

- Status: Accepted
- Date: 2026-12-01

## Context

Proposal 02 asks for a restricted, typed expression language and names CEL as a candidate. Proposal 01 says production runs ordinary code without a mandatory graph interpreter.

## Decision

- The compiler parses and type-checks expressions with `cel.dev/cel-go` (v0.33.4 on 2026-12-01), against variable types built from IR records.
- The compiler walks the checked AST through `NavigableExpr` and emits a Go expression. The generated code does not import `cel-go`. `cjermain/protoc-gen-pydantic` uses the same approach to emit Python ([prior art](../design/prior-art.md#cel)).
- Version 1 supports literals, field selection, comparison, `&&`, `||`, and `!`. Every other construct fails with its source span. That includes arithmetic, macros, comprehensions, function calls, lists, maps, and string concatenation. Arithmetic belongs in leaves.
- A differential test evaluates each supported construct with `cel-go` `Program.Eval` and with the generated Go code on the same inputs, and requires the same result.

## Consequences

- CEL and Go differ at the edges. CEL reports an error on `int` overflow and on division by zero, and Go wraps around or panics. Arithmetic stays out of the subset until the differential test covers those cases ([risk R5](../design/risks.md)).
- Guards that need computation call a query leaf first, and the condition compares its output.
