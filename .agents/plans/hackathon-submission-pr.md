# Plan: Hackathon PR & Devpost Submission Packaging

**Target**: Merge `exp/path-2-1-hub-and-spoke` → `main` via clean PR + meet 100% of [Relate by Neo4j Hackathon](https://relate.devpost.com/) requirements (deadline Dec 11, 2026 @ 6pm PST).  
**Rubric Reference**: `docs/research/hackathon-rubric.md` (30 pts Relate & connected context, 25 pts Functionality, 20 pts Usefulness, 15 pts Docs & reproducibility, 10 pts Creativity).

---

## 1. Core Story & Narrative Arc (Focused for Neo4j Judges)

> **One-Line Pitch**: *Markov-Oracle is a neuro-symbolic Markov chain assistant using Trace-Guided Topological Optimization backed by embedded RelateDB single-file graphs — demonstrating empirically that once tooling friction stabilizes, the optimal strategy for improving an AI agent converges to optimizing its knowledge graph (65% → 90% unseen holdout, 100% Hard, -38.5% MFPT).*

### The Core Empirical Finding (Anchor Thesis for Judges)
- **Phase Transition in Agent Optimization**: We didn't assume graph optimization always wins — we measured it with Markov MFPT across 94+ live trajectories:
  1. **Early phase (Path 1)**: Tooling/boilerplate friction dominated (`suggest_tool: 0.95` > `suggest_graph: 0.61`); mutating `[:SEE_ALSO]` alone hit a 60–65% ceiling.
  2. **Crossover (Path 2)**: Fixing deterministic scaffolding collapsed `suggest_tool` (`0.95 → 0.39`), making **`suggest_graph` (`0.78`) the #1 dominant optimization lever**.
  3. **Graph-Driven Convergence (Path 2.1)**: Reorganizing Relate into **Hub-and-Spoke `(:TopicRouter)` hubs + symbol-scoped `(:Fact)` pitfalls + hub-spam `prune`** jumped unseen holdout from **60% → 90.0% (18/20)**, Hard tier to **100% (4/4)**, and cut MFPT **-38.5%** (`8.19 → 5.04`).

### Three Pillars to Highlight (In Priority Order)
1. **RelateDB as Connected Agent Memory (30 pts)**:
   - **Single-file `.rl` stores committed in repo**: `data/markov.rl` (511+ math/rule nodes, 6 `(:TopicRouter)` core hubs, 5 empirical `(:Fact)` pitfall nodes, pruned `[:SEE_ALSO]` shortcuts) + `data/provenance.rl` (`(Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Symbol)`).
   - **Why single-file embedded Relate**: Zero-server deployment, sub-10ms in-process multi-hop Cypher + `FULLTEXT INDEX` queries, read-only runtime safety (`OpenReadOnly`) + guarded offline mutations, inspectable directly via `relate` CLI.
2. **Proof-Carrying Usefulness (25 + 20 pts)**:
   - Side-by-side numerical kill-shot on ill-conditioned GTH / Courtois chains ($\varepsilon=10^{-10}$): Plain Gemini hallucinates or times out; Markov-Oracle traverses Relate → verifies invariants → executes Go sandbox → proves residual $< 10^{-12}$ in ~12s with **0% anti-term leaks**.
3. **Disciplined Arbor Experimentation Story (10 pts Creativity + 15 pts Docs)**:
   - Show the **real empirical journey** (don't hide failures — judges love honest science!):
     - **Path 1 (Curriculum Loop, 74 runs)**: Cut MFPT `-24.3%`, but exposed a **60–65% ceiling** and hub-star pollution (`NewKernel`) while our Markov analyzer flagged `suggest_tool (0.95)` > `suggest_graph`.
     - **Path 2 (Workflow Evolution)**: Added Relate `(:Fact)` nodes + sandbox `witness_helper.go` → **-100% boilerplate/witness errors**, flipping `suggest_graph` to #1 (`0.78`).
     - **Path 2.1 (Hub-and-Spoke Converge)**: Added `(:TopicRouter)` core hubs + hub-spam `prune` + deterministic verifiers → **90.0% unseen holdout (18/20), 100% Hard (4/4), 100% witness accuracy, -38.5% MFPT**.

---

## 2. Concrete Packaging Checklist

### A. Repository & Code Hygiene (PR to `main`)
- [ ] Merge `exp/path-2-1-hub-and-spoke` (plus Stage 4 novel web findings) into a clean PR branch (`feat/hackathon-hub-and-spoke-submission`) with `make check` 100% green.
- [ ] Un-ignore and commit **two compact, inspectable Relate bundles**:
  - `data/markov.rl` (~900 KB, with 6 `(:TopicRouter)` hubs + 5 `(:Fact)` nodes + pruned `[:SEE_ALSO]` edges).
  - `data/provenance.rl` (persisted 20-session holdout provenance graph).
- [ ] Copy final `hub-and-spoke-topology.mmd` to `docs/learned-topology.mmd` and embed it directly in `README.md`.
- [ ] Add `experiments/README.md` index linking `TEMPLATE.md` + Path 1, Path 2, Path 2.1 findings & log dumps.

### B. Devpost Mandatory `README.md` Rewrite
Restructure `README.md` to lead with the **exact required Devpost headings**:
- `# Markov-Oracle` + one-line pitch + holdout progression badge/table (`65% → 90%`, `4/4 Hard`, `0% anti-terms`).
- `## Use case` (who benefits: engineers & researchers modeling stochastic systems without silent LU/terminology bugs; what connects to what).
- `## How it uses Relate` (`Mode: single file`, `Why this mode`, `What the graph models`: Symbols, Preconditions, Invariants, Rules, TopicRouters, Facts, Provenance).
- `## Where the data lives` (`data/markov.rl` + `data/provenance.rl`) + **3 copy-paste `relate` CLI queries** so judges can inspect the graph in 5 seconds with zero Go build!
- `## Iterative Experimentation & Lessons Learned` (concise Path 1 → Path 2 → Path 2.1 table + Mermaid topology).
- `## Setup and run` (clear prerequisites, `go.mod` note, `make web`, `make mcp`, `markov-oracle export-graph`).

### C. GitHub & Devpost Final Submission
- [ ] Open PR (`gh pr create`) and merge cleanly into `main`.
- [ ] Add required GitHub topic tag **`relate`** (and recommended **`relate-neo4j-hackathon`**) on the public repo.
- [ ] Record **90–120 second demo video**:
  - `0:00–0:20`: Problem & pitch (Plain LLM hallucinating on Courtois/GTH $\varepsilon=10^{-10}$ chain).
  - `0:20–0:55`: Live `make web` (or CLI) showing `traverse_math_graph` hitting `(:TopicRouter)` → `(:Fact)` → `run_markov_go` returning `verified: true` (`residual < 1e-12`).
  - `0:55–1:25`: Direct `relate` CLI queries against committed `data/markov.rl` & `data/provenance.rl` + `hub-and-spoke-topology.mmd`.
  - `1:25–1:45`: Arbor experimentation progression (`65% → 90%` unseen holdout, `100%` Hard, `-38.5%` MFPT).
