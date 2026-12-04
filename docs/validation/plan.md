# Validation milestones and the first vertical slice

Status: Phase 0 output for [proposal v3](../proposal/v3-go-validation.md), 2026-12-01. Milestones V1 to V8 are the proposal's phases 1 to 8. Each starts only after the one before exits. The compiler milestones in [milestones.md](../design/milestones.md) continue in parallel and are not blocked by these.

> 2026-12-04: `goraph guard` was deleted ([ADR 0016](../adr/0016-goraph-template-and-go-tooling-checks.md)). Where this document describes the guard runner, tier selection, baselines, or `guard.yaml`, it is history; golangci-lint, `go test -race`, govulncheck, and gitleaks run from the goraph template instead.

## Inputs

- [Assessment](assessment.md): what Goraph has today and what carries over.
- [Lean Go audit](lean-go-audit.md): the first "existing repository" and the `lean-go` profile's source of truth.
- [Tool matrix](tool-matrix.md): versions, outputs, and limits of reused tools.
- ADRs [0010](../adr/0010-go-validation-scope.md) scope, [0011](../adr/0011-diagnostic-model.md) diagnostics, [0012](../adr/0012-exit-codes-and-statuses.md) exit codes and baselines, [0013](../adr/0013-architecture-policy.md) architecture policy, [0014](../adr/0014-tool-runner.md) tool runner.
- Schemas: [architecture](../../schemas/architecture.schema.json), [rule](../../schemas/rule.schema.json), [diagnostic](../../schemas/diagnostic.schema.json).

## The first vertical slice (V1)

Done on 2026-12-01. Evidence: `internal/guard` tests (fixture module, fingerprint stability across a 10-line move, unresolvable pin → exit 3, configuration errors → exit 2, rule overrides, no compiler dependency); `internal/rules` tests (every catalog file follows the schema, every implemented rule's four fixtures exist); the rejection suite on rule IDs (30 cases); and `goraph guard check` on Lean Go `fbee63d` with no configuration: 0 findings, exit 0, tree checksum unchanged, while a planted unchecked `os.Remove` fails QUA-002 with exit 1.

The smallest slice that proves the guard product stands alone on a real repository:

1. `internal/diag`: the diagnostic model, fingerprints, terminal and JSON writers, exit-code resolution. Replaces `internal/obligation`; conformance commands switch to it in the same change.
2. `rules/*.yaml`, embedded: the registry. A test validates every file against `schemas/rule.schema.json` and fails when an `implemented` rule has no fixtures.
3. `internal/guard/runner`: the golangci-lint runner from ADR 0014, mapping linter findings to rule IDs, with ERROR on a missing binary, crash, timeout, or unparseable output.
4. `goraph guard check [--format terminal|json]` reading `.goraph/guard.yaml`, defaulting to the `go-standard` profile when the file is absent.
5. A dependency test: `internal/guard` and `internal/diag` import nothing from the compiler.

Exit checks for V1:

- On a fixture module under `testdata/guard/` with one unchecked error and one copied lock, `guard check --format json` reports QUA-002 and CON-006 as FAIL, validates against `schemas/diagnostic.schema.json`, and exits 1.
- With `.goraph/tools.lock` pinning a golangci-lint version that does not exist, it reports the validator as ERROR and exits 3 (tools never come from `PATH`, [ADR 0014](../adr/0014-tool-runner.md)).
- With a corrupt `guard.yaml` key, it exits 2 and names the key and line.
- Moving the offending function down ten lines keeps both fingerprints.
- On Lean Go at `origin/main` (`fbee63d`), `guard check` runs with Lean Go's own `.golangci.yml` unchanged and no source change, and its findings equal `golangci-lint run` on the same tree.

## Milestones

| Milestone | Proposal phase | Result | Exit check |
|---|---|---|---|
| V1 | 1 | Registry, diagnostics, golangci-lint runner, `guard check` | Above |
| V2 | 2 | `arch check` with `lean-go`, `goraph-native`, `domain-cqrs` profiles; custom layers; `arch diagram --actual` | `arch check --profile lean-go` on Lean Go agrees with its `architecture_test.go`, and each of that test's rules has a fixture that fails both. A custom `delivery/` layer fixture passes declaratively; a forbidden edge, an unclassified package, and an ambiguous match each fail with ARC-002, ARC-016, ARC-017 |
| V3 | 3 | Capabilities with `go/types`: SDK symbol bindings, ARC-005 query mutation, CON-002 unmanaged goroutine, authorized delegation | A query calling a bound `database.write` symbol fails; an adapter calling an approved command that writes passes; a `go` statement in a business layer fails; a call through an unresolved interface is UNKNOWN |
| V4 | 4 | CON-001 race (`go test -race -json`), CON-004 goleak when the repository opts in, CTX and MEM rules from golangci-lint (`bodyclose`, `sqlclosecheck`, `rowserrcheck`, `contextcheck`, `lostcancel`) | A deliberate race fixture fails CON-001; a bounded `errgroup` fixture passes; documented limits in each rule's `limitations` |
| V5 | 5 | Baselines, exceptions, SARIF, `guard init`/`install`/`hooks install`/`ci init`, dry-run and uninstall | Existing hooks preserved; a new violation blocks while a baselined one does not; an expired exception fails; a PR that edits policy is flagged |
| V6 | 6 | DB rules on real PostgreSQL: DB-001 drift, DB-002 `sqlc vet`, DB-003 migration lint, transactions, idempotency | Negative fixtures fail against a real database |
| V7 | 7 | Conformance on the diagnostic model: GRF rules, traceability | The existing rejection suite passes on GRF rule IDs; wrong leaf behavior fails acceptance |
| V8 | 8 | Justified SSA, affected analysis, contracts (oasdiff, buf), performance (benchstat) | Measured, conservative scope |

Done: V1 to V4. V4 (2026-12-02) also brought V5's tier selection forward: `guard check` defaults to `--tier commit` (static validators), and `--tier ci` adds `go test -race -json`, whose non-race failures are QUA-012. Goraph's own CI runs `guard check --tier ci` in place of a separate `go test -race` step. Per-rule tier overrides stay in V5.

## Decisions still open

| Decision | Owner | Record |
|---|---|---|
| Migration linter: Atlas `migrate lint` moved to the paid tier in v0.38; squawk is Apache-2.0 but distributed through npm, pip, or a binary | Owner | [tool matrix](tool-matrix.md), V6 |
| Organization policy distribution (path or pinned URL) and who approves it | Owner | V5 |
