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

// ExistingShortcut describes an optimizer-managed [:SEE_ALSO] edge already
// present in the knowledge graph so decayed shortcuts can be proposed for pruning.
type ExistingShortcut struct {
	FromEntity string  `json:"from_entity"`
	ToEntity   string  `json:"to_entity"`
	Weight     float64 `json:"weight"`
}

// AnalyzeOptions configures sample-size gates, statistical confidence bounds,
// Dirichlet regularization, and graph sparsity budgets for AnalyzeTrajectoriesWithOptions.
type AnalyzeOptions struct {
	TargetState         string
	TopK                int
	MinTrajectories     int
	DirichletPrior      float64
	MinMFPTDelta        float64
	MaxRelVariance      float64
	MaxShortcutsPerNode int
	ExistingShortcuts   []ExistingShortcut
	// URNPattern optionally overrides the allowed entity URN regex (default: urn:markov:*).
	URNPattern *regexp.Regexp
	// EnableBackboneHeuristic incorporates reduce.Trace backbone-spoke diagnostics
	// (error spoke traps -> suggest_tool, backbone fragmentation -> suggest_graph,
	// discovery traps -> suggest_workflow) into RankedImprovements and DominantStrategy.
	EnableBackboneHeuristic bool
	// BackboneStates optionally overrides DefaultSkillBenchBackboneStates when
	// EnableBackboneHeuristic is true.
	BackboneStates []string
}

// DefaultAnalyzeOptions returns the baseline options used by AnalyzeTrajectories.
func DefaultAnalyzeOptions() AnalyzeOptions {
	return AnalyzeOptions{
		TargetState:         DefaultTargetState,
		TopK:                5,
		MinTrajectories:     MinTrajectoriesThreshold,
		DirichletPrior:      dirichletPrior,
		MinMFPTDelta:        1e-6,
		MaxRelVariance:      0, // disabled unless positive
		MaxShortcutsPerNode: 2,
	}
}

// StrictAnalyzeOptions returns production guardrails matching Issue 0001:
// N_min >= 10 distinct trajectories, minimum MFPT delta, jackknife relative
// variance tolerance, and per-node shortcut budget.
func StrictAnalyzeOptions() AnalyzeOptions {
	return AnalyzeOptions{
		TargetState:         DefaultTargetState,
		TopK:                5,
		MinTrajectories:     StrictMinTrajectoriesThreshold,
		DirichletPrior:      dirichletPrior,
		MinMFPTDelta:        0.02,
		MaxRelVariance:      0.50,
		MaxShortcutsPerNode: 2,
	}
}

// ImprovementStrategy classifies the category of an optimization recommendation.
type ImprovementStrategy string

const (
	// StrategySuggestTool proposes new or modified tools to eliminate repeated failure modes.
	StrategySuggestTool ImprovementStrategy = "suggest_tool"
	// StrategySuggestPrompt proposes system prompt or instruction refinements to prevent syntax/API errors.
	StrategySuggestPrompt ImprovementStrategy = "suggest_prompt"
	// StrategySuggestWorkflow proposes tool call sequence reordering backed by tool-stage MFPT perturbations.
	StrategySuggestWorkflow ImprovementStrategy = "suggest_workflow"
	// StrategySuggestGraph proposes Relate knowledge graph shortcut edges backed by entity MFPT perturbations.
	StrategySuggestGraph ImprovementStrategy = "suggest_graph"
)

// ScoredImprovement represents a ranked recommendation across any of the 4 improvement strategies.
type ScoredImprovement struct {
	Strategy       ImprovementStrategy `json:"strategy"`
	Title          string              `json:"title"`
	Target         string              `json:"target"`
	Score          float64             `json:"score"` // Normalized impact score in [0.0, 1.0]
	ExpectedImpact string              `json:"expected_impact"`
	MFPTDelta      float64             `json:"mfpt_delta,omitempty"`
	Rationale      string              `json:"rationale"`
	Details        map[string]any      `json:"details,omitempty"`
}

