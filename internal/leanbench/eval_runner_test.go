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
