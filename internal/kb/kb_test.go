package kb_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stephen-mcelhose/markov-oracle/internal/kb"
	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func minimalTestSurface(t testing.TB) *schema.SurfaceGraph {
	t.Helper()
	raw := `{
  "@id": "urn:markov:surface",
  "@type": "SurfaceGraph",
  "module": "github.com/stephen-mcelhose/markov",
  "layer1": {
    "@id": "urn:markov:pkg:markov",
    "@type": "Package",
    "package": "markov",
    "importPath": "github.com/stephen-mcelhose/markov",
    "dir": ".",
    "files": ["errors.go", "kernel.go", "distribution.go", "partition.go"],
    "errors": {
      "@id": "urn:markov:file:markov/errors.go",
      "@type": "File",
      "path": "errors.go",
      "symbols": [
        {
          "@id": "urn:markov:sym:markov.ErrNotStochastic",
          "@type": "Error",
          "name": "ErrNotStochastic",
          "signature": "var ErrNotStochastic error"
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
          "signature": "type Kernel struct { P *mat.Dense }"
        },
        {
          "@id": "urn:markov:sym:markov.NewKernel",
          "@type": "Function",
          "name": "NewKernel",
          "signature": "func NewKernel(P *mat.Dense) (*Kernel, error)",
          "def": "$P_{i,j} \\ge 0$",
          "invariants": [
            {"@id": "urn:markov:inv:markov.NewKernel.Row_Stochasticity", "@type": "Invariant", "name": "Row Stochasticity", "expr": "$\\sum_j P_{i,j}=1$"}
          ]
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
    },
    "partition": {
      "@id": "urn:markov:file:markov/partition.go",
      "@type": "File",
      "path": "partition.go",
      "symbols": [
        {
          "@id": "urn:markov:sym:markov.Partition",
          "@type": "Type",
          "name": "Partition",
          "signature": "type Partition [][]int"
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
    "files": ["trace.go", "lump.go", "bisim.go"],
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
          "def": "$P_A = a + b(I-c)^{-1}d$",
          "invariants": [
            {"@id": "urn:markov:inv:reduce.Trace.Tower_Law", "@type": "Invariant", "name": "Tower Law", "expr": "$\\text{Trace}(\\text{Trace}(P, A), B) = \\text{Trace}(P, B)$"}
          ]
        },
        {
          "@id": "urn:markov:sym:reduce.TraceReward",
          "@type": "Function",
          "name": "TraceReward",
          "signature": "func TraceReward(k *markov.Kernel, rewards []float64, subset []int, tol float64) ([]float64, error)",
          "def": "$r_A$"
        }
      ]
    },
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
          "def": "$\\hat{P}=UPV$"
        }
      ]
    },
    "bisim": {
      "@id": "urn:markov:file:reduce/bisim.go",
      "@type": "File",
      "path": "bisim.go",
      "symbols": [
        {
          "@id": "urn:markov:sym:reduce.CoarsestPartition",
          "@type": "Function",
          "name": "CoarsestPartition",
          "signature": "func CoarsestPartition(k *markov.Kernel, initial markov.Partition, tol float64) (markov.Partition, error)",
          "def": "$\\mathcal{B}^*$"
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
          "def": "$\\pi P = \\pi$",
          "invariants": [
            {"@id": "urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point", "@type": "Invariant", "name": "Left Eigenvector Fixed Point", "expr": "$\\|\\pi P - \\pi\\|_1 \\le \\varepsilon$"}
          ]
        }
      ]
    }
  }
}`
	g, err := schema.ParseSurface(strings.NewReader(raw))
	require.NoError(t, err)
	return g
}

func intPtr(v int) *int { return &v }

func TestRuleModalityValid(t *testing.T) {
	type testCase struct {
		name     string
		modality kb.RuleModality
		want     bool
	}

	testCases := []testCase{
		{name: "MUST is valid", modality: kb.ModalityMust, want: true},
		{name: "MUST_NOT is valid", modality: kb.ModalityMustNot, want: true},
		{name: "SHOULD is valid", modality: kb.ModalityShould, want: true},
		{name: "SHOULD_NOT is valid", modality: kb.ModalityShouldNot, want: true},
		{name: "MAY is valid", modality: kb.ModalityMay, want: true},
		{name: "INFO is valid", modality: kb.ModalityInfo, want: true},
		{name: "empty modality is invalid", modality: "", want: false},
		{name: "arbitrary string is invalid", modality: kb.RuleModality("REQUIRED"), want: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, tc.modality.Valid())
		})
	}
}

