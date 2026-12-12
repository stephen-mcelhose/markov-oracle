# Category Theory Foundations

> **Connection Hook:** Models `Stream -> Strategy -> Proposal` as composable morphisms, **backpropagation** via bidirectional optics/lenses, and **sink contraction** via quotients/adjunctions.

## Primary Indexes & References
- **nLab (Category Theory index):** https://ncatlab.org/nlab/show/category+theory
- **Category Theory (Wikipedia):** https://en.wikipedia.org/wiki/Category_theory
- **Bartosz Milewski — Category Theory for Programmers:** https://bartoszmilewski.com/2014/10/28/category-theory-for-programmers-the-preface/

## Core Concepts to Interconnect
- **Category, Objects & Morphisms (Composition & Identity):** https://en.wikipedia.org/wiki/Category_(mathematics)
- **Functor** (structure-preserving map between domains, e.g., raw trace stream → graph or Drain template space): https://en.wikipedia.org/wiki/Functor
- **Natural Transformation** (principled translation between two strategies over the same stream): https://en.wikipedia.org/wiki/Natural_transformation
- **Monad / Comonad** (effectful streams, context-carrying computations, cadences): https://en.wikipedia.org/wiki/Monad_(category_theory)
- **Adjunction & Galois Connection** (abstraction ↔ concretization between raw traces and compressed rules): https://en.wikipedia.org/wiki/Adjoint_functors
- **Optics / Lenses & Backprop as a Category** (forward pass + backward gradient/signal update):
  - *Backprop as Functor* (Fong, Spivak, Tuyéras): https://arxiv.org/abs/1711.10455
  - *Profunctor Optics / Lenses* (nLab): https://ncatlab.org/nlab/show/lens+(in+computer+science)
- **Quotient Category / Equivalence Relations** (collapsing equivalent error/trajectory states in Drain & `catrace`): https://ncatlab.org/nlab/show/quotient+category

## Open Links (To Fill In)
- Whether `Drain`, `catrace`, and `prompt-rewriter` form functors out of the same Trace Stream category, and how composing Inline (`NOW`) + Live (`A NOW`) + Batch (`later`) behaves under monoidal / functorial composition.
