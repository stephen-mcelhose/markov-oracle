# Markov-Oracle

**A self-optimizing neuro-symbolic Markov chain assistant backed by embedded RelateDB single-file graphs — turning LLM numerical hallucinations into proof-carrying Go verification, and demonstrating empirically that once tooling friction stabilizes, the optimal lever for improving an AI agent converges to optimizing its knowledge graph.**

> **Built for the [Relate by Neo4j Hackathon](https://relate.devpost.com/) ("Context, connected").**
> - **90.0% (18/20)** verified pass rate on unseen holdout benchmark (**100% on Hard**, **100% ground-truth witness accuracy**, **0% anti-term leaks**, **-38.5% MFPT**).
> - **80.0% (8/10) full pass / 100% (10/10) sandbox verified** on 10 out-of-distribution web-sourced textbook Markov problems (Ehrenfest urn, Gambler's Ruin, PageRank, Courtois NCD $\varepsilon=10^{-10}$).

---

## Use case

Engineers, SREs, and researchers modeling stochastic systems (service recovery graphs, reliability chains, queuing models, nearly-completely-decomposable systems) face two silent failure modes with standard LLMs:

1. **Silent numerical hallucinations**: Plain LLMs fabricate plausible-looking 17-digit probabilities on ill-conditioned chains (e.g., nearly-disconnected Courtois systems with $\varepsilon = 10^{-10}$) or hand-roll unstable LU solvers instead of Grassmann–Taksar–Heyman (GTH).
2. **Contract & terminology drift**: LLMs invent nonexistent APIs, ignore preconditions (e.g., passing `tol >= eps` or comparing wrapped errors with `==`), and slip into forbidden anti-terms (`SteadyState`, `TransitionTable`, `MergeStates`).

**Which relationships matter:**
- `(TopicRouter)-[:ROUTES_TO]->(Symbol)` — Hub-and-spoke entry routing so a single query lands on canonical operators instead of wandering flat docs.
- `(Fact)-[:APPLIES_TO]->(Symbol)` — Symbol-scoped operational pitfalls, idioms, and witness contracts learned from prior failures.
- `(Symbol)-[:REQUIRES]->(Precondition)`, `[:THROWS]->(Error)`, `[:PROVES]->(Invariant)`, `[:GOVERNS]` (RFC 2119 rules & SHACL), and pruned `[:SEE_ALSO]` shortcuts.
- `(Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Symbol)` — Cross-session execution provenance analyzed as an absorbing Markov chain via `solve.MFPTToTarget` / `solve.MFPTDelta`.

---

## How it uses Relate

- **Mode:** `single file` (`.rl` embedded Relate bundles)
- **Why this mode:**
  - **Zero-server, in-process execution** via `github.com/relatedb/relate/clients/go` with sub-10ms Cypher + `FULLTEXT INDEX` traversals.
  - **Clean safety split**: The live agent opens `data/markov.rl` via `OpenReadOnly` (blocking mutating Cypher at the engine layer), while the offline `train-and-improve` optimizer applies guarded, parameterized `[:SEE_ALSO]`, `(:Fact)`, and `(:TopicRouter)` mutations and persists execution traces to `data/provenance.rl`.
  - **Portable & inspectable**: Both single-file `.rl` stores are committed directly in this repository so anyone can inspect the knowledge graph and provenance traces immediately with the `relate` CLI.
- **What the graph models:**
  - `data/markov.rl` (**511+ nodes, 1,986+ edges**): Go API `Symbol`s, `Package`s, `Precondition`s, `Error`s, `Invariant`s, `WikiPage`s, `Term`s (canonical + `_Avoid_` anti-terms), `SituationalMaxim`s, `Rule`s (RFC 2119 + SHACL), plus **6 `(:TopicRouter)` core hubs** and **5 empirical `(:Fact)` pitfall nodes**.
  - `data/provenance.rl` (**30 persisted agent sessions**): `(Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Symbol)` audit graph backing Markov MFPT self-optimization.

```mermaid
flowchart LR
    Prompt["User Prompt"] -->|"FULLTEXT + Hub Entry"| Hub{{"(:TopicRouter)<br/>6 Core Hubs"}}
    Hub -->|ROUTES_TO| Sym["(:Symbol)<br/>markov Operators"]
    Fact["(:Fact)<br/>Pitfalls & Idioms"] -->|APPLIES_TO| Sym
    Sym -->|PROVES| Inv["(:Invariant)<br/>Numerical Checkers"]
    Sym --> Sandbox["AST-Guarded Go Sandbox<br/>+ WitnessPayload Verifier"]
    Sandbox -->|Provenance| Prov[("data/provenance.rl<br/>(Session)-[:HAS_CALL]->(ToolCall)")]
    Prov -->|"Markov MFPTDelta"| Opt["Self-Optimizer<br/>(add_fact / router / prune)"]
    Opt -.->|"Guarded Cypher"| Hub
```

---

## Where the data lives

Persistent single-file Relate databases are committed directly in this repo:
- **Evolved Hub-and-Spoke Graph (90% Holdout)**: `data/markov.rl` (6 `(:TopicRouter)` core hubs + 5 empirical `(:Fact)` nodes + pruned `[:SEE_ALSO]` shortcuts)
- **Initial Raw Unoptimized Graph (Stage 0 Baseline)**: `data/markov.raw.rl` (pure base knowledge graph without routers or learned shortcuts)
- **Agent Execution Provenance Graph**: `data/provenance.rl` (30 persisted live tool-call sessions)
- **Exported Mermaid Topology**: `docs/learned-topology.mmd`

### Inspect and Compare Both Graphs in 5 Seconds (Zero Go Build Required)

With the [`relate`](https://relatedb.ai/docs/get-started/install) CLI installed:

```sh
# 1. Compare Core Routing Hubs: Evolved Graph (6 Hubs) vs. Raw Graph (0 Hubs)
relate -d data/markov.rl \
  "MATCH (r:TopicRouter)-[:ROUTES_TO]->(s:Symbol) RETURN r.name AS hub, count(s) AS operators ORDER BY hub"

relate -d data/markov.raw.rl \
  "MATCH (r:TopicRouter) RETURN count(r) AS raw_router_count"

# 2. Compare Empirical (:Fact) Nodes: Evolved Graph (5 Facts) vs. Raw Graph (0 Facts)
relate -d data/markov.rl \
  "MATCH (f:Fact)-[:APPLIES_TO]->(s:Symbol) RETURN s.qualified_name AS symbol, f.kind AS kind, f.text AS fact"

# 3. Inspect live agent tool-call provenance trajectories in data/provenance.rl:
relate -d data/provenance.rl \
  "MATCH (s:Session)-[:HAS_CALL]->(c:ToolCall) RETURN s.id AS session, count(c) AS calls ORDER BY calls DESC LIMIT 10"

# 4. Rebuild a fresh raw unoptimized graph at any time:
./bin/oracle-ingest -raw -out data/my_raw_graph.rl
```

---

## Empirical Results & The Phase Transition

Rather than assuming graph mutations always win, we ran **3 isolated Arbor-style experimentation worktrees** (`experiments/README.md`) against the same frozen 20-case unseen holdout split (`evals/benchmark_100.json`: 10 Simple, 6 Medium, 4 Hard) and discovered a clear **phase transition**:

1. **Early Phase — Path 1 (`exp/path-1-curriculum-loop`, 74 runs)**: Tooling/boilerplate friction dominated (`suggest_tool: 0.95` > `suggest_graph: 0.61`). Curriculum-only `[:SEE_ALSO]` edges cut MFPT `-24.3%` but plateaued at **60–65%** due to `markov.NewKernel` hub-star spam.
2. **Crossover — Path 2 (`exp/path-2-workflow-evolution`)**: Adding Relate `(:Fact)` nodes + deterministic sandbox `witness_helper.go` cut boilerplate/import errors by **-100%**, collapsing `suggest_tool` (`0.95 → 0.39`) and making **`suggest_graph` (`0.78`) the #1 dominant strategy**.
3. **Graph-Driven Convergence — Path 2.1 (`exp/path-2-1-hub-and-spoke`)**: Reorganizing Relate into **6 `(:TopicRouter)` Core Hubs + hub-spam `prune` + deterministic verifiers** jumped unseen holdout to **90.0% (18/20)** and **100% Hard (4/4)**.

| Experiment Path | Frozen Holdout (20) | Simple (10) | Medium (6) | Hard (4) | Witness Accuracy | Baseline MFPT |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| Path 1 Stage 0 (Baseline) | 13/20 (65.0%) | 7/10 | 3/6 | 3/4 | 20/20 (100%) | 8.19 steps |
| Path 1 Stage 4 (Curriculum Only) | 12/20 (60.0%) | 6/10 | 4/6 | 2/4 | 15/20 (75%) | 6.20 steps |
| Path 2 (Workflow + `(:Fact)`) | 12/20 (60.0%) | 7/10 | 3/6 | 2/4 | 17/20 (85%) | 6.34 steps |
| **Path 2.1 (Hub-and-Spoke)** | **18/20 (90.0%)** | **9/10 (90%)** | **5/6 (83.3%)** | **4/4 (100%)** | **20/20 (100%)** | **5.04 (-38.5%)** |

### Out-of-Distribution Kill-Shot: 10 Novel Web-Sourced Markov Problems
On 10 classic literature problems (`experiments/hub-and-spoke-converge/novel_web_cases.json`: Oz Weather, Ehrenfest Urn, Gambler's Ruin, PageRank $\alpha=0.85$, $C_4$ Lumpability, Service MFPT, Courtois NCD $\varepsilon=10^{-10}$, Reliability Schur Trace):
- **Markov-Oracle**: **8/10 (80%) full pass**, **10/10 (100%) sandbox verified**, **9/10 (90%) exact witness**, **10/10 (100%) anti-term clean**, MFPT **4.67 steps**.
- **Courtois 6-State NCD ($\varepsilon = 10^{-10}$) Side-by-Side**:
  - **Exact Ground Truth (GTH)**: `[0.1781, 0.2603, 0.1918, 0.0959, 0.1507, 0.1233]`
  - **Plain Gemini (28.5s)**: Confidently fabricated `[0.1910, 0.2455, 0.2048, 0.1024, 0.1463, 0.1097]` (**~1.4% error on every state**)
  - **Markov-Oracle (16.6s, 4 tools)**: Exact `[0.1781, 0.2603, 0.1918, 0.0959, 0.1507, 0.1233]`, verified to residual `< 1e-12`.

---

## Setup and run

### Prerequisites
- Go 1.24+
- Pre-built Relate FFI library (`librelate_ffi.dylib` on macOS / `librelate_ffi.so` on Linux; see [Relate build docs](https://github.com/relatedb/relate))
- Standard public Go modules (all dependencies resolve automatically from GitHub via `go build` / `go test`)
- Gemini credentials in `.env` (copy `.env.example`): `GOOGLE_API_KEY` **or** `GOOGLE_CLOUD_PROJECT` + `GOOGLE_CLOUD_LOCATION`

### Build, Test & Run (Zero Local Replaces Required)
```sh
# 1. Clone clean repository:
git clone https://github.com/stephen-mcelhose/markov-oracle.git
cd markov-oracle

# 2. Point to your Relate C-ABI library:
export RELATE_LIB_ABS="$(pwd)/../relate/target/release" # or path to librelate_ffi
export DYLD_LIBRARY_PATH="${RELATE_LIB_ABS}"
export CGO_LDFLAGS="-L${RELATE_LIB_ABS}"

# 3. Verify formatting, vet, and all 15 Go test packages:
make check

# 4. Build oracle-ingest, markov-oracle (ADK CLI/Web), and markov-oracle-mcp (stdio MCP):
make build

# 5. Launch the interactive ADK Web UI (http://localhost:8080):
make web
```

# 4. Run a single ad-hoc prompt via CLI:
DYLD_LIBRARY_PATH="$(pwd)/../relate/target/debug" ./bin/markov-oracle \
  "Compute the stationary distribution of [[0.7,0.3],[0.4,0.6]] using solve.Stationary and verify with run_markov_go."

# 5. Export the Relate Hub-and-Spoke + Provenance topology as Mermaid:
DYLD_LIBRARY_PATH="$(pwd)/../relate/target/debug" ./bin/markov-oracle \
  export-graph --provenance-db=data/provenance.rl

# 6. Run MCP stdio server:
make mcp
```

### Key Documentation
- [`experiments/README.md`](experiments/README.md) — Full Arbor experiment index, standardized `TEMPLATE.md`, findings, and structured run logs
- [`docs/learned-topology.mmd`](docs/learned-topology.mmd) — Exported Relate Hub-and-Spoke + Provenance Mermaid graph
- [`docs/test-plan.md`](docs/test-plan.md) — Verification layers & eval suites
- [`docs/research/hackathon-rubric.md`](docs/research/hackathon-rubric.md) — Relate Hackathon rubric & alignment checklist
