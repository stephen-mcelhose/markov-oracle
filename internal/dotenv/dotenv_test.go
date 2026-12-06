package dotenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	type testCase struct {
		name      string
		input     string
		wantPairs map[string]string
		wantErr   error
	}

	testCases := []testCase{
		{
			name:      "MUST ignore empty lines and comments",
			input:     "\n# This is a comment\n\n  # another comment\n",
			wantPairs: map[string]string{},
		},
		{
			name: "MUST parse simple key value pairs",
			input: `
GOOGLE_CLOUD_PROJECT=example-gcp-project
GOOGLE_CLOUD_LOCATION=us-central1
`,
			wantPairs: map[string]string{
				"GOOGLE_CLOUD_PROJECT":  "example-gcp-project",
				"GOOGLE_CLOUD_LOCATION": "us-central1",
			},
		},
		{
			name: "MUST parse export prefix and quoted values",
			input: `
export FOO="bar"
export BAZ='qux'
QUOTED_NEWLINE="line1\nline2"
`,
			wantPairs: map[string]string{
				"FOO":            "bar",
				"BAZ":            "qux",
				"QUOTED_NEWLINE": "line1\nline2",
			},
		},
		{
			name: "MUST ignore inline comments for unquoted values",
			input: `
PORT=8080 # default port
DEBUG=true
`,
			wantPairs: map[string]string{
				"PORT":  "8080",
				"DEBUG": "true",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(strings.NewReader(tc.input))
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantPairs, got)
		})
	}
}

func TestLoadFile(t *testing.T) {
	tempDir := t.TempDir()
	envPath := filepath.Join(tempDir, ".env")

	err := os.WriteFile(envPath, []byte("TEST_DOTENV_KEY=from_dotenv\nTEST_DOTENV_OVERWRITE=from_dotenv\n"), 0600)
	require.NoError(t, err)

	t.Setenv("TEST_DOTENV_OVERWRITE", "pre_existing")

	err = LoadFile(envPath)
	require.NoError(t, err)

	require.Equal(t, "from_dotenv", os.Getenv("TEST_DOTENV_KEY"))
	require.Equal(t, "pre_existing", os.Getenv("TEST_DOTENV_OVERWRITE"))
}
