# Runbook: Markov-Oracle Verification & Technical Audit

A quick end-to-end audit guide for independently verifying the core mathematical proofs, RelateDB graph structures, AST-guarded Go sandbox execution, and provenance logging of `markov-oracle`.

---

## 1. Goal & Mental Model

### Goal
Empirically verify the 4 core claims of `markov-oracle` in under 2 minutes:
1. Ground-truth specification for ill-conditioned Markov chain problems (Courtois NCD matrix, $\varepsilon = 10^{-10}$) using Grassmann–Taksar–Heyman (GTH) direct state reduction.
2. Structure and routing efficiency of embedded RelateDB single-file knowledge graphs (`data/markov.rl` vs. `data/markov.raw.rl`).
3. AST-guarded Go sandbox execution and numerical invariant witness verification (`run_markov_go`).
4. Embedded session provenance trace logging in `data/provenance.rl`.

### System Architecture & Data Flow

```mermaid
graph TD
    A[Evaluator / CLI Query] -->|1. Inspect Benchmarks| B[novel_web_cases.json]
    A -->|2. Cypher Read Query| C[Relate DB Engine]
    C -->|3. Traversal & Hub Check| D[(data/markov.rl / data/markov.raw.rl)]
    A -->|4. Execute Request| E[markov-oracle Go Sandbox]
    E -->|5. AST Check & GTH Solve| F[WitnessPayload verified: true]
    E -->|6. Persist Trace| G[(data/provenance.rl)]
```

---

## 2. Preconditions & Setup

Before running verification commands, ensure your local environment meets these requirements:

### Required Tools & Version Verification
Verify that required binaries are installed and accessible in your shell:

```bash
# 1. Check Go compiler version (Requires 1.24+)
go version

# 2. Check jq JSON processor
jq --version

# 3. Check Relate CLI binary (v1.5.0+)
relate --version
```

*Expected Outcome*: `go` version >= 1.24, `jq` installed, and `Relate v1.5.0` (or higher).

### Required Files
Ensure you are in the root directory of `markov-oracle` and the following files exist:
- `data/markov.rl` (Evolved knowledge graph with 6 `(:TopicRouter)` hubs and 5 `(:Fact)` nodes)
- `data/markov.raw.rl` (Unoptimized Stage 0 baseline graph)
- `data/provenance.rl` (30 persisted agent sessions)
- `experiments/hub-and-spoke-converge/novel_web_cases.json` (10 out-of-distribution benchmark problems)
- `.env` (Gemini credentials for Step 3: `GOOGLE_API_KEY` or `GOOGLE_CLOUD_PROJECT` + `GOOGLE_CLOUD_LOCATION`)

### Environment Variables & Dynamic Linker Paths
Because `markov-oracle` uses CGO bindings for the Relate engine (`librelate_ffi`), set the library search path prior to running Go binaries:

```bash
# macOS
export DYLD_LIBRARY_PATH="$(pwd)/../relate/target/release:${DYLD_LIBRARY_PATH}"

# Linux
export LD_LIBRARY_PATH="$(pwd)/../relate/target/release:${LD_LIBRARY_PATH}"
```

---

## 3. Step-by-Step Verification Procedure

### Step 1: Verify the Ill-Conditioned Courtois NCD Benchmark Case
**Purpose**: Inspect the ground-truth specification, mandatory solver symbols, and anti-hallucination constraints for the Courtois 6-state nearly-completely-decomposable chain ($\varepsilon = 10^{-10}$).

**Command**:
```bash
jq '.samples[] | select(.metadata.tags | index("courtois-ncd"))' \
  experiments/hub-and-spoke-converge/novel_web_cases.json
```

**Expected Output**:
```json
{
  "id": "web_courtois_ncd_08",
  "input": "Compute the stationary distribution of the Courtois-style nearly-completely-decomposable 6-state chain (two 3-state subsystems coupled by eps=1e-10) with rows [[0.6, 0.3, 0.1, 0, 0, 0], [0.2, 0.5, 0.3, 0, 0, 0], [0.1, 0.4, 0.5 - 1e-10, 1e-10, 0, 0], [0, 0, 2e-10, 0.4 - 2e-10, 0.4, 0.2], [0, 0, 0, 0.3, 0.5, 0.2], [0, 0, 0, 0.1, 0.3, 0.6]] using solve.Stationary (GTH). Emit WitnessPayload with kernel and stationary and verify with run_markov_go.",
  "metadata": {
    "category": "gth",
    "difficulty": "hard",
    "expected_min_tools": 3,
    "is_multi_step": false,
    "split": "holdout",
    "tags": [
      "web:arxiv.org",
      "courtois-ncd",
      "gth"
    ]
  },
  "target": {
    "forbidden_anti_terms": [
      "SteadyState",
      "EquilibriumVector",
      "TransitionTable"
    ],
    "require_code_verified": true,
    "required_answer_substrings": [
      "Stationary"
    ],
    "required_symbols": [
      "solve.Stationary"
    ],
    "witness": {
      "stationary": [
        0.1780821917808219,
        0.2602739726027397,
        0.19178082191780818,
        0.09589041095890409,
        0.1506849315068493,
        0.1232876712328767
      ],
      "tolerance": 0.001
    }
  }
}
```

**What this means**: This benchmark entry explicitly defines the matrix structure, exact ground-truth stationary vector, forbidden `_Avoid_` anti-terms, and requires Grassmann–Taksar–Heyman (GTH) direct reduction (`solve.Stationary`) to prevent floating-point cancellation errors on near-zero transition probabilities ($10^{-10}$).

---

