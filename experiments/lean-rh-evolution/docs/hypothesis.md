# Guiding Hypothesis — Finding the "Closest Math" for a Problem Space

**Context:** Track B (Issue #48) — Neuro-Symbolic Proof Evolution in Lean 4.  
**Operational Evidence:** `experiments/lean-rh-evolution/findings.md` · `results/*.json`

---

## 1. Core Intuition & Formal Thesis

When mathematicians say one branch of mathematics is "the right tool" or "closer" to a problem than another, that intuition is not purely aesthetic—it has a **measurable, falsifiable geometry** inside a formal proof DAG (`lean_dag.rl`):

> **Meta-Hypothesis:** For a target problem space $\mathcal{T}$ (a family of theorems) and a formal library DAG $G$, the **"best math" (optimal abstraction basis $B$)** is the set of reusable definitions, helper lemmas, and schema-bearing routing hubs that jointly minimizes **distance to verified proof** and **total kernel description length** on **held-out** theorems in $\mathcal{T}$—without local golfing.

---

## 2. Three Operational Quantities

| Concept | Formal / Operational Metric | What It Measures |
| :--- | :--- | :--- |
| **Distance to a Problem Space** | `FullMFPT` (`solve.MFPTToTarget`, with `max_retention < 0.85`) | Expected reasoning/retrieval hops from library entry to kernel-verified `QED` on held-out theorems. |
| **Mathematical Fit (Corpus MDL)** | $\sum_{t \in \mathcal{T}_{\text{heldout}}} \text{Expr.size}(t)$ (`0 sorry`, standard axioms only) | Total kernel proof-term complexity across *held-out* theorems—rewards genuine structural compression, rejects local `aesop` golfing. |
| **Basis Generalization** | Held-Out Cross-Theorem Reuse (kernel `UsedConstants`) | Whether abstractions discovered on $\mathcal{T}_{\text{train}}$ actually pull unseen theorems in $\mathcal{T}_{\text{heldout}}$ closer. |

---

## 3. Three-Scale Empirical Ladder

### Scale 1 — Lemma Basis Discovery *(PROVEN — Iteration 3, Lean 4.37.0-rc1 Core)*
- **Question:** Can a cheap model (`gemini-3.7-flash`) + Lean 4 kernel oracle + RelateDB discover reusable intermediate lemmas on Train that pull Held-Out theorems closer?
- **Observed Result (`results/phase3_iter3_run.json`):** **YES.** Discovered 2 kernel-verified schema-bearing lemmas (`nat_add_le_add_comm`, `nat_mul_le_mul_comm_right`) that cut Held-Out `Expr.size` by **70.0% vs. 52.3% Vanilla (+34.0% rel; `R3`: `2,712 -> 173`, -93.6%)**, reduced Held-Out `FullMFPT` by **-15.4%** (`3.42` vs `4.05`), lowered Held-Out LLM calls by **-20%**, and achieved **50.0% Held-Out reuse** with `max_retention = 0.43`.

### Scale 2 — Competing Sub-Theory Selection *(PROVEN — Mathlib4 `ℝ`)*
- **Question:** When heavy generic decision tactics (`linarith`/`nlinarith`) compete against targeted sub-theory lemmas, can Maturity-Based Adaptive Evolution discover bridge lemmas that pull held-out real analysis theorems closer?
- **Observed Result (`results/scale2_mathlib_run.json`):** **YES.** Reused stashed bridge lemmas on **33.3%** of Held-Out theorems (100% of `M5`), reduced Held-Out LLM calls by **-39.3%** (`17` vs `28`), dropped `FullMFPT` by **-25.3%** (`2.15` vs `2.88`), and cut `MaxRetention` from **`0.30 -> 0.043`**.

### Scale 3 — Library-Level Representation Discovery *(LONG-TERM — Full RH / `grh` -> `grh-compact`)*
- **Question:** Given a massive machine-assisted formalization (300k–490k LOC), can dependency-motif clustering (`Jaccard(USES_IN_PROOF)`) + kernel `Expr.size` + MFPT automatically propose new intermediate abstractions/interfaces that refactor an entire sub-library into a smaller, cleaner mathematical coordinate system?

---

## 4. Copy-on-Write (CoW) Overlay Isolation Model

The underlying mathematical corpus is strictly immutable ground truth. Every benchmark run creates an ephemeral working overlay:
- **Zero Cross-Experiment Contamination:** Ephemeral DB clones (`leanbench-db-<run_id>`) guarantee runs $N$ and $N+1$ start from the exact same pure baseline.
- **Promotion Lifecycle:** Lemmas are only promoted from overlay to upstream when verified to yield statistically significant compression + reuse + lower MFPT across all epochs.

---

## 5. Verified Literature Grounding

| Pillar | Citation | Verified Identifier | Connection to Track B |
| :--- | :--- | :--- | :--- |
| **Proof-Length Speedup from Abstraction** | K. Gödel (1936), *Über die Länge von Beweisen* (*On the Length of Proofs*), *Ergebnisse eines mathematischen Kolloquiums* 7, pp. 23–24 | Classic result (*Collected Works*, Vol. I, OUP 1986) | Stepping up a level of abstraction produces non-elementary reductions in shortest proof length. |
| **Corpus Compression as Optimal Theory (MDL)** | J. Rissanen (1978), *Modeling by shortest data description*, *Automatica* 14(5), pp. 465–471 | DOI: [`10.1016/0005-1098(78)90005-5`](https://doi.org/10.1016/0005-1098(78)90005-5) | Formalizes "best mathematical basis" as minimizing joint description length across a corpus (`Expr.size` on held-out theorems). |
| **Graph Distance via MFPT & Hitting Times** | J. G. Kemeny & J. L. Snell (1960/1976), *Finite Markov Chains* (Springer); L. Lovász (1993), *Random Walks on Graphs: A Survey*, *Combinatorics, Paul Erdős is Eighty*, Vol. 2, pp. 1–46 | Springer ISBN `978-0-387-90192-3` / Bolyai Soc. Math. Studies Vol. 2 | Defines Mean First-Passage Time (`solve.MFPTToTarget`) and hitting times as an operational distance metric on dependency graphs. |
| **Wake-Sleep Library Learning** | K. Ellis et al. (PLDI 2021), *DreamCoder: Bootstrapping Inductive Program Synthesis with Wake-Sleep Library Learning* | [`arXiv:2006.08381`](https://arxiv.org/abs/2006.08381) | Iteratively refactoring solutions into reusable primitives shrinks search depth for harder downstream tasks. |
| **Corpus-Guided Abstraction Search** | M. Bowers et al. (POPL 2023), *Top-Down Synthesis for Library Learning* (**Stitch**) | [`arXiv:2211.16605`](https://arxiv.org/abs/2211.16605) | Directly optimizes corpus-wide compression when selecting abstractions. |
| **Neural Lemma Extraction in Formal Proofs** | J. Zhou et al. (ICLR 2024), *REFACTOR: Learning to Extract Theorems from Proofs* | [`arXiv:2310.16911`](https://arxiv.org/abs/2310.16911) | Extracts reusable sub-proofs as standalone lemmas to shorten formal proofs and reduce prover search depth. |
| **LLM Theorem Proving with Growing Libraries** | H. Wang et al. (ICLR 2024 Oral), *LEGO-Prover: Neural Theorem Proving with Growing Libraries* | [`arXiv:2310.00656`](https://arxiv.org/abs/2310.00656) | Evolves a verified lemma library alongside an LLM prover to solve harder held-out theorems. |
