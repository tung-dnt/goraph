# 01 — Product vision

## Problem

Enterprise ERP, HRM and healthcare backends are predominantly CRUD, I/O-bound queries and commands, durable workflows and integrations. AI can generate code quickly, but architecture drift, contract evolution, hidden effects and review cost remain. Goraph optimizes for verifiable business behavior rather than typing speed. CPU-intensive processing and ETL may use separate workers when justified.

## Product

```mermaid
flowchart TD
  R[Business requirements] --> F[Approved feature graphs]
  F --> I[Typed semantic IR]
  I --> C[Deterministic compiler]
  C --> P[Protected structure and orchestration]
  C --> L[Typed leaf placeholders]
  L --> A[Restricted implementation agent]
  P --> V[Conformance and acceptance tests]
  A --> V
  V --> D[Independent deployment]
  D --> O[Business-aware telemetry]
```

Goraph is a development-time compiler and verification system, not a new general-purpose language or mandatory runtime. Humans review graphs and contracts, drill into exceptional code and approve independent acceptance criteria. Generated output is ordinary source code. Mermaid is the human interface; precise executable semantics reside in a normalized model. No claim of universal graph-to-code equivalence.

## Principles

1. Feature-first: business value is the planning and review unit.
2. Graph-first: approved semantic specification is authoritative for modeled behavior.
3. Correct by construction: generate predictable control flow rather than ask agents to duplicate it.
4. Explicit ownership: protected generated code, narrow editable leaves, separate modeling and integration roles.
5. Evidence-based conformance: fail closed on required unresolved obligations.
6. Monorepo-first: centralize knowledge, isolate implementation, distribute execution.
7. Reuse existing tools: no new ORM, DI container, router, message broker, telemetry store or cloud platform.

## Boundaries

Goraph does not prove arbitrary custom code correct, automatically approve breaking migrations, or turn remote calls into local transactions. A visually convincing graph is not evidence of implementation correctness. Runtime monitoring supplements, not replaces, pre-deployment verification. The initial target is a decision gate, not a commitment to support every language.
