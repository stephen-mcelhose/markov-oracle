package leanbench

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strings"
)

// BenchmarkTheorem defines a single Lean 4 proof-simplification task with a
// kernel-verified bloated baseline proof.
type BenchmarkTheorem struct {
	ID            string `json:"id"`
	Split         string `json:"split"` // "train" or "heldout"
	Track         string `json:"track"` // "curriculum" or "rh_sublemma"
	Tier          string `json:"tier"`  // "easy", "medium", "hard"
	TheoremName   string `json:"theorem_name"`
	Signature     string `json:"signature"`
	BaselineCode  string `json:"baseline_code"`
	LineStart     int    `json:"line_start,omitempty"` // 1-indexed inclusive slice for in-place real-file splicing
	LineEnd       int    `json:"line_end,omitempty"`   // 1-indexed inclusive slice for in-place real-file splicing
	RelatedDAGURN string `json:"related_dag_urn,omitempty"`
	Hint          string `json:"hint"`
}

// CalibrationSuite returns the 6 stratified Lean 4.37.0-rc1 core calibration
// theorems (4 Train: C1, C2, R1, R2; 2 Held-Out: C3, R3).
// Every baseline proof is intentionally bloated (redundant rewrites, expanded
// calc chains, duplicated sub-derivations) while remaining 0-sorry and
// kernel-valid in Lean 4.37.0-rc1 core.
func CalibrationSuite() []BenchmarkTheorem {
	return []BenchmarkTheorem{
		{
			ID:          "C1",
			Split:       "train",
			Track:       "curriculum",
			Tier:        "easy",
			TheoremName: "c1_add_mul_distrib_chain",
			Signature:   "theorem c1_add_mul_distrib_chain (a b c : Nat) : (a + b) * c + c * 0 = c * a + c * b",
			BaselineCode: `theorem c1_add_mul_distrib_chain (a b c : Nat) : (a + b) * c + c * 0 = c * a + c * b := by
  have h0 : c * 0 = 0 := by
    induction c with
    | zero => rfl
    | succ k ih => rw [Nat.succ_mul, ih]
  rw [h0]
  have h1 : (a + b) * c + 0 = (a + b) * c := by
    rw [Nat.add_zero]
  rw [h1]
  have h2 : (a + b) * c = a * c + b * c := by
    rw [Nat.add_mul]
  rw [h2]
  have h3 : a * c = c * a := by
    rw [Nat.mul_comm]
  have h4 : b * c = c * b := by
    rw [Nat.mul_comm]
  rw [h3, h4]`,
			RelatedDAGURN: "urn:lean:decl:New.ColengthDvd.of_dvd",
			Hint:          "Compress redundant induction and intermediate have-chains into a compact kernel term.",
		},
		{
			ID:          "C2",
			Split:       "train",
			Track:       "curriculum",
			Tier:        "medium",
			TheoremName: "c2_list_reverse_append_len",
			Signature:   "theorem c2_list_reverse_append_len {α : Type} (xs ys : List α) : (xs ++ ys).reverse.length = ys.length + xs.length",
			BaselineCode: `theorem c2_list_reverse_append_len {α : Type} (xs ys : List α) : (xs ++ ys).reverse.length = ys.length + xs.length := by
  have h1 : (xs ++ ys).reverse = ys.reverse ++ xs.reverse := by
    induction xs with
    | nil =>
      rw [List.nil_append, List.reverse_nil, List.append_nil]
    | cons x tx ih =>
      rw [List.cons_append, List.reverse_cons, ih, List.reverse_cons, List.append_assoc]
  rw [h1]
  have h2 : (ys.reverse ++ xs.reverse).length = ys.reverse.length + xs.reverse.length := by
    rw [List.length_append]
  rw [h2]
  have h3 : ys.reverse.length = ys.length := by
    rw [List.length_reverse]
  have h4 : xs.reverse.length = xs.length := by
    rw [List.length_reverse]
  rw [h3, h4]`,
			RelatedDAGURN: "urn:lean:decl:New.ColengthDvd.trans",
			Hint:          "Eliminate the redundant reverse-append induction by commuting length directly.",
		},
		{
			ID:          "R1",
			Split:       "train",
			Track:       "rh_sublemma",
			Tier:        "medium",
			TheoremName: "r1_weight_sum_bound_step",
			Signature:   "theorem r1_weight_sum_bound_step (a b c d : Nat) (h1 : a ≤ b) (h2 : c ≤ d) : a + c + 0 ≤ d + b",
			BaselineCode: `theorem r1_weight_sum_bound_step (a b c d : Nat) (h1 : a ≤ b) (h2 : c ≤ d) : a + c + 0 ≤ d + b := by
  have hz : a + c + 0 = a + c := by
    rw [Nat.add_zero]
  rw [hz]
  have hstep1 : a + c ≤ b + c := by
    exact Nat.add_le_add_right h1 c
  have hstep2 : b + c ≤ b + d := by
    exact Nat.add_le_add_left h2 b
  have hstep3 : a + c ≤ b + d := by
    exact Nat.le_trans hstep1 hstep2
  have hcomm : b + d = d + b := by
    rw [Nat.add_comm]
  rw [← hcomm]
  exact hstep3`,
			RelatedDAGURN: "urn:lean:decl:toPoly_weylEval",
			Hint:          "This monotone-sum-commute motif recurs in R2 and R3; consider stashing a reusable helper lemma.",
		},
		{
			ID:          "R2",
			Split:       "train",
			Track:       "rh_sublemma",
			Tier:        "hard",
			TheoremName: "r2_double_bound_scale",
			Signature:   "theorem r2_double_bound_scale (a b c d k : Nat) (h1 : a ≤ b) (h2 : c ≤ d) : k * (a + c) ≤ (d + b) * k",
			BaselineCode: `theorem r2_double_bound_scale (a b c d k : Nat) (h1 : a ≤ b) (h2 : c ≤ d) : k * (a + c) ≤ (d + b) * k := by
  have hsum1 : a + c ≤ b + c := Nat.add_le_add_right h1 c
  have hsum2 : b + c ≤ b + d := Nat.add_le_add_left h2 b
  have hsum3 : a + c ≤ b + d := Nat.le_trans hsum1 hsum2
  have hcomm : b + d = d + b := Nat.add_comm b d
  have hsum4 : a + c ≤ d + b := by
    rw [← hcomm]
    exact hsum3
  have hmul1 : k * (a + c) ≤ k * (d + b) := Nat.mul_le_mul_left k hsum4
  have hmulcomm : k * (d + b) = (d + b) * k := Nat.mul_comm k (d + b)
  rw [← hmulcomm]
  exact hmul1`,
			RelatedDAGURN: "urn:lean:decl:New.isCuspKernel_typeKernel",
			Hint:          "Factor the monotone-sum-commute inequality into a clean reusable lemma for scaling bounds.",
		},
		{
			ID:          "C3",
			Split:       "heldout",
			Track:       "curriculum",
			Tier:        "hard",
			TheoremName: "c3_spectral_square_expand",
			Signature:   "theorem c3_spectral_square_expand (a b : Nat) : (a + b) * (a + b) = a * a + 2 * (a * b) + b * b",
			BaselineCode: `theorem c3_spectral_square_expand (a b : Nat) : (a + b) * (a + b) = a * a + 2 * (a * b) + b * b := by
  have h1 : (a + b) * (a + b) = a * (a + b) + b * (a + b) := by
    rw [Nat.add_mul]
  rw [h1]
  have h2 : a * (a + b) = a * a + a * b := by
    rw [Nat.mul_add]
  have h3 : b * (a + b) = b * a + b * b := by
    rw [Nat.mul_add]
  rw [h2, h3]
  have h4 : b * a = a * b := by
    rw [Nat.mul_comm]
  rw [h4]
  have h5 : 2 * (a * b) = a * b + a * b := by
    rw [Nat.two_mul]
  rw [h5]
  have h6 : a * a + a * b + (a * b + b * b) = a * a + (a * b + (a * b + b * b)) := by
    rw [Nat.add_assoc]
  rw [h6]
  have h7 : a * b + (a * b + b * b) = (a * b + a * b) + b * b := by
    rw [Nat.add_assoc]
  rw [h7, ← Nat.add_assoc]`,
			RelatedDAGURN: "urn:lean:decl:New.Space.mem_range_schrodingerCombination",
			Hint:          "Compress the multi-step associativity/distributivity chain without increasing kernel Expr.size.",
		},
		{
			ID:          "R3",
			Split:       "heldout",
			Track:       "rh_sublemma",
			Tier:        "hard",
			TheoremName: "r3_amplitude_cutoff_bound",
			Signature:   "theorem r3_amplitude_cutoff_bound (a b c d e f k : Nat) (h1 : a ≤ b) (h2 : c ≤ d) (h3 : e ≤ f) : k * (a + c + e) ≤ (f + (d + b)) * k",
			BaselineCode: `theorem r3_amplitude_cutoff_bound (a b c d e f k : Nat) (h1 : a ≤ b) (h2 : c ≤ d) (h3 : e ≤ f) : k * (a + c + e) ≤ (f + (d + b)) * k := by
  have s1 : a + c ≤ b + c := Nat.add_le_add_right h1 c
  have s2 : b + c ≤ b + d := Nat.add_le_add_left h2 b
  have s3 : a + c ≤ b + d := Nat.le_trans s1 s2
  have s4 : b + d = d + b := Nat.add_comm b d
  have s5 : a + c ≤ d + b := by
    rw [← s4]
    exact s3
  have t1 : (a + c) + e ≤ (d + b) + e := Nat.add_le_add_right s5 e
  have t2 : (d + b) + e ≤ (d + b) + f := Nat.add_le_add_left h3 (d + b)
  have t3 : (a + c) + e ≤ (d + b) + f := Nat.le_trans t1 t2
  have t4 : (d + b) + f = f + (d + b) := Nat.add_comm (d + b) f
  have t5 : a + c + e ≤ f + (d + b) := by
    rw [← t4]
    exact t3
  have m1 : k * (a + c + e) ≤ k * (f + (d + b)) := Nat.mul_le_mul_left k t5
  have m2 : k * (f + (d + b)) = (f + (d + b)) * k := Nat.mul_comm k (f + (d + b))
  rw [← m2]
  exact m1`,
			RelatedDAGURN: "urn:lean:decl:New.Filling.hasSum_amplitudeSum_of_cutoff",
			Hint:          "Reuse any stashed monotone-sum-commute / scaling helper lemmas from Train to compress this proof.",
		},
	}
}

