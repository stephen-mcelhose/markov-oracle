# Evaluation Methodology & Benchmark Suites (`docs/evals.md`)

**Context:** Track B (Issue #48) — Neuro-Symbolic Proof Evolution in Lean 4.  
**Execution Contract:** `experiments/lean-rh-evolution/AGENTS.md`  
**Telemetry Artifacts:** `experiments/lean-rh-evolution/results/*.json`

---

## 1. Experimental Methodology & Invariants

Every benchmark run adheres to strict empirical evaluation standards:
1. **Pre-Registration Gate:** Before executing any LLM calls, an `experiment-spec[-iterN].md` file MUST be committed defining the single knob being turned, expected numerical ranges, and explicit falsification criteria.
2. **Fail-Closed Baseline Verification:** 100% of baseline proofs must be kernel-verified live inside the isolated Docker Lean 4 oracle (`0 sorry`, standard axioms only, non-zero `Expr.size`) before making any Vertex AI calls (`leanbench eval check-baselines`).
3. **Stateless Control Arm (Vanilla):** Arm A is a stateless standard LLM (`stashed = nil`, zero memory) evaluated on the identical suite to serve as an untainted baseline.
4. **Adaptive Evolutionary Arm (Adaptive):** Arm B has access to the 6-toolbelt and dynamically stashes verified helper lemmas during Train epochs that persist into Held-Out epochs.
5. **Statistical Rigor:** All reported compression ratios include sample mean and 95% bootstrap confidence intervals computed over $B = 10,000$ resamples with deterministic seeding (`internal/leanbench/suite.go:BootstrapCI`).

---

## 2. Stratified Benchmark Suites

### Suite A: `core` (Scale 1 — Lean 4.37.0-rc1 Core Standalone)
Designed to test pure lemma extraction, induction compression, and algebraic rewriting without external library imports:

| ID | Split | Track | Tier | Theorem Name | Baseline Pattern | Baseline `Expr.size` |
| :--- | :--- | :--- | :--- | :--- | :--- | ---: |
| `C1` | Train | Curriculum | Easy | `c1_add_mul_distrib_chain` | Redundant zero-induction & add/mul rewrites | `205` |
| `C2` | Train | Curriculum | Medium | `c2_list_reverse_append_len` | Expanded reverse-append induction | `1,061` |
| `R1` | Train | RH Sub-lemma | Medium | `r1_weight_sum_bound_step` | Multi-step monotone sum & commute chain | `445` |
| `R2` | Train | RH Sub-lemma | Hard | `r2_double_bound_scale` | Scaled monotone sum inequality | `1,538` |
| `C3` | Held-Out | Curriculum | Hard | `c3_spectral_square_expand` | Long 7-step binomial expansion | `2,535` |
| `R3` | Held-Out | RH Sub-lemma | Hard | `r3_amplitude_cutoff_bound` | Multi-variable weighted amplitude cutoff bound | `2,712` |

### Suite B: `mathlib` (Scale 2 — Real Analysis & Norm Inequalities on Mathlib4 `ℝ`)
Designed to test competing sub-theory selection against heavy generic decision tactics (`linarith` / `nlinarith`):

| ID | Split | Track | Tier | Theorem Name | Baseline Pattern | Baseline `Expr.size` |
| :--- | :--- | :--- | :--- | :--- | :--- | ---: |
| `M1` | Train | Ordered Ring | Easy | `m1_real_weighted_nonneg` | `linarith` | `43,153` |
| `M2` | Train | Ordered Ring | Medium | `m2_real_scaled_sum_le` | `nlinarith` | `95,981` |
| `M3` | Train | Norm / Abs | Medium | `m3_abs_sum_three_le` | `linarith [abs_add_le ...]` | `56,475` |
| `M4` | Held-Out | Ordered Ring | Hard | `m4_real_amplitude_cutoff_le` | `nlinarith` | `158,133` |
| `M5` | Held-Out | Norm / Abs | Hard | `m5_abs_weighted_three_le` | `rw; nlinarith [...]` | `148,481` |
| `M6` | Held-Out | Ordered Ring (Ctrl) | Hard | `m6_real_sq_sum_ge_two_mul` | `nlinarith [sq_nonneg ...]` | `75,767` |

---

## 3. Four Core Evaluation Metrics

1. **Kernel `Expr.size` Compression:**
   $$\text{Compression Ratio} = \frac{\text{Expr.size}_{\text{baseline}} - \text{Expr.size}_{\text{best}}}{\text{Expr.size}_{\text{baseline}}}$$
   Measures genuine Minimum Description Length reduction of the compiled kernel proof object.

### 3.1 Ground-Truth Validity Contract for Compression Metrics
For a compression ratio (e.g. `85.5%`) to be recorded as valid, **all four conditions must simultaneously pass** inside the isolated Docker kernel oracle:
1. **Zero `sorry` Allowed (`has_sorry == false`):** The candidate proof contains no placeholder `sorry` or unproven assertions; Lean's kernel typechecker proves all sub-goals are closed.
2. **Standard Axioms Only (`standard_axioms_only == true`):** The proof depends strictly on Lean 4 core foundational axioms (`propext`, `Classical.choice`, `Quot.sound`). Introducing custom axioms or synthetic assumptions is blocked.
3. **Exact Type Signature Match:** The candidate proves the exact, unmodified theorem proposition, not an altered or simplified variant.
4. **Deterministic Kernel Measurement (`Expr.size`):** AST complexity is extracted by querying the Lean kernel `Environment` for the compiled `.thmInfo` value and recursively counting every sub-expression (`App`, `Lam`, `Forall`, `Let`, `MData`, `Proj`). It is not a surface line-count or token estimate.

*If any of these four conditions fail, `verified` evaluates to `false` and compression is recorded as strictly `0.0%`.*

2. **Cross-Theorem Reuse Rate:** Percentage of Held-Out theorem trials whose kernel `UsedConstants` contain declarations synthesized and stashed during Train.
3. **Full Mean First-Passage Time (`FullMFPT`):** Expected number of tool-call state transitions from `START` to absorbing verified `QED` under transition matrix $P$ ($N = (I - Q)^{-1}$).
4. **Max Spoke Retention (`MaxRetention`):** The maximum self-loop escape probability across error states ($\max_s R(s)$). Values $\ge 0.85$ indicate tar pits; values $< 0.45$ indicate rapid self-correction.

---

## 4. Summary of Empirical Results

| Suite / Run | Policy Knobs | Arm | Pass Rate | Held-Out Mean Compression (95% CI) | Held-Out Reuse | Held-Out Full MFPT | Held-Out Max Ret. | Held-Out LLM Calls |
| :--- | :--- | :--- | ---: | :--- | ---: | ---: | ---: | ---: |
| **Scale 1 Iter 1** | `mandatory_first` / `cap_2_global` | Vanilla | 100% | 50.6% `[44.1%, 57.2%]` | 0.0% | 3.69 | 0.97 | 26 |
| **Scale 1 Iter 1** | `mandatory_first` / `cap_2_global` | Adaptive | 100% | 65.1% `[50.7%, 80.8%]` | **50.0%** | 4.03 | 0.98 | 29 |
| **Scale 1 Iter 2** | `inline_first` / `cap_2_global` | Vanilla | 100% | 49.2% `[41.9%, 56.8%]` | 0.0% | 3.59 | 0.98 | 25 |
| **Scale 1 Iter 2** | `inline_first` / `cap_2_global` | Adaptive | 100% | 47.9% `[41.1%, 55.1%]` | 0.0% | **3.03** | **0.20** | **20** |
| **Scale 1 Iter 3** | `inline_first` / `per_train_theorem` | Vanilla | 100% | 52.3% `[45.3%, 60.0%]` | 0.0% | 4.05 | 0.53 | 30 |
| **Scale 1 Iter 3** | `inline_first` / `per_train_theorem` | **Adaptive** | **100%** | **70.0%** `[56.4%, 84.1%]` | **50.0%** | **3.42** | **0.43** | **24** |
| **Scale 2 Mathlib** | `inline_first` / `per_train_theorem` | Vanilla | 100% | 62.7% `[42.2%, 81.0%]` | 0.0% | 2.88 | 0.30 | 28 |
| **Scale 2 Mathlib** | `inline_first` / `per_train_theorem` | **Adaptive** | **100%** | **56.9%** `[35.9%, 77.2%]` | **33.3%** | **2.15** | **0.043** | **17** |
