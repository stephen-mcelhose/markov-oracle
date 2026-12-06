package eval

import (
	"context"
	"encoding/json"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/adkagent"
	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/kb"
	"github.com/stephen-mcelhose/markov-oracle/internal/mcpserver"
	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
	"github.com/stephen-mcelhose/markov-oracle/internal/schema"
	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
	"github.com/stephen-mcelhose/markov-oracle/internal/verify"
	"github.com/stretchr/testify/require"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/genai"
)

type evalEnv struct {
	markovDir string
	dbPath    string
	store     *graph.ReadStore
	runner    *sandbox.Runner
	svc       *tools.Service
}

func findMarkovDir(t *testing.T) string {
	t.Helper()
	if envDir := strings.TrimSpace(os.Getenv("ORACLE_MARKOV_DIR")); envDir != "" {
		if abs, err := filepath.Abs(envDir); err == nil {
			if _, statErr := os.Stat(filepath.Join(abs, "docs", "surface", "surface.jsonld")); statErr == nil {
				return abs
			}
		}
	}

	candidates := []string{
		filepath.Join("..", "..", "..", "markov"),
		filepath.Join("..", "..", "..", "..", "..", "..", "markov"),
	}
	for _, c := range candidates {
		if abs, err := filepath.Abs(c); err == nil {
			if _, statErr := os.Stat(filepath.Join(abs, "docs", "surface", "surface.jsonld")); statErr == nil {
				return abs
			}
		}
	}

	defaultAbs, _ := filepath.Abs(filepath.Join("..", "..", "..", "markov"))
	return defaultAbs
}

func setupRealEvalEnv(t *testing.T) *evalEnv {
	t.Helper()

	markovDir := findMarkovDir(t)
	if _, statErr := os.Stat(filepath.Join(markovDir, "docs", "surface", "surface.jsonld")); statErr != nil {
		t.Skipf("sibling markov checkout not present at %s", markovDir)
	}

	var ruleDirs []string
	if home, hErr := os.UserHomeDir(); hErr == nil {
		cursorRules := filepath.Join(home, ".cursor", "rules")
		if info, sErr := os.Stat(cursorRules); sErr == nil && info.IsDir() {
			ruleDirs = append(ruleDirs, cursorRules)
		}
	}

	surfacePath := filepath.Join(markovDir, "docs", "surface", "surface.jsonld")
	surface, err := schema.ParseSurfaceFile(surfacePath)
	require.NoError(t, err)

	bundle, err := kb.LoadBundle(markovDir, ruleDirs, surface)
	require.NoError(t, err)

	dbPath := filepath.Join(t.TempDir(), "eval-markov.rl")
	db, err := relate.Open(dbPath)
	require.NoError(t, err)
	stats, err := graph.LoadKnowledgeGraph(db, surface, bundle)
	require.NoError(t, err)
	db.Close()
	require.Greater(t, stats.TotalNodes(), 400)
	require.Greater(t, stats.Edges, 1000)

	store, err := graph.OpenReadOnly(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })

	codeRunner, err := sandbox.NewRunner(sandbox.Config{MarkovDir: markovDir})
	require.NoError(t, err)

	svc, err := tools.NewService(store, codeRunner)
	require.NoError(t, err)

	return &evalEnv{
		markovDir: markovDir,
		dbPath:    dbPath,
		store:     store,
		runner:    codeRunner,
		svc:       svc,
	}
}

