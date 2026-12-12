# Runbook: Hierarchical Sub-Cluster Partitioning & Fractal Decomposition

**Goal:** Recursively subdivide a parent sub-theory cluster into $N$ fine-grained child clusters ("clustering all the way down"), generate nested declarative suite manifests (`suites/clusters/<parent>_sub/*.json`), inspect sub-cluster topic distributions, and execute isolated multi-level evolutionary tournaments.

---

## Preconditions

Before executing recursive clustering, verify that the macro-level cluster suites have been generated and that the Lean environment is ready:

1. RelateDB C-FFI environment variables are exported:
   ```bash
   export RELATE_LIB_DIR=/Users/stephen.mcelhose.ext/repos/relate/target/release
   export CGO_LDFLAGS="-L$RELATE_LIB_DIR"
   export DYLD_LIBRARY_PATH="$RELATE_LIB_DIR"
   ```

2. Parent cluster suite exists:
   ```bash
   ls -lh experiments/lean-rh-evolution/suites/clusters/cluster_001_Spanning_RemainingTerms.json
   ```
   **Verify:** File exists and contains valid JSON with non-empty `items`.

3. Docker Lean 4 oracle image is built and accessible:
   ```bash
   docker image inspect markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib >/dev/null && echo "DOCKER_IMAGE_READY"
   ```
   **Verify:** Prints `DOCKER_IMAGE_READY`.

---

## Step 1: Recursively Subdivide a Parent Cluster Suite

Run `hypo-tree exp subdivide-cluster` to isolate the constituent modules of a parent cluster, re-score local dependency graph centrality, and partition into $N$ child sub-clusters:

```bash
go run ./cmd/hypo-tree exp subdivide-cluster \
  experiments/lean-rh-evolution/suites/clusters/cluster_001_Spanning_RemainingTerms.json \
  --clusters 8 \
  --out-dir experiments/lean-rh-evolution/suites/clusters/cluster_001_sub
```

**Expected Output:**
```json
{
  "total_modules": 18,
  "total_declarations": 198,
  "cluster_count": 8,
  "clusters": [
    {
      "id": 1,
      "name": "cluster_001_Spanning_RemainingTerms_sub001_Spanning_RemainingTerms_Gain",
      "primary_topic": "New.Spanning.RemainingTerms.Gain",
      "module_count": 2,
      "declaration_count": 22,
      "suite_path": "experiments/lean-rh-evolution/suites/clusters/cluster_001_sub/cluster_001_Spanning_RemainingTerms_sub001_Spanning_RemainingTerms_Gain.json"
    }
  ],
  "status": "subdivided"
}
```

**Verify:**
```bash
ls -lh experiments/lean-rh-evolution/suites/clusters/cluster_001_sub/*.json
```

---

## Step 2: Inspect and Visualize the Sub-Cluster Topology

Export the fine-grained sub-cluster tree to interactive HTML or Mermaid to audit task distributions and complexity tiers:

```bash
go run ./cmd/hypo-tree exp export-clusters \
  --clusters-dir experiments/lean-rh-evolution/suites/clusters/cluster_001_sub \
  --format html \
  --out /tmp/c001_subclusters.html
```

**Expected Output:**
```json
{
  "clusters_total": 8,
  "format": "html",
  "out_path": "/tmp/c001_subclusters.html",
  "status": "exported"
}
```

**Verify:**
```bash
open /tmp/c001_subclusters.html
```

---

## Step 3: Execute Parallel Evolutionary Workers on Leaf Sub-Clusters

Launch parallel workers on individual child sub-clusters in isolated Copy-on-Write (CoW) environments:

```bash
# Example: Launch Sub-Cluster 1 and Sub-Cluster 2 in parallel
go run ./cmd/leanbench eval run \
  --suite experiments/lean-rh-evolution/suites/clusters/cluster_001_sub/cluster_001_Spanning_RemainingTerms_sub001_Spanning_RemainingTerms_Gain.json \
  --db experiments/lean-rh-evolution/data/lean_dag.rl \
  --policy adaptive \
  --out experiments/lean-rh-evolution/results/c001_sub001_run.json &

go run ./cmd/leanbench eval run \
  --suite experiments/lean-rh-evolution/suites/clusters/cluster_001_sub/cluster_001_Spanning_RemainingTerms_sub002_Spanning_RemainingTerms_Sum.json \
  --db experiments/lean-rh-evolution/data/lean_dag.rl \
  --policy adaptive \
  --out experiments/lean-rh-evolution/results/c001_sub002_run.json &

wait
```

**Verify:**
```bash
ls -lh experiments/lean-rh-evolution/results/c001_sub*_run.json
```

---

## Step 4: Grade Leaf Sub-Cluster Results and Check Bridge Transfer

Grade the leaf runs against the 4-point validity contract and check whether stashed bridge lemmas transfer across adjacent sub-theories:

```bash
go run ./cmd/hypo-tree exp grade \
  experiments/lean-rh-evolution/results/c001_sub001_run.json \
  --spec experiments/lean-rh-evolution/experiment-spec.md

go run ./cmd/hypo-tree exp diagnose \
  experiments/lean-rh-evolution/results/c001_sub001_run.json
```

---

## Troubleshooting

| Symptom | Root Cause | Remediation |
| :--- | :--- | :--- |
| `no cluster suite files found` | Out-dir path mismatch or glob failure | Ensure `--clusters-dir` points directly to the sub-cluster directory containing `*.json` |
| `0 candidate hotspots found in sub-cluster` | Module sub-namespace is too narrow or has low proof lines | Lower `--min-hotspot-score` (e.g. `--min-hotspot-score 5`) or reduce `--clusters` count |
| Worker thread contention during parallel run | Shared SQLite/RelateDB write lock | Ensure `--db` passes the Golden Master path so `eval_runner.go` auto-clones into ephemeral `/tmp/` CoW dirs |
