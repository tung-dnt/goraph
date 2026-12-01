# 02 — Feature and semantic model

A feature references operations and resources that deliver business value; it may span domains and services. A domain owns business concepts; a service is an execution/deployment boundary; an operation is executable behavior. Shared entities and contracts have one canonical owner.

| Primitive | Meaning |
|---|---|
| Feature | Requirements, owner, acceptance obligations |
| Entity | Data identity, fields, constraints and relationships |
| Query | Read-only operation |
| Command | Mutation and business effects |
| Workflow | Durable state lifecycle |
| Operation | Processing graph and typed control flow |
| Connector | External capability |
| Contract | Versioned provider/consumer agreement |
| Service | Deployment and ownership boundary |
| Policy / Event | Authorization, consistency, communication semantics |

## Hierarchical views

System graph → feature → lifecycle or standalone operation → processing child graph → typed leaf. ER diagrams represent data relationships; contracts describe types, effects, errors and policies. Every node has a stable ID independent of its display label. Child graph references must resolve and cycles must be rejected unless explicitly supported as bounded execution constructs.

```yaml
id: hrm.leave-management
owner: hrm-team
entities: [hrm.leave-request, hrm.leave-balance]
operations: [hrm.leave.submit, hrm.leave.approve, hrm.leave.list]
workflows: [hrm.leave.lifecycle]
contracts: [hrm.leave-api.v1]
dependencies: [workforce.coverage.v1]
acceptance: [approval.feature]
```

```mermaid
stateDiagram-v2
  [*] --> Draft
  Draft --> Pending: submit
  Pending --> Approved: approve
  Pending --> Rejected: reject
  Approved --> [*]
  Rejected --> [*]
```

```mermaid
flowchart TD
  A[Authorize manager] --> B[Begin transaction]
  B --> C[Lock request and balance]
  C --> D{Sufficient balance?}
  D -->|No| E[Rollback and return error]
  D -->|Yes| F[Deduct balance]
  F --> G[Commit approved state and outbox]
  G --> H[Return result]
```

```mermaid
erDiagram
  EMPLOYEE ||--o{ LEAVE_REQUEST : submits
  EMPLOYEE ||--o{ LEAVE_BALANCE : owns
  LEAVE_REQUEST {
    uuid id PK
    uuid employee_id FK
    decimal requested_days
    string status
  }
```

## Executable semantics

Mermaid labels alone are insufficient. Use a restricted Mermaid grammar plus typed YAML/JSON sidecars, normalized to versioned IR. Each fact has one authoritative source; reject conflicts. Nodes specify kind, inputs/outputs, bindings, error paths, transaction scope, permitted effects and child references. Supported kinds initially: query, create/update/delete, condition, map, validate, authorize, transaction, emit, call, return, fail, custom. Explicitly model retry and idempotency for durable effects. Defer arbitrary loops and parallelism until semantics are specified.

```yaml
id: hrm.leave.approve.balance-check
kind: condition
expression: balance.available_days >= request.requested_days
on_true: deduct-balance
on_false: insufficient-balance
transaction: approval
```

Use a restricted typed expression language (CEL is a candidate); reject unsupported constructs rather than infer meaning with AI. Generate human-readable projections from the resolved IR, including security and transaction metadata. Maintain source spans and stable node-to-code/test mappings. Schema versioning and explicit migrations for the IR are required.
