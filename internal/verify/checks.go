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
		n, err := validateSquareMatrix(c.mat)
		if err != nil {
			return failVerdict(math.Inf(1), tol, fmt.Sprintf("%s: %v", c.label, err))
		}
		for i := 0; i < n; i++ {
			rowSum := 0.0
			for j := 0; j < n; j++ {
				v := c.mat[i][j]
				if v < 0 && -v > maxRes {
					maxRes = -v
				}
				rowSum += v
			}
			if diff := math.Abs(rowSum - 1.0); diff > maxRes {
				maxRes = diff
			}
		}
	}

	if w.Boolean != nil && !*w.Boolean {
		if checked == 0 {
			return passVerdict(0, tol)
		}
		if maxRes > tol {
			return passVerdict(0, tol)
		}
		return failVerdict(maxRes, tol, "witness claimed boolean=false but supplied matrix is row-stochastic")
	}

	if checked == 0 {
		return missingVerdict(tol, "requires at least one of kernel, lumped_kernel, or traced_kernel")
	}
	if maxRes > tol {
		return failVerdict(maxRes, tol, fmt.Sprintf("row stochasticity residual %.3e exceeds tolerance %.3e", maxRes, tol))
	}
	return passVerdict(maxRes, tol)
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
	if maxRes > tol {
		return failVerdict(maxRes, tol, fmt.Sprintf("distribution conservation residual %.3e exceeds tolerance %.3e", maxRes, tol))
	}
	return passVerdict(maxRes, tol)
}

