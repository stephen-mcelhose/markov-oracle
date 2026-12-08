package verify

import (
	"fmt"
	"math"
	"strings"
)

func checkRowStochasticity(_ string, w *WitnessPayload, tol float64) InvariantVerdict {
	type namedMatrix struct {
		label string
		mat   [][]float64
	}
	candidates := []namedMatrix{
		{label: "kernel", mat: w.Kernel},
		{label: "lumped_kernel", mat: w.LumpedKernel},
		{label: "traced_kernel", mat: w.TracedKernel},
	}

	checked := 0
	maxRes := 0.0
	for _, c := range candidates {
		if len(c.mat) == 0 {
			continue
		}
		checked++
		res, err := rowStochasticityResidual(c.mat)
		if err != nil {
			return failVerdict(math.Inf(1), tol, fmt.Sprintf("%s: %v", c.label, err))
		}
		if res > maxRes {
			maxRes = res
		}
	}

	if checked == 0 {
		return missingVerdict(tol, "requires at least one of kernel, lumped_kernel, or traced_kernel")
	}
	if w.IsRowStochastic != nil && !*w.IsRowStochastic {
		if !isFinite(maxRes) || maxRes > tol {
			return passVerdict(0, tol)
		}
		return failVerdict(maxRes, tol, "witness claimed is_row_stochastic=false but supplied matrix is row-stochastic")
	}
	if !isFinite(maxRes) || maxRes > tol {
		return failVerdict(maxRes, tol, fmt.Sprintf("row stochasticity residual %.3e exceeds tolerance %.3e", maxRes, tol))
	}
	return passVerdict(maxRes, tol)
}

func rowStochasticityResidual(m [][]float64) (float64, error) {
	n, err := validateSquareMatrix(m)
	if err != nil {
		return 0, err
	}
	maxRes := 0.0
	for i := 0; i < n; i++ {
		rowSum := 0.0
		for j := 0; j < n; j++ {
			v := m[i][j]
			if v < 0 && -v > maxRes {
				maxRes = -v
			}
			rowSum += v
		}
		if diff := math.Abs(rowSum - 1.0); diff > maxRes {
			maxRes = diff
		}
	}
	return maxRes, nil
}

func checkDistributionConservation(_ string, w *WitnessPayload, tol float64) InvariantVerdict {
	type namedVec struct {
		label string
		vec   []float64
	}
	candidates := []namedVec{
		{label: "distribution", vec: w.Distribution},
		{label: "stationary", vec: w.Stationary},
	}

	checked := 0
	maxRes := 0.0
	for _, c := range candidates {
		if len(c.vec) == 0 {
			continue
		}
		checked++
		if err := validateVector(c.vec); err != nil {
			return failVerdict(math.Inf(1), tol, fmt.Sprintf("%s: %v", c.label, err))
		}
		sum := 0.0
		for _, v := range c.vec {
			if v < 0 && -v > maxRes {
				maxRes = -v
			}
			sum += v
		}
		if diff := math.Abs(sum - 1.0); diff > maxRes {
			maxRes = diff
		}
	}

	if checked == 0 {
		return missingVerdict(tol, "requires distribution or stationary")
	}
	if !isFinite(maxRes) || maxRes > tol {
		return failVerdict(maxRes, tol, fmt.Sprintf("distribution conservation residual %.3e exceeds tolerance %.3e", maxRes, tol))
	}
	return passVerdict(maxRes, tol)
}

func verifyReducibleWitness(w *WitnessPayload, tol float64) (InvariantVerdict, bool) {
	if len(w.Kernel) == 0 || len(w.Stationary) > 0 || w.Scalar == nil {
		return InvariantVerdict{}, false
	}
	if !isFinite(*w.Scalar) {
		return failVerdict(math.Inf(1), tol, "scalar: non-finite value"), true
	}
	if *w.Scalar < 2 {
		return InvariantVerdict{}, false
	}
	n, err := validateSquareMatrix(w.Kernel)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("kernel: %v", err)), true
	}
	closed := countClosedRecurrentClasses(w.Kernel, n, tol)
	want := int(math.Round(*w.Scalar))
	if closed >= 2 && closed == want {
		return passVerdict(0, tol), true
	}
	return failVerdict(math.Abs(float64(closed-want)), tol, fmt.Sprintf("claimed %d closed recurrent classes, found %d", want, closed)), true
}

