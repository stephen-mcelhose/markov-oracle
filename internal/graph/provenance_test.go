package graph_test

import (
	"path/filepath"
	"testing"
	"time"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stretchr/testify/require"
)

func TestProvenance_RelateRoundTrip(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "prov.rl")
	db, err := relate.Open(dbPath)
	require.NoError(t, err)

	// Seed two canonical entity nodes so [:TOUCHED] edges bind cleanly.
	conn, err := db.Connect()
	require.NoError(t, err)
	_, err = conn.Query("CREATE (:Symbol {id: 'urn:markov:sym:solve.Stationary', name: 'Stationary'})")
	require.NoError(t, err)
	_, err = conn.Query("CREATE (:Symbol {id: 'urn:markov:sym:reduce.Lump', name: 'Lump'})")
	require.NoError(t, err)
	conn.Close()

	now := time.Now().UTC().Truncate(time.Millisecond)
	err = graph.PersistTrajectory(db, provenance.SessionTrajectory{
		SessionID: "sess-a",
		StartTime: now,
		Success:   true,
		Calls: []provenance.ToolCallRecord{
			{
				Seq:         1,
				ToolName:    "traverse_math_graph",
				Intent:      "discover",
				Status:      provenance.StatusCommitted,
				TouchedURNs: []string{"urn:markov:sym:solve.Stationary"},
				Duration:    15 * time.Millisecond,
				Timestamp:   now,
			},
			{
				Seq:         2,
				ToolName:    "run_markov_go",
				Status:      provenance.StatusVerified,
				TouchedURNs: []string{"urn:markov:sym:solve.Stationary", "urn:markov:sym:reduce.Lump"},
				Duration:    110 * time.Millisecond,
				Timestamp:   now.Add(15 * time.Millisecond),
			},
		},
	})
	require.NoError(t, err)
	db.Close()

	// Reopen DB to verify durable persistence across restarts.
	db2, err := relate.Open(dbPath)
	require.NoError(t, err)
	defer db2.Close()

	trajs, err := graph.LoadTrajectories(db2)
	require.NoError(t, err)
	require.Len(t, trajs, 1)
	require.Equal(t, "sess-a", trajs[0].SessionID)
	require.True(t, trajs[0].Success)
	require.Len(t, trajs[0].Calls, 2)
	require.Equal(t, 1, trajs[0].Calls[0].Seq)
	require.Equal(t, []string{"urn:markov:sym:solve.Stationary"}, trajs[0].Calls[0].TouchedURNs)
	require.Equal(t, []string{"urn:markov:sym:reduce.Lump", "urn:markov:sym:solve.Stationary"}, trajs[0].Calls[1].TouchedURNs)
}
