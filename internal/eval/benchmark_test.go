package eval

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEval_Benchmark100DatasetInvariants(t *testing.T) {
	datasetPath := filepath.Join("..", "..", "evals", "benchmark_100.json")

	ds, err := LoadDataset(datasetPath)
	require.NoError(t, err)
	require.Equal(t, "1.0.0", ds.SchemaVersion)
	require.Equal(t, "markov-oracle-benchmark-100", ds.DatasetID)
	require.Len(t, ds.Samples, 100)

	cases, err := LoadLiveCases(datasetPath)
	require.NoError(t, err)
	require.Len(t, cases, 100)

	diffCounts := map[string]int{}
	multiStepCounts := map[string]int{}
	splitByDiff := map[string]map[string]int{
		"simple": {"train": 0, "holdout": 0},
		"medium": {"train": 0, "holdout": 0},
		"hard":   {"train": 0, "holdout": 0},
	}

	for _, s := range ds.Samples {
		d := s.Metadata.Difficulty
		diffCounts[d]++
		splitByDiff[d][s.Metadata.Split]++
		if s.Metadata.IsMultiStep {
			multiStepCounts[d]++
		}
		if s.Target.RequireCodeVerified {
			require.NotNil(t, s.Target.Witness, "code-verified sample %s MUST carry ground-truth witness", s.ID)
		}
	}

	type testCase struct {
		name string
		got  int
		want int
		min  bool
	}

	testCases := []testCase{
		{name: "MUST contain exactly 50 simple questions", got: diffCounts["simple"], want: 50},
		{name: "MUST contain exactly 30 medium questions", got: diffCounts["medium"], want: 30},
		{name: "MUST contain exactly 20 hard questions", got: diffCounts["hard"], want: 20},
		{name: "MUST contain at least 5 multi-step simple questions", got: multiStepCounts["simple"], want: 5, min: true},
		{name: "MUST contain at least 3 multi-step medium questions", got: multiStepCounts["medium"], want: 3, min: true},
		{name: "MUST contain at least 2 multi-step hard questions", got: multiStepCounts["hard"], want: 2, min: true},
		{name: "MUST allocate 40 train and 10 holdout simple questions", got: splitByDiff["simple"]["holdout"], want: 10},
		{name: "MUST allocate 24 train and 6 holdout medium questions", got: splitByDiff["medium"]["holdout"], want: 6},
		{name: "MUST allocate 16 train and 4 holdout hard questions", got: splitByDiff["hard"]["holdout"], want: 4},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.min {
				require.GreaterOrEqual(t, tc.got, tc.want)
				return
			}
			require.Equal(t, tc.want, tc.got)
		})
	}
}

func TestEval_FilterCases(t *testing.T) {
	datasetPath := filepath.Join("..", "..", "evals", "benchmark_100.json")
	cases, err := LoadLiveCases(datasetPath)
	require.NoError(t, err)

	type testCase struct {
		name       string
		difficulty string
		split      string
		wantCount  int
	}

	testCases := []testCase{
		{name: "MUST return all 100 cases for all difficulty and all splits", difficulty: "all", split: "all", wantCount: 100},
		{name: "MUST return 50 cases for simple difficulty", difficulty: "simple", split: "", wantCount: 50},
		{name: "MUST return 30 cases for medium difficulty", difficulty: "medium", split: "", wantCount: 30},
		{name: "MUST return 20 cases for hard difficulty", difficulty: "hard", split: "", wantCount: 20},
		{name: "MUST return 80 cases for train split", difficulty: "all", split: "train", wantCount: 80},
		{name: "MUST return 20 cases for holdout split", difficulty: "all", split: "holdout", wantCount: 20},
		{name: "MUST return 4 cases for hard holdout intersection", difficulty: "hard", split: "holdout", wantCount: 4},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := FilterCases(cases, tc.difficulty, tc.split)
			require.Len(t, got, tc.wantCount)
		})
	}
}

