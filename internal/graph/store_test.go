package graph_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/kb"
	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
	"github.com/stretchr/testify/require"
)

func syntheticFixture(t testing.TB) (*schema.SurfaceGraph, *kb.KnowledgeBundle) {
	t.Helper()

	rawSurface := `{
  "@id": "urn:markov:surface",
  "@type": "SurfaceGraph",
  "module": "github.com/stephen-mcelhose/markov",
  "layer1": {
    "@id": "urn:markov:pkg:markov",
    "@type": "Package",
    "package": "markov",
    "importPath": "github.com/stephen-mcelhose/markov",
    "dir": ".",
    "files": ["errors.go", "kernel.go", "distribution.go"],
    "errors": {
      "@id": "urn:markov:file:markov/errors.go",
      "@type": "File",
      "path": "errors.go",
      "symbols": [
        {
          "@id": "urn:markov:sym:markov.ErrInvalidPartition",
          "@type": "Error",
          "name": "ErrInvalidPartition",
          "signature": "var ErrInvalidPartition error"
        },
        {
          "@id": "urn:markov:sym:markov.ErrSingularOperator",
          "@type": "Error",
          "name": "ErrSingularOperator",
          "signature": "var ErrSingularOperator error"
        }
      ]
    },
    "kernel": {
      "@id": "urn:markov:file:markov/kernel.go",
      "@type": "File",
      "path": "kernel.go",
      "symbols": [
        {
          "@id": "urn:markov:sym:markov.Kernel",
          "@type": "Type",
          "name": "Kernel",
          "signature": "type Kernel struct { P *mat.Dense }",
          "def": "$P_{i,j} \\ge 0, \\sum_j P_{i,j} = 1$"
        }
      ]
    },
    "distribution": {
      "@id": "urn:markov:file:markov/distribution.go",
      "@type": "File",
      "path": "distribution.go",
      "symbols": [
        {
          "@id": "urn:markov:sym:markov.Distribution",
          "@type": "Type",
          "name": "Distribution",
          "signature": "type Distribution []float64"
        },
        {
          "@id": "urn:markov:sym:markov.Distribution.Restrict",
          "@type": "Method",
          "name": "Distribution.Restrict",
          "receiverType": "urn:markov:sym:markov.Distribution",
          "signature": "func (d Distribution) Restrict(subset []int, tol float64) (Distribution, error)",
          "def": "$\\pi_A$"
        }
      ]
    }
  },
  "reduce": {
    "@id": "urn:markov:pkg:reduce",
    "@type": "Package",
    "package": "reduce",
    "importPath": "github.com/stephen-mcelhose/markov/reduce",
    "dir": "reduce",
    "dependsOn": ["urn:markov:pkg:markov"],
    "files": ["lump.go", "trace.go"],
    "lump": {
      "@id": "urn:markov:file:reduce/lump.go",
      "@type": "File",
      "path": "lump.go",
      "symbols": [
        {
          "@id": "urn:markov:sym:reduce.Lump",
          "@type": "Function",
          "name": "Lump",
          "signature": "func Lump(k *markov.Kernel, p markov.Partition) (*markov.Kernel, error)",
          "def": "$\\hat{P} = U P V$",
          "req": "$p$ is a valid partition of $S$",
          "err": "Returns ` + "`ErrInvalidPartition`" + ` when partition is malformed.",
          "references": ["urn:markov:sym:markov.Kernel", "urn:markov:sym:markov.ErrInvalidPartition"],
          "src": [
            {"@type": "Source", "citation": "Kemeny & Snell (1976), Ch. 6", "url": "https://example.org/kemeny-snell"}
          ],
          "invariants": [
            {
              "@id": "urn:markov:inv:reduce.Lump.Multi_Step_Commutation",
              "@type": "Invariant",
              "name": "Multi-Step Commutation",
              "expr": "$\\|U P^k V - \\hat{P}^k\\|_\\infty \\le \\varepsilon$",
              "references": ["urn:markov:sym:reduce.Lump"]
            }
          ]
        },
        {
          "@id": "urn:markov:sym:reduce.MustLump",
          "@type": "Function",
          "name": "MustLump",
          "signature": "func MustLump(k *markov.Kernel, p markov.Partition) *markov.Kernel",
          "def": "$\\hat{P} = U P V$",
          "delegatesTo": "urn:markov:sym:reduce.Lump",
          "references": ["urn:markov:sym:reduce.Lump"]
        },
        {
          "@id": "urn:markov:sym:reduce.IsStronglyLumpable",
          "@type": "Function",
          "name": "IsStronglyLumpable",
          "signature": "func IsStronglyLumpable(k *markov.Kernel, p markov.Partition, tol float64) (bool, error)",
          "def": "$\\max_{I,J,i,i'} |\\sum_{j\\in J}(P_{i,j}-P_{i',j})| \\le \\varepsilon$",
          "references": ["urn:markov:sym:reduce.Lump"]
        }
      ]
    },
    "trace": {
      "@id": "urn:markov:file:reduce/trace.go",
      "@type": "File",
      "path": "trace.go",
      "symbols": [
        {
          "@id": "urn:markov:sym:reduce.Trace",
          "@type": "Function",
          "name": "Trace",
          "signature": "func Trace(k *markov.Kernel, subset []int, tol float64) (*markov.Kernel, error)",
          "def": "$P_A = P_{AA} + P_{AA^c}(I - P_{A^cA^c})^{-1}P_{A^cA}$"
        }
      ]
    }
  },
  "solve": {
    "@id": "urn:markov:pkg:solve",
    "@type": "Package",
    "package": "solve",
    "importPath": "github.com/stephen-mcelhose/markov/solve",
    "dir": "solve",
    "dependsOn": ["urn:markov:pkg:markov"],
    "files": ["stationary.go"],
    "stationary": {
      "@id": "urn:markov:file:solve/stationary.go",
      "@type": "File",
      "path": "stationary.go",
      "symbols": [
        {
          "@id": "urn:markov:sym:solve.Stationary",
          "@type": "Function",
          "name": "Stationary",
          "signature": "func Stationary(k *markov.Kernel, tol float64) (markov.Distribution, error)",
          "def": "$\\pi P = \\pi, \\sum_i \\pi_i = 1$",
          "req": "$P$ is a valid stochastic kernel with unique recurrent class",
          "err": "Returns ` + "`ErrSingularOperator`" + ` when stationary vector is not unique.",
          "references": ["urn:markov:sym:markov.Kernel", "urn:markov:sym:markov.ErrSingularOperator"],
          "src": [
            {"@type": "Source", "citation": "Meyer (1975) Group Inverse", "url": "https://example.org/meyer"}
          ],
          "invariants": [
            {
              "@id": "urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point",
              "@type": "Invariant",
              "name": "Left Eigenvector Fixed Point",
              "expr": "$\\|\\pi P - \\pi\\|_1 \\le \\varepsilon$",
              "references": ["urn:markov:sym:solve.Stationary"]
            }
          ]
        }
      ]
    }
  }
}`

	surface, err := schema.ParseSurface(strings.NewReader(rawSurface))
	require.NoError(t, err)

	minOne := 1
	bundle := &kb.KnowledgeBundle{
		WikiPages: []kb.WikiPage{
			{
				ID:                "urn:markov:wiki:math/lumpability",
				Slug:              "math/lumpability",
				Category:          "math",
				PageType:          "concept",
				Title:             "Strong Lumpability",
				Description:       "Kemeny-Snell strong lumpability condition for Markov chains.",
				Tags:              []string{"lumpability", "reduce"},
				Body:              "Strong lumpability guarantees exact quotient chains via reduce.Lump and reduce.IsStronglyLumpable.",
				LinksTo:           []string{"urn:markov:wiki:solve"},
				DocumentsPackages: []string{"urn:markov:pkg:reduce"},
				DocumentsSymbols:  []string{"urn:markov:sym:reduce.Lump", "urn:markov:sym:reduce.IsStronglyLumpable"},
			},
			{
				ID:                "urn:markov:wiki:solve",
				Slug:              "solve",
				Category:          "root",
				PageType:          "concept",
				Title:             "Solvers Overview",
				Description:       "Stationary distributions and fundamental matrices.",
				Tags:              []string{"stationary", "solve"},
				Body:              "Use solve.Stationary to compute the invariant distribution pi P = pi.",
				DocumentsPackages: []string{"urn:markov:pkg:solve"},
				DocumentsSymbols:  []string{"urn:markov:sym:solve.Stationary"},
			},
		},
		Terms: []kb.Term{
			{
				ID:            "urn:markov:term:stationary-distribution",
				Name:          "StationaryDistribution",
				Category:      "Long-Run Solvers",
				Definition:    "Unique left probability eigenvector satisfying pi P = pi.",
				AvoidTerms:    []string{"SteadyState", "Equilibrium"},
				MapsToSymbols: []string{"urn:markov:sym:solve.Stationary"},
				MapsToWiki:    []string{"urn:markov:wiki:solve"},
			},
			{
				ID:            "urn:markov:term:lumpability",
				Name:          "Lumpability",
				Category:      "Model Order Reduction",
				Definition:    "Exact state-space aggregation preserving the Markov property.",
				AvoidTerms:    []string{"MergedBlocks"},
				MapsToSymbols: []string{"urn:markov:sym:reduce.Lump", "urn:markov:sym:reduce.IsStronglyLumpable"},
				MapsToWiki:    []string{"urn:markov:wiki:math/lumpability"},
			},
		},
		AntiTerms: []kb.AntiTerm{
			{
				ID:        "urn:markov:antiterm:steady-state",
				Name:      "SteadyState",
				AvoidedBy: []string{"urn:markov:term:stationary-distribution"},
			},
			{
				ID:        "urn:markov:antiterm:equilibrium",
				Name:      "Equilibrium",
				AvoidedBy: []string{"urn:markov:term:stationary-distribution"},
			},
			{
				ID:        "urn:markov:antiterm:merged-blocks",
				Name:      "MergedBlocks",
				AvoidedBy: []string{"urn:markov:term:lumpability"},
			},
		},
		InvariantSections: []kb.InvariantSection{
			{
				ID:                 "urn:markov:invsec:3.1",
				SectionNumber:      "3.1",
				Title:              "Lumpability Commutation",
				Package:            "reduce",
				Formula:            `$$\|U P^k V - \hat{P}^k\|_\infty \le \varepsilon$$`,
				PropertyTestPrefix: "TestProperty_3_1_",
				GovernsSymbols:     []string{"urn:markov:sym:reduce.Lump"},
				GovernsInvariants:  []string{"urn:markov:inv:reduce.Lump.Multi_Step_Commutation"},
			},
			{
				ID:                 "urn:markov:invsec:4.2",
				SectionNumber:      "4.2",
				Title:              "Solver Consistency",
				Package:            "solve",
				Formula:            `$$\|\pi P - \pi\|_1 \le \varepsilon$$`,
				PropertyTestPrefix: "TestProperty_4_2_",
				GovernsSymbols:     []string{"urn:markov:sym:solve.Stationary"},
				GovernsInvariants:  []string{"urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point"},
			},
		},
		Personas: []kb.Persona{
			{
				ID:          "urn:markov:persona:dreyfus-stage-2",
				Title:       "Dreyfus Stage 2",
				Stage:       "Advanced Beginner",
				Description: "Applies situational maxims for censoring and lumping.",
				Maxims: []kb.SituationalMaxim{
					{
						ID:                "urn:markov:maxim:dreyfus-stage-2:1",
						PersonaID:         "urn:markov:persona:dreyfus-stage-2",
						Number:            1,
						Name:              "Temporal Censoring",
						TriggerSymptom:    "Noisy internal retries clutter SLA metrics",
						MathObject:        "Schur complement trace chain",
						Guidance:          "Use reduce.Trace to censor transient retry states.",
						AppliesToPackages: []string{"urn:markov:pkg:reduce"},
						AppliesToSymbols:  []string{"urn:markov:sym:reduce.Trace"},
					},
					{
						ID:                "urn:markov:maxim:dreyfus-stage-2:2",
						PersonaID:         "urn:markov:persona:dreyfus-stage-2",
						Number:            2,
						Name:              "Exact Quotient Compression",
						TriggerSymptom:    "State space explosion across symmetric replicas",
						MathObject:        "Strongly lumpable quotient kernel",
						Guidance:          "Verify with reduce.IsStronglyLumpable then compress with reduce.Lump.",
						AppliesToPackages: []string{"urn:markov:pkg:reduce"},
						AppliesToSymbols:  []string{"urn:markov:sym:reduce.Lump", "urn:markov:sym:reduce.IsStronglyLumpable"},
					},
				},
			},
		},
		Runbooks: []kb.Runbook{
			{
				ID:             "urn:markov:runbook:surface-workflow",
				Title:          "Surface Workflow",
				Description:    "Update and validate surface.jsonld after API edits.",
				WhenToUse:      "When adding or changing reduce.Lump or solve.Stationary.",
				Preconditions:  "Go toolchain installed.",
				Steps:          "Run make docs-gen.",
				Verification:   "Run make check.",
				CoversPackages: []string{"urn:markov:pkg:reduce", "urn:markov:pkg:solve"},
				CoversSymbols:  []string{"urn:markov:sym:reduce.Lump", "urn:markov:sym:solve.Stationary"},
			},
		},
		Rules: []kb.Rule{
			{
				ID:             "urn:markov:rule:agents:api:1",
				Source:         "AGENTS.md",
				Category:       "API",
				Modality:       kb.ModalityMust,
				Title:          "Constructors return error",
				Body:           "Fallible constructors and solvers MUST return error rather than panicking.",
				Scope:          "fallible_boundary",
				GovernsTargets: []string{"urn:markov:pkg:solve", "urn:markov:sym:solve.Stationary"},
			},
			{
				ID:             "urn:markov:rule:agents:errors:2",
				Source:         "AGENTS.md",
				Category:       "Errors",
				Modality:       kb.ModalityMustNot,
				Title:          "Pure math operations",
				Body:           "Pure math operations MUST NOT return errors; they MUST be MATHable.",
				Scope:          "pure_math_op",
				GovernsTargets: []string{"urn:markov:pkg:reduce", "urn:markov:sym:reduce.Lump"},
			},
			{
				ID:       "urn:markov:rule:workspace:go-addep-rapid:1",
				Source:   "workspace/go-addep-rapid.mdc",
				Category: "go-addep-rapid",
				Modality: kb.ModalityMust,
				Title:    "Table-driven tests",
				Body:     "Go table-driven tests MUST use flat testCase structs inside the test function.",
				Scope:    "workspace",
			},
		},
		ShapeConstraints: []kb.ShapeConstraint{
			{
				ID:          "urn:markov:shacl:FunctionShape.def",
				ShapeName:   "FunctionShape",
				TargetClass: "Function",
				Path:        "def",
				Pattern:     `\$.+\$`,
				MinCount:    &minOne,
				Message:     "Function MUST have a LaTeX definition.",
				SourceFile:  "docs/surface/surface.shacl.ttl",
			},
			{
				ID:          "urn:markov:shacl:RunbookShape.steps",
				ShapeName:   "RunbookShape",
				TargetClass: "Runbook",
				Path:        "steps",
				MinCount:    &minOne,
				Message:     "Runbook MUST document step-by-step procedures.",
				SourceFile:  "docs/runbooks/runbook.shacl.ttl",
			},
		},
	}

	require.NoError(t, kb.ValidateBundle(bundle))
	return surface, bundle
}

