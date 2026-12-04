# ADR 0007: `goraph verify` owns graph conformance, and existing gates stay as they are

- Status: Accepted; Lean Go's gates now live in `goraph-template` ([ADR 0016](0016-goraph-template-and-go-tooling-checks.md))
- Date: 2026-12-01

## Context

Lean Go enforces imports with a hand-written test, `internal/architecture_test.go`, whose rule tables are denylists. Proposal 03 asks to revise those rules for the graph profile. Proposal 06 asks for obligations with `PASS`, `FAIL`, `UNKNOWN`, and `EXEMPT` statuses that fail closed.

## Decision

- `goraph verify-conformance` derives an allowlist of imports per package from the profile and the IR. It checks the workspace with `go/packages`. A generated workspace does not carry a second copy of the rules as a Go test.
- Lean Go's predicate design is reused inside the compiler. Each rule is a pure function from `(package, import)` to a reason, and the compiler's own tests prove that each rule fires on a synthetic input.
- Every check reports obligations. A required `FAIL` or `UNKNOWN` exits with status 1.
- Lean Go's gates (`sqlc-verify`, `sqlc-vet`, `lint`, `vuln`, `secrets`, `deps`, `dupes`, `test`, `browser`, and `build`) stay in generated workspaces unchanged. Goraph adds its commands to `just check` and to CI. It removes or loosens none.

## Consequences

- An import that breaks the profile fails in `goraph verify-conformance`, not in `go test`.
- One mechanism owns each rule. Goraph does not also generate an `architecture_test.go`.

## Alternatives rejected

- Emitting a `go-arch-lint` configuration (MIT). It checks the component graph well, but it cannot compare signatures, check leaf purity, or produce obligations. Goraph loads the packages with `go/packages` for those checks, so the same pass checks imports. Two tools with two copies of the rules would disagree eventually.
- Emitting a `depguard` configuration. It is GPL-3.0 and checks imports only.
- Generating an `architecture_test.go` per workspace, as Lean Go does. That would be a second source for the same rules.
