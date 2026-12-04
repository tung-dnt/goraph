Imported 2026-12-04 from the newest validation plan; this replaces the earlier v3 text.

# Goraph — Go-Native Validation, Architecture & Guardrails

Status: proposed implementation specification. Supersedes earlier multi-language plans.

**Architecture decision — 2026-12-04:** The user selected one processing layer: commands and queries. Multi-step business orchestration belongs in workflows. Remove the native `operations/` layer without replacing it with a service/use-case/coordinator wrapper. The workflow execution and transaction contracts below are proposed implementation semantics for this decision, not verified capabilities of the current runtime.

**HTTP transport decision — 2026-12-04:** Use oapi-codegen with Echo for the GoRaph HTTP adapter profile. New generated services target Echo v5 with strict handlers, OpenAPI request validation, explicit security enforcement, a small mandatory middleware stack, and conditional endpoint/deployment middleware. HTTP code stays inside adapters and server infrastructure. Section 20 defines the implementation plan, current dependency baseline, middleware order, contract ownership, and acceptance criteria. This document incorporates the previously agreed single-processing-layer revision even though the attached older version still contained `operations/`.

## 1. Vision and mandatory scope

Goraph is a graph-first, generation-driven, continuously verified engineering framework exclusively for Go. Support existing Go services, libraries, CLIs, workers, serverless applications, single-module repositories and multi-module workspaces. SQL, sqlc, Mermaid, YAML and OpenAPI are engineering artifacts, not additional language targets. Exclude TypeScript, Nestflow, frontend generation, language-independent compiler abstractions and hypothetical language plugins. Follow the Lean Go philosophy: explicit dependencies, simple packages, no DI container or forwarding wrappers, deterministic generation, prevention before detection. Inspect https://github.com/tung-dnt/lean-go before changing its conventions; retain its original architecture as a distinct profile.

## 2. Product boundaries

- Guardrails: standalone Go quality, concurrency, memory, security, testing and performance checks.
- Architecture: configurable folder, import, capability and ownership policies.
- Compiler: protected domain contracts, adapters, workflows, persistence and wiring; generated standard actions and editable custom command/query implementations at the same processing level, with ownership tracked per file.
- Conformance: graph-to-code integrity, business acceptance, contracts and traceability.

Guardrails and Architecture must work without the compiler or a runtime dependency.

```mermaid
flowchart TD
  Source[Go source] --> Index[Go semantic index]
  Index --> Facts[AST, types, imports, SSA facts]
  Tools[Existing tools and tests] --> Facts
  Graph[Approved graph] --> Facts
  Facts --> Policy[Policy engine]
  Config[Rules and architecture] --> Policy
  Policy --> Diagnostics[Unified diagnostics]
  Diagnostics --> CI[CI gate]
  Diagnostics --> Agent[Scoped agent repair]
  Agent --> Source
```

## 3. Core components

| Component | Responsibility |
|---|---|
| Discovery | Read-only discovery of modules, go.work, packages, build tags, tests, lint, sqlc, hooks and CI |
| Source index | go/ast, go/types, go/packages, go/analysis; lazy SSA and call graphs only when needed |
| Rule registry | Stable IDs, detector, severity, scope, tier, limitations, remediation and exception policy |
| Policy engine | Resolve profiles, layer classification, capability decisions, mandatory rules, baselines and exceptions |
| Tool manager | Pin versions, verify artifacts, cache tools, support offline cached execution |
| Runners | Execute tools with deadlines, cancellation and captured output; distinguish findings from failures |
| Diagnostics | Normalize, deduplicate, fingerprint, attach source and business context; JSON, SARIF, terminal |
| Remediation | Safe deterministic fixes and scoped agent guidance, bounded retries |

Analyzers discover facts; capabilities classify facts; policies decide whether facts violate approved constraints. Do not hardcode folder names in analyzers. Use native Go interfaces rather than a generic language plugin framework.

## 4. Profiles and configuration

Profiles: go-standard, go-strict, go-library, go-cli, go-http-service, go-worker, postgres, sqlc, aws-serverless, lean-go, domain-cqrs, goraph-native; add the proposed echo-oapi profile described in Section 20 when implemented. Resolve defaults, profiles, organization policy, repository policy and approved scoped exceptions deterministically. Mandatory organization policy cannot be weakened by ordinary overrides. Reject unknown keys, conflicts and ambiguous classifications. HTTP framework choices do not create runtime dependencies for standalone guardrails.

```yaml
version: 1
profiles: [go-strict, go-http-service, postgres, sqlc, domain-cqrs]
architecture:
  file: .goraph/architecture.yaml
baseline:
  mode: no-new-violations
  file: .goraph/baseline.json
agent:
  max_repair_iterations: 5
  allow_policy_modification: false
  allow_baseline_expansion: false
  allow_test_weakening: false
```

## 5. Architecture as Code

Default Goraph-native domain layout:

```text
internal/<domain>/
  domain/       # compiler-owned types and pure contracts
  commands/     # processing actions that may mutate; per-file ownership
  queries/      # read-only processing actions; per-file ownership
  workflows/    # protected generated multi-action orchestration
  adapters/     # protected generated transports
internal/external/db/          # SQL and sqlc output
internal/external/connectors/  # separately authorized integrations
internal/server/              # composition and lifecycle
```

```mermaid
flowchart TD
  Server --> Adapters
  Adapters --> Workflows
  Adapters --> Commands
  Adapters --> Queries
  Workflows --> Commands
  Workflows --> Queries
  Workflows --> Domain
  Commands -->|supporting reads| Queries
  Commands --> Domain
  Queries --> Domain
  Commands --> Capabilities
  Queries --> ReadCapabilities
  Capabilities --> Infrastructure
  ReadCapabilities --> Infrastructure
```

Commands and queries form one processing layer. A command implements one business action; a query implements a read-only action. Adapters translate transport input and dispatch one approved command, query or workflow. They do not coordinate multiple business actions, perform business mutations directly or embed an alternative processing layer. Workflows coordinate independently meaningful actions through declared sequencing, branches and execution policies.

An action can contain ordinary validation, calculations, multiple SQL statements and local helper calls. Supporting reads and approved query/helper reuse remain allowed inside a command. Statement count does not determine whether a workflow is needed. Composition of independently defined business actions belongs in workflows; command-to-command business-action chains and query compositions that hide such orchestration must not bypass this rule. Classify action entry points and declared call roles rather than treating every internal call as orchestration. Keep helpers within the processing layer where practical; do not add forwarding service/use-case/coordinator packages.

Domain is pure; queries cannot mutate, invoke commands or start mutating workflows. Commands and queries cannot import adapters/workflows. A workflow containing only queries retains read-only business effects; a workflow invoking commands declares those effects. Cross-domain edges require approval; cross-service internal imports are prohibited. Existing projects can declare a different architecture. Use package identities, not textual import aliases. Restrict raw database access and workflow state writes; use narrow typed capabilities where needed. Locking reads require explicit transaction/concurrency capabilities and must not be treated as unrestricted ordinary reads.

### Proposed workflow execution and transaction contracts

