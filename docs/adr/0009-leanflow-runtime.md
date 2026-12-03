# ADR 0009: Generated workspaces import leanflow

- Status: Accepted
- Date: 2026-12-01
- Supersedes: [ADR 0006](0006-reuse-lean-go-runtime.md)

## Context

ADR 0006 imported `pkg/workflow` and `pkg/worker` from Lean Go, a template repository with no tags, and left open whether to tag Lean Go or split the packages into a module of their own. On 2026-12-01 the owner moved them, together with Lean Go's uncommitted PostgreSQL store and driver, into [leanflow](https://github.com/tung-dnt/leanflow). leanflow is a versioned library, as nestflow-js is for TypeScript.

## Decision

Generated workspaces import leanflow at a tagged version that `.goraph/generation.lock` records (its `leanflow` field, written when the workspace has a workflow):

- `github.com/tung-dnt/leanflow/workflow` for the definition and the orchestrator,
- `github.com/tung-dnt/leanflow/worker` for process-owned scheduling,
- `github.com/tung-dnt/leanflow/pgstore` for the entity store on `workflow_entities` and the driver that leases due entities.

The root module needs only the standard library. `pgstore` is a module of its own, with `pgx/v5`. Both are tagged at the same version, `vX.Y.Z` and `pgstore/vX.Y.Z`.

## Consequences

- leanflow already provides workflow persistence, leases, a SIGKILL crash test, handler timeouts, cancellation, and versioned definitions. Goraph no longer builds them in M2 ([risk R2](../design/risks.md)). Idle timeouts, outbox delivery, and a Lambda adapter are still missing.
- A breaking change to `workflow.Definition`, `workflow.Entity`, or `pgstore` is a new leanflow version. The golden test compiles `examples/hrm` against the pinned version, so a bump shows the breakage at once ([risk R1](../design/risks.md)).
- Generated workspaces carry a copy of `pgstore/migrations/0001_workflow_entities` in their own migrations, as Lean Go's migration `000003` does.
