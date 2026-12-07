package verify

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

// InvariantStatus is the closed vocabulary of numerical verification outcomes.
type InvariantStatus string

const (
	StatusPass           InvariantStatus = "pass"
	StatusFail           InvariantStatus = "fail"
	StatusSymbolicOnly   InvariantStatus = "symbolic_only"
	StatusMissingWitness InvariantStatus = "missing_witness"
)

// Valid reports whether s is one of the four closed invariant statuses.
func (s InvariantStatus) Valid() bool {
	switch s {
	case StatusPass, StatusFail, StatusSymbolicOnly, StatusMissingWitness:
		return true
	default:
		return false
	}
}

const (
	// WitnessBeginMarker delimits the start of a JSON witness block in stdout.
	WitnessBeginMarker = "MARKOV_WITNESS_BEGIN"
	// WitnessEndMarker delimits the end of a JSON witness block in stdout.
	WitnessEndMarker = "MARKOV_WITNESS_END"
	// DefaultTolerance is the default numerical tolerance when WitnessPayload.Tol <= 0.
	DefaultTolerance = 1e-9
	// DefaultHorizon is the default multi-step horizon when WitnessPayload.Horizon <= 0.
	DefaultHorizon = 3
	// MaxHorizon caps multi-step matrix power loops to bound CPU cost on untrusted witnesses.
	MaxHorizon = 1000
)

// ErrMalformedWitness indicates a witness block was delimited or supplied with invalid JSON.
var ErrMalformedWitness = errors.New("malformed witness payload")

// WitnessPayload carries numerical matrices, distributions, and partitions emitted
// by sandboxed Go code for independent verification.
type WitnessPayload struct {
	Tol                float64     `json:"tol,omitempty"`
	Kernel             [][]float64 `json:"kernel,omitempty"`
	LumpedKernel       [][]float64 `json:"lumped_kernel,omitempty"`
	TracedKernel       [][]float64 `json:"traced_kernel,omitempty"`
	DoubleTracedKernel [][]float64 `json:"double_traced_kernel,omitempty"`
	DirectTracedKernel [][]float64 `json:"direct_traced_kernel,omitempty"`
	Stationary         []float64   `json:"stationary,omitempty"`
	LumpedStationary   []float64   `json:"lumped_stationary,omitempty"`
	Distribution       []float64   `json:"distribution,omitempty"`
	Partition          [][]int     `json:"partition,omitempty"`
	Indicator          [][]float64 `json:"indicator,omitempty"`
	Distributor        [][]float64 `json:"distributor,omitempty"`
	Fundamental        [][]float64 `json:"fundamental,omitempty"`
	TransientSubmatrix [][]float64 `json:"transient_submatrix,omitempty"`
	Horizon            int         `json:"horizon,omitempty"`
	Boolean            *bool       `json:"boolean,omitempty"`
	IsRowStochastic    *bool       `json:"is_row_stochastic,omitempty"`
	Scalar             *float64    `json:"scalar,omitempty"`
	MFPT               []float64   `json:"mfpt,omitempty"`
	Error              string      `json:"error,omitempty"`
	ClaimedInvariants  []string    `json:"claimed_invariants,omitempty"`
}

// EffectiveTol returns w.Tol when positive and finite, otherwise DefaultTolerance.
func (w *WitnessPayload) EffectiveTol() float64 {
	if w == nil || !isFinite(w.Tol) || w.Tol <= 0 {
		return DefaultTolerance
	}
	return w.Tol
}

// EffectiveHorizon returns w.Horizon clamped to [1, MaxHorizon], or DefaultHorizon when <= 0.
func (w *WitnessPayload) EffectiveHorizon() int {
	if w == nil || w.Horizon <= 0 {
		return DefaultHorizon
	}
	if w.Horizon > MaxHorizon {
		return MaxHorizon
	}
	return w.Horizon
}

// InvariantVerdict records the numerical check outcome for a single invariant ID.
type InvariantVerdict struct {
	InvariantID string          `json:"invariant_id"`
	Checker     string          `json:"checker,omitempty"`
	Status      InvariantStatus `json:"status"`
	MaxResidual float64         `json:"max_residual"`
	Tolerance   float64         `json:"tolerance"`
	Message     string          `json:"message,omitempty"`
}

// ParseWitness decodes raw JSON bytes into a WitnessPayload.
func ParseWitness(raw []byte) (*WitnessPayload, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty witness JSON", ErrMalformedWitness)
	}
	var payload WitnessPayload
	if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMalformedWitness, err)
	}
	return &payload, nil
}

