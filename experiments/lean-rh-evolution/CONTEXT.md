# Lean 4 Proof-Simplification Domain Glossary (`CONTEXT.md`)

> **Status: Preliminary Research (Working Draft).**  
> This glossary captures initial domain terminology from a read-only spike on `leanprover-community/riemann-hypothesis` (`src/Statements.lean`, `src/Main.lean`, Lean 4.37) and `docs/research/lean-and-proof.md`. **The executing agent MUST consult primary source documents** (cloned Lean `.lean` sources, Lean 4 `ConstantInfo` kernel docs, TPIL4, Mathlib4, and `docs/research/*.md`) to verify, challenge, and sharpen every term before locking the RelateDB schema DDL.

---

## Core Concepts (Nodes)

### Module (`:Module`)
A `.lean` compilation unit (Lean 4.37 `module` header). Owns declarations and declares `public` or `private` imports of other modules.

### Declaration (`:Declaration`)
Any top-level Lean 4 `ConstantInfo` entry. Prefer a single `:Declaration` node with `kernel_kind` (`thm`, `def`, `induct`, `ctor`, `rec`, `axiom`, `opaque`, `quot`) and `surface_kind` (`theorem`, `lemma`, `def`, `abbrev`, `structure`, `class`, `instance`) rather than splitting `:Theorem` and `:Lemma` (the Lean kernel treats both as `thmInfo`). Must store its exact `signature` inline so hubs remain **schema-bearing**.

_Avoid:_ Splitting `:Theorem` and `:Lemma` into separate node labels; pointer-only summary nodes without inline type signatures.

### Proof (`:Proof`)
A kernel-verified **deductive proof object** (Curry–Howard proof term witnessing a `Prop` type, compiled with zero `sorry` and only standard axioms `{propext, Quot.sound, Classical.choice}`). Distinct from empirical **Evidence** (observational traces, pass rates, MFPT metrics graded on an *Evidence Ladder*). A single `:Declaration` (`is_prop = true`) may have multiple candidate `:Proof` revisions over evolutionary epochs (original vs. simplified), each carrying `proof_term_size`, `heartbeats`, and `verified_axioms`.

_Avoid:_ Equating empirical pass rates or tactic line counts with formal deductive proof; calling `aesop`/`simp_all` line-shortening "simplification" without checking kernel proof-term complexity and cross-theorem reuse.

### Axiom (`:Axiom`)
A foundational kernel assumption (`propext`, `Quot.sound`, `Classical.choice`, or forbidden `sorryAx` / custom axioms) audited transitively via `#print axioms`.

### Attribute (`:Attribute`)
Compiler or tactic metadata attached to a declaration (`@[simp]`, `@[expose]`, `@[instance]`, `@[ext]`, `@[fun_prop]`).

---

## Core Relationships (Edges)

- **`[:IMPORTS]`** (`:Module → :Module`): Module import dependency (`visibility: public | private`).
- **`[:DEFINED_IN]`** (`:Declaration → :Module`): Owning compilation unit (replaces naive `:IN_MODULE`).
- **`[:HAS_PROOF]`** (`:Declaration → :Proof`): Links a `Prop` declaration to its original or candidate simplified proof objects.
- **`[:MENTIONS_IN_TYPE]`** (`:Declaration → :Declaration`): Constants appearing in the **type signature** (invariant under proof simplification).
- **`[:USES_IN_PROOF]`** (`:Proof → :Declaration` or projected `:Declaration → :Declaration`): Constants referenced inside the **proof term / body** (mutable during simplification; provenance/dependency DAG).
- **`[:DEPENDS_ON_AXIOM]`** (`:Proof → :Axiom`): Transitive kernel axiom audit edge.
- **`[:HAS_ATTRIBUTE]`** (`:Declaration → :Attribute`): Tactic/elaborator hook.
- **`[:SEE_ALSO]`** (`:Declaration → :Declaration`): Optimizer-learned shortcut edge (`created_by: oracle_optimizer`).
