# Pre-Registered Experiment Spec — Node scale3

**Status:** Pre-Registered (Locked prior to paid LLM or compute execution)  
**Date (UTC):** 2026-12-12T18:44:45Z  
**Track Directory:** `experiments/lean-rh-evolution`  
**Suite Manifest:** `experiments/lean-rh-evolution/suites/rh.json`  

---

## 1. Independent Variable (Single Knob Turned)
- **Knob (`Δθ`):** `suite=suites/rh.json (Colength.lean / Base.lean reduction lattice sub-theorems)`

## 2. Controlled Invariants (Held Strictly Constant)
- `model=gemini-3.7-flash (GOOGLE_CLOUD_LOCATION=global`
- `temp=0.0)`
- `oracle=markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib`
- `discovery_policy=inline_first`
- `stash_budget=per_train_theorem (max 4)`
- `min_early_exit_compression=0.85`
- `epochs=5`
- `max_turns=8`
- `cow_db=true`

## 3. Falsifiable Hypothesis
On real Riemann-Hypothesis reduction sub-theorems (Colength.lean / Base.lean), Adaptive agent discovers and stashes lattice bridge lemmas (rh1_colength_of_dvd) during Train, achieving >= 50% Held-Out bridge lemma reuse on H4/H5, strictly beating Vanilla on Held-Out kernel Expr.size compression, and maintaining FullMFPT < Vanilla FullMFPT with max_retention < 0.85 as graph strategy weights dominate.

## 4. Explicit Falsification Bar
This node is **DISCONFIRMED (PRUNE)** if the following predicate evaluates to true on Held-Out telemetry:
```text
heldout_pass_rate < 0.80 || heldout_reuse < 0.33 || adaptive_full_mfpt >= vanilla_full_mfpt || max_retention >= 0.85
```
