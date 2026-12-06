package adkagent_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stephen-mcelhose/markov-oracle/internal/adkagent"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
	"github.com/stretchr/testify/require"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/genai"
)

func TestGuardrails(t *testing.T) {
	type testCase struct {
		name               string
		guardrails         adkagent.GuardrailConfig
		antiTerms          []string
		runVerified        bool
		script             []*genai.Content
		wantToolErrSubstr  string
		wantFinalSubstr    string
		wantNoGuardrailMsg bool
	}

	testCases := []testCase{
		{
			name: "MUST block run_markov_go before traverse_math_graph when RequireTraverseBeforeRun is enabled",
			guardrails: adkagent.GuardrailConfig{
				RequireTraverseBeforeRun: true,
			},
			script: []*genai.Content{
				modelFunctionCall("c1", adkagent.ToolRunMarkovGo, map[string]any{
					"code": "package main\nfunc main() {}\n",
				}),
				genai.NewContentFromText("I will traverse first.", genai.RoleModel),
			},
			wantToolErrSubstr: "MUST call traverse_math_graph before run_markov_go",
		},
		{
			name: "MUST enforce MaxToolCalls per invocation",
			guardrails: adkagent.GuardrailConfig{
				MaxToolCalls: 1,
			},
			script: []*genai.Content{
				modelFunctionCall("c1", adkagent.ToolTraverseMathGraph, map[string]any{
					"intent": "discover",
					"query":  "stationary",
				}),
				modelFunctionCall("c2", adkagent.ToolTraverseMathGraph, map[string]any{
					"intent": "discover",
					"query":  "lump",
				}),
				genai.NewContentFromText("Done.", genai.RoleModel),
			},
			wantToolErrSubstr: "exceeded max tool calls",
		},
		{
			name: "MUST enforce MaxRunRetries for run_markov_go",
			guardrails: adkagent.GuardrailConfig{
				MaxToolCalls:  10,
				MaxRunRetries: 1,
			},
			script: []*genai.Content{
				modelFunctionCall("c1", adkagent.ToolRunMarkovGo, map[string]any{
					"code": "package main\nfunc main() {}\n",
				}),
				modelFunctionCall("c2", adkagent.ToolRunMarkovGo, map[string]any{
					"code": "package main\nfunc main() {}\n",
				}),
				genai.NewContentFromText("Stopping after failure.", genai.RoleModel),
			},
			wantToolErrSubstr: "exceeded max run_markov_go attempts",
		},
		{
			name:      "MUST flag avoided CONTEXT.md anti-term in final response via AfterModelCallback",
			antiTerms: []string{"SteadyState", "HittingTime"},
			script: []*genai.Content{
				genai.NewContentFromText("The SteadyState vector converges quickly.", genai.RoleModel),
			},
			wantFinalSubstr: "Avoided CONTEXT.md term(s) detected in response: SteadyState",
		},
		{
			name:        "MUST flag contradictory verified claim after failed run_markov_go",
			runVerified: false,
			script: []*genai.Content{
				modelFunctionCall("c1", adkagent.ToolRunMarkovGo, map[string]any{
					"code": "package main\nfunc main() {}\n",
				}),
				genai.NewContentFromText("The result is numerically verified and accurate.", genai.RoleModel),
			},
			wantFinalSubstr: "did NOT return verified=true",
		},
		{
			name: "MUST early bail and block subsequent tool calls once code execution returns verified true",
			guardrails: adkagent.GuardrailConfig{
				MaxToolCalls: 10,
			},
			runVerified: true,
			script: []*genai.Content{
				modelFunctionCall("c1", adkagent.ToolRunMarkovGo, map[string]any{
					"code": "package main\nfunc main() {}\n",
				}),
				modelFunctionCall("c2", adkagent.ToolTraverseMathGraph, map[string]any{
					"intent": "discover",
				}),
				genai.NewContentFromText("I am done.", genai.RoleModel),
			},
			wantToolErrSubstr: "code execution already verified",
		},
		{
			name: "MUST block traverse_math_graph once MaxTraverseCalls is reached",
			guardrails: adkagent.GuardrailConfig{
				MaxToolCalls:     10,
				MaxTraverseCalls: 2,
			},
			script: []*genai.Content{
				modelFunctionCall("c1", adkagent.ToolTraverseMathGraph, map[string]any{"intent": "discover", "query": "a"}),
				modelFunctionCall("c2", adkagent.ToolTraverseMathGraph, map[string]any{"intent": "discover", "query": "b"}),
				modelFunctionCall("c3", adkagent.ToolTraverseMathGraph, map[string]any{"intent": "discover", "query": "c"}),
				genai.NewContentFromText("Proceeding now.", genai.RoleModel),
			},
			wantToolErrSubstr: "exceeded max traverse_math_graph calls (2)",
		},
		{
			name:        "MUST NOT append guardrail notice when verified run and clean prose succeed",
			antiTerms:   []string{"SteadyState"},
			runVerified: true,
			guardrails: adkagent.GuardrailConfig{
				RequireTraverseBeforeRun: true,
			},
			script: []*genai.Content{
				modelFunctionCall("c1", adkagent.ToolTraverseMathGraph, map[string]any{
					"intent": "discover",
					"query":  "stationary",
				}),
				modelFunctionCall("c2", adkagent.ToolRunMarkovGo, map[string]any{
					"code": "package main\nfunc main() {}\n",
				}),
				genai.NewContentFromText("The stationary distribution was numerically verified.", genai.RoleModel),
			},
			wantNoGuardrailMsg: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reader := &stubGraphReader{
				findOperatorsFn: func(_ string, _ int) ([]graph.OperatorSummary, error) {
					return []graph.OperatorSummary{{ID: "urn:markov:sym:solve.Stationary", QualifiedName: "solve.Stationary"}}, nil
				},
				searchKnowledgeFn: func(_ string, _ int) ([]graph.KnowledgeHit, error) {
					return nil, nil
				},
				allAntiTermsFn: func() ([]string, error) {
					return tc.antiTerms, nil
				},
			}
			codeRunner := &stubCodeRunner{
				runFn: func(_ context.Context, _ sandbox.RunRequest) (*sandbox.RunResult, error) {
					return &sandbox.RunResult{
						ExitCode: 0,
						Verified: tc.runVerified,
					}, nil
				},
			}

			svc, err := tools.NewService(reader, codeRunner)
			require.NoError(t, err)

			llm := &fakeLLM{responses: tc.script}

			ag, err := adkagent.New(adkagent.Config{
				Model:      llm,
				Service:    svc,
				Guardrails: tc.guardrails,
			})
			require.NoError(t, err)

			sessSvc := session.InMemoryService()
			created, err := sessSvc.Create(t.Context(), &session.CreateRequest{
				AppName: "guardrail-test",
				UserID:  "tester",
			})
			require.NoError(t, err)

			r, err := runner.New(runner.Config{
				AppName:        "guardrail-test",
				Agent:          ag,
				SessionService: sessSvc,
			})
			require.NoError(t, err)

			var toolErrors []string
			var finalTexts []string
			for ev, runErr := range r.Run(t.Context(), "tester", created.Session.ID(), genai.NewContentFromText("test prompt", genai.RoleUser), agent.RunConfig{}) {
				require.NoError(t, runErr)
				if ev == nil || ev.Content == nil {
					continue
				}
				for _, p := range ev.Content.Parts {
					if p.FunctionResponse != nil {
						if errStr, ok := p.FunctionResponse.Response["error"].(string); ok {
							toolErrors = append(toolErrors, errStr)
						}
					}
					if ev.IsFinalResponse() && p.Text != "" {
						finalTexts = append(finalTexts, p.Text)
					}
				}
			}

			if tc.wantToolErrSubstr != "" {
				require.Contains(t, strings.Join(toolErrors, "\n"), tc.wantToolErrSubstr)
			}
			finalCombined := strings.Join(finalTexts, "\n")
			if tc.wantFinalSubstr != "" {
				require.Contains(t, finalCombined, tc.wantFinalSubstr)
			}
			if tc.wantNoGuardrailMsg {
				require.NotContains(t, finalCombined, "[Guardrail Notice:")
			}
		})
	}
}

