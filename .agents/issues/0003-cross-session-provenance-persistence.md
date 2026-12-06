# Issue 0003: Cross-Session Trajectory Persistence and Multi-Sample Self-Improvement

**Status**: Open  
**Component**: `internal/provenance`, `internal/selfimprove`, `internal/graph`  
**Created**: 2026-12-05  

## Problem Description
Currently, `internal/provenance` maintains an in-memory session trajectory store that resets across process restarts. To enable continuous self-improvement across many evaluation and production sessions, trajectory provenance must be persisted across sessions directly inside the Relate knowledge graph or a durable SQLite/JSONL ledger.

## Proposed Architecture

1. **Persistent Relate Provenance Model**:
   - Implement the RelateDB Tool-Call Provenance pattern in the persistent database:
     ```cypher
     CREATE (s:Session {id: $session_id, app: 'markov-oracle', created_at: $ts})
     CREATE (s)-[:HAS_CALL {ts: $ts}]->(c:ToolCall {
       id: $call_id,
       seq: $seq,
       tool: $tool_name,
       intent: $intent,
       status: $status,
       duration_ms: $dur
     })
     FOREACH (urn IN $touched_urns |
       MATCH (target {id: urn})
       MERGE (c)-[:TOUCHED]->(target)
     )
     ```

2. **Cross-Session Trajectory Aggregator**:
   - Query all historical sessions from Relate via Cypher:
     ```cypher
     MATCH (s:Session)-[:HAS_CALL]->(c:ToolCall)
     RETURN s.id AS session_id, c.seq AS seq, c.tool AS tool, c.status AS status, [(c)-[:TOUCHED]->(n) | n.id] AS touched
     ORDER BY s.id, c.seq
     ```
   - Feed aggregated cross-session trajectories into `selfimprove.AnalyzeTrajectories`.

3. **Continuous Matrix Estimation**:
   - Accumulate empirical transition matrices over hundreds of sessions.
   - Guard against sample variance with Dirichlet priors and sample-size thresholds.