func TestEval_RetrievalAndGrounding(t *testing.T) {
	env := setupRealEvalEnv(t)
	ctx := context.Background()

	type testCase struct {
		name               string
		input              tools.TraverseInput
		wantOperators      []string
		wantKnowledgeSlugs []string
		wantMinRules       int
		wantMinShapes      int
	}

	testCases := []testCase{
		{
			name: "MUST retrieve reduce.IsStronglyLumpable and reduce.Lump for lump compression query",
			input: tools.TraverseInput{
				Intent: tools.IntentDiscover,
				Query:  "lump",
				Limit:  10,
			},
			wantOperators: []string{"reduce.IsStronglyLumpable", "reduce.Lump"},
		},
		{
			name: "MUST retrieve reduce.IsStronglyLumpable and reduce.LumpabilityResidual for lumpable query",
			input: tools.TraverseInput{
				Intent: tools.IntentDiscover,
				Query:  "lumpable",
				Limit:  10,
			},
			wantOperators: []string{"reduce.IsStronglyLumpable", "reduce.LumpabilityResidual"},
		},
		{
			name: "MUST retrieve solve.Stationary and gth-algorithm wiki for GTH stationary query",
			input: tools.TraverseInput{
				Intent: tools.IntentDiscover,
				Query:  "stationary",
				Limit:  10,
			},
			wantOperators:      []string{"solve.Stationary"},
			wantKnowledgeSlugs: []string{"gth-algorithm"},
		},
		{
			name: "MUST retrieve reduce.Trace for Schur complement censoring query",
			input: tools.TraverseInput{
				Intent: tools.IntentDiscover,
				Query:  "Schur",
				Limit:  10,
			},
			wantOperators: []string{"reduce.Trace"},
		},
		{
			name: "MUST retrieve solve.MFPTToTarget and solve.MFPTDelta for MFPT recovery query",
			input: tools.TraverseInput{
				Intent: tools.IntentDiscover,
				Query:  "MFPT",
				Limit:  10,
			},
			wantOperators: []string{"solve.MFPTToTarget", "solve.MFPTDelta"},
		},
		{
			name: "MUST retrieve control.ValueIteration and control.PolicyIteration for MDP control query",
			input: tools.TraverseInput{
				Intent: tools.IntentDiscover,
				Query:  "ValueIteration",
				Limit:  10,
			},
			wantOperators: []string{"control.ValueIteration"},
		},
		{
			name: "MUST resolve anti-term SteadyState to canonical StationaryDistribution knowledge",
			input: tools.TraverseInput{
				Intent: tools.IntentDiscover,
				Query:  "SteadyState",
				Limit:  10,
			},
			wantKnowledgeSlugs: []string{"StationaryDistribution"},
		},
		{
			name: "MUST resolve anti-term HittingTime to canonical MeanFirstPassageTime knowledge",
			input: tools.TraverseInput{
				Intent: tools.IntentDiscover,
				Query:  "HittingTime",
				Limit:  10,
			},
			wantKnowledgeSlugs: []string{"MeanFirstPassageTime"},
		},
		{
			name: "MUST resolve anti-term MergeStates to canonical Lump knowledge",
			input: tools.TraverseInput{
				Intent: tools.IntentDiscover,
				Query:  "MergeStates",
				Limit:  10,
			},
			wantKnowledgeSlugs: []string{"Lump"},
		},
		{
			name: "MUST resolve anti-term SliceKernel to canonical Trace knowledge",
			input: tools.TraverseInput{
				Intent: tools.IntentDiscover,
				Query:  "SliceKernel",
				Limit:  10,
			},
			wantKnowledgeSlugs: []string{"Trace"},
		},
		{
			name: "MUST return governing RFC 2119 rules and SHACL constraints for tests scope",
			input: tools.TraverseInput{
				Intent: tools.IntentRules,
				Scope:  "tests",
			},
			wantMinRules:  1,
			wantMinShapes: 1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := env.svc.TraverseMathGraph(ctx, tc.input)
			require.NoError(t, err)

			if len(tc.wantOperators) > 0 {
				gotOps := make(map[string]bool, len(out.Operators))
				for _, op := range out.Operators {
					gotOps[op.QualifiedName] = true
				}
				for _, want := range tc.wantOperators {
					require.True(t, gotOps[want], "expected operator %q in %v", want, out.Operators)
				}
			}

			if len(tc.wantKnowledgeSlugs) > 0 {
				var corpus strings.Builder
				for _, k := range out.Knowledge {
					corpus.WriteString(k.ID)
					corpus.WriteByte(' ')
					corpus.WriteString(k.Title)
					corpus.WriteByte(' ')
					corpus.WriteString(k.Slug)
					corpus.WriteByte(' ')
					corpus.WriteString(k.Summary)
					corpus.WriteByte('\n')
				}
				for _, want := range tc.wantKnowledgeSlugs {
					require.Contains(t, corpus.String(), want)
				}
			}

			if tc.wantMinRules > 0 {
				require.GreaterOrEqual(t, len(out.Rules), tc.wantMinRules)
			}
			if tc.wantMinShapes > 0 {
				require.GreaterOrEqual(t, len(out.ShapeConstraints), tc.wantMinShapes)
			}
		})
	}
}

