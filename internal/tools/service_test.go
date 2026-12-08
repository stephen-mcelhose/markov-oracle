package tools_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/kb"
	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
	"github.com/stephen-mcelhose/markov-oracle/internal/verify"
	"github.com/stretchr/testify/require"
)

type fakeGraphReader struct {
	findOperatorsFn   func(query string, limit int) ([]graph.OperatorSummary, error)
	operatorContextFn func(symbolIDOrName string) (*graph.OperatorCard, error)
	searchKnowledgeFn func(query string, limit int) ([]graph.KnowledgeHit, error)
	rulesForScopeFn   func(scope string, modality string, limit int) ([]graph.RuleHit, []graph.ShapeHit, error)
	allAntiTermsFn    func() ([]string, error)
	runReadCypherFn   func(cypher string, params map[string]any) (*graph.CypherResult, error)

	findOperatorsCalls   int
	searchKnowledgeCalls int
	operatorContextCalls []string
	rulesCalls           int
	cypherCalls          int
	lastCypher           string
	lastCypherParams     map[string]any
}

func (f *fakeGraphReader) FindOperators(query string, limit int) ([]graph.OperatorSummary, error) {
	f.findOperatorsCalls++
	if f.findOperatorsFn != nil {
		return f.findOperatorsFn(query, limit)
	}
	return nil, nil
}

func (f *fakeGraphReader) OperatorContext(symbolIDOrName string) (*graph.OperatorCard, error) {
	f.operatorContextCalls = append(f.operatorContextCalls, symbolIDOrName)
	if f.operatorContextFn != nil {
		return f.operatorContextFn(symbolIDOrName)
	}
	return nil, graph.ErrNotFound
}

func (f *fakeGraphReader) SearchKnowledge(query string, limit int) ([]graph.KnowledgeHit, error) {
	f.searchKnowledgeCalls++
	if f.searchKnowledgeFn != nil {
		return f.searchKnowledgeFn(query, limit)
	}
	return nil, nil
}

func (f *fakeGraphReader) RulesForScope(scope string, modality string, limit int) ([]graph.RuleHit, []graph.ShapeHit, error) {
	f.rulesCalls++
	if f.rulesForScopeFn != nil {
		return f.rulesForScopeFn(scope, modality, limit)
	}
	return nil, nil, nil
}

func (f *fakeGraphReader) AllAntiTerms() ([]string, error) {
	if f.allAntiTermsFn != nil {
		return f.allAntiTermsFn()
	}
	return nil, nil
}

func (f *fakeGraphReader) RunReadCypher(cypher string, params map[string]any) (*graph.CypherResult, error) {
	f.cypherCalls++
	f.lastCypher = cypher
	f.lastCypherParams = params
	if f.runReadCypherFn != nil {
		return f.runReadCypherFn(cypher, params)
	}
	return &graph.CypherResult{}, nil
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

func TestNewService(t *testing.T) {
	validReader := &fakeGraphReader{}
	validRunner := &fakeCodeRunner{}

	type testCase struct {
		name string

		reader tools.GraphReader
		runner tools.CodeRunner

		wantErr error
	}

	testCases := []testCase{
		{
			name:    "MUST reject nil reader with ErrNilDependency",
			reader:  nil,
			runner:  validRunner,
			wantErr: tools.ErrNilDependency,
		},
		{
			name:    "MUST reject nil runner with ErrNilDependency",
			reader:  validReader,
			runner:  nil,
			wantErr: tools.ErrNilDependency,
		},
		{
			name:    "MUST reject both nil dependencies with ErrNilDependency",
			reader:  nil,
			runner:  nil,
			wantErr: tools.ErrNilDependency,
		},
		{
			name:   "MUST construct service when both dependencies are non-nil",
			reader: validReader,
			runner: validRunner,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc, err := tools.NewService(tc.reader, tc.runner)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, svc)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, svc)
		})
	}
}

