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

func TestApplyOperationalFactsAndTopicRouters(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "facts_routers.rl")
	db, err := relate.Open(dbPath)
	require.NoError(t, err)
	conn, err := db.Connect()
	require.NoError(t, err)
	_, err = conn.Query("CREATE (:Symbol {id: 'urn:markov:sym:solve.Stationary', name: 'Stationary', qualified_name: 'solve.Stationary'})")
	require.NoError(t, err)
	_, err = conn.Query("CREATE (:Symbol {id: 'urn:markov:sym:reduce.Lump', name: 'Lump', qualified_name: 'reduce.Lump'})")
	require.NoError(t, err)
	conn.Close()
	db.Close()

	factsApplied, err := graph.ApplyOperationalFacts(dbPath, []graph.OperationalFact{
		{
			ID:        "urn:markov:fact:test:tol",
			SymbolURN: "urn:markov:sym:solve.Stationary",
			Kind:      "pitfall",
			Text:      "Use tol strictly smaller than eps.",
			Evidence:  "unit-test",
		},
	})
	require.NoError(t, err)
	require.Equal(t, 1, factsApplied)

	routersApplied, err := graph.ApplyTopicRouters(dbPath, []graph.TopicRouter{
		{
			ID:       "urn:markov:router:test_lump",
			Name:     "Test Lumpability Hub",
			Keywords: "kemeny snell quotient",
			Symbols:  []string{"urn:markov:sym:reduce.Lump"},
		},
	})
	require.NoError(t, err)
	require.Equal(t, 1, routersApplied)

	routers, err := graph.ListTopicRouters(dbPath)
	require.NoError(t, err)
	require.Len(t, routers, 1)
	require.Equal(t, "Test Lumpability Hub", routers[0].Name)

	ro, err := graph.OpenReadOnly(dbPath)
	require.NoError(t, err)
	defer ro.Close()

	card, err := ro.OperatorContext("urn:markov:sym:solve.Stationary")
	require.NoError(t, err)
	require.Len(t, card.Facts, 1)
	require.Equal(t, "pitfall", card.Facts[0].Kind)

	found, err := ro.FindOperators("kemeny snell", 5)
	require.NoError(t, err)
	require.NotEmpty(t, found)
	require.Equal(t, "urn:markov:sym:reduce.Lump", found[0].ID)
	require.Contains(t, found[0].MatchSource, "router:")

	diagram, err := graph.ExportTopologyMermaid(dbPath, "")
	require.NoError(t, err)
	require.Contains(t, diagram, "ROUTES_TO")
	require.Contains(t, diagram, "Hub: Test Lumpability Hub")
	require.NotContains(t, diagram, "No learned [:SEE_ALSO] shortcuts yet")
}
