# Goraph — Go-Native Validation, Architecture & Guardrails

Status: proposed implementation specification. Supersedes earlier multi-language plans.

## 1. Vision and mandatory scope

Goraph is a graph-first, generation-driven, continuously verified engineering framework exclusively for Go. Support existing Go services, libraries, CLIs, workers, serverless applications, single-module repositories and multi-module workspaces. SQL, sqlc, Mermaid, YAML and OpenAPI are engineering artifacts, not additional language targets. Exclude TypeScript, Nestflow, frontend generation, language-independent compiler abstractions and hypothetical language plugins. Follow the Lean Go philosophy: explicit dependencies, simple packages, no DI container or forwarding wrappers, deterministic generation, prevention before detection. Inspect https://github.com/tung-dnt/lean-go before changing its conventions; retain its original architecture as a distinct profile.

## 2. Product boundaries

- Guardrails: standalone Go quality, concurrency, memory, security, testing and performance checks.
- Architecture: configurable folder, import, capability and ownership policies.
- Compiler: protected domain contracts, adapters, operations, workflows, persistence and wiring; editable command/query placeholders.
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

Profiles: go-standard, go-strict, go-library, go-cli, go-http-service, go-worker, postgres, sqlc, aws-serverless, lean-go, domain-cqrs, goraph-native. Resolve defaults, profiles, organization policy, repository policy and approved scoped exceptions deterministically. Mandatory organization policy cannot be weakened by ordinary overrides. Reject unknown keys, conflicts and ambiguous classifications.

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
  commands/     # editable mutation leaf implementations
  queries/      # editable read-only leaf implementations
  operations/   # protected generated processing orchestration
  workflows/    # protected generated state machines
  adapters/     # protected generated transports
internal/external/db/          # SQL and sqlc output
internal/external/connectors/  # separately authorized integrations
internal/server/              # composition and lifecycle
```

```mermaid
flowchart TD
  Server --> Adapters
  Adapters --> Workflows
  Adapters --> Operations
  Workflows --> Operations
  Workflows --> Domain
  Operations --> Commands
  Operations --> Queries
  Operations --> Domain
  Commands --> Queries
  Commands --> Domain
  Queries --> Domain
  Commands --> Capabilities
  Queries --> ReadCapabilities
  Capabilities --> Infrastructure
  ReadCapabilities --> Infrastructure
```

Domain is pure; queries cannot mutate or invoke commands; commands cannot import adapters/workflows; adapters cannot bypass protected operations in native projects. Cross-domain edges require approval; cross-service internal imports are prohibited. Existing projects can declare a different architecture. Use package identities, not textual import aliases. Restrict raw database access and workflow state writes; use narrow typed capabilities where needed.

## 6. Custom layers and SDKs

Example policy (illustrative schema, formalize before implementation):

```yaml
version: 1
extends: domain-cqrs
layers:
  adapters:
    match: ['internal/{domain}/delivery/**']
    allow_imports: [stdlib, self.domain, self.operations, self.workflows, self.transformers, approved.transport]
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

Feature manifests reference entities, commands, queries, workflows, connectors, contracts and approved acceptance scenarios. Generate predictable processing control flow, validation order, transactions, errors and outbox behavior. AI implements only unresolved leaf logic. Use independently approved acceptance tests, negative authorization cases, concurrency tests and feature traceability. Static analysis cannot prove arbitrary program equivalence; runtime observations cover only observed paths.

Compiler owns domain, adapters, operations, workflows and generated wiring. Agents edit commands/queries only; integration agents separately authorized for connectors and approved custom SQL. sqlc owns generated bindings. Applied migrations immutable. Specs, acceptance criteria and policy require approved changes. Use scoped filesystem access, protected CI and reviews; AGENTS.md is not a security boundary.

```go
func ApproveLeave(ctx context.Context, input domain.ApproveLeaveInput) (domain.ApproveLeaveOutput, error) {
    // TODO(goraph): implement hrm.leave.approve
    panic("goraph: unimplemented operation")
}
```

Check required signatures, marker, sentinel panic/error and acceptance evidence. Do not block unrelated TODOs. Regenerate protected code in temporary directory and compare; never overwrite implemented commands/queries; report incompatible signatures and orphaned implementations.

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
| 7 | Graph conformance, generated integrity, acceptance, traceability | Deliberate graph drift and incorrect leaf behavior rejected by required evidence |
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

Do not implement all rules at once or weaken existing quality gates. Verify each detector before claiming coverage. This proposal contains illustrative APIs and unverified tool compatibility; investigate the actual repository before implementing.

Goraph creates predictable Go applications, protects architecture, enforces engineering quality and verifies approved business intent. Go-native. Graph-first. Generation-driven. Continuously verified.