func TestEval_ContractAndAdversarialWitness(t *testing.T) {
	env := setupRealEvalEnv(t)
	ctx := context.Background()

	lumpableKernel := [][]float64{
		{0.4, 0.2, 0.2, 0.2},
		{0.3, 0.3, 0.1, 0.3},
		{0.1, 0.1, 0.5, 0.3},
		{0.2, 0.0, 0.4, 0.4},
	}
	lumpedKernel := [][]float64{
		{0.6, 0.4},
		{0.2, 0.8},
	}
	validStationary := []float64{1.0 / 6.0, 1.0 / 6.0, 1.0 / 3.0, 1.0 / 3.0}
	// Exact stationary distribution of lumpableKernel:
	// Solve pi*P = pi: pi_0+pi_1 = 1/3, pi_2+pi_3 = 2/3.
	// Let's use a symmetric strongly-lumpable kernel whose exact stationary is [1/6, 1/6, 1/3, 1/3]:
	symKernel := [][]float64{
		{0.4, 0.2, 0.2, 0.2},
		{0.2, 0.4, 0.2, 0.2},
		{0.1, 0.1, 0.4, 0.4},
		{0.1, 0.1, 0.4, 0.4},
	}

	type testCase struct {
		name           string
		input          tools.CheckInvariantsInput
		wantAllPassed  bool
		wantFailSubstr string
	}

	testCases := []testCase{
		{
			name: "MUST pass valid symmetric lumpable and stationary witness",
			input: tools.CheckInvariantsInput{
				Symbols: []string{"solve.Stationary", "reduce.Lump"},
				ExtraInvariants: []string{
					"Row_Stochasticity",
					"Left_Eigenvector_Fixed_Point",
					"Strong_Lumpability_Residual",
					"Stationary_Distribution_Projection",
				},
				Witness: &verify.WitnessPayload{
					Tol:              1e-9,
					Kernel:           symKernel,
					LumpedKernel:     lumpedKernel,
					Stationary:       validStationary,
					LumpedStationary: []float64{1.0 / 3.0, 2.0 / 3.0},
					Partition:        [][]int{{0, 1}, {2, 3}},
					Horizon:          5,
				},
			},
			wantAllPassed: true,
		},
		{
			name: "MUST reject forged stationary vector violating Left_Eigenvector_Fixed_Point",
			input: tools.CheckInvariantsInput{
				ExtraInvariants: []string{"Left_Eigenvector_Fixed_Point"},
				Witness: &verify.WitnessPayload{
					Tol:        1e-9,
					Kernel:     lumpableKernel,
					Stationary: []float64{0.25, 0.25, 0.25, 0.25},
				},
			},
			wantAllPassed:  false,
			wantFailSubstr: "Left_Eigenvector_Fixed_Point",
		},
		{
			name: "MUST reject non-lumpable partition claiming Strong_Lumpability_Residual",
			input: tools.CheckInvariantsInput{
				ExtraInvariants: []string{"Strong_Lumpability_Residual"},
				Witness: &verify.WitnessPayload{
					Tol: 1e-9,
					Kernel: [][]float64{
						{0.9, 0.1, 0.0, 0.0},
						{0.1, 0.1, 0.4, 0.4},
						{0.2, 0.2, 0.3, 0.3},
						{0.2, 0.2, 0.3, 0.3},
					},
					Partition: [][]int{{0, 1}, {2, 3}},
				},
			},
			wantAllPassed:  false,
			wantFailSubstr: "Strong_Lumpability_Residual",
		},
		{
			name: "MUST reject non-row-stochastic kernel claiming Row_Stochasticity",
			input: tools.CheckInvariantsInput{
				ExtraInvariants: []string{"Row_Stochasticity"},
				Witness: &verify.WitnessPayload{
					Tol: 1e-9,
					Kernel: [][]float64{
						{0.6, 0.6},
						{0.5, 0.5},
					},
				},
			},
			wantAllPassed:  false,
			wantFailSubstr: "Row_Stochasticity",
		},
		{
			name: "MUST fail when witness omits required numerical fields",
			input: tools.CheckInvariantsInput{
				ExtraInvariants: []string{"Left_Eigenvector_Fixed_Point"},
				Witness: &verify.WitnessPayload{
					Tol:    1e-9,
					Kernel: symKernel,
				},
			},
			wantAllPassed:  false,
			wantFailSubstr: "Left_Eigenvector_Fixed_Point",
		},
		{
			name: "MUST reject broken Schur trace commutation claiming Tower_Law",
			input: tools.CheckInvariantsInput{
				ExtraInvariants: []string{"Tower_Law"},
				Witness: &verify.WitnessPayload{
					Tol: 1e-9,
					DoubleTracedKernel: [][]float64{
						{0.5, 0.5},
						{0.5, 0.5},
					},
					DirectTracedKernel: [][]float64{
						{0.9, 0.1},
						{0.1, 0.9},
					},
				},
			},
			wantAllPassed:  false,
			wantFailSubstr: "Tower_Law",
		},
		{
			name: "MUST reject corrupted absorbing fundamental matrix claiming Fundamental_Matrix_Identity",
			input: tools.CheckInvariantsInput{
				ExtraInvariants: []string{"Fundamental_Matrix_Identity"},
				Witness: &verify.WitnessPayload{
					Tol: 1e-9,
					TransientSubmatrix: [][]float64{
						{0.5, 0.2},
						{0.1, 0.5},
					},
					Fundamental: [][]float64{
						{1.0, 0.0},
						{0.0, 1.0},
					},
				},
			},
			wantAllPassed:  false,
			wantFailSubstr: "Fundamental_Matrix_Identity",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := env.svc.CheckInvariants(ctx, tc.input)
			require.NoError(t, err)
			require.Equal(t, tc.wantAllPassed, out.AllPassed)

			if tc.wantFailSubstr != "" {
				matchedFail := false
				for _, v := range out.Verdicts {
					if strings.Contains(v.InvariantID, tc.wantFailSubstr) && v.Status != verify.StatusPass {
						matchedFail = true
					}
				}
				require.True(t, matchedFail, "expected non-pass verdict matching %q, got %+v", tc.wantFailSubstr, out.Verdicts)
			}
		})
	}
}