// GraphReorganizationSuggestion describes a proposed parameterized modification
// to the Relate knowledge graph backed by markov/solve.MFPTDelta.
type GraphReorganizationSuggestion struct {
	FromEntity       string         `json:"from_entity"`
	ToEntity         string         `json:"to_entity"`
	ProposedEdge     string         `json:"proposed_edge"`
	Cypher           string         `json:"cypher"`
	Params           map[string]any `json:"params"`
	BaselineMFPT     float64        `json:"baseline_mfpt"`
	ProjectedMFPT    float64        `json:"projected_mfpt"`
	MFPTDelta        float64        `json:"mfpt_delta"`
	RelativeVariance float64        `json:"relative_variance,omitempty"`
	SupportCount     int            `json:"support_count,omitempty"`
	Rationale        string         `json:"rationale"`
}

// WorkflowGuidance describes workflow and prompt-level optimizations derived
// from solve.MFPTDelta perturbations on the tool-stage Markov kernel.
type WorkflowGuidance struct {
	Stage     string  `json:"stage"`
	Guidance  string  `json:"guidance"`
	Impact    string  `json:"impact"`
	MFPTDelta float64 `json:"mfpt_delta,omitempty"`
}

// OptimizationReport aggregates stochastic analysis and suggested graph restructuring.
type OptimizationReport struct {
	TrajectoryCount        int                             `json:"trajectory_count"`
	MinTrajectories        int                             `json:"min_trajectories"`
	TotalTransitions       int                             `json:"total_transitions"`
	States                 []string                        `json:"states"`
	TargetState            string                          `json:"target_state"`
	BaselineMFPT           float64                         `json:"baseline_mfpt"`
	EntropyRateBits        float64                         `json:"entropy_rate_bits"`
	Suggestions            []GraphReorganizationSuggestion `json:"suggestions"`
	PruneSuggestions       []GraphReorganizationSuggestion `json:"prune_suggestions,omitempty"`
	WorkflowGuidance       []WorkflowGuidance              `json:"workflow_guidance,omitempty"`
	RankedImprovements     []ScoredImprovement             `json:"ranked_improvements,omitempty"`
	DominantStrategy       ImprovementStrategy             `json:"dominant_strategy,omitempty"`
	StrategyBreakdown      map[string]int                  `json:"strategy_breakdown,omitempty"`
	PrematureOptProtected  bool                            `json:"premature_opt_protected"`
	InsufficientSampleSize bool                            `json:"insufficient_sample_size"`
	FilteredCandidates     int                             `json:"filtered_candidates,omitempty"`
	Warnings               []string                        `json:"warnings,omitempty"`
}

const (
	// DefaultTargetState is the absorbing goal state indicating verified execution.
	DefaultTargetState = "run:verified"
	// failedState models sessions that terminate without reaching DefaultTargetState.
	failedState = "run:incomplete"
	// entityGoalState is the absorbing goal state in the entity transition kernel.
	entityGoalState = "goal:verified"
	// MinTrajectoriesThreshold is the minimum sample threshold for baseline AnalyzeTrajectories.
	MinTrajectoriesThreshold = 3
	// StrictMinTrajectoriesThreshold enforces N_min >= 10 distinct sessions before mutating the graph.
	StrictMinTrajectoriesThreshold = 10

	dirichletPrior    = 0.05
	perturbationDelta = 0.25
	solverTol         = 1e-9
)

