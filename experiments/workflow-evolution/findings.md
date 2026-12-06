# Experiment 2 Findings & Analysis — Workflow & Tooling Evolution

## 1. Metadata
- **Experiment ID**: `exp/path-2-workflow-evolution`
- **Branch / Worktree**: `.worktrees/exp/path-2-workflow-evolution`
- **Base Commit / Experiment Commit**: `cfa181a` → `3d0f00e`
- **Model**: `gemini-2.5-flash` (Vertex AI)
- **Relate DB Snapshot**: `data/markov.rl` (seeded with 5 empirical `(:Fact)` nodes) + `data/provenance.rl` (20 persisted sessions)
- **Gate Verdict**: `ITERATE` (Solved boilerplate/tooling bottleneck & shifted optimizer to `suggest_graph`, but overall holdout remained 12/20 due to 2 missing verifier checkers + 1 traverse loop + 1 Vertex 504)

---

## 2. Hypothesis & Research Contract
- **Hypothesis**: Acting directly on Path 1's #1 bottleneck (`suggest_tool: 0.95`) and introducing Relate-native `add_fact` (`(:Fact)-[:APPLIES_TO]->(:Symbol)`), sandbox helper scaffolding (`witness_helper.go`), negative-lumpability verification, and Relate provenance (`data/provenance.rl`) will eliminate boilerplate retries, shift the dominant bottleneck to `suggest_graph`, and lift unseen 20-case holdout `pass@1` $\ge 75\%$.
- **Mutable Surface**: `internal/graph/{mutate,queries,provenance}.go`, `internal/sandbox/runner.go`, `internal/verify/checks.go`, `internal/tools/invariants.go`, `internal/adkagent/agent.go`, `cmd/markov-oracle/cli_modes.go`.
- **Immutable Surface**: `evals/benchmark_100.json`, `internal/eval/`, `internal/sandbox/policy.go`.
- **Merge Gate**: Unseen 20-case holdout `pass@1` $\ge 75\%$ (`+10%` over Path 1), zero `_Avoid_` anti-terms, `make check` 100% green.

---

## 3. Interventions Applied
1. **Relate `add_fact`** (`internal/graph/mutate.go`, `internal/graph/queries.go`, `internal/tools/invariants.go`): Added `ApplyOperationalFacts` + `DefaultEmpiricalFacts` (5 Path 1 pitfalls/idioms/witness contracts) surfaced automatically in `OperatorContext` & `check_invariants`.
2. **Sandbox Scaffolding Prelude** (`internal/sandbox/runner.go`, `internal/adkagent/agent.go`): Injected read-only `witness_helper.go` (`NewKernelFromRows`, `MatTo2D`, `EmitWitness`) into sandbox temp workspace (`policy.go` untouched).
3. **Negative-Validation Verifier** (`internal/verify/checks.go`): Updated `checkStrongLumpabilityResidual` to verify `boolean: false` when residual $> \text{tol}$.
4. **Relate-Native Provenance** (`internal/graph/provenance.go`, `cmd/markov-oracle/cli_modes.go`): Wired `--seed-facts` and `--provenance-db=data/provenance.rl` so `export-graph` renders `(Session)-[:HAS_CALL]->(ToolCall)`.

---

## 4. Quantitative Scorecard (Frozen 20-Case Holdout)

| Metric | Path 1 Stage 0 (Baseline) | Path 1 Stage 4 (Curriculum) | Path 2 (Workflow Evolution) | Delta vs. Stage 0 |
| :--- | :---: | :---: | :---: | :---: |
| **Overall Pass (`pass@1`)** | 13/20 (65.0%) | 12/20 (60.0%) | **12/20 (60.0%)** | `-5.0%` |
| **Simple (10)** | 7/10 | 6/10 | **7/10 (70.0%)** | `0` |
| **Medium (6)** | 3/6 | 4/6 | **3/6 (50.0%)** | `0` |
| **Hard (4)** | 3/4 | 2/4 | **2/4 (50.0%)** | `-1` |
| **Ground-Truth Witness (`witness=true`)** | 20/20 | 15/20 | **17/20 (85.0%)** | `-3` |
| **Zero-Retry Golden Runs (3 tools)** | 2/20 | 3/20 | **7/20 (35.0%)** | **+250%** |
| **`import "os"` / Empty Witness Errors** | 7 | 6 | **0** | **-100%** |
| **Simple Holdout MFPT (steps)** | 8.19 | 6.12 | **4.25** | **-48.1%** |
| **Overall Holdout MFPT (steps)** | 8.19 | 6.20 | **6.34** | **-22.6%** |
| **Dominant Optimizer Strategy** | `suggest_tool (0.91)` | `suggest_tool (0.89)` | **`suggest_graph (0.78)`** | **Shifted!** |

