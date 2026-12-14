# Pre-Registered Experiment Spec: SkillBench Multi-Mode Markov & RelateDB Analysis

**Experiment ID:** `exp/skillbench-log-analysis`  
**Issue:** `#29` (`Test Data: SkillsBench`)  
**Branch / Worktree:** `issue-29-skillbench-logs` (checkpoint commit `40d3972`)  
**Isolated RelateDB:** `experiments/skillbench-log-analysis/data/skillbench.rl` (`data/markov.rl` & `data/provenance.rl` untouched)  
**Pre-Registration Rule:** All hypotheses, expected ranges, and falsification criteria below are locked **before** running the 27-cell cohort. Contradictory or null results will be reported verbatim as empirical findings — no post-hoc parameter tuning or cherry-picking.

---

## 1. Experimental Matrix (27 Live Trials)

- **Solver:** `agent=gemini`, `model=google-vertex/gemini-2.5-flash` (Vertex AI ADC)
- **Modes (3):** `noskill`, `human-curated`, `aip-from-curated`
- **Trials per cell:** `3` (`N = 9` per mode, `N = 27` total)
- **Tasks (3)** — chosen for fast, `curl`-free Dockerfiles (10–17 lines) AND a deliberate **1 → 4 → 6 skill-count gradient**:

| Task | Difficulty | Domain | Skills (`aip-from-curated`) | Why Included |
| :--- | :---: | :--- | :---: | :--- |
| `3d-scan-calc` | `hard` | `industrial-physical-systems` | **1** (`mesh-analysis`) | Single-skill script-backed procedure; pilot baseline |
| `civ6-adjacency-optimizer` | `medium` | `mathematics-or-formal-reasoning` | **4** (`civ6lib`, `hex-grid-spatial`, `map-optimization-strategy`, `sqlite-map-parser`) | Multi-skill composition & optimization |
| `travel-planning` | `medium` | `mathematics-or-formal-reasoning` | **6** (`search-accommodations`, `search-attractions`, `search-cities`, `search-driving-distance`, `search-flights`, `search-restaurants`) | High-fanout multi-skill routing (tests `[:SEE_ALSO]` / `MFPTDelta`) |

### Operational Pre-Flight Control (`rc=137`)
- Pilot runs saw `rc=137` (SIGKILL) on 2/3 trials. Before launching all 27 cells, we will run a 1-cell check with `NODE_OPTIONS=--max-old-space-size=2048` (and inspect container exit reason if `rc=137` recurs).
- **No silent filtering:** Every cell that finishes with `error` / `rc=137` / `timeout` stays in `summary.jsonl`, RelateDB (`partial=true`), and the Markov transition matrix (`run:incomplete`).

---

## 2. Pre-Registered Hypotheses & Expected Values