func openLoadedMemoryStore(t testing.TB) (*relate.Database, *graph.ReadStore, graph.LoadStats) {
	t.Helper()
	surface, bundle := syntheticFixture(t)
	db, err := relate.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(db.Close)

	stats, err := graph.LoadKnowledgeGraph(db, surface, bundle)
	require.NoError(t, err)
	store := graph.NewReadStoreFromDB(db, graph.WithStatementTimeout(5*time.Second))
	return db, store, stats
}

func TestLoadKnowledgeGraph_Idempotent(t *testing.T) {
	surface, bundle := syntheticFixture(t)
	dbPath := filepath.Join(t.TempDir(), "idempotent.rl")

	type testCase struct {
		name string
	}

	testCases := []testCase{
		{name: "MUST converge to identical node and edge counts across repeated loads"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db, err := relate.Open(dbPath)
			require.NoError(t, err)

			firstStats, err := graph.LoadKnowledgeGraph(db, surface, bundle)
			require.NoError(t, err)
			firstCounts, err := graph.NewReadStoreFromDB(db).GraphCounts()
			require.NoError(t, err)

			secondStats, err := graph.LoadKnowledgeGraph(db, surface, bundle)
			require.NoError(t, err)
			secondCounts, err := graph.NewReadStoreFromDB(db).GraphCounts()
			require.NoError(t, err)

			db.Close()

			require.Equal(t, firstStats, secondStats)
			require.Equal(t, firstCounts, secondCounts)
			require.Equal(t, int64(firstStats.Packages), secondCounts["Package"])
			require.Equal(t, int64(firstStats.Symbols), secondCounts["Symbol"])
			require.Equal(t, int64(firstStats.Edges), secondCounts["Edges"])
			require.Greater(t, secondCounts["Edges"], int64(0))

			reopened, err := graph.OpenReadOnly(dbPath)
			require.NoError(t, err)
			defer reopened.Close()

			diskCounts, err := reopened.GraphCounts()
			require.NoError(t, err)
			require.Equal(t, secondCounts, diskCounts)
		})
	}
}