func TestParseWikiPage(t *testing.T) {
	surface := minimalTestSurface(t)

	type testCase struct {
		name string

		relPath string
		content string

		wantErr      error
		wantID       string
		wantCategory string
		wantPageType string
		wantTags     []string
		wantLinks    []string
		wantPackages []string
		wantSymbols  []string
	}

	testCases := []testCase{
		{
			name:    "MUST reject unclosed YAML frontmatter",
			relPath: "broken.md",
			content: "---\ntype: concept\ntitle: Unclosed\n# Heading\n",
			wantErr: kb.ErrInvalidFrontmatter,
		},
		{
			name:    "MUST reject malformed YAML frontmatter",
			relPath: "bad-yaml.md",
			content: "---\ntags: [unclosed\n---\n# Body\n",
			wantErr: kb.ErrInvalidFrontmatter,
		},
		{
			name:         "MUST treat structural pages lacking frontmatter cleanly",
			relPath:      "AGENTS.md",
			content:      "# Wiki Schema\n\nUse `[Title](page.md)` format. See [core.md](core.md) and [persona](../personas/dreyfus-stage-2.md).\n",
			wantID:       "urn:markov:wiki:AGENTS",
			wantCategory: "root",
			wantPageType: "structural",
			wantLinks:    []string{"urn:markov:wiki:core"},
		},
		{
			name:         "MUST decode single-quoted YAML tags and ignore external links and anchors",
			relPath:      "math/lumpability.md",
			content:      "---\ntype: concept\ntitle: \"Lumpability\"\ndescription: \"Strong lumpability\"\nresource: \"https://example.org\"\ntags: ['math', 'lumpability']\ntimestamp: \"2026-11-14T06:43:02Z\"\n---\n\n# Lumpability\n\nSee [reduce](../reduce.md#lump), [Wikipedia](https://en.wikipedia.org/wiki/Lumpability), and [Local](#top). Uses `reduce.Lump`.\n",
			wantID:       "urn:markov:wiki:math/lumpability",
			wantCategory: "math",
			wantPageType: "concept",
			wantTags:     []string{"math", "lumpability"},
			wantLinks:    []string{"urn:markov:wiki:reduce"},
			wantPackages: []string{"urn:markov:pkg:reduce"},
			wantSymbols:  []string{"urn:markov:sym:reduce.Lump"},
		},
		{
			name:         "MUST map core.md slug to markov package and resolve short and qualified symbols",
			relPath:      "core.md",
			content:      "---\ntype: concept\ntitle: Core\ndescription: Core types\ntags: [kernel, core]\ntimestamp: 2026-11-14T17:05:32Z\n---\n\n# Core\n\nCovers `Kernel`, `Restrict(subset, tol)`, and `solve.Stationary`. See [reduce.md](reduce.md).\n",
			wantID:       "urn:markov:wiki:core",
			wantCategory: "root",
			wantPageType: "concept",
			wantTags:     []string{"kernel", "core"},
			wantLinks:    []string{"urn:markov:wiki:reduce"},
			wantPackages: []string{"urn:markov:pkg:markov", "urn:markov:pkg:solve"},
			wantSymbols: []string{
				"urn:markov:sym:markov.Distribution.Restrict",
				"urn:markov:sym:markov.Kernel",
				"urn:markov:sym:solve.Stationary",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := kb.ParseWikiPage(tc.relPath, tc.content, surface)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantID, got.ID)
			require.Equal(t, tc.wantCategory, got.Category)
			require.Equal(t, tc.wantPageType, got.PageType)
			require.Equal(t, tc.wantTags, got.Tags)
			require.Equal(t, tc.wantLinks, got.LinksTo)
			require.Equal(t, tc.wantPackages, got.DocumentsPackages)
			require.Equal(t, tc.wantSymbols, got.DocumentsSymbols)
		})
	}
}

