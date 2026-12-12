package opsbench

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpsWorldSizeAndIntegrity(t *testing.T) {
	w := BuildOpsWorld()
	require.Equal(t, 150, len(w.Nodes), "ops KG must contain 150 nodes (20 services + 60 modules + 40 sigs + 30 runbooks)")
	require.Len(t, w.Scenarios, 14)
	require.Len(t, w.ScenariosBySplit("train"), 8)
	require.Len(t, w.ScenariosBySplit("heldout"), 6)
	for _, sc := range w.Scenarios {
		_, ok := w.Nodes[sc.RootModuleURN]
		require.True(t, ok, "scenario %s root module %s must exist in KG", sc.ID, sc.RootModuleURN)
		_, ok = w.Nodes[sc.ErrorSignature]
		require.True(t, ok, "scenario %s error signature %s must exist in KG", sc.ID, sc.ErrorSignature)
	}
}

func TestOpsSession_SevenToolEndToEnd(t *testing.T) {
	w := BuildOpsWorld()
	q := &InMemoryGraphQuerier{World: w}
	sc := w.Scenarios[0] // inc-01: checkout-api -> inventory-svc -> inventory-db:config

	type testCase struct {
		name            string
		opts            SessionOptions
		wantSuccess     bool
		wantMinCalls    int
		wantFrictionErr bool
	}

	testCases := []testCase{
		{
			name:         "MUST complete end-to-end 7-tool incident workflow cleanly in Post-MVP mode",
			opts:         SessionOptions{ToolFriction: false},
			wantSuccess:  true,
			wantMinCalls: 8,
		},
		{
			name:            "MUST surface tool friction errors in Pre-MVP mode",
			opts:            SessionOptions{ToolFriction: true},
			wantSuccess:     false,
			wantMinCalls:    3,
			wantFrictionErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			sess, err := NewOpsSession("sess-1", sc, q, tc.opts)
			require.NoError(t, err)

			// 1. get_logs with time range
			logsRes, err := sess.GetLogs(
				sc.SymptomService,
				sc.WindowStart.Format(time.RFC3339),
				sc.WindowEnd.Format(time.RFC3339),
				"",
			)
			require.NoError(t, err)
			batchID := logsRes["log_batch_id"].(string)

			// 2. analyze_logs (drain-go mode)
			drainRes, err := sess.AnalyzeLogs(batchID, "drain", "", 0)
			if tc.wantFrictionErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			clusters := drainRes["clusters"].([]DrainCluster)
			require.NotEmpty(t, clusters)
			require.NotEmpty(t, clusters[0].TraceIDs)
			traceID := clusters[0].TraceIDs[0]

			// 2b. analyze_logs (time_bucket mode)
			bucketRes, err := sess.AnalyzeLogs(batchID, "time_bucket", "", 1)
			require.NoError(t, err)
			require.NotEmpty(t, bucketRes["buckets"])

			// 3. get_trace
			_, err = sess.GetTrace(traceID)
			require.NoError(t, err)

			// 4. analyze_trace -> returns root_service_urn (NOT module_urn; must query KG)
			trAnalysis, err := sess.AnalyzeTrace(traceID)
			require.NoError(t, err)
			rootSvcURN := trAnalysis["root_service_urn"].(string)
			require.Equal(t, "urn:ops:service:"+sc.RootService, rootSvcURN)

			// 4b. traverse_ops_graph -> discover owning module + safe config value from KG
			kgRes, err := sess.TraverseOpsGraph(rootSvcURN, 2)
			require.NoError(t, err)
			var rootMod, safeVal string
			for _, n := range kgRes["nodes"].([]GraphNode) {
				if n.URN == sc.RootModuleURN {
					rootMod = n.URN
					safeVal = n.Props["safe_value"]
				}
			}
			require.Equal(t, sc.RootModuleURN, rootMod)
			require.Equal(t, sc.ExpectedValue, safeVal)

			// 5. change_code_artifact
			diffRes, err := sess.ChangeCodeArtifact(rootMod, sc.ExpectedKey, safeVal)
			require.NoError(t, err)
			diffID := diffRes["diff_id"].(string)

			// 6. review_code_artifact
			revRes, err := sess.ReviewCodeArtifact(diffID)
			require.NoError(t, err)
			require.True(t, revRes["approved"].(bool))

			// 7. deploy_artifact
			depRes, err := sess.DeployArtifact(diffID, "prod")
			require.NoError(t, err)
			require.True(t, depRes["verified"].(bool))

			require.Equal(t, tc.wantSuccess, sess.Trajectory.Success)
			require.GreaterOrEqual(t, len(sess.Trajectory.Calls), tc.wantMinCalls)
		})
	}
}
