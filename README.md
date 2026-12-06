# Markov-Oracle

**A neuro-symbolic Markov chain assistant using Trace-Guided Topological Optimization backed by embedded RelateDB single-file graphs — turning LLM numerical hallucinations into proof-carrying Go verification, and demonstrating empirically that once tooling friction stabilizes, the optimal lever for improving an AI agent converges to optimizing its knowledge graph.**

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
- `(Session)-[:HAS_CALL]->(ToolCall)` — Cross-session execution provenance in `data/provenance.rl` analyzed as an absorbing Markov chain via `solve.MFPTToTarget` / `solve.MFPTDelta`.

---

## How it uses Relate

- **Mode:** `single file` (`.rl` embedded Relate bundles)
- **Why this mode:**
  - **Zero-server, in-process execution** via `github.com/relatedb/relate/clients/go` with sub-10ms Cypher + `FULLTEXT INDEX` traversals.
  - **Clean safety split**: The live agent opens `data/markov.rl` via `OpenReadOnly` (blocking mutating Cypher at the engine layer). Through Offline Trace-Guided Graph Refinement, we analyze session logs in `data/provenance.rl` to prune bottleneck edges and apply guarded, parameterized `[:SEE_ALSO]`, `(:Fact)`, and `(:TopicRouter)` mutations via `train-and-improve`.
  - **Portable & inspectable**: Both single-file `.rl` stores are committed directly in this repository so anyone can inspect the knowledge graph and provenance traces immediately with the `relate` CLI.
- **What the graph models:**
  - `data/markov.rl` (**511+ nodes, 1,986+ edges**): Go API `Symbol`s, `Package`s, `Precondition`s, `Error`s, `Invariant`s, `WikiPage`s, `Term`s (canonical + `_Avoid_` anti-terms), `SituationalMaxim`s, `Rule`s (RFC 2119 + SHACL), plus **6 `(:TopicRouter)` core hubs** and **5 empirical `(:Fact)` pitfall nodes**.
  - `data/provenance.rl` (**30 persisted agent sessions**): `(Session)-[:HAS_CALL]->(ToolCall)` audit graph backing Offline Trace-Guided Graph Refinement via Markov MFPT.

```mermaid
flowchart LR
    Prompt["User Prompt"] -->|"FULLTEXT + Hub Entry"| Hub{{"(:TopicRouter)<br/>6 Core Hubs"}}
    Hub -->|ROUTES_TO| Sym["(:Symbol)<br/>markov Operators"]
    Fact["(:Fact)<br/>Pitfalls & Idioms"] -->|APPLIES_TO| Sym
    Sym -->|PROVES| Inv["(:Invariant)<br/>Numerical Checkers"]
    Sym --> Sandbox["AST-Guarded Go Sandbox<br/>+ WitnessPayload Verifier"]
    Sandbox -->|Provenance| Prov[("data/provenance.rl<br/>(Session)-[:HAS_CALL]->(ToolCall)")]
    Prov -->|"Markov MFPTDelta"| Opt["Offline Trace-Guided Graph Refinement<br/>(add_fact / router / prune)"]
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

With the [`relate`](https://relatedb.ai/docs/get-started/install) CLI installed (`curl -sSfL https://relatedb.ai/install.sh | bash`):

```sh
# 1. Compare Core Routing Hubs: Evolved Graph (6 Hubs) vs. Raw Graph (0 Hubs)
relate --read-only -d data/markov.rl \
  "MATCH (r:TopicRouter)-[:ROUTES_TO]->(s:Symbol) RETURN r.name AS hub, count(s) AS operators ORDER BY hub"

relate --read-only -d data/markov.raw.rl \
  "MATCH (r:TopicRouter) RETURN count(r) AS raw_router_count"

# 2. Compare Empirical (:Fact) Nodes: Evolved Graph (5 Facts) vs. Raw Graph (0 Facts)
relate --read-only -d data/markov.rl \
  "MATCH (f:Fact)-[:APPLIES_TO]->(s:Symbol) RETURN s.qualified_name AS symbol, f.kind AS kind, f.text AS fact"

# 3. Inspect live agent tool-call provenance trajectories in data/provenance.rl:
relate --read-only -d data/provenance.rl \
  "MATCH (s:Session)-[:HAS_CALL]->(c:ToolCall) RETURN s.id AS session, count(c) AS calls ORDER BY calls DESC LIMIT 10"
```

