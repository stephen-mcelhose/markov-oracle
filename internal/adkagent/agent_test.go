package adkagent_test

import (
	"context"
	"errors"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/adkagent"
	"github.com/stephen-mcelhose/markov-oracle/internal/dotenv"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/kb"
	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
	"github.com/stephen-mcelhose/markov-oracle/internal/verify"
	"github.com/stretchr/testify/require"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/genai"
)

type fakeLLM struct {
	name      string
	responses []*genai.Content
	requests  []*model.LLMRequest
}

var _ model.LLM = (*fakeLLM)(nil)

func (f *fakeLLM) Name() string {
	if f.name != "" {
		return f.name
	}
	return "fake-llm"
}

func (f *fakeLLM) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	f.requests = append(f.requests, req)
	return func(yield func(*model.LLMResponse, error) bool) {
		if len(f.responses) == 0 {
			yield(nil, errors.New("fakeLLM: no scripted responses remaining"))
			return
		}
		next := f.responses[0]
		f.responses = f.responses[1:]
		yield(&model.LLMResponse{
			Content:      next,
			TurnComplete: true,
		}, nil)
	}
}

func modelFunctionCall(id, name string, args map[string]any) *genai.Content {
	return &genai.Content{
		Role: genai.RoleModel,
		Parts: []*genai.Part{
			{
				FunctionCall: &genai.FunctionCall{
					ID:   id,
					Name: name,
					Args: args,
				},
			},
		},
	}
}

func modelText(text string) *genai.Content {
	return genai.NewContentFromText(text, genai.RoleModel)
}

type stubGraphReader struct {
	findOperatorsFn   func(query string, limit int) ([]graph.OperatorSummary, error)
	operatorContextFn func(symbolIDOrName string) (*graph.OperatorCard, error)
	searchKnowledgeFn func(query string, limit int) ([]graph.KnowledgeHit, error)
	rulesForScopeFn   func(scope string, modality string, limit int) ([]graph.RuleHit, []graph.ShapeHit, error)
	allAntiTermsFn    func() ([]string, error)
	runReadCypherFn   func(cypher string, params map[string]any) (*graph.CypherResult, error)

	operatorContextCalls []string
	rulesCalls           int
	cypherCalls          int
}

func (s *stubGraphReader) FindOperators(query string, limit int) ([]graph.OperatorSummary, error) {
	if s.findOperatorsFn != nil {
		return s.findOperatorsFn(query, limit)
	}
	return nil, nil
}

func (s *stubGraphReader) OperatorContext(symbolIDOrName string) (*graph.OperatorCard, error) {
	s.operatorContextCalls = append(s.operatorContextCalls, symbolIDOrName)
	if s.operatorContextFn != nil {
		return s.operatorContextFn(symbolIDOrName)
	}
	return nil, graph.ErrNotFound
}

func (s *stubGraphReader) SearchKnowledge(query string, limit int) ([]graph.KnowledgeHit, error) {
	if s.searchKnowledgeFn != nil {
		return s.searchKnowledgeFn(query, limit)
	}
	return nil, nil
}

func (s *stubGraphReader) RulesForScope(scope string, modality string, limit int) ([]graph.RuleHit, []graph.ShapeHit, error) {
	s.rulesCalls++
	if s.rulesForScopeFn != nil {
		return s.rulesForScopeFn(scope, modality, limit)
	}
	return nil, nil, nil
}

func (s *stubGraphReader) InvariantsForSymbols(_ []string) ([]graph.SymbolInvariants, error) {
	return nil, nil
}

func (s *stubGraphReader) AllAntiTerms() ([]string, error) {
	if s.allAntiTermsFn != nil {
		return s.allAntiTermsFn()
	}
	return nil, nil
}

func (s *stubGraphReader) RunReadCypher(cypher string, params map[string]any) (*graph.CypherResult, error) {
	s.cypherCalls++
	if s.runReadCypherFn != nil {
		return s.runReadCypherFn(cypher, params)
	}
	return &graph.CypherResult{Columns: []string{}, Rows: [][]any{}}, nil
}

