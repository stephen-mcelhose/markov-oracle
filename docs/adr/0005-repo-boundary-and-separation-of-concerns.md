# ADR 0005: Boundary & Separation of Concerns between markov-oracle and Domain Proof Repositories

## Status
**Proposed / Accepted for Execution** (December 12, 2026)

## Context
We have developed two distinct classes of software:
1. **`markov-oracle` (The Neuro-Symbolic Compiler & AI Engine):**
   - The Go-based agent runtime, Google ADK & MCP servers.
   - RelateDB embedded knowledge graph (`data/lean_dag.rl`).
   - The Multi-Armed Bandit (MAB), Cobra CLI suites (`hypo-tree`, `leanbench`), and Docker oracle sandboxes.
2. **The Formal Lean Proof Artifacts & Compendium:**
   - Evolved Lean 4 source files (`EvolvedProofs.lean`, `src/New/Main.lean`, `Colength.lean`).
   - Upstream contributions to `github.com/leanprover-community/riemann-hypothesis` and Mathlib.

---

## Architectural Decision

### 1. Keep the AI Engine & Ingest Benchmarks in `markov-oracle`
- `markov-oracle` remains the domain-agnostic neuro-symbolic platform.
- Its role is to ingest external corpora (`ingest`, `eval run`, `grade-sharded`) and output optimal proof overlays.

### 2. Isolate Formal Proof Submissions in Dedicated Upstream Forks
- All production Lean 4 code contributions live in dedicated Git repositories:
  - `stephen-mcelhose/riemann-hypothesis` (Fork targeting `leanprover-community/riemann-hypothesis`).
  - `stephen-mcelhose/mathlib4` (For upstream Mathlib PRs).
- `markov-oracle` treats those repositories strictly as **downstream compile targets and validation testbeds**, keeping the Go AI engine clean and decoupled from huge 500k-LOC mathematical repositories.

---

## Consequences

### Positive
- **Clean Tooling Boundaries:** `markov-oracle` doesn't become bloated with 490k lines of third-party Lean files.
- **Upstream Credibility:** Lean mathematicians interact with standard `lake` Lean repositories on GitHub, completely decoupled from our internal Go agent infrastructure.
- **Reproducibility:** Anyone can clone `riemann-hypothesis` and run `lake build` without installing Go or RelateDB.
