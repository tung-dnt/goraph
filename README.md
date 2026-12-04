# Goraph

Goraph is a feature-driven, graph-native application compiler for Go. You approve a feature graph. Goraph generates the application structure and control flow as ordinary Go code. People and agents write only leaf functions with fixed signatures. CI rejects code that disagrees with the graph.

Status: M0 is in progress. `init`, `validate`, `generate`, `generate --check`, `verify-implementation`, `verify-conformance`, and `report` work, and CI runs the rejection suite in [`testdata/reject`](testdata/reject) against [`examples/hrm`](examples/hrm). Workflows are next, on [leanflow](https://github.com/tung-dnt/leanflow).

Start a workspace: `go run github.com/tung-dnt/goraph/cmd/goraph@latest init example.com/acme/hrm hrm`. It clones [`goraph-template`](https://github.com/tung-dnt/goraph-template), renames its module, and pins goraph as a Go tool.

## Checks

Goraph itself does two things: architecture validation (`goraph arch check`, and the policy `generate` writes) and graph validation, generation, and verification (`validate`, `generate --check`, `verify-implementation`, `verify-conformance`, `report`). The rest runs on Go tooling, configured in the template: golangci-lint, `go test -race`, and govulncheck. Goraph's per-package rules (ARC-021, CON-008) are a golangci-lint module plugin in [`lint/`](lint), its own Go module, tagged `lint/vX.Y.Z`. See [ADR 0016](docs/adr/0016-goraph-template-and-go-tooling-checks.md).

## Documents

| Document | Read it for |
|---|---|
| [Proposal v2.1](docs/proposal/README.md) | The product vision and specifications 01 to 08 |
| [Technical design](docs/design/technical-design.md) | The IR, the pipeline, the generated layout, and the CLI |
| [Milestones](docs/design/milestones.md) | Scope and exit checks for M0 to M5 |
| [Risks](docs/design/risks.md) | The risk register |
| [Phase 0 audit](docs/design/phase0-audit.md) | What Lean Go and Nestflow provide today |
| [Prior art](docs/design/prior-art.md) | BESSER, Umple, JHipster, and library choices |
| [ADRs](docs/adr/) | Each decision, with the alternatives rejected |
| [Proposal v3: Go validation](docs/proposal/v3-go-validation.md) | Go-only validation: architecture policy, compiler, and conformance; Go tooling runs the guardrails |
| [Validation plan](docs/validation/plan.md) | Phase 0 output: first vertical slice and milestones V1 to V8, with the [assessment](docs/validation/assessment.md), [Lean Go audit](docs/validation/lean-go-audit.md), [tool matrix](docs/validation/tool-matrix.md), and [schemas](schemas/) |

## Runtime

Generated applications follow the layout of [`goraph-template`](https://github.com/tung-dnt/goraph-template) and import [leanflow](https://github.com/tung-dnt/leanflow) for workflows and background work. Production runs the generated Go code. It does not run a graph interpreter or a language model.

## License

[MIT](LICENSE)
