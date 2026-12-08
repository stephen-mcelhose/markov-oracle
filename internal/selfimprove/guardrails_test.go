package selfimprove_test

import (
	"fmt"
	"testing"

	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/selfimprove"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func makeVerifiedTrajectory(id string, urns ...string) provenance.SessionTrajectory {
	calls := make([]provenance.ToolCallRecord, 0, len(urns)+1)
	for i, u := range urns {
		calls = append(calls, provenance.ToolCallRecord{
			SessionID:   id,
			Seq:         i + 1,
			ToolName:    "traverse_math_graph",
			Intent:      "discover",
			Status:      provenance.StatusCommitted,
			TouchedURNs: []string{u},
		})
	}
	calls = append(calls, provenance.ToolCallRecord{
		SessionID:   id,
		Seq:         len(urns) + 1,
		ToolName:    "run_markov_go",
		Status:      provenance.StatusVerified,
		TouchedURNs: urns[len(urns)-1:],
	})
	return provenance.SessionTrajectory{
		SessionID: id,
		Success:   true,
		Calls:     calls,
	}
}

func TestAnalyzeTrajectoriesWithOptions_Guardrails(t *testing.T) {
	var tenConsistent []provenance.SessionTrajectory
	for i := 0; i < 10; i++ {
		tenConsistent = append(tenConsistent, makeVerifiedTrajectory(
			fmt.Sprintf("s-%d", i),
			"urn:markov:sym:solve.Stationary",
			"urn:markov:sym:reduce.IsStronglyLumpable",
			"urn:markov:sym:reduce.Lump",
		))
	}

	type testCase struct {
		name               string
		trajectories       []provenance.SessionTrajectory
		opts               selfimprove.AnalyzeOptions
		wantInsufficient   bool
		wantMaxOutDegree   int
		wantMinSuggestions int
		wantMinPrunes      int
	}

	strict := selfimprove.StrictAnalyzeOptions()
	strictWithBudget1 := selfimprove.StrictAnalyzeOptions()
	strictWithBudget1.MaxShortcutsPerNode = 1
	strictWithPrune := selfimprove.StrictAnalyzeOptions()
	strictWithPrune.ExistingShortcuts = []selfimprove.ExistingShortcut{
		{
			FromEntity: "urn:markov:sym:markov.NewKernel",
			ToEntity:   "urn:markov:sym:control.ValueIteration",
			Weight:     1.0,
		},
	}

	testCases := []testCase{
		{
			name:             "MUST set insufficient_sample_size and emit zero suggestions below strict N_min=10",
			trajectories:     tenConsistent[:9],
			opts:             strict,
			wantInsufficient: true,
		},
		{
			name:               "MUST emit guarded suggestions at strict N_min=10 with low variance",
			trajectories:       tenConsistent,
			opts:               strict,
			wantInsufficient:   false,
			wantMaxOutDegree:   2,
			wantMinSuggestions: 1,
		},
		{
			name:               "MUST enforce per-node out-degree budget of 1 shortcut per source entity",
			trajectories:       tenConsistent,
			opts:               strictWithBudget1,
			wantInsufficient:   false,
			wantMaxOutDegree:   1,
			wantMinSuggestions: 1,
		},
		{
			name:               "MUST emit advisory prune suggestion for decayed optimizer shortcut with zero traversals",
			trajectories:       tenConsistent,
			opts:               strictWithPrune,
			wantInsufficient:   false,
			wantMaxOutDegree:   2,
			wantMinSuggestions: 1,
			wantMinPrunes:      1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := selfimprove.AnalyzeTrajectoriesWithOptions(tc.trajectories, tc.opts)
			require.NoError(t, err)
			require.Equal(t, tc.wantInsufficient, report.InsufficientSampleSize)
			require.Equal(t, tc.wantInsufficient, report.PrematureOptProtected)

			if tc.wantInsufficient {
				require.Empty(t, report.Suggestions)
				return
			}
			require.GreaterOrEqual(t, len(report.Suggestions), tc.wantMinSuggestions)
			require.GreaterOrEqual(t, len(report.PruneSuggestions), tc.wantMinPrunes)

			outDeg := make(map[string]int)
			for _, s := range report.Suggestions {
				outDeg[s.FromEntity]++
				require.LessOrEqual(t, outDeg[s.FromEntity], tc.wantMaxOutDegree)
				require.True(t, selfimprove.IsValidMarkovURN(s.FromEntity))
				require.True(t, selfimprove.IsValidMarkovURN(s.ToEntity))
			}
		})
	}
}

func TestProperty_PrematureOptGateAlwaysHolds(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		nMin := rapid.IntRange(2, 15).Draw(t, "nMin")
		count := rapid.IntRange(0, nMin-1).Draw(t, "count")
		budget := rapid.IntRange(1, 3).Draw(t, "budget")

		trajs := make([]provenance.SessionTrajectory, 0, count)
		for i := 0; i < count; i++ {
			trajs = append(trajs, makeVerifiedTrajectory(
				fmt.Sprintf("rapid-%d", i),
				"urn:markov:sym:solve.Stationary",
				"urn:markov:sym:reduce.Lump",
			))
		}

		opts := selfimprove.StrictAnalyzeOptions()
		opts.MinTrajectories = nMin
		opts.MaxShortcutsPerNode = budget

		report, err := selfimprove.AnalyzeTrajectoriesWithOptions(trajs, opts)
		require.NoError(t, err)
		require.True(t, report.InsufficientSampleSize)
		require.True(t, report.PrematureOptProtected)
		require.Empty(t, report.Suggestions)
	})
}