func validateKernelAndStationary(w *WitnessPayload, tol float64) (InvariantVerdict, bool) {
	if len(w.Kernel) == 0 || len(w.Stationary) == 0 {
		return missingVerdict(tol, "requires kernel and stationary"), false
	}
	n, err := validateSquareMatrix(w.Kernel)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("kernel: %v", err)), false
	}
	if err := validateVector(w.Stationary); err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("stationary: %v", err)), false
	}
	if len(w.Stationary) != n {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("stationary length %d does not match kernel dimension %d", len(w.Stationary), n)), false
	}
	return InvariantVerdict{}, true
}

func checkLeftEigenvectorFixedPoint(_ string, w *WitnessPayload, tol float64) InvariantVerdict {
	if v, handled := verifyReducibleWitness(w, tol); handled {
		return v
	}
	if v, ok := validateKernelAndStationary(w, tol); !ok {
		return v
	}

	piP := vecMatMul(w.Stationary, w.Kernel)
	res := l1Diff(piP, w.Stationary)
	if !isFinite(res) || res > tol {
		return failVerdict(res, tol, fmt.Sprintf("||pi*P - pi||_1 = %.3e exceeds tolerance %.3e", res, tol))
	}
	return passVerdict(res, tol)
}

func checkMultiStepInvariance(_ string, w *WitnessPayload, tol float64) InvariantVerdict {
	if v, handled := verifyReducibleWitness(w, tol); handled {
		return v
	}
	if v, ok := validateKernelAndStationary(w, tol); !ok {
		return v
	}

	horizon := w.EffectiveHorizon()
	pt := cloneMatrix(w.Kernel)
	maxRes := 0.0
	for t := 1; t <= horizon; t++ {
		bound := float64(t) * tol
		piPt := vecMatMul(w.Stationary, pt)
		res := l1Diff(piPt, w.Stationary)
		if !isFinite(res) || res > bound {
			return failVerdict(res, bound, fmt.Sprintf("step t=%d: ||pi*P^%d - pi||_1 = %.3e exceeds %.3e", t, t, res, bound))
		}
		if res > maxRes {
			maxRes = res
		}
		if t < horizon {
			pt = matMul(pt, w.Kernel)
		}
	}
	return passVerdict(maxRes, float64(horizon)*tol)
}

func checkCollectorDistributorLeftInverse(_ string, w *WitnessPayload, tol float64) InvariantVerdict {
	expectedN := len(w.Kernel)
	V, hasV, err := resolveIndicator(w, expectedN)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("indicator: %v", err))
	}
	if expectedN == 0 && hasV {
		expectedN = len(V)
	}
	U, hasU, err := resolveDistributor(w, expectedN)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("distributor: %v", err))
	}
	if !hasV || !hasU {
		return missingVerdict(tol, "requires indicator and distributor (or partition)")
	}

	vRows, vCols := len(V), len(V[0])
	uRows, uCols := len(U), len(U[0])
	if uCols != vRows || uRows != vCols {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("incompatible dimensions: U is %dx%d, V is %dx%d", uRows, uCols, vRows, vCols))
	}

	uv := matMul(U, V)
	res := maxAbsDiffIdentity(uv)
	if !isFinite(res) || res > tol {
		return failVerdict(res, tol, fmt.Sprintf("||U*V - I||_inf = %.3e exceeds tolerance %.3e", res, tol))
	}
	return passVerdict(res, tol)
}