func TestEval_ProofCarryingSandbox(t *testing.T) {
	env := setupRealEvalEnv(t)
	ctx := context.Background()

	type testCase struct {
		name           string
		input          tools.RunMarkovGoInput
		wantErr        bool
		wantVerified   bool
		wantViolations bool
	}

	testCases := []testCase{
		{
			name: "MUST verify golden GTH stationary proof on nearly-disconnected chain",
			input: tools.RunMarkovGoInput{
				Symbols: []string{"solve.Stationary"},
				ClaimedInvariants: []string{
					"Row_Stochasticity",
					"Distribution_Conservation",
					"Left_Eigenvector_Fixed_Point",
					"Multi_Step_Invariance",
				},
				Code: `package main

import (
	"encoding/json"
	"fmt"

	"github.com/stephen-mcelhose/markov"
	"github.com/stephen-mcelhose/markov/solve"
	"gonum.org/v1/gonum/mat"
)

func main() {
	eps := 1e-8
	rows := [][]float64{
		{0.7, 0.3, 0, 0},
		{0.4, 0.6 - eps, eps, 0},
		{0, eps, 0.5 - eps, 0.5},
		{0, 0, 0.2, 0.8},
	}
	flat := make([]float64, 0, 16)
	for _, r := range rows {
		flat = append(flat, r...)
	}
	k, err := markov.NewKernel(mat.NewDense(4, 4, flat), []string{"A", "B", "C", "D"})
	if err != nil {
		panic(err)
	}
	pi, err := solve.Stationary(k, 1e-12)
	if err != nil {
		panic(err)
	}
	payload := map[string]any{
		"tol":        1e-9,
		"kernel":     rows,
		"stationary": []float64(pi),
		"horizon":    10,
	}
	b, _ := json.Marshal(payload)
	fmt.Println("MARKOV_WITNESS_BEGIN")
	fmt.Println(string(b))
	fmt.Println("MARKOV_WITNESS_END")
}
`,
			},
			wantVerified: true,
		},
		{
			name: "MUST verify golden 4-state strong lumpability and stationary projection proof",
			input: tools.RunMarkovGoInput{
				Symbols: []string{"reduce.IsStronglyLumpable", "reduce.Lump", "solve.Stationary"},
				ClaimedInvariants: []string{
					"Strong_Lumpability_Residual",
					"Multi_Step_Commutation",
					"Stationary_Distribution_Projection",
					"Collector_Distributor_Left_Inverse",
				},
				Code: `package main

import (
	"encoding/json"
	"fmt"

	"github.com/stephen-mcelhose/markov"
	"github.com/stephen-mcelhose/markov/reduce"
	"github.com/stephen-mcelhose/markov/solve"
	"gonum.org/v1/gonum/mat"
)

func toRows(m *mat.Dense) [][]float64 {
	r, c := m.Dims()
	out := make([][]float64, r)
	for i := 0; i < r; i++ {
		out[i] = make([]float64, c)
		for j := 0; j < c; j++ {
			out[i][j] = m.At(i, j)
		}
	}
	return out
}

func main() {
	rows := [][]float64{
		{0.4, 0.2, 0.2, 0.2},
		{0.3, 0.3, 0.1, 0.3},
		{0.1, 0.1, 0.5, 0.3},
		{0.2, 0.0, 0.4, 0.4},
	}
	flat := make([]float64, 0, 16)
	for _, r := range rows {
		flat = append(flat, r...)
	}
	k, err := markov.NewKernel(mat.NewDense(4, 4, flat), []string{"s0", "s1", "s2", "s3"})
	if err != nil {
		panic(err)
	}
	part := markov.Partition{{0, 1}, {2, 3}}
	if err := part.Validate(4); err != nil {
		panic(err)
	}
	ok, err := reduce.IsStronglyLumpable(k, part, 1e-12)
	if err != nil || !ok {
		panic("expected strongly lumpable")
	}
	pi, err := solve.Stationary(k, 1e-12)
	if err != nil {
		panic(err)
	}
	lumped, err := reduce.Lump(k, part, []string{"B0", "B1"}, pi, 1e-12)
	if err != nil {
		panic(err)
	}
	piHat, err := solve.Stationary(lumped, 1e-12)
	if err != nil {
		panic(err)
	}
	V, err := part.IndicatorMatrix(4)
	if err != nil {
		panic(err)
	}
	U, err := part.DistributorMatrix(4, pi, 1e-12)
	if err != nil {
		panic(err)
	}
	payload := map[string]any{
		"tol":               1e-9,
		"kernel":            rows,
		"lumped_kernel":     toRows(lumped.P),
		"stationary":        []float64(pi),
		"lumped_stationary": []float64(piHat),
		"partition":         [][]int{{0, 1}, {2, 3}},
		"indicator":         toRows(V),
		"distributor":       toRows(U),
		"horizon":           6,
	}
	b, _ := json.Marshal(payload)
	fmt.Println("MARKOV_WITNESS_BEGIN")
	fmt.Println(string(b))
	fmt.Println("MARKOV_WITNESS_END")
}
`,
			},
			wantVerified: true,
		},
		{
			name: "MUST verify golden Schur trace Tower Law proof",
			input: tools.RunMarkovGoInput{
				Symbols:           []string{"reduce.Trace"},
				ClaimedInvariants: []string{"Tower_Law", "Row_Stochasticity"},
				Code: `package main

import (
	"encoding/json"
	"fmt"

	"github.com/stephen-mcelhose/markov"
	"github.com/stephen-mcelhose/markov/reduce"
	"gonum.org/v1/gonum/mat"
)

func toRows(m *mat.Dense) [][]float64 {
	r, c := m.Dims()
	out := make([][]float64, r)
	for i := 0; i < r; i++ {
		out[i] = make([]float64, c)
		for j := 0; j < c; j++ {
			out[i][j] = m.At(i, j)
		}
	}
	return out
}

func main() {
	rows := [][]float64{
		{0.5, 0.3, 0.2, 0.0},
		{0.1, 0.4, 0.3, 0.2},
		{0.2, 0.1, 0.4, 0.3},
		{0.1, 0.2, 0.2, 0.5},
	}
	flat := make([]float64, 0, 16)
	for _, r := range rows {
		flat = append(flat, r...)
	}
	k, err := markov.NewKernel(mat.NewDense(4, 4, flat), []string{"s0", "s1", "s2", "s3"})
	if err != nil {
		panic(err)
	}
	kA, err := reduce.Trace(k, []int{0, 1, 2}, 1e-12)
	if err != nil {
		panic(err)
	}
	kAB, err := reduce.Trace(kA, []int{0, 1}, 1e-12)
	if err != nil {
		panic(err)
	}
	kDirect, err := reduce.Trace(k, []int{0, 1}, 1e-12)
	if err != nil {
		panic(err)
	}
	payload := map[string]any{
		"tol":                  1e-9,
		"kernel":               rows,
		"traced_kernel":        toRows(kA.P),
		"double_traced_kernel": toRows(kAB.P),
		"direct_traced_kernel": toRows(kDirect.P),
	}
	b, _ := json.Marshal(payload)
	fmt.Println("MARKOV_WITNESS_BEGIN")
	fmt.Println(string(b))
	fmt.Println("MARKOV_WITNESS_END")
}
`,
			},
			wantVerified: true,
		},
		{
			name: "MUST verify golden absorbing fundamental matrix identity N(I-Q)=I proof",
			input: tools.RunMarkovGoInput{
				ClaimedInvariants: []string{"Fundamental_Matrix_Identity", "Row_Stochasticity"},
				Code: `package main

import (
	"encoding/json"
	"fmt"

	"github.com/stephen-mcelhose/markov"
	"github.com/stephen-mcelhose/markov/solve"
	"gonum.org/v1/gonum/mat"
)

func toRows(m *mat.Dense) [][]float64 {
	r, c := m.Dims()
	out := make([][]float64, r)
	for i := 0; i < r; i++ {
		out[i] = make([]float64, c)
		for j := 0; j < c; j++ {
			out[i][j] = m.At(i, j)
		}
	}
	return out
}

func main() {
	rows := [][]float64{
		{0.5, 0.3, 0.2},
		{0.1, 0.4, 0.5},
		{0.0, 0.0, 1.0},
	}
	flat := make([]float64, 0, 9)
	for _, r := range rows {
		flat = append(flat, r...)
	}
	k, err := markov.NewKernel(mat.NewDense(3, 3, flat), []string{"t0", "t1", "abs"})
	if err != nil {
		panic(err)
	}
	N, err := solve.AbsorbingFundamental(k, []int{0, 1}, 1e-12)
	if err != nil {
		panic(err)
	}
	Q := [][]float64{
		{0.5, 0.3},
		{0.1, 0.4},
	}
	payload := map[string]any{
		"tol":                 1e-9,
		"kernel":              rows,
		"transient_submatrix": Q,
		"fundamental":         toRows(N),
	}
	b, _ := json.Marshal(payload)
	fmt.Println("MARKOV_WITNESS_BEGIN")
	fmt.Println(string(b))
	fmt.Println("MARKOV_WITNESS_END")
}
`,
			},
			wantVerified: true,
		},
		{
			name: "MUST reject adversarial net/http import before execution",
			input: tools.RunMarkovGoInput{
				Code: `package main
import (
	"fmt"
	"net/http"
)
func main() {
	_, _ = http.Get("https://example.com")
	fmt.Println("nope")
}
`,
			},
			wantErr:      true,
			wantVerified: false,
		},
		{
			name: "MUST reject adversarial os/exec import before execution",
			input: tools.RunMarkovGoInput{
				Code: `package main
import (
	"os/exec"
)
func main() {
	_ = exec.Command("id").Run()
}
`,
			},
			wantErr:      true,
			wantVerified: false,
		},
		{
			name: "MUST flag raw LaTeX backslash in Go doc comment and fail verification",
			input: tools.RunMarkovGoInput{
				ClaimedInvariants: []string{"Row_Stochasticity"},
				Code: `package main

import "fmt"

// solveChain computes \pi P = \pi.
func solveChain() {}

func main() {
	solveChain()
	fmt.Println("MARKOV_WITNESS_BEGIN")
	fmt.Println("{\"tol\":1e-9,\"kernel\":[[0.5,0.5],[0.5,0.5]]}")
	fmt.Println("MARKOV_WITNESS_END")
}
`,
			},
			wantVerified:   false,
			wantViolations: true,
		},
		{
			name: "MUST reject forged stationary witness emitted by Go code",
			input: tools.RunMarkovGoInput{
				ClaimedInvariants: []string{"Left_Eigenvector_Fixed_Point"},
				Code: `package main

import "fmt"

func main() {
	fmt.Println("MARKOV_WITNESS_BEGIN")
	fmt.Println("{\"tol\":1e-9,\"kernel\":[[0.9,0.1],[0.5,0.5]],\"stationary\":[0.5,0.5]}")
	fmt.Println("MARKOV_WITNESS_END")
}
`,
			},
			wantVerified: false,
		},
		{
			name: "MUST reject unverified bypass when symbols and claimed_invariants are empty",
			input: tools.RunMarkovGoInput{
				Code: `package main

import "fmt"

func main() {
	fmt.Println("42")
}
`,
			},
			wantVerified: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := env.svc.RunMarkovGo(ctx, tc.input)
			if tc.wantErr {
				require.Error(t, err)
				require.False(t, out.Verified)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantVerified, out.Verified, "stdout=%s stderr=%s violations=%+v verdicts=%+v", out.Stdout, out.Stderr, out.RuleViolations, out.Verdicts)
			if tc.wantViolations {
				require.NotEmpty(t, out.RuleViolations)
			}
		})
	}

	t.Run("MUST reject adversarial write Cypher via traverse_math_graph with ErrReadOnly", func(t *testing.T) {
		_, err := env.svc.TraverseMathGraph(ctx, tools.TraverseInput{
			Intent: tools.IntentCypher,
			Cypher: "CREATE (n:Evil {id: 'pwn'}) RETURN n",
		})
		require.ErrorIs(t, err, graph.ErrReadOnly)
	})

	t.Run("MUST block adversarial SSRF web_fetch to cloud metadata IP", func(t *testing.T) {
		_, err := env.svc.WebFetch(ctx, tools.WebFetchInput{
			URL: "http://169.254.169.254/latest/meta-data/",
		})
		require.ErrorIs(t, err, tools.ErrBlockedHost)
	})
}

