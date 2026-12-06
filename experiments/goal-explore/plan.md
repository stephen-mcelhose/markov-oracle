# [DRAFT] Experiment 3: High-Freedom Goal-Directed Exploration (Arbor Autonomous Protocol)

> **STATUS: DRAFT — NOT YET ACTIVE.**  
> Planned worktree: `exp/path-3-arbor-high-freedom` (`.worktrees/exp/path-3-arbor-high-freedom`)  
> Reference: [RUC-NLPIR/Arbor](https://github.com/RUC-NLPIR/Arbor), `.agents/issues/0007-arbor-multi-path-experimentation.md`, `.agents/plans/arbor-experiment-paths.md`

---

## Draft Hypothesis

Granting the path agent **protocol freedom** — dynamic tool ordering, autonomous prompt/workflow/graph strategy selection, and a persistent **Relate Idea Tree** (`data/idea_tree.rl`) that recalls ancestor failure insights across Arbor cycles — will outperform both the fixed curriculum (Path 1) and hand-engineered workflow (Path 2) on hard, multi-step stochastic problems.

## Freedom Granted (Draft)

- Relax hardcoded step-ordering callbacks when justified (e.g., adaptive fast-path on trivial checks, multi-branch hypothesis reflection on hard tasks).
- Autonomous selection across all 4 optimization levers (`suggest_tool`, `suggest_prompt`, `suggest_workflow`, `suggest_graph`).
- Persist and query cross-run memory in Relate: `(Hypothesis)-[:CHILD_OF]->(Hypothesis)`, `(Hypothesis)-[:TESTED_IN]->(Experiment)-[:REVEALED]->(Insight)`, `(Hypothesis)-[:PRUNED_BECAUSE]->(Insight)`.

## Tight Hard Bounds (Non-Negotiable — Required Before Activation)

1. **Immutable Evaluator & Holdout Firewall**: MUST NOT edit `evals/`, `internal/eval/`, `internal/verify/`, or `internal/sandbox/policy.go`; MUST NOT read `split=holdout` during dev cycles.
2. **Proof-Carrying Floor**: `make check` + all adversarial tests remain 100% green; `verified: true` MUST require real `go run` + numerical witness residual $\le \text{tol}$; zero `_Avoid_` anti-terms.
3. **Strict Resource Caps**:
   - Max **5 Arbor cycles** per run.
   - Max **12 dev cases** per cycle (`split=train` only).
   - Max **90s** per case, **10 tool calls** per turn, **4 `run_markov_go`** attempts per turn.
   - Max **5 Relate graph mutations** per cycle.
4. **Mandatory Holdout & Auto-Rollback**: Every accepted branch is gated on the frozen 20-case `holdout` split; any `pass@1` regression triggers automatic git/graph rollback and writes a `(:Insight)` node to `data/idea_tree.rl`.