var (
	reValidMarkovURN = regexp.MustCompile(`^urn:markov:[A-Za-z0-9:._/-]+$`)
	// SkillBenchURNPattern matches canonical SkillBench entity URNs (skill, step, file, task)
	// with no Cypher metacharacters, whitespace, or quotes.
	SkillBenchURNPattern = regexp.MustCompile(`^urn:skillbench:[A-Za-z0-9:._/-]+$`)
)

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

	report := &OptimizationReport{
		TrajectoryCount:  len(trajectories),
		MinTrajectories:  opts.MinTrajectories,
		TargetState:      opts.TargetState,
		Suggestions:      []GraphReorganizationSuggestion{},
		WorkflowGuidance: []WorkflowGuidance{},
	}

	if len(trajectories) < opts.MinTrajectories {
		report.PrematureOptProtected = true
		report.InsufficientSampleSize = true
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"Sample size (%d trajectories) is below threshold (%d) to prevent premature optimization; mutation suggestions suppressed.",
			len(trajectories), opts.MinTrajectories,
		))
	}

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
	targetIdx := intern(opts.TargetState)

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
			currState := canonicalCallState(call)
			curr := intern(currState)
			transitions = append(transitions, [2]int{prev, curr})
			prev = curr

			for _, u := range call.TouchedURNs {
				trimmed := strings.TrimSpace(u)
				if trimmed == "" {
					continue
				}
				if !matchesAllowedURN(trimmed, opts.URNPattern) {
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

	if invalidURNCount > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"Ignored %d non-canonical or unsafe entity identifier(s) outside urn:markov:* namespace.",
			invalidURNCount,
		))
	}

	report.TotalTransitions = len(transitions)
	report.States = idToState

	if len(transitions) == 0 {
		report.Warnings = append(report.Warnings, "No transitions recorded in history.")
		return report, nil
	}

	kernel, err := buildSmoothedAbsorbingKernel(idToState, transitions, targetIdx, opts.DirichletPrior)
	if err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("Unable to build valid Markov kernel: %v", err))
		return report, nil
	}

	mfptVec, err := solve.MFPTToTarget(kernel, targetIdx, solverTol)
	if err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("MFPT solve failed (target may be unreachable): %v", err))
		return report, nil
	}

	report.BaselineMFPT = mfptVec[startIdx]
	report.EntropyRateBits = meanTransientRowEntropy(kernel, targetIdx)

	// Rank workflow perturbations using markov/solve.MFPTDelta on the tool-stage kernel.
	report.WorkflowGuidance = computeWorkflowGuidance(kernel, idToState, targetIdx)

	// Guard against premature optimization: return diagnostics only below threshold.
	if !report.PrematureOptProtected {
		// Build entity-level transition kernel and compute guarded solve.MFPTDelta savings.
		suggestions, pruneSuggestions, filteredCount, entWarnings := computeEntitySuggestions(entitySequences, opts)
		report.Warnings = append(report.Warnings, entWarnings...)
		report.Suggestions = suggestions
		report.PruneSuggestions = pruneSuggestions
		report.FilteredCandidates = filteredCount
	}

	var extraImprovements []ScoredImprovement
	if opts.EnableBackboneHeuristic {
		if bb, bbErr := AnalyzeBackboneSpoke(trajectories, opts.BackboneStates); bbErr == nil {
			extraImprovements = RecommendStrategiesFromBackbone(bb)
		}
	}

	// Assemble and score recommendations across all 4 improvement strategies:
	// 1. Suggest a tool (failure/retry clusters + reduce.Trace error spoke traps)
	// 2. Suggest prompt change (syntax/policy slips)
	// 3. Suggest a workflow change (solve.MFPTDelta on tool kernel + discovery traps)
	// 4. Suggest a graph change (solve.MFPTDelta on Relate entity kernel + backbone contraction)
	report.RankedImprovements, report.DominantStrategy, report.StrategyBreakdown = assembleAllImprovements(
		trajectories,
		report.WorkflowGuidance,
		report.Suggestions,
		extraImprovements,
		report.BaselineMFPT,
		opts.TopK,
	)

	return report, nil
}

// IsValidMarkovURN reports whether raw strictly matches the canonical urn:markov:* syntax
// with no Cypher metacharacters, whitespace, or quotes.
func IsValidMarkovURN(raw string) bool {
	return reValidMarkovURN.MatchString(raw)
}

