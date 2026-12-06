# Issue 0007: Arbor-Style Multi-Path Experimentation & Self-Optimization

**Status**: Open  
**Component**: `internal/adkagent`, `internal/graph`, `internal/selfimprove`, `internal/tools`, `internal/sandbox`  
**Created**: 2026-12-05  
**Reference**: [RUC-NLPIR/Arbor](https://github.com/RUC-NLPIR/Arbor), `.agents/plans/arbor-experiment-paths.md`

---

## Problem Description

Current Milestone A/B results show the neuro-symbolic core works (66.7% on unseen medium holdout, 6/6 ground-truth witnesses), but we are not yet at a compelling, hackathon-winning product. Iterating linearly on one branch conflates prompt changes, tool changes, and Relate graph mutations.

Adopt the **Arbor** autonomous research pattern: run **3 independent experimentation paths** in isolated git worktrees, governed by explicit **Research Contracts**, a **shared immutable held-out evaluator**, and a **RelateDB-backed Idea Tree** (`Hypothesis` → `Experiment` → `Insight` → `MERGED|PRUNED`) so lessons propagate across runs instead of being lost.

---

## Proposed Experimentation Paths

### Path 1: `exp/path-1-curriculum-loop` (Baseline Curriculum — Continue Current Protocol)
- **Hypothesis**: Keeping the current 3-step neuro-symbolic protocol intact and running staged curriculum passes (**Simple → Medium → Hard → multi-tier resample**) with guarded Relate `[:SEE_ALSO]` updates compounds discovery efficiency and pass rate on unseen holdout without architectural changes.
- **Mutable Surface**: Relate graph (`data/markov.rl` via `--apply-cypher`), provenance ledger (`data/provenance.jsonl` / `data/provenance.rl`), curriculum run schedule (`simple` → `medium` → `hard` → `all` resample).
- **Protocol**: Strict current 3-step loop (`traverse_math_graph` → `check_invariants` → `run_markov_go`), no code/workflow changes — serves as the clean control arm.

### Path 2: `exp/path-2-workflow-evolution` (Adjust Workflow & Tooling — Tight Protocol)
- **Hypothesis**: Adjusting the workflow itself — e.g., Relate `FULLTEXT`/`VECTOR` `SEARCH` entry point, removing redundant contract overlap between `traverse_math_graph` and `check_invariants`, injecting sandbox Go scaffolding (`MustKernel`, `MatTo2D`, `EmitWitness`), and adding negative-validation checkers — outperforms curriculum-only iteration.
- **Mutable Surface**: `internal/graph/`, `internal/tools/`, `internal/sandbox/runner.go` (prelude only), `internal/verify/` (additive checkers only), `internal/adkagent/tools.go`, `cmd/oracle-ingest/`.
- **Protocol**: Structured neuro-symbolic workflow; zero relaxation of AST policy or numerical tolerances.

### Path 3: `exp/path-3-arbor-high-freedom` (High Protocol Freedom + Tight Hard Bounds)
- **Hypothesis**: Allowing the agent protocol freedom — dynamically choosing tool order, evolving prompts/graph memory (`[:SEE_ALSO]`, `[:INSIGHT_FOR]`, `[:PITFALL_OF]`), and recalling ancestor failure insights from a Relate **Idea Tree** (`data/idea_tree.rl`) — outperforms both the fixed curriculum and hand-adjusted workflows on hard/multi-step tasks.
- **Mutable Surface**: `internal/adkagent/`, `internal/selfimprove/`, `internal/graph/` (Idea Tree schema/queries), `cmd/markov-oracle/` (Arbor coordinator loop).
- **Tight Hard Bounds (Non-Negotiable)**:
  1. **Immutable Evaluator & Holdout Wall**: MUST NOT edit `evals/`, `internal/eval/`, `internal/verify/`, or `internal/sandbox/policy.go`; MUST NOT read `split=holdout` during dev cycles.
  2. **Proof-Carrying Floor**: `make check` + all adversarial tests stay 100% green; `verified: true` MUST require real `go run` + numerical witness residual $\le$ tol; zero `_Avoid_` anti-terms.
  3. **Resource Caps**: Max 5 Arbor cycles, max 12 dev cases/cycle, max 90s/case, max 10 tool calls/turn, max 4 `run_markov_go` attempts/turn, max 5 Relate mutations/cycle.
  4. **Mandatory Holdout & Auto-Rollback**: Every accepted branch is gated on the unseen 20-case `holdout` split; any `pass@1` regression auto-rolls back and logs an `(:Insight)` node in Relate.

---

## Shared Merge Gate (All Paths)

A path branch is eligible for merge only when:
1. `make check` passes 100% (including all adversarial sandbox & witness suites).
2. Unseen `holdout` split (20 cases: 10 simple, 6 medium, 4 hard) improves `pass@1` by $\ge +10\%$ (or reduces avg tools / MFPT by $\ge 15\%$ with zero `pass@1` regression).
3. Zero `_Avoid_` anti-term violations and zero tolerance loosening.
4. All hypotheses, experiments, and pruned lessons are persisted in Relate for cross-path inspection.
