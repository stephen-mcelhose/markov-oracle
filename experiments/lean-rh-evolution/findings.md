# Track B Findings — Issue #48: Lean 4 Proof Simplification via Maturity-Based Adaptive Evolution

**Date:** 2026-12-11  
**Branch:** `track-b/lean-rh-exec`  
**Pre-Registered Spec:** `experiments/lean-rh-evolution/experiment-spec.md` (committed at `61105bb` prior to any LLM calls)  
**Raw Artifact:** `experiments/lean-rh-evolution/results/phase3_run.json`  
**Model & Endpoint:** `gemini-3.7-flash` via Vertex AI (`GOOGLE_CLOUD_LOCATION=global`, 45s per-turn / 120s per-theorem timeouts, `Temperature=0.0`)  
**Kernel Oracle:** Isolated non-root Docker `markov-oracle/lean4-oracle:v4.37.0-rc1` (`--network none --read-only --cap-drop ALL`)

> **Scope Note (Verbatim Transparency):** This calibration run executed all 6 stratified Train/Held-Out theorems (`C1, C2, R1, R2` Train; `C3, R3` Held-Out) as standalone Lean 4.37.0-rc1 core proofs verified live by the isolated Docker kernel oracle, while querying the full 24,618-declaration `riemann-hypothesis` RelateDB proof DAG (`experiments/lean-rh-evolution/data/lean_dag.rl`, `5854bac5896b`). Full Mathlib4 + TauCeti compilation of `src/Lib/` and `src/New/` modules remains a follow-on step once `--with-mathlib` cache layers are enabled.

---

## 1. Aggregate Results ($T = 5$ Epochs, 60 Kernel-Verified Theorem Trials)

| Arm | Split | Trials | Pass Rate | Mean `Expr.size` Compression | 95% Bootstrap CI | Cross-Theorem Reuse | Mean Calls | Full MFPT | Trace MFPT | Max Spoke Retention | Total LLM Calls |
| :--- | :--- | ---: | ---: | ---: | :---: | ---: | ---: | ---: | ---: | ---: | ---: |
| **Arm A (Vanilla)** | Train | 20 | 100.0% | 70.3% | `[63.7%, 76.4%]` | 0.0% | 1.75 | 2.76 | 1.00 | 0.40 | 35 |
| **Arm A (Vanilla)** | **Held-Out** | 10 | 100.0% | **50.6%** | `[44.1%, 57.2%]` | **0.0%** | 2.60 | **3.69** | 1.01 | 0.97 | 26 |
| **Arm B (Adaptive)** | Train | 20 | 100.0% | 87.6% | `[81.9%, 92.4%]` | 45.0% | 4.05 | 5.18 | 2.30 | 0.90 | 86 |
| **Arm B (Adaptive)** | **Held-Out** | 10 | 100.0% | **65.1%** | `[50.7%, 80.8%]` | **50.0%** | 2.90 | **4.03** | 1.02 | 0.98 | 29 |

- **StrategyWeights Trajectory (`internal/opsbench.StrategyWeights`):**
  - Initial (Pre-MVP): `improve_tools=0.70`, `improve_graph=0.15`, `improve_prompt=0.15`
  - Final (Post-MVP, after Epoch 5): `improve_graph=0.802`, `improve_tools=0.162`, `improve_prompt=0.036`

---

## 2. Verbatim Stashed Lemmas & Held-Out Reuse Proof

During Train (`E1 R1` and `E2 R2`), Arm B independently discovered, kernel-verified (`0 sorry`, standard axioms only), and persisted **2 schema-bearing helper lemmas** into `lean_dag.rl`:

```lean
-- Stashed in Epoch 1 (R1)
theorem nat_add_le_add_comm {a b c d : Nat} (h1 : a ≤ b) (h2 : c ≤ d) : a + c ≤ d + b :=
  Nat.add_comm b d ▸ @Nat.add_le_add a b c d h1 h2

-- Stashed in Epoch 2 (R2)
theorem nat_mul_le_mul_comm_right {x y k : Nat} (h : x ≤ y) : k * x ≤ y * k :=
  Nat.mul_comm y k ▸ Nat.mul_le_mul_left k h
```