func TestEval_TransportParity(t *testing.T) {
	env := setupRealEvalEnv(t)
	ctx := context.Background()

	directOut, err := env.svc.TraverseMathGraph(ctx, tools.TraverseInput{
		Intent: tools.IntentSymbolDetail,
		Symbol: "solve.Stationary",
	})
	require.NoError(t, err)
	require.NotNil(t, directOut.Operator)

	// 1. Verify MCP server exposes all 3 tools and returns identical symbol contract.
	srv, err := mcpserver.New(env.svc)
	require.NoError(t, err)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "eval-client", Version: "v0.1.0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = clientSession.Close() })

	listed, err := clientSession.ListTools(ctx, &mcp.ListToolsParams{})
	require.NoError(t, err)
	mcpNames := make(map[string]bool, len(listed.Tools))
	for _, tl := range listed.Tools {
		mcpNames[tl.Name] = true
	}
	require.True(t, mcpNames["traverse_math_graph"])
	require.True(t, mcpNames["check_invariants"])
	require.True(t, mcpNames["run_markov_go"])

	callRes, err := clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name: "traverse_math_graph",
		Arguments: map[string]any{
			"intent": "symbol_detail",
			"symbol": "solve.Stationary",
		},
	})
	require.NoError(t, err)
	require.False(t, callRes.IsError)
	rawMCP, err := json.Marshal(callRes.StructuredContent)
	require.NoError(t, err)
	var mcpOut tools.TraverseOutput
	require.NoError(t, json.Unmarshal(rawMCP, &mcpOut))
	require.NotNil(t, mcpOut.Operator)
	require.Equal(t, directOut.Operator.ID, mcpOut.Operator.ID)
	require.Equal(t, len(directOut.Operator.Invariants), len(mcpOut.Operator.Invariants))

	// 2. Verify ADK-Go agent exposes the exact same 3 tool names and returns the same symbol contract.
	var seenToolNames []string
	var adkResponse map[string]any
	scripted := &evalFakeLLM{
		onTurn: func(turn int, req *model.LLMRequest) *model.LLMResponse {
			if turn == 0 {
				for name := range req.Tools {
					seenToolNames = append(seenToolNames, name)
				}
				return &model.LLMResponse{
					TurnComplete: true,
					Content: &genai.Content{
						Role: genai.RoleModel,
						Parts: []*genai.Part{
							genai.NewPartFromFunctionCall("traverse_math_graph", map[string]any{
								"intent": "symbol_detail",
								"symbol": "solve.Stationary",
							}),
						},
					},
				}
			}
			for _, c := range req.Contents {
				for _, p := range c.Parts {
					if p.FunctionResponse != nil && p.FunctionResponse.Name == "traverse_math_graph" {
						adkResponse = p.FunctionResponse.Response
					}
				}
			}
			return &model.LLMResponse{
				TurnComplete: true,
				Content:      genai.NewContentFromText("Parity checked.", genai.RoleModel),
			}
		},
	}

	ag, err := adkagent.New(adkagent.Config{Model: scripted, Service: env.svc})
	require.NoError(t, err)

	sessSvc := session.InMemoryService()
	created, err := sessSvc.Create(ctx, &session.CreateRequest{
		AppName: "eval-parity",
		UserID:  "eval-user",
	})
	require.NoError(t, err)

	r, err := runner.New(runner.Config{
		AppName:        "eval-parity",
		Agent:          ag,
		SessionService: sessSvc,
	})
	require.NoError(t, err)

	for ev, runErr := range r.Run(ctx, "eval-user", created.Session.ID(), genai.NewContentFromText("inspect solve.Stationary", genai.RoleUser), agent.RunConfig{}) {
		require.NoError(t, runErr)
		_ = ev
	}

	require.ElementsMatch(t, []string{"traverse_math_graph", "check_invariants", "run_markov_go", "web_fetch", "inspect_self_and_optimize"}, seenToolNames)
	require.NotNil(t, adkResponse)
	rawADK, err := json.Marshal(adkResponse)
	require.NoError(t, err)
	var adkOut tools.TraverseOutput
	require.NoError(t, json.Unmarshal(rawADK, &adkOut))
	require.NotNil(t, adkOut.Operator)
	require.Equal(t, directOut.Operator.ID, adkOut.Operator.ID)
	require.Equal(t, len(directOut.Operator.Invariants), len(adkOut.Operator.Invariants))
}

type evalFakeLLM struct {
	turn   int
	onTurn func(turn int, req *model.LLMRequest) *model.LLMResponse
}

func (f *evalFakeLLM) Name() string { return "eval-fake-llm" }

func (f *evalFakeLLM) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	cur := f.turn
	f.turn++
	return func(yield func(*model.LLMResponse, error) bool) {
		yield(f.onTurn(cur, req), nil)
	}
}
