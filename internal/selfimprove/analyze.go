package selfimprove

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/stephen-mcelhose/markov"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov/infer"
	"github.com/stephen-mcelhose/markov/solve"
	"gonum.org/v1/gonum/mat"
)

var reValidMarkovURN = regexp.MustCompile(`^urn:markov:[A-Za-z0-9:._/-]+$`)

// IsValidMarkovURN reports whether raw strictly matches the canonical urn:markov:* syntax
// with no Cypher metacharacters, whitespace, or quotes.
func IsValidMarkovURN(raw string) bool {
	return reValidMarkovURN.MatchString(raw)
}

// AnalyzeTrajectories models observed tool calls and touched canonical entity URNs
// as validated github.com/stephen-mcelhose/markov kernels via infer.Estimator,
// computes baseline Mean First-Passage Time via solve.MFPTToTarget, and ranks
// shortcut perturbations via solve.MFPTDelta.
func AnalyzeTrajectories(trajectories []provenance.SessionTrajectory, targetState string, topK int) (*OptimizationReport, error) {
	opts := DefaultAnalyzeOptions()
	if strings.TrimSpace(targetState) != "" {
		opts.TargetState = targetState
	}
	if topK > 0 {
		opts.TopK = topK
	}
	return AnalyzeTrajectoriesWithOptions(trajectories, opts)
}

// AnalyzeTrajectoriesWithOptions runs stochastic trajectory analysis with explicit
// sample-size, statistical confidence, regularization, and sparsity guardrails.
func AnalyzeTrajectoriesWithOptions(trajectories []provenance.SessionTrajectory, opts AnalyzeOptions) (*OptimizationReport, error) {
	opts = normalizeAnalyzeOptions(opts)
	report := newOptimizationReport(len(trajectories), opts)

	obs := collectTrajectoryObservations(trajectories, opts.TargetState)
	if obs.invalidURNCount > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"Ignored %d non-canonical or unsafe entity identifier(s) outside urn:markov:* namespace.",
			obs.invalidURNCount,
		))
	}
	report.TotalTransitions = len(obs.transitions)
	report.States = obs.states

	if len(obs.transitions) == 0 {
		report.Warnings = append(report.Warnings, "No transitions recorded in history.")
		return report, nil
	}

	kernel, err := buildSmoothedAbsorbingKernel(obs.states, obs.transitions, obs.targetIdx, opts.DirichletPrior)
	if err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("Unable to build valid Markov kernel: %v", err))
		return report, nil
	}

	mfptVec, err := solve.MFPTToTarget(kernel, obs.targetIdx, solverTol)
	if err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("MFPT solve failed (target may be unreachable): %v", err))
		return report, nil
	}
	if !isFinite(mfptVec[obs.startIdx]) {
		report.Warnings = append(report.Warnings, "MFPT solve produced non-finite baseline value.")
		return report, nil
	}

	report.BaselineMFPT = mfptVec[obs.startIdx]
	if h := meanTransientRowEntropy(kernel, obs.targetIdx); isFinite(h) {
		report.EntropyRateBits = h
	}
	report.WorkflowGuidance = computeWorkflowGuidance(kernel, obs.states, obs.targetIdx)

	if !report.PrematureOptProtected {
		suggestions, pruneSuggestions, filteredCount, entWarnings := computeEntitySuggestions(obs.entitySequences, opts)
		report.Warnings = append(report.Warnings, entWarnings...)
		report.Suggestions = suggestions
		report.PruneSuggestions = pruneSuggestions
		report.FilteredCandidates = filteredCount
	}

	report.RankedImprovements, report.DominantStrategy, report.StrategyBreakdown = assembleAllImprovements(
		trajectories,
		report.WorkflowGuidance,
		report.Suggestions,
		report.BaselineMFPT,
		opts.TopK,
	)
	return report, nil
}

func normalizeAnalyzeOptions(opts AnalyzeOptions) AnalyzeOptions {
	if strings.TrimSpace(opts.TargetState) == "" {
		opts.TargetState = DefaultTargetState
	}
	if opts.TopK <= 0 {
		opts.TopK = 5
	}
	if opts.MinTrajectories <= 0 {
		opts.MinTrajectories = MinTrajectoriesThreshold
	}
	if opts.DirichletPrior <= 0 {
		opts.DirichletPrior = dirichletPrior
	}
	if opts.MaxShortcutsPerNode <= 0 {
		opts.MaxShortcutsPerNode = 2
	}
	return opts
}

func newOptimizationReport(trajectoryCount int, opts AnalyzeOptions) *OptimizationReport {
	report := &OptimizationReport{
		TrajectoryCount:  trajectoryCount,
		MinTrajectories:  opts.MinTrajectories,
		TargetState:      opts.TargetState,
		Suggestions:      []GraphReorganizationSuggestion{},
		WorkflowGuidance: []WorkflowGuidance{},
	}
	if trajectoryCount < opts.MinTrajectories {
		report.PrematureOptProtected = true
		report.InsufficientSampleSize = true
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"Sample size (%d trajectories) is below threshold (%d) to prevent premature optimization; mutation suggestions suppressed.",
			trajectoryCount, opts.MinTrajectories,
		))
	}
	return report
}

type trajectoryObservations struct {
	states          []string
	startIdx        int
	targetIdx       int
	transitions     [][2]int
	entitySequences [][]string
	invalidURNCount int
}