func TestReadStore_WriteRefusal(t *testing.T) {
	surface, bundle := syntheticFixture(t)
	dbPath := filepath.Join(t.TempDir(), "readonly.rl")

	diskDB, err := relate.Open(dbPath)
	require.NoError(t, err)
	_, err = graph.LoadKnowledgeGraph(diskDB, surface, bundle)
	require.NoError(t, err)
	diskDB.Close()

	diskRO, err := graph.OpenReadOnly(dbPath)
	require.NoError(t, err)
	defer diskRO.Close()

	_, memRO, _ := openLoadedMemoryStore(t)

	type testCase struct {
		name      string
		store     *graph.ReadStore
		cypher    string
		wantError bool
	}

	testCases := []testCase{
		{
			name:      "MUST refuse CREATE on OpenReadOnly disk store",
			store:     diskRO,
			cypher:    "CREATE (:Symbol {id: 'urn:markov:sym:rogue.X', name: 'X'})",
			wantError: true,
		},
		{
			name:      "MUST refuse MERGE on OpenReadOnly disk store",
			store:     diskRO,
			cypher:    "MERGE (n:Package {id: 'urn:markov:pkg:rogue'})",
			wantError: true,
		},
		{
			name:      "MUST refuse DELETE on OpenReadOnly disk store",
			store:     diskRO,
			cypher:    "MATCH (n:AntiTerm) DELETE n",
			wantError: true,
		},
		{
			name:      "MUST refuse SET on OpenReadOnly disk store",
			store:     diskRO,
			cypher:    "MATCH (n:Symbol {name: 'Lump'}) SET n.name = 'Mutated'",
			wantError: true,
		},
		{
			name:      "MUST refuse CREATE on NewReadStoreFromDB memory store",
			store:     memRO,
			cypher:    "CREATE (:Symbol {id: 'urn:markov:sym:rogue.Y'})",
			wantError: true,
		},
		{
			name:      "MUST refuse MERGE on NewReadStoreFromDB memory store",
			store:     memRO,
			cypher:    "MERGE (:AntiTerm {id: 'urn:markov:antiterm:bad'})",
			wantError: true,
		},
		{
			name:      "MUST refuse DELETE on NewReadStoreFromDB memory store",
			store:     memRO,
			cypher:    "MATCH (n:AntiTerm) DETACH DELETE n",
			wantError: true,
		},
		{
			name:      "MUST allow read query mentioning write keywords inside string literals",
			store:     memRO,
			cypher:    "MATCH (s:Symbol) WHERE NOT (s.name CONTAINS 'CREATE') RETURN count(s) AS n",
			wantError: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := tc.store.RunReadCypher(tc.cypher, nil)
			if tc.wantError {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.NotEmpty(t, res.Rows)
		})
	}
}

