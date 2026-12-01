# Goraph
## Vision and implementation proposal

**Status:** Proposed architecture and coding-agent brief.  
**Reference:** [Lean Go](https://github.com/tung-dnt/lean-go/tree/main).  
**Framework name:** Goraph.
**CLI:** `goraph`.

## 1. Vision

Build a graph-first, AI-native backend application compiler for business-heavy systems such as ERP, HRM and healthcare SaaS. Humans define and review business behavior through hierarchical Mermaid diagrams and precise contracts. A deterministic compiler generates the application structure; coding agents implement only the business logic that cannot be generated. Production runs ordinary Lean Go code, without an LLM or graph interpreter.

Optimize for human reviewability, predictable architecture, reproducible generation and business correctness rather than human typing speed. Go is the initial target; SQL is the persistence language; sqlc generates typed database bindings. Do not build another ORM, DI container, router, general-purpose visual programming language or cloud platform.

## 2. Architecture

```mermaid
flowchart TD
    H[Human requirements] --> M[Modeling agent]
    M --> G[Business graphs and contracts]
    G --> V[Semantic validation]
    V --> C[Deterministic compiler]
    C --> P[Protected Go packages and wiring]
    C --> S[SQL schema and named queries]
    S --> Q[sqlc generated bindings]
    C --> T[Command and query placeholders]
    T --> A[Restricted implementation agent]
    A --> I[Implemented commands and queries]
    P --> B[Go build and verification]
    Q --> B
    I --> B
    B --> R[Native Lean Go application]
```

Keep the compiler separate from the application template. Pin the Lean Go revision, compiler version, sqlc version and generation inputs. Introduce a graph-first Lean Go profile rather than silently changing the existing template. Reuse its standard net/http, pgx/v5, workflow and worker packages, explicit wiring and quality gates. AWS Lambda is a later adapter target; the existing template is a server-rendered HTTP application, not a verified Lambda runtime.

## 3. Application model

Use stable identifiers across five related views:

| View | Purpose | Representation |
|---|---|---|
| Business lifecycle | States, decisions and transitions | Mermaid state diagram |
| Processing | Operation steps, branches, child graphs and effects | Mermaid flowchart |
| Data | Entities and relationships | Mermaid ER diagram |
| Contracts | Input/output types, permissions, errors, effects | Typed YAML/JSON metadata |
| Architecture | Domain ownership and allowed dependencies | Structured manifest and Mermaid projection |

Mermaid is the primary human review interface, not an unrestricted executable language. A constrained Mermaid subset plus typed sidecar metadata is the proposed canonical authoring format. Normalize these inputs into a versioned semantic IR. Each fact has exactly one authoritative source; reject conflicts and unresolved references. Generate diagrams from the IR for review, including security and transaction annotations. Do not infer executable meaning from arbitrary natural-language node labels.

Example lifecycle:

```mermaid
stateDiagram-v2
    [*] --> Draft
    Draft --> Pending: submit
    Pending --> Approved: approve
    Pending --> Rejected: reject
    Pending --> Failed: failure
    Approved --> [*]
    Rejected --> [*]
    Failed --> [*]
```

Example child graph for approval:

```mermaid
flowchart TD
    A[Authorize manager] --> B[Load request]
    B --> C[Begin transaction]
    C --> D[Check and deduct balance atomically]
    D -->|Insufficient| E[Rollback and return error]
    D -->|Success| F[Record approval and outbox event]
    F --> G[Commit state and effects]
```

Example data view:

```mermaid
erDiagram
    EMPLOYEE ||--o{ LEAVE_REQUEST : submits
    EMPLOYEE ||--o{ LEAVE_BALANCE : owns
    EMPLOYEE {
        uuid id PK
        uuid tenant_id
        string name
    }
    LEAVE_REQUEST {
        uuid id PK
        uuid employee_id FK
        string status
        decimal requested_days
    }
    LEAVE_BALANCE {
        uuid id PK
        uuid employee_id FK
        decimal available_days
    }
```

Metadata must specify nullability, precision, constraints, indexes, tenant scope, field exposure, operation signatures, authorization, transaction scope, failure paths, retry and idempotency behavior. The diagrams alone do not establish these semantics. Child graph references must resolve to stable IDs and be navigable. Custom operations must be visibly identified as opaque implementation boundaries.

## 4. Generated application layout

```text
application/
  graphs/
    application.yaml
    hrm/
      entities.mmd
      leave-request.mmd
      approve-leave.mmd
      contracts.yaml
  internal/
    hrm/
      adapters/                       # compiler-owned
        leave.http.go
      domain/                         # compiler-owned
        leave.go
        contracts.go
      workflows/                      # compiler-owned
        leave_request.definition.go
        leave_request.persistence.go
      commands/                       # implementation-agent editable
        approve_leave.go
        submit_leave.go
      queries/                        # implementation-agent editable
        get_leave.go
    external/db/
      migrations/                     # reviewed, append-only history
      queries/                        # compiler-owned SQL inputs
      models.go                       # sqlc-owned
    server/                           # compiler wiring + protected foundation
    architecture_test.go              # protected rules
  pkg/workflow/                       # protected Lean Go foundation
  pkg/worker/                         # protected Lean Go foundation
  sqlc.yaml
  justfile
```

This intentionally replaces Lean Go's three-package domain layout with five concern-type packages for the graph-first profile. Update architecture tests explicitly; never weaken them merely to make generated output pass. Preserve the existing template for non-graph applications.

```mermaid
flowchart TD
    Server --> Adapters
    Adapters --> Workflows
    Adapters --> Commands
    Adapters --> Queries
    Adapters --> Domain
    Workflows --> Commands
    Workflows --> Queries
    Workflows --> Domain
    Workflows --> Runtime[workflow runtime]
    Commands --> Queries
    Commands --> Domain
    Queries --> Domain
    Commands --> DB[Approved sqlc capabilities]
    Queries --> DB
```

No reverse imports into adapters or workflows from commands/queries. Domain remains pure. Cross-domain dependencies require explicit approved edges. Workflow-owned commands must not be exposed as standalone mutation routes that bypass the workflow. Avoid gratuitous forwarding layers.

## 5. Ownership and agent permissions

| Area | Owner |
|---|---|
| graphs and contracts | Modeling agent proposes; human approves |
| adapters, domain, workflows | Compiler only |
| commands and queries | Implementation agent |
| SQL inputs | Compiler/modeling phase; custom SQL requires approved specification change |
| sqlc Go output | sqlc only |
| runtime, architecture rules, hooks, CI | Maintainer only |

Implementation agents may write only `internal/<domain>/commands/**` and `internal/<domain>/queries/**`, including tests in those packages. All other paths are denied by default. The compiler creates initial placeholders in editable directories but never overwrites existing implementations. Use actual sandbox/write restrictions where available, not only AGENTS.md. Protect compiler inputs, executable tooling and CI configuration from the implementation agent. A separate trusted generation process writes protected files. CI independently verifies protected output against approved inputs and pinned tools.

If an implementation needs a new SQL query, contract or workflow edge, the agent reports a specification-change request rather than modifying protected files. The modeling phase approves and generates the change, then implementation resumes. This preserves the user's strict two-directory write policy.

## 6. Placeholder and contract enforcement

Generate typed signatures and a unique blocking marker for each custom operation. Example (illustrative API):

```go
package commands

import (
    "context"
    "example/internal/hrm/domain"
)

func ApproveLeave(ctx context.Context, deps domain.ApproveLeaveDeps,
    in domain.ApproveLeaveInput) (domain.ApproveLeaveOutput, error) {
    // TODO(goraph): implement hrm.leave.approve
    panic("goraph: unimplemented operation")
}
```

Generate protected compile-time signature assertions in an importing package, and maintain an operation manifest containing stable IDs, signatures, paths and required tests. Do not put assertions importing commands in domain, which would create a cycle. Use Go AST/type checking to detect missing functions, changed signatures, blocking TODO markers and placeholder panic/sentinel patterns. Ordinary TODOs are not blocking. Removing a marker is not proof of correctness; require independent behavioral acceptance tests.

Install a pre-commit hook that checks the staged snapshot for unresolved placeholders and contract violations. A proposed graph change may be committed separately on a modeling branch if needed; the protected merge/release gate must never accept unresolved placeholders. CI repeats all checks because hooks can be bypassed. Do not allow agents to change the hook or checks to pass.

## 7. Persistence and sqlc

```mermaid
flowchart LR
    ER[ER model and constraints] --> DDL[SQL migration proposal]
    OP[Operation contracts] --> SQL[Named SQL queries]
    DDL --> SQLC[sqlc]
    SQL --> SQLC
    SQLC --> GO[Typed Go bindings]
    GO --> APP[Commands and queries]
```

Reuse the existing Lean Go sqlc configuration: PostgreSQL, pgx/v5, schema under internal/external/db/migrations, queries under internal/external/db/queries, generated package db. sqlc does not generate DDL or infer business queries from ER diagrams; goraph generates those inputs. Use deterministic templates for CRUD, explicit SQL for complex queries. Applied migrations are immutable; generate reviewed forward migration proposals, never rewrite history or auto-apply destructive changes. Include tenant filters, field allowlists, pagination, stable ordering and explicit authorization. Test actual PostgreSQL behavior.

Use narrow generated capabilities for sensitive operations rather than unrestricted pool access. Queries receive read-only capabilities; workflow commands receive transaction-scoped mutation capabilities. Protect state writes behind workflow persistence. Avoid direct database imports or raw SQL escape routes in restricted handlers where capability enforcement is required. Generated interfaces are capability contracts, not generic repository layers. Enforce with import checks and appropriate database permissions. This is a proposed extension to Lean Go's direct sqlc convention.

## 8. Workflow execution

Reuse `pkg/workflow` for durable stateful operations and `pkg/worker` for process-owned scheduling. Simple CRUD and single atomic commands are ordinary Go functions, not workflows.

Generate `<workflow_name>.definition.go` from state diagrams and typed transition contracts. Definitions import commands and bind callbacks; agents cannot modify transitions. Generate durable persistence implementing the existing workflow Entity contract: Load, idempotent Insert, Claim and compare-and-set Transition. State writes and Commit callbacks must share one transaction. Do callbacks run outside transactions and must be replay-safe. External effects use durable outbox records and idempotency keys. Explicitly model idle/final/failed states, error-only edges, retries, attempt fencing and recovery. Authenticate and authorize before Advance; the existing runner does not enforce user permissions. Inspect both Result and error. Worker wake hints are not durable queues; startup recovery scans persisted work.

Reference: [Lean Go workflow conventions](https://github.com/tung-dnt/lean-go/blob/main/docs/conventions/workflow.md).

## 9. Compiler and regeneration

Proposed pipeline: parse → normalize → resolve references → type/graph validation → plan changes → generate SQL → run sqlc → generate Go → format → verify → build/test.

Use stable ordering, stable IDs and pinned dependencies. Generate into a staging directory and apply only after validation. Track generated ownership and source hashes in a manifest; use standard generated-file headers. Preserve editable code byte-for-byte unless a human-approved migration explicitly changes it. New operation: create placeholder. Changed signature: report incompatibility and require implementation update. Deleted operation: report orphan, do not silently delete custom code. Rename: use stable ID and explicit migration. Regeneration must be idempotent. Compare regenerated protected files against committed output in CI. Keep core architecture rules independently maintained; only application-specific declarations are generated.

Proposed CLI:

```sh
goraph validate
goraph plan
goraph generate
goraph verify-generated
goraph check-implementation
goraph check-contracts
goraph diff
goraph diagram hrm.leave.approve
```

These commands are proposed, not existing functionality. Integrate them into the existing `just check` pipeline without recursive invocation. Preserve sqlc-verify, sqlc-vet, architecture checks, race tests, lint, vulnerability scanning and applicable browser checks.

## 10. Human review and traceability

Provide hierarchical navigation from application → domain → workflow/operation → child processing graph → contract or custom implementation. Stable node IDs map to generated source symbols and SQL query names. Produce semantic diffs for state transitions, permissions, data exposure, mutations, transaction boundaries and schema changes. Humans primarily review graphs and acceptance criteria; custom Go, SQL, security-sensitive changes and migrations still need appropriate review. Never present opaque AI-generated logic as fully verified merely because a diagram exists.

## 11. MVP implementation plan

1. Audit current Lean Go source and architecture tests; pin a commit. Create a separate graph-first profile and compiler prototype. Record deviations in an ADR.
2. Define a small versioned IR and constrained Mermaid import format with typed metadata. Validate stable IDs, graph references, state reachability, contract types and ownership.
3. Generate one employee/department ER model into PostgreSQL migrations and named CRUD queries; run sqlc. Verify deterministic output.
4. Generate five-package HRM domain, typed contracts, HTTP adapters, explicit server wiring and command/query placeholders. Implement one query and one transactional command through the restricted agent workflow.
5. Generate a leave-request workflow using the existing runner and real durable persistence. Test authorization, concurrent approval, rollback, retries and restart recovery.
6. Add staged pre-commit checks, CI drift verification, contract checks, path restrictions and independent acceptance tests. Test attempts to bypass protected files and workflow state transitions.
7. Add Mermaid rendering, source mappings and semantic diffs. Defer full visual editor, MCP, additional language targets and Lambda adapter until the vertical slice works.

## 12. Acceptance criteria

- A clean checkout can generate and build the sample application with pinned tools and no manual edits to generated files.
- Employee CRUD, a standalone query, a transactional command and a durable leave workflow work against real PostgreSQL.
- Repeated generation produces identical protected output and preserves implemented handlers.
- Unresolved graph references, invalid transitions, missing contracts and disallowed imports fail validation.
- Placeholder markers and stub bodies block protected merge/release; removing a marker without implementing behavior fails independent acceptance tests.
- Unauthorized edits to generated files are denied or detected by CI; agents cannot weaken enforcement.
- Tenant isolation, permissions, state transition integrity, transaction rollback, concurrent updates and recovery are tested.
- Existing applicable Lean Go quality gates pass without silent relaxation.
- A reviewer can navigate from a business graph to each operation contract and source location.
- Production does not depend on the compiler, Mermaid or AI services.

## 13. Non-goals and open decisions

Do not fork BESSER or another modeling platform before a small prototype establishes whether reuse saves work. Do not introduce a general graph interpreter, new ORM, arbitrary language transpiler or mandatory frontend generator. Do not claim graph-only review is sufficient for opaque custom code.

Open decisions: precise Mermaid subset and sidecar schema; Go compiler package layout; capability interface granularity; migration tooling; handling complex SQL requests; frontend profile; agent sandbox mechanism; Lambda-specific lifecycle adapter. Resolve these through the vertical slice rather than speculative abstractions.

## 14. Coding-agent instructions

Start with a read-only audit of Lean Go and propose a concrete implementation plan, including affected files, architecture-test changes, risks and test strategy. Implement in small independently verifiable increments. Do not mutate the upstream template or relax its constraints without explicit approval. Keep the compiler separate, favor standard Go tooling and reuse existing mechanisms. Report actual test results and blockers; do not claim completion from generated scaffolding alone.

**Guiding principle:** Graph owns intent; compiler owns structure; sqlc owns persistence bindings; agents own command/query implementation; CI owns enforcement; humans own approval.
