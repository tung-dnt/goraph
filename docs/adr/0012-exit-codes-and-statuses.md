# ADR 0012: Exit codes, blocking statuses, baselines, and exceptions

- Status: Accepted; the `guard` commands named below were removed by [ADR 0016](0016-goraph-template-and-go-tooling-checks.md), so `.goraph/guard.yaml` and baselines no longer exist
- Date: 2026-12-01

## Context

Proposal v3 §12 and §15 fix exit codes and require that missing tools never pass, that baselines approve individual findings, and that exceptions are narrow and expire.

## Decision

| Exit | Meaning |
|---|---|
| 0 | Every required rule passed, or is `EXEMPT` or `BASELINED` |
| 1 | At least one required rule is `FAIL` or `UNKNOWN` |
| 2 | Configuration error: invalid or unknown keys in configuration (`.goraph/guard.yaml`, `.goraph/architecture.yaml`, the `architecture:` section of `goraph.yaml`), conflicting profiles, ambiguous classification, bad flags. An error in a spec file under `specs/` is input, not configuration: `validate` exits 1 |
| 3 | A required validator failed to run: missing tool, wrong tool version, crash, timeout, unparseable output (`ERROR`) |

When several apply, the highest code wins.

- **Baseline** (`.goraph/baseline.json`): a list of fingerprints, each with rule ID, file, reason, and approver. A matching finding becomes `BASELINED`. A baseline entry whose finding is gone is reported so it can be retired. `guard check` never adds entries; only `guard baseline create` does, and it refuses critical security rules unless `--include-critical` is given.
- **Exception** (`.goraph/exceptions.yaml`): rule ID, scope (package pattern or file), reason, approver, and expiry date. A matching finding becomes `EXEMPT` until the expiry; after it, the finding is `FAIL` and the expired exception is reported. Rules marked non-exemptible in the registry ignore exceptions.
- Hooks are advisory; CI is authoritative.

## Consequences

- The existing CLI returns 2 for usage errors; that stays, since a bad flag is a configuration error.
- A CI that treats any non-zero exit as failure needs no change; one that distinguishes 3 can retry infrastructure errors without hiding violations.
