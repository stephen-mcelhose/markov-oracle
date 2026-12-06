package graph_test

import (
	"path/filepath"
	"testing"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/selfimprove"
	"github.com/stretchr/testify/require"
)

func TestApplyShortcutSuggestions(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "mutate.rl")
	db, err := relate.Open(dbPath)
	require.NoError(t, err)
	conn, err := db.Connect()
	require.NoError(t, err)
	_, err = conn.Query("CREATE (:Symbol {id: 'urn:markov:sym:solve.Stationary', name: 'Stationary'})")
	require.NoError(t, err)
	_, err = conn.Query("CREATE (:Symbol {id: 'urn:markov:sym:reduce.Lump', name: 'Lump'})")
	require.NoError(t, err)
	conn.Close()
	db.Close()

	type testCase struct {
		name        string
		suggestions []selfimprove.GraphReorganizationSuggestion
		wantApplied int
		wantErr     bool
	}

	validSuggestion := selfimprove.GraphReorganizationSuggestion{
		FromEntity:   "urn:markov:sym:solve.Stationary",
		ToEntity:     "urn:markov:sym:reduce.Lump",
		ProposedEdge: "SEE_ALSO",
		SupportCount: 5,
		Params:       map[string]any{"weight": 5.0},
	}

	testCases := []testCase{
		{
			name: "MUST reject non-canonical URN before opening database",
			suggestions: []selfimprove.GraphReorganizationSuggestion{
				{
					FromEntity:   "bad'}) DETACH DELETE (n)//",
					ToEntity:     "urn:markov:sym:reduce.Lump",
					ProposedEdge: "SEE_ALSO",
				},
			},
			wantErr: true,
		},
		{
			name: "MUST reject non-SEE_ALSO proposed edge types",
			suggestions: []selfimprove.GraphReorganizationSuggestion{
				{
					FromEntity:   "urn:markov:sym:solve.Stationary",
					ToEntity:     "urn:markov:sym:reduce.Lump",
					ProposedEdge: "DELETE_ALL",
				},
			},
			wantErr: true,
		},
		{
			name:        "MUST apply valid SEE_ALSO shortcut and persist for subsequent read queries",
			suggestions: []selfimprove.GraphReorganizationSuggestion{validSuggestion},
			wantApplied: 1,
		},
		{
			name:        "MUST be idempotent when applying the same SEE_ALSO shortcut twice",
			suggestions: []selfimprove.GraphReorganizationSuggestion{validSuggestion},
			wantApplied: 1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := graph.ApplyShortcutSuggestions(dbPath, tc.suggestions)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantApplied, got)
		})
	}

	shortcuts, err := graph.ListOptimizerShortcuts(dbPath)
	require.NoError(t, err)
	require.Len(t, shortcuts, 1)
	require.Equal(t, "urn:markov:sym:solve.Stationary", shortcuts[0].FromEntity)
	require.Equal(t, "urn:markov:sym:reduce.Lump", shortcuts[0].ToEntity)

	// Verify closed read loop: OperatorContext and FindOperators MUST surface learned [:SEE_ALSO] edges.
	ro, err := graph.OpenReadOnly(dbPath)
	require.NoError(t, err)
	defer ro.Close()

	card, err := ro.OperatorContext("urn:markov:sym:solve.Stationary")
	require.NoError(t, err)
	require.Len(t, card.RelatedShortcuts, 1)
	require.Equal(t, "urn:markov:sym:reduce.Lump", card.RelatedShortcuts[0].ID)

	found, err := ro.FindOperators("Stationary", 10)
	require.NoError(t, err)
	var sawSeeAlso bool
	for _, op := range found {
		if op.ID == "urn:markov:sym:reduce.Lump" && op.MatchSource != "" {
			sawSeeAlso = true
		}
	}
	require.True(t, sawSeeAlso, "FindOperators MUST expand 1-hop [:SEE_ALSO] shortcuts, got %+v", found)

	diagram, err := graph.ExportTopologyMermaid(dbPath, "")
	require.NoError(t, err)
	require.Contains(t, diagram, "SEE_ALSO")
	require.Contains(t, diagram, "sym:solve.Stationary")
	require.Contains(t, diagram, "sym:reduce.Lump")
}
