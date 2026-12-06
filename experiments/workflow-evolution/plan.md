# Experiment 2: Workflow & Tooling Evolution (Path 2)

**Branch / Worktree**: `exp/path-2-workflow-evolution` (`.worktrees/exp/path-2-workflow-evolution`)  
**Status**: Active  
**Baseline to Beat**: Path 1 (`exp/path-1-curriculum-loop`) — Frozen 20-case holdout **13/20 (65.0%)** before, **12/20 (60.0%)** after curriculum (`MFPT: 8.19 → 6.20`).

---

## 1. Hypothesis

Path 1 proved that curriculum-only `[:SEE_ALSO]` accumulation hits a **~65% ceiling** because 68–85% of sessions fail on Go boilerplate, missing symbol-scoped operational facts, and negative-validation verifiers (`suggest_tool: 0.89–0.95`).

Implementing **4 targeted workflow & Relate-native upgrades** will push the frozen 20-case holdout **$\ge 75\%$** (`+10%` to `+15%` over Path 1) while making RelateDB visibly central:
1. **Relate `add_fact` (`(:Fact)-[:APPLIES_TO]->(:Symbol)`)**: Store symbol-scoped operational pitfalls, idioms, and witness contracts in Relate and inject them automatically via `traverse_math_graph` & `check_invariants`.
2. **Deterministic Sandbox Scaffolding (`witness_helper.go`)**: Pre-compile `NewKernelFromRows`, `MatTo2D`, and `EmitWitness` into the sandbox workspace (`internal/sandbox/runner.go`, leaving `policy.go` 100% immutable).
3. **Negative-Validation Verifier (`checkStrongLumpabilityResidual`)**: Verify `boolean: false` when lumpability residual $> \text{tol}$ (unblocking `med_lumpability_07`).
4. **Relate-Native Provenance (`--provenance-db=data/provenance.rl`)**: Persist `(Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Symbol)` directly into Relate so `export-graph` visualizes both knowledge & trajectory graphs.

---

## 2. Execution & Evaluation Protocol

1. Verify `make check` 100% green inside `.worktrees/exp/path-2-workflow-evolution`.
2. Seed the 5 empirical operational facts into `data/markov.rl` (`--seed-facts`) and run the **frozen 20-case holdout** (`simple` 10 + `medium` 6 + `hard` 4) with `--provenance-db=data/provenance.rl`.
3. Export combined Relate topology (`./bin/markov-oracle export-graph --provenance-db=data/provenance.rl`).
4. Reflect and compare directly against Path 1 (`13/20 = 65.0%` / `12/20 = 60.0%`).
5. If holdout clears **$\ge 75\%$** (`>= 15/20`), proceed to **Stage 5: Novel Web-Sourced Markov Problems**!