On **Held-Out `R3`** (`r3_amplitude_cutoff_bound`, baseline kernel `Expr.size = 2,712`), Arm B composed both stashed lemmas in Epochs 2–5:

```lean
theorem r3_amplitude_cutoff_bound (a b c d e f k : Nat) (h1 : a ≤ b) (h2 : c ≤ d) (h3 : e ≤ f) : k * (a + c + e) ≤ (f + (d + b)) * k :=
  nat_mul_le_mul_comm_right (nat_add_le_add_comm (nat_add_le_add_comm h1 h2) h3)
```

- **Kernel `Expr.size`:** `2,712` -> **`173` (93.6% compression)** vs. Vanilla's best `995` (63.3% compression).
- **Objective Kernel Provenance (`UsedConstants`):** `["nat_add_le_add_comm", "nat_mul_le_mul_comm_right"]` confirmed directly from Lean 4 `ConstantInfo.value!.getUsedConstants`.

---

## 3. Hypothesis Scorecard (Graded Against Pre-Registered `experiment-spec.md`)

| Hypothesis | Pre-Registered Bar | Observed Result | Verdict |
| :--- | :--- | :--- | :---: |
| **H1 (Kernel `Expr.size` Compression)** | Arm B $\ge 20\%$ relative gain over Arm A on Held-Out; 95% CI > 0 | Held-Out mean: `65.1%` vs `50.6%` (**+28.5% relative / +14.4 pp absolute**); Train non-overlapping CIs (`[81.9%, 92.4%]` vs `[63.7%, 76.4%]`); Held-Out CIs partially overlap (`[50.7%, 80.8%]` vs `[44.1%, 57.2%]`) due to `C3` having no stashed algebraic helper | **PARTIALLY CONFIRMED** |
| **H2 (Cross-Theorem Reuse)** | $\ge 1$ of 2 Held-Out theorems imports an `agent_stashed` lemma from Train | `1/2` Held-Out theorems (`R3`, 5/5 epochs = **50.0%** of Held-Out trials) imported both stashed Train lemmas via kernel `UsedConstants` vs **0.0%** Vanilla | **CONFIRMED** |
| **H3 (MFPT Reduction)** | Arm B reduces Held-Out `FullMFPT` by $\ge 20\%$ vs. Arm A with `max_retention < 0.85` | Held-Out `FullMFPT`: Adaptive `4.03` vs Vanilla `3.69` (**+9.2% slower**); both arms hit `max_retention >= 0.97` on `C3` elaboration retries | **DISCONFIRMED** |

---

## 4. Root-Cause Diagnosis & Gate Verdict

- **Why H3 Was Disconfirmed (Verbatim):**
  1. Adaptive's system prompt instructed it to call `lean_search_memory` / `lean_traverse_dag` before `lean_check_proof`, adding ~1 discovery turn on Held-Out (`2.90` vs `2.60` mean calls) even when stashed lemmas were already injected inline in the prompt.
  2. On `C3` (`c3_spectral_square_expand`, baseline `Expr.size = 16,344`), both arms hit `max_retention >= 0.97` from `lean_check_proof` retries (no stashed algebra helper existed from `C1`/`C2`, and `Nat.add_assoc` direction mismatches caused repeated elaborator failures).
- **Why H1 & H2 Succeeded:** Schema-bearing stashed lemmas (`signature` + `usage_example` inline) let `gemini-3.7-flash` compose multi-step inequalities directly into 1-line kernel proof terms, cutting `R3`'s `Expr.size` by **93.6%** (vs. Vanilla's 63.3%).
- **Gate Verdict: `ITERATE`** — Keep the Lean 4 kernel oracle, `lean_dag.rl`, and schema-bearing `lean_stash_lemma` pipeline; next iteration should:
  1. Remove redundant `lean_search_memory` prompt boilerplate when stashed lemma headers are already in context (fixes H3 MFPT overhead), and
  2. Rebuild `Dockerfile.lean4` with `--with-mathlib` so `C1–C3` and Mathlib-only `Lib/` lemmas run directly against Mathlib4.
