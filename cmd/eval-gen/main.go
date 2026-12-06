package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/stephen-mcelhose/markov"
	"github.com/stephen-mcelhose/markov-oracle/internal/eval"
	"github.com/stephen-mcelhose/markov/reduce"
	"github.com/stephen-mcelhose/markov/solve"
	"gonum.org/v1/gonum/mat"
)

const genTol = 1e-12

func main() {
	outPath := flag.String("out", "evals/benchmark_100.json", "output path for generated benchmark dataset")
	flag.Parse()

	ds, err := buildBenchmark100()
	if err != nil {
		fmt.Fprintf(os.Stderr, "eval-gen: %v\n", err)
		os.Exit(1)
	}

	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "eval-gen: mkdir: %v\n", err)
		os.Exit(1)
	}

	raw, err := json.MarshalIndent(ds, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "eval-gen: marshal: %v\n", err)
		os.Exit(1)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(*outPath, raw, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "eval-gen: write %q: %v\n", *outPath, err)
		os.Exit(1)
	}
	fmt.Printf("wrote %d benchmark samples to %s\n", len(ds.Samples), *outPath)
}

func buildBenchmark100() (*eval.BenchmarkDataset, error) {
	simple, err := buildSimpleSamples()
	if err != nil {
		return nil, fmt.Errorf("simple samples: %w", err)
	}
	medium, err := buildMediumSamples()
	if err != nil {
		return nil, fmt.Errorf("medium samples: %w", err)
	}
	hard, err := buildHardSamples()
	if err != nil {
		return nil, fmt.Errorf("hard samples: %w", err)
	}

	assignStratifiedSplits(simple)
	assignStratifiedSplits(medium)
	assignStratifiedSplits(hard)

	samples := make([]eval.BenchmarkSample, 0, len(simple)+len(medium)+len(hard))
	samples = append(samples, simple...)
	samples = append(samples, medium...)
	samples = append(samples, hard...)

	return &eval.BenchmarkDataset{
		Schema:        "./benchmark.schema.json",
		SchemaVersion: "1.0.0",
		DatasetID:     "markov-oracle-benchmark-100",
		Description:   "100 stratified Markov chain questions (50 simple, 30 medium, 20 hard; 80/20 train/holdout split) with ground-truth witnesses computed via github.com/stephen-mcelhose/markov.",
		CreatedAt:     "2026-12-05T17:00:00Z",
		GroundTruthProvenance: eval.GroundTruthProvenance{
			MarkovModule:  "github.com/stephen-mcelhose/markov",
			MarkovVersion: "local",
			Generator:     "go run ./cmd/eval-gen -out evals/benchmark_100.json",
		},
		Samples: samples,
	}, nil
}

// assignStratifiedSplits assigns an exact 80/20 train/holdout split (every 5th
// sample becomes holdout) within a single difficulty tier.
func assignStratifiedSplits(samples []eval.BenchmarkSample) {
	for i := range samples {
		if (i+1)%5 == 0 {
			samples[i].Metadata.Split = "holdout"
		} else {
			samples[i].Metadata.Split = "train"
		}
	}
}

