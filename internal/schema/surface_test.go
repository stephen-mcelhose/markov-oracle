package schema_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func minimalValidSurface(pkgKey string) string {
	return `{
  "@id": "urn:markov:surface",
  "@type": "SurfaceGraph",
  "module": "github.com/stephen-mcelhose/markov",
  "` + pkgKey + `": {
    "@id": "urn:markov:pkg:markov",
    "@type": "Package",
    "package": "markov",
    "importPath": "github.com/stephen-mcelhose/markov",
    "dir": ".",
    "files": ["errors.go", "kernel.go"],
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
          "req": "$P \\neq \\text{nil}$",
          "err": "Returns ` + "`ErrNotStochastic`" + ` on negative entries",
          "references": ["urn:markov:sym:markov.Kernel", "urn:markov:sym:markov.ErrNotStochastic"],
          "src": [{"@type": "Source", "citation": "Kemeny & Snell (1976)", "url": "https://example.org"}],
          "invariants": [{"@id": "urn:markov:inv:markov.NewKernel.Row", "@type": "Invariant", "name": "Row", "expr": "$\\sum_j P_{i,j}=1$"}]
        }
      ]
    }
  }
}`
}

func TestParseSurface(t *testing.T) {
	type testCase struct {
		name string

		input string

		wantErr     error
		wantPkgName string
		wantSymbols int
		wantThrows  []string
		assertExtra func(t *testing.T, got *schema.SurfaceGraph)
	}

	testCases := []testCase{
		{
			name:    "MUST reject invalid JSON",
			input:   `{not-json`,
			wantErr: schema.ErrInvalidSurface,
		},
		{
			name:    "MUST reject missing SurfaceGraph metadata",
			input:   `{"@type": "Other"}`,
			wantErr: schema.ErrInvalidSurface,
		},
		{
			name:    "MUST reject non-string root metadata fields",
			input:   `{"@id": 123, "@type": "SurfaceGraph", "module": "github.com/stephen-mcelhose/markov"}`,
			wantErr: schema.ErrInvalidSurface,
		},
		{
			name:    "MUST reject unknown symbol @type",
			input:   strings.Replace(minimalValidSurface("layer1"), `"@type": "Function"`, `"@type": "Macro"`, 1),
			wantErr: schema.ErrInvalidSurface,
		},
		{
			name:    "MUST reject empty source citation",
			input:   strings.Replace(minimalValidSurface("layer1"), `"citation": "Kemeny & Snell (1976)"`, `"citation": "   "`, 1),
			wantErr: schema.ErrInvalidSurface,
		},
		{
			name:    "MUST reject malformed File object",
			input:   strings.Replace(minimalValidSurface("layer1"), `"path": "errors.go"`, `"path": 42`, 1),
			wantErr: schema.ErrInvalidSurface,
		},
		{
			name:    "MUST reject duplicate file path within a package",
			input:   strings.Replace(minimalValidSurface("layer1"), `"path": "kernel.go"`, `"path": "errors.go"`, 1),
			wantErr: schema.ErrInvalidSurface,
		},
		{
			name:    "MUST error on dangling dependsOn IRI",
			input:   strings.Replace(minimalValidSurface("layer1"), `"dir": ".",`, `"dir": ".", "dependsOn": ["urn:markov:pkg:missing"],`, 1),
			wantErr: schema.ErrDanglingReference,
		},
		{
			name:    "MUST error on dangling receiverType IRI",
			input:   strings.Replace(minimalValidSurface("layer1"), `"def":`, `"receiverType": "urn:markov:sym:markov.Missing", "def":`, 1),
			wantErr: schema.ErrDanglingReference,
		},
		{
			name:    "MUST error on dangling delegatesTo IRI",
			input:   strings.Replace(minimalValidSurface("layer1"), `"def":`, `"delegatesTo": "urn:markov:sym:markov.Missing", "def":`, 1),
			wantErr: schema.ErrDanglingReference,
		},
		{
			name:    "MUST error on dangling symbol reference IRI",
			input:   strings.Replace(minimalValidSurface("layer1"), `"urn:markov:sym:markov.Kernel"`, `"urn:markov:sym:markov.Missing"`, 1),
			wantErr: schema.ErrDanglingReference,
		},
		{
			name:    "MUST error on dangling invariant reference IRI",
			input:   strings.Replace(minimalValidSurface("layer1"), `"name": "Row",`, `"name": "Row", "references": ["urn:markov:sym:markov.Missing"],`, 1),
			wantErr: schema.ErrDanglingReference,
		},
		{
			name:    "MUST error on duplicate symbol ID",
			input:   strings.Replace(minimalValidSurface("layer1"), `"urn:markov:sym:markov.NewKernel"`, `"urn:markov:sym:markov.Kernel"`, 1),
			wantErr: schema.ErrDuplicateID,
		},
		{
			name:        "MUST alias layer1 top-level key as markov and extract preconditions and throws",
			input:       minimalValidSurface("layer1"),
			wantPkgName: "markov",
			wantSymbols: 3,
			wantThrows:  []string{"urn:markov:sym:markov.ErrNotStochastic"},
			assertExtra: func(t *testing.T, got *schema.SurfaceGraph) {
				sym := got.SymbolByID["urn:markov:sym:markov.NewKernel"]
				require.NotNil(t, sym)
				require.NotNil(t, sym.Precondition)
				require.Equal(t, "urn:markov:req:markov.NewKernel", sym.Precondition.ID)
				require.Len(t, sym.Invariants, 1)
				require.Len(t, got.Sources, 1)
			},
		},
		{
			name:        "MUST accept canonical markov top-level key directly",
			input:       minimalValidSurface("markov"),
			wantPkgName: "markov",
			wantSymbols: 3,
			wantThrows:  []string{"urn:markov:sym:markov.ErrNotStochastic"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := schema.ParseSurface(strings.NewReader(tc.input))
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, got.Packages, 1)
			require.Equal(t, tc.wantPkgName, got.Packages[0].Name)
			require.Equal(t, tc.wantSymbols, got.Counts().Symbols)
			sym := got.SymbolByID["urn:markov:sym:markov.NewKernel"]
			require.Equal(t, tc.wantThrows, sym.Throws)
			if tc.assertExtra != nil {
				tc.assertExtra(t, got)
			}
		})
	}
}