func TestOperatorContext(t *testing.T) {
	_, store, _ := openLoadedMemoryStore(t)

	type testCase struct {
		name string

		symbolIDOrName string

		wantErr     error
		wantID      string
		assertExtra func(t *testing.T, got *graph.OperatorCard)
	}

	testCases := []testCase{
		{
			name:           "MUST reject empty symbol identifier",
			symbolIDOrName: "   ",
			wantErr:        graph.ErrInvalidInput,
		},
		{
			name:           "MUST return ErrNotFound for unknown symbol",
			symbolIDOrName: "reduce.DoesNotExist",
			wantErr:        graph.ErrNotFound,
		},
		{
			name:           "MUST resolve reduce.Lump by qualified name with full multi-hop context",
			symbolIDOrName: "reduce.Lump",
			wantID:         "urn:markov:sym:reduce.Lump",
			assertExtra: func(t *testing.T, got *graph.OperatorCard) {
				require.Equal(t, "reduce", got.Package)
				require.Equal(t, "lump.go", got.File)
				require.Equal(t, "Function", got.Kind)
				require.NotEmpty(t, got.Precondition)
				require.Len(t, got.Throws, 1)
				require.Equal(t, "ErrInvalidPartition", got.Throws[0].Name)
				require.Len(t, got.Invariants, 1)
				require.Equal(t, "Multi-Step Commutation", got.Invariants[0].Name)
				require.Contains(t, got.Invariants[0].References, "urn:markov:sym:reduce.Lump")
				require.Len(t, got.Sources, 1)
				require.Contains(t, got.Sources[0].Citation, "Kemeny")
				require.Len(t, got.WikiPages, 1)
				require.Equal(t, "math/lumpability", got.WikiPages[0].Slug)
				require.Len(t, got.Maxims, 1)
				require.Equal(t, "Exact Quotient Compression", got.Maxims[0].Name)
				require.Len(t, got.Rules, 1)
				require.Equal(t, "pure_math_op", got.Rules[0].Scope)
				require.Len(t, got.InvariantSections, 1)
				require.Equal(t, "3.1", got.InvariantSections[0].SectionNumber)
				require.Len(t, got.ShapeConstraints, 1)
				require.Equal(t, "FunctionShape", got.ShapeConstraints[0].ShapeName)
			},
		},
		{
			name:           "MUST resolve solve.Stationary by exact URN id",
			symbolIDOrName: "urn:markov:sym:solve.Stationary",
			wantID:         "urn:markov:sym:solve.Stationary",
			assertExtra: func(t *testing.T, got *graph.OperatorCard) {
				require.Equal(t, "solve", got.Package)
				require.Len(t, got.Throws, 1)
				require.Equal(t, "ErrSingularOperator", got.Throws[0].Name)
				require.Len(t, got.Invariants, 1)
				require.Len(t, got.WikiPages, 1)
				require.Equal(t, "solve", got.WikiPages[0].Slug)
				require.Len(t, got.InvariantSections, 1)
				require.Equal(t, "4.2", got.InvariantSections[0].SectionNumber)
				require.Len(t, got.Rules, 1)
				require.Equal(t, "fallible_boundary", got.Rules[0].Scope)
			},
		},
		{
			name:           "MUST resolve delegates_to and receiver_type edges",
			symbolIDOrName: "MustLump",
			wantID:         "urn:markov:sym:reduce.MustLump",
			assertExtra: func(t *testing.T, got *graph.OperatorCard) {
				require.Equal(t, "urn:markov:sym:reduce.Lump", got.DelegatesTo)
			},
		},
		{
			name:           "MUST resolve method receiver edge for Distribution.Restrict",
			symbolIDOrName: "markov.Distribution.Restrict",
			wantID:         "urn:markov:sym:markov.Distribution.Restrict",
			assertExtra: func(t *testing.T, got *graph.OperatorCard) {
				require.Equal(t, "urn:markov:sym:markov.Distribution", got.ReceiverType)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := store.OperatorContext(tc.symbolIDOrName)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantID, got.ID)
			if tc.assertExtra != nil {
				tc.assertExtra(t, got)
			}
		})
	}
}

