package hypotree

import (
	"encoding/json"
	"fmt"
)

// DiagnosticFinding captures an anomaly, plateau, or operational issue found in a run.
type DiagnosticFinding struct {
	Kind        string `json:"kind"`     // "early_exit_plateau", "unused_stash", "search_exhaustion", "low_compression"
	Severity    string `json:"severity"` // "WARN", "ERROR", "INFO"
	Epoch       int    `json:"epoch,omitempty"`
	Arm         string `json:"arm,omitempty"`
	TheoremID   string `json:"theorem_id,omitempty"`
	Description string `json:"description"`
	Remediation string `json:"remediation"`
}

// DiagnoseReport summarizes all anomalies found in a run JSON artifact.
type DiagnoseReport struct {
	TotalTrials  int                 `json:"total_trials"`
	StashedCount int                 `json:"stashed_count"`
	Findings     []DiagnosticFinding `json:"findings"`
	PassRate     float64             `json:"pass_rate"`
	Summary      string              `json:"summary"`
}

type rawTrial struct {
	Epoch            int      `json:"epoch"`
	Arm              string   `json:"arm"`
	TheoremID        string   `json:"theorem_id"`
	Split            string   `json:"split"`
	BaselineExprSize int      `json:"baseline_expr_size"`
	BestExprSize     int      `json:"best_expr_size"`
	CompressionRatio float64  `json:"compression_ratio"`
	Verified         bool     `json:"verified"`
	ReusedStashed    bool     `json:"reused_stashed"`
	StashedUsed      []string `json:"stashed_used,omitempty"`
	ToolCalls        int      `json:"tool_calls"`
	LLMCalls         int      `json:"llm_calls"`
}

type rawTelemetry struct {
	Epochs        int               `json:"epochs"`
	MaxTurns      int               `json:"max_turns"`
	StashedLemmas []StashedArtifact `json:"stashed_lemmas"`
	Summaries     []ArmSplitSummary `json:"summaries"`
	Trials        []rawTrial        `json:"trials"`
}

// DiagnoseRunTelemetry parses raw run JSON bytes and audits for early-exit traps,
// unused stashed lemmas, and search exhaustion plateaus.
func DiagnoseRunTelemetry(raw []byte) (DiagnoseReport, error) {
	var tel rawTelemetry
	if err := json.Unmarshal(raw, &tel); err != nil {
		return DiagnoseReport{}, fmt.Errorf("hypotree/diagnose: unmarshal telemetry: %w", err)
	}

	report := DiagnoseReport{
		TotalTrials:  len(tel.Trials),
		StashedCount: len(tel.StashedLemmas),
	}

	stashedNames := make(map[string]bool, len(tel.StashedLemmas))
	stashedUsedCounts := make(map[string]int, len(tel.StashedLemmas))
	for _, s := range tel.StashedLemmas {
		stashedNames[s.Name] = true
	}

	passes := 0
	maxTurns := tel.MaxTurns
	if maxTurns <= 0 {
		maxTurns = 8
	}

	for _, t := range tel.Trials {
		if t.Verified {
			passes++
		}
		for _, u := range t.StashedUsed {
			stashedUsedCounts[u]++
		}

		// 1. Early-exit satisfaction trap on large baseline
		if t.BaselineExprSize >= 10000 && t.LLMCalls <= 1 && t.CompressionRatio > 0 && t.CompressionRatio < 0.80 {
			report.Findings = append(report.Findings, DiagnosticFinding{
				Kind:        "early_exit_plateau",
				Severity:    "WARN",
				Epoch:       t.Epoch,
				Arm:         t.Arm,
				TheoremID:   t.TheoremID,
				Description: fmt.Sprintf("Early exit on turn 1 with only %.1f%% compression on large baseline (%d -> %d). Likely stopped at generic decision tactic (linarith/simp).", t.CompressionRatio*100, t.BaselineExprSize, t.BestExprSize),
				Remediation: "Set --min-early-exit-compression (e.g. 0.85) to force further search down to targeted lemma composition.",
			})
		}

		// 2. Search exhaustion without verified improvement
		if t.LLMCalls >= maxTurns && (!t.Verified || t.CompressionRatio <= 0) {
			report.Findings = append(report.Findings, DiagnosticFinding{
				Kind:        "search_exhaustion",
				Severity:    "ERROR",
				Epoch:       t.Epoch,
				Arm:         t.Arm,
				TheoremID:   t.TheoremID,
				Description: fmt.Sprintf("Exhausted all %d turns without finding a verified strictly-compressed proof.", maxTurns),
				Remediation: "Check signature definitions, theorem hints, or missing bridge lemmas in RelateDB memory.",
			})
		}
	}

	if len(tel.Trials) > 0 {
		report.PassRate = float64(passes) / float64(len(tel.Trials))
	}

	// 3. Stashed lemmas never reused in Held-Out trials
	for _, s := range tel.StashedLemmas {
		if stashedUsedCounts[s.Name] == 0 {
			report.Findings = append(report.Findings, DiagnosticFinding{
				Kind:        "unused_stash",
				Severity:    "INFO",
				Description: fmt.Sprintf("Stashed lemma %q was never reused across any held-out trial.", s.Name),
				Remediation: "Verify signature compatibility or check if held-out theorems target a disjoint sub-theory.",
			})
		}
	}

	report.Summary = fmt.Sprintf("%d trials audited across %d epochs; %d findings detected (%d early-exit traps, %d unused stashes).",
		len(tel.Trials), tel.Epochs, len(report.Findings), countKind(report.Findings, "early_exit_plateau"), countKind(report.Findings, "unused_stash"))

	return report, nil
}

func countKind(findings []DiagnosticFinding, kind string) int {
	c := 0
	for _, f := range findings {
		if f.Kind == kind {
			c++
		}
	}
	return c
}
