# 03 — Compiler, generated architecture and ownership

## Pipeline

Parse → normalize → resolve references → type/effect/architecture validation → generation plan → SQL generation → sqlc (Go target) → application generation → formatting → verification. Pin compiler, template and tool versions; deterministic ordering and no timestamps in reproducible output. Stage generation in a temporary tree, validate, then publish atomically where practical. Maintain a manifest of owned paths and content hashes; reject conflicts and path traversal.

## Graph Lean Go profile

```text
internal/hrm/
  domain/                         # protected types, contracts, errors
  adapters/                       # protected transport and worker adapters
  workflows/
    leave.definition.go           # protected durable state definitions
  operations/                     # protected processing orchestration
    approve_leave.go
  commands/                       # editable custom mutation/rule leaves
    calculate_leave_days.go
  queries/                        # editable custom read leaves
    calculate_team_coverage.go
internal/external/db/              # sqlc output, SQL and migrations
internal/server/                   # explicit generated wiring + maintained lifecycle
```

The six-package profile deliberately differs from Lean Go's current three-package conventions. Keep original Lean Go usable without Goraph. Revise architecture tests explicitly for the profile. No unnecessary repository/service forwarding layers. Adapters call operations/workflows; workflows call generated operations or typed command callbacks; operations call commands/queries; commands may call approved queries; leaves cannot import orchestration or transport. Domain remains pure. Prevent direct cross-service internal imports.

## Ownership

| Owner | Scope |
|---|---|
| Modeling agent + human approval | specs/** |
| Compiler | domain, adapters, workflows, operations, generated wiring and SQL |
| Implementation agent | assigned commands/ and queries/ files only |
| Integration agent | assigned connector implementation and approved custom SQL |
| Maintainer | runtime, compiler, CI, architecture rules |

Use actual sandbox/filesystem allowlists, not only AGENTS.md. CI validates changed paths, generated integrity and protected policy changes. Protect approval rules and required checks outside implementation-agent control. Worktrees isolate concurrent tasks but are not security boundaries by themselves.

## Placeholders

```go
func CalculateLeaveDays(in domain.LeaveInput) (domain.LeaveDays, error) {
    // TODO(goraph): implement hrm.leave.calculate-days
    panic("goraph: unimplemented operation")
}
```

Generate once; preserve implemented bodies on regeneration. Generate protected signature assertions. Contract changes report incompatibility; removed operations report orphans. Never silently overwrite or delete custom code. Detect exact TODO marker, placeholder panic/error, missing symbols and signature mismatches. Removing a marker is not proof of implementation.

## Capability enforcement

Generate narrow typed interfaces for allowed reads, writes and connectors when necessary. Pure leaves receive only data. Queries receive read-only access; workflow commits receive transaction-scoped capabilities. Do not expose unrestricted pool/sqlc clients where that would permit bypassing workflow state, tenant boundaries or declared effects. Enforce imports, prohibit unapproved raw network/SQL access, and reinforce with DB permissions and runtime identity. Interfaces are not a complete sandbox.

## Regeneration

`goraph generate --check` regenerates protected outputs into a clean temporary tree and compares with committed files. New leaves get placeholders; existing leaves are preserved. Applied migrations are immutable. Source ownership manifest and source maps are derived artifacts, not authority for changing the graph. Pin generation inputs in a lockfile.
