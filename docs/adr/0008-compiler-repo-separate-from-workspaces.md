# ADR 0008: The compiler repository is separate from generated workspaces

- Status: Accepted; workspaces start from `goraph-template` ([ADR 0016](0016-goraph-template-and-go-tooling-checks.md))
- Date: 2026-12-01

## Context

Proposal 07 says to keep the compiler repository separate from generated enterprise workspaces, which consume pinned releases. The compiler still needs a realistic workspace to test against.

## Decision

- `github.com/tung-dnt/goraph` holds the compiler, its documents, and `examples/hrm`.
- `examples/hrm` is a golden test fixture with its own `go.mod`. CI regenerates it, compares it, verifies it, and runs its tests.
- `testdata/reject/<case>/` holds overlays. Each overlay makes a copy of `examples/hrm` non-conformant in exactly one way, and states the obligation that must fail.
- Real workspaces live in their own repositories and pin a Goraph release in `.goraph/generation.lock`.