func TestParseGlossary(t *testing.T) {
	surface := minimalTestSurface(t)
	wikiPages := []kb.WikiPage{
		{ID: "urn:markov:wiki:core", Slug: "core", PageType: "concept", Tags: []string{"kernel", "core"}},
		{ID: "urn:markov:wiki:math/bisimulation", Slug: "math/bisimulation", PageType: "concept", Tags: []string{"bisimulation"}},
	}

	type testCase struct {
		name string

		content string

		wantTerms     int
		wantAntiTerms int
		assertExtra   func(t *testing.T, terms []kb.Term, anti []kb.AntiTerm)
	}

	testCases := []testCase{
		{
			name: "MUST split Avoid lists without spaces after commas and trim whitespace",
			content: `## Language

### Model Order Reduction

**CoarsestPartition (Bisimulation Quotient)**:
The largest partition refining an initial partition.
_Avoid_: MinimalPartition,MergedBlocks
`,
			wantTerms:     1,
			wantAntiTerms: 2,
			assertExtra: func(t *testing.T, terms []kb.Term, anti []kb.AntiTerm) {
				require.Equal(t, "urn:markov:term:coarsest-partition", terms[0].ID)
				require.Equal(t, "Model Order Reduction", terms[0].Category)
				require.Equal(t, []string{"MergedBlocks", "MinimalPartition"}, terms[0].AvoidTerms)
				require.Contains(t, terms[0].MapsToSymbols, "urn:markov:sym:reduce.CoarsestPartition")
				require.Equal(t, "urn:markov:antiterm:merged-blocks", anti[0].ID)
				require.Equal(t, "urn:markov:antiterm:minimal-partition", anti[1].ID)
				require.Equal(t, []string{"urn:markov:term:coarsest-partition"}, anti[1].AvoidedBy)
			},
		},
		{
			name: "MUST deduplicate shared anti-terms across multiple canonical terms",
			content: `## Language

### Core Algebraic Primitives

**Kernel**:
Transition matrix.
_Avoid_: Graph, Matrix

**StationaryDistribution**:
Left eigenvector.
_Avoid_: Matrix, SteadyState
`,
			wantTerms:     2,
			wantAntiTerms: 3,
			assertExtra: func(t *testing.T, terms []kb.Term, anti []kb.AntiTerm) {
				byName := make(map[string]kb.AntiTerm)
				for _, a := range anti {
					byName[a.Name] = a
				}
				require.Equal(t, []string{"urn:markov:term:kernel", "urn:markov:term:stationary-distribution"}, byName["Matrix"].AvoidedBy)
				require.Contains(t, terms[0].MapsToWiki, "urn:markov:wiki:core")
				require.Contains(t, terms[1].MapsToSymbols, "urn:markov:sym:solve.Stationary")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			terms, anti := kb.ParseGlossary(tc.content, surface, wikiPages)
			require.Len(t, terms, tc.wantTerms)
			require.Len(t, anti, tc.wantAntiTerms)
			if tc.assertExtra != nil {
				tc.assertExtra(t, terms, anti)
			}
		})
	}
}

func TestParseInvariants(t *testing.T) {
	surface := minimalTestSurface(t)

	type testCase struct {
		name string

		content string

		wantCount   int
		assertExtra func(t *testing.T, got []kb.InvariantSection)
	}

	testCases := []testCase{
		{
			name: "MUST parse numbered sections with PropertyTestPrefix, package inference, and surface links",
			content: `# Mathematical Invariants

## 1. Core Kernel & Partition Invariants (` + "`markov`" + `)

### 1.1 Row Stochasticity
Every valid ` + "`Kernel`" + ` satisfies:
$$P_{i,j} \ge -\varepsilon$$

## 2. Temporal Censoring Invariants (` + "`markov/reduce`" + ` — ` + "`Trace`" + `)

### 2.2 Tower Law (Transitivity of Censoring)
$$\text{Trace}(\text{Trace}(P, A), B) = \text{Trace}(P, B)$$

## 4. Compositional & Cross-Package Invariants

### 4.2 Solver Consistency (` + "`markov/solve`" + `)
Every returned stationary vector satisfies $\|\pi P - \pi\|_1 \le \varepsilon$.
`,
			wantCount: 3,
			assertExtra: func(t *testing.T, got []kb.InvariantSection) {
				require.Equal(t, "urn:markov:invsec:1.1", got[0].ID)
				require.Equal(t, "markov", got[0].Package)
				require.Equal(t, "TestProperty_1_1_", got[0].PropertyTestPrefix)
				require.Contains(t, got[0].Formula, `P_{i,j}`)
				require.Contains(t, got[0].GovernsSymbols, "urn:markov:sym:markov.Kernel")
				require.Contains(t, got[0].GovernsInvariants, "urn:markov:inv:markov.NewKernel.Row_Stochasticity")

				require.Equal(t, "urn:markov:invsec:2.2", got[1].ID)
				require.Equal(t, "reduce", got[1].Package)
				require.Equal(t, "TestProperty_2_2_", got[1].PropertyTestPrefix)
				require.Contains(t, got[1].GovernsSymbols, "urn:markov:sym:reduce.Trace")
				require.Contains(t, got[1].GovernsInvariants, "urn:markov:inv:reduce.Trace.Tower_Law")

				require.Equal(t, "urn:markov:invsec:4.2", got[2].ID)
				require.Equal(t, "solve", got[2].Package)
				require.Equal(t, "TestProperty_4_2_", got[2].PropertyTestPrefix)
				require.Contains(t, got[2].GovernsSymbols, "urn:markov:sym:solve.Stationary")
				require.Contains(t, got[2].GovernsInvariants, "urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := kb.ParseInvariants(tc.content, surface)
			require.Len(t, got, tc.wantCount)
			if tc.assertExtra != nil {
				tc.assertExtra(t, got)
			}
		})
	}
}

func TestParsePersona(t *testing.T) {
	surface := minimalTestSurface(t)

	type testCase struct {
		name string

		slug    string
		content string

		wantErr     error
		wantMaxims  int
		wantBridge  int
		assertExtra func(t *testing.T, got kb.Persona)
	}

	testCases := []testCase{
		{
			name:    "MUST reject persona lacking OKF frontmatter",
			slug:    "missing-fm",
			content: "# No Frontmatter\n",
			wantErr: kb.ErrInvalidFrontmatter,
		},
		{
			name:    "MUST reject persona with malformed YAML frontmatter",
			slug:    "bad-fm",
			content: "---\ntags: [bad\n---\n# Bad\n",
			wantErr: kb.ErrInvalidFrontmatter,
		},
		{
			name: "MUST parse vocabulary bridge and situational maxims while ignoring template code blocks",
			slug: "dreyfus-stage-2",
			content: "---\ntype: persona\ntitle: Dreyfus Stage 2\ndescription: Advanced Beginner persona\nstage: Dreyfus Stage 2 (Advanced Beginner)\ntimestamp: 2026-11-14T19:08:00Z\n---\n\n" +
				"## 3. Mental Model & Vocabulary Bridge\n\n" +
				"| Symptom | Math | Operator |\n| :--- | :--- | :--- |\n" +
				"| Noisy retries | Schur censoring $P_A$ | `reduce.Trace`, `reduce.TraceReward` |\n\n" +
				"## 4. Situational Maxims\n\n" +
				"1. **Temporal Censoring (`reduce.Trace`)**: *\"When internal retries clutter metrics, use `reduce.Trace` and `reduce.TraceReward`.\"* \n\n" +
				"## 7. Persona Document Template\n\n```markdown\n## 3. Mental Model & Vocabulary Bridge\n## 4. Situational Maxims\n```\n",
			wantMaxims: 1,
			wantBridge: 1,
			assertExtra: func(t *testing.T, got kb.Persona) {
				require.Equal(t, "urn:markov:persona:dreyfus-stage-2", got.ID)
				require.Equal(t, "Dreyfus Stage 2 (Advanced Beginner)", got.Stage)
				require.Equal(t, "urn:markov:maxim:dreyfus-stage-2:1", got.Maxims[0].ID)
				require.Equal(t, "Noisy retries", got.Maxims[0].TriggerSymptom)
				require.Equal(t, "Schur censoring $P_A$", got.Maxims[0].MathObject)
				require.Contains(t, got.Maxims[0].AppliesToPackages, "urn:markov:pkg:reduce")
				require.Contains(t, got.Maxims[0].AppliesToSymbols, "urn:markov:sym:reduce.Trace")
				require.Contains(t, got.Maxims[0].AppliesToSymbols, "urn:markov:sym:reduce.TraceReward")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := kb.ParsePersona(tc.slug, tc.content, surface)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, got.Maxims, tc.wantMaxims)
			require.Len(t, got.VocabularyBridge, tc.wantBridge)
			if tc.assertExtra != nil {
				tc.assertExtra(t, got)
			}
		})
	}
}

