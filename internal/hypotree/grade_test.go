package hypotree

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDiagnoseRunTelemetry(t *testing.T) {
	type testCase struct {
		name          string
		jsonPath      string
		wantMinTrials int
		wantFindings  int
	}

	testCases := []testCase{
		{
			name:          "MUST detect early-exit linarith plateaus in Scale 2 Run 1 telemetry",
			jsonPath:      "../../experiments/lean-rh-evolution/results/scale2_mathlib_run.json",
			wantMinTrials: 30,
			wantFindings:  1, // at least 1 early-exit plateau finding
		},
		{
			name:          "MUST diagnose Scale 2 Iter 2 telemetry cleanly with zero early-exit traps",
			jsonPath:      "../../experiments/lean-rh-evolution/results/scale2_iter2_run.json",
			wantMinTrials: 30,
			wantFindings:  0, // 0 early-exit plateau findings
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(tc.jsonPath)
			require.NoError(t, err)

			report, err := DiagnoseRunTelemetry(raw)
			require.NoError(t, err)
			require.GreaterOrEqual(t, report.TotalTrials, tc.wantMinTrials)
			if tc.wantFindings == 0 {
				require.Equal(t, 0, countKind(report.Findings, "early_exit_plateau"))
			} else {
				require.GreaterOrEqual(t, countKind(report.Findings, "early_exit_plateau"), tc.wantFindings)
			}
		})
	}
}

func TestGradeRunTelemetry(t *testing.T) {
	type testCase struct {
		name        string
		jsonPath    string
		nodeID      string
		wantH1Pass  bool
		wantVerdict Verdict
	}

	testCases := []testCase{
		{
			name:        "MUST grade Scale 2 Iter 2 with H1 strictly confirmed",
			jsonPath:    "../../experiments/lean-rh-evolution/results/scale2_iter2_run.json",
			nodeID:      "scale2-iter2",
			wantH1Pass:  true,
			wantVerdict: VerdictBranch, // H1 passed, H2 partial (20%)
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(tc.jsonPath)
			require.NoError(t, err)

			report, err := GradeRunTelemetry(GradeRequest{
				ResultJSON: raw,
				NodeID:     tc.nodeID,
			})
			require.NoError(t, err)
			require.Equal(t, tc.wantH1Pass, report.Checks[0].Passed)
			require.Contains(t, report.MarkdownScorecard, "Grade Scorecard — Node scale2-iter2")
		})
	}
}
