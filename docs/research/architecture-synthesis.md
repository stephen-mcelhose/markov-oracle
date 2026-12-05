# Architecture synthesis: top-down intent versus bottom-up reality

This document reconciles the top-down `markov-oracle` product specification with the bottom-up facts verified in [markov.md](markov.md), [relate.md](relate.md), and [google-adk.md](google-adk.md). Each section names a concrete mismatch or constraint discovered during research and the structural decision locked before PR-01 begins.

## End-to-end data and control flow

```mermaid
flowchart LR
    subgraph Ingest ["Offline Ingest (PR-01 to PR-03)"]
        MRepo["../markov + ~/.cursor/rules"] --> Parsers["internal/schema + internal/kb<br/>(pure Go, zero cgo)"]
        Parsers --> Loader["internal/graph LoadKnowledgeGraph<br/>(Cypher MERGE + constraints + fulltext)"]
        Loader --> Store[("Relate store<br/>(Parquet dir or .rl)")]
    end

    subgraph Runtime ["Online Agent and MCP Runtime (PR-04 to PR-07)"]
        Store -->|"OpenReadOnly + per-call Connection"| Tools["internal/tools.Service<br/>(shared DTOs with jsonschema tags)"]
        Tools --> Sandbox["internal/sandbox<br/>(AST allowlist + rulelint + go run)"]
        Sandbox --> Verify["internal/verify<br/>([:PROVES] numerical checks)"]
        Tools --> ADK["internal/adkagent<br/>(ADK-Go console + web)"]
        Tools --> MCP["internal/mcpserver<br/>(stdio MCP server)"]
    end
```

## Reconciled decisions from bottom-up findings

### 1. Shared DTOs serve both ADK-Go and MCP with zero schema drift

- **Top-down need**: Expose `traverse_math_graph`, `check_invariants`, and `run_markov_go` to both Google ADK-Go and external MCP clients (Cursor, Claude Code, LangChain).
- **Bottom-up fact**: Both `adk-go/tool/functiontool.New` and `modelcontextprotocol/go-sdk/mcp.AddTool` infer JSON schemas using `github.com/google/jsonschema-go` from `json:"..."` and `jsonschema:"..."` struct tags, and both require struct or map inputs.
- **Decision**: Put all three tool input/output structs in `internal/tools` with `json` and `jsonschema` tags. `internal/adkagent` and `internal/mcpserver` become thin 50-line adapters over `internal/tools.Service`.

### 2. Per-call Relate `Connection` on a shared read-only `Database`

- **Top-down need**: Serve concurrent read queries safely (for example, ADK web UI or parallel MCP tool calls) while making graph mutation impossible from LLM-supplied Cypher.
- **Bottom-up fact**: `*relate.Database` is goroutine-safe (`callsOverlap`), whereas `*relate.Connection` serializes calls behind a mutex (`callsSerialize`). `relate.OpenReadOnly` enforces write refusal at the C/Rust engine boundary, and `Connection.SetStatementTimeout` bounds runaway queries.
- **Decision**: `internal/graph.ReadStore` holds one `*relate.Database` opened via `relate.OpenReadOnly` and opens a short-lived `*relate.Connection` (with a default statement timeout, for example 2 seconds) per query call, closing it via `defer`.

### 3. Support both Parquet directory stores and `.rl` bundles

- **Top-down need**: Fast local startup and single-file portability, plus ability to re-ingest while inspecting.
- **Bottom-up fact**: Relate `.rl` bundles take an exclusive file lock when opened for writing (blocking concurrent read-only openers), whereas native Parquet directory stores allow concurrent read-only readers alongside a writer and reload fastest.
- **Decision**: `cmd/oracle-ingest` and `internal/graph.OpenReadOnly` accept any Relate URI (`data/markov` directory, `data/markov.rl` single file, or `:memory:` in tests). Default `Makefile` ingest target writes `data/markov.rl` for single-file portability while documenting directory mode when concurrent ingest and read is needed.

### 4. Use Relate native full-text indexes for wiki and concept discovery

- **Top-down need**: Let the agent find relevant operators and derivations from natural-language symptoms (such as "nearly-disconnected chain" or "compress 1000-state matrix") before running exact multi-hop Cypher.
- **Bottom-up fact**: Relate supports `CREATE FULLTEXT INDEX idx FOR (n:Label) ON EACH [n.title, n.body]` and `CALL db.index.fulltext.queryNodes(...)` natively, while `=~` in `WHERE` is whole-string match only and full-text queries do not support `/re/` regex.
- **Decision**: Create full-text indexes in `PR-03` (`internal/graph/schema_ddl.go`) over `Symbol`, `WikiPage`, `Term`, `SituationalMaxim`, and `Rule` text fields so `TraverseMathGraph` (`intent: "discover"`) ranks matches cleanly without slow `CONTAINS` scans or regex pitfalls.

