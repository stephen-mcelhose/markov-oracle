# Experiment Findings: SkillBench Structured Log Ingestion & Markov MFPT Analysis (v2 — N=13 Multi-Task Cohort)

**Experiment ID:** `exp/skillbench-log-analysis`  
**Issue:** `#29` (`Test Data: SkillsBench`)  
**Branch / Worktree:** `issue-29-skillbench-logs`  
**Pre-Registration Commit:** `463b920` (`experiments/skillbench-log-analysis/experiment-spec.md`)  
**Model:** `google-vertex/gemini-2.5-flash` (`agent=gemini`, Vertex AI ADC)  
**Isolated RelateDB:** `experiments/skillbench-log-analysis/data/skillbench.rl` (`95` `:Task`, `88` `:Skill`, `409` `:SkillStep`, `400` `[:DEPENDS_ON]`, `13` `:Session`, `169` `:ToolCall`, `158` `[:TOUCHED]`)  
**Gate Verdict:** `ITERATE` *(H2, H3 confirmed; **H1 REVERSED on multi-skill 4–6 skill tasks** — high-value empirical disconfirmation directly motivating multi-skill hub/router design)*

---

## 1. Overall & Per-Mode Markov Scorecard (`N = 13` Real Trials, `169` Tool Calls)

Aggregated across all real captures on disk (`pilot-3d-scan-calc`, `preflight-cache-check`, `exp-cohort-27-gemini`, covering `3d-scan-calc` [1 skill], `civ6-adjacency-optimizer` [4 skills], and `travel-planning` [6 skills]).

| Mode | Trials (`n`) | Baseline MFPT (`soft=on`) | Entropy (`soft=on`) | Entropy (`soft=off`) | $\Delta H$ (H2) | Guardrail (`min=10`) | Dominant Strategy |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :--- |
| **`noskill`** | 4 | `31.851` | `2.2267 bits` | `2.2267 bits` | `0.0000` | `Protected=true` | — |
| **`human-curated`** | 4 | **`30.150`** | **`2.1067 bits`** | `1.9547 bits` | **`+0.1520 bits`** | `Protected=true` | — |
| **`aip-from-curated`** | 5 | `49.215` *(+54.5% vs noskill!)* | `2.2998 bits` | `2.1489 bits` | **`+0.1509 bits`** | `Protected=true` | — |
| **Overall (`N=13`)** | **13** | **`43.949`** | **`2.4879 bits`** | **`2.3698 bits`** | **`+0.1181 bits`** | **`Protected=false`** | **`suggest_graph`** |

### Contrast: 1-Skill Task (`N=9`) vs. Multi-Skill Cohort (`N=13`)

| Slice | `noskill` MFPT | `human-curated` MFPT | `aip-from-curated` MFPT | Winner |
| :--- | :---: | :---: | :---: | :---: |
| **v1 (`3d-scan-calc` dominated, 1 skill)** | `31.246` | `16.719` (`-46.5%`) | **`14.523` (`-53.5%`)** | `aip-from-curated` |
| **v2 (+ `civ6` 4-skill & `travel-planning` 6-skill)** | `31.851` | **`30.150`** | `49.215` *(exploded!)* | `human-curated` |

---

## 2. Pre-Registered Hypothesis Scoring (Verbatim, No Post-Hoc Fitting)

