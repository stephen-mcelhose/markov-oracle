package verify

import (
	"fmt"
	"math"
)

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