### H1 — Mode Ordering on Pass Rate & Baseline MFPT (`noskill` vs `human-curated` vs `aip-from-curated`)
- **Hypothesis:** Structured AIP skills reduce wasted exploration and inline-scripting retries compared to both `noskill` and prose-heavy `human-curated`, yielding lower `BaselineMFPT` (`solve.MFPTToTarget` to `terminal:pass`) and equal-or-higher pass rate.
- **Expected Values (Pre-Registered Predictions):**
  - **Pass rate (`reward >= 1.0`):** `aip-from-curated` ≥ `human-curated` + 10 pp; both ≥ `noskill` + 15 pp (aligned with Blumenfeld & Webber's `53.3% → 67.4%` direction, though likely lower absolute rates on `gemini-2.5-flash` vs `claude-sonnet-4-6`).
  - **Baseline MFPT (`--soft-errors=true`):** `MFPT(aip-from-curated) ≤ 0.85 × MFPT(noskill)` (≥ 15% reduction) and `MFPT(aip-from-curated) < MFPT(human-curated)`.
  - **Early-phase discovery:** `noskill` invokes `list_directory` / search in ≥ 60% of trials; skill-bearing modes invoke `activate_skill` within the first 2 tool calls in ≥ 75% of trials.
- **What We Learn If Disconfirmed (Null / Reversal Is Good Data):**
  - If `MFPT(aip-from-curated) ≥ MFPT(human-curated)` or pass rate drops on `travel-planning` (6 skills): **AIP activation overhead or schema rigidity hurts weaker/faster models (`gemini-2.5-flash`) on high-fanout skill sets** — directly informing `passage-core` on when to front-load tools vs. front-load KG/AIP skills.
  - If `noskill` ties skill-bearing modes on `civ6`/`travel-planning`: those tasks don't depend on hidden procedural knowledge for `gemini-2.5-flash` and are poor discriminators for skill-graph optimization.

### H2 — Hidden Soft-Error Exposure (`--soft-errors=true` vs `--soft-errors=false`)
- **Hypothesis:** ACP's `status == "completed"` masks bash/Python runtime failures inside `run_shell_command`. Enabling `--soft-errors=true` systematically reveals hidden retry traps, increasing transition entropy and separating `human-curated` from `aip-from-curated`.
- **Expected Values:**
  - **Soft-error rate:** ≥ 15% of all `run_shell_command` calls across `noskill` + `human-curated` are hidden soft errors (`status="completed"` with traceback/syntax error).
  - **Entropy delta:** `EntropyRateBits(--soft-errors=true) - EntropyRateBits(--soft-errors=false) ≥ +0.10 bits` overall.
  - **Mode contrast:** Soft-error rate in `aip-from-curated` is ≤ 0.5× the soft-error rate in `human-curated` (because AIP steps provide explicit `script:` CLI shims).
- **What We Learn If Disconfirmed:**
  - If soft-error rate is `< 5%` outside `3d-scan-calc`: the pilot's 5-error inline-Python loop was task-specific to STL binary parsing, not a general `gemini-cli` failure mode.
  - If `aip-from-curated` has *higher* soft errors than `human-curated`: `gemini-2.5-flash` struggles to follow AIP script/CLI conventions and falls back to broken ad-hoc shell calls.

### H3 — Multi-Skill Routing & Entity-Graph Shortcut Discovery (`solve.MFPTDelta`)
- **Hypothesis:** On the 4-skill (`civ6-adjacency-optimizer`) and 6-skill (`travel-planning`) tasks, real agent trajectories produce recurring multi-hop `(:ToolCall)-[:TOUCHED]->(:Skill | :Artifact)` transitions in RelateDB (`skillbench.rl`), allowing `selfimprove.AnalyzeTrajectoriesWithOptions` (with `SkillBenchURNPattern`) to emit statistically valid `[:SEE_ALSO]` shortcut proposals (`MFPTDelta > 0.02`, jackknife relative variance `< 0.50`).
- **Expected Values:**
  - **Zero dropped edges:** 100% of extracted `TouchedURNs` persist as `[:TOUCHED]` edges in `skillbench.rl`.
  - **Entity graph signal:** Overall (`N = 27`) clears `StrictMinTrajectoriesThreshold = 10` (`InsufficientSampleSize == false`) and yields `≥ 1` non-zero `GraphReorganizationSuggestion` on `urn:skillbench:*` entities.
  - **Entropy scaling with skill count:** `EntropyRateBits(travel-planning, 6 skills) > EntropyRateBits(3d-scan-calc, 1 skill)`.
- **What We Learn If Disconfirmed:**
  - If `Suggestions` is empty even at `N = 27`: either `gemini-2.5-flash` activates skills in a rigid 1-hop star pattern (no multi-hop skill-to-skill chains) OR `MaxRelVariance = 0.50` rejects noisy cross-task transitions — proving that **task-scoped** (not global) entity kernels are required in `passage-core`.

### H4 — Dominant Optimizer Strategy Shifts Across Modes
- **Hypothesis:** The 4-strategy ranker (`suggest_graph`, `suggest_workflow`, `suggest_tool`, `suggest_prompt`) discriminates meaningfully between modes: `noskill` / `human-curated` (higher shell/edit errors) rank `suggest_tool` or `suggest_prompt` higher, whereas `aip-from-curated` (cleaner execution, multi-skill routing) ranks `suggest_graph` / `suggest_workflow` higher.
- **Expected Values:**
  - At least 2 distinct `DominantStrategy` values or a `≥ 0.15` shift in top strategy score between `noskill` and `aip-from-curated`.
- **What We Learn If Disconfirmed:**
  - If `DominantStrategy` is identical across all 3 modes (e.g., always `suggest_graph` regardless of error rate): `internal/selfimprove`'s heuristic strategy scoring weights are calibrated to `markov-oracle` error signatures (`run_markov_go` / compile errors) and need domain-agnostic recalibration for generic ACP tools.

---

## 3. Immutable Execution & Verification Protocol

1. **Capture (27 cells, sequential `--concurrency 1` for Podman stability):**
   ```bash
   bash scripts/run_skillbench_capture.sh \
     --task 3d-scan-calc \
     --task civ6-adjacency-optimizer \
     --task travel-planning \
     --model google-vertex/gemini-2.5-flash \
     --agent gemini \
     --modes noskill,human-curated,aip-from-curated \
     --trials 3 \
     --concurrency 1 \
     --out runs/exp-cohort-27-gemini
   ```
2. **Ingest into isolated RelateDB (`experiments/skillbench-log-analysis/data/skillbench.rl`) & analyze (`--soft-errors=true` and `--soft-errors=false`):**
   ```bash
   CGO_LDFLAGS="-L/Users/stephen.mcelhose.ext/repos/relate/target/release" \
   DYLD_LIBRARY_PATH="/Users/stephen.mcelhose.ext/repos/relate/target/release" \
   go run ./cmd/skillbench-ingest \
     --jobs ../aip-skillbench/runs/exp-cohort-27-gemini/cells \
     --taxonomy ../aip-skillbench/task-taxonomy.csv \
     --skills ../aip-skillbench/generated-skills \
     --db experiments/skillbench-log-analysis/data/skillbench.rl \
     --out experiments/skillbench-log-analysis/results/cohort27_soft_on.json

   CGO_LDFLAGS="-L/Users/stephen.mcelhose.ext/repos/relate/target/release" \
   DYLD_LIBRARY_PATH="/Users/stephen.mcelhose.ext/repos/relate/target/release" \
   go run ./cmd/skillbench-ingest \
     --jobs ../aip-skillbench/runs/exp-cohort-27-gemini/cells \
     --soft-errors=false --dry-run \
     --out experiments/skillbench-log-analysis/results/cohort27_soft_off.json
   ```
3. **Report verbatim results** in `experiments/skillbench-log-analysis/findings.md` and `experiments/skillbench-log-analysis/logs/run-log.md`, scoring each of **H1–H4** explicitly as `CONFIRMED | PARTIALLY CONFIRMED | DISCONFIRMED | INCONCLUSIVE`.
