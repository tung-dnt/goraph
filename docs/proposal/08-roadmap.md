# 08 — Implementation roadmap and coding-agent brief

## Phase 0: audit and decision spike

Inspect current Lean Go and Nestflow implementations, licenses, workflow persistence contracts, architecture tests and SQL tooling. Compare a single HRM vertical slice on both targets, not two complete generators. Record ADR for first target, graph syntax, IR and code ownership. Study BESSER/Umple/JHipster for reusable modeling ideas; fork only if a concrete spike proves lower maintenance cost. No existing project has been verified to solve the full Goraph problem.

## Phase 1: compiler MVP

- Define versioned IR, feature manifest, stable IDs, constrained Mermaid parser and typed metadata. Validate references, types, ownership, effects and transaction scopes.
- Generate schema and CRUD SQL, typed bindings, contracts, adapters, workflow definitions and protected processing operations. Generate custom leaves once with TODO markers.
- Implement deterministic generation, ownership manifest, source maps and regeneration checks. Preserve custom code and immutable migrations.
- Integrate structural conformance, hook and protected CI. Build real PostgreSQL acceptance tests.

## Phase 2: semantic verification

Implement target-specific static analyzer for resolved calls, imports, effect boundaries and observable control flow. Generate obligation reports and graph diffs. Add property, concurrency, replay and failure tests. Build a hierarchical Mermaid explorer with graph-to-source/test links. Unknown obligations must be visible and handled explicitly.

## Phase 3: enterprise workspace

Add service/contract registry, provider/client generation, version compatibility, connector capabilities, monorepo affected analysis and cross-service feature tests. Support independent builds and explicit rollout plans. Implement outbox and durable cross-service execution only as required by validated use cases.

## Phase 4: operations and AI interface

Expose semantic CLI/MCP queries and validated graph patches. Add telemetry correlation and deployed version overlays, business impact analysis and operational reports. Add other runtime targets only after the initial target is stable.

## MVP acceptance checklist

- [ ] Employee/department CRUD and one custom query generated from approved specs.
- [ ] Leave workflow with approval/rejection, authorized transition and atomic balance/state/outbox commit.
- [ ] Regeneration is byte-reproducible and preserves custom implementations.
- [ ] Agent cannot edit protected files through configured implementation permissions; CI detects tampering.
- [ ] TODO placeholders, missing symbols and incompatible signatures fail verification.
- [ ] Missing balance validation, wrong mapping, unauthorized access and duplicate deduction fail independent tests.
- [ ] Workflow bypass and undeclared connector/SQL access are blocked or reported as required UNKNOWN.
- [ ] Concurrent approval and restart/replay tests pass against real persistence.
- [ ] Existing target quality gates pass without weakening.
- [ ] Graph nodes map to source and verification evidence; report distinguishes unknown from pass.
- [ ] A second service consumes a versioned contract; incompatible changes fail CI (enterprise milestone).
- [ ] Affected analysis includes all dependent services and falls back conservatively (enterprise milestone).

## Agent delivery protocol

Work in small PRs. Before coding, report repository audit, assumptions, chosen scope and ADRs. Use deterministic fixtures and golden tests for compiler output. For each milestone report changed paths, commands executed, actual test results, known gaps and next steps. Do not claim completion from generated code alone. Do not deploy, apply production migrations, or change shared security policy without explicit authorization.
