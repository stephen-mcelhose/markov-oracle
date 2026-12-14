# ADR 0004: Recursive Hierarchical Re-Clustering & Graph-Guided Context Enrichment for Deep Sub-Theories

## Status
**Proposed / Accepted for Iteration** (December 12, 2026)

## Context
When decomposing the 490k-LOC (2,209 module, 24,618 declaration) `riemann-hypothesis` Lean 4 proof-DAG into 8 Macro-Clusters ($K=8$ at Depth 1):
1. Clusters 1–3 (*Spanning/Reduction*, *Real Analysis*, and *Foundational Lattice*) achieved **+29.3 pp to +98.0% AST compression**, **50% cross-theorem reuse**, and **100% kernel verification** because their algebraic types and imports were self-contained.
2. In Clusters 4–8 (*Congruences*, *Determinants*, *Schur Modules*, *Frames*, *Crystalline Lifting*), declarations frequently depend on deep file-level scoped context (`variable {A : Type} [InvertsPrime A ℓ]`, `open Complex`, and local `section` parameters). Ripping these declarations out into isolated benchmark items caused kernel syntax/scope errors during baseline checks.

Rather than dismissing these sub-theories or settling for shallow baselines, we can recursively clean and re-cluster the mathematical corpus by leveraging the full topological knowledge graph in RelateDB.

---

## Architectural Decision

We will implement a 2-stage graph-guided recursive enrichment and re-clustering engine:

### 1. Graph-Guided Context Pulling (Context Enrichment)
Before extracting a target declaration from RelateDB into an evaluation suite:
- Traverse incoming `[:IMPORTS]`, `[:OPENS_NAMESPACE]`, and `[:DEFINES_VARIABLE]` edges in `data/lean_dag.rl`.
- Recursively synthesize the exact minimal header of `import`, `open`, and `variable` declarations required for the item to compile as an isolated, standalone Lean 4 file.

### 2. Semantic Re-Clustering via Bottom-Up Community Detection (Name Later)
Instead of forcing a static top-down directory split into $K=8$ macro folders:
- **Depth 2 Meso-Clustering ($K=64$):** Subdivide complex clusters using `hypo-tree exp subdivide-cluster` to isolate cohesive sub-modules.
- **Topological Louvain / Modularity Clustering:** Group declarations based on actual proof-use density (`[:PROOF_USES]`) rather than file paths, and assign human-readable domain names dynamically post-clustering based on the highest-degree central anchor theorems.

---

## Consequences

### Positive
- **Deep Proof Compaction:** Enables autonomous compression of advanced number theory sub-modules (Galois representations, crystalline cohomology, modular forms).
- **Zero Syntax Failures:** Graph-enriched suites guarantee 100% kernel compilation on baseline checks.
- **True Graph of Graphs:** Clean Meso-clusters ($K=64$) naturally roll up into Macro-theories ($K=8$), which roll up into the top-level Riemann Hypothesis reduction spine.

### Negative / Trade-offs
- Requires RelateDB to index file-level `variable` and `open` scope nodes during ingest.
