package verify_test

import (
	"math"
	"testing"

	"github.com/stephen-mcelhose/markov-oracle/internal/verify"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func lumpableFourStateKernel() [][]float64 {
	return [][]float64{
		{0.4, 0.3, 0.2, 0.1},
		{0.3, 0.4, 0.1, 0.2},
		{0.3, 0.1, 0.35, 0.25},
		{0.1, 0.3, 0.25, 0.35},
	}
}

func lumpableTwoStateQuotient() [][]float64 {
	return [][]float64{
		{0.7, 0.3},
		{0.4, 0.6},
	}
}

func lumpableTwoStateStationary() []float64 {
	return []float64{4.0 / 7.0, 3.0 / 7.0}
}

func lumpableFourStateStationary() []float64 {
	// Exact stationary distribution for lumpableFourStateKernel:
	// by block symmetry s0<->s1 and s2<->s3, pi = [2/7, 2/7, 3/14, 3/14].
	return []float64{2.0 / 7.0, 2.0 / 7.0, 3.0 / 14.0, 3.0 / 14.0}
}

func ergodicTwoStateFundamental() [][]float64 {
	// Exact Z = (I - P_hat + 1*pi_hat)^(-1) for P_hat = [[0.7, 0.3], [0.4, 0.6]].
	return [][]float64{
		{58.0 / 49.0, -9.0 / 49.0},
		{-12.0 / 49.0, 61.0 / 49.0},
	}
}

func absorbingTransientQ() [][]float64 {
	return [][]float64{
		{0.5, 0.25},
		{0.2, 0.4},
	}
}

func absorbingFundamentalN() [][]float64 {
	// Exact N = (I - Q)^(-1) for Q = [[0.5, 0.25], [0.2, 0.4]].
	return [][]float64{
		{2.4, 1.0},
		{0.8, 2.0},
	}
}

func TestExtractWitness(t *testing.T) {
	type testCase struct {
		name string

		stdout string

		wantFound bool
		wantErr   error
		wantTol   float64
	}

	testCases := []testCase{
		{
			name:      "MUST return found=false and nil error when witness markers are absent",
			stdout:    "plain program output with no markers\n",
			wantFound: false,
		},
		{
			name:      "MUST parse JSON witness between begin and end markers",
			stdout:    "prefix log\nMARKOV_WITNESS_BEGIN\n{\"tol\":1e-8,\"kernel\":[[0.5,0.5],[0.5,0.5]]}\nMARKOV_WITNESS_END\nsuffix log\n",
			wantFound: true,
			wantTol:   1e-8,
		},
		{
			name:      "MUST return ErrMalformedWitness when end marker is missing",
			stdout:    "MARKOV_WITNESS_BEGIN\n{\"tol\":1e-9}\n",
			wantFound: true,
			wantErr:   verify.ErrMalformedWitness,
		},
		{
			name:      "MUST return ErrMalformedWitness when end marker appears without begin marker",
			stdout:    "{\"tol\":1e-9}\nMARKOV_WITNESS_END\n",
			wantFound: true,
			wantErr:   verify.ErrMalformedWitness,
		},
		{
			name:      "MUST return ErrMalformedWitness when marker block is empty",
			stdout:    "MARKOV_WITNESS_BEGIN\n   \nMARKOV_WITNESS_END\n",
			wantFound: true,
			wantErr:   verify.ErrMalformedWitness,
		},
		{
			name:      "MUST return ErrMalformedWitness when JSON between markers is invalid",
			stdout:    "MARKOV_WITNESS_BEGIN\n{invalid json}\nMARKOV_WITNESS_END\n",
			wantFound: true,
			wantErr:   verify.ErrMalformedWitness,
		},
		{
			name:      "MUST return ErrMalformedWitness when multiple witness blocks appear in stdout",
			stdout:    "MARKOV_WITNESS_BEGIN\n{\"tol\":1e-9}\nMARKOV_WITNESS_END\nMARKOV_WITNESS_BEGIN\n{\"tol\":1e-8}\nMARKOV_WITNESS_END\n",
			wantFound: true,
			wantErr:   verify.ErrMalformedWitness,
		},
		{
			name:      "MUST return ErrMalformedWitness when begin marker is nested inside block",
			stdout:    "MARKOV_WITNESS_BEGIN\nMARKOV_WITNESS_BEGIN\n{\"tol\":1e-9}\nMARKOV_WITNESS_END\n",
			wantFound: true,
			wantErr:   verify.ErrMalformedWitness,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, found, err := verify.ExtractWitness(tc.stdout)
			require.Equal(t, tc.wantFound, found)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			if !tc.wantFound {
				require.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			require.InDelta(t, tc.wantTol, got.EffectiveTol(), 1e-15)
		})
	}
}

func TestEvaluate(t *testing.T) {
	type testCase struct {
		name string

		invariantIDs []string
		witness      *verify.WitnessPayload

		wantStatus  verify.InvariantStatus
		wantChecker string
	}

	testCases := []testCase{
		// 1. Row_Stochasticity
		{
			name:         "MUST pass Row_Stochasticity on valid kernel, lumped kernel, and traced kernel",
			invariantIDs: []string{"urn:markov:inv:markov.NewKernel.Row_Stochasticity"},
			witness: &verify.WitnessPayload{
				Kernel:       lumpableFourStateKernel(),
				LumpedKernel: lumpableTwoStateQuotient(),
				TracedKernel: lumpableTwoStateQuotient(),
			},
			wantStatus:  verify.StatusPass,
			wantChecker: "Row_Stochasticity",
		},
		{
			name:         "MUST fail Row_Stochasticity when a row does not sum to one",
			invariantIDs: []string{"Row_Stochasticity"},
			witness: &verify.WitnessPayload{
				Kernel: [][]float64{{0.5, 0.6}, {0.5, 0.5}},
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Row_Stochasticity",
		},
		{
			name:         "MUST fail Row_Stochasticity when an entry is negative beyond tolerance",
			invariantIDs: []string{"Row_Stochasticity"},
			witness: &verify.WitnessPayload{
				Kernel: [][]float64{{-1e-4, 1.0001}, {0.5, 0.5}},
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Row_Stochasticity",
		},
		{
			name:         "MUST return missing_witness for Row_Stochasticity when no kernels are provided",
			invariantIDs: []string{"Row_Stochasticity"},
			witness:      &verify.WitnessPayload{},
			wantStatus:   verify.StatusMissingWitness,
			wantChecker:  "Row_Stochasticity",
		},

		// 2. Distribution_Conservation
		{
			name:         "MUST pass Distribution_Conservation on valid distribution and stationary vectors",
			invariantIDs: []string{"Distribution_Conservation"},
			witness: &verify.WitnessPayload{
				Distribution: []float64{0.25, 0.75},
				Stationary:   lumpableTwoStateStationary(),
			},
			wantStatus:  verify.StatusPass,
			wantChecker: "Distribution_Conservation",
		},
		{
			name:         "MUST fail Distribution_Conservation when probabilities do not sum to one",
			invariantIDs: []string{"Distribution_Conservation"},
			witness: &verify.WitnessPayload{
				Distribution: []float64{0.2, 0.2},
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Distribution_Conservation",
		},
		{
			name:         "MUST return missing_witness for Distribution_Conservation when vectors are omitted",
			invariantIDs: []string{"Distribution_Conservation"},
			witness:      &verify.WitnessPayload{},
			wantStatus:   verify.StatusMissingWitness,
			wantChecker:  "Distribution_Conservation",
		},

		// 3. Left_Eigenvector_Fixed_Point
		{
			name:         "MUST pass Left_Eigenvector_Fixed_Point when pi*P equals pi",
			invariantIDs: []string{"urn:markov:inv:solve.Stationary.Left_Eigenvector_Fixed_Point"},
			witness: &verify.WitnessPayload{
				Kernel:     lumpableFourStateKernel(),
				Stationary: lumpableFourStateStationary(),
			},
			wantStatus:  verify.StatusPass,
			wantChecker: "Left_Eigenvector_Fixed_Point",
		},
		{
			name:         "MUST fail Left_Eigenvector_Fixed_Point when pi is perturbed",
			invariantIDs: []string{"Left_Eigenvector_Fixed_Point"},
			witness: &verify.WitnessPayload{
				Kernel:     lumpableTwoStateQuotient(),
				Stationary: []float64{0.5, 0.5},
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Left_Eigenvector_Fixed_Point",
		},
		{
			name:         "MUST return missing_witness for Left_Eigenvector_Fixed_Point when stationary is absent",
			invariantIDs: []string{"Left_Eigenvector_Fixed_Point"},
			witness: &verify.WitnessPayload{
				Kernel: lumpableTwoStateQuotient(),
			},
			wantStatus:  verify.StatusMissingWitness,
			wantChecker: "Left_Eigenvector_Fixed_Point",
		},

		// 4. Multi_Step_Invariance
		{
			name:         "MUST pass Multi_Step_Invariance across horizon steps",
			invariantIDs: []string{"urn:markov:inv:solve.Stationary.Multi_Step_Invariance"},
			witness: &verify.WitnessPayload{
				Kernel:     lumpableFourStateKernel(),
				Stationary: lumpableFourStateStationary(),
				Horizon:    5,
			},
			wantStatus:  verify.StatusPass,
			wantChecker: "Multi_Step_Invariance",
		},
		{
			name:         "MUST fail Multi_Step_Invariance when distribution drifts under P^t",
			invariantIDs: []string{"Multi_Step_Invariance"},
			witness: &verify.WitnessPayload{
				Kernel:     lumpableTwoStateQuotient(),
				Stationary: []float64{0.9, 0.1},
				Horizon:    4,
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Multi_Step_Invariance",
		},

		// 5. Collector_Distributor_Left_Inverse
		{
			name:         "MUST pass Collector_Distributor_Left_Inverse with auto-derived V and U from partition",
			invariantIDs: []string{"Collector_Distributor_Left_Inverse"},
			witness: &verify.WitnessPayload{
				Partition: [][]int{{0, 1}, {2, 3}},
			},
			wantStatus:  verify.StatusPass,
			wantChecker: "Collector_Distributor_Left_Inverse",
		},
		{
			name:         "MUST fail Collector_Distributor_Left_Inverse when U*V deviates from identity",
			invariantIDs: []string{"urn:markov:inv:markov.Partition.DistributorMatrix.Left_Inverse_Identity"},
			witness: &verify.WitnessPayload{
				Partition: [][]int{{0, 1}, {2, 3}},
				Distributor: [][]float64{
					{0.5, 0.6, 0.0, 0.0},
					{0.0, 0.0, 0.5, 0.5},
				},
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Collector_Distributor_Left_Inverse",
		},
		{
			name:         "MUST return missing_witness for Collector_Distributor_Left_Inverse when partition and matrices are absent",
			invariantIDs: []string{"Collector_Distributor_Left_Inverse"},
			witness:      &verify.WitnessPayload{},
			wantStatus:   verify.StatusMissingWitness,
			wantChecker:  "Collector_Distributor_Left_Inverse",
		},

		// 6. Strong_Lumpability_Residual / Strong_Lumpability
		{
			name:         "MUST pass Strong_Lumpability_Residual on strongly lumpable kernel and matching quotient",
			invariantIDs: []string{"Strong_Lumpability_Residual"},
			witness: &verify.WitnessPayload{
				Kernel:       lumpableFourStateKernel(),
				LumpedKernel: lumpableTwoStateQuotient(),
				Partition:    [][]int{{0, 1}, {2, 3}},
			},
			wantStatus:  verify.StatusPass,
			wantChecker: "Strong_Lumpability_Residual",
		},
		{
			name:         "MUST pass Strong_Lumpability alias on strongly lumpable kernel without lumped kernel",
			invariantIDs: []string{"Strong_Lumpability"},
			witness: &verify.WitnessPayload{
				Kernel:    lumpableFourStateKernel(),
				Partition: [][]int{{0, 1}, {2, 3}},
			},
			wantStatus:  verify.StatusPass,
			wantChecker: "Strong_Lumpability_Residual",
		},
		{
			name:         "MUST fail Strong_Lumpability_Residual when block rows disagree on macro probabilities",
			invariantIDs: []string{"Strong_Lumpability_Residual"},
			witness: &verify.WitnessPayload{
				Kernel: [][]float64{
					{0.5, 0.3, 0.1, 0.1},
					{0.2, 0.3, 0.3, 0.2},
					{0.3, 0.1, 0.3, 0.3},
					{0.1, 0.3, 0.2, 0.4},
				},
				Partition: [][]int{{0, 1}, {2, 3}},
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Strong_Lumpability_Residual",
		},
		{
			name:         "MUST fail Strong_Lumpability_Residual when lumped kernel violates PV = V*P_hat",
			invariantIDs: []string{"Strong_Lumpability_Residual"},
			witness: &verify.WitnessPayload{
				Kernel:       lumpableFourStateKernel(),
				LumpedKernel: [][]float64{{0.6, 0.4}, {0.4, 0.6}},
				Partition:    [][]int{{0, 1}, {2, 3}},
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Strong_Lumpability_Residual",
		},

		// 7. Multi_Step_Commutation
		{
			name:         "MUST pass Multi_Step_Commutation when P^t*V equals V*P_hat^t",
			invariantIDs: []string{"urn:markov:inv:reduce.Lump.Multi_Step_Commutation"},
			witness: &verify.WitnessPayload{
				Kernel:       lumpableFourStateKernel(),
				LumpedKernel: lumpableTwoStateQuotient(),
				Partition:    [][]int{{0, 1}, {2, 3}},
				Horizon:      4,
			},
			wantStatus:  verify.StatusPass,
			wantChecker: "Multi_Step_Commutation",
		},
		{
			name:         "MUST fail Multi_Step_Commutation when lumped kernel diverges",
			invariantIDs: []string{"Multi_Step_Commutation"},
			witness: &verify.WitnessPayload{
				Kernel:       lumpableFourStateKernel(),
				LumpedKernel: [][]float64{{0.65, 0.35}, {0.4, 0.6}},
				Partition:    [][]int{{0, 1}, {2, 3}},
				Horizon:      3,
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Multi_Step_Commutation",
		},

		// 8. Stationary_Distribution_Projection
		{
			name:         "MUST pass Stationary_Distribution_Projection when projected pi*V is stationary for P_hat",
			invariantIDs: []string{"Stationary_Distribution_Projection"},
			witness: &verify.WitnessPayload{
				Stationary:       lumpableFourStateStationary(),
				LumpedStationary: lumpableTwoStateStationary(),
				LumpedKernel:     lumpableTwoStateQuotient(),
				Partition:        [][]int{{0, 1}, {2, 3}},
			},
			wantStatus:  verify.StatusPass,
			wantChecker: "Stationary_Distribution_Projection",
		},
		{
			name:         "MUST fail Stationary_Distribution_Projection when projected distribution is not stationary",
			invariantIDs: []string{"Stationary_Distribution_Projection"},
			witness: &verify.WitnessPayload{
				Stationary:   []float64{0.1, 0.1, 0.4, 0.4},
				LumpedKernel: lumpableTwoStateQuotient(),
				Partition:    [][]int{{0, 1}, {2, 3}},
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Stationary_Distribution_Projection",
		},

		// 9. Tower_Law
		{
			name:         "MUST pass Tower_Law when double-traced and direct-traced kernels agree within tolerance",
			invariantIDs: []string{"urn:markov:inv:reduce.Trace.Tower_Law"},
			witness: &verify.WitnessPayload{
				DoubleTracedKernel: [][]float64{{0.7, 0.3}, {0.4, 0.6}},
				DirectTracedKernel: [][]float64{{0.7 + 1e-12, 0.3 - 1e-12}, {0.4, 0.6}},
			},
			wantStatus:  verify.StatusPass,
			wantChecker: "Tower_Law",
		},
		{
			name:         "MUST fail Tower_Law when double-traced and direct-traced kernels differ beyond tolerance",
			invariantIDs: []string{"Tower_Law"},
			witness: &verify.WitnessPayload{
				DoubleTracedKernel: [][]float64{{0.7, 0.3}, {0.4, 0.6}},
				DirectTracedKernel: [][]float64{{0.69, 0.31}, {0.4, 0.6}},
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Tower_Law",
		},
		{
			name:         "MUST return missing_witness for Tower_Law when direct traced kernel is absent",
			invariantIDs: []string{"Tower_Law"},
			witness: &verify.WitnessPayload{
				DoubleTracedKernel: [][]float64{{0.7, 0.3}, {0.4, 0.6}},
			},
			wantStatus:  verify.StatusMissingWitness,
			wantChecker: "Tower_Law",
		},

		// 10. Fundamental_Matrix_Identity
		{
			name:         "MUST pass Fundamental_Matrix_Identity for ergodic Z satisfying (I - P + 1*pi)Z = I",
			invariantIDs: []string{"urn:markov:inv:solve.FundamentalMatrix.Two_Sided_Inverse_Identity"},
			witness: &verify.WitnessPayload{
				Kernel:      lumpableTwoStateQuotient(),
				Stationary:  lumpableTwoStateStationary(),
				Fundamental: ergodicTwoStateFundamental(),
			},
			wantStatus:  verify.StatusPass,
			wantChecker: "Fundamental_Matrix_Identity",
		},
		{
			name:         "MUST pass Fundamental_Matrix_Identity for absorbing N satisfying (I - Q)N = I",
			invariantIDs: []string{"Fundamental_Matrix_Identity"},
			witness: &verify.WitnessPayload{
				TransientSubmatrix: absorbingTransientQ(),
				Fundamental:        absorbingFundamentalN(),
			},
			wantStatus:  verify.StatusPass,
			wantChecker: "Fundamental_Matrix_Identity",
		},
		{
			name:         "MUST fail Fundamental_Matrix_Identity when ergodic Z is perturbed",
			invariantIDs: []string{"Fundamental_Matrix_Identity"},
			witness: &verify.WitnessPayload{
				Kernel:      lumpableTwoStateQuotient(),
				Stationary:  lumpableTwoStateStationary(),
				Fundamental: [][]float64{{1.0, 0.0}, {0.0, 1.0}},
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Fundamental_Matrix_Identity",
		},
		{
			name:         "MUST fail Fundamental_Matrix_Identity when absorbing N is perturbed",
			invariantIDs: []string{"Fundamental_Matrix_Identity"},
			witness: &verify.WitnessPayload{
				TransientSubmatrix: absorbingTransientQ(),
				Fundamental:        [][]float64{{2.5, 1.0}, {0.8, 2.0}},
			},
			wantStatus:  verify.StatusFail,
			wantChecker: "Fundamental_Matrix_Identity",
		},
		{
			name:         "MUST return missing_witness for Fundamental_Matrix_Identity when fundamental matrix is omitted",
			invariantIDs: []string{"Fundamental_Matrix_Identity"},
			witness: &verify.WitnessPayload{
				Kernel:     lumpableTwoStateQuotient(),
				Stationary: lumpableTwoStateStationary(),
			},
			wantStatus:  verify.StatusMissingWitness,
			wantChecker: "Fundamental_Matrix_Identity",
		},

		// Symbolic-only and nil witness
		{
			name:         "MUST return symbolic_only for unregistered invariant IDs and never silently pass",
			invariantIDs: []string{"urn:markov:inv:markov.Kernel.Clone.Value_Equality_Memory_Isolation"},
			witness: &verify.WitnessPayload{
				Kernel: lumpableTwoStateQuotient(),
			},
			wantStatus:  verify.StatusSymbolicOnly,
			wantChecker: "",
		},
		{
			name:         "MUST return missing_witness when witness is nil for a registered checker",
			invariantIDs: []string{"Row_Stochasticity"},
			witness:      nil,
			wantStatus:   verify.StatusMissingWitness,
			wantChecker:  "Row_Stochasticity",
		},
		{
			name:         "MUST return symbolic_only when witness is nil for an unregistered invariant",
			invariantIDs: []string{"Unregistered_Invariant"},
			witness:      nil,
			wantStatus:   verify.StatusSymbolicOnly,
			wantChecker:  "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			verdicts := verify.Evaluate(tc.invariantIDs, tc.witness)
			require.Len(t, verdicts, len(tc.invariantIDs))
			require.True(t, verdicts[0].Status.Valid())
			require.Equal(t, tc.wantStatus, verdicts[0].Status)
			require.Equal(t, tc.wantChecker, verdicts[0].Checker)
			require.Equal(t, tc.invariantIDs[0], verdicts[0].InvariantID)
		})
	}
}

func drawSimplex(t *rapid.T, n int, label string) []float64 {
	weights := make([]float64, n)
	sum := 0.0
	for i := 0; i < n; i++ {
		w := rapid.Float64Range(0.05, 10.0).Draw(t, label)
		weights[i] = w
		sum += w
	}
	for i := range weights {
		weights[i] /= sum
	}
	return weights
}

func drawStochasticMatrix(t *rapid.T, n int, label string) [][]float64 {
	m := make([][]float64, n)
	for i := 0; i < n; i++ {
		m[i] = drawSimplex(t, n, label)
	}
	return m
}

func TestPropertyRowStochasticity(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(1, 6).Draw(t, "n")
		tol := 1e-9
		P := drawStochasticMatrix(t, n, "row")

		passVerdicts := verify.Evaluate([]string{"Row_Stochasticity"}, &verify.WitnessPayload{
			Tol:    tol,
			Kernel: P,
		})
		require.Len(t, passVerdicts, 1)
		require.Equal(t, verify.StatusPass, passVerdicts[0].Status)
		require.LessOrEqual(t, passVerdicts[0].MaxResidual, tol)

		rowIdx := rapid.IntRange(0, n-1).Draw(t, "rowIdx")
		colIdx := rapid.IntRange(0, n-1).Draw(t, "colIdx")
		delta := rapid.Float64Range(1e-6, 0.25).Draw(t, "delta")
		perturbed := make([][]float64, n)
		for i := range P {
			perturbed[i] = append([]float64(nil), P[i]...)
		}
		perturbed[rowIdx][colIdx] += delta

		failVerdicts := verify.Evaluate([]string{"Row_Stochasticity"}, &verify.WitnessPayload{
			Tol:    tol,
			Kernel: perturbed,
		})
		require.Len(t, failVerdicts, 1)
		require.Equal(t, verify.StatusFail, failVerdicts[0].Status)
		require.Greater(t, failVerdicts[0].MaxResidual, tol)
	})
}

func TestPropertyDistributionConservation(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(1, 8).Draw(t, "n")
		tol := 1e-9
		d := drawSimplex(t, n, "d")

		passVerdicts := verify.Evaluate([]string{"Distribution_Conservation"}, &verify.WitnessPayload{
			Tol:          tol,
			Distribution: d,
		})
		require.Len(t, passVerdicts, 1)
		require.Equal(t, verify.StatusPass, passVerdicts[0].Status)

		idx := rapid.IntRange(0, n-1).Draw(t, "idx")
		delta := rapid.Float64Range(1e-6, 0.25).Draw(t, "delta")
		bad := append([]float64(nil), d...)
		bad[idx] += delta

		failVerdicts := verify.Evaluate([]string{"Distribution_Conservation"}, &verify.WitnessPayload{
			Tol:          tol,
			Distribution: bad,
		})
		require.Len(t, failVerdicts, 1)
		require.Equal(t, verify.StatusFail, failVerdicts[0].Status)
	})
}

func TestPropertyLumpabilityAndLeftInverse(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		m := rapid.IntRange(2, 4).Draw(t, "blocks")
		blockSizes := make([]int, m)
		n := 0
		for b := 0; b < m; b++ {
			sz := rapid.IntRange(2, 3).Draw(t, "blockSize")
			blockSizes[b] = sz
			n += sz
		}

		perm := rapid.Permutation(makeRange(n)).Draw(t, "perm")
		partition := make([][]int, m)
		cursor := 0
		for b := 0; b < m; b++ {
			partition[b] = append([]int(nil), perm[cursor:cursor+blockSizes[b]]...)
			cursor += blockSizes[b]
		}

		// Construct an exact strongly lumpable kernel P with quotient P_hat.
		pHat := drawStochasticMatrix(t, m, "phat")
		P := make([][]float64, n)
		for i := 0; i < n; i++ {
			P[i] = make([]float64, n)
		}
		for bi, srcBlock := range partition {
			for _, s := range srcBlock {
				for bj, dstBlock := range partition {
					split := drawSimplex(t, len(dstBlock), "split")
					mass := pHat[bi][bj]
					for k, dst := range dstBlock {
						P[s][dst] = mass * split[k]
					}
				}
			}
		}

		tol := 1e-9
		w := &verify.WitnessPayload{
			Tol:          tol,
			Kernel:       P,
			LumpedKernel: pHat,
			Partition:    partition,
			Horizon:      4,
		}

		verdicts := verify.Evaluate([]string{
			"Row_Stochasticity",
			"Collector_Distributor_Left_Inverse",
			"Strong_Lumpability_Residual",
			"Multi_Step_Commutation",
		}, w)
		require.Len(t, verdicts, 4)
		for _, v := range verdicts {
			require.Equal(t, verify.StatusPass, v.Status, "checker %s failed: %s", v.Checker, v.Message)
		}

		// Perturb one state's mass between block 0 and block 1 while keeping row stochasticity.
		badP := make([][]float64, n)
		for i := range P {
			badP[i] = append([]float64(nil), P[i]...)
		}
		s0 := partition[0][0]
		targetA := partition[0][0]
		targetB := partition[1][0]
		shift := math.Min(badP[s0][targetA], 1.0-badP[s0][targetB]) * 0.5
		if shift > 1e-6 {
			badP[s0][targetA] -= shift
			badP[s0][targetB] += shift
			failVerdicts := verify.Evaluate([]string{"Strong_Lumpability_Residual"}, &verify.WitnessPayload{
				Tol:       tol,
				Kernel:    badP,
				Partition: partition,
			})
			require.Len(t, failVerdicts, 1)
			require.Equal(t, verify.StatusFail, failVerdicts[0].Status)
		}
	})
}

func makeRange(n int) []int {
	out := make([]int, n)
	for i := 0; i < n; i++ {
		out[i] = i
	}
	return out
}

func TestEvaluate_MFPTAndNegativeWitnesses(t *testing.T) {
	fVal := false
	sc2 := 2.0

	type testCase struct {
		name         string
		invariantIDs []string
		witness      *verify.WitnessPayload
		wantStatus   verify.InvariantStatus
	}

	testCases := []testCase{
		{
			name:         "MUST pass MFPT_First_Step_Equation on exact 2-state chain MFPT",
			invariantIDs: []string{"urn:markov:inv:solve.MFPTToTarget.Absorbing_Fundamental_Equivalence"},
			witness: &verify.WitnessPayload{
				Kernel: [][]float64{{0.5, 0.5}, {0.2, 0.8}},
				MFPT:   []float64{2.0, 0.0},
			},
			wantStatus: verify.StatusPass,
		},
		{
			name:         "MUST fail MFPT_First_Step_Equation on forged MFPT vector",
			invariantIDs: []string{"mfpt_first_step_equation"},
			witness: &verify.WitnessPayload{
				Kernel: [][]float64{{0.5, 0.5}, {0.2, 0.8}},
				MFPT:   []float64{9.0, 0.0},
			},
			wantStatus: verify.StatusFail,
		},
		{
			name:         "MUST pass Left_Eigenvector_Fixed_Point on proven 2-class reducible chain witness",
			invariantIDs: []string{"Left_Eigenvector_Fixed_Point"},
			witness: &verify.WitnessPayload{
				Kernel: [][]float64{
					{1, 0, 0, 0},
					{0, 0.5, 0.5, 0},
					{0, 0.3, 0.7, 0},
					{0.25, 0.25, 0.25, 0.25},
				},
				Scalar: &sc2,
			},
			wantStatus: verify.StatusPass,
		},
		{
			name:         "MUST fail Left_Eigenvector_Fixed_Point when irreducible chain falsely claims 2 recurrent classes",
			invariantIDs: []string{"Left_Eigenvector_Fixed_Point"},
			witness: &verify.WitnessPayload{
				Kernel: [][]float64{{0.5, 0.5}, {0.5, 0.5}},
				Scalar: &sc2,
			},
			wantStatus: verify.StatusFail,
		},
		{
			name:         "MUST pass Strong_Lumpability_Residual when boolean=false on genuinely non-lumpable partition",
			invariantIDs: []string{"Strong_Lumpability_Residual"},
			witness: &verify.WitnessPayload{
				Kernel: [][]float64{
					{0.8, 0.1, 0.1, 0.0},
					{0.1, 0.2, 0.5, 0.2},
					{0.2, 0.2, 0.3, 0.3},
					{0.2, 0.2, 0.3, 0.3},
				},
				Partition: [][]int{{0, 1}, {2, 3}},
				Boolean:   &fVal,
			},
			wantStatus: verify.StatusPass,
		},
		{
			name:         "MUST fail Strong_Lumpability_Residual when boolean=false on strongly lumpable partition",
			invariantIDs: []string{"Strong_Lumpability_Residual"},
			witness: &verify.WitnessPayload{
				Kernel: [][]float64{
					{0.4, 0.2, 0.2, 0.2},
					{0.3, 0.3, 0.1, 0.3},
					{0.1, 0.1, 0.5, 0.3},
					{0.2, 0.0, 0.4, 0.4},
				},
				Partition: [][]int{{0, 1}, {2, 3}},
				Boolean:   &fVal,
			},
			wantStatus: verify.StatusFail,
		},
		{
			name:         "MUST NOT let boolean=false overload Row_Stochasticity on a valid stochastic kernel",
			invariantIDs: []string{"Row_Stochasticity"},
			witness: &verify.WitnessPayload{
				Kernel:  [][]float64{{0.7, 0.3}, {0.4, 0.6}},
				Boolean: &fVal,
			},
			wantStatus: verify.StatusPass,
		},
		{
			name:         "MUST return missing_witness for Row_Stochasticity when boolean=false and no matrix is provided",
			invariantIDs: []string{"Row_Stochasticity"},
			witness: &verify.WitnessPayload{
				Boolean: &fVal,
			},
			wantStatus: verify.StatusMissingWitness,
		},
		{
			name:         "MUST pass Row_Stochasticity when is_row_stochastic=false on a genuinely non-stochastic matrix",
			invariantIDs: []string{"Row_Stochasticity"},
			witness: &verify.WitnessPayload{
				Kernel:          [][]float64{{0.5, 0.6}, {0.5, 0.5}},
				IsRowStochastic: &fVal,
			},
			wantStatus: verify.StatusPass,
		},
		{
			name:         "MUST fail Row_Stochasticity when is_row_stochastic=false on a valid stochastic matrix",
			invariantIDs: []string{"Row_Stochasticity"},
			witness: &verify.WitnessPayload{
				Kernel:          [][]float64{{0.7, 0.3}, {0.4, 0.6}},
				IsRowStochastic: &fVal,
			},
			wantStatus: verify.StatusFail,
		},
		{
			name:         "MUST fail Row_Stochasticity on NaN or ragged matrices",
			invariantIDs: []string{"Row_Stochasticity"},
			witness: &verify.WitnessPayload{
				Kernel: [][]float64{{math.NaN(), 1.0}, {0.5, 0.5}},
			},
			wantStatus: verify.StatusFail,
		},
		{
			name:         "MUST fail Left_Eigenvector_Fixed_Point when Scalar is NaN",
			invariantIDs: []string{"Left_Eigenvector_Fixed_Point"},
			witness: &verify.WitnessPayload{
				Kernel: [][]float64{{0.5, 0.5}, {0.5, 0.5}},
				Scalar: new(math.NaN()),
			},
			wantStatus: verify.StatusFail,
		},
		{
			name:         "MUST fail Left_Eigenvector_Fixed_Point when Scalar is +Inf",
			invariantIDs: []string{"Left_Eigenvector_Fixed_Point"},
			witness: &verify.WitnessPayload{
				Kernel: [][]float64{{0.5, 0.5}, {0.5, 0.5}},
				Scalar: new(math.Inf(1)),
			},
			wantStatus: verify.StatusFail,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			verdicts := verify.Evaluate(tc.invariantIDs, tc.witness)
			require.Len(t, verdicts, 1)
			require.Equal(t, tc.wantStatus, verdicts[0].Status, "message: %s", verdicts[0].Message)
		})
	}
}

func TestEffectiveHorizonClamping(t *testing.T) {
	type testCase struct {
		name    string
		horizon int
		want    int
	}

	testCases := []testCase{
		{name: "MUST default when non-positive", horizon: 0, want: verify.DefaultHorizon},
		{name: "MUST preserve positive horizon within bound", horizon: 12, want: 12},
		{name: "MUST clamp horizon exceeding MaxHorizon", horizon: verify.MaxHorizon + 500, want: verify.MaxHorizon},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := &verify.WitnessPayload{Horizon: tc.horizon}
			require.Equal(t, tc.want, w.EffectiveHorizon())
		})
	}
}
