# 06 — Graph-to-code conformance and CI

Generated integrity is necessary but insufficient. A valid signature and removed TODO can hide missing business checks. Generate control flow, transaction boundaries, authorization and event routing wherever modeled; restrict AI to leaf functions. Verify the remaining obligations independently.

```mermaid
flowchart TD
  A[Approved feature graph] --> B[Expected obligations]
  A --> C[Compiler]
  C --> D[Generated and custom code]
  D --> E[Static analyzer]
  D --> F[Behavioral tests]
  E --> G[Conformance engine]
  F --> G
  B --> G
  G --> H{Required obligations satisfied?}
  H -->|Yes| I[Merge gate]
  H -->|No or unknown| J[Block]
```

| Layer | Mechanism | Evidence |
|---|---|---|
| Structural | regeneration, ownership, signatures, AST | protected structure and completeness |
| Semantic | symbol resolution, call graph, control/data flow, effect checks | observable calls, dependencies, ordering where provable |
| Behavioral | approved acceptance scenarios, property tests, integration tests | tested business outcomes |
| Runtime | trace-to-node mapping | observed execution paths |

Go analyzer candidates: go/ast, go/types, go/packages, x/tools/go/ssa, go/callgraph and go/analysis. TS candidate: TypeScript Compiler API. Start with direct resolved calls and import/effect checks. Unknown dynamic dispatch or unsupported analysis must be reported conservatively. Do not claim arbitrary program equivalence or infer business meaning from names. Required UNKNOWN blocks unless an approved alternative evidence rule satisfies it.

## Obligation model

Each obligation has stable ID, feature/node ID, expected predicate, verification method, severity, source mapping and evidence. Status PASS, FAIL, UNKNOWN or EXEMPT. Exemptions require independent approval, reason, scope and expiry; security-critical rules may be non-exemptible. Reports distinguish verified obligations from total program correctness. Output JSON and human-readable Markdown; optionally SARIF for source diagnostics.

## Acceptance example

```gherkin
Feature: Leave approval
  Scenario: Valid approval
    Given a pending request for 3 days and 10 available days
    When an authorized manager approves it
    Then the request is approved
    And the remaining balance is 7 days
    And one approval outbox record exists
  Scenario: Insufficient balance
    Given a pending request for 3 days and 2 available days
    When an authorized manager approves it
    Then the operation fails with InsufficientBalance
    And the request and balance remain unchanged
```

Also test unauthorized and cross-tenant access, duplicate delivery, concurrent approval, rollback, restart and unknown commit acknowledgement. Independently approved expected outcomes must not be editable by implementation agents. Generated test bindings are useful but do not substitute for independent assertions. Track feature, transition, branch, error and authorization coverage as distinct metrics.

## CI gates

Proposed CLI (names provisional):

```sh
goraph validate
goraph generate --check
goraph verify-implementation
goraph verify-conformance
goraph check-contracts
goraph test-features
goraph report --format markdown
just check
```

Pre-commit checks staged content for placeholder markers and fast structural checks. CI repeats all checks against committed content; hooks are bypassable. Require protected CI checks and review of graph/contract/policy changes. Preserve Lean Go quality gates (sqlc verify/vet, tests, lint, security, architecture, build; browser tests when applicable). Pin tools and use isolated databases. CI should fail on deliberately injected missing validation, forbidden imports, modified generated files, unimplemented handlers, incompatible contracts and failed acceptance tests. Do not weaken checks to make a PR pass.
