# V2 sketch: `goraph arch check`

Status: design sketch for milestone V2 of the [validation plan](plan.md), 2026-12-02. Implementation follows this; accepted deviations are recorded at the end with who accepted them.

## Goal

Classify every package of an existing Go module into a declared layer and judge every import by package identity, so that Lean Go's own architecture test can be expressed as the `lean-go` profile and a custom `delivery/` layer needs only YAML.

## Two shapes considered

| | A: policy compiled to a classifier table | B: one Go rule function per profile |
|---|---|---|
| Where layout knowledge lives | YAML profiles embedded in the binary, the same format a repository writes | Go code, one file per profile, like Lean Go's `architecture_test.go` |
| Custom layer | Repository YAML, no code | Needs a code change |
| Proposal v3 §3 "no folder names in analyzers" | Holds | Violated |
| Cost | A pattern matcher and an import-reference resolver | Less code for three profiles, a fork per repository after that |

**Chosen: A.** B fails v3 §3 and makes every custom layer a Goraph release.

## Data shape

```go
// internal/arch
type Policy struct {
	Layers      []Layer            // sorted by name; a repository layer replaces the profile's layer of that name
	Exclude     []Pattern
	Domains     map[string][]string // approved cross-domain edges (ARC-003)
	Forbid      []Forbid           // module prefixes banned everywhere, or allowed only in listed layers
	Strict      bool
	Bindings    []Binding          // capability bindings, decoded now, judged in V3
}

type Layer struct {
	Name   string
	Match  []Pattern
	Allow  []ImportRef // empty Allow means stdlib only
}

// Pattern is a module-relative path pattern: literal segments, {domain} (binds one segment), * (one segment), ** (any depth).
type Pattern struct{ segs []seg }

// ImportRef is sealed: exactly one of these.
type ImportRef interface{ ref() }
type Stdlib struct{ Path string }        // "" = all of the standard library
type Self struct{ Layer string }         // same domain
type Any struct{ Layer string }          // any domain, subject to Domains
type Module struct{ Prefix string }      // a third-party module or path prefix
type ThirdParty struct{}                 // any import outside the module and the standard library
type Forbid struct {
	Prefix string
	OnlyIn []string // empty: banned everywhere (ARC-010); else only these layers may import it (ARC-018)
	Reason string
}

type Class struct{ Layer, Domain string } // the result of classifying one package
```

Two pure functions carry the logic, so tests drive them without loading packages:

```go
func (p *Policy) Classify(rel string) []Class                         // 0 → ARC-016, >1 → ARC-017
func (p *Policy) Judge(from Class, to Target) (rule string, why string) // "" when allowed
```

`Target` is either a classified in-module package or an external import path with a stdlib flag.

## Profiles

Embedded YAML under `internal/arch/profiles/`: `lean-go.yaml`, `goraph-native.yaml`, `domain-cqrs.yaml`. They use the same decoder and schema as `.goraph/architecture.yaml`. `extends` resolves at most one profile; the merge replaces layers by name and appends `exclude`, `forbid`, `domains`.

The schema gains `forbid` (top level) and the import references `thirdparty`, because Lean Go allows any third-party module except a banned list, which an allowlist alone cannot say.

## Loading

`go list -json -deps=false ./...` in the module root (tests excluded, `-test=false`), not `go/packages`: V2 needs only package paths and imports, and `go list` is the same source `go/packages` uses. `go/packages` arrives with V3 when types are needed.

## Rules emitted

| Rule | When |
|---|---|
| ARC-002 forbidden import | `Judge` rejects an in-module or external edge |
| ARC-003 cross-domain boundary | `Any` edge to a domain not listed in `Domains` |
| ARC-010 unapproved package | import of a `Forbid` prefix with no `OnlyIn` |
| ARC-016 unclassified package | `Classify` returns nothing and the package is not excluded |
| ARC-017 ambiguous layer | `Classify` returns more than one class |
| ARC-018 shared package restriction | import of a `Forbid` prefix from a layer outside `OnlyIn` |

Each is a catalog rule with four fixtures under `testdata/arch/<rule>/`.

## Verification

- `arch check --profile lean-go` on Lean Go `fbee63d`: 0 findings, and each rule of `internal/architecture_test.go` has a fixture that fails both that test's logic and the profile.
- A `delivery/` custom layer fixture passes from YAML alone.

## Accepted deviations

None yet.

Accepted by the lead on 2026-12-02, after review of the V2 build:

- The `lean-go` profile follows Lean Go `origin/main` `fbee63d`, whose domains are three packages (business root, `domain/`, `adapters/`), not the flat layout the Phase 0 audit read at `5e5c422`.
- `domains:` keys are the domain list, and `{domain}` binds only those names, so `internal/{domain}` cannot claim `internal/server`.
- Layers gain `except` (carve a package out of a match), `deny_imports` (stdlib or third-party packages a layer may not use), and `required` (a package that must exist, reported as ARC-016).
- `Module` matches any path prefix, including the repository's own module; `Stdlib{Path}` is one exact package.
- Capability bindings, layer capabilities, and `approved.<group>` are rejected with exit 2 until V3 reads them.
- Packages load with `go list -json ./...`; an import-cycle error does not stop the run, any other load error is ERROR (exit 3).

Decided by the owner on 2026-12-02:

- `forbid` keeps whole-path-segment matching: `echo` bans `github.com/labstack/echo` and its sub-packages, not `echo-contrib`. Lean Go's string-prefix match in its test is the looser of the two and is treated as a slip there.
- The `lean-go` profile stays stricter than Lean Go's test: a package outside `cmd`, `internal`, `pkg` and `public`, or at `internal/pkg`, is unclassified (ARC-016).

Open: a repository must name its module in full to allow `cmd/admin → internal/auth/domain`.