func TestTraverseMathGraph(t *testing.T) {
	sampleOp := graph.OperatorSummary{
		ID:            "urn:markov:sym:reduce.Lump",
		Package:       "reduce",
		Name:          "Lump",
		QualifiedName: "reduce.Lump",
		Kind:          "Function",
		Score:         9.5,
	}
	sampleCard := &graph.OperatorCard{
		ID:            "urn:markov:sym:reduce.Lump",
		Package:       "reduce",
		Name:          "Lump",
		QualifiedName: "reduce.Lump",
		Signature:     "func Lump(k *markov.Kernel, p markov.Partition, ...) (*markov.Kernel, error)",
	}
	sampleKnowledge := graph.KnowledgeHit{
		ID:    "urn:markov:wiki:math/lumpability",
		Label: "WikiPage",
		Title: "Strong Lumpability",
		Slug:  "math/lumpability",
		Score: 6.0,
	}
	sampleRule := graph.RuleHit{
		ID:       "urn:markov:rule:agents:1",
		Source:   "AGENTS.md",
		Modality: "MUST",
		Scope:    "fallible_boundary",
		Title:    "Return errors at fallible boundaries",
	}
	sampleShape := graph.ShapeHit{
		ID:          "urn:markov:shacl:FunctionShape.def",
		ShapeName:   "FunctionShape",
		TargetClass: "Function",
		Path:        "def",
	}

	newBaseReader := func() *fakeGraphReader {
		return &fakeGraphReader{
			findOperatorsFn: func(query string, limit int) ([]graph.OperatorSummary, error) {
				return []graph.OperatorSummary{sampleOp}, nil
			},
			operatorContextFn: func(sym string) (*graph.OperatorCard, error) {
				if sym == "reduce.Lump" || sym == sampleCard.ID {
					return sampleCard, nil
				}
				return nil, graph.ErrNotFound
			},
			searchKnowledgeFn: func(query string, limit int) ([]graph.KnowledgeHit, error) {
				return []graph.KnowledgeHit{sampleKnowledge}, nil
			},
			rulesForScopeFn: func(scope, modality string, limit int) ([]graph.RuleHit, []graph.ShapeHit, error) {
				return []graph.RuleHit{sampleRule}, []graph.ShapeHit{sampleShape}, nil
			},
			runReadCypherFn: func(cypher string, params map[string]any) (*graph.CypherResult, error) {
				return &graph.CypherResult{
					Columns: []string{"n"},
					Rows:    [][]any{{int64(69)}},
				}, nil
			},
		}
	}

	type testCase struct {
		name string

		setupReader func(r *fakeGraphReader)
		in          tools.TraverseInput

		wantErr           error
		wantIntent        string
		assertSideEffects func(t *testing.T, r *fakeGraphReader, got tools.TraverseOutput)
	}

	testCases := []testCase{
		{
			name:    "MUST reject completely empty traverse input with ErrInvalidInput",
			in:      tools.TraverseInput{},
			wantErr: tools.ErrInvalidInput,
		},
		{
			name:    "MUST reject unknown intent with ErrInvalidInput",
			in:      tools.TraverseInput{Intent: "mutate", Query: "lump"},
			wantErr: tools.ErrInvalidInput,
		},
		{
			name:    "MUST reject discover intent with empty query",
			in:      tools.TraverseInput{Intent: tools.IntentDiscover},
			wantErr: tools.ErrInvalidInput,
		},
		{
			name:    "MUST reject symbol_detail intent when both symbol and query are empty",
			in:      tools.TraverseInput{Intent: tools.IntentSymbolDetail},
			wantErr: tools.ErrInvalidInput,
		},
		{
			name:    "MUST reject wiki intent with empty query",
			in:      tools.TraverseInput{Intent: tools.IntentWiki},
			wantErr: tools.ErrInvalidInput,
		},
		{
			name:    "MUST reject cypher intent with empty cypher statement",
			in:      tools.TraverseInput{Intent: tools.IntentCypher},
			wantErr: tools.ErrInvalidInput,
		},
		{
			name: "MUST return ErrNotFound when symbol_detail lookup misses",
			in: tools.TraverseInput{
				Intent: tools.IntentSymbolDetail,
				Symbol: "reduce.Missing",
			},
			wantErr: graph.ErrNotFound,
		},
		{
			name: "MUST surface ErrReadOnly from cypher intent without swallowing it",
			setupReader: func(r *fakeGraphReader) {
				r.runReadCypherFn = func(cypher string, params map[string]any) (*graph.CypherResult, error) {
					return nil, graph.ErrReadOnly
				}
			},
			in: tools.TraverseInput{
				Intent: tools.IntentCypher,
				Cypher: "CREATE (:Rogue {id: 'bad'})",
			},
			wantErr: graph.ErrReadOnly,
		},
		{
			name:       "MUST default empty intent to discover when query is set and fetch both operators and knowledge",
			in:         tools.TraverseInput{Query: "lumpability", Limit: 5},
			wantIntent: tools.IntentDiscover,
			assertSideEffects: func(t *testing.T, r *fakeGraphReader, got tools.TraverseOutput) {
				require.Equal(t, 1, r.findOperatorsCalls)
				require.Equal(t, 1, r.searchKnowledgeCalls)
				require.Len(t, got.Operators, 1)
				require.Equal(t, "reduce.Lump", got.Operators[0].QualifiedName)
				require.Len(t, got.Knowledge, 1)
				require.Equal(t, "math/lumpability", got.Knowledge[0].Slug)
			},
		},
		{
			name:       "MUST default empty intent to symbol_detail when symbol is set",
			in:         tools.TraverseInput{Symbol: "reduce.Lump"},
			wantIntent: tools.IntentSymbolDetail,
			assertSideEffects: func(t *testing.T, r *fakeGraphReader, got tools.TraverseOutput) {
				require.Equal(t, []string{"reduce.Lump"}, r.operatorContextCalls)
				require.NotNil(t, got.Operator)
				require.Equal(t, sampleCard.ID, got.Operator.ID)
			},
		},
		{
			name: "MUST fall back to query when symbol_detail intent omits symbol",
			in: tools.TraverseInput{
				Intent: tools.IntentSymbolDetail,
				Query:  "reduce.Lump",
			},
			wantIntent: tools.IntentSymbolDetail,
			assertSideEffects: func(t *testing.T, r *fakeGraphReader, got tools.TraverseOutput) {
				require.Equal(t, []string{"reduce.Lump"}, r.operatorContextCalls)
				require.NotNil(t, got.Operator)
				require.Equal(t, "reduce.Lump", got.Operator.QualifiedName)
			},
		},
		{
			name: "MUST run SearchKnowledge only for wiki intent",
			in: tools.TraverseInput{
				Intent: tools.IntentWiki,
				Query:  "lumpability",
				Limit:  8,
			},
			wantIntent: tools.IntentWiki,
			assertSideEffects: func(t *testing.T, r *fakeGraphReader, got tools.TraverseOutput) {
				require.Equal(t, 0, r.findOperatorsCalls)
				require.Equal(t, 1, r.searchKnowledgeCalls)
				require.Len(t, got.Knowledge, 1)
			},
		},
		{
			name: "MUST return rules and shape constraints for rules intent",
			in: tools.TraverseInput{
				Intent:   tools.IntentRules,
				Scope:    "fallible_boundary",
				Modality: "MUST",
			},
			wantIntent: tools.IntentRules,
			assertSideEffects: func(t *testing.T, r *fakeGraphReader, got tools.TraverseOutput) {
				require.Equal(t, 1, r.rulesCalls)
				require.Len(t, got.Rules, 1)
				require.Len(t, got.ShapeConstraints, 1)
			},
		},
		{
			name: "MUST default empty intent to cypher when cypher is set and forward params",
			in: tools.TraverseInput{
				Cypher: "MATCH (s:Symbol {package_name: $pkg}) RETURN count(s) AS n",
				Params: map[string]any{"pkg": "reduce"},
			},
			wantIntent: tools.IntentCypher,
			assertSideEffects: func(t *testing.T, r *fakeGraphReader, got tools.TraverseOutput) {
				require.Equal(t, 1, r.cypherCalls)
				require.Equal(t, map[string]any{"pkg": "reduce"}, r.lastCypherParams)
				require.NotNil(t, got.CypherResult)
				require.Equal(t, []string{"n"}, got.CypherResult.Columns)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reader := newBaseReader()
			if tc.setupReader != nil {
				tc.setupReader(reader)
			}
			svc, err := tools.NewService(reader, &fakeCodeRunner{})
			require.NoError(t, err)

			got, err := svc.TraverseMathGraph(context.Background(), tc.in)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantIntent, got.Intent)
			if tc.assertSideEffects != nil {
				tc.assertSideEffects(t, reader, got)
			}
		})
	}
}

