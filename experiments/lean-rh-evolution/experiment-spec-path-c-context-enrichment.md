# Experiment Spec — Path C: Docker Full-Corpus Oracle + Context Enrichment (ADR 0004 / Issue #67)

**Experiment ID:** `exp-path-c-context-enrichment`  
**Status:** PRE-REGISTERED (Zero LLM calls executed)  
**Target System:** `internal/leandag/` + `internal/leanbench/docker/` (unblocking automated agent verification on all 2,209 modules of `riemann-hypothesis`)  
**Single Knob:** Providing full project `.olean` search path (`LEAN_PATH` with `TauCeti` + `riemann-hypothesis` cache mounted read-only into Docker) + graph-guided scoped header synthesis (`import`, `open`, `variable`) vs. bare Mathlib-only oracle  
**Controlled Invariants:** Non-root Docker (`--network none --read-only --cap-drop ALL`, zero host `$HOME`/`.env` mounts), CoW RelateDB, `temperature=0.0`.

---

## 1. Core Hypothesis & Operational Gate

Clusters 4–8 (and all of `src/New/OneLift/`) failed baseline verification in Scale 4 **not** because the math is un-compactable, but because the Docker oracle only carries `Mathlib` `.olean`s (missing `TauCeti` + `riemann-hypothesis` compiled `.olean`s) and suite items strip file-level `import`/`open`/`variable` scope. Mounting the project's prebuilt `.olean` cache read-only into the fail-closed Docker oracle and enriching suite headers from `lean_dag.rl` will raise baseline compilation across Clusters 4–8 from **0% to $\ge 85\%$**, unlocking autonomous evolution over the entire 490k-LOC corpus.

**Operational Gate:**
- Fail-closed security invariants 100% preserved (`--network none --read-only --cap-drop ALL`, zero host credential mounts).
- Zero host execution of upstream `scripts/*.py` or untrusted binaries (official `.olean` artifacts only, fetched/mounted inside container or verified read-only).

---

## 2. Evaluation Matrix

| Test Cohort | Items | Baseline (Current Mathlib-Only Oracle) | Target (Full-Corpus Oracle + Enriched Headers) |
| :--- | :---: | :---: | :---: |
| Cluster 4 (`Congruences_FirstOrder`) | 6 | 0 / 6 (0%) | $\ge 5 / 6$ |
| Cluster 5 (`Determinant_Exchange`) | 6 | 0 / 6 (0%) | $\ge 5 / 6$ |
| `OneLift` Path A Targets (`A1..A5`) | 5 | 0 / 5 (0%) | **5 / 5 (100%)** |
| Path B Hub Targets (`B1..B5`) | 5 | 0 / 5 (0%) | **5 / 5 (100%)** |

---

## 3. Matched-Effort Arms

- **Arm A (Current):** Bare `markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib` + raw extracted signature from `cluster.go`.
- **Arm B (Full-Corpus Enriched Oracle):** Container with `riemann-hypothesis` + `TauCeti` `.olean`s mounted `:ro` + `internal/leandag/enrich.go` synthesizing exact file-level `import`/`open`/`variable` preamble (or checking in-place module overrides).

---

## 4. Expected Ranges & Falsification Bar

- **H1 (Baseline Compilation Unlock):** Baseline kernel verification across the 22-item matrix rises from **0% to $\ge 85\%$** (19/22 items compile with exact `Expr.size` extracted).
  - *Falsification:* Baseline compilation $< 60\%$ after enrichment.
- **H2 (Latency Bound):** Single-theorem kernel check latency inside the full-corpus Docker oracle stays **$\le 20\text{s}$** median (fast enough for 6-turn agent loops).
  - *Falsification:* Median check latency $> 60\text{s}$ (making multi-turn evolution impractical).
- **H3 (Security Invariant Preservation):** `docker` args audit confirms `--network none --read-only --cap-drop ALL` and zero host secret mounts.
  - *Falsification:* Any relaxation of container isolation.

**Verbatim Commitment:** All null, failing, or disconfirmed results will be reported verbatim in `findings.md`.
