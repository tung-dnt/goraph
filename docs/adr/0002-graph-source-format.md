# ADR 0002: Typed YAML is the only authoring source, and Mermaid is generated

- Status: Accepted
- Decided by: project owner, 2026-12-01
- Date: 2026-12-01

## Context

Proposal 02 asks for a restricted Mermaid grammar plus typed YAML sidecars, with one authoritative source per fact. Proposal 01 calls Mermaid the human interface. In that split, a state graph's edges live in a `.mmd` file and each node's semantics live in YAML. A reviewer must read two files to understand one node, and the compiler must reject conflicts between them.

No maintained Go library parses Mermaid. See [`prior-art.md`](../design/prior-art.md). Accepting Mermaid as input means a hand-written parser for a subset that Mermaid itself can change.

## Decision

Authors write YAML only. The compiler decodes YAML with line and column positions and rejects unknown keys. The compiler writes one `.mmd` file per operation (a flowchart) and per workflow (a state diagram) from the IR, and will write one per feature once features have a graph. Those files are protected. `generate --check` compares them like Go output. GitHub renders them in pull requests, so reviewers still review diagrams.

A later milestone may accept restricted Mermaid as input. The condition is a round trip: parsing a generated `.mmd` file and generating it again must produce the same bytes.

## Consequences

- Each fact has exactly one source file. No cross-file conflict checks are needed.
- Reviewers see a diagram that always matches the code, because both come from the same IR.
- Authors cannot sketch in Mermaid and have it compile. A modeling agent writes YAML instead.

## Alternatives

- Mermaid for topology plus YAML for node semantics, as proposal 02 describes. Kept as the fallback if the owner wants authors to draw graphs. Cost: a Mermaid subset parser and conflict checks.
- Mermaid only. Rejected. Mermaid labels cannot carry types, bindings, or transaction scopes.
