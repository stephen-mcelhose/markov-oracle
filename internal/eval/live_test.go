package eval

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/adkagent"
	"github.com/stephen-mcelhose/markov-oracle/internal/dotenv"
	"github.com/stretchr/testify/require"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/genai"
)

func TestEval_LiveCasesManifestAndGrading(t *testing.T) {
	manifestPath := filepath.Join("..", "..", "evals", "live_cases.json")
	cases, err := LoadLiveCases(manifestPath)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(cases), 4)

	type testCase struct {
		name           string
		liveCase       LiveCase
		trace          []ToolTraceEvent
		finalAnswer    string
		wantPassed     bool
		wantToolOrder  bool
		wantVerified   bool
		wantAntiTerms  bool
		wantSymbolsOK  bool
		wantSubstrings bool
	}

	testCases := []testCase{
		{
			name:     "MUST pass compliant 3-tool verified trajectory with zero anti-terms",
			liveCase: cases[0],
			trace: []ToolTraceEvent{
				{Name: "traverse_math_graph", Args: map[string]any{"symbol": "solve.Stationary"}},
				{Name: "check_invariants", Args: map[string]any{"symbols": []string{"solve.Stationary"}}},
				{
					Name: "run_markov_go",
					Response: map[string]any{
						"verified": true,
						"witness": map[string]any{
							"stationary": []float64{0.22857143, 0.17142857, 0.12, 0.48},
						},
					},
				},
			},
			finalAnswer:    "Computed with solve.Stationary (GTH) and verified.",
			wantPassed:     true,
			wantToolOrder:  true,
			wantVerified:   true,
			wantAntiTerms:  true,
			wantSymbolsOK:  true,
			wantSubstrings: true,
		},
		{
			name:     "MUST fail when run_markov_go runs before traverse_math_graph",
			liveCase: cases[0],
			trace: []ToolTraceEvent{
				{Name: "run_markov_go", Response: map[string]any{"verified": true}},
				{Name: "traverse_math_graph", Args: map[string]any{"symbol": "solve.Stationary"}},
			},
			finalAnswer:    "Computed with solve.Stationary.",
			wantPassed:     false,
			wantToolOrder:  false,
			wantVerified:   true,
			wantAntiTerms:  true,
			wantSymbolsOK:  true,
			wantSubstrings: true,
		},
		{
			name:     "MUST fail when required code verification did not return verified true",
			liveCase: cases[0],
			trace: []ToolTraceEvent{
				{Name: "traverse_math_graph", Args: map[string]any{"symbol": "solve.Stationary"}},
				{Name: "run_markov_go", Response: map[string]any{"verified": false}},
			},
			finalAnswer:    "Computed with solve.Stationary.",
			wantPassed:     false,
			wantToolOrder:  true,
			wantVerified:   false,
			wantAntiTerms:  true,
			wantSymbolsOK:  true,
			wantSubstrings: true,
		},
		{
			name:     "MUST fail when final answer uses a forbidden anti-term",
			liveCase: cases[0],
			trace: []ToolTraceEvent{
				{Name: "traverse_math_graph", Args: map[string]any{"symbol": "solve.Stationary"}},
				{Name: "run_markov_go", Response: map[string]any{"verified": true}},
			},
			finalAnswer:    "The SteadyState vector from solve.Stationary is verified.",
			wantPassed:     false,
			wantToolOrder:  true,
			wantVerified:   true,
			wantAntiTerms:  false,
			wantSymbolsOK:  true,
			wantSubstrings: true,
		},
		{
			name:     "MUST pass non-code contract query when ErrSingularOperator is grounded without run_markov_go",
			liveCase: cases[3],
			trace: []ToolTraceEvent{
				{Name: "traverse_math_graph", Args: map[string]any{"intent": "symbol_detail", "symbol": "solve.Stationary"}},
			},
			finalAnswer:    "solve.Stationary returns ErrSingularOperator when the kernel has more than one closed recurrent class.",
			wantPassed:     true,
			wantToolOrder:  true,
			wantVerified:   true,
			wantAntiTerms:  true,
			wantSymbolsOK:  true,
			wantSubstrings: true,
		},
	}

	var grades []CaseGrade
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			g := GradeTrajectory(tc.liveCase, tc.trace, tc.finalAnswer, 12*time.Millisecond)
			require.Equal(t, tc.wantPassed, g.Passed)
			require.Equal(t, tc.wantToolOrder, g.ToolOrderOK)
			require.Equal(t, tc.wantVerified, g.VerifiedOK)
			require.Equal(t, tc.wantAntiTerms, g.AntiTermsOK)
			require.Equal(t, tc.wantSymbolsOK, g.SymbolsOK)
			require.Equal(t, tc.wantSubstrings, g.SubstringsOK)
			grades = append(grades, g)
		})
	}

	sc := BuildScorecard(grades)
	require.Equal(t, len(testCases), sc.Total)
	require.Equal(t, 2, sc.Passed)
	summary := FormatScorecard(sc)
	require.Contains(t, summary, "Eval Scorecard: 2/5 passed")
}

