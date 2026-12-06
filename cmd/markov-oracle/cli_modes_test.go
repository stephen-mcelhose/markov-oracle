package main

import (
	"bytes"
	"context"
	"flag"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClassifyInvocation(t *testing.T) {
	type testCase struct {
		name string
		args []string
		want invocationMode
	}

	testCases := []testCase{
		{name: "MUST route empty args to ADK launcher", args: nil, want: modeLauncher},
		{name: "MUST route console subcommand to ADK launcher", args: []string{"console"}, want: modeLauncher},
		{name: "MUST route web subcommand to ADK launcher", args: []string{"web", "-port", "8080"}, want: modeLauncher},
		{name: "MUST route train-and-improve subcommand to training loop", args: []string{"train-and-improve", "--optimize-for=hard"}, want: modeTrainAndImprove},
		{name: "MUST route export-graph subcommand to topology exporter", args: []string{"export-graph"}, want: modeExportGraph},
		{name: "MUST route positional prompt to ad-hoc prompt mode", args: []string{"compute stationary distribution"}, want: modeAdHocPrompt},
		{name: "MUST route session-flagged prompt to ad-hoc prompt mode", args: []string{"--session=s1", "check lumpability"}, want: modeAdHocPrompt},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, classifyInvocation(tc.args))
		})
	}
}

func TestParseAdHocArgs(t *testing.T) {
	type testCase struct {
		name        string
		args        []string
		wantSession string
		wantPrompt  string
		wantErr     bool
	}

	testCases := []testCase{
		{
			name:        "MUST parse explicit session flag and prompt text",
			args:        []string{"--session=sess-42", "What error does solve.Stationary return?"},
			wantSession: "sess-42",
			wantPrompt:  "What error does solve.Stationary return?",
		},
		{
			name:       "MUST auto-generate session id when --session is omitted",
			args:       []string{"Check", "row", "stochasticity"},
			wantPrompt: "Check row stochasticity",
		},
		{
			name:    "MUST error when prompt text is empty",
			args:    []string{"--session=sess-empty"},
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			sid, prompt, err := parseAdHocArgs(tc.args, &buf)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantPrompt, prompt)
			if tc.wantSession != "" {
				require.Equal(t, tc.wantSession, sid)
			} else {
				require.NotEmpty(t, sid)
			}
		})
	}
}

func TestParseTrainFlags(t *testing.T) {
	type testCase struct {
		name         string
		args         []string
		wantOptFor   string
		wantSplit    string
		wantMode     string
		wantApply    bool
		wantLimit    int
		wantIter     int
		wantFailFast bool
		wantMaxFails int
		wantErr      bool
	}

	testCases := []testCase{
		{
			name:         "MUST populate safe read-only defaults when flags are omitted",
			args:         nil,
			wantOptFor:   "all",
			wantSplit:    "train",
			wantMode:     "oracle",
			wantApply:    false,
			wantLimit:    0,
			wantIter:     1,
			wantFailFast: false,
			wantMaxFails: 0,
		},
		{
			name:         "MUST parse compare mode with difficulty, split, limit, and apply-cypher flags",
			args:         []string{"--optimize-for=hard", "--split=holdout", "--mode=compare", "--limit=4", "--iterations=2", "--apply-cypher"},
			wantOptFor:   "hard",
			wantSplit:    "holdout",
			wantMode:     "compare",
			wantApply:    true,
			wantLimit:    4,
			wantIter:     2,
			wantFailFast: false,
			wantMaxFails: 0,
		},
		{
			name:         "MUST configure early bail via fail-fast and max-failures flags",
			args:         []string{"--fail-fast", "--max-failures=2"},
			wantOptFor:   "all",
			wantSplit:    "train",
			wantMode:     "oracle",
			wantFailFast: true,
			wantMaxFails: 2,
			wantIter:     1,
		},
		{
			name:         "MUST default max-failures to 1 when only fail-fast is passed",
			args:         []string{"--fail-fast"},
			wantOptFor:   "all",
			wantSplit:    "train",
			wantMode:     "oracle",
			wantFailFast: true,
			wantMaxFails: 1,
			wantIter:     1,
		},
		{
			name:    "MUST reject invalid --optimize-for tier",
			args:    []string{"--optimize-for=extreme"},
			wantErr: true,
		},
		{
			name:    "MUST reject invalid --split value",
			args:    []string{"--split=dev"},
			wantErr: true,
		},
		{
			name:    "MUST reject invalid --mode value",
			args:    []string{"--mode=hybrid"},
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			got, err := parseTrainFlags(tc.args, &buf)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantOptFor, got.optimizeFor)
			require.Equal(t, tc.wantSplit, got.split)
			require.Equal(t, tc.wantMode, got.evalMode)
			require.Equal(t, tc.wantApply, got.applyCypher)
			require.Equal(t, tc.wantLimit, got.limit)
			require.Equal(t, tc.wantIter, got.iterations)
			require.Equal(t, tc.wantFailFast, got.failFast)
			require.Equal(t, tc.wantMaxFails, got.maxFailures)
		})
	}
}

func TestRunHelpListsTrainAndImproveMode(t *testing.T) {
	var buf bytes.Buffer
	err := run(context.Background(), []string{"-h"}, &buf)
	require.ErrorIs(t, err, flag.ErrHelp)
	out := buf.String()
	require.Contains(t, out, "train-and-improve")
	require.Contains(t, out, "--session")
	require.Contains(t, out, "-provenance")
}
