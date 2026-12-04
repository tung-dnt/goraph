# V3 sketch: capabilities

Status: design sketch for milestone V3 of the [validation plan](plan.md), 2026-12-02. Accepted deviations are recorded at the end with who accepted them.

> 2026-12-04: `goraph guard` was deleted ([ADR 0016](../adr/0016-goraph-template-and-go-tooling-checks.md)). Where this document describes the guard runner, tier selection, baselines, or `guard.yaml`, it is history; golangci-lint, `go test -race`, govulncheck, and gitleaks run from the goraph template instead.

## Goal

Find what each package's code does (writes the database, starts a goroutine, calls the network) with `go/types`, and reject effects its layer does not allow. A query that mutates fails (ARC-005), a goroutine in a business layer fails (CON-002), an adapter calling an approved command that writes passes, and a call whose target cannot be resolved is UNKNOWN, never PASS.

## Two shapes considered

| | A: per-function effect summaries over the module's static call graph | B: per-package scan of direct calls only |
|---|---|---|
| Wrapper bypass (query → helper → write) | Caught: the helper's write reaches the query unless the query's layer delegates to the helper's layer | Missed: the query has no direct write |
| Authorized delegation | Explicit `delegate_to` per layer | Implicit; every call is delegation |
| Cost | Summaries memoized per `*types.Func`, cycles broken by an in-progress mark | Smaller |
| v3 §6 "unauthorized wrappers must not bypass rules" | Holds | Violated |

**Chosen: A.** B passes the wrapper case v3 names as a requirement.

## Data shape

```go
// internal/arch, added to V2's Policy
type Capability string // one of the schema enum; parsed at load, never a free string afterwards

type Binding struct {
	Package string       // import path
	Symbol  string       // "Func", "Type.Method", "Type.*", or a trailing-* glob such as "Queries.Create*"; "" = every exported symbol
	Caps    []Capability
}

type Layer struct {
	// V2 fields unchanged
	Allow      map[Capability]bool // capabilities its own code may have; anything else is denied
	DelegateTo []string            // layers whose effects stop at the call: authorized delegation
}

type Effect struct {
	Cap     Capability
	Unknown bool            // an unresolved dynamic call: the capability cannot be ruled out
	Site    token.Position  // the call or go statement in the judged function
	Path    []string        // qualified call path from the judged function to the effect
}
```

Facts, all from `go/types` on `go/packages` (`NeedSyntax|NeedTypes|NeedTypesInfo|NeedDeps` for module packages only):

1. A call whose callee (`types.Func`, after generic instantiation via `Instance.Origin`) matches a `Binding` is a direct effect.
2. A `go` statement is `concurrency.spawn`.
3. A static call to a function or concrete method of the module inherits the callee's summary, unless the callee's layer is in the caller layer's `DelegateTo`.
4. A call through an interface declared in the module, or a call of a function value, whose possible targets are not resolved, is an `Unknown` effect for every capability the caller's layer denies that some module function implementing the interface has. Interfaces from the standard library and third parties are not followed; that is a stated limitation of the rules.

Judging is a table, not branches: each catalog rule names its `capability`, and a denied effect is reported under the rule whose capability matches it, else ARC-014 (undeclared side effect). `Unknown` effects report UNKNOWN under the same rule.

| Capability | Rule |
|---|---|
| `database.write`, `database.raw_sql`, `database.schema_modify` | ARC-005 query mutation (name kept; it applies to any layer that denies writes) |
| `concurrency.spawn` | CON-002 unmanaged goroutine |
| anything else | ARC-014 undeclared side effect |

## Profiles

Each profile gains `capabilities` and `delegate_to` per layer, and `capability_bindings`. Bindings for the standard library (`os/exec` → `process.execute`, `os.WriteFile`/`os.Create`/`os.Remove` → `filesystem.write`, `net/http.Client` methods and `http.Get` → `network.outbound`, `os.Getenv`/`os.LookupEnv` → `environment.read`) ship once in an embedded `bindings/stdlib.yaml` that every profile includes. Repository bindings add to them.

## Out of scope for V3

SSA, reflection, `unsafe`, cgo, effects inside third-party code (only bound call sites count), and runtime evidence. Each rule's `limitations` says so.

## Verification

- Fixtures per rule: ARC-005, CON-002 (capability detector), ARC-014, each with positive, negative, boundary, false-positive.
- Named cases: query → bound write fails; adapter → command that writes passes through `delegate_to`; query → in-module helper → write fails (wrapper); `go` in a business layer fails while the server layer may spawn; an in-module interface call with an implementer that writes is UNKNOWN; a generic instantiation of a bound function is caught; a method value and a method expression are caught.
- Lean Go `fbee63d` with the `lean-go` profile and its domain list: 0 findings, and the server's one goroutine (`run.go`) is allowed.

## Accepted deviations

Accepted by the lead on 2026-12-02, after review of unit 1:

- `Layer.Allow` is named `Layer.Capabilities`, because V2's `Layer.Allow` already holds allowed imports.
- Dependencies load from export data, not `NeedDeps`: 0.2 s warm and 6.7 s cold on Lean Go, against 0.6 s and about 1.2 s with `NeedDeps`.
- Call cycles converge by fixpoint, not an in-progress mark, which left the second member of a cycle with an incomplete summary.
- A method value, a method expression, or a module function passed as a value inherits its callee's effects at the reference.
- Rule 4 candidates are the module's named, non-generic, package-level types that implement the interface, and module functions used as values with an identical type.
- ARC-005 covers `database.write` only; `database.raw_sql` and `database.schema_modify` report as ARC-014, since a rule names one capability.
- golangci-lint rules are left out of the capability table, so CON-006 (copylocks) does not claim lock effects.
- A bound package outside the module that does not resolve is UNKNOWN at its import; package-level initializers count as `<pkg>.init`; a call into an excluded package passes its effects on.
- goraph-native `operations` and `workflows` also delegate to `external`; lean-go `server` allows `database.write` and `network.outbound` because `servertest` sits in that layer.
- A layer without a `capabilities` key denies every capability, as the schema says.

Open, for the owner: unresolved function values are UNKNOWN (497 of 1262 findings on x/tools under one catch-all layer, none on Lean Go); `time.AfterFunc`, `context.AfterFunc` and `sync.WaitGroup.Go` are not bound as spawns (Lean Go's `pkg/middleware/timeout.go` uses `time.AfterFunc`).

## Unit 2: conformance on architecture policy

Accepted by the lead on 2026-12-02:

- `goraph generate` writes `.goraph/architecture.yaml` (extends `goraph-native`, the IR's domains) as a compiler-owned file, and `verify-conformance` and `report` run `arch check` with it. ARC-002 and CON-002 come only from `internal/arch`; `internal/verify` keeps leaf placement, signatures, placeholders, ownership, package state (CON-008) and ARC-021. Rejected: building the policy in memory, because standalone `arch check` and CI would not see the same file.
- ARC-002 findings name the importing package and CON-002 findings the function holding the `go` statement, not the graph node; the reject expects changed accordingly.
- Only the subdirectories of `.goraph` are protected against extra files, because the directory also holds workspace-owned files (the reject case `guard-config-shared` is retired with `guard`).

Open, for the owner: a compiler-owned policy leaves a workspace nowhere to add bindings, `delegate_to` or excludes (likely a `goraph.yaml` section that `generate` merges); and a `goraph init` workspace with a feature now fails ARC-016 on Lean Go's template packages until ADR 0013's Lean Go change lands.
