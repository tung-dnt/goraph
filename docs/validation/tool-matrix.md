# Tool matrix (Phase 0)

Status: research for [proposal v3](../proposal/v3-go-validation.md) §9, 2026-12-01. Every cell is labelled `[verified: source]`, `[inference]`, or `[unknown]`; sources are keyed at the end. No tool here has been run against Lean Go yet. Correction after the research: `go list -m -versions golang.org/x/vuln` shows v1.10.0 as the newest govulncheck, and this repository's CI already runs it; the v1.1.4 below is stale.

> 2026-12-04: `goraph guard` was deleted ([ADR 0016](../adr/0016-goraph-template-and-go-tooling-checks.md)). Where this document describes the guard runner, tier selection, baselines, or `guard.yaml`, it is history; golangci-lint, `go test -race`, govulncheck, and gitleaks run from the goraph template instead.

## A. Go code tools

| tool | purpose in goraph rule terms | latest stable (date) | license | maintained? (last release) | machine-readable output (exact flag) | bundled in golangci-lint v2? (linter name) | install / pin | gotchas |
|---|---|---|---|---|---|---|---|---|
| golangci-lint v2 | host runner for all linter rules; single config | v2.15.0, 16 Oct [verified: S4] | GPL-3.0 [inference] | yes; v2.14.0 24 Sep, v2.13.x Aug [verified: S4] | `output.formats.{json,sarif,checkstyle,junit-xml,code-climate,tab,html,teamcity}`, each with `path:` [verified: S1]; no CLI flag verified | n/a (is the host) | `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0` [inference]; custom build via `golangci-lint custom` [verified: S3] | `version: "2"` required [verified: S1]; formatters live in `formatters:` [verified: S1]; `output.format` removed, use `output.formats` [verified: S5]; baseline via `issues.new-from-rev` / `new-from-merge-base` [verified: S1] |
| staticcheck | correctness and simplification checks | 2026.2.2 = v0.8.2, 12 Oct [verified: S12] | MIT [inference] | yes; 2026.2.1 and 2026.2 in Aug [verified: S12] | staticcheck `-f json` [unknown]; use golangci outputs | `staticcheck` (includes gosimple and stylecheck) [verified: S5] | `go install honnef.co/go/tools/cmd/staticcheck@v0.8.2` [inference] | 2026.2 reimplemented SA4023 and disabled SA5011, so expect diffs [verified: S12]; check names case-insensitive [verified: S12]; per-file Go-version aware [verified: S12] |
| go vet (copylocks, lostcancel, loopclosure) | toolchain correctness checks | ships with the Go toolchain (local go1.27.4) | BSD-3-Clause [verified: S-pkg.go.dev/cmd/vet header] | yes (toolchain) | `go vet -json` [inference] | `govet` [verified: S2] | toolchain | loopclosure only inspects files whose Go version is known and before 1.22, so it is silent for go ≥1.22 modules [verified: S10]; copylocks and lostcancel are default vet passes [inference]; golangci-lint v2.14.0 `govet` with no analyzer list reports both, lostcancel as `lostcancel: the cancel function returned by context.WithTimeout should be called, not discarded, to avoid a context leak` [verified: S38] |
| gofmt | canonical formatting | toolchain | BSD-3-Clause [inference] | yes (toolchain) | `gofmt -l` / `-d` [inference] | formatter `gofmt` [verified: S1] | toolchain | none beyond toolchain coupling |
| gofumpt | stricter formatting | v0.12.0, 07 Sep [verified: S13] | BSD-3-Clause [inference] | yes; v0.11.0 27 Jul [verified: S13] | `-d` exits non-zero when a file would change [verified: S13] | formatter `gofumpt` [verified: S1] | `go install mvdan.cc/gofumpt@v0.12.0` [verified module path: S4 bump line; command form inference] | v0.12 requires Go 1.26+ [verified: S13]; `-extra` rules opt-in, `balance_calls` off by default [verified: S13] |
| errcheck | unchecked errors | 1.30.0, bumped in v2.15.0 [verified: S4] | MIT [inference] | yes (bumped in v2.15.0) [verified: S4] | [unknown] | `errcheck` [verified: S2] | `go install github.com/kisielk/errcheck@v1.30.0` [inference] | `std-error-handling` exclusion preset hides common cases [verified: S1] |
| errorlint | error wrapping and comparison | [unknown] | MIT [inference] | [unknown] | [unknown] | `errorlint` [verified: S2] | golangci only [inference] | Errorf, Asserts and Comparison checks on by default [verified: S6] |
| ineffassign | dead assignments | [unknown] | MIT [inference] | [unknown] | [unknown] | `ineffassign` [verified: S2] | golangci only [inference] | none verified |
| unused | dead code | [unknown] | BSD-3-Clause [inference] | [unknown] | [unknown] | `unused` [verified: S2]; also U1000 inside staticcheck [inference] | golangci only [inference] | ExportedFieldsAreUsed and ParametersAreUsed true by default [verified: S6] |
| gocyclo | cyclomatic complexity cap | [unknown] | [unknown] | [unknown] | [unknown] | `gocyclo` [verified: S2] | [unknown] | golangci default `min-complexity` 30 is lax; set lower for goraph [verified: S6, inference on the advice] |
| gocognit | cognitive complexity cap | v1.3.0, bumped in v2.15.0 [verified: S4] | [unknown] | yes (bumped in v2.15.0) [verified: S4] | [unknown] | `gocognit` [verified: S2] | `go install github.com/uudashr/gocognit/cmd/gocognit@v1.3.0` [inference] | golangci default `min-complexity` 30 [verified: S6] |
| dupl | duplicate code blocks | [unknown] | MIT [inference] | [unknown] | [unknown] | `dupl` [verified: S2] | golangci only [inference] | default threshold 150 tokens [verified: S6]; golangci example excludes tests [verified: S1] |
| depguard | import allow/deny policy | [unknown] | [unknown] | [unknown] | [unknown] | `depguard` [verified: S2] | golangci only [unknown] | v2 rule schema not fetched [unknown]; `gomodguard_v2` is the module-level alternative [verified: S2] |
| forbidigo | forbid identifiers or calls (e.g. `fmt.Print`) | [unknown] | [unknown] | [unknown] | [unknown] | `forbidigo` [verified: S2] | golangci only | `ExcludeGodocExamples` true by default [verified: S6] |
| NilAway | nil-dereference inference | no GitHub releases; config pins `version: latest` [verified: S8] | Apache-2.0 [verified: S7] | active development, false positives warned [verified: S7] | `nilaway -json -pretty-print=false` [verified: S7] | NOT built in; module plugin named `nilaway` [verified: S7] | standalone: `go install go.uber.org/nilaway/cmd/nilaway@latest` [verified: S7]; golangci: `.custom-gcl.yml` plugin `go.uber.org/nilaway`, import `go.uber.org/nilaway/cmd/gclplugin` [verified: S7] | false positives; upstream declined to merge into golangci because of them [verified: S7]; use `include-pkgs` to skip dependencies [verified: S7]; standalone checker keeps facts in memory and is slower on large projects [verified: S7] |
| exhaustive | enum switch exhaustiveness | v0.15.0, bumped in v2.15.0 [verified: S4] | MIT [inference] | yes [verified: S4] | [unknown] | `exhaustive` [verified: S2] | golangci only [inference] | `default-signifies-exhaustive` false by default [verified: S6]; for sum types use `gochecksumtype` [verified: S2] |
| nolintlint | nolint directive hygiene | [unknown] | [unknown] | [unknown] | [unknown] | `nolintlint` [verified: S2] | golangci only | `require-explanation` and `require-specific` both false by default [verified: S6] |
| bodyclose | unclosed HTTP response bodies | [unknown] (bumped in v2.14.0) [verified: S4]; v0.0.0-20260723120731-857993a2939c bundled in golangci-lint v2.14.0 [verified: S39] | MIT [inference] | yes [verified: S4] | golangci-lint JSON: `FromLinter` `bodyclose`, text `response body must be closed` [verified: S38] | `bodyclose` [verified: S2] | golangci only | not enabled by default [verified: S38]; a response the function returns is not reported, nor is an `httptest.ResponseRecorder` result [verified: S38]; with errcheck on, `defer resp.Body.Close()` is an errcheck finding, so `defer func() { _ = resp.Body.Close() }()` is the form that passes both [verified: S38] |
| sqlclosecheck | unclosed sql.Rows / Stmt | [unknown]; v0.6.0 bundled in golangci-lint v2.14.0 [verified: S39] | [unknown] | [unknown] | golangci-lint JSON: `FromLinter` `sqlclosecheck`, text `Rows/Stmt/NamedStmt was not closed` [verified: S38] | `sqlclosecheck` [verified: S2] | golangci only | not enabled by default [verified: S38]; rows the function returns are not reported, and `QueryRow` needs no close [verified: S38] |
| rowserrcheck | missing rows.Err() check | [unknown] (bumped in v2.15.0) [verified: S4]; the golangci fork v0.0.0-20260419091836-c5f79b8a11ba is bundled in golangci-lint v2.14.0 [verified: S39] | [unknown] | yes [verified: S4] | golangci-lint JSON: `FromLinter` `rowserrcheck`, text `rows.Err must be checked` [verified: S38] | `rowserrcheck` [verified: S2] | golangci only | not enabled by default [verified: S38]; checked here on `database/sql` rows only, where rows returned without iterating are not reported [verified: S38] |
| contextcheck | non-inherited context use | [unknown]; v1.1.6 bundled in golangci-lint v2.14.0 [verified: S39] | [unknown] | [unknown] | golangci-lint JSON: `FromLinter` `contextcheck`, text ``Non-inherited new context, use function like `context.WithXXX` instead`` [verified: S38] | `contextcheck` [verified: S2] | golangci only | not enabled by default [verified: S38]; reports a function that has a context and starts its callee with `context.Background()`, while a function with no incoming context may create one [verified: S38] |
| go test -race | data-race detection at runtime | toolchain | BSD-3-Clause [inference] | yes (toolchain) | `go test -race -json ./...`: go1.27.4 prints one JSON object per line with `Action`, `Package`, `Test`, `Output`, `Elapsed` and `OutputType` (`frame`, `error`, `error-continue`); a package that does not build adds `build-output` and `build-fail` events keyed by `ImportPath`, and its `fail` event carries `FailedBuild` [verified: S38] | not a linter | toolchain | requires cgo; non-Darwin needs a C compiler; darwin/arm64 and darwin/amd64 supported [verified: S11], and `CGO_ENABLED=0 go test -race` still ran on darwin/arm64 go1.27.4 [verified: S38]; roughly 2–20x time and 5–10x memory [verified: S11]; `GORACE=log_path=...` [verified: S11]; `race` build tag for excluding tests [verified: S11]; a report is the output lines from `WARNING: DATA RACE` to a closing `==================`, with absolute frame paths, and each failing test then prints `testing.go:N: race detected during execution of test` [verified: S38]; exit 1 both for failing tests and for a run that never started (a broken `go.mod`, or one that requires a newer Go with `GOTOOLCHAIN=local`), which then prints to stderr and emits no JSON [verified: S38]; killing `go test` leaves its test binary running until the binary's own `-timeout`, and a SIGINT sent to `go` alone is ignored [verified: S38] |
| goleak | goroutine leaks in tests | v1.3.0, 24 Oct (year not on page) [verified: S28]; newer pseudo-version on main dated 2026-08-27 [verified: S35] | MIT [verified: S-github summary] | yes [verified: S28] | none; leak report is test output: `VerifyNone(t)` fails the test with `found unexpected goroutines:` and the goroutine dumps, `VerifyTestMain(m)` prints `goleak: Errors on successful test run: found unexpected goroutines:` and exits 1 with no failing test event [verified: S38] | not a linter | `go get go.uber.org/goleak@v1.3.0` works, and the requirement stays `// indirect` until `go mod tidy` [verified: S38] | v1.3.0 adds `IgnoreAnyFunction` [verified: S28]; `IgnoreTopFunction`, `IgnoreCurrent` and `Cleanup` exist in v1.3.0, and a check retries up to 20 times with sleeps from 1 µs doubling to at most 100 ms before it reports [verified: S40]; a leaking test took 0.45 s to fail [verified: S38] |
| benchstat | statistical benchmark comparison | x/perf module published Sep 8, 2026 [verified: S34, low-trust search summary] | BSD-3-Clause [verified: S34] | yes [verified: S34] | [unknown] | not a linter | `go install golang.org/x/perf/cmd/benchstat@latest` [verified: S34] | `golang.org/x/perf/benchstat` import path deprecated [verified: S34] |
| govulncheck | known vulns reachable from code | v1.1.4, 13 Jan (year not on page) [verified: S15] | BSD-3-Clause [verified: S-pkg.go.dev/govulncheck header] | yes [verified: S15] | `-json` (streaming), `-format sarif`, `-format openvex`, `-format text` [verified: S14] | not a linter | `go install golang.org/x/vuln/cmd/govulncheck@v1.1.4` [inference on command form] | exit 0 with `-json`, `-format sarif`, `-format openvex` even when vulns found [verified: S14]; no finding-suppression support [verified: S14]; reflect and unsafe calls not visible [verified: S14]; queries vuln.go.dev by default [verified: S14] |
| gosec | security patterns | v2.29.0, bumped in v2.14.0 [verified: S4] | Apache-2.0 [verified: S16] | yes [verified: S4] | `-fmt json` or `-fmt sarif` with `-out` [verified: S16]; `-no-fail` [verified: S16] | `gosec` [verified: S2] | `go install github.com/securego/gosec/v2/cmd/gosec@latest` [verified: S16] | needs Go 1.25+ [verified: S16]; exit 1 on findings [verified: S16]; `-include` / `-exclude` rule selection [verified: S16] |

