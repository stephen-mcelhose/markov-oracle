# Research index

This directory holds the pre-implementation research for `markov-oracle`. Every claim is verified against the three local source repositories on disk before PR-01 starts.

## Methodology

We combine top-down design with bottom-up verification so neither product intent nor library constraints get overlooked.

```mermaid
flowchart TB
    TopDown["Top-Down: README goals,<br/>3-tool neuro-symbolic loop,<br/>full KB and rules encoding"]
    BottomUp1["Bottom-Up: ../markov<br/>surface.jsonld, wiki, rules, Go APIs"]
    BottomUp2["Bottom-Up: ../relate<br/>cgo Go client, Cypher, storage locks"]
    BottomUp3["Bottom-Up: ../adk-go<br/>llmagent, functiontool, MCP SDK v1.4.0"]
    Reconcile["Architecture synthesis<br/>impedances, invariants, PR contracts"]

    TopDown --> Reconcile
    BottomUp1 --> Reconcile
    BottomUp2 --> Reconcile
    BottomUp3 --> Reconcile
```

1. **Top-down**: Define the user workflow, the three tool contracts (`traverse_math_graph`, `check_invariants`, `run_markov_go`), and the unified knowledge and rules graph schema.
2. **Bottom-up**: Inspect exact Go signatures, file formats, cgo build flags, Cypher dialect limits, and test patterns inside `../markov`, `../relate`, and `../adk-go`.
3. **Reconcile**: Document every mismatch between the top-down wish list and the bottom-up runtime reality in [architecture-synthesis.md](architecture-synthesis.md), then lock the PR contracts against those facts.

## Documents

- [markov.md](markov.md) Reference for `github.com/stephen-mcelhose/markov` (`../markov`). Covers exported packages, tolerance rules, `surface.jsonld`, wiki pages, `CONTEXT.md` terms and `_Avoid_` anti-terms, numbered invariants, personas, runbooks, `AGENTS.md`, and SHACL files.
- [relate.md](relate.md) Reference for Relate (`../relate`). Covers `github.com/relatedb/relate/clients/go`, concurrency contracts, `OpenReadOnly` locking, parameter binding, cgo linking on macOS arm64, Cypher DDL and full-text indexes, and storage formats.
- [google-adk.md](google-adk.md) Reference for `google.golang.org/adk` (`../adk-go`) and `github.com/modelcontextprotocol/go-sdk` v1.4.0. Covers `llmagent`, `functiontool`, `model.LLM`, `gemini.NewModel`, `runner`, `session`, `full.NewLauncher`, testing with fake models, and stdio MCP server APIs.
- [architecture-synthesis.md](architecture-synthesis.md) Explanation reconciling top-down `markov-oracle` requirements with bottom-up facts from all three dependencies, plus the concrete design constraints locked before PR-01.
- [hackathon-rubric.md](hackathon-rubric.md) Relate by Neo4j Hackathon judging rubric (100 pts), mandatory Devpost submission checklist, required README template, and `markov-oracle` gap analysis.

## Local dependency snapshot

- Go toolchain: `go1.27.3 darwin/arm64`.
- `../markov`: module `github.com/stephen-mcelhose/markov`, `go 1.27.3`, zero cgo, depends on `gonum.org/v1/gonum v0.17.0` and `pgregory.net/rapid v1.3.0`.
- `../relate/clients/go`: module `github.com/relatedb/relate/clients/go`, `go 1.22`, cgo ABI v2, `../relate/target/debug/librelate_ffi.dylib` and `librelate_ffi.a` already built.
- `../adk-go`: module `google.golang.org/adk`, `go 1.24.4`, zero cgo, depends on `google.golang.org/genai v1.40.0`, `github.com/google/jsonschema-go v0.4.2`, and `github.com/modelcontextprotocol/go-sdk v1.4.0`.

## Formal & Mathematical Foundations Backbone

Lightweight reference index for the formal concepts underlying `markov-oracle` & Track B (#48) proof/experiment rigor:

| Backbone Doc | Core Domains | Primary Hook |
|---|---|---|
| [`lean-and-proof.md`](./lean-and-proof.md) | Lean 4, Type Theory, Proof Terms, Provenance | Grounding `Proof` vs. `Evidence`, `[:USES_IN_PROOF]` provenance chains, formal vs. empirical gates |
| [`category-theory.md`](./category-theory.md) | Functors, Natural Transformations, Monads, Optics/Lenses | `Stream -> Strategy -> Proposal` composition, bidirectional backpropagation (lenses), quotient/contraction maps |
| [`graph-theory-and-markov.md`](./graph-theory-and-markov.md) | DAGs, Sinks, Absorbing Markov Chains, MFPT, Schur Reduction | Backbone sinks, trajectory graphs, Schur trace-chain decomposition, sink saturation & contraction |
| [`probability-and-causality.md`](./probability-and-causality.md) | Bayesian Priors, Falsification, Causal DAGs, Stopping Rules | `p = 0.5` upward-escape prior, confounder hygiene, sensitivity vs. specificity (collateral evals) |
| [`../roadmap.md`](../roadmap.md) | Epistemology, Confounders, Sinks, Stopping Rules | Open gaps & dogfooding roadmap for formalizing `Proof` / `uses_in_proof` |
