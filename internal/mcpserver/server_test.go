package mcpserver_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/kb"
	"github.com/stephen-mcelhose/markov-oracle/internal/mcpserver"
	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
	"github.com/stephen-mcelhose/markov-oracle/internal/verify"
	"github.com/stretchr/testify/require"
)

type fakeGraphReader struct {
	findOperatorsFn     func(query string, limit int) ([]graph.OperatorSummary, error)
	operatorContextFn   func(symbolIDOrName string) (*graph.OperatorCard, error)
	searchKnowledgeFn   func(query string, limit int) ([]graph.KnowledgeHit, error)
	rulesForScopeFn     func(scope string, modality string, limit int) ([]graph.RuleHit, []graph.ShapeHit, error)
	invariantsForSymsFn func(symbolIDs []string) ([]graph.SymbolInvariants, error)
	allAntiTermsFn      func() ([]string, error)
	runReadCypherFn     func(cypher string, params map[string]any) (*graph.CypherResult, error)
}

func (f *fakeGraphReader) FindOperators(query string, limit int) ([]graph.OperatorSummary, error) {
	if f.findOperatorsFn != nil {
		return f.findOperatorsFn(query, limit)
	}
	return nil, nil
}

func (f *fakeGraphReader) OperatorContext(symbolIDOrName string) (*graph.OperatorCard, error) {
	if f.operatorContextFn != nil {
		return f.operatorContextFn(symbolIDOrName)
	}
	return nil, graph.ErrNotFound
}

func (f *fakeGraphReader) SearchKnowledge(query string, limit int) ([]graph.KnowledgeHit, error) {
	if f.searchKnowledgeFn != nil {
		return f.searchKnowledgeFn(query, limit)
	}
	return nil, nil
}

func (f *fakeGraphReader) RulesForScope(scope string, modality string, limit int) ([]graph.RuleHit, []graph.ShapeHit, error) {
	if f.rulesForScopeFn != nil {
		return f.rulesForScopeFn(scope, modality, limit)
	}
	return nil, nil, nil
}

func (f *fakeGraphReader) InvariantsForSymbols(symbolIDs []string) ([]graph.SymbolInvariants, error) {
	if f.invariantsForSymsFn != nil {
		return f.invariantsForSymsFn(symbolIDs)
	}
	return nil, nil
}

func (f *fakeGraphReader) AllAntiTerms() ([]string, error) {
	if f.allAntiTermsFn != nil {
		return f.allAntiTermsFn()
	}
	return nil, nil
}

func (f *fakeGraphReader) RunReadCypher(cypher string, params map[string]any) (*graph.CypherResult, error) {
	if f.runReadCypherFn != nil {
		return f.runReadCypherFn(cypher, params)
	}
	return &graph.CypherResult{Columns: []string{}, Rows: [][]any{}}, nil
}

type fakeCodeRunner struct {
	runFn   func(ctx context.Context, req sandbox.RunRequest) (*sandbox.RunResult, error)
	calls   int
	lastReq sandbox.RunRequest
}

func (f *fakeCodeRunner) Run(ctx context.Context, req sandbox.RunRequest) (*sandbox.RunResult, error) {
	f.calls++
	f.lastReq = req
	if f.runFn != nil {
		return f.runFn(ctx, req)
	}
	return &sandbox.RunResult{ExitCode: 0, Verified: true}, nil
}

func connectInMemoryClient(tb testing.TB, svc *tools.Service) *mcp.ClientSession {
	tb.Helper()
	ctx := tb.Context()

	server, err := mcpserver.New(svc)
	require.NoError(tb, err)

	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, serverTransport, nil)
	require.NoError(tb, err)

	client := mcp.NewClient(&mcp.Implementation{
		Name:    "markov-oracle-test-client",
		Version: "v0.1.0",
	}, nil)
	cs, err := client.Connect(ctx, clientTransport, nil)
	require.NoError(tb, err)

	tb.Cleanup(func() {
		_ = cs.Close()
		_ = ss.Close()
	})
	return cs
}

