package selfimprove_test

import (
	"testing"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/selfimprove"
	"github.com/stretchr/testify/require"
)

func TestAnalyzeTrajectories(t *testing.T) {
	type testCase struct {
		name                   string
		trajectories           []provenance.SessionTrajectory
		target                 string
		topK                   int
		wantPrematureProtected bool
		wantMinTransitions     int
		wantSuggestionsEmpty   bool
		wantMinSuggestions     int
		wantWarningSubstr      string
	}

	sampleTrajectories := []provenance.SessionTrajectory{
		{
			SessionID: "sess-1",
			Success:   true,
			Calls: []provenance.ToolCallRecord{
				{
					ToolName:    "traverse_math_graph",
					Intent:      "discover",
					Status:      provenance.StatusCommitted,
					TouchedURNs: []string{"urn:markov:sym:solve.Stationary"},
					Duration:    10 * time.Millisecond,
				},
				{
					ToolName:    "traverse_math_graph",
					Intent:      "symbol_detail",
					Status:      provenance.StatusCommitted,
					TouchedURNs: []string{"urn:markov:sym:reduce.IsStronglyLumpable"},
					Duration:    12 * time.Millisecond,
				},
				{
					ToolName:    "check_invariants",
					Status:      provenance.StatusCommitted,
					TouchedURNs: []string{"urn:markov:sym:reduce.Lump"},
					Duration:    20 * time.Millisecond,
				},
				{
					ToolName:    "run_markov_go",
					Status:      provenance.StatusVerified,
					TouchedURNs: []string{"urn:markov:sym:reduce.Lump"},
					Duration:    100 * time.Millisecond,
				},
			},
		},
		{
			SessionID: "sess-2",
			Success:   true,
			Calls: []provenance.ToolCallRecord{
				{
					ToolName:    "traverse_math_graph",
					Intent:      "discover",
					Status:      provenance.StatusCommitted,
					TouchedURNs: []string{"urn:markov:sym:solve.Stationary"},
					Duration:    10 * time.Millisecond,
				},
				{
					ToolName:    "traverse_math_graph",
					Intent:      "symbol_detail",
					Status:      provenance.StatusCommitted,
					TouchedURNs: []string{"urn:markov:sym:reduce.IsStronglyLumpable"},
					Duration:    14 * time.Millisecond,
				},
				{
					ToolName:    "check_invariants",
					Status:      provenance.StatusCommitted,
					TouchedURNs: []string{"urn:markov:sym:reduce.Lump"},
					Duration:    20 * time.Millisecond,
				},
				{
					ToolName:    "run_markov_go",
					Status:      provenance.StatusVerified,
					TouchedURNs: []string{"urn:markov:sym:reduce.Lump"},
					Duration:    90 * time.Millisecond,
				},
			},
		},
		{
			SessionID: "sess-3",
			Success:   true,
			Calls: []provenance.ToolCallRecord{
				{
					ToolName:    "traverse_math_graph",
					Intent:      "discover",
					Status:      provenance.StatusCommitted,
					TouchedURNs: []string{"urn:markov:sym:solve.Stationary"},
					Duration:    12 * time.Millisecond,
				},
				{
					ToolName:    "traverse_math_graph",
					Intent:      "symbol_detail",
					Status:      provenance.StatusCommitted,
					TouchedURNs: []string{"urn:markov:sym:reduce.IsStronglyLumpable"},
					Duration:    18 * time.Millisecond,
				},
				{
					ToolName:    "check_invariants",
					Status:      provenance.StatusCommitted,
					TouchedURNs: []string{"urn:markov:sym:reduce.Lump"},
					Duration:    22 * time.Millisecond,
				},
				{
					ToolName:    "run_markov_go",
					Status:      provenance.StatusVerified,
					TouchedURNs: []string{"urn:markov:sym:reduce.Lump"},
					Duration:    110 * time.Millisecond,
				},
			},
		},
	}

	injectedTrajectories := append([]provenance.SessionTrajectory(nil), sampleTrajectories...)
	injectedTrajectories = append(injectedTrajectories, provenance.SessionTrajectory{
		SessionID: "sess-injection",
		Success:   true,
		Calls: []provenance.ToolCallRecord{
			{
				ToolName:    "run_markov_go",
				Status:      provenance.StatusVerified,
				TouchedURNs: []string{"x'}) DETACH DELETE (n) //", "solve.Stationary"},
			},
		},
	})

	failedBatch := []provenance.SessionTrajectory{
		{
			SessionID: "fail-1",
			Success:   false,
			Calls: []provenance.ToolCallRecord{
				{ToolName: "traverse_math_graph", Intent: "discover", Status: provenance.StatusCommitted},
				{ToolName: "run_markov_go", Status: provenance.StatusError, Error: "compile error"},
			},
		},
		{
			SessionID: "fail-2",
			Success:   false,
			Calls: []provenance.ToolCallRecord{
				{ToolName: "traverse_math_graph", Intent: "discover", Status: provenance.StatusCommitted},
				{ToolName: "run_markov_go", Status: provenance.StatusError, Error: "compile error"},
			},
		},
		sampleTrajectories[0],
	}

	testCases := []testCase{
		{
			name: "MUST suppress mutation suggestions when sample size is below premature optimization threshold",
			trajectories: []provenance.SessionTrajectory{
				sampleTrajectories[0],
			},
			target:                 selfimprove.DefaultTargetState,
			topK:                   3,
			wantPrematureProtected: true,
			wantMinTransitions:     4,
			wantSuggestionsEmpty:   true,
			wantWarningSubstr:      "premature optimization",
		},
		{
			name:                   "MUST compute baseline MFPT via markov/solve and emit parameterized Cypher suggestions",
			trajectories:           sampleTrajectories,
			target:                 selfimprove.DefaultTargetState,
			topK:                   5,
			wantPrematureProtected: false,
			wantMinTransitions:     10,
			wantMinSuggestions:     1,
		},
		{
			name:                   "MUST drop Cypher-injection and non-URN entity strings with warning",
			trajectories:           injectedTrajectories,
			target:                 selfimprove.DefaultTargetState,
			topK:                   5,
			wantPrematureProtected: false,
			wantMinTransitions:     11,
			wantMinSuggestions:     1,
			wantWarningSubstr:      "non-canonical or unsafe entity identifier",
		},
		{
			name:                   "MUST model incomplete sessions without fabricating 1-step transitions to verified",
			trajectories:           failedBatch,
			target:                 selfimprove.DefaultTargetState,
			topK:                   5,
			wantPrematureProtected: false,
			wantMinTransitions:     8,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := selfimprove.AnalyzeTrajectories(tc.trajectories, tc.target, tc.topK)
			require.NoError(t, err)
			require.NotNil(t, report)
			require.Equal(t, tc.wantPrematureProtected, report.PrematureOptProtected)
			require.GreaterOrEqual(t, report.TotalTransitions, tc.wantMinTransitions)
			require.Greater(t, report.BaselineMFPT, 0.0)

			if tc.wantSuggestionsEmpty {
				require.Empty(t, report.Suggestions)
			}
			if tc.wantMinSuggestions > 0 {
				require.GreaterOrEqual(t, len(report.Suggestions), tc.wantMinSuggestions)
				for _, s := range report.Suggestions {
					require.True(t, selfimprove.IsValidMarkovURN(s.FromEntity))
					require.True(t, selfimprove.IsValidMarkovURN(s.ToEntity))
					require.Contains(t, s.Cypher, "$from_id")
					require.Contains(t, s.Cypher, "$to_id")
					require.NotContains(t, s.Cypher, "DELETE")
					require.Equal(t, s.FromEntity, s.Params["from_id"])
					require.Equal(t, s.ToEntity, s.Params["to_id"])
					require.Greater(t, s.MFPTDelta, 0.0)
				}
			}
			if tc.wantWarningSubstr != "" {
				found := false
				for _, w := range report.Warnings {
					if containsSubstr(w, tc.wantWarningSubstr) {
						found = true
						break
					}
				}
				require.True(t, found, "expected warning containing %q in %v", tc.wantWarningSubstr, report.Warnings)
			}
		})
	}
}

func containsSubstr(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexString(s, sub) >= 0)
}

func indexString(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