func TestFindOperators(t *testing.T) {
	_, store, _ := openLoadedMemoryStore(t)

	type testCase struct {
		name string

		query string
		limit int

		wantTopQualified string
		wantSourcePrefix string
	}

	testCases := []testCase{
		{
			name:             "MUST resolve SteadyState anti-term to solve.Stationary via reverse AVOIDS",
			query:            "SteadyState",
			limit:            5,
			wantTopQualified: "solve.Stationary",
			wantSourcePrefix: "antiterm:",
		},
		{
			name:             "MUST resolve spaced anti-term phrase steady state to solve.Stationary",
			query:            "steady state",
			limit:            5,
			wantTopQualified: "solve.Stationary",
			wantSourcePrefix: "antiterm:",
		},
		{
			name:             "MUST resolve direct symbol name Lump to reduce.Lump",
			query:            "Lump",
			limit:            5,
			wantTopQualified: "reduce.Lump",
			wantSourcePrefix: "symbol",
		},
		{
			name:             "MUST resolve situational maxim symptom to reduce.Trace",
			query:            "noisy internal retries",
			limit:            5,
			wantTopQualified: "reduce.Trace",
			wantSourcePrefix: "maxim:",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			hits, err := store.FindOperators(tc.query, tc.limit)
			require.NoError(t, err)
			require.NotEmpty(t, hits)
			require.Equal(t, tc.wantTopQualified, hits[0].QualifiedName)
			require.True(t, strings.HasPrefix(hits[0].MatchSource, tc.wantSourcePrefix), "got match_source=%q", hits[0].MatchSource)
		})
	}
}