- Synchronous workflows compile their declared composition into ordinary Go execution. Durable workflows additionally require explicit persistence, restart/retry behavior and a compatible execution binding. The word workflow does not itself enable durability or require a background engine. Verify the actual Lean Go binding before claiming either mode is implemented.
- A standalone atomic command owns its transaction. An atomic synchronous workflow owns the transaction for its declared group of actions and supplies transaction-bound capabilities to those actions. Participating commands cannot commit independently or create unrelated inner transactions; the entry path selects exactly one transaction owner.
- Durable workflows declare which steps commit independently. Each step is retry-safe under its actual delivery semantics; use idempotency, state-transition controls and an atomic outbox where required. Do not hold a database transaction across durable waits, external calls or process restarts. A sequence of independently committed steps is not an atomic database transaction.
- Generated workflow control flow may branch on declared results and expressions; custom business processing remains in commands/queries. A command's internal processing graph, when modeled, generates that action in the same processing layer rather than creating an intermediary orchestration package.

## 6. Custom layers and SDKs

Example policy (illustrative schema, formalize before implementation):

```yaml
version: 1
extends: domain-cqrs
layers:
  adapters:
    match: ['internal/{domain}/delivery/**']
    allow_imports: [stdlib, self.domain, self.commands, self.queries, self.workflows, self.transformers, approved.transport]
    capabilities:
      network.inbound: allow
      database.read: deny
      database.write: deny
      concurrency.spawn: deny
  transformers:
    match: ['internal/{domain}/transformers/**']
    allow_imports: [stdlib, self.domain]
    capabilities:
      database.read: deny
      database.write: deny
      network.outbound: deny
      concurrency.spawn: deny
capability_bindings:
  - package: github.com/company/database
    symbol: ExecuteMutation
    capabilities: [database.write]
  - package: github.com/company/database
    symbol: ExecuteQuery
    capabilities: [database.read]
  - package: github.com/company/messaging
    symbol: Publish
    capabilities: [event.publish]
```

Support remapping, additional/nested layers, module-relative paths, domain placeholders, build variants, test scopes and explicit exclusions. Reject ambiguous or unclassified packages in strict mode. Remapping replaces the old matcher. Existing custom adapters need only policy; generated adapters additionally need a template, runtime binding and conformance checks.

Capabilities include database.read/write/raw_sql/schema_modify, transaction.manage, network.inbound/outbound/raw_socket, event.publish/consume, concurrency.spawn/parallel/lock/channel/background, filesystem.read/write, process.execute, environment.read, state.transition, cache.read/write, secret.read, telemetry.emit and sensitive_data.log. Constraints such as maximum workers or required transaction must have explicit enforcement evidence.

Resolve functions, methods, generic instantiations and interface calls using go/types and SSA where justified. Distinguish direct effects from authorized delegation: adapter calling an approved command is legal even if the command writes the database. Unauthorized wrappers must not bypass rules. Unresolved required effects are UNKNOWN, not PASS.

## 7. Rule registry

```yaml
id: CON-002
name: unmanaged-goroutine
category: concurrency
severity: error
detector: {engine: go-analysis, analyzer: goroutine-spawn}
capability: concurrency.spawn
execution: {tiers: [commit, ci]}
remediation:
  strategy: agent
  guidance: Use an approved bounded lifecycle-managed mechanism.
limitations: [Direct AST analysis cannot detect every third-party goroutine.]
exceptions: {allowed: true, approval_required: true, expiration_required: true}
```

Every rule requires positive, negative, boundary and false-positive fixtures. IDs are stable; do not reuse IDs with changed meaning. Catalog below is a target, not verified detector coverage.

Existing uses of "operation" in stable rule names, graph IDs, API contracts and placeholder sentinels refer generically to executable business behavior. They do not imply an `operations/` package. Preserve those identifiers unless an explicit versioned migration requires a change.

## 8. Rule catalog

### Concurrency

| ID | Obligation | Detection |
|---|---|---|
| CON-001 | Data races | go test -race |
| CON-002 | Unmanaged goroutines | AST + policy |
| CON-003 | Unbounded goroutine creation | AST/SSA + tests |
| CON-004 | Goroutine leaks | goleak |
| CON-005 | WaitGroup misuse | vet/Staticcheck |
| CON-006 | Copied locks | copylocks |
| CON-007 | Deadlocks | timeout tests/traces |
| CON-008 | Unsafe mutable globals | custom analysis |
| CON-009 | Concurrent map access | race detector |
| CON-010 | Missing concurrency limit | capability policy |
| CON-011 | Blocking channels | analysis/tests |
| CON-012 | Busy-loop select | Staticcheck |
| CON-013 | Loop capture | Go-version-aware analysis |
| CON-014 | Atomic misuse | vet/Staticcheck |
| CON-015 | Unowned background work | architecture |
| CON-016 | Worker ignores cancellation | integration tests |
| CON-017 | Unsafe channel close | analysis/tests |
| CON-018 | Lock held during I/O | heuristic |
| CON-019 | Transaction anomalies | real database tests |
| CON-020 | Shutdown lifecycle | lifecycle tests |

### Memory and resources

MEM-001 goroutine retention (goleak/pprof); MEM-002 unbounded cache (policy/workload); MEM-003 collection growth (heuristic); MEM-004 backing array retention (heap profile); MEM-005 allocation regression (benchmarks); MEM-006 HTTP body close (bodyclose); MEM-007 SQL rows close (sqlclosecheck); MEM-008 row errors (rowserrcheck); MEM-009 cancellation (lostcancel); MEM-010 file descriptor leak (resource tests); MEM-011 timer lifecycle (version-aware); MEM-012 request memory (load tests); MEM-013 unbounded response read (AST/policy); MEM-014 retained heap regression (repeated workloads); MEM-015 request body limit (adapter policy); MEM-016 connection creation (integration); MEM-017 error-path cleanup (analysis/tests); MEM-018 queue growth (runtime tests).

### Context and lifecycle

CTX-001 missing cancel; CTX-002 propagation; CTX-003 replacement with Background; CTX-004 external deadline; CTX-005 context-free database operation; CTX-006 worker cancellation; CTX-007 unbounded retry; CTX-008 graceful shutdown; CTX-009 detached work ownership; CTX-010 long-lived context retention. Use lostcancel, contextcheck, resolved symbols, generated policies and lifecycle tests.

### Architecture

ARC-001 folder structure; ARC-002 forbidden import; ARC-003 cross-domain boundary; ARC-004 domain infrastructure dependency; ARC-005 query mutation; ARC-006 unauthorized external call; ARC-007 forbidden adapter behavior; ARC-008 workflow state mutation; ARC-009 dependency cycle; ARC-010 unapproved package; ARC-011 operation signature; ARC-012 generated drift; ARC-013 unmanaged concurrency; ARC-014 undeclared side effect; ARC-015 transaction boundary; ARC-016 unclassified package; ARC-017 ambiguous layer; ARC-018 shared package restriction; ARC-019 cross-service internal import; ARC-020 source ownership. Use filesystem, Git, package graph, AST, types and capability analysis.

### Database

