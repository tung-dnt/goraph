# ADR 0013: Architecture is declarative policy over package identities; Lean Go and goraph-native are separate profiles

- Status: Accepted (2026-12-01; the `goraph init` question was decided by the owner, see the last section). The Lean Go template and its `init` exclude list are superseded by [ADR 0016](0016-goraph-template-and-go-tooling-checks.md): `goraph-template` is native to the layout and lists its hand-written domains in `architecture.domains`
- Date: 2026-12-01

## Context

Proposal v3 §5 and §6 ask for layers declared in policy, matched to packages, with import and capability rules, no folder names in analyzers, and strict rejection of unclassified or ambiguous packages. Today the only layout rules in Goraph are hardcoded in `internal/verify` (`verify.go:252-263`). Lean Go enforces its own layout in `internal/architecture_test.go`, and that layout forbids sub-packages under a domain ([lean-go audit §2 and §7](../validation/lean-go-audit.md)).

## Decision

- Policy lives in `.goraph/architecture.yaml` and follows [`schemas/architecture.schema.json`](../../schemas/architecture.schema.json).
- `goraph arch check` loads packages with `go/packages` (`NeedName|NeedImports|NeedFiles|NeedModule`, tests included as a separate scope), classifies each package by its module-relative path against layer patterns, and judges each import by the imported package's identity. Aliases and dot-imports change nothing.
- Every non-test package matches exactly one layer or one `exclude`. No match is ARC-016; several matches are ARC-017. In strict mode both fail; otherwise they are UNKNOWN, which still blocks when the rule is required.
- `{domain}` in a pattern binds the domain name; `self.<layer>` means the same domain, `any.<layer>` any domain subject to the `domains` edges (ARC-003).
- Profiles are built-in policies:
  - `lean-go`: Lean Go's rules as its architecture test enforces them today (flat domains, `cmd` → `server`/`pkg`/`external`, only `server` imports domains, `paths` is a leaf, banned router and validator libraries, SDKs only under `internal/external`). This lets `goraph arch check` replace Lean Go's test without changing its meaning, and lets the profile be checked against that test on Lean Go itself.
  - `goraph-native`: the layout of proposal v3 §5 (`domain`, `commands`, `queries`, `workflows`, `adapters` under each domain), with the import edges of its diagram. [ADR 0015](0015-single-processing-layer.md) removed the former `operations` layer.
  - `domain-cqrs`: `goraph-native` without the compiler ownership fields, for hand-written code.
- A repository extends at most one layout profile. Remapping a layer replaces its matcher.
- Capability checks (proposal v3 §6) use `go/types` to resolve calls to functions, methods, and generic instantiations and match them to `capability_bindings`. Calls through an interface whose dynamic target is unknown produce UNKNOWN for the capability, not PASS. SSA is not used in the first version.

## Consequences

- `internal/verify`'s import allowlist becomes the `goraph-native` profile, and its hardcoded names go.
- Lean Go's architecture test and `goraph arch check --profile lean-go` must agree on Lean Go; the vertical slice tests that.

## Decided: `goraph init` workspaces

A `goraph init` workspace is the Lean Go template (server, ui, external, pkg) plus goraph-native domains. Lean Go's `architecture_test.go` rejects goraph-native domains at `:93-95` and `:103-104`, and LEANGO.md documents more conflicts (no forwarding sub-packages, all SQL in `internal/external/db`, concrete dependencies). Options:

1. `init` replaces Lean Go's architecture test with `.goraph/architecture.yaml` extending `lean-go` for the template packages and `goraph-native` for domains, and `just check` runs `goraph arch check`.
2. Lean Go's test learns about goraph-native domains (a change in Lean Go).
3. Goraph generates flat domains that follow Lean Go's file roles instead of sub-packages (a change to the compiler design).

The owner chose option 2 on 2026-12-01: Lean Go's architecture test learns about goraph-native domains. Lean Go stays the single source of its own rules, and a `goraph init` workspace passes its own `go test` without Goraph installed. The change is made in Lean Go, coordinated with the session that owns its `feat/workflow-foundation` branch, and the `lean-go` profile here follows it.

The other half is goraph's own check, which option 2 does not cover: goraph-native has no layer for the template's packages, so each is ARC-016 once a feature exists. The owner decided on 2026-12-03 that `goraph init` writes `architecture.exclude` into `goraph.yaml` for them: `cmd/**`, `pkg/**`, `public/**`, `internal/server/servertest`, and every `internal/<d>/**` of the template except `server` and `external`. Lean Go's test judges those packages; goraph judges the domains, `internal/server` and `internal/external`.