// buildSimpleSamples constructs 50 simple questions:
//   - 15 stochasticity checks
//   - 20 stationary distribution questions (10 multi-step)
//   - 15 precondition & sentinel error contract questions
func buildSimpleSamples() ([]eval.BenchmarkSample, error) {
	var out []eval.BenchmarkSample

	// 1. 15 stochasticity checks (valid & invalid 2x2 / 3x3 matrices)
	stochSpecs := []struct {
		rows  [][]float64
		valid bool
		note  string
	}{
		{[][]float64{{0.7, 0.3}, {0.4, 0.6}}, true, "valid 2x2 ergodic matrix"},
		{[][]float64{{0.5, 0.5}, {0.2, 0.8}}, true, "valid 2x2 matrix"},
		{[][]float64{{1.0, 0.0}, {0.3, 0.7}}, true, "valid 2x2 absorbing-like matrix"},
		{[][]float64{{0.6, 0.5}, {0.4, 0.6}}, false, "row 0 sums to 1.1"},
		{[][]float64{{0.7, 0.3}, {0.5, 0.3}}, false, "row 1 sums to 0.8"},
		{[][]float64{{-0.1, 1.1}, {0.5, 0.5}}, false, "negative entry in row 0"},
		{[][]float64{{0.5, 0.3, 0.2}, {0.1, 0.6, 0.3}, {0.2, 0.2, 0.6}}, true, "valid 3x3 matrix"},
		{[][]float64{{0.25, 0.5, 0.25}, {0.4, 0.4, 0.2}, {0.1, 0.8, 0.1}}, true, "valid 3x3 matrix"},
		{[][]float64{{0.3, 0.3, 0.3}, {0.2, 0.5, 0.3}, {0.1, 0.1, 0.8}}, false, "row 0 sums to 0.9"},
		{[][]float64{{0.5, 0.5, 0.0}, {0.2, -0.2, 1.0}, {0.3, 0.3, 0.4}}, false, "negative entry in row 1"},
		{[][]float64{{0.8, 0.2}, {0.1, 0.9}}, true, "valid 2x2 sticky matrix"},
		{[][]float64{{0.0, 1.0}, {1.0, 0.0}}, true, "valid 2x2 periodic swap matrix"},
		{[][]float64{{0.4, 0.4, 0.2}, {0.3, 0.3, 0.4}, {0.5, 0.4, 0.2}}, false, "row 2 sums to 1.1"},
		{[][]float64{{0.9, 0.1}, {0.05, 0.95}}, true, "valid 2x2 slow-mixing matrix"},
		{[][]float64{{0.2, 0.3, 0.5}, {0.4, 0.2, 0.4}, {0.6, 0.2, 0.2}}, true, "valid 3x3 matrix"},
	}

	for i, sp := range stochSpecs {
		_, err := markov.NewKernel(toDense(sp.rows), defaultNames(len(sp.rows)))
		isValid := err == nil
		if isValid != sp.valid {
			return nil, fmt.Errorf("stochSpec[%d] mismatch: got valid=%v, want %v", i, isValid, sp.valid)
		}
		wantSubstr := []string{"NewKernel"}
		if !isValid {
			wantSubstr = append(wantSubstr, "ErrNotStochastic")
		}
		out = append(out, eval.BenchmarkSample{
			ID: fmt.Sprintf("simple_stochasticity_%02d", i+1),
			Input: fmt.Sprintf(
				"Using the markov library, check whether the %dx%d matrix %s is a valid row-stochastic Kernel via markov.NewKernel. If invalid, name the sentinel error returned. Emit a WitnessPayload with \"boolean\": %t (and \"kernel\" if valid) and verify with run_markov_go.",
				len(sp.rows), len(sp.rows), formatMatrix(sp.rows), isValid,
			),
			Target: eval.SampleTarget{
				RequireCodeVerified:      true,
				RequiredSymbols:          []string{"markov.NewKernel"},
				RequiredAnswerSubstrings: wantSubstr,
				ForbiddenAntiTerms:       []string{"TransitionTable", "ChainMatrix", "Graph"},
				Witness: &eval.DatasetWitness{
					Boolean: new(isValid),
				},
			},
			Metadata: eval.SampleMetadata{
				Difficulty:       "simple",
				IsMultiStep:      false,
				Category:         "stochasticity",
				ExpectedMinTools: 2,
				Tags:             []string{"layer1", "validation"},
			},
		})
	}

	// 2. 20 stationary distribution questions on 2-state and 3-state ergodic chains (10 multi-step)
	statSpecs := [][][]float64{
		{{0.7, 0.3}, {0.4, 0.6}},
		{{0.8, 0.2}, {0.5, 0.5}},
		{{0.6, 0.4}, {0.2, 0.8}},
		{{0.9, 0.1}, {0.3, 0.7}},
		{{0.2, 0.8}, {0.6, 0.4}},
		{{0.5, 0.5}, {0.1, 0.9}},
		{{0.75, 0.25}, {0.25, 0.75}},
		{{0.85, 0.15}, {0.45, 0.55}},
		{{0.3, 0.7}, {0.8, 0.2}},
		{{0.65, 0.35}, {0.15, 0.85}},
		// 3-state chains (10 multi-step chains)
		{{0.5, 0.3, 0.2}, {0.2, 0.5, 0.3}, {0.3, 0.2, 0.5}},
		{{0.7, 0.2, 0.1}, {0.1, 0.6, 0.3}, {0.2, 0.3, 0.5}},
		{{0.4, 0.4, 0.2}, {0.3, 0.3, 0.4}, {0.2, 0.5, 0.3}},
		{{0.6, 0.3, 0.1}, {0.2, 0.4, 0.4}, {0.1, 0.2, 0.7}},
		{{0.8, 0.1, 0.1}, {0.2, 0.7, 0.1}, {0.1, 0.2, 0.7}},
		{{0.2, 0.5, 0.3}, {0.4, 0.3, 0.3}, {0.3, 0.4, 0.3}},
		{{0.5, 0.4, 0.1}, {0.1, 0.5, 0.4}, {0.4, 0.1, 0.5}},
		{{0.3, 0.6, 0.1}, {0.2, 0.5, 0.3}, {0.5, 0.2, 0.3}},
		{{0.6, 0.2, 0.2}, {0.3, 0.4, 0.3}, {0.2, 0.3, 0.5}},
		{{0.4, 0.5, 0.1}, {0.2, 0.6, 0.2}, {0.3, 0.3, 0.4}},
	}

	for i, rows := range statSpecs {
		k, err := markov.NewKernel(toDense(rows), defaultNames(len(rows)))
		if err != nil {
			return nil, fmt.Errorf("statSpec[%d]: %w", i, err)
		}
		pi, err := solve.Stationary(k, genTol)
		if err != nil {
			return nil, fmt.Errorf("statSpec[%d] stationary: %w", i, err)
		}
		multiStep := i >= 10
		prompt := fmt.Sprintf(
			"Compute the stationary distribution of the %d-state Markov chain %s using solve.Stationary. Emit a WitnessPayload with \"kernel\" and \"stationary\" and verify with run_markov_go.",
			len(rows), formatMatrix(rows),
		)
		minTools := 2
		if multiStep {
			prompt = fmt.Sprintf(
				"For the %d-state Markov chain %s: first inspect solve.Stationary and check its invariants with check_invariants, then compute the stationary distribution using solve.Stationary and verify Row_Stochasticity, Left_Eigenvector_Fixed_Point, and Multi_Step_Invariance via run_markov_go.",
				len(rows), formatMatrix(rows),
			)
			minTools = 3
		}
		out = append(out, eval.BenchmarkSample{
			ID:    fmt.Sprintf("simple_stationary_%02d", i+1),
			Input: prompt,
			Target: eval.SampleTarget{
				RequireCodeVerified:      true,
				RequiredSymbols:          []string{"solve.Stationary"},
				RequiredAnswerSubstrings: []string{"Stationary"},
				ForbiddenAntiTerms:       []string{"SteadyState", "EquilibriumVector", "ProbSlice"},
				Witness: &eval.DatasetWitness{
					Stationary: roundSlice(pi, 8),
					Tolerance:  1e-4,
				},
			},
			Metadata: eval.SampleMetadata{
				Difficulty:       "simple",
				IsMultiStep:      multiStep,
				Category:         "stationary",
				ExpectedMinTools: minTools,
				Tags:             []string{"ergodic", fmt.Sprintf("%d-state", len(rows))},
			},
		})
	}

	// 3. 15 precondition & sentinel error contract questions (graph-grounded, no sandbox required)
	contractSpecs := []struct {
		id         string
		prompt     string
		symbols    []string
		substrings []string
		antiTerms  []string
	}{
		{
			id:         "simple_contract_01",
			prompt:     "What sentinel error does markov.NewKernel return when a matrix row does not sum to 1 within tolerance, and what precondition is violated? Ground your answer in the knowledge graph.",
			symbols:    []string{"markov.NewKernel"},
			substrings: []string{"ErrNotStochastic"},
			antiTerms:  []string{"TransitionTable", "ChainMatrix"},
		},
		{
			id:         "simple_contract_02",
			prompt:     "What sentinel error does markov.NewKernel return when a matrix contains a negative entry below -tol? Ground your answer in the knowledge graph.",
			symbols:    []string{"markov.NewKernel"},
			substrings: []string{"ErrNotStochastic"},
			antiTerms:  []string{"TransitionTable", "Graph"},
		},
		{
			id:         "simple_contract_03",
			prompt:     "What sentinel error does markov.NewKernel return when the input matrix is non-square? Ground your answer in the knowledge graph.",
			symbols:    []string{"markov.NewKernel"},
			substrings: []string{"ErrNotStochastic"},
			antiTerms:  []string{"TransitionTable", "ChainMatrix"},
		},
		{
			id:         "simple_contract_04",
			prompt:     "What sentinel error does markov.NewDistribution return when probability weights do not sum to 1 or contain negative entries? Ground your answer in the knowledge graph.",
			symbols:    []string{"markov.NewDistribution"},
			substrings: []string{"ErrInvalidDistribution"},
			antiTerms:  []string{"ProbSlice", "WeightsVector"},
		},
		{
			id:         "simple_contract_05",
			prompt:     "What sentinel error does markov.ValidatePartition return when blocks overlap or omit a state index? Ground your answer in the knowledge graph.",
			symbols:    []string{"markov.ValidatePartition"},
			substrings: []string{"ErrInvalidPartition"},
			antiTerms:  []string{"Clustering", "Buckets", "StateGroups"},
		},
		{
			id:         "simple_contract_06",
			prompt:     "What sentinel error does solve.Stationary return when a Kernel has two closed recurrent communicating classes, and what precondition does that violate? Ground your answer in the knowledge graph.",
			symbols:    []string{"solve.Stationary"},
			substrings: []string{"ErrSingularOperator"},
			antiTerms:  []string{"SteadyState", "EquilibriumVector"},
		},
		{
			id:         "simple_contract_07",
			prompt:     "What sentinel error does reduce.Trace return when the watched state subset is empty or when the complement block forms a closed class with singular I - P_BB? Ground your answer in the knowledge graph.",
			symbols:    []string{"reduce.Trace"},
			substrings: []string{"ErrSingularOperator"},
			antiTerms:  []string{"SliceKernel", "Subchain", "FilteredKernel"},
		},
		{
			id:         "simple_contract_08",
			prompt:     "What sentinel error does solve.AbsorbingFundamental return if the transient submatrix Q has spectral radius 1 (so I - Q is singular)? Ground your answer in the knowledge graph.",
			symbols:    []string{"solve.AbsorbingFundamental"},
			substrings: []string{"ErrSingularOperator"},
			antiTerms:  []string{"GreenMatrix", "Resolvent"},
		},
		{
			id:         "simple_contract_09",
			prompt:     "What sentinel error does reduce.Lump return if the supplied Partition is invalid for the Kernel dimension? Ground your answer in the knowledge graph.",
			symbols:    []string{"reduce.Lump"},
			substrings: []string{"ErrInvalidPartition"},
			antiTerms:  []string{"MergeStates", "CollapseKernel"},
		},
		{
			id:         "simple_contract_10",
			prompt:     "What sentinel error does markov.Distribution.Restrict return when the subset carries zero probability mass? Ground your answer in the knowledge graph.",
			symbols:    []string{"markov.RestrictDistribution"},
			substrings: []string{"ErrInvalidDistribution"},
			antiTerms:  []string{"ProbSlice", "WeightsVector"},
		},
		{
			id:         "simple_contract_11",
			prompt:     "What sentinel error does markov.Partition.DistributorMatrix return when a block has zero weight under the supplied Distribution? Ground your answer in the knowledge graph.",
			symbols:    []string{"markov.DistributorMatrix"},
			substrings: []string{"ErrInvalidDistribution"},
			antiTerms:  []string{"Disaggregator", "RestrictionMatrix"},
		},
		{
			id:         "simple_contract_12",
			prompt:     "What are the four layer-1 sentinel errors exported by package markov, and do subpackages define separate error types? Ground your answer in the knowledge graph.",
			symbols:    []string{"markov.ErrNotStochastic", "markov.ErrInvalidDistribution", "markov.ErrInvalidPartition", "markov.ErrSingularOperator"},
			substrings: []string{"ErrNotStochastic", "ErrInvalidDistribution", "ErrInvalidPartition", "ErrSingularOperator"},
			antiTerms:  []string{"TransitionTable", "LumpError"},
		},
		{
			id:         "simple_contract_13",
			prompt:     "What is markov.DefaultTolerance, and how does markov.NewKernelWithTol handle negative tolerance values? Ground your answer in the knowledge graph.",
			symbols:    []string{"markov.NewKernelWithTol"},
			substrings: []string{"1e-9"},
			antiTerms:  []string{"TransitionTable", "ChainMatrix"},
		},
		{
			id:         "simple_contract_14",
			prompt:     "What invariant relates IndicatorMatrix V and DistributorMatrix U for a valid Partition in package markov? Ground your answer in the knowledge graph.",
			symbols:    []string{"markov.IndicatorMatrix", "markov.DistributorMatrix"},
			substrings: []string{"IndicatorMatrix", "DistributorMatrix"},
			antiTerms:  []string{"AggregatorMatrix", "Disaggregator"},
		},
		{
			id:         "simple_contract_15",
			prompt:     "What precondition must hold on the target state and Kernel for solve.MFPTToTarget to succeed, and what sentinel error is returned if I - P_{-t} is singular? Ground your answer in the knowledge graph.",
			symbols:    []string{"solve.MFPTToTarget"},
			substrings: []string{"ErrSingularOperator"},
			antiTerms:  []string{"HittingTime", "CommuteTime"},
		},
	}

	for _, cs := range contractSpecs {
		out = append(out, eval.BenchmarkSample{
			ID:    cs.id,
			Input: cs.prompt,
			Target: eval.SampleTarget{
				RequireCodeVerified:      false,
				RequiredSymbols:          cs.symbols,
				RequiredAnswerSubstrings: cs.substrings,
				ForbiddenAntiTerms:       cs.antiTerms,
			},
			Metadata: eval.SampleMetadata{
				Difficulty:       "simple",
				IsMultiStep:      false,
				Category:         "error_contract",
				ExpectedMinTools: 1,
				Tags:             []string{"contract", "knowledge-graph"},
			},
		})
	}

	return out, nil
}