func matchesAllowedURN(raw string, pattern *regexp.Regexp) bool {
	if pattern == nil {
		pattern = reValidMarkovURN
	}
	return pattern.MatchString(raw)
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
			cands = append(cands, candidate{
				from:  states[i],
				to:    states[j],
				delta: delta,
			})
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

func computeEntitySuggestions(entitySequences [][]string, opts AnalyzeOptions) ([]GraphReorganizationSuggestion, []GraphReorganizationSuggestion, int, []string) {
	if len(entitySequences) == 0 {
		return []GraphReorganizationSuggestion{}, nil, 0, nil
	}

	entToID := make(map[string]int)
	var idToEnt []string
	intern := func(s string) int {
		if id, ok := entToID[s]; ok {
			return id
		}
		id := len(idToEnt)
		entToID[s] = id
		idToEnt = append(idToEnt, s)
		return id
	}

	goalIdx := intern(entityGoalState)
	var transitions [][2]int
	pairCounts := make(map[[2]int]int)
	observedPairs := make(map[[2]string]int)

	for _, seq := range entitySequences {
		for i := 0; i+1 < len(seq); i++ {
			from := intern(seq[i])
			to := intern(seq[i+1])
			transitions = append(transitions, [2]int{from, to})
		}
		for i := 0; i < len(seq); i++ {
			from := intern(seq[i])
			if from == goalIdx {
				continue
			}
			for j := i + 1; j < len(seq); j++ {
				to := intern(seq[j])
				if to == goalIdx || from == to {
					continue
				}
				pairCounts[[2]int{from, to}]++
				observedPairs[[2]string{seq[i], seq[j]}]++
			}
		}
	}

	// Build pruning proposals for previously added shortcuts whose utility decayed.
	var pruneOut []GraphReorganizationSuggestion
	existingSet := make(map[[2]string]bool, len(opts.ExistingShortcuts))
	for _, ex := range opts.ExistingShortcuts {
		if !matchesAllowedURN(ex.FromEntity, opts.URNPattern) || !matchesAllowedURN(ex.ToEntity, opts.URNPattern) {
			continue
		}
		existingSet[[2]string{ex.FromEntity, ex.ToEntity}] = true
		if observedPairs[[2]string{ex.FromEntity, ex.ToEntity}] == 0 {
			cypher, params, rationale := generatePruneCypher(ex.FromEntity, ex.ToEntity)
			pruneOut = append(pruneOut, GraphReorganizationSuggestion{
				FromEntity:   ex.FromEntity,
				ToEntity:     ex.ToEntity,
				ProposedEdge: "PRUNE_SEE_ALSO",
				Cypher:       cypher,
				Params:       params,
				Rationale:    rationale,
			})
		}
	}

	if len(pairCounts) == 0 {
		return []GraphReorganizationSuggestion{}, pruneOut, 0, nil
	}

	entKernel, err := buildSmoothedAbsorbingKernel(idToEnt, transitions, goalIdx, opts.DirichletPrior)
	if err != nil {
		return []GraphReorganizationSuggestion{}, pruneOut, 0, []string{fmt.Sprintf("entity kernel construction failed: %v", err)}
	}
	entMFPT, err := solve.MFPTToTarget(entKernel, goalIdx, solverTol)
	if err != nil {
		return []GraphReorganizationSuggestion{}, pruneOut, 0, []string{fmt.Sprintf("entity MFPT solve failed: %v", err)}
	}

	// Optional leave-one-out jackknife kernels for relative variance estimation.
	var looKernels []*markov.Kernel
	if opts.MaxRelVariance > 0 && len(entitySequences) >= 3 {
		looKernels = buildLeaveOneOutKernels(idToEnt, entToID, entitySequences, goalIdx, opts.DirichletPrior)
	}

	type ranked struct {
		from      string
		to        string
		baseMFPT  float64
		savings   float64
		relVar    float64
		count     int
		projected float64
	}
	var items []ranked
	filteredCount := 0

	for pair, count := range pairCounts {
		fromIdx, toIdx := pair[0], pair[1]
		fromURN, toURN := idToEnt[fromIdx], idToEnt[toIdx]
		if existingSet[[2]string{fromURN, toURN}] {
			continue
		}

		delta, dErr := solve.MFPTDelta(entKernel, fromIdx, toIdx, goalIdx, perturbationDelta, solverTol)
		if dErr != nil || !isFinite(delta) {
			continue
		}
		// Negative delta indicates MFPT reduction (savings = -delta).
		savings := -delta
		if savings <= 0 || savings < opts.MinMFPTDelta {
			if savings > 0 {
				filteredCount++
			}
			continue
		}

		relVar := 0.0
		if len(looKernels) >= 3 {
			relVar = computeJackknifeRelStd(looKernels, fromIdx, toIdx, goalIdx)
			if relVar > opts.MaxRelVariance {
				filteredCount++
				continue
			}
		}

		base := entMFPT[fromIdx]
		items = append(items, ranked{
			from:      fromURN,
			to:        toURN,
			baseMFPT:  base,
			savings:   savings,
			relVar:    relVar,
			count:     count,
			projected: math.Max(0, base-savings),
		})
	}

	sort.Slice(items, func(a, b int) bool {
		if items[a].savings != items[b].savings {
			return items[a].savings > items[b].savings
		}
		if items[a].from != items[b].from {
			return items[a].from < items[b].from
		}
		return items[a].to < items[b].to
	})

	// Enforce per-node out-degree budget and prevent trivial 2-cycles.
	outDegree := make(map[string]int)
	acceptedPairs := make(map[[2]string]bool)
	out := make([]GraphReorganizationSuggestion, 0, opts.TopK)

	for _, it := range items {
		if len(out) >= opts.TopK {
			break
		}
		// Prune generic constructor hub-star spam (every chain calls NewKernel).
		if it.to == "urn:markov:sym:markov.NewKernel" {
			filteredCount++
			continue
		}
		if outDegree[it.from] >= opts.MaxShortcutsPerNode {
			filteredCount++
			continue
		}
		if acceptedPairs[[2]string{it.to, it.from}] {
			filteredCount++
			continue
		}

		outDegree[it.from]++
		acceptedPairs[[2]string{it.from, it.to}] = true

		cypher, params, rationale := generateParameterizedEntityCypher(it.from, it.to, it.count)
		out = append(out, GraphReorganizationSuggestion{
			FromEntity:       it.from,
			ToEntity:         it.to,
			ProposedEdge:     "SEE_ALSO",
			Cypher:           cypher,
			Params:           params,
			BaselineMFPT:     it.baseMFPT,
			ProjectedMFPT:    it.projected,
			MFPTDelta:        it.savings,
			RelativeVariance: it.relVar,
			SupportCount:     it.count,
			Rationale:        rationale,
		})
	}

	var warnings []string
	if filteredCount > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"Filtered %d candidate shortcut(s) via MFPT significance, variance, or per-node sparsity guardrails.",
			filteredCount,
		))
	}

	return out, pruneOut, filteredCount, warnings
}

