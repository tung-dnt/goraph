# Goraph technical design

Status: Final for Phase 0, 2026-12-01. This design implements proposal v2.1 ([`docs/proposal/README.md`](../proposal/README.md)) on the Go target chosen in [ADR 0001](../adr/0001-go-first-target.md). Where this design narrows the proposal, the narrowing is named and links to its ADR.

## Goal

Goraph compiles an approved feature graph into ordinary Go code. The compiler owns structure and control flow. People and agents write only leaf functions with fixed signatures. CI rejects any repository where the code and the graph disagree on what Goraph can check, and it reports what it cannot check as `UNKNOWN`.

## Terms

| Term | Meaning in this design |
|---|---|
| Workspace | A repository that holds `goraph.yaml`, `specs/`, and the generated Go application. It is separate from the compiler repository. |
| Spec | A YAML file under `specs/` that a human approves. Specs are the only authoring source ([ADR 0002](../adr/0002-graph-source-format.md)). |
| IR | The typed, resolved, versioned program built from all specs ([ADR 0003](../adr/0003-versioned-ir.md)). |
| Leaf | A function with a signature from the IR and a body written by a person or an agent. Leaves live in `commands/` and `queries/`. |
| Operation | A processing graph. The compiler writes its whole Go body, as an action in `commands/` or `queries/`, beside the leaves ([ADR 0015](../adr/0015-single-processing-layer.md)). |
| Workflow | A durable state lifecycle. The compiler writes a leanflow `workflow.Definition` for it. |
| Protected file | A file that the compiler writes and that nobody edits. The ownership manifest records its hash. |
| Obligation | One checkable claim about the workspace, with a status of `PASS`, `FAIL`, `UNKNOWN`, or `EXEMPT`. |

## Pipeline

```mermaid
flowchart LR
	S[specs/**.yaml] --> P[parse with source spans]
	P --> R[resolve IDs and types]
	R --> V[validate graph rules]
	V --> I[IR, canonical JSON]
	I --> G[plan files in memory]
	G --> F[go/format every Go file]
	F --> W{--check?}
	W -->|no| D[write files, manifest, lock]
	W -->|yes| C[compare with disk]
	C --> O[diagnostics report]
	D --> Y[verify-implementation and verify-conformance]
	Y --> O
```

Each stage is a pure function from its input to its output, except the last write. `generate` builds the whole plan in memory and formats it before it writes anything. A failure at any stage leaves the disk unchanged.

## Data shapes

### IR

The IR lives in `internal/ir`. Every collection is a slice sorted by ID, so that two compiles of the same specs produce byte-identical JSON.

```go
package ir

const Schema = "goraph.ir/v1"

// ID is a stable dotted identifier such as "hrm.leave.approve".
// The compiler rejects IDs that do not match ^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+$.
type ID string

type Program struct {
	Schema     string
	Module     string // Go module path of the workspace
	Features   []Feature
	Records    []Record // value types for inputs, outputs, and entities
	Errors     []Error
	Leaves     []Leaf
	Operations []Operation
	Workflows  []Workflow
}

type Feature struct {
	ID         ID
	Owner      string
	Domain     string // Go package directory under internal/
	Operations []ID
	Workflows  []ID
	Acceptance []string // paths of acceptance files, relative to the feature
}

type Record struct {
	ID     ID
	Fields []Field // declaration order is kept, because it is the Go field order
}

type Field struct {
	Name string // snake_case in specs, PascalCase in Go
	Type string // a scalar (string, bool, int, uuid, time; decimal arrives in M1) or a record ID, for nested records
}

type Leaf struct {
	ID     ID
	Kind   LeafKind // command or query
	Input  ID       // a Record
	Output ID       // a Record
	Errors []ID
}

type Operation struct {
	ID         ID
	Kind       OpKind // command or query
	Input      ID
	Output     ID
	Errors     []ID
	Permission string
	Entry      StepID
	Steps      []Step
}

type Workflow struct {
	ID          ID
	Entity      ID
	States      []State // Kind is idle, final, or transient. The compiler adds "failed".
	Initial     string
	Transitions []Transition // Event is the label that becomes a typed method
}
```

`Step` is a sealed interface in memory and a tagged object in JSON. Each concrete step type holds only the fields its kind uses, so a `condition` step cannot carry a leaf reference.

