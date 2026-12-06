package provenance_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stretchr/testify/require"
)

func TestFileStore_CrossSessionPersistence(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "provenance", "ledger.jsonl")

	// Session 1 written in process instance A.
	s1, err := provenance.NewFileStore(ledgerPath, 100)
	require.NoError(t, err)
	s1.Record(provenance.ToolCallRecord{
		SessionID:   "sess-1",
		ToolName:    "traverse_math_graph",
		Intent:      "discover",
		Status:      provenance.StatusCommitted,
		TouchedURNs: []string{"urn:markov:sym:solve.Stationary"},
		Duration:    12 * time.Millisecond,
	})
	s1.Record(provenance.ToolCallRecord{
		SessionID:   "sess-1",
		ToolName:    "run_markov_go",
		Status:      provenance.StatusVerified,
		TouchedURNs: []string{"urn:markov:sym:solve.Stationary"},
		Duration:    95 * time.Millisecond,
	})

	// Reopen ledger in simulated process instance B and append Session 2.
	s2, err := provenance.NewFileStore(ledgerPath, 100)
	require.NoError(t, err)
	s2.Record(provenance.ToolCallRecord{
		SessionID:   "sess-2",
		ToolName:    "traverse_math_graph",
		Intent:      "symbol_detail",
		Status:      provenance.StatusCommitted,
		TouchedURNs: []string{"urn:markov:sym:reduce.Trace"},
		Duration:    8 * time.Millisecond,
	})

	// Reopen ledger in simulated process instance C and verify both sessions persisted.
	s3, err := provenance.NewFileStore(ledgerPath, 100)
	require.NoError(t, err)

	trajs := s3.Trajectories()
	require.Len(t, trajs, 2)
	require.Equal(t, "sess-1", trajs[0].SessionID)
	require.True(t, trajs[0].Success)
	require.Len(t, trajs[0].Calls, 2)
	require.Equal(t, 1, trajs[0].Calls[0].Seq)
	require.Equal(t, 2, trajs[0].Calls[1].Seq)

	require.Equal(t, "sess-2", trajs[1].SessionID)
	require.False(t, trajs[1].Success)
	require.Len(t, trajs[1].Calls, 1)
	require.Equal(t, []string{"urn:markov:sym:reduce.Trace"}, trajs[1].Calls[0].TouchedURNs)
}

func TestFileStore_InvalidPath(t *testing.T) {
	_, err := provenance.NewFileStore("   ", 10)
	require.Error(t, err)
}