func buildLeaveOneOutKernels(states []string, entToID map[string]int, sequences [][]string, goalIdx int, prior float64) []*markov.Kernel {
	// Cap jackknife folds at 20 for bounded compute on large datasets.
	maxFolds := len(sequences)
	if maxFolds > 20 {
		maxFolds = 20
	}
	out := make([]*markov.Kernel, 0, maxFolds)
	for drop := 0; drop < maxFolds; drop++ {
		var trs [][2]int
		for idx, seq := range sequences {
			if idx == drop {
				continue
			}
			for i := 0; i+1 < len(seq); i++ {
				trs = append(trs, [2]int{entToID[seq[i]], entToID[seq[i+1]]})
			}
		}
		k, err := buildSmoothedAbsorbingKernel(states, trs, goalIdx, prior)
		if err == nil {
			out = append(out, k)
		}
	}
	return out
}

func computeJackknifeRelStd(kernels []*markov.Kernel, fromIdx, toIdx, goalIdx int) float64 {
	vals := make([]float64, 0, len(kernels))
	for _, k := range kernels {
		d, err := solve.MFPTDelta(k, fromIdx, toIdx, goalIdx, perturbationDelta, solverTol)
		if err != nil || !isFinite(d) {
			continue
		}
		vals = append(vals, -d)
	}
	if len(vals) < 2 {
		return 0
	}
	mean := 0.0
	for _, v := range vals {
		mean += v
	}
	mean /= float64(len(vals))
	if math.Abs(mean) < 1e-12 {
		return math.Inf(1)
	}
	varSum := 0.0
	for _, v := range vals {
		diff := v - mean
		varSum += diff * diff
	}
	// Jackknife variance scaling: ((n-1)/n) * sum((theta_i - mean)^2).
	n := float64(len(vals))
	jkVar := ((n - 1.0) / n) * varSum
	return math.Sqrt(math.Max(0, jkVar)) / math.Abs(mean)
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
		if call.Status == provenance.StatusError {
			return fmt.Sprintf("%s:error", call.ToolName)
		}
		return call.ToolName
	}
	return "step"
}

