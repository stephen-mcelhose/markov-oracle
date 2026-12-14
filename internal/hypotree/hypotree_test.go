package hypotree

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInitTrack(t *testing.T) {
	type testCase struct {
		name string

		slug       string
		domain     Domain
		dryRun     bool
		preCreate  bool
		force      bool
		wantErrSub string
		wantFiles  int
	}

	testCases := []testCase{
		{
			name:       "MUST reject invalid slug with uppercase or spaces",
			slug:       "Bad Slug",
			domain:     DomainLean4,
			wantErrSub: "invalid slug",
		},
		{
			name:       "MUST reject unsupported domain",
			slug:       "valid-track",
			domain:     Domain("quantum"),
			wantErrSub: "unsupported domain",
		},
		{
			name:      "MUST preview planned files without writing when dry-run is true",
			slug:      "dry-track",
			domain:    DomainCode,
			dryRun:    true,
			wantFiles: 11,
		},
		{
			name:       "MUST refuse to overwrite existing track without --force",
			slug:       "existing-track",
			domain:     DomainLean4,
			preCreate:  true,
			wantErrSub: "already exists",
		},
		{
			name:      "MUST scaffold complete track directory when inputs are valid",
			slug:      "fresh-track",
			domain:    DomainML,
			wantFiles: 11,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			if tc.preCreate {
				require.NoError(t, os.MkdirAll(filepath.Join(base, tc.slug), 0o755))
			}

			got, err := InitTrack(InitRequest{
				BaseDir: base,
				Slug:    tc.slug,
				Domain:  tc.domain,
				DryRun:  tc.dryRun,
				Force:   tc.force,
			})
			if tc.wantErrSub != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.wantErrSub)
				return
			}
			require.NoError(t, err)
			require.Len(t, got.PlannedFiles, tc.wantFiles)

			overviewPath := filepath.Join(got.TrackDir, "OVERVIEW.md")
			_, statErr := os.Stat(overviewPath)
			if tc.dryRun {
				require.ErrorIs(t, statErr, os.ErrNotExist)
			} else {
				require.NoError(t, statErr)
			}
		})
	}
}

func TestPreRegister(t *testing.T) {
	type testCase struct {
		name string

		nodeID        string
		knob          string
		falsification string
		dryRun        bool
		wantErrSub    string
	}

	testCases := []testCase{
		{
			name:          "MUST reject empty knob",
			nodeID:        "iter1",
			falsification: "pass_rate < 0.80",
			wantErrSub:    "--knob MUST be non-empty",
		},
		{
			name:       "MUST reject empty falsification predicate",
			nodeID:     "iter1",
			knob:       "policy=inline_first",
			wantErrSub: "--falsification MUST be non-empty",
		},
		{
			name:          "MUST write pre-registered spec file on valid inputs",
			nodeID:        "iter1",
			knob:          "policy=inline_first",
			falsification: "pass_rate < 0.80 || max_retention >= 0.85",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			trackDir := t.TempDir()
			got, err := PreRegister(PreRegisterSpec{
				ExpDir:            trackDir,
				NodeID:            tc.nodeID,
				Knob:              tc.knob,
				HeldConstant:      []string{"epochs=5", "model=gemini-3.7-flash"},
				FalsificationExpr: tc.falsification,
				DryRun:            tc.dryRun,
			})
			if tc.wantErrSub != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.wantErrSub)
				return
			}
			require.NoError(t, err)
			require.FileExists(t, got.SpecPath)
			require.Contains(t, got.Content, tc.knob)
			require.Contains(t, got.Content, tc.falsification)
		})
	}
}

func TestStaticSuiteChecker_CheckBaselines(t *testing.T) {
	type testCase struct {
		name string

		manifest   SuiteManifest
		wantPassed bool
	}

	testCases := []testCase{
		{
			name: "MUST fail when heldout split is missing",
			manifest: SuiteManifest{
				SuiteName: "train-only",
				Domain:    DomainLean4,
				Items: []SuiteItem{
					{ID: "T1", Split: "train", Name: "t1", BaselineCode: "theorem t1 : True := trivial"},
				},
			},
			wantPassed: false,
		},
		{
			name: "MUST fail when duplicate item IDs exist",
			manifest: SuiteManifest{
				SuiteName: "dup-ids",
				Domain:    DomainCode,
				Items: []SuiteItem{
					{ID: "X1", Split: "train", Name: "a", BaselineCode: "func a() {}"},
					{ID: "X1", Split: "heldout", Name: "b", BaselineCode: "func b() {}"},
				},
			},
			wantPassed: false,
		},
		{
			name: "MUST pass when schema and both splits are valid",
			manifest: SuiteManifest{
				SuiteName: "balanced",
				Domain:    DomainLean4,
				Items: []SuiteItem{
					{ID: "T1", Split: "train", Name: "t1", BaselineCode: "theorem t1 : True := trivial"},
					{ID: "H1", Split: "heldout", Name: "h1", BaselineCode: "theorem h1 : True := trivial"},
				},
			},
			wantPassed: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rep, err := (StaticSuiteChecker{}).CheckBaselines(t.Context(), tc.manifest)
			require.NoError(t, err)
			require.Equal(t, tc.wantPassed, rep.Passed)
		})
	}
}