```go
type Step interface{ step() }

type Authorize struct{ ID, Next StepID; Permission string }
type Condition struct{ ID StepID; Expr Expr; OnTrue, OnFalse StepID }
type Call      struct{ ID, Next StepID; Leaf ID; Bind []Binding } // one Binding per field of the leaf input, sorted by field
type Binding   struct{ Field string; Expr Expr }
type Return    struct{ ID StepID; Value string }
type Fail      struct{ ID StepID; Error ID }
```

Version 1 supports the step kinds `authorize`, `condition`, `call`, `return`, and `fail`. M1 adds `query`, `create`, `update`, `delete`, `transaction`, `map`, and `validate`. M2 adds `emit` for the outbox. The proposal lists `custom` as a kind. Goraph models custom work as a `call` to a leaf, so that every hand-written body has a declared signature.

Version 1 processing graphs must be trees. Every step except the entry has one predecessor, and every branch ends in `return` or `fail`. The compiler rejects merges and cycles, with the source span of the offending edge. A tree compiles to nested `if` statements without `goto`. Merges come back when a real feature needs one ([risk R11](risks.md)).

### Ownership manifest

`.goraph/ownership.json` lists every path the compiler knows about. The compiler writes it, and `generate --check` compares it like any other protected file.

```json
{
	"schema": "goraph.ownership/v1",
	"files": [
		{"path": "internal/hrm/commands/approve.go", "owner": "compiler", "sha256": "…"},
		{"path": "internal/hrm/commands/deduct_balance.go", "owner": "implementation", "leaf": "hrm.leave.deduct-balance"}
	]
}
```

| Owner | Who edits | What CI checks |
|---|---|---|
| `compiler` | Nobody. `goraph generate` rewrites it. | Bytes match the in-memory plan. |
| `implementation` | The implementation agent assigned to the leaf. | Signature, imports, markers, exported names. |
| `integration` | The integration agent (connectors and custom SQL, M3). | Same as `implementation`, with its own allowlist. |
| `acceptance` | A human, or an agent with separate approval. | Present for every acceptance file the feature names. |
| `maintainer` | Maintainers. Declared in `goraph.yaml`. | Not checked by Goraph. Existing gates apply. |

### Lock file

