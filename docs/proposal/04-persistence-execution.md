# 04 — Persistence and execution targets

## SQL-first persistence

ER model + typed schema metadata → PostgreSQL DDL and named queries → sqlc → typed Go bindings. sqlc does not generate schemas from Mermaid. Specify nullability, defaults, uniqueness, indexes, foreign keys, precision, tenancy and access policies explicitly. Generate standard CRUD SQL with field allowlists and bounded pagination. Custom SQL is an approved escape hatch; validate with sqlc and real PostgreSQL tests. Never rewrite applied migrations; produce reviewed migration proposals and test upgrade paths, including expand/contract compatibility.

## Workflow execution

Reuse existing Lean Go `pkg/workflow` and `pkg/worker` if Go is selected. Ordinary queries and atomic commands are not durable workflows. Map state graph to initial/idle/final/failed states, guards, retries, Do and Commit callbacks. Generate persistence implementing the runner's Entity contract: idempotent insert, claim/fencing, compare-and-set transition and atomic callback/state commit. Do must be replay-safe; Commit uses the supplied transaction only. Outbox records commit with business changes; delivery is separate and idempotent where possible. Explicitly test conflicts, unknown commit acknowledgments, restart recovery, retry exhaustion and authorization. Worker wake is a hint, not a durable queue.

Reference: [Lean Go architecture](https://github.com/tung-dnt/lean-go/blob/main/LEANGO.md), [workflow conventions](https://github.com/tung-dnt/lean-go/blob/main/docs/conventions/workflow.md), [sqlc config](https://github.com/tung-dnt/lean-go/blob/main/sqlc.yaml), [quality gates](https://github.com/tung-dnt/lean-go/blob/main/CONSTRAINTS.md).

## Runtime decision (decided 2026-12-01: Lean Go, see [ADR 0001](../adr/0001-go-first-target.md))

| Target | Strength | Risk |
|---|---|---|
| Lean Go | Native binary, explicit wiring, mature sqlc integration, existing workflow/worker | Verbose custom mappings; profile changes; Lambda adapter not verified |
| NestflowJS / NestJS | Concise TS mapping, decorators as generated target, existing business framework investment | Runtime DI/metadata overlap, Node deployment, typed SQL parity unverified |
| Lean TS + extracted Nestflow core | TS expressiveness with generated wiring | Extraction effort and unverified runtime contracts |

Goraph's IR must be independent of these targets. Decorators are optional generated implementation details, never a second source of truth. Do not transpile arbitrary handlers between languages. Audit Nestflow source and compare one identical vertical slice with Lean Go before choosing a single MVP target. Measure custom review effort, compiler effort, acceptance correctness, dependency/effect enforcement, runtime recovery, memory and latency. No benchmark claims yet. AWS Lambda/RDS is a desired deployment environment; process-owned workers require a different scheduling adapter in Lambda. CPU-intensive/ETL tasks may use independent workers.