func checkStrongLumpability(_ string, w *WitnessPayload, tol float64) InvariantVerdict {
	if len(w.Kernel) == 0 {
		return missingVerdict(tol, "requires kernel and partition (or indicator and lumped_kernel)")
	}
	n, err := validateSquareMatrix(w.Kernel)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("kernel: %v", err))
	}
	if len(w.Partition) == 0 && (len(w.Indicator) == 0 || len(w.LumpedKernel) == 0) {
		return missingVerdict(tol, "requires partition (or indicator with lumped_kernel)")
	}

	V, hasV, err := resolveIndicator(w, n)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("indicator: %v", err))
	}
	if !hasV {
		return missingVerdict(tol, "requires partition or indicator")
	}
	if len(V) != n {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("indicator rows %d do not match kernel dimension %d", len(V), n))
	}
	m := len(V[0])
	pv := matMul(w.Kernel, V)

	maxRes := 0.0
	if len(w.Partition) > 0 {
		blockRes, err := strongLumpabilityBlockResidual(pv, w.Partition, n, m)
		if err != nil {
			return failVerdict(math.Inf(1), tol, err.Error())
		}
		if blockRes > maxRes {
			maxRes = blockRes
		}
	}
	if len(w.LumpedKernel) > 0 {
		commRes, err := strongLumpabilityQuotientResidual(pv, V, w.LumpedKernel, m)
		if err != nil {
			return failVerdict(math.Inf(1), tol, err.Error())
		}
		if commRes > maxRes {
			maxRes = commRes
		}
	}

	if w.Boolean != nil && !*w.Boolean {
		if !isFinite(maxRes) || maxRes > tol {
			return passVerdict(0, tol)
		}
		return failVerdict(maxRes, tol, "witness claimed boolean=false but strong lumpability residual is within tolerance")
	}
	if !isFinite(maxRes) || maxRes > tol {
		return failVerdict(maxRes, tol, fmt.Sprintf("strong lumpability residual %.3e exceeds tolerance %.3e", maxRes, tol))
	}
	return passVerdict(maxRes, tol)
}

func strongLumpabilityBlockResidual(pv [][]float64, partition [][]int, n, m int) (float64, error) {
	if _, err := validatePartition(partition, n); err != nil {
		return 0, fmt.Errorf("partition: %w", err)
	}
	if len(partition) != m {
		return 0, fmt.Errorf("partition block count %d does not match indicator columns %d", len(partition), m)
	}
	maxRes := 0.0
	for _, block := range partition {
		if len(block) <= 1 {
			continue
		}
		for j := 0; j < m; j++ {
			minVal := pv[block[0]][j]
			maxVal := minVal
			for _, s := range block[1:] {
				v := pv[s][j]
				if v < minVal {
					minVal = v
				}
				if v > maxVal {
					maxVal = v
				}
			}
			if diff := maxVal - minVal; diff > maxRes {
				maxRes = diff
			}
		}
	}
	return maxRes, nil
}

func strongLumpabilityQuotientResidual(pv, V, lumpedKernel [][]float64, m int) (float64, error) {
	lm, err := validateSquareMatrix(lumpedKernel)
	if err != nil {
		return 0, fmt.Errorf("lumped_kernel: %w", err)
	}
	if lm != m {
		return 0, fmt.Errorf("lumped_kernel dimension %d does not match block count %d", lm, m)
	}
	vPhat := matMul(V, lumpedKernel)
	return maxAbsDiff(pv, vPhat), nil
}

func checkMultiStepCommutation(_ string, w *WitnessPayload, tol float64) InvariantVerdict {
	if len(w.Kernel) == 0 || len(w.LumpedKernel) == 0 {
		return missingVerdict(tol, "requires kernel, lumped_kernel, and partition or indicator")
	}
	n, err := validateSquareMatrix(w.Kernel)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("kernel: %v", err))
	}
	m, err := validateSquareMatrix(w.LumpedKernel)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("lumped_kernel: %v", err))
	}
	V, hasV, err := resolveIndicator(w, n)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("indicator: %v", err))
	}
	if !hasV {
		return missingVerdict(tol, "requires partition or indicator")
	}
	if len(V) != n || len(V[0]) != m {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("indicator shape %dx%d does not match %dx%d", len(V), len(V[0]), n, m))
	}

	horizon := w.EffectiveHorizon()
	pt := cloneMatrix(w.Kernel)
	phatT := cloneMatrix(w.LumpedKernel)
	maxRes := 0.0
	for t := 1; t <= horizon; t++ {
		bound := float64(t) * tol
		res := maxAbsDiff(matMul(pt, V), matMul(V, phatT))
		if !isFinite(res) || res > bound {
			return failVerdict(res, bound, fmt.Sprintf("step t=%d: ||P^%d*V - V*P_hat^%d||_inf = %.3e exceeds %.3e", t, t, t, res, bound))
		}
		if res > maxRes {
			maxRes = res
		}
		if t < horizon {
			pt = matMul(pt, w.Kernel)
			phatT = matMul(phatT, w.LumpedKernel)
		}
	}
	return passVerdict(maxRes, float64(horizon)*tol)
}