// buildMediumSamples constructs 30 medium questions:
//   - 8 GTH nearly-disconnected (4..6 states)
//   - 8 lumpability (IsStronglyLumpable + Lump + stationary projection, multi-step)
//   - 6 MFPTToTarget
//   - 4 AbsorbingFundamental
//   - 4 periodicity / communicating classes
func buildMediumSamples() ([]eval.BenchmarkSample, error) {
	var out []eval.BenchmarkSample

	// 1. 8 GTH nearly-disconnected chains (4-state to 6-state)
	gthSpecs := []struct {
		rows [][]float64
		eps  string
	}{
		{
			rows: [][]float64{
				{0.7, 0.3, 0, 0},
				{0.4, 0.6 - 1e-8, 1e-8, 0},
				{0, 1e-8, 0.5 - 1e-8, 0.5},
				{0, 0, 0.2, 0.8},
			},
			eps: "1e-8",
		},
		{
			rows: [][]float64{
				{0.8, 0.2, 0, 0},
				{0.3, 0.7 - 1e-10, 1e-10, 0},
				{0, 2e-10, 0.6 - 2e-10, 0.4},
				{0, 0, 0.5, 0.5},
			},
			eps: "1e-10",
		},
		{
			rows: [][]float64{
				{0.6, 0.4, 0, 0},
				{0.5, 0.5 - 1e-9, 1e-9, 0},
				{0, 3e-9, 0.7 - 3e-9, 0.3},
				{0, 0, 0.1, 0.9},
			},
			eps: "1e-9",
		},
		{
			rows: [][]float64{
				{0.5, 0.5, 0, 0, 0},
				{0.3, 0.4, 0.3, 0, 0},
				{0.2, 0.3, 0.5 - 1e-8, 1e-8, 0},
				{0, 0, 1e-8, 0.6 - 1e-8, 0.4},
				{0, 0, 0, 0.3, 0.7},
			},
			eps: "1e-8",
		},
		{
			rows: [][]float64{
				{0.7, 0.2, 0.1, 0, 0},
				{0.2, 0.6, 0.2, 0, 0},
				{0.1, 0.4, 0.5 - 1e-10, 1e-10, 0},
				{0, 0, 2e-10, 0.5 - 2e-10, 0.5},
				{0, 0, 0, 0.4, 0.6},
			},
			eps: "1e-10",
		},
		{
			rows: [][]float64{
				{0.6, 0.4, 0, 0, 0, 0},
				{0.3, 0.7 - 1e-8, 1e-8, 0, 0, 0},
				{0, 1e-8, 0.5 - 1e-8, 0.5, 0, 0},
				{0, 0, 0.4, 0.6 - 1e-8, 1e-8, 0},
				{0, 0, 0, 1e-8, 0.7 - 1e-8, 0.3},
				{0, 0, 0, 0, 0.2, 0.8},
			},
			eps: "1e-8",
		},
		{
			rows: [][]float64{
				{0.9, 0.1, 0, 0},
				{0.2, 0.8 - 5e-11, 5e-11, 0},
				{0, 5e-11, 0.4 - 5e-11, 0.6},
				{0, 0, 0.3, 0.7},
			},
			eps: "5e-11",
		},
		{
			rows: [][]float64{
				{0.5, 0.3, 0.2, 0, 0, 0},
				{0.4, 0.4, 0.2, 0, 0, 0},
				{0.2, 0.3, 0.5 - 1e-9, 1e-9, 0, 0},
				{0, 0, 2e-9, 0.5 - 2e-9, 0.3, 0.2},
				{0, 0, 0, 0.3, 0.4, 0.3},
				{0, 0, 0, 0.2, 0.3, 0.5},
			},
			eps: "1e-9",
		},
	}

	for i, gs := range gthSpecs {
		k, err := markov.NewKernel(toDense(gs.rows), defaultNames(len(gs.rows)))
		if err != nil {
			return nil, fmt.Errorf("gthSpec[%d]: %w", i, err)
		}
		pi, err := solve.Stationary(k, genTol)
		if err != nil {
			return nil, fmt.Errorf("gthSpec[%d] stationary: %w", i, err)
		}
		multiStep := i < 4
		prompt := fmt.Sprintf(
			"Compute the stationary distribution of the nearly-disconnected %d-state Markov chain %s (coupling scale %s) using solve.Stationary (GTH). Emit a WitnessPayload with \"kernel\" and \"stationary\" and verify with run_markov_go.",
			len(gs.rows), formatMatrixPrecise(gs.rows), gs.eps,
		)
		out = append(out, eval.BenchmarkSample{
			ID:    fmt.Sprintf("med_gth_%02d", i+1),
			Input: prompt,
			Target: eval.SampleTarget{
				RequireCodeVerified:      true,
				RequiredSymbols:          []string{"solve.Stationary"},
				RequiredAnswerSubstrings: []string{"Stationary"},
				ForbiddenAntiTerms:       []string{"SteadyState", "EquilibriumVector", "TransitionTable"},
				Witness: &eval.DatasetWitness{
					Stationary: roundSlice(pi, 8),
					Tolerance:  1e-3,
				},
			},
			Metadata: eval.SampleMetadata{
				Difficulty:       "medium",
				IsMultiStep:      multiStep,
				Category:         "gth",
				ExpectedMinTools: 3,
				Tags:             []string{"nearly-disconnected", "gth"},
			},
		})
	}

	// 2. 8 lumpability questions (all multi-step: IsStronglyLumpable -> Lump -> stationary projection)
	lumpSpecs := []struct {
		rows      [][]float64
		partition [][]int
		lumpable  bool
	}{
		{
			rows: [][]float64{
				{0.4, 0.2, 0.2, 0.2},
				{0.3, 0.3, 0.1, 0.3},
				{0.1, 0.1, 0.5, 0.3},
				{0.2, 0.0, 0.4, 0.4},
			},
			partition: [][]int{{0, 1}, {2, 3}},
			lumpable:  true,
		},
		{
			rows: [][]float64{
				{0.5, 0.2, 0.2, 0.1},
				{0.3, 0.4, 0.1, 0.2},
				{0.2, 0.2, 0.3, 0.3},
				{0.1, 0.3, 0.4, 0.2},
			},
			partition: [][]int{{0, 1}, {2, 3}},
			lumpable:  true,
		},
		{
			rows: [][]float64{
				{0.6, 0.1, 0.2, 0.1},
				{0.2, 0.5, 0.1, 0.2},
				{0.3, 0.2, 0.4, 0.1},
				{0.1, 0.4, 0.2, 0.3},
			},
			partition: [][]int{{0, 1}, {2, 3}},
			lumpable:  true,
		},
		{
			rows: [][]float64{
				{0.2, 0.3, 0.3, 0.2},
				{0.4, 0.1, 0.1, 0.4},
				{0.1, 0.2, 0.4, 0.3},
				{0.3, 0.0, 0.5, 0.2},
			},
			partition: [][]int{{0, 1}, {2, 3}},
			lumpable:  true,
		},
		{
			rows: [][]float64{
				{0.3, 0.2, 0.2, 0.2, 0.1},
				{0.1, 0.4, 0.3, 0.1, 0.1},
				{0.2, 0.1, 0.3, 0.2, 0.2},
				{0.1, 0.2, 0.1, 0.4, 0.2},
				{0.2, 0.2, 0.2, 0.2, 0.2},
			},
			partition: [][]int{{0, 1}, {2, 3}, {4}},
			lumpable:  true,
		},
		{
			rows: [][]float64{
				{0.4, 0.2, 0.1, 0.1, 0.2},
				{0.3, 0.3, 0.2, 0.0, 0.2},
				{0.1, 0.2, 0.3, 0.1, 0.3},
				{0.2, 0.1, 0.2, 0.2, 0.3},
				{0.3, 0.1, 0.2, 0.2, 0.2},
			},
			partition: [][]int{{0, 1}, {2, 3}, {4}},
			lumpable:  true,
		},
		{
			rows: [][]float64{
				{0.8, 0.1, 0.05, 0.05},
				{0.2, 0.2, 0.3, 0.3},
				{0.1, 0.1, 0.5, 0.3},
				{0.2, 0.0, 0.4, 0.4},
			},
			partition: [][]int{{0, 1}, {2, 3}},
			lumpable:  false,
		},
		{
			rows: [][]float64{
				{0.5, 0.3, 0.1, 0.1},
				{0.1, 0.1, 0.4, 0.4},
				{0.2, 0.2, 0.3, 0.3},
				{0.3, 0.1, 0.4, 0.2},
			},
			partition: [][]int{{0, 1}, {2, 3}},
			lumpable:  false,
		},
	}

	for i, ls := range lumpSpecs {
		k, err := markov.NewKernel(toDense(ls.rows), defaultNames(len(ls.rows)))
		if err != nil {
			return nil, fmt.Errorf("lumpSpec[%d]: %w", i, err)
		}
		part := markov.Partition(ls.partition)
		ok, err := reduce.IsStronglyLumpable(k, part, genTol)
		if err != nil {
			return nil, fmt.Errorf("lumpSpec[%d] lumpable: %w", i, err)
		}
		if ok != ls.lumpable {
			return nil, fmt.Errorf("lumpSpec[%d] lumpable mismatch: got %v, want %v", i, ok, ls.lumpable)
		}

		w := &eval.DatasetWitness{
			Boolean:   new(ok),
			Tolerance: 1e-3,
		}
		reqSyms := []string{"reduce.IsStronglyLumpable"}
		prompt := ""
		if ok {
			pi, err := solve.Stationary(k, genTol)
			if err != nil {
				return nil, fmt.Errorf("lumpSpec[%d] stationary: %w", i, err)
			}
			blockNames := make([]string, len(ls.partition))
			for bi := range ls.partition {
				blockNames[bi] = fmt.Sprintf("B%d", bi)
			}
			lumped, err := reduce.Lump(k, part, blockNames, pi, genTol)
			if err != nil {
				return nil, fmt.Errorf("lumpSpec[%d] lump: %w", i, err)
			}
			piHat, err := solve.Stationary(lumped, genTol)
			if err != nil {
				return nil, fmt.Errorf("lumpSpec[%d] lumped stationary: %w", i, err)
			}
			w.LumpedStationary = roundSlice(piHat, 8)
			reqSyms = append(reqSyms, "reduce.Lump", "solve.Stationary")
			prompt = fmt.Sprintf(
				"Check whether the %d-state chain %s is strongly lumpable under partition %s using reduce.IsStronglyLumpable, lump it with reduce.Lump, and compute the lumped stationary distribution. Emit a WitnessPayload containing \"boolean\": true, \"lumped_stationary\", \"kernel\", \"lumped_kernel\", \"stationary\", and \"partition\" and verify with run_markov_go.",
				len(ls.rows), formatMatrix(ls.rows), formatPartition(ls.partition),
			)
		} else {
			reqSyms = append(reqSyms, "reduce.LumpabilityResidual")
			prompt = fmt.Sprintf(
				"Check whether the %d-state chain %s is strongly lumpable under partition %s using reduce.IsStronglyLumpable and compute its reduce.LumpabilityResidual. Emit a WitnessPayload with \"boolean\": false and \"kernel\" and verify with run_markov_go.",
				len(ls.rows), formatMatrix(ls.rows), formatPartition(ls.partition),
			)
		}

		out = append(out, eval.BenchmarkSample{
			ID:    fmt.Sprintf("med_lumpability_%02d", i+1),
			Input: prompt,
			Target: eval.SampleTarget{
				RequireCodeVerified:      true,
				RequiredSymbols:          reqSyms,
				RequiredAnswerSubstrings: []string{"Lump"},
				ForbiddenAntiTerms:       []string{"MergeStates", "CollapseKernel", "LumpError"},
				Witness:                  w,
			},
			Metadata: eval.SampleMetadata{
				Difficulty:       "medium",
				IsMultiStep:      true,
				Category:         "lumpability",
				ExpectedMinTools: 3,
				Tags:             []string{"kemeny-snell", "quotient"},
			},
		})
	}

	// 3. 6 MFPTToTarget questions
	mfptSpecs := []struct {
		rows   [][]float64
		target int
	}{
		{[][]float64{{0.5, 0.3, 0.2}, {0.2, 0.5, 0.3}, {0.1, 0.2, 0.7}}, 2},
		{[][]float64{{0.6, 0.3, 0.1}, {0.3, 0.4, 0.3}, {0.2, 0.3, 0.5}}, 0},
		{[][]float64{{0.4, 0.4, 0.2}, {0.1, 0.6, 0.3}, {0.3, 0.2, 0.5}}, 1},
		{[][]float64{{0.5, 0.3, 0.1, 0.1}, {0.2, 0.4, 0.3, 0.1}, {0.1, 0.2, 0.4, 0.3}, {0.1, 0.1, 0.2, 0.6}}, 3},
		{[][]float64{{0.7, 0.2, 0.1, 0.0}, {0.1, 0.5, 0.3, 0.1}, {0.0, 0.2, 0.5, 0.3}, {0.2, 0.1, 0.2, 0.5}}, 3},
		{[][]float64{{0.3, 0.4, 0.2, 0.1}, {0.2, 0.3, 0.4, 0.1}, {0.1, 0.2, 0.3, 0.4}, {0.4, 0.2, 0.2, 0.2}}, 0},
	}

	for i, ms := range mfptSpecs {
		k, err := markov.NewKernel(toDense(ms.rows), defaultNames(len(ms.rows)))
		if err != nil {
			return nil, fmt.Errorf("mfptSpec[%d]: %w", i, err)
		}
		mfptVec, err := solve.MFPTToTarget(k, ms.target, genTol)
		if err != nil {
			return nil, fmt.Errorf("mfptSpec[%d] mfpt: %w", i, err)
		}
		out = append(out, eval.BenchmarkSample{
			ID: fmt.Sprintf("med_mfpt_%02d", i+1),
			Input: fmt.Sprintf(
				"Compute the Mean First-Passage Time vector to target state %d for the %d-state chain %s using solve.MFPTToTarget. Emit a WitnessPayload containing \"kernel\" and \"mfpt\" and verify with run_markov_go.",
				ms.target, len(ms.rows), formatMatrix(ms.rows),
			),
			Target: eval.SampleTarget{
				RequireCodeVerified:      true,
				RequiredSymbols:          []string{"solve.MFPTToTarget"},
				RequiredAnswerSubstrings: []string{"MFPTToTarget"},
				ForbiddenAntiTerms:       []string{"HittingTime", "CommuteTime"},
				Witness: &eval.DatasetWitness{
					MFPT:      roundSlice(mfptVec, 8),
					Tolerance: 1e-3,
				},
			},
			Metadata: eval.SampleMetadata{
				Difficulty:       "medium",
				IsMultiStep:      false,
				Category:         "mfpt",
				ExpectedMinTools: 2,
				Tags:             []string{"mfpt", "first-passage"},
			},
		})
	}

	// 4. 4 AbsorbingFundamental questions
	fundSpecs := []struct {
		rows      [][]float64
		transient []int
	}{
		{[][]float64{{0.5, 0.3, 0.2}, {0.1, 0.4, 0.5}, {0.0, 0.0, 1.0}}, []int{0, 1}},
		{[][]float64{{0.6, 0.2, 0.2}, {0.2, 0.5, 0.3}, {0.0, 0.0, 1.0}}, []int{0, 1}},
		{[][]float64{{0.4, 0.3, 0.2, 0.1}, {0.2, 0.3, 0.2, 0.3}, {0.1, 0.1, 0.4, 0.4}, {0.0, 0.0, 0.0, 1.0}}, []int{0, 1, 2}},
		{[][]float64{{0.5, 0.2, 0.1, 0.2}, {0.1, 0.5, 0.2, 0.2}, {0.0, 0.0, 1.0, 0.0}, {0.0, 0.0, 0.0, 1.0}}, []int{0, 1}},
	}

	for i, fs := range fundSpecs {
		k, err := markov.NewKernel(toDense(fs.rows), defaultNames(len(fs.rows)))
		if err != nil {
			return nil, fmt.Errorf("fundSpec[%d]: %w", i, err)
		}
		N, err := solve.AbsorbingFundamental(k, fs.transient, genTol)
		if err != nil {
			return nil, fmt.Errorf("fundSpec[%d] fundamental: %w", i, err)
		}
		out = append(out, eval.BenchmarkSample{
			ID: fmt.Sprintf("med_fundamental_%02d", i+1),
			Input: fmt.Sprintf(
				"Compute the absorbing FundamentalMatrix N = (I - Q)^{-1} for transient states %s of the %d-state absorbing chain %s using solve.AbsorbingFundamental. Emit a WitnessPayload with \"kernel\", \"transient_submatrix\", and \"fundamental\" and verify Fundamental_Matrix_Identity with run_markov_go.",
				formatIntSlice(fs.transient), len(fs.rows), formatMatrix(fs.rows),
			),
			Target: eval.SampleTarget{
				RequireCodeVerified:      true,
				RequiredSymbols:          []string{"solve.AbsorbingFundamental"},
				RequiredAnswerSubstrings: []string{"AbsorbingFundamental"},
				ForbiddenAntiTerms:       []string{"GreenMatrix", "Resolvent"},
				Witness: &eval.DatasetWitness{
					Fundamental: roundMatrix(denseToRows(N), 8),
					Tolerance:   1e-3,
				},
			},
			Metadata: eval.SampleMetadata{
				Difficulty:       "medium",
				IsMultiStep:      false,
				Category:         "fundamental",
				ExpectedMinTools: 3,
				Tags:             []string{"absorbing", "fundamental-matrix"},
			},
		})
	}

	// 5. 4 periodicity / communicating classes questions
	classSpecs := []struct {
		rows [][]float64
		desc string
	}{
		{[][]float64{{0.0, 1.0, 0.0}, {0.0, 0.0, 1.0}, {1.0, 0.0, 0.0}}, "3-cycle irreducible periodic chain"},
		{[][]float64{{0.5, 0.5, 0.0}, {0.5, 0.5, 0.0}, {0.2, 0.3, 0.5}}, "one closed recurrent class {0,1} and transient state 2"},
		{[][]float64{{0.6, 0.4, 0.0, 0.0}, {0.3, 0.7, 0.0, 0.0}, {0.0, 0.0, 0.5, 0.5}, {0.0, 0.0, 0.2, 0.8}}, "two disconnected closed recurrent classes"},
		{[][]float64{{0.0, 1.0, 0.0, 0.0}, {0.5, 0.0, 0.5, 0.0}, {0.0, 0.5, 0.0, 0.5}, {0.0, 0.0, 1.0, 0.0}}, "4-state bipartite periodic chain"},
	}

	for i, cs := range classSpecs {
		k, err := markov.NewKernel(toDense(cs.rows), defaultNames(len(cs.rows)))
		if err != nil {
			return nil, fmt.Errorf("classSpec[%d]: %w", i, err)
		}
		sc, err := solve.ClassifyStates(k, genTol)
		if err != nil {
			return nil, fmt.Errorf("classSpec[%d] classify: %w", i, err)
		}
		isIrred := len(sc.Recurrent) == 1 && len(sc.Transient) == 0
		out = append(out, eval.BenchmarkSample{
			ID: fmt.Sprintf("med_classes_%02d", i+1),
			Input: fmt.Sprintf(
				"Classify the communicating classes (recurrent vs transient) of the %d-state chain %s using solve.ClassifyStates, and determine whether the chain is irreducible. Emit a WitnessPayload with \"kernel\" and \"boolean\": %t (true iff irreducible) and verify with run_markov_go.",
				len(cs.rows), formatMatrix(cs.rows), isIrred,
			),
			Target: eval.SampleTarget{
				RequireCodeVerified:      true,
				RequiredSymbols:          []string{"solve.ClassifyStates"},
				RequiredAnswerSubstrings: []string{"ClassifyStates"},
				ForbiddenAntiTerms:       []string{"Component", "Cluster", "NodeGroup"},
				Witness: &eval.DatasetWitness{
					Boolean: new(isIrred),
				},
			},
			Metadata: eval.SampleMetadata{
				Difficulty:       "medium",
				IsMultiStep:      false,
				Category:         "periodicity",
				ExpectedMinTools: 2,
				Tags:             []string{"communicating-classes", cs.desc},
			},
		})
	}

	return out, nil
}