func TestParseRunbook(t *testing.T) {
	surface := minimalTestSurface(t)

	type testCase struct {
		name string

		slug    string
		content string

		wantErr     error
		assertExtra func(t *testing.T, got kb.Runbook)
	}

	testCases := []testCase{
		{
			name:    "MUST reject runbook lacking OKF frontmatter",
			slug:    "no-fm",
			content: "# Missing Frontmatter\n",
			wantErr: kb.ErrInvalidFrontmatter,
		},
		{
			name: "MUST extract operational sections and ignore fenced template headings",
			slug: "surface-workflow",
			content: "---\ntype: runbook\ntitle: Surface Workflow\ndescription: How to update surface.jsonld\ntimestamp: 2026-11-14T19:22:00Z\n---\n\n" +
				"## 1. When to Use This Runbook\nUse when inspecting `reduce.Lump`.\n\n" +
				"## 2. Preconditions\nGo toolchain installed.\n\n" +
				"## 3. Step-by-Step Procedure\nRun `make docs-gen`.\n\n" +
				"## 4. Verification\nRun `make check`.\n\n" +
				"## 6. Runbook Template\n```markdown\n## 1. When to Use This Runbook\n## 4. Verification\n```\n",
			assertExtra: func(t *testing.T, got kb.Runbook) {
				require.Equal(t, "urn:markov:runbook:surface-workflow", got.ID)
				require.Contains(t, got.WhenToUse, "reduce.Lump")
				require.Contains(t, got.Preconditions, "Go toolchain")
				require.Contains(t, got.Steps, "make docs-gen")
				require.Contains(t, got.Verification, "make check")
				require.Contains(t, got.CoversPackages, "urn:markov:pkg:reduce")
				require.Contains(t, got.CoversSymbols, "urn:markov:sym:reduce.Lump")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := kb.ParseRunbook(tc.slug, tc.content, surface)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			if tc.assertExtra != nil {
				tc.assertExtra(t, got)
			}
		})
	}
}

