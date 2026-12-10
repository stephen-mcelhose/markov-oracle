package provenance

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseToolCallID(t *testing.T) {
	type testCase struct {
		name string

		toolCallID string

		wantTool    string
		wantHasTime bool
		wantMillis  int64
	}

	testCases := []testCase{
		{
			name:        "empty id falls back to unknown_tool",
			toolCallID:  "   ",
			wantTool:    "unknown_tool",
			wantHasTime: false,
		},
		{
			name:        "acp id with unix millis parses tool name and utc timestamp",
			toolCallID:  "activate_skill__activate_skill_1796878164324_0",
			wantTool:    "activate_skill",
			wantHasTime: true,
			wantMillis:  1796878164324,
		},
		{
			name:        "double-underscore id without millis extracts tool prefix",
			toolCallID:  "run_shell_command__abc123",
			wantTool:    "run_shell_command",
			wantHasTime: false,
		},
		{
			name:        "bare tool name passes through unchanged",
			toolCallID:  "read_file",
			wantTool:    "read_file",
			wantHasTime: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			gotTool, gotTS := parseToolCallID(tc.toolCallID)
			require.Equal(t, tc.wantTool, gotTool)
			if tc.wantHasTime {
				require.Equal(t, time.UnixMilli(tc.wantMillis).UTC(), gotTS)
			} else {
				require.True(t, gotTS.IsZero())
			}
		})
	}
}

func TestClassifySkillBenchChannel(t *testing.T) {
	type testCase struct {
		name string

		toolName string
		kind     string

		wantChannel string
	}

	testCases := []testCase{
		{
			name:        "activate_skill maps to skill channel regardless of kind",
			toolName:    "activate_skill",
			kind:        "other",
			wantChannel: "skill",
		},
		{
			name:        "known acp kinds map directly",
			toolName:    "run_shell_command",
			kind:        "execute",
			wantChannel: "execute",
		},
		{
			name:        "unknown kind falls back to tool channel",
			toolName:    "custom_tool",
			kind:        "other",
			wantChannel: "tool",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.wantChannel, classifySkillBenchChannel(tc.toolName, tc.kind))
		})
	}
}

func TestDetectSoftShellError(t *testing.T) {
	type testCase struct {
		name string

		outputText string

		wantDetected bool
	}

	testCases := []testCase{
		{
			name:         "clean json stdout is not flagged as soft error",
			outputText:   "{'main_part_volume': 6242.89, 'main_part_material_id': 42}",
			wantDetected: false,
		},
		{
			name:         "python traceback is flagged as soft error",
			outputText:   "Traceback (most recent call last):\n  File \"<string>\", line 5",
			wantDetected: true,
		},
		{
			name:         "bash syntax error is flagged as soft error",
			outputText:   "/usr/bin/bash: -c: line 5: syntax error near unexpected token",
			wantDetected: true,
		},
		{
			name:         "python inline file string error is flagged as soft error",
			outputText:   "File \"<string>\", line 3\n    sys.path.append('/root')",
			wantDetected: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			sig, got := detectSoftShellError(tc.outputText)
			require.Equal(t, tc.wantDetected, got)
			if tc.wantDetected {
				require.NotEmpty(t, sig)
			}
		})
	}
}

