package leandag

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseCorpus(t *testing.T) {
	type testCase struct {
		name string

		files map[string]string

		wantErr        bool
		wantModules    int
		wantDecls      int
		wantProofs     int
		wantTypeEdges  int
		wantProofEdges int
		assertExtra    func(t *testing.T, g *CorpusGraph)
	}

	testCases := []testCase{
		{
			name:    "MUST error when rootDir is empty",
			files:   nil,
			wantErr: true,
		},
		{
			name: "MUST parse Lean 4.37 module header, visibility, namespaces, and dependency edges",
			files: map[string]string{
				"Lib/Base.lean": `module

public import Mathlib.Data.Matrix.Basic
import Aesop.BuiltinRules

@[expose] public section

namespace Lib

def HelperProp : Prop := True

@[simp]
lemma helper_base : HelperProp := by
  trivial

private lemma helper_priv : HelperProp := by
  exact helper_base

end Lib
`,
				"New/Main.lean": `module

public import Lib.Base

namespace New

theorem main_thm : Lib.HelperProp := by
  exact Lib.helper_base

end New
`,
			},
			wantModules:    4, // Lib.Base, New.Main, Mathlib.Data.Matrix.Basic, Aesop.BuiltinRules
			wantDecls:      4, // Lib.HelperProp, Lib.helper_base, Lib.helper_priv, New.main_thm
			wantProofs:     3, // helper_base, helper_priv, main_thm (HelperProp is a Prop definition, not a proof)
			wantTypeEdges:  3, // helper_base, helper_priv, main_thm mention HelperProp
			wantProofEdges: 2, // helper_priv and main_thm use helper_base
			assertExtra: func(t *testing.T, g *CorpusGraph) {
				byQName := make(map[string]Declaration, len(g.Declarations))
				for _, d := range g.Declarations {
					byQName[d.QualifiedName] = d
				}
				base, ok := byQName["Lib.helper_base"]
				require.True(t, ok)
				require.Equal(t, "thm", base.KernelKind)
				require.Equal(t, "lemma", base.SurfaceKind)
				require.Equal(t, "public", base.Visibility)
				require.True(t, base.Exposed)
				require.True(t, base.IsProp)
				require.Contains(t, base.Attributes, "simp")
				require.NotEmpty(t, base.Signature)

				priv, ok := byQName["Lib.helper_priv"]
				require.True(t, ok)
				require.Equal(t, "private", priv.Visibility)

				modByName := make(map[string]Module, len(g.Modules))
				for _, m := range g.Modules {
					modByName[m.Name] = m
				}
				require.True(t, modByName["Lib.Base"].HasModuleHeader)
				require.False(t, modByName["Lib.Base"].IsExternal)
				require.True(t, modByName["Mathlib.Data.Matrix.Basic"].IsExternal)
			},
		},
		{
			name: "MUST flag sorry in static proof metrics without failing ingest",
			files: map[string]string{
				"Stub.lean": `module

theorem incomplete_thm : True := by
  sorry
`,
			},
			wantModules: 1,
			wantDecls:   1,
			wantProofs:  1,
			assertExtra: func(t *testing.T, g *CorpusGraph) {
				require.Len(t, g.Proofs, 1)
				require.True(t, g.Proofs[0].HasSorry)
				require.Equal(t, StatusStaticSource, g.Proofs[0].VerificationStatus)
			},
		},
		{
			name: "MUST handle _root_ prefix, universe-polymorphic .{u}, and unicode subscripts",
			files: map[string]string{
				"Edge.lean": `module

namespace Outer

lemma _root_.Top.global_thm : True := by
  trivial

lemma poly_thm.{u, v} : True := by
  trivial

theorem besselHaar₀_ball : True := by
  exact Top.global_thm

end Outer
`,
			},
			wantModules:    1,
			wantDecls:      3,
			wantProofs:     3,
			wantProofEdges: 1,
			assertExtra: func(t *testing.T, g *CorpusGraph) {
				byQName := make(map[string]Declaration, len(g.Declarations))
				for _, d := range g.Declarations {
					byQName[d.QualifiedName] = d
				}
				_, okRoot := byQName["Top.global_thm"]
				require.True(t, okRoot, "_root_. MUST bypass enclosing namespace")
				_, okPoly := byQName["Outer.poly_thm"]
				require.True(t, okPoly, "universe .{u, v} MUST NOT leave trailing dot")
				_, okSub := byQName["Outer.besselHaar₀_ball"]
				require.True(t, okSub, "unicode subscript MUST stay intact")
			},
		},
		{
			name: "MUST NOT falsely link Nat.succ or bare succ to unrelated Type.succ dot-method",
			files: map[string]string{
				"Lib/Gram.lean": `module
namespace New
lemma HasGramDensity.succ : True := by
  trivial
end New
`,
				"New/Other.lean": `module
public import Lib.Gram
namespace New
theorem uses_nat_succ (n : Nat) : Nat.succ n = n + 1 := by
  simp [Nat.succ]
end New
`,
			},
			wantModules:    2,
			wantDecls:      2,
			wantProofs:     2,
			wantProofEdges: 0,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rootDir := ""
			if tc.files != nil {
				rootDir = t.TempDir()
				for rel, content := range tc.files {
					full := filepath.Join(rootDir, filepath.FromSlash(rel))
					require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
					require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
				}
			}

			got, err := ParseCorpus(rootDir, "test-corpus", "deadbeef")
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, got.Modules, tc.wantModules)
			require.Len(t, got.Declarations, tc.wantDecls)
			require.Len(t, got.Proofs, tc.wantProofs)
			require.Len(t, got.TypeMentions, tc.wantTypeEdges)
			require.Len(t, got.ProofUses, tc.wantProofEdges)
			if tc.assertExtra != nil {
				tc.assertExtra(t, got)
			}
		})
	}
}