func decodeStructuredResult[T any](tb testing.TB, res *mcp.CallToolResult) T {
	tb.Helper()
	require.NotNil(tb, res)
	require.NotNil(tb, res.StructuredContent)
	raw, err := json.Marshal(res.StructuredContent)
	require.NoError(tb, err)

	var out T
	require.NoError(tb, json.Unmarshal(raw, &out))
	return out
}

func resultText(res *mcp.CallToolResult) string {
	if res == nil {
		return ""
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestNew(t *testing.T) {
	validSvc, err := tools.NewService(&fakeGraphReader{}, &fakeCodeRunner{})
	require.NoError(t, err)

	type testCase struct {
		name string

		svc *tools.Service

		wantErr error
	}

	testCases := []testCase{
		{
			name:    "MUST reject nil service with ErrNilService",
			svc:     nil,
			wantErr: mcpserver.ErrNilService,
		},
		{
			name: "MUST construct MCP server when service is non-nil",
			svc:  validSvc,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server, err := mcpserver.New(tc.svc)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, server)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, server)
		})
	}
}

func TestMCPServer_ListTools(t *testing.T) {
	svc, err := tools.NewService(&fakeGraphReader{}, &fakeCodeRunner{})
	require.NoError(t, err)

	cs := connectInMemoryClient(t, svc)

	listRes, err := cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, listRes.Tools, 5)

	byName := make(map[string]*mcp.Tool, len(listRes.Tools))
	for _, toolDef := range listRes.Tools {
		byName[toolDef.Name] = toolDef
	}

	wantTools := []string{
		mcpserver.ToolTraverseMathGraph,
		mcpserver.ToolCheckInvariants,
		mcpserver.ToolRunMarkovGo,
		mcpserver.ToolWebFetch,
		mcpserver.ToolInspectSelfAndOptimize,
	}
	for _, name := range wantTools {
		toolDef, ok := byName[name]
		require.True(t, ok, "missing expected MCP tool %q", name)
		require.NotEmpty(t, toolDef.Description)
		require.NotNil(t, toolDef.InputSchema)
		require.NotNil(t, toolDef.OutputSchema)
	}
}

