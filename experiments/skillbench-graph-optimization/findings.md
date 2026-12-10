# Experiment Findings: Closed-Loop SkillBench Graph Optimization & Backbone-Spoke Topology Evaluation

**Experiment ID:** `exp/skillbench-graph-optimization`  
**Issue:** `#31` (stacked on `#29` / PR `#32`)  
**Branch / Worktree:** `issue-31-graph-optimization`  
**Pre-Registration Commit:** `59b83de` (`experiments/skillbench-graph-optimization/experiment-spec.md`)  
**Model:** `google-vertex/gemini-2.5-flash` (`agent=gemini`, Vertex AI ADC)  
**Gate Verdict:** `PIVOT` *(Backbone-spoke is **highly effective as an algebraic diagnostic** via `reduce.Trace`, but **harmful as a passive prompt-only router skill** on `gemini-2.5-flash` due to child-skill bypass & data hallucination)*

---

## 1. Phase A — Offline Schur Trace-Chain & Durable Hub Analysis (`N = 22` Trials, `319` Calls)

Using `internal/selfimprove.AnalyzeBackboneSpoke` (`github.com/stephen-mcelhose/markov/reduce.Trace` + `solve.MFPTToTarget` on the collapsed spoke kernel $(I - P_{BB})^{-1}\mathbf{1}$):

| Slice | `n` | Full MFPT | Backbone Trace MFPT ($P_S$) | Mean Spoke Dwell ($N\mathbf{1}$) | Max Spoke Retention | Algebraic Trap (`>0.85`) | Top Spoke Hotspot |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :--- |
| **Overall (`N=22`)** | 22 | `49.001` | **`7.345`** | `6.05` | `0.986` | **`true`** | `run_shell_command:error` (`dwell=7.80`, `ret=0.917`) |
| `3d-scan-calc` (1 skill) | 10 | — | — | `7.09` | `0.930` | `true` | `write_file:error` (`dwell=7.73`, `ret=0.912`) |
| `civ6-adjacency-optimizer` (4 skills) | 6 | — | — | `6.34` | **`0.991`** | **`true`** | `write_file:error` (`0.990`), `read_file:error` (`0.991`) |
| `travel-planning` (6 skills) | 6 | — | — | `5.37` | **`0.987`** | **`true`** | `read_file` (`0.982`), `run_shell_command:error` (`0.987`) |

### Durable Hub Filtering (`--hub-only`, `urn:skillbench:skill:*`)
- **All URNs**: `Dominant = suggest_graph`, `5` `[:SEE_ALSO]` suggestions (all `mesh-analysis -> scratch/data file` from verified `3d-scan-calc` runs).
- **Hub-Only URNs**: `Dominant` flipped to **`suggest_workflow`**, **`0`** `[:SEE_ALSO]` suggestions — because `optimize.go` learns `[:SEE_ALSO]` only from verified runs and multi-skill tasks had `0` passes.

---

## 2. Phase B — Live Closed-Loop Intervention (`aip-backbone-spoke`, `N = 3` Multi-Skill Trials, `68` Calls)

Injected synthesized `00-task-router/SKILL.md` into `travel-planning` (6 skills) and `civ6-adjacency-optimizer` (4 skills) via isolated `aip-from-instruction` overlay (`aip-from-curated` untouched).

| Metric | Flat `aip-from-curated` (`n=8`) | Treatment `aip-backbone-spoke` (`n=3`) | Delta |
| :--- | :---: | :---: | :---: |
| **Baseline MFPT** | `56.835` | **`98.603`** *(worse!)* | `+73.5%` |
| **Entropy Rate ($H$)** | `2.3646 bits` | **`2.1059 bits`** *(lower!)* | **`-0.2587 bits`** |
| **Dominant Strategy** | `suggest_graph` | `suggest_prompt` | shifted |
| **`civ6` Mean Spoke Dwell** | `6.34` (`ret=0.991`) | **`4.62`** (`ret=0.957`) | `-27.1%` |
| **`travel-planning` Mean Spoke Dwell** | `5.37` (`ret=0.987`) | **`14.16`** (`ret=0.990`) | **`+163.7%`** |

