# Lean Go audit (Phase 0)

Status: read-only audit of `~/projects/lean-go` for [proposal v3](../proposal/v3-go-validation.md), 2026-12-01, at local HEAD `5e5c4227` on `feat/workflow-foundation` (unpushed; `origin/main` is `fbee63d9`). Citations are `path:line` in that working tree. Nothing was built or run.

> 2026-12-04: `goraph guard` was deleted ([ADR 0016](../adr/0016-goraph-template-and-go-tooling-checks.md)). Where this document describes the guard runner, tier selection, baselines, or `guard.yaml`, it is history; golangci-lint, `go test -race`, govulncheck, and gitleaks run from the goraph template instead.

- HEAD is `refs/heads/feat/workflow-foundation` at `5e5c4227`, subject "refactor: use leanflow for the workflow runtime". [verified: .git/HEAD; .git/refs/heads/feat/workflow-foundation; .git/COMMIT_EDITMSG]
- `origin/main` is `fbee63d9`. The loose ref wins over the stale `packed-refs` entry (`2800dc24`). `git log origin/main -1` should show `fbee63d`; its subject is [unknown]. [verified: .git/refs/remotes/origin/main; its reflog, fast-forward 7a78316→fbee63d]
- Local `main` is `7a78316`, one fast-forwarded commit behind `origin/main`. [verified: .git/refs/heads/main; origin/main reflog]
- **HEAD is not pushed.** `origin/feat/workflow-foundation` is `3a4836b`. The reflog has `3a4836→5e5c422` with no push entry after it. [verified: .git/refs/remotes/origin/feat/workflow-foundation; .git/logs/refs/heads/feat/workflow-foundation]
- Relationship: both branches descend from `2800dc24`. HEAD adds 4 commits, and origin/main adds 3. That is about 4 ahead and 3 behind. [inference: reflogs only; no ancestry check possible]
- Whether the working tree is clean: [unknown]

## 1. Layout rules

- Package tree: `LEANGO.md:25–39`. Mermaid diagram: `:41–55`. The diagram has `external --> pkg` (`:54`) but no `pkg →` or `ui → external` edge. [verified: LEANGO.md]
- Do/Don't: `:57–60` (inspect pkg, SDK adapters under `internal/external`, cross-domain imports listed in `domains`). `:62–66` (no domain, server or UI imports from pkg or external). [verified]
- Flat-domain rules: `:68`. "Don't introduce `workflows/`, `handlers/`, `services/` subpackages, or a service layer that only forwards calls": `:108–109`. [verified]
- File-role table: `:94–103` (`_api`, `_http`, `_views`, `_query`/`_policy`, `_store`, `_worker`, `_workflow_definition`, `_workflow_<step>`). "Not every role needs a file": `:105–106`. [verified]
- **Enforcement of role naming: none.** `architecture_test.go` (all 536 lines read) has no file-name rule. Every `strings.HasSuffix` call in `internal/`, `pkg/`, `cmd/` tests only `.go`, `_test.go`, `.ts`, `.png` or `/`. [verified: ast_grep; architecture_test.go:215, 453]
- Flatness is enforced, by `misplaced()` at `architecture_test.go:93–95` (see §2).

## 2. `internal/architecture_test.go`

Declarations:
- `module` `:22`; `domains` `:27–30` (`auth`, `note`, no edges); `cmdAllowed` `:34–36` (`cmd/admin`→`internal/auth`); `cmdRoots` `:39`; `bannedLibraries` `:42–47` (echo, gorilla/, go-playground/validator, go-chi/); `sdkPrefixes` `:50` (aws-sdk-go-v2); `pathsPkg` `:172`; `webAreas` `:253–256` (`shell`: none; `note`: `shell`); `webRootFiles` `:264` (app.ts, register.ts, globals.d.ts). [verified]