func checkStationaryProjection(_ string, w *WitnessPayload, tol float64) InvariantVerdict {
	if len(w.Stationary) == 0 || len(w.LumpedKernel) == 0 {
		return missingVerdict(tol, "requires stationary, lumped_kernel, and partition or indicator")
	}
	if err := validateVector(w.Stationary); err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("stationary: %v", err))
	}
	m, err := validateSquareMatrix(w.LumpedKernel)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("lumped_kernel: %v", err))
	}
	n := len(w.Stationary)
	V, hasV, err := resolveIndicator(w, n)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("indicator: %v", err))
	}
	if !hasV {
		return missingVerdict(tol, "requires partition or indicator")
	}
	if len(V) != n || len(V[0]) != m {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("indicator shape %dx%d does not match %dx%d", len(V), len(V[0]), n, m))
	}

	piHat := vecMatMul(w.Stationary, V)
	res := l1Diff(vecMatMul(piHat, w.LumpedKernel), piHat)

	if len(w.LumpedStationary) > 0 {
		if err := validateVector(w.LumpedStationary); err != nil {
			return failVerdict(math.Inf(1), tol, fmt.Sprintf("lumped_stationary: %v", err))
		}
		if len(w.LumpedStationary) != m {
			return failVerdict(math.Inf(1), tol, fmt.Sprintf("lumped_stationary length %d does not match %d", len(w.LumpedStationary), m))
		}
		if projDiff := l1Diff(w.LumpedStationary, piHat); projDiff > res {
			res = projDiff
		}
	}

	if !isFinite(res) || res > tol {
		return failVerdict(res, tol, fmt.Sprintf("||pi_hat*P_hat - pi_hat||_1 = %.3e exceeds tolerance %.3e", res, tol))
	}
	return passVerdict(res, tol)
}

func checkTowerLaw(_ string, w *WitnessPayload, tol float64) InvariantVerdict {
	if len(w.DoubleTracedKernel) == 0 || len(w.DirectTracedKernel) == 0 {
		return missingVerdict(tol, "requires double_traced_kernel and direct_traced_kernel")
	}
	n1, err := validateSquareMatrix(w.DoubleTracedKernel)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("double_traced_kernel: %v", err))
	}
	n2, err := validateSquareMatrix(w.DirectTracedKernel)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("direct_traced_kernel: %v", err))
	}
	if n1 != n2 {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("dimension mismatch: double_traced_kernel is %dx%d, direct_traced_kernel is %dx%d", n1, n1, n2, n2))
	}

	res := maxAbsDiff(w.DoubleTracedKernel, w.DirectTracedKernel)
	if !isFinite(res) || res > tol {
		return failVerdict(res, tol, fmt.Sprintf("||Trace(Trace(P,A),B) - Trace(P,B)||_inf = %.3e exceeds tolerance %.3e", res, tol))
	}
	return passVerdict(res, tol)
}

func checkFundamentalMatrixIdentity(invariantID string, w *WitnessPayload, tol float64) InvariantVerdict {
	if len(w.Fundamental) == 0 {
		return missingVerdict(tol, "requires fundamental matrix Z or N")
	}
	fDim, err := validateSquareMatrix(w.Fundamental)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("fundamental: %v", err))
	}

	hasAbsorbing := len(w.TransientSubmatrix) > 0
	hasErgodic := len(w.Kernel) > 0 && len(w.Stationary) > 0
	lowerID := strings.ToLower(invariantID)
	preferErgodic := strings.Contains(lowerID, "fundamentalmatrix.") && !strings.Contains(lowerID, "absorbing")

	if hasAbsorbing && (!preferErgodic || !hasErgodic) {
		return checkAbsorbingFundamental(w.TransientSubmatrix, w.Fundamental, fDim, tol)
	}
	if hasErgodic {
		return checkErgodicFundamental(w.Kernel, w.Stationary, w.Fundamental, fDim, tol)
	}
	return missingVerdict(tol, "requires (kernel and stationary) for ergodic Z or transient_submatrix for absorbing N")
}

