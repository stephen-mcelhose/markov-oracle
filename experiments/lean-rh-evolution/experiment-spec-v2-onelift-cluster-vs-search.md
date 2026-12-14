# Experiment Spec (V2): Graph Clustering vs. Traditional Search on Real `src/New/OneLift/` Proofs

- **Experiment ID:** `exp-v2-onelift-cluster-vs-search`
- **Status:** Pre-Registered (MUST be committed before any LLM trials)
- **Model:** `gemini-3.7-flash` (`location=global`, `temperature=0.0`)
- **Governing Contract:** ADR 0006 (`docs/adr/0006-true-lean-heartbeats-and-pareto-gate.md`)
- **Oracle:** `markov-oracle/lean4-oracle:v4.37.0-rc1-rh-base` + `--olean-volume rh-olean-cache` (`--network none --read-only --cap-drop ALL`, `-D Elab.async=false`, `set_option trace.profiler.useHeartbeats true`)
- **Zero-Mirror Rule:** 100% of candidate proofs MUST compile in-place inside their real upstream `leanprover-community/riemann-hypothesis` `.lean` files via `internal/leandag/enrich.go`. Standalone Mathlib mirrors are strictly forbidden.

---

## 1. Core Hypothesis & Single Knob

**Core Hypothesis (Knowledge-Base Optimization):**
Organizing a real 490k-LOC formal codebase (`src/New/OneLift/`) via **RelateDB graph clustering + 1-hop DAG traversal + cluster-scoped schema-bearing lemma stashing** outperforms **traditional flat keyword search** on real agent work — lowering search friction (`TraceMFPT`, `FullMFPT`, LLM/tool calls, error-spoke retention), increasing objective cross-task knowledge reuse (`UsedConstants`), and raising Pareto-verified task completion rate.

**Single Knob (`kb_retrieval_and_grouping`):**
- **Arm A (Control):** Traditional flat search (independent task order, keyword lookup, no graph clustering, no cross-task stashing).
- **Arm B (Treatment):** Graph-optimized KB (RelateDB sub-theory clustering, 1-hop DAG neighborhood traversal, cluster-scoped schema-bearing stashing).

**Deterministic Task Verifier (ADR 0006 — Ungameable Real-Work Gate):**
A task attempt counts as **VERIFIED PASS** iff:
1. **4-Point Soundness Gate:** `verified == true`, `has_sorry == false`, `standard_axioms_only == true` (`{propext, Quot.sound, Classical.choice}`), exact public type signature match.
2. **Strict Pareto Gate (`leanbench.IsParetoImprovement`):**
   - `ExprSize_after <= ExprSize_before`, AND
   - `RawHeartbeats_after <= RawHeartbeats_before` (true per-declaration Lean 4 heartbeats under `-D Elab.async=false`), AND
   - Strictly better on at least one.
3. **Anti-Bloat Gate:** De-`simp`ing into verbose LOC bloat without extracting a named reusable helper does NOT count as a knowledge-reuse win.

---

## 2. Target Corpus Matrix (`src/New/OneLift/` — Real Upstream Files)

| ID | Target Declaration | Upstream File | Proof Lines | Tactics | Split | Cluster Group (Arm B) |
|---|---|---|---:|---:|---|---|
| `A1` | `New.Data.exists_isTestForm_le_norm_inner_trivialLift` | `src/New/OneLift/HeckeValues/TwistedValueHeights.lean:139` | 133 | 76 | Train | `Cluster-Heights` (`TwistedValueHeights`) |
| `A2` | `New.Rows.exists_mul_stdClassSum_eq_carrierForm` | `src/New/OneLift/ComparisonOperator/CarrierForm.lean:239` | 91 | 48 | Train | `Cluster-Comparison` (`ComparisonOperator`) |
| `A3` | `New.Data.stdClassSum_kernelForm_inner_testPointForm_eq_zero` | `src/New/OneLift/HeckeValues/TwistedSeesaw.lean:520` | 68 | 36 | Held-Out | `Cluster-Heights` (`HeckeValues`) |
| `A4` | `New.Data.heightLe_inv_ratio_mainPairHeightBound` | `src/New/OneLift/HeckeValues/TwistedValueHeights.lean:389` | 64 | 38 | Held-Out | `Cluster-Heights` (`TwistedValueHeights`) |
| `A5` | `New.Data.exists_sum_choiceFn_eq_integral` | `src/New/OneLift/ComparisonOperator/ProductsSpan.lean:457` | 59 | 27 | Held-Out | `Cluster-Comparison` (`ComparisonOperator`) |