func TestSearchKnowledge(t *testing.T) {
	_, store, _ := openLoadedMemoryStore(t)

	type testCase struct {
		name string

		query     string
		limit     int
		wantLabel string
	}

	testCases := []testCase{
		{
			name:      "MUST match wiki pages by concept title and body",
			query:     "Kemeny-Snell strong lumpability",
			limit:     10,
			wantLabel: "WikiPage",
		},
		{
			name:      "MUST match anti-terms with replacement guidance",
			query:     "SteadyState",
			limit:     10,
			wantLabel: "AntiTerm",
		},
		{
			name:      "MUST match runbooks by workflow description",
			query:     "surface.jsonld",
			limit:     10,
			wantLabel: "Runbook",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			hits, err := store.SearchKnowledge(tc.query, tc.limit)
			require.NoError(t, err)
			require.NotEmpty(t, hits)
			foundLabel := false
			for _, h := range hits {
				if h.Label == tc.wantLabel {
					foundLabel = true
					break
				}
			}
			require.True(t, foundLabel, "expected label %s in %+v", tc.wantLabel, hits)
		})
	}
}

func TestRulesForScope(t *testing.T) {
	_, store, _ := openLoadedMemoryStore(t)

	type testCase struct {
		name string

		scope    string
		modality string
		limit    int

		wantMinRules  int
		wantMinShapes int
		assertExtra   func(t *testing.T, rules []graph.RuleHit, shapes []graph.ShapeHit)
	}

	testCases := []testCase{
		{
			name:          "MUST filter fallible_boundary MUST rules alongside function shapes",
			scope:         "fallible_boundary",
			modality:      "MUST",
			limit:         10,
			wantMinRules:  1,
			wantMinShapes: 1,
			assertExtra: func(t *testing.T, rules []graph.RuleHit, shapes []graph.ShapeHit) {
				for _, r := range rules {
					require.Equal(t, "fallible_boundary", r.Scope)
					require.Equal(t, "MUST", r.Modality)
				}
				require.Equal(t, "Function", shapes[0].TargetClass)
			},
		},
		{
			name:          "MUST filter pure_math_op MUST_NOT rules cleanly",
			scope:         "pure_math_op",
			modality:      "MUST NOT",
			limit:         10,
			wantMinRules:  1,
			wantMinShapes: 0,
			assertExtra: func(t *testing.T, rules []graph.RuleHit, _ []graph.ShapeHit) {
				require.Equal(t, "pure_math_op", rules[0].Scope)
				require.Equal(t, "MUST_NOT", rules[0].Modality)
			},
		},
		{
			name:          "MUST return all rules and shapes when filters are empty",
			scope:         "",
			modality:      "",
			limit:         0,
			wantMinRules:  3,
			wantMinShapes: 2,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rules, shapes, err := store.RulesForScope(tc.scope, tc.modality, tc.limit)
			require.NoError(t, err)
			require.GreaterOrEqual(t, len(rules), tc.wantMinRules)
			require.GreaterOrEqual(t, len(shapes), tc.wantMinShapes)
			if tc.assertExtra != nil {
				tc.assertExtra(t, rules, shapes)
			}
		})
	}
}

func TestInvariantsForSymbolsAndAntiTerms(t *testing.T) {
	_, store, _ := openLoadedMemoryStore(t)

	invs, err := store.InvariantsForSymbols([]string{"reduce.Lump", "urn:markov:sym:solve.Stationary", "reduce.Lump"})
	require.NoError(t, err)
	require.Len(t, invs, 2)
	require.Equal(t, "reduce.Lump", invs[0].QualifiedName)
	require.Len(t, invs[0].Invariants, 1)
	require.Len(t, invs[0].InvariantSections, 1)
	require.Equal(t, "solve.Stationary", invs[1].QualifiedName)
	require.Len(t, invs[1].Throws, 1)

	antiTerms, err := store.AllAntiTerms()
	require.NoError(t, err)
	require.Equal(t, []string{"Equilibrium", "MergedBlocks", "SteadyState"}, antiTerms)
}

