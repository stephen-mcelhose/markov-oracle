# Runbook: Inspecting & Comparing the Relate Knowledge Graph (`data/markov.rl` vs. `data/markov.raw.rl`)

This runbook walks you through inspecting the domain knowledge graph that backs Markov-Oracle's neuro-symbolic reasoning, comparing the evolved Hub-and-Spoke graph against the unoptimized Stage 0 baseline, and rebuilding a clean graph from source.

---

## 1. Goal & Mental Model

### What is inside `data/markov.rl`?
`data/markov.rl` is a single-file [Relate](https://relatedb.ai) database (**522 nodes, 2,005 edges, format version 5**) containing the complete symbolic contract of the `github.com/stephen-mcelhose/markov` Go library: API symbols, preconditions, sentinel errors, invariants, RFC 2119 rules, canonical terms, forbidden `_Avoid_` anti-terms, and empirical operational knowledge learned across benchmark runs.

### How the Evolved Graph Differs from the Raw Baseline

```mermaid
flowchart LR
    subgraph Raw["Stage 0 Baseline: data/markov.raw.rl (511 nodes)"]
        R_SYM["69 (:Symbol) nodes"]
        R_SYM -->|REQUIRES| R_PRE["39 (:Precondition)"]
        R_SYM -->|THROWS| R_ERR["4 (:Error)"]
        R_SYM -->|PROVES| R_INV["80 (:Invariant)"]
    end

    subgraph Evolved["Stage 2.1 Evolved: data/markov.rl (522 nodes)"]
        E_HUB{{"6 (:TopicRouter) Hubs<br/>(1-hop entry clusters)"}} -->|ROUTES_TO| E_SYM["69 (:Symbol) nodes"]
        E_FACT["5 (:Fact) Nodes<br/>(Empirical pitfalls & idioms)"] -->|APPLIES_TO| E_SYM
        E_ANTI["37 (:AntiTerm)<br/>(e.g. SteadyState)"] -. "<-AVOIDS- (:Term) -MAPS_TO->" .-> E_SYM
    end
```

- **`data/markov.raw.rl`** is the pure, unoptimized Stage 0 graph ingested directly from Go source, wiki, and `CONTEXT.md` (**0 `(:TopicRouter)` hubs, 0 `(:Fact)` nodes**).
- **`data/markov.rl`** adds **6 `(:TopicRouter)` core routing hubs** and **5 symbol-scoped `(:Fact)` pitfall nodes** that drove holdout accuracy from **60% → 90.0%** and cut Mean First-Passage Time (MFPT) by **-38.5%**.

---

## 2. Preconditions & Setup

Before running commands, verify:

1. **Relate CLI is installed** (v1.5.0+):
   ```bash
   relate --version
   ```
   *Expected*: `Relate v1.5.0` (or higher). Install with `curl -sSfL https://relatedb.ai/install.sh | bash` if missing.

2. **Both `.rl` bundles exist**:
   ```bash
   ls -lh data/markov.rl data/markov.raw.rl
   ```
   *Expected*: Both files present (~900 KB each).

3. **No exclusive write locks**:
   Close any interactive `relate -d data/markov.rl` shells in other terminals, and pass `--read-only` on all inspection queries below.

---

## 3. Step-by-Step Inspection & Verification

### Step 1: Verify Storage Health & Format Version

**Purpose**: Confirm both bundles are healthy, format version 5 (Relate v1.5.0 compatible), and inspect their node/relationship counts without executing Cypher.

**Command**:
```bash
relate info -d data/markov.rl | head -n 10
```

**Expected Output**:
```text
layout: .rl bundle
superblock version: 1
codec: parquet
format version: 5
checkpoint LSN: 49
commit timestamp: 77
total bytes: 921600
wal segments past checkpoint: 1
nodes (at checkpoint LSN 49): 522
relationships (at checkpoint LSN 49): 2005
```

**What this means**:
- `format version: 5`: Wide-column Parquet bundle readable by standard `relate` v1.5.0.
- `522 nodes / 2,005 relationships`: Includes the 511 base nodes + 6 `(:TopicRouter)` hubs + 5 `(:Fact)` nodes.

---

### Step 2: Compare Evolved vs. Raw Hub-and-Spoke Routing (`:TopicRouter`)

**Purpose**: See the exact 6 core routing hubs in `data/markov.rl` and verify that the Stage 0 baseline (`data/markov.raw.rl`) has none.

**Command**:
```bash
# Evolved graph (Stage 2.1):
relate --read-only -d data/markov.rl \
  "MATCH (r:TopicRouter)-[:ROUTES_TO]->(s:Symbol) RETURN r.name AS hub, collect(s.qualified_name) AS operators ORDER BY hub"

# Raw unoptimized baseline (Stage 0):
relate --read-only -d data/markov.raw.rl \
  "MATCH (r:TopicRouter) RETURN count(r) AS raw_router_count"
```

**Expected Output**:
```text
rows[6]{hub,operators}:
  Absorbing Chains & MFPT,["solve.MFPTDelta","solve.MFPTToTarget","solve.AbsorbingFundamental"]
  Communicating Classes & Reducibility,["solve.Stationary","solve.ClassifyStates"]
  Kernel Validation & Contracts,["markov.NewKernel"]
  Schur Complement & Temporal Censoring,["markov.NewKernel","reduce.Trace"]
  Spatial Quotienting & Lumpability,["solve.Stationary","reduce.CoarsestPartition","reduce.Lump","reduce.IsStronglyLumpable"]
  Stationary & GTH,["markov.NewKernel","solve.Stationary"]
```
```text
rows[1]{raw_router_count}:
  0
```

**What this means**:
- When an agent searches for an abstract topic (e.g. *"nearly-disconnected stationary"* or *"lumpability"*), `FindOperators` hits the `(:TopicRouter)` hub and returns the canonical cluster of symbols in **1 hop** instead of wandering flat lists.

---

### Step 3: Inspect Symbol-Scoped Empirical Facts (`:Fact`)

**Purpose**: View the operational pitfalls, error-checking idioms, and witness contracts attached directly to `(:Symbol)` nodes.

**Command**:
```bash
relate --read-only -d data/markov.rl \
  "MATCH (f:Fact)-[:APPLIES_TO]->(s:Symbol) RETURN s.qualified_name AS symbol, f.kind AS kind, f.text AS fact"
```

**Expected Output**:
```text
rows[5]{symbol,kind,fact}:
  solve.Stationary,pitfall,"Pass tol strictly smaller than the smallest nonzero off-diagonal coupling eps (use 1e-12 by default, 1e-15 when eps <= 1e-11); passing 1e-9 on eps=1e-9 chains falsely triggers ErrSingularOperator."
  solve.Stationary,idiom,"Check wrapped sentinel errors with errors.Is(err, markov.ErrSingularOperator), never ==. Never call log.Fatalf before EmitWitness."
  markov.NewKernel,witness,"Use pre-defined NewKernelFromRows(rows) and EmitWitness(payload). When NewKernel returns ErrNotStochastic (check via errors.Is), do NOT log.Fatalf — emit WitnessPayload{boolean: false} with EmitWitness."
  reduce.Trace,witness,"After tracing onto a subset S1, state indices are re-indexed 0..len(S1)-1. For Tower Law verification, set traced_kernel and double_traced_kernel to MatTo2D(finalTraced.P) and direct_traced_kernel to MatTo2D(directTraced.P)."
  reduce.IsStronglyLumpable,witness,"When IsStronglyLumpable returns false, emit WitnessPayload with kernel: rows, partition: part, boolean: false via EmitWitness (do NOT call reduce.Lump on a non-lumpable partition)."
```

**What this means**:
- These 5 facts are returned automatically when the agent looks up the corresponding symbol. For example, the `tol < eps` pitfall prevents false `ErrSingularOperator` failures on ill-conditioned Courtois NCD chains ($\varepsilon = 10^{-10}$).

---

### Step 4: Inspect Symbol Contracts (`REQUIRES`, `THROWS`, `PROVES`)

**Purpose**: Trace the exact preconditions, sentinel errors, and mathematical invariants that `check_invariants` reads before the agent writes Go code.

**Command**:
```bash
relate --read-only -d data/markov.rl \
  "MATCH (s:Symbol {qualified_name: 'solve.Stationary'}) \
   OPTIONAL MATCH (s)-[:REQUIRES]->(p:Precondition) \
   OPTIONAL MATCH (s)-[:THROWS]->(e:Error) \
   OPTIONAL MATCH (s)-[:PROVES]->(i:Invariant) \
   RETURN s.qualified_name AS symbol, collect(DISTINCT p.expr) AS preconditions, collect(DISTINCT e.name) AS errors, collect(DISTINCT i.name) AS invariants"
```

**Expected Output**:
```text
rows[1]{symbol,preconditions,errors,invariants}:
  solve.Stationary,["Unichain ($|\\text{Recurrent}(P)| = 1$; unique stationary distribution)"],["ErrSingularOperator"],["Trace Restriction Compatibility","Multi-Step Invariance","Left-Eigenvector Fixed Point","Doubly Stochastic Uniformity"]
```

**What this means**:
- Every operator in `markov` has machine-readable preconditions (`p.expr`), sentinel errors (`e.name`), and verifiable theorem invariants (`i.name`) linked in the graph.

---

### Step 5: Verify Anti-Term Interception (`[:AVOIDS]`)

**Purpose**: Confirm how forbidden `_Avoid_` anti-terms (such as `ChainMatrix`, `Cluster`, or `Coarsen`) are intercepted and redirected to canonical `markov` terminology and Go symbols.

**Command**:
```bash
relate --read-only -d data/markov.rl \
  "MATCH (a:AntiTerm)<-[:AVOIDS]-(t:Term)-[:MAPS_TO]->(s:Symbol) \
   RETURN a.name AS forbidden_anti_term, t.name AS canonical_term, s.qualified_name AS symbol \
   ORDER BY a.name LIMIT 10"
```

**Expected Output**:
```text
rows[10]{forbidden_anti_term,canonical_term,symbol}:
  Accumulator,Estimator,infer.Estimator
  AggregatorMatrix,IndicatorMatrix (Collector Matrix $V$),markov.Partition.IndicatorMatrix
  AggregatorMatrix,IndicatorMatrix (Collector Matrix $V$),markov.IndicatorMatrix
  Buckets,Partition,markov.Partition
  ChainMatrix,Kernel,markov.Kernel
  ChiSquareTest,MarkovOrderTest ($G^2$),infer.MarkovOrderTest
  Cluster,CommunicatingClass (SCC),solve.StateClasses
  Cluster,CommunicatingClass (SCC),solve.ClassifyStates
  Clustering,Partition,markov.Partition
  Coarsen,Lump (Kemeny–Snell Quotient),reduce.Lump
```

**What this means**:
- Rather than relying on fuzzy dense vector similarity (which blurs anti-terms with valid terms), reverse `[:AVOIDS]` traversal deterministically maps anti-terms to canonical symbols, yielding **0% anti-term leaks** across all evaluations.

---

### Step 6: Test Embedded Tantivy Full-Text Search (`ft_symbol`)

**Purpose**: Run Relate's native BM25 full-text index directly to see how lexical symbol discovery scores candidates in under 3ms.

**Command**:
```bash
relate --read-only -d data/markov.rl \
  "CALL db.index.fulltext.queryNodes('ft_symbol', 'stationary', {limit: 5}) \
   YIELD node, score \
   RETURN node.qualified_name AS symbol, round(score, 3) AS bm25_score"
```

**Expected Output**:
```text
rows[3]{symbol,bm25_score}:
  solve.Stationary,7.24
  solve.MustStationary,2.297
  solve.EntropyRate,1.677
```

**What this means**:
- Relate evaluates BM25 full-text search in-process inside the single `.rl` file with zero external search server or network latency.

---

### Step 7: Rebuild a Fresh Knowledge Graph (Optional — Requires Local Go Build)

**Purpose**: Regenerate either an optimized graph (with hubs & facts) or a pure Stage 0 raw graph from a local checkout of `../markov`.

**Commands**:
```bash
# Build a fresh Stage 0 raw graph (no TopicRouter hubs, no Fact nodes):
./bin/oracle-ingest -markov ../markov -raw -out data/my_raw_graph.rl

# Build a full evolved graph (auto-seeds 6 TopicRouter hubs + 5 Fact nodes):
./bin/oracle-ingest -markov ../markov -out data/my_evolved_graph.rl
```

**Expected Output**:
```text
Ingested markov knowledge graph into data/my_raw_graph.rl
  Symbol:            69
  ...
  TotalNodes:        511 (loaded: 511)
  Edges:             1986 (loaded: 1986, preserved shortcuts: 0)
```

---

## 4. Troubleshooting & Common Errors

| Symptom | Cause | Solution |
| :--- | :--- | :--- |
| `Failed to open Relate: storage locked: .../data/markov.rl` | Another process (such as an interactive `relate` shell or running `make web`) holds the lock on the `.rl` file. | Close the open interactive terminal (or check with `pgrep -fl relate`) and always pass `--read-only` when running inspection queries. |
| `storage error: unsupported snapshot version 7` | The `.rl` bundle was written by a bleeding-edge `librelate_ffi` build (ADR-0735, format v7) while the installed `relate` CLI is v1.5.0 (format v5). | Check `relate info -d <file>`. All committed bundles (`data/markov.rl`, `data/markov.raw.rl`, `data/provenance.rl`) are format version 5 for v1.5.0 compatibility. |
| `oracle-ingest: parse surface ".../surface.jsonld": no such file` | Running Step 7 without a local checkout of the `markov` repository at `../markov`. | Clone `git clone https://github.com/stephen-mcelhose/markov.git ../markov` or pass `-markov /path/to/markov`. |