func TestClassifyModality(t *testing.T) {
	type testCase struct {
		name string
		text string
		want kb.RuleModality
	}

	testCases := []testCase{
		{
			name: "MUST classify MUST NOT before MUST",
			text: "Math operations MUST NOT return errors; they MUST be MATHable.",
			want: kb.ModalityMustNot,
		},
		{
			name: "MUST classify MUST when no MUST NOT is present",
			text: "Constructors MUST return error rather than panicking.",
			want: kb.ModalityMust,
		},
		{
			name: "MUST classify SHOULD NOT before SHOULD",
			text: "Helpers SHOULD NOT panic even though callers SHOULD validate inputs.",
			want: kb.ModalityShouldNot,
		},
		{
			name: "MUST classify SHOULD when no stronger keyword is present",
			text: "Core fallible operations SHOULD provide Must helpers and MAY defer examples.",
			want: kb.ModalityShould,
		},
		{
			name: "MUST classify MAY when only MAY is present",
			text: "Examples MAY be deferred until a second pass.",
			want: kb.ModalityMay,
		},
		{
			name: "MUST classify lowercase prose without uppercase RFC 2119 keywords as INFO",
			text: "Errors should be defined and exported; users may inspect them.",
			want: kb.ModalityInfo,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, kb.ClassifyModality(tc.text))
		})
	}
}

func TestParseAgentsRules(t *testing.T) {
	surface := minimalTestSurface(t)

	type testCase struct {
		name string

		source  string
		content string

		assertExtra func(t *testing.T, rules []kb.Rule)
	}

	testCases := []testCase{
		{
			name:   "MUST preserve fallible_boundary vs pure_math_op scopes and merge indented continuations",
			source: "AGENTS.md",
			content: `# Discipline

## API

1. Constructors MUST return ` + "`error`" + ` rather than panicking (` + "`NewKernel`" + `).
2. Math MUST be Mathable, don't return errors from math operations.

## Errors

1. Constructors SHOULD return (T, error) and MUST NOT panic.
  - Provide Must* helpers when preconditions are guaranteed.
2. Math operations MUST NOT return errors; they MUST be MATHable.

## Tests

1. MUST NOT name test functions using RFC2119 language.
`,
			assertExtra: func(t *testing.T, rules []kb.Rule) {
				byID := make(map[string]kb.Rule)
				for _, r := range rules {
					byID[r.ID] = r
				}
				require.Equal(t, "fallible_boundary", byID["urn:markov:rule:agents:api:1"].Scope)
				require.Equal(t, kb.ModalityMust, byID["urn:markov:rule:agents:api:1"].Modality)
				require.Contains(t, byID["urn:markov:rule:agents:api:1"].GovernsTargets, "urn:markov:sym:markov.NewKernel")

				require.Equal(t, "pure_math_op", byID["urn:markov:rule:agents:api:2"].Scope)
				require.Equal(t, kb.ModalityMust, byID["urn:markov:rule:agents:api:2"].Modality)

				require.Equal(t, "fallible_boundary", byID["urn:markov:rule:agents:errors:1"].Scope)
				require.Equal(t, kb.ModalityMustNot, byID["urn:markov:rule:agents:errors:1"].Modality)
				require.Contains(t, byID["urn:markov:rule:agents:errors:1"].Body, "Must*")

				require.Equal(t, "pure_math_op", byID["urn:markov:rule:agents:errors:2"].Scope)
				require.Equal(t, kb.ModalityMustNot, byID["urn:markov:rule:agents:errors:2"].Modality)

				require.Equal(t, "tests", byID["urn:markov:rule:agents:tests:1"].Scope)
				require.Equal(t, kb.ModalityMustNot, byID["urn:markov:rule:agents:tests:1"].Modality)
			},
		},
		{
			name:   "MUST assign wiki scope for docs/wiki/AGENTS.md conventions",
			source: "docs/wiki/AGENTS.md",
			content: `# Wiki Schema

## Conventions

- **Frontmatter**: OKF fields MUST be valid YAML.
- **Cross-references**: relative markdown links only.

## Page Map

| Page | Covers |
| --- | --- |
| core.md | markov |
`,
			assertExtra: func(t *testing.T, rules []kb.Rule) {
				require.Len(t, rules, 2)
				for _, r := range rules {
					require.Equal(t, "wiki", r.Scope)
					require.True(t, strings.HasPrefix(r.ID, "urn:markov:rule:wiki-agents:"))
				}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := kb.ParseAgentsRules(tc.source, tc.content, surface)
			tc.assertExtra(t, got)
		})
	}
}