func collectTrajectoryObservations(trajectories []provenance.SessionTrajectory, targetState string) trajectoryObservations {
	stateToID := make(map[string]int)
	var idToState []string
	intern := func(s string) int {
		if id, ok := stateToID[s]; ok {
			return id
		}
		id := len(idToState)
		stateToID[s] = id
		idToState = append(idToState, s)
		return id
	}

	startIdx := intern("start")
	targetIdx := intern(targetState)

	var transitions [][2]int
	var entitySequences [][]string
	invalidURNCount := 0

	for _, traj := range trajectories {
		if len(traj.Calls) == 0 {
			continue
		}
		prev := startIdx
		var entitySeq []string

		for _, call := range traj.Calls {
			curr := intern(canonicalCallState(call))
			transitions = append(transitions, [2]int{prev, curr})
			prev = curr

			for _, u := range call.TouchedURNs {
				trimmed := strings.TrimSpace(u)
				if trimmed == "" {
					continue
				}
				if !IsValidMarkovURN(trimmed) {
					invalidURNCount++
					continue
				}
				if len(entitySeq) == 0 || entitySeq[len(entitySeq)-1] != trimmed {
					entitySeq = append(entitySeq, trimmed)
				}
			}
		}

		if traj.Success {
			if prev != targetIdx {
				transitions = append(transitions, [2]int{prev, targetIdx})
			}
			if len(entitySeq) > 0 {
				entitySeq = append(entitySeq, entityGoalState)
				entitySequences = append(entitySequences, entitySeq)
			}
		} else if prev != targetIdx {
			failIdx := intern(failedState)
			if prev != failIdx {
				transitions = append(transitions, [2]int{prev, failIdx})
			}
		}
	}

	return trajectoryObservations{
		states:          idToState,
		startIdx:        startIdx,
		targetIdx:       targetIdx,
		transitions:     transitions,
		entitySequences: entitySequences,
		invalidURNCount: invalidURNCount,
	}
}

func buildSmoothedAbsorbingKernel(states []string, transitions [][2]int, targetIdx int, prior float64) (*markov.Kernel, error) {
	n := len(states)
	est, err := infer.NewEstimator(n, states, prior, 0)
	if err != nil {
		return nil, err
	}
	for _, tr := range transitions {
		if tr[0] == targetIdx {
			continue
		}
		if err := est.Observe(tr[0], tr[1]); err != nil {
			return nil, err
		}
	}

	smoothed, err := est.Kernel(solverTol)
	if err != nil {
		return nil, err
	}

	// Pin the absorbing target state row to exact self-loop e_target^T.
	P := mat.DenseCopyOf(smoothed.P)
	for j := 0; j < n; j++ {
		if j == targetIdx {
			P.Set(targetIdx, j, 1.0)
		} else {
			P.Set(targetIdx, j, 0.0)
		}
	}
	return markov.NewKernel(P, states)
}

func meanTransientRowEntropy(k *markov.Kernel, targetIdx int) float64 {
	n := k.NumStates()
	if n <= 1 {
		return 0
	}
	totalH := 0.0
	count := 0
	for i := 0; i < n; i++ {
		if i == targetIdx {
			continue
		}
		row := k.P.RawRowView(i)
		rowH := 0.0
		for _, p := range row {
			if p > 1e-12 {
				rowH -= p * math.Log2(p)
			}
		}
		totalH += rowH
		count++
	}
	if count == 0 {
		return 0
	}
	return totalH / float64(count)
}

func computeWorkflowGuidance(k *markov.Kernel, states []string, targetIdx int) []WorkflowGuidance {
	type candidate struct {
		from  string
		to    string
		delta float64
	}
	var cands []candidate
	n := len(states)
	for i := 0; i < n; i++ {
		if i == targetIdx || states[i] == "start" {
			continue
		}
		for j := 0; j < n; j++ {
			if i == j || states[j] == "start" || states[j] == failedState {
				continue
			}
			delta, err := solve.MFPTDelta(k, i, j, targetIdx, perturbationDelta, solverTol)
			if err != nil || !isFinite(delta) || delta >= -1e-6 {
				continue
			}
			cands = append(cands, candidate{from: states[i], to: states[j], delta: delta})
		}
	}

	sort.Slice(cands, func(a, b int) bool {
		if cands[a].delta != cands[b].delta {
			return cands[a].delta < cands[b].delta
		}
		if cands[a].from != cands[b].from {
			return cands[a].from < cands[b].from
		}
		return cands[a].to < cands[b].to
	})
	if len(cands) > 5 {
		cands = cands[:5]
	}

	out := make([]WorkflowGuidance, 0, len(cands))
	for _, c := range cands {
		out = append(out, WorkflowGuidance{
			Stage:     c.from,
			Guidance:  fmt.Sprintf("Increasing transition mass from %s toward %s reduces expected steps to %s.", c.from, c.to, states[targetIdx]),
			Impact:    fmt.Sprintf("solve.MFPTDelta(delta=%.2f) = %.4f steps", perturbationDelta, c.delta),
			MFPTDelta: c.delta,
		})
	}
	return out
}

func canonicalCallState(call provenance.ToolCallRecord) string {
	if call.ToolName == "run_markov_go" {
		if call.Status == provenance.StatusVerified {
			return DefaultTargetState
		}
		if call.Status == provenance.StatusError {
			return "run:error"
		}
		return "run:executed"
	}
	if call.ToolName == "traverse_math_graph" {
		if call.Intent != "" {
			return fmt.Sprintf("traverse:%s", call.Intent)
		}
		return "traverse:discover"
	}
	if call.ToolName == "check_invariants" {
		return "check_invariants"
	}
	if call.ToolName != "" {
		return call.ToolName
	}
	return "step"
}
