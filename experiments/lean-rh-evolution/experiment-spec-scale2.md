# Pre-Registered Experiment Spec — Scale 2: Competing Sub-Theory Selection on Mathlib4

**Status:** Pre-Registered (Locked prior to any Scale 2 Vertex AI calls)  
**Date:** 2026-12-12  
**Suite:** `mathlib` (`M1, M2, M3` Train; `M4, M5, M6` Held-Out)  
**Model & Endpoint:** `gemini-3.7-flash` via Vertex AI (`GOOGLE_CLOUD_LOCATION=global`, `Temperature=0.0`)  
**Oracle Image:** `markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib` (`--network none --read-only --cap-drop ALL`, 9,133 official Mathlib4 `.olean`s)  
**Policy Knobs Held Fixed From Scale 1 Iter 3:** `discovery_policy = inline_first`, `stash_budget = per_train_theorem` (max 4), `epochs = 5`, `max_turns = 8`  
**Single Knob Turned (Scale 1 -> Scale 2):** Problem domain upgraded from standalone Lean 4.37 core (`Nat`) to **Mathlib4 (`ℝ`)** where heavy generic decision tactics (`linarith` / `nlinarith`) compete against targeted sub-theory lemmas + cross-theorem bridge abstractions.

---

## 1. Live Kernel-Verified Baselines (Verified Prior to LLM Calls)

| ID | Split | Sub-Theory | Theorem | Baseline Tactic | Kernel `Expr.size` |
| :--- | :--- | :--- | :--- | :--- | ---: |
| `M1` | Train | Ordered Ring | `m1_real_weighted_nonneg` | `linarith` | `43,153` |
| `M2` | Train | Ordered Ring | `m2_real_scaled_sum_le` | `nlinarith` | `95,981` |
| `M3` | Train | Norm / Abs | `m3_abs_sum_three_le` | `linarith [abs_add_le ...]` | `56,475` |
| `M4` | Held-Out | Ordered Ring | `m4_real_amplitude_cutoff_le` | `nlinarith` | `158,133` |
| `M5` | Held-Out | Norm / Abs | `m5_abs_weighted_three_le` | `rw; nlinarith [...]` | `148,481` |
| `M6` | Held-Out | Ordered Ring (Control) | `m6_real_sq_sum_ge_two_mul` | `nlinarith [sq_nonneg ...]` | `75,767` |

---

## 2. Falsifiable Hypotheses & Expected Outcomes (Held-Out Split, $T = 5$ Epochs)

1. **H1 (Corpus MDL Compression):** Adaptive achieves **$\ge 90\%$** mean Held-Out `Expr.size` compression (defeating `linarith`/`nlinarith` AST bloat) AND **strictly beats Vanilla** on mean Held-Out `Expr.size` compression (or ties $\ge 98\%$ while achieving strictly lower MFPT + non-zero reuse).
2. **H2 (Sub-Theory Bridge Reuse):** Adaptive reuses Train-discovered Mathlib4 bridge lemmas on **$\ge 50\%$** of Held-Out trials (`>= 8/15` across `M4, M5, M6` × 5 epochs, verified via kernel `UsedConstants`) vs. **0.0%** Vanilla.
3. **H3 (Closer Math = Lower MFPT):** Adaptive achieves **strictly lower Held-Out `FullMFPT`** than Vanilla (`Adaptive FullMFPT < Vanilla FullMFPT`) AND **`max_retention < 0.85`**, with fewer total Held-Out LLM calls.

## 3. Explicit Falsification Bar

Scale 2 is **DISCONFIRMED** if any of the following hold on Held-Out:
- Adaptive Held-Out pass rate `< 80%`, OR
- Adaptive Held-Out cross-theorem reuse rate `< 33%` (fewer than 1 of the 3 Held-Out theorems transfers Train bridge lemmas), OR
- Adaptive `FullMFPT >= Vanilla FullMFPT` OR `max_retention >= 0.85`.
