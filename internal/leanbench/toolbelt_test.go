package leanbench

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type fakeOracle struct {
	checkRes   ProofCheckResult
	checkErr   error
	measureRes ComplexityResult
}

func (f *fakeOracle) CheckProof(_ context.Context, _ ProofCheckRequest) (ProofCheckResult, error) {
	return f.checkRes, f.checkErr
}

func (f *fakeOracle) MeasureComplexity(_ context.Context, _ ComplexityRequest) (ComplexityResult, error) {
	return f.measureRes, nil
}

func (f *fakeOracle) ExportModuleGraph(_ context.Context, mod string) (KernelModuleGraph, error) {
	return KernelModuleGraph{Module: mod}, nil
}

type fakeDAGStore struct {
	theorem    TheoremRecord
	neighbors  []NeighborNode
	memoryHits []MemoryHit
	stashedURN string
	stashCalls int
}

func (f *fakeDAGStore) GetTheorem(_ context.Context, _ string) (TheoremRecord, error) {
	return f.theorem, nil
}

func (f *fakeDAGStore) TraverseNeighborhood(_ context.Context, _ string, _ int) ([]NeighborNode, error) {
	return f.neighbors, nil
}

func (f *fakeDAGStore) SearchMemory(_ context.Context, _ string, _ int) ([]MemoryHit, error) {
	return f.memoryHits, nil
}

func (f *fakeDAGStore) StashLemma(_ context.Context, req StashLemmaRequest, _ ProofCheckResult) (string, error) {
	f.stashCalls++
	f.stashedURN = "urn:lean:decl:" + req.Name
	return f.stashedURN, nil
}

func (f *fakeDAGStore) ReconcileKernelModule(_ context.Context, _ KernelModuleGraph) (int, error) {
	return 0, nil
}

func (f *fakeDAGStore) Audit(_ context.Context, _ []string) (AuditReport, error) {
	return AuditReport{Pass: true}, nil
}

func TestToolbelt_TraverseDAG(t *testing.T) {
	type testCase struct {
		name string

		urn           string
		depth         int
		storeNeighbor int

		wantErr     bool
		wantDepth   int
		wantTouched int
	}

	testCases := []testCase{
		{
			name:    "MUST error when urn is empty",
			urn:     "",
			depth:   1,
			wantErr: true,
		},
		{
			name:          "MUST clamp depth to 1 and cap TouchedURNs to <= 6",
			urn:           "urn:lean:decl:New.grh",
			depth:         4,
			storeNeighbor: 10,
			wantDepth:     1,
			wantTouched:   MaxTouchedURNsPerTraversal,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			neighbors := make([]NeighborNode, tc.storeNeighbor)
			for i := range neighbors {
				neighbors[i] = NeighborNode{
					URN:           "urn:lean:decl:Dep" + string(rune('A'+i)),
					QualifiedName: "Dep",
					Signature:     "lemma Dep : True",
				}
			}
			tb, err := NewToolbelt(&fakeDAGStore{neighbors: neighbors}, &fakeOracle{}, "")
			require.NoError(t, err)

			got, err := tb.TraverseDAG(t.Context(), tc.urn, tc.depth)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantDepth, got.Depth)
			require.Len(t, got.TouchedURNs, tc.wantTouched)
			require.Len(t, got.Neighbors, tc.wantTouched)
		})
	}
}

func TestToolbelt_StashLemma(t *testing.T) {
	type testCase struct {
		name string

		req         StashLemmaRequest
		oracleRes   ProofCheckResult
		wantErr     bool
		wantStashed bool
	}

	testCases := []testCase{
		{
			name: "MUST reject pointer-only lemma missing inline signature",
			req: StashLemmaRequest{
				Name:         "Helper.foo",
				Signature:    "",
				UsageExample: "exact Helper.foo",
				Code:         "lemma Helper.foo : True := trivial",
			},
			wantErr: true,
		},
		{
			name: "MUST reject lemma missing usage_example",
			req: StashLemmaRequest{
				Name:         "Helper.foo",
				Signature:    "lemma Helper.foo : True",
				UsageExample: "",
				Code:         "lemma Helper.foo : True := trivial",
			},
			wantErr: true,
		},
		{
			name: "MUST reject lemma containing sorryAx",
			req: StashLemmaRequest{
				Name:         "Helper.bad",
				Signature:    "lemma Helper.bad : True",
				UsageExample: "exact Helper.bad",
				Code:         "lemma Helper.bad : True := sorry",
			},
			oracleRes: ProofCheckResult{
				Verified: true,
				HasSorry: true,
				Axioms:   []string{"sorryAx"},
			},
			wantErr: true,
		},
		{
			name: "MUST reject lemma using non-standard custom axiom",
			req: StashLemmaRequest{
				Name:         "Helper.custom",
				Signature:    "lemma Helper.custom : True",
				UsageExample: "exact Helper.custom",
				Code:         "axiom bad : True",
			},
			oracleRes: ProofCheckResult{
				Verified: true,
				HasSorry: false,
				Axioms:   []string{"propext", "MyCustomAxiom"},
			},
			wantErr: true,
		},
		{
			name: "MUST persist kernel-verified schema-bearing lemma with standard axioms only",
			req: StashLemmaRequest{
				Name:         "Helper.good",
				Signature:    "lemma Helper.good : 1 + 1 = 2",
				UsageExample: "rw [Helper.good]",
				Code:         "lemma Helper.good : 1 + 1 = 2 := rfl",
			},
			oracleRes: ProofCheckResult{
				Verified: true,
				HasSorry: false,
				Axioms:   []string{"propext", "Quot.sound"},
				ExprSize: 12,
			},
			wantStashed: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeDAGStore{}
			tb, err := NewToolbelt(store, &fakeOracle{checkRes: tc.oracleRes}, "")
			require.NoError(t, err)

			got, err := tb.StashLemma(t.Context(), tc.req)
			if tc.wantErr {
				require.Error(t, err)
				require.Equal(t, 0, store.stashCalls)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantStashed, got.Stashed)
			require.Equal(t, 1, store.stashCalls)
			require.Equal(t, "urn:lean:decl:"+tc.req.Name, got.URN)
		})
	}
}
