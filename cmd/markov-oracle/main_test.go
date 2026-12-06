package main

import (
	"bytes"
	"context"
	"flag"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/genai"
)

func TestParseLeadingFlags(t *testing.T) {
	type testCase struct {
		name          string
		env           map[string]string
		args          []string
		wantDB        string
		wantMarkov    string
		wantModel     string
		wantRemaining []string
		wantErr       error
	}

	testCases := []testCase{
		{
			name:          "MUST parse default flags with empty args",
			args:          nil,
			wantDB:        defaultDBPath,
			wantMarkov:    defaultMarkovDir,
			wantModel:     defaultModelName,
			wantRemaining: nil,
		},
		{
			name: "MUST respect environment defaults when CLI flags are omitted",
			env: map[string]string{
				"ORACLE_DB_PATH":    "/tmp/custom.rl",
				"ORACLE_MARKOV_DIR": "/tmp/markov",
				"GEMINI_MODEL_NAME": "gemini-2.5-pro",
			},
			args:          []string{"console"},
			wantDB:        "/tmp/custom.rl",
			wantMarkov:    "/tmp/markov",
			wantModel:     "gemini-2.5-pro",
			wantRemaining: []string{"console"},
		},
		{
			name:          "MUST isolate leading oracle flags and forward web launcher subcommands and flags",
			args:          []string{"-db", "custom.rl", "-markov", "../m", "-model=gemini-2.5-pro", "web", "-port", "9090", "api", "webui"},
			wantDB:        "custom.rl",
			wantMarkov:    "../m",
			wantModel:     "gemini-2.5-pro",
			wantRemaining: []string{"web", "-port", "9090", "api", "webui"},
		},
		{
			name:          "MUST forward all args after double dash separator to launcher",
			args:          []string{"-db", "a.rl", "--", "web", "-port", "8080", "api", "webui"},
			wantDB:        "a.rl",
			wantMarkov:    defaultMarkovDir,
			wantModel:     defaultModelName,
			wantRemaining: []string{"web", "-port", "8080", "api", "webui"},
		},
		{
			name:    "MUST return flag.ErrHelp when help flag is passed",
			args:    []string{"-h"},
			wantErr: flag.ErrHelp,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ORACLE_DB_PATH", "")
			t.Setenv("ORACLE_MARKOV_DIR", "")
			t.Setenv("GEMINI_MODEL_NAME", "")
			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			var buf bytes.Buffer
			got, remaining, err := parseLeadingFlags(tc.args, &buf)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantDB, got.dbPath)
			require.Equal(t, tc.wantMarkov, got.markovDir)
			require.Equal(t, tc.wantModel, got.modelName)
			require.Equal(t, tc.wantRemaining, remaining)
		})
	}
}

func TestGeminiClientConfigFromEnv(t *testing.T) {
	type testCase struct {
		name         string
		env          map[string]string
		wantAPIKey   string
		wantBackend  genai.Backend
		wantProject  string
		wantLocation string
		wantErr      bool
	}

	testCases := []testCase{
		{
			name:    "MUST error when neither API key nor Vertex AI project is set",
			wantErr: true,
		},
		{
			name:       "MUST prefer GOOGLE_API_KEY when set",
			env:        map[string]string{"GOOGLE_API_KEY": "key-google", "GEMINI_API_KEY": "key-gemini"},
			wantAPIKey: "key-google",
		},
		{
			name:       "MUST fall back to GEMINI_API_KEY when GOOGLE_API_KEY is unset",
			env:        map[string]string{"GEMINI_API_KEY": "key-gemini"},
			wantAPIKey: "key-gemini",
		},
		{
			name:         "MUST configure Vertex AI with default us-central1 region when GOOGLE_CLOUD_PROJECT is set",
			env:          map[string]string{"GOOGLE_CLOUD_PROJECT": "demo-project"},
			wantBackend:  genai.BackendVertexAI,
			wantProject:  "demo-project",
			wantLocation: defaultVertexRegion,
		},
		{
			name:         "MUST honor GOOGLE_CLOUD_LOCATION override for Vertex AI",
			env:          map[string]string{"GOOGLE_CLOUD_PROJECT": "demo-project", "GOOGLE_CLOUD_LOCATION": "europe-west4"},
			wantBackend:  genai.BackendVertexAI,
			wantProject:  "demo-project",
			wantLocation: "europe-west4",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOOGLE_API_KEY", "")
			t.Setenv("GEMINI_API_KEY", "")
			t.Setenv("GOOGLE_CLOUD_PROJECT", "")
			t.Setenv("GOOGLE_CLOUD_LOCATION", "")
			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			got, err := geminiClientConfigFromEnv()
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantAPIKey, got.APIKey)
			require.Equal(t, tc.wantBackend, got.Backend)
			require.Equal(t, tc.wantProject, got.Project)
			require.Equal(t, tc.wantLocation, got.Location)
		})
	}
}

func TestRunHelpListsWebAndConsoleModes(t *testing.T) {
	var buf bytes.Buffer
	err := run(context.Background(), []string{"-h"}, &buf)
	require.ErrorIs(t, err, flag.ErrHelp)
	out := buf.String()
	require.Contains(t, out, "console")
	require.Contains(t, out, "web")
	require.Contains(t, out, "webui")
	require.Contains(t, out, "-db")
	require.Contains(t, out, "-markov")
}
