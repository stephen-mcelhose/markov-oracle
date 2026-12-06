package tools_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
	"github.com/stretchr/testify/require"
)

func TestService_ProvenanceRecordingAllToolsAndErrors(t *testing.T) {
	reader := &fakeGraphReader{
		operatorContextFn: func(sym string) (*graph.OperatorCard, error) {
			return &graph.OperatorCard{
				ID:            "urn:markov:sym:solve.Stationary",
				QualifiedName: "solve.Stationary",
				Invariants: []graph.InvariantRef{
					{ID: "urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point"},
				},
			}, nil
		},
		allAntiTermsFn: func() ([]string, error) {
			return []string{"SteadyState"}, nil
		},
	}

	failRunner := &fakeCodeRunner{
		runFn: func(_ context.Context, _ sandbox.RunRequest) (*sandbox.RunResult, error) {
			return nil, sandbox.ErrDisallowedImport
		},
	}

	svc, err := tools.NewService(reader, failRunner)
	require.NoError(t, err)

	ctxA := provenance.WithSessionID(t.Context(), "session-A")
	_, err = svc.TraverseMathGraph(ctxA, tools.TraverseInput{
		Intent: tools.IntentSymbolDetail,
		Symbol: "solve.Stationary",
	})
	require.NoError(t, err)

	_, err = svc.CheckInvariants(ctxA, tools.CheckInvariantsInput{
		Symbols: []string{"solve.Stationary"},
	})
	require.NoError(t, err)

	// Erroring RunMarkovGo MUST still be recorded with StatusError and resolved canonical URNs.
	_, err = svc.RunMarkovGo(ctxA, tools.RunMarkovGoInput{
		Code:    "package main\nimport \"net/http\"\nfunc main() {}\n",
		Symbols: []string{"solve.Stationary"},
	})
	require.True(t, errors.Is(err, sandbox.ErrDisallowedImport))

	// Blocked WebFetch in a distinct session MUST record under session-B.
	ctxB := provenance.WithSessionID(t.Context(), "session-B")
	_, err = svc.WebFetch(ctxB, tools.WebFetchInput{URL: "http://127.0.0.1:8080/secret"})
	require.ErrorIs(t, err, tools.ErrBlockedHost)

	trajs := svc.ProvenanceStore().Trajectories()
	require.Len(t, trajs, 2)

	require.Equal(t, "session-A", trajs[0].SessionID)
	require.Len(t, trajs[0].Calls, 3)
	require.Equal(t, "traverse_math_graph", trajs[0].Calls[0].ToolName)
	require.Equal(t, "check_invariants", trajs[0].Calls[1].ToolName)
	require.Equal(t, []string{"urn:markov:sym:solve.Stationary"}, trajs[0].Calls[1].TouchedURNs)
	require.Equal(t, "run_markov_go", trajs[0].Calls[2].ToolName)
	require.Equal(t, provenance.StatusError, trajs[0].Calls[2].Status)
	require.Equal(t, []string{"urn:markov:sym:solve.Stationary"}, trajs[0].Calls[2].TouchedURNs)
	require.NotEmpty(t, trajs[0].Calls[2].Error)

	require.Equal(t, "session-B", trajs[1].SessionID)
	require.Len(t, trajs[1].Calls, 1)
	require.Equal(t, "web_fetch", trajs[1].Calls[0].ToolName)
	require.Equal(t, provenance.StatusError, trajs[1].Calls[0].Status)
}
