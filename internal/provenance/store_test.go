package provenance_test

import (
	"testing"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stretchr/testify/require"
)

func TestStore_RecordAndRetrieve(t *testing.T) {
	type testCase struct {
		name          string
		records       []provenance.ToolCallRecord
		wantTrajCount int
		wantSuccess   bool
		wantHistory   int
	}

	testCases := []testCase{
		{
			name: "MUST record calls and track trajectory status and touched nodes",
			records: []provenance.ToolCallRecord{
				{
					SessionID:   "sess-alpha",
					ToolName:    "traverse_math_graph",
					Intent:      "discover",
					Status:      provenance.StatusCommitted,
					TouchedURNs: []string{"urn:markov:sym:solve.Stationary"},
					Duration:    15 * time.Millisecond,
				},
				{
					SessionID:   "sess-alpha",
					ToolName:    "run_markov_go",
					Status:      provenance.StatusVerified,
					TouchedURNs: []string{"urn:markov:sym:solve.Stationary"},
					Duration:    120 * time.Millisecond,
				},
			},
			wantTrajCount: 1,
			wantSuccess:   true,
			wantHistory:   2,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			store := provenance.NewStore(10)
			for _, rec := range tc.records {
				store.Record(rec)
			}

			trajs := store.Trajectories()
			require.Len(t, trajs, tc.wantTrajCount)
			require.Equal(t, tc.wantSuccess, trajs[0].Success)
			require.Len(t, trajs[0].Calls, len(tc.records))

			hist := store.History(10)
			require.Len(t, hist, tc.wantHistory)
		})
	}
}

func TestSessionIDContextPropagation(t *testing.T) {
	require.Equal(t, "", provenance.SessionIDFromContext(t.Context()))
	ctx := provenance.WithSessionID(t.Context(), "  sess-42  ")
	require.Equal(t, "sess-42", provenance.SessionIDFromContext(ctx))
}
