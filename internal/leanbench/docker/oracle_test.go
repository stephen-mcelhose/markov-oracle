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

		corpusDir   string
		oleanVolume string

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
		{
			name:        "MUST mount OleanVolume read-only at /workspace/rh:ro when configured",
			oleanVolume: "rh-olean-cache",
			wantContains: []string{
				"--network", "none",
				"--read-only",
				"rh-olean-cache:/workspace/rh:ro",
				"--tstack=400000",
			},
			wantNotContains: []string{
				".config/gcloud",
				".env",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			oracle, err := NewOracle(Config{CorpusDir: tc.corpusDir, OleanVolume: tc.oleanVolume})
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

		wantVerified   bool
		wantHasSorry   bool
		wantExprSize   int
		wantHeartbeats int
	}

	testCases := []testCase{
		{
			name: "MUST verify clean proof with standard axioms, ExprSize, and kernel heartbeats",
			stdout: "MARKOV_LEAN_BEGIN\n" +
				`{"theorem_name":"demo","has_sorry":false,"axioms":["propext","Quot.sound"],"expr_size":42,"heartbeats":1234,"used_constants":["Eq.refl"]}` +
				"\nMARKOV_LEAN_END\n",
			wantVerified:   true,
			wantHasSorry:   false,
			wantExprSize:   42,
			wantHeartbeats: 1234,
		},
		{
			name: "MUST reject proof containing sorryAx",
			stdout: "MARKOV_LEAN_BEGIN\n" +
				`{"theorem_name":"demo","has_sorry":true,"axioms":["sorryAx"],"expr_size":7,"heartbeats":55,"used_constants":[]}` +
				"\nMARKOV_LEAN_END\n",
			wantVerified:   false,
			wantHasSorry:   true,
			wantExprSize:   7,
			wantHeartbeats: 55,
		},
		{
			name: "MUST prefer per-declaration trace.profiler heartbeats over whole-file IO.getNumHeartbeats",
			stdout: "[Elab.command] [186893.000000] ✅️ theorem demo : 1 = 1 := rfl\n" +
				"MARKOV_LEAN_BEGIN\n" +
				`{"theorem_name":"demo","has_sorry":false,"axioms":["propext"],"expr_size":12,"heartbeats":9352,"used_constants":[]}` +
				"\nMARKOV_LEAN_END\n",
			wantVerified:   true,
			wantHasSorry:   false,
			wantExprSize:   12,
			wantHeartbeats: 186,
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
			require.Equal(t, tc.wantHeartbeats, got.Heartbeats)
			require.Equal(t, "docker", runner.lastName)
		})
	}
}

func TestBuildCheckScratchFile_ModuleHeader(t *testing.T) {
	type testCase struct {
		name          string
		moduleImport  string
		theoremName   string
		candidateCode string
		wantPrefix    string
		wantContains  []string
	}

	testCases := []testCase{
		{
			name:          "MUST hoist module header before import Lean and preserve public imports",
			moduleImport:  "",
			theoremName:   "New.zeros_on_line",
			candidateCode: "module\n\npublic import New.Reduction.OneSidedBound\nimport TauCeti.NumberTheory.LSeries.RiemannZeta.RiemannHypothesis\n\nlemma New.zeros_on_line : True := trivial\n",
			wantPrefix:    "module\n\nimport Lean\npublic import New.Reduction.OneSidedBound\nimport TauCeti.NumberTheory.LSeries.RiemannZeta.RiemannHypothesis\n",
			wantContains:  []string{"lemma New.zeros_on_line : True := trivial"},
		},
		{
			name:          "MUST emit standard import header when module keyword is absent",
			moduleImport:  "Mathlib.Data.Nat.Basic",
			theoremName:   "foo",
			candidateCode: "theorem foo : True := trivial",
			wantPrefix:    "import Lean\nimport Mathlib.Data.Nat.Basic\n",
			wantContains:  []string{"theorem foo : True := trivial"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := BuildCheckScratchFile(tc.moduleImport, tc.theoremName, tc.candidateCode)
			require.True(t, strings.HasPrefix(got, tc.wantPrefix), "got:\n%s", got)
			for _, sub := range tc.wantContains {
				require.Contains(t, got, sub)
			}
		})
	}
}

