# Phase 0 assessment: what exists for proposal v3

Status: Phase 0 of [proposal v3](../proposal/v3-go-validation.md), 2026-12-01. Evidence is `path:line` at commit `a678b40`. Lean Go facts are in [lean-go-audit.md](lean-go-audit.md); tool facts are in [tool-matrix.md](tool-matrix.md).

> 2026-12-04: `goraph guard` was deleted ([ADR 0016](../adr/0016-goraph-template-and-go-tooling-checks.md)). Where this document describes the guard runner, tier selection, baselines, or `guard.yaml`, it is history; golangci-lint, `go test -race`, govulncheck, and gitleaks run from the goraph template instead.

## Summary

Goraph today is the compiler and conformance half of v3: specs, IR, generator, and syntax-level checks of generated code and leaves. Nothing of the guardrail or architecture products exists: no package loading (`go/packages`), no `go/analysis` analyzers, no tool runner, no configuration or profiles, no baseline, no SARIF. The pieces that carry over are the strict YAML decoder, the obligation report, the drift check, and the rejection-suite fixture style.

## Reusable components

| Component | Where | Reuse in v3 | Gap |
|---|---|---|---|
| Strict YAML with positions | `internal/spec/spec.go:166-270` | Decode `guard.yaml`, `architecture.yaml`, rule files: unknown keys, duplicate keys, and `file:line:col` errors already work | Decoder is tied to spec types; extract `decode` helpers |
| Obligation model and reports | `internal/obligation/obligation.go:13-120` | Becomes the diagnostic model ([ADR 0011](../adr/0011-diagnostic-model.md)) | No rule ID, fingerprint, location column, capability, remediation, SKIPPED/EXEMPT/BASELINED/ERROR, SARIF |
| Generated drift check | `internal/workspace/workspace.go:56-105` | ARC-012 / GRF-009, unchanged | Compares on disk already; plan wants a temp-dir regeneration, which is equivalent because the plan is in memory |
| Leaf checks | `internal/verify/verify.go:81-250` | GRF-002 placeholder, GRF-003 signature, ARC-020 ownership | Syntax only; the plan wants package identities through `go/types` |
| Import allowlist and purity | `internal/verify/verify.go:252-360` | Seed of ARC-002, CON-002 (goroutine), CON-008 (package state) | Hardcoded folder names, which v3 forbids in analyzers ("Do not hardcode folder names"); must move to policy |
| Rejection suite | `testdata/reject/*`, `cmd/goraph/main_test.go:113-203` | Fixture style for conformance rules | v3 wants `analysistest` fixtures per rule with positive, negative, boundary, and false-positive cases |
| CLI exit codes | `cmd/goraph/main.go:50-140` | Kept: 0 pass, 1 violations | Usage errors return 2; v3 adds 2 = configuration error and 3 = required validator failure ([ADR 0012](../adr/0012-exit-codes-and-statuses.md)) |
| `goraph init` | `internal/scaffold/scaffold.go` | Seed of `guard init` / `guard install` idempotence and dry-run | Creates new workspaces only; v3 installs into existing repos without source changes |
| CI gate set | `.github/workflows/ci.yml` | Self-hosting: goraph validates goraph | Not yet driven by `goraph guard check` |

## Obligation to rule ID mapping

The current obligation IDs become rule IDs from the v3 catalog. The old rule names stay as the diagnostic `check` field for one release, then go.

| Current obligation | v3 rule | Note |
|---|---|---|
| `generated.unchanged/*`, `generated.no-extra-files/*` | GRF-009 generated drift (ARC-012 for non-graph generated code such as sqlc) | |
| `leaf.signature/*` | GRF-003 signature | |
| `leaf.implemented/*` | GRF-002 placeholder | |
| `leaf.declared/*` | ARC-020 source ownership | Exported name outside the IR |
| `leaf.orphan/*` | ARC-020 source ownership, advisory | |
| `imports.allowed/*` | ARC-002 forbidden import | Becomes policy-driven |
| `leaf.pure/*` (goroutine) | CON-002 unmanaged goroutine | |
| `leaf.pure/*` (package variable) | CON-008 unsafe mutable globals | |
| `leaf.pure/*` (init, linkname) | ARC-007-style forbidden behavior | Needs its own ID; proposed ARC-021 "forbidden construct in leaf" |
| `acceptance.present/*` | GRF-007 acceptance obligation | |
| spec errors from `validate` | GRF-011 invalid reference | |

## Conflicts between v3 and the current repository

1. **Folder names in analyzers.** `verify.allowed` hardcodes `domain`, `operations`, `commands`, `queries` (`internal/verify/verify.go:252-263`). v3 §3 requires analyzers to find facts and policy to decide. The goraph-native layout becomes a profile (`goraph-native`) of architecture policy.
2. **Syntax versus types.** v3 §5 requires package identities, not textual import aliases. `verify` parses files only, so a dot-import or an alias cannot fool the import check (it reads paths), but call resolution (ARC-005 query mutation, capabilities) needs `go/types`.
3. **Lean Go flat domains.** Lean Go's architecture test rejects any sub-package under a domain. A `goraph init` workspace fails its own `go test` once a feature is generated. v3 §1 keeps Lean Go's architecture as a distinct profile, so the two profiles must not both apply to one domain ([ADR 0013](../adr/0013-architecture-policy.md)).
4. **Statuses and exit codes.** Four statuses today, seven in v3. Required UNKNOWN and ERROR must block; today no check emits them.
5. **Compiler independence.** v3 §2 says guardrails and architecture work without the compiler. Today `cmd/goraph` imports the compiler for every command; a dependency test must keep `internal/guard` and `internal/arch` free of `internal/compile`, `internal/gen`, and `internal/ir`.

## What this assessment does not cover

- Performance of `go/packages` on large repositories (risk R14) is unmeasured.
- No tool in the matrix has been run against Lean Go yet; the vertical slice does that first.