**Known Baseline (`A5`, measured live):** `Expr.size = 27,698,031`, `RawHeartbeats = 22,481,303` (`22,481`), `WallClockMs = 169,750`.  
**Pre-Run Requirement:** Measure exact baseline `Expr.size`, `RawHeartbeats`, and `WallClockMs` for `A1..A4` with `--timeout 360` before launching Arm A / Arm B LLM trials. Any target exceeding `360s` baseline compile time will be documented verbatim and replaced with the next-largest compiling `src/New/OneLift/` theorem (`proof_lines >= 25`, `heartbeats >= 5,000`).

---

## 3. Matched-Effort Arms (Strict Single Knob)

Both arms receive identical:
- Model (`gemini-3.7-flash`, `location=global`, `temperature=0.0`),
- Per-theorem turn budget (`max_turns = 8`), epoch count (`epochs = 2`), and oracle timeout (`timeout = 360s`),
- CoW ephemeral RelateDB clone (zero cross-run leakage),
- Identical ADR 0006 Pareto oracle (`lean_check_proof` / `lean_measure_complexity`).

| Dimension | Arm A: Traditional Search (Control) | Arm B: Graph Clustering (Treatment) |
|---|---|---|
| **Ordering & Grouping** | Flat independent order (`A1, A2, A3, A4, A5`), zero cluster context | RelateDB graph-clustered sub-theories (`Cluster-Heights = {A1 -> A4, A3}`, `Cluster-Comparison = {A2 -> A5}`) |
| **Discovery Tools** | Traditional flat search (`lean_search_memory` keyword lookup + local file read) | RelateDB 1-hop DAG traversal (`lean_traverse_dag`) + cluster-scoped neighbor/fan-in context |
| **Cross-Theorem Memory** | Disabled (each theorem solved independently) | Enabled (`lean_stash_lemma` scoped to cluster, verified by kernel `UsedConstants` on held-out targets) |

---

## 4. Expected Ranges & Explicit Falsification Bar

- **H1 (Primary — KB Search Friction / MFPT):** Arm B (Graph-Optimized KB) reduces `TraceMFPT` and mean LLM/tool calls to first Pareto-verified pass by **$\ge 20\%$** vs. Arm A (Traditional Flat Search), while keeping error-spoke `MaxRetention < 0.85`.
  - *Falsification:* Arm B requires $\ge$ as many calls / higher `TraceMFPT` than Arm A, OR triggers `MaxRetention >= 0.85`.
- **H2 (Primary — Objective Knowledge Reuse via `UsedConstants`):** At least **1** schema-bearing helper lemma stashed during Train (`A1` or `A2`) is objectively referenced in kernel `UsedConstants` of a Held-Out proof (`A3`, `A4`, or `A5`) inside the same cluster.
  - *Falsification:* `0` cross-theorem helper reuses across all held-out trials (meaning flat independent search loses nothing by omitting graph clustering/stashing).
- **H3 (Primary — Pareto-Verified Task Completion Rate):** Arm B achieves a higher Pareto-verified pass rate (`IsParetoImprovement == true`, `0 sorry`, standard axioms only) on held-out targets (`A3..A5`) than Arm A ($\ge +1$ held-out pass or $\ge +10\text{ pp}$).
  - *Falsification:* Arm B achieves `0` Pareto-verified passes on held-out targets, OR Arm B $\le$ Arm A on pass rate.
- **H4 (Secondary — Real-Work Verification Magnitude):** On Pareto-verified passes, Arm B reduces `Expr.size` or true per-declaration Lean 4 heartbeats by **$\ge 10\%$** without regressing the other metric and without net LOC bloat.
  - *Falsification:* All verified changes are $< 5\%$ noise or require net LOC bloat without reusable abstraction.

**Verbatim Commitment:** All null, failing, timed-out, or disconfirmed results (including if Traditional Search beats Graph Clustering) will be reported verbatim in `experiments/lean-rh-evolution/findings.md` with raw JSON telemetry paths. No post-hoc metric switching or proxy substitution.
