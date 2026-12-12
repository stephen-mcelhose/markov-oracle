# Lean 4, Type Theory & Proof Foundations

> **Connection Hook:** Grounds what *Proof* means formally vs. empirically (*Evidence Ladder*), and how `uses_in_proof` tracks exact dependency/provenance links from raw observations to promoted rules.

## Lean 4 & Formal Proof Assistants
- **Lean 4 Documentation:** https://lean-lang.org/documentation/
- **Theorem Proving in Lean 4 (TPIL4):** https://leanprover.github.io/theorem_proving_in_lean4/
- **Functional Programming in Lean:** https://lean-lang.org/functional_programming_in_lean/
- **Mathlib4 Docs:** https://leanprover-community.github.io/mathlib4_docs/
- **Proof Assistant (overview):** https://en.wikipedia.org/wiki/Proof_assistant

## Core Concepts to Interconnect
- **Curry–Howard Correspondence** (propositions as types, proofs as programs): https://en.wikipedia.org/wiki/Curry%E2%80%93Howard_correspondence
- **Dependent Type Theory:** https://en.wikipedia.org/wiki/Dependent_type
- **Proof Term / Proof Object** (auditable witness vs. unverified claim): https://en.wikipedia.org/wiki/Proof_object
- **Deductive Proof vs. Empirical Confirmation** (why software experiments use an *Evidence Ladder* unless formally verified): https://plato.stanford.edu/entries/confirmation/
- **Data Provenance / Lineage** (`uses_in_proof` dependency DAGs): https://en.wikipedia.org/wiki/Data_lineage

## Open Links (To Fill In)
- Mapping `uses_in_proof` in our Proposal schema to a typed dependency graph (so invalidating an upstream trace/assumption flags every downstream rule that depended on it).