func TestEval_ExtendedWitnessAndBaselineGrading(t *testing.T) {
	type testCase struct {
		name         string
		liveCase     LiveCase
		trace        []ToolTraceEvent
		finalAnswer  string
		baselineMode bool
		wantPassed   bool
		wantWitness  bool
	}

	testCases := []testCase{
		{
			name: "MUST extract and match scalar witness from run_markov_go stdout delimiters",
			liveCase: LiveCase{
				ID:                       "hard_reducible_01",
				RequireCodeVerified:      true,
				RequiredSymbols:          []string{"solve.ClassifyStates"},
				RequiredAnswerSubstrings: []string{"ErrSingularOperator"},
				ForbiddenAntiTerms:       []string{"Component"},
				ExpectedWitness: &WitnessMatcher{
					ExpectedScalar: new(2.0),
					Tolerance:      1e-6,
				},
			},
			trace: []ToolTraceEvent{
				{Name: "traverse_math_graph", Args: map[string]any{"symbol": "solve.ClassifyStates"}},
				{
					Name: "run_markov_go",
					Response: map[string]any{
						"verified": true,
						"stdout":   "MARKOV_WITNESS_BEGIN\n{\"scalar\": 2}\nMARKOV_WITNESS_END\n",
					},
				},
			},
			finalAnswer: "solve.ClassifyStates finds 2 closed classes so solve.Stationary returns ErrSingularOperator.",
			wantPassed:  true,
			wantWitness: true,
		},
		{
			name: "MUST match boolean and mfpt witnesses within tolerance",
			liveCase: LiveCase{
				ID:                  "med_mfpt_01",
				RequireCodeVerified: true,
				RequiredSymbols:     []string{"solve.MFPTToTarget"},
				ForbiddenAntiTerms:  []string{"HittingTime"},
				ExpectedWitness: &WitnessMatcher{
					ExpectedBoolean: new(true),
					ExpectedMFPT:    []float64{3.5, 2.5, 0.0},
					Tolerance:       1e-3,
				},
			},
			trace: []ToolTraceEvent{
				{Name: "traverse_math_graph", Args: map[string]any{"symbol": "solve.MFPTToTarget"}},
				{
					Name: "run_markov_go",
					Response: map[string]any{
						"verified": true,
						"witness": map[string]any{
							"boolean": true,
							"mfpt":    []float64{3.5001, 2.4999, 0.0},
						},
					},
				},
			},
			finalAnswer: "Computed with solve.MFPTToTarget.",
			wantPassed:  true,
			wantWitness: true,
		},
		{
			name: "MUST fail witness match when partition disagrees",
			liveCase: LiveCase{
				ID:                  "hard_ks_01",
				RequireCodeVerified: true,
				RequiredSymbols:     []string{"reduce.CoarsestPartition"},
				ForbiddenAntiTerms:  []string{"MinimalPartition"},
				ExpectedWitness: &WitnessMatcher{
					ExpectedPartition: [][]int{{0, 1}, {2, 3}},
				},
			},
			trace: []ToolTraceEvent{
				{Name: "traverse_math_graph", Args: map[string]any{"symbol": "reduce.CoarsestPartition"}},
				{
					Name: "run_markov_go",
					Response: map[string]any{
						"verified": true,
						"witness": map[string]any{
							"partition": [][]int{{0}, {1}, {2, 3}},
						},
					},
				},
			},
			finalAnswer: "Computed with reduce.CoarsestPartition.",
			wantPassed:  false,
			wantWitness: false,
		},
		{
			name: "MUST fail plain-LLM baseline when code verification is required",
			liveCase: LiveCase{
				ID:                  "simple_stationary_01",
				RequireCodeVerified: true,
				RequiredSymbols:     []string{"solve.Stationary"},
				ForbiddenAntiTerms:  []string{"SteadyState"},
				ExpectedWitness: &WitnessMatcher{
					ExpectedStationary: []float64{0.5714, 0.4286},
				},
			},
			finalAnswer:  "Using solve.Stationary the distribution is [0.5714, 0.4286].",
			baselineMode: true,
			wantPassed:   false,
			wantWitness:  false,
		},
		{
			name: "MUST pass plain-LLM baseline on non-code contract query when symbols and substrings match",
			liveCase: LiveCase{
				ID:                       "simple_contract_06",
				RequireCodeVerified:      false,
				RequiredSymbols:          []string{"solve.Stationary"},
				RequiredAnswerSubstrings: []string{"ErrSingularOperator"},
				ForbiddenAntiTerms:       []string{"SteadyState"},
			},
			finalAnswer:  "solve.Stationary returns ErrSingularOperator when there are multiple closed recurrent classes.",
			baselineMode: true,
			wantPassed:   true,
			wantWitness:  true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var g CaseGrade
			if tc.baselineMode {
				g = GradeBaselineAnswer(tc.liveCase, tc.finalAnswer, 10*time.Millisecond)
			} else {
				g = GradeTrajectory(tc.liveCase, tc.trace, tc.finalAnswer, 10*time.Millisecond)
			}
			require.Equal(t, tc.wantPassed, g.Passed)
			require.Equal(t, tc.wantWitness, g.WitnessMatchOK)
		})
	}
}