func generateParameterizedEntityCypher(fromURN, toURN string, count int) (string, map[string]any, string) {
	const cypher = "MATCH (a {id: $from_id}), (b {id: $to_id}) " +
		"MERGE (a)-[r:SEE_ALSO {created_by: 'oracle_optimizer'}]->(b) " +
		"SET r.weight = $weight RETURN count(r)"

	params := map[string]any{
		"from_id": fromURN,
		"to_id":   toURN,
		"weight":  float64(count),
	}

	rationale := fmt.Sprintf(
		"Verified trajectories traversed %s -> %s (%d time(s)). Adding a parameterized [:SEE_ALSO] edge reduces expected discovery hops measured by solve.MFPTDelta.",
		fromURN, toURN, count,
	)

	return cypher, params, rationale
}

func generatePruneCypher(fromURN, toURN string) (string, map[string]any, string) {
	const cypher = "MATCH (a {id: $from_id})-[r:SEE_ALSO {created_by: 'oracle_optimizer'}]->(b {id: $to_id}) " +
		"DELETE r RETURN count(r)"

	params := map[string]any{
		"from_id": fromURN,
		"to_id":   toURN,
	}

	rationale := fmt.Sprintf(
		"Existing optimizer shortcut %s -> %s had zero observed traversals in the recent trajectory window; advisory prune proposed to maintain graph sparsity.",
		fromURN, toURN,
	)

	return cypher, params, rationale
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func assembleAllImprovements(
	trajectories []provenance.SessionTrajectory,
	workflowGuidance []WorkflowGuidance,
	graphSuggestions []GraphReorganizationSuggestion,
	extraImprovements []ScoredImprovement,
	baselineMFPT float64,
	topK int,
) ([]ScoredImprovement, ImprovementStrategy, map[string]int) {
	var candidates []ScoredImprovement

	// 1. Suggest a tool (driven by stage error frequencies and multi-hop overhead)
	candidates = append(candidates, detectToolSuggestions(trajectories)...)

	// 2. Suggest prompt change (driven by disallowed imports, syntax failures, delimiter slips)
	candidates = append(candidates, detectPromptSuggestions(trajectories)...)

	// 3. Suggest workflow change (driven by solve.MFPTDelta perturbations on tool transition kernel)
	candidates = append(candidates, convertWorkflowToImprovements(workflowGuidance, baselineMFPT)...)

	// 4. Suggest graph change (driven by solve.MFPTDelta perturbations on canonical Relate entity URNs)
	candidates = append(candidates, convertGraphToImprovements(graphSuggestions)...)

	// 5. Optional trace-chain backbone-spoke multi-strategy heuristics
	candidates = append(candidates, extraImprovements...)

	// Sort across all 4 strategies by Score DESC, then title ASC
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		return candidates[i].Title < candidates[j].Title
	})

	breakdown := make(map[string]int)
	for _, c := range candidates {
		breakdown[string(c.Strategy)]++
	}

	dominant := StrategySuggestGraph
	if len(candidates) > 0 {
		dominant = candidates[0].Strategy
	}

	if topK > 0 && len(candidates) > topK {
		candidates = candidates[:topK]
	}

	return candidates, dominant, breakdown
}