type stubCodeRunner struct {
	runFn   func(ctx context.Context, req sandbox.RunRequest) (*sandbox.RunResult, error)
	calls   int
	lastReq sandbox.RunRequest
}

func (s *stubCodeRunner) Run(ctx context.Context, req sandbox.RunRequest) (*sandbox.RunResult, error) {
	s.calls++
	s.lastReq = req
	if s.runFn != nil {
		return s.runFn(ctx, req)
	}
	return &sandbox.RunResult{ExitCode: 0, Verified: true}, nil
}

func runAgentSession(t *testing.T, a agent.Agent, userPrompt string) []*session.Event {
	t.Helper()
	ctx := context.Background()
	sessionSvc := session.InMemoryService()
	const (
		appName   = "markov_oracle_test"
		userID    = "test_user"
		sessionID = "test_session"
	)

	_, err := sessionSvc.Create(ctx, &session.CreateRequest{
		AppName:   appName,
		UserID:    userID,
		SessionID: sessionID,
	})
	require.NoError(t, err)

	r, err := runner.New(runner.Config{
		AppName:        appName,
		Agent:          a,
		SessionService: sessionSvc,
	})
	require.NoError(t, err)

	userMsg := genai.NewContentFromText(userPrompt, genai.RoleUser)
	var events []*session.Event
	for ev, err := range r.Run(ctx, userID, sessionID, userMsg, agent.RunConfig{}) {
		require.NoError(t, err)
		require.NotNil(t, ev)
		events = append(events, ev)
	}
	return events
}

func collectFunctionResponses(events []*session.Event) []*genai.FunctionResponse {
	var out []*genai.FunctionResponse
	for _, ev := range events {
		if ev == nil || ev.Content == nil {
			continue
		}
		for _, p := range ev.Content.Parts {
			if p.FunctionResponse != nil {
				out = append(out, p.FunctionResponse)
			}
		}
	}
	return out
}

func collectFinalText(events []*session.Event) string {
	var b strings.Builder
	for _, ev := range events {
		if ev == nil || ev.Content == nil {
			continue
		}
		for _, p := range ev.Content.Parts {
			if p.Text != "" {
				b.WriteString(p.Text)
			}
		}
	}
	return b.String()
}

func TestNewTools(t *testing.T) {
	newValidService := func(t *testing.T) *tools.Service {
		t.Helper()
		svc, err := tools.NewService(&stubGraphReader{}, &stubCodeRunner{})
		require.NoError(t, err)
		return svc
	}

	type testCase struct {
		name string

		svc *tools.Service

		wantErr       error
		wantToolNames []string
	}

	testCases := []testCase{
		{
			name:    "MUST reject nil Service with ErrNilDependency",
			svc:     nil,
			wantErr: adkagent.ErrNilDependency,
		},
		{
			name: "MUST register traverse_math_graph, check_invariants, run_markov_go, web_fetch, and inspect_self_and_optimize tools",
			svc:  newValidService(t),
			wantToolNames: []string{
				adkagent.ToolTraverseMathGraph,
				adkagent.ToolCheckInvariants,
				adkagent.ToolRunMarkovGo,
				adkagent.ToolWebFetch,
				adkagent.ToolInspectSelfAndOptimize,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := adkagent.NewTools(tc.svc)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.Len(t, got, len(tc.wantToolNames))
			for i, wantName := range tc.wantToolNames {
				require.Equal(t, wantName, got[i].Name())
				require.NotEmpty(t, got[i].Description())
			}
		})
	}
}

