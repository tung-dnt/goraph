# 07 — Monorepo-first workspace

Centralize semantic knowledge while preserving independent deployments. Git is the initial versioned contract registry. Polyrepo support is a later extension, not a requirement for MVP.

```text
enterprise/
  goraph.yaml
  specs/
    system.mmd
    features/<feature>/{feature.yaml,business.mmd,processing/,acceptance/}
    models/
    contracts/{http/,events/}
    policies/
  apps/<service>/{internal/,go.mod}
  packages/{connectors/,workflow/,worker/,contracts/}
  deploy/
  .goraph/{generation.lock,ownership.json,traceability.json}
  go.work
  justfile
```

The layout illustrates the Go target; TS can use workspace packages and Nx if selected. Features may span services; each entity/operation has one owner. Use generated public contracts, never cross-service internal imports or unapproved database access. Shared packages contain technical mechanisms and public contracts, not arbitrary shared business internals. Start with modular monolith if appropriate; remote extraction requires explicit failure, latency and consistency policies.

## Affected analysis

Build dependency edges from semantic references, generated source mappings, actual imports, shared runtime/tool versions, contracts, migrations and deployment config. Diff against merge base; include reverse transitive dependents and relevant acceptance tests. Unknown or untracked dependencies trigger broader checks; global graph validation always runs. Run periodic full verification to detect omissions. Cache only using complete pinned input fingerprints.

```sh
goraph affected --base origin/main
goraph generate --affected
goraph verify --affected
goraph test --affected
goraph build --affected
```

Do not build a general task runner: use Go toolchain, just and CI; Nx/Bazel only when warranted. Separate build artifacts, IAM, deployment and release records per service. Check deployed compatibility independently of source compatibility. Agents have global read access where authorized and task-scoped write access; isolate concurrent worktrees. Keep compiler repository separate from generated enterprise workspaces; consume pinned releases.
