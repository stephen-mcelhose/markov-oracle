# Experiment Plan: SkillBench Structured Log Ingestion & Markov MFPT Analysis

**Issue:** `#29` (`Test Data: SkillsBench`)  
**Branch / Worktree:** `.worktrees/issue-29-skillbench-logs`  
**Status:** Task 1 Complete — Pilot Logs Captured & Analyzed (Awaiting Check-In before Task 2)

---

## 1. Empirical Findings from Task 1 Pilot Capture

Pilot run: `3d-scan-calc` × `google-vertex/gemini-2.5-flash` (`agent=gemini`, `trials=1`, `concurrency=1`, `elapsed=10.8m`, `runs/pilot-3d-scan-calc`).

| Mode | Status | Reward | Tool Calls | Wall Clock (s) | First 3 Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :--- |
| `noskill` | `error` (`rc=137`) | `null` | `4` | `170.7` | `list_directory -> read_file -> update_topic -> run_shell_command` |
| `human-curated` | `pass` | `1.00` | `14` | `262.1` | `activate_skill(mesh-analysis) -> update_topic -> read_file -> ...` |
| `aip-from-curated` | `error` (`rc=137`) | `null` | `5` | `210.4` | `activate_skill(mesh-analysis) -> update_topic -> run_shell_command` |

### Key Data-Shape Discoveries (Changes How We Design Tasks 2–4)
1. **Authoritative trajectory file is `trajectory/acp_trajectory.jsonl`**:
   - Completed trials write both `agent/acp_trajectory.jsonl` and `trajectory/acp_trajectory.jsonl` (identical).
   - Partial/crashed trials (`partial_trajectory: true`) write **only** `trajectory/acp_trajectory.jsonl`.
   - Ingesting recursively without anchoring on `trajectory/acp_trajectory.jsonl` would double-count completed trials.
2. **Actual ACP event schema differs from README assumptions**:
   - Event `type` values are `user_message`, `agent_thought`, `tool_call`, `agent_message` (there is no separate `tool_result` event; results live inside `tool_call.content[].content.text`).
   - `tool_call_id` encodes both tool name and Unix-ms timestamp (`<tool_name>__<tool_name>_<unix_ms>_<seq>`).
   - `tool_call.kind` already provides a clean channel taxonomy: `think`, `read`, `edit`, `execute`, `search`, `other` (with `activate_skill` under `other` — easily elevated to `skill` / KG channel).
3. **Hard vs. soft tool failures**:
   - Hard tool failures appear explicitly as `status: "failed"` (e.g., `human-curated` hit 2 consecutive `write_file (kind=edit, status=failed)` errors at steps 10–11, then recovered via `update_topic -> run_shell_command -> run_shell_command` -> `PASS`).
   - Soft shell errors (`run_shell_command`) still report `status: "completed"` even when stderr contains `syntax error` / `Traceback` / non-zero exit output — our adapter should detect soft failures in `content` text so retry/error loops aren't masked in the Markov kernel.
4. **Operational finding (`rc=137` SIGKILL)**:
   - Both `noskill` and `aip-from-curated` hit `rc=137` during `run_shell_command` / `gemini-cli` execution (likely container/Node memory pressure or OOM kill). Before running a larger 15–30 trial cohort, we should diagnose the exact trigger of `rc=137` (e.g., `NODE_OPTIONS=--max-old-space-size=2048` or `scan_data.stl` memory spike).

---

## 2. Hypotheses to Test Once Logs Are Ingested into RelateDB

### H1 — Skill Activation Eliminates Discovery Excursion Steps (Lower Early-Phase MFPT)
- **Hypothesis:** Trajectories that invoke `activate_skill` (`human-curated`, `aip-from-curated`) transition directly from `start -> skill:activate -> execute` and skip the `list_directory / search` exploration loop observed in `noskill`, reducing Mean First-Passage Time (`solve.MFPTToTarget`) to `terminal:pass` by ≥ 20% on multi-trial cohorts ($N \ge 10$ per mode).
- **Test:** Ingest a 3-task × 3-mode × 3-trial cohort (`N = 27` trials: `3d-scan-calc`, `travel-planning`, `civ6-adjacency-optimizer`) into RelateDB (`data/skillbench.rl`), compute per-mode `BaselineMFPT` and `EntropyRateBits` via `internal/selfimprove`.

### H2 — Soft-Error Detection Exposes Hidden Retry Traps in the Markov Kernel
- **Hypothesis:** Classifying `run_shell_command` outputs with stderr/traceback/syntax-error signatures as `StatusError` (`run_shell_command:error`) instead of trusting `status == "completed"` increases measured transition entropy and surfaces `suggest_prompt` / `suggest_tool` recommendations that would otherwise be invisible.
- **Test:** Run `selfimprove.AnalyzeTrajectoriesWithOptions` twice on the same RelateDB snapshot — raw ACP `status` vs. soft-error-enriched `status` — and compare `EntropyRateBits`, `BaselineMFPT`, and `RankedImprovements`.

### H3 — Channel-Separated (KG/Skill vs. Tool) Transitions Support Dual-Strategy Analysis
- **Hypothesis:** Tagging each `ToolCall` with its `kind`/channel (`skill`, `think`, `read`, `edit`, `execute`, `search`) and `[:TOUCHED]` URN (`urn:skillbench:skill:<name>`, `urn:skillbench:file:<path>`) in RelateDB enables Schur trace collapse (`reduce.Trace`) over hidden `execute`/`edit` excursions, producing a compact hub-level Markov chain over `{start, skill:*, think, terminal:pass, terminal:fail, terminal:error}`.
- **Test:** Load trajectories from RelateDB via `graph.LoadTrajectories(db)` and verify `MFPTDelta` + `ExportTopologyMermaidWithOptions` produce coherent, non-degenerate hub topologies with zero dropped `[:TOUCHED]` edges.

---

## 3. Proposed Refinement to Tasks 2–5

Based on Task 1's actual data:
- **Task 2 (Parser -> `provenance.SessionTrajectory`)**: Anchor strictly on `trajectory/acp_trajectory.jsonl` + `result.json` + `verifier/reward.txt`; parse `tool_call_id` timestamps, `kind` channels, `activate_skill` URNs (`urn:skillbench:skill:<name>`), file URNs (`urn:skillbench:file:<path>`), and soft shell-error detection.
- **Task 3 (RelateDB Adapter `internal/graph/skillbench.go`)**: Seed `:Task`, `:Skill`, `:SkillStep`, `:Artifact` nodes + `MERGE` `[:TOUCHED]` targets + persist `reward`/`mode`/`model`/`error_kind` on `:Session`.
- **Task 4 (`internal/selfimprove` + `cmd/skillbench-ingest`)**: Generalize URN validation (`AnalyzeOptions.URNPattern`) + `<tool>:error` state splitting; add Cobra CLI to ingest runs into `data/skillbench.rl` and print per-mode MFPT / Entropy / 4-strategy comparison.
- **Task 5 (Cohort Capture & Hypothesis Evaluation)**: Fix `rc=137` root cause, capture a 3-task × 3-mode × 3-trial cohort (`27` trials), ingest into RelateDB, test H1–H3, and record results in `experiments/skillbench-log-analysis/findings.md`.
