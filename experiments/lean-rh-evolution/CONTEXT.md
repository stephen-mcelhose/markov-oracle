# Lean 4 Proof-Simplification Domain Glossary (`CONTEXT.md`)

Verified against primary sources: `leanprover-community/riemann-hypothesis` (`5854bac5896b`, Lean `v4.37.0-rc1`: `GUIDE.md`, `CONTENTS.md`, `src/Statements.lean`, `src/Main.lean`, `src/Lib/Base.lean`, `src/New/Main.lean`, `src/New/Reduction/Lattices/Colength.lean`), Lean 4 `ConstantInfo` kernel definitions, and `docs/research/lean-and-proof.md`.

---

## Core Concepts (Nodes)

### Module (`:Module`)
A `.lean` compilation unit under Lean 4's module system (`module` header, e.g., `New.Reduction.Lattices.Colength`). Owns declarations and declares `public` or `private` imports of other local or external (`Mathlib.*`, `TauCeti.*`, `Aesop.*`) modules.

_Avoid:_ Treating file paths as bare module names without dot-normalization; dropping external dependency modules from `[:IMPORTS]` edges.

### Declaration (`:Declaration`)
Any top-level Lean 4 `ConstantInfo` entry, uniquely keyed by its **fully qualified Lean name** (incorporating enclosing `namespace` prefixes, e.g., `New.ColengthDvd.trans`). Uses a single `:Declaration` label carrying `kernel_kind` (`thm`, `def`, `induct`, `ctor`, `rec`, `axiom`, `opaque`, `quot`), `surface_kind` (`theorem`, `lemma`, `def`, `abbrev`, `structure`, `class`, `instance`, `inductive`), `visibility` (`public`, `private`, `protected`), `exposed` (whether inside `@[expose] public section`), `is_prop`, and its inline `signature` (plus `usage_example` when `origin = "agent_stashed"`) so hubs remain **schema-bearing**.

_Avoid:_ Splitting `:Theorem` and `:Lemma` into separate node labels (the Lean kernel treats both as `thmInfo`); keying declarations by unqualified short names (`trans`, `of_le`); creating pointer-only summary nodes without inline type signatures.

### Proof (`:Proof`)
A deductive proof artifact attached to a `Prop` declaration (`is_prop = true`). Distinguished cleanly by `verification_status`:
- **`static_source`** (Phase 0 text-only ingest): carries static surface metrics (`source_lines`, `proof_lines`, `tactic_count`, `has_sorry`) used strictly for hotspot candidate ranking—never treated as verified simplification.
- **`kernel_verified`** (Phases 1–3 containerized Lean kernel): Curry–Howard proof term compiled with zero errors, zero `sorry`, and standard axioms only (`{propext, Quot.sound, Classical.choice}`), carrying `proof_term_size` (`Expr.size`), `heartbeats`, and `verified_axioms`.

Distinct from empirical **Evidence** (observational trajectories, pass rates, MFPT metrics graded on an *Evidence Ladder*). A single `:Declaration` may have multiple `:Proof` revisions across evolutionary epochs (original vs. simplified).

_Avoid:_ Equating static line counts or empirical pass rates with formal deductive proof; calling `aesop`/`simp_all` line-shortening "simplification" without checking kernel `Expr.size`, heartbeats, and cross-theorem reuse.

### Axiom (`:Axiom`)
A foundational kernel assumption (`propext`, `Quot.sound`, `Classical.choice`, or forbidden `sorryAx` / custom axioms) audited transitively via `#print axioms`.

### Attribute (`:Attribute`)
Compiler, elaborator, or tactic metadata attached to a declaration or section (`@[simp]`, `@[expose]`, `@[instance]`, `@[ext]`, `@[fun_prop]`).

---

## Core Relationships (Edges)

- **`[:IMPORTS]`** (`:Module → :Module`): Module import dependency (`visibility: public | private`). Targets both local corpus modules and external library modules (`is_external: true`).
- **`[:DEFINED_IN]`** (`:Declaration → :Module`): Owning compilation unit (replaces naive `:IN_MODULE`).
- **`[:HAS_PROOF]`** (`:Declaration → :Proof`): Links a `Prop` declaration to its static source or kernel-verified proof revisions.
- **`[:MENTIONS_IN_TYPE]`** (`:Declaration → :Declaration`): Constants appearing in the **type signature** (invariant under proof simplification).
- **`[:USES_IN_PROOF]`** (`:Proof → :Declaration` or projected `:Declaration → :Declaration`): Constants referenced inside the **proof term / body** (mutable during simplification; provenance/dependency DAG).
- **`[:DEPENDS_ON_AXIOM]`** (`:Proof → :Axiom`): Transitive kernel axiom audit edge.
- **`[:HAS_ATTRIBUTE]`** (`:Declaration → :Attribute`): Tactic/elaborator hook.
- **`[:SEE_ALSO]`** (`:Declaration → :Declaration`): Optimizer-learned shortcut edge (`created_by: oracle_optimizer`).
