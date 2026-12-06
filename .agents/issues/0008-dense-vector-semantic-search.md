# Issue 0008: Dense Vector Semantic Search & Hybrid Retrieval in Relate

**Status**: Backlog / Future Exploration  
**Component**: `internal/graph`, `cmd/oracle-ingest`, `internal/tools`  
**Created**: 2026-12-06  
**Priority**: Low (Deferred post-hackathon; current lexical + graph routing achieves 90% holdout)

---

## 1. Problem Description & Background

Markov-Oracle currently relies on a **symbolic and lexical retrieval pipeline** inside `internal/graph/queries.go` (`FindOperators`):
1. Reverse `[:AVOIDS]` anti-term interception (`AntiTerm <-[:AVOIDS]- Term -[:MAPS_TO]-> Symbol`).
2. Hub-and-Spoke `(:TopicRouter)-[:ROUTES_TO]->(:Symbol)` core routing hubs.
3. Tantivy BM25 full-text indexing (`db.index.fulltext.queryNodes` on `ft_symbol`, `ft_wiki`, `ft_term`, `ft_maxim`, `ft_rule`).
4. Exact/substring property scans and 1-hop `[:SEE_ALSO]` shortcut expansions.

While this architecture delivered **90.0% unseen holdout pass rate**, **100% Hard tier accuracy**, and **0% anti-term leaks**, it does not perform **dense vector embedding similarity search** (e.g., cosine similarity over 768-dimensional vector embeddings).

When users phrase queries using abstract behavioral descriptions without standard keywords (e.g., *"compressing state space without losing Markov property"* or *"matrices that don't oscillate"*), retrieval relies on substring matching and topic router keywords rather than semantic vector proximity.

---

## 2. Technical Challenges & Trade-Offs

### A. Semantic Blur vs. Hard Anti-Term Contracts
In standard dense vector spaces, mathematical anti-terms have high cosine similarity to their forbidden counterparts:
- `SteadyState` and `StationaryDistribution` have \(\approx 0.92\) cosine similarity.
- In Markov-Oracle, `SteadyState` is an explicitly forbidden `_Avoid_` anti-term that must map to `solve.Stationary` without ever echoing the anti-term in output.
- Pure vector search risks blurring strict contract boundaries unless strictly post-filtered by the symbolic graph.

### B. Relate Storage Format & CLI Version Stability
- **Relate v1.5.0** (the current official stable release) supports up to **snapshot format version 5**.
- Native Relate vector indexes (`db.index.vector.*`, packed vector storage ADR-0735) require **snapshot format version 7+**, which is currently on Relate's unreleased master branch and fails with `unsupported snapshot version 7` in `relate` v1.5.0.
- Adopting vector search must not break portability or zero-build CLI inspection for evaluators running stable `relate` v1.5.0.

### C. Latency Budget
- Local Tantivy BM25 + graph traversal executes in **0.5ms – 2.5ms**.
- Calling external embedding models (e.g. Google Vertex `text-embedding-004`) adds **150ms – 300ms** per search call over the network.

---

## 3. Proposed Architecture: Hybrid Retrieval (Vector + BM25 + Graph)

When Relate vector indexing stabilizes in an official release, implement a 3-way **Reciprocal Rank Fusion (RRF)** or weighted score combiner:

```mermaid
flowchart TD
    Q["User Query"] --> EMB["Embed Query<br/>(text-embedding-004)"]
    Q --> FT["Tantivy BM25 Fulltext<br/>(ft_symbol, ft_wiki)"]
    Q --> TR["TopicRouter Match<br/>(6 Core Hubs)"]

    EMB --> VEC["Vector Search<br/>(Cosine Sim on s.embedding)"]
    
    VEC --> RRF["Hybrid Rank Fusion<br/>Score = 0.4*Vec + 0.3*BM25 + 0.3*Router"]
    FT --> RRF
    TR --> RRF

    RRF --> GATE{"Symbolic Anti-Term Gate<br/>(:AntiTerm)<-[:AVOIDS]-"}
    GATE -- "Matches AntiTerm" --> REDIR["Redirect to Canonical Symbol<br/>Strip Anti-Term Token"]
    GATE -- "Clean" --> OUT["Ranked Operator Hit List"]
```

### Proposed Changes
1. **`cmd/oracle-ingest`**:
   - Optional flag `-embed` that calls `text-embedding-004` to compute embeddings for all 522 nodes (`:Symbol`, `:WikiPage`, `:Term`, `:Fact`).
   - Store vectors as node properties `s.embedding`.
2. **`internal/graph/schema_ddl.go`**:
   - Add vector index creation when supported by target Relate version (`CREATE VECTOR INDEX idx_symbol_embedding FOR (s:Symbol) ON (s.embedding)`).
3. **`internal/graph/queries.go`**:
   - Query vector index with `db.index.vector.queryNodes('idx_symbol_embedding', $limit, $vec)`.
   - Fuse scores with BM25 and TopicRouter boosts.
   - Enforce the hard `[:AVOIDS]` gate post-retrieval.

---

## 4. Invariants & Acceptance Criteria

When this issue is revisited:
- [ ] **Zero Anti-Term Leaks**: The hybrid search MUST maintain **100% zero anti-term violations** on `evals/benchmark_100.json`.
- [ ] **No Benchmark Regression**: Holdout pass rate MUST remain $\ge 90.0\%$ (18/20) and Hard tier MUST remain $100\%$ (4/4).
- [ ] **Graceful Fallback**: The search engine MUST fall back seamlessly to BM25 full-text + graph routing if embeddings are absent or if the Relate store does not contain a vector index.
- [ ] **Relate Version Compatibility**: The `.rl` bundle format MUST remain readable by the standard `relate` CLI distribution.
