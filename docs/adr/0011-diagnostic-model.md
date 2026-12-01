# ADR 0011: One diagnostic model, with stable rule IDs and fingerprints

- Status: Accepted
- Date: 2026-12-01

## Context

Goraph reports obligations (`internal/obligation`): an ID of `<check>/<node>`, four statuses, and evidence lines. Proposal v3 §12 asks for rule IDs from a registry, seven statuses, capability and remediation fields, fingerprints that survive unrelated line movement, and JSON, JSONL, SARIF, Markdown, and terminal output.

## Decision

- Every check emits `Diagnostic` values that follow [`schemas/diagnostic.schema.json`](../../schemas/diagnostic.schema.json). Obligations are replaced, not wrapped; conformance checks map as listed in the [assessment](../validation/assessment.md#obligation-to-rule-id-mapping).
- Statuses: `PASS`, `FAIL`, `UNKNOWN`, `SKIPPED`, `EXEMPT`, `BASELINED`, `ERROR`. A diagnostic for a required rule blocks when its status is `FAIL`, `UNKNOWN`, or `ERROR`.
- A fingerprint is the SHA-256 of rule ID, module-relative file path, the enclosing declaration's qualified name, and the finding's normalized source text (the offending expression or line with whitespace collapsed). Line and column numbers are not part of it. Two findings with one fingerprint are one finding.
- Diagnostics are sorted by file, line, column, then rule ID, so output is deterministic.
- SARIF output is SARIF 2.1.0 with one `run` per invocation and one `rule` per registry rule used.

## Consequences

- A fingerprint changes when the enclosing function is renamed or the offending text changes. That is intended: a baseline entry for code that changed is no longer approved ([ADR 0012](0012-exit-codes-and-statuses.md) baselines).
- Findings from external tools carry their own text; the fingerprint uses the tool's reported source line, normalized, plus the enclosing declaration from `go/ast`.
