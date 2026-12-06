# Experiment 2.1 (Converge): Entry Search + Hub-and-Spoke Routing + Deterministic Verifiers

**Branch / Worktree**: `exp/path-2.1-hub-and-spoke` (branching off `exp/path-2-workflow-evolution`)  
**Status**: Ready to Execute (Converged Merge Candidate)  
**Baseline to Beat**:
- Path 1 (`exp/path-1-curriculum-loop`): Holdout `13/20 (65%)` before → `12/20 (60%)` after, MFPT `6.20`, dominant `suggest_tool (0.89)`.
- Path 2 (`exp/path-2-workflow-evolution`): Holdout `12/20 (60%)`, **0** boilerplate/witness errors, `7/20` golden 3-tool runs, Simple MFPT `4.25`, dominant **`suggest_graph (0.78)`**.

---

## 1. Hypothesis

We have enough empirical signal (94+ trajectories across Path 1 and Path 2) to converge rather than spawn more exploratory branches. Combining three orthogonal levers will push unseen 20-case holdout from **60% → $\ge 80\%$** while making RelateDB the unmistakable centerpiece of the architecture:

1. **Entry Search → Hub-and-Spoke Graph Topology (Relate-Native)**:
   - Introduce **`(:TopicRouter)` core routing hubs** (e.g., `router:stationary`, `router:lumpability`, `router:censoring`, `router:absorbing`, `router:validation`, `router:ergodicity`) connected via `[:ROUTES_TO]` to canonical `(:Symbol)` spokes and via `[:HAS_FACT]` / `[:APPLIES_TO]` to atomic `(:Fact)` nodes (pitfalls, idioms, witness schemas).
   - Upgrade `traverse_math_graph(intent: "discover")` to run Relate native **`FULLTEXT INDEX` `SEARCH`** (with optional `VECTOR INDEX` hook) to hit the right `(:TopicRouter)` hub first, returning its canonical symbols + atomic facts + anti-terms in **1 hop** (eliminating 6–13-call wandering loops like `hard_kemeny_snell_04`).
2. **Granular Graph Evolution (`add_fact`, `promote_router`, `prune`)**:
   - Suppress boilerplate hub-star spam (e.g., `prune` generic incoming `[:SEE_ALSO]` edges into `markov.NewKernel`) while preserving high-signal cross-operator shortcuts and symbol-scoped `(:Fact)` nodes.
3. **Deterministic Floor (Closing the 6 Pinpoint Path 2 Gaps)**:
   - Add `MaxTraverseCalls = 4` per-turn guardrail (`internal/adkagent/callbacks.go`) to stop traverse loops immediately.
   - Add `MFPTToTarget` numerical verification + negative `ErrSingularOperator` witness verification (`internal/verify/checks.go`), unblocking `med_mfpt_04` and `hard_reducible_04` (both already `witness=true`).
   - Enforce echoing queried canonical symbol & sentinel error names in final prose (`internal/adkagent/agent.go`), unblocking `simple_stochasticity_05` and `simple_contract_05/10`.

```mermaid
flowchart LR
    Q["User Prompt"] -->|"Relate FULLTEXT / VECTOR SEARCH"| R["(:TopicRouter)<br/>Core Routing Hub"]
    R -->|[:ROUTES_TO]| S1["(:Symbol) Primary Op"]
    R -->|[:ROUTES_TO]| S2["(:Symbol) Companion Op"]
    R -->|[:HAS_FACT]| F1["(:Fact) Pitfall / Idiom"]
    S1 -->|[:APPLIES_TO]| F2["(:Fact) Witness Contract"]
    S1 -.->|"[:SEE_ALSO] (pruned)"| S2
```

---

## 2. Research Contract (Bounds)

- **Mutable Surface**:
  - `internal/graph/{schema_ddl,mutate,queries,visualize}.go` (`:TopicRouter` hubs, `FULLTEXT` `SEARCH`, Mermaid export of hubs + facts + provenance)
  - `internal/selfimprove/optimize.go` (hub-spam `prune` filter)
  - `internal/adkagent/{callbacks,agent}.go` (`MaxTraverseCalls = 4`, prose symbol/sentinel echo)
  - `internal/verify/checks.go` (`MFPTToTarget` + negative `ErrSingularOperator` checkers)
  - `cmd/markov-oracle/cli_modes.go` (`--seed-routers` / `--seed-facts` wiring)
- **Immutable Surface**:
  - `evals/benchmark_100.json`, `internal/eval/`, `internal/sandbox/policy.go`
  - Holdout firewall: `split=holdout` (20 cases) used strictly for final before/after scoring.
- **Merge Gate**:
  - Unseen 20-case holdout `pass@1` **$\ge 80\%$ ($\ge 16/20$)**
  - Zero `_Avoid_` anti-term violations (`20/20`)
  - `make check` 100% green (all existing adversarial sandbox & witness suites untouched)
  - `export-graph` renders `TopicRouter` hubs + `Fact` spokes + `[:SEE_ALSO]` + `(Session)-[:HAS_CALL]->(ToolCall)` provenance.

---

## 3. Execution Stages

### Stage 1: Implement & Verify Offline (`make check`)
- Implement `:TopicRouter` hubs + `FULLTEXT` entry search, `MaxTraverseCalls = 4`, `MFPTToTarget` + negative `ErrSingularOperator` verifiers, hub-spam `prune`, and prose echo rule.
- Add table-driven unit tests for every new checker, guardrail, and Relate hub query.
- Verify `make check` 100% green.

### Stage 2: Frozen 20-Case Holdout Evaluation
Run the exact same 20 unseen holdout cases (`simple` 10, `medium` 6, `hard` 4) with `--seed-facts --provenance-db=data/provenance.rl`:
```sh
./bin/markov-oracle -db data/markov.rl -markov "${MARKOV_ABS}" train-and-improve \
  --mode=oracle --optimize-for=simple --split=holdout \
  --seed-facts --provenance-db=data/provenance.rl --case-timeout=60s \
  --out=experiments/hub-and-spoke-converge/results/holdout-simple.json

./bin/markov-oracle -db data/markov.rl -markov "${MARKOV_ABS}" train-and-improve \
  --mode=oracle --optimize-for=medium --split=holdout \
  --provenance-db=data/provenance.rl --case-timeout=75s \
  --out=experiments/hub-and-spoke-converge/results/holdout-medium.json

./bin/markov-oracle -db data/markov.rl -markov "${MARKOV_ABS}" train-and-improve \
  --mode=oracle --optimize-for=hard --split=holdout \
  --provenance-db=data/provenance.rl --case-timeout=90s \
  --out=experiments/hub-and-spoke-converge/results/holdout-hard.json
```

### Stage 3: Reflect & Gate Check
- Populate `experiments/hub-and-spoke-converge/findings.md` (using `experiments/TEMPLATE.md`) and `logs/run-log.md`.
- Export `results/hub-and-spoke-topology.mmd` via `export-graph --provenance-db=data/provenance.rl`.
- **If holdout $\ge 80\%$**: Proceed directly to **Stage 4 (10 Novel Web-Sourced Markov Problems, `--mode=compare`)** and then **Hackathon PR + Devpost Submission** (commit persistent `data/markov.rl` + `data/provenance.rl`, Devpost README, demo video).

---

## 4. Artifacts & Outputs
- `experiments/hub-and-spoke-converge/plan.md` (this file)
- `experiments/hub-and-spoke-converge/findings.md` (standardized template)
- `experiments/hub-and-spoke-converge/logs/run-log.md` (structured JSON dump)
- `experiments/hub-and-spoke-converge/results/hub-and-spoke-topology.mmd`