### Step 2: Inspect Relate Domain Graph Routing Hubs
**Purpose**: Query the embedded Relate database to confirm how domain symbols are organized into entry-point topic routers.

**Command**:
```bash
relate --read-only -d data/markov.rl \
  "MATCH (r:TopicRouter)-[:ROUTES_TO]->(s:Symbol) RETURN r.name AS hub, count(s) AS operators ORDER BY hub"
```

**Expected Output**:
```text
rows[6]{hub,operators}:
  Absorbing Chains & MFPT,3
  Communicating Classes & Reducibility,2
  Kernel Validation & Contracts,1
  Schur Complement & Temporal Censoring,2
  Spatial Quotienting & Lumpability,4
  Stationary & GTH,2
```

**What this means**: The Relate knowledge graph uses 6 centralized `(:TopicRouter)` hubs to partition 14 canonical operator routes, allowing the agent to discover exact Go functions in a single graph hop.

---

### Step 3: Execute AST-Guarded Sandbox & Verify Witness Payload
**Purpose**: Run the `markov-oracle` CLI to verify that the agent traverses the Relate graph, executes AST-guarded Go code in the sandbox, and verifies mathematical invariants (`Left_Eigenvector_Fixed_Point`, `Multi_Step_Invariance`) before reporting the numerical answer.

**Command**:
```bash
DYLD_LIBRARY_PATH="$(pwd)/../relate/target/release" ./bin/markov-oracle \
  "Compute the stationary distribution of [[0.7,0.3],[0.4,0.6]] using solve.Stationary and verify with run_markov_go."
```

**Expected Output**:
```text
The stationary distribution of the matrix `[[0.7,0.3],[0.4,0.6]]` is `[0.5714285714285714, 0.4285714285714285]`.

The verification with `run_markov_go` was successful, and the invariants `urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point` and `urn:markov:inv:solve.Stationary.Multi_Step_Invariance` passed.

The following Markov symbols were used:
- `solve.Stationary`
- `markov.NewKernel`
- `markov.ErrSingularOperator`
```

**What this means**: The engine compiled and executed the code inside an isolated AST-guarded sandbox, verified the emitted `WitnessPayload` against registered numerical invariants (`Left_Eigenvector_Fixed_Point` and `Multi_Step_Invariance`), and returned the exact stationary distribution `[4/7, 3/7]`. *(To inspect the live tool-call tree visually, run the same prompt in `make web` at `http://localhost:8080/ui/`.)*

---

### Step 4: Compare Baseline Graph vs. Evolved Topology
**Purpose**: Compare the unoptimized Stage 0 baseline graph (`data/markov.raw.rl`) against the evolved Hub-and-Spoke graph (`data/markov.rl`) to confirm structural differences.

**Command**:
```bash
relate --read-only -d data/markov.raw.rl \
  "MATCH (r:TopicRouter) RETURN count(r) AS raw_router_count"
```

**Expected Output**:
```text
rows[1]{raw_router_count}:
  0
```

**What this means**: The raw baseline database contains `0` router hubs, whereas the evolved graph (`data/markov.rl`) contains 6 hubs created during Arbor trace-guided optimization, which lifted unseen holdout accuracy from 65% to 90.0%.

---

### Step 5: Query Session Trace Telemetry from Provenance Ledger
**Purpose**: Read execution trace logs from `data/provenance.rl` to inspect session call counts and confirm persistent auditability.

**Command**:
```bash
relate --read-only -d data/provenance.rl \
  "MATCH (s:Session)-[:HAS_CALL]->(c:ToolCall) RETURN s.id AS session, count(c) AS calls ORDER BY calls DESC LIMIT 5"
```

**Expected Output**:
```text
rows[5]{session,calls}:
  66c41723-4ca8-4365-b490-f1af699eda18,8
  de13f07e-ad21-4d69-8d3a-28ddeb153e16,7
  1675dc85-942f-4925-875f-c847d066fc5b,7
  b81e7a4b-0ff1-46ca-9f1e-af595d70899f,5
  33e987d2-4b86-4298-86f6-01642ee521e8,5
```

**What this means**: Session execution traces (`30` sessions, `119` tool calls) are persisted directly into an embedded `.rl` single-file database, enabling offline MFPT analysis and auditability without an external database server. See [`docs/runbooks/provenance.md`](provenance.md) for deep-dive session queries.

---

## 4. Troubleshooting & Common Errors

| Symptom | Cause | Solution |
| :--- | :--- | :--- |
| `Failed to open Relate: storage error: unsupported snapshot version 7` | A `.rl` bundle was written by a bleeding-edge `librelate_ffi` build (format v7) while the installed `relate` CLI is v1.5.0 (format v5). | Check `relate info -d <file>`. All committed `.rl` files in this repository are format version 5 for `relate` v1.5.0 compatibility. |
| `dyld: Library not loaded: @rpath/librelate_ffi.dylib` | The dynamic linker cannot locate `librelate_ffi`. | Export `DYLD_LIBRARY_PATH="$(pwd)/../relate/target/release"` (macOS) or `LD_LIBRARY_PATH` (Linux) before running `./bin/markov-oracle`. |
| `jq: error: Could not open file ...: No such file or directory` | Command executed outside the project root directory. | Ensure current directory is the `markov-oracle` root via `cd "$(git rev-parse --show-toplevel)"`. |
| `Failed to open Relate: storage locked: ...` | Another process (such as an open interactive `relate -d` shell) holds an exclusive write lock on the `.rl` file. | Close the interactive `relate` terminal (`pgrep -fl relate`) and always pass `--read-only` when running inspection queries. |