DB-001 sqlc regeneration drift; DB-002 invalid SQL (sqlc vet); DB-003 unsafe migration (migration lint); DB-004 injection; DB-005 undeclared access; DB-006 transaction required; DB-007 state mutation; DB-008 N+1 (query-count tests); DB-009 unbounded lists; DB-010 query plans; DB-011 tenant isolation; DB-012 lost update; DB-013 duplicate mutation; DB-014 pool exhaustion; DB-015 applied migration immutability; DB-016 isolation; DB-017 external I/O inside transaction; DB-018 rollback; DB-019 data ownership; DB-020 outbox atomicity. Use real PostgreSQL, not just mocks.

### Security

SEC-001 vulnerable dependencies (govulncheck); SEC-002 secrets (Gitleaks); SEC-003 SQL injection; SEC-004 command injection; SEC-005 filesystem access; SEC-006 SSRF; SEC-007 authorization; SEC-008 tenant isolation; SEC-009 sensitive logging; SEC-010 TLS; SEC-011 cryptography; SEC-012 IAM permissions; SEC-013 outbound communication; SEC-014 response exposure; SEC-015 deserialization; SEC-016 upload size; SEC-017 input validation; SEC-018 secret access; SEC-019 suppression; SEC-020 policy modification. Combine gosec, capability restrictions and negative tests; redact sensitive diagnostics.

### Performance

PERF-001 CPU; PERF-002 allocations; PERF-003 database round trips; PERF-004 external calls; PERF-005 SQL plans; PERF-006 cold start; PERF-007 latency; PERF-008 lock contention; PERF-009 blocking; PERF-010 serialization; PERF-011 batch bounds; PERF-012 artifact size; PERF-013 memory; PERF-014 connection reuse; PERF-015 queue saturation. Use benchmarks, benchstat, pprof, runtime/metrics and k6; workload-specific thresholds only.

### Contracts and graph conformance

CTR-001 API breaking change; CTR-002 event schema; CTR-003 undeclared endpoint; CTR-004 client drift; CTR-005 provider contract; CTR-006 consumer contract; CTR-007 version; CTR-008 service dependency; CTR-009 deployment compatibility; CTR-010 communication policy.

GRF-001 missing operation; GRF-002 placeholder; GRF-003 signature; GRF-004 unreachable node; GRF-005 transition mismatch; GRF-006 undeclared capability; GRF-007 acceptance obligation; GRF-008 side effect; GRF-009 generated drift; GRF-010 traceability; GRF-011 invalid reference; GRF-012 terminal state; GRF-013 error path; GRF-014 invariant; GRF-015 unauthorized specification change.

General quality: formatting, ignored errors, wrapping, nil dereferences, unused code, complexity, duplication, forbidden calls, dependency hygiene, test assertions and suppression hygiene.

## 9. Reuse mature tools

Use golangci-lint, Staticcheck, go vet, gofmt/gofumpt, errcheck, errorlint, ineffassign, unused, gocyclo, gocognit, dupl, depguard, forbidigo, NilAway, exhaustive, nolintlint, bodyclose, sqlclosecheck, rowserrcheck, contextcheck, lostcancel, race detector, goleak, pprof, benchstat, govulncheck, gosec, Gitleaks, sqlc, Atlas or approved migration analyzer, oasdiff, Buf and Pact where applicable. Verify maintenance, license, versions, machine-readable outputs and actual coverage. Avoid duplicate analyzer execution. Pin versions and verify artifacts.

## 10. Analysis and dynamic verification

Use cheapest sufficient level: filesystem/Git, AST, types, dependency graph, SSA/control-flow, dynamic tests. No whole-program SSA by default.

Business layers deny unmanaged goroutines; infrastructure workers may own explicit concurrency. Approved mechanisms include bounded errgroup, lifecycle-managed workers, durable workflows and outbox. Require cancellation, error propagation, concurrency bounds, shutdown and panic policy. Do not automatically replace arbitrary goroutines without understanding semantics.

Run `go test -race ./...` per applicable module with supported CGO/compiler, deadlines and representative concurrent tests. A pass only covers exercised paths. Optional `goleak.VerifyTestMain(m)` instrumentation must preserve existing TestMain and lifecycle; require approval for test edits. Memory regression: isolated process, warmup, repeat equivalent workloads, comparable post-GC measurements, retained heap/goroutine counts, statistical tolerance and profiles. High memory alone is not a leak. Database tests must exercise lost updates, rollback, idempotency, isolation and outbox atomicity separately from Go race tests. Fault injection only in isolated approved environments.

## 11. Business conformance and ownership

Feature manifests reference entities, commands, queries, workflows, connectors, contracts and approved acceptance scenarios. Generate modeled workflow sequencing, branches, transaction boundaries, errors and outbox behavior, plus standard command/query actions whose semantics are fully specified. AI implements assigned custom command/query action bodies and local helpers in the same processing layer. Custom action internals may own validation order, authorization checks and transaction behavior; these need analysis and independent behavioral evidence rather than a blanket claim of correctness by construction. Use independently approved acceptance tests, negative authorization cases, concurrency tests and feature traceability. Static analysis cannot prove arbitrary program equivalence; runtime observations cover only observed paths.

Compiler owns generated domain contracts, adapters, workflows, standard action files and wiring. Assigned custom command/query files are agent-editable. Track generated versus editable ownership per file; directory membership alone never grants editing permission. Generate protected contract/signature checks without wrapping each custom action in another processing layer. oapi-codegen owns generated HTTP files; Goraph owns any generated adapter mappings and endpoint-to-action bindings. Explicitly assigned custom transport mapping files are integration work and contain no business orchestration. Integration agents are separately authorized for connectors and approved custom SQL. sqlc owns generated bindings. Applied migrations are immutable. Specs, acceptance criteria and policy require approved changes. Use scoped filesystem access, protected CI and reviews; AGENTS.md is not a security boundary.

```go
func ApproveLeave(ctx context.Context, input domain.ApproveLeaveInput) (domain.ApproveLeaveOutput, error) {
    // TODO(goraph): implement hrm.leave.approve
    panic("goraph: unimplemented operation")
}
```

Check required signatures, marker, sentinel panic/error and acceptance evidence. Do not block unrelated TODOs. Preserve the exact placeholder sentinel shown above. Regenerate protected files in a temporary directory and compare against the ownership manifest, including generated standard action files; never overwrite implemented custom commands/queries. Report incompatible signatures and orphaned implementations.

## 12. Diagnostics and remediation

```json
{"schema_version":1,"rule_id":"ARC-005","severity":"error","status":"FAIL","location":{"file":"internal/leave/queries/get_balance.go","line":28},"capability":"database.write","expected":"read-only","actual":"db.UpdateLeaveBalance","evidence":{"detector":"go-types","call_path":["GetBalance","UpdateLeaveBalance"]},"remediation":{"strategy":"agent","instruction":"Move mutation to an authorized command while preserving transaction semantics."},"fingerprint":"stable-fingerprint"}
```

Statuses: PASS, FAIL, UNKNOWN, SKIPPED, EXEMPT, BASELINED, ERROR. Required UNKNOWN/ERROR block unless approved alternative evidence exists. Missing tools never pass. Stable fingerprints should survive unrelated line movement. Reports: terminal, JSON, JSONL, SARIF, Markdown. Safe deterministic fixes only for proven transformations; agent repairs authorized implementation; human approval for policy, contracts, specs, migration or acceptance changes. Limit repair iterations; rerun targeted and required CI checks. Never weaken tests, suppress rules or fabricate evidence.