func TestImprovementStrategies_FourWayScoringAndDominance(t *testing.T) {
	type testCase struct {
		name                 string
		trajectories         []provenance.SessionTrajectory
		opts                 selfimprove.AnalyzeOptions
		wantDominantStrategy selfimprove.ImprovementStrategy
		wantMinStrategies    int
		checkScores          func(t *testing.T, report *selfimprove.OptimizationReport)
	}

	// 1. Friction run: high compile & disallowed import errors
	frictionTrajs := []provenance.SessionTrajectory{
		{
			SessionID: "err-1",
			Success:   false,
			Calls: []provenance.ToolCallRecord{
				{ToolName: "traverse_math_graph", Intent: "discover", Status: provenance.StatusCommitted},
				{ToolName: "run_markov_go", Status: provenance.StatusError, Error: "disallowed import: \"log\""},
				{ToolName: "run_markov_go", Status: provenance.StatusError, Error: "sandbox exited with code 1"},
			},
		},
		{
			SessionID: "err-2",
			Success:   false,
			Calls: []provenance.ToolCallRecord{
				{ToolName: "traverse_math_graph", Intent: "discover", Status: provenance.StatusCommitted},
				{ToolName: "run_markov_go", Status: provenance.StatusError, Error: "syntax error: undefined symbol"},
			},
		},
		makeVerifiedTrajectory("clean-1", "urn:markov:sym:solve.Stationary", "urn:markov:sym:reduce.Lump"),
	}

	// 2. Mature run: 12 verified sessions with 0 compile errors
	var matureTrajs []provenance.SessionTrajectory
	for i := 0; i < 12; i++ {
		matureTrajs = append(matureTrajs, makeVerifiedTrajectory(
			fmt.Sprintf("mature-%d", i),
			"urn:markov:sym:solve.Stationary",
			"urn:markov:sym:reduce.IsStronglyLumpable",
			"urn:markov:sym:reduce.Lump",
		))
	}

	testCases := []testCase{
		{
			name:                 "MUST score and rank tool and prompt improvements when error friction is high",
			trajectories:         frictionTrajs,
			opts:                 selfimprove.DefaultAnalyzeOptions(),
			wantDominantStrategy: selfimprove.StrategySuggestTool,
			wantMinStrategies:    2,
			checkScores: func(t *testing.T, r *selfimprove.OptimizationReport) {
				require.NotEmpty(t, r.RankedImprovements)
				sawTool := false
				sawPrompt := false
				for _, imp := range r.RankedImprovements {
					require.Greater(t, imp.Score, 0.0)
					require.LessOrEqual(t, imp.Score, 1.0)
					if imp.Strategy == selfimprove.StrategySuggestTool {
						sawTool = true
					}
					if imp.Strategy == selfimprove.StrategySuggestPrompt {
						sawPrompt = true
					}
				}
				require.True(t, sawTool, "expected at least one suggest_tool recommendation")
				require.True(t, sawPrompt, "expected at least one suggest_prompt recommendation")
			},
		},
		{
			name:                 "MUST establish graph change as dominant strategy when execution friction is low and N is mature",
			trajectories:         matureTrajs,
			opts:                 selfimprove.StrictAnalyzeOptions(),
			wantDominantStrategy: selfimprove.StrategySuggestGraph,
			wantMinStrategies:    2,
			checkScores: func(t *testing.T, r *selfimprove.OptimizationReport) {
				require.NotEmpty(t, r.RankedImprovements)
				top := r.RankedImprovements[0]
				require.Equal(t, selfimprove.StrategySuggestGraph, top.Strategy)
				require.Greater(t, top.Score, 0.0)
				require.Greater(t, r.StrategyBreakdown[string(selfimprove.StrategySuggestGraph)], 0)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := selfimprove.AnalyzeTrajectoriesWithOptions(tc.trajectories, tc.opts)
			require.NoError(t, err)
			require.NotNil(t, report)
			require.Equal(t, tc.wantDominantStrategy, report.DominantStrategy)
			require.GreaterOrEqual(t, len(report.StrategyBreakdown), tc.wantMinStrategies)
			tc.checkScores(t, report)
		})
	}
}

func TestImprovementStrategyValid(t *testing.T) {
	type testCase struct {
		name     string
		strategy selfimprove.ImprovementStrategy
		want     bool
	}

	testCases := []testCase{
		{name: "suggest_tool is valid", strategy: selfimprove.StrategySuggestTool, want: true},
		{name: "suggest_prompt is valid", strategy: selfimprove.StrategySuggestPrompt, want: true},
		{name: "suggest_workflow is valid", strategy: selfimprove.StrategySuggestWorkflow, want: true},
		{name: "suggest_graph is valid", strategy: selfimprove.StrategySuggestGraph, want: true},
		{name: "MUST reject unknown strategy", strategy: selfimprove.ImprovementStrategy("unknown"), want: false},
		{name: "MUST reject empty strategy", strategy: "", want: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, tc.strategy.Valid())
		})
	}
}
