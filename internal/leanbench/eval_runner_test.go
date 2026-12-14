package leanbench

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestShouldEarlyExit(t *testing.T) {
	type testCase struct {
		name           string
		baselineSize   int
		exprSize       int
		minBaseline    int
		minCompression float64
		want           bool
	}

	testCases := []testCase{
		{
			name:           "MUST NOT early-exit when baselineSize is non-positive",
			baselineSize:   0,
			exprSize:       100,
			minBaseline:    10000,
			minCompression: 0.85,
			want:           false,
		},
		{
			name:           "MUST NOT early-exit when exprSize inflates baseline (anti-aesop)",
			baselineSize:   158133,
			exprSize:       160000,
			minBaseline:    10000,
			minCompression: 0.85,
			want:           false,
		},
		{
			name:           "MUST NOT early-exit when exprSize equals baselineSize",
			baselineSize:   75767,
			exprSize:       75767,
			minBaseline:    10000,
			minCompression: 0.85,
			want:           false,
		},
		{
			name:           "MUST early-exit on any strict improvement when minCompression is 0 (legacy behavior)",
			baselineSize:   158133,
			exprSize:       67006,
			minBaseline:    10000,
			minCompression: 0,
			want:           true,
		},
		{
			name:           "MUST early-exit on small core baselines below minBaseline threshold",
			baselineSize:   2712,
			exprSize:       2000,
			minBaseline:    10000,
			minCompression: 0.85,
			want:           true,
		},
		{
			name:           "MUST NOT early-exit on M4 linarith plateau (57.6% < 85%)",
			baselineSize:   158133,
			exprSize:       67006,
			minBaseline:    10000,
			minCompression: 0.85,
			want:           false,
		},
		{
			name:           "MUST NOT early-exit on M6 linarith plateau (10.5% < 85%)",
			baselineSize:   75767,
			exprSize:       67842,
			minBaseline:    10000,
			minCompression: 0.85,
			want:           false,
		},
		{
			name:           "MUST early-exit at exact 85.0% compression boundary",
			baselineSize:   100000,
			exprSize:       15000,
			minBaseline:    10000,
			minCompression: 0.85,
			want:           true,
		},
		{
			name:           "MUST early-exit on M4 targeted lemma proof (98.8% >= 85%)",
			baselineSize:   158133,
			exprSize:       1975,
			minBaseline:    10000,
			minCompression: 0.85,
			want:           true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := ShouldEarlyExit(tc.baselineSize, tc.exprSize, tc.minBaseline, tc.minCompression)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestIsParetoImprovement(t *testing.T) {
	type testCase struct {
		name     string
		baseExpr int
		candExpr int
		baseHB   int
		candHB   int
		want     bool
	}

	testCases := []testCase{
		{
			name:     "MUST reject when Expr.size drops but heartbeats regress (PR #18318 Colength case)",
			baseExpr: 2513,
			candExpr: 1939,
			baseHB:   186893,
			candHB:   201130,
			want:     false,
		},
		{
			name:     "MUST reject when Expr.size is flat and heartbeats regress (PR #18320 Main case)",
			baseExpr: 3333,
			candExpr: 3333,
			baseHB:   112723,
			candHB:   113342,
			want:     false,
		},
		{
			name:     "MUST reject when both Expr.size and heartbeats are unchanged",
			baseExpr: 3333,
			candExpr: 3333,
			baseHB:   112723,
			candHB:   112723,
			want:     false,
		},
		{
			name:     "MUST accept when Expr.size drops and heartbeats are unchanged",
			baseExpr: 2513,
			candExpr: 1939,
			baseHB:   186893,
			candHB:   186893,
			want:     true,
		},
		{
			name:     "MUST accept when Expr.size is unchanged and heartbeats drop",
			baseExpr: 3333,
			candExpr: 3333,
			baseHB:   200000,
			candHB:   120000,
			want:     true,
		},
		{
			name:     "MUST accept strict Pareto win when both Expr.size and heartbeats drop",
			baseExpr: 15000,
			candExpr: 6000,
			baseHB:   450000,
			candHB:   210000,
			want:     true,
		},
		{
			name:     "MUST gate on Expr.size only when baseHB is 0 (legacy unmeasured baseline)",
			baseExpr: 2513,
			candExpr: 1939,
			baseHB:   0,
			candHB:   0,
			want:     true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := IsParetoImprovement(tc.baseExpr, tc.candExpr, tc.baseHB, tc.candHB)
			require.Equal(t, tc.want, got)
		})
	}
}
