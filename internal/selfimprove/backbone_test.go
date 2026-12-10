package selfimprove

import (
	"testing"

	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stretchr/testify/require"
)

func TestAnalyzeBackboneSpoke(t *testing.T) {
	type testCase struct {
		name              string
		trajectories      []provenance.SessionTrajectory
		backboneSet       []string
		wantErr           bool
		wantMinSpokeDwell float64
		wantMaxSpokeDwell float64
		wantBackboneCount int
		wantSpokeCount    int
	}

	testCases := []testCase{
		{
			name:         "MUST error on empty trajectories",
			trajectories: nil,
			wantErr:      true,
		},
		{
			name: "MUST compute Schur trace and higher dwell time on deep spoke loop",
			trajectories: []provenance.SessionTrajectory{
				{
					SessionID: "loop-1",
					Success:   true,
					Calls: []provenance.ToolCallRecord{
						{ToolName: "activate_skill", Status: provenance.StatusRead},
						{ToolName: "run_shell_command", Status: provenance.StatusError},
						{ToolName: "run_shell_command", Status: provenance.StatusError},
						{ToolName: "run_shell_command", Status: provenance.StatusCommitted},
						{ToolName: "run_shell_command", Status: provenance.StatusCommitted},
					},
				},
				{
					SessionID: "loop-2",
					Success:   true,
					Calls: []provenance.ToolCallRecord{
						{ToolName: "activate_skill", Status: provenance.StatusRead},
						{ToolName: "run_shell_command", Status: provenance.StatusError},
						{ToolName: "run_shell_command", Status: provenance.StatusCommitted},
					},
				},
			},
			wantMinSpokeDwell: 1.5,
			wantMaxSpokeDwell: 15.0,
			wantBackboneCount: 2,
			wantSpokeCount:    2,
		},
		{
			name: "MUST return zero dwell when all states are in backbone",
			trajectories: []provenance.SessionTrajectory{
				{
					SessionID: "hub-only",
					Success:   true,
					Calls: []provenance.ToolCallRecord{
						{ToolName: "activate_skill", Status: provenance.StatusRead},
					},
				},
			},
			wantMinSpokeDwell: 0.0,
			wantMaxSpokeDwell: 0.0,
			wantBackboneCount: 2,
			wantSpokeCount:    0,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := AnalyzeBackboneSpoke(tc.trajectories, tc.backboneSet)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, got.BackboneStates, tc.wantBackboneCount)
			require.Len(t, got.SpokeStates, tc.wantSpokeCount)
			require.GreaterOrEqual(t, got.MeanSpokeDwell, tc.wantMinSpokeDwell)
			require.LessOrEqual(t, got.MeanSpokeDwell, tc.wantMaxSpokeDwell)
		})
	}
}

func TestRecommendStrategiesFromBackbone(t *testing.T) {
	type testCase struct {
		name               string
		report             *BackboneReport
		wantStrategies     []ImprovementStrategy
		wantTopStrategy    ImprovementStrategy
		wantMinSuggestions int
	}

	testCases := []testCase{
		{
			name:               "nil report returns empty slice",
			report:             nil,
			wantMinSuggestions: 0,
		},
		{
			name: "MUST prioritize suggest_tool when error spoke retention exceeds 0.90",
			report: &BackboneReport{
				BackboneMFPT:   7.30,
				MeanSpokeDwell: 6.61,
				TopSpokeHotspots: []SpokeHotspot{
					{State: "write_file:error", ExpectedDwell: 8.64, RetentionProb: 0.990},
					{State: "read_file", ExpectedDwell: 7.81, RetentionProb: 0.982},
				},
			},
			wantStrategies:     []ImprovementStrategy{StrategySuggestTool, StrategySuggestWorkflow, StrategySuggestGraph},
			wantTopStrategy:    StrategySuggestTool,
			wantMinSuggestions: 3,
		},
		{
			name: "MUST prioritize suggest_graph backbone contraction when spokes are clean but TraceMFPT is fragmented",
			report: &BackboneReport{
				BackboneMFPT:   7.30,
				MeanSpokeDwell: 6.10,
				TopSpokeHotspots: []SpokeHotspot{
					{State: "run_shell_command", ExpectedDwell: 6.10, RetentionProb: 0.80},
				},
			},
			wantStrategies:     []ImprovementStrategy{StrategySuggestGraph},
			wantTopStrategy:    StrategySuggestGraph,
			wantMinSuggestions: 1,
		},
		{
			name: "MUST emit suggest_workflow when discovery spoke retention exceeds 0.90 without error traps",
			report: &BackboneReport{
				BackboneMFPT:   4.20,
				MeanSpokeDwell: 7.40,
				TopSpokeHotspots: []SpokeHotspot{
					{State: "read_file", ExpectedDwell: 7.81, RetentionProb: 0.96},
				},
			},
			wantStrategies:     []ImprovementStrategy{StrategySuggestWorkflow},
			wantTopStrategy:    StrategySuggestWorkflow,
			wantMinSuggestions: 1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := RecommendStrategiesFromBackbone(tc.report)
			require.GreaterOrEqual(t, len(got), tc.wantMinSuggestions)
			if tc.wantMinSuggestions == 0 {
				require.Empty(t, got)
				return
			}
			require.Equal(t, tc.wantTopStrategy, got[0].Strategy)
			seen := make(map[ImprovementStrategy]bool, len(got))
			for _, imp := range got {
				seen[imp.Strategy] = true
			}
			for _, want := range tc.wantStrategies {
				require.True(t, seen[want], "expected strategy %q in %+v", want, got)
			}
		})
	}
}