func TestNew(t *testing.T) {
	newValidService := func(t *testing.T) *tools.Service {
		t.Helper()
		svc, err := tools.NewService(&stubGraphReader{}, &stubCodeRunner{})
		require.NoError(t, err)
		return svc
	}

	type testCase struct {
		name string

		buildCfg func(t *testing.T) (adkagent.Config, *fakeLLM)

		wantErr         error
		wantName        string
		wantDescription string
		assertAgent     func(t *testing.T, a agent.Agent, llm *fakeLLM)
	}

	testCases := []testCase{
		{
			name: "MUST reject nil Model with ErrNilDependency",
			buildCfg: func(t *testing.T) (adkagent.Config, *fakeLLM) {
				return adkagent.Config{
					Model:   nil,
					Service: newValidService(t),
				}, nil
			},
			wantErr: adkagent.ErrNilDependency,
		},
		{
			name: "MUST reject nil Service with ErrNilDependency",
			buildCfg: func(t *testing.T) (adkagent.Config, *fakeLLM) {
				llm := &fakeLLM{}
				return adkagent.Config{
					Model:   llm,
					Service: nil,
				}, llm
			},
			wantErr: adkagent.ErrNilDependency,
		},
		{
			name: "MUST reject both nil Model and nil Service with ErrNilDependency",
			buildCfg: func(t *testing.T) (adkagent.Config, *fakeLLM) {
				return adkagent.Config{}, nil
			},
			wantErr: adkagent.ErrNilDependency,
		},
		{
			name: "MUST build valid agent with defaults and 3 tools packed into LLM requests",
			buildCfg: func(t *testing.T) (adkagent.Config, *fakeLLM) {
				llm := &fakeLLM{
					responses: []*genai.Content{modelText("ready")},
				}
				return adkagent.Config{
					Model:   llm,
					Service: newValidService(t),
				}, llm
			},
			wantName:        adkagent.DefaultName,
			wantDescription: adkagent.DefaultDescription,
			assertAgent: func(t *testing.T, a agent.Agent, llm *fakeLLM) {
				events := runAgentSession(t, a, "hello")
				require.Equal(t, "ready", collectFinalText(events))
				require.Len(t, llm.requests, 1)

				req := llm.requests[0]
				require.Len(t, req.Tools, 5)
				require.Contains(t, req.Tools, adkagent.ToolTraverseMathGraph)
				require.Contains(t, req.Tools, adkagent.ToolCheckInvariants)
				require.Contains(t, req.Tools, adkagent.ToolRunMarkovGo)
				require.Contains(t, req.Tools, adkagent.ToolWebFetch)
				require.Contains(t, req.Tools, adkagent.ToolInspectSelfAndOptimize)
				if req.Config != nil {
					require.Nil(t, req.Config.ResponseSchema)
				}
			},
		},
		{
			name: "MUST honor custom Name, Description, and Instruction overrides",
			buildCfg: func(t *testing.T) (adkagent.Config, *fakeLLM) {
				llm := &fakeLLM{
					responses: []*genai.Content{modelText("ok")},
				}
				return adkagent.Config{
					Name:        "custom_oracle",
					Description: "Custom math assistant.",
					Instruction: "Custom literal system prompt.",
					Model:       llm,
					Service:     newValidService(t),
				}, llm
			},
			wantName:        "custom_oracle",
			wantDescription: "Custom math assistant.",
			assertAgent: func(t *testing.T, a agent.Agent, llm *fakeLLM) {
				events := runAgentSession(t, a, "ping")
				require.Equal(t, "ok", collectFinalText(events))
				require.Len(t, llm.requests, 1)
				require.NotNil(t, llm.requests[0].Config)
				require.NotNil(t, llm.requests[0].Config.SystemInstruction)
				var instrText strings.Builder
				for _, p := range llm.requests[0].Config.SystemInstruction.Parts {
					instrText.WriteString(p.Text)
				}
				require.Contains(t, instrText.String(), "Custom literal system prompt.")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, llm := tc.buildCfg(t)
			a, err := adkagent.New(cfg)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, a)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, a)
			require.Equal(t, tc.wantName, a.Name())
			require.Equal(t, tc.wantDescription, a.Description())
			if tc.assertAgent != nil {
				tc.assertAgent(t, a, llm)
			}
		})
	}
}