func TestNormalizePackageKey(t *testing.T) {
	type testCase struct {
		name string
		key  string
		want string
	}

	testCases := []testCase{
		{name: "layer1 aliases to markov", key: "layer1", want: "markov"},
		{name: "markov stays markov", key: "markov", want: "markov"},
		{name: "subpackage unchanged", key: "reduce", want: "reduce"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, schema.NormalizePackageKey(tc.key))
		})
	}
}

func TestProperty_SurfaceReferentialIntegrity(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		pkgKey := rapid.SampledFrom([]string{"layer1", "markov"}).Draw(rt, "pkgKey")
		g, err := schema.ParseSurface(strings.NewReader(minimalValidSurface(pkgKey)))
		require.NoError(rt, err)

		for _, sym := range g.SymbolByID {
			if sym.DelegatesTo != "" {
				require.Contains(rt, g.SymbolByID, sym.DelegatesTo)
			}
			if sym.ReceiverType != "" {
				require.Contains(rt, g.SymbolByID, sym.ReceiverType)
			}
			for _, ref := range sym.References {
				_, okSym := g.SymbolByID[ref]
				_, okErr := g.ErrorByID[ref]
				require.True(rt, okSym || okErr)
			}
			for _, errID := range sym.Throws {
				require.Contains(rt, g.ErrorByID, errID)
			}
		}
	})
}

func realSurfacePath(t testing.TB) string {
	t.Helper()
	if envDir := os.Getenv("MARKOV_DIR"); envDir != "" {
		p := filepath.Join(envDir, "docs", "surface", "surface.jsonld")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, rel := range []string{
		filepath.Join("..", "..", "..", "markov", "docs", "surface", "surface.jsonld"),
		filepath.Join("..", "..", "..", "..", "..", "markov", "docs", "surface", "surface.jsonld"),
	} {
		if _, err := os.Stat(rel); err == nil {
			return rel
		}
	}
	t.Skip("sibling markov repo not present; set MARKOV_DIR to run real surface test")
	return ""
}

func TestParseRealMarkovSurface(t *testing.T) {
	g, err := schema.ParseSurfaceFile(realSurfacePath(t))
	require.NoError(t, err)

	counts := g.Counts()
	require.Equal(t, 5, counts.Packages)
	require.Equal(t, 22, counts.Files)
	require.Equal(t, 73, counts.Symbols)
	require.Equal(t, 4, counts.Errors)
	require.Equal(t, 80, counts.Invariants)
	require.Equal(t, 56, counts.Sources)

	require.Contains(t, g.PackageByID, "urn:markov:pkg:markov")
	require.Equal(t, "markov", g.PackageByID["urn:markov:pkg:markov"].Name)

	lump := g.SymbolByID["urn:markov:sym:reduce.Lump"]
	require.NotNil(t, lump)
	require.NotNil(t, lump.Precondition)
	require.Contains(t, lump.Throws, "urn:markov:sym:markov.ErrInvalidPartition")
	require.Contains(t, lump.Throws, "urn:markov:sym:markov.ErrInvalidDistribution")

	stat := g.SymbolByID["urn:markov:sym:solve.Stationary"]
	require.NotNil(t, stat)
	require.Contains(t, stat.Throws, "urn:markov:sym:markov.ErrSingularOperator")
	require.GreaterOrEqual(t, len(stat.Invariants), 4)
}

func BenchmarkParseSurface(b *testing.B) {
	raw, err := os.ReadFile(realSurfacePath(b))
	require.NoError(b, err)
	data := string(raw)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g, err := schema.ParseSurface(strings.NewReader(data))
		if err != nil {
			b.Fatal(err)
		}
		if len(g.Packages) != 5 {
			b.Fatalf("unexpected packages: %d", len(g.Packages))
		}
	}
}