### Root-Cause Trajectory Diagnosis (Why the Passive Router Failed on `travel-planning`)
Inspecting `runs/exp-backbone-spoke-v1/cells/.../trajectory/acp_trajectory.jsonl` verbatim:
1. `gemini-2.5-flash` **did activate `00-task-router` FIRST** on both `civ6` and `travel-planning` (eliminating `civ6`'s blind `read_file` guessing loop!).
2. **Child-Skill Bypass & Data Hallucination**: Because `00-task-router` summarized the 6 child skills at a high level, `gemini-2.5-flash` **skipped activating `search-cities` and `search-driving-distance`** and instead wrote hardcoded placeholder Python code (`# Placeholder for search-driving-distance ... distances = {("Minneapolis", "Cleveland"): 700}`).
3. **Real Harness Tool Bug Surfaced**: The trace also caught an explicit `gemini-cli` error on `write_file`: `"Error checking existing file: content must be a string"`, which triggered `9` consecutive `write_file` retries and explains the `0.990` `write_file:error` trap seen in Phase A!

---

## 3. Pre-Registered Hypothesis Scoring (Verbatim)

| Hypothesis | Verdict | Evidence vs. Pre-Registered Threshold |
| :--- | :---: | :--- |
| **H1 — Algebraic Spoke Dwell & Trap Localization** | **PARTIALLY CONFIRMED** | Mean spoke dwell was flat across tasks (`5.37–7.09`), **disconfirming** the $2\times$ mean-dwell prediction, **but confirming** near-singular algebraic traps (`MaxRetention = 0.987–0.991`) on multi-skill tasks via `reduce.Trace`. |
| **H2 — Durable Hub Filtering in `MFPTDelta`** | **DISCONFIRMED (Null fired cleanly)** | `0` durable skill-to-skill shortcuts emitted (flipped `Dominant` from `suggest_graph → suggest_workflow`), proving flat `[:SEE_ALSO]` co-traversal cannot bootstrap failing multi-skill tasks. |
| **H3 — Realized Multi-Skill MFPT Reduction** | **DISCONFIRMED (Indirection / Bypass Tax)** | MFPT **worsened** (`56.8 → 98.6`) and `travel-planning` spoke dwell jumped `5.37 → 14.16` because the passive router caused `gemini-2.5-flash` to bypass child skills and hallucinate placeholder data. |
| **H4 — Realized Entropy Reduction** | **CONFIRMED** | Entropy dropped `-0.2587 bits` (`2.3646 → 2.1059 bits`, clearing `-0.15 bits`), showing routing constrained branching — even though it constrained the model into a hallucinated path. |

---

## 4. Answer to Core Question: Is Backbone-Spoke Appropriate?

1. **As an Algebraic Diagnostic Substrate (`reduce.Trace` + $N = (I - P_{BB})^{-1}$)**: **YES.** It compressed `49.0 → 7.35` backbone MFPT and pinpointed exact `0.987–0.991` spoke traps (`write_file:error`, `read_file:error`, `run_shell_command:error`).
2. **As a Passive Markdown Router Skill (`00-task-router/SKILL.md`) for Flash-Tier Models**: **NO.** A high-level prompt router induces **child-skill bypass** (the model thinks it already knows enough and hallucinates spoke data).
3. **Recommended Next Architecture (for `markov-oracle` & `passage-core`)**:
   - **Enforced Symbolic Backbone** (tool/MCP-enforced state transitions where the router programmatically returns child schemas rather than asking the LLM to activate them), **OR**
   - **Macro-Skill Consolidation** (merging 4–6 sibling skills into 1–2 schema-bearing macro-skills to replicate `3d-scan-calc`'s 1-skill AIP win without router indirection).

---

## 5. Reproducible Artifacts
- `internal/selfimprove/backbone.go` & `internal/selfimprove/backbone_test.go` (`AnalyzeBackboneSpoke`, `SkillBenchDurableHubURNPattern`)
- `cmd/skillbench-ingest/main.go` (`--backbone`, `--hub-only` flags)
- `experiments/skillbench-graph-optimization/skills/{travel-planning,civ6-adjacency-optimizer}/00-task-router/SKILL.md`
- `experiments/skillbench-graph-optimization/results/{phase_a_all_urns,phase_a_hub_only,phase_b_backbone_spoke}.json`
- `experiments/skillbench-graph-optimization/data/skillbench_opt.rl`
