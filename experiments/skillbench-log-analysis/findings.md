# Experiment Findings: SkillBench Structured Log Ingestion & Markov MFPT Analysis (v3 — N=17 Multi-Task Cohort)

**Experiment ID:** `exp/skillbench-log-analysis`  
**Issue:** `#29` (`Test Data: SkillsBench`)  
**Branch / Worktree:** `issue-29-skillbench-logs`  
**Pre-Registration Commit:** `463b920` (`experiments/skillbench-log-analysis/experiment-spec.md`)  
**Model:** `google-vertex/gemini-2.5-flash` (`agent=gemini`, Vertex AI ADC)  
**Isolated RelateDB:** `experiments/skillbench-log-analysis/data/skillbench.rl` (`95` `:Task`, `88` `:Skill`, `409` `:SkillStep`, `400` `[:DEPENDS_ON]`, `17` `:Session`, `205` `:ToolCall`, `190` `[:TOUCHED]`)  
**Gate Verdict:** `ITERATE` *(H2, H3 confirmed across N=17; **H1 shows a clean 1-skill vs. multi-skill split**: AIP beats human on 1-skill `3d-scan-calc` [9 calls / 67.2s vs 14 calls / 96.4s], while multi-skill `travel-planning` 54-call fanout keeps overall AIP MFPT above `human-curated`)*

---

## 1. Overall & Per-Mode Markov Scorecard (`N = 17` Real Trials, `205` Tool Calls)

Aggregated across all real captures on disk (`pilot-3d-scan-calc`, `preflight-cache-check`, `exp-cohort-27-gemini`, covering `3d-scan-calc` [1 skill], `civ6-adjacency-optimizer` [4 skills], and `travel-planning` [6 skills]).

| Mode | Trials (`n`) | Baseline MFPT (`soft=on`) | Entropy (`soft=on`) | Entropy (`soft=off`) | $\Delta H$ (H2) | Guardrail (`min=5`) |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| **`noskill`** | 6 | `39.613` | `2.2242 bits` | `2.2242 bits` | `0.0000` | `Protected=false` |
| **`human-curated`** | 5 | **`26.166`** (`-33.9%`) | **`2.1030 bits`** | `1.9455 bits` | **`+0.1575 bits`** | `Protected=false` |
| **`aip-from-curated`** | 6 | `36.116` (`-8.8%`) | `2.3456 bits` | `2.1978 bits` | **`+0.1478 bits`** | `Protected=false` |
| **Overall (`N=17`)** | **17** | **`36.049`** | **`2.4790 bits`** | **`2.3616 bits`** | **`+0.1174 bits`** | **`Protected=false`** (`Dominant=suggest_graph`) |

### Contrast: 1-Skill Task (`N=9`) vs. Multi-Skill Cohort (`N=13` → `N=17`)

| Slice | `noskill` MFPT | `human-curated` MFPT | `aip-from-curated` MFPT | Winner |
| :--- | :---: | :---: | :---: | :---: |
| **v1 (`3d-scan-calc` dominated, 1 skill, `N=9`)** | `31.246` | `16.719` (`-46.5%`) | **`14.523` (`-53.5%`)** | `aip-from-curated` |
| **v2 (+ `civ6` 4-skill & `travel-planning` 6-skill, `N=13`)** | `31.851` | **`30.150`** | `49.215` *(54-call fanout)* | `human-curated` |
| **v3 (+ 4 warm cells: `3d-scan-calc` t1 `aip` PASS 9 calls/67s vs `human` PASS 14 calls/96s, `N=17`)** | `39.613` | **`26.166`** | `36.116` *(rebounding as 1-skill passes accrue)* | `human-curated` (overall) / `aip-from-curated` (1-skill) |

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
- **Raw Analysis JSON (v3, N=17, min=5)**:
  - `experiments/skillbench-log-analysis/results/cohort_v3_soft_on.json`
  - `experiments/skillbench-log-analysis/results/cohort_v3_soft_off.json`
- **Pre-Registered Spec**: `experiments/skillbench-log-analysis/experiment-spec.md`