### 5. Single-label `MERGE` plus `SET` during idempotent ingestion

- **Top-down need**: Re-running `cmd/oracle-ingest` after `../markov` or `~/.cursor/rules` changes must converge to the same graph without duplicates.
- **Bottom-up fact**: Relate's `MERGE (n:A:B {id: $id})` matches only nodes carrying both labels; ADR-0401 recommends merging on the single keyed label first, then setting secondary labels or properties. Also, any error inside an explicit transaction poisons the transaction until `Rollback()`.
- **Decision**: Every node type gets a unique `id` constraint on its primary label (`Package`, `File`, `Symbol`, `Error`, `Precondition`, `Invariant`, `Source`, `WikiPage`, `Term`, `AntiTerm`, `InvariantSection`, `Persona`, `SituationalMaxim`, `Runbook`, `Rule`, `ShapeConstraint`). The loader runs parameterized `UNWIND` + single-label `MERGE` batches inside an explicit transaction with `defer conn.Rollback()` before `Commit()` and calls `db.Checkpoint()` at the end.

### 6. Preserve tension and quirks in `../markov` knowledge sources honestly

- **Top-down need**: Encode the entire `markov` knowledge base and rules accurately.
- **Bottom-up facts**:
  1. `CONTEXT.md` has `MinimalPartition,MergedBlocks` with no space after the comma.
  2. `docs/wiki/` has 3 files without frontmatter (`AGENTS.md`, `index.md`, `log.md`) and mixed YAML tag quoting (`[a, b]` vs `['a', 'b']`).
  3. `AGENTS.md` contains a tension between fallible constructors/solvers returning `error` and "math operations MUST be MATHable / MUST NOT return errors".
  4. `invariants.md` section `4.2` only partially uses `TestProperty_4_2_*` names in `../markov`.
  5. `tools/surface/main.go` validates SHACL via a focused line-scanner over `sh:targetClass` and `sh:property` blocks.
- **Decision**:
  - Parse YAML frontmatter with `gopkg.in/yaml.v3` and treat missing frontmatter on `index.md`/`log.md`/`AGENTS.md` as structural pages rather than errors.
  - Trim whitespace around comma splits when extracting `_Avoid_` anti-terms from `CONTEXT.md`.
  - Tag extracted `AGENTS.md` rules with explicit scopes (`fallible_boundary`, `pure_math_op`, `tests`, `docs`, `examples`, `wiki`, `workflow`) so the agent does not misapply the "MATHable" rule to constructors or singular solvers.
  - Mirror `tools/surface`'s focused SHACL block scanner in `internal/kb/shacl.go` (avoiding a heavy RDF parser dependency per `principle-laziness-protocol`).

### 7. ADK-Go agent configuration guardrails

- **Top-down need**: Reliable multi-step tool calling (`traverse_math_graph` -> `check_invariants` -> `run_markov_go`) and offline unit testing.
- **Bottom-up facts**:
  1. Setting `llmagent.Config.OutputSchema` disables tool calling in `adk-go`.
  2. `gemini.NewModel` does not read environment variables.
  3. `adk-go/internal/testutil` is unexported.
  4. `runner.Run` fails if the session was not created first via `sessionService.Create`.
  5. Returning a Go `error` from a `functiontool` handler does not abort the turn; ADK passes `{"error": err.Error()}` back to the model so it can self-correct.
- **Decision**: Leave `OutputSchema` nil on `llmagent`, read `GOOGLE_API_KEY` or Vertex AI env vars in `cmd/markov-oracle/main.go`, inject `model.LLM` into `internal/adkagent.New`, and test with a local `fakeLLM` + `session.InMemoryService()` + `runner.New`.

### 8. Go version and cgo build discipline

- **Top-down need**: Single `make check` and `make test` workflow on macOS arm64.
- **Bottom-up facts**: `../markov` requires `go 1.27.3`, local toolchain is `go 1.27.3 darwin/arm64`, `../adk-go` requires `go 1.24.4`, and `../relate/target/debug/librelate_ffi.dylib` is already compiled (while `target/release` is not).
- **Decision**: Pin `go 1.27.3` in `markov-oracle/go.mod`, add local `replace` directives for all three sibling repos in `PR-01`, and default `Makefile` to `RELATE_LIB_DIR ?= ../relate/target/debug` with `CGO_LDFLAGS="-L$(RELATE_LIB_DIR)"` and `DYLD_LIBRARY_PATH=$(RELATE_LIB_DIR)`.
