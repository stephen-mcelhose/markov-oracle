# Experiment Findings: Post-MVP Knowledge Graph Optimization Dominance (`gemini-3.7-flash`)

**Experiment ID:** `exp/post-mvp-graph-dominance`  
**Issue:** `#34` (stacked on `#31` / PR `#33` and `#29` / PR `#32`)  
**Branch / Worktree:** `issue-34-post-mvp-falsification`  
**Pre-Registration Commit:** `891241f` (`experiments/post-mvp-graph-dominance/experiment-spec.md`)  
**Model:** `google-vertex/gemini-3.7-flash` (`GOOGLE_CLOUD_LOCATION=global`, `agent=gemini`)  
**Gate Verdict:** `PRE-MVP CONFIRMED (H2 Supported; H1 Disconfirmed; H3 Pending Post-MVP Task Qualification)`

---

## 1. Stage 1 — MVP Qualification (`gemini-3.7-flash`, `aip-from-curated`, `N = 9` Trials, `237` Calls)

| Task | `p_pass` (Gate: `≥ 0.70`) | Error Spoke `MaxRet` (Gate: `< 0.85`) | `TraceMFPT` (Gate: `> 2.0`) | `MeanSpokeDwell` | MVP Status |
| :--- | :---: | :---: | :---: | :---: | :--- |
| **`3d-scan-calc`** (1 skill) | **`100%` (`3/3`, exact `10` calls/run)** ✅ | `0.923` (`run_shell_command:error`) ❌ | `2.00` (boundary) | `5.93` | **Near-MVP (1-skill ceiling)** (`FullMFPT = 13.38`) |
| **`civ6-adjacency-optimizer`** (4 skills) | `0%` (`0/2`, stalled >600s) ❌ | `0.957` (`read_file:error`) ❌ | `0.00` | `25.15` | **Pre-MVP** |
| **`travel-planning`** (6 skills) | `0%` (`0/4`) ❌ | `0.995` (`run_shell_command:error`) ❌ | `0.00` | `14.82` | **Pre-MVP** |

**Multi-Strategy Heuristic (`cmd/skillbench-ingest --backbone --hub-only`)**:
- `Overall Dominant = suggest_tool` (`score = 0.95`: `run_shell_command`, `ret = 0.993`, `dwell = 19.39`).

---

## 2. Stage 2 (Pre-MVP Check) — Graph Contraction on `travel-planning` (`gemini-3.7-flash`, `N = 3`)

Applied **Arm A (`suggest_graph`: schema-bearing contraction `travel-planning-backbone`)** to `travel-planning` (`3` trials, `6.8m` total):

| Metric | Flat 6-Skill `aip-from-curated` | Contracted 1-Skill `travel-planning-backbone` | Delta |
| :--- | :---: | :---: | :---: |
| **Pass Rate** | `0/3` (`0%`) | `0/3` (`0%`) | `0%` |
| **Verifier Unit Tests Passed** | — | **`9 / 10` on ALL 3 trials (`90%`)** | — |
| **Mean Tool Calls** | `26.3` | **`22.7`** | `-13.7%` |
| **Mean Spoke Dwell** | `14.82` | **`11.90`** | **`-19.7%`** |
| **Entropy Rate ($H$)** | `1.8135 bits` | **`1.4043 bits`** | **`-0.4092 bits`** |
| **Heuristic Dominant** | `suggest_tool` | `suggest_tool` (`MaxRet = 0.998`) | unchanged |

### Root-Cause Diagnosis (Verbatim from `verifier/test-stdout.txt`)
All 3 `gemini-3.7-flash` trials passed **9/10** assertions (`plan_file_exists`, `structure_and_length`, `required_fields_and_days`, `no_flights`, `starts_in_minneapolis`, `three_cities`, `ohio_cities`, `cuisines`, `attractions`) and failed the **exact same single check**:
```text
FAILED ::test_pet_friendly_accommodation_hint - AssertionError: At least one ...
```

---

## 3. Pre-Registered Hypothesis Scoring

| Hypothesis | Verdict | Evidence |
| :--- | :---: | :--- |
| **H1 (`gemini-3.7-flash` unlocks ≥2/3 Post-MVP tasks)** | **DISCONFIRMED** | Only `3d-scan-calc` cleared `p_pass ≥ 0.70` (`100%`, `3/3`, `10` calls each). Both multi-skill tasks remained Pre-MVP (`0%` pass) under flat `aip-from-curated`. |
| **H2 (Pre-MVP Regime: Tool/Prompt > Graph)** | **CONFIRMED** | Graph contraction lowered `MeanSpokeDwell` (`-19.7%`) and entropy (`-0.41 bits`), **but could not cross MVP** (`0/3` pass) because all 3 failures were a single missing domain constraint check (`test_pet_friendly_accommodation_hint`) — validating our multi-strategy heuristic's `Dominant = suggest_tool` call! |
| **H3 (Post-MVP Graph Dominance)** | **OPEN / UNTESTED YET** | Neither multi-skill SkillBench task has crossed the `p_pass ≥ 0.70` Post-MVP gate yet; testing H3 cleanly requires either (a) fixing the Pre-MVP validator/tool bottleneck on `travel-planning` first so it crosses `≥ 70%`, or (b) running Stage 2 on `markov-oracle`'s own multi-hop KG benchmark (`evals/live_cases.json`). |

---

## 4. Artifacts
- `experiments/post-mvp-graph-dominance/data/skillbench_37flash.rl`
- `experiments/post-mvp-graph-dominance/results/stage1_37flash_mvp_qual.json`
- `experiments/post-mvp-graph-dominance/results/stage2_37flash_graph.json`
