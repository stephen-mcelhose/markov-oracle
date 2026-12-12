package leandag

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClusterGraph(t *testing.T) {
	type testCase struct {
		name          string
		cfg           ClusterConfig
		corpus        *CorpusGraph
		wantClusters  int
		wantMinStatus string
	}

	testCases := []testCase{
		{
			name: "MUST partition corpus graph into K clusters with stratified suites",
			cfg: ClusterConfig{
				ClusterCount:    3,
				MinHotspotScore: 10,
				TrainTheorems:   2,
				HeldOutTheorems: 2,
			},
			corpus: &CorpusGraph{
				Modules: []Module{
					{URN: "urn:lean:module:Lib.LinearAlgebra.Matrix", Name: "Lib.LinearAlgebra.Matrix"},
					{URN: "urn:lean:module:Lib.LinearAlgebra.Polar", Name: "Lib.LinearAlgebra.Polar"},
					{URN: "urn:lean:module:Lib.Adelic.Automorphic", Name: "Lib.Adelic.Automorphic"},
					{URN: "urn:lean:module:Lib.Adelic.Gauge", Name: "Lib.Adelic.Gauge"},
					{URN: "urn:lean:module:New.Reduction.Lattices", Name: "New.Reduction.Lattices"},
				},
				Declarations: []Declaration{
					{
						URN:           "urn:lean:decl:Matrix.det_mul",
						QualifiedName: "Matrix.det_mul",
						ModuleURN:     "urn:lean:module:Lib.LinearAlgebra.Matrix",
						IsProp:        true,
						Signature:     "theorem Matrix.det_mul : det (A * B) = det A * det B",
					},
					{
						URN:           "urn:lean:decl:Polar.pos_def",
						QualifiedName: "Polar.pos_def",
						ModuleURN:     "urn:lean:module:Lib.LinearAlgebra.Polar",
						IsProp:        true,
						Signature:     "theorem Polar.pos_def : PosDef A",
					},
					{
						URN:           "urn:lean:decl:Adelic.gauge_bound",
						QualifiedName: "Adelic.gauge_bound",
						ModuleURN:     "urn:lean:module:Lib.Adelic.Gauge",
						IsProp:        true,
						Signature:     "theorem Adelic.gauge_bound : Gauge x <= 1",
					},
					{
						URN:           "urn:lean:decl:Lattices.colength_le",
						QualifiedName: "Lattices.colength_le",
						ModuleURN:     "urn:lean:module:New.Reduction.Lattices",
						IsProp:        true,
						Signature:     "theorem Lattices.colength_le : Colength M <= Colength N",
					},
				},
				Proofs: []Proof{
					{
						DeclarationURN: "urn:lean:decl:Matrix.det_mul",
						ProofLines:     25,
						HasSorry:       false,
					},
					{
						DeclarationURN: "urn:lean:decl:Polar.pos_def",
						ProofLines:     15,
						HasSorry:       false,
					},
					{
						DeclarationURN: "urn:lean:decl:Adelic.gauge_bound",
						ProofLines:     40,
						HasSorry:       false,
					},
					{
						DeclarationURN: "urn:lean:decl:Lattices.colength_le",
						ProofLines:     55,
						HasSorry:       false,
					},
				},
				ProofUses: []DepEdge{
					{FromURN: "urn:lean:proof:caller1", ToURN: "urn:lean:decl:Matrix.det_mul"},
					{FromURN: "urn:lean:proof:caller2", ToURN: "urn:lean:decl:Matrix.det_mul"},
					{FromURN: "urn:lean:proof:caller3", ToURN: "urn:lean:decl:Polar.pos_def"},
					{FromURN: "urn:lean:proof:caller4", ToURN: "urn:lean:decl:Adelic.gauge_bound"},
					{FromURN: "urn:lean:proof:caller5", ToURN: "urn:lean:decl:Lattices.colength_le"},
				},
			},
			wantClusters:  3,
			wantMinStatus: "partitioned",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := ClusterGraph(tc.corpus, tc.cfg)
			require.NoError(t, err)
			require.Equal(t, tc.wantClusters, report.ClusterCount)
			require.Equal(t, tc.wantMinStatus, report.Status)
			require.Len(t, report.Clusters, tc.wantClusters)

			for _, c := range report.Clusters {
				require.NotEmpty(t, c.Name)
				require.NotNil(t, c.Suite)
			}
		})
	}
}
