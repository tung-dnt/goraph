# Milestones

Status: proposed, 2026-12-01. Each milestone ends with exit checks that a reviewer can run. A milestone starts only after the one before it exits. The proposal phase each milestone belongs to is in brackets.

| Milestone | Proposal phase | Result |
|---|---|---|
| M0 | Phase 0 | Proof of concept: the compiler generates one feature and rejects non-conformant code |
| M1 | Phase 1 | Persistence: PostgreSQL schema, CRUD, sqlc, HTTP adapters, transactions |
| M2 | Phase 1 | Durable workflows: generated `workflow.Entity` store, outbox, worker, recovery tests |
| M3 | Phase 2 | Semantic verification: call graph, effects, exemptions, source maps |
| M4 | Phase 3 | Enterprise workspace: contracts, second service, affected analysis |
| M5 | Phase 4 | Operations and the AI interface: telemetry IDs, MCP queries |

## M0: proof of concept

### Scope

1. Build `goraph validate`, `generate`, `generate --check`, `verify-implementation`, `verify-conformance`, and `report`.
2. Write `examples/hrm` with one feature, `hrm.leave-management`:
	- records for the leave request, the leave balance, and the operation inputs,
	- one command leaf, `hrm.leave.deduct-balance`,
	- one operation, `hrm.leave.approve`, with the steps authorize, condition, call, return, and fail,
	- one workflow, `hrm.leave.lifecycle`, with the states draft, pending, approved, and rejected.
3. Generate the profile packages `domain`, `commands` (the leaf and the action of the operation, one file each, and `leaves_contract.go`), and `workflows`, plus `.goraph/architecture.yaml`, `.goraph/ownership.json`, `.goraph/generation.lock`, `.goraph/ir.json`, and one `.mmd` file per operation and workflow. There is no `operations/` package ([ADR 0015](../adr/0015-single-processing-layer.md)).
4. Implement the leaf by hand, in place of the implementation agent.
5. Write acceptance tests for the two scenarios in proposal 06: a valid approval leaves 7 of 10 days, and an approval with 2 available days fails with `ErrInsufficientBalance` and changes nothing.
6. Build the workflow with leanflow's `workflow.New` in a test, with an in-memory store that lives in the test file.
7. Write the rejection suite.

Out of scope for M0: PostgreSQL, sqlc, HTTP adapters, transactions, the outbox, and workflow persistence.

### Rejection suite

Each case is an overlay in `testdata/reject/<case>/`, applied to a copy of `examples/hrm`. The suite asserts that exactly the named rule fails for the named node and that no other required diagnostic changes status. The architecture check (ARC-002, CON-002) names a package or a function, such as `internal/hrm/commands`, instead of a graph node. V1 of the [validation plan](../validation/plan.md) renamed the checks to registry rule IDs and added boundary and false-positive cases for every rule; `testdata/reject/*/expect` is the full list.

| Case | Change | Expected failure |
|---|---|---|
| `placeholder-left` | The leaf still has the TODO comment and panic. | `GRF-002 hrm.leave.deduct-balance` |
| `signature-mismatch` | The leaf returns `int` instead of `domain.LeaveBalance`. | `GRF-003 hrm.leave.deduct-balance`, and `go build` fails |
| `forbidden-import` | The leaf imports `net/http`. | `ARC-002 internal/hrm/commands` |
| `layer-import` | The leaf imports `workflows`, which `commands` may not import. | `ARC-002 internal/hrm/commands` |
| `undeclared-export` | The leaf package exports a function that the IR does not declare. | `ARC-020 internal/hrm/commands`, and the advisory `ARC-022` for the orphaned file |
| `protected-edit` | Somebody deletes the balance check from `commands/approve.go`, the action the compiler wrote. | `GRF-009 hrm.leave.approve` |
| `protected-extra-file` | Somebody adds an untracked file to `workflows/`. | `GRF-009 internal/hrm/workflows` |
| `query-calls-command` | A query operation calls a command leaf. | `goraph validate` says that a query cannot call a command leaf |
| `leaf-action-collision` | A leaf and an operation of one kind have ids with the same last segment. | `goraph validate` says that both generate `commands/approve.go` |
| `protected-policy` | Somebody lets the commands layer start goroutines in `.goraph/architecture.yaml`. | `GRF-009 .goraph/architecture.yaml` |
| `wrong-arithmetic` | The leaf adds the days instead of subtracting them. | The acceptance test `TestApprove_ValidApproval` fails |
| `invalid-spec` | The operation's condition refers to an unknown field. | `goraph validate` reports the field and its line |

### Exit checks

- `go test -race ./...` passes in the compiler repository, including the rejection suite.
- In `examples/hrm`, `goraph generate --check`, `goraph verify-implementation`, `goraph verify-conformance`, `go vet ./...`, and `go test -race ./...` pass.
- Two runs of `goraph generate` on a clean copy produce byte-identical trees.
- `goraph generate` on a workspace with an implemented leaf leaves the leaf file byte-identical.
- CI runs all of the above, plus `golangci-lint`, `govulncheck`, and `gitleaks`, with no `continue-on-error`.

## M1: persistence and transport

- Generate PostgreSQL migrations, CRUD queries, and sqlc configuration from records with storage metadata.
- Run sqlc with Lean Go's settings, and run `sqlc-verify` with the untracked-file fix.
- Add the `query`, `create`, `update`, `delete`, `transaction`, `map`, and `validate` steps.
- Give query leaves narrow read interfaces declared in `domain`.
- Generate HTTP adapters on `net/http` `ServeMux`, typed paths, and the route oracle test.
- Choose the decimal type (R10).
- Exit: employee and department CRUD plus one custom query, all against real PostgreSQL with Lean Go's `servertest` harness. Tests cover unauthorized access and access across tenants.

## M2: durable workflows

- Use leanflow's `pgstore.Store` and `pgstore.Driver`, and copy its `workflow_entities` migration into the workspace ([ADR 0009](../adr/0009-leanflow-runtime.md)).
- Commit the outbox record with the business change. Deliver outbox records separately, and make delivery idempotent.
- Wire `pgstore.Driver` into `internal/server` with cancel-and-join shutdown.
- Design the Lambda scheduling adapter (R3).
- Exit: the leave lifecycle passes tests for concurrent approval, duplicate delivery, restart replay, retry exhaustion, and an unknown commit acknowledgement, against real PostgreSQL. A SIGKILL crash test of the workspace runs in CI, as leanflow's `just recovery` does for the runtime.

## M3: semantic verification

- Add call-graph obligations with `x/tools/go/ssa`. Only `workflows` changes workflow state. Undeclared SQL or connector access reports `UNKNOWN`.
- Add exemptions with an approver, a reason, a scope, and an expiry.
- Write `.goraph/traceability.json`, which maps graph nodes to source spans and tests. Add SARIF output.

## M4: enterprise workspace

- Generate OpenAPI contracts, providers, and typed clients. Check compatibility with `oasdiff`.
- A second service consumes a versioned contract, and an incompatible change fails CI.
- Add `goraph affected --base origin/main`, with a conservative fallback.

## M5: operations and the AI interface

- Attach service, feature, operation, workflow, and step IDs to OpenTelemetry spans.
- Expose IR queries and validated graph patches over MCP.