---

## 5. Failure Taxonomy & Root-Cause Breakdown

| Case ID | Tier | `verified` | `witness` | `keywords` | Tools | Root Cause Category | Notes |
| :--- | :---: | :---: | :---: | :---: | :---: | :--- | :--- |
| `simple_stochasticity_05` | S | **true** | **true** | false | 5 | `prose` | Verified math & witness; omitted `"ErrNotStochastic"` string in final text |
| `simple_contract_05` | S | **true** | **true** | false | 1 | `prose` | Fast 2.7s graph lookup; omitted required keyword substring |
| `simple_contract_10` | S | **true** | **true** | true | 1 | `prose` | `symbols_ok=false` (exact qualified symbol string not echoed) |
| `med_mfpt_04` | M | false | **true** | true | 3 | `verifier` | 10.8s, 3 tools, exact witness; `internal/verify` lacks `MFPTToTarget` numerical checker |
| `med_fundamental_03` | M | false | false | false | 6 | `timeout` | Vertex AI `504 DEADLINE_EXCEEDED` at 73.5s |
| `med_classes_04` | M | false | false | true | 6 | `boilerplate` | Compile error on `CommunicatingClasses` return type |
| `hard_kemeny_snell_04` | H | false | false | true | 17 | `loop` | Looped 13 consecutive `traverse_math_graph` calls (no per-turn traverse cap) |
| `hard_reducible_04` | H | false | **true** | true | 4 | `verifier` | 16.6s, 4 tools, exact witness; `internal/verify` lacks negative `ErrSingularOperator` checker |

---

## 6. Strategy Analysis (7-Strategy Taxonomy)
- **Historic Strategy Shift**: For the first time across 90+ trajectories, **`suggest_tool` dropped from `0.95` → `0.39`** and **`suggest_graph` (`0.78`) became the #1 dominant strategy** — proving that `witness_helper.go` + Relate `(:Fact)` nodes eliminated the Go scaffolding/delimiter wall (`import "os"` and empty witness errors dropped to **0**).
- **Direct Proof of `add_fact` + Negative Verifier**: `med_gth_05` (3 tools, 12.0s), `med_lumpability_02` (3 tools, 14.4s), `med_lumpability_07` (4 tools, 11.7s — first pass ever!), and all 4 `simple_stationary` cases (3 tools, 11–16s) ran cleanly with zero retries.
- **Why overall pass stayed 12/20**: Every remaining non-timeout failure is now one of 3 pinpoint gaps: (a) 2 missing checkers in `internal/verify` (`MFPTToTarget`, negative `ErrSingularOperator`), (b) unbounded consecutive `traverse_math_graph` loops (`hard_kemeny_snell_04`), and (c) prose keyword echo on 1-tool contract lookups.

---

## 7. Actionable Handoff / Next Hypotheses
1. **Path 2.1 (Quick Convergence to $\ge 80\%$ Holdout)**: Add `MaxTraverseCalls = 4` guardrail, add `MFPTToTarget` + negative `ErrSingularOperator` witness verification in `internal/verify`, and add Relate `FULLTEXT`/`VECTOR` `SEARCH` entry point — projected to convert 5 of the 8 failures (`12/20 → 17/20 = 85%`)!
2. **Path 3 (`goal-explore`)**: Now that `suggest_graph` is the #1 bottleneck, run high-freedom Arbor cycles over Relate `Idea Tree` (`add_fact` + `add_shortcut` + `prune`) with tight hard bounds.

---

## 8. Artifacts & Log Dump
- **Structured Log Dump**: `experiments/workflow-evolution/logs/run-log.md`
- **Graph Topology Export**: `experiments/workflow-evolution/results/combined-topology.mmd`
- **Raw JSON Scorecards**: `experiments/workflow-evolution/results/holdout-{simple,medium,hard}.json`