Functions and rules:
- `TestArchitecture__EveryImportFollowsTheEdges` `:65–83`. Asserts `internal/server` exists (`:67`) and every domain in `domains` has a package `internal/<name>` (`:80–82`).
- `misplaced()` `:87–105`. A sub-package of a listed domain fails (`:93–96`). A top-level `internal/X` fails unless X is `server`, `ui`, `pkg`, `external` or a listed domain (`:99–104`).
- `forbidden()` `:109–154`. Banned libraries `:110–114`. SDK imports only under `internal/external` `:115–119`. `cmd/*` `:126–127` via `cmdForbidden` `:157–168`. pkg and external: no domain, server or ui `:128–131`. ui: no domain, no server except paths `:132–135`. paths is a leaf `:136–137`. Anything under server is free `:138–139`. A domain: no server except paths `:140–143`; cross-domain only along `domains` `:144–146`. Everything else: no domains `:147–150`.
- Helpers: `isServer` `:175–177`, `isUnder` `:180–182`, `domainOf` `:185–196`.
- `goImports` `:200–248`. Skips `node_modules`, `testdata`, `tmp`, `dbs`, `.git` (`:210`) and `_test.go` (`:215`). Packages with only test files are invisible.
- Web: `TestArchitecture__WebAreasFollowTheirEdges` `:285–308`; `…WebEdgesAreJudged` `:312–358`; `…WebImportsAreRead` `:362–392`. `webAreaOf` `:396–402`, `webMisplaced` `:406–414`, `webForbidden` `:418–442`.
- Web rules: root files import every area. `note` may import `shell`. `shell` imports only itself. Nothing leaves `web/js`. [verified]

**Which rules reject `internal/<d>/{domain,operations,commands,queries,workflows,adapters}`:**
1. If `<d>` is in `domains`, every sub-package fails at `:93–95`.
2. If `<d>` is not in `domains`, it fails at `:103–104`.
3. Even with no sub-packages, `internal/<d>` itself must be a package. `:80–82` fails otherwise.
4. An `adapters/` sub-package importing `aws-sdk-go-v2` fails at `:115–119`.
5. Any sub-package importing `internal/server` (except paths) fails at `:141–143`.
6. A sub-package importing another domain fails at `:144–146`.
7. `cmd/*` importing a domain sub-package fails at `:160–167`.
8. `pkg/`, `internal/external/`, `internal/ui/` importing a domain sub-package fails at `:128–135`.
9. Allowed: `internal/server/` importing domain sub-packages `:138–139`. Domain sub-packages importing `internal/external/db`, `pkg`, `internal/ui` or paths (no rule).

## 3. Quality gates

justfile (line numbers verified by probes for `:36 :60 :95 :129 :133 :137 :158 :164`; others counted):
- `check` `:164`: `sqlc-verify sqlc-vet lint vuln types secrets deps dupes test browser build`.
- `lint` `:133–134`: `golangci-lint run`, **no pinned version locally**.
- `vuln` `:137–138`: `go tool govulncheck ./...`. x/vuln v1.9.0 (`go.mod:128`). Tool block `go.mod:137–142`.
- `sqlc-verify` `:141–143`: regenerate, then `git diff --exit-code` on generated `internal/external/db/*.go`. `sqlc-gen` `:91–92` is `go tool sqlc generate`. sqlc v1.31.1 (`go.mod:102`; header in `db.go:2–3`).
- `sqlc-vet` `:95–96`: `go tool sqlc vet`.
- `types` `:146–147`: `bun run typecheck`. Script `tsc --noEmit` on both tsconfigs (`package.json`). TypeScript `^5.6.0` is a range.
- `secrets` `:150–151`: `gitleaks git --redact --no-banner`, gitleaks v8.30.1 (`:36`, via `go run`).
- `deps` `:154–155`: `osv-scanner scan source -r .`, v2.7.0 (`:37`).
- `dupes` `:158–161`: `bun x --bun jscpd@4.3.0`. `.jscpd.json`: `threshold 0`, `minTokens 70`, Go/TS/JS/CSS.
- `test` `:129–130`: `go test -race -coverprofile=cover.out ./...` after `css js`.
- `browser` `:60–61`: `go test -count=1 -race -tags browser -run '^TestBrowser$' -v ./internal/server`. Playwright 1.65.1 (`package.json`). Install at `:56–57`.
- `build` `:183–184`: `go build -o ./tmp/main ./cmd/web`.
- `css`: Tailwind 4.3.3 and daisyUI 5.7.37 (`versions.env:5–6`). `js`: esbuild v0.28.2 (`go.mod:44`). `migrate`: golang-migrate v4.19.1 (`go.mod:7`), not in `check`.

`.golangci.yml`:
- `run`: timeout 5m, tests true (`:3–5`).
- Enabled linters `:10–17`: errcheck, govet, staticcheck, revive, gosec, errorlint, ineffassign, unused.
- Exclusion `:18–20`: `generated: strict`.
- No formatter section, so gofmt and goimports run nowhere. [verified: whole file; justfile; test.yml]

