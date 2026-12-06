# Markov-Oracle Submission & Evidence Package

This document provides everything needed by an independent submission agent or judge to verify, run, and record the **Relate by Neo4j Hackathon** entry (`https://relate.devpost.com/`).

---

## 1. Clean-Clone Setup & Portability Paths

### A. Quickest Zero-Build Inspection (Relate DB Stores)
Both single-file Relate databases are committed directly in this repository:
- `data/markov.rl` (900 KB): 522 nodes, 2,005 edges, 6 `(:TopicRouter)` core routing hubs, 5 empirical `(:Fact)` pitfall nodes, pruned `[:SEE_ALSO]` shortcuts (format version 5).
- `data/markov.raw.rl` (900 KB): Stage 0 unoptimized baseline graph (511 nodes, 1,986 edges, 0 hubs, 0 facts, format version 5).
- `data/provenance.rl` (140 KB): 30 persisted live agent sessions and 119 tool calls `(Session)-[:HAS_CALL]->(ToolCall)` (format version 5).

Inspect immediately with the standalone [`relate`](https://relatedb.ai/docs/get-started/install) CLI (pass `--read-only` to avoid file lock contention):
```sh
# 1. Query the 6 Hub-and-Spoke (:TopicRouter) core routing hubs and their spokes:
relate --read-only -d data/markov.rl \
  "MATCH (r:TopicRouter)-[:ROUTES_TO]->(s:Symbol) RETURN r.name AS hub, collect(s.qualified_name) AS operators ORDER BY hub"

# 2. Query symbol-scoped empirical (:Fact) pitfalls & idioms:
relate --read-only -d data/markov.rl \
  "MATCH (f:Fact)-[:APPLIES_TO]->(s:Symbol) RETURN s.qualified_name AS symbol, f.kind AS kind, f.text AS fact"

# 3. Query tool-call provenance audit graph:
relate --read-only -d data/provenance.rl \
  "MATCH (s:Session)-[:HAS_CALL]->(c:ToolCall) RETURN s.id AS session, count(c) AS calls ORDER BY calls DESC LIMIT 10"
```

### B. Standard Go Build Path
```sh
git clone https://github.com/stephen-mcelhose/markov-oracle.git
cd markov-oracle
cp .env.example .env # Add your GOOGLE_API_KEY or GOOGLE_CLOUD_PROJECT

# Point to pre-built Relate C-ABI library (librelate_ffi.dylib on macOS / librelate_ffi.so on Linux):
export RELATE_LIB_ABS="$(pwd)/../relate/target/release"
export DYLD_LIBRARY_PATH="${RELATE_LIB_ABS}" # macOS (use LD_LIBRARY_PATH on Linux)
export CGO_LDFLAGS="-L${RELATE_LIB_ABS}"

# 1. Verify 100% of the 15 Go test packages:
make check

# 2. Compile all 3 binaries (oracle-ingest, markov-oracle, markov-oracle-mcp):
make build
```

---

## 2. Exact Commands & Expected Output for Demo Video

### Command 1: Knowledge Graph Traversal & Entry Search (`traverse_math_graph`)
**CLI / Web Input**:
```sh
./bin/markov-oracle "Discover operators for nearly-disconnected stationary distribution and check their preconditions."
```
**Expected Behavior & Output**:
- Agent calls `traverse_math_graph(intent: "discover", query: "nearly-disconnected stationary")`
- Hits `(:TopicRouter: Stationary & GTH)` and returns `solve.Stationary` + `markov.NewKernel`
- Traverses `(:Fact: tol < eps)`: *"Pass tol strictly smaller than smallest nonzero off-diagonal coupling eps (use 1e-12 by default)"*
- Cites Grassmann–Taksar–Heyman (GTH) 1985 derivation and preconditions.

---

### Command 2: Contract & Invariant Verification (`check_invariants`)
**CLI / Web Input**:
```sh
./bin/markov-oracle "What preconditions and error contracts govern reduce.IsStronglyLumpable and reduce.Lump?"
```
**Expected Output**:
- Resolves `reduce.IsStronglyLumpable`: Precondition `P is square row-stochastic`, Invariant `Strong_Lumpability_Residual`, Throws `ErrInvalidPartition`.
- Resolves `(:Fact: negative_witness)`: *"When IsStronglyLumpable returns false, emit WitnessPayload with boolean: false via EmitWitness."*

---

### Command 3: Proof-Carrying Go Execution & Courtois Kill-Shot (`run_markov_go`)
**CLI / Web Input**:
```sh
./bin/markov-oracle "Compute the stationary distribution of the 6-state Courtois nearly-completely-decomposable chain [[0.6,0.3,0.1,0,0,0],[0.2,0.5,0.3,0,0,0],[0.1,0.4,0.5-1e-10,1e-10,0,0],[0,0,2e-10,0.4-2e-10,0.4,0.2],[0,0,0,0.3,0.5,0.2],[0,0,0,0.1,0.3,0.6]] using solve.Stationary and verify with run_markov_go."
```
**Expected Output**:
- Sandboxed Go runner compiles with `witness_helper.go` prelude.
- Emits JSON `WitnessPayload` between `MARKOV_WITNESS_BEGIN` and `MARKOV_WITNESS_END`.
- Invariant verifier evaluates `Left_Eigenvector_Fixed_Point` and `Multi_Step_Invariance` to residual $< 10^{-12}$.
- Final verified answer:
  ```json
  [0.178082, 0.260274, 0.191781, 0.095890, 0.150685, 0.123288]
  ```
  *(Contrasted with Plain Gemini hallucinating `[0.1910, 0.2455, 0.2048, 0.1024, 0.1463, 0.1097]` with ~1.4% error across every state).*

---

### Command 4: Trace-Guided Graph Topology Export (`export-graph`)
**Command**:
```sh
./bin/markov-oracle export-graph --markdown --provenance-db=data/provenance.rl
```
**Expected Output**:
Valid Mermaid flowchart rendering:
1. `subgraph CoreRouters["Hub-and-Spoke (:TopicRouter) Core Hubs"]` (6 hubs `ROUTES_TO` 14 canonical symbols).
2. `subgraph Provenance["Relate Tool-Call Provenance"]` (live `(Session)-[:HAS_CALL]->(ToolCall)` trajectories).
*(Note: `subgraph LearnedShortcuts` renders dynamically when `train-and-improve --apply-cypher` adds experimental `[:SEE_ALSO]` shortcuts; hub-spam shortcuts were pruned in Path 2.1).*

---

### Command 5: Launch ADK Web UI
```sh
make web
```
- Starts Google ADK-Go Web API (`http://localhost:8080/api`) and visual turn-by-turn chat interface at `http://localhost:8080/ui/`.

---

## 3. Verified Performance & Evaluation Claims (Authorized for Submission)

You have full authorization to state these exact, empirically verified figures:

1. **Unseen Benchmark Holdout (`evals/benchmark_100.json`, frozen 20 cases: 10S / 6M / 4H)**:
   - **90.0% (18/20)** verified pass rate.
   - **100.0% (4/4)** on Hard tier (Kemeny–Snell spatial quotienting, Schur complement Tower Law, ill-conditioned GTH).
   - **100.0% (20/20)** ground-truth numerical witness accuracy.
   - **100.0% (20/20)** zero `_Avoid_` anti-term violations.
   - **-38.5% MFPT reduction** (`8.19 → 5.04` reasoning steps).

2. **Out-of-Distribution Generalization (10 Novel Web-Sourced Problems: Wikipedia, PageRank, Ehrenfest, Courtois NCD)**:
   - **80.0% (8/10)** full pass.
   - **100.0% (10/10)** proof-carrying sandbox verification (`verified: true`).
   - **90.0% (9/10)** exact ground-truth numerical witness match.
   - **0% anti-term violations**.
   - **16.6s / 4 tools** exact GTH proof on Courtois $\varepsilon = 10^{-10}$ NCD system vs. Plain Gemini's 1.4% hallucination error in 28.5s.

3. **Phase Transition Finding**:
   - Initial curriculum-only graph mutations hit a **60–65% ceiling** because tooling/boilerplate friction dominated (`suggest_tool: 0.95`).
   - Adding Relate `(:Fact)` nodes + deterministic sandbox scaffolding collapsed boilerplate errors to **0** (`suggest_tool` fell `0.95 → 0.39`), making **`suggest_graph` (`0.78`) the #1 optimization lever**.
   - Through **Offline Trace-Guided Graph Refinement**, analyzing session logs in `data/provenance.rl` to prune bottleneck edges and reorganize Relate into **Hub-and-Spoke `(:TopicRouter)` hubs + `(:Fact)` pitfalls** drove holdout from **60% → 90.0%**.

---

## 4. Suggested 90-Second Video Script Breakdown

- **`0:00–0:15` — The Problem**: Show Plain Gemini hallucinating wrong probabilities on Courtois NCD ($\varepsilon=10^{-10}$) or Gambler's Ruin.
- **`0:15–0:40` — The Neuro-Symbolic Solution**: Run Markov-Oracle in `make web` or CLI. Show `traverse_math_graph` hitting `(:TopicRouter)` → `(:Fact)` → `run_markov_go` returning `verified: true` (`residual < 1e-12`) in ~16s.
- **`0:40–1:10` — RelateDB as Connected Memory**: Run the 3 `relate` CLI commands against `data/markov.rl` & `data/provenance.rl`. Show `export-graph` rendering `hub-and-spoke-topology.mmd`.
- **`1:10–1:30` — The Arbor Journey & Phase Transition**: Show the progression table: Path 1 (65% ceiling) → Path 2 (`suggest_graph` crossover) → Path 2.1 (90% holdout, 100% Hard, -38.5% MFPT).
