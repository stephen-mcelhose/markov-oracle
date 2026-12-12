# Runbook: Operating the Lean 4 Kernel Oracle & Eval Harness (`leanbench`)

## Goal
Operate the sandboxed Docker Lean 4.37.0-rc1 kernel oracle, inspect and reconcile RelateDB proof-DAG memory, verify declarative benchmark suite baselines, execute zero-spend dry runs, and dispatch multi-epoch evolutionary proof-simplification benchmarks with Copy-on-Write (CoW) database isolation.

---

## Preconditions
Complete every check before Step 1.

1. **Docker / Podman Daemon:** Verify container runtime is responsive.
   ```bash
   docker info >/dev/null && echo "DOCKER_OK"
   ```
   **Expected output:** `DOCKER_OK`

2. **Built Lean 4 Kernel Oracle Images:** Verify both core and Mathlib4 images exist locally.
   ```bash
   docker images | grep "markov-oracle/lean4-oracle"
   ```
   **Expected output:**
   ```text
   markov-oracle/lean4-oracle   v4.37.0-rc1-mathlib   ...
   markov-oracle/lean4-oracle   v4.37.0-rc1           ...
   ```
   *(If missing, run Step 1 below to build them.)*

3. **Relate C-FFI Shared Library:** Verify `librelate_ffi` is built and export dynamic linker flags.
   ```bash
   ls -lh /Users/stephen.mcelhose.ext/repos/relate/target/release/librelate_ffi.*
   ```
   **Expected output:** Shared library present (`.dylib` on macOS / `.so` on Linux). Set environment:
   ```bash
   export CGO_LDFLAGS="-L/Users/stephen.mcelhose.ext/repos/relate/target/release"
   export DYLD_LIBRARY_PATH="/Users/stephen.mcelhose.ext/repos/relate/target/release"
   ```

4. **Vertex AI Credentials (Never Printed):** Verify `.env` contains `GOOGLE_CLOUD_PROJECT`.
   ```bash
   test -f /Users/stephen.mcelhose.ext/repos/markov-oracle/.env && echo "ENV_EXISTS"
   ```
   **Expected output:** `ENV_EXISTS` *(Never echo or print `.env` contents).*

---

## Steps

### Step 1: Verify / Build Oracle Container Image (`oracle build-image`)
**Why:** Bakes Lean 4.37.0-rc1 and 9,133 official Mathlib4 `.olean` cache files into a non-root (`uid 10001`), immutable Docker image with pre-configured `LEAN_PATH`.

```bash
go run ./cmd/leanbench oracle build-image \
  --dockerfile experiments/lean-rh-evolution/Dockerfile.lean4 \
  --tag markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib \
  --with-mathlib
```

**Expected output:**
```json
{
  "built": true,
  "dockerfile": "experiments/lean-rh-evolution/Dockerfile.lean4",
  "tag": "markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib",
  "with_mathlib": true
}
```

**What this means:** The image is ready. Container execution runs strictly with `--network none --read-only --cap-drop ALL`.

---

### Step 2: Live Kernel-Verify a Single Proof (`oracle check`)
**Why:** Directly invokes the isolated Docker Lean 4 kernel probe to extract exact `Expr.size`, axioms used, and `used_constants` with zero LLM spend.

```bash
go run ./cmd/leanbench oracle check \
  --image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib \
  --theorem "m1_real_weighted_nonneg" \
  --code "import Mathlib.Data.Real.Basic
import Mathlib.Tactic.Linarith

theorem m1_real_weighted_nonneg (a b c d : ℝ) (ha : 0 ≤ a) (hb : 0 ≤ b) (hc : 0 ≤ c) (hd : 0 ≤ d) : 0 ≤ a + b + (c + d) := by
  linarith"
```

**Expected output:**
```json
{
  "verified": true,
  "has_sorry": false,
  "standard_axioms_only": true,
  "expr_size": 43153,
  "axioms": [
    "propext",
    "Classical.choice",
    "Quot.sound"
  ]
}
```

**What this means:** `verified: true` and `standard_axioms_only: true` confirm the proof is kernel-valid with 0 `sorry` and standard axioms.

---

### Step 3: Kernel-Reconcile RelateDB Against Lean Environment (`oracle reconcile`)
**Why:** Extracts all declarations and dependency edges defined in a Lean module directly from `env.header.moduleData` ($O(|M|)$) and writes missing nodes into RelateDB memory.

```bash
go run ./cmd/leanbench oracle reconcile \
  --image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib \
  --module Mathlib.Algebra.Order.Group.Abs
```

**Expected output:**
```json
{
  "kernel_declarations": 91,
  "module": "Mathlib.Algebra.Order.Group.Abs",
  "reconciled_in_relate": 91
}
```

**What this means:** 91 declarations from Mathlib were extracted and reconciled in RelateDB in ~1.5s.

---

### Step 4: Audit RelateDB Proof-DAG Health (`dag audit`)
**Why:** Verifies structural integrity of the 24,000+ declaration proof-DAG (orphan declarations, local import cycles, and anchor reachability).

```bash
go run ./cmd/leanbench dag audit \
  --db experiments/lean-rh-evolution/data/lean_dag.rl \
  --anchors "riemannHypothesis,New.zeros_on_line"
```

