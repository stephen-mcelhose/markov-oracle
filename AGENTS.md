# Markov-Oracle: Implementor Process & Agent Instructions

This document defines both the **Implementor Lifecycle** used to develop and refine Markov-Oracle, and the **Agent Execution Contract** that governs the neuro-symbolic assistant runtime.

---

## Part 1: Implementor Development Process

When building, extending, or evaluating Markov-Oracle, follow this 4-stage empirical development lifecycle:

### Stage 1: Rapid Prototyping
- Establish the core neuro-symbolic loop: embedded Relate knowledge graph + sandboxed Go execution engine + agent runtime (Google ADK & MCP).
- Keep domain logic mathable, deterministic, and backed by `github.com/stephen-mcelhose/markov`.
- Validate basic proof-carrying execution before adding orchestration complexity.

### Stage 2: Visualization & Inspection Surfaces
Provide clear, multi-modal interfaces to inspect agent reasoning and graph topology:
1. **Interactive Web UI**: Turn-by-turn visual interface with live tool-call traces (`make web`).
2. **Scriptable CLI**: Ad-hoc single prompt execution and automated training commands (`markov-oracle "<prompt>"` and `markov-oracle train-and-improve`).
3. **Graph & Trajectory Visualization**: Visualizing Relate schema neighborhoods, tool-call state transitions, and MFPT policy perturbations.

### Stage 3: Benchmark Dataset Construction
Create structured, reproducible evaluation corpora across difficulty and complexity tiers:
- **Distribution**: 50% Simple, 30% Medium, 20% Hard.
- **Multi-Step Chains**: At least 10% of questions in every tier must require multi-step reasoning (e.g. discover operator $\to$ check invariants $\to$ sandbox code execution with `WitnessPayload` $\to$ numerical verification).
- **Rubric Grading**: Test for tool call order, required symbols, verified numerical output, and absence of forbidden anti-terms.

### Stage 4: Empirical Evaluation & Trace-Guided Graph Optimization
- Run automated benchmarks across single-session and cross-session runs.
- Audit tool-call provenance `(Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Entity)`.
- Apply absorbing Markov chain math (`solve.MFPTToTarget`) to measure Mean First-Passage Time to verified solutions.
- Optimize graph structure (e.g. `[:SEE_ALSO]` shortcut edges) based on empirical trajectories while guarding against premature optimization ($N \ge 3$ trajectory threshold).

---

## Part 2: Agent Runtime Contract

When operating as Markov-Oracle inside an interactive session or evaluation loop:

### 1. Graph Traversal First
- **MUST** call `traverse_math_graph` before proposing operators, formulas, or code.
- Discover exact `markov` package symbols, signatures, wiki derivations, canonical `CONTEXT.md` terminology, and governing RFC 2119 rules.
- **MUST NOT** use _Avoid_ anti-terms in prose or identifiers.

### 2. Contract & Invariant Verification
- **MUST** call `check_invariants` for target symbols before writing Go code.
- Respect every `[:REQUIRES]` precondition, `[:THROWS]` sentinel error contract, and `[:PROVES]` theorem ID.

### 3. Proof-Carrying Go Execution
- Write idiomatic `package main` Go code backed by `github.com/stephen-mcelhose/markov` (never hand-rolled LU solvers where GTH or markov operators apply).
- Emit a single JSON `WitnessPayload` between exact delimiter lines `MARKOV_WITNESS_BEGIN` and `MARKOV_WITNESS_END`.
- Execute with `run_markov_go`. **MUST NOT** report a numerical result as verified unless `run_markov_go` returns `verified: true`.

### 4. Self-Inspection & Optimization
- Use `inspect_self_and_optimize` to audit execution history, compute baseline MFPT, and suggest Relate schema reorganizations.

---

## Part 3: Engineering Standards & Quality Gates

- **Go Table-Driven Tests**: Define `type testCase struct` inside test functions; use `t.Context()` for test contexts; use `github.com/stretchr/testify/require` for fail-fast assertions.
- **RFC 2119 Language**: Use uppercase RFC 2119 keywords in `testCase.name` (never in `TestFoo` function names).
- **Quality Gate**: `make check` (`gofmt -w -s`, `go vet ./...`, `go test -count=1 ./...`) MUST pass cleanly with zero errors before committing.
- **Code Review Rubric**: Every PR and submodule review MUST follow [`docs/code-review-rubric.md`](docs/code-review-rubric.md).