func TestAgentToolLoop(t *testing.T) {
	lumpCard := &graph.OperatorCard{
		ID:            "urn:markov:sym:reduce.Lump",
		Package:       "reduce",
		Name:          "Lump",
		QualifiedName: "reduce.Lump",
		Signature:     "func Lump(k *markov.Kernel, p markov.Partition, ...) (*markov.Kernel, error)",
		Precondition:  "k MUST be strongly lumpable with respect to p",
		Invariants: []graph.InvariantRef{
			{ID: "urn:markov:inv:reduce.Lump.Multi_Step_Commutation", Name: "Multi Step Commutation"},
		},
	}
	statCard := &graph.OperatorCard{
		ID:            "urn:markov:sym:solve.Stationary",
		Package:       "solve",
		Name:          "Stationary",
		QualifiedName: "solve.Stationary",
		Signature:     "func Stationary(k *markov.Kernel, tol float64) (markov.Distribution, error)",
		Precondition:  "k MUST be unichain",
		Throws: []graph.ErrorRef{
			{ID: "urn:markov:sym:markov.ErrSingularOperator", Name: "ErrSingularOperator"},
		},
		Invariants: []graph.InvariantRef{
			{ID: "urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point", Name: "Left Eigenvector Fixed Point"},
		},
	}
	sampleRule := graph.RuleHit{
		ID:       "urn:markov:rule:agents:1",
		Source:   "AGENTS.md",
		Modality: "MUST",
		Scope:    "fallible_boundary",
		Title:    "Return errors at fallible boundaries",
	}

	reader := &stubGraphReader{
		operatorContextFn: func(sym string) (*graph.OperatorCard, error) {
			switch sym {
			case "reduce.Lump", lumpCard.ID:
				return lumpCard, nil
			case "solve.Stationary", statCard.ID:
				return statCard, nil
			default:
				return nil, graph.ErrNotFound
			}
		},
		rulesForScopeFn: func(scope, modality string, limit int) ([]graph.RuleHit, []graph.ShapeHit, error) {
			return []graph.RuleHit{sampleRule}, nil, nil
		},
		allAntiTermsFn: func() ([]string, error) {
			return []string{"SteadyState"}, nil
		},
	}

	codeRunner := &stubCodeRunner{
		runFn: func(_ context.Context, req sandbox.RunRequest) (*sandbox.RunResult, error) {
			return &sandbox.RunResult{
				ExitCode: 0,
				Stdout:   "verified output\n",
				Duration: 15 * time.Millisecond,
				Verdicts: []verify.InvariantVerdict{
					{
						InvariantID: "urn:markov:inv:reduce.Lump.Multi_Step_Commutation",
						Checker:     "Multi_Step_Commutation",
						Status:      verify.StatusPass,
						MaxResidual: 1e-16,
						Tolerance:   1e-9,
					},
				},
				Verified: true,
			}, nil
		},
	}

	svc, err := tools.NewService(reader, codeRunner)
	require.NoError(t, err)

	llm := &fakeLLM{
		responses: []*genai.Content{
			modelFunctionCall("call-1", adkagent.ToolTraverseMathGraph, map[string]any{
				"intent": tools.IntentSymbolDetail,
				"symbol": "reduce.Lump",
			}),
			modelFunctionCall("call-2", adkagent.ToolCheckInvariants, map[string]any{
				"symbols":  []any{"reduce.Lump", "solve.Stationary"},
				"scope":    "fallible_boundary",
				"modality": "MUST",
			}),
			modelFunctionCall("call-3", adkagent.ToolRunMarkovGo, map[string]any{
				"code":               "package main\nfunc main() {}\n",
				"symbols":            []any{"reduce.Lump", "solve.Stationary"},
				"claimed_invariants": []any{"Stationary_Distribution_Projection"},
			}),
			modelText("All invariants verified for reduce.Lump and solve.Stationary."),
		},
	}

	a, err := adkagent.New(adkagent.Config{
		Model:   llm,
		Service: svc,
	})
	require.NoError(t, err)

	events := runAgentSession(t, a, "Lump the kernel and compute its stationary distribution.")

	require.Len(t, llm.requests, 4)
	require.Equal(t, 1, reader.rulesCalls)
	require.Equal(t, 1, codeRunner.calls)
	require.Equal(t, []string{"SteadyState"}, codeRunner.lastReq.AntiTerms)
	require.Equal(t, []string{
		"Stationary_Distribution_Projection",
		"urn:markov:inv:reduce.Lump.Multi_Step_Commutation",
		"urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point",
	}, codeRunner.lastReq.ClaimedInvariants)

	responses := collectFunctionResponses(events)
	require.Len(t, responses, 3)

	require.Equal(t, "call-1", responses[0].ID)
	require.Equal(t, adkagent.ToolTraverseMathGraph, responses[0].Name)
	require.Equal(t, tools.IntentSymbolDetail, responses[0].Response["intent"])
	opMap, ok := responses[0].Response["operator"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "reduce.Lump", opMap["qualified_name"])

	require.Equal(t, "call-2", responses[1].ID)
	require.Equal(t, adkagent.ToolCheckInvariants, responses[1].Name)
	contracts, ok := responses[1].Response["contracts"].([]any)
	require.True(t, ok)
	require.Len(t, contracts, 2)

	require.Equal(t, "call-3", responses[2].ID)
	require.Equal(t, adkagent.ToolRunMarkovGo, responses[2].Name)
	require.Equal(t, true, responses[2].Response["verified"])
	require.EqualValues(t, 0, responses[2].Response["exit_code"])

	require.Equal(t, "All invariants verified for reduce.Lump and solve.Stationary.", collectFinalText(events))
}

