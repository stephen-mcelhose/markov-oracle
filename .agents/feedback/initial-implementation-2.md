# Adversarial Review: Initial Implementation & Plans (v2)

## 1. Critical Thesis-Breaking Flaws

- **`[:SEE_ALSO]` shortcuts are write-only theater.**
  `internal/graph/mutate.go` writes `[:SEE_ALSO {created_by: 'oracle_optimizer'}]` and `ListOptimizerShortcuts` reads them for pruning, but `internal/graph/queries.go` (`FindOperators`, `OperatorContext`, `SearchKnowledge`) **never traverses `[:SEE_ALSO]`**. Applying optimizer mutations changes zero bytes of what `traverse_math_graph` returns to the LLM. The self-improvement loop is physically disconnected.

- **MFPT "improvement" is simulated, not empirical.**
  `internal/selfimprove/optimize.go` computes `solve.MFPTDelta` by perturbing an empirical co-occurrence matrix (`perturbationDelta = 0.25`) — assuming adding a graph edge shifts LLM transition probability by 0.25. There is no train/holdout eval split and no before/after measurement proving a Relate mutation reduces actual tool hops, tokens, or improves `pass@k`. Any hackathon judge will ask *"show me before vs. after on real runs."*

- **Half the new plumbing is unwired dead code in `cmd/`.**
  - `provenance.NewFileStore` + `svc.SetProvenanceStore` exist and pass unit tests, but neither `cmd/markov-oracle/main.go` nor `cmd/markov-oracle-mcp/main.go` calls them. Production still loses all provenance on process exit.
  - `svc.SetWebFetchPolicy` is never called in `cmd/`. Default `AllowedDomains` is empty (open internet).
  - `eval.CalculateMultiTrialScorecard` is implemented in `internal/eval/harness.go`, never invoked in `internal/eval/live_test.go`.

## 2. Implementation & Security Gaps

- **Dual web-fetch bypasses SSRF & provenance controls.**
  `cmd/markov-oracle/main.go` sets `UseGeminiURLContext: true` while also registering `web_fetch`. Gemini's native URL context tool bypasses `WebFetchPolicy`, `AllowedDomains`, untrusted-content framing, and `provenance.Store`. Pick one boundary.

- **Redundant token bloat between `traverse_math_graph(symbol_detail)` and `check_invariants`.**
  Both call `s.reader.OperatorContext(sym)` and return overlapping preconditions, `throws`, `invariants`, and governing `rules`. In a mandatory 3-tool chain, the model pays twice in context tokens for the same contract payload.

- **`inspect_self_and_optimize` in runtime chat toolset is tool sprawl.**
  Keeping a meta-optimizer in the 5-tool runtime schema (`adkagent` + `mcpserver`) adds schema tokens and gives the model a distraction during math problem-solving. It belongs in an admin CLI / offline loop (`train-and-improve`), not interactive math chat.

- **Sandbox isolation is AST-only, not OS-level.**
  Allowlisting Go imports stops obvious `net/http` / `os/exec` abuse, but `go run` still executes arbitrary Go code on the host (CPU/memory exhaustion, `//go:linkname` / `unsafe` edge cases if not explicitly blocked, disk writes via temp dirs). Acceptable for local hackathon demo, fatal if exposed as a public web endpoint.

- **Local `replace` directives in `go.mod` break reproducibility.**
  `../relate/clients/go`, `../markov`, `../adk-go` + `../relate/target/debug/librelate_ffi.dylib` mean nobody (including hackathon judges) can `go install` or run without an exact 4-repo sibling directory layout and pre-built Rust FFI dylib.

## 3. Plan Flaws (Issues 0002–0004)

- **Issue 0002 (`benchmark_100.json`) risks overfitting & eval cost blowup.**
  - Running 100 live LLM cases × `k` trials × multi-step tool calls + `go run` compilation (~1–3s each) will take 15–40 minutes and burn quota. Define a fast stratified subset (e.g., 12-case dev split / 20-case holdout).
  - Training (`train-and-improve`) and evaluating on the same `benchmark_100.json` is data leakage. Split `benchmark_100.json` into **train (60) / eval-holdout (40)** now.
  - `evals/live_cases.json` only has `expected_witness` on 2 of 4 cases; `live_schur_trace_tower_law` still has no ground-truth numerical check.

- **Issue 0003 (Relate vs. JSONL provenance) has split-brain design.**
  JSONL persistence (`internal/provenance/jsonl.go`) is already implemented, while Issue 0003 proposes storing `(Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(target)` directly in Relate. Pick one source of truth. For a **RelateDB hackathon**, storing provenance in Relate itself (or a separate `provenance.rl` bundle so `markov.rl` stays read-only/clean) is a far stronger demo than a flat JSONL file.

- **Issue 0004 (`train-and-improve --apply-cypher`) has a file-locking / lifecycle hazard.**
  Opening `data/markov.rl` read-only for the agent and read-write for `--apply-cypher` in the same process risks lock contention or stale read snapshots. Also, `make ingest` overwrites `data/markov.rl` and **wipes all learned `[:SEE_ALSO]` edges** unless learned edges are persisted separately or replayed on ingest.

- **Weak RelateDB differentiation in the demo story.**
  Right now, 90% of the repo's impressiveness is `markov` + Go sandbox + witness verification. A cynical RelateDB judge could say: *"You could have replaced Relate with a 500-line JSON file + SQLite."* Graph queries (multi-hop traversals, provenance-linked subgraph queries, `[:SEE_ALSO]` actually changing retrieval, and visualizable graph topology) must carry visible weight.

## 4. Highest-Leverage Fixes (Priority Order)

1. **Close the `[:SEE_ALSO]` read loop** in `internal/graph/queries.go` (`OperatorContext` + `FindOperators`) so optimizer-added edges actually surface related symbols/derivations to the agent.
2. **Wire `provenance` persistence & `WebFetchPolicy` allowlist in `cmd/`** (and disable `UseGeminiURLContext` so all web access goes through one audited boundary).
3. **Split `benchmark_100.json` into train vs. holdout** and run one real before/after `train-and-improve` experiment showing concrete delta (MFPT, tool calls/task, `pass@k`) on the holdout set.
4. **Prevent `make ingest` from clobbering learned edges** (export/re-import `oracle_optimizer` edges or store provenance/overlays cleanly).
5. **Add a Relate-native visualization/inspection output** (export Cypher subgraph of `(Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Symbol)` + learned `[:SEE_ALSO]` edges as Mermaid/DOT/JSON for the hackathon demo).
