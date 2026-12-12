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

## 4. Guardrails Against Self-Deception

1. **Held-Out Generalization Is Mandatory:** A basis $B$ only counts as "closer math" if it reduces `Expr.size` and `FullMFPT` on **unseen held-out theorems**—never on Train alone.
2. **Library Bloat Penalty:** Stashing low-utility lemmas clutters context and increases MFPT (observed directly in Iteration 2 when `cap_2_global` starved `R1`/`R2`). Useful abstractions MUST pay for their retrieval cost in realized held-out MFPT reduction.
3. **Kernel Ground Truth Only:** Every claim is gated by Lean's kernel (`0 sorry`, `{propext, Quot.sound, Classical.choice}`, exact `Expr.size` and `UsedConstants`) inside `--network none --read-only` isolation.
