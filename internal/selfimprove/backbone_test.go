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
