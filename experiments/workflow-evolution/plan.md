# [DRAFT] Experiment 2: Workflow & Tooling Evolution

> **STATUS: DRAFT — NOT YET ACTIVE.**  
> Planned worktree: `exp/path-2-workflow-evolution` (`.worktrees/exp/path-2-workflow-evolution`)  
> Reference: `.agents/issues/0007-arbor-multi-path-experimentation.md`, `.agents/plans/arbor-experiment-paths.md`

---

## Draft Hypothesis

Adjusting the agent workflow and deterministic tooling — rather than only accumulating trajectories under the fixed 3-step loop — will produce a larger jump in `holdout pass@1` and showcase RelateDB's native capabilities for the hackathon rubric.

## Candidate Workflow Changes (To Refine Before Activation)

1. **Relate-Native Semantic / Full-Text Entry Point**:
   - Upgrade `traverse_math_graph(intent: "discover")` to use Relate `CREATE FULLTEXT INDEX` + `SEARCH ... IN (FULLTEXT INDEX ...)` (and optional `VECTOR INDEX` hybrid) + 1-hop `[:SEE_ALSO]`/`[:PROVES]` expansion.
2. **Relate-Native Provenance**:
   - Wire `internal/graph/provenance.go` (`data/provenance.rl`) into `train-and-improve` so `export-graph` renders `(Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Symbol)` alongside `[:SEE_ALSO]`.
3. **Eliminate Double-Fetching**:
   - Deduplicate overlapping contract payloads between `traverse_math_graph(symbol_detail)` and `check_invariants`.
4. **Deterministic Sandbox Scaffolding (`suggest_tool`, score 0.95)**:
   - Inject read-only `witness_helper.go` (`MustKernel`, `MatTo2D`, `EmitWitness`) into sandbox temp workspace (without touching `internal/sandbox/policy.go`).
5. **Negative-Validation Invariant Checkers**:
   - Support `boolean: false` verification in `Strong_Lumpability_Residual` and `Communicating_Classes` (unblocking `med_lumpability_07`, `med_classes_04`).

## Draft Bounds & Merge Gate

- **Immutable**: `evals/benchmark_100.json`, `internal/eval/`, `internal/sandbox/policy.go`.
- **Gate**: Beat Path 1 (`curriculum-loop`) on the frozen 20-case `holdout` split by $\ge +10\%$ `pass@1` (or $\ge 15\%$ fewer tool calls with zero regression) with `make check` 100% green.