## 13. Existing repository installation

```bash
goraph guard detect
goraph guard init
goraph guard install
goraph arch inspect
goraph arch init --profile domain-cqrs
goraph guard check
goraph guard baseline create
goraph guard hooks install
goraph guard ci init
```

Install .goraph/guard.yaml, architecture.yaml, tools.lock, baseline.json, exceptions.yaml; integrate existing hooks and CI without overwriting. Dry-run, explicit changes, idempotence, uninstall owned integrations. No application source changes by default; instrumentation optional. Baseline individually approved fingerprints, not counts; block new violations and retire resolved entries. Critical security findings require separate approval. Exceptions narrow, justified, approved and expiring. Protect policy and baselines from untrusted PR changes.

### Native-profile migration from the earlier proposal

Inventory former `operations/` implementations and graph bindings. Move single-action processing into its command/query implementation; move composition of independent business actions into workflows. Preserve authorization, error behavior, effects and transaction semantics, with one declared transaction owner for each execution path. Update adapters to call the resulting action or workflow directly; remove redundant forwarding paths after references are migrated.

Update the native package policy, templates, imports, graph bindings, source maps, tests and ownership manifest together. Preserve stable business IDs and diagnostic IDs; explicitly version any graph-kind or contract migration. Regenerate owned outputs and retain custom bodies. Verify allowed direct adapter calls, rejected hidden action composition, query immutability and atomic rollback across workflow-owned transactions. Do not silently delete orphaned custom files or weaken existing gates. This is a deliberate native-profile migration, not a forced restructure of existing repositories using custom profiles.

## 14. Execution tiers and monorepo

Commit: formatting, placeholders, ownership, architecture, fast lint, staged secret scan. PR: static analysis, race, configured leak tests, integration, security, contracts, generated integrity, acceptance. Scheduled: full workspace, fuzzing, memory/performance, load, fault injection. Runtime: existing telemetry for heap, goroutines, saturation, latency, queue and workflow evidence. Hooks advisory; CI authoritative.

Support go.work and multiple go.mod files, per-app profiles, shared packages and independent deployment. Initially run full verification. Later affected analysis uses changed files, reverse imports, shared runtime, contracts, features and build/policy changes. Unknown dependency scope triggers broader verification; periodic full runs remain required.

## 15. CLI and CI

Proposed commands: `goraph guard detect|init|install|doctor|check`, `check --tier commit|ci|deep`, `--affected`, `--category concurrency`, `--format json|sarif`, `guard fix --safe`, `guard explain CON-002`, `guard baseline create|inspect`, `guard hooks install`, `guard ci init`; `arch inspect|init|validate-policy|check|diff|diagram`, `diagram --expected|--actual`; `rules list|explain`, `capabilities list|explain`, `conformance check --feature ID`, `conformance report`. Deterministic ordering, explicit timeouts, no implicit mutations. Exit 0 pass, 1 violations, 2 configuration error, 3 required validator failure.

GitHub Actions: checkout with needed history, setup pinned Go, install verified pinned Goraph and tools, provision test infrastructure, run guard check --tier ci, publish reports and enforce required status. Protect authoritative policy, CI workflow and acceptance evidence from PR tampering; minimal permissions. Architecture diagrams derive from source or policy, not duplicate handwritten truth.

## 16. Implementation layout

Adapt to actual repository; avoid unnecessary packages. Suggested boundaries: cmd/goraph, internal/discovery, sourceindex, architecture, capabilities, validation (registry/policy/engine/analyzers/runners/diagnostics/reporters/remediation), toolmanager, installation, conformance; profiles, rules, schemas, testdata and docs.

## 17. Testing the engine

Use go/analysis/analysistest for positive/negative and false-positive fixtures. Test aliases, receiver methods, generics, custom SDKs, authorized delegation, unauthorized wrappers, interface dispatch, unresolved calls, nested/ambiguous layers, unclassified packages, build tags, multi-module workspaces and test scopes. Isolate deliberately defective race/leak/deadlock fixtures. Test tool crashes, missing tools, timeouts, cancellation, malformed output and duplicate findings. Test profile conflicts, mandatory policy, baseline fingerprint stability, expired exceptions and UNKNOWN handling.

For the revised native profile, test direct adapter-to-command/query dispatch, workflow action composition, allowed supporting reads/local helpers, rejected hidden action chains and query mutation, per-file generated ownership, standalone command transactions, workflow-owned atomic rollback without inner commits, and independently committed durable steps with retry evidence. Verify synchronous composition separately from durable-runtime support.

## 18. Roadmap and acceptance

| Phase | Deliverable | Acceptance |
|---|---|---|
| 0 | Audit current Goraph/Lean Go, tool matrix, ADRs, formal schemas | Small vertical slice selected; limitations documented |
| 1 | Registry, policy, runners, JSON/terminal, golangci-lint | Existing Go repo validated without runtime changes; tool errors distinct |
| 2 | Package index, layers, imports, diagrams | Custom delivery layer works declaratively; forbidden edges and ambiguity fail |
| 3 | Capabilities, SDK symbols, delegation | Query mutation and unmanaged goroutine fail; authorized delegation passes |
| 4 | Race, goleak, context/resources, memory test interface | Deliberate race/leak fixtures fail; approved bounded concurrency passes |
| 5 | Install, baseline, exceptions, hooks, CI, SARIF | Existing hooks preserved; new violations block; policy cannot silently weaken |
| 6 | sqlc, migrations, transactions, idempotency, fault injection | Real database negative fixtures fail |
| 7 | Graph conformance, generated integrity, acceptance, traceability | Deliberate graph drift, incorrect action behavior and hidden orchestration rejected by required evidence |
| 8 | Justified SSA, affected analysis, contracts, performance | Conservative scope and measured regression tests |

MVP phases 1–5: standalone Go validation, configurable architecture, custom SDK bindings, direct goroutine checks, context/resource checks, race and optional goleak, structured diagnostics, baselines, hooks and CI. Defer universal memory leak detection, arbitrary equivalence, graphical editor, generic plugin marketplace, distributed analysis and automatic arbitrary business repair. No multi-language phase.

## 19. Coding-agent instructions and definition of done

First deliver repository assessment, reusable component inventory, feasibility/tool matrix, ADRs, formal configuration/rule/diagnostic schemas, milestones and a minimal vertical slice. Demonstrate installation into existing Go code, custom delivery layer, allowed/denied imports, proprietary database SDK classification, forbidden mutation, unmanaged goroutine, deliberately exercised race, actionable JSON, CI rejection and successful authorized remediation.

- [ ] Standalone existing Go repository validation; no runtime dependency or default source changes.
- [ ] Pinned tools, existing lint configuration preserved.
- [ ] Declarative custom layers and SDK capabilities; authorized delegation supported.
- [ ] Forbidden imports, classified mutations and unmanaged goroutines detected.
- [ ] Race and leak test integration with documented limitations.
- [ ] Required tool failures and unknown obligations block CI.
- [ ] Approved baseline and exceptions; new violations blocked.
- [ ] Actionable JSON, reproducible CI and positive/negative analyzer fixtures.
- [ ] Guardrails independent of compiler; no multi-language abstractions.
- [ ] Native profile has one command/query processing layer; adapters dispatch directly and workflows compose business actions.
- [ ] Generated and custom action ownership is checked per file; no replacement service/use-case wrapper.
- [ ] Declared transaction ownership and synchronous/durable workflow semantics have separate verification evidence where implemented.
- [ ] HTTP services selected for the echo-oapi profile meet Section 20's contract, middleware, authentication, and response verification gates.

