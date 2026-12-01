# Goraph

Goraph is a feature-driven, graph-native application compiler for Go. You approve a feature graph. Goraph generates the application structure and control flow as ordinary Go code. People and agents write only leaf functions with fixed signatures. CI rejects code that disagrees with the graph.

Status: M0 is in progress. `init`, `validate`, `generate`, `generate --check`, `verify-implementation`, `verify-conformance`, and `report` work, and CI runs the rejection suite in [`testdata/reject`](testdata/reject) against [`examples/hrm`](examples/hrm). Workflows are next, on [leanflow](https://github.com/tung-dnt/leanflow).

Start a workspace: `go run github.com/tung-dnt/goraph/cmd/goraph@latest init example.com/acme/hrm hrm`.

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
| [Proposal v3: Go validation](docs/proposal/v3-go-validation.md) | Guardrails, architecture policy, compiler, and conformance as four Go-only products |
| [Validation plan](docs/validation/plan.md) | Phase 0 output: first vertical slice and milestones V1 to V8, with the [assessment](docs/validation/assessment.md), [Lean Go audit](docs/validation/lean-go-audit.md), [tool matrix](docs/validation/tool-matrix.md), and [schemas](schemas/) |

## Runtime

Generated applications use the [Lean Go](https://github.com/tung-dnt/lean-go) architecture and import [leanflow](https://github.com/tung-dnt/leanflow) for workflows and background work. Production runs the generated Go code. It does not run a graph interpreter or a language model.

## License

[MIT](LICENSE)