func TestAgentToolErrorPropagation(t *testing.T) {
	type testCase struct {
		name string

		setupReader func(r *stubGraphReader)
		call        *genai.Content

		wantToolName    string
		wantErrContains string
	}

	testCases := []testCase{
		{
			name:            "MUST surface ErrInvalidInput as error field in FunctionResponse for traverse_math_graph",
			call:            modelFunctionCall("err-1", adkagent.ToolTraverseMathGraph, map[string]any{}),
			wantToolName:    adkagent.ToolTraverseMathGraph,
			wantErrContains: tools.ErrInvalidInput.Error(),
		},
		{
			name: "MUST surface ErrReadOnly as error field in FunctionResponse for mutating cypher",
			setupReader: func(r *stubGraphReader) {
				r.runReadCypherFn = func(_ string, _ map[string]any) (*graph.CypherResult, error) {
					return nil, graph.ErrReadOnly
				}
			},
			call: modelFunctionCall("err-2", adkagent.ToolTraverseMathGraph, map[string]any{
				"intent": tools.IntentCypher,
				"cypher": "CREATE (:Rogue {id: 'bad'})",
			}),
			wantToolName:    adkagent.ToolTraverseMathGraph,
			wantErrContains: graph.ErrReadOnly.Error(),
		},
		{
			name:            "MUST surface ErrInvalidInput as error field in FunctionResponse for check_invariants",
			call:            modelFunctionCall("err-3", adkagent.ToolCheckInvariants, map[string]any{}),
			wantToolName:    adkagent.ToolCheckInvariants,
			wantErrContains: tools.ErrInvalidInput.Error(),
		},
		{
			name:            "MUST surface ErrInvalidInput as error field in FunctionResponse for run_markov_go",
			call:            modelFunctionCall("err-4", adkagent.ToolRunMarkovGo, map[string]any{"code": "   "}),
			wantToolName:    adkagent.ToolRunMarkovGo,
			wantErrContains: tools.ErrInvalidInput.Error(),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reader := &stubGraphReader{}
			if tc.setupReader != nil {
				tc.setupReader(reader)
			}
			svc, err := tools.NewService(reader, &stubCodeRunner{})
			require.NoError(t, err)

			llm := &fakeLLM{
				responses: []*genai.Content{
					tc.call,
					modelText("Recovered gracefully after tool error."),
				},
			}

			a, err := adkagent.New(adkagent.Config{
				Model:   llm,
				Service: svc,
			})
			require.NoError(t, err)

			events := runAgentSession(t, a, "trigger tool error")
			require.Len(t, llm.requests, 2)

			responses := collectFunctionResponses(events)
			require.Len(t, responses, 1)
			require.Equal(t, tc.wantToolName, responses[0].Name)

			errVal, ok := responses[0].Response["error"].(string)
			require.True(t, ok, "expected string error field in FunctionResponse, got %#v", responses[0].Response)
			require.Contains(t, errVal, tc.wantErrContains)

			require.Equal(t, "Recovered gracefully after tool error.", collectFinalText(events))
		})
	}
}

