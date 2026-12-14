# Pre-Registered Experiment Spec: Closed-Loop SkillBench Graph Optimization & Backbone-Spoke Topology Evaluation

**Experiment ID:** `exp/skillbench-graph-optimization`  
**Issue:** `#31` (stacked on `#29` / PR `#32`)  
**Branch / Worktree:** `issue-31-graph-optimization` (branched off `issue-29-skillbench-logs` at `fd0d1bf`)  
**Status:** `PRE-REGISTERED` (locked prior to running Phase A offline trace analysis or Phase B closed-loop trials)  
**Ideation Reference:** `passage-core/docs/paper/optimizing-mfpt-in-ns-via-trace-chain-topologies.md`

---

## 1. Motivation & Baseline Evidence (from #29, `N = 17`)

In `#29` (`experiments/skillbench-log-analysis/findings.md`), ingesting `17` real `aip-skillbench` trials (`205` tool calls) into `skillbench.rl` exposed a sharp split:
- **1-skill task (`3d-scan-calc`)**: `aip-from-curated` beat `human-curated` (`9` calls / `67.2s` vs `14` calls / `96.4s`; pilot MFPT `14.52` vs `16.72`).
- **Multi-skill tasks (`civ6-adjacency-optimizer` [4 skills], `travel-planning` [6 skills])**: `aip-from-curated` MFPT reversed (`36.12` overall, `49.22` on v2 multi-skill slice vs `human-curated` `26.17`), driven by:
  - `travel-planning`: 54 sequential tool calls across 5 flat skills ending in `write_file(failed)`.
  - `civ6-adjacency-optimizer`: activating only 1/4 skills (`civ6lib`) and looping in `read_file(failed) -> list_directory(failed) -> glob`.

This experiment tests whether a **backbone-spoke trace-chain topology** (`passage-core`) is appropriate for multi-skill AIP graphs, and measures **realized** before/after MFPT in a closed loop.

---

## 2. Two-Phase Experimental Design

### Phase A — Offline Algebraic Topology Fit (Zero LLM Cost, on `skillbench.rl` `N = 17`)
1. **Schur Trace Collapse (`reduce.Trace`)**: Partition the empirical SkillBench transition matrix $P$ into:
   - **Observed Symbolic Backbone ($S$)**: skill/goal boundary states (`activate_skill`, `run:complete`, `run:incomplete`).
   - **Hidden Peripheral Spokes ($B$)**: tool & error excursion states (`run_shell_command`, `run_shell_command:error`, `read_file`, `read_file:error`, `write_file`, `write_file:error`, `glob`, `list_directory`, `update_topic`, etc.).
   Compute:
   - Reduced backbone chain $P_S = P_{SS} + P_{SB}(I - P_{BB})^{-1}P_{BS}$
   - Fundamental matrix $N = (I - P_{BB})^{-1}$ (expected spoke dwell steps per excursion)
   - Spectral radius / max row sum of $P_{BB}$ to diagnose near-singular cognitive black holes (spoke traps).
2. **Durable Hub vs. Ephemeral Spoke Filtering**: Compare `solve.MFPTDelta` on:
   - Unfiltered entity graph (`urn:skillbench:*`, including scratch scripts like `calculate_mass.py`), vs.
   - Durable hub graph (`urn:skillbench:skill:*` + canonical skill scripts only).

### Phase B — Live Closed-Loop Intervention (`travel-planning` & `civ6-adjacency-optimizer`)
- **Control**: Existing flat `aip-from-curated` baseline (4–6 sibling skills, no cross-skill router).
- **Treatment (`aip-backbone-spoke`)**: Synthesize a single **Backbone Router Skill** (`00-task-router/SKILL.md` in AIP YAML format) generated from `skillbench.rl`'s `:Skill` + `[:DEPENDS_ON]` + `[:SEE_ALSO]` graph + observed error-recovery gates (explicit workspace path discovery + terminal `write_file` verification). Keep upstream `aip-from-curated/` untouched; run treatment via an isolated overlay directory and ingest into `experiments/skillbench-graph-optimization/data/skillbench_opt.rl`.
- **Cohort**: `2 multi-skill tasks (travel-planning, civ6-adjacency-optimizer) × 2 trials = 4 live cells` using `google-vertex/gemini-2.5-flash` (`agent=gemini`, `caffeinate -i`, `--concurrency 2`, warm `benchflow_opt_cache`).

