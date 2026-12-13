package leandag

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExtractTheoremSlice(t *testing.T) {
	sample := "import Mathlib\nopen Complex\n\nlemma foo : True := by\n  trivial\n\nlemma bar : True := by\n  trivial\n"

	type testCase struct {
		name      string
		source    string
		lineStart int
		lineEnd   int
		wantPref  string
		wantDecl  string
		wantSuff  string
		wantErr   bool
	}

	testCases := []testCase{
		{
			name:      "MUST error when source is empty",
			source:    "   ",
			lineStart: 1,
			lineEnd:   1,
			wantErr:   true,
		},
		{
			name:      "MUST error when lineStart is less than 1",
			source:    sample,
			lineStart: 0,
			lineEnd:   5,
			wantErr:   true,
		},
		{
			name:      "MUST error when lineStart exceeds file lines",
			source:    sample,
			lineStart: 99,
			lineEnd:   100,
			wantErr:   true,
		},
		{
			name:      "MUST error when lineEnd is less than lineStart",
			source:    sample,
			lineStart: 5,
			lineEnd:   4,
			wantErr:   true,
		},
		{
			name:      "MUST split target declaration while preserving imports and trailing declarations",
			source:    sample,
			lineStart: 4,
			lineEnd:   5,
			wantPref:  "import Mathlib\nopen Complex\n",
			wantDecl:  "lemma foo : True := by\n  trivial",
			wantSuff:  "\nlemma bar : True := by\n  trivial\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ExtractTheoremSlice(tc.source, tc.lineStart, tc.lineEnd)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantPref, got.Prefix)
			require.Equal(t, tc.wantDecl, got.TargetDecl)
			require.Equal(t, tc.wantSuff, got.Suffix)
		})
	}
}

func TestSubstituteCandidate(t *testing.T) {
	slice := TheoremSlice{
		Prefix:     "import Mathlib\nopen Complex",
		TargetDecl: "lemma foo : True := by\n  trivial",
		Suffix:     "lemma bar : True := trivial",
	}

	type testCase struct {
		name          string
		slice         TheoremSlice
		candidateDecl string
		want          string
		wantErr       bool
	}

	testCases := []testCase{
		{
			name:          "MUST error when candidate declaration is empty",
			slice:         slice,
			candidateDecl: "  ",
			wantErr:       true,
		},
		{
			name:          "MUST splice candidate declaration preserving prefix and suffix verbatim",
			slice:         slice,
			candidateDecl: "lemma foo : True := True.intro\n",
			want:          "import Mathlib\nopen Complex\nlemma foo : True := True.intro\nlemma bar : True := trivial",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SubstituteCandidate(tc.slice, tc.candidateDecl)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}
