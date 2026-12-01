# Goraph — Architecture proposal v2.1

**Status:** Final for Phase 0, not implemented. **CLI:** `goraph`. **Proposed:** 2026-12-01. **Finalized:** 2026-12-01 after the Phase 0 audit. v2.1 closes the open decisions of v2; the specifications are otherwise unchanged.

Goraph is a feature-driven, graph-native enterprise application compiler. Humans approve business intent; AI implements constrained leaf logic; deterministic generators own architecture and orchestration; CI enforces explicit conformance obligations. Production executes ordinary native application code, without an LLM or mandatory graph interpreter.

## Reading order

| Document | Purpose |
|---|---|
| [01 Vision](01-vision.md) | Product principles, scope, decisions |
| [02 Semantic model](02-semantic-model.md) | Features, graphs, typed IR and example |
| [03 Compiler and ownership](03-compiler-ownership.md) | Generation, package boundaries, agent permissions |
| [04 Persistence and execution](04-persistence-execution.md) | sqlc, workflows, runtime target decision |
| [05 Enterprise contracts](05-enterprise-contracts.md) | Services, connectors, communication, operations |
| [06 Conformance and CI](06-conformance-ci.md) | Verification obligations, tests, merge gates |
| [07 Monorepo](07-monorepo.md) | Workspace, affected analysis, independent deployment |
| [08 Implementation roadmap](08-roadmap.md) | Coding-agent tasks, milestones, acceptance criteria |
| [00 Original baseline](00-original-baseline.md) | Historical proposal; superseded where v2 differs |

## Instructions for coding agents

Read this index, then the relevant numbered specifications. Treat v2 documents as the current proposal, not as evidence of implemented capabilities. Start with a read-only audit and a small vertical slice. Record unresolved decisions in ADRs; do not silently choose a runtime, weaken checks, overwrite implemented functions, or mutate production infrastructure. Use stable identifiers throughout. Report concrete evidence (commands, tests, artifacts), failures and unresolved obligations.

## Decision summary

- **Established direction:** feature-first, hierarchical graph review, deterministic generation, protected structure, restricted implementation, CI conformance, monorepo-first and independent deployment.
- **Proposed defaults:** Mermaid subset plus typed metadata, versioned IR, PostgreSQL/sqlc for Go, generated processing orchestration, explicit capabilities, Git-backed contract registry.
- **Decided in Phase 0:** Go is the first and only target, on the Lean Go runtime ([ADR 0001](../adr/0001-go-first-target.md)). Generated workspaces import leanflow, extracted from Lean Go's `pkg/workflow` and `pkg/worker` ([ADR 0009](../adr/0009-leanflow-runtime.md)). The IR is versioned Go data with canonical JSON ([ADR 0003](../adr/0003-versioned-ir.md)). Expressions are a CEL subset compiled to Go ([ADR 0004](../adr/0004-cel-expressions-compiled-to-go.md)). Ownership uses a manifest, a generated header and leaves written once ([ADR 0005](../adr/0005-code-ownership.md)). `goraph verify` owns conformance ([ADR 0007](../adr/0007-conformance-by-goraph-verify.md)). No modeling library is forked ([prior art](../design/prior-art.md)).
- **Graph grammar (decided by the owner):** typed YAML is the only authoring source, and the compiler generates Mermaid for review ([ADR 0002](../adr/0002-graph-source-format.md)). This replaces the "Mermaid subset plus typed metadata" default above.
- **Design and plan:** [technical design](../design/technical-design.md), [milestones](../design/milestones.md), [risks](../design/risks.md), [Phase 0 audit](../design/phase0-audit.md).
- **Supersession:** original five-package design is extended with a protected `operations/` package to generate processing control flow. Custom SQL and connector implementations require separately scoped permissions. The existing Lean Go template remains independent; a graph-specific profile deliberately revises its three-package rules.