func TestCheckInvariants(t *testing.T) {
	sharedRule := graph.RuleHit{
		ID:       "urn:markov:rule:agents:1",
		Source:   "AGENTS.md",
		Modality: "MUST",
		Scope:    "fallible_boundary",
		Title:    "Return errors at fallible boundaries",
	}
	scopeRule := graph.RuleHit{
		ID:       "urn:markov:rule:agents:2",
		Source:   "AGENTS.md",
		Modality: "MUST",
		Scope:    "fallible_boundary",
		Title:    "Check tolerances",
	}
	shapeFn := graph.ShapeHit{
		ID:          "urn:markov:shacl:FunctionShape.def",
		ShapeName:   "FunctionShape",
		TargetClass: "Function",
		Path:        "def",
	}

	stationaryCard := &graph.OperatorCard{
		ID:            "urn:markov:sym:solve.Stationary",
		QualifiedName: "solve.Stationary",
		Precondition:  "P is a stochastic kernel with unique recurrent class",
		Throws: []graph.ErrorRef{
			{ID: "urn:markov:sym:markov.ErrSingularOperator", Name: "ErrSingularOperator"},
		},
		Invariants: []graph.InvariantRef{
			{ID: "urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point", Name: "Left Eigenvector Fixed Point"},
			{ID: "urn:markov:inv:solve.Stationary.Doubly_Stochastic_Uniformity", Name: "Doubly Stochastic Uniformity"},
		},
		Rules:            []graph.RuleHit{sharedRule},
		ShapeConstraints: []graph.ShapeHit{shapeFn},
	}

	passingWitness := &verify.WitnessPayload{
		Tol: 1e-9,
		Kernel: [][]float64{
			{0.5, 0.5},
			{0.5, 0.5},
		},
		Stationary: []float64{0.5, 0.5},
	}

	failingWitness := &verify.WitnessPayload{
		Tol: 1e-9,
		Kernel: [][]float64{
			{0.9, 0.1},
			{0.1, 0.9},
		},
		Stationary: []float64{0.9, 0.1},
	}

	newBaseReader := func() *fakeGraphReader {
		return &fakeGraphReader{
			operatorContextFn: func(sym string) (*graph.OperatorCard, error) {
				if sym == "solve.Stationary" || sym == stationaryCard.ID {
					return stationaryCard, nil
				}
				return nil, graph.ErrNotFound
			},
			rulesForScopeFn: func(scope, modality string, limit int) ([]graph.RuleHit, []graph.ShapeHit, error) {
				return []graph.RuleHit{sharedRule, scopeRule}, []graph.ShapeHit{shapeFn}, nil
			},
		}
	}

	type testCase struct {
		name string

		in tools.CheckInvariantsInput

		wantErr       error
		wantAllPassed bool
		assertExtra   func(t *testing.T, got tools.CheckInvariantsOutput)
	}

	testCases := []testCase{
		{
			name:    "MUST reject completely empty input with ErrInvalidInput",
			in:      tools.CheckInvariantsInput{},
			wantErr: tools.ErrInvalidInput,
		},
		{
			name:    "MUST return error when all requested symbols fail to resolve",
			in:      tools.CheckInvariantsInput{Symbols: []string{"reduce.MissingA", "reduce.MissingB"}},
			wantErr: graph.ErrNotFound,
		},
		{
			name: "MUST collect symbol contracts and deduplicated rules and shapes without witness",
			in: tools.CheckInvariantsInput{
				Symbols:  []string{"solve.Stationary"},
				Scope:    "fallible_boundary",
				Modality: "MUST",
			},
			wantAllPassed: false,
			assertExtra: func(t *testing.T, got tools.CheckInvariantsOutput) {
				require.Len(t, got.Contracts, 1)
				require.Equal(t, "solve.Stationary", got.Contracts[0].QualifiedName)
				require.Len(t, got.Contracts[0].Throws, 1)
				require.Len(t, got.Rules, 2)
				require.Len(t, got.ShapeConstraints, 1)
				require.Empty(t, got.Verdicts)
				require.Empty(t, got.Warnings)
			},
		},
		{
			name: "MUST warn on missing symbol in partial batch and still return resolved contracts",
			in: tools.CheckInvariantsInput{
				Symbols: []string{"solve.Stationary", "reduce.DoesNotExist"},
			},
			wantAllPassed: false,
			assertExtra: func(t *testing.T, got tools.CheckInvariantsOutput) {
				require.Len(t, got.Contracts, 1)
				require.Equal(t, "solve.Stationary", got.Contracts[0].QualifiedName)
				require.Len(t, got.Warnings, 1)
				require.Contains(t, got.Warnings[0], "reduce.DoesNotExist")
			},
		},
		{
			name: "MUST set AllPassed true on passing witness and warn about symbolic-only invariants",
			in: tools.CheckInvariantsInput{
				Symbols:         []string{"solve.Stationary"},
				ExtraInvariants: []string{"Row_Stochasticity"},
				Witness:         passingWitness,
			},
			wantAllPassed: true,
			assertExtra: func(t *testing.T, got tools.CheckInvariantsOutput) {
				require.Len(t, got.Verdicts, 3)
				statusByID := make(map[string]verify.InvariantStatus, len(got.Verdicts))
				for _, v := range got.Verdicts {
					statusByID[v.InvariantID] = v.Status
				}
				require.Equal(t, verify.StatusPass, statusByID["Row_Stochasticity"])
				require.Equal(t, verify.StatusPass, statusByID["urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point"])
				require.Equal(t, verify.StatusSymbolicOnly, statusByID["urn:markov:inv:solve.Stationary.Doubly_Stochastic_Uniformity"])
				require.NotEmpty(t, got.Warnings)
				require.Contains(t, strings.Join(got.Warnings, " "), "Doubly_Stochastic_Uniformity")
			},
		},
		{
			name: "MUST set AllPassed false when numerical invariant fails against witness",
			in: tools.CheckInvariantsInput{
				Symbols: []string{"solve.Stationary"},
				Witness: failingWitness,
			},
			wantAllPassed: false,
			assertExtra: func(t *testing.T, got tools.CheckInvariantsOutput) {
				foundFail := false
				for _, v := range got.Verdicts {
					if v.InvariantID == "urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point" {
						require.Equal(t, verify.StatusFail, v.Status)
						foundFail = true
					}
				}
				require.True(t, foundFail)
			},
		},
		{
			name: "MUST set AllPassed false when witness omits required numerical fields",
			in: tools.CheckInvariantsInput{
				ExtraInvariants: []string{"Tower_Law"},
				Witness:         passingWitness,
			},
			wantAllPassed: false,
			assertExtra: func(t *testing.T, got tools.CheckInvariantsOutput) {
				require.Len(t, got.Verdicts, 1)
				require.Equal(t, verify.StatusMissingWitness, got.Verdicts[0].Status)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc, err := tools.NewService(newBaseReader(), &fakeCodeRunner{})
			require.NoError(t, err)

			got, err := svc.CheckInvariants(context.Background(), tc.in)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantAllPassed, got.AllPassed)
			if tc.assertExtra != nil {
				tc.assertExtra(t, got)
			}
		})
	}
}