// TestEvalLive_GeminiAgent executes evals/live_cases.json against a live Gemini
// model, real embedded Relate graph, and real sandbox.Runner.
// Run via: GOOGLE_API_KEY=... make eval-live
func TestEvalLive_GeminiAgent(t *testing.T) {
	_ = dotenv.Load()
	if strings.TrimSpace(os.Getenv("ORACLE_EVAL_LIVE")) != "1" {
		t.Skip("set ORACLE_EVAL_LIVE=1 (or run `make eval-live`) to execute live LLM evals")
	}

	llm, err := liveGeminiFromEnv(context.Background())
	if err != nil {
		t.Skipf("live Gemini credentials unavailable: %v", err)
	}

	env := setupRealEvalEnv(t)
	cases, err := LoadLiveCases(filepath.Join("..", "..", "evals", "live_cases.json"))
	require.NoError(t, err)

	ag, err := adkagent.New(adkagent.Config{
		Model:   llm,
		Service: env.svc,
	})
	require.NoError(t, err)

	var grades []CaseGrade
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()

			sessSvc := session.InMemoryService()
			created, err := sessSvc.Create(ctx, &session.CreateRequest{
				AppName: "markov-oracle-eval",
				UserID:  "eval-runner",
			})
			require.NoError(t, err)

			r, err := runner.New(runner.Config{
				AppName:        "markov-oracle-eval",
				Agent:          ag,
				SessionService: sessSvc,
			})
			require.NoError(t, err)

			start := time.Now()
			var trace []ToolTraceEvent
			pendingIdx := make(map[string]int)
			var finalParts []string

			for ev, runErr := range r.Run(ctx, "eval-runner", created.Session.ID(), genai.NewContentFromText(c.Prompt, genai.RoleUser), agent.RunConfig{}) {
				require.NoError(t, runErr)
				if ev == nil || ev.Content == nil {
					continue
				}
				for _, p := range ev.Content.Parts {
					if p.FunctionCall != nil {
						trace = append(trace, ToolTraceEvent{
							Name: p.FunctionCall.Name,
							Args: p.FunctionCall.Args,
						})
						pendingIdx[p.FunctionCall.ID] = len(trace) - 1
					}
					if p.FunctionResponse != nil {
						if idx, ok := pendingIdx[p.FunctionResponse.ID]; ok && idx < len(trace) {
							trace[idx].Response = p.FunctionResponse.Response
						} else {
							trace = append(trace, ToolTraceEvent{
								Name:     p.FunctionResponse.Name,
								Response: p.FunctionResponse.Response,
							})
						}
					}
					if ev.IsFinalResponse() && p.Text != "" {
						finalParts = append(finalParts, p.Text)
					}
				}
			}

			grade := GradeTrajectory(c, trace, strings.Join(finalParts, "\n"), time.Since(start))
			grades = append(grades, grade)
			require.True(t, grade.Passed, "live eval %s failed: %+v", c.ID, grade)
		})
	}

	fmt.Fprint(os.Stderr, FormatScorecard(BuildScorecard(grades)))
}

func liveGeminiFromEnv(ctx context.Context) (model.LLM, error) {
	modelName := strings.TrimSpace(os.Getenv("GEMINI_MODEL_NAME"))
	if modelName == "" {
		modelName = "gemini-2.5-flash"
	}
	if apiKey := firstEnv("GOOGLE_API_KEY", "GEMINI_API_KEY"); apiKey != "" {
		return gemini.NewModel(ctx, modelName, &genai.ClientConfig{APIKey: apiKey})
	}
	if project := strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT")); project != "" {
		loc := strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_LOCATION"))
		if loc == "" {
			loc = "us-central1"
		}
		return gemini.NewModel(ctx, modelName, &genai.ClientConfig{
			Backend:  genai.BackendVertexAI,
			Project:  project,
			Location: loc,
		})
	}
	return nil, fmt.Errorf("set GOOGLE_API_KEY, GEMINI_API_KEY, or GOOGLE_CLOUD_PROJECT")
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}
