# Pre-Registered Experiment Spec — Iteration 3: Uncapping Stash Budget (`per_train_theorem`) with `inline_first` Discovery

**Status:** PRE-REGISTERED (Committed prior to Iteration 3 LLM calls)  
**Base Artifacts:**
- Iteration 1 (`phase3_run.json`): `discovery_policy = mandatory_first`, `stash_budget = cap_2_global`
- Iteration 2 (`phase3_iter2_run.json`): `discovery_policy = inline_first`, `stash_budget = cap_2_global`

---

## 1. The Single Knob Turned (Iteration 2 -> Iteration 3)

| Knob | Iteration 1 | Iteration 2 | **Iteration 3 (This Run)** |
| :--- | :---: | :---: | :---: |
| `discovery_policy` | `mandatory_first` | `inline_first` | `inline_first` *(held fixed)* |
| `stash_budget` | `cap_2_global` | `cap_2_global` | **`per_train_theorem` (max 4)** |

Everything else is held strictly identical: `gemini-3.7-flash`, `GOOGLE_CLOUD_LOCATION=global`, `Temperature=0.0`, $T = 5$ epochs, `maxTurns = 8`, identical 6-theorem `CalibrationSuite` (`C1, C2, R1, R2` Train; `C3, R3` Held-Out), isolated Docker Lean 4.37.0-rc1 kernel oracle.

---

## 2. Hypothesis

In Iteration 2, switching `discovery_policy` to `inline_first` reduced Held-Out `FullMFPT` (`4.03 -> 3.03`, beating Vanilla's `3.59`) and collapsed `max_retention` (`0.98 -> 0.20`), **but** `cap_2_global` saturated both stash slots on `C1`/`C2`, starving `R1`/`R2` and dropping Held-Out cross-theorem reuse from `50% -> 0%`.

**H-Iter3:** Setting `stash_budget = per_train_theorem` (so each of the 4 Train theorems may stash 1 verified helper lemma before early-exit) while keeping `discovery_policy = inline_first` will **simultaneously** recover H1/H2 AND preserve Iteration 2's H3 win on Held-Out:

- **Expected Outcomes (Held-Out, Adaptive vs. Vanilla):**
  1. **Compression (H1):** Adaptive Held-Out mean `Expr.size` compression $\ge 60\%$ (vs. Vanilla `48%–52%`), with relative gain $\ge +20\%$ over Vanilla.
  2. **Cross-Theorem Reuse (H2):** Adaptive Held-Out reuse $\ge 50\%$ (`>= 5/10` trials, specifically `R3` reusing `R1`/`R2` inequality helpers; bonus if `C3` reuses a `C1` algebra helper).
  3. **MFPT & Retention (H3):** Adaptive Held-Out `FullMFPT` $\le 3.30$ (strictly lower than Vanilla) AND `max_retention < 0.85`.

---

## 3. Explicit Falsification Bar

- **Falsified if** any of the following occurs on Held-Out:
  - Cross-theorem reuse stays `< 30%` despite uncapping `stash_budget` (would prove `inline_first` itself suppresses stashing/reuse, not `cap_2_global`), OR
  - Adaptive Held-Out `FullMFPT` regresses back above Vanilla's `FullMFPT` (would prove stashing/inline-lemma bloat inherently slows MFPT on this model), OR
  - Adaptive Held-Out mean compression fails to exceed Vanilla by at least `+10 pp`.

All outcomes will be reported verbatim in `experiments/lean-rh-evolution/findings.md` with a structured **Lessons Learned** section across all three iterations.