func TestInjectDeclarationProfiler(t *testing.T) {
	type testCase struct {
		name          string
		candidateCode string
		theoremName   string
		wantBefore    string
	}

	testCases := []testCase{
		{
			name:          "MUST inject profiler options before preceding doc comment and attribute",
			candidateCode: "namespace New\n\n/-- Doc comment\nline 2 -/\n@[simp]\nlemma zeros_on_line : True := trivial\n",
			theoremName:   "New.zeros_on_line",
			wantBefore:    "set_option trace.profiler.threshold 0 in\n/-- Doc comment",
		},
		{
			name:          "MUST match short declaration name inside namespace",
			candidateCode: "lemma of_dvd (hz : z ∣ z') : True := trivial\n",
			theoremName:   "New.ColengthDvd.of_dvd",
			wantBefore:    "set_option trace.profiler.threshold 0 in\nlemma of_dvd",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := InjectDeclarationProfiler(tc.candidateCode, tc.theoremName)
			require.Contains(t, got, tc.wantBefore)
		})
	}
}

func TestParseDeclarationHeartbeats(t *testing.T) {
	type testCase struct {
		name        string
		output      string
		theoremName string
		wantHB      int
		wantOK      bool
	}

	testCases := []testCase{
		{
			name: "MUST extract exact raw heartbeats from single-line Elab.command block",
			output: "[Elab.command] [813.000000] ✅️ end_local_scope 1\n" +
				"[Elab.command] [186893.000000] ✅️ theorem of_dvd (hz : z ∣ z') : ColengthDvd M N z' := fun n Φ hΦ ↦\n",
			theoremName: "New.ColengthDvd.of_dvd",
			wantHB:      186893,
			wantOK:      true,
		},
		{
			name: "MUST extract exact raw heartbeats from multi-line doc-comment Elab.command block",
			output: "[Elab.command] [112723.000000] ✅️ /--\n" +
				"    Assume hypothesis h. -/\n" +
				"    theorem zeros_on_line : DirichletLZerosOnLine :=\n" +
				"  [Elab.step] [400.000000] ✅️ step\n",
			theoremName: "New.zeros_on_line",
			wantHB:      112723,
			wantOK:      true,
		},
		{
			name:        "MUST return false when target declaration is absent",
			output:      "[Elab.command] [813.000000] ✅️ end_local_scope 1\n",
			theoremName: "New.missing",
			wantHB:      0,
			wantOK:      false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseDeclarationHeartbeats(tc.output, tc.theoremName)
			require.Equal(t, tc.wantOK, ok)
			require.Equal(t, tc.wantHB, got)
		})
	}
}

func TestStripProfilerTraceLines(t *testing.T) {
	type testCase struct {
		name         string
		raw          string
		wantContains []string
		wantAbsent   []string
	}

	testCases := []testCase{
		{
			name: "MUST strip Elab/Meta profiler trace blocks while preserving Lean compiler errors",
			raw: "[Elab.command] [813.000000] ✅️ end_local_scope 1\n" +
				"  [Meta.isDefEq] [120.000000] ✅️ Nat =?= Nat\n" +
				"    indented continuation line\n" +
				"/scratch/Check.lean:177:29: error: Tactic `rewrite` failed\n" +
				"  goal: a = b\n" +
				"[Elab.async] [1.000000] ✅️ Lean.Meta.realizeConst\n",
			wantContains: []string{
				"/scratch/Check.lean:177:29: error: Tactic `rewrite` failed",
				"  goal: a = b",
			},
			wantAbsent: []string{
				"[Elab.command]",
				"[Meta.isDefEq]",
				"indented continuation line",
				"[Elab.async]",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := StripProfilerTraceLines(tc.raw)
			for _, sub := range tc.wantContains {
				require.Contains(t, got, sub)
			}
			for _, absent := range tc.wantAbsent {
				require.NotContains(t, got, absent)
			}
		})
	}
}
