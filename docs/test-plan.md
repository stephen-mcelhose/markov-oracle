# Markov-Oracle Test Plan & Evaluation Strategy

## 1. Scope and Objectives

This test plan covers the full `markov-oracle` stack from raw knowledge-base parsing to embedded Relate ingestion, AST-guarded proof-carrying Go execution, Google ADK-Go agent orchestration, and MCP stdio serving.

Goals:
- Prevent silent mathematical errors (LU cancellation, unverified witnesses, broken lumpability/trace invariants).
- Prevent graph-query regressions (missing operators, anti-term blind spots, write-Cypher escapes).
- Prevent CLI, `Makefile`, and transport drift between `internal/tools`, `cmd/markov-oracle`, and `cmd/markov-oracle-mcp`.
- Measure end-to-end agent behavior with reproducible offline and live LLM evals.

## 2. Verification Layers

| Layer | Scope | Command | Gate / Target |
|---|---|---|---|
| Static checks | Formatting (`gofmt`), static analysis (`go vet`) | `make fmt-check vet` | Zero diffs, zero vet issues |
| Unit & Property | Parsers (`internal/schema`, `internal/kb`), independent math checkers (`internal/verify`), AST allowlist & linter (`internal/sandbox`), tool dispatch (`internal/tools`), CLI flag/env parsing (`cmd/markov-oracle`) | `make test` | 100% pass, `rapid` property suites pass |
| Integration (Embedded Relate + Real `markov`) | Full ingest into temp `.rl` bundle, read-only Cypher, `OperatorContext`, real `go run` against `../markov`, ADK `runner.New`, MCP in-memory & stdio binary | `make check` + `make ingest` + `make build` | 511+ nodes, 1986+ edges, all packages green |
| Deterministic Evals | Retrieval Recall@K, anti-term redirects, positive + adversarial witnesses, golden + adversarial sandbox code, ADK/MCP transport parity | `make eval` | 100% pass across all 4 deterministic eval suites |
| Live LLM Evals | Real Gemini model via `adkagent.New` + `runner.New` on `evals/live_cases.json` | `GOOGLE_API_KEY=... make eval-live` | Tool order, symbol grounding, `verified: true`, zero anti-terms |
| Performance | Parse, bundle load, full ingest, Cypher query latency, sandbox compile+run, ADK init, MCP traverse call | `make bench` | Parse <25ms, KB <100ms, Ingest <1.5s, Sandbox <3s, Init <250ms, MCP <15ms |

## 3. Eval Suites in Detail

### 3.1 Suite 1: Retrieval & Grounding (`TestEval_RetrievalAndGrounding`)
Verifies that `traverse_math_graph` retrieves exact `markov` operators, wiki derivations, `CONTEXT.md` canonical terms, Dreyfus maxims, and governing RFC 2119 rules from a freshly ingested Relate graph:
- Model reduction queries resolve `reduce.IsStronglyLumpable`, `reduce.Lump`, and `reduce.Trace`.
- Nearly-disconnected stationary queries resolve `solve.Stationary` and wiki `math/gth-algorithm`.
- Recovery ROI queries resolve `solve.MFPTToTarget` / `solve.MFPTDelta`.
- MDP optimal control queries resolve `control.ValueIteration` / `control.PolicyIteration`.
- `_Avoid_` anti-term queries (`SteadyState`, `HittingTime`, `MergeStates`, `SliceKernel`, `TransitionTable`) redirect to canonical terms.
- Rule queries for `tests` and `docs` return RFC 2119 rules and SHACL constraints.

### 3.2 Suite 2: Contract & Adversarial Witness Checking (`TestEval_ContractAndAdversarialWitness`)
Verifies `check_invariants` accepts mathematically sound witnesses and rejects forged or incomplete ones:
- Valid 4-state lumpable + stationary witness passes with residual <= `1e-9`.
- Corrupted stationary distribution fails `Left_Eigenvector_Fixed_Point`.
- Non-lumpable partition fails `Strong_Lumpability_Residual`.
- Non-row-stochastic kernel fails `Row_Stochasticity`.
- Incomplete witness (missing required matrices/vectors) fails rather than passing silently.
- Broken Schur trace commutation fails `Tower_Law`.
- Corrupted absorbing fundamental matrix fails `Fundamental_Matrix_Identity`.

### 3.3 Suite 3: Proof-Carrying Sandbox & Security (`TestEval_ProofCarryingSandbox`)
Executes real Go code against `../markov` and verifies both golden proofs and adversarial rejections:
- Golden proofs (`verified: true`):
  1. Nearly-disconnected 4-state chain ($\varepsilon = 10^{-8}$) via `solve.Stationary` (`Left_Eigenvector_Fixed_Point`, `Multi_Step_Invariance`).
  2. 4-state -> 2-state strong lumpability via `reduce.IsStronglyLumpable` + `reduce.Lump` + `solve.Stationary` (`Strong_Lumpability_Residual`, `Multi_Step_Commutation`, `Stationary_Distribution_Projection`, `Collector_Distributor_Left_Inverse`).
  3. Schur complement trace via `reduce.Trace` (`Tower_Law`, `Row_Stochasticity`).
  4. Absorbing chain via `solve.AbsorbingFundamental` (`Fundamental_Matrix_Identity`).
