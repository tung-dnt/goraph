# ADR 0015: Commands and queries are one processing layer; there is no operations package

- Status: Accepted
- Date: 2026-12-04
- Amends: [ADR 0005](0005-code-ownership.md) (where the leaf contract lives, and which directories are compiler-owned), [ADR 0013](0013-architecture-policy.md) (the layers of `goraph-native` and `domain-cqrs`)

## Context

Until now the compiler wrote every spec operation into `internal/<domain>/operations/<id>.go`, a second processing layer above the leaves in `commands/` and `queries/`. Adapters and workflows called the operation, and the operation called the leaves. The validation plan of 2026-12-04 (section 5) replaced that design: the user selected one processing layer, commands and queries, with multi-step business orchestration in workflows. The `operations/` layer goes without a service, use-case or coordinator package in its place, and ownership is tracked per file, since directory membership alone never grants the right to edit (section 11).

## Decision

- The compiler no longer generates `operations/`, and the `goraph-native` and `domain-cqrs` profiles no longer have the layer.
- The spec format and the stable IDs do not change: `specs/features/<feature>/operations/*.yaml`, `kind: command|query`, and `operations:` in `feature.yaml` stay. An operation is still an IR node; only its output moves.
- An operation with `kind: command` generates a compiler-owned file in `internal/<domain>/commands/`, and one with `kind: query` in `internal/<domain>/queries/`, named after the last segment of its ID. It is the function that `operations/` held (same signature, same steps), and it calls the leaves of its own package as they are.
- A command may call query leaves, through the `queries` package, as the policy lets `commands` import `queries`. A query that calls a command leaf is a compile error, because `queries` never imports `commands`.
- The leaf signature contract moves into the leaf packages as `commands/leaves_contract.go` and `queries/leaves_contract.go`, compiler-owned, one for each package that has leaves.
- A leaf and an operation of one kind share their package, so they share the one-file-per-ID rule: two IDs of one domain and kind whose last segments are equal, and a last segment of `leaves-contract`, are compile errors.
- Ownership stays per file. A leaf package is not a protected directory: each compiler file in it is compared byte for byte (GRF-009), ARC-020 accepts the exports of the generated actions, and ARC-022 accepts every file the plan names.
- Policy. `workflows` import `self.domain`, `self.commands` and `self.queries`, and delegate to `commands`, `queries` and `external`. `adapters` match `internal/{domain}/adapters/**`, import `self.domain`, `self.commands`, `self.queries`, `self.workflows` and `self.adapters` (its own sub-packages), and delegate to `commands`, `queries` and `workflows`. `commands` and `queries` delegate to their own package too: the actions and the contract refer to the leaves, so a leaf's effect is charged to the leaf, and not again to every function that names it.
- The leaf purity checks (ARC-021, CON-008) leave `goraph verify-conformance`: the golangci-lint plugin in `lint/` takes them ([ADR 0016](0016-goraph-template-and-go-tooling-checks.md)), and skips generated files, as the compiler's actions and contract are.

## Alternatives rejected

- **Keep `operations/` as a layer of its own.** It is a second place for business processing beside commands and queries, and adapters would choose between them. Every generated action would forward to a leaf through a package of its own, which is the forwarding layer the plan rules out.
- **Replace it with a service, use-case or coordinator package.** The same forwarding layer under another name. The plan forbids it: independently meaningful actions are composed by workflows, and an action's own steps live in the action.

## Consequences

- The IR version stays `goraph.ir/v1`. The IR holds no output path, and `examples/hrm/.goraph/ir.json` is byte-identical before and after. `goraph.ownership/v1` and `goraph.lock/v1` keep their shape; only the paths in the manifest change. A change to what the IR says would bump the version, with a migration (ADR 0003).
- A workspace generated before this change needs a migration. Delete `internal/<domain>/operations/`, replace `operations.X` with `commands.X` or `queries.X` in what calls it (acceptance tests, adapters, wiring), and run `goraph generate`. `generate` never deletes a file, and the stale package then fails ARC-016 under the new policy, since it is in no layer. Repositories on a custom profile, and the `lean-go` profile, are not affected.
- A leaf and an operation of the same kind can no longer share a last segment, as they could when they lived in different packages. `goraph validate` says which two IDs collide.
- Not checked here: that independent business actions are composed only by workflows. An operation cannot call another operation, but nothing stops a hand-written command from calling another command in the same package.