func TestMCPServer_CallTools(t *testing.T) {
	lumpCard := &graph.OperatorCard{
		ID:            "urn:markov:sym:reduce.Lump",
		Package:       "reduce",
		Name:          "Lump",
		QualifiedName: "reduce.Lump",
		Kind:          "Function",
		Signature:     "func Lump(k *markov.Kernel, p markov.Partition, ...) (*markov.Kernel, error)",
		Invariants: []graph.InvariantRef{
			{ID: "urn:markov:inv:reduce.Lump.Multi_Step_Commutation", Name: "Multi Step Commutation"},
		},
	}
	stationaryCard := &graph.OperatorCard{
		ID:            "urn:markov:sym:solve.Stationary",
		Package:       "solve",
		Name:          "Stationary",
		QualifiedName: "solve.Stationary",
		Kind:          "Function",
		Precondition:  "P is a stochastic kernel with unique recurrent class",
		Invariants: []graph.InvariantRef{
			{ID: "urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point", Name: "Left Eigenvector Fixed Point"},
		},
	}

	newFixtures := func() (*fakeGraphReader, *fakeCodeRunner) {
		reader := &fakeGraphReader{
			operatorContextFn: func(sym string) (*graph.OperatorCard, error) {
				switch sym {
				case "reduce.Lump", lumpCard.ID:
					return lumpCard, nil
				case "solve.Stationary", stationaryCard.ID:
					return stationaryCard, nil
				default:
					return nil, graph.ErrNotFound
				}
			},
			allAntiTermsFn: func() ([]string, error) {
				return []string{"SteadyState"}, nil
			},
			runReadCypherFn: func(cypher string, params map[string]any) (*graph.CypherResult, error) {
				return nil, graph.ErrReadOnly
			},
		}
		runner := &fakeCodeRunner{
			runFn: func(ctx context.Context, req sandbox.RunRequest) (*sandbox.RunResult, error) {
				return &sandbox.RunResult{
					ExitCode: 0,
					Stdout:   "verified\n",
					Duration: 15 * time.Millisecond,
					Verdicts: []verify.InvariantVerdict{
						{
							InvariantID: "urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point",
							Checker:     "Left_Eigenvector_Fixed_Point",
							Status:      verify.StatusPass,
							MaxResidual: 0,
							Tolerance:   1e-9,
						},
					},
					Verified: true,
				}, nil
			},
		}
		return reader, runner
	}

	type testCase struct {
		name string

		toolName string
		args     map[string]any

		wantIsError       bool
		wantErrSubstr     string
		assertSideEffects func(t *testing.T, run *fakeCodeRunner, res *mcp.CallToolResult)
	}

	testCases := []testCase{
		{
			name:     "MUST set IsError true when traverse_math_graph receives an invalid intent",
			toolName: mcpserver.ToolTraverseMathGraph,
			args: map[string]any{
				"intent": "mutate",
				"query":  "lump",
			},
			wantIsError:   true,
			wantErrSubstr: "unknown traverse intent",
		},
		{
			name:     "MUST set IsError true when traverse_math_graph rejects read-only write Cypher",
			toolName: mcpserver.ToolTraverseMathGraph,
			args: map[string]any{
				"intent": "cypher",
				"cypher": "CREATE (:Rogue {id: 'bad'})",
			},
			wantIsError:   true,
			wantErrSubstr: "read-only",
		},
		{
			name:     "MUST set IsError true when run_markov_go receives empty code",
			toolName: mcpserver.ToolRunMarkovGo,
			args: map[string]any{
				"code": "   ",
			},
			wantIsError:   true,
			wantErrSubstr: "code MUST be non-empty",
		},
		{
			name:     "MUST execute traverse_math_graph symbol_detail over in-memory transport",
			toolName: mcpserver.ToolTraverseMathGraph,
			args: map[string]any{
				"intent": "symbol_detail",
				"symbol": "reduce.Lump",
			},
			assertSideEffects: func(t *testing.T, _ *fakeCodeRunner, res *mcp.CallToolResult) {
				got := decodeStructuredResult[tools.TraverseOutput](t, res)
				require.Equal(t, tools.IntentSymbolDetail, got.Intent)
				require.NotNil(t, got.Operator)
				require.Equal(t, "reduce.Lump", got.Operator.QualifiedName)
				require.NotEmpty(t, resultText(res))
			},
		},
		{
			name:     "MUST execute check_invariants with witness verification over in-memory transport",
			toolName: mcpserver.ToolCheckInvariants,
			args: map[string]any{
				"symbols": []string{"solve.Stationary"},
				"witness": map[string]any{
					"tol":        1e-9,
					"kernel":     [][]float64{{0.5, 0.5}, {0.5, 0.5}},
					"stationary": []float64{0.5, 0.5},
				},
			},
			assertSideEffects: func(t *testing.T, _ *fakeCodeRunner, res *mcp.CallToolResult) {
				got := decodeStructuredResult[tools.CheckInvariantsOutput](t, res)
				require.True(t, got.AllPassed)
				require.Len(t, got.Contracts, 1)
				require.Equal(t, "solve.Stationary", got.Contracts[0].QualifiedName)
				require.Len(t, got.Verdicts, 1)
				require.Equal(t, verify.StatusPass, got.Verdicts[0].Status)
			},
		},
		{
			name:     "MUST execute run_markov_go and forward graph anti-terms and symbol invariants",
			toolName: mcpserver.ToolRunMarkovGo,
			args: map[string]any{
				"code":    "package main\nfunc main() {}\n",
				"symbols": []string{"solve.Stationary"},
			},
			assertSideEffects: func(t *testing.T, run *fakeCodeRunner, res *mcp.CallToolResult) {
				got := decodeStructuredResult[tools.RunMarkovGoOutput](t, res)
				require.Equal(t, 0, got.ExitCode)
				require.True(t, got.Verified)
				require.Equal(t, int64(15), got.DurationMs)
				require.Equal(t, 1, run.calls)
				require.Equal(t, []string{"SteadyState"}, run.lastReq.AntiTerms)
				require.Equal(t, []string{"urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point"}, run.lastReq.ClaimedInvariants)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reader, runner := newFixtures()
			svc, err := tools.NewService(reader, runner)
			require.NoError(t, err)

			cs := connectInMemoryClient(t, svc)

			res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{
				Name:      tc.toolName,
				Arguments: tc.args,
			})
			require.NoError(t, err)
			require.Equal(t, tc.wantIsError, res.IsError)
			if tc.wantIsError {
				if tc.wantErrSubstr != "" {
					require.Contains(t, resultText(res), tc.wantErrSubstr)
				}
				return
			}
			if tc.assertSideEffects != nil {
				tc.assertSideEffects(t, runner, res)
			}
		})
	}
}