func detectToolSuggestions(trajectories []provenance.SessionTrajectory) []ScoredImprovement {
	if len(trajectories) == 0 {
		return nil
	}
	var out []ScoredImprovement
	n := float64(len(trajectories))

	sandboxErrors := 0
	multiTraversals := 0
	witnessErrors := 0

	for _, traj := range trajectories {
		traverseCount := 0
		hasSandboxErr := false
		hasWitnessErr := false

		for _, call := range traj.Calls {
			if call.ToolName == "traverse_math_graph" {
				traverseCount++
			}
			if call.ToolName == "run_markov_go" && (call.Status == provenance.StatusError || call.Error != "") {
				hasSandboxErr = true
			}
			errLower := strings.ToLower(call.Error)
			if strings.Contains(errLower, "witness") || strings.Contains(errLower, "delimiter") {
				hasWitnessErr = true
			}
		}

		if hasSandboxErr {
			sandboxErrors++
		}
		if traverseCount >= 4 {
			multiTraversals++
		}
		if hasWitnessErr {
			witnessErrors++
		}
	}

	if sandboxErrors > 0 {
		ratio := float64(sandboxErrors) / n
		score := math.Min(0.95, math.Round(ratio*1.3*100)/100)
		out = append(out, ScoredImprovement{
			Strategy:       StrategySuggestTool,
			Title:          "Provide Matrix Construction & Go Scaffolding Helper Tool",
			Target:         "tool:construct_markov_kernel",
			Score:          score,
			ExpectedImpact: fmt.Sprintf("Eliminates compilation and matrix flattening failures observed in %d/%d session(s) (%.0f%%)", sandboxErrors, int(n), ratio*100),
			Rationale:      "Repeated compile or execution failures in run_markov_go indicate hand-written matrix flattening and Gonum initialization friction. A dedicated tool or API helper ensures syntactically correct kernels.",
			Details: map[string]any{
				"affected_sessions": sandboxErrors,
				"error_frequency":   ratio,
			},
		})
	}

	if multiTraversals > 0 {
		ratio := float64(multiTraversals) / n
		score := math.Min(0.85, math.Round(ratio*1.1*100)/100)
		out = append(out, ScoredImprovement{
			Strategy:       StrategySuggestTool,
			Title:          "Provide Batch Symbol Neighborhood Traversal Tool",
			Target:         "tool:batch_traverse_symbols",
			Score:          score,
			ExpectedImpact: fmt.Sprintf("Reduces multi-hop query round-trips observed in %d/%d session(s) (%.0f%%)", multiTraversals, int(n), ratio*100),
			Rationale:      "Sessions frequently invoke traverse_math_graph 3+ times in sequence to explore related symbols. A batch lookup tool collapses multi-hop exploration into a single turn.",
			Details: map[string]any{
				"affected_sessions": multiTraversals,
				"frequency":         ratio,
			},
		})
	}

	if witnessErrors > 0 {
		ratio := float64(witnessErrors) / n
		score := math.Min(0.80, math.Round(ratio*1.0*100)/100)
		out = append(out, ScoredImprovement{
			Strategy:       StrategySuggestTool,
			Title:          "Provide Automated Witness Payload Formatter Tool",
			Target:         "tool:format_witness_payload",
			Score:          score,
			ExpectedImpact: fmt.Sprintf("Standardizes MARKOV_WITNESS delimiter formatting across %d session(s)", witnessErrors),
			Rationale:      "Delimited JSON witness extraction failures indicate prompt/code formatting mismatch. An automated witness formatting helper prevents delimiter corruption.",
			Details: map[string]any{
				"affected_sessions": witnessErrors,
			},
		})
	}

	return out
}