func TestRunReadCypher_ValueNormalization(t *testing.T) {
	_, store, _ := openLoadedMemoryStore(t)

	type testCase struct {
		name string

		cypher string
		params map[string]any

		assertRow func(t *testing.T, row []any)
	}

	testCases := []testCase{
		{
			name:   "MUST normalize relate.Node into JSON-serializable map",
			cypher: "MATCH (s:Symbol {id: $id}) RETURN s",
			params: map[string]any{"id": "urn:markov:sym:reduce.Lump"},
			assertRow: func(t *testing.T, row []any) {
				m, ok := row[0].(map[string]any)
				require.True(t, ok)
				require.Equal(t, "node", m["_type"])
				require.Contains(t, m["labels"], "Symbol")
				props, ok := m["properties"].(map[string]any)
				require.True(t, ok)
				require.Equal(t, "Lump", props["name"])
			},
		},
		{
			name:   "MUST normalize relate.Relationship into JSON-serializable map",
			cypher: "MATCH (:Symbol {id: $id})-[r:THROWS]->(:Error) RETURN r",
			params: map[string]any{"id": "urn:markov:sym:reduce.Lump"},
			assertRow: func(t *testing.T, row []any) {
				m, ok := row[0].(map[string]any)
				require.True(t, ok)
				require.Equal(t, "relationship", m["_type"])
				require.Equal(t, "THROWS", m["type"])
			},
		},
		{
			name:   "MUST normalize relate.Path into JSON-serializable slice of nodes and relationships",
			cypher: "MATCH p = (:Symbol {id: $id})-[:THROWS]->(:Error) RETURN p",
			params: map[string]any{"id": "urn:markov:sym:reduce.Lump"},
			assertRow: func(t *testing.T, row []any) {
				pathSlice, ok := row[0].([]any)
				require.True(t, ok)
				require.Len(t, pathSlice, 3)
				require.Equal(t, "node", pathSlice[0].(map[string]any)["_type"])
				require.Equal(t, "relationship", pathSlice[1].(map[string]any)["_type"])
				require.Equal(t, "node", pathSlice[2].(map[string]any)["_type"])
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := store.RunReadCypher(tc.cypher, tc.params)
			require.NoError(t, err)
			require.NotEmpty(t, res.Rows)
			tc.assertRow(t, res.Rows[0])

			encoded, err := json.Marshal(res)
			require.NoError(t, err)
			require.NotEmpty(t, encoded)
		})
	}
}

func realMarkovDir(t testing.TB) string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "markov")
	if _, err := os.Stat(filepath.Join(dir, "docs", "surface", "surface.jsonld")); err != nil {
		t.Skipf("sibling markov repo not present at %s: %v", dir, err)
	}
	return dir
}

func optionalCursorRuleDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	p := filepath.Join(home, ".cursor", "rules")
	if info, err := os.Stat(p); err == nil && info.IsDir() {
		return []string{p}
	}
	return nil
}