func TestExtractSkillBenchURNs(t *testing.T) {
	type testCase struct {
		name string

		toolName   string
		title      string
		outputText string

		wantURNs []string
	}

	testCases := []testCase{
		{
			name:       "activate_skill extracts canonical skill urn",
			toolName:   "activate_skill",
			title:      `"mesh-analysis": Analyzes 3D mesh files`,
			outputText: "Skill **mesh-analysis** activated. Resources loaded from `/root/.agents/skills/mesh-analysis`",
			wantURNs:   []string{"urn:skillbench:skill:mesh-analysis"},
		},
		{
			name:     "read_file extracts file urn",
			toolName: "read_file",
			title:    "material_density_table.md",
			wantURNs: []string{"urn:skillbench:file:material_density_table.md"},
		},
		{
			name:     "write_file extracts target file urn",
			toolName: "write_file",
			title:    "Writing to calculate_mass.py",
			wantURNs: []string{"urn:skillbench:file:calculate_mass.py"},
		},
		{
			name:     "run_shell_command extracts referenced skill and file urns",
			toolName: "run_shell_command",
			title:    "python3 /root/.agents/skills/mesh-analysis/scripts/mesh_tool.py /root/scan_data.stl",
			wantURNs: []string{
				"urn:skillbench:file:root/.agents/skills/mesh-analysis/scripts/mesh_tool.py",
				"urn:skillbench:file:root/scan_data.stl",
				"urn:skillbench:skill:mesh-analysis",
			},
		},
		{
			name:     "run_shell_command ignores dot-directory prefixes like /root/.agents",
			toolName: "run_shell_command",
			title:    `python3 -c "import sys; sys.path.append('/root/.agents/skills/mesh-analysis/scripts')"`,
			wantURNs: []string{
				"urn:skillbench:skill:mesh-analysis",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.wantURNs, extractSkillBenchURNs(tc.toolName, tc.title, tc.outputText))
		})
	}
}

func TestLoadSkillBenchRun_Errors(t *testing.T) {
	type testCase struct {
		name string

		setupDir func(t *testing.T) string

		wantErrIs error
		wantErr   bool
	}

	testCases := []testCase{
		{
			name:      "MUST error when root directory is empty",
			setupDir:  func(_ *testing.T) string { return "   " },
			wantErrIs: ErrInvalidSkillBenchDir,
			wantErr:   true,
		},
		{
			name: "MUST error when root directory does not exist",
			setupDir: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "missing")
			},
			wantErrIs: ErrInvalidSkillBenchDir,
			wantErr:   true,
		},
		{
			name: "MUST error when directory has no trajectory files",
			setupDir: func(t *testing.T) string {
				return t.TempDir()
			},
			wantErrIs: ErrInvalidSkillBenchDir,
			wantErr:   true,
		},
		{
			name: "MUST error when acp_trajectory.jsonl contains malformed JSON",
			setupDir: func(t *testing.T) string {
				dir := t.TempDir()
				trajDir := filepath.Join(dir, "trial", "trajectory")
				require.NoError(t, os.MkdirAll(trajDir, 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(trajDir, "acp_trajectory.jsonl"), []byte("{not-json\n"), 0o644))
				return dir
			},
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadSkillBenchRun(tc.setupDir(t), DefaultSkillBenchParseOptions())
			require.Error(t, err)
			if tc.wantErrIs != nil {
				require.ErrorIs(t, err, tc.wantErrIs)
			}
		})
	}
}