**Expected output:**
```json
{
  "modules": 2209,
  "declarations": 24720,
  "proofs": 19333,
  "orphan_declarations": 0,
  "orphan_proofs": 0,
  "empty_signatures": 91,
  "local_import_cycles": 0,
  "verified_anchors": [
    "riemannHypothesis",
    "New.zeros_on_line"
  ],
  "missing_anchors": null,
  "pass": true
}
```

**What this means:** `orphan_declarations: 0` and both anchors verified. The proof-DAG is healthy.

---

### Step 5: Verify Declarative Suite Baselines (`eval check-baselines`)
**Why:** Fail-closed ground-truth gate that verifies every bloated baseline proof in a declarative suite manifest (`suites/*.json`) inside the kernel oracle *before* spending any LLM tokens.

```bash
go run ./cmd/leanbench eval check-baselines \
  --image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib \
  --suite experiments/lean-rh-evolution/suites/mathlib.json
```

**Expected output:**
```json
{
  "baselines": {
    "M1": { "verified": true, "expr_size": 43153 },
    "M2": { "verified": true, "expr_size": 95981 },
    "M3": { "verified": true, "expr_size": 56475 },
    "M4": { "verified": true, "expr_size": 158133 },
    "M5": { "verified": true, "expr_size": 148481 },
    "M6": { "verified": true, "expr_size": 75767 }
  },
  "image": "markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib",
  "suite": "experiments/lean-rh-evolution/suites/mathlib.json"
}
```

**What this means:** All 6 baseline proofs compile cleanly in Mathlib4. Proceed to dry run.

---

### Step 6: Pre-Spend Dry Run (`eval dry-run`)
**Why:** Checks `.env` project configuration, Docker daemon readiness, pre/post MVP StrategyWeights, and DAG audit with 0 LLM calls.

```bash
go run ./cmd/leanbench eval dry-run \
  --image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib \
  --spec experiments/lean-rh-evolution/experiment-spec-scale2-iter2.md \
  --env-file /Users/stephen.mcelhose.ext/repos/markov-oracle/.env
```

**Expected output:**
```json
{
  "status": "dry_run_ok",
  "spec_path": "experiments/lean-rh-evolution/experiment-spec-scale2-iter2.md",
  "model": "gemini-3.7-flash",
  "location": "global",
  "vertex_project_configured": true,
  "docker_daemon_ready": true,
  "docker_image": "markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib",
  "llm_calls_made": 0
}
```

**What this means:** `vertex_project_configured: true` and `docker_daemon_ready: true`. Ready for live benchmark execution.

---

### Step 7: Dispatch Multi-Epoch Benchmark Run (`eval run`)
**Why:** Executes the multi-epoch evolutionary tournament (Vanilla vs. Adaptive) with automatic Copy-on-Write (CoW) RelateDB cloning, stashing discovered bridge lemmas in memory and optimizing held-out kernel `Expr.size`.

```bash
go run ./cmd/leanbench eval run \
  --suite experiments/lean-rh-evolution/suites/mathlib.json \
  --image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib \
  --model gemini-3.7-flash \
  --location global \
  --env-file /Users/stephen.mcelhose.ext/repos/markov-oracle/.env \
  --epochs 5 \
  --max-turns 8 \
  --min-early-exit-compression 0.85 \
  --min-early-exit-baseline 10000 \
  --out experiments/lean-rh-evolution/results/scale2_iter2_run.json
```

**Expected output:**
```json
{
  "out_path": "experiments/lean-rh-evolution/results/scale2_iter2_run.json",
  "model": "gemini-3.7-flash",
  "location": "global",
  "epochs": 5,
  "stashed_lemmas": 4,
  "summaries": [
    {
      "arm": "adaptive",
      "split": "heldout",
      "trials": 15,
      "passes": 15,
      "pass_rate": 1.0,
      "mean_compression": 0.982,
      "cross_theorem_reuse_rate": 0.20,
      "full_mfpt": 4.67,
      "max_retention": 0.50,
      "total_llm_calls": 55
    }
  ]
}
```

**What this means:** Results written to `results/scale2_iter2_run.json`. Run `hypo-tree exp diagnose` and `hypo-tree exp grade` next.

---

## Troubleshooting

| Symptom / Error Signal | Cause | Recovery Command |
| :--- | :--- | :--- |
| `Cannot connect to the Docker daemon` | Container engine (Docker / Podman) is stopped. | Restart container service: `podman machine start` or launch Docker Desktop. Never fall back to host `elan`/`lake`. |
| `GOOGLE_CLOUD_PROJECT is required` | Missing GCP project ID in environment or `.env`. | Pass `--env-file /Users/stephen.mcelhose.ext/repos/markov-oracle/.env` (never print `.env`). |
| `dyld: Library not loaded: @rpath/librelate_ffi.dylib` | Dynamic linker cannot locate Relate C-FFI shared library. | `export DYLD_LIBRARY_PATH=/Users/stephen.mcelhose.ext/repos/relate/target/release` |
| `baseline M1 failed verification: unknown tactic` | Oracle image lacks required Mathlib tactics (using core image for Mathlib suite). | Pass `--image markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib`. |
| `Command timed out after 600 seconds` | 5 epochs of 12 theorems (60 trials) exceeded default shell timeout. | Set bash command timeout to 1200s or run with `--epochs 3`. |
