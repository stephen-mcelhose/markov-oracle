package docker

import (
	"context"
	"strings"
	"testing"

	"github.com/stephen-mcelhose/markov-oracle/internal/leanbench"
	"github.com/stretchr/testify/require"
)

type fakeRunner struct {
	stdout   string
	stderr   string
	err      error
	lastName string
	lastArgs []string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, string, error) {
	f.lastName = name
	f.lastArgs = append([]string(nil), args...)
	return f.stdout, f.stderr, f.err
}

func TestOracle_BuildDockerRunArgs(t *testing.T) {
	type testCase struct {
		name string

		corpusDir string

		wantContains    []string
		wantNotContains []string
	}

	testCases := []testCase{
		{
			name:      "MUST enforce --network none, --read-only, --cap-drop ALL, and zero host credential mounts",
			corpusDir: "/opt/corpus",
			wantContains: []string{
				"--network", "none",
				"--read-only",
				"--cap-drop", "ALL",
				"/opt/corpus:/corpus:ro",
			},
			wantNotContains: []string{
				".config/gcloud",
				".env",
				"/Users/",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			oracle, err := NewOracle(Config{CorpusDir: tc.corpusDir})
			require.NoError(t, err)

			args := oracle.BuildDockerRunArgs("/tmp/scratch-123")
			joined := strings.Join(args, " ")
			for _, want := range tc.wantContains {
				require.Contains(t, joined, want)
			}
			for _, forbid := range tc.wantNotContains {
				require.NotContains(t, joined, forbid)
			}
		})
	}
}

func TestOracle_CheckProof(t *testing.T) {
	type testCase struct {
		name string

		stdout string

		wantVerified bool
		wantHasSorry bool
		wantExprSize int
	}

	testCases := []testCase{
		{
			name: "MUST verify clean proof with standard axioms and ExprSize",
			stdout: "MARKOV_LEAN_BEGIN\n" +
				`{"theorem_name":"demo","has_sorry":false,"axioms":["propext","Quot.sound"],"expr_size":42,"used_constants":["Eq.refl"]}` +
				"\nMARKOV_LEAN_END\n",
			wantVerified: true,
			wantHasSorry: false,
			wantExprSize: 42,
		},
		{
			name: "MUST reject proof containing sorryAx",
			stdout: "MARKOV_LEAN_BEGIN\n" +
				`{"theorem_name":"demo","has_sorry":true,"axioms":["sorryAx"],"expr_size":7,"used_constants":[]}` +
				"\nMARKOV_LEAN_END\n",
			wantVerified: false,
			wantHasSorry: true,
			wantExprSize: 7,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			runner := &fakeRunner{stdout: tc.stdout}
			oracle, err := NewOracle(Config{Runner: runner})
			require.NoError(t, err)

			got, err := oracle.CheckProof(t.Context(), leanbench.ProofCheckRequest{
				TheoremName:   "demo",
				CandidateCode: "theorem demo : 1 = 1 := rfl",
			})
			require.NoError(t, err)
			require.Equal(t, tc.wantVerified, got.Verified)
			require.Equal(t, tc.wantHasSorry, got.HasSorry)
			require.Equal(t, tc.wantExprSize, got.ExprSize)
			require.Equal(t, "docker", runner.lastName)
		})
	}
}