func TestDiffAndPromoteAndBackpropagate(t *testing.T) {
	tmp := t.TempDir()
	track, err := InitTrack(InitRequest{BaseDir: tmp, Slug: "demo-track", Domain: DomainLean4})
	require.NoError(t, err)

	runA := writeTestRun(t, tmp, "run_a.json", RunTelemetry{
		Model:  "gemini-3.7-flash",
		Epochs: 5,
		StashedLemmas: []StashedArtifact{
			{Name: "lemma_a", Signature: "lemma_a : True"},
		},
		Summaries: []ArmSplitSummary{
			{
				Arm:               "adaptive",
				Split:             "heldout",
				PassRate:          1.0,
				MeanCompression:   0.48,
				CrossTheoremReuse: 0.0,
				FullMFPT:          3.03,
				MaxRetention:      0.20,
				TotalLLMCalls:     20,
			},
		},
	})
	runB := writeTestRun(t, tmp, "run_b.json", RunTelemetry{
		Model:  "gemini-3.7-flash",
		Epochs: 5,
		StashedLemmas: []StashedArtifact{
			{Name: "lemma_a", Signature: "lemma_a : True"},
			{Name: "lemma_b", Signature: "lemma_b : True"},
		},
		Summaries: []ArmSplitSummary{
			{
				Arm:               "adaptive",
				Split:             "heldout",
				PassRate:          1.0,
				MeanCompression:   0.70,
				CrossTheoremReuse: 0.50,
				FullMFPT:          3.42,
				MaxRetention:      0.43,
				TotalLLMCalls:     24,
			},
		},
	})

	diff, err := DiffRuns(runA, runB, "adaptive", "heldout")
	require.NoError(t, err)
	require.InDelta(t, 0.22, diff.CompressionDelta, 1e-6)
	require.InDelta(t, 0.50, diff.ReuseDelta, 1e-6)
	require.Equal(t, []string{"lemma_b"}, diff.AddedArtifacts)
	require.Empty(t, diff.RemovedArtifacts)

	target := filepath.Join(tmp, "promoted", "manifest.json")
	plan, err := PlanPromotion(runB, target, false)
	require.NoError(t, err)
	require.True(t, plan.GatePassed)
	require.FileExists(t, target)

	bp, err := Backpropagate(BackpropRequest{
		ExpDir:     track.TrackDir,
		NodeID:     "iter3",
		Knob:       "stash_budget=per_train_theorem",
		ResultPath: runB,
		Verdict:    VerdictKeep,
		Lesson:     "restored 50% reuse",
	})
	require.NoError(t, err)
	require.True(t, bp.Updated)

	treeBytes, err := os.ReadFile(bp.TreePath)
	require.NoError(t, err)
	require.Contains(t, string(treeBytes), "| **iter3** |")
	require.Contains(t, string(treeBytes), "restored 50% reuse")
}

func TestCloneCoWDB(t *testing.T) {
	tmp := t.TempDir()
	master := filepath.Join(tmp, "golden.rl")
	require.NoError(t, os.WriteFile(master, []byte("immutable-master-bytes"), 0o600))

	cloned, cleanup, err := CloneCoWDB(master)
	require.NoError(t, err)
	require.NotEqual(t, master, cloned)

	// Mutating the clone MUST NOT affect the golden master.
	require.NoError(t, os.WriteFile(cloned, []byte("mutated-overlay"), 0o600))
	masterAfter, err := os.ReadFile(master)
	require.NoError(t, err)
	require.Equal(t, "immutable-master-bytes", string(masterAfter))

	cleanup()
	_, statErr := os.Stat(cloned)
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func writeTestRun(t *testing.T, dir, name string, tel RunTelemetry) string {
	t.Helper()
	raw, err := json.MarshalIndent(tel, "", "  ")
	require.NoError(t, err)
	p := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(p, raw, 0o644))
	return p
}
