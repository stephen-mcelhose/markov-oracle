# Project Glossary & Ubiquitous Language

**Scope:** Formal Verification, Neuro-Symbolic Proof Evolution, Graph Geometry, and Experiment Governance.  
**Hierarchy:** Organized by domain tier; all leaf terms are sorted **lexicographically**.

---

## 1. Formal Verification & Lean 4 Mechanics

* **Axiom Completeness:** The requirement that a candidate proof only relies on Lean 4 standard axioms ($\{\text{propext}, \text{Quot.sound}, \text{Classical.choice}\}$). A proof importing `sorryAx` is strictly unverified.
* **Compression Ratio (Validity Contract):** The percentage reduction in kernel proof-term complexity: $\frac{\text{Expr.size}_{\text{base}} - \text{Expr.size}_{\text{best}}}{\text{Expr.size}_{\text{base}}}$. Evaluates to strictly `0.0%` unless all four gates pass simultaneously: (1) `has_sorry = false`, (2) `standard_axioms_only = true`, (3) exact type signature match, and (4) recursive `Expr.size` extracted directly from compiled kernel `.thmInfo`.
* **Elaborator:** The Lean 4 compiler phase that translates high-level human-readable syntax and tactic scripts (`by simp`, `linarith`) into fully typed, explicit kernel lambda terms (`Expr`).
* **`Expr.size`:** The recursive structural node count of the elaborated Lean 4 kernel syntax tree (`.app`, `.lam`, `.forallE`, `.letE`, `.mdata`, `.proj`). This serves as the objective ground-truth metric for proof description length, independent of surface line count.
* **Heartbeat (Lean 4):** Lean 4's deterministic, hardware-independent computational work counter — roughly proportional to runtime memory allocations during elaboration, type-class synthesis, tactic execution, and kernel checking (`IO.getNumHeartbeats`). Lean's `maxHeartbeats` budget (default `200,000`) is measured in units of `1,000` raw heartbeats (`heartbeats = raw_heartbeats / 1000`). Accurate per-declaration attribution in Lean 4.37+ requires disabling async proof-body workers (`-D Elab.async=false`) and reading the target declaration's `[Elab.command]` trace node under `set_option trace.profiler.useHeartbeats true`. Distinct from `WallClockMs` (container wall-clock runtime), which is tracked separately.
* **Kernel Oracle:** A deterministic, sandboxed execution environment (Docker `--network none --read-only`) that invokes the official Lean 4 kernel compiler (`lean`) to validate candidate proofs, returning exact boolean verification status, axiom dependencies, `Expr.size`, and per-declaration Lean heartbeats.
* **`Lake` (Lean Make):** The official build system and package manager for Lean 4 that manages `lakefile.toml`, dependencies (e.g. Mathlib4), `.olean` artifact caches, and `LEAN_PATH` resolution.
* **`.olean`:** Lean 4's compiled binary object file format containing serialized environment declarations, proof terms, and type definitions.
* **Pareto Improvement (Proof Refactoring):** A verified refactoring (`0 sorry`, standard axioms only, identical type signature) that does not regress on either kernel `Expr.size` or per-declaration Lean 4 heartbeats (`candExpr <= baseExpr && candHB <= baseHB`) and strictly improves at least one (`candExpr < baseExpr || candHB < baseHB`). Enforced by `leanbench.IsParetoImprovement` (ADR 0006).
* **Proof Golfing (Local Golfing):** The practice of minimizing the surface character count, line count, or AST size of a *single* isolated proof using obscure combinators or heavy decision tactics (e.g. `aesop`, `simp_all`, `linarith`) without extracting reusable structure. Contrast with *Corpus MDL Compression*.
* **`sorryAx` / `sorry`:** Lean 4's built-in synthetic axiom used as a placeholder for unfinished proofs. Gated fail-closed by the oracle (`has_sorry = false`).
* **`UsedConstants`:** The exact list of global declarations and lemmas referenced inside an elaborated kernel proof object (extracted via `ConstantInfo.value!.getUsedConstants`). Used to verify cross-theorem reuse without relying on regex text matching.

---

