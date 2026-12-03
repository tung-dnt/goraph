# ADR 0003: The IR is versioned Go data with canonical JSON

- Status: Accepted
- Date: 2026-12-01

## Context

Proposal 02 requires a typed, versioned IR that is independent of any target, with schema versioning and explicit migrations. Byte-reproducible output (proposal 08) needs a canonical form.

## Decision

- The IR is the Go package `internal/ir`. Its schema string is `goraph.ir/v1`.
- Every collection is a slice sorted by ID. No map is ranged over during emission.
- Step kinds are a sealed interface in memory and a tagged object in JSON.
- `generate` writes the canonical JSON to `.goraph/ir.json`. The file is protected, so a pull request shows IR changes as a diff.
- A schema change bumps the version. The compiler ships a migration from the previous version, tested with golden files. An additive field that is omitted when empty (`Leaf.repository`, `Program.workflows`) is not a schema change: the canonical bytes of every existing program stay the same.
- Version 1 processing graphs are trees. Merges and cycles fail validation.

## Consequences

- Golden tests compare IR JSON as well as Go output.
- A second target reads the same IR.
- Trees cover the proposal's examples. A feature that needs a merge waits for a design that compiles merges without `goto` ([risk R11](../design/risks.md)).