## B. Schema, API, secret and protocol tools

| tool | purpose in goraph rule terms | latest stable (date) | license | maintained? (last release) | machine-readable output (exact flag) | bundled in golangci-lint v2? | install / pin | gotchas |
|---|---|---|---|---|---|---|---|---|
| gitleaks | secret scan of git history, dirs or stdin | v8.30.1, 21 Mar [verified: S18] | MIT [verified: S17] | feature-complete; security patches only; maintainers moving to Betterleaks [verified: S17] | `-f json`, `csv`, `junit`, `sarif`, `template` with `-r <path>` [verified: S17] | not a linter | `brew install gitleaks` [verified: S37]; Docker; release binary [verified: S17] | `--exit-code` default 1 [verified: S17]; `--baseline-path` [verified: S17]; `.gitleaks.toml` config [verified: S17]; `--max-archive-depth` default 0 [verified: S17] |
| sqlc | typed query codegen; vet and verify | v1.31.1, 2026-04-22 [verified: S22] | MIT [verified: S21] | yes; v1.31.0 2026-04-20 [verified: S-github release] | none documented [unknown] | not a linter | release binary [inference]; PyPI wheel `pip install sqlc` [verified: search snippet] | `sqlc vet`: CEL rules run locally, but `sqlc/db-prepare` and EXPLAIN rules need a database (`uri`, or `managed: true` on sqlc Cloud) [verified: S19]; `sqlc verify` needs `SQLC_AUTH_TOKEN` and pushed schema and queries on sqlc Cloud, so yes, it needs cloud [verified: S20] |
| Atlas `migrate lint` | migration safety analyzers (destructive, backward-incompatible, data-dependent, SQL injection, Postgres locking) | Atlas v0.38, 28 Oct 2025 moved lint out of the free tier [verified: S25, S23] | Apache-2.0 for the Community Edition [verified: S25] | yes, but gated [verified: S23] | [unknown] | not a linter | `curl -sSf atlasgo.sh \| sh` [verified: S-getting-started] | feature table lists "Migration Linting" as Pro [verified: S23]; the CE keeps the lint engine [verified: S25]; which analyzers are CE-only vs Pro is secondary-source only [inference: S26]; free `atlas login` 30-day trial [verified: S23]; full analyzer catalogue [verified: S24] |
| squawk | Postgres migration lint | 2.62.0, Aug 2026 [secondary: S26] | Apache-2.0 [verified: S27 repo meta; LICENSE-APACHE and LICENSE-MIT present] | yes [secondary: S26] | `--reporter json` (also `gcc`, `gitlab`, `tty`) [verified: S27] | not a linter | `npm install -g squawk-cli`, `pip install squawk-cli`, or release binary [verified: S27] | Postgres only [secondary: S26]; opt-in rules via `-i` / `--include` [verified: S27]; `--exclude` [verified: S27]; exits 1 on warnings as well [secondary: S26] |
| oasdiff | OpenAPI breaking-change diff | v1.41.0, 25 Nov (year not on page) [verified: S29] | Apache-2.0 [verified: S-github repo meta] | yes; v1.36–v1.41 all in Nov [verified: S29] | JSON format flag [unknown]; `--fail-on ERR\|WARN\|INFO\|MISSING-VERSION-BUMP` [verified: S29] | not a linter | `go install github.com/oasdiff/oasdiff@v1.41.0` [inference, same pattern as v1.39 note: S29] | v1.34.1–v1.40.0 had an external-ref issue with `--open`; GHSA-232x-mmc4-46fr; use ≥ v1.41.0 [verified: S29]; v1.40 changed validate severities [verified: S29] |
| buf breaking | protobuf breaking-change check | v1.75.0, 2026-10-22 [verified: search snippet of GitHub release] | Apache-2.0 [verified: S31, S36] | yes [verified: S31] | `--error-format json` (also `text`, `msvs`, `junit`, `github-actions`, `gitlab-code-quality`) [verified: S30] | not a linter | `brew install buf` [verified: S36] | `--against` required unless `--against-registry` [verified: S30]; `--exclude-path`, `--exclude-imports`, `--limit-to-input-files` [verified: S30] |
| pact-go | consumer-driven contract tests | v2.9.1, 17 Nov (year not on page) [verified: S32] | [unknown] | yes (2.x line) [verified: S32] | [unknown] | not a linter | `go get github.com/pact-foundation/pact-go/v2`; `pact-go install` downloads libpact_ffi [verified: S32] | needs `CGO_ENABLED=1` and the FFI shared library [verified: S32]; v2.9.0 and earlier searched `/tmp`, which Go 1.27.4+ rejects in `#cgo` directives, so set `PACT_GO_LIB_DOWNLOAD_PATH` and `CGO_LDFLAGS` [verified: S32] |