## 2. Neuro-Symbolic Architecture & Graph Geometry

* **Abstraction Basis ($B$):** A curated subset of verified helper definitions, lemmas, and bridge theorems stashed into graph memory that collectively re-index the search space for a target problem domain.
* **Absorbing Markov Chain:** A mathematical model of agent tool-call trajectories where the terminal verified state (`QED` / `run:complete`) is an absorbing state, and intermediate tool/error states are transient.
* **Copy-on-Write (CoW) Overlay:** An ephemeral database snapshot cloned from the Golden Master at the start of a benchmark run. All agent mutations (stashed lemmas, dynamic edges) accumulate exclusively within this overlay and are discarded or merged upon run completion.
* **Golden Master:** The immutable, certified background RelateDB database (`lean_dag.rl`) containing the full static corpus (modules, declarations, dependency edges) ingested from a pinned Git commit.
* **Mean First-Passage Time (MFPT):** The expected number of tool-call state transitions required for an agent to travel from `START` to absorbing `QED` under transition matrix $P$ (computed via the fundamental matrix $N = (I - Q)^{-1}$).
* **RelateDB:** The embedded property graph database engine powering `lean_dag.rl`, queried via Cypher.
* **Spoke Retention ($R(s)$):** The probability that an agent trapped in an off-backbone error state $s$ (e.g. `lean_check_proof:error`) remains in an error loop rather than escaping back to the reasoning backbone or `QED`.
* **Spoke Retention Maximum (`MaxRetention`):** The maximum retention probability across all error states ($\max_s R(s)$). Values $\ge 0.85$ indicate pathological "tar pits".
* **`StrategyWeights`:** A normalized probability vector across agent optimization arms ($W = [w_{\text{tools}}, w_{\text{graph}}, w_{\text{prompt}}]$) updated multiplicatively via an Exp3 / Hedge multi-arm bandit based on realized held-out performance.

---

## 3. Information Theory & Learning Objectives

* **Corpus Minimum Description Length (Corpus MDL):** The total kernel description length of a family of proofs ($\sum_{t} \text{Expr.size}(t)$). Minimizing Corpus MDL across *held-out* theorems rewards true structural abstraction and penalizes local golfing.
* **Cross-Theorem Reuse Rate:** The percentage of held-out theorem trials whose kernel `UsedConstants` prove that the agent imported and composed lemmas stashed during training.
* **Library Learning:** An algorithmic paradigm (e.g. DreamCoder, Stitch, LEGO-Prover) where an agent iteratively solves tasks, refactors common sub-proofs into reusable library primitives, and leverages those primitives to solve harder downstream tasks.
* **Sub-Theory Selection:** The ability of an agent to navigate competing formal frameworks (e.g. generic `linarith` vs. targeted ordered-ring lemmas) and select the specific mathematical domain that yields smaller proof objects and lower MFPT.

---

## 4. Experiment Governance & Hypothesis-Tree Framework

* **Falsification Bar:** An explicitly pre-registered numerical threshold (e.g. `HeldOut PassRate < 80%` or `MaxRetention >= 0.85`) that strictly disconfirms a child hypothesis and triggers branch pruning.
* **Guided Experiment Cycle:** A 6-step single-knob pre-registration loop: Observe $\to$ Ideate & Pre-Register $\to$ Select & Sandbox $\to$ Dispatch $\to$ Backpropagate $\to$ Decide (tree-structured branching and backpropagation inspired by *Arbor HTR*, arXiv:2606.11926).
* **Guided Hypothesis Tree (HTR):** A persistent, hierarchical research tree where every node records a speculative hypothesis, an isolated single-knob change ($\Delta \theta$), raw unmutated JSON telemetry, and causal lessons learned.
* **Single-Knob Cadence:** The experimental discipline of turning exactly one independent parameter between successive iterations (e.g. changing only `discovery_policy` while holding `stash_budget` constant) to guarantee strict causal attribution.
* **Worktree Isolation:** Developing and evaluating features inside isolated Git worktrees (`.worktrees/<branch>`) with fail-closed container boundaries, ensuring zero host contamination or secret exposure.