func realMarkovDir(tb testing.TB) string {
	tb.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", "markov"))
	require.NoError(tb, err)
	if _, err := os.Stat(filepath.Join(dir, "docs", "surface", "surface.jsonld")); err != nil {
		tb.Skipf("sibling markov repo not present at %s: %v", dir, err)
	}
	return dir
}

func optionalCursorRuleDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	p := filepath.Join(home, ".cursor", "rules")
	if info, err := os.Stat(p); err == nil && info.IsDir() {
		return []string{p}
	}
	return nil
}

func resolveOrBuildRelateDBPath(tb testing.TB, markovDir string) string {
	tb.Helper()
	existingPath, err := filepath.Abs(filepath.Join("..", "..", "data", "markov.rl"))
	require.NoError(tb, err)
	if _, err := os.Stat(existingPath); err == nil {
		return existingPath
	}

	surface, err := schema.ParseSurfaceFile(filepath.Join(markovDir, "docs", "surface", "surface.jsonld"))
	require.NoError(tb, err)

	bundle, err := kb.LoadBundle(markovDir, optionalCursorRuleDirs(), surface)
	require.NoError(tb, err)

	dbPath := filepath.Join(tb.TempDir(), "markov.rl")
	wdb, err := relate.Open(dbPath)
	require.NoError(tb, err)

	_, err = graph.LoadKnowledgeGraph(wdb, surface, bundle)
	wdb.Close()
	require.NoError(tb, err)
	return dbPath
}

func fourStateLumpableStationarySnippet() string {
	return `package main

import (
	"encoding/json"
	"fmt"

	"github.com/stephen-mcelhose/markov"
	"github.com/stephen-mcelhose/markov/reduce"
	"github.com/stephen-mcelhose/markov/solve"
	"gonum.org/v1/gonum/mat"
)

func denseToSlices(d *mat.Dense) [][]float64 {
	r, c := d.Dims()
	out := make([][]float64, r)
	for i := 0; i < r; i++ {
		out[i] = make([]float64, c)
		for j := 0; j < c; j++ {
			out[i][j] = d.At(i, j)
		}
	}
	return out
}

func main() {
	raw := mat.NewDense(4, 4, []float64{
		0.4, 0.3, 0.2, 0.1,
		0.2, 0.5, 0.1, 0.2,
		0.3, 0.1, 0.3, 0.3,
		0.1, 0.3, 0.2, 0.4,
	})
	k, err := markov.NewKernel(raw, []string{"a0", "a1", "b0", "b1"})
	if err != nil {
		panic(err)
	}
	part := markov.Partition{{0, 1}, {2, 3}}
	ok, err := reduce.IsStronglyLumpable(k, part, markov.DefaultTolerance)
	if err != nil || !ok {
		panic(fmt.Sprintf("expected strong lumpability: ok=%v err=%v", ok, err))
	}
	lumped, err := reduce.Lump(k, part, nil, nil, markov.DefaultTolerance)
	if err != nil {
		panic(err)
	}
	pi, err := solve.Stationary(k, markov.DefaultTolerance)
	if err != nil {
		panic(err)
	}
	piHat, err := solve.Stationary(lumped, markov.DefaultTolerance)
	if err != nil {
		panic(err)
	}

	witness := map[string]any{
		"tol":               markov.DefaultTolerance,
		"kernel":            denseToSlices(k.P),
		"lumped_kernel":     denseToSlices(lumped.P),
		"stationary":        []float64(pi),
		"lumped_stationary": []float64(piHat),
		"partition":         [][]int(part),
		"horizon":           4,
	}
	b, err := json.Marshal(witness)
	if err != nil {
		panic(err)
	}
	fmt.Println("MARKOV_WITNESS_BEGIN")
	fmt.Println(string(b))
	fmt.Println("MARKOV_WITNESS_END")
}
`
}