func checkAbsorbingFundamental(q, nMat [][]float64, fDim int, tol float64) InvariantVerdict {
	qDim, err := validateSquareMatrix(q)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("transient_submatrix: %v", err))
	}
	if qDim != fDim {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("transient_submatrix dimension %d does not match fundamental dimension %d", qDim, fDim))
	}
	iMinusQ := make([][]float64, qDim)
	for i := 0; i < qDim; i++ {
		iMinusQ[i] = make([]float64, qDim)
		for j := 0; j < qDim; j++ {
			if i == j {
				iMinusQ[i][j] = 1.0 - q[i][j]
			} else {
				iMinusQ[i][j] = -q[i][j]
			}
		}
	}
	res := maxAbsDiffIdentity(matMul(iMinusQ, nMat))
	if !isFinite(res) || res > tol {
		return failVerdict(res, tol, fmt.Sprintf("||(I - Q)*N - I||_inf = %.3e exceeds tolerance %.3e", res, tol))
	}
	return passVerdict(res, tol)
}

func checkErgodicFundamental(p [][]float64, pi []float64, z [][]float64, fDim int, tol float64) InvariantVerdict {
	pDim, err := validateSquareMatrix(p)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("kernel: %v", err))
	}
	if err := validateVector(pi); err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("stationary: %v", err))
	}
	if pDim != fDim || len(pi) != pDim {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("dimension mismatch: kernel=%d, stationary=%d, fundamental=%d", pDim, len(pi), fDim))
	}
	a := make([][]float64, pDim)
	for i := 0; i < pDim; i++ {
		a[i] = make([]float64, pDim)
		for j := 0; j < pDim; j++ {
			diag := 0.0
			if i == j {
				diag = 1.0
			}
			a[i][j] = diag - p[i][j] + pi[j]
		}
	}
	res := maxAbsDiffIdentity(matMul(a, z))
	if !isFinite(res) || res > tol {
		return failVerdict(res, tol, fmt.Sprintf("||(I - P + 1*pi)*Z - I||_inf = %.3e exceeds tolerance %.3e", res, tol))
	}
	return passVerdict(res, tol)
}

// checkMFPTFirstStep verifies the first-step Mean First-Passage Time linear system:
// m[target] == 0 and m[i] == 1 + sum_{j != target} P[i][j] * m[j] for all i != target.
func checkMFPTFirstStep(_ string, w *WitnessPayload, tol float64) InvariantVerdict {
	if len(w.Kernel) == 0 || len(w.MFPT) == 0 {
		return missingVerdict(tol, "requires kernel and mfpt")
	}
	n, err := validateSquareMatrix(w.Kernel)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("kernel: %v", err))
	}
	if err := validateVector(w.MFPT); err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("mfpt: %v", err))
	}
	if len(w.MFPT) != n {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("mfpt length %d does not match kernel dimension %d", len(w.MFPT), n))
	}

	targetIdx := -1
	for i, m := range w.MFPT {
		if m < -tol {
			return failVerdict(-m, tol, fmt.Sprintf("mfpt[%d] = %.3e is negative", i, m))
		}
		if math.Abs(m) <= tol {
			targetIdx = i
		}
	}
	if targetIdx == -1 {
		return failVerdict(math.Inf(1), tol, "no target state with mfpt[target] == 0 found")
	}

	maxRes := 0.0
	for i := 0; i < n; i++ {
		if i == targetIdx {
			continue
		}
		rhs := 1.0
		for j := 0; j < n; j++ {
			if j == targetIdx {
				continue
			}
			rhs += w.Kernel[i][j] * w.MFPT[j]
		}
		if d := math.Abs(w.MFPT[i] - rhs); d > maxRes {
			maxRes = d
		}
	}
	if !isFinite(maxRes) || maxRes > tol {
		return failVerdict(maxRes, tol, fmt.Sprintf("MFPT first-step residual %.3e exceeds %.3e", maxRes, tol))
	}
	return passVerdict(maxRes, tol)
}

func passVerdict(maxRes, tol float64) InvariantVerdict {
	return InvariantVerdict{
		Status:      StatusPass,
		MaxResidual: maxRes,
		Tolerance:   tol,
	}
}

func failVerdict(maxRes, tol float64, msg string) InvariantVerdict {
	return InvariantVerdict{
		Status:      StatusFail,
		MaxResidual: maxRes,
		Tolerance:   tol,
		Message:     msg,
	}
}

func missingVerdict(tol float64, msg string) InvariantVerdict {
	return InvariantVerdict{
		Status:    StatusMissingWitness,
		Tolerance: tol,
		Message:   msg,
	}
}