CI (`.github/workflows/test.yml`):
- Triggers `:3–7`: push and PR, **main and dev only**. The feature branch gets no CI until a PR.
- Job `static` `:11`. Postgres 17-alpine service `:14–27`. `GO_DATABASE_TESTCONNECTION` `:33`.
- Steps, in order: checkout with full history `:35–39`; setup-go from go.mod `:41–46`; setup-bun 1.4.2 `:48–52`; golangci-lint-action v8 with v2.14.0 `:54–58`; setup-just `:60–61`; tailwind-install `:63–66`; bun install frozen `:68–69`; SQL `:72–74`; Lint `:76–78`; vuln `:80–82`; Types `:84–86`; Secrets `:88–90`; Dependencies `:92–94`; Duplicate code `:96–98`; Tests `:100–102`; Chromium `:104–106`; Browser `:108–110`; evidence upload on failure `:112–120`; Build `:122–124`. Every step has `if: !cancelled()`.
- CI does not call `just check`, but runs the same set of gates. [verified]

Discrepancies:
- `AGENTS.md:16` lists `just check` **without `browser`**. `justfile:164` and `CONSTRAINTS.md` include it.
- `CONSTRAINTS.md` says a fixture is ignored via `.gitleaksignore`. That file is absent. [verified: read returned not found]

## 4. Workflow runtime

- `go.mod` has **no `github.com/tung-dnt/leanflow` requirement**: direct block `:5–15`, indirect `:17–135`, tool `:137–142`. [verified]
- No Go file imports `leanflow/workflow`, `leanflow/worker` or `leanflow/pgstore` (exact-literal ast search over `internal/`, `pkg/`, `cmd/`). `public/` was not searched. [verified]
- `pkg/workflow`, `pkg/worker`, `pkg/workflowmut` and `pkg/log/span.go` are gone. `pkg/log` holds `log.go` and `log_test.go` only. [verified: glob; HEAD commit message]
- **Stale doc:** `LEANGO.md:36` and ADR 0001 still say `pkg/` holds "workflow and worker". [verified]
- Leanflow, live: root module `github.com/tung-dnt/leanflow` (go 1.27.4) with `workflow/` and `worker/` directories. Separate module `github.com/tung-dnt/leanflow/pgstore` requires `leanflow v0.1.0`, pgx v5.13.0 and testcontainers v0.45.0. [verified: raw go.mod files; GitHub contents API]
- Tags: `v0.1.0` and `pgstore/v0.1.0`, both dated Dec 1 2026. The tags page came through a fallback reader, so treat it as lower confidence. [verified: github.com/tung-dnt/leanflow/tags]
- **Migration copy:** lean-go `internal/external/db/migrations/000003_workflow_entities.up.sql` and leanflow `pgstore/migrations/0001_workflow_entities.up.sql` have identical DDL, columns and indexes. Only the header comment differs. [verified: both files]
- Wiring: ADR 0003 says the server starts the driver only when `note` moves to workflows. Today `run.go` starts no driver. [verified: docs/adr/0003 "Wiring"; run.go:38–84]
- **The note domain violates ADR 0003.** It writes directly: `note_http.go:62` (`q.CreateNote`), `:112` (`q.DeleteNote`). `internal/note` has no `*_workflow_*` files. LEANGO.md `:90–92` acknowledges this. [verified]
- `docs/conventions/workflow.md` (summary): a definition lives in the domain. It has one initial edge, named states, guards, and Do/Commit callbacks. `Start` is idempotent on the key. The store is `pgstore.NewStore[P]` over `workflow_entities`. Commit writes go through the transaction. Do must be replay-safe. The caller picks `RunNow` or `Wake`. `Advance` is for external decisions. Parents fan out to children and join. Retry is per transition. [verified: workflow.md headings: "Define the graph", "Wire it once", "Persistence is the correctness boundary", "Start, then run inline or in the background", "Lease rule", "Children and joins", "Error decisions and results"]
- Adoption cost: pgx goes from v5.10.0 (`go.mod:8`) to v5.13.0, and testcontainers from v0.44.0 (`:11–12`) to v0.45.0. Both come from pgstore's requirements. [inference]

