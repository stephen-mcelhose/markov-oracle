# Pre-Registered Experiment Spec — Node scale2-iter2

**Status:** Pre-Registered (Locked prior to paid LLM or compute execution)  
**Date (UTC):** 2026-12-12T17:48:20Z  
**Track Directory:** `experiments/lean-rh-evolution`  
**Suite Manifest:** *(to be attached via `--suite`)*  

---

## 1. Independent Variable (Single Knob Turned)
- **Knob (`Δθ`):** `min_early_exit_compression=0.85 (when baseline_expr_size >= 10000)`

## 2. Controlled Invariants (Held Strictly Constant)
- `suite=mathlib`
- `model=gemini-3.7-flash (GOOGLE_CLOUD_LOCATION=global`
- `temp=0.0)`
- `oracle=markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib`
- `discovery_policy=inline_first`
- `stash_budget=per_train_theorem (max 4)`
- `epochs=5`
- `max_turns=8`
- `cow_db=true`

## 3. Falsifiable Hypothesis
Requiring >= 85% kernel Expr.size compression before early-exiting on heavy decision-tactic baselines (baseline >= 10,000) prevents Turn-1 linarith plateaus (~67k nodes) on M4/M6, raising Adaptive Held-Out compression from 56.9% to >= 90% and unlocking M2->M4 bridge reuse (>= 50% Held-Out reuse) while maintaining Adaptive FullMFPT < Vanilla FullMFPT and max_retention < 0.85.

## 4. Explicit Falsification Bar
This node is **DISCONFIRMED (PRUNE)** if the following predicate evaluates to true on Held-Out telemetry:
```text
heldout_pass_rate < 0.80 || heldout_mean_compression < 0.90 || heldout_reuse < 0.50 || adaptive_full_mfpt >= vanilla_full_mfpt || max_retention >= 0.85
```
