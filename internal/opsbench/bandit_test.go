package opsbench

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStrategyWeights_AdaptiveUpdate(t *testing.T) {
	type testCase struct {
		name    string
		init    *StrategyWeights
		updates []struct {
			arm  StrategyArm
			eval HeldOutEval
		}
		wantTopArm StrategyArm
	}

	testCases := []testCase{
		{
			name: "MUST start favoring improve_tools in Pre-MVP regime",
			init: NewPreMVPWeights(),
			updates: []struct {
				arm  StrategyArm
				eval HeldOutEval
			}{
				{
					arm: ArmImproveTools,
					eval: HeldOutEval{
						PassRateBefore: 0.40,
						PassRateAfter:  0.85,
						MFPTBefore:     30.0,
						MFPTAfter:      18.0,
					},
				},
			},
			wantTopArm: ArmImproveTools,
		},
		{
			name: "MUST shift 50/50 Post-MVP weights toward improve_graph when graph yields larger held-out MFPT drop",
			init: NewPostMVPWeights(false),
			updates: []struct {
				arm  StrategyArm
				eval HeldOutEval
			}{
				{
					arm: ArmImproveGraph,
					eval: HeldOutEval{
						PassRateBefore: 0.83,
						PassRateAfter:  0.83,
						MFPTBefore:     14.0,
						MFPTAfter:      9.5,
					},
				},
				{
					arm: ArmImproveTools,
					eval: HeldOutEval{
						PassRateBefore: 0.83,
						PassRateAfter:  0.83,
						MFPTBefore:     14.0,
						MFPTAfter:      13.0,
					},
				},
			},
			wantTopArm: ArmImproveGraph,
		},
		{
			name: "MUST shift 50/50 Post-MVP weights toward improve_tools if tool batching beats graph",
			init: NewPostMVPWeights(true),
			updates: []struct {
				arm  StrategyArm
				eval HeldOutEval
			}{
				{
					arm: ArmImproveGraph,
					eval: HeldOutEval{
						PassRateBefore: 0.83,
						PassRateAfter:  0.83,
						MFPTBefore:     14.0,
						MFPTAfter:      13.5,
					},
				},
				{
					arm: ArmImproveTools,
					eval: HeldOutEval{
						PassRateBefore: 0.83,
						PassRateAfter:  1.00,
						MFPTBefore:     14.0,
						MFPTAfter:      9.0,
					},
				},
			},
			wantTopArm: ArmImproveTools,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			for _, u := range tc.updates {
				tc.init.Update(u.arm, u.eval)
			}
			ranked := tc.init.RankedArms()
			require.NotEmpty(t, ranked)
			require.Equal(t, tc.wantTopArm, ranked[0])
		})
	}
}