---

## 3. Pre-Registered Hypotheses & Expected Ranges

> **Commitment**: Null or disconfirmed results are high-value engineering signal and will be reported verbatim without post-hoc fitting.

### H1 — Algebraic Spoke Dwell-Time & Trap Localization (Phase A)
- **Hypothesis**: Partitioning $P$ into Backbone $S$ and Spokes $B$ reveals significantly higher spoke dwell time $N = (I - P_{BB})^{-1}$ on multi-skill tasks (`civ6`, `travel-planning`) than on 1-skill `3d-scan-calc`.
- **Expected Range**:
  - `3d-scan-calc` mean spoke dwell time $\le 8.0$ steps per excursion.
  - Multi-skill (`civ6` + `travel-planning`) mean spoke dwell time $\ge 2.0\times$ `3d-scan-calc` (or $\max_i (P_{BB}\mathbf{1})_i > 0.85$ indicating a spoke trap).
- **Null / Disconfirmation**: If spoke dwell time is similar across 1-skill and multi-skill tasks, then the MFPT blowup is driven by backbone fanout ($|S|$) rather than peripheral spoke loops ($N_{BB}$).

### H2 — Durable Hub Filtering in `MFPTDelta` (Phase A)
- **Hypothesis**: Restricting `MFPTDelta` entity shortcuts to durable `:Skill` hubs (`urn:skillbench:skill:*`) removes 100% of ephemeral scratch-file noise (`calculate_mass.py`, etc.) and identifies valid cross-skill `[:SEE_ALSO]` edges.
- **Expected Range**: 0 ephemeral file URNs in top-5 `MFPTDelta` suggestions; $\ge 2$ durable skill-to-skill shortcuts on `travel-planning` / `civ6`.
- **Null / Disconfirmation**: If durable skill-only `[:SEE_ALSO]` edges produce $< 1\%$ projected MFPT reduction, flat skill shortcuts alone are insufficient and a hierarchical router hub (or skill merging) is needed.

### H3 — Realized Multi-Skill MFPT & Tool-Call Reduction (Phase B)
- **Hypothesis**: Adding a synthesized Backbone-Spoke Router Hub (`00-task-router/SKILL.md`) lowers realized tool calls and MFPT on `travel-planning` and `civ6-adjacency-optimizer`.
- **Expected Range**:
  - `travel-planning` mean tool calls drop by **$\ge 25\%$** (`54` → `≤ 40`).
  - `civ6-adjacency-optimizer` activates **$\ge 2/4$** skills (up from `1/4`).
  - Combined multi-skill MFPT drops by **$\ge 20\%$** vs. flat `aip-from-curated`.
- **Null / Disconfirmation**: If `aip-backbone-spoke` increases calls or fails to reduce MFPT on `gemini-2.5-flash`, then adding a router hop imposes an **indirection tax** on flash-tier models — pointing toward **macro-skill consolidation** (merging 6 skills → 1–2) or **dual tool-first scheduling** instead of a router hub.

### H4 — Realized Transition Entropy Reduction (Phase B)
- **Hypothesis**: Backbone-spoke routing reduces backtracking and failure-loop branching, lowering transition entropy rate $H$.
- **Expected Range**: $\Delta H \le -0.15\text{ bits}$ (`aip-backbone-spoke` vs. flat `aip-from-curated` `2.3456 bits`).
- **Null / Disconfirmation**: If $H$ stays flat or rises, the router adds branching without pruning downstream tool exploration.

---

## 4. Verification & Reproducibility Gate
- Every offline calculation backed by `github.com/stephen-mcelhose/markov` (`reduce.Trace`, `solve.MFPTToTarget`, `solve.MFPTDelta`, `solve.EntropyRate`).
- `make check RELATE_LIB_DIR=/Users/stephen.mcelhose.ext/repos/relate/target/release` must pass cleanly.
- All Phase A + Phase B raw JSON outputs saved under `experiments/skillbench-graph-optimization/results/`.