`.goraph/generation.lock` pins what generation depends on: the Goraph version, the IR schema, the Go toolchain version, and a SHA-256 of the canonical IR. `generate --check` fails GRF-009 on the lock when the running Go version differs from it, naming both versions, because `go/format` output may change between Go releases ([risk R6](risks.md)). The compiler writes every import from the IR and never calls `golang.org/x/tools/imports`, whose output depends on the machine ([prior art](prior-art.md#reproducible-go-output)).

### Diagnostics

Every check produces diagnostics in the one model of [ADR 0011](../adr/0011-diagnostic-model.md) (`internal/diag`, [`schemas/diagnostic.schema.json`](../../schemas/diagnostic.schema.json)). There is no check that only prints text. Each diagnostic names a rule from the registry (`internal/rules/catalog`), for example `GRF-003` for a leaf signature, with `location.symbol` set to the graph node (`hrm.leave.deduct-balance`). The compiler's checks emit one PASS per node they checked, so a report shows what was verified as well as what failed. The architecture check, which `verify-conformance` and `report` run, is `goraph arch check`: it names a package or a function as the symbol (`internal/hrm/commands`, `internal/hrm/commands.DeductBalance`), and it reports its findings and one validator record, `goraph-arch`, instead of a PASS per node.

`goraph report` prints diagnostics as JSON or Markdown. Exit codes follow [ADR 0012](../adr/0012-exit-codes-and-statuses.md): 1 when a required diagnostic is `FAIL` or `UNKNOWN`, 3 when a validator could not run.

## Spec format

Specs are YAML, decoded with `go.yaml.in/yaml/v4` and the options `WithKnownFields` and `WithUniqueKeys`. The parser keeps line and column for every node, and it rejects unknown and duplicate keys. Mermaid files are generated from the IR for review. Nobody writes them ([ADR 0002](../adr/0002-graph-source-format.md)).

```text
goraph.yaml
specs/
	records/<record>.yaml
	features/<feature>/
		feature.yaml
		leaves.yaml
		operations/<operation>.yaml
		workflows/<workflow>.yaml
		acceptance/*_test.go       # owner: acceptance
```

An operation spec, for the approval in proposal 02:

```yaml
id: hrm.leave.approve
kind: command
input: hrm.approve-input
output: hrm.leave-balance
errors: [hrm.insufficient-balance]
permission: hrm.leave.approve
entry: authorize
steps:
  - {id: authorize, kind: authorize, next: check-balance}
  - id: check-balance
    kind: condition
    expr: input.balance.available_days >= input.request.requested_days
    on_true: deduct
    on_false: insufficient
  - id: deduct
    kind: call
    leaf: hrm.leave.deduct-balance
    bind:
      balance: input.balance
      days: input.request.requested_days
    next: done
  - {id: done, kind: return, value: deduct}
  - {id: insufficient, kind: fail, error: hrm.insufficient-balance}
```

Expressions use a CEL subset. `cel-go` parses them with macros disabled. The compiler type-checks the parsed AST against the IR records itself, because `cel-go`'s checker needs protobuf or Go types that do not exist at compile time, and then emits the equivalent Go expression. Production code does not run a CEL interpreter ([ADR 0004](../adr/0004-cel-expressions-compiled-to-go.md)). A CEL name cannot hold `-`, so an expression names the output of call step `check-balance` as `check_balance`.

Errors are declared in `feature.yaml` as `errors: [{id, message}]`, and each becomes a `domain.Err…` sentinel.

A `call` step binds every field of the leaf input exactly once. Each binding is an expression whose type must equal the field type. The compiler rejects a missing field, an extra field, and a type mismatch. In an expression, `input` is the operation input, and the ID of an earlier `call` step is that step's output.

A workspace may hold several domains, one per feature's `domain` (not `server`, `external` or `shared`, which are packages of the workspace). Every ID sits in the domain of a feature, and no ID refers to one of another domain: a record field, a leaf or operation input, output or error, and a called leaf stay in their own domain, and `.goraph/architecture.yaml` lists every domain with no edges, so ARC-003 rejects an import across domains in code too. Code that two domains need lives in `internal/shared`. Each domain gets its own packages ([Generated layout](#generated-layout)). Two IDs of one domain whose last segments generate the same file are rejected; a leaf and an operation of one kind share `commands/` or `queries/`, so they collide there too, and `leaves_contract.go` is reserved.

## Generated layout

Commands and queries are one processing layer ([ADR 0015](../adr/0015-single-processing-layer.md)): a command implements one business action and a query a read-only one, and the compiler writes the action of an operation into the package of its kind, beside the leaves. Ownership is per file, so a directory never grants the right to edit. There is no `operations/` package, and no service or use-case package in its place. Repositories that keep the layout of Lean Go use the `lean-go` profile, and stay usable without Goraph.

```text
internal/<domain>/
	domain/       compiler    records, errors, capability interfaces
	commands/     per file    the action of each command operation and leaves_contract.go (compiler), one file per command leaf (implementation)
	queries/      per file    the same for queries
	workflows/    compiler    one leanflow definition and typed API per workflow
	adapters/     compiler    HTTP and worker adapters, with their sub-packages (M1)
internal/external/db/   compiler and sqlc (M1)
internal/server/        compiler writes wiring, maintainer owns lifecycle
```

An operation with `kind: command` becomes `commands/<last segment of its id>.go`, and one with `kind: query` becomes `queries/<…>.go`. The action calls the leaves of its own package as they are. A command may call query leaves through the `queries` package, as the policy lets `commands` import `queries`; a query that calls a command leaf is a compile error, since `queries` never imports `commands`. Each leaf package that has leaves also gets a compiler-owned `leaves_contract.go` (see [Leaves](#leaves)).

### Allowed imports

`verify-conformance` and `report` judge every import by the architecture policy in `.goraph/architecture.yaml`. `generate` writes that file as a protected file whenever the workspace has a domain, with or without features: it extends the `goraph-native` profile, which holds the layers and their allowlists (`internal/arch/profiles/goraph-native.yaml`), and lists the domains of the IR and the hand-written ones, so the compiler holds no list of folders or imports. An optional `architecture:` section of `goraph.yaml` is merged into that file by `generate`: `domains` lists hand-written domains that follow the native layout without a spec (a name that a feature already has, or that is not a domain name, is an error), and `capability_bindings`, `exclude`, and `layers.<name>.delegate_to` for the layers without an owner add to the profile. It only adds, it cannot loosen a generated layer, and any other key is a configuration error (exit 2) naming the key and line. Anything not on a layer's list fails. That is the difference from Lean Go's denylist tables.

| Package | May import from the workspace | May import from outside |
|---|---|---|
| `domain` | `internal/shared` | `context`, `errors`, `time` |
| `commands` | `domain`, `queries`, `internal/shared`, `internal/external/db` | `context` and the leaf stdlib allowlist |
| `queries` | `domain`, `internal/shared`, `internal/external/db` | `context` and the leaf stdlib allowlist |
| `workflows` | `domain`, `commands`, `queries`, `internal/shared`, `internal/external/db` | the standard library and third-party modules |
| `adapters` (and its sub-packages) | `domain`, `commands`, `queries`, `workflows`, `adapters`, `internal/shared`, `internal/external/db` | the standard library and third-party modules |
| `internal/server` | every `adapters`, `internal/server`, `internal/external`, `internal/external/db` and `internal/shared` package | the standard library and third-party modules |
| `internal/external` (but `internal/external/db`) | every `domain` (to implement its ports), `internal/external`, `internal/external/db`, `internal/shared` | the standard library and third-party modules |
| `internal/external/db` (repository) | nothing | the standard library and third-party modules; database, transaction and embedded-file effects only |
| `internal/shared` | `internal/shared` | the standard library and third-party modules; it has no capability, so any effect in it fails ARC-014 |

`internal/server` wires commands, queries and workflows through adapters; commands reach the database through a port that `internal/external` implements. Packages that `architecture.exclude` names (the template's `cmd/**` and `pkg/**`) are not judged, and neither are imports of them ([ADR 0013](../adr/0013-architecture-policy.md), [ADR 0016](../adr/0016-goraph-template-and-go-tooling-checks.md)). `commands` and `queries` delegate to their own package in the policy: the effect check charges what a leaf does to the leaf, and not again to the actions and the contract that name it.

The leaf stdlib allowlist is `errors`, `fmt`, `math`, `slices`, `maps`, `sort`, `strconv`, `strings`, `time`, `unicode`, and `unicode/utf8`. A leaf that imports `net/http`, `database/sql`, `os`, `reflect`, `unsafe`, or any module outside the workspace fails. Leaves that need data receive it as input, or receive a narrow read interface that `domain` declares (M1).

The architecture check rejects `go` statements (CON-002) and every other effect that a layer does not list (ARC-005, ARC-014), in every layer. A leaf is a function from input to output and nothing else. What the check cannot see, `init` functions, package-level variables and `//go:linkname` in leaf packages (ARC-021, CON-008), is the job of the golangci-lint plugin in `lint/` ([ADR 0016](../adr/0016-goraph-template-and-go-tooling-checks.md)), which skips generated files, so the compiler's actions and contracts are not judged by it.

## Leaves

`generate` writes a leaf file once, when the file does not exist:

```go
package commands

import "example.com/hrm/internal/hrm/domain"

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	// TODO(goraph): implement hrm.leave.deduct-balance
	panic("goraph: unimplemented hrm.leave.deduct-balance")
}
```

Later runs of `generate` never rewrite or delete a leaf file. When the IR removes a leaf, the report lists the file as an orphan. When the IR changes a leaf signature, the compile of the package's `leaves_contract.go` fails, and `verify-implementation` reports the old and new signature. The contract is a compiler-owned file in the leaf package, one per package that has leaves:

```go
// Code generated by goraph. DO NOT EDIT.

package commands

var (
	_ func(domain.DeductInput) (domain.LeaveBalance, error) = DeductBalance
)
```

`verify-implementation` reads leaf files with `go/parser` only, so it reports on code that does not build. The Go build of `leaves_contract.go` is the type-level check of every signature. It fails a leaf when:

- the function is missing or its signature differs from the IR,
- the exact `TODO(goraph)` comment or the `goraph: unimplemented` panic is still present,
- the package exports a name that no leaf or operation in the IR declares: the actions that the compiler writes there are declared by their operations, and its files are in the plan, so they pass (ARC-020, ARC-022).

Removing the marker is not proof of an implementation. Acceptance tests prove behavior.

A leaf that reads or writes the database says `repository: true` in `leaves.yaml`. It then receives the context and the workspace's sqlc queries, `func DeductBalance(ctx context.Context, q *db.Queries, in domain.DeductInput) (domain.LeaveBalance, error)`, from `internal/external/db` (the repository layer). An operation that calls a repository leaf takes `q *db.Queries` after `auth` and passes it on, and its caller chooses the transaction with `q.WithTx(tx)`. Write one query per use case, returning only the columns the leaf needs: that is also how a domain reads data that another domain owns, since domains never import each other. Leaves without the key stay pure.

## Operations

The compiler writes each operation as one function, an action in the package of its kind: `commands/` for `kind: command`, `queries/` for `kind: query`. For the approval spec above, the output is `internal/hrm/commands/approve.go`:

```go
// Code generated by goraph. DO NOT EDIT.

package commands

// Approve implements hrm.leave.approve.
func Approve(ctx context.Context, auth domain.Authorizer, in domain.ApproveInput) (domain.LeaveBalance, error) {
	if err := auth.Require(ctx, "hrm.leave.approve"); err != nil {
		return domain.LeaveBalance{}, err
	}
	if in.Balance.AvailableDays >= in.Request.RequestedDays {
		deduct, err := DeductBalance(domain.DeductInput{Balance: in.Balance, Days: in.Request.RequestedDays})
		if err != nil {
			return domain.LeaveBalance{}, fmt.Errorf("hrm.leave.approve: deduct: %w", err)
		}
		return deduct, nil
	}
	return domain.LeaveBalance{}, domain.ErrInsufficientBalance
}
```

The balance check, the authorization, and the error mapping are compiler-owned. An agent cannot leave out the balance check, because the agent never writes this file. `generate --check` fails when anybody edits it. A `call` step names a leaf of the same package, which the action calls as it is; a command may also call a query leaf, which the action reaches as `queries.<Leaf>(…)`.

## Workflows

A workflow is `specs/features/<feature>/workflows/<workflow>.yaml`. Its entities carry one record, the `entity`. A state is idle (it waits for an event), final, or transient (any other state, which moves on by itself):

```yaml
id: hrm.leave.lifecycle
entity: hrm.leave-request
initial: draft
idle: [draft, pending]
final: [approved, rejected]
transitions:
  - {from: draft, to: checking, event: submit}
  - {from: checking, to: pending, when: entity.requested_days > 0}
  - {from: checking, to: rejected, when: entity.requested_days <= 0}
  - {from: pending, to: approved, event: approve}
  - {from: pending, to: rejected, event: reject}
```

It compiles to `internal/<domain>/workflows/<workflow>.go`, a leanflow `workflow.Definition` that is generic over the entity `E` and the store's transaction `Tx`, so pgstore and any other store fit ([ADR 0009](../adr/0009-leanflow-runtime.md)):

| Spec | Generated |
|---|---|
| `initial: draft` | the initial transition, `{To: LifecycleDraft}` |
| a state | a constant, `LifecycleDraft workflow.State = "draft"` |
| `idle`, `final` | `Idles`, `Finals` |
| `when: <expr>` on an edge out of a transient state | `When: func(e E) bool { p := payload(e); return <expr in Go> }`; `entity` names the record, read through the `payload func(E) <record>` that `Lifecycle[E, Tx]` takes |
| `event: approve` on an edge out of an idle state | `func LifecycleApprove(ctx, advance, id, payload)`, which calls `advance(ctx, id, LifecycleApproved, payload)`; `advance` is `Orchestrator.Advance` or `pgstore.Driver.Advance` |
| (implicit) | a `failed` state and one `workflow.Never` edge to it from every non-final state |

The caller sets `Do` and `Commit` on the transitions before `workflow.New`; goraph generates none in M0. The compiler checks what `workflow.New` checks at startup, and what it does not: every state is reachable from the initial state; a transient state has an edge out, at most one unguarded, and no event; every edge out of an idle state has an event and no guard, with distinct events and distinct targets per state; and one event goes to one state throughout the workflow, since it compiles to one function. `generation.lock` records the leanflow version the code targets (`gen.Leanflow`), and the workspace's `go.mod` requires it.

M2 generates the persistence that implements `workflow.Entity` for pgstore: an idempotent insert, a claim that counts attempts, a compare-and-set transition, and a commit in the same transaction. Nestflow's claim, receipt, and crash test design is the reference for that work.

## Commands

| Command | Does | Exit status 1 when |
|---|---|---|
| `goraph init <module> <dir>` | clone the goraph-template, rename its module and app word, record the template in `goraph.yaml`, pin `goraph` as a Go tool, and write the empty workspace's `.goraph` files ([ADR 0016](../adr/0016-goraph-template-and-go-tooling-checks.md)) | the directory is not empty, the module path is invalid, or the template no longer has the files it edits |
| `goraph validate` | parse, resolve, validate | any spec error |
| `goraph generate` | write protected files (the architecture policy among them), missing leaves, manifest, lock | any spec error, or a protected path is not writable |
| `goraph generate --check` | compare the plan with the disk, without writing | any protected file differs, is missing, or exists on disk without being in the plan |
| `goraph verify-implementation` | leaf checks (GRF-002, GRF-003, ARC-020, ARC-022) | any required leaf diagnostic fails |
| `goraph verify-conformance` | architecture check (ARC-002, CON-002, and the other `arch` rules) and acceptance checks (GRF-007); leaf purity (ARC-021, CON-008) is the lint plugin's | any required diagnostic fails or is unknown |
| `goraph report --format json\|markdown` | run all checks and print diagnostics | same as the checks |

`generate --check` reads the disk, not `git`. A protected directory that holds a file outside the plan fails, even when the file is untracked. That closes the gap in Lean Go's `sqlc-verify`, which ignores untracked files. The leaf packages (`commands/`, `queries/`) are not protected directories, since they hold leaves beside compiler files: each compiler file there is compared, and ARC-022 reports a file that the plan does not name.

## Compiler repository

```text
cmd/goraph/              CLI entry point
internal/spec/           YAML decoding with source spans
internal/ir/             IR types and canonical JSON
internal/compile/        spec to IR: resolve, type-check, graph rules
internal/expr/           CEL subset to Go expressions
internal/gen/            IR to an in-memory file plan, go/format
internal/workspace/      disk access, manifest, lock, generate --check
internal/verify/         verify-implementation, verify-conformance
internal/arch/           architecture policy: layers, import and effect checks, profiles (goraph arch check)
internal/diag/           diagnostic model, fingerprints, report formats
internal/rules/          rule registry, one YAML file per rule
lint/                    golangci-lint plugin, its own Go module: ARC-021, CON-008
examples/hrm/            sample workspace, used as a golden test
testdata/reject/<case>/  overlays that make examples/hrm non-conformant
```

The compiler repository is separate from the workspaces it generates, as proposal 07 requires. `examples/hrm` is a test fixture with its own `go.mod`. It is not a product. `lint/` is a separate module too, so that a workspace's custom golangci-lint build takes the plugin without the compiler.

## Quality gates

The compiler repository uses the Lean Go gate set without exceptions: `gofmt`, `go vet`, `golangci-lint` with Lean Go's linters, `go test -race ./...`, `govulncheck`, and `gitleaks`. CI also runs, against `examples/hrm`:

1. `goraph validate`
2. `goraph generate --check`
3. `goraph verify-implementation`
4. `goraph verify-conformance`
5. `go vet ./...` and `go test -race ./...` inside the workspace
6. the rejection suite, which applies each `testdata/reject` overlay to a copy of the workspace and asserts that exactly the expected rule fails for the expected node

Generated files carry the header `// Code generated by goraph. DO NOT EDIT.`. Linters that honor that header skip generated files, as Lean Go already configures for sqlc output. The generated code still compiles, passes `go vet`, and runs under the tests. No existing Lean Go gate is turned off or loosened for generated code.

## Milestones

[`milestones.md`](milestones.md) lists the milestones, their scope, and their exit checks. M0 is the proof of concept for this design.

## Open decisions

| Decision | Owner | Record |
|---|---|---|
| Decimal type and library for money and leave days | Compiler maintainer | M1 |
