# Markov-Oracle: Adaptive Proof Evolution & Mathematical Basis Discovery

> **One-Sentence Executive Summary:**  
> A neuro-symbolic research system that uses maturity-guided evolutionary strategies and Lean 4 kernel verification to **automatically refactor machine-bloated formal proofs into minimal, reusable, human-understandable mathematical libraries.**

---

## 1. The Core Problem: AI Proof Sprawl

When Large Language Models generate formal proofs (in Lean 4, Isabelle, or Coq), they produce verbose, repetitive, brute-force solutions—relying on heavy decision tactics (`linarith`, `nlinarith`) or unrolled inductions. While syntactically valid, these proofs suffer from severe pathology:
1. **Zero Library Learning:** The LLM solves each theorem in isolation, re-deriving the same algebraic lemmas over and over without building cumulative domain abstractions.
2. **Exploding AST Complexity:** A 1-line tactic call like `linarith` frequently emits **15,000 to 150,000+ kernel `Expr` nodes**, inflating compilation times, memory usage, and `.olean` cache sizes.
3. **Unreviewable Machine Sprawl:** Mathematicians and maintainers cannot audit, maintain, or upstream machine-generated proofs because they lack modular, human-understandable structure.

---

## 2. What This System Actually Does

Instead of prompting an LLM to prove theorems one by one in stateless isolation, **Markov-Oracle creates an evolutionary learning loop backed by formal verification**:

```text
 ┌───────────────────────────┐         ┌───────────────────────────┐
 │   1. Persistent Memory    │         │ 2. Proof-Carrying Stash   │
 │   Graph (RelateDB)        ├────────►│   & Lean Kernel Oracle    │
 │   24,618 declarations     │         │   Strict 0-sorry gate     │
 └─────────────▲─────────────┘         └─────────────┬─────────────┘
               │                                     │
               │         ┌───────────────────┐       │
               │         │ 3. Held-Out MDL & │       │
               └─────────┤   MFPT Evaluation │◄──────┘
                         │   Measures reuse  │
                         └───────────────────┘
```

1. **Persistent Knowledge Graph (`lean_dag.rl`):** Indexes the full formal library (24,618 declarations, 19,231 proofs) in RelateDB so the agent can traverse topological neighborhoods and inspect exact type signatures.
2. **Proof-Carrying Lemma Stashing (`lean_stash_lemma`):** When the agent proves a step, it extracts intermediate lemmas. An isolated, non-root Docker Lean 4 kernel oracle compiles the lemma in isolation (`0 sorry`, standard axioms only).
3. **Held-Out Basis Evaluation:** On unseen held-out theorems, the system measures whether the newly synthesized lemma basis:
   - **Compresses Description Length:** Cuts compiled kernel `Expr.size` without local golfing.
   - **Reduces Reasoning Distance (MFPT):** Lowers the Mean First-Passage Time and eliminates error-spoke tar pits.
   - **Generalizes Across Problems:** Transfers directly to unseen theorems via kernel `UsedConstants`.

---

## 3. What Has Been Proven So Far

| Benchmark Scale | Problem Domain | Baseline Tactic | Realized Adaptive Outcome |
| :--- | :--- | :--- | :--- |
| **Scale 1** (Core `Nat`) | Arithmetic & list induction | Unrolled inductions | **70.0%** kernel `Expr.size` compression (+34% rel vs. Vanilla); **50.0%** held-out reuse (`R3`: 2,712 $\to$ 173 nodes, **-93.6%**); **-20%** fewer LLM calls. |
| **Scale 2** (Mathlib4 `ℝ`) | Real analysis & norm bounds | `linarith` / `nlinarith` certificates | **-39.3%** fewer LLM calls (`17` vs `28`); **-25.3%** lower `FullMFPT` (`2.15` vs `2.88`); **MaxRetention cut $0.30 \to 0.043$**; **33.3%** cross-theorem bridge reuse. |

---

## 4. Key Architectural & Governance Invariants

- **Copy-on-Write (CoW) Isolation:** The Golden Master corpus is strictly read-only. Every benchmark run executes in an ephemeral working overlay (`leanbench-db-<run_id>`), guaranteeing **zero cross-experiment contamination**.
- **Fail-Closed Docker Oracle:** Proof execution is strictly confined to non-root Docker containers (`--network none --read-only --cap-drop ALL`, zero host credential mounts).
- **Arbor Hypothesis-Tree Discipline:** Single knob turned per iteration, pre-registered specifications committed prior to LLM calls, verbatim JSON logging, and causal Lessons Learned recorded after every run.

---

## 5. Navigating This Branch

- **Theory & Literature:** [`docs/hypothesis.md`](docs/hypothesis.md) (*Finding the Closest Math*, MDL, Markov hitting times, Gödel, Rissanen, DreamCoder, Stitch, LEGO-Prover)
- **System Architecture:** [`docs/architecture.md`](docs/architecture.md) (4-layer data, execution, control, and observability diagram)
- **Evaluation & Benchmarks:** [`docs/evals.md`](docs/evals.md) (Stratified `core` vs `mathlib` suites, metrics, and longitudinal tables)
- **Guided Hypothesis Tree:** [`docs/hypothesis-tree.md`](docs/hypothesis-tree.md) (Arbor HTR node ledger & branching lifecycle)
- **Longitudinal Findings:** [`experiments/lean-rh-evolution/findings.md`](experiments/lean-rh-evolution/findings.md) (Verbatim results & lessons learned)
- **Agent Governance Contract:** [`experiments/lean-rh-evolution/AGENTS.md`](experiments/lean-rh-evolution/AGENTS.md) (Mandatory experiment execution rules)