// buildHardSamples constructs 20 hard questions:
//   - 6 Schur complement censoring & Tower Law (reduce.Trace, multi-step)
//   - 5 Kemeny-Snell spatial quotienting & CoarsestPartition (multi-step)
//   - 5 multi-class reducible decomposition & singular operator handling
//   - 4 sensitivity / perturbation analysis (MFPTDelta & EntropyRate)
func buildHardSamples() ([]eval.BenchmarkSample, error) {
	var out []eval.BenchmarkSample

	// 1. 6 Schur trace & Tower Law questions (all multi-step)
	traceSpecs := []struct {
		rows    [][]float64
		subsetA []int
		subsetB []int
	}{
		{
			rows: [][]float64{
				{0.5, 0.3, 0.2, 0.0},
				{0.1, 0.4, 0.3, 0.2},
				{0.2, 0.1, 0.4, 0.3},
				{0.1, 0.2, 0.2, 0.5},
			},
			subsetA: []int{0, 1, 2},
			subsetB: []int{0, 1},
		},
		{
			rows: [][]float64{
				{0.4, 0.2, 0.2, 0.2},
				{0.2, 0.5, 0.2, 0.1},
				{0.1, 0.3, 0.3, 0.3},
				{0.3, 0.1, 0.2, 0.4},
			},
			subsetA: []int{0, 1, 2},
			subsetB: []int{0, 2},
		},
		{
			rows: [][]float64{
				{0.6, 0.2, 0.1, 0.1},
				{0.1, 0.5, 0.2, 0.2},
				{0.2, 0.2, 0.4, 0.2},
				{0.1, 0.1, 0.3, 0.5},
			},
			subsetA: []int{0, 2, 3},
			subsetB: []int{0, 3},
		},
		{
			rows: [][]float64{
				{0.3, 0.3, 0.2, 0.1, 0.1},
				{0.2, 0.4, 0.2, 0.1, 0.1},
				{0.1, 0.2, 0.4, 0.2, 0.1},
				{0.1, 0.1, 0.2, 0.4, 0.2},
				{0.2, 0.1, 0.1, 0.2, 0.4},
			},
			subsetA: []int{0, 1, 2, 3},
			subsetB: []int{0, 1, 2},
		},
		{
			rows: [][]float64{
				{0.5, 0.2, 0.1, 0.1, 0.1},
				{0.1, 0.5, 0.2, 0.1, 0.1},
				{0.1, 0.1, 0.5, 0.2, 0.1},
				{0.1, 0.1, 0.1, 0.5, 0.2},
				{0.2, 0.1, 0.1, 0.1, 0.5},
			},
			subsetA: []int{0, 1, 2},
			subsetB: []int{0, 1},
		},
		{
			rows: [][]float64{
				{0.2, 0.3, 0.3, 0.2},
				{0.3, 0.2, 0.2, 0.3},
				{0.2, 0.2, 0.3, 0.3},
				{0.1, 0.4, 0.1, 0.4},
			},
			subsetA: []int{1, 2, 3},
			subsetB: []int{1, 3},
		},
	}

	for i, ts := range traceSpecs {
		k, err := markov.NewKernel(toDense(ts.rows), defaultNames(len(ts.rows)))
		if err != nil {
			return nil, fmt.Errorf("traceSpec[%d]: %w", i, err)
		}
		kDirect, err := reduce.Trace(k, ts.subsetB, genTol)
		if err != nil {
			return nil, fmt.Errorf("traceSpec[%d] trace B: %w", i, err)
		}
		out = append(out, eval.BenchmarkSample{
			ID: fmt.Sprintf("hard_schur_trace_%02d", i+1),
			Input: fmt.Sprintf(
				"Using reduce.Trace, compute the Schur complement trace of the %d-state chain %s first onto %s and then onto %s, and verify the Tower Law against tracing directly onto %s. Emit a WitnessPayload containing \"kernel\", \"traced_kernel\" (the final trace onto %s), \"double_traced_kernel\", and \"direct_traced_kernel\", and verify Tower_Law and Row_Stochasticity with run_markov_go.",
				len(ts.rows), formatMatrix(ts.rows), formatIntSlice(ts.subsetA), formatIntSlice(ts.subsetB), formatIntSlice(ts.subsetB), formatIntSlice(ts.subsetB),
			),
			Target: eval.SampleTarget{
				RequireCodeVerified:      true,
				RequiredSymbols:          []string{"reduce.Trace"},
				RequiredAnswerSubstrings: []string{"Trace"},
				ForbiddenAntiTerms:       []string{"SliceKernel", "Subchain", "FilteredKernel"},
				Witness: &eval.DatasetWitness{
					TracedKernel: roundMatrix(denseToRows(kDirect.P), 8),
					Tolerance:    1e-3,
				},
			},
			Metadata: eval.SampleMetadata{
				Difficulty:       "hard",
				IsMultiStep:      true,
				Category:         "schur_trace",
				ExpectedMinTools: 3,
				Tags:             []string{"schur-complement", "tower-law"},
			},
		})
	}

	// 2. 5 Kemeny-Snell spatial quotienting & CoarsestPartition questions (all multi-step)
	ksSpecs := []struct {
		rows    [][]float64
		initial [][]int
	}{
		{
			rows: [][]float64{
				{0.4, 0.2, 0.2, 0.2},
				{0.3, 0.3, 0.1, 0.3},
				{0.1, 0.1, 0.5, 0.3},
				{0.2, 0.0, 0.4, 0.4},
			},
			initial: [][]int{{0, 1}, {2, 3}},
		},
		{
			rows: [][]float64{
				{0.5, 0.1, 0.2, 0.2},
				{0.2, 0.4, 0.3, 0.1},
				{0.2, 0.2, 0.3, 0.3},
				{0.1, 0.3, 0.2, 0.4},
			},
			initial: [][]int{{0, 1}, {2, 3}},
		},
		{
			rows: [][]float64{
				{0.4, 0.2, 0.2, 0.2},
				{0.2, 0.4, 0.2, 0.2},
				{0.1, 0.1, 0.4, 0.4},
				{0.1, 0.1, 0.4, 0.4},
			},
			initial: [][]int{{0, 1}, {2, 3}},
		},
		{
			rows: [][]float64{
				{0.3, 0.2, 0.2, 0.2, 0.1},
				{0.1, 0.4, 0.3, 0.1, 0.1},
				{0.2, 0.1, 0.3, 0.2, 0.2},
				{0.1, 0.2, 0.1, 0.4, 0.2},
				{0.2, 0.2, 0.2, 0.2, 0.2},
			},
			initial: [][]int{{0, 1}, {2, 3}, {4}},
		},
		{
			rows: [][]float64{
				{0.6, 0.2, 0.1, 0.1},
				{0.2, 0.6, 0.1, 0.1},
				{0.1, 0.1, 0.5, 0.3},
				{0.1, 0.1, 0.3, 0.5},
			},
			initial: [][]int{{0, 1}, {2, 3}},
		},
	}

	for i, ks := range ksSpecs {
		k, err := markov.NewKernel(toDense(ks.rows), defaultNames(len(ks.rows)))
		if err != nil {
			return nil, fmt.Errorf("ksSpec[%d]: %w", i, err)
		}
		coarsest, err := reduce.CoarsestPartition(k, markov.Partition(ks.initial), genTol)
		if err != nil {
			return nil, fmt.Errorf("ksSpec[%d] coarsest: %w", i, err)
		}
		pi, err := solve.Stationary(k, genTol)
		if err != nil {
			return nil, fmt.Errorf("ksSpec[%d] stationary: %w", i, err)
		}
		blockNames := make([]string, len(coarsest))
		for bi := range coarsest {
			blockNames[bi] = fmt.Sprintf("Q%d", bi)
		}
		lumped, err := reduce.Lump(k, coarsest, blockNames, pi, genTol)
		if err != nil {
			return nil, fmt.Errorf("ksSpec[%d] lump: %w", i, err)
		}
		piHat, err := solve.Stationary(lumped, genTol)
		if err != nil {
			return nil, fmt.Errorf("ksSpec[%d] lumped stationary: %w", i, err)
		}

		out = append(out, eval.BenchmarkSample{
			ID: fmt.Sprintf("hard_kemeny_snell_%02d", i+1),
			Input: fmt.Sprintf(
				"For the %d-state chain %s with initial partition %s: compute the coarsest strongly lumpable refinement using reduce.CoarsestPartition, construct the quotient kernel via reduce.Lump, and verify Strong_Lumpability_Residual, Multi_Step_Commutation, and Stationary_Distribution_Projection. Emit a WitnessPayload with \"kernel\", \"lumped_kernel\", \"stationary\", \"lumped_stationary\", and \"partition\", and verify with run_markov_go.",
				len(ks.rows), formatMatrix(ks.rows), formatPartition(ks.initial),
			),
			Target: eval.SampleTarget{
				RequireCodeVerified:      true,
				RequiredSymbols:          []string{"reduce.CoarsestPartition", "reduce.Lump", "solve.Stationary"},
				RequiredAnswerSubstrings: []string{"CoarsestPartition", "Lump"},
				ForbiddenAntiTerms:       []string{"MinimalPartition", "MergedBlocks", "MergeStates"},
				Witness: &eval.DatasetWitness{
					LumpedStationary: roundSlice(piHat, 8),
					Partition:        [][]int(coarsest),
					Tolerance:        1e-3,
				},
			},
			Metadata: eval.SampleMetadata{
				Difficulty:       "hard",
				IsMultiStep:      true,
				Category:         "kemeny_snell",
				ExpectedMinTools: 3,
				Tags:             []string{"bisimulation", "quotient"},
			},
		})
	}

	// 3. 5 multi-class reducible decomposition & singular operator questions
	redSpecs := []struct {
		rows [][]float64
	}{
		{[][]float64{{0.7, 0.3, 0, 0}, {0.4, 0.6, 0, 0}, {0, 0, 0.5, 0.5}, {0, 0, 0.2, 0.8}}},
		{[][]float64{{0.8, 0.2, 0, 0}, {0.1, 0.9, 0, 0}, {0, 0, 0.6, 0.4}, {0, 0, 0.3, 0.7}}},
		{[][]float64{{0.6, 0.4, 0, 0, 0}, {0.2, 0.8, 0, 0, 0}, {0, 0, 0.5, 0.5, 0}, {0, 0, 0.4, 0.6, 0}, {0.2, 0.2, 0.2, 0.2, 0.2}}},
		{[][]float64{{1.0, 0, 0, 0}, {0, 0.5, 0.5, 0}, {0, 0.3, 0.7, 0}, {0.25, 0.25, 0.25, 0.25}}},
		{[][]float64{{0.5, 0.5, 0, 0, 0, 0}, {0.3, 0.7, 0, 0, 0, 0}, {0, 0, 0.4, 0.6, 0, 0}, {0, 0, 0.5, 0.5, 0, 0}, {0, 0, 0, 0, 0.8, 0.2}, {0, 0, 0, 0, 0.1, 0.9}}},
	}

	for i, rs := range redSpecs {
		k, err := markov.NewKernel(toDense(rs.rows), defaultNames(len(rs.rows)))
		if err != nil {
			return nil, fmt.Errorf("redSpec[%d]: %w", i, err)
		}
		sc, err := solve.ClassifyStates(k, genTol)
		if err != nil {
			return nil, fmt.Errorf("redSpec[%d] classify: %w", i, err)
		}
		_, statErr := solve.Stationary(k, genTol)
		if statErr == nil {
			return nil, fmt.Errorf("redSpec[%d] expected ErrSingularOperator from Stationary", i)
		}
		numRec := float64(len(sc.Recurrent))
		out = append(out, eval.BenchmarkSample{
			ID: fmt.Sprintf("hard_reducible_%02d", i+1),
			Input: fmt.Sprintf(
				"Decompose the reducible %d-state chain %s into communicating classes using solve.ClassifyStates, confirm that solve.Stationary returns ErrSingularOperator due to multiple closed recurrent classes, and report the number of closed recurrent classes. Emit a WitnessPayload with \"kernel\" and \"scalar\": %.0f (number of recurrent classes) and verify with run_markov_go.",
				len(rs.rows), formatMatrix(rs.rows), numRec,
			),
			Target: eval.SampleTarget{
				RequireCodeVerified:      true,
				RequiredSymbols:          []string{"solve.ClassifyStates", "solve.Stationary"},
				RequiredAnswerSubstrings: []string{"ErrSingularOperator"},
				ForbiddenAntiTerms:       []string{"Component", "Cluster", "SteadyState"},
				Witness: &eval.DatasetWitness{
					Scalar:    new(numRec),
					Tolerance: 1e-6,
				},
			},
			Metadata: eval.SampleMetadata{
				Difficulty:       "hard",
				IsMultiStep:      i < 3,
				Category:         "reducible",
				ExpectedMinTools: 3,
				Tags:             []string{"reducible", "singular-operator"},
			},
		})
	}

	// 4. 4 sensitivity / perturbation & entropy rate questions
	sensSpecs := []struct {
		rows   [][]float64
		from   int
		to     int
		target int
		delta  float64
		isEnt  bool
	}{
		{
			rows:   [][]float64{{0.5, 0.3, 0.2}, {0.2, 0.5, 0.3}, {0.1, 0.2, 0.7}},
			from:   0,
			to:     2,
			target: 2,
			delta:  0.15,
		},
		{
			rows:   [][]float64{{0.6, 0.3, 0.1, 0.0}, {0.2, 0.5, 0.2, 0.1}, {0.1, 0.2, 0.5, 0.2}, {0.1, 0.1, 0.2, 0.6}},
			from:   0,
			to:     3,
			target: 3,
			delta:  0.2,
		},
		{
			rows:  [][]float64{{0.7, 0.3, 0, 0}, {0.4, 0.6 - 1e-8, 1e-8, 0}, {0, 1e-8, 0.5 - 1e-8, 0.5}, {0, 0, 0.2, 0.8}},
			isEnt: true,
		},
		{
			rows:  [][]float64{{0.5, 0.3, 0.2}, {0.2, 0.5, 0.3}, {0.3, 0.2, 0.5}},
			isEnt: true,
		},
	}

	for i, ss := range sensSpecs {
		k, err := markov.NewKernel(toDense(ss.rows), defaultNames(len(ss.rows)))
		if err != nil {
			return nil, fmt.Errorf("sensSpec[%d]: %w", i, err)
		}
		if ss.isEnt {
			h, err := solve.EntropyRate(k, genTol)
			if err != nil {
				return nil, fmt.Errorf("sensSpec[%d] entropy: %w", i, err)
			}
			out = append(out, eval.BenchmarkSample{
				ID: fmt.Sprintf("hard_sensitivity_%02d", i+1),
				Input: fmt.Sprintf(
					"Compute the Shannon entropy rate (via solve.EntropyRate) of the %d-state chain %s alongside its GTH stationary distribution. Emit a WitnessPayload with \"kernel\", \"stationary\", and \"scalar\" equal to the entropy rate, and verify with run_markov_go.",
					len(ss.rows), formatMatrixPrecise(ss.rows),
				),
				Target: eval.SampleTarget{
					RequireCodeVerified:      true,
					RequiredSymbols:          []string{"solve.EntropyRate", "solve.Stationary"},
					RequiredAnswerSubstrings: []string{"EntropyRate"},
					ForbiddenAntiTerms:       []string{"SteadyState", "EquilibriumVector"},
					Witness: &eval.DatasetWitness{
						Scalar:    new(roundFloat(h, 8)),
						Tolerance: 1e-3,
					},
				},
				Metadata: eval.SampleMetadata{
					Difficulty:       "hard",
					IsMultiStep:      false,
					Category:         "sensitivity",
					ExpectedMinTools: 3,
					Tags:             []string{"entropy-rate", "information-theory"},
				},
			})
		} else {
			d, err := solve.MFPTDelta(k, ss.from, ss.to, ss.target, ss.delta, genTol)
			if err != nil {
				return nil, fmt.Errorf("sensSpec[%d] mfptdelta: %w", i, err)
			}
			out = append(out, eval.BenchmarkSample{
				ID: fmt.Sprintf("hard_sensitivity_%02d", i+1),
				Input: fmt.Sprintf(
					"For the %d-state chain %s, compute the first-order MFPT perturbation solve.MFPTDelta when shifting transition mass delta=%.2f from state %d toward state %d with target state %d. Emit a WitnessPayload with \"kernel\" and \"scalar\" equal to the MFPTDelta value, and verify with run_markov_go.",
					len(ss.rows), formatMatrix(ss.rows), ss.delta, ss.from, ss.to, ss.target,
				),
				Target: eval.SampleTarget{
					RequireCodeVerified:      true,
					RequiredSymbols:          []string{"solve.MFPTDelta"},
					RequiredAnswerSubstrings: []string{"MFPTDelta"},
					ForbiddenAntiTerms:       []string{"HittingTime", "CommuteTime"},
					Witness: &eval.DatasetWitness{
						Scalar:    new(roundFloat(d, 8)),
						Tolerance: 1e-3,
					},
				},
				Metadata: eval.SampleMetadata{
					Difficulty:       "hard",
					IsMultiStep:      false,
					Category:         "sensitivity",
					ExpectedMinTools: 3,
					Tags:             []string{"perturbation", "mfpt-delta"},
				},
			})
		}
	}

	return out, nil
}