- Adversarial cases (MUST reject or return `verified: false`):
  1. Disallowed `net/http` import rejected before compilation.
  2. Disallowed `os/exec` import rejected before compilation.
  3. Raw LaTeX backslash (`\pi`) in Go doc comment triggers blocking rule violation (`verified: false`).
  4. Forged stationary witness emitted by Go code fails numerical verification (`verified: false`).
  5. Mutating Cypher (`CREATE`) rejected with `ErrReadOnly`.

### 3.4 Suite 4: Transport Parity (`TestEval_TransportParity`)
Verifies that `internal/tools.Service`, `internal/adkagent`, and `internal/mcpserver` expose identical core tool sets (`traverse_math_graph`, `check_invariants`, `run_markov_go`, `web_fetch`, `inspect_self_and_optimize`) and produce matching symbol contracts and verified verdicts for the same inputs.

### 3.5 Suite 5: Live LLM Agent Evals & Multi-Tier Benchmarks (`evals/benchmark_100.json`, `evals/live_cases.json`, `TestEvalLive_GeminiAgent`)
Runs multi-turn natural-language stochastic modeling prompts through `adkagent.New` + `runner.New` against a live Gemini model and real `data/markov.rl` + `sandbox.Runner`.
Each case is graded on:
- `ToolOrderOK`: `traverse_math_graph` invoked before any `run_markov_go` call.
- `SymbolsMatched`: required `markov` symbols queried or referenced.
- `VerifiedOK`: `run_markov_go` achieved `verified: true` when code execution is required.
- `WitnessMatchOK`: Ground-truth numerical equality and epsilon bounds on emitted `WitnessPayload` matrices and vectors (e.g. stationary distribution $\pi$, lumped matrices, partitions, MFPT vectors, reducible scalar class counts).
- `AntiTermClean`: zero `CONTEXT.md` `_Avoid_` anti-terms in the final response.
- `KeywordsMatched`: required error sentinels or theorem identifiers grounded in the answer.
- `MultiTrial`: Supports Pass@k and Pass^k multi-trial reliability evaluation.

### 3.6 Suite 6: Hub-and-Spoke Relate Topology & Trace-Guided Graph Optimization Evals (`internal/graph`, `internal/selfimprove`)
Verifies Relate-native topology and optimization contracts:
- 6 `(:TopicRouter)` core hubs route entry queries directly to canonical symbols (`[:ROUTES_TO]`).
- Symbol-scoped `(:Fact)` nodes (`[:APPLIES_TO]`) surface operational pitfalls, idioms, and witness contracts on demand.
- Cross-session tool provenance `(Session)-[:HAS_CALL]->(ToolCall)-[:TOUCHED]->(Symbol)` persists into `data/provenance.rl` and exports via `ExportTopologyMermaid`.
- `solve.MFPTToTarget` and `solve.MFPTDelta` compute empirical baseline MFPT and rank graph/workflow optimizations while hub-spam `prune` suppresses generic constructor noise.

## 4. Manual & Operational Smoke Checks

Run these before releasing or after changing `Makefile`, `cmd/*`, or `../relate`:
1. `make ingest` succeeds and prints node/edge totals without errors.
2. `make build` produces `bin/oracle-ingest`, `bin/markov-oracle`, and `bin/markov-oracle-mcp`.
3. `bin/markov-oracle -h` prints `-db`, `-markov`, `-model`, `console`, and `web` launcher modes.
4. `GOOGLE_API_KEY=... make web` starts the ADK-Go Web UI on `http://localhost:8080` and serves the `markov_oracle` agent.
5. Piping MCP JSON-RPC `initialize`, `tools/list`, and `tools/call` into `bin/markov-oracle-mcp -db data/markov.rl -markov ../markov` returns valid responses on stdout with zero log noise.

## 5. Known Boundaries & Operational Controls

- **Live Credentials & Dotenv**: `make eval-live`, `make web`, and CLI execution load environment variables automatically from `.env` via `internal/dotenv` (supporting `GOOGLE_CLOUD_PROJECT`, `GOOGLE_CLOUD_LOCATION`, `GEMINI_MODEL_NAME`, `GOOGLE_API_KEY`, and `GEMINI_API_KEY`). Without credentials, `TestEvalLive_GeminiAgent` skips cleanly while rubric grading and ground-truth witness assertion logic remain 100% verified offline by `TestEval_LiveCasesManifestAndGrading`.
- **Trace-Guided Graph Optimization Decoupling**: Through Offline Trace-Guided Graph Refinement, we analyze session logs in `data/provenance.rl` to prune bottleneck edges and generate Relate schema suggestions via `internal/selfimprove` and administrative CLI commands (`markov-oracle train-and-improve`), keeping runtime conversational agent context lean and free of tool sprawl.
- **Premature Optimization Protection**: Graph structural reorganizations proposed by `internal/selfimprove` enforce sample-size thresholds ($N \ge 3$ trajectories) to prevent overfitting to sparse exploratory traces.
- **Worktree Isolation**: Repository worktrees live under `.worktrees/`, which is ignored in `.gitignore` to prevent unstaged submodule/worktree tracking artifacts.
- **Relate Library Paths**: Default builds resolve `../relate/target/debug/librelate_ffi.dylib`. Override with `RELATE_LIB_DIR=../relate/target/release` for optimized production binaries.