func realMarkovDir(tb testing.TB) string {
	tb.Helper()
	if envDir := os.Getenv("MARKOV_DIR"); envDir != "" {
		abs, err := filepath.Abs(envDir)
		require.NoError(tb, err)
		if _, err := os.Stat(filepath.Join(abs, "docs", "surface", "surface.jsonld")); err == nil {
			return abs
		}
	}
	for _, rel := range []string{
		filepath.Join("..", "..", "..", "markov"),
		filepath.Join("..", "..", "..", "..", "..", "markov"),
	} {
		dir, err := filepath.Abs(rel)
		require.NoError(tb, err)
		if _, err := os.Stat(filepath.Join(dir, "docs", "surface", "surface.jsonld")); err == nil {
			return dir
		}
	}
	tb.Skip("sibling markov repo not present; set MARKOV_DIR to run end-to-end test")
	return ""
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

func openRealRelateStore(tb testing.TB, markovDir string) *graph.ReadStore {
	tb.Helper()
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

	store, err := graph.OpenReadOnly(dbPath)
	require.NoError(tb, err)
	tb.Cleanup(store.Close)
	return store
}

func gthStationaryWitnessSnippet() string {
	return `package main

import (
	"encoding/json"
	"fmt"

	"github.com/stephen-mcelhose/markov"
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
	raw := mat.NewDense(3, 3, []float64{
		0.7, 0.2, 0.1,
		0.1, 0.6, 0.3,
		0.2, 0.3, 0.5,
	})
	k, err := markov.NewKernel(raw, []string{"s0", "s1", "s2"})
	if err != nil {
		panic(err)
	}
	pi, err := solve.Stationary(k, markov.DefaultTolerance)
	if err != nil {
		panic(err)
	}
	witness := map[string]any{
		"tol":        markov.DefaultTolerance,
		"kernel":     denseToSlices(k.P),
		"stationary": []float64(pi),
		"horizon":    4,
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

func TestMCPServer_LiveRealRelateAndSandbox(t *testing.T) {
	markovDir := realMarkovDir(t)
	store := openRealRelateStore(t, markovDir)

	runner, err := sandbox.NewRunner(sandbox.Config{
		MarkovDir: markovDir,
	})
	require.NoError(t, err)

	svc, err := tools.NewService(store, runner)
	require.NoError(t, err)

	cs := connectInMemoryClient(t, svc)
	ctx := t.Context()

	// 1. Traverse symbol_detail for solve.Stationary.
	symRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: mcpserver.ToolTraverseMathGraph,
		Arguments: map[string]any{
			"intent": "symbol_detail",
			"symbol": "solve.Stationary",
		},
	})
	require.NoError(t, err)
	require.False(t, symRes.IsError, "unexpected error: %s", resultText(symRes))
	symOut := decodeStructuredResult[tools.TraverseOutput](t, symRes)
	require.Equal(t, tools.IntentSymbolDetail, symOut.Intent)
	require.NotNil(t, symOut.Operator)
	require.Equal(t, "solve.Stationary", symOut.Operator.QualifiedName)
	require.NotEmpty(t, symOut.Operator.Invariants)

	// 2. Traverse rules for scope "tests".
	rulesRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: mcpserver.ToolTraverseMathGraph,
		Arguments: map[string]any{
			"intent": "rules",
			"scope":  "tests",
		},
	})
	require.NoError(t, err)
	require.False(t, rulesRes.IsError, "unexpected error: %s", resultText(rulesRes))
	rulesOut := decodeStructuredResult[tools.TraverseOutput](t, rulesRes)
	require.Equal(t, tools.IntentRules, rulesOut.Intent)
	require.NotEmpty(t, rulesOut.Rules)
	for _, r := range rulesOut.Rules {
		require.Equal(t, "tests", r.Scope)
	}

	// 3. Reject write Cypher at the real read-only Relate boundary.
	writeRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: mcpserver.ToolTraverseMathGraph,
		Arguments: map[string]any{
			"intent": "cypher",
			"cypher": "CREATE (:Rogue {id: 'mcp-write-attempt'})",
		},
	})
	require.NoError(t, err)
	require.True(t, writeRes.IsError)

	// 4. Execute concrete GTH stationary chain in the real sandbox and verify witness.
	runRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: mcpserver.ToolRunMarkovGo,
		Arguments: map[string]any{
			"code":    gthStationaryWitnessSnippet(),
			"symbols": []string{"markov.NewKernel", "solve.Stationary"},
		},
	})
	require.NoError(t, err)
	require.False(t, runRes.IsError, "unexpected error: %s", resultText(runRes))
	runOut := decodeStructuredResult[tools.RunMarkovGoOutput](t, runRes)
	require.Equal(t, 0, runOut.ExitCode, "stderr: %s", runOut.Stderr)
	require.True(t, runOut.Verified, "verdicts: %+v, violations: %+v", runOut.Verdicts, runOut.RuleViolations)

	var foundLeftEigenvector bool
	for _, v := range runOut.Verdicts {
		require.NotEqual(t, verify.StatusFail, v.Status, "invariant %s failed: %s", v.InvariantID, v.Message)
		require.NotEqual(t, verify.StatusMissingWitness, v.Status, "invariant %s missing witness: %s", v.InvariantID, v.Message)
		if v.InvariantID == "urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point" {
			foundLeftEigenvector = true
			require.Equal(t, verify.StatusPass, v.Status)
			require.LessOrEqual(t, v.MaxResidual, v.Tolerance)
		}
	}
	require.True(t, foundLeftEigenvector, "expected Left_Eigenvector_Fixed_Point verdict in %+v", runOut.Verdicts)
}

func BenchmarkMCPTraverseCall(b *testing.B) {
	markovDir := realMarkovDir(b)
	store := openRealRelateStore(b, markovDir)

	runner, err := sandbox.NewRunner(sandbox.Config{
		MarkovDir: markovDir,
	})
	require.NoError(b, err)

	svc, err := tools.NewService(store, runner)
	require.NoError(b, err)

	cs := connectInMemoryClient(b, svc)
	ctx := b.Context()
	params := &mcp.CallToolParams{
		Name: mcpserver.ToolTraverseMathGraph,
		Arguments: map[string]any{
			"intent": "symbol_detail",
			"symbol": "solve.Stationary",
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := cs.CallTool(ctx, params)
		if err != nil {
			b.Fatal(err)
		}
		if res.IsError {
			b.Fatalf("unexpected tool error: %s", resultText(res))
		}
	}
}
