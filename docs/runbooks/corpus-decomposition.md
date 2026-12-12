# Runbook: Corpus Decomposition, Clustering & Multi-Worker Parallelization

**Goal:** Partition the 2,209 modules and 24,618 declarations in `data/lean_dag.rl` into $K$ weakly-coupled mathematical sub-theory clusters, generate declarative benchmark manifests (`suites/clusters/cluster_*.json`), visualize the macro-cluster topology, and execute parallelized evolutionary workers in isolated Copy-on-Write (CoW) environments.

---

## Preconditions

Before running any step, verify the environment and Golden Master database:

1. RelateDB C-FFI environment variables are exported:
   ```bash
   export RELATE_LIB_DIR=/Users/stephen.mcelhose.ext/repos/relate/target/release
   export CGO_LDFLAGS="-L$RELATE_LIB_DIR"
   export DYLD_LIBRARY_PATH="$RELATE_LIB_DIR"
   ```
2. Golden Master RelateDB exists and contains the full corpus:
   ```bash
   go run ./cmd/leanbench dag audit --db experiments/lean-rh-evolution/data/lean_dag.rl
   ```
   **Verify:** Output JSON shows `"modules": 2209`, `"declarations": 24618`, `"pass": true` (or non-empty counts).

3. Docker Lean 4 oracle image is built and accessible:
   ```bash
   docker image inspect markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib >/dev/null && echo "DOCKER_IMAGE_READY"
   ```
   **Verify:** Prints `DOCKER_IMAGE_READY`.

---

## Step 1: Cluster the Full Proof-DAG into Mathematical Sub-Theories

Run `hypo-tree exp cluster-corpus` to analyze Jaccard module similarities over `:PROOF_USES` and `:IMPORTS` edges and partition the graph into $K$ cohesive clusters:

```bash
go run ./cmd/hypo-tree exp cluster-corpus \
  --db experiments/lean-rh-evolution/data/lean_dag.rl \
  --clusters 8 \
  --out-dir experiments/lean-rh-evolution/suites/clusters
```

**Expected Output:**
```json
{
  "total_modules": 2209,
  "total_declarations": 24618,
  "cluster_count": 8,
  "clusters": [
    {"id": 1, "name": "LinearAlgebra_PolarDecomposition", "modules": 284, "declarations": 3120, "suite_path": "experiments/lean-rh-evolution/suites/clusters/cluster_001_LinearAlgebra.json"},
    {"id": 2, "name": "GaloisRep_Selmer_LocalGlobal", "modules": 312, "declarations": 3450, "suite_path": "experiments/lean-rh-evolution/suites/clusters/cluster_002_GaloisRep.json"}
  ],
  "status": "partitioned"
}
```

**Verify:**
```bash
ls -lh experiments/lean-rh-evolution/suites/clusters/cluster_*.json
```

---

## Step 2: Visualize the Macro-Level Sub-Theory Topology

Export the macro-level cluster map to interactive D3.js HTML, DOT, or Mermaid:

```bash
go run ./cmd/hypo-tree exp export-clusters \
  --db experiments/lean-rh-evolution/data/lean_dag.rl \
  --clusters-dir experiments/lean-rh-evolution/suites/clusters \
  --format html \
  --out /tmp/rh_corpus_clusters.html
```

**Expected Output:**
```json
{
  "clusters_total": 8,
  "format": "html",
  "out_path": "/tmp/rh_corpus_clusters.html",
  "status": "exported"
}
```

**Verify:**
```bash
open /tmp/rh_corpus_clusters.html
```

---

## Step 3: Execute Parallel Evolutionary Workers (Isolated CoW Temp Dirs)

Dispatch parallel workers across clusters. Each worker automatically creates an ephemeral copy of `lean_dag.rl` in `/tmp/leanbench-db-run_*` with zero database lock contention:

```bash
# Example: Launch Cluster 1 and Cluster 2 in parallel
go run ./cmd/leanbench eval run \
  --suite experiments/lean-rh-evolution/suites/clusters/cluster_001_LinearAlgebra.json \
  --db experiments/lean-rh-evolution/data/lean_dag.rl \
  --policy adaptive \
  --out experiments/lean-rh-evolution/results/cluster_001_run.json &

go run ./cmd/leanbench eval run \
  --suite experiments/lean-rh-evolution/suites/clusters/cluster_002_GaloisRep.json \
  --db experiments/lean-rh-evolution/data/lean_dag.rl \
  --policy adaptive \
  --out experiments/lean-rh-evolution/results/cluster_002_run.json &

wait
```

**Verify:**
```bash
ls -lh experiments/lean-rh-evolution/results/cluster_*_run.json
```

---

## Step 4: Grade and Diagnose Cluster Results

Grade each cluster against the 4-point validity contract and check for early-exit traps:

```bash
go run ./cmd/hypo-tree exp grade \
  experiments/lean-rh-evolution/results/cluster_001_run.json \
  --spec experiments/lean-rh-evolution/experiment-spec.md

go run ./cmd/hypo-tree exp diagnose \
  experiments/lean-rh-evolution/results/cluster_001_run.json
```

---

## Step 5: Visualize the Micro-Level Overlay for Any Cluster

Generate the 4-tier connected overlay visualizer for an executed cluster run:

```bash
go run ./cmd/hypo-tree exp export-graph \
  experiments/lean-rh-evolution/results/cluster_001_run.json \
  --format html \
  --out /tmp/cluster_001_overlay.html && open /tmp/cluster_001_overlay.html
```

---

## Troubleshooting

| Symptom | Root Cause | Remediation |
| :--- | :--- | :--- |
| `library not found: -lrelate_ffi` | `RELATE_LIB_DIR` missing from environment | Run `export RELATE_LIB_DIR=/Users/stephen.mcelhose.ext/repos/relate/target/release` |
| `database table is locked` | Worker attempting to write to shared master DB | Ensure `--db` passes master path so `eval_runner.go` auto-clones to an ephemeral `/tmp/` CoW path |
| Cluster has 0 held-out theorems | Insufficient hotspot density in small cluster | Adjust `--clusters` count or lower `--min-hotspot-score` flag |