| Hypothesis | Verdict | Evidence vs. Pre-Registered Threshold |
| :--- | :---: | :--- |
| **H1 — Mode Ordering (MFPT & Pass Rate)** | **DISCONFIRMED on multi-skill tasks** *(confirmed on 1-skill only)* | Predicted `MFPT(aip) ≤ 0.85 × MFPT(noskill)` and `MFPT(aip) < MFPT(human)`. Actual on `N=13`: `aip-from-curated (49.215) > noskill (31.851) > human-curated (30.150)`. On the 9-cell 3-task matrix: `aip-from-curated` `0/3` pass (`21.7` avg calls), `human-curated` `1/3` (`19.0` avg calls), `noskill` `0/3` (`4.3` avg calls). |
| **H2 — Hidden Soft-Error Exposure** | **CONFIRMED** | **19/169 (11.2% of all calls)** were hidden soft errors masked as ACP `status="completed"`. Overall $\Delta H = +0.1181\text{ bits}$ (clears `≥ +0.10 bits`). Both `human-curated` (`+0.1520 bits`) and `aip-from-curated` (`+0.1509 bits`) surfaced hidden shell errors once multi-skill tasks were added. |
| **H3 — Multi-Skill Entity Graph & `MFPTDelta`** | **CONFIRMED** | `158/158` (`100%`) `[:TOUCHED]` edges persisted in `skillbench.rl`. Overall `N=13` cleared `StrictMinTrajectoriesThreshold=10` (`Protected=false`) and emitted valid `[:SEE_ALSO]` shortcuts on `urn:skillbench:*` with zero `.agents` dot-dir noise after Bug 2 fix (`7a7a7a0`). |
| **H4 — Strategy Discrimination** | **PARTIALLY CONFIRMED** | At `min-trajectories=3` (v1), `noskill` shifted to `suggest_workflow` while skill modes selected `suggest_graph`. At strict `min-trajectories=10` (v2), per-mode slices (`n=4..5`) were properly gated (`Protected=true`) while overall (`N=13`) selected `suggest_graph`. |

---

## 3. Root-Cause Diagnosis of the H1 Reversal (Why This Is Great Data)

Inspecting the actual `trajectory/acp_trajectory.jsonl` sequences on the 4-skill and 6-skill tasks explains the MFPT explosion immediately:

1. **`travel-planning` (6 skills) — Multi-Skill Fanout Explosion**:
   - `aip-from-curated` activated **5 of 6 skills** sequentially (`search-cities`, `search-driving-distance`, `search-accommodations`, `search-restaurants`, `search-attractions`) and burned **54 tool calls** (`update_topic -> activate_skill -> run_shell_command` loops) before failing (`reward=0.0`, hitting `write_file(failed)` at the end).
   - `human-curated` activated the **same 5 skills** in **37 tool calls** (17 fewer calls, also `fail`).
   - `noskill` stalled at 2 calls (`invoke_agent(pending)`).
2. **`civ6-adjacency-optimizer` (4 skills) — Partial Activation + Path-Discovery Trap**:
   - `aip-from-curated` activated only **1 of 4 skills** (`civ6lib`) and then looped through `read_file(failed) -> list_directory(failed) -> glob(completed/failed)` (11 calls, `fail`).
   - `human-curated` activated **0 of 4 skills** (4 calls, `rc=137`).
3. **Architectural Takeaway (Directly Informs `markov-oracle` & `passage-core`)**:
   - **1:1 isolated AIP skills help on 1-skill procedural tasks** (`3d-scan-calc`: MFPT `-53.5%`, 0 soft errors).
   - **1:1 isolated AIP skills hurt `gemini-2.5-flash` on 4–6 skill compositional tasks** (`travel-planning`: 54 calls vs 37 human; overall MFPT `49.2` vs `30.2`). Without a cross-skill **hub/router** (like `markov-oracle`'s `(:TopicRouter)` or `passage-core`'s hierarchical hub backbone), sequential multi-skill activation compounds step count and branching entropy.

---

## 4. Bugs Surfaced & Tracked
- **Filed Issue #30** (`https://github.com/stephen-mcelhose/markov-oracle/issues/30`): pre-existing `internal/selfimprove` bug emitting `"Prioritize <tool>:error Transitions"` for failure/incomplete states.
- **Fixed in `7a7a7a0`**: `internal/provenance/skillbench.go` dot-directory filter preventing `/root/.agents` from being extracted as a file URN.

---

## 5. Reproducible Artifacts
- **Isolated RelateDB**: `experiments/skillbench-log-analysis/data/skillbench.rl`
- **Raw Analysis JSON (v2, N=13, strict min=10)**:
  - `experiments/skillbench-log-analysis/results/cohort_v2_soft_on.json`
  - `experiments/skillbench-log-analysis/results/cohort_v2_soft_off.json`
- **Pre-Registered Spec**: `experiments/skillbench-log-analysis/experiment-spec.md`
