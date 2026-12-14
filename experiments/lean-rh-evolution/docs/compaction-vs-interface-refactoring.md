# Analysis: AST Kernel Compaction vs. Syntactic Re-Labeling & Hiding

**Core Question:** Did we actually compact the mathematical syntax tree, or did we just re-label / sweep the complexity under the rug behind helper lemma definitions?

---

## 1. The Two Distinct Modes of Value

### Mode A: True AST Reduction (Eliminating Dead Math & Tactic Bloat)
In examples like `m5_abs_weighted_three_le`:
- **The Baseline:** `nlinarith` was generating a giant, unreadable decision tree with **148,481 raw AST nodes**.
- **The Evolved Proof:** Replaced with a direct 2-line algebraic rewrite.
- **The Reality:** **True mathematical compression (-98.6%).** The bloated SAT certificate is completely eliminated from the compiled `.olean` environment.

---

### Mode B: Architectural Re-Factoring (Sweeping vs. Reusable Public Interfaces)
In examples like `rh4_colength_chain_weaken`:
- **The Baseline:** 15 lines of repetitive, inlined matrix unpacking (**4,444 AST nodes**).
- **The Evolved Target:** `rh1_colength_of_dvd (rh1_colength_of_dvd hMN hz1) hz2` (**643 AST nodes**).
- **The Reality:** 
  - If you look *only* at `rh4`, it shrank by **-85.5%**.
  - But `rh1` itself has **2,351 AST nodes**.
  - Total system AST for proving both: $2,351 + 643 = 2,994$ nodes (still a **net 32.6% true reduction** compared to $4,444$).
  - **The Real Mathematical Win:** Amortization! When 10 subsequent theorems in the RH reduction reuse `rh1`, each one becomes a 1-line, 600-node proof instead of copying and pasting 4,400 nodes of matrix unpacking every time.

---

## 2. Why the Lean Community Values BOTH

| Dimension | Pure AST Shrinkage (Mode A) | Public Interface Abstraction (Mode B) |
| :--- | :--- | :--- |
| **Compiler Impact** | Smaller binary `.olean` size, faster compilation. | Clean dependency graph, parallelizable module boundaries. |
| **Human Impact** | Eliminates unreadable tactic bloat. | **Provides the right vocabulary.** A human reads `rh1` once, understands the concept ("colength divisibility weakens along submodules"), and never has to parse low-level matrix indices again. |
| **Long-Term Corpus Health** | Stops CI heartbeat explosion. | Enables subsequent formalizers to build larger theories on top of clean building blocks. |
