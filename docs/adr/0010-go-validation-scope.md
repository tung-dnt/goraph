# ADR 0010: Goraph is four Go-only products; guardrails and architecture stand alone

- Status: Accepted, amended by [ADR 0016](0016-goraph-template-and-go-tooling-checks.md): the guard product is dropped, Go tooling runs the guardrails; Goraph keeps arch, compiler, and conformance
- Date: 2026-12-01
- Amends: [proposal v2.1](../proposal/README.md) scope, by [proposal v3](../proposal/v3-go-validation.md)

## Context

Proposal v2.1 made Goraph a compiler with conformance checks. Proposal v3 adds two products that must work on any existing Go repository, with or without a graph: guardrails (quality, concurrency, memory, security, testing, performance) and architecture policy. v3 also drops every non-Go target.

## Decision

- Goraph has four products: **guard**, **arch**, **compiler**, and **conformance**. The CLI groups commands under `goraph guard`, `goraph arch`, and `goraph conformance`; compiler commands stay top-level (`init`, `validate`, `generate`).
- Go is the only language. SQL, sqlc, Mermaid, YAML, and OpenAPI are artifacts, not targets. There is no language plugin interface.
- `internal/guard`, `internal/arch`, and the shared packages they use import nothing from `internal/compile`, `internal/gen`, `internal/ir`, `internal/spec`, or `internal/verify`. A test in this repository enforces it, so guard and arch run on a repository that has no `goraph.yaml`.
- Guard and arch never change application source by default. Fixes are opt-in (`guard fix --safe`).

## Consequences

- `verify-implementation`, `verify-conformance`, and `report` stay top-level after the diagnostic model landed ([ADR 0011](0011-diagnostic-model.md)): every `goraph init` workspace runs `go tool goraph report` from its `justfile`, so moving them would break existing workspaces. A `goraph conformance` group, if added, keeps them as aliases.
- Proposal v2.1 documents stay as the compiler specification; v3 governs where they differ.
