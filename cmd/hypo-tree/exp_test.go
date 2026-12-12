package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stephen-mcelhose/markov-oracle/internal/hypotree"
	"github.com/stretchr/testify/require"
)

func TestHypoTreeCLI_Lifecycle(t *testing.T) {
	tmp := t.TempDir()

	// 1. init via alias `experiment`
	var out bytes.Buffer
	cmd := newRootCmd()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{
		"experiment", "init", "sample-track",
		"--base-dir", tmp,
		"--domain", "lean4",
		"--oracle", "docker",
	})
	require.NoError(t, cmd.Execute())
	require.Contains(t, out.String(), `"slug": "sample-track"`)

	trackDir := filepath.Join(tmp, "sample-track")
	require.FileExists(t, filepath.Join(trackDir, "OVERVIEW.md"))

	// 2. pre-register
	out.Reset()
	cmd = newRootCmd()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{
		"exp", "pre-register",
		"--exp", trackDir,
		"--node", "iter1",
		"--knob", "discovery_policy=inline_first",
		"--falsification", "pass_rate < 0.80",
	})
	require.NoError(t, cmd.Execute())
	specPath := filepath.Join(trackDir, "experiment-spec-iter1.md")
	require.FileExists(t, specPath)

	// 3. check-baselines on declarative suite JSON
	suitePath := filepath.Join(trackDir, "suites", "demo.json")
	suiteBytes, err := json.Marshal(hypotree.SuiteManifest{
		SuiteName: "demo",
		Domain:    hypotree.DomainLean4,
		Items: []hypotree.SuiteItem{
			{ID: "T1", Split: "train", Name: "t1", BaselineCode: "theorem t1 : True := trivial"},
			{ID: "H1", Split: "heldout", Name: "h1", BaselineCode: "theorem h1 : True := trivial"},
		},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(suitePath, suiteBytes, 0o644))

	out.Reset()
	cmd = newRootCmd()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"exp", "check-baselines", "--exp", trackDir, "--suite", suitePath})
	require.NoError(t, cmd.Execute())
	require.Contains(t, out.String(), `"passed": true`)

	// 4. dry-run
	out.Reset()
	cmd = newRootCmd()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"exp", "dry-run", "--exp", trackDir, "--spec", specPath, "--suite", suitePath})
	require.NoError(t, cmd.Execute())
	require.Contains(t, out.String(), `"status": "dry_run_ok"`)
}