## 1. Can golangci-lint v2 emit SARIF and JSON in one run?

Yes. `output.formats` is a map, and each format takes its own `path`: [verified: S1]

```yaml
output:
  formats:
    json:  { path: out/golangci.json }
    sarif: { path: out/golangci.sarif }
```

The default is stdout when `path` is omitted [verified: S1]. The v1 single-string `output.format` is gone [verified: S5].

## 2. Custom go/analysis analyzers via the module plugin system, and how to build them

Yes. [verified: S3, S7]

- Add a `.custom-gcl.yml` with a pinned `version` (the golangci-lint version used to build) and a `plugins:` list. Each entry has `module`, optional `import`, and `version` or local `path`.
- Run `golangci-lint custom`. This needs Go and git and writes `./custom-gcl` by default.
- Declare the plugin under `linters.settings.custom.<name>` with `type: module`, enable it under `linters.enable`, and pass string-to-string `settings`.
- Run `./custom-gcl run ./...`.
- The manual route is a blank import in `cmd/golangci-lint/plugins.go`, then `go mod tidy` and a build [verified: S3].
- Plugins are standard `go/analysis` analyzers; NilAway is an example [verified: S7]. The upstream example-plugin README returned HTTP 404 when fetched, so I did not verify its contents [unknown].

## 3. Does `analysistest` support multi-package fixtures with fake module paths?