func TestIngestAndQueryRealMarkovKB(t *testing.T) {
	markovDir := realMarkovDir(t)
	surface, err := schema.ParseSurfaceFile(filepath.Join(markovDir, "docs", "surface", "surface.jsonld"))
	require.NoError(t, err)

	ruleDirs := optionalCursorRuleDirs()
	bundle, err := kb.LoadBundle(markovDir, ruleDirs, surface)
	require.NoError(t, err)

	dbPath := filepath.Join(t.TempDir(), "markov.rl")
	wdb, err := relate.Open(dbPath)
	require.NoError(t, err)

	stats, err := graph.LoadKnowledgeGraph(wdb, surface, bundle)
	wdb.Close()
	require.NoError(t, err)
	require.Equal(t, 5, stats.Packages)
	require.Equal(t, 22, stats.Files)
	require.Equal(t, 69, stats.Symbols)
	require.Equal(t, 4, stats.Errors)
	require.Equal(t, 80, stats.Invariants)

	store, err := graph.OpenReadOnly(dbPath)
	require.NoError(t, err)
	defer store.Close()

	counts, err := store.GraphCounts()
	require.NoError(t, err)
	require.Equal(t, int64(5), counts["Package"])
	require.Equal(t, int64(22), counts["File"])
	require.Equal(t, int64(69), counts["Symbol"])
	require.Equal(t, int64(4), counts["Error"])
	require.Equal(t, int64(80), counts["Invariant"])
	require.GreaterOrEqual(t, counts["WikiPage"], int64(40))
	require.Equal(t, int64(16), counts["Term"])
	require.GreaterOrEqual(t, counts["AntiTerm"], int64(35))
	require.GreaterOrEqual(t, counts["InvariantSection"], int64(14))
	require.Equal(t, int64(1), counts["Persona"])
	require.Equal(t, int64(6), counts["SituationalMaxim"])
	require.Equal(t, int64(1), counts["Runbook"])
	require.GreaterOrEqual(t, counts["ShapeConstraint"], int64(45))
	require.GreaterOrEqual(t, counts["Rule"], int64(20))
	require.Greater(t, counts["Edges"], int64(500))

	// Verify key operators across surface + KB multi-hop traversals.
	for _, symName := range []string{"reduce.IsStronglyLumpable", "reduce.Lump", "solve.Stationary"} {
		card, err := store.OperatorContext(symName)
		require.NoError(t, err, "OperatorContext(%s)", symName)
		require.Equal(t, symName, card.QualifiedName)
		require.NotEmpty(t, card.Signature)
		require.NotEmpty(t, card.Def)
		require.NotEmpty(t, card.Invariants)
		require.NotEmpty(t, card.WikiPages)
		require.NotEmpty(t, card.ShapeConstraints)
	}

	// Verify reverse anti-term resolution and anti-term catalog.
	steadyHits, err := store.FindOperators("SteadyState", 5)
	require.NoError(t, err)
	require.NotEmpty(t, steadyHits)
	foundStationary := false
	for _, h := range steadyHits {
		if h.QualifiedName == "solve.Stationary" {
			foundStationary = true
			break
		}
	}
	require.True(t, foundStationary, "expected solve.Stationary for SteadyState, got %+v", steadyHits)

	antiTerms, err := store.AllAntiTerms()
	require.NoError(t, err)
	require.Contains(t, antiTerms, "SteadyState")
	require.Contains(t, antiTerms, "MinimalPartition")
	require.Contains(t, antiTerms, "MergedBlocks")

	// Verify wiki derivation search.
	wikiHits, err := store.SearchKnowledge("lumpability", 10)
	require.NoError(t, err)
	require.NotEmpty(t, wikiHits)

	// Verify AGENTS + ADDEP MUST rules and SHACL shapes.
	mustRules, mustShapes, err := store.RulesForScope("", "MUST", 0)
	require.NoError(t, err)
	require.NotEmpty(t, mustRules)
	require.NotEmpty(t, mustShapes)

	hasAgentsRule := false
	hasWorkspaceRule := false
	for _, r := range mustRules {
		if r.Source == "AGENTS.md" {
			hasAgentsRule = true
		}
		if strings.HasPrefix(r.Source, "workspace/") {
			hasWorkspaceRule = true
		}
	}
	require.True(t, hasAgentsRule, "expected AGENTS.md MUST rule")
	if len(ruleDirs) > 0 {
		require.True(t, hasWorkspaceRule, "expected workspace/ADDEP MUST rule when ~/.cursor/rules is present")
	}

	// Verify reopened .rl bundle enforces OpenReadOnly at Relate engine boundary.
	_, err = store.RunReadCypher("CREATE (:Rogue {id: 'urn:rogue:1'})", nil)
	require.Error(t, err)
}

func BenchmarkIngestFullKB(b *testing.B) {
	markovDir := realMarkovDir(b)
	surface, err := schema.ParseSurfaceFile(filepath.Join(markovDir, "docs", "surface", "surface.jsonld"))
	require.NoError(b, err)
	bundle, err := kb.LoadBundle(markovDir, optionalCursorRuleDirs(), surface)
	require.NoError(b, err)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		db, err := relate.Open(":memory:")
		require.NoError(b, err)
		_, err = graph.LoadKnowledgeGraph(db, surface, bundle)
		require.NoError(b, err)
		db.Close()
	}
}

func BenchmarkOperatorContext(b *testing.B) {
	markovDir := realMarkovDir(b)
	surface, err := schema.ParseSurfaceFile(filepath.Join(markovDir, "docs", "surface", "surface.jsonld"))
	require.NoError(b, err)
	bundle, err := kb.LoadBundle(markovDir, optionalCursorRuleDirs(), surface)
	require.NoError(b, err)

	db, err := relate.Open(":memory:")
	require.NoError(b, err)
	defer db.Close()
	_, err = graph.LoadKnowledgeGraph(db, surface, bundle)
	require.NoError(b, err)
	store := graph.NewReadStoreFromDB(db)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		card, err := store.OperatorContext("reduce.Lump")
		if err != nil {
			b.Fatal(err)
		}
		if card.QualifiedName != "reduce.Lump" {
			b.Fatalf("unexpected symbol: %s", card.QualifiedName)
		}
	}
}

func BenchmarkRulesForScope(b *testing.B) {
	markovDir := realMarkovDir(b)
	surface, err := schema.ParseSurfaceFile(filepath.Join(markovDir, "docs", "surface", "surface.jsonld"))
	require.NoError(b, err)
	bundle, err := kb.LoadBundle(markovDir, optionalCursorRuleDirs(), surface)
	require.NoError(b, err)

	db, err := relate.Open(":memory:")
	require.NoError(b, err)
	defer db.Close()
	_, err = graph.LoadKnowledgeGraph(db, surface, bundle)
	require.NoError(b, err)
	store := graph.NewReadStoreFromDB(db)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rules, shapes, err := store.RulesForScope("fallible_boundary", "MUST", 20)
		if err != nil {
			b.Fatal(err)
		}
		if len(rules) == 0 || len(shapes) == 0 {
			b.Fatalf("expected rules and shapes, got %d/%d", len(rules), len(shapes))
		}
	}
}
