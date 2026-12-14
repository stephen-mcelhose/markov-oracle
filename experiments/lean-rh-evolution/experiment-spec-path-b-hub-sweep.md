# Experiment Spec — Path B: Systematic High-Fan-In Low-Level Hub Sweep

**Experiment ID:** `exp-path-b-hub-sweep`  
**Status:** PRE-REGISTERED (Zero LLM calls executed)  
**Target Corpus:** `leanprover-community/riemann-hypothesis` (Top high-`in_degree` hubs ranked by `proof_lines * in_degree` in `lean_dag.rl`)  
**Single Knob:** Surgical in-place proof-term compaction on high-fan-in hubs (eliminating tactic-mode overhead, wrapper closures, and redundant `simp`/`rw` chains)  
**Controlled Invariants:** `gemini-3.7-flash` (`GOOGLE_CLOUD_LOCATION=global`, `temperature=0.0`), 0 `sorry`, standard axioms `{propext, Quot.sound, Classical.choice}`, 100% invariant public signatures, verified by upstream `lake build` CI.

---

## 1. Core Hypothesis & Operational Gate

Targeting the highest-`in_degree` low-level lemmas (15–33 LOC, `in_degree` 8–13) yields the highest ratio of **verified compiler/readability win per unit of engineering effort**, producing small (`extra small` / `small`) upstream PRs that pass `lake build` CI in under 3 minutes and eliminate elaboration overhead at core DAG hubs.

**Operational Gate (Upstream-Ready):**
- 100% of PRs pass upstream `leanprover-community/riemann-hypothesis` GitHub Actions (`lake build`, `Comparator`, `inbox`, `pr-summary`).
- 0 `sorry`, standard axioms only, zero API signature changes.

---

## 2. Target Corpus Matrix (Ranked by `in_degree` & Hotspot Score)

| ID | Target Declaration | File | Lines / Tactics | `in_degree` | Score |
| :--- | :--- | :--- | :---: | :---: | :---: |
| `B1` | `New.Floors.IntegralPlace.IsLargeLatticeData.isCut_besselVector` | `New/Spanning/Frames/BesselVector.lean:423` | 15 / 9 | **13** | 195 |
| `B2` | `toPoly_weylEval` | `Lib/GLn/SchurModule/WeylKernel.lean:368` | 19 / 13 | **12** | 228 |
| `B3` | `New.artinMap_surjective` | `Lib/ClassField/Global/NormTheorems.lean:98` | 15 / 9 | **11** | 165 |
| `B4` | `New.isCuspKernel_typeKernel` | `Lib/Adelic/AutomorphicForms/RealConvolution.lean:158` | 33 / 18 | **8** | 264 |
| `B5` | `New.LevelPlaces.LevelForm.innerAt_eq_stdClassSum` | `Lib/Adelic/AutomorphicForms/PAdicGauge.lean:568` | 22 / 15 | **8** | 176 |

---

## 3. Matched-Effort Arms

- **Arm A (Baseline):** Existing upstream proofs on `leanprover-community/riemann-hypothesis:main`.
- **Arm B (Refactored Hub):** Direct term-mode / streamlined tactic proofs verified via Lean kernel `Expr.size`, heartbeats, and upstream `lake build` CI.

---

## 4. Expected Ranges & Falsification Bar

- **H1 (Kernel AST & Heartbeat Win):** $\ge 3$ of 5 targets achieve **$\ge 20\%$** `Expr.size` or heartbeat reduction.
  - *Falsification:* $< 2$ of 5 targets achieve $\ge 10\%$ reduction (meaning `main` hubs are already near-optimal).
- **H2 (Upstream CI Velocity):** 100% of submitted PRs pass full upstream `lake build` CI on first push in $< 5$ minutes.
  - *Falsification:* Any PR breaks downstream modules or fails Comparator/CI checks.
- **H3 (Zero-Friction Scope):** Every PR touches $\le 1$ file with $\le 30$ lines changed, preserving 100% human readability (no golfed unreadable one-liners).
  - *Falsification:* Refactored proofs require opaque term-mode gymnastics that hurt readability.

**Verbatim Commitment:** All null, failing, or disconfirmed results will be reported verbatim in `findings.md`.
