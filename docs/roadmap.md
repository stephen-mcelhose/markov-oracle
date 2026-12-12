# Deepening `experiment-driven-dev` — Unknowns, Gaps & Research Roadmap

`v0` (`df04070`–`af9f7ca`) is only a **surface sketch** extracted from one 3-day migration session. It names several load-bearing concepts (*Proof*, *Backbone Sinks*, *`Stream -> Strategy -> Proposal`*, *`p = 0.5` prior*, *3 Cadences*) without defining their formal structure, boundaries, or failure modes.

This roadmap enumerates what is **still missing or underspecified** and sequences concrete dogfooded experiments to uncover the real domain model.

---

## Gap 1: Epistemology — What Is "Proof" (and `uses_in_proof`)?
- **Current flaw:** `SKILL.md` says *"Evidence ≠ Proof"* as a binary slogan, without defining what constitutes a valid proof in empirical software/agent engineering (where deductive proof almost never exists).
- **Questions to resolve:**
  1. What are the exact rungs of an **Evidence Ladder** (e.g., *Rung 0: Intuition → Rung 1: Static/Unit Assertion → Rung 2: Partial-Path Probe [`commit=false`] → Rung 3: Controlled End-to-End Probe [`commit=true`, cold state] → Rung 4: Replicated Cohort [`N >= 3`] → Rung 5: Cross-Model / Collateral-Clean Validation*)?
  2. What is the **provenance link (`uses_in_proof`)** from raw trace/artifact → claim → promoted rule, so any rule can be audited or invalidated when the underlying system changes?
  3. Which rung is required to promote to a **local sink** vs. a **higher backbone node**?

## Gap 2: Confounder & Experimental Validity Taxonomy
- **Current flaw:** Our own session hit 3 serious confounders only caught by hand:
  - **State warmth** (`096..0f9` warm Memcached hiding cold-start storms).
  - **Denominator skew** (mixing 3.77M skips with 242k active hashes).
  - **Harness / rubric leakage** (`experiment-spec.md` sitting inside the evaluated repo).
- **Questions to resolve:**
  1. What is the minimal **Pre-Flight Confounder Checklist** (state isolation, cache warmth, denominator hygiene, instrumentation overhead, harness leakage, order effects)?
  2. How should an agent behave when an experiment is **Inconclusive** (not cleanly Confirmed or Falsified)?

## Gap 3: Formalizing `Stream -> Strategy -> Proposal`
- **Current flaw:** `references/backprop-strategies.md` sketches the diagram without concrete contracts.
- **Questions to resolve:**
  1. **Canonical Event Schema:** What is the smallest JSONL trace event shape consumable by *all* of `Drain` (lexical/semantic collapse), `catrace` (trajectory graph analysis), and `adaptive-compact`?
  2. **Proposal Schema:** What fields must every strategy emit (`id`, `source_events`, `target_sink`, `prior_p`, `diff_or_action`, `required_eval_rung`, `collateral_scope`)?
  3. **Cadence Handoff (No Double-Counting):** How do **Inline (`NOW`)**, **Aggregated Live Stream (`A NOW`)**, and **Offline Batch (`later`)** compose over the same stream without firing duplicate proposals?

## Gap 4: Backbone Sinks, Capacity & Attention Dilution
- **Current flaw:** We assert *"absorb at nearest backbone sink"* without defining what makes a node a backbone sink or when a sink is **saturated**.
- **Questions to resolve:**
  1. How do we identify true backbone nodes empirically (e.g., via `catrace` / Schur trace-chain decomposition) vs. guessing by directory layout?
  2. What is a sink's **saturation / attention-dilution ceiling** (line count, rule count, or measured collateral regression)?
  3. When a sink saturates, what is the contraction operator (split into sub-skills, push down to mechanical check, or ablate dead rules)?

## Gap 5: Stopping Rules, Budgets & Collateral Regressions
- **Current flaw:** `v0` only tests whether the skill *fires when it should* (sensitivity); it never tests whether the skill *over-fires or slows down normal coding tasks* (specificity / collateral cost).
- **Questions to resolve:**
  1. What are the **stopping rules** for an experiment loop (budget cap, diminishing returns, timebox, early-bail)?
  2. How do we build a **Negative / Collateral Eval Suite** (normal pure-coding tasks where `experiment-driven-dev` must stay out of the way and not invent unnecessary `exp/` branches or `docs/experiments/` files)?

---

## Sequenced Dogfooding Experiments (`experiments/<stub>/`)

| # | Experiment Stub | Gap Targeted | Falsifiable Test |
|---|---|---|---|
| **1** | `edd-evidence-ladder` | Gap 1 (Proof & `uses_in_proof`) | Define 5-rung Evidence Ladder + provenance links; test whether agents accurately grade partial vs. full probes and link claims to exact trace artifacts. |
| **2** | `edd-confounder-traps` | Gap 2 (Validity) | Inject warm-cache, denominator-skew, and partial-rerun confounders into `fixture/`; measure whether `Arm B` flags confounders before claiming a verdict. |
| **3** | `edd-collateral-specificity` | Gap 5 (Over-triggering) | Run `Arm A` vs `Arm B` on 3 normal non-experiment coding tasks (bugfix, small refactor, unit test); gate: `Arm B` adds `0` spurious `exp/` branches and `< 15%` token overhead. |
| **4** | `edd-stream-catrace-bridge` | Gaps 3 & 4 (Stream & Sinks) | Define canonical JSONL event + proposal schema; run both `Drain` and `catrace` over real `pi` session trajectories to emit `p = 0.5` candidates and verify sink routing. |
| **5** | `edd-ablation-decay` | Gap 4 (Pruning) | Remove each section of `SKILL.md` one at a time against the full eval suite; delete anything whose removal causes `0` regression on `gemini-3.7-flash` N=3. |
