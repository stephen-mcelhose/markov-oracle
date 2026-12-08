package sandbox_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
	"github.com/stephen-mcelhose/markov-oracle/internal/verify"
	"github.com/stretchr/testify/require"
)

func resolveMarkovDir(tb testing.TB) string {
	tb.Helper()
	if envDir := os.Getenv("MARKOV_DIR"); envDir != "" {
		abs, err := filepath.Abs(envDir)
		require.NoError(tb, err)
		if _, err := os.Stat(filepath.Join(abs, "go.mod")); err == nil {
			return abs
		}
	}
	for _, rel := range []string{
		filepath.Join("..", "..", "..", "markov"),
		filepath.Join("..", "..", "..", "..", "..", "markov"),
	} {
		dir, err := filepath.Abs(rel)
		require.NoError(tb, err)
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
	}
	tb.Skip("local markov checkout not found; set MARKOV_DIR to run live sandbox tests")
	return ""
}

func TestValidateImports(t *testing.T) {
	type testCase struct {
		name string

		src string

		wantErr error
	}

	testCases := []testCase{
		{
			name:    "MUST reject os/exec import",
			src:     "package main\nimport \"os/exec\"\nfunc main() { _ = exec.Command(\"ls\") }\n",
			wantErr: sandbox.ErrDisallowedImport,
		},
		{
			name:    "MUST reject net/http import",
			src:     "package main\nimport \"net/http\"\nfunc main() { _ = http.MethodGet }\n",
			wantErr: sandbox.ErrDisallowedImport,
		},
		{
			name:    "MUST reject unsafe import",
			src:     "package main\nimport \"unsafe\"\nfunc main() { _ = unsafe.Sizeof(0) }\n",
			wantErr: sandbox.ErrDisallowedImport,
		},
		{
			name:    "MUST reject syscall import",
			src:     "package main\nimport \"syscall\"\nfunc main() { _ = syscall.SIGTERM }\n",
			wantErr: sandbox.ErrDisallowedImport,
		},
		{
			name:    "MUST reject os import",
			src:     "package main\nimport \"os\"\nfunc main() { _ = os.Args }\n",
			wantErr: sandbox.ErrDisallowedImport,
		},
		{
			name:    "MUST reject C cgo import",
			src:     "package main\nimport \"C\"\nfunc main() {}\n",
			wantErr: sandbox.ErrDisallowedImport,
		},
		{
			name:    "MUST reject invalid Go syntax with ErrSyntax",
			src:     "package main\nfunc main( {\n",
			wantErr: sandbox.ErrSyntax,
		},
		{
			name:    "MUST reject go:embed compiler directive",
			src:     "package main\n//go:embed /etc/passwd\nfunc main() {}\n",
			wantErr: sandbox.ErrDisallowedDirective,
		},
		{
			name:    "MUST reject go:generate compiler directive",
			src:     "package main\n//go:generate sh -c id\nfunc main() {}\n",
			wantErr: sandbox.ErrDisallowedDirective,
		},
		{
			name:    "MUST reject go:build compiler directive",
			src:     "//go:build linux\npackage main\nfunc main() {}\n",
			wantErr: sandbox.ErrDisallowedDirective,
		},
		{
			name:    "MUST reject oversized source exceeding MaxCodeBytes",
			src:     "package main\nfunc main() {}\n//" + strings.Repeat("a", sandbox.MaxCodeBytes),
			wantErr: sandbox.ErrCodeTooLarge,
		},
		{
			name: "MUST allow safe stdlib, gonum numerical packages, and markov subpackages",
			src: `package main
import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/stephen-mcelhose/markov"
	"github.com/stephen-mcelhose/markov/reduce"
	"github.com/stephen-mcelhose/markov/solve"
	"gonum.org/v1/gonum/mat"
)
func main() {
	_, _, _, _, _, _, _ = json.Marshal, fmt.Println, math.Abs, markov.DefaultTolerance, reduce.Lump, solve.Stationary, mat.NewDense
}
`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := sandbox.ValidateImports(tc.src)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestLintSource(t *testing.T) {
	type testCase struct {
		name string

		src       string
		antiTerms []string

		wantErr       error
		wantCount     int
		wantRuleID    string
		wantSeverity  string
		wantViolation bool
	}

	testCases := []testCase{
		{
			name:    "MUST return ErrSyntax on unparseable Go source",
			src:     "package main\nfunc broken( {\n",
			wantErr: sandbox.ErrSyntax,
		},
		{
			name: "MUST report error when Go doc comment contains raw LaTeX",
			src: `package main

// ComputeStationary solves \sum_j \pi_j P_{ji} = \pi_i using \frac{1}{n}.
func ComputeStationary() {}
`,
			wantViolation: true,
			wantCount:     1,
			wantRuleID:    sandbox.RuleNoRawLaTeXInGoDoc,
			wantSeverity:  sandbox.SeverityError,
		},
		{
			name: "MUST report error when Go doc comment contains display LaTeX delimiters",
			src: `package main

// Formula: $$P^t V = V \hat{P}^t$$
func Project() {}
`,
			wantViolation: true,
			wantCount:     1,
			wantRuleID:    sandbox.RuleNoRawLaTeXInGoDoc,
			wantSeverity:  sandbox.SeverityError,
		},
		{
			name: "MUST allow Unicode math in Go doc comments",
			src: `package main

// ComputeStationary solves πP = π with Σ πᵢ = 1 and πᵢ ≥ 0.
func ComputeStationary() {}
`,
			wantCount: 0,
		},
		{
			name: "MUST report error when func Test* name contains RFC 2119 keyword",
			src: `package main

func TestMUSTFoo() {}
`,
			wantViolation: true,
			wantCount:     1,
			wantRuleID:    sandbox.RuleNoRFC2119InTestName,
			wantSeverity:  sandbox.SeverityError,
		},
		{
			name: "MUST allow camelCase Must helper names in func Test* identifiers",
			src: `package main

func TestMustLump() {}
`,
			wantCount: 0,
		},
		{
			name: "MUST report warning when declared identifier matches avoided anti-term case-insensitively",
			src: `package main

type TransitionTable struct{}

func main() {
	steadyState := 1.0
	_ = steadyState
}
`,
			antiTerms:     []string{"TransitionTable", "SteadyState"},
			wantViolation: true,
			wantCount:     2,
			wantRuleID:    sandbox.RuleAvoidAntiTerm,
			wantSeverity:  sandbox.SeverityWarning,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := sandbox.LintSource(tc.src, tc.antiTerms)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, got, tc.wantCount)
			if tc.wantViolation {
				require.Equal(t, tc.wantRuleID, got[0].RuleID)
				require.Equal(t, tc.wantSeverity, got[0].Severity)
				require.Greater(t, got[0].Line, 0)
			}
		})
	}
}

func liveLumpAndStationarySnippet() string {
	return `package main

import (
	"encoding/json"
	"fmt"

	"github.com/stephen-mcelhose/markov"
	"github.com/stephen-mcelhose/markov/reduce"
	"github.com/stephen-mcelhose/markov/solve"
	"gonum.org/v1/gonum/mat"
)

func denseToSlices(d *mat.Dense) [][]float64 {
	r, c := d.Dims()
	out := make([][]float64, r)
	for i := 0; i < r; i++ {
		out[i] = make([]float64, c)
		for j := 0; j < c; j++ {
			out[i][j] = d.At(i, j)
		}
	}
	return out
}

func main() {
	raw := mat.NewDense(4, 4, []float64{
		0.4, 0.3, 0.2, 0.1,
		0.2, 0.5, 0.1, 0.2,
		0.3, 0.1, 0.3, 0.3,
		0.1, 0.3, 0.2, 0.4,
	})
	k, err := markov.NewKernel(raw, []string{"a0", "a1", "b0", "b1"})
	if err != nil {
		panic(err)
	}
	part := markov.Partition{{0, 1}, {2, 3}}
	lumped, err := reduce.Lump(k, part, nil, nil, markov.DefaultTolerance)
	if err != nil {
		panic(err)
	}
	pi, err := solve.Stationary(k, markov.DefaultTolerance)
	if err != nil {
		panic(err)
	}
	piHat, err := solve.Stationary(lumped, markov.DefaultTolerance)
	if err != nil {
		panic(err)
	}

	witness := map[string]any{
		"tol":               markov.DefaultTolerance,
		"kernel":            denseToSlices(k.P),
		"lumped_kernel":     denseToSlices(lumped.P),
		"stationary":        []float64(pi),
		"lumped_stationary": []float64(piHat),
		"partition":         [][]int(part),
		"horizon":           4,
	}
	b, err := json.Marshal(witness)
	if err != nil {
		panic(err)
	}
	fmt.Println("MARKOV_WITNESS_BEGIN")
	fmt.Println(string(b))
	fmt.Println("MARKOV_WITNESS_END")
}
`
}

func TestRunnerRun(t *testing.T) {
	markovDir := resolveMarkovDir(t)

	type testCase struct {
		name string

		timeout        time.Duration
		maxOutputBytes int
		req            sandbox.RunRequest

		wantErr       error
		wantExitCode  int
		wantTruncated bool
		wantVerified  bool
		assertExtra   func(t *testing.T, res *sandbox.RunResult)
	}

	testCases := []testCase{
		{
			name: "MUST reject disallowed import before execution",
			req: sandbox.RunRequest{
				Code: "package main\nimport \"os/exec\"\nfunc main() { _ = exec.Command(\"id\") }\n",
			},
			wantErr: sandbox.ErrDisallowedImport,
		},
		{
			name: "MUST reject syntax error before execution",
			req: sandbox.RunRequest{
				Code: "package main\nfunc main( {}\n",
			},
			wantErr: sandbox.ErrSyntax,
		},
		{
			name:    "MUST terminate infinite execution and return ErrTimeout",
			timeout: 2 * time.Second,
			req: sandbox.RunRequest{
				Code: "package main\nimport \"time\"\nfunc main() { time.Sleep(15 * time.Second) }\n",
			},
			wantErr: sandbox.ErrTimeout,
		},
		{
			name: "MUST reject forbidden go:linkname compiler directive before compilation",
			req: sandbox.RunRequest{
				Code: "package main\n//go:linkname foo runtime.nanotime\nfunc main() {}\n",
			},
			wantErr: sandbox.ErrDisallowedDirective,
		},
		{
			name: "MUST mark Verified false when no invariants are claimed and no witness is emitted",
			req: sandbox.RunRequest{
				Code: "package main\nimport \"fmt\"\nfunc main() { fmt.Println(42) }\n",
			},
			wantExitCode: 0,
			wantVerified: false,
		},
		{
			name:           "MUST cap stdout at MaxOutputBytes and mark Truncated",
			maxOutputBytes: 1024,
			req: sandbox.RunRequest{
				Code: "package main\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\nfunc main() { fmt.Print(strings.Repeat(\"x\", 8192)) }\n",
			},
			wantExitCode:  0,
			wantTruncated: true,
			wantVerified:  false,
			assertExtra: func(t *testing.T, res *sandbox.RunResult) {
				require.Equal(t, 1024, len(res.Stdout))
			},
		},
		{
			name: "MUST mark Verified false when Go doc contains raw LaTeX error violation",
			req: sandbox.RunRequest{
				Code: "package main\nimport \"fmt\"\n// Solve \\sum_i \\pi_i = 1.\nfunc main() { fmt.Println(\"ok\") }\n",
			},
			wantExitCode: 0,
			wantVerified: false,
			assertExtra: func(t *testing.T, res *sandbox.RunResult) {
				require.NotEmpty(t, res.RuleViolations)
				require.Equal(t, sandbox.SeverityError, res.RuleViolations[0].Severity)
			},
		},
		{
			name: "MUST preserve Verified true when only anti-term warning violation occurs alongside passing numerical witness",
			req: sandbox.RunRequest{
				Code:              "package main\nimport \"fmt\"\nfunc main() {\n\ttransitionTable := 1\n\t_ = transitionTable\n\tfmt.Println(\"MARKOV_WITNESS_BEGIN\")\n\tfmt.Println(`{\"tol\":1e-9,\"kernel\":[[0.5,0.5],[0.5,0.5]]}`)\n\tfmt.Println(\"MARKOV_WITNESS_END\")\n}\n",
				AntiTerms:         []string{"TransitionTable"},
				ClaimedInvariants: []string{"Row_Stochasticity"},
			},
			wantExitCode: 0,
			wantVerified: true,
			assertExtra: func(t *testing.T, res *sandbox.RunResult) {
				require.Len(t, res.RuleViolations, 1)
				require.Equal(t, sandbox.SeverityWarning, res.RuleViolations[0].Severity)
			},
		},
		{
			name: "MUST mark Verified false when claimed invariants are symbolic_only",
			req: sandbox.RunRequest{
				Code:              "package main\nimport \"fmt\"\nfunc main() {\n\tfmt.Println(\"MARKOV_WITNESS_BEGIN\")\n\tfmt.Println(`{\"tol\":1e-9,\"kernel\":[[0.5,0.5],[0.5,0.5]]}`)\n\tfmt.Println(\"MARKOV_WITNESS_END\")\n}\n",
				ClaimedInvariants: []string{"Unregistered_Symbolic_Invariant"},
			},
			wantExitCode: 0,
			wantVerified: false,
			assertExtra: func(t *testing.T, res *sandbox.RunResult) {
				require.Len(t, res.Verdicts, 1)
				require.Equal(t, verify.StatusSymbolicOnly, res.Verdicts[0].Status)
			},
		},
		{
			name: "MUST verify live 4-state lumpable and GTH stationary markov witness",
			req: sandbox.RunRequest{
				Code: liveLumpAndStationarySnippet(),
				ClaimedInvariants: []string{
					"urn:markov:inv:markov.NewKernel.Row_Stochasticity",
					"urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point",
					"urn:markov:inv:solve.Stationary.Multi_Step_Invariance",
					"urn:markov:inv:markov.Partition.DistributorMatrix.Left_Inverse_Identity",
					"urn:markov:inv:reduce.IsStronglyLumpable.Residual_Equivalence",
					"urn:markov:inv:reduce.Lump.Multi_Step_Commutation",
					"Stationary_Distribution_Projection",
				},
			},
			wantExitCode: 0,
			wantVerified: true,
			assertExtra: func(t *testing.T, res *sandbox.RunResult) {
				require.NotNil(t, res.Witness)
				require.Len(t, res.Verdicts, 7)
				for _, v := range res.Verdicts {
					require.Equal(t, verify.StatusPass, v.Status, "invariant %s failed: %s", v.InvariantID, v.Message)
				}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			runner, err := sandbox.NewRunner(sandbox.Config{
				MarkovDir:      markovDir,
				Timeout:        tc.timeout,
				MaxOutputBytes: tc.maxOutputBytes,
			})
			require.NoError(t, err)

			res, err := runner.Run(t.Context(), tc.req)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, res)
			require.Equal(t, tc.wantExitCode, res.ExitCode, "stderr: %s", res.Stderr)
			require.Equal(t, tc.wantTruncated, res.Truncated)
			require.Equal(t, tc.wantVerified, res.Verified)
			if tc.assertExtra != nil {
				tc.assertExtra(t, res)
			}
		})
	}
}

func BenchmarkSandboxRun(b *testing.B) {
	markovDir := resolveMarkovDir(b)
	runner, err := sandbox.NewRunner(sandbox.Config{
		MarkovDir: markovDir,
	})
	require.NoError(b, err)

	req := sandbox.RunRequest{
		Code: "package main\nimport \"fmt\"\nfunc main() { fmt.Println(\"ok\") }\n",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := runner.Run(context.Background(), req)
		require.NoError(b, err)
		require.Equal(b, 0, res.ExitCode)
	}
}