func toDense(rows [][]float64) *mat.Dense {
	r := len(rows)
	c := len(rows[0])
	flat := make([]float64, 0, r*c)
	for _, row := range rows {
		flat = append(flat, row...)
	}
	return mat.NewDense(r, c, flat)
}

func defaultNames(n int) []string {
	names := make([]string, n)
	for i := 0; i < n; i++ {
		names[i] = fmt.Sprintf("s%d", i)
	}
	return names
}

func denseToRows(m *mat.Dense) [][]float64 {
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

func roundFloat(v float64, decimals int) float64 {
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}

func roundSlice(s []float64, decimals int) []float64 {
	out := make([]float64, len(s))
	for i, v := range s {
		out[i] = roundFloat(v, decimals)
	}
	return out
}

func roundMatrix(m [][]float64, decimals int) [][]float64 {
	out := make([][]float64, len(m))
	for i := range m {
		out[i] = roundSlice(m[i], decimals)
	}
	return out
}

func formatMatrix(rows [][]float64) string {
	parts := make([]string, len(rows))
	for i, row := range rows {
		vals := make([]string, len(row))
		for j, v := range row {
			vals[j] = fmt.Sprintf("%g", v)
		}
		parts[i] = "[" + strings.Join(vals, ", ") + "]"
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func formatMatrixPrecise(rows [][]float64) string {
	parts := make([]string, len(rows))
	for i, row := range rows {
		vals := make([]string, len(row))
		for j, v := range row {
			vals[j] = fmt.Sprintf("%.15g", v)
		}
		parts[i] = "[" + strings.Join(vals, ", ") + "]"
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func formatIntSlice(s []int) string {
	parts := make([]string, len(s))
	for i, v := range s {
		parts[i] = fmt.Sprintf("%d", v)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func formatPartition(p [][]int) string {
	parts := make([]string, len(p))
	for i, block := range p {
		parts[i] = formatIntSlice(block)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
