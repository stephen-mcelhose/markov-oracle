# Pre-Registered Experiment Spec: 7-Tool Ops Agent Testbed (Drain3 + 150-Node RelateDB KG)

**Experiment ID:** `exp/seven-tool-ops`  
**Issue:** `#36` (stacked on `#31` / PR `#33`)  
**Branch / Worktree:** `issue-36-seven-tool-ops`  
**Model:** `google-vertex/gemini-3.7-flash` (`GOOGLE_CLOUD_LOCATION=global`, Vertex AI ADC)  
**Status:** `PRE-REGISTERED` (locked prior to implementation or trials)

---

## 1. Core Hypothesis Under Test

> **Once an operational agent system crosses the MVP boundary ($p_{\text{pass}} \ge 0.70$, error spoke $\text{Retention} < 0.85$, `TraceMFPT > 3.0`) on a shared 150-node knowledge graph too large to collapse into one static prompt, knowledge graph optimization (`suggest_graph`: `[:SEE_ALSO]` + schema-bearing contraction) dominates over `suggest_tool` and `suggest_prompt` on realized $-\Delta\text{MFPT}$.**

---

## 2. System Architecture (`internal/opsbench`)

### 7 Operational Tools (+ KG Traversal)
1. `get_logs(service, start_time, end_time, level, cursor)` — time-range log retrieval + pagination.
2. `analyze_logs(log_batch_id, mode, pattern, bucket_minutes)` — 3 operational modes:
   - `drain`: Drain3-style online log-template mining (masks UUIDs, IPs, numbers, timestamps into `<*>`) emitting `urn:ops:template:<id>` clusters + counts + first/last timestamps.
   - `time_bucket`: error-rate spike & incident onset detection across time buckets.
   - `regex`: targeted pattern extraction.
3. `get_trace(trace_id)` — distributed span tree with latencies & error flags.
4. `analyze_trace(trace_id)` — critical-path bottleneck & root-cause `:Service`/`:CodeModule` localization.
5. `change_code_artifact(module_urn, patch_key, patch_value)` — isolated sandbox code/config edit returning `diff_id`.
6. `review_code_artifact(diff_id)` — deterministic unit-test + rubric invariant verification (`approved: true/false`).
7. `deploy_artifact(diff_id, env)` — staged rollout + live health verification (**Target: `deploy:verified`**).
8. `traverse_ops_graph(urn, depth)` — RelateDB neighborhood traversal over the shared 150-node KG.

### ~150-Node Shared RelateDB Knowledge Graph
- `20` `:Service` nodes (`[:CALLS]` multi-hop DAG, 3–4 hops deep)
- `60` `:CodeModule` / `:Config` nodes (`[:OWNED_BY]` `:Service`)
- `40` `:LogTemplate` / `:ErrorSignature` nodes (`[:OBSERVED_ON]` symptom service, *not* directly linked to downstream root-cause module)
- `30` `:Runbook` / `:Postmortem` nodes (realistic 4–6 hop static indirection)

---

## 3. Experimental Arms & Falsification Criteria

### Stage 1 — Pre-MVP vs. Post-MVP Regime Validation (`N = 10` incidents per arm)
- **Pre-MVP Control**: Injected tool friction (`analyze_logs` strict mode/pagination errors + `change_code_artifact` schema friction) targeting $p_{\text{pass}} < 0.70$ and error spoke $\text{Retention} \ge 0.85$.
- **Post-MVP Control**: Clean 7-tool interface targeting $p_{\text{pass}} \ge 0.70$, error spoke $\text{Retention} < 0.85$, `TraceMFPT > 3.0`.

### Stage 2 — Post-MVP Matched-Effort A/B/C (`N = 15` incidents per arm)
- **Arm A (`suggest_graph`)**: Apply learned `solve.MFPTDelta` `[:SEE_ALSO]` shortcuts (`LogTemplate -[:SEE_ALSO]-> CodeModule`) + schema-bearing runbook-module contraction in RelateDB.
- **Arm B (`suggest_tool`)**: Tool batching (`get_and_analyze_logs`, `get_and_analyze_trace`).
- **Arm C (`suggest_prompt`)**: Explicit service-topology & workflow routing hints in system prompt.

### Pre-Registered Hypotheses (H1–H3)
- **H1 (Pre-MVP)**: `suggest_tool` yields larger realized lift than `suggest_graph` when tool friction is active ($p_{\text{pass}} < 0.70$, error `ret ≥ 0.85`).
- **H2 (Post-MVP Crossing)**: Clean 7-tool setup crosses MVP ($p_{\text{pass}} \ge 0.70$, error `ret < 0.85`, `TraceMFPT > 3.0`) on `gemini-3.7-flash`.
- **H3 (Post-MVP Graph Dominance)**: In Post-MVP, Arm A (`suggest_graph`) beats both Arm B (`suggest_tool`) and Arm C (`suggest_prompt`) on realized $-\Delta\text{MFPT}$ with $\ge 10\%$ reduction and no pass-rate drop.
- **Explicit Falsification Bar**: H3 is **FALSIFIED** if Arm B (`suggest_tool`) or Arm C (`suggest_prompt`) beats Arm A (`suggest_graph`) on realized $-\Delta\text{MFPT}$, or if Arm A achieves $< 10\%$ MFPT reduction.
