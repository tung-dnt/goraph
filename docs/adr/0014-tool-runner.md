# ADR 0014: golangci-lint hosts linters it bundles; Goraph analyzers run in-process; tools are pinned through the module

- Status: Superseded by [ADR 0016](0016-goraph-template-and-go-tooling-checks.md)
- Date: 2026-12-01

## Context

Proposal v3 §9 asks to reuse mature tools, avoid running an analyzer twice, pin versions, and keep a repository's existing lint configuration. golangci-lint v2 bundles most listed linters, emits JSON and SARIF in one run through `output.formats` ([tool matrix](../validation/tool-matrix.md) question 1), and accepts custom analyzers only through a custom-built binary (`golangci-lint custom`, question 2). Lean Go already pins `govulncheck`, `sqlc`, and others with the `go.mod` `tool` directive, but runs `golangci-lint` unpinned (`justfile:133-134`).

## Decision

- **golangci-lint** runs once per module, with the repository's own config, plus `--output.json.path` to a temporary file. Goraph maps `FromLinter` (and the check code for staticcheck, gosec, revive) to registry rule IDs. Linters the repository did not enable stay off; a profile that requires one reports it as UNKNOWN with the reason "linter not enabled", rather than editing the config.
- **Goraph's own analyzers** (architecture, capabilities, goroutine policy, graph conformance) run in-process on `go/packages` results, not as golangci-lint plugins. A plugin would force a custom golangci-lint build and replace the repository's binary.
- **Other tools** (`go test -race`, `govulncheck -json`, `gitleaks --report-format json`, `sqlc`) run as subprocesses with a deadline and captured output.
- **Pinning**: a tool resolves, in order, from the repository's `go.mod` `tool` directive, then from `.goraph/tools.lock` (module path and version), then from Goraph's built-in pin (golangci-lint v2.14.0, the version Lean Go's CI uses), always through `go run module@version`, never from `PATH`. A cached `go run` of golangci-lint costs about 1 s (12.7 s on a cold cache, measured 2026-12-01). A tool that cannot be resolved or built, exits with a crash code, times out, or prints unparseable output is `ERROR` (exit 3), never PASS.
- A non-zero exit with parseable findings is findings, not an error; each runner states which exit codes mean "findings".

## Consequences

- No analyzer runs twice: if the repository enables `gosec` in golangci-lint, Goraph does not also run `gosec`.
- Tools that need a database or cloud (`sqlc verify`, `sqlc vet` with `db-prepare`) are separate validators. When their prerequisite is absent the validator is SKIPPED with a reason, and every required rule it backs is reported UNKNOWN, which blocks ([ADR 0012](0012-exit-codes-and-statuses.md)). Lean Go's own `sqlc-verify` recipe (regenerate, then `git diff`) needs no cloud and is the default detector for DB-001.