## 5. Concurrency conventions (docs → goraph candidate policy)

Documented rules:
- **Who spawns:** only the process owner, through the leanflow worker. "Don't launch a request-owned goroutine" (ADR 0002, Decision). "Do not write a scan loop, a goroutine, a retry loop or a worker" in a domain (`background-work.md`, "Workflow entities: the driver"). Same for workflow (`workflow.md`, top Do/Don't). AGENTS.md `:15`.
- **One worker per process lifecycle.** A second `Run` returns `ErrAlreadyStarted`. Build a new instance for a new lifecycle (`background-work.md`, "Own shutdown…").
- **Serial:** `Work` and `Tick` never overlap. A slow callback delays or coalesces ticks (`background-work.md`, "Do / Don't").
- **Bounded:** no explicit concurrency bound beyond serial callbacks and `DriverConfig.Batch`. The repo does not set `Batch`. [unknown: value and semantics]
- **Lease:** a step must finish inside `LeaseTTL`, with the driver giving about 80% (`workflow.md`, "Lease rule"). `Transition.Timeout` must stay below four fifths of `LeaseTTL` (`workflow.md`, "Timeouts, cancellation and versions").
- **Wake:** only after the commit. A coalescing hint, never a queue (`background-work.md`, "Do / Don't").
- **Shutdown:** cancel **and join** `Run` before closing the pool or any callback dependency. Cancellation is cooperative. Callback panics are not recovered (`background-work.md`, "Own shutdown…").
- **Recovery:** startup scan recovers work without a wake. Tests must prove it (`background-work.md`, "Verify durable recovery").
- **Limit:** worker serialization is per process, not a distributed claim (ADR 0002, Limits).

What the code does:
- The only production goroutine is `internal/server/run.go:129` (`go func() { served <- srv.Serve(listener) }()`). Channel `:128`. Select `:131–136`. Shutdown with timeout `:138–143`. Join `:144` (`<-served`). The pool is closed by the deferred closure `:66` → `run.go:192–193`. [verified]
- Test-only goroutines: `servertest/servertest.go:231–233` and `pkg/middleware/timeout_test.go:158`. [verified: ast `go func`]
- HTTP timeouts: `run.go:100–107`. Shutdown timeout: `:139`. [verified]
- No `MaxConns` is set on the pool (`run.go:179`), so pgx defaults apply. [inference]
- No worker, driver or domain goroutine exists. [verified]
- **No test or linter checks any of these rules.** [inference]

## 6. Database seams

- Pool creation: `internal/server/run.go:179` (inside `openDatabase` `:158`). Also `cmd/admin/main.go:46`, and test-only `servertest.go:246` and `external/db/notes_test.go:51`. [verified]
- Ping: `run.go:186`. Health probe: `internal/server/handlers.go:21–43` (`pool.Ping` at `:29`). [verified]
- sqlc construction: `run.go:78` (`NewServer(..., db.New(pool), ...)`). `cmd/admin/main.go:63` (`db.New(pool).CreateUser`). [verified]
- Wiring into routes: `server.go` `deps` struct holds `pool` and `queries *db.Queries`. `routes.go:44` gives the pool to the health probe. `:49` gives `d.queries` to `auth.HandleLoginSubmit`. `:55–58` give `d.queries` to the note handlers. [verified]
- Middleware: `server.go:84` (`middleware.LoadUser(queries, …)`). `pkg/middleware/auth.go:40` takes `*db.Queries`. `q.GetUser` at `:56`. [verified]
- Domain handlers take the **concrete** `*db.Queries`: `note_http.go` (`HandleList`/`HandleCreate`/`HandleShow`/`HandleDelete`). `auth/login_http.go:38` (`HandleLoginSubmit(q *db.Queries)`), which calls `authenticate` at `:53`. `auth/password_policy.go:21`, `q.GetUserByEmail` at `:22`. [verified]
- Note reads and writes: `note_http.go:62` (`CreateNote`), `:84` (`GetNote`), `:112` (`DeleteNote`), `:146` (`CountNotes`), `:153` (`ListNotes`). [verified]
- **Narrow interfaces:** only `db.DBTX` (`internal/external/db/db.go:14–18`, Exec/Query/QueryRow), consumed by `db.New` (`:20–22`). There are no domain store or repository interfaces. The only other interfaces are in `pkg/form`. [verified: ast `type $N interface` over `internal/`, `pkg/`, `cmd/`]
- Transactions: `WithTx` is at `db.go:28–32`. Its only call site is `notes_test.go:67`. No production transaction exists. [inference: from reads of run.go, note, auth, middleware and cmd/admin; ast search unreliable for this pattern]
- Who imports `internal/external/db`: `pkg/middleware/auth.go:11`, `pkg/postgres/migrate.go:19` (embed FS at `:34`), `internal/ui/request.go:14` (`AuthUser *db.User`; assigned at `:83`), plus server, auth, note, cmd/admin. [verified]
- **Diagram gap:** `pkg → external` and `ui → external` are allowed by the architecture test (no rule forbids them) but absent from `LEANGO.md:41–55`. There is no cycle: `external/db/embed.go` imports only `embed`. [verified]
- SQL placement: `sqlc.yaml:4–5` (queries and schema dirs) and `:9` (output dir). Queries: `notes.sql` (CreateNote, GetNote, CountNotes, ListNotes, DeleteNote) and `users.sql` (GetUser, GetUserByEmail, CreateUser). [verified]

## 7. Lean-go rules that conflict with a goraph-native sub-package domain layout

Enforced by `architecture_test.go`:
1. `:93–95` a domain is one flat package.
2. `:80–82` `internal/<d>` must itself be a package with a root file.
3. `:27–30` and `:103–104` domains must be listed; unlisted top-level packages are rejected.
4. `:144–146` cross-domain edges only along the `domains` map.
5. `:140–143` domain code may import only `internal/server/paths` from server.
6. `:115–119` AWS SDK imports only under `internal/external`, so no domain `adapters/` can host SDK code.
7. `:157–167` `cmd/*` imports only server, pkg, external and `cmdAllowed`.
8. `:128–131` pkg and external cannot import domains.
9. `:132–135` ui cannot import domains.
10. `:148–149` only server imports domains.
11. `:110–114` router and validator libraries are banned.

Documented only (not enforced):
12. `LEANGO.md:108–109` bans `workflows/`, `handlers/`, `services/` subpackages and forwarding-only service layers. That conflicts with `commands/`, `queries/`, `operations/` if they forward.
13. `AGENTS.md:13` says don't hide steps in workflow subpackages. ADR 0003 says every mutation goes through a workflow, which conflicts with a `commands/` direct-mutation path.
14. `sqlc.yaml:4–5` and `docs/conventions/data.md` keep all SQL and generated code in `internal/external/db`, which conflicts with a domain `queries/` package.
15. `LEANGO.md:57–60` and the `<concern>_store.go` role put adapters under `internal/external`, which conflicts with a domain `adapters/` package.
16. ADR 0001 and `AGENTS.md:12` (handlers take concrete deps; no interface only for tests) conflict with port interfaces in `operations/`.

Still compatible: `pkg/`, `internal/server/`, `internal/ui/` and `internal/external/` may hold sub-packages, because the test restricts only domains and top-level names. Domain sub-packages may import `internal/external/db`, `pkg`, `internal/ui` and `internal/server/paths`.

## 8. Drift summary

- ADR 0003 "every mutation is a workflow": `note_http.go:62,112` writes directly.
- No driver is wired: `run.go` starts none.
- leanflow is documented but absent from `go.mod`, and no Go file imports it.
- `LEANGO.md:36` and ADR 0001 describe `pkg/workflow` and `pkg/worker`, which were removed.
- Diagram omits `pkg → external` and `ui → external`.
- `AGENTS.md:16` drops `browser` from `check`.
- `.gitleaksignore` is referenced but absent.
- HEAD is unpushed, and CI does not run on feature-branch pushes.

## Caveats

- All file facts are working-tree state, not HEAD. [unknown: whether the working tree matches HEAD]
- Nothing was built, tested or linted, per role.
- Markdown line numbers were verified by probes for `LEANGO.md:25, 68, 94, 108, 115, 172, 187`. Other doc citations use headings.
- Ast patterns with a single-argument call or `$$$ARGS` missed known matches. I filed this with `_report_issue`. Negative results from those patterns were treated as unreliable.

Skipped: `go.sum`, Dockerfile, frontend docs, `servertest.Stop()`, and the `DriverConfig.Batch` value. Risk: the note domain already violates ADR 0003, so any goraph workflow port inherits that gap.