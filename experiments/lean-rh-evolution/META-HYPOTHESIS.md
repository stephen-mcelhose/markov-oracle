# Meta-Hypothesis — Finding the "Closest Math" for a Problem Space

**Status:** Active Guiding Thesis (Track B / Issue #48)  
**Operational Evidence:** `experiments/lean-rh-evolution/findings.md` (Iterations 1–3)  
**Execution Contract:** `experiments/lean-rh-evolution/AGENTS.md`

---

## 1. Core Intuition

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
- **Result (`results/phase3_iter3_run.json`):** **YES.** Discovered 2 kernel-verified schema-bearing lemmas (`nat_add_le_add_comm`, `nat_mul_le_mul_comm_right`) that cut Held-Out `Expr.size` by **70.0% vs. 52.3% Vanilla (+34.0% rel; `R3`: `2,712 -> 173`, -93.6%)**, reduced Held-Out `FullMFPT` by **-15.4%** (`3.42` vs `4.05`), lowered Held-Out LLM calls by **-20%**, and achieved **50.0% Held-Out reuse** with `max_retention = 0.43`.

### Scale 2 — Competing Sub-Theory Selection *(NEXT — `--with-mathlib` + `Lib/`)*
- **Question:** When multiple rich sub-theories coexist in `lean_dag.rl` (e.g., algebraic/order-theoretic vs. analytic/measure-theoretic tools in Mathlib4), can Maturity-Based Adaptive Evolution identify which sub-theory is *closer* (lower MFPT + smaller `Expr.size`) to a target family of theorems and stash bridge lemmas between them?
- **Falsification Bar:** Disconfirmed if adaptive routing fails to outperform Vanilla on Held-Out Mathlib4/`Lib/` theorems by $\ge 20\%$ on compression or MFPT, or if stashed lemmas fail to transfer across modules (`reuse = 0%`).

### Scale 3 — Library-Level Representation Discovery *(LONG-TERM — Full RH / `grh` -> `grh-compact`)*
- **Question:** Given a massive machine-assisted formalization (300k–490k LOC), can dependency-motif clustering (`Jaccard(USES_IN_PROOF)`) + kernel `Expr.size` + MFPT automatically propose new intermediate abstractions/interfaces that refactor an entire sub-library into a smaller, cleaner mathematical coordinate system?

---

## 4. The Copy-on-Write (CoW) Overlay Architecture & Isolation Model

A critical architectural principle of this system is that **the upstream mathematical library is never destructively mutated in place**:

```text
┌────────────────────────────────────────────────────────────────────────┐
│                   Immutable Base Layer (Golden Master)                 │
│         Mathlib4 + Pinned Corpus in RelateDB (24,618 declarations)     │
│                     [READ-ONLY, STATIC GROUND TRUTH]                   │
└──────────────────────────────────┬─────────────────────────────────────┘
                                   │
                                   ▼
┌────────────────────────────────────────────────────────────────────────┐
│             Experiment Working Overlay (Scoped to Run ID)              │
│  - Synthesized & kernel-verified helper lemmas (`:Declaration`)        │
│  - Ephemeral `[:PROVES]` & `[:SEE_ALSO]` bridge edges                  │
│  - StrategyWeights & empirical Markov transition policy                │
│             [ACCUMULATES DURING RUN, PROMOTED ON MERGE]                │
└────────────────────────────────────────────────────────────────────────┘
```

1. **Copy-on-Write (CoW) Scientific Isolation:** Every benchmark run clones the Golden Master into an ephemeral, run-scoped database (`leanbench-db-<run_id>`). Experiments $N$ and $N+1$ both start from the exact same pure mathematical baseline, guaranteeing **zero cross-experiment contamination**.
2. **Branch & Promotion Lifecycle:** The agent operates inside an evolutionary "overlay branch." Only when an overlay demonstrates statistically significant compression, held-out reuse, and lower MFPT across all epochs are those stashed lemmas eligible for permanent upstream merge.
3. **Pure Replayability:** Every run artifact (`results/*.json`) records the exact overlay delta (lemma ASTs, signatures, tool traces), enabling bitwise replay from the Golden Master at any time.

---

## 5. Guardrails Against Self-Deception

1. **Held-Out Generalization Is Mandatory:** A basis $B$ only counts as "closer math" if it reduces `Expr.size` and `FullMFPT` on **unseen held-out theorems**—never on Train alone.
2. **Library Bloat Penalty:** Stashing low-utility lemmas clutters context and increases MFPT (observed directly in Iteration 2 when `cap_2_global` starved `R1`/`R2`). Useful abstractions MUST pay for their retrieval cost in realized held-out MFPT reduction.
3. **Kernel Ground Truth Only:** Every claim is gated by Lean's kernel (`0 sorry`, `{propext, Quot.sound, Classical.choice}`, exact `Expr.size` and `UsedConstants`) inside `--network none --read-only` isolation.

---

## 6. Verified Literature Grounding

Each pillar of this meta-hypothesis maps to established results in mathematical logic, information theory, Markov graph geometry, and neuro-symbolic library learning:

| Pillar | Citation | Verified Identifier | Connection to Track B |
| :--- | :--- | :--- | :--- |
| **Proof-Length Speedup from Abstraction** | K. Gödel (1936), *Über die Länge von Beweisen* (*On the Length of Proofs*), *Ergebnisse eines mathematischen Kolloquiums* 7, pp. 23–24 | Classic result (collected in *Kurt Gödel: Collected Works*, Vol. I, OUP 1986) | Stepping up a level of abstraction (lemmas / richer formal basis) produces non-elementary reductions in shortest proof length. |
| **Corpus Compression as Optimal Theory (MDL)** | J. Rissanen (1978), *Modeling by shortest data description*, *Automatica* 14(5), pp. 465–471 | DOI: [`10.1016/0005-1098(78)90005-5`](https://doi.org/10.1016/0005-1098(78)90005-5) | Formalizes "best mathematical basis" as minimizing joint description length across a corpus (`Expr.size` on held-out theorems), not single-proof golfing. |
| **Graph Distance via MFPT & Hitting Times** | J. G. Kemeny & J. L. Snell (1960/1976), *Finite Markov Chains* (Springer); L. Lovász (1993), *Random Walks on Graphs: A Survey*, *Combinatorics, Paul Erdős is Eighty*, Vol. 2, pp. 1–46 | Springer ISBN `978-0-387-90192-3` / Bolyai Soc. Math. Studies Vol. 2 | Defines Mean First-Passage Time (`solve.MFPTToTarget`) and hitting times as an operational distance metric on dependency graphs. |
| **Wake-Sleep Library Learning** | K. Ellis et al. (PLDI 2021), *DreamCoder: Bootstrapping Inductive Program Synthesis with Wake-Sleep Library Learning* | [`arXiv:2006.08381`](https://arxiv.org/abs/2006.08381) | Iteratively refactoring solutions into reusable primitives shrinks search depth for harder downstream tasks. |
| **Corpus-Guided Abstraction Search** | M. Bowers et al. (POPL 2023), *Top-Down Synthesis for Library Learning* (**Stitch**) | [`arXiv:2211.16605`](https://arxiv.org/abs/2211.16605) | Directly optimizes corpus-wide compression when selecting abstractions. |
| **Neural Lemma Extraction in Formal Proofs** | J. Zhou et al. (ICLR 2024), *REFACTOR: Learning to Extract Theorems from Proofs* | [`arXiv:2310.16911`](https://arxiv.org/abs/2310.16911) | Extracts reusable sub-proofs as standalone lemmas to shorten formal proofs and reduce prover search depth. |
| **LLM Theorem Proving with Growing Libraries** | H. Wang et al. (ICLR 2024 Oral), *LEGO-Prover: Neural Theorem Proving with Growing Libraries* | [`arXiv:2310.00656`](https://arxiv.org/abs/2310.00656) | Evolves a verified lemma library alongside an LLM prover to solve harder held-out theorems. |

