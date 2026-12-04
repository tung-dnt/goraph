# ADR 0001: Go is the first target, on the Lean Go runtime

- Status: Accepted; the template is now `goraph-template`, see [ADR 0016](0016-goraph-template-and-go-tooling-checks.md)
- Date: 2026-12-01
- Decided by: project owner

## Context

Proposal v2 left the first target open between Lean Go, NestflowJS, and a Lean TS build with an extracted Nestflow core. Spec 08 asked for one HRM slice on both targets before the choice. The Phase 0 audit ([`phase0-audit.md`](../design/phase0-audit.md)) compared both runtimes at `origin/main`.

Lean Go has tested import rules, a route oracle, a regenerate-and-diff gate for sqlc, and a workflow runner whose definition checks are stronger than Nestflow's. Nestflow has the more complete durable runtime: claims with receipts, leases, timeouts, cancellation, versioned definitions, four broker and Lambda adapters, and a crash test in CI. Nestflow builds its workflow graph from decorator metadata at application boot, so a static check needs a booted container or a decorator parser.

During Phase 0 the owner first chose TypeScript on Nestflow, then reversed the choice to Go. The two-target slice comparison was not run.

## Decision

The first and only target is Go. Generated workspaces use the Lean Go architecture with the graph profile from proposal 03. They import leanflow, the workflow runtime extracted from Lean Go ([ADR 0009](0009-leanflow-runtime.md)). Nestflow is a design reference for durable execution, not a dependency.

## Consequences

- Goraph builds the parts that leanflow lacks: idle timeouts, outbox delivery, and a Lambda scheduling adapter. These are M2 scope or later ([risk R2](../design/risks.md)). leanflow already provides workflow persistence, leases, and versioned definitions ([ADR 0009](0009-leanflow-runtime.md)).
- Wiring errors fail `go build`, not application boot.
- Static analysis uses `go/packages`, `go/types`, and later `x/tools/go/ssa`.
- The company TypeScript stack gains nothing from Goraph until a second target exists. Proposal 01 forbids a second target before the first is stable.

## Alternatives rejected

- NestflowJS as the target. Rejected by the owner. It also needed a static IR that the Nestflow decorators would consume, which changes how Nestflow's public API is used.
- Building both targets. Proposal README forbids two full targets in parallel.