// SuiteByName returns the named benchmark suite ("core", "mathlib", or a JSON file path).
func SuiteByName(name string) []BenchmarkTheorem {
	if strings.HasSuffix(name, ".json") {
		if ths, err := LoadSuiteFile(name); err == nil && len(ths) > 0 {
			return ths
		}
	}
	if name == "mathlib" {
		return MathlibSuite()
	}
	return CalibrationSuite()
}

// LoadSuiteFile loads a declarative suite JSON manifest into BenchmarkTheorem slices.
func LoadSuiteFile(path string) ([]BenchmarkTheorem, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("leanbench/suite: read %q: %w", path, err)
	}
	var manifest struct {
		SuiteName string `json:"suite_name"`
		Items     []struct {
			ID            string `json:"id"`
			Split         string `json:"split"`
			Track         string `json:"track"`
			Tier          string `json:"tier"`
			Name          string `json:"name"`
			Signature     string `json:"signature"`
			BaselineCode  string `json:"baseline_code"`
			LineStart     int    `json:"line_start"`
			LineEnd       int    `json:"line_end"`
			RelatedDAGURN string `json:"related_dag_urn"`
			Hint          string `json:"hint"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("leanbench/suite: parse %q: %w", path, err)
	}
	ths := make([]BenchmarkTheorem, len(manifest.Items))
	for i, it := range manifest.Items {
		ths[i] = BenchmarkTheorem{
			ID:            it.ID,
			Split:         it.Split,
			Track:         it.Track,
			Tier:          it.Tier,
			TheoremName:   it.Name,
			Signature:     it.Signature,
			BaselineCode:  it.BaselineCode,
			LineStart:     it.LineStart,
			LineEnd:       it.LineEnd,
			RelatedDAGURN: it.RelatedDAGURN,
			Hint:          it.Hint,
		}
	}
	return ths, nil
}

// MathlibSuite returns the 6 Scale-2 Mathlib4 competing sub-theory theorems
// (3 Train: M1, M2, M3; 3 Held-Out: M4, M5, M6) spanning Ordered Real Rings
// and Absolute-Value/Norm bounds. Every baseline uses standard heavy Mathlib
// decision tactics (linarith / nlinarith) that emit large kernel Expr.size terms.
func MathlibSuite() []BenchmarkTheorem {
	return []BenchmarkTheorem{
		{
			ID:          "M1",
			Split:       "train",
			Track:       "ordered_ring",
			Tier:        "easy",
			TheoremName: "m1_real_weighted_nonneg",
			Signature:   "theorem m1_real_weighted_nonneg (a b c d : ℝ) (ha : 0 ≤ a) (hb : 0 ≤ b) (hc : 0 ≤ c) (hd : 0 ≤ d) : 0 ≤ a + b + (c + d)",
			BaselineCode: `import Mathlib.Data.Real.Basic
import Mathlib.Tactic.Linarith

theorem m1_real_weighted_nonneg (a b c d : ℝ) (ha : 0 ≤ a) (hb : 0 ≤ b) (hc : 0 ≤ c) (hd : 0 ≤ d) : 0 ≤ a + b + (c + d) := by
  linarith`,
			RelatedDAGURN: "urn:lean:decl:New.ColengthDvd.of_dvd",
			Hint:          "Replace heavy linarith certificate with targeted Mathlib order lemmas (add_nonneg).",
		},
		{
			ID:          "M2",
			Split:       "train",
			Track:       "ordered_ring",
			Tier:        "medium",
			TheoremName: "m2_real_scaled_sum_le",
			Signature:   "theorem m2_real_scaled_sum_le (a b c d k : ℝ) (hk : 0 ≤ k) (h1 : a ≤ b) (h2 : c ≤ d) : k * (a + c) ≤ (d + b) * k",
			BaselineCode: `import Mathlib.Data.Real.Basic
import Mathlib.Tactic.Linarith

theorem m2_real_scaled_sum_le (a b c d k : ℝ) (hk : 0 ≤ k) (h1 : a ≤ b) (h2 : c ≤ d) : k * (a + c) ≤ (d + b) * k := by
  nlinarith`,
			RelatedDAGURN: "urn:lean:decl:New.isCuspKernel_typeKernel",
			Hint:          "Replace nlinarith with targeted ordered-ring lemmas (add_le_add, add_comm, mul_le_mul_of_nonneg_left, mul_comm) and stash a reusable bridge lemma for M4.",
		},
		{
			ID:          "M3",
			Split:       "train",
			Track:       "norm_abs",
			Tier:        "medium",
			TheoremName: "m3_abs_sum_three_le",
			Signature:   "theorem m3_abs_sum_three_le (x y z : ℝ) : |x + y + z| ≤ |x| + |y| + |z|",
			BaselineCode: `import Mathlib.Data.Real.Basic
import Mathlib.Tactic.Linarith

theorem m3_abs_sum_three_le (x y z : ℝ) : |x + y + z| ≤ |x| + |y| + |z| := by
  linarith [abs_add_le (x + y) z, abs_add_le x y]`,
			RelatedDAGURN: "urn:lean:decl:toPoly_weylEval",
			Hint:          "Eliminate linarith by chaining le_trans, abs_add_le, and add_le_add_right; consider stashing a reusable 3-term triangle inequality lemma for M5.",
		},
		{
			ID:          "M4",
			Split:       "heldout",
			Track:       "ordered_ring",
			Tier:        "hard",
			TheoremName: "m4_real_amplitude_cutoff_le",
			Signature:   "theorem m4_real_amplitude_cutoff_le (a b c d e f k : ℝ) (hk : 0 ≤ k) (h1 : a ≤ b) (h2 : c ≤ d) (h3 : e ≤ f) : k * (a + c + e) ≤ (f + (d + b)) * k",
			BaselineCode: `import Mathlib.Data.Real.Basic
import Mathlib.Tactic.Linarith

theorem m4_real_amplitude_cutoff_le (a b c d e f k : ℝ) (hk : 0 ≤ k) (h1 : a ≤ b) (h2 : c ≤ d) (h3 : e ≤ f) : k * (a + c + e) ≤ (f + (d + b)) * k := by
  nlinarith`,
			RelatedDAGURN: "urn:lean:decl:New.Filling.hasSum_amplitudeSum_of_cutoff",
			Hint:          "Avoid nlinarith; compose targeted ordered-ring lemmas or stashed Train bridge lemmas.",
		},
		{
			ID:          "M5",
			Split:       "heldout",
			Track:       "norm_abs",
			Tier:        "hard",
			TheoremName: "m5_abs_weighted_three_le",
			Signature:   "theorem m5_abs_weighted_three_le (x y z c : ℝ) (hc : 0 ≤ c) : |c * (x + y + z)| ≤ c * (|x| + |y| + |z|)",
			BaselineCode: `import Mathlib.Data.Real.Basic
import Mathlib.Tactic.Linarith

theorem m5_abs_weighted_three_le (x y z c : ℝ) (hc : 0 ≤ c) : |c * (x + y + z)| ≤ c * (|x| + |y| + |z|) := by
  rw [abs_mul, abs_of_nonneg hc]
  nlinarith [abs_add_le (x + y) z, abs_add_le x y]`,
			RelatedDAGURN: "urn:lean:decl:New.Space.mem_range_schrodingerCombination",
			Hint:          "Avoid nlinarith; combine abs_mul, abs_of_nonneg, mul_le_mul_of_nonneg_left, and any stashed 3-term triangle lemma from Train.",
		},
		{
			ID:          "M6",
			Split:       "heldout",
			Track:       "ordered_ring",
			Tier:        "hard",
			TheoremName: "m6_real_sq_sum_ge_two_mul",
			Signature:   "theorem m6_real_sq_sum_ge_two_mul (x y : ℝ) : 2 * (x * y) ≤ x * x + y * y",
			BaselineCode: `import Mathlib.Data.Real.Basic
import Mathlib.Tactic.Linarith

theorem m6_real_sq_sum_ge_two_mul (x y : ℝ) : 2 * (x * y) ≤ x * x + y * y := by
  nlinarith [sq_nonneg (x - y)]`,
			RelatedDAGURN: "urn:lean:decl:New.ColengthDvd.trans",
			Hint:          "Replace nlinarith with a direct algebraic proof from mul_self_nonneg (x - y) or two_mul_le_add_sq.",
		},
	}
}

// BootstrapCI computes the sample mean and percentile 95% bootstrap confidence
// interval [lo, hi] using a deterministic PRNG seed.
func BootstrapCI(samples []float64, iters int, seed int64) (mean, lo, hi float64) {
	n := len(samples)
	if n == 0 {
		return 0, 0, 0
	}
	var sum float64
	for _, v := range samples {
		sum += v
	}
	mean = sum / float64(n)
	if n == 1 || iters <= 0 {
		return mean, mean, mean
	}
	rng := rand.New(rand.NewSource(seed))
	means := make([]float64, iters)
	for i := 0; i < iters; i++ {
		var s float64
		for j := 0; j < n; j++ {
			s += samples[rng.Intn(n)]
		}
		means[i] = s / float64(n)
	}
	sort.Float64s(means)
	loIdx := int(math.Floor(0.025 * float64(iters)))
	hiIdx := int(math.Ceil(0.975*float64(iters))) - 1
	if loIdx < 0 {
		loIdx = 0
	}
	if hiIdx >= iters {
		hiIdx = iters - 1
	}
	return mean, means[loIdx], means[hiIdx]
}
