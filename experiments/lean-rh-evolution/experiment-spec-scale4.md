# Single-Knob Experiment Spec: Scale 4 (Topological Partition Depth Knob)

**Track:** `experiments/lean-rh-evolution`  
**Node ID:** `scale4_cluster_depth`  
**Parent Node:** `scale3_rh_reduction` (WIN, merged in PR #50)  
**Status:** `LOCKED_PRE_REGISTERED`

---

## 1. Single Independent Variable Turned (The Knob)

- **The Knob:** `cluster_depth` (Topological Graph Partitioning Granularity)
  - **Baseline (Depth 0 / Flat):** 1 un-partitioned global suite over the 400k LOC corpus (`suites/rh.json`).
  - **Intervention (Depth 1 / Macro Shards, $K=8$):** 8 weakly-coupled mathematical sub-theory clusters (`suites/clusters/cluster_001..008.json`) executed with isolated CoW worker sharding.

## 2. Variables Held Strictly Constant (Controlled Invariants)

- **Model:** `gemini-3.7-flash` (Vertex AI, `GOOGLE_CLOUD_LOCATION=global`)
- **Temperature:** `0.2`
- **Max Epochs:** `3`
- **Max Turns:** `8`
- **Early-Exit Bloat Gate:** `MinEarlyExitCompression = 0.85` (for baselines $\ge 10,000$)
- **Oracle Isolation:** Docker `markov-oracle/lean4-oracle:v4.37.0-rc1-mathlib` (`--network none --read-only --cap-drop ALL`)
- **DB Isolation:** Copy-on-Write clone of immutable Golden Master `data/lean_dag.rl` into ephemeral `/tmp/leanbench-db-*` per worker

---

## 3. Falsifiable Hypotheses & Predicates

### H1 (Sub-Theory Focused Compression)
Partitioning into specialized sub-theories allows agents to discover domain-specific bridge abstractions that achieve $\ge 50.0\%$ mean `Expr.size` compression across held-out cluster theorems.
- **Falsification Threshold:** `heldout_mean_compression < 0.50`

### H2 (Cross-Theorem Lemma Reuse)
Stashed bridge lemmas generated during cluster training are reused by $\ge 50.0\%$ of held-out theorems within the same mathematical sub-theory.
- **Falsification Threshold:** `cluster_lemma_reuse_rate < 0.50`

### H3 (Parallel Throughput Scaling)
Concurrent multi-worker execution across the 8 cluster suites scales linearly with zero RelateDB write-lock failures or memory collisions.
- **Falsification Threshold:** `db_lock_errors > 0 || memory_faults > 0`

---

## 4. Verification Gate

```bash
# Verify baseline cluster compilation and dry-run budget
hypo-tree exp check-baselines --suite experiments/lean-rh-evolution/suites/clusters/cluster_001_Spanning_RemainingTerms.json
```
