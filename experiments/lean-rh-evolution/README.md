# Lean 4 Proof Simplification via Maturity-Based Adaptive Evolution

**Directory:** `experiments/lean-rh-evolution/`  
**Active PR:** [#50 (`track-b/lean-rh-exec` -> `exp/adaptive-evolution`)](https://github.com/stephen-mcelhose/markov-oracle/pull/50)  
**Issue:** Refs #48 (Track B)  
**Primary Engine:** RelateDB (`data/lean_dag.rl`) + Isolated Non-Root Docker Lean 4.37.0-rc1 Kernel Oracle + Gemini 3.7 Flash (`global`)

---

## 1. System Architecture

```text
                               ┌──────────────────────────────────────────┐
                               │           CLI & Orchestrator             │
                               │          `cmd/leanbench/main.go`         │
                               └────────────────────┬─────────────────────┘
                                                    │
                                                    ▼
                     ┌─────────────────────────────────────────────────────────────┐
                     │                     EXPERIMENT HARNESS                      │
                     │             `internal/leanbench/eval_runner.go`             │
                     │  - Stratified suites (`core` vs `mathlib`)                  │
                     │  - Enforces pre-registered specs & single-knob cadence      │
                     │  - Manages Ephemeral CoW DB clone & run lifecycle           │
                     └───────────────┬─────────────────────────────┬───────────────┘
                                     │                             │
                  Copy-on-Write (CoW)│                             │ LLM Tool Calls
                  Clone per Run      ▼                             ▼
   ┌──────────────────────────────────────────────┐    ┌──────────────────────────────────────────────┐
   │              DATA / GRAPH PLANE              │    │             AGENT CONTROL PLANE              │
   │                                              │    │                                              │
   │  ┌────────────────────────────────────────┐  │    │  ┌────────────────────────────────────────┐  │
   │  │   Golden Master RelateDB (Read-Only)   │  │    │  │  `gemini-3.7-flash` (Vertex AI global) │  │
   │  │  `experiments/.../data/lean_dag.rl`    │  │    │  │  - Context: System prompt + Tool decls │  │
   │  │  - 2,209 Modules, 24,618 Declarations  │  │    │  │  - Temperature: 0.0 (deterministic)    │  │
   │  │  - 43,454 [:USES_IN_PROOF] edges       │  │    │  └───────────────────┬────────────────────┘  │
   │  └───────────────────┬────────────────────┘  │    │                      │                       │
   │                      │ CoW Snapshot          │    │                      ▼                       │
   │                      ▼                       │    │  ┌────────────────────────────────────────┐  │
   │  ┌────────────────────────────────────────┐  │    │  │  Maturity Bandit (`StrategyWeights`)   │  │
   │  │   Ephemeral Working Overlay (Run ID)   │  │    │  │  `internal/opsbench/bandit.go`         │  │
   │  │  `/tmp/leanbench-db-run_<id>/...`      │  │    │  │  W = [w_tools, w_graph, w_prompt]      │  │
   │  │  - Stashed verified helper lemmas      │  │    │  │  Reward = 0.60·ΔPass + 0.40·ΔMFPT      │  │
   │  │  - Ephemeral [:PROVES] shortcut edges  │  │    │  └───────────────────┬────────────────────┘  │
   │  └───────────────────▲────────────────────┘  │    └──────────────────────┼───────────────────────┘
   │                      │                       │                           │
   │                      │ Mutation via Stash    │                           │
   │                      │                       │                           │
   │  ┌───────────────────┴────────────────────┐  │                           │
   │  │      RelateDB Engine Adapter           │  │                           │
   │  │      `internal/leandag/relate/`        │◄─┼───────────────────────────┘
   │  │  - Ingest, Search, Traverse, Audit     │  │ Tool calls:
   │  └────────────────────────────────────────┘  │ `lean_traverse_dag`
   └──────────────────────────────────────────────┘ `lean_search_memory`
                                                    `lean_stash_lemma`
                                                    `lean_measure_complexity`
                                                    `lean_check_proof`
                                                    │
                                                    ▼
   ┌──────────────────────────────────────────────────────────────────────────────┐
   │                   EXECUTION & KERNEL VERIFICATION ORACLE                     │
   │                 `internal/leanbench/docker/` (`oracle.go`, `probe.go`)       │
   │                                                                              │
   │   ┌──────────────────────────────────────────────────────────────────────┐   │
   │   │  Hardened Docker Container (`markov-oracle/lean4-oracle:v4.37.0...`) │   │
   │   │  - Security: `--network none --read-only --cap-drop ALL`             │   │
   │   │  - Mathlib4: 9,133 precompiled `.olean`s via baked `LEAN_PATH`       │   │
   │   │  - Probe: Extracts exact `Expr.size`, axioms, and `UsedConstants`    │   │
   │   └──────────────────────────────────┬───────────────────────────────────┘   │
   └──────────────────────────────────────┼───────────────────────────────────────┘
                                          │
                                          ▼ Verbatim Run Telemetry
   ┌──────────────────────────────────────────────────────────────────────────────┐
   │                         OBSERVABILITY & ARTIFACTS                            │
   │                                                                              │
   │  - Provenance & Markov MFPT Engine: `internal/selfimprove/`                  │
   │    Decomposes transition matrix P into (Q, R) -> FullMFPT & MaxRetention     │
   │  - Raw Run JSON: `experiments/lean-rh-evolution/results/*.json`              │
   │  - Graded Findings & CIs: `experiments/lean-rh-evolution/findings.md`       │
   │  - Guiding Thesis & Ladder: `experiments/lean-rh-evolution/META-HYPOTHESIS.md`│
   └──────────────────────────────────────────────────────────────────────────────┘
```

---

## 2. Key Documents & Directory Map

| File | Purpose |
| :--- | :--- |
| **`OVERVIEW.md`** | Executive landing page: Core problem (AI proof sprawl), 3-step loop, and empirical scorecard. |
| **`docs/hypothesis.md`** | Theoretical grounding: *"Finding the Closest Math"*, MDL corpus compression, Markov hitting times, 3-scale empirical ladder, and verified literature citations. |
| **`docs/mathematical-overlays.md`** | Core Eureka Theory: Mathematical overlays as task-specific coordinate transformations over the background universe of all known math. |
| **`docs/research/category-theory-and-renormalization.md`** | Theoretical grounding in Functorial Semantics (Category Theory) and Renormalization Group (RG) coarse-graining for formal proof-DAGs. |
| **`docs/downstream-value.md`** | Longitudinal tracking of downstream mathematical impact (human inspectability, compiler robustness, reusable number theory APIs). |
| **`docs/architecture.md`** | End-to-end 4-layer system architecture (Data, Oracle, Agent, Observability). |
| **`docs/evals.md`** | Formal evaluation methodology, stratified benchmark suites, and longitudinal results. |
| **`docs/hypothesis-tree.md`** | Guided Hypothesis Tree (Arbor HTR) node ledger and branching lifecycle. |
| **`../../docs/runbooks/hypo-tree.md`** | Operational runbook for `hypo-tree` (`init`, `pre-register`, `diagnose`, `grade`, `diff`, `backpropagate`). |
| **`../../docs/runbooks/leanbench.md`** | Operational runbook for `leanbench` (kernel oracle, DAG reconciliation, baseline check, dry run, and eval execution). |
| **`../../docs/runbooks/leandag-ingest.md`** | Operational runbook for `leandag-ingest` (corpus validation, RelateDB Golden Master ingestion, and DAG audit). |
| **`AGENTS.md`** | Execution & governance contract: Mandatory pre-registration, single-knob cadence, fail-closed Docker oracle, secrets hygiene, and verbatim lessons learned. |
| **`findings.md`** | Longitudinal findings: Verbatim metric comparison tables (Iterations 1–3 + Scale 2 Mathlib), 95% bootstrap CIs, stashed lemma proofs, and structured lessons learned. |
| **`experiment-spec.md`** | Pre-registered specification for Scale 1 Iteration 1 (`mandatory_first`). |
| **`experiment-spec-iter3.md`** | Pre-registered specification for Scale 1 Iteration 3 (`inline_first` + `per_train_theorem`). |
| **`experiment-spec-scale2.md`** | Pre-registered specification for Scale 2 Mathlib4 sub-theory selection (`ℝ`). |
| **`CONTEXT.md` & `SOURCES.md`** | Lean 4.37.0-rc1 domain terminology and pinned external repository commit SHAs. |
| **`Dockerfile.lean4`** | Hardened container specification for non-root Lean 4.37.0-rc1 + official Mathlib4 `.olean` cache. |
| **`EvolvedProofs.lean`** | Compendium of exact, kernel-verified Lean 4 proof artifacts discovered, stashed, and composed across all 3 scales. |
| **`results/`** | Raw, unmutated JSON telemetry artifacts for every completed benchmark run. |

---

## 3. Quick Start & Common Commands

```bash
# Set library path for RelateDB C-FFI
export RELATE_LIB_DIR=/Users/stephen.mcelhose.ext/repos/relate/target/release
export CGO_LDFLAGS="-L$RELATE_LIB_DIR -Wl,-rpath,$RELATE_LIB_DIR"

# 1. Quality & Lint Gate (MUST pass on every commit)
make check RELATE_LIB_DIR=$RELATE_LIB_DIR

# 2. Build isolated Docker Lean 4.37 Oracle images
# Core (fast, no Mathlib):
go run ./cmd/leanbench oracle build-image
# Mathlib4 (9,133 official precompiled .oleans):
go run ./cmd/leanbench oracle build-image --with-mathlib --image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib

# 3. Check baseline proofs without LLM spend
go run ./cmd/leanbench eval check-baselines --suite core
go run ./cmd/leanbench eval check-baselines --suite mathlib --image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib

# 4. Dry-run pre-flight check (verifies spec, DB, Docker, and Vertex AI without LLM calls)
go run ./cmd/leanbench eval dry-run \
  --spec experiments/lean-rh-evolution/experiment-spec-scale2.md \
  --image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib \
  --env-file /Users/stephen.mcelhose.ext/repos/markov-oracle/.env

# 5. Execute 5-epoch benchmark evaluation (creates isolated CoW DB clone automatically)
go run ./cmd/leanbench eval run \
  --suite mathlib \
  --image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib \
  --epochs 5 \
  --env-file /Users/stephen.mcelhose.ext/repos/markov-oracle/.env \
  --out experiments/lean-rh-evolution/results/scale2_mathlib_run.json
```