// ExtractWitness extracts and decodes the single WitnessPayload delimited by
// MARKOV_WITNESS_BEGIN and MARKOV_WITNESS_END in stdout.
// Returns (nil, false, nil) when neither marker is present, and ErrMalformedWitness
// when markers are unpaired, nested, or repeated.
func ExtractWitness(stdout string) (*WitnessPayload, bool, error) {
	beginIdx := strings.Index(stdout, WitnessBeginMarker)
	if beginIdx < 0 {
		if strings.Contains(stdout, WitnessEndMarker) {
			return nil, true, fmt.Errorf("%w: found %s without %s", ErrMalformedWitness, WitnessEndMarker, WitnessBeginMarker)
		}
		return nil, false, nil
	}

	afterBegin := stdout[beginIdx+len(WitnessBeginMarker):]
	endIdx := strings.Index(afterBegin, WitnessEndMarker)
	if endIdx < 0 {
		return nil, true, fmt.Errorf("%w: missing %s", ErrMalformedWitness, WitnessEndMarker)
	}

	body := afterBegin[:endIdx]
	if strings.Contains(body, WitnessBeginMarker) {
		return nil, true, fmt.Errorf("%w: nested %s inside witness block", ErrMalformedWitness, WitnessBeginMarker)
	}
	afterEnd := afterBegin[endIdx+len(WitnessEndMarker):]
	if strings.Contains(afterEnd, WitnessBeginMarker) || strings.Contains(afterEnd, WitnessEndMarker) {
		return nil, true, fmt.Errorf("%w: multiple witness blocks found in stdout", ErrMalformedWitness)
	}

	payload, err := ParseWitness([]byte(strings.TrimSpace(body)))
	if err != nil {
		return nil, true, err
	}
	return payload, true, nil
}

type checkerFunc func(invariantID string, w *WitnessPayload, tol float64) InvariantVerdict

type checkerEntry struct {
	name string
	fn   checkerFunc
}

var checkerRegistry = map[string]checkerEntry{
	"row_stochasticity":                  {name: "Row_Stochasticity", fn: checkRowStochasticity},
	"distribution_conservation":          {name: "Distribution_Conservation", fn: checkDistributionConservation},
	"simplex_membership":                 {name: "Distribution_Conservation", fn: checkDistributionConservation},
	"mass_conservation":                  {name: "Distribution_Conservation", fn: checkDistributionConservation},
	"left_eigenvector_fixed_point":       {name: "Left_Eigenvector_Fixed_Point", fn: checkLeftEigenvectorFixedPoint},
	"multi_step_invariance":              {name: "Multi_Step_Invariance", fn: checkMultiStepInvariance},
	"collector_distributor_left_inverse": {name: "Collector_Distributor_Left_Inverse", fn: checkCollectorDistributorLeftInverse},
	"left_inverse_identity":              {name: "Collector_Distributor_Left_Inverse", fn: checkCollectorDistributorLeftInverse},
	"strong_lumpability_residual":        {name: "Strong_Lumpability_Residual", fn: checkStrongLumpability},
	"strong_lumpability":                 {name: "Strong_Lumpability_Residual", fn: checkStrongLumpability},
	"residual_equivalence":               {name: "Strong_Lumpability_Residual", fn: checkStrongLumpability},
	"lumpability_guarantee":              {name: "Strong_Lumpability_Residual", fn: checkStrongLumpability},
	"multi_step_commutation":             {name: "Multi_Step_Commutation", fn: checkMultiStepCommutation},
	"stationary_distribution_projection": {name: "Stationary_Distribution_Projection", fn: checkStationaryProjection},
	"tower_law":                          {name: "Tower_Law", fn: checkTowerLaw},
	"fundamental_matrix_identity":        {name: "Fundamental_Matrix_Identity", fn: checkFundamentalMatrixIdentity},
	"two_sided_inverse_identity":         {name: "Fundamental_Matrix_Identity", fn: checkFundamentalMatrixIdentity},
	"absorbing_fundamental_equivalence":  {name: "MFPT_First_Step_Equation", fn: checkMFPTFirstStep},
	"mfpt_first_step_equation":           {name: "MFPT_First_Step_Equation", fn: checkMFPTFirstStep},
}

// Evaluate runs registered numerical checkers for each invariant ID against w.
// When invariantIDs is empty and w carries ClaimedInvariants, w.ClaimedInvariants is evaluated.
// Unregistered invariant IDs return StatusSymbolicOnly and never silently pass.
func Evaluate(invariantIDs []string, w *WitnessPayload) []InvariantVerdict {
	ids := invariantIDs
	if len(ids) == 0 && w != nil && len(w.ClaimedInvariants) > 0 {
		ids = w.ClaimedInvariants
	}
	if len(ids) == 0 {
		return nil
	}

	tol := w.EffectiveTol()
	verdicts := make([]InvariantVerdict, 0, len(ids))
	for _, id := range ids {
		entry, ok := resolveChecker(id)
		if !ok {
			verdicts = append(verdicts, InvariantVerdict{
				InvariantID: id,
				Status:      StatusSymbolicOnly,
				Tolerance:   tol,
				Message:     "no registered numerical checker for invariant",
			})
			continue
		}
		if w == nil {
			verdicts = append(verdicts, InvariantVerdict{
				InvariantID: id,
				Checker:     entry.name,
				Status:      StatusMissingWitness,
				Tolerance:   tol,
				Message:     "witness payload is nil",
			})
			continue
		}
		v := entry.fn(id, w, tol)
		v.InvariantID = id
		v.Checker = entry.name
		verdicts = append(verdicts, v)
	}
	return verdicts
}

func resolveChecker(invariantID string) (checkerEntry, bool) {
	trimmed := strings.TrimSpace(invariantID)
	if trimmed == "" {
		return checkerEntry{}, false
	}
	key := strings.ToLower(trimmed)
	if entry, ok := checkerRegistry[key]; ok {
		return entry, true
	}
	if dot := strings.LastIndexByte(key, '.'); dot >= 0 && dot+1 < len(key) {
		if entry, ok := checkerRegistry[key[dot+1:]]; ok {
			return entry, true
		}
	}
	return checkerEntry{}, false
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
