# Pre-Registered Experiment Spec (Phase C): Schema-Bearing Backbone Contraction + Trap-Anchored Escape Edges

**Experiment ID:** `exp/skillbench-graph-optimization-phase-c`  
**Issue:** `#31` (stacked on `#29` / PR `#32`)  
**Branch / Worktree:** `issue-31-graph-optimization`  
**Status:** `PRE-REGISTERED` (locked prior to running live Phase C trials)

---

## 1. Motivation (From Phase A & Phase B Findings)

Phase A & Phase B established two sharp facts:
1. **`FullMFPT ≈ TraceMFPT × MeanSpokeDwell`**: `aip-from-curated` was *better* inside spokes (`6.61` vs `6.92`) than `human-curated`, but 51% worse overall (`52.95` vs `35.04`) purely due to **backbone fragmentation** (`TraceMFPT`: `7.30` vs `5.18`).
2. **Pointer-Only vs. Schema-Bearing Backbone**: A pointer-only router (`00-task-router`, Phase B) caused child-skill bypass and data hallucination on `gemini-2.5-flash` (`MFPT 56.8 → 98.6`), while `reduce.Trace` pinpointed `0.987–0.991` spoke retention traps (`write_file:error` from `gemini-cli`'s `"content must be a string"` bug, and `read_file:error` on `civ6`).

Phase C tests **Clique Contraction into a Single Schema-Bearing Backbone Skill** (merging all 6 `travel-planning` skills → 1 `travel-planning-backbone` skill; all 4 `civ6` skills → 1 `civ6-adjacency-backbone` skill, with all bundled `scripts/` + exact CLI flags inline) **plus Trap-Anchored Escape Edges** (`find . -maxdepth 3` entry step + Python `Path.write_text` bypassing `write_file:error`).

---

## 2. Experimental Setup

- **Control 1**: Flat `aip-from-curated` (`N=8`, `FullMFPT = 52.95`, `TraceMFPT = 7.30`, `travel-planning` = 54 calls, `0%` multi-skill pass rate).
- **Control 2**: Pointer-only `00-task-router` (Phase B, `N=3`, `MFPT = 98.60`, `0%` pass rate).
- **Treatment (`aip-backbone-contracted`)**:
  - `travel-planning`: 1 contracted skill (`travel-planning-backbone/SKILL.md`) containing all 6 `scripts/search_*.py` files + exact CLI flags/Python imports + `Path.write_text` escape edge.
  - `civ6-adjacency-optimizer`: 1 contracted skill (`civ6-adjacency-backbone/SKILL.md`) containing all 5 `scripts/*.py` (`explore_schema.py`, `hex_utils.py`, `placement_rules.py`, `adjacency_rules.py`, `optimize.py`) + `references/*.md` + `find . -maxdepth 3` and `Path.write_text` escape edges.
- **Cohort**: `2 multi-skill tasks × 2 trials = 4 live cells` (`google-vertex/gemini-2.5-flash`, `agent=gemini`, `--concurrency 2`, `caffeinate -i`, output `runs/exp-backbone-contracted-v1`).

---

## 3. Pre-Registered Hypotheses & Expected Ranges (H5–H7)

> **Commitment**: Null or disconfirmed results are valuable signal and will be reported verbatim.

### H5 — Schema-Bearing Contraction Cuts `TraceMFPT`, Calls & `FullMFPT`
- **Expected Range**:
  - `travel-planning` mean tool calls drop **$\ge 40\%$** vs. flat `aip-from-curated` (`54` → `≤ 32`).
  - Combined multi-skill `FullMFPT` drops **$\ge 35\%$** vs. flat `aip-from-curated` (`56.8` → `≤ 37.0`) and `TraceMFPT` drops below `5.0` (down from `7.30`).
- **Null / Disconfirmation**: If `FullMFPT` stays $> 45$ or tool calls remain $> 40$, then single-skill contraction triggers mega-node congestion (`passage-core` §4.1) or `gemini-2.5-flash` is bottlenecked by task reasoning rather than skill topology.

### H6 — Trap-Anchored Escape Edges Eliminate High-Retention File I/O Loops
- **Expected Range**:
  - `write_file:error` and `read_file:error` drop to **`≤ 1` hard error per trial** (down from `12` hard errors in Phase B `travel-planning t0`).
  - `MaxSpokeRetention` drops **below `0.90`** (down from `0.987–0.991`).
- **Null / Disconfirmation**: If `MaxSpokeRetention` stays `> 0.90`, the model ignores the `Path.write_text` escape rule and continues calling the broken `write_file` tool.

### H7 — Multi-Skill Pass Rate Flip
- **Expected Range**: At least **1 of 4** multi-skill trials achieves `PASS` (`reward == 1.0`, up from `0/12` across all previous multi-skill trials).
- **Null / Disconfirmation**: `0/4` passes indicates `gemini-2.5-flash` needs stronger domain reasoning or programmatic MCP enforcement beyond skill topology alone.
