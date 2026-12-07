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

func TestStore_BoundsAndIsolation(t *testing.T) {
	type testCase struct {
		name string
		run  func(t *testing.T)
	}

	testCases := []testCase{
		{
			name: "MUST default empty SessionID to default",
			run: func(t *testing.T) {
				s := provenance.NewStore(10)
				s.Record(provenance.ToolCallRecord{ToolName: "traverse_math_graph", Status: provenance.StatusCommitted})
				trajs := s.Trajectories()
				require.Len(t, trajs, 1)
				require.Equal(t, "default", trajs[0].SessionID)
				require.Equal(t, 1, trajs[0].Calls[0].Seq)
			},
		},
		{
			name: "MUST bound history to maxHistory and honor History limit",
			run: func(t *testing.T) {
				s := provenance.NewStore(2)
				for i := 0; i < 4; i++ {
					s.Record(provenance.ToolCallRecord{SessionID: "s1", ToolName: "tool", Status: provenance.StatusRead})
				}
				require.Len(t, s.History(0), 2)
				require.Len(t, s.History(1), 1)
				require.Equal(t, 4, s.History(1)[0].Seq)
			},
		},
		{
			name: "MUST isolate TouchedURNs slices from caller mutations",
			run: func(t *testing.T) {
				s := provenance.NewStore(10)
				urns := []string{"urn:markov:sym:solve.Stationary"}
				s.Record(provenance.ToolCallRecord{SessionID: "s1", ToolName: "traverse", Status: provenance.StatusCommitted, TouchedURNs: urns})
				urns[0] = "mutated"

				trajs := s.Trajectories()
				require.Equal(t, []string{"urn:markov:sym:solve.Stationary"}, trajs[0].Calls[0].TouchedURNs)
				trajs[0].Calls[0].TouchedURNs[0] = "mutated-again"
				require.Equal(t, []string{"urn:markov:sym:solve.Stationary"}, s.History(1)[0].TouchedURNs)
			},
		},
		{
			name: "MUST validate closed CallStatus vocabulary",
			run: func(t *testing.T) {
				require.True(t, provenance.StatusVerified.Valid())
				require.False(t, provenance.CallStatus("unknown").Valid())
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, tc.run)
	}
}

func TestSessionIDContextPropagation(t *testing.T) {
	require.Equal(t, "", provenance.SessionIDFromContext(t.Context()))
	ctx := provenance.WithSessionID(t.Context(), "  sess-42  ")
	require.Equal(t, "sess-42", provenance.SessionIDFromContext(ctx))
}
