# Research reference for Google ADK-Go and MCP Go SDK

Source repository: `/Users/stephen.mcelhose.ext/repos/adk-go`.
Module path: `google.golang.org/adk` (`go 1.24.4`, zero cgo required).
MCP SDK pinned in `adk-go/go.mod`: `github.com/modelcontextprotocol/go-sdk v1.4.0`.

## Agent and tool APIs

### `agent/llmagent` (`agent/llmagent/llmagent.go`)

```go
func New(cfg Config) (agent.Agent, error)
```

Key `llmagent.Config` fields and hard rules from the source:

- `Name`, `Description`, `Model` (`model.LLM`).
- `Instruction` (`string`) or `InstructionProvider` (`func(agent.ReadonlyContext) (string, error)`). If `InstructionProvider` is set, it overrides `Instruction` and disables `{var}` state-template substitution.
- `GlobalInstruction` applies only on the root agent.
- `Tools` (`[]tool.Tool`) and `Toolsets` (`[]tool.Toolset`).
- `GenerateContentConfig` (`*genai.GenerateContentConfig`) MUST NOT set tools; tools belong exclusively in `Tools` or `Toolsets`.
- `OutputSchema` (`*genai.Schema`) MUST remain `nil` on tool-calling agents. Setting `OutputSchema` disables tool use in `llmagent`.
- Callbacks: `BeforeAgentCallbacks`, `AfterAgentCallbacks`, `BeforeModelCallbacks`, `AfterModelCallbacks`, `OnModelErrorCallbacks`, `BeforeToolCallbacks`, `AfterToolCallbacks`, `OnToolErrorCallbacks`.

### `tool/functiontool` (`tool/functiontool/function.go`)

```go
type Config struct {
    Name, Description           string
    InputSchema, OutputSchema   *jsonschema.Schema
    IsLongRunning               bool
    RequireConfirmation         bool
    RequireConfirmationProvider any // func(TArgs) bool
}

type Func[TArgs, TResults any] func(tool.Context, TArgs) (TResults, error)

func New[TArgs, TResults any](cfg Config, handler Func[TArgs, TResults]) (tool.Tool, error)
```

Behavioral contracts verified in `function.go`, `function_test.go`, and `internal/llminternal/base_flow.go`:

- `TArgs` (after dereferencing pointers) MUST be a Go struct or map; primitives return `ErrInvalidArgument`.
- JSON schemas are inferred via `github.com/google/jsonschema-go` (`jsonschema.For[T](nil)`) using `json:"..."` and `jsonschema:"..."` struct tags unless overridden in `Config`.
- Panics inside handlers are recovered and converted into errors with stack traces.
- When a handler returns a non-nil `error`, `llminternal.base_flow` catches it after tool callbacks and feeds `map[string]any{"error": err.Error()}` back to the model as a `genai.FunctionResponse`. The turn continues so the LLM can correct its query or code instead of crashing the session.

### `tool/mcptoolset` (`tool/mcptoolset/`)

ADK-Go also includes a client-side `mcptoolset.New(mcptoolset.Config{Transport: ...})` that wraps any MCP server into a `tool.Toolset` with lazy connect and automatic reconnect on closed pipes. This lets an ADK-Go client consume our `cmd/markov-oracle-mcp` server if desired, alongside direct in-process `functiontool` registration in `cmd/markov-oracle`.

## Model abstraction and testing

### `model.LLM` (`model/llm.go`)

```go
type LLM interface {
    Name() string
    GenerateContent(ctx context.Context, req *LLMRequest, stream bool) iter.Seq2[*LLMResponse, error]
}
```

### `model/gemini` (`model/gemini/gemini.go`)

```go
func NewModel(ctx context.Context, modelName string, cfg *genai.ClientConfig) (model.LLM, error)
```

- `gemini.NewModel` does **not** read environment variables itself. The caller constructs `&genai.ClientConfig`:
  - Gemini API key mode: `APIKey: os.Getenv("GOOGLE_API_KEY")`.
  - Vertex AI mode: `Backend: genai.BackendVertexAI`, `Project: os.Getenv("GOOGLE_CLOUD_PROJECT")`, `Location: os.Getenv("GOOGLE_CLOUD_LOCATION")`.
