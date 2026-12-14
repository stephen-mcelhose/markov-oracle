# Pre-Registered Experiment Spec: Post-MVP Knowledge Graph Optimization Dominance (`gemini-3.7-flash`)

**Experiment ID:** `exp/post-mvp-graph-dominance`  
**Issue:** `#34` (stacked on `#31` / PR `#33` and `#29` / PR `#32`)  
**Branch / Worktree:** `issue-34-post-mvp-falsification`  
**Model:** `google-vertex/gemini-3.7-flash` (`GOOGLE_CLOUD_LOCATION=global`, `agent=gemini`, Vertex AI ADC)  
**Status:** `PRE-REGISTERED` (locked prior to running Stage 1 or Stage 2 trials)

---

## 1. Core Hypothesis Under Test

> **"Once a `<thing>` crosses the Minimal Viable Product (MVP) boundary, knowledge graph optimization (`suggest_graph`: schema-bearing contraction + `[:SEE_ALSO]` edge mutations) dominates over `suggest_tool`, `suggest_prompt`, and `suggest_workflow` on realized MFPT reduction."**

---

## 2. Operational Definition of MVP

A `<thing>` (task + skill pack + agent) has crossed the **MVP boundary** iff all 3 hold:
1. **Functional Viability**: $p_{\text{pass}} \ge 0.70$
2. **No Broken-Tool Black Holes**: $\max_{e \in \text{error spokes}} \text{Retention}(e) < 0.85$ (well-conditioned `reduce.Trace`)
3. **Non-Trivial Routing Surface**: `TraceMFPT > 2.0` across $> 1$ durable entity/hub

---

## 3. Two-Stage Experimental Design

### Stage 1 — MVP Qualification (`gemini-3.7-flash` Baseline)
- **Matrix**: `3 tasks (3d-scan-calc [1 skill], civ6-adjacency-optimizer [4 skills], travel-planning [6 skills]) × 1 baseline mode (aip-from-curated) × 3 trials = 9 cells` (`--concurrency 2`, `caffeinate -i`, output `runs/exp-37flash-mvp-qual`).
- **Purpose**: Measure baseline $p_{\text{pass}}$, `FullMFPT`, `TraceMFPT`, `MeanSpokeDwell`, and `MaxErrorRetention` to classify each task as **Pre-MVP** or **Post-MVP**.

### Stage 2 — Matched-Effort Intervention A/B/C (On Qualifying Tasks)
On tasks crossing MVP (or contrasting Pre-MVP vs. Post-MVP), apply matched-effort interventions:
- **Arm A (`suggest_graph`)**: Schema-bearing contraction + `[:SEE_ALSO]` shortcuts from `skillbench.rl`.
- **Arm B (`suggest_tool`)**: Tool-level fix / CLI batching wrapper.
- **Arm C (`suggest_prompt`)**: Targeted system/workflow guidance.

---

## 4. Pre-Registered Hypotheses & Falsification Bar

- **H1 (Model Capability Unlocks Post-MVP)**: `gemini-3.7-flash` achieves $p_{\text{pass}} \ge 0.70$ on $\ge 2/3$ tasks (up from `1/3` on `gemini-2.5-flash`), unlocking at least 1 multi-skill Post-MVP task (`civ6` or `travel-planning`).
- **H2 (Pre-MVP Regime)**: On any task remaining Pre-MVP ($p_{\text{pass}} < 0.70$ or error `ret ≥ 0.85`), `suggest_tool` or `suggest_workflow` delivers larger realized lift than `suggest_graph`.
- **H3 (Post-MVP Graph Dominance)**: On Post-MVP tasks ($p_{\text{pass}} \ge 0.70$, error `ret < 0.85`, `TraceMFPT > 2.0`), Arm A (`suggest_graph`) delivers the largest realized $-\Delta \text{MFPT}$ ($\ge 10\%$ reduction) without degrading $p_{\text{pass}}$.
- **Explicit Falsification Criterion**: The original `markov-oracle` hypothesis is **FALSIFIED** if, on Post-MVP tasks, Arm B (`suggest_tool`) or Arm C (`suggest_prompt`) beats Arm A (`suggest_graph`) on realized $-\Delta\text{MFPT}$ on $\ge 2/3$ tasks, OR if Arm A yields $< 10\%$ realized MFPT reduction.