func TestRunMarkovGo(t *testing.T) {
	lumpCard := &graph.OperatorCard{
		ID:            "urn:markov:sym:reduce.Lump",
		QualifiedName: "reduce.Lump",
		Invariants: []graph.InvariantRef{
			{ID: "urn:markov:inv:reduce.Lump.Multi_Step_Commutation"},
		},
	}
	statCard := &graph.OperatorCard{
		ID:            "urn:markov:sym:solve.Stationary",
		QualifiedName: "solve.Stationary",
		Invariants: []graph.InvariantRef{
			{ID: "urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point"},
		},
	}

	type testCase struct {
		name string

		setupReader func(r *fakeGraphReader)
		setupRunner func(run *fakeCodeRunner)
		in          tools.RunMarkovGoInput

		wantErr           error
		wantVerified      bool
		assertSideEffects func(t *testing.T, run *fakeCodeRunner, got tools.RunMarkovGoOutput)
	}

	testCases := []testCase{
		{
			name:    "MUST reject empty code with ErrInvalidInput",
			in:      tools.RunMarkovGoInput{Code: "   "},
			wantErr: tools.ErrInvalidInput,
		},
		{
			name: "MUST forward graph anti-terms and deduplicated sorted invariants to CodeRunner",
			setupReader: func(r *fakeGraphReader) {
				r.allAntiTermsFn = func() ([]string, error) {
					return []string{"Equilibrium", "SteadyState"}, nil
				}
				r.operatorContextFn = func(sym string) (*graph.OperatorCard, error) {
					switch sym {
					case "reduce.Lump":
						return lumpCard, nil
					case "solve.Stationary":
						return statCard, nil
					default:
						return nil, graph.ErrNotFound
					}
				}
			},
			setupRunner: func(run *fakeCodeRunner) {
				run.runFn = func(ctx context.Context, req sandbox.RunRequest) (*sandbox.RunResult, error) {
					return &sandbox.RunResult{
						ExitCode: 0,
						Stdout:   "ok\n",
						Duration: 42 * time.Millisecond,
						Verdicts: []verify.InvariantVerdict{
							{InvariantID: "urn:markov:inv:reduce.Lump.Multi_Step_Commutation", Status: verify.StatusPass},
						},
						Verified: true,
					}, nil
				}
			},
			in: tools.RunMarkovGoInput{
				Code:              "package main\nfunc main() {}\n",
				Symbols:           []string{"solve.Stationary", "reduce.Lump"},
				ClaimedInvariants: []string{"Row_Stochasticity", "urn:markov:inv:reduce.Lump.Multi_Step_Commutation"},
			},
			wantVerified: true,
			assertSideEffects: func(t *testing.T, run *fakeCodeRunner, got tools.RunMarkovGoOutput) {
				require.Equal(t, 1, run.calls)
				require.Equal(t, []string{"Equilibrium", "SteadyState"}, run.lastReq.AntiTerms)
				require.Equal(t, []string{
					"Row_Stochasticity",
					"urn:markov:inv:reduce.Lump.Multi_Step_Commutation",
					"urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point",
				}, run.lastReq.ClaimedInvariants)
				require.Equal(t, int64(42), got.DurationMs)
				require.Equal(t, "ok\n", got.Stdout)
				require.Empty(t, got.Warnings)
			},
		},
		{
			name: "MUST warn and still execute when anti-terms lookup fails or symbol is unknown",
			setupReader: func(r *fakeGraphReader) {
				r.allAntiTermsFn = func() ([]string, error) {
					return nil, errors.New("db unavailable")
				}
				r.operatorContextFn = func(sym string) (*graph.OperatorCard, error) {
					return nil, graph.ErrNotFound
				}
			},
			in: tools.RunMarkovGoInput{
				Code:              "package main\nfunc main() {}\n",
				Symbols:           []string{"reduce.Unknown"},
				ClaimedInvariants: []string{"Row_Stochasticity"},
			},
			wantVerified: true,
			assertSideEffects: func(t *testing.T, run *fakeCodeRunner, got tools.RunMarkovGoOutput) {
				require.Equal(t, 1, run.calls)
				require.Nil(t, run.lastReq.AntiTerms)
				require.Equal(t, []string{"Row_Stochasticity"}, run.lastReq.ClaimedInvariants)
				require.Len(t, got.Warnings, 2)
			},
		},
		{
			name: "MUST report Verified false on failed invariant verdict",
			setupRunner: func(run *fakeCodeRunner) {
				run.runFn = func(ctx context.Context, req sandbox.RunRequest) (*sandbox.RunResult, error) {
					return &sandbox.RunResult{
						ExitCode: 0,
						Verdicts: []verify.InvariantVerdict{
							{InvariantID: "Row_Stochasticity", Status: verify.StatusFail, Message: "residual too large"},
						},
						Verified: false,
					}, nil
				}
			},
			in: tools.RunMarkovGoInput{
				Code:              "package main\nfunc main() {}\n",
				ClaimedInvariants: []string{"Row_Stochasticity"},
			},
			wantVerified: false,
			assertSideEffects: func(t *testing.T, _ *fakeCodeRunner, got tools.RunMarkovGoOutput) {
				require.Len(t, got.Verdicts, 1)
				require.Equal(t, verify.StatusFail, got.Verdicts[0].Status)
			},
		},
		{
			name: "MUST report Verified false on blocking rule violation",
			setupRunner: func(run *fakeCodeRunner) {
				run.runFn = func(ctx context.Context, req sandbox.RunRequest) (*sandbox.RunResult, error) {
					return &sandbox.RunResult{
						ExitCode: 0,
						RuleViolations: []sandbox.RuleViolation{
							{RuleID: sandbox.RuleNoRawLaTeXInGoDoc, Severity: sandbox.SeverityError, Line: 3, Message: "raw LaTeX"},
						},
						Verified: false,
					}, nil
				}
			},
			in: tools.RunMarkovGoInput{
				Code: "package main\n// \\frac{1}{2}\nfunc main() {}\n",
			},
			wantVerified: false,
			assertSideEffects: func(t *testing.T, _ *fakeCodeRunner, got tools.RunMarkovGoOutput) {
				require.Len(t, got.RuleViolations, 1)
				require.Equal(t, sandbox.SeverityError, got.RuleViolations[0].Severity)
			},
		},
		{
			name: "MUST return policy error cleanly when sandbox rejects disallowed import",
			setupRunner: func(run *fakeCodeRunner) {
				run.runFn = func(ctx context.Context, req sandbox.RunRequest) (*sandbox.RunResult, error) {
					return nil, sandbox.ErrDisallowedImport
				}
			},
			in: tools.RunMarkovGoInput{
				Code: "package main\nimport \"os/exec\"\nfunc main() {}\n",
			},
			wantErr: sandbox.ErrDisallowedImport,
		},
		{
			name: "MUST return timeout error cleanly while preserving partial output",
			setupRunner: func(run *fakeCodeRunner) {
				run.runFn = func(ctx context.Context, req sandbox.RunRequest) (*sandbox.RunResult, error) {
					return &sandbox.RunResult{
						ExitCode: -1,
						Stdout:   "partial",
						Duration: 2 * time.Second,
					}, sandbox.ErrTimeout
				}
			},
			in: tools.RunMarkovGoInput{
				Code: "package main\nfunc main() { for {} }\n",
			},
			wantErr: sandbox.ErrTimeout,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reader := &fakeGraphReader{}
			runner := &fakeCodeRunner{}
			if tc.setupReader != nil {
				tc.setupReader(reader)
			}
			if tc.setupRunner != nil {
				tc.setupRunner(runner)
			}
			svc, err := tools.NewService(reader, runner)
			require.NoError(t, err)

			got, err := svc.RunMarkovGo(context.Background(), tc.in)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantVerified, got.Verified)
			if tc.assertSideEffects != nil {
				tc.assertSideEffects(t, runner, got)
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

func TestService_EndToEndRealRelateAndSandbox(t *testing.T) {
	markovDir := realMarkovDir(t)
	store := openRealRelateStore(t, markovDir)

	runner, err := sandbox.NewRunner(sandbox.Config{
		MarkovDir: markovDir,
	})
	require.NoError(t, err)

	svc, err := tools.NewService(store, runner)
	require.NoError(t, err)

	ctx := context.Background()

	// 1. TraverseMathGraph: discover via anti-term and fetch exact symbol detail.
	discOut, err := svc.TraverseMathGraph(ctx, tools.TraverseInput{
		Query: "SteadyState",
		Limit: 10,
	})
	require.NoError(t, err)
	require.Equal(t, tools.IntentDiscover, discOut.Intent)
	require.NotEmpty(t, discOut.Operators)
	require.NotEmpty(t, discOut.Knowledge)

	detailOut, err := svc.TraverseMathGraph(ctx, tools.TraverseInput{
		Intent: tools.IntentSymbolDetail,
		Symbol: "reduce.Lump",
	})
	require.NoError(t, err)
	require.NotNil(t, detailOut.Operator)
	require.Equal(t, "reduce.Lump", detailOut.Operator.QualifiedName)
	require.NotEmpty(t, detailOut.Operator.Invariants)

	// 2. CheckInvariants: assemble contracts and governing rules for target symbols.
	invOut, err := svc.CheckInvariants(ctx, tools.CheckInvariantsInput{
		Symbols:  []string{"markov.NewKernel", "reduce.IsStronglyLumpable", "reduce.Lump", "solve.Stationary"},
		Scope:    "fallible_boundary",
		Modality: "MUST",
	})
	require.NoError(t, err)
	require.Len(t, invOut.Contracts, 4)
	require.NotEmpty(t, invOut.Rules)
	require.NotEmpty(t, invOut.ShapeConstraints)

	// 3. RunMarkovGo: execute 4-state strongly lumpable + GTH stationary scenario.
	runOut, err := svc.RunMarkovGo(ctx, tools.RunMarkovGoInput{
		Code:              fourStateLumpableStationarySnippet(),
		Symbols:           []string{"markov.NewKernel", "reduce.IsStronglyLumpable", "reduce.Lump", "solve.Stationary"},
		ClaimedInvariants: []string{"Stationary_Distribution_Projection"},
	})
	require.NoError(t, err)
	require.Equal(t, 0, runOut.ExitCode, "stderr: %s", runOut.Stderr)
	require.True(t, runOut.Verified, "verdicts: %+v, violations: %+v", runOut.Verdicts, runOut.RuleViolations)

	passByID := make(map[string]verify.InvariantStatus, len(runOut.Verdicts))
	passCount := 0
	for _, v := range runOut.Verdicts {
		passByID[v.InvariantID] = v.Status
		require.NotEqual(t, verify.StatusFail, v.Status, "invariant %s failed: %s", v.InvariantID, v.Message)
		require.NotEqual(t, verify.StatusMissingWitness, v.Status, "invariant %s missing witness: %s", v.InvariantID, v.Message)
		if v.Status == verify.StatusPass {
			passCount++
		}
	}
	require.GreaterOrEqual(t, passCount, 6)
	require.Equal(t, verify.StatusPass, passByID["urn:markov:inv:markov.NewKernel.Row_Stochasticity"])
	require.Equal(t, verify.StatusPass, passByID["urn:markov:inv:reduce.IsStronglyLumpable.Residual_Equivalence"])
	require.Equal(t, verify.StatusPass, passByID["urn:markov:inv:reduce.Lump.Multi_Step_Commutation"])
	require.Equal(t, verify.StatusPass, passByID["urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point"])
	require.Equal(t, verify.StatusPass, passByID["urn:markov:inv:solve.Stationary.Multi_Step_Invariance"])
	require.Equal(t, verify.StatusPass, passByID["Stationary_Distribution_Projection"])
}

func BenchmarkGraphTools(b *testing.B) {
	markovDir := realMarkovDir(b)
	store := openRealRelateStore(b, markovDir)

	runner, err := sandbox.NewRunner(sandbox.Config{
		MarkovDir: markovDir,
	})
	require.NoError(b, err)

	svc, err := tools.NewService(store, runner)
	require.NoError(b, err)

	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		detail, err := svc.TraverseMathGraph(ctx, tools.TraverseInput{
			Intent: tools.IntentSymbolDetail,
			Symbol: "reduce.Lump",
		})
		if err != nil {
			b.Fatal(err)
		}
		if detail.Operator == nil || detail.Operator.QualifiedName != "reduce.Lump" {
			b.Fatalf("unexpected operator: %+v", detail.Operator)
		}

		inv, err := svc.CheckInvariants(ctx, tools.CheckInvariantsInput{
			Symbols:  []string{"reduce.Lump", "solve.Stationary"},
			Scope:    "fallible_boundary",
			Modality: "MUST",
		})
		if err != nil {
			b.Fatal(err)
		}
		if len(inv.Contracts) != 2 || len(inv.Rules) == 0 {
			b.Fatalf("unexpected invariants output: contracts=%d rules=%d", len(inv.Contracts), len(inv.Rules))
		}
	}
}
