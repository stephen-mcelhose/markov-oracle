package selfimprove

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
)

func assembleAllImprovements(
	trajectories []provenance.SessionTrajectory,
	workflowGuidance []WorkflowGuidance,
	graphSuggestions []GraphReorganizationSuggestion,
	baselineMFPT float64,
	topK int,
) ([]ScoredImprovement, ImprovementStrategy, map[string]int) {
	var candidates []ScoredImprovement
	candidates = append(candidates, detectToolSuggestions(trajectories)...)
	candidates = append(candidates, detectPromptSuggestions(trajectories)...)
	candidates = append(candidates, convertWorkflowToImprovements(workflowGuidance, baselineMFPT)...)
	candidates = append(candidates, convertGraphToImprovements(graphSuggestions)...)

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		if candidates[i].Title != candidates[j].Title {
			return candidates[i].Title < candidates[j].Title
		}
		if candidates[i].Target != candidates[j].Target {
			return candidates[i].Target < candidates[j].Target
		}
		return candidates[i].Strategy < candidates[j].Strategy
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

	sandboxErrors, multiTraversals, witnessErrors := countToolFailurePatterns(trajectories)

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

func countToolFailurePatterns(trajectories []provenance.SessionTrajectory) (sandboxErrors, multiTraversals, witnessErrors int) {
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
	return sandboxErrors, multiTraversals, witnessErrors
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
			Rationale:      "Agent attempted disallowed imports (e.g. os/exec, net/http), causing AST policy rejections and wasting retry turns. Explicit instructions listing allowed packages eliminates this.",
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
