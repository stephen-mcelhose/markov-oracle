# Arbor-Style Multi-Path Experimentation Plan

Adapted from [RUC-NLPIR/Arbor](https://github.com/RUC-NLPIR/Arbor): instead of linear trial-and-error on one branch, we run **3 independent experimentation paths** in isolated git worktrees, governed by explicit **Research Contracts**, a **shared immutable held-out evaluator**, and a **RelateDB-backed Idea Tree**.

---

## 1. Core Arbor Pattern Adapted to `markov-oracle` + RelateDB

```mermaid
flowchart TB
    Tree[("Relate Idea Tree<br/>(data/idea_tree.rl)")] -->|1. Observe| Coord["Coordinator / Path Agent"]
    Coord -->|2. Ideate & 3. Select| Hyp["Child Hypothesis + Diff Plan"]
    Hyp -->|4. Dispatch| WT["Isolated Git Worktree<br/>(dev split only)"]
    WT -->|"5. Backpropagate<br/>(score, MFPT, failure insight)"| Tree
    WT -->|6. Decide| Gate{"Protected Holdout Gate<br/>(20 unseen cases)"}
    Gate -->|"Clears margin + make check"| Merge["PR / Merge Candidate"]
    Gate -->|"Regresses or below margin"| Prune["Prune + Record Lesson in Relate"]
    Prune --> Tree
```

### RelateDB Idea Tree Schema (`data/idea_tree.rl`)
Instead of flat JSON logs, every path records its search tree in Relate so agents (and hackathon judges) can query what worked and what failed:
- `(:Hypothesis {id, path, parent_id, title, rationale, status, created_at})`
- `(:Experiment {id, commit_sha, split, cases, pass_rate, witness_rate, avg_tools, mfpt, cost_sec})`
- `(:Insight {id, category, lesson, evidence})`
- Edges:
  - `(child:Hypothesis)-[:CHILD_OF]->(parent:Hypothesis)`
  - `(h:Hypothesis)-[:TESTED_IN]->(e:Experiment)`
  - `(e:Experiment)-[:REVEALED]->(i:Insight)`
  - `(h:Hypothesis)-[:PRUNED_BECAUSE]->(i:Insight)`

### Shared Immutable Surface (ALL Paths — Hard Rule)
No path agent may modify any of these files during experimentation:
- `evals/benchmark_100.json` (and `evals/benchmark.schema.json`)
- `internal/eval/harness.go`, `internal/eval/benchmark_test.go`, `internal/eval/deterministic_test.go`
- `internal/sandbox/policy.go` (AST allowlist & compiler-directive security boundary)
- **Holdout Firewall**: `split=holdout` (20 cases: 10 simple, 6 medium, 4 hard) is **read-only for final merge gating** — never used to tune prompts, tools, or graph weights during dev iterations.

### Shared Merge Gate (All Paths)
A branch is eligible for merge only if:
1. `make check` passes 100% (including all adversarial sandbox & witness tests).
2. Unseen `holdout` split improves `pass@1` by **$\ge +10\%$** (or reduces avg tool calls / MFPT by **$\ge 15\%$** with zero `pass@1` regression).
3. Zero `_Avoid_` anti-term violations.
4. Zero relaxation of numerical tolerances or `verified: true` witness checks.

---

## 2. The Three Independent Experimentation Paths

| Path / Worktree | Branch | Protocol Freedom | Core Hypothesis | Role |
| :--- | :--- | :---: | :--- | :--- |
| **Path 1: Curriculum Loop** | `exp/path-1-curriculum-loop` | **Fixed (Control)** | Continue current protocol across staged curriculum passes (**Simple → Medium → Hard → multi-tier resample**) with guarded `[:SEE_ALSO]` updates. | Control arm — tests pure data/graph accumulation |
| **Path 2: Workflow Evolution** | `exp/path-2-workflow-evolution` | **Tight (Structured)** | Adjust workflow & tooling: Relate `FULLTEXT`/`VECTOR` `SEARCH` entry point, Relate provenance (`data/provenance.rl`), deduped graph cards, sandbox Go prelude, negative-validation checkers. | Structured workflow redesign |
| **Path 3: Arbor High-Freedom** | `exp/path-3-arbor-high-freedom` | **High Freedom (Tight Hard Bounds)** | Free the agent from hardcoded step ordering — dynamic tool routing, prompt/graph memory evolution, and Relate Idea Tree (`data/idea_tree.rl`) insight recall under strict non-negotiable bounds. | Autonomous protocol discovery |

---

### Path 1: `exp/path-1-curriculum-loop` (Control — Continue Current Protocol)
- **Worktree**: `.worktrees/exp/path-1-curriculum-loop`
- **Mutable Surface**: `data/markov.rl` (via `--apply-cypher`), provenance ledger, curriculum execution schedule.
- **Schedule**:
  1. Pass 1: `--optimize-for=simple --split=train` (sample 10–15) → analyze & apply guarded shortcuts.
  2. Pass 2: `--optimize-for=medium --split=train` (sample 10–15) → analyze & apply guarded shortcuts.
  3. Pass 3: `--optimize-for=hard --split=train` (sample 8–12) → analyze & apply guarded shortcuts.
  4. Pass 4: Stratified resample across `simple`/`medium`/`hard` train → compare MFPT & pass rate trajectory → final unseen 20-case `holdout` eval.
- **Budget**: 4 curriculum passes, 90s–120s/case timeout.

---

### Path 2: `exp/path-2-workflow-evolution` (Adjust Workflow & Tooling)
- **Worktree**: `.worktrees/exp/path-2-workflow-evolution`
- **Mutable Surface**: `internal/graph/`, `internal/tools/`, `internal/sandbox/runner.go` (prelude only; `policy.go` immutable), `internal/verify/` (additive checkers only), `internal/adkagent/tools.go`, `cmd/oracle-ingest/`, `cmd/markov-oracle/`.
- **Key Workflow Adjustments to Test**:
  1. Relate `FULLTEXT`/`VECTOR` `SEARCH` entry point in `traverse_math_graph(intent: "discover")` + 1-hop `[:SEE_ALSO]`/`[:PROVES]` expansion.
  2. Persist provenance directly in Relate (`data/provenance.rl`) and eliminate payload overlap between `symbol_detail` and `check_invariants`.
  3. Inject a read-only sandbox `witness_helper.go` (`MustKernel`, `MatTo2D`, `EmitWitness`) + add negative-validation checkers (`Strong_Lumpability_Residual` for `boolean: false`, `Communicating_Classes`).
- **Budget**: Max 4 dev iterations, $\le 12$ train cases/iter, 90s/case timeout.

---

### Path 3: `exp/path-3-arbor-high-freedom` (High Freedom + Tight Hard Bounds)
- **Worktree**: `.worktrees/exp/path-3-arbor-high-freedom`
- **Mutable Surface**: `internal/adkagent/` (prompts, dynamic tool routing, callbacks), `internal/selfimprove/`, `internal/graph/` (Idea Tree schema & queries), `cmd/markov-oracle/` (Arbor coordinator loop).
- **Protocol Freedom Granted**:
  - May relax rigid tool-ordering callbacks (e.g., allowing adaptive `discover` → `run_markov_go` fast-path on trivial tasks, or multi-branch retry/reflection on hard tasks).
  - May evolve its own system prompt, dynamic few-shot memory, or Relate graph topology (`[:SEE_ALSO]`, `[:INSIGHT_FOR]`, `[:PITFALL_OF]`) across Arbor cycles.
  - May maintain a Relate-backed **Idea Tree** (`data/idea_tree.rl`) that recalls past failure insights at intake (Arbor's cross-run memory pattern).
- **Tight Hard Bounds (Non-Negotiable Safety Rails)**:
  1. **Zero Evaluator Tampering**: `evals/`, `internal/eval/`, `internal/verify/`, `internal/sandbox/policy.go` are **strictly read-only**.
  2. **Proof-Carrying Floor**: Every numerical claim MUST still pass real `go run` + `verify.Evaluate` (`verified: true`) with zero tolerance loosening and zero `_Avoid_` anti-terms.
  3. **Strict Resource Caps**:
     - Max **5 Arbor cycles** per run.
     - Max **12 dev cases** per cycle (train split only).
     - Max **90s** per case, **10 tool calls** per turn, **4 `run_markov_go`** attempts per turn.
     - Max **5 Relate graph mutations** per cycle.
  4. **Mandatory Holdout & Auto-Rollback**: Every accepted branch MUST be evaluated on the unseen `holdout` split after dev convergence; any regression in `pass@1` triggers automatic git/graph rollback and logs a `(:Insight)` node in `data/idea_tree.rl`.
  5. **Auditability**: Every cycle MUST emit a commit + Relate Idea Tree entry (`Hypothesis` → `Experiment` → `Insight` → `MERGED|PRUNED`).

---

## 3. Running & Comparing the 3 Paths

After all 3 path agents finish their independent cycles:
1. Run the **same frozen holdout benchmark** (`--split=holdout`, 20 cases: 10 simple, 6 medium, 4 hard) on each worktree.
2. Compare side-by-side: `holdout pass@1`, `witness_match_ok`, `avg_tools`, `median_latency`, `anti_terms_ok`, and Relate graph inspectability.
3. Cherry-pick / compose the winning ideas into a clean integration PR for the hackathon submission.
