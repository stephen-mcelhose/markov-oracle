# Experiment Spec — Path A: `src/New/OneLift/` Theta Lift Tower Hard-Analysis Decomposition

**Experiment ID:** `exp-path-a-onelift`  
**Status:** PRE-REGISTERED (Zero LLM calls executed)  
**Target Corpus:** `leanprover-community/riemann-hypothesis` (`src/New/OneLift/`, 19,026 LOC)  
**Single Knob:** Hard-analysis lemma decomposition (extracting reusable analytic/inequality bridge lemmas from 60–133 LOC monolithic proofs vs. Vanilla in-place rewriting)  
**Controlled Invariants:** `gemini-3.7-flash` (`GOOGLE_CLOUD_LOCATION=global`, `temperature=0.0`), non-root Docker Lean 4.37.0-rc1 oracle, 0 `sorry`, standard axioms `{propext, Quot.sound, Classical.choice}`.

---

## 1. Core Hypothesis & Operational Gate

Monolithic hard-analysis proofs in `src/New/OneLift/` (`in_degree = 1`, 60–133 LOC, 35–76 tactics) contain repetitive inequality bookkeeping (`calc`, `linarith`, `nlinarith`, norm/height bounds) that can be factored into named, reusable analytic helper lemmas, cutting kernel `Expr.size` and elaboration heartbeats while improving human readability.

**Operational Gate (Upstream-Ready):**
- 100% of refactored proofs compile cleanly under `lake build` (0 `sorry`, standard axioms only).
- Public theorem signatures remain 100% invariant.

---

## 2. Target Corpus Matrix

| ID | Target Declaration | File | Proof Lines | Tactics | Split |
| :--- | :--- | :--- | :---: | :---: | :---: |
| `A1` | `New.Data.exists_isTestForm_le_norm_inner_trivialLift` | `OneLift/HeckeValues/TwistedValueHeights.lean:139` | 133 | 76 | Train |
| `A2` | `New.Rows.exists_mul_stdClassSum_eq_carrierForm` | `OneLift/ComparisonOperator/CarrierForm.lean:239` | 91 | 48 | Train |
| `A3` | `New.Data.stdClassSum_kernelForm_inner_testPointForm_eq_zero` | `OneLift/HeckeValues/TwistedSeesaw.lean:520` | 68 | 36 | Held-Out |
| `A4` | `New.Data.heightLe_inv_ratio_mainPairHeightBound` | `OneLift/HeckeValues/TwistedValueHeights.lean:389` | 64 | 38 | Held-Out |
| `A5` | `New.Data.exists_sum_choiceFn_eq_integral` | `OneLift/ComparisonOperator/ProductsSpan.lean:457` | 59 | 27 | Held-Out |

---

## 3. Matched-Effort Arms

- **Arm A (Vanilla):** Direct in-place proof rewriting with no helper lemma extraction or RelateDB graph context.
- **Arm B (Adaptive):** RelateDB `traverse_math_graph` + `lean_stash_lemma` extracting intermediate analytic bridge lemmas (`HeightLe`, norm/class-sum bounds) and reusing them across `A1..A5`.

---

## 4. Expected Ranges & Falsification Bar

- **H1 (AST Compression):** Adaptive achieves **$\ge 25\%$** net `Expr.size` reduction (including extracted helper size) on held-out targets `A3..A5`, beating Vanilla by $\ge 10\text{ pp}$.
  - *Falsification:* Net `Expr.size` reduction $< 10\%$ OR Adaptive $\le$ Vanilla.
- **H2 (Heartbeat Reduction):** Elaboration heartbeats drop by **$\ge 20\%$** on refactored targets.
  - *Falsification:* Heartbeats increase or drop $< 5\%$.
- **H3 (Human-Meaningful Extraction):** At least 2 extracted analytic lemmas are reused $\ge 2\times$ or replace $\ge 15$ lines of duplicated `calc`/`linarith` bookkeeping.
  - *Falsification:* Zero reusable lemmas extracted (purely cosmetic rewrites).

**Prerequisite Dependency:** Requires `TauCeti` + `riemann-hypothesis` `.olean` cache accessible to the Docker oracle (see Path C).

**Verbatim Commitment:** All null, failing, or disconfirmed results will be reported verbatim in `findings.md`.
