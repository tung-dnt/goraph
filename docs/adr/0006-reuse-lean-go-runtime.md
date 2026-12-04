# ADR 0006: Generated workspaces import Lean Go's workflow and worker packages

- Status: Superseded by [ADR 0009](0009-leanflow-runtime.md); the Lean Go repository itself was replaced as template by [ADR 0016](0016-goraph-template-and-go-tooling-checks.md)
- Date: 2026-12-01

## Context

Proposal 04 says to reuse Lean Go's `pkg/workflow` and `pkg/worker` if Go is selected. Lean Go is a template repository, not a versioned library, and it has no tags. Both packages import only the standard library.

## Decision

Generated workspaces import `github.com/tung-dnt/lean-go/pkg/workflow` and `github.com/tung-dnt/lean-go/pkg/worker` directly, at a pinned pseudo-version that `.goraph/generation.lock` records. Goraph does not fork or copy them.

## Consequences

- The workspace `go.sum` lists Lean Go's module requirements. The build compiles only the two standard-library packages.
- Any change to `workflow.Definition`, `workflow.Entity`, or `Advance` can break generated code. The golden test in this repository compiles `examples/hrm` against the pinned version, so a bump shows the breakage at once ([risk R1](../design/risks.md)).
- Open for the owner: tag Lean Go releases, or move `pkg/workflow` and `pkg/worker` into their own module, so that consumers can depend on a stable version.
