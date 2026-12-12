# Lean 4 Neuro-Symbolic Proof Evolution — System Architecture

**Context:** Track B (Issue #48) — Maturity-Based Adaptive Agentic Evolutionary Strategies learn math via Lean 4.  
**Implementation:** `cmd/leanbench/`, `internal/leanbench/`, `internal/leandag/`, `internal/opsbench/`, `internal/selfimprove/`

---

## 1. End-to-End System Architecture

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

## 2. Four Layer Specifications

### Layer 1: Data & Graph Plane (RelateDB `lean_dag.rl`)
- **Golden Master (`data/lean_dag.rl`):** Pinned 24,618-declaration Mathlib4/RH corpus in RelateDB (`5854bac5896b`). Strictly read-only static ground truth.
- **Copy-on-Write (CoW) Isolation:** Every evaluation clones the Golden Master into an ephemeral, run-scoped directory (`/tmp/leanbench-db-<run_id>`), guaranteeing zero cross-experiment state leakage.
- **Cypher Schema:**
  - `(:Module {id, name, file_path, pinned_sha})`
  - `(:Declaration {id, qualified_name, signature, kernel_kind, is_prop, usage_example})`
  - `(:Proof {id, declaration_urn, revision, verification_status, proof_term_size, heartbeats})`
  - `(:Axiom {id, name, is_standard})`
  - Edges: `[:DEFINED_IN]`, `[:HAS_PROOF]`, `[:USES_IN_PROOF]`, `[:MENTIONS_IN_TYPE]`, `[:PROVES]`, `[:SEE_ALSO]`.

### Layer 2: Execution & Kernel Oracle (`internal/leanbench/docker/`)
- **Security Policy (Fail-Closed):** Strictly inside non-root Docker (`--network none --read-only --cap-drop ALL`, bounded tmpfs `/tmp:rw,noexec,nosuid,size=256m`, zero host `$HOME`/`.env`/`~/.config/gcloud` mounts). Never runs `elan`/`lake` on host Mac.
- **Lean Metaprogramming Probe (`probe.go`):** Evaluates `#eval show MetaM Unit` inside the container kernel to extract:
  - Exact `Expr.size` recursive node count from `.thmInfo ti => ti.value`.
  - Axiom completeness via `Lean.collectAxioms`.
  - Kernel constant dependencies via `ConstantInfo.value!.getUsedConstants`.

### Layer 3: Agent Control Plane (`internal/opsbench/` & `internal/leanbench/`)
- **Model:** `gemini-3.7-flash` via Vertex AI (`GOOGLE_CLOUD_LOCATION=global`, `Temperature=0.0`).
- **Maturity Multi-Arm Bandit (`bandit.go`):** Exp3 / Hedge multiplicative weights across optimization strategies ($W = [w_{\text{tools}}, w_{\text{graph}}, w_{\text{prompt}}]$). Reward formula:
  $$\text{Reward} = 0.60 \cdot \Delta \text{PassRate} + 0.40 \cdot \left(\frac{\text{MFPT}_{\text{before}} - \text{MFPT}_{\text{after}}}{\text{MFPT}_{\text{before}}}\right)$$
- **6-Toolbelt:** `lean_traverse_dag`, `lean_search_memory`, `lean_stash_lemma`, `lean_measure_complexity`, `lean_check_proof`, `inspect_self_and_optimize`.

### Layer 4: Observability & Absorbing Markov Chain Engine (`internal/selfimprove/`)
- Records full tool-call trajectories `(Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Entity)`.
- Decomposes the empirical transition matrix $P$ into transient submatrix $Q$ and absorbing submatrix $R$.
- Computes the fundamental matrix $N = (I - Q)^{-1}$ via LU factorization to yield:
  - **`FullMFPT`**: Expected total turns to reach verified QED.
  - **`TraceMFPT`**: Clean backbone hops.
  - **`MeanSpokeDwell`**: Friction from error states.
  - **`MaxRetention`**: Maximum self-loop probability across error spokes.
