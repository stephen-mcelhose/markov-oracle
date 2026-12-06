
# Inspiration

Large Language Models are surprisingly fragile when writing scientific and mathematical software. If you ask an AI coding assistant to find the steady-state distribution of a nearly-disconnected Markov chain, it will almost always generate standard LU decomposition code—leading to catastrophic numerical cancellation and silently wrong answers. Vector RAG doesn't fix this because mathematical correctness isn't about keyword similarity; it's about strict preconditions, domain constraints, and algebraic invariants.
While building markov—a finite-state Markov chain solver and model-reduction library in Go—we designed an executable, W3C SHACL-validated JSON-LD knowledge graph (surface.jsonld) that maps every Go operator to its formal LaTeX definitions, domain preconditions (req), sentinel error contracts (err), literature citations (src), and algebraic theorems (⊢). We realized that loading this formal specification into Relate (Neo4j’s embedded graph database) would give an AI agent a local, sub-millisecond mathematical brain.

see: https://github.com/stephen-mcelhose/markov

# What It Does

Markov-Oracle is a neuro-symbolic math and coding assistant powered by an embedded Relate graph database and a "Bring Your Own Agent" workflow (built with Google ADK / LangChain).
When a user asks a novel question about stochastic processes—such as "How can I compress this 1,000-state transition matrix without losing steady-state accuracy?"—the agent doesn't guess:
1. Graph Traversal: It queries Relate to discover the exact mathematical operators (reduce.IsStronglyLumpable, reduce.Lump, solve.Stationary), walking the edges between operators, preconditions, and cited literature.
2. Constraint Verification: It traverses [:REQUIRES] and [:THROWS] relationships to ensure domain rules (like spectral radius bounds or unichain requirements) are respected before writing a single line of code.
3. Proof-Carrying Execution: It generates idiomatic Go code backed by the markov library, runs it in a local sandbox, and validates the numerical output against the graph’s [:PROVES] invariants.

# How We Built It

• Embedded Graph Layer (Relate): We parsed our Go AST-checked surface.jsonld schema and mathematical invariants into Relate, modeling Packages, Symbols, Preconditions, Invariants, Errors, and Citations as connected nodes.
• Agentic Workflow (Google ADK / LangChain): We built a modular, bring-your-own-agent toolset giving the LLM structured Cypher traversal tools (traverse_math_graph, check_invariants) alongside a Go code execution tool.
• Core Math Engine (markov): Built in Go on top of Gonum, implementing Grassmann–Taksar–Heyman (GTH) subtraction-free solvers, Schur complement censoring, and Kemeny–Snell spatial quotienting.

# Why Relate Makes This Possible

Mathematical reasoning requires multi-hop traversal across tightly coupled constraints—something flat text chunks cannot represent. Because Relate runs as an embedded graph database right alongside our Go runtime, the agent can traverse formal theorems, error contracts, and API signatures locally with zero network overhead, turning an LLM from a probabilistic text generator into a verifiable mathematical engine.

# Dependencies

- Relate
- Google ADK
- stephen-mcelhose/markov

# Quickstart

## Prerequisites

Install these dependencies before you run the commands below:

- Go 1.27.3 or newer.
- A local checkout of `markov` at `../markov`. Override this path with `MARKOV_DIR`.
- A built `relate` FFI library at `../relate/target/debug`. Override this path with `RELATE_LIB_DIR`.
- Either `GOOGLE_API_KEY` or `GEMINI_API_KEY` for Gemini API access, or `GOOGLE_CLOUD_PROJECT` and optional `GOOGLE_CLOUD_LOCATION` for Vertex AI, when you run the ADK-Go agent.

## Ingest, verify, and run

1. Ingest the `markov` surface specification, wiki, glossary, runbooks, SHACL shapes, and workspace rules into `data/markov.rl`:

   ```sh
   make ingest
   ```

2. Run formatting, `go vet`, and the test suite:

   ```sh
   make check
   ```

3. Start the interactive ADK-Go console agent:

   ```sh
   make run
   ```

4. Start the stdio MCP server for an external agent client:

   ```sh
   make mcp
   ```

# Architecture

One read-only `internal/tools.Service` backs both the ADK-Go agent and the stdio MCP server. Both transports infer JSON schemas from the same `internal/tools` DTO structs.

```mermaid
flowchart LR
	Sources["../markov + ~/.cursor/rules"] --> Ingest["cmd/oracle-ingest"]
	Ingest --> Store[("data/markov.rl (Relate)")]
	Store --> Service["internal/tools.Service"]
	Service --> Sandbox["internal/sandbox + internal/verify"]
	Service --> ADK["cmd/markov-oracle (ADK-Go)"]
	Service --> MCP["cmd/markov-oracle-mcp (MCP stdio)"]
```

Each runtime exposes five tools:

- `traverse_math_graph` queries Relate in read-only mode using `discover`, `symbol_detail`, `wiki`, `rules`, or `cypher` intents.
- `check_invariants` resolves operator preconditions, sentinel errors, `PROVES` invariants, and governing rules, and evaluates numerical witness payloads.
- `run_markov_go` validates imports, lints Go source against repository rules, runs the snippet against `../markov` in a temporary module, and verifies `MARKOV_WITNESS_BEGIN` and `MARKOV_WITNESS_END` JSON output against `PROVES` invariants.
- `web_fetch` fetches and cleans external web pages and documentation URLs into readable markdown/text.
- `inspect_self_and_optimize` audits execution provenance logs, models problem-solving steps as a Markov transition kernel, computes Mean First-Pass Time (MFPT) to verified answers, and suggests structural graph reorganizations (shortcuts / `[:SEE_ALSO]` edges).

# CLI usage

## Build

Build all three binaries with Relate linked via `CGO_LDFLAGS`:

```sh
RELATE_LIB="$(pwd)/../relate/target/debug"
CGO_LDFLAGS="-L${RELATE_LIB}" go build -o bin/oracle-ingest ./cmd/oracle-ingest
CGO_LDFLAGS="-L${RELATE_LIB}" go build -o bin/markov-oracle ./cmd/markov-oracle
CGO_LDFLAGS="-L${RELATE_LIB}" go build -o bin/markov-oracle-mcp ./cmd/markov-oracle-mcp
```

Set `DYLD_LIBRARY_PATH="${RELATE_LIB}"` on macOS, or `LD_LIBRARY_PATH` on Linux, when you run compiled binaries.

## Commands and flags

Three binaries ship in `cmd`:

- `cmd/oracle-ingest` builds or updates the Relate knowledge graph.
  - `-markov` sets the path to the `markov` repository root. Default is `../markov`.
  - `-rules` sets comma-separated directories of optional workspace rules.
  - `-out` sets the output Relate URI, either a `.rl` bundle or a Parquet directory. Default is `data/markov.rl`.
- `cmd/markov-oracle` runs the ADK-Go agent in console mode by default, or in web UI mode with `web api webui`.
  - `-db` sets the path to the read-only Relate database. Default is `ORACLE_DB_PATH` or `data/markov.rl`.
  - `-markov` sets the path to the local `markov` checkout. Default is `ORACLE_MARKOV_DIR` or `../markov`.
  - `-model` sets the Gemini model name. Default is `GEMINI_MODEL_NAME` or `gemini-2.5-flash`.
- `cmd/markov-oracle-mcp` serves `traverse_math_graph`, `check_invariants`, `run_markov_go`, `web_fetch`, and `inspect_self_and_optimize` as MCP JSON-RPC over stdio. All diagnostics write to stderr.
  - `-db` sets the path to the read-only Relate database. Default is `ORACLE_DB_PATH` or `data/markov.rl`.
  - `-markov` sets the path to the local `markov` checkout. Default is `ORACLE_MARKOV_DIR` or `../markov`.

## Make targets

Use these `Makefile` targets for common workflows:

- `make ingest` runs `cmd/oracle-ingest` into `$(DB_PATH)`.
- `make build` compiles `bin/oracle-ingest`, `bin/markov-oracle`, and `bin/markov-oracle-mcp`.
- `make run` starts `cmd/markov-oracle` in console mode against `$(DB_PATH)` and `$(MARKOV_DIR)`.
- `make web` starts `cmd/markov-oracle` with the ADK-Go web API and Web UI on `$(PORT)` (default `8080`).
- `make mcp` starts `cmd/markov-oracle-mcp` against `$(DB_PATH)` and `$(MARKOV_DIR)`.
- `make eval` runs the deterministic neuro-symbolic eval suite in `internal/eval`.
- `make eval-live` runs the live Gemini agent eval suite in `evals/live_cases.json` (requires `GOOGLE_API_KEY`, `GEMINI_API_KEY`, or `GOOGLE_CLOUD_PROJECT`).
- `make check` runs the `gofmt` check, `go vet ./...`, and `go test -count=1 ./...`.
- `make bench` runs Go benchmarks with `-benchmem`.

# MCP client setup

Build `bin/markov-oracle-mcp` and run `make ingest` first. Use absolute paths in your client configuration so the server locates the Relate library, the `.rl` database, and the `markov` checkout from any working directory.

## Cursor

Add `markov-oracle` to `.cursor/mcp.json` for one project, or to `~/.cursor/mcp.json` for all projects:

```json
{
	"mcpServers": {
		"markov-oracle": {
			"command": "/abs/path/to/markov-oracle/bin/markov-oracle-mcp",
			"args": [
				"-db",
				"/abs/path/to/markov-oracle/data/markov.rl",
				"-markov",
				"/abs/path/to/markov"
			],
			"env": {
				"DYLD_LIBRARY_PATH": "/abs/path/to/relate/target/debug"
			}
		}
	}
}
```

## Claude Code

Add the same server definition to `.mcp.json` at your repository root, or register it with the CLI:

```sh
claude mcp add markov-oracle \
	-e DYLD_LIBRARY_PATH=/abs/path/to/relate/target/debug \
	-- /abs/path/to/markov-oracle/bin/markov-oracle-mcp \
	-db /abs/path/to/markov-oracle/data/markov.rl \
	-markov /abs/path/to/markov
```