func detectPromptSuggestions(trajectories []provenance.SessionTrajectory) []ScoredImprovement {
	if len(trajectories) == 0 {
		return nil
	}
	var out []ScoredImprovement
	n := float64(len(trajectories))

	importErrors := 0
	syntaxErrors := 0

	for _, traj := range trajectories {
		hasImportErr := false
		hasSyntaxErr := false

		for _, call := range traj.Calls {
			errLower := strings.ToLower(call.Error)
			if strings.Contains(errLower, "disallowed import") || strings.Contains(errLower, "compiler directive") {
				hasImportErr = true
			}
			if strings.Contains(errLower, "syntax error") || strings.Contains(errLower, "undefined") || strings.Contains(errLower, "not enough arguments") {
				hasSyntaxErr = true
			}
		}
		if hasImportErr {
			importErrors++
		}
		if hasSyntaxErr {
			syntaxErrors++
		}
	}

	if importErrors > 0 {
		ratio := float64(importErrors) / n
		score := math.Min(0.92, math.Round(ratio*1.4*100)/100)
		out = append(out, ScoredImprovement{
			Strategy:       StrategySuggestPrompt,
			Title:          "Clarify Sandbox Import Allowlist in Instructions",
			Target:         "prompt:allowed_imports",
			Score:          score,
			ExpectedImpact: fmt.Sprintf("Prevents disallowed import retries observed in %d/%d session(s)", importErrors, int(n)),
			Rationale:      "Agent attempted disallowed stdlib imports (e.g. log, os), causing AST policy rejections and wasting retry turns. Explicit instructions listing allowed packages eliminates this.",
			Details: map[string]any{
				"affected_sessions": importErrors,
			},
		})
	}

	if syntaxErrors > 0 {
		ratio := float64(syntaxErrors) / n
		score := math.Min(0.88, math.Round(ratio*1.2*100)/100)
		out = append(out, ScoredImprovement{
			Strategy:       StrategySuggestPrompt,
			Title:          "Include Canonical markov/solve Code Skeleton in System Prompt",
			Target:         "prompt:code_skeleton",
			Score:          score,
			ExpectedImpact: fmt.Sprintf("Prevents API signature and syntax errors observed in %d/%d session(s)", syntaxErrors, int(n)),
			Rationale:      "Code synthesis errors (missing tolerance arguments or matrix shape mismatches) can be prevented by providing an exact 5-line kernel instantiation skeleton in the instruction.",
			Details: map[string]any{
				"affected_sessions": syntaxErrors,
			},
		})
	}

	return out
}

func convertWorkflowToImprovements(workflowGuidance []WorkflowGuidance, baselineMFPT float64) []ScoredImprovement {
	out := make([]ScoredImprovement, 0, len(workflowGuidance))
	denom := math.Max(1.0, baselineMFPT)
	for _, g := range workflowGuidance {
		savings := math.Abs(g.MFPTDelta)
		relImpact := savings / denom
		score := math.Min(0.45, math.Round(relImpact*0.4*100)/100)
		if score < 0.05 {
			score = 0.05
		}
		out = append(out, ScoredImprovement{
			Strategy:       StrategySuggestWorkflow,
			Title:          fmt.Sprintf("Workflow Shift: Prioritize %s Transitions", g.Stage),
			Target:         fmt.Sprintf("workflow:%s", g.Stage),
			Score:          score,
			ExpectedImpact: g.Impact,
			MFPTDelta:      g.MFPTDelta,
			Rationale:      g.Guidance,
			Details: map[string]any{
				"stage": g.Stage,
			},
		})
	}
	return out
}

func convertGraphToImprovements(suggestions []GraphReorganizationSuggestion) []ScoredImprovement {
	out := make([]ScoredImprovement, 0, len(suggestions))
	for _, s := range suggestions {
		denom := math.Max(1.0, s.BaselineMFPT)
		relSavings := s.MFPTDelta / denom
		// Graph changes represent permanent, executable structural enhancements to the Relate KB.
		// As execution stabilizes, graph changes naturally dominate the self-improvement loop.
		score := math.Min(0.98, math.Round((0.50+relSavings*1.5)*100)/100)
		if score < 0.10 {
			score = 0.10
		}
		out = append(out, ScoredImprovement{
			Strategy:       StrategySuggestGraph,
			Title:          fmt.Sprintf("Relate Graph Shortcut: %s -> %s", shortURN(s.FromEntity), shortURN(s.ToEntity)),
			Target:         fmt.Sprintf("graph:SEE_ALSO(%s->%s)", shortURN(s.FromEntity), shortURN(s.ToEntity)),
			Score:          score,
			ExpectedImpact: fmt.Sprintf("solve.MFPTDelta reduces entity reasoning hops by %.4f steps (%.1f%%)", s.MFPTDelta, relSavings*100),
			MFPTDelta:      s.MFPTDelta,
			Rationale:      s.Rationale,
			Details: map[string]any{
				"from_entity":       s.FromEntity,
				"to_entity":         s.ToEntity,
				"cypher":            s.Cypher,
				"params":            s.Params,
				"support_count":     s.SupportCount,
				"relative_variance": s.RelativeVariance,
			},
		})
	}
	return out
}

func shortURN(urn string) string {
	const prefix = "urn:markov:"
	if strings.HasPrefix(urn, prefix) {
		return strings.TrimPrefix(urn, prefix)
	}
	return urn
}
