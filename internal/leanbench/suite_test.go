package leanbench

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCalibrationSuite(t *testing.T) {
	type testCase struct {
		name string

		wantTotal   int
		wantTrain   int
		wantHeldOut int
	}

	testCases := []testCase{
		{
			name:        "MUST provide 6 stratified theorems split 4 Train vs 2 Held-Out",
			wantTotal:   6,
			wantTrain:   4,
			wantHeldOut: 2,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			suite := CalibrationSuite()
			require.Len(t, suite, tc.wantTotal)
			train, held := 0, 0
			for _, th := range suite {
				require.NotEmpty(t, th.ID)
				require.NotEmpty(t, th.TheoremName)
				require.NotEmpty(t, th.Signature)
				require.NotEmpty(t, th.BaselineCode)
				switch th.Split {
				case "train":
					train++
				case "heldout":
					held++
				}
			}
			require.Equal(t, tc.wantTrain, train)
			require.Equal(t, tc.wantHeldOut, held)
		})
	}
}

func TestBootstrapCI(t *testing.T) {
	type testCase struct {
		name string

		samples []float64
		iters   int
		seed    int64

		wantMean float64
	}

	testCases := []testCase{
		{
			name:     "empty slice returns zeros",
			samples:  nil,
			iters:    100,
			seed:     42,
			wantMean: 0,
		},
		{
			name:     "MUST compute bounded 95% CI around sample mean",
			samples:  []float64{0.10, 0.20, 0.30, 0.40},
			iters:    500,
			seed:     42,
			wantMean: 0.25,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mean, lo, hi := BootstrapCI(tc.samples, tc.iters, tc.seed)
			require.InDelta(t, tc.wantMean, mean, 1e-9)
			require.LessOrEqual(t, lo, mean)
			require.GreaterOrEqual(t, hi, mean)
		})
	}
}