Yes, two ways. [verified: S9]

- `analysistest.Run(t, dir, a, patterns...)` takes `go list`-style patterns, so several packages can be loaded in one call.
- If `dir` contains a `go.mod`, it is treated as a module root. Otherwise it is a GOPATH-style tree with packages under `src/`.
- `WriteFiles(map[string]string)` builds a GOPATH-style temp tree from path keys under `src/`. A fake import path such as `example.com/fake/pkg` therefore works as a directory under `src/` [verified: S9].
- Caveat: in GOPATH mode the file Go version follows the toolchain that runs the test. Pin the version with `go.mod` or `//go:build` for version-sensitive analyzers [verified: S9].
- Cross-package facts use `name:"fact"` expectations and package facts use `package`. These are documented, but I did not run them [verified: S9, not executed].

Also relevant: `loopclosure` only reports for files with a known Go version below 1.22 [verified: S10].

## Source key

- S1 golangci config reference: https://golangci-lint.run/docs/configuration/file/
- S2 golangci linters list: https://golangci-lint.run/docs/linters/
- S3 golangci module plugins: https://golangci-lint.run/docs/plugins/module-plugins/
- S4 golangci releases: https://github.com/golangci/golangci-lint/releases
- S5 golangci v1→v2 migration: https://golangci-lint.run/docs/product/migration-guide/
- S6 golangci default settings (v2.15.0): https://raw.githubusercontent.com/golangci/golangci-lint/v2.15.0/pkg/config/linters_settings.go
- S7 NilAway README: https://github.com/uber-go/nilaway
- S8 NilAway releases: https://github.com/uber-go/nilaway/releases
- S9 analysistest source: https://raw.githubusercontent.com/golang/tools/master/go/analysis/analysistest/analysistest.go
- S10 loopclosure source: https://raw.githubusercontent.com/golang/tools/master/go/analysis/passes/loopclosure/loopclosure.go
- S11 race detector: https://go.dev/doc/articles/race_detector
- S12 staticcheck releases: https://github.com/dominikh/go-tools/releases
- S13 gofumpt releases: https://github.com/mvdan/gofumpt/releases
- S14 govulncheck doc: https://raw.githubusercontent.com/golang/vuln/master/cmd/govulncheck/doc.go
- S15 govulncheck releases: https://github.com/golang/vuln/releases
- S16 gosec README: https://raw.githubusercontent.com/securego/gosec/master/README.md
- S17 gitleaks README: https://raw.githubusercontent.com/gitleaks/gitleaks/master/README.md
- S18 gitleaks releases: https://github.com/gitleaks/gitleaks/releases
- S19 sqlc vet: https://docs.sqlc.dev/en/v1.31.1/howto/vet.html
- S20 sqlc verify: https://docs.sqlc.dev/en/latest/howto/verify.html
- S21 sqlc repo and LICENSE: https://github.com/sqlc-dev/sqlc
- S22 sqlc changelog: https://docs.sqlc.dev/en/latest/reference/changelog.html
- S23 Atlas feature compatibility: https://atlasgo.io/features
- S24 Atlas analyzers: https://atlasgo.io/lint/analyzers
- S25 Atlas v0.38 release post: https://atlasgo.io/blog/2025/10/28/v038-analyzers-pii-and-migration-hooks
- S26 MigrationPilot article (secondary source, third-party): https://migrationpilot.dev/blog/atlas-migration-linter-alternatives
- S27 squawk repo: https://github.com/sbdchd/squawk
- S28 goleak releases: https://github.com/uber-go/goleak/releases
- S29 oasdiff releases: https://github.com/oasdiff/oasdiff/releases
- S30 buf breaking docs: https://buf.build/docs/reference/cli/buf/breaking/
- S31 buf v1.75.0 release: https://github.com/bufbuild/buf/releases/tag/v1.75.0
- S32 pact-go README: https://raw.githubusercontent.com/pact-foundation/pact-go/master/README.md
- S34 benchstat / x/perf (search summary, low trust): https://pkg.go.dev/golang.org/x/perf
- S35 goleak newer pseudo-version: https://deps.dev/go/go.uber.org%2Fgoleak/v1.3.1-0.20260827201342-503ad8e57afa
- S36 Homebrew buf formula: https://formulae.brew.sh/formula/buf
- S37 Homebrew gitleaks formula: https://formulae.brew.sh/formula/gitleaks
- S38 local runs, 2026-12-02, go1.27.4 darwin/arm64, golangci-lint v2.14.0: `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0` on `testdata/guard/module`, and `go test -race -json ./...` on `testdata/guard/gotest/fail` and `pass` and on throwaway modules for build, setup, panic, `os.Exit` and toolchain failures
- S39 `go.mod` of golangci-lint v2.14.0, read from the local module cache: `github.com/timakin/bodyclose`, `github.com/ryanrolds/sqlclosecheck`, `github.com/golangci/rowserrcheck`, `github.com/kkHAIKE/contextcheck`
- S40 goleak v1.3.0 `options.go` and `leaks.go`, read from the local module cache

Not checked: depguard v2 schema, forbidigo and errorlint versions, the latest standalone versions of sqlclosecheck and contextcheck, exact gocyclo module path, gosec and oasdiff JSON flags, benchstat output flags, and an actual run of any tool. I did not run `analysistest` or any linter, so the fixture answer is from source reading only. Atlas's free-vs-Pro analyzer split rests on a third-party article, not Atlas's own docs.