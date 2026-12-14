# Experiment Spec (V2 Fast-Fail): Graph-Optimized KB vs. Traditional Flat Search on Real `riemann-hypothesis` Modules

- **Experiment ID:** `exp-v2-fast-real-kb`
- **Status:** Pre-Registered (committed before any LLM trials)
- **Model:** `gemini-3.7-flash` (`location=global`, `temperature=0.0`)
- **Governing Contract:** ADR 0006 (`docs/adr/0006-true-lean-heartbeats-and-pareto-gate.md`)
- **Oracle:** `markov-oracle/lean4-oracle:v4.37.0-rc1-rh-base` + `--olean-volume rh-olean-cache` (`--network none --read-only --cap-drop ALL`, declaration-local `set_option Elab.async false in` + `trace.profiler.useHeartbeats`)
- **Suite Artifact:** `experiments/lean-rh-evolution/suites/v2_real_kb.json` (in-place real upstream files via `enrich.go`, zero mirrors)

---

## 1. Core Hypothesis (Knowledge-Base Optimization)

Organizing a real 490k-LOC formal codebase via **RelateDB DAG neighborhood traversal + schema-bearing lemma stashing** (Arm B) outperforms **traditional flat independent search** (Arm A) on real agent work — lowering search friction (`TraceMFPT`, LLM/tool calls, error-spoke retention) and raising Pareto-verified task completion rate under an ungameable Lean 4 kernel verifier (`Expr.size` + true per-declaration Lean heartbeats + `0 sorry`).

**Why this fast-fail cohort runs first:** All 4 real upstream targets compile locally in `5s–70s` under `--memory 4g` with zero OOM risk (`57k–31M` AST nodes, `761–23,566` true Lean heartbeats), enabling rapid falsification before running the slower `OneLift` cohort (`exp-v2-onelift-cluster-vs-search`, which requires `--memory 6g`).

---

## 2. Target Corpus Matrix (Real Upstream Files, Verified Baselines)

| ID | Split | Declaration | Upstream File (Slice) | Baseline `Expr.size` | Baseline Heartbeats (raw) | Wall-Clock |
|---|---|---|---|---:|---:|---:|
| `B3` | Train | `New.artinMap_surjective` | `Lib/ClassField/Global/NormTheorems.lean:98-117` | `57,564` | `761` (`761,756`) | `5.4s` |
| `B4` | Train | `New.isCuspKernel_typeKernel` | `Lib/Adelic/AutomorphicForms/RealConvolution.lean:158-195` | `2,253,502` | `9,127` (`9,127,515`) | `29.5s` |
| `B1` | Held-Out | `New.Floors.IntegralPlace.IsLargeLatticeData.isCut_besselVector` | `New/Spanning/Frames/BesselVector.lean:423-439` | `7,824,868` | `9,244` (`9,244,984`) | `46.4s` |
| `B5` | Held-Out | `New.LevelPlaces.LevelForm.innerAt_eq_stdClassSum` | `Lib/Adelic/AutomorphicForms/PAdicGauge.lean:568-594` | `31,098,301` | `23,566` (`23,566,074`) | `69.9s` |

---

## 3. Matched-Effort Arms

- **Budget:** `epochs = 1`, `max_turns = 5`, `theorem_timeout = 180s`, `temperature = 0.0`, isolated CoW RelateDB clone.
- **Arm A (Control — Traditional Flat Search / Vanilla):** Independent execution, no RelateDB DAG traversal, no `lean_stash_lemma` memory.
- **Arm B (Treatment — Graph-Optimized KB / Adaptive):** Full RelateDB 1-hop DAG traversal (`lean_traverse_dag`), `lean_get_theorem`, `lean_search_memory`, and schema-bearing `lean_stash_lemma`.

---

## 4. Expected Ranges & Explicit Falsification Bar

- **H1 (KB Search Friction / MFPT):** Arm B reduces `TraceMFPT` or mean LLM/tool calls to first Pareto-verified pass by **$\ge 15\%$** vs. Arm A with `MaxRetention < 0.85`.
  - *Falsification:* Arm B uses $\ge$ as many calls / higher `TraceMFPT` than Arm A, OR `MaxRetention >= 0.85`.
- **H2 (Pareto-Verified Completion Rate):** Arm B achieves $\ge$ Arm A Pareto-verified pass rate (`IsParetoImprovement == true`, `0 sorry`, standard axioms only) on real upstream targets (`B1..B5`), with $\ge 1$ strict Pareto win on a real `TauCeti`-backed file.
  - *Falsification:* `0` Pareto-verified passes across Arm B, OR Arm B $<$ Arm A on pass rate.
- **H3 (Knowledge Reuse / Non-Regression):** Any stashed lemma reused in `UsedConstants` yields a Pareto-valid proof without regressing either `Expr.size` or true Lean heartbeats.
  - *Falsification:* Stashed lemmas cause compile errors or heartbeat regressions (`AntiAesopBlocked` rate higher in Arm B than Arm A).

**Verbatim Commitment:** All null, error, or disconfirmed results (including if Traditional Search beats Graph-Optimized KB) will be reported verbatim in `findings.md` with raw JSON telemetry path `experiments/lean-rh-evolution/results/v2_fast_real_kb.json`.
