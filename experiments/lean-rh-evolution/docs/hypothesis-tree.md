# Guided Hypothesis Tree (HTR) & Branching Lifecycle

**Methodological Foundation:** Arbor Hypothesis-Tree Refinement (*Toward Generalist Autonomous Research via Hypothesis-Tree Refinement*, arXiv:2606.11926, RUC-NLPIR & MSR).  
**Context:** Track B (Issue #48) — Neuro-Symbolic Proof Evolution in Lean 4.  
**Execution Worktree:** `.worktrees/track-b-lean-rh-exec` (`track-b/lean-rh-exec` -> `exp/adaptive-evolution`, PR #50).

---

## 1. The Arbor Hypothesis-Tree Architecture

Traditional LLM coding agents behave like "goldfish"—running in linear single trajectories and forgetting why past attempts failed. In contrast, our experiment harness maintains a persistent **Guided Hypothesis Tree (HTR)** where every node links:
1. **Hypothesis ($H_i$):** Explicit speculative assertion + numeric expected ranges.
2. **Turned Knob ($\Delta \theta_i$):** Single isolated variable changed from ancestor node.
3. **Evidence Artifact ($E_i$):** Raw unmutated JSON telemetry (`results/*.json`) with 95% bootstrap CIs.
4. **Distilled Causal Insight ($I_i$):** What worked, what failed, and why—backpropagated to constrain child branches.
5. **Merge Gate Verdict:** `KEEP` (promoted to child baseline), `PRUNE` (abandoned branch), or `BRANCH` (split exploration).

```text
                                  ┌──────────────────────────────────────────────┐
                                  │            ROOT (Issue #48 Goal)             │
                                  │   Adaptive Evolution learns math via Lean 4  │
                                  └──────────────────────┬───────────────────────┘
                                                         │
                                                         ▼
                                  ┌──────────────────────────────────────────────┐
                                  │    Node 0: Phase 0–1 Foundation (76dded5)    │
                                  │  - Pinned Lean 4.37 corpus (5854bac5896b)    │
                                  │  - RelateDB DAG (24,618 decls, 19,231 proofs)│
                                  │  - Hardened Docker Oracle (v4.37.0-rc1)      │
                                  │  Verdict: [MERGED / FOUNDATION SET]          │
                                  └──────────────────────┬───────────────────────┘
                                                         │
                                ┌────────────────────────┴────────────────────────┐
                                │                                                 │
                                ▼ Scale 1: Lean 4.37 Core                         ▼ Scale 2: Mathlib4
                 ┌──────────────────────────────┐                  ┌──────────────────────────────┐
                 │ Node 1.1: Iteration 1        │                  │ Node 2.1: Mathlib4 Sub-Theory│
                 │ Spec: `mandatory_first`      │                  │ Spec: `experiment-spec-scale2│
                 │ Result: H1 65.1% vs 50.6%    │                  │ Knob: Real Analysis (ℝ)      │
                 │         H2 50.0% reuse       │                  │       competing with linarith│
                 │ Lesson: Mandatory search     │                  │ Result: -39% LLM calls,      │
                 │         inflates MFPT (4.03) │                  │         -25% FullMFPT,       │
                 │ Verdict: [BRANCH -> Fix MFPT]│                  │         33.3% bridge reuse   │
                 └──────────────┬───────────────┘                  │ Verdict: [KEEP / PROMOTED]   │
                                │                                  └──────────────────────────────┘
                                ▼
                 ┌──────────────────────────────┐
                 │ Node 1.2: Iteration 2        │
                 │ Spec: `inline_first`         │
                 │ Result: MFPT cut 4.03 -> 3.03│
                 │         MaxRet 0.98 -> 0.20  │
                 │ Bug: cap_2_global starved R1 │
                 │      -> reuse collapsed to 0%│
                 │ Verdict: [PRUNE cap_2_global]│
                 └──────────────┬───────────────┘
                                │
                                ▼
                 ┌──────────────────────────────┐
                 │ Node 1.3: Iteration 3        │
                 │ Spec: `per_train_theorem`    │
                 │ Result: H1 70.0% vs 52.3%    │
                 │         H2 50.0% reuse       │
                 │         H3 MFPT 3.42 vs 4.05 │
                 │         MaxRet 0.43 (< 0.85) │
                 │ Verdict: [KEEP / SCALE-1 QED]│
                 └──────────────────────────────┘
```

---

## 2. Hypothesis Node Ledger (Verbatim Traceability)

| Node ID | Commit | Spec File | Knob Turned ($\Delta \theta$) | Primary Hypothesis | Realized Outcome | Node Verdict |
| :--- | :--- | :--- | :--- | :--- | :--- | :---: |
| **Node 1.1** | `e1f8101` | `experiment-spec.md` | `discovery_policy = mandatory_first`<br>`stash_budget = cap_2_global` | Mandatory search discovers lemmas, beats Vanilla compression | Compression: **65.1% vs 50.6%** (H1 Confirmed)<br>Reuse: **50.0%** (H2 Confirmed)<br>MFPT: **4.03 vs 3.69** (H3 Slower) | `BRANCH`<br>(Needs MFPT fix) |
| **Node 1.2** | `fbd4851` | `experiment-spec.md` (Iter 2) | `discovery_policy = inline_first`<br>*(held `cap_2_global` fixed)* | Inline stashed signatures cuts redundant search turns, fixes MFPT | MFPT: **3.03 vs 3.59** (H3 Confirmed)<br>MaxRet: **0.20 vs 0.98** (H3 Confirmed)<br>Reuse: **0.0%** (C1/C2 starved R1/R2) | `PRUNE`<br>(Prune cap_2_global) |
| **Node 1.3** | `a394e9b` | `experiment-spec-iter3.md` | `stash_budget = per_train_theorem`<br>*(held `inline_first` fixed)* | Per-theorem budget restores R1/R2 stashing and held-out reuse | Compression: **70.0% vs 52.3%** (+34% rel)<br>Reuse: **50.0%** (`R3` 2712->173, -93.6%)<br>MFPT: **3.42 vs 4.05** (-15.4%) | `KEEP`<br>(Scale 1 Win) |
| **Node 2.1** | `910947f` | `experiment-spec-scale2.md` | `suite = mathlib` (`ℝ`)<br>*(held Iter 3 policy fixed)* | Adaptive stashes order/norm bridge lemmas, outperforming `linarith`/`nlinarith` | LLM Calls: **17 vs 28** (-39.3%)<br>FullMFPT: **2.15 vs 2.88** (-25.3%)<br>MaxRet: **0.043 vs 0.30**<br>Reuse: **33.3%** (100% on `M5`) | `ITERATE`<br>(linarith early-exit trap) |
| **Node 2.2** | `304355d` | `experiment-spec-scale2-iter2.md` | `min_early_exit_compression = 0.85`<br>*(when `baseline >= 10000`)* | Gating early exit eliminates decision-tactic bloat on M4/M6 | Compression: **98.2% vs 97.8%** (Strict Win)<br>M4: **158k -> 1.7k** (-98.9%)<br>M5: **148k -> 2.1k** (-98.6%)<br>M6: **75k -> 1.7k** (-97.6%) | `KEEP`<br>(Scale 2 QED) |
| **Node 3.1** | `61818ed` | `experiment-spec-scale3.md` | `suite = suites/rh.json` (`Colength.lean` / `Base.lean` reductions) | Adaptive stashes reduction bridge lemmas (`rh1_colength_of_dvd`), outperforming Vanilla on real RH lattice sub-theorems | Compression: **53.5% vs 41.0%** (+12.5 pp)<br>Reuse: **66.7%** vs **0.0%**<br>MFPT: **7.96 vs 9.91** (-19.7%)<br>Calls: **-31.9%** (49 vs 72)<br>Graph Weight: **0.681** | `KEEP`<br>(Scale 3 QED) |

---

## 3. The 6-Step Guided Experiment Cycle

Every iteration executed in this repository enforces a 6-step single-knob pre-registration cycle (combining tree-structured branching from *Arbor HTR* with our own pre-registration gates):

1. **Observe:** Inspect current tree frontier (`findings.md`, ancestor `results/*.json`, and `META-HYPOTHESIS.md`).
2. **Ideate & Pre-Register:** Formulate exactly **one** speculative knob change ($\Delta \theta$). Commit `experiment-spec[-iterN].md` with explicit falsification thresholds *before* running any LLM calls.
3. **Select & Sandbox:** Launch in isolated Git worktree (`.worktrees/track-b-lean-rh-exec`) against an ephemeral Copy-on-Write (CoW) RelateDB clone (`/tmp/leanbench-db-<run_id>`) and non-root Docker Lean 4 kernel oracle.
4. **Dispatch:** Execute $T = 5$ epochs with `leanbench eval run`.
5. **Backpropagate:** Write unmutated JSON telemetry to `results/` and update `findings.md` with:
   - Verbatim metric comparison tables + 95% bootstrap CIs.
   - Graded Hypothesis Scorecard (`CONFIRMED` / `DISCONFIRMED`).
   - Causal **Lessons Learned** explaining *why* the metric moved.
6. **Decide:**
   - If falsified or starved -> `PRUNE` the faulty parameter (e.g. pruning `cap_2_global` in Node 1.2).
   - If hypothesis confirmed -> `KEEP` and promote node parameters to the new baseline for child branches.