- Because `llmagent.Config.Model` accepts any `model.LLM`, exposing a `NewAgent(cfg Config)` constructor that takes `model.LLM` directly gives Bring Your Own Model support with zero Gemini coupling inside `internal/adkagent`.

### Deterministic unit-test pattern

`adk-go/internal/testutil` defines `MockModel`, but it lives under `internal/` and cannot be imported by external modules. Mirror the same 20-line `fakeLLM` pattern in `internal/adkagent/agent_test.go`:

1. Implement `model.LLM` with a slice of scripted `*genai.Content` responses (turn 1 emits `FunctionCall` parts, turn 2 emits final text) and capture incoming `*model.LLMRequest` values.
2. Create an in-memory session via `session.InMemoryService()` and call `sessionService.Create(...)` **before** calling `r.Run(...)` (because `runner.Run` starts with `sessionService.Get` and fails if the session does not exist).
3. Drive the agent via `runner.New(runner.Config{AppName, Agent, SessionService})` and iterate `for ev, err := range r.Run(ctx, userID, sessionID, userMsg, agent.RunConfig{})`.

## Launcher and CLI modes (`cmd/launcher/full`)

```mermaid
flowchart TD
    Full["full.NewLauncher()"] --> Console["console (default)"]
    Full --> Web["web (-port 8080)"]
    Web --> API["api (/api/)"]
    Web --> A2A["a2a"]
    Web --> WebUI["webui (/ui/)"]
```

- `full.NewLauncher()` wraps `console` (default when `os.Args[1:]` is empty) and `web` (sublaunchers `api`, `a2a`, `webui`).
- Both `console` and `web` default `config.SessionService` to `session.InMemoryService()` when left `nil`.
- `web` requires at least one web sublauncher keyword on the command line (for example, `markov-oracle web api webui`).
- Single-agent wiring uses `agent.NewSingleLoader(a)` in `launcher.Config`.

## MCP Go SDK v1.4.0 (`github.com/modelcontextprotocol/go-sdk/mcp`)

Already pulled transitively by `google.golang.org/adk`, so zero new third-party ecosystems are introduced for `PR-07`.

### Verified server signatures

```go
// Server creation
server := mcp.NewServer(&mcp.Implementation{
    Name:    "markov-oracle",
    Version: "v0.1.0",
}, nil)

// Typed tool registration (infers JSON schema via jsonschema.For using json + jsonschema tags)
type ToolHandlerFor[In, Out any] func(
    ctx context.Context,
    req *mcp.CallToolRequest,
    input In,
) (*mcp.CallToolResult, Out, error)

mcp.AddTool(server, &mcp.Tool{
    Name:        "traverse_math_graph",
    Description: "...",
}, handler)

// Production stdio transport (cmd/markov-oracle-mcp)
err := server.Run(ctx, &mcp.StdioTransport{}) // or server.Connect(ctx, &mcp.StdioTransport{}, nil)

// In-memory transport for deterministic unit tests (internal/mcpserver/server_test.go)
clientTransport, serverTransport := mcp.NewInMemoryTransports()
```

### Shared schema advantage

Both `adk-go`'s `functiontool.New` and `modelcontextprotocol/go-sdk`'s `mcp.AddTool` infer JSON schemas from `json:"..."` and `jsonschema:"..."` tags via `github.com/google/jsonschema-go`. Defining the request and response DTOs once in `internal/tools` gives identical JSON schemas across the ADK-Go agent and the MCP server without duplication.

## Module compatibility notes

- `adk-go` declares `go 1.24.4`, which compiles cleanly under our local `go 1.27.3` toolchain (`markov` requires `go 1.27.3`).
- `adk-go` requires no cgo (`glebarez/sqlite` uses pure-Go `modernc.org/sqlite`). All cgo linking in `markov-oracle` comes solely from `relate/clients/go`.
