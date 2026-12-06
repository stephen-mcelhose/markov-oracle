# Experiment Findings & Analysis Template

Copy this template to `experiments/<experiment-name>/findings.md` and pair it with a structured log dump at `experiments/<experiment-name>/logs/run-log.md`.

---

## 1. Metadata
- **Experiment ID**: `exp/<name>`
- **Branch / Worktree**: `.worktrees/exp/<name>`
- **Base Commit / Experiment Commit**: `<base-sha>` → `<head-sha>`
- **Model**: `<e.g. gemini-2.5-flash>`
- **Relate DB Snapshot**: `<e.g. data/markov.rl (pre-exp backup: ...)>`
- **Gate Verdict**: `MERGE | ITERATE | PRUNE`

---

## 2. Hypothesis & Research Contract
- **Hypothesis**: _One-paragraph statement of what intervention is being tested and why._
- **Mutable Surface**: _Files/artifacts modified._
- **Immutable Surface**: `evals/benchmark_100.json`, `internal/eval/`, `internal/sandbox/policy.go` (plus holdout firewall).
- **Merge Gate**: _Exact quantitative threshold required to promote._

---

## 3. Interventions Applied
- Bullet list of concrete code, graph (`[:SEE_ALSO]`, `(:Fact)`), prompt, or workflow changes with file paths.

---

## 4. Quantitative Scorecard (Frozen 20-Case Holdout)

| Metric | Baseline (Stage 0) | This Experiment | Delta |
| :--- | :---: | :---: | :---: |
| **Overall Pass (`pass@1`)** | `X/20 (X%)` | `Y/20 (Y%)` | `±Z%` |
| **Simple (10)** | `X/10` | `Y/10` | `±Z` |
| **Medium (6)** | `X/6` | `Y/6` | `±Z` |
| **Hard (4)** | `X/4` | `Y/4` | `±Z` |
| **Ground-Truth Witness (`witness=true`)** | `X/20` | `Y/20` | `±Z` |
| **Zero-Retry Golden Runs (3 tools)** | `X/20` | `Y/20` | `±Z` |
| **Anti-Term Clean (`anti_terms=true`)** | `X/20` | `Y/20` | `±Z` |
| **Baseline MFPT (steps)** | `X.XX` | `Y.YY` | `±Z%` |
| **Dominant Optimizer Strategy** | `<strategy (score)>` | `<strategy (score)>` | — |

---

## 5. Failure Taxonomy & Root-Cause Breakdown

| Case ID | Tier | `verified` | `witness` | `keywords` | Tools | Root Cause Category | Notes |
| :--- | :---: | :---: | :---: | :---: | :---: | :--- | :--- |
| `<id>` | `S/M/H` | `true/false` | `true/false` | `true/false` | `N` | `<verifier / boilerplate / timeout / loop / prose>` | `<1-line diagnosis>` |

---

## 6. Strategy Analysis (7-Strategy Taxonomy)
- **Graph-level**: `add_shortcut` (`[:SEE_ALSO]`), `add_fact` (`(:Fact)-[:APPLIES_TO]->(:Symbol)`), `decompose_fact`, `prune`
- **Harness-level**: `suggest_tool`, `suggest_prompt`, `suggest_workflow`
- _Explain what shifted in the optimizer rankings and why._

---

## 7. Actionable Handoff / Next Hypotheses
1. _Concrete next hypothesis for downstream paths._

---

## 8. Artifacts & Log Dump
- **Structured Log Dump**: `experiments/<experiment-name>/logs/run-log.md`
- **Graph Topology Export**: `experiments/<experiment-name>/results/<topology>.mmd`
- **Raw JSON Scorecards**: `experiments/<experiment-name>/results/*.json`