> **Tip:** Always pass `--read-only` when inspecting `.rl` bundles, and close any interactive `relate -d ...` shells before running Go binaries or tests (Relate `.rl` files take an exclusive lock when opened writable). See [`docs/runbooks/provenance.md`](docs/runbooks/provenance.md) for a full step-by-step provenance inspection guide.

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
- **Go 1.24+** (all Go dependencies resolve automatically from GitHub — zero local `replace` directives)
- **Relate C-ABI library** (`librelate_ffi.dylib` on macOS / `librelate_ffi.so` on Linux) — either pre-built from [relatedb/relate](https://github.com/relatedb/relate) or built automatically via Docker below
- **Gemini credentials** in `.env`: copy `.env.example` and set either `GOOGLE_API_KEY` (Google AI Studio) **or** `GOOGLE_CLOUD_PROJECT` + `GOOGLE_CLOUD_LOCATION` (Vertex AI)

### Option A: Local Go Build & Run
```sh
# 1. Clone repository and configure Gemini credentials:
git clone https://github.com/stephen-mcelhose/markov-oracle.git
cd markov-oracle
cp .env.example .env
# Edit .env to add your GOOGLE_API_KEY (or Vertex AI project/location)

# 2. Point to your Relate C-ABI library (librelate_ffi.dylib / librelate_ffi.so):
#    (If you don't have it yet: git clone https://github.com/relatedb/relate.git ../relate && (cd ../relate && cargo build --release -p relate-ffi))
export RELATE_LIB_ABS="$(pwd)/../relate/target/release"
export CGO_LDFLAGS="-L${RELATE_LIB_ABS}"
export DYLD_LIBRARY_PATH="${RELATE_LIB_ABS}" # macOS (use LD_LIBRARY_PATH on Linux)

# 3. Verify formatting, go vet, and all 15 Go test packages:
make check

# 4. Build oracle-ingest, markov-oracle (ADK CLI/Web), and markov-oracle-mcp (stdio MCP):
make build
```

### Run Interactive Web UI, CLI, Graph Export & MCP
```sh
# 1. Launch the interactive ADK Web UI (open http://localhost:8080/ui/ in your browser):
make web

# 2. Run a single ad-hoc prompt via CLI (proof-carrying Courtois NCD or 2-state chain):
./bin/markov-oracle \
  "Compute the stationary distribution of [[0.7,0.3],[0.4,0.6]] using solve.Stationary and verify with run_markov_go."

# 3. Export the Relate Hub-and-Spoke + Provenance topology as a readable Mermaid diagram:
./bin/markov-oracle export-graph --markdown --provenance-db=data/provenance.rl > topology.md

# 4. Run the MCP stdio server (for Claude Desktop / Cursor / MCP clients):
make mcp

# 5. Rebuild a fresh raw unoptimized knowledge graph (Stage 0 baseline) at any time:
./bin/oracle-ingest -raw -out data/my_raw_graph.rl
```

### Option B: Docker (Zero Local Rust/CGO Setup)
```sh
cp .env.example .env # Add GOOGLE_API_KEY or Vertex AI credentials
docker build -t markov-oracle .
docker run --rm -p 8080:8080 --env-file .env markov-oracle \
  web -port 8080 api -webui_address localhost:8080 webui -api_server_address http://localhost:8080/api
# Open http://localhost:8080/ui/
```

### Key Documentation & Runbooks
- [`docs/runbooks/verification-audit.md`](docs/runbooks/verification-audit.md) — 2-minute end-to-end judge verification & technical audit runbook
- [`docs/runbooks/knowledge-graph.md`](docs/runbooks/knowledge-graph.md) — Step-by-step runbook for inspecting `data/markov.rl` vs. `data/markov.raw.rl` (`TopicRouter` hubs, `Fact` pitfalls, `AVOIDS` anti-terms, BM25 full-text search)
- [`docs/runbooks/provenance.md`](docs/runbooks/provenance.md) — Step-by-step runbook for inspecting `data/provenance.rl` sessions, tool latencies, and self-correction loops
- [`docs/runbooks/eval-and-optimize.md`](docs/runbooks/eval-and-optimize.md) — Step-by-step runbook for running `train-and-improve`, Courtois NCD comparison, holdout benchmarks, and `--apply-cypher`
- [`experiments/README.md`](experiments/README.md) — Full Arbor experiment index, standardized `TEMPLATE.md`, findings, and structured run logs
- [`docs/learned-topology.mmd`](docs/learned-topology.mmd) — Exported Relate Hub-and-Spoke + Provenance Mermaid graph
- [`docs/test-plan.md`](docs/test-plan.md) — Verification layers & eval suites
- [`docs/research/hackathon-rubric.md`](docs/research/hackathon-rubric.md) — Relate Hackathon rubric & alignment checklist
- [`docs/research/submission-evidence-package.md`](docs/research/submission-evidence-package.md) — Exact demo commands, verified metrics, and 90-second video script