func TestParseWorkspaceRuleFile(t *testing.T) {
	surface := minimalTestSurface(t)

	type testCase struct {
		name string

		filename string
		content  string

		wantErr   error
		wantCount int
		wantMod   kb.RuleModality
	}

	testCases := []testCase{
		{
			name:     "MUST reject workspace rule with malformed YAML frontmatter",
			filename: "broken.mdc",
			content:  "---\ndescription: [bad\n---\n# Title\n",
			wantErr:  kb.ErrInvalidFrontmatter,
		},
		{
			name:      "MUST parse mdc rule with frontmatter into workspace-scoped section rules",
			filename:  "go-addep-rapid.mdc",
			content:   "---\ndescription: ADDEP protocol\nalwaysApply: true\n---\n\n# ADDEP\n\n## Guardrails\nYou MUST NOT write production code without a plan.\n\n## Examples\nExamples SHOULD stay plain.\n",
			wantCount: 2,
			wantMod:   kb.ModalityMustNot,
		},
		{
			name:      "MUST parse mdc rule lacking frontmatter and level-2 headings into one rule",
			filename:  "reminder.mdc",
			content:   "# Reminder\n\nCheck workflow periodically.\n",
			wantCount: 1,
			wantMod:   kb.ModalityInfo,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := kb.ParseWorkspaceRuleFile(tc.filename, tc.content, surface)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, got, tc.wantCount)
			require.Equal(t, "workspace", got[0].Scope)
			require.Equal(t, tc.wantMod, got[0].Modality)
		})
	}
}

func TestParseSHACL(t *testing.T) {
	type testCase struct {
		name string

		sourceFile string
		ttl        string

		wantErr     error
		wantCount   int
		assertExtra func(t *testing.T, got []kb.ShapeConstraint)
	}

	testCases := []testCase{
		{
			name:       "MUST reject TTL with no NodeShapes",
			sourceFile: "empty.shacl.ttl",
			ttl:        "@prefix sh: <http://www.w3.org/ns/shacl#> .\n# comment only\n",
			wantErr:    kb.ErrInvalidSHACL,
		},
		{
			name:       "MUST reject unclosed sh:property block",
			sourceFile: "unclosed.shacl.ttl",
			ttl:        "markov:TestShape\n    sh:targetClass markov:Test ;\n    sh:property [\n        sh:path markov:name ;\n",
			wantErr:    kb.ErrInvalidSHACL,
		},
		{
			name:       "MUST reject invalid regex in sh:pattern",
			sourceFile: "bad-regex.shacl.ttl",
			ttl:        "markov:TestShape\n    sh:targetClass markov:Test ;\n    sh:property [\n        sh:path markov:name ;\n        sh:pattern \"[unclosed\" ;\n    ] .\n",
			wantErr:    kb.ErrInvalidSHACL,
		},
		{
			name:       "MUST reject sh:property block missing sh:path",
			sourceFile: "no-path.shacl.ttl",
			ttl:        "markov:TestShape\n    sh:targetClass markov:Test ;\n    sh:property [\n        sh:minCount 1 ;\n    ] .\n",
			wantErr:    kb.ErrInvalidSHACL,
		},
		{
			name:       "MUST extract ShapeConstraint fields accurately from sh:property blocks",
			sourceFile: "docs/surface/surface.shacl.ttl",
			ttl: `@prefix sh: <http://www.w3.org/ns/shacl#> .
@prefix markov: <https://github.com/stephen-mcelhose/markov/vocab#> .

markov:FunctionShape
    a sh:NodeShape ;
    sh:targetClass markov:Function ;
    sh:pattern "^urn:markov:sym:[a-z0-9]+\\.[A-Z][A-Za-z0-9]*$" ;
    sh:property [
        sh:path markov:def ;
        sh:datatype xsd:string ;
        sh:minCount 1 ;
        sh:maxCount 1 ;
        sh:pattern "\\$.+\\$" ;
        sh:message "Function MUST have a mathematical definition (def) containing LaTeX $...$." ;
    ] ;
    sh:property [
        sh:path markov:references ;
        sh:nodeKind sh:IRI ;
        sh:message "Function references MUST be valid symbol IRIs." ;
    ] .
`,
			wantCount: 2,
			assertExtra: func(t *testing.T, got []kb.ShapeConstraint) {
				require.Equal(t, "urn:markov:shacl:FunctionShape.def", got[0].ID)
				require.Equal(t, "FunctionShape", got[0].ShapeName)
				require.Equal(t, "Function", got[0].TargetClass)
				require.Equal(t, "def", got[0].Path)
				require.Equal(t, `\$.+\$`, got[0].Pattern)
				require.Equal(t, intPtr(1), got[0].MinCount)
				require.Equal(t, intPtr(1), got[0].MaxCount)
				require.Contains(t, got[0].Message, "MUST have a mathematical definition")
				require.Equal(t, "docs/surface/surface.shacl.ttl", got[0].SourceFile)

				require.Equal(t, "urn:markov:shacl:FunctionShape.references", got[1].ID)
				require.Nil(t, got[1].MinCount)
				require.Nil(t, got[1].MaxCount)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := kb.ParseSHACL(tc.sourceFile, tc.ttl)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, got, tc.wantCount)
			if tc.assertExtra != nil {
				tc.assertExtra(t, got)
			}
		})
	}
}

