package leandag

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRankHotspots(t *testing.T) {
	type testCase struct {
		name string

		corpus        *CorpusGraph
		minProofLines int
		limit         int

		wantNames  []string
		wantScores []int
	}

	sample := &CorpusGraph{
		Declarations: []Declaration{
			{URN: DeclarationURN("A.small_high_use"), QualifiedName: "A.small_high_use", ModuleURN: ModuleURN("A"), IsProp: true},
			{URN: DeclarationURN("A.bloated_reused"), QualifiedName: "A.bloated_reused", ModuleURN: ModuleURN("A"), IsProp: true},
			{URN: DeclarationURN("A.bloated_unused"), QualifiedName: "A.bloated_unused", ModuleURN: ModuleURN("A"), IsProp: true},
			{URN: DeclarationURN("A.non_prop_def"), QualifiedName: "A.non_prop_def", ModuleURN: ModuleURN("A"), IsProp: false},
		},
		Proofs: []Proof{
			{URN: ProofURN("A.small_high_use", 0), DeclarationURN: DeclarationURN("A.small_high_use"), ProofLines: 3},
			{URN: ProofURN("A.bloated_reused", 0), DeclarationURN: DeclarationURN("A.bloated_reused"), ProofLines: 50},
			{URN: ProofURN("A.bloated_unused", 0), DeclarationURN: DeclarationURN("A.bloated_unused"), ProofLines: 80},
		},
		ProofUses: []DepEdge{
			{FromURN: "p1", ToURN: DeclarationURN("A.small_high_use")},
			{FromURN: "p2", ToURN: DeclarationURN("A.small_high_use")},
			{FromURN: "p3", ToURN: DeclarationURN("A.small_high_use")},
			{FromURN: "p4", ToURN: DeclarationURN("A.bloated_reused")},
			{FromURN: "p5", ToURN: DeclarationURN("A.bloated_reused")},
		},
	}

	testCases := []testCase{
		{
			name:          "nil corpus returns nil",
			corpus:        nil,
			minProofLines: 1,
			limit:         5,
			wantNames:     nil,
		},
		{
			name:          "MUST rank Prop declarations by proof_lines * in_degree descending and filter minProofLines",
			corpus:        sample,
			minProofLines: 10,
			limit:         10,
			wantNames:     []string{"A.bloated_reused", "A.bloated_unused"},
			wantScores:    []int{100, 0},
		},
		{
			name:          "MUST respect limit cap",
			corpus:        sample,
			minProofLines: 1,
			limit:         2,
			wantNames:     []string{"A.bloated_reused", "A.small_high_use"},
			wantScores:    []int{100, 9},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := RankHotspots(tc.corpus, tc.minProofLines, tc.limit)
			if tc.wantNames == nil {
				require.Nil(t, got)
				return
			}
			require.Len(t, got, len(tc.wantNames))
			for i, wantName := range tc.wantNames {
				require.Equal(t, wantName, got[i].QualifiedName)
				require.Equal(t, tc.wantScores[i], got[i].Score)
			}
		})
	}
}
