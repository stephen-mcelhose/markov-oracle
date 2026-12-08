package selfimprove

import (
	"fmt"
	"math"
	"sort"

	"github.com/stephen-mcelhose/markov"
	"github.com/stephen-mcelhose/markov/solve"
)

type entityObservations struct {
	idToEnt       []string
	entToID       map[string]int
	goalIdx       int
	transitions   [][2]int
	pairCounts    map[[2]int]int
	observedPairs map[[2]string]int
}

type rankedShortcut struct {
	from      string
	to        string
	baseMFPT  float64
	savings   float64
	relVar    float64
	count     int
	projected float64
}

func computeEntitySuggestions(entitySequences [][]string, opts AnalyzeOptions) ([]GraphReorganizationSuggestion, []GraphReorganizationSuggestion, int, []string) {
	if len(entitySequences) == 0 {
		return []GraphReorganizationSuggestion{}, nil, 0, nil
	}

	obs := collectEntityObservations(entitySequences)
	existingSet, pruneOut := buildPruneSuggestions(opts.ExistingShortcuts, obs.observedPairs)
	if len(obs.pairCounts) == 0 {
		return []GraphReorganizationSuggestion{}, pruneOut, 0, nil
	}

	entKernel, err := buildSmoothedAbsorbingKernel(obs.idToEnt, obs.transitions, obs.goalIdx, opts.DirichletPrior)
	if err != nil {
		return []GraphReorganizationSuggestion{}, pruneOut, 0, []string{fmt.Sprintf("entity kernel construction failed: %v", err)}
	}
	entMFPT, err := solve.MFPTToTarget(entKernel, obs.goalIdx, solverTol)
	if err != nil {
		return []GraphReorganizationSuggestion{}, pruneOut, 0, []string{fmt.Sprintf("entity MFPT solve failed: %v", err)}
	}

	var looKernels []*markov.Kernel
	if opts.MaxRelVariance > 0 && len(entitySequences) >= 3 {
		looKernels = buildLeaveOneOutKernels(obs.idToEnt, obs.entToID, entitySequences, obs.goalIdx, opts.DirichletPrior)
	}

	items, filteredCount := rankEntityCandidates(obs, entKernel, entMFPT, looKernels, existingSet, opts)
	out, sparsityFiltered := selectGuardedShortcuts(items, opts)
	filteredCount += sparsityFiltered

	var warnings []string
	if filteredCount > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"Filtered %d candidate shortcut(s) via MFPT significance, variance, or per-node sparsity guardrails.",
			filteredCount,
		))
	}
	return out, pruneOut, filteredCount, warnings
}

func collectEntityObservations(entitySequences [][]string) entityObservations {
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
			transitions = append(transitions, [2]int{intern(seq[i]), intern(seq[i+1])})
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

	return entityObservations{
		idToEnt:       idToEnt,
		entToID:       entToID,
		goalIdx:       goalIdx,
		transitions:   transitions,
		pairCounts:    pairCounts,
		observedPairs: observedPairs,
	}
}

func buildPruneSuggestions(existing []ExistingShortcut, observedPairs map[[2]string]int) (map[[2]string]bool, []GraphReorganizationSuggestion) {
	var pruneOut []GraphReorganizationSuggestion
	existingSet := make(map[[2]string]bool, len(existing))
	for _, ex := range existing {
		if !IsValidMarkovURN(ex.FromEntity) || !IsValidMarkovURN(ex.ToEntity) {
			continue
		}
		key := [2]string{ex.FromEntity, ex.ToEntity}
		existingSet[key] = true
		if observedPairs[key] == 0 {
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
	sort.Slice(pruneOut, func(i, j int) bool {
		if pruneOut[i].FromEntity != pruneOut[j].FromEntity {
			return pruneOut[i].FromEntity < pruneOut[j].FromEntity
		}
		return pruneOut[i].ToEntity < pruneOut[j].ToEntity
	})
	return existingSet, pruneOut
}

func rankEntityCandidates(
	obs entityObservations,
	entKernel *markov.Kernel,
	entMFPT []float64,
	looKernels []*markov.Kernel,
	existingSet map[[2]string]bool,
	opts AnalyzeOptions,
) ([]rankedShortcut, int) {
	var items []rankedShortcut
	filteredCount := 0

	for pair, count := range obs.pairCounts {
		fromIdx, toIdx := pair[0], pair[1]
		fromURN, toURN := obs.idToEnt[fromIdx], obs.idToEnt[toIdx]
		if existingSet[[2]string{fromURN, toURN}] {
			continue
		}

		delta, dErr := solve.MFPTDelta(entKernel, fromIdx, toIdx, obs.goalIdx, perturbationDelta, solverTol)
		if dErr != nil || !isFinite(delta) {
			continue
		}
		savings := -delta
		if savings <= 0 || savings < opts.MinMFPTDelta {
			if savings > 0 {
				filteredCount++
			}
			continue
		}

		relVar := 0.0
		if len(looKernels) >= 3 {
			relVar = computeJackknifeRelStd(looKernels, fromIdx, toIdx, obs.goalIdx)
			if !isFinite(relVar) || relVar > opts.MaxRelVariance {
				filteredCount++
				continue
			}
		}

		base := entMFPT[fromIdx]
		if !isFinite(base) {
			continue
		}
		items = append(items, rankedShortcut{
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
	return items, filteredCount
}

func selectGuardedShortcuts(items []rankedShortcut, opts AnalyzeOptions) ([]GraphReorganizationSuggestion, int) {
	outDegree := make(map[string]int)
	acceptedPairs := make(map[[2]string]bool)
	out := make([]GraphReorganizationSuggestion, 0, opts.TopK)
	filteredCount := 0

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
	return out, filteredCount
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
		return math.Inf(1)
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