Do not implement all rules at once or weaken existing quality gates. Verify each detector before claiming coverage. This proposal contains illustrative APIs and unverified tool compatibility; investigate the actual repository before implementing.

## 20. HTTP adapter profile: oapi-codegen and Echo

### 20.1 Scope and dependency baseline

Apply this profile to new GoRaph-generated HTTP services and to existing services that explicitly adopt it. Existing Echo v4 applications need a separate compatibility migration; do not mix v4 and v5 types or silently upgrade unrelated repositories. Keep standalone architecture/guardrails usable without Echo or OpenAPI runtime dependencies.

The following published versions were checked on 2026-12-04. They form the proposed pinned baseline; they have not been compiled together in the target repository during preparation of this plan. Confirm the combined module graph with the vertical slice before adoption. All links in this section are primary project documentation or source.

| Dependency | Proposed pin | Responsibility | Evidence |
|---|---|---|---|
| Go toolchain | Supported, patched Go 1.26 or newer; lock an exact patch in CI | Build tools and application | [oapi-codegen published documentation](https://pkg.go.dev/github.com/oapi-codegen/oapi-codegen/v2) |
| github.com/oapi-codegen/oapi-codegen/v2 | v2.9.0 | Generate HTTP DTOs, server interfaces and wrappers | [Published versions](https://pkg.go.dev/github.com/oapi-codegen/oapi-codegen/v2?tab=versions) |
| github.com/oapi-codegen/runtime | v1.9.1 | Generated binding/runtime helpers | [Published versions](https://pkg.go.dev/github.com/oapi-codegen/runtime?tab=versions) |
| github.com/labstack/echo/v5 | v5.4.7 | HTTP router and transport framework | [Published versions](https://pkg.go.dev/github.com/labstack/echo/v5?tab=versions) |
| github.com/oapi-codegen/echo-v5-middleware | v0.3.0 | OpenAPI request and security validation integration | [Published package](https://pkg.go.dev/github.com/oapi-codegen/echo-v5-middleware) |

The validation middleware is a pre-v1 module. Lock transitive versions in go.mod/go.sum; do not independently upgrade kin-openapi without exercising the integration matrix. The chosen generator/runtime/middleware require Go 1.26 even though Echo alone can have a lower minimum. Use the current github.com/oapi-codegen module paths.

For existing Echo v4 code, the compatible generator switch is echo-server and the validator module is github.com/oapi-codegen/echo-middleware. For the selected Echo v5 profile, use echo5-server and github.com/oapi-codegen/echo-v5-middleware. No invented echo-middleware/v2 module is part of this design.

### 20.2 Architecture and file ownership

The HTTP adapter receives a typed request, translates transport values into a domain input, invokes one command/query or workflow, and maps the result into the declared HTTP response. Echo contexts, response writers, generated HTTP request/response types, and HTTP status decisions do not enter domain, commands, queries, or workflows. Those layers receive context.Context and domain-owned values or explicitly injected capabilities.

Illustrative layout for one domain; use unique namespaces and deliberate composition if a service publishes several domain contracts:

```text
api/hrm.openapi.yaml
api/hrm.oapi-codegen.yaml
internal/hrm/domain/
internal/hrm/commands/
internal/hrm/queries/
internal/hrm/workflows/
internal/hrm/adapters/httpapi/api.gen.go
internal/hrm/adapters/httpapi/handler.gen.go
internal/hrm/adapters/httpapi/handler.go
internal/server/http.go
internal/server/middleware/
internal/server/problem/
internal/external/db/
```

- api.gen.go is owned by oapi-codegen. Never patch generated output to add behavior.
- handler.gen.go is optional Goraph-generated transport mapping. handler.go holds explicitly assigned custom transport mapping where generation is insufficient. A concrete endpoint has one mapping implementation, not a generated forwarding chain plus a second processing implementation.
- All business processing stays in commands/queries; multi-action business composition stays in workflows. OpenAPI operationId is an HTTP identifier, not an application operations layer.
- The server package assembles dependencies, installs middleware, and registers generated routes. Middleware and problem formatting are transport infrastructure, not another business-processing layer.
- Track ownership per file in the existing manifest. Custom adapter files are not globally writable just because their directory contains generated files.
- HTTP authentication creates a typed principal available through the request context. Any shared principal/context helper is a small transport-independent technical contract; do not pass a mutable Echo context downwards.

### 20.3 Contract ownership and OpenAPI conventions

Choose one authority for each fact. In graph-native projects, the approved GoRaph HTTP contract model emits the OpenAPI document; oapi-codegen consumes that document. Changes go through the authoritative model, and CI rejects generated OpenAPI drift. For an existing OpenAPI-first service, its approved OpenAPI document remains the HTTP authority and graph bindings refer to stable operationId values. Do not make graph metadata and OpenAPI independently editable authorities for the same path, type, security requirement, or status mapping.

Use an explicit OpenAPI 3.1.0 dialect for new contracts and a tested subset of supported schema features. The current generator supports OpenAPI 3.0 and 3.1; selected 3.2 features do not imply complete 3.2 support. Existing 3.0 contracts may remain 3.0 until a deliberate migration. Validate all schemas with the pinned loader and test the precise features used. Avoid unconstrained union schemas that generate any for important business inputs. [Generator support](https://pkg.go.dev/github.com/oapi-codegen/oapi-codegen/v2)

Contract rules:

1. Stable, unique operationId values map to approved commands, queries, or workflows. Keep names independent of Go source filenames where practical.
2. Define required properties, ranges, lengths, collection limits, formats, enums, and supported content types. Deliberately set additionalProperties for write DTOs; reject unexpected privileged fields. No implicit mass assignment into domain or sqlc models.
3. Define PATCH semantics for absent, explicit null, and supplied values. Test the generated representation before relying on it; do not collapse these states unintentionally.
4. State pagination bounds and deterministic ordering; define cursor contracts where appropriate. Use precise decimal/identifier/date representations suitable for the domain instead of accidental float or timezone conversion.
5. Declare expected success and error responses, including relevant headers. Reuse one Problem schema. Include middleware-originated 400/401/403/413/415/429/500/503 where applicable, not only handler success responses.
6. Declare security explicitly at the contract or endpoint level and make public overrides intentional. A generated security annotation is not authentication enforcement.
7. Keep examples synthetic and free of patient data, credentials, or production identifiers. Publish documentation only under an explicit access policy.
8. Keep external references local and versioned. Validate compatibility against released contracts before merge.

### 20.4 Generation configuration and reproducibility

The following configuration targets Echo v5; output paths are interpreted by the repository's documented generation command. Run it from the repository root. Pin the configuration schema to the generator version. [Tagged configuration](https://github.com/oapi-codegen/oapi-codegen/blob/v2.9.0/docs/configuration.md)

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/oapi-codegen/oapi-codegen/v2.9.0/configuration-schema.json
package: httpapi
generate:
  echo5-server: true
  strict-server: true
  models: true
  embedded-spec: true
output: internal/hrm/adapters/httpapi/api.gen.go
allow-remote-refs-from: []
```

Bootstrap the selected versions deliberately, then commit go.mod and go.sum:

```sh
go get -tool github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
go get github.com/labstack/echo/v5@v5.4.7 github.com/oapi-codegen/runtime@v1.9.1 github.com/oapi-codegen/echo-v5-middleware@v0.3.0
go tool oapi-codegen -config api/hrm.oapi-codegen.yaml api/hrm.openapi.yaml
go mod tidy
```

CI installs the locked toolchain, downloads locked modules, runs generation, checks all tracked generated diffs and unexpected untracked outputs, then compiles and tests. Never use @latest in CI. The graph-to-OpenAPI and OpenAPI-to-Go stages both need reproducible outputs. Avoid custom oapi templates unless an actual capability gap is proven and their maintenance/versioning is accepted. Use oasdiff or an approved equivalent for released API compatibility.

### 20.5 Strict adapter integration

The selected Echo generator exposes NewStrictHandler(implementation, strictMiddlewares), which returns its generated ServerInterface. Register that wrapper through RegisterHandlers or the matching generated registration function. Echo's strict template does not expose NewStrictHandlerWithOptions or net/http's StrictHTTPServerOptions. Binding, implementation, and response-writing errors return through Echo's error path. [Tagged strict template](https://github.com/oapi-codegen/oapi-codegen/blob/v2.9.0/pkg/codegen/templates/strict/strict-echo.tmpl)

The generated strict implementation receives context.Context and a typed request object and returns a typed response object plus error. The Echo wrapper passes the request's context. Echo v5 middleware uses *echo.Context; do not copy v4 echo.Context signatures. Expected business failures are mapped by the adapter into declared typed responses using the shared Problem policy; unexpected errors flow to the central error handler.

Strict generation supplies typed binding and response shapes; it does not replace runtime request-schema validation, resource authorization, or response contract tests. Validate the actual serialized response in integration tests. Do not add a second generic bind/validate step that reinterprets the request.

Keep strict middleware minimal. In the inspected template, the last strict middleware in the slice executes outermost, unlike Echo e.Use ordering. Prefer Echo middleware for HTTP concerns; where strict middleware is necessary, explicitly test its order.

### 20.6 Validator setup and validated-body integrity

Load the embedded specification once at startup, check all load/validation errors, then construct the matching echo-v5-middleware validator. Create an immutable runtime validation view rather than mutating shared documentation data during requests. Mount the validator on every generated API route/group. Operational endpoints use their own explicit policies.

Use OapiRequestValidatorWithOptions and a real openapi3filter.Options.AuthenticationFunc for secured endpoints. Decide server/host validation deliberately behind a gateway. DoNotValidateServers mutates spec.Servers at construction; use it only on the runtime copy when host enforcement is owned by the trusted edge. SilenceServersWarning alone does not disable validation. If routes are mounted under a prefix absent from the contract paths, set Options.Prefix consistently; do not encode the prefix both in paths and in the mount. Test encoded paths, base paths, 404, 405, and preflight handling. [Pinned validator source](https://github.com/oapi-codegen/echo-v5-middleware/blob/v0.3.0/oapi_validate.go)

Preserve validated-body integrity: keep DiscardValidatedValue false, retain Echo's DefaultBinder, and put any body wrapper/limit/decompression before the OpenAPI validator. This lets the strict server bind the same decoded value that validation accepted. A custom Echo Binder takes a different generated path and must not be introduced without targeted security and equivalence tests. The generator/runtime/validator security fix must be applied as a compatible set; regeneration is part of an upgrade. [Security release](https://github.com/oapi-codegen/oapi-codegen/releases) [Validated-body behavior](https://github.com/oapi-codegen/echo-v5-middleware)

Test casing collisions such as role/ROLE, duplicate-member policy, wrong content types, malformed JSON, forbidden extra fields, and body values that contradict path/query identifiers. The new default binding behavior must never be silently bypassed by later middleware replacing Request.Body.

### 20.7 Middleware execution order

Use one explicit ordered registration function and endpoint-specific overrides. The following is the proposed inbound execution order, outermost to innermost. Echo e.Use executes the first registered middleware first; do not confuse that with the strict middleware slice order. e.Pre is for justified pre-routing transformations; avoid broad rewrites or canonicalization that can disagree with authentication or OpenAPI path matching. [Echo implementation](https://github.com/labstack/echo/blob/v5.4.7/echo.go)

| Order | Responsibility | Default and placement rationale |
|---|---|---|
| 1 | Request ID | Generate a bounded identifier; accept supplied IDs only under a validated trusted-edge policy. Return the ID and put it in request context. |
| 2 | HTTP tracing/metrics | Install once when telemetry is configured; establish trace context before logging and observe the final response after error mapping. |
| 3 | Structured access log | Use RequestLogger with HandleError:true and a field whitelist. It observes mapped errors and recovered panics. |
| 4 | Panic recovery | Return a sanitized failure through the central error path; capture only useful restricted diagnostic context. |
| 5 | Security/cache headers | Explicit JSON API policy; sensitive responses default to no-store. |
| 6 | CORS, if required | Answer legitimate browser preflights before authentication/schema validation. |
| 7 | Request context budget | Establish cancellation before auth and handler I/O; use endpoint budgets. |
| 8 | Coarse overload/abuse gate, if required | Cheap early protection before expensive body parsing; prefer edge/shared enforcement where appropriate. |
| 9 | Body limit | Bound actual bytes consumed before the validator reads the body. |
| 10 | OpenAPI validator and authentication | Validate the declared request and security requirements using the verified identity implementation. |
| 11 | Principal/tenant quota, if required | Key on verified identity after security succeeds; do not use untrusted tenant headers. |
| 12 | Generated strict wrapper and thin adapter | Bind the validated value, map transport/domain types, and dispatch one action or workflow. |

Retain required early headers on failure responses. Any optional request decompression runs before validation with both compressed and expanded limits. Add route-specific CSRF protection before business execution for cookie-authenticated browser mutations. Verify its chosen order and errors against the shared problem policy.

### 20.8 Logging, tracing, and panic behavior

Use log/slog JSON output and RequestLoggerWithConfig. Collect method, route template, status, duration, request ID, and bounded diagnostic identifiers; correlate trace/span IDs where available. Do not enable raw URI, query, body, form, arbitrary header, cookie, or Authorization logging. Redact validation failures before returning or logging them because they can include submitted values. Avoid patient IDs and arbitrary tenant IDs as metric labels. [Request logger](https://echo.labstack.com/middleware/logger/)

With HandleError:true the request logger invokes the central error handler before recording the response, and the error may subsequently reach Echo again. The central handler must stop when the response is committed. One component owns each access-log entry; avoid duplicate logging at every return. A business audit record is separate from access logging and is emitted by the authorized business action, with appropriate transaction/outbox semantics where required.

For Echo v5, use the official github.com/labstack/echo-otel/v5 integration if selected and pin its inspected version; do not mix in a v4 otelecho example. Choose one metrics collection path to avoid double counting. Trace business action/workflow IDs from GoRaph without attaching sensitive payloads. [Echo OpenTelemetry](https://echo.labstack.com/middleware/open-telemetry/)

Echo v5 Recover returns a recovered error upstream; v4's DisableErrorHandler option is not part of this API. Prefer DisableStackAll:true and restricted logging of the current failure. Normalize recovered panics to 500 even if the recovered value resembles a status-bearing application error. An HTTP Recover middleware does not supervise detached goroutines; those retain the existing worker/lifecycle rules. [Recover source](https://github.com/labstack/echo/blob/v5.4.7/middleware/recover.go)

### 20.9 Authentication, authorization, and tenancy

Make OpenAPI security enforceable through one credential-verification implementation. Avoid a blanket mandatory JWT middleware that overrides public endpoints or alternative schemes. For bearer JWTs, verify signatures, allowed algorithms, issuer, audience, expiry/not-before and trusted key rotation with the chosen supported verifier. Cache verified key material with bounded refresh; never fetch a token-supplied arbitrary key URL. Select a verifier only after inspecting the actual identity provider and module compatibility.

Security requirement lists are OR alternatives; schemes within a requirement object are AND. A public endpoint intentionally overrides inherited security. HTTP bearer requirements use an empty scopes array; OAuth2/OpenID Connect schemes can name required scopes. Do not use unverified scope strings or generated annotations as authorization. Test alternative schemes without leaking the principal from a partially successful branch. Cache request-local verification results carefully so one request is not cryptographically verified repeatedly. [OpenAPI security semantics](https://spec.openapis.org/oas/v3.1.0.html#security-requirement-object)

Store the accepted typed principal in the HTTP request's context for strict handlers. Tenant selection must be authorized against trusted claims/membership. Commands and queries enforce tenant/resource permissions at the business boundary so worker or non-HTTP entry points cannot bypass them. Resource IDs and role fields supplied in DTOs are untrusted.

Pinned-version integration detail: echo-v5-middleware v0.3.0 builds the callback context from context.Background(). In AuthenticationFunc, derive cancellation/deadlines for verifier/JWKS/network work from input.RequestValidationInput.Request.Context(), or GetEchoContext(ctx).Request().Context(). Do not use the callback ctx alone as the request budget. If setting the accepted principal through Echo, ensure the request context seen by the strict handler contains it. Test deadline/trace/principal propagation. [Tagged validator source](https://github.com/oapi-codegen/echo-v5-middleware/blob/v0.3.0/oapi_validate.go)

Return explicit typed/status-bearing authentication failures and normalize them: missing or invalid credentials become 401 with the appropriate WWW-Authenticate challenge; valid identity with insufficient access becomes 403. The validator's generic security failure can otherwise default to 403. Keep externally visible details safe, and define resource-existence masking as an explicit application policy.

### 20.10 One HTTP error contract

Use RFC 9457 application/problem+json with a shared schema and formatting policy. Expected typed business responses and central middleware/unexpected-error responses use the same shape. Suggested fields are type, title, status, a safe detail, an opaque instance, and a requestId extension. Field validation extensions include safe field pointers/codes rather than supplied values. [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457.html)

Proposed status policy, documented per endpoint:

| Condition | Status |
|---|---|
| Malformed input or request-schema failure | 400 |
| Missing/invalid credentials | 401, preserving WWW-Authenticate |
| Authenticated but forbidden | 403 |
| Missing route/resource under the chosen disclosure policy | 404 |
| Unsupported method | 405, preserving Allow |
| Business/version/idempotency conflict | 409 |
| Body exceeds the endpoint limit | 413 |
| Unsupported request content type | 415 |
| Semantically invalid domain input, if declared | 422 |
| Quota or rate limit | 429, with Retry-After when meaningful |
| Unexpected failure or panic | 500 with generic public detail |
| Service processing deadline/temporary unavailability | 503 under the chosen API policy |

Use 504 only where the service is acting as a gateway and that is the actual failure; do not convert all context cancellations into one code. A disconnected client may no longer receive a response. Preserve error causes internally and classify wrapped errors with errors.Is/errors.As. Normalize validator-wrapped body-limit and authentication errors without flattening everything into 400.

Echo v5 central handler signature is func(c *echo.Context, err error). Use echo.UnwrapResponse(c.Response()) to check whether a response is committed before writing. Respect HEAD semantics. Preserve CORS, request-ID, challenge, Retry-After, and Allow headers as applicable; remove stale Content-Length, Content-Encoding, or Content-Disposition before emitting a replacement error body. Do not expose raw error strings, SQL, secrets, stack traces or PHI. [Echo error handling](https://echo.labstack.com/guide/error-handling/) [Echo changelog](https://github.com/labstack/echo/blob/master/CHANGELOG.md)

### 20.11 Resource limits and lifecycle

Starting values below are proposed defaults for short JSON APIs, not universal service limits. Tune them against gateway limits, measured latency, payloads and downstream budgets; make deployment overrides explicit.

| Setting | Initial profile value |
|---|---|
| JSON request body | 2 MiB; per-route smaller/larger limits where justified |
| Request context budget | 10 seconds |
| http.Server ReadHeaderTimeout | 5 seconds |
| http.Server ReadTimeout | 15 seconds for the short-JSON listener |
| http.Server WriteTimeout | 20 seconds for the short-JSON listener |
| http.Server IdleTimeout | 60 seconds |
| http.Server MaxHeaderBytes | 32 KiB |
| Graceful shutdown budget | 15 seconds, coordinated with deployment termination grace |

Echo v5 BodyLimit takes an integer byte count: middleware.BodyLimit(2_097_152). It limits actual consumed bytes as well as Content-Length. Test oversized chunked bodies through the full validator path and retain 413. Prefer a separate bounded upload mechanism for large files rather than increasing every route's allowance. Keep request decompression disabled unless a contract requires it. [Body limit](https://echo.labstack.com/middleware/body-limit/)

Use ContextTimeout and context-aware SQL/HTTP calls. Cancellation is cooperative; it does not terminate a function that ignores context or substitute for socket timeouts. Avoid the old timeout pattern that runs handlers on detached goroutines. All outgoing calls have explicit deadlines; do not replace request contexts with Background. Streaming, SSE, WebSocket and long exports require separate budgets, validation behavior and shutdown handling. [Context timeout](https://echo.labstack.com/middleware/context-timeout/) [net/http server](https://pkg.go.dev/net/http#Server)

For a long-running server: construct the spec, verifier, connections and middleware once; set socket limits; handle startup errors; stop readiness before draining; shut down HTTP, owned workers, telemetry and pools with explicit bounded lifecycle ownership. Health endpoints expose minimal information. Metrics/pprof/documentation have separate access policy and are not unintentionally public.

For AWS Lambda: reuse immutable initialized dependencies across warm invocations, preserve the invocation/request deadline, and use the platform's lifecycle rather than assuming a permanent listener or background loop. Do not assume an existing Echo v4 Lambda adapter supports v5. Verify a v5-compatible bridge or a standard net/http adapter with the actual gateway event format; test method/path, repeated headers, cookies, binary bodies, request context and trusted proxy behavior. Application middleware limits remain useful, but http.Server socket settings are owned by the runtime/edge when no socket listener runs. Local in-memory quotas are not fleet-wide quotas.

### 20.12 Conditional middleware and deployment security

| Capability | Enable when | Required policy |
|---|---|---|
| CORS | Browser clients need cross-origin access | Exact origins/methods/headers; credential mode only when needed; explicit exposed headers; preflight before authentication. |
| CSRF | Browsers automatically attach credentials such as session cookies | Token/origin protection and secure cookie policy; pair with authorization on mutations. |
| Rate limiting | Abuse protection or principal/tenant quota is required | Separate coarse pre-auth protection from verified-identity quota; choose local or distributed semantics explicitly. |
| Compression | Measured benefit on eligible responses | Set thresholds and exclusions; avoid unsuitable sensitive or streaming responses; verify error and Content-Encoding handling. |
| Request decompression | A declared endpoint accepts compressed bodies | Enforce both compressed and expanded limits before validation. |
| Idempotency | Retried mutations need duplicate protection | Persistent scoped key, input fingerprint, atomic result ownership and concurrency behavior in the command/workflow; middleware only handles the transport contract. |

Do not activate middleware because it exists. Echo's in-memory limiter protects one process; enforce shared quotas at an appropriate gateway or shared store for replicas/Lambda. Bound limiter cardinality and expiration and choose fail-open/fail-closed behavior deliberately. [Rate limiter](https://echo.labstack.com/middleware/rate-limiter/)

CORS is a browser access policy, not authentication. Do not combine unrestricted origins with credentialed requests. Native/mobile or service-to-service bearer authentication does not justify blanket CSRF middleware. [CORS](https://echo.labstack.com/middleware/cors/) [CSRF](https://echo.labstack.com/middleware/csrf/)

Configure client-IP extraction and request-scheme extraction independently for the actual trusted proxy topology. Forwarded headers cannot be trusted merely because they are present. Trusted edges must overwrite them, and application access should prevent bypassing the assumed edge. This affects rate-limit keys, logs, redirects and HTTPS/HSTS decisions. Account for the RemoteAddr behavior of any Lambda adapter. [IP extraction](https://echo.labstack.com/guide/ip-address/) [Scheme extraction](https://echo.labstack.com/guide/request-scheme/)

Use explicit JSON API headers, including nosniff and safe cache/referrer policy; apply TLS and HSTS at the verified edge or listener. Serve HTML documentation under its own CSP. Inspect Secure options rather than assuming its defaults constitute an application-wide security policy. Avoid enabling proxy, arbitrary rewrite, method override, static-file serving or body-dump middleware on the API without a concrete requirement. [Secure middleware](https://echo.labstack.com/middleware/secure/)

### 20.13 GoRaph HTTP rules

These are proposed new rule IDs; check for collisions with the actual registry and retain all existing rule meanings. Implement evidence-backed checks rather than declaring the entire list covered immediately.

| Rule | Obligation | Evidence |
|---|---|---|
| HTTP-001 | Generator/config/schema/runtime/framework/validator versions are pinned coherently | Module/tool manifest and generator fixtures |
| HTTP-002 | OpenAPI and Go generated output reproduce cleanly | Regeneration and tracked/untracked output comparison |
| HTTP-003 | Every generated endpoint binds an approved command/query/workflow | Contract-to-source mapping and route inventory |
| HTTP-004 | Echo/HTTP DTO dependencies stay outside business processing | Resolved imports/types |
| HTTP-005 | Secured endpoints have real authentication; public overrides are explicit | Startup validation, route/security matrix, negative auth tests |
| HTTP-006 | Body limits precede validation; validated-value binding is preserved | Middleware configuration and casing/body-wrapper regression cases |
| HTTP-007 | Request deadline and typed identity reach authentication and business work | Canceled/timeout integration cases |
| HTTP-008 | Middleware and typed responses use the declared safe Problem contract | Serialized HTTP response tests |
| HTTP-009 | Queries remain read-only; tenant/resource checks apply to all entry points | Existing capability rules and authorization tests |
| HTTP-010 | Telemetry avoids sensitive payloads and duplicate events | Captured logger/exporter assertions with synthetic secrets |
| HTTP-011 | Trusted proxy, CORS, CSRF and rate-limit choices match deployment | Configuration validation and targeted request tests |
| HTTP-012 | Response contracts and compatibility are verified independently of strict types | OpenAPI response validation and released-contract diff |
| HTTP-013 | Lifecycle limits and route-specific exceptions are explicit | Server config and bounded shutdown/cancellation tests |
| HTTP-014 | Generated/editable adapter ownership is respected | Manifest, Git diff and generator checks |

### 20.14 Implementation sequence and acceptance

Implement one representative endpoint before applying the profile across the repository. This HTTP adoption work can run independently of building the full GoRaph guardrail platform.

1. Audit the real module/toolchain, current router, identity provider, HTTP entry points and deployment. Preserve existing authorization and compatibility behavior. Record the selected pins and actual resolved dependencies.
2. Approve one contract with synthetic examples, success responses, Problem errors and security. Define its binding to a single command/query or workflow.
3. Generate the strict Echo v5 transport and implement the thin mapping. Add an interface-satisfaction assertion. Confirm command/query APIs remain transport-independent.
4. Assemble middleware in the declared order; integrate verifier, error normalization, body/deadline limits and observability. Treat optional components as configuration-driven additions.
5. Run the integration cases below against the real Echo router and generated code. Correct assumptions about pinned APIs before scaling generation.
6. Add generation drift and API compatibility to CI; add only implemented HTTP rules with positive/negative fixtures. Produce a measured diff and rollout plan for additional endpoints.

Required integration evidence:

- Valid request reaches the intended action exactly once and produces a schema-valid response.
- Malformed JSON, invalid ranges/enums, unsupported content type and forbidden privileged fields are rejected before mutation.
- Casing-collision and the selected duplicate-key policy cannot cause handler input to differ from validated input; custom binders/body wrappers cannot bypass the guard.
- Fixed-length and chunked oversized requests retain 413 without executing the action.
- Missing, expired, wrong-audience, wrong-issuer and disallowed-algorithm credentials fail appropriately; valid identity with insufficient scope/resource/tenant access fails.
- Public routes, security OR/AND alternatives, and CORS preflight behave as declared without principal leakage between alternatives.
- Authentication I/O and downstream command/query work observe cancellation/deadline and the same verified principal; no response is written after ownership ends.
- Panic, binding failure, schema failure, quota rejection and domain errors produce safe Problem responses with preserved status/required headers.
- Error handling is safe when called after a committed response; each request has one access-log event and one intended HTTP instrumentation result.
- Synthetic sensitive values never appear in public errors, access logs, spans or metric labels.
- Adapter routing and validator matching agree on prefix, encoded path, method, 404 and 405 behavior.
- Generated code remains untouched, custom business bodies survive regeneration, and no processing wrapper/operations layer is introduced.
- Shutdown/draining or the selected Lambda bridge is tested under its actual deployment contract.

Verification status for this document: the dependency tags and relevant configuration/template/middleware APIs were researched against primary sources. The plan was checked for internal consistency. No application repository was supplied and no Go build or live middleware deployment was performed; the above cases are required implementation gates, not reported passing tests.

Goraph creates predictable Go applications, protects architecture, enforces engineering quality and verifies approved business intent. Go-native. Graph-first. Generation-driven. Continuously verified.
