# Experiment Spec (V2): Graph Clustering vs. Traditional Search on Real `src/New/OneLift/` Proofs

- **Experiment ID:** `exp-v2-onelift-cluster-vs-search`
- **Status:** Pre-Registered (MUST be committed before any LLM trials)
- **Model:** `gemini-3.7-flash` (`location=global`, `temperature=0.0`)
- **Governing Contract:** ADR 0006 (`docs/adr/0006-true-lean-heartbeats-and-pareto-gate.md`)
- **Oracle:** `markov-oracle/lean4-oracle:v4.37.0-rc1-rh-base` + `--olean-volume rh-olean-cache` (`--network none --read-only --cap-drop ALL`, `-D Elab.async=false`, `set_option trace.profiler.useHeartbeats true`)
- **Zero-Mirror Rule:** 100% of candidate proofs MUST compile in-place inside their real upstream `leanprover-community/riemann-hypothesis` `.lean` files via `internal/leandag/enrich.go`. Standalone Mathlib mirrors are strictly forbidden.

---

## 1. Core Hypothesis & Single Knob

**Single Knob (`retrieval_and_grouping_strategy`):**
Does **RelateDB Graph Clustering + Sub-Theory Lemma Stashing** outperform **Traditional Flat Search** on heavy, real `src/New/OneLift/` proofs under the strict ADR 0006 Pareto gate (improving `Expr.size` AND true per-declaration Lean 4 heartbeats without regressing either, while preserving or improving human readability)?

**Operational Gates (Strict):**
1. **4-Point Soundness Gate:** `verified == true`, `has_sorry == false`, `standard_axioms_only == true` (`{propext, Quot.sound, Classical.choice}`), exact public type signature match.
2. **Strict Pareto Gate (`leanbench.IsParetoImprovement`):**
   - `ExprSize_after <= ExprSize_before`, AND
   - `RawHeartbeats_after <= RawHeartbeats_before` (true per-declaration Lean 4 heartbeats under `-D Elab.async=false`), AND
   - Strictly better on at least one (and `>= 10%` improvement on at least one to qualify as an upstream candidate).
3. **Readability / Anti-Bloat Gate:** De-`simp`ing a clean 1-line `simpa` into `+10` verbose lines (as observed in `B4`) does NOT count as a library-learning win unless a named, reusable helper lemma is extracted or net proof LOC decreases (`proof_lines_after <= proof_lines_before`).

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

- **H1 (Pareto Win Rate):** Arm B (Graph Clustering) achieves Pareto-valid wins (`IsParetoImprovement == true`, `>= 10%` drop on `Expr.size` or true Lean heartbeats, zero regression on either) on **$\ge 2 / 3$ held-out theorems** (`A3..A5`), beating Arm A (Traditional Search) by **$\ge 1$ theorem** or **$\ge 10\text{ pp}$** mean `Expr.size` / heartbeat reduction.
  - *Falsification:* Arm B achieves `0` Pareto wins on held-out targets, OR Arm B $\le$ Arm A on both `Expr.size` and true Lean heartbeats.
- **H2 (True Heartbeat Reduction):** Arm B reduces per-declaration Lean 4 heartbeats by **$\ge 15\%$** on at least 2 of 5 targets while keeping `proof_lines_after <= proof_lines_before`.
  - *Falsification:* Heartbeats drop $< 5\%$ across all targets, or wins require net LOC bloat (`+10` lines of manual `rw` de-`simp`ing without reusable abstraction).
- **H3 (Real Cross-Theorem Reuse via `UsedConstants`):** At least **1** helper lemma extracted during Train (`A1` or `A2`) is objectively referenced in kernel `UsedConstants` of a Held-Out proof (`A3`, `A4`, or `A5`) inside the same cluster.
  - *Falsification:* `0` cross-theorem helper reuses across all held-out trials (meaning traditional independent search is sufficient).
- **H4 (Search Efficiency / MFPT):** Arm B reduces mean LLM/tool calls to first Pareto-verified proof by **$\ge 20\%$** vs. Arm A (lower `TraceMFPT`, `MaxRetention < 0.85`).
  - *Falsification:* Arm B requires more calls than Arm A or triggers error-spoke retention $\ge 0.85$.

**Verbatim Commitment:** All null, failing, timed-out, or disconfirmed results (including if Traditional Search beats Graph Clustering) will be reported verbatim in `experiments/lean-rh-evolution/findings.md` with raw JSON telemetry paths. No post-hoc metric switching or proxy substitution.
