# ADR 0007: Experiment Invalidation ("Fruit of the Poisoned Seed") & Graph Relationship Documentation Contract

- **Status:** Accepted
- **Date:** 2026-12-13
- **Related:** ADR 0006 (`0006-true-lean-heartbeats-and-pareto-gate.md`), Issue #68, PR #69

---

## 1. Context

During V1 → V2 empirical verification on `leanprover-community/riemann-hypothesis`, we discovered two classes of upstream measurement/tool defects *after* downstream runs had already completed:
1. **Metric / Environment Defect (V1):** Wall-clock ms was logged as `Heartbeats`, and standalone Mathlib mirrors were used as proxies for real `TauCeti`-backed files.
2. **Instrument Defect (`exp-v2-fast-real-kb` Run 1):** `trace.profiler.threshold 0` flooded `Diagnostics` with `[Elab.*]` lines, masking real Lean `error:` messages behind a 600-character prefix truncation (`MaxRetention = 0.96–0.98`).

Discovering a defect is **not** a failure of discipline ("what happened?"); it is a high-signal diagnostic ("we spotted this — act on it"). However, without formal invalidation semantics in `hypo-tree`, downstream hypotheses can silently inherit faulty conclusions.

---

## 2. Decision: "Fruit of the Poisoned Seed" Invalidation Model

### 2.1 Immutable Provenance (Never Delete)
- Raw JSON telemetry artifacts (`results/*.json`), logs, and `hypo-tree` nodes are **never deleted or rewritten in place**. They remain permanently auditable.

### 2.2 Invalidation States & Monotonic Subtree Cascade
When a root or intermediate experiment node `X` is found to rest on a broken metric, incomplete environment, or broken tool:
1. Node `X` transitions to **`INVALIDATED`** with a mandatory typed `invalidation_reason`:
   - `METRIC_BUG` (e.g., wall-clock ms conflated with Lean heartbeats),
   - `ENV_GAP` (e.g., standalone proxy missing target `.olean` graph),
   - `TOOL_BUG` (e.g., profiler trace truncating compiler errors),
   - `PROXY_MISMATCH` (e.g., task does not actually exercise the claimed mechanism).
2. **Monotonic Cascade ("Fruit of the Poisoned Seed"):** Every descendant node `Y` reachable from `X` via `[:SPAWNED]` inherits status **`TAINTED_ANCESTOR`** unless explicitly re-verified under a clean contract. Neither `INVALIDATED` nor `TAINTED_ANCESTOR` nodes may be cited as supporting evidence for new claims.

### 2.3 Clean Retriggering (`[:SUPERSEDES_INVALIDATED]`)
- After fixing the single root defect, a fresh experiment node `X'` is created under the corrected contract (`metric_contract = ADR-0006`) and linked to the invalidated node via an explicit **`[:SUPERSEDES_INVALIDATED]`** edge.
- **Scoped Reuse Rule:** Prior runs remain valid *strictly within their actual tested scope* (e.g., Scale 1–4 `Expr.size` / `MFPT` / `Reuse` on standalone Mathlib suites), while any claim extending beyond that scope (upstream `riemann-hypothesis` compression or heartbeats) is invalidated until re-run under V2.

---

## 3. Mandatory Documentation Contract for New Graph Relationships

Whenever any new relationship (edge type) is added to RelateDB (`lean_dag.rl`, `provenance.rl`, or `hypo-tree`), the PR **MUST** document all five fields in both `schema.go` (code) and `docs/glossary.md` (ubiquitous language) before merge:

| Relationship | Source Node | Target Node | Required Properties | Invariants & Semantics |
|---|---|---|---|---|
| `[:DEPENDS_ON]` | `(:Declaration)` | `(:Declaration)` | `kind` (`type` \| `proof`), `source` (`static` \| `kernel`) | Directed acyclic within local modules; kernel reconciliation upgrades `static` → `kernel`. |
| `[:IN_CLUSTER]` | `(:Declaration)` | `(:Cluster)` | `cluster_depth`, `algorithm` | Partition membership produced by `hypo-tree cluster-corpus` / `subdivide-cluster`. |
| `[:PROVES]` | `(:StashedLemma)` | `(:Declaration)` | `verified`, `axioms`, `expr_size` | Schema-bearing helper lemma verified by Lean kernel (`0 sorry`, standard axioms only). |
| `[:SEE_ALSO]` | `(:Entity)` | `(:Entity)` | `evidence_runs` (`N >= 3`), `mfpt_delta` | Empirical shortcut edge; guarded against premature optimization (`N >= 3` trajectories). |
| `[:SPAWNED]` | `(:Experiment)` | `(:Experiment)` | `knob_changed`, `delta` | Parent → child hypothesis tree derivation (single-knob cadence). |
| `[:SUPERSEDES_INVALIDATED]` | `(:Experiment)` | `(:Experiment)` | `invalidation_reason`, `fix_commit`, `metric_contract` | Links a clean retriggered V2 experiment to the `INVALIDATED` ancestor it replaces; breaks the `TAINTED_ANCESTOR` cascade for the new subtree. |

---

## 4. Consequences
- **Positive:** Zero silent contamination from broken metrics/tools; every graph edge has a single unambiguous schema + prose contract; proxy mismatches vs. instrument bugs vs. core hypothesis disproofs are cleanly separated.
- **Cost:** Small documentation overhead whenever introducing a new edge type — strictly enforced as a PR merge gate.