func TestUseGeminiURLContextOption(t *testing.T) {
	svc, err := tools.NewService(&stubGraphReader{}, &stubCodeRunner{})
	require.NoError(t, err)

	llm := &fakeLLM{
		responses: []*genai.Content{
			genai.NewContentFromText("ok", genai.RoleModel),
		},
	}

	ag, err := adkagent.New(adkagent.Config{
		Model:               llm,
		Service:             svc,
		UseGeminiURLContext: true,
	})
	require.NoError(t, err)

	sessSvc := session.InMemoryService()
	created, err := sessSvc.Create(t.Context(), &session.CreateRequest{
		AppName: "urlctx-test",
		UserID:  "tester",
	})
	require.NoError(t, err)

	r, err := runner.New(runner.Config{
		AppName:        "urlctx-test",
		Agent:          ag,
		SessionService: sessSvc,
	})
	require.NoError(t, err)

	for _, runErr := range r.Run(t.Context(), "tester", created.Session.ID(), genai.NewContentFromText("hi", genai.RoleUser), agent.RunConfig{}) {
		require.NoError(t, runErr)
	}

	require.Len(t, llm.requests, 1)
	_, hasWebFetch := llm.requests[0].Tools[adkagent.ToolWebFetch]
	require.True(t, hasWebFetch, "expected Gemini URLContext AgentTool registered under tool name %q", adkagent.ToolWebFetch)
}
