package hypotree

import (
	"encoding/json"
	"fmt"
	"strings"
)

// GradeRequest bundles the inputs required to grade a completed run against its spec.
type GradeRequest struct {
	SpecContent []byte
	ResultJSON  []byte
	NodeID      string
}

// HypothesisCheck records the evaluated status of one falsifiable hypothesis.
type HypothesisCheck struct {
	ID          string  `json:"id"`
	Description string  `json:"description"`
	Threshold   string  `json:"threshold"`
	Observed    string  `json:"observed"`
	Passed      bool    `json:"passed"`
	Verdict     Verdict `json:"verdict"`
}

// GradeReport contains the evaluated metrics, scorecards, and formatted markdown.
type GradeReport struct {
	NodeID             string            `json:"node_id"`
	OverallVerdict     Verdict           `json:"overall_verdict"`
	Falsified          bool              `json:"falsified"`
	Checks             []HypothesisCheck `json:"checks"`
	VanillaHeldout     ArmSplitSummary   `json:"vanilla_heldout"`
	AdaptiveHeldout    ArmSplitSummary   `json:"adaptive_heldout"`
	CompressionDeltaPP float64           `json:"compression_delta_pp"` // Adaptive - Vanilla percentage points
	MFPTDeltaPct       float64           `json:"mfpt_delta_pct"`       // (Adaptive - Vanilla) / Vanilla
	LLMCallsDeltaPct   float64           `json:"llm_calls_delta_pct"`  // (Adaptive - Vanilla) / Vanilla
	MarkdownScorecard  string            `json:"markdown_scorecard"`
}

// GradeRunTelemetry evaluates held-out metrics against standard H1/H2/H3 bars
// and renders an honest Markdown scorecard ready for findings.md.
func GradeRunTelemetry(req GradeRequest) (GradeReport, error) {
	var tel RunTelemetry
	if err := json.Unmarshal(req.ResultJSON, &tel); err != nil {
		return GradeReport{}, fmt.Errorf("hypotree/grade: unmarshal result json: %w", err)
	}

	var vanHeld, adpHeld ArmSplitSummary
	for _, s := range tel.Summaries {
		if strings.EqualFold(s.Split, "heldout") || strings.EqualFold(s.Split, "held_out") {
			if strings.EqualFold(s.Arm, "vanilla") {
				vanHeld = s
			} else if strings.EqualFold(s.Arm, "adaptive") {
				adpHeld = s
			}
		}
	}

	report := GradeReport{
		NodeID:          req.NodeID,
		VanillaHeldout:  vanHeld,
		AdaptiveHeldout: adpHeld,
	}

	if vanHeld.Trials == 0 || adpHeld.Trials == 0 {
		return GradeReport{}, fmt.Errorf("hypotree/grade: missing held-out summary for vanilla or adaptive arm")
	}

	report.CompressionDeltaPP = (adpHeld.MeanCompression - vanHeld.MeanCompression) * 100
	if vanHeld.FullMFPT > 0 {
		report.MFPTDeltaPct = ((adpHeld.FullMFPT - vanHeld.FullMFPT) / vanHeld.FullMFPT) * 100
	}
	if vanHeld.TotalLLMCalls > 0 {
		report.LLMCallsDeltaPct = (float64(adpHeld.TotalLLMCalls-vanHeld.TotalLLMCalls) / float64(vanHeld.TotalLLMCalls)) * 100
	}

	// 1. H1: Compression (Adaptive >= 90% or beats Vanilla)
	h1Pass := adpHeld.MeanCompression >= 0.90 || adpHeld.MeanCompression > vanHeld.MeanCompression
	h1Verdict := VerdictKeep
	if !h1Pass {
		h1Verdict = VerdictPrune
	}
	report.Checks = append(report.Checks, HypothesisCheck{
		ID:          "H1",
		Description: "Held-Out Expr.size Compression",
		Threshold:   ">= 90.0% OR > Vanilla",
		Observed:    fmt.Sprintf("Adaptive %.1f%% vs Vanilla %.1f%% (%+.1f pp)", adpHeld.MeanCompression*100, vanHeld.MeanCompression*100, report.CompressionDeltaPP),
		Passed:      h1Pass,
		Verdict:     h1Verdict,
	})

	// 2. H2: Cross-Theorem Reuse (Adaptive >= 33% falsification bar)
	h2Pass := adpHeld.CrossTheoremReuse >= 0.33
	h2Verdict := VerdictKeep
	if !h2Pass && adpHeld.CrossTheoremReuse > 0 {
		h2Verdict = VerdictBranch // Partial
	} else if !h2Pass {
		h2Verdict = VerdictPrune
	}
	report.Checks = append(report.Checks, HypothesisCheck{
		ID:          "H2",
		Description: "Held-Out Bridge Lemma Reuse",
		Threshold:   ">= 50.0% (falsify < 33.0%)",
		Observed:    fmt.Sprintf("Adaptive %.1f%% vs Vanilla %.1f%%", adpHeld.CrossTheoremReuse*100, vanHeld.CrossTheoremReuse*100),
		Passed:      adpHeld.CrossTheoremReuse >= 0.50,
		Verdict:     h2Verdict,
	})

	// 3. H3: MFPT & Retention
	h3Pass := adpHeld.FullMFPT < vanHeld.FullMFPT && adpHeld.MaxRetention < 0.85
	h3Verdict := VerdictKeep
	if !h3Pass && adpHeld.MaxRetention < 0.85 {
		h3Verdict = VerdictBranch
	} else if !h3Pass {
		h3Verdict = VerdictPrune
	}
	report.Checks = append(report.Checks, HypothesisCheck{
		ID:          "H3",
		Description: "Reasoning Distance & Retention",
		Threshold:   "Adaptive FullMFPT < Vanilla AND MaxRet < 0.85",
		Observed:    fmt.Sprintf("Adaptive MFPT %.2f vs Vanilla %.2f (%+.1f%%), MaxRet %.3f", adpHeld.FullMFPT, vanHeld.FullMFPT, report.MFPTDeltaPct, adpHeld.MaxRetention),
		Passed:      h3Pass,
		Verdict:     h3Verdict,
	})

	// Determine overall verdict
	if h1Pass && h2Pass && h3Pass {
		report.OverallVerdict = VerdictKeep
	} else if !h1Pass && adpHeld.PassRate < 0.80 {
		report.OverallVerdict = VerdictPrune
		report.Falsified = true
	} else {
		report.OverallVerdict = VerdictBranch
	}

	report.MarkdownScorecard = renderMarkdownScorecard(report)
	return report, nil
}

func renderMarkdownScorecard(r GradeReport) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("### Grade Scorecard — Node %s (Verdict: %s)\n\n", r.NodeID, r.OverallVerdict))
	b.WriteString("| Hypothesis | Target Bar | Observed Result (Held-Out) | Verdict |\n")
	b.WriteString("| :--- | :--- | :--- | :---: |\n")
	for _, c := range r.Checks {
		vStr := string(c.Verdict)
		if c.Passed {
			vStr = "**CONFIRMED**"
		} else if c.Verdict == VerdictBranch {
			vStr = "PARTIALLY CONFIRMED"
		} else {
			vStr = "**DISCONFIRMED**"
		}
		b.WriteString(fmt.Sprintf("| **%s (%s)** | %s | %s | %s |\n", c.ID, c.Description, c.Threshold, c.Observed, vStr))
	}
	return b.String()
}
