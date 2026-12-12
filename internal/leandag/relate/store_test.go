package relate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stephen-mcelhose/markov-oracle/internal/leandag"
	"github.com/stretchr/testify/require"
)

func TestStore_SaveCorpus(t *testing.T) {
	type testCase struct {
		name string

		dbPath  string
		corpus  *leandag.CorpusGraph
		wantErr bool
	}

	dir := t.TempDir()
	srcFile := filepath.Join(dir, "Lib", "Sample.lean")
	require.NoError(t, os.MkdirAll(filepath.Dir(srcFile), 0o755))
	require.NoError(t, os.WriteFile(srcFile, []byte(`module

public import Mathlib.Data.Nat.Basic

@[expose] public section

namespace Lib

@[simp]
lemma one_eq_one : 1 = 1 := by
  rfl

theorem use_one : 1 = 1 := by
  exact one_eq_one

end Lib
`), 0o644))

	parsed, err := leandag.ParseCorpus(dir, "unit-test", "abc123")
	require.NoError(t, err)

	testCases := []testCase{
		{
			name:    "MUST error when dbPath is empty",
			dbPath:  "",
			corpus:  parsed,
			wantErr: true,
		},
		{
			name:    "MUST error when corpus is nil",
			dbPath:  filepath.Join(t.TempDir(), "nil.rl"),
			corpus:  nil,
			wantErr: true,
		},
		{
			name:   "MUST persist parsed corpus idempotently into isolated RelateDB",
			dbPath: filepath.Join(t.TempDir(), "lean_dag.rl"),
			corpus: parsed,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.dbPath == "" {
				_, openErr := Open(tc.dbPath)
				require.Error(t, openErr)
				return
			}

			store, openErr := Open(tc.dbPath)
			require.NoError(t, openErr)
			defer store.Close()

			stats, saveErr := store.SaveCorpus(t.Context(), tc.corpus)
			if tc.wantErr {
				require.Error(t, saveErr)
				return
			}
			require.NoError(t, saveErr)
			require.Equal(t, len(tc.corpus.Modules), stats.Modules)
			require.Equal(t, len(tc.corpus.Declarations), stats.Declarations)
			require.Equal(t, len(tc.corpus.Proofs), stats.Proofs)
			require.Equal(t, len(tc.corpus.ProofUses), stats.ProofUsesEdges)
			require.Equal(t, len(tc.corpus.StandardAxiom), stats.Axioms)

			// Re-saving must be idempotent without error.
			stats2, saveErr2 := store.SaveCorpus(t.Context(), tc.corpus)
			require.NoError(t, saveErr2)
			require.Equal(t, stats.Declarations, stats2.Declarations)
		})
	}
}