func TestLoadSkillBenchRun_PilotFixture(t *testing.T) {
	fixtureRoot := filepath.Join("testdata", "skillbench", "cells")

	type modeExpectation struct {
		wantCalls      int
		wantSuccess    bool
		wantPartial    bool
		wantErrorCalls int
		wantSoftErrors int
		wantSkillURN   bool
	}

	type testCase struct {
		name string

		opts SkillBenchParseOptions

		wantByMode map[string]modeExpectation
	}

	testCases := []testCase{
		{
			name: "MUST parse all 3 pilot modes without double-counting and detect soft shell errors",
			opts: SkillBenchParseOptions{DetectSoftErrors: true},
			wantByMode: map[string]modeExpectation{
				"noskill": {
					wantCalls:      4,
					wantSuccess:    false,
					wantPartial:    true,
					wantErrorCalls: 1,
					wantSoftErrors: 1,
					wantSkillURN:   false,
				},
				"human-curated": {
					wantCalls:      14,
					wantSuccess:    true,
					wantPartial:    false,
					wantErrorCalls: 7, // 5 soft python errors + 2 hard write_file failures
					wantSoftErrors: 5,
					wantSkillURN:   true,
				},
				"aip-from-curated": {
					wantCalls:      5,
					wantSuccess:    false,
					wantPartial:    true,
					wantErrorCalls: 0,
					wantSoftErrors: 0,
					wantSkillURN:   true,
				},
			},
		},
		{
			name: "MUST preserve raw ACP status when soft-error detection is disabled",
			opts: SkillBenchParseOptions{DetectSoftErrors: false},
			wantByMode: map[string]modeExpectation{
				"noskill": {
					wantCalls:      4,
					wantSuccess:    false,
					wantPartial:    true,
					wantErrorCalls: 0,
					wantSoftErrors: 0,
					wantSkillURN:   false,
				},
				"human-curated": {
					wantCalls:      14,
					wantSuccess:    true,
					wantPartial:    false,
					wantErrorCalls: 2, // only the 2 hard write_file status=failed calls
					wantSoftErrors: 0,
					wantSkillURN:   true,
				},
				"aip-from-curated": {
					wantCalls:      5,
					wantSuccess:    false,
					wantPartial:    true,
					wantErrorCalls: 0,
					wantSoftErrors: 0,
					wantSkillURN:   true,
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			trials, err := LoadSkillBenchRun(fixtureRoot, tc.opts)
			require.NoError(t, err)
			require.Len(t, trials, 3)

			byMode := make(map[string]SkillBenchTrial, len(trials))
			for _, tr := range trials {
				require.Equal(t, "3d-scan-calc", tr.Task)
				require.Equal(t, "google-vertex/gemini-2.5-flash", tr.Model)
				byMode[tr.Mode] = tr
			}

			for mode, want := range tc.wantByMode {
				tr, ok := byMode[mode]
				require.True(t, ok, "missing mode %q", mode)
				require.Len(t, tr.Trajectory.Calls, want.wantCalls, "mode=%s calls", mode)
				require.Equal(t, want.wantSuccess, tr.Trajectory.Success, "mode=%s success", mode)
				require.Equal(t, want.wantPartial, tr.Partial, "mode=%s partial", mode)
				require.Equal(t, want.wantSoftErrors, tr.SoftErrorCalls, "mode=%s soft_errors", mode)

				errCalls := 0
				hasSkillURN := false
				for _, c := range tr.Trajectory.Calls {
					require.True(t, c.Status.Valid(), "mode=%s seq=%d invalid status %q", mode, c.Seq, c.Status)
					if c.Status == StatusError {
						errCalls++
					}
					for _, u := range c.TouchedURNs {
						if u == "urn:skillbench:skill:mesh-analysis" {
							hasSkillURN = true
						}
					}
				}
				require.Equal(t, want.wantErrorCalls, errCalls, "mode=%s error calls", mode)
				require.Equal(t, want.wantSkillURN, hasSkillURN, "mode=%s skill URN", mode)
			}
		})
	}
}

func TestLoadSkillBenchRun_FileStoreRoundTrip(t *testing.T) {
	fixtureRoot := filepath.Join("testdata", "skillbench", "cells")
	trials, err := LoadSkillBenchRun(fixtureRoot, DefaultSkillBenchParseOptions())
	require.NoError(t, err)

	ledgerPath := filepath.Join(t.TempDir(), "skillbench_provenance.jsonl")
	store, err := NewFileStore(ledgerPath, 500)
	require.NoError(t, err)

	totalCalls := 0
	for _, tr := range trials {
		for _, call := range tr.Trajectory.Calls {
			require.NoError(t, store.RecordErr(call))
			totalCalls++
		}
	}
	require.Equal(t, 23, totalCalls)

	replayed, err := NewFileStore(ledgerPath, 500)
	require.NoError(t, err)
	require.Len(t, replayed.Trajectories(), 3)
	require.Len(t, replayed.History(100), 23)
}