func TestValidateBundle(t *testing.T) {
	type testCase struct {
		name    string
		bundle  *kb.KnowledgeBundle
		wantErr error
	}

	testCases := []testCase{
		{
			name:    "MUST reject nil bundle",
			bundle:  nil,
			wantErr: kb.ErrInvalidBundle,
		},
		{
			name: "MUST reject rule with invalid modality",
			bundle: &kb.KnowledgeBundle{
				Rules: []kb.Rule{{ID: "urn:markov:rule:x:1", Modality: kb.RuleModality("INVALID")}},
			},
			wantErr: kb.ErrInvalidBundle,
		},
		{
			name: "MUST reject duplicate node IDs in bundle",
			bundle: &kb.KnowledgeBundle{
				WikiPages: []kb.WikiPage{
					{ID: "urn:markov:wiki:dup"},
					{ID: "urn:markov:wiki:dup"},
				},
			},
			wantErr: kb.ErrDuplicateID,
		},
		{
			name: "MUST accept valid bundle with closed modalities and unique IDs",
			bundle: &kb.KnowledgeBundle{
				WikiPages: []kb.WikiPage{{ID: "urn:markov:wiki:core"}},
				Rules:     []kb.Rule{{ID: "urn:markov:rule:agents:api:1", Modality: kb.ModalityMust}},
			},
			wantErr: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := kb.ValidateBundle(tc.bundle)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestProperty_KBClosedModalityAndUniqueIDs(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		tokens := rapid.SliceOfN(
			rapid.SampledFrom([]string{
				"MUST NOT", "MUST", "SHOULD NOT", "SHOULD", "MAY",
				"must", "should", "may", "Kernel", "Trace", "Lump",
			}),
			1, 8,
		).Draw(rt, "tokens")
		sentence := strings.Join(tokens, " ")
		mod := kb.ClassifyModality(sentence)
		require.True(rt, mod.Valid())

		hasToken := func(target string) bool {
			for _, tok := range tokens {
				if tok == target {
					return true
				}
			}
			return false
		}
		switch {
		case hasToken("MUST NOT"):
			require.Equal(rt, kb.ModalityMustNot, mod)
		case hasToken("MUST"):
			require.Equal(rt, kb.ModalityMust, mod)
		case hasToken("SHOULD NOT"):
			require.Equal(rt, kb.ModalityShouldNot, mod)
		case hasToken("SHOULD"):
			require.Equal(rt, kb.ModalityShould, mod)
		case hasToken("MAY"):
			require.Equal(rt, kb.ModalityMay, mod)
		default:
			require.Equal(rt, kb.ModalityInfo, mod)
		}

		// Build synthetic glossary + rules + SHACL bundle and verify closed
		// modalities and global ID uniqueness.
		nTerms := rapid.IntRange(1, 5).Draw(rt, "nTerms")
		sep := rapid.SampledFrom([]string{",", ", ", " , "}).Draw(rt, "sep")
		var gloss strings.Builder
		gloss.WriteString("## Language\n\n### Core\n\n")
		for i := 0; i < nTerms; i++ {
			fmt.Fprintf(&gloss, "**Term%d**:\nDefinition %d.\n_Avoid_: Bad%dA%sBad%dB\n\n", i, i, i, sep, i)
		}
		terms, anti := kb.ParseGlossary(gloss.String(), nil, nil)

		agentsMD := fmt.Sprintf("# Rules\n\n## API\n\n1. %s\n\n## Tests\n\n1. %s\n", sentence, sentence)
		rules := kb.ParseAgentsRules("AGENTS.md", agentsMD, nil)

		shaclTTL := "markov:GenShape\n    sh:targetClass markov:Gen ;\n    sh:property [\n        sh:path markov:name ;\n        sh:minCount 1 ;\n        sh:message \"MUST have name\" ;\n    ] .\n"
		constraints, err := kb.ParseSHACL("gen.shacl.ttl", shaclTTL)
		require.NoError(rt, err)

		bundle := &kb.KnowledgeBundle{
			Terms:            terms,
			AntiTerms:        anti,
			Rules:            rules,
			ShapeConstraints: constraints,
		}
		require.NoError(rt, kb.ValidateBundle(bundle))
	})
}

func realMarkovDir(t testing.TB) string {
	t.Helper()
	if envDir := os.Getenv("MARKOV_DIR"); envDir != "" {
		if _, err := os.Stat(filepath.Join(envDir, "docs", "surface", "surface.jsonld")); err == nil {
			return envDir
		}
	}
	for _, dir := range []string{
		filepath.Join("..", "..", "..", "markov"),
		filepath.Join("..", "..", "..", "..", "..", "markov"),
	} {
		if _, err := os.Stat(filepath.Join(dir, "docs", "surface", "surface.jsonld")); err == nil {
			return dir
		}
	}
	t.Skip("sibling markov repo not present; set MARKOV_DIR to run real bundle test")
	return ""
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

func TestLoadRealMarkovBundle(t *testing.T) {
	markovDir := realMarkovDir(t)
	surface, err := schema.ParseSurfaceFile(filepath.Join(markovDir, "docs", "surface", "surface.jsonld"))
	require.NoError(t, err)

	bundle, err := kb.LoadBundle(markovDir, optionalCursorRuleDirs(), surface)
	require.NoError(t, err)
	require.NotNil(t, bundle)

	require.GreaterOrEqual(t, len(bundle.WikiPages), 40)
	require.Len(t, bundle.Terms, 16)
	require.GreaterOrEqual(t, len(bundle.AntiTerms), 35)
	require.GreaterOrEqual(t, len(bundle.InvariantSections), 14)
	require.Len(t, bundle.Personas, 1)
	require.Len(t, bundle.Personas[0].Maxims, 6)
	require.Len(t, bundle.Personas[0].VocabularyBridge, 5)
	require.Len(t, bundle.Runbooks, 1)
	require.GreaterOrEqual(t, len(bundle.ShapeConstraints), 45)
	require.GreaterOrEqual(t, len(bundle.Rules), 20)

	// Verify structural wiki pages and package-slug resolution.
	wikiBySlug := make(map[string]kb.WikiPage, len(bundle.WikiPages))
	for _, p := range bundle.WikiPages {
		wikiBySlug[p.Slug] = p
	}
	for _, structural := range []string{"AGENTS", "index", "log"} {
		page, ok := wikiBySlug[structural]
		require.True(t, ok, "missing structural page %s", structural)
		require.Equal(t, "structural", page.PageType)
	}
	require.Contains(t, wikiBySlug["core"].DocumentsPackages, "urn:markov:pkg:markov")
	require.Contains(t, wikiBySlug["reduce"].DocumentsPackages, "urn:markov:pkg:reduce")
	require.Contains(t, wikiBySlug["reduce"].DocumentsSymbols, "urn:markov:sym:reduce.Lump")

	// Verify CONTEXT.md quirk: MinimalPartition,MergedBlocks split cleanly.
	antiByName := make(map[string]kb.AntiTerm, len(bundle.AntiTerms))
	for _, a := range bundle.AntiTerms {
		antiByName[a.Name] = a
	}
	require.Contains(t, antiByName, "MinimalPartition")
	require.Contains(t, antiByName, "MergedBlocks")

	// Verify InvariantSection 1.1 metadata.
	invByNum := make(map[string]kb.InvariantSection, len(bundle.InvariantSections))
	for _, s := range bundle.InvariantSections {
		invByNum[s.SectionNumber] = s
	}
	require.Equal(t, "urn:markov:invsec:1.1", invByNum["1.1"].ID)
	require.Equal(t, "TestProperty_1_1_", invByNum["1.1"].PropertyTestPrefix)

	// Verify AGENTS.md scope separation between fallible_boundary and pure_math_op.
	scopes := make(map[string]int)
	for _, r := range bundle.Rules {
		require.True(t, r.Modality.Valid())
		scopes[r.Scope]++
	}
	require.Greater(t, scopes["fallible_boundary"], 0)
	require.Greater(t, scopes["pure_math_op"], 0)
	require.Greater(t, scopes["tests"], 0)
	require.Greater(t, scopes["wiki"], 0)

	// Verify runbook sections are populated (not clobbered by template code block).
	require.NotEmpty(t, bundle.Runbooks[0].WhenToUse)
	require.NotEmpty(t, bundle.Runbooks[0].Preconditions)
	require.NotEmpty(t, bundle.Runbooks[0].Steps)
	require.NotEmpty(t, bundle.Runbooks[0].Verification)

	// Verify global ID uniqueness across every node in the bundle.
	seen := make(map[string]struct{})
	for _, id := range bundle.AllIDs() {
		require.NotEmpty(t, id)
		_, dup := seen[id]
		require.False(t, dup, "duplicate ID: %s", id)
		seen[id] = struct{}{}
	}
}

func BenchmarkLoadBundle(b *testing.B) {
	markovDir := realMarkovDir(b)
	surface, err := schema.ParseSurfaceFile(filepath.Join(markovDir, "docs", "surface", "surface.jsonld"))
	require.NoError(b, err)
	ruleDirs := optionalCursorRuleDirs()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bundle, err := kb.LoadBundle(markovDir, ruleDirs, surface)
		require.NoError(b, err)
		require.NotEmpty(b, bundle.WikiPages)
	}
}
