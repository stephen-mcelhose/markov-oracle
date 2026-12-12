package leanbench

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSuiteByName(t *testing.T) {
	type testCase struct {
		name          string
		suiteName     string
		wantMinLength int
		wantFirstID   string
	}

	testCases := []testCase{
		{
			name:          "MUST return calibration suite by default or 'core'",
			suiteName:     "core",
			wantMinLength: 6,
			wantFirstID:   "C1",
		},
		{
			name:          "MUST return mathlib suite by 'mathlib' name",
			suiteName:     "mathlib",
			wantMinLength: 6,
			wantFirstID:   "M1",
		},
		{
			name:          "MUST load declarative suite JSON file directly",
			suiteName:     "../../experiments/lean-rh-evolution/suites/mathlib.json",
			wantMinLength: 6,
			wantFirstID:   "M1",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := SuiteByName(tc.suiteName)
			require.GreaterOrEqual(t, len(got), tc.wantMinLength)
			require.Equal(t, tc.wantFirstID, got[0].ID)
		})
	}
}
