# Experiment Findings: SkillBench Structured Log Ingestion & Markov MFPT Analysis (v1 — N=9 Cohort)

**Experiment ID:** `exp/skillbench-log-analysis`  
**Issue:** `#29` (`Test Data: SkillsBench`)  
**Branch / Worktree:** `issue-29-skillbench-logs`  
**Pre-Registration Commit:** `463b920` (`experiments/skillbench-log-analysis/experiment-spec.md`)  
**Model:** `google-vertex/gemini-2.5-flash` (`agent=gemini`, Vertex AI ADC)  
**Isolated RelateDB:** `experiments/skillbench-log-analysis/data/skillbench.rl` (`95` `:Task`, `88` `:Skill`, `409` `:SkillStep`, `400` `[:DEPENDS_ON]`, `9` `:Session`, `65` `:ToolCall`, `84` `[:TOUCHED]`)  
**Gate Verdict:** `ITERATE` *(H1 MFPT, H2, H3, H4 confirmed on N=9 real trials; 2 real-data optimizer/parser quirks surfaced; full N=27 cohort pending clean non-sleep run)*

---

## 1. Cohort Summary (N = 9 Real Trials, n = 3 per Mode)

Aggregated across all real captures on disk (`pilot-3d-scan-calc`, `preflight-cache-check`, `exp-cohort-27-gemini`, covering `3d-scan-calc` and `civ6-adjacency-optimizer`, anchored strictly on `trajectory/acp_trajectory.jsonl` with zero double-counting).

| Mode | Trials (`n`) | Pass (`reward=1.0`) | Baseline MFPT (`--soft-errors=true`) | Entropy Rate (`--soft-errors=true`) | Entropy Rate (`--soft-errors=false`) | Entropy Delta ($\Delta H$) | Dominant Strategy |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :--- |
| **`noskill`** | 3 | `0/3 (0.0%)` | `31.246` | `2.1327 bits` | `2.1327 bits` | `0.0000` | `suggest_workflow` (`0.260`) |
| **`human-curated`** | 3 | `2/3 (66.7%)` | `16.719` (`-46.5%`) | `2.2354 bits` | `2.0640 bits` | **`+0.1714 bits`** | `suggest_graph` (`0.980`) |
| **`aip-from-curated`** | 3 | `1/3 (33.3%)*` | **`14.523` (`-53.5%`)** | `2.0190 bits` | `2.0194 bits` | `-0.0004 bits` | `suggest_graph` (`0.880`) |
| **Overall** | **9** | **`3/9 (33.3%)`** | **`20.163`** | **`2.3727 bits`** | **`2.2517 bits`** | **`+0.1210 bits`** | **`suggest_graph` (`0.980`)** |

*\*`aip-from-curated` had 1 clean pass (`reward=1.0`, 11 tool calls), 1 `rc=137` partial (5 calls, 0 errors), and 1 timeout during host Mac sleep (0 calls).*

---

## 2. Pre-Registered Hypothesis Scoring (No Post-Hoc Fitting)

| Hypothesis | Verdict | Evidence vs. Pre-Registered Threshold |
| :--- | :---: | :--- |
| **H1 — Mode Ordering (MFPT & Pass Rate)** | **PARTIALLY CONFIRMED** | **MFPT ordering confirmed**: `aip-from-curated (14.523) < human-curated (16.719) << noskill (31.246)` (`-53.5%`, clearing `≤ 0.85×`). **Pass rate NOT confirmed at `n=3`**: `human-curated` (`2/3`) > `aip-from-curated` (`1/3`, impacted by sleep timeout + `rc=137`) > `noskill` (`0/3`). |
| **H2 — Hidden Soft-Error Exposure** | **CONFIRMED** | **14/65 (21.5%)** tool calls were hidden soft errors masked as ACP `status="completed"` (clears `≥ 15%`). Overall $\Delta H = +0.1210\text{ bits}$ (clears `≥ +0.10 bits`). `human-curated` jumped `+0.1714 bits` while `aip-from-curated` stayed flat (`-0.0004 bits`). |
| **H3 — Entity-Graph Shortcut Discovery** | **CONFIRMED** *(with artifact-noise caveat)* | `84/84` (`100%`) `[:TOUCHED]` edges persisted in `skillbench.rl`. `selfimprove` emitted **5** valid `[:SEE_ALSO]` shortcuts on `urn:skillbench:*` (`MFPTDelta` `1.98–10.50`). On `aip-from-curated`, top shortcuts (`mesh_tool.py -> mass_report.json`, `scan_data.stl -> material_density_table.md`) aligned directly with the AIP DAG. |
| **H4 — Strategy Discrimination** | **CONFIRMED** *(with template bug surfaced)* | `DominantStrategy` shifted cleanly: `noskill` → `suggest_workflow (0.260)` vs. `human-curated` / `aip-from-curated` → `suggest_graph (0.980 / 0.880)`. |

---

## 3. Unexpected Real-Data Findings (Why Running Real Logs Paid Off)

1. **Optimizer Workflow Text Bug Exposed (`internal/selfimprove`)**:
   - On `noskill` (`0` passes), `selfimprove` emitted: `Workflow Shift: Prioritize write_file:error Transitions` and `Prioritize read_file:error Transitions`.
   - Root cause: under Dirichlet smoothing, perturbing outgoing edges from `:error` states reduces MFPT to `terminal:pass`, and the prose template blindly formats `"Prioritize <state> Transitions"` without checking whether `<state>` is a failure/error state (should say `"Recover faster from <state>"` or classify as `suggest_tool`/`suggest_prompt`).
2. **Ephemeral Scratch Files & Dot-Dir Noise in Entity URNs (`internal/provenance`)**:
   - `reUnixPathToken` matched `/root/.agents` as a file URN (`urn:skillbench:file:root/.agents`) and `human-curated` generated high-support shortcuts into a one-off scratch script (`urn:skillbench:file:root/calculate_mass.py`, `delta=10.50`).
   - Actionable insight for both `markov-oracle` and `passage-core`: distinguish durable **knowledge/skill hubs** (`:Skill`, `:SkillStep`, task inputs) from ephemeral **scratch artifacts** when computing `[:SEE_ALSO]` graph reorganizations.
3. **Container Caching Speedup Verified**:
   - Mounting named Docker volume `benchflow_opt_cache:/opt/benchflow` cut per-cell Node + `@google/gemini-cli` install from `~240s` to `~1s` (`v22.14.0` / `10.9.2` cache hit).
   - Adding `NODE_OPTIONS=--max-old-space-size=2048` enabled clean `aip-from-curated` `pass=1.0` completion without `rc=137`.

---

## 4. Reproducible Artifacts
- **Isolated RelateDB**: `experiments/skillbench-log-analysis/data/skillbench.rl`
- **Raw Analysis JSON (soft errors ON)**: `experiments/skillbench-log-analysis/results/cohort_v1_soft_on.json`
- **Raw Analysis JSON (soft errors OFF)**: `experiments/skillbench-log-analysis/results/cohort_v1_soft_off.json`
- **Pre-Registered Spec**: `experiments/skillbench-log-analysis/experiment-spec.md`
