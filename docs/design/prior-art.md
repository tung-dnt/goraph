# Prior art and library choices

Status: researched 2026-12-01. Reference document. Versions and dates are as published on that day. Proposal 08 asks Phase 0 to study BESSER, Umple, and JHipster, and to fork one only if a spike proves lower maintenance cost.

## Modeling tools

| Tool | License | Latest release | Models | Generates | Go output |
|---|---|---|---|---|---|
| [BESSER](https://github.com/BESSER-PEARL/BESSER) | MIT | v8.10.1, 2026-11-17 | B-UML classes, state machines, OCL, BPMN, deployment | FastAPI, Django, Spring Boot, SQLAlchemy, React, Flutter, Terraform, and others | No |
| [Umple](https://github.com/umple/umple) | MIT | v1.38.0, 2026-10-14 | Classes, associations, state machines with guards and actions | Java, PHP, Ruby, C++, SQL, Python | No |
| [JHipster JDL](https://www.jhipster.tech/jdl/relationships/) | Apache-2.0 | v9.4.0, 2026-09-18 | Entities, fields, enums, relationships, applications | Spring Boot, Angular, React, Vue, Liquibase | No |

None of the three generates Go. A fork would bring a Python, Java, or TypeScript toolchain into a Go compiler. Goraph builds its own compiler and borrows these ideas:

- BESSER [regeneration](https://besser.readthedocs.io/en/latest/generators/regenerating.html) records the last generated output and runs a three-way merge, so it never overwrites user edits silently. It also requires generators to be byte-identical across runs. Goraph takes the determinism rule. It rejects the merge, because Goraph forbids edits to protected files ([ADR 0005](../adr/0005-code-ownership.md)).
- Umple [state machines](https://manual.umple.org/umple/BasicStateMachines.html) turn each event into a generated method and define guard and action order. Goraph's typed event methods on workflows follow the same rule.
- The JDL relationship grammar, `relationship <Kind> { A{b} to B{a} }`, is a reference for entity relationships in M1.

## Mermaid in Go

No parser maintained by the Mermaid project exists for Go. [`sammcj/mermaid-check`](https://github.com/sammcj/mermaid-check) (Apache-2.0, v0.5.1) covers `stateDiagram`, but its README says to expect bugs. [`luo-studio/go-mermaid`](https://github.com/luo-studio/go-mermaid) (MIT) was created in May 2026. Both are hand-written, one parser per diagram type. This supports [ADR 0002](../adr/0002-graph-source-format.md), which generates Mermaid instead of parsing it.

## CEL

- The canonical module is `cel.dev/cel-go`, v0.33.4. `github.com/google/cel-go` is a read-only compatibility repository.
- [`common/ast/navigable.go`](https://github.com/cel-expr/cel-go/blob/master/common/ast/navigable.go) exposes `NavigableExpr`, with the kind, children, and checked type of each node, and pre-order and post-order visitors.
- Macros expand at parse time, so a walker sees comprehension nodes. Goraph rejects comprehensions in version 1.
- [`cjermain/protoc-gen-pydantic`](https://github.com/cjermain/protoc-gen-pydantic) (Apache-2.0) walks `NavigableExpr` and emits Python with no CEL dependency at runtime. It is the closest prior art for [ADR 0004](../adr/0004-cel-expressions-compiled-to-go.md). No CEL-to-Go emitter was found.

## YAML

| Module | Status | Source positions | Reject unknown keys |
|---|---|---|---|
| `gopkg.in/yaml.v3` | Archived, unmaintained | `Node.Line`, `Node.Column` | `Decoder.KnownFields(true)` |
| `go.yaml.in/yaml/v3` | Security fixes only | Same as v3 | Same as v3 |
| `go.yaml.in/yaml/v4` | v4.0.0, 2026-11-04, active | `yaml.Node` positions | `yaml.WithKnownFields()`, `yaml.WithUniqueKeys()` |
| `goccy/go-yaml` | Maintained by one main author | Token positions | `DisallowUnknownField()` |

Goraph uses `go.yaml.in/yaml/v4`. It reads YAML and never writes it, so v4's changed output defaults do not matter.

## Reproducible Go output

- The [`go/format`](https://pkg.go.dev/go/format) documentation says formatting changes over time, and that tools that need consistent output must run a specific gofmt version. Go 1.19 changed doc comment formatting. A reported 1.27 change affects composite literal alignment ([golang/go#81375](https://github.com/golang/go/issues/81375)).
- `golang.org/x/tools/imports` picks imports from the environment, so its output can differ between machines.

Goraph emits every import from the IR, formats with `go/format.Source`, and records the Go version in `.goraph/generation.lock` ([risk R6](risks.md)).

## Import and signature checks

| Tool | License | Checks |
|---|---|---|
| [depguard v2](https://github.com/OpenPeeDeeP/depguard) | GPL-3.0 | Import allow and deny lists |
| [go-arch-lint](https://github.com/fe3dback/go-arch-lint) | MIT | Component graph and vendor allowlist |
| [arch-go](https://github.com/arch-go/arch-go) | MIT | Imports, function parameter counts, naming |

None of the three compares exact function signatures. Goraph needs `go/packages` and `types.Identical` for signatures anyway, so it checks imports in the same pass ([ADR 0007](../adr/0007-conformance-by-goraph-verify.md)). Goraph must not link `depguard`, because of its license.
