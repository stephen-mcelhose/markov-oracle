# Downstream Value & Mathematical Impact Tracking

**Context:** Quantifying the real-world mathematical and engineering value of neuro-symbolic proof evolution over the 490,000-line `riemann-hypothesis` corpus and Mathlib4.  
**Audience:** Downstream mathematicians, Lean 4 maintainers, and formal verification referees.

---

## 1. The Three Downstream Impact Vectors

```mermaid
flowchart TD
    Raw["Raw AI Formalization Sprawl (490k LOC, 150k+ AST nodes/proof)"] --> Evolve["Neuro-Symbolic Proof Evolution (Overlay Re-Indexing)"]

    Evolve --> V1["Vector 1: Human Cognitive Inspectability<br/>- Refactors repetitive case-splits into named bridge lemmas<br/>- Exposes the clean mathematical spine for human referees"]
    Evolve --> V2["Vector 2: Compiler & Maintenance Robustness<br/>- Eliminates fragile decision-tactic bloat (linarith/nlinarith)<br/>- 50%–98% AST compression slashes CI compile times"]
    Evolve --> V3["Vector 3: Reusable API for Downstream Number Theory<br/>- Extracts isolated p-adic Hodge, colength, and Siegel-Weil lemmas<br/>- Unblocks downstream work on BSD, Langlands, and automorphic forms"]
```

---

## 2. Longitudinal Value Scorecard (Benchmark vs. Evolved Baseline)

| Sub-Theory / Milestone | Downstream Mathematical Value | Baseline AST / Tactic Bloat | Evolved Term (`EvolvedProofs.lean`) | Compression & Efficiency Delta |
| :--- | :--- | :--- | :--- | :--- |
| **Lattice Colengths (`Colength.lean`)** | Standardizes divisibility weakening across submodule reductions | `4,444` nodes (`rcases` + manual existential unpacking in 8 turns) | `643` nodes (1-shot composition via `rh1_colength_of_dvd`) | **-85.5% AST size**, **1 turn vs 8 turns**, 0 `sorry` |
| **Real Ordered Rings & Norms (Mathlib `ℝ`)** | Replaces heavy `nlinarith` certificates with exact 3-term triangle bounds | `148,481` nodes (Mathlib decision tactic AST bloat) | `2,115` nodes (direct composition with `abs_add_three_le`) | **-98.6% AST size**, eliminates compilation timeouts |
| **Top-Level RH Reduction (`New/Main.lean`)** | Distills the half-plane $\to$ critical-line bridge into human-readable lambda form | `2,840` nodes (scaffolded `by_contra`, `rcases`, `have`) | `1,163` nodes (pure lambda destructor term) | **-59.0% AST size**, immediate syntactic referee transparency |

---

## 3. Recurring Inspection & Comparison Checklist

At every milestone (Tracks B.1, B.2, B.3), run this 4-step audit to track downstream impact:

1. **Referee Inspectability Check:**
   - Can a human number theorist read the evolved proof in `EvolvedProofs.lean` without reading intermediate tactic state?
   - Is the extracted lemma given a canonical, descriptive name conforming to Mathlib naming standards?
2. **Deterministic Kernel Health Check:**
   - Does `lean EvolvedProofs.lean` compile with **0 `sorry`** and **standard axioms only** (`{propext, Quot.sound, Classical.choice}`)?
3. **Corpus Description Length Delta:**
   - Does `hypo-tree exp grade` confirm a net reduction in joint description length ($\sum_t \text{Expr.size}(t)$)?
4. **Overlay Topology Inspection:**
   - Run `hypo-tree exp export-graph <results.json> --format html --out /tmp/overlay.html && open /tmp/overlay.html` to verify that bridge lemmas form clean multi-theorem reuse hubs rather than isolated singletons.