func verifyReducibleWitness(w *WitnessPayload, tol float64) (InvariantVerdict, bool) {
	if len(w.Kernel) == 0 || len(w.Stationary) > 0 || w.Scalar == nil || *w.Scalar < 2 {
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

func checkLeftEigenvectorFixedPoint(_ string, w *WitnessPayload, tol float64) InvariantVerdict {
	if v, handled := verifyReducibleWitness(w, tol); handled {
		return v
	}
	if len(w.Kernel) == 0 || len(w.Stationary) == 0 {
		return missingVerdict(tol, "requires kernel and stationary")
	}
	n, err := validateSquareMatrix(w.Kernel)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("kernel: %v", err))
	}
	if err := validateVector(w.Stationary); err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("stationary: %v", err))
	}
	if len(w.Stationary) != n {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("stationary length %d does not match kernel dimension %d", len(w.Stationary), n))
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
	if len(w.Kernel) == 0 || len(w.Stationary) == 0 {
		return missingVerdict(tol, "requires kernel and stationary")
	}
	n, err := validateSquareMatrix(w.Kernel)
	if err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("kernel: %v", err))
	}
	if err := validateVector(w.Stationary); err != nil {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("stationary: %v", err))
	}
	if len(w.Stationary) != n {
		return failVerdict(math.Inf(1), tol, fmt.Sprintf("stationary length %d does not match kernel dimension %d", len(w.Stationary), n))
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

	hasPartition := len(w.Partition) > 0
	hasLumped := len(w.LumpedKernel) > 0
	if !hasPartition && (len(w.Indicator) == 0 || !hasLumped) {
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

	if hasPartition {
		if _, err := validatePartition(w.Partition, n); err != nil {
			return failVerdict(math.Inf(1), tol, fmt.Sprintf("partition: %v", err))
		}
		if len(w.Partition) != m {
			return failVerdict(math.Inf(1), tol, fmt.Sprintf("partition block count %d does not match indicator columns %d", len(w.Partition), m))
		}
		for _, block := range w.Partition {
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
	}

	if hasLumped {
		lm, err := validateSquareMatrix(w.LumpedKernel)
		if err != nil {
			return failVerdict(math.Inf(1), tol, fmt.Sprintf("lumped_kernel: %v", err))
		}
		if lm != m {
			return failVerdict(math.Inf(1), tol, fmt.Sprintf("lumped_kernel dimension %d does not match block count %d", lm, m))
		}
		vPhat := matMul(V, w.LumpedKernel)
		if commRes := maxAbsDiff(pv, vPhat); commRes > maxRes {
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
		lhs := matMul(pt, V)
		rhs := matMul(V, phatT)
		res := maxAbsDiff(lhs, rhs)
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
	piHatPhat := vecMatMul(piHat, w.LumpedKernel)
	res := l1Diff(piHatPhat, piHat)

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

	preferErgodic := strings.Contains(strings.ToLower(invariantID), "fundamentalmatrix.") &&
		!strings.Contains(strings.ToLower(invariantID), "absorbing")

	useAbsorbing := hasAbsorbing && (!preferErgodic || !hasErgodic)
	if useAbsorbing {
		qDim, err := validateSquareMatrix(w.TransientSubmatrix)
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
					iMinusQ[i][j] = 1.0 - w.TransientSubmatrix[i][j]
				} else {
					iMinusQ[i][j] = -w.TransientSubmatrix[i][j]
				}
			}
		}
		prod := matMul(iMinusQ, w.Fundamental)
		res := maxAbsDiffIdentity(prod)
		if !isFinite(res) || res > tol {
			return failVerdict(res, tol, fmt.Sprintf("||(I - Q)*N - I||_inf = %.3e exceeds tolerance %.3e", res, tol))
		}
		return passVerdict(res, tol)
	}

	if hasErgodic {
		pDim, err := validateSquareMatrix(w.Kernel)
		if err != nil {
			return failVerdict(math.Inf(1), tol, fmt.Sprintf("kernel: %v", err))
		}
		if err := validateVector(w.Stationary); err != nil {
			return failVerdict(math.Inf(1), tol, fmt.Sprintf("stationary: %v", err))
		}
		if pDim != fDim || len(w.Stationary) != pDim {
			return failVerdict(math.Inf(1), tol, fmt.Sprintf("dimension mismatch: kernel=%d, stationary=%d, fundamental=%d", pDim, len(w.Stationary), fDim))
		}
		a := make([][]float64, pDim)
		for i := 0; i < pDim; i++ {
			a[i] = make([]float64, pDim)
			for j := 0; j < pDim; j++ {
				diag := 0.0
				if i == j {
					diag = 1.0
				}
				a[i][j] = diag - w.Kernel[i][j] + w.Stationary[j]
			}
		}
		prod := matMul(a, w.Fundamental)
		res := maxAbsDiffIdentity(prod)
		if !isFinite(res) || res > tol {
			return failVerdict(res, tol, fmt.Sprintf("||(I - P + 1*pi)*Z - I||_inf = %.3e exceeds tolerance %.3e", res, tol))
		}
		return passVerdict(res, tol)
	}

	return missingVerdict(tol, "requires (kernel and stationary) for ergodic Z or transient_submatrix for absorbing N")
}

// ── verdict builders ──────────────────────────────────────────────────────────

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

// ── linear algebra and partition helpers ──────────────────────────────────────

func validateMatrix(m [][]float64) (int, int, error) {
	if len(m) == 0 || len(m[0]) == 0 {
		return 0, 0, fmt.Errorf("empty matrix")
	}
	cols := len(m[0])
	for i, row := range m {
		if len(row) != cols {
			return 0, 0, fmt.Errorf("ragged row %d: len %d, want %d", i, len(row), cols)
		}
		for j, v := range row {
			if !isFinite(v) {
				return 0, 0, fmt.Errorf("non-finite entry at (%d,%d)", i, j)
			}
		}
	}
	return len(m), cols, nil
}

func validateSquareMatrix(m [][]float64) (int, error) {
	r, c, err := validateMatrix(m)
	if err != nil {
		return 0, err
	}
	if r != c {
		return 0, fmt.Errorf("non-square matrix %dx%d", r, c)
	}
	return r, nil
}

func validateVector(v []float64) error {
	if len(v) == 0 {
		return fmt.Errorf("empty vector")
	}
	for i, x := range v {
		if !isFinite(x) {
			return fmt.Errorf("non-finite entry at index %d", i)
		}
	}
	return nil
}

func validatePartition(partition [][]int, expectedN int) (int, error) {
	if len(partition) == 0 {
		return 0, fmt.Errorf("empty partition")
	}
	total := 0
	for bIdx, block := range partition {
		if len(block) == 0 {
			return 0, fmt.Errorf("empty block %d", bIdx)
		}
		total += len(block)
	}
	n := expectedN
	if n <= 0 {
		n = total
	}
	if total != n {
		return 0, fmt.Errorf("partition covers %d entries, want %d states", total, n)
	}
	seen := make([]bool, n)
	for bIdx, block := range partition {
		for _, s := range block {
			if s < 0 || s >= n {
				return 0, fmt.Errorf("block %d contains out-of-range state %d (n=%d)", bIdx, s, n)
			}
			if seen[s] {
				return 0, fmt.Errorf("duplicate state %d in partition", s)
			}
			seen[s] = true
		}
	}
	return n, nil
}

func resolveIndicator(w *WitnessPayload, expectedN int) ([][]float64, bool, error) {
	if len(w.Indicator) > 0 {
		if _, _, err := validateMatrix(w.Indicator); err != nil {
			return nil, true, err
		}
		return w.Indicator, true, nil
	}
	if len(w.Partition) == 0 {
		return nil, false, nil
	}
	n, err := validatePartition(w.Partition, expectedN)
	if err != nil {
		return nil, true, err
	}
	return buildIndicator(w.Partition, n), true, nil
}

func resolveDistributor(w *WitnessPayload, expectedN int) ([][]float64, bool, error) {
	if len(w.Distributor) > 0 {
		if _, _, err := validateMatrix(w.Distributor); err != nil {
			return nil, true, err
		}
		return w.Distributor, true, nil
	}
	if len(w.Partition) == 0 {
		return nil, false, nil
	}
	n, err := validatePartition(w.Partition, expectedN)
	if err != nil {
		return nil, true, err
	}
	return buildUniformDistributor(w.Partition, n), true, nil
}

func buildIndicator(partition [][]int, n int) [][]float64 {
	m := len(partition)
	V := make([][]float64, n)
	for i := 0; i < n; i++ {
		V[i] = make([]float64, m)
	}
	for j, block := range partition {
		for _, s := range block {
			V[s][j] = 1.0
		}
	}
	return V
}

func buildUniformDistributor(partition [][]int, n int) [][]float64 {
	m := len(partition)
	U := make([][]float64, m)
	for j, block := range partition {
		U[j] = make([]float64, n)
		weight := 1.0 / float64(len(block))
		for _, s := range block {
			U[j][s] = weight
		}
	}
	return U
}

func cloneMatrix(a [][]float64) [][]float64 {
	out := make([][]float64, len(a))
	for i := range a {
		out[i] = append([]float64(nil), a[i]...)
	}
	return out
}

func matMul(a, b [][]float64) [][]float64 {
	r := len(a)
	inner := len(a[0])
	c := len(b[0])
	out := make([][]float64, r)
	for i := 0; i < r; i++ {
		out[i] = make([]float64, c)
		for k := 0; k < inner; k++ {
			aik := a[i][k]
			if aik == 0 {
				continue
			}
			for j := 0; j < c; j++ {
				out[i][j] += aik * b[k][j]
			}
		}
	}
	return out
}

func vecMatMul(v []float64, m [][]float64) []float64 {
	cols := len(m[0])
	out := make([]float64, cols)
	for i, vi := range v {
		if vi == 0 {
			continue
		}
		for j := 0; j < cols; j++ {
			out[j] += vi * m[i][j]
		}
	}
	return out
}

func l1Diff(a, b []float64) float64 {
	sum := 0.0
	for i := range a {
		sum += math.Abs(a[i] - b[i])
	}
	return sum
}

func maxAbsDiff(a, b [][]float64) float64 {
	maxVal := 0.0
	for i := range a {
		for j := range a[i] {
			if d := math.Abs(a[i][j] - b[i][j]); d > maxVal {
				maxVal = d
			}
		}
	}
	return maxVal
}

func maxAbsDiffIdentity(a [][]float64) float64 {
	maxVal := 0.0
	for i := range a {
		for j := range a[i] {
			target := 0.0
			if i == j {
				target = 1.0
			}
			if d := math.Abs(a[i][j] - target); d > maxVal {
				maxVal = d
			}
		}
	}
	return maxVal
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

	// Locate target state(s) where m[target] ≈ 0.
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

// countClosedRecurrentClasses computes the number of closed communicating classes
// (strongly connected components with no outgoing edge to another SCC) in P.
func countClosedRecurrentClasses(P [][]float64, n int, tol float64) int {
	reach := make([][]bool, n)
	for i := 0; i < n; i++ {
		reach[i] = make([]bool, n)
		reach[i][i] = true
		queue := []int{i}
		for len(queue) > 0 {
			u := queue[0]
			queue = queue[1:]
			for v := 0; v < n; v++ {
				if !reach[i][v] && P[u][v] > tol {
					reach[i][v] = true
					queue = append(queue, v)
				}
			}
		}
	}
	visited := make([]bool, n)
	closedCount := 0
	for i := 0; i < n; i++ {
		if visited[i] {
			continue
		}
		var scc []int
		inSCC := make([]bool, n)
		for j := 0; j < n; j++ {
			if reach[i][j] && reach[j][i] {
				visited[j] = true
				inSCC[j] = true
				scc = append(scc, j)
			}
		}
		isClosed := true
		for _, u := range scc {
			for v := 0; v < n; v++ {
				if !inSCC[v] && P[u][v] > tol {
					isClosed = false
					break
				}
			}
			if !isClosed {
				break
			}
		}
		if isClosed {
			closedCount++
		}
	}
	return closedCount
}
