package hypotree

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExportOverlayGraph(t *testing.T) {
	type testCase struct {
		name         string
		jsonPath     string
		format       GraphFormat
		wantMinNodes int
		wantContains string
	}

	testCases := []testCase{
		{
			name:         "MUST render standalone D3 HTML for Scale 3 RH telemetry",
			jsonPath:     "../../experiments/lean-rh-evolution/results/scale3_rh_run.json",
			format:       FormatHTML,
			wantMinNodes: 5,
			wantContains: "d3.forceSimulation",
		},
		{
			name:         "MUST render valid D3 JSON for Scale 3 RH telemetry",
			jsonPath:     "../../experiments/lean-rh-evolution/results/scale3_rh_run.json",
			format:       FormatD3JSON,
			wantMinNodes: 5,
			wantContains: `"stashed_overlay"`,
		},
		{
			name:         "MUST render Mermaid flowchart for Scale 2 Mathlib telemetry",
			jsonPath:     "../../experiments/lean-rh-evolution/results/scale2_iter2_run.json",
			format:       FormatMermaid,
			wantMinNodes: 5,
			wantContains: "flowchart TD",
		},
		{
			name:         "MUST render Graphviz DOT digraph for Scale 1 Core telemetry",
			jsonPath:     "../../experiments/lean-rh-evolution/results/phase3_iter3_run.json",
			format:       FormatDOT,
			wantMinNodes: 5,
			wantContains: "digraph OverlayTopology",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(tc.jsonPath)
			require.NoError(t, err)

			out, err := ExportOverlayGraph(ExportGraphRequest{
				TelemetryJSON: raw,
				Format:        tc.format,
				Title:         "Test Overlay Topology",
			})
			require.NoError(t, err)
			require.Contains(t, string(out), tc.wantContains)
		})
	}
}
