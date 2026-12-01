# ADR 0010: Goraph is four Go-only products; guardrails and architecture stand alone

- Status: Accepted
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

- The existing `verify-implementation`, `verify-conformance`, and `report` commands move under `goraph conformance` once the diagnostic model lands ([ADR 0011](0011-diagnostic-model.md)). Until then they keep working.
- Proposal v2.1 documents stay as the compiler specification; v3 governs where they differ.
