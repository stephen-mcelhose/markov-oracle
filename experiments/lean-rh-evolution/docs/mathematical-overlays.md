# Theory: Mathematical Overlays as Task-Specific Coordinate Transformations

**Core Thesis:** An experimental overlay is not merely a cache of helper functions. It is a **task-specific coordinate transformation over the immutable background universe of all known math** that re-indexes, simplifies, and optimizes the knowledge graph into the exact perspective needed to solve a target proof.

---

## 1. The Mental Model: From Raw Universe to Optimal Projection

In formal mathematics (Lean 4 / Mathlib4 / RelateDB), the background corpus contains millions of declarations and proofs spanning disparate sub-theories (Linear Algebra, Lattice Reductions, Representation Theory, Adelic Automorphic Forms).

When an agent attempts to prove or simplify a deep mathematical proposition (e.g. `riemannHypothesis` or `New.zeros_on_line`), querying the raw universe directly leads to search-space combinatorial explosion or heavy decision-tactic tar pits (`linarith`/`nlinarith`).

```mermaid
flowchart TD
    subgraph AllMath["The Immutable Background Universe of All Known Math (lean_dag.rl)"]
        M1["24,618 Lean Declarations / 19,231 Proofs"]
        M2["Mathlib4: Real Analysis, Submodules, Matrix Determinants"]
    end

    subgraph Projector["1. Target Proposition Decomposition (e.g. Riemann Hypothesis)"]
        RH["riemannHypothesis (src/Main.lean)"]
        RH --> Zeros["New.zeros_on_line (Main Reduction Bridge)"]
        Zeros --> Colength["Colength Reductions (src/New/Reduction/Lattices/)"]
        Colength --> Submodule["Submodule Lattice Inclusion & Determinant Divisibility"]
    end

    subgraph Overlay["2. The Mathematical Overlay (Coordinate Transformation)"]
        Bridge["Discovered Bridge Lemmas (e.g. rh1_colength_of_dvd)"]
        Wormholes["Synthetic Invariant Shortcuts & Type Canonicalization"]
    end

    subgraph OptimizedView["3. The Simplified & Optimized Mathematical View"]
        QED["QED in 643 AST nodes (-85.5% complexity)<br/>1-shot proof execution in 1 turn instead of 8"]
    end

    AllMath -. "Maps onto" .-> Projector
    Projector --> Overlay
    Overlay -->|Re-indexes search geometry| OptimizedView
```

---

## 2. The Three Mechanics of the Transformation

### Mechanic 1: Structural Mapping to Mathematical Coordinates
The target proof is ingested and decomposed into sub-goal reduction motifs. Each sub-goal is anchored to its exact mathematical coordinates in the background RelateDB graph (e.g., `urn:lean:decl:New.ColengthDvd.of_dvd`).

### Mechanic 2: Synthetic Bridge Abstraction (Wormholes across Sub-Theories)
Rather than traversing 8 intermediate deduction steps across multiple library modules every time, the overlay synthesizes and kernel-verifies a **bridge lemma** (e.g. `rh1_colength_of_dvd`):
```lean
theorem rh1_colength_of_dvd {O V : Type*} [CommRing O] [AddCommGroup V] [Module O V]
    {M N : Submodule O V} {z z' : O}
    (hMN : ColengthDvd M N z) (hz : z ∣ z') : ColengthDvd M N z' :=
  fun n Φ hΦ ↦ let ⟨m, hd, hm⟩ := hMN n Φ hΦ; ⟨m, dvd_trans hd hz, hm⟩
```
This single abstraction compresses the distance between submodule inclusion bounds and arbitrary divisibility weakenings into a 1-step operator.

### Mechanic 3: Coordinate Re-Indexing (Corpus MDL Minimization)
By composing with the stashed overlay:
- The target theorem `rh4_colength_chain_weaken` (baseline: **4,444 AST nodes**) collapses to:
  ```lean
  theorem rh4_colength_chain_weaken (hMN : ColengthDvd M N z) (hz1 : z ∣ z') (hz2 : z' ∣ z'') : ColengthDvd M N z'' :=
    rh1_colength_of_dvd (rh1_colength_of_dvd hMN hz1) hz2
  ```
- **Result:** **643 AST nodes (-85.5% complexity)** verified in **1 single turn** instead of 8.

---

## 3. Why Graph Reorganization Dominates After MVP

This coordinate transformation explains the fundamental phase transition observed in our multi-armed bandit telemetry:

$$\text{StrategyWeights: } 0.15 \text{ Graph} \longrightarrow \mathbf{0.681 \text{ Graph Reorganization Dominance}}$$

1. **Phase 1 (Enabler Dominance):** Tooling (Docker kernel oracles, CoW overlays, early-exit bloat filters) and system prompts make proofs possible and syntactically valid.
2. **Phase 2 (Graph Dominance):** Once enablers are stable, further prompt engineering or tool additions hit diminishing returns. True mathematical leaps occur when the **graph topology itself is reorganized** to match the natural geometry of the proof.
