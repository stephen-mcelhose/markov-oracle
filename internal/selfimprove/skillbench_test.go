package selfimprove

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stretchr/testify/require"
)

func TestAnalyzeTrajectories_SkillBenchSupport(t *testing.T) {
	type testCase struct {
		name string

		opts                 AnalyzeOptions
		detectSoftErrors     bool
		wantErrorStateExists bool
		wantSkillWarning     bool
	}

	testCases := []testCase{
		{
			name: "MUST split generic tool error states and accept skillbench URNs when configured",
			opts: AnalyzeOptions{
				TargetState:     "terminal:pass",
				MinTrajectories: 3,
				URNPattern:      SkillBenchURNPattern,
			},
			detectSoftErrors:     true,
			wantErrorStateExists: true,
			wantSkillWarning:     false,
		},
		{
			name: "MUST omit run_shell_command:error when soft-error detection is disabled",
			opts: AnalyzeOptions{
				TargetState:     "terminal:pass",
				MinTrajectories: 3,
				URNPattern:      SkillBenchURNPattern,
			},
			detectSoftErrors:     false,
			wantErrorStateExists: false,
			wantSkillWarning:     false,
		},
		{
			name: "MUST reject skillbench URNs by default when URNPattern is nil",
			opts: AnalyzeOptions{
				TargetState:     "terminal:pass",
				MinTrajectories: 3,
			},
			detectSoftErrors:     true,
			wantErrorStateExists: true,
			wantSkillWarning:     true,
		},
	}

	fixtureRoot := filepath.Join("..", "provenance", "testdata", "skillbench", "cells")

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			trials, err := provenance.LoadSkillBenchRun(fixtureRoot, provenance.SkillBenchParseOptions{
				DetectSoftErrors: tc.detectSoftErrors,
			})
			require.NoError(t, err)
			require.Len(t, trials, 3)

			trajs := make([]provenance.SessionTrajectory, 0, len(trials))
			for _, tr := range trials {
				trajs = append(trajs, tr.Trajectory)
			}

			report, err := AnalyzeTrajectoriesWithOptions(trajs, tc.opts)
			require.NoError(t, err)
			require.Equal(t, 3, report.TrajectoryCount)
			require.Positive(t, report.BaselineMFPT)
			require.GreaterOrEqual(t, report.EntropyRateBits, 0.0)
			require.True(t, slices.Contains(report.States, "write_file:error"))
			require.Equal(t, tc.wantErrorStateExists, slices.Contains(report.States, "run_shell_command:error"))

			hasRejectedURNWarning := false
			for _, w := range report.Warnings {
				if len(w) > 0 && slices.Contains([]bool{true}, containsSubstring(w, "Ignored")) {
					hasRejectedURNWarning = true
				}
			}
			require.Equal(t, tc.wantSkillWarning, hasRejectedURNWarning)
		})
	}
}

func containsSubstring(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