func TestAgent_LiveRealRelateAndSandbox(t *testing.T) {
	markovDir := realMarkovDir(t)
	dbPath := resolveOrBuildRelateDBPath(t, markovDir)

	store, err := graph.OpenReadOnly(dbPath)
	require.NoError(t, err)
	t.Cleanup(store.Close)

	codeRunner, err := sandbox.NewRunner(sandbox.Config{
		MarkovDir: markovDir,
	})
	require.NoError(t, err)

	svc, err := tools.NewService(store, codeRunner)
	require.NoError(t, err)

	llm := &fakeLLM{
		responses: []*genai.Content{
			modelFunctionCall("live-1", adkagent.ToolTraverseMathGraph, map[string]any{
				"query": "SteadyState",
				"limit": 10,
			}),
			modelFunctionCall("live-2", adkagent.ToolCheckInvariants, map[string]any{
				"symbols":  []any{"markov.NewKernel", "reduce.IsStronglyLumpable", "reduce.Lump", "solve.Stationary"},
				"scope":    "fallible_boundary",
				"modality": "MUST",
			}),
			modelFunctionCall("live-3", adkagent.ToolRunMarkovGo, map[string]any{
				"code":               fourStateLumpableStationarySnippet(),
				"symbols":            []any{"markov.NewKernel", "reduce.IsStronglyLumpable", "reduce.Lump", "solve.Stationary"},
				"claimed_invariants": []any{"Stationary_Distribution_Projection"},
			}),
			modelText("Lumped kernel and GTH stationary distribution verified."),
		},
	}

	a, err := adkagent.New(adkagent.Config{
		Model:   llm,
		Service: svc,
	})
	require.NoError(t, err)

	events := runAgentSession(t, a, "Compress the 4-state kernel via strong lumpability and compute its GTH stationary distribution.")

	responses := collectFunctionResponses(events)
	require.Len(t, responses, 3)

	require.Equal(t, adkagent.ToolTraverseMathGraph, responses[0].Name)
	ops, ok := responses[0].Response["operators"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, ops)
	knowledge, ok := responses[0].Response["knowledge"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, knowledge)

	require.Equal(t, adkagent.ToolCheckInvariants, responses[1].Name)
	contracts, ok := responses[1].Response["contracts"].([]any)
	require.True(t, ok)
	require.Len(t, contracts, 4)
	rules, ok := responses[1].Response["rules"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, rules)

	require.Equal(t, adkagent.ToolRunMarkovGo, responses[2].Name)
	require.EqualValues(t, 0, responses[2].Response["exit_code"], "stderr: %v", responses[2].Response["stderr"])
	require.Equal(t, true, responses[2].Response["verified"], "run_markov_go response: %#v", responses[2].Response)

	verdicts, ok := responses[2].Response["verdicts"].([]any)
	require.True(t, ok)
	passCount := 0
	for _, raw := range verdicts {
		v, ok := raw.(map[string]any)
		require.True(t, ok)
		status, _ := v["status"].(string)
		require.NotEqual(t, string(verify.StatusFail), status, "verdict failed: %#v", v)
		require.NotEqual(t, string(verify.StatusMissingWitness), status, "verdict missing witness: %#v", v)
		if status == string(verify.StatusPass) {
			passCount++
		}
	}
	require.GreaterOrEqual(t, passCount, 6)
	require.Equal(t, "Lumped kernel and GTH stationary distribution verified.", collectFinalText(events))
}

