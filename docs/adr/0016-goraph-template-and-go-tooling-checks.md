# ADR 0016: goraph-template replaces Lean Go; Go tooling replaces `goraph guard`

- Status: Accepted
- Date: 2026-12-04
- Supersedes: [ADR 0014](0014-tool-runner.md)
- Amends: [ADR 0010](0010-go-validation-scope.md), [ADR 0013](0013-architecture-policy.md)

## Context

The Lean Go repository was deleted. `goraph init` cloned it and patched its justfile and CI, and `goraph guard` re-implemented a runner around golangci-lint, `go test -race`, and their rule mapping. Both cost more than they gave. The project goal is now codegen first: Goraph validates the graph, generates code from it, and verifies the code matches. Linting, race tests, vulnerability scans, and secret scans are jobs that Go tooling already does in CI.

## Decision

- `github.com/tung-dnt/goraph-template` is a GitHub template repository, Go only. `goraph init` clones it, renames the module (`go.mod`, `*.go`, `goraph.yaml`) and the app word `goraphtemplate`, records `template: {url, commit}` in `goraph.yaml`, and pins goraph as a Go tool. It inserts no recipes or CI steps: the template's `just check` and CI already run `just graph`.
- `goraph guard`, `internal/guard`, `schemas/guard.schema.json`, and the tool-runner catalog entries CON-001, CON-004, CON-006, CTX-001, CTX-002, MEM-006, MEM-007, MEM-008, QUA-000, QUA-002, and QUA-012 are deleted. The template's `.golangci.yml`, `go test -race`, govulncheck, gitleaks, and osv-scanner own those checks. Their rule IDs are retired and never reused.
- Per-package Goraph rules (ARC-021, CON-008) move out of `internal/verify` into a golangci-lint v2 module plugin at `lint/`. It is its own Go module, `github.com/tung-dnt/goraph/lint`, versioned with `lint/vX.Y.Z` tags, and the template builds it into a custom golangci-lint binary (`.custom-gcl.yml`).
- Goraph itself keeps architecture validation (`internal/arch`) and graph validation, generation, and verification (spec, compile, gen, verify, workspace).
- `architecture.domains` in `goraph.yaml` lists hand-written domains that follow the native layout, so the template's `note` domain is judged without a spec.

## Alternatives rejected

- **Keep the guard runner.** It wraps tools that already have CLIs, config, and CI actions, and adds a second config (`guard.yaml`) and a rule-mapping table to maintain.
- **Plugin inside the main module.** golangci-lint's custom build would pull Goraph's compiler and its dependencies into every consumer, and a lint fix would need a compiler release. A separate module keeps the plugin's dependencies and tags independent.
- **Keep Lean Go as the template.** The repository is gone, its layout conflicts with the native layout (ADR 0013), and `init` needed an exclude list and text patches to live with it.

## Consequences

- A workspace's checks are only as current as the versions its template pins: goraph (as a tool), the lint plugin (`lint/vX` tag), and golangci-lint. Upgrading is a change to the workspace, not to Goraph.
- Findings from golangci-lint, `go test`, and govulncheck no longer appear in Goraph's diagnostic format or carry Goraph rule IDs.
- Goraph's own CI runs the same tooling directly: golangci-lint, `go test -race ./...`, govulncheck, gitleaks, plus the `lint` module's vet and tests.