func TestAgent_LiveGemini(t *testing.T) {
	_ = dotenv.Load()
	apiKey := strings.TrimSpace(os.Getenv("GOOGLE_API_KEY"))
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	}
	project := strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT"))
	if apiKey == "" && project == "" {
		t.Skip("set GOOGLE_API_KEY, GEMINI_API_KEY, or GOOGLE_CLOUD_PROJECT to run live Gemini test")
	}

	markovDir := realMarkovDir(t)
	dbPath := resolveOrBuildRelateDBPath(t, markovDir)

	store, err := graph.OpenReadOnly(dbPath)
	require.NoError(t, err)
	t.Cleanup(store.Close)

	codeRunner, err := sandbox.NewRunner(sandbox.Config{
		MarkovDir: markovDir,
	})
	require.NoError(t, err)

	svc, err := tools.NewService(store, codeRunner)
	require.NoError(t, err)

	var clientCfg *genai.ClientConfig
	if apiKey != "" {
		clientCfg = &genai.ClientConfig{APIKey: apiKey}
	} else {
		location := strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_LOCATION"))
		if location == "" {
			location = "us-central1"
		}
		clientCfg = &genai.ClientConfig{
			Backend:  genai.BackendVertexAI,
			Project:  project,
			Location: location,
		}
	}

	modelName := strings.TrimSpace(os.Getenv("GEMINI_MODEL_NAME"))
	if modelName == "" {
		modelName = "gemini-2.5-flash"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	llm, err := gemini.NewModel(ctx, modelName, clientCfg)
	require.NoError(t, err)

	a, err := adkagent.New(adkagent.Config{
		Model:   llm,
		Service: svc,
	})
	require.NoError(t, err)

	sessionSvc := session.InMemoryService()
	_, err = sessionSvc.Create(ctx, &session.CreateRequest{
		AppName:   "markov_oracle_live",
		UserID:    "live_user",
		SessionID: "live_session",
	})
	require.NoError(t, err)

	r, err := runner.New(runner.Config{
		AppName:        "markov_oracle_live",
		Agent:          a,
		SessionService: sessionSvc,
	})
	require.NoError(t, err)

	userMsg := genai.NewContentFromText("Use traverse_math_graph to find the operator for strong lumpability and summarize its Go signature.", genai.RoleUser)
	var events []*session.Event
	for ev, err := range r.Run(ctx, "live_user", "live_session", userMsg, agent.RunConfig{}) {
		require.NoError(t, err)
		require.NotNil(t, ev)
		events = append(events, ev)
	}
	require.NotEmpty(t, collectFunctionResponses(events))
	require.NotEmpty(t, strings.TrimSpace(collectFinalText(events)))
}

func BenchmarkAgentInit(b *testing.B) {
	markovDir := realMarkovDir(b)
	dbPath := resolveOrBuildRelateDBPath(b, markovDir)
	llm := &fakeLLM{}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store, err := graph.OpenReadOnly(dbPath)
		require.NoError(b, err)

		codeRunner, err := sandbox.NewRunner(sandbox.Config{
			MarkovDir: markovDir,
		})
		require.NoError(b, err)

		svc, err := tools.NewService(store, codeRunner)
		require.NoError(b, err)

		a, err := adkagent.New(adkagent.Config{
			Model:   llm,
			Service: svc,
		})
		require.NoError(b, err)
		require.NotNil(b, a)

		store.Close()
	}
}
