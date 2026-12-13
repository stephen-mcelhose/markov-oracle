package leanbench

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/leandag"
	"github.com/stephen-mcelhose/markov-oracle/internal/opsbench"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/selfimprove"
	"google.golang.org/genai"
)

// EvalConfig controls a Phase 3 multi-epoch Adaptive vs. Vanilla experiment.
type EvalConfig struct {
	Suite                   string // "core" (default) or "mathlib"
	Model                   string
	Location                string
	Project                 string
	Epochs                  int
	MaxTurns                int
	TurnTimeout             time.Duration
	TheoremTimeout          time.Duration
	MinEarlyExitCompression float64 // when > 0 and baseline >= MinEarlyExitBaseline, require compression >= threshold before early-exit
	MinEarlyExitBaseline    int     // minimum baseline Expr.size for MinEarlyExitCompression (default 10000 when threshold > 0)
}

// ShouldEarlyExit reports whether a verified candidate proof with exprSize
// satisfies the early-exit compression threshold relative to baselineSize.
// When minCompression <= 0 or baselineSize < minBaseline, any strict
// improvement (exprSize < baselineSize) exits immediately.
func ShouldEarlyExit(baselineSize, exprSize, minBaseline int, minCompression float64) bool {
	if baselineSize <= 0 || exprSize >= baselineSize {
		return false
	}
	if minCompression <= 0 || baselineSize < minBaseline {
		return true
	}
	compression := float64(baselineSize-exprSize) / float64(baselineSize)
	return compression >= minCompression
}

// TheoremTrialResult captures one kernel-verified trial for one theorem in one epoch.
type TheoremTrialResult struct {
	Epoch              int      `json:"epoch"`
	Arm                string   `json:"arm"`
	TheoremID          string   `json:"theorem_id"`
	Split              string   `json:"split"`
	TheoremName        string   `json:"theorem_name"`
	BaselineExprSize   int      `json:"baseline_expr_size"`
	BestExprSize       int      `json:"best_expr_size"`
	BaselineHeartbeats int      `json:"baseline_heartbeats,omitempty"`
	BestHeartbeats     int      `json:"best_heartbeats,omitempty"`
	ParetoImproved     bool     `json:"pareto_improved,omitempty"`
	CompressionRatio   float64  `json:"compression_ratio"` // (base - best) / base
	Verified           bool     `json:"verified"`
	AntiAesopBlocked   bool     `json:"anti_aesop_blocked"`
	ReusedStashed      bool     `json:"reused_stashed"`
	StashedUsed        []string `json:"stashed_used,omitempty"`
	ToolCalls          int      `json:"tool_calls"`
	LLMCalls           int      `json:"llm_calls"`
	BestCode           string   `json:"best_code,omitempty"`
	LastDiagnostic     string   `json:"last_diagnostic,omitempty"`
}

func effectiveHeartbeats(r ProofCheckResult) int {
	if r.RawHeartbeats > 0 {
		return r.RawHeartbeats
	}
	return r.Heartbeats
}

// ArmSummary aggregates metrics and 95% bootstrap CIs for one arm and split.
type ArmSummary struct {
	Arm                string     `json:"arm"`
	Split              string     `json:"split"`
	Trials             int        `json:"trials"`
	Passes             int        `json:"passes"`
	PassRate           float64    `json:"pass_rate"`
	MeanCompression    float64    `json:"mean_compression"`
	CompressionCI95    [2]float64 `json:"compression_ci95"`
	CrossTheoremReuse  float64    `json:"cross_theorem_reuse_rate"`
	MeanCalls          float64    `json:"mean_calls"`
	FullMFPT           float64    `json:"full_mfpt"`
	TraceMFPT          float64    `json:"trace_mfpt"`
	MeanSpokeDwell     float64    `json:"mean_spoke_dwell"`
	MaxRetention       float64    `json:"max_retention"`
	TotalLLMCalls      int        `json:"total_llm_calls"`
	StashedLemmasCount int        `json:"stashed_lemmas_count"`
}

// EvalReport holds verbatim Phase 3 outputs for findings.md.
type EvalReport struct {
	Model          string                           `json:"model"`
	Location       string                           `json:"location"`
	Timestamp      time.Time                        `json:"timestamp"`
	Epochs         int                              `json:"epochs"`
	MaxTurns       int                              `json:"max_turns"`
	Baselines      map[string]ProofCheckResult      `json:"baselines"`
	StashedLemmas  []StashLemmaRequest              `json:"stashed_lemmas"`
	InitialWeights map[opsbench.StrategyArm]float64 `json:"initial_weights"`
	FinalWeights   map[opsbench.StrategyArm]float64 `json:"final_weights"`
	Summaries      []ArmSummary                     `json:"summaries"`
	Trials         []TheoremTrialResult             `json:"trials"`
}

type stashedEntry struct {
	req StashLemmaRequest
}

// RunCalibrationEval executes Arm A (Vanilla) vs. Arm B (Adaptive Maturity
// Controller) over the 6-theorem CalibrationSuite for cfg.Epochs epochs.
func RunCalibrationEval(
	ctx context.Context,
	cfg EvalConfig,
	tb *Toolbelt,
) (*EvalReport, error) {
	if tb == nil {
		return nil, fmt.Errorf("leanbench: toolbelt MUST NOT be nil")
	}
	if cfg.Epochs <= 0 {
		cfg.Epochs = 5
	}
	if cfg.MaxTurns <= 0 {
		cfg.MaxTurns = 8
	}
	if cfg.TurnTimeout <= 0 {
		cfg.TurnTimeout = 45 * time.Second
	}
	if cfg.TheoremTimeout <= 0 {
		cfg.TheoremTimeout = 120 * time.Second
	}
	if cfg.MinEarlyExitCompression > 0 && cfg.MinEarlyExitBaseline <= 0 {
		cfg.MinEarlyExitBaseline = 10000
	}

	suite := SuiteByName(cfg.Suite)

	// Step 1: Kernel-verify every baseline proof BEFORE making any LLM calls.
	baselines := make(map[string]ProofCheckResult, len(suite))
	for _, th := range suite {
		res, err := tb.CheckProof(ctx, ProofCheckRequest{
			TheoremName:   th.TheoremName,
			CandidateCode: th.BaselineCode,
			Timeout:       cfg.TheoremTimeout,
		})
		if err != nil {
			return nil, fmt.Errorf("baseline check %s: %w", th.ID, err)
		}
		if !res.Verified || res.ExprSize <= 0 {
			return nil, fmt.Errorf("baseline %s (%s) failed kernel verification: %s", th.ID, th.TheoremName, res.Diagnostics)
		}
		baselines[th.ID] = res
		fmt.Printf("[baseline] %s (%s, %s): verified=%v expr_size=%d\n",
			th.ID, th.Split, th.TheoremName, res.Verified, res.ExprSize)
	}

	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		Backend:  genai.BackendVertexAI,
		Project:  cfg.Project,
		Location: cfg.Location,
	})
	if err != nil {
		return nil, fmt.Errorf("create Vertex AI client: %w", err)
	}

	weights := opsbench.NewPreMVPWeights()
	initWeights := copyWeights(weights.Weights)

	report := &EvalReport{
		Model:          cfg.Model,
		Location:       cfg.Location,
		Timestamp:      time.Now().UTC(),
		Epochs:         cfg.Epochs,
		MaxTurns:       cfg.MaxTurns,
		Baselines:      baselines,
		InitialWeights: initWeights,
	}

	var stashed []stashedEntry
	var vanillaTrajsTrain, vanillaTrajsHeld []provenance.SessionTrajectory
	var adaptiveTrajsTrain, adaptiveTrajsHeld []provenance.SessionTrajectory
	consecInfraErrs := 0

	for epoch := 1; epoch <= cfg.Epochs; epoch++ {
		fmt.Printf("\n=== EPOCH %d / %d ===\n", epoch, cfg.Epochs)

		// Arm A: Vanilla gemini-3.7-flash (no stashed lemma memory, no DAG traversal)
		for _, th := range suite {
			tr, traj, infraErr := runSingleTheorem(ctx, client, cfg, tb, "vanilla", epoch, th, baselines[th.ID], nil, weights)
			if infraErr {
				consecInfraErrs++
				if consecInfraErrs >= 3 {
					return report, fmt.Errorf("early bail: 3 consecutive Vertex AI infra errors (n_tool_calls==0)")
				}
			} else {
				consecInfraErrs = 0
			}
			report.Trials = append(report.Trials, tr)
			if th.Split == "heldout" {
				vanillaTrajsHeld = append(vanillaTrajsHeld, traj)
			} else {
				vanillaTrajsTrain = append(vanillaTrajsTrain, traj)
			}
			fmt.Printf("  [E%d vanilla  %s/%s] verified=%v base=%d best=%d comp=%.1f%% calls=%d\n",
				epoch, th.ID, th.Split, tr.Verified, tr.BaselineExprSize, tr.BestExprSize, tr.CompressionRatio*100, tr.ToolCalls)
		}

		// Arm B: Adaptive Maturity Controller (full 6-toolbelt + stashed lemma memory + StrategyWeights)
		var epochHeldPassBefore, epochHeldPassAfter float64
		var epochHeldCount int
		for _, th := range suite {
			tr, traj, infraErr := runSingleTheorem(ctx, client, cfg, tb, "adaptive", epoch, th, baselines[th.ID], &stashed, weights)
			if infraErr {
				consecInfraErrs++
				if consecInfraErrs >= 3 {
					return report, fmt.Errorf("early bail: 3 consecutive Vertex AI infra errors (n_tool_calls==0)")
				}
			} else {
				consecInfraErrs = 0
			}
			report.Trials = append(report.Trials, tr)
			if th.Split == "heldout" {
				adaptiveTrajsHeld = append(adaptiveTrajsHeld, traj)
				epochHeldCount++
				if tr.Verified {
					epochHeldPassAfter += 1.0
				}
			} else {
				adaptiveTrajsTrain = append(adaptiveTrajsTrain, traj)
			}
			fmt.Printf("  [E%d adaptive %s/%s] verified=%v base=%d best=%d comp=%.1f%% reused=%v calls=%d stashed=%d\n",
				epoch, th.ID, th.Split, tr.Verified, tr.BaselineExprSize, tr.BestExprSize, tr.CompressionRatio*100, tr.ReusedStashed, tr.ToolCalls, len(stashed))
		}

		// Update adaptive StrategyWeights based on realized held-out pass/compression gain.
		if epochHeldCount > 0 {
			passRate := epochHeldPassAfter / float64(epochHeldCount)
			if epoch == 1 && passRate >= 0.70 {
				weights = opsbench.NewPostMVPWeights(true)
			}
			dominantArm := weights.RankedArms()[0]
			weights.Update(dominantArm, opsbench.HeldOutEval{
				PassRateBefore: epochHeldPassBefore,
				PassRateAfter:  passRate,
				MFPTBefore:     float64(cfg.MaxTurns),
				MFPTAfter:      float64(cfg.MaxTurns) * (1.0 - 0.1*passRate),
			})
			epochHeldPassBefore = passRate
		}
	}

	report.FinalWeights = copyWeights(weights.Weights)
	for _, s := range stashed {
		report.StashedLemmas = append(report.StashedLemmas, s.req)
	}

	report.Summaries = []ArmSummary{
		summarizeArm("vanilla", "train", report.Trials, vanillaTrajsTrain, 0),
		summarizeArm("vanilla", "heldout", report.Trials, vanillaTrajsHeld, 0),
		summarizeArm("adaptive", "train", report.Trials, adaptiveTrajsTrain, len(stashed)),
		summarizeArm("adaptive", "heldout", report.Trials, adaptiveTrajsHeld, len(stashed)),
	}

	return report, nil
}

func runSingleTheorem(
	ctx context.Context,
	client *genai.Client,
	cfg EvalConfig,
	tb *Toolbelt,
	arm string,
	epoch int,
	th BenchmarkTheorem,
	baseline ProofCheckResult,
	stashed *[]stashedEntry,
	weights *opsbench.StrategyWeights,
) (TheoremTrialResult, provenance.SessionTrajectory, bool) {
	baseHB := effectiveHeartbeats(baseline)
	res := TheoremTrialResult{
		Epoch:              epoch,
		Arm:                arm,
		TheoremID:          th.ID,
		Split:              th.Split,
		TheoremName:        th.TheoremName,
		BaselineExprSize:   baseline.ExprSize,
		BestExprSize:       baseline.ExprSize,
		BaselineHeartbeats: baseHB,
		BestHeartbeats:     baseHB,
	}
	traj := provenance.SessionTrajectory{
		SessionID: fmt.Sprintf("%s-e%d-%s", arm, epoch, th.ID),
	}

	thCtx, cancelTh := context.WithTimeout(ctx, cfg.TheoremTimeout)
	defer cancelTh()

	isAdaptive := arm == "adaptive"
	sysPrompt := buildSystemPrompt(isAdaptive, weights, stashed)
	promptSnippet := promptBaselineSnippet(th)
	hbNote := ""
	if baseHB > 0 {
		hbNote = fmt.Sprintf(", heartbeats = %d", baseHB)
	}
	userPrompt := fmt.Sprintf(
		"TARGET THEOREM %s (%s, %s split):\nName: %s\nSignature:\n%s\n\n"+
			"Baseline kernel-verified proof (Expr.size = %d%s):\n```lean\n%s\n```\n\n"+
			"Goal: Produce a Lean 4.37.0-rc1 proof of `%s` with 0 `sorry`, standard axioms only, and a Pareto improvement (strictly smaller kernel `Expr.size` than %d or fewer Lean heartbeats, without regressing either). "+
			"Submit ONLY the replacement declaration (file imports/namespaces/variables are preserved automatically) and verify it using `lean_check_proof`.",
		th.ID, th.Tier, th.Split, th.TheoremName, th.Signature,
		baseline.ExprSize, hbNote, promptSnippet, th.TheoremName, baseline.ExprSize,
	)
	if isAdaptive && th.Hint != "" {
		userPrompt += "\nHint: " + th.Hint
	}

	toolDecls := buildLeanToolDecls(isAdaptive)
	genCfg := &genai.GenerateContentConfig{
		SystemInstruction: &genai.Content{Parts: []*genai.Part{{Text: sysPrompt}}},
		Tools:             []*genai.Tool{{FunctionDeclarations: toolDecls}},
		Temperature:       genai.Ptr[float32](0.0),
	}
	contents := []*genai.Content{{Role: "user", Parts: []*genai.Part{{Text: userPrompt}}}}

	var stashedNames []string
	if stashed != nil {
		for _, s := range *stashed {
			stashedNames = append(stashedNames, s.req.Name)
		}
	}
	stashedThisTheorem := false

	for turn := 0; turn < cfg.MaxTurns; turn++ {
		turnCtx, cancelTurn := context.WithTimeout(thCtx, cfg.TurnTimeout)
		resp, err := client.Models.GenerateContent(turnCtx, cfg.Model, contents, genCfg)
		cancelTurn()
		res.LLMCalls++
		if err != nil {
			res.LastDiagnostic = err.Error()
			return res, traj, res.ToolCalls == 0
		}
		if len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil {
			break
		}
		modelContent := resp.Candidates[0].Content
		contents = append(contents, modelContent)

		var fnCalls []*genai.FunctionCall
		for _, p := range modelContent.Parts {
			if p.FunctionCall != nil {
				fnCalls = append(fnCalls, p.FunctionCall)
			}
		}
		if len(fnCalls) == 0 {
			break
		}

		var fnResps []*genai.Part
		done := false
		for _, fc := range fnCalls {
			res.ToolCalls++
			beforeStashLen := 0
			if stashed != nil {
				beforeStashLen = len(*stashed)
			}
			callResp, status, touched, improved := executeLeanToolCall(
				thCtx, tb, cfg, th, baseline, isAdaptive, stashed, stashedNames, &res, fc.Name, fc.Args,
			)
			if stashed != nil && len(*stashed) > beforeStashLen {
				stashedThisTheorem = true
			}
			traj.Calls = append(traj.Calls, provenance.ToolCallRecord{
				ToolName:    fc.Name,
				Status:      provenance.CallStatus(status),
				TouchedURNs: touched,
			})
			fnResps = append(fnResps, &genai.Part{
				FunctionResponse: &genai.FunctionResponse{
					Name:     fc.Name,
					Response: callResp,
				},
			})
			if improved {
				done = true
			}
		}
		contents = append(contents, &genai.Content{Role: "user", Parts: fnResps})
		// Per-Train-theorem stash budget (Iteration 3): allow up to 1 stashed
		// lemma per Train theorem (max 4 total) before early-exiting on a verified
		// compression, so C1/C2 do not starve R1/R2.
		if done && (!isAdaptive || th.Split == "heldout" || (stashed != nil && len(*stashed) >= 4) || stashedThisTheorem) {
			break
		}
	}

	if res.Verified && res.ParetoImproved {
		if res.BaselineExprSize > 0 && res.BestExprSize < res.BaselineExprSize {
			res.CompressionRatio = float64(res.BaselineExprSize-res.BestExprSize) / float64(res.BaselineExprSize)
		}
		traj.Success = true
	}
	return res, traj, false
}

func executeLeanToolCall(
	ctx context.Context,
	tb *Toolbelt,
	cfg EvalConfig,
	th BenchmarkTheorem,
	baseline ProofCheckResult,
	isAdaptive bool,
	stashed *[]stashedEntry,
	stashedNames []string,
	res *TheoremTrialResult,
	name string,
	args map[string]any,
) (map[string]any, string, []string, bool) {
	str := func(k string) string {
		if v, ok := args[k]; ok && v != nil {
			return fmt.Sprintf("%v", v)
		}
		return ""
	}

	switch name {
	case "lean_get_theorem":
		urn := str("urn")
		if urn == "" {
			urn = th.RelatedDAGURN
		}
		rec, err := tb.GetTheorem(ctx, urn)
		if err != nil {
			return map[string]any{"error": err.Error(), "theorem_name": th.TheoremName, "signature": th.Signature}, "error", nil, false
		}
		return map[string]any{
			"urn":            rec.URN,
			"qualified_name": rec.QualifiedName,
			"signature":      rec.Signature,
			"direct_uses":    rec.DirectUses,
		}, "ok", []string{rec.URN}, false

	case "lean_traverse_dag":
		urn := str("urn")
		if urn == "" {
			urn = th.RelatedDAGURN
		}
		tr, err := tb.TraverseDAG(ctx, urn, 1)
		if err != nil {
			return map[string]any{"error": err.Error()}, "error", nil, false
		}
		return map[string]any{
			"center_urn":   tr.CenterURN,
			"depth":        tr.Depth,
			"neighbors":    tr.Neighbors,
			"touched_urns": tr.TouchedURNs,
		}, "ok", tr.TouchedURNs, false

	case "lean_search_memory":
		q := str("query")
		hits, err := tb.SearchMemory(ctx, q, 6)
		if err != nil {
			return map[string]any{"error": err.Error()}, "error", nil, false
		}
		var memList []map[string]any
		if stashed != nil {
			for _, s := range *stashed {
				memList = append(memList, map[string]any{
					"name":          s.req.Name,
					"origin":        "agent_stashed",
					"signature":     s.req.Signature,
					"usage_example": s.req.UsageExample,
				})
			}
		}
		for _, h := range hits {
			memList = append(memList, map[string]any{
				"urn":           h.URN,
				"name":          h.QualifiedName,
				"origin":        h.Origin,
				"signature":     h.Signature,
				"usage_example": h.UsageExample,
			})
		}
		return map[string]any{"hits": memList}, "ok", nil, false

	case "lean_stash_lemma":
		if !isAdaptive || stashed == nil {
			return map[string]any{"error": "lean_stash_lemma not enabled in vanilla arm"}, "error", nil, false
		}
		rawCode := str("code")
		req := StashLemmaRequest{
			Name:         str("name"),
			Signature:    str("signature"),
			UsageExample: str("usage_example"),
			Code:         assembleCandidateCode(th, *stashed, rawCode),
			ProvesURN:    th.RelatedDAGURN,
		}
		stRes, err := tb.StashLemma(ctx, req)
		if err != nil {
			return map[string]any{"stashed": false, "error": err.Error(), "diagnostics": stRes.CheckResult.Diagnostics}, "error", nil, false
		}
		// Keep raw lemma code (without duplicated preamble) for subsequent preambles.
		req.Code = rawCode
		already := false
		for _, e := range *stashed {
			if e.req.Name == req.Name {
				already = true
				break
			}
		}
		if !already {
			*stashed = append(*stashed, stashedEntry{req: req})
		}
		return map[string]any{
			"stashed":   true,
			"urn":       stRes.URN,
			"expr_size": stRes.CheckResult.ExprSize,
			"axioms":    stRes.CheckResult.Axioms,
		}, "ok", []string{stRes.URN}, false

	case "lean_check_proof", "lean_measure_complexity":
		cand := str("candidate_code")
		if cand == "" {
			cand = str("code")
		}
		var stashedSlice []stashedEntry
		if isAdaptive && stashed != nil {
			stashedSlice = *stashed
		}
		fullCode := assembleCandidateCode(th, stashedSlice, cand)
		check, err := tb.CheckProof(ctx, ProofCheckRequest{
			TheoremName:   th.TheoremName,
			CandidateCode: fullCode,
			Timeout:       cfg.TheoremTimeout,
		})
		if err != nil {
			res.LastDiagnostic = err.Error()
			return map[string]any{"verified": false, "error": err.Error()}, "error", nil, false
		}
		if !check.Verified {
			res.LastDiagnostic = check.Diagnostics
			return map[string]any{
				"verified":             false,
				"has_sorry":            check.HasSorry,
				"standard_axioms_only": check.StandardAxiomsOnly,
				"diagnostics":          truncateStr(check.Diagnostics, 600),
			}, "error", nil, false
		}

		// Strict Pareto gate (ADR 0006): verified proof must not regress either
		// kernel Expr.size or deterministic Lean 4 heartbeats.
		baseHB := effectiveHeartbeats(baseline)
		candHB := effectiveHeartbeats(check)
		pareto := IsParetoImprovement(baseline.ExprSize, check.ExprSize, baseHB, candHB)
		if check.ExprSize > baseline.ExprSize || (baseHB > 0 && candHB > baseHB) {
			res.AntiAesopBlocked = true
		}
		if pareto && (!res.ParetoImproved || check.ExprSize < res.BestExprSize || (check.ExprSize == res.BestExprSize && candHB < res.BestHeartbeats)) {
			res.Verified = true
			res.ParetoImproved = true
			res.BestExprSize = check.ExprSize
			res.BestHeartbeats = candHB
			res.BestCode = cand
		} else if !res.Verified {
			res.Verified = true
			res.BestExprSize = check.ExprSize
			res.BestHeartbeats = candHB
			res.BestCode = cand
		}
		improved := pareto && ShouldEarlyExit(baseline.ExprSize, check.ExprSize, cfg.MinEarlyExitBaseline, cfg.MinEarlyExitCompression)

		// Detect objective cross-theorem reuse of stashed lemmas via kernel UsedConstants.
		if isAdaptive && len(stashedNames) > 0 {
			usedSet := make(map[string]struct{}, len(check.UsedConstants))
			for _, u := range check.UsedConstants {
				usedSet[u] = struct{}{}
			}
			for _, sn := range stashedNames {
				if _, ok := usedSet[sn]; ok {
					res.ReusedStashed = true
					res.StashedUsed = append(res.StashedUsed, sn)
				}
			}
		}

		compression := 0.0
		if baseline.ExprSize > 0 {
			compression = float64(baseline.ExprSize-check.ExprSize) / float64(baseline.ExprSize)
		}
		respPayload := map[string]any{
			"verified":                true,
			"expr_size":               check.ExprSize,
			"baseline_expr_size":      baseline.ExprSize,
			"heartbeats":              candHB,
			"baseline_heartbeats":     baseHB,
			"wall_clock_ms":           check.WallClockMs,
			"pareto_improved":         pareto,
			"compression_ratio":       compression,
			"strictly_compressed":     check.ExprSize < baseline.ExprSize,
			"meets_early_exit_target": improved,
			"axioms":                  check.Axioms,
			"used_constants_count":    len(check.UsedConstants),
		}
		if check.ExprSize < baseline.ExprSize && baseHB > 0 && candHB > baseHB {
			respPayload["guidance"] = fmt.Sprintf(
				"Rejected by Pareto gate: Expr.size shrank (%d -> %d), but Lean heartbeats regressed (%d -> %d). Find a simplification that reduces both Expr.size and elaboration heartbeats.",
				baseline.ExprSize, check.ExprSize, baseHB, candHB,
			)
		} else if check.ExprSize < baseline.ExprSize && !improved {
			respPayload["guidance"] = fmt.Sprintf(
				"Verified (%.1f%% compression), but below the %.0f%% early-exit target. Eliminate heavy decision tactics (linarith/nlinarith) or compose targeted/stashed lemmas for a much smaller Expr.size.",
				compression*100, cfg.MinEarlyExitCompression*100,
			)
		}
		return respPayload, "ok", nil, improved

	default:
		return map[string]any{"error": "unknown tool " + name}, "error", nil, false
	}
}

func promptBaselineSnippet(th BenchmarkTheorem) string {
	if th.LineStart > 0 && th.LineEnd >= th.LineStart {
		if slice, err := leandag.ExtractTheoremSlice(th.BaselineCode, th.TheoremName, th.LineStart, th.LineEnd); err == nil {
			return slice.TargetDecl
		}
	}
	return th.BaselineCode
}

func assembleCandidateCode(th BenchmarkTheorem, stashed []stashedEntry, cand string) string {
	combined := prependStashedCode(stashed, cand)
	if th.LineStart > 0 && th.LineEnd >= th.LineStart {
		if slice, err := leandag.ExtractTheoremSlice(th.BaselineCode, th.TheoremName, th.LineStart, th.LineEnd); err == nil {
			if spliced, err := leandag.SubstituteCandidate(slice, combined); err == nil {
				return spliced
			}
		}
	}
	return extractImportBlock(th.BaselineCode) + combined
}

func prependStashedCode(stashed []stashedEntry, candidate string) string {
	if len(stashed) == 0 {
		return candidate
	}
	var b strings.Builder
	for _, s := range stashed {
		// Avoid duplicate definition if the candidate already defines the lemma.
		if strings.Contains(candidate, "lemma "+s.req.Name) || strings.Contains(candidate, "theorem "+s.req.Name) {
			continue
		}
		b.WriteString(s.req.Code)
		b.WriteString("\n\n")
	}
	b.WriteString(candidate)
	return b.String()
}

func buildSystemPrompt(isAdaptive bool, weights *opsbench.StrategyWeights, stashed *[]stashedEntry) string {
	if !isAdaptive {
		return `You are a Lean 4.37.0-rc1 proof-simplification assistant.
Rewrite the target theorem with a valid, 0-sorry Lean 4.37.0-rc1 proof using standard core lemmas only (no Mathlib imports) that STRICTLY REDUCES kernel Expr.size compared to the baseline.
Always call lean_check_proof to verify your candidate proof. Avoid verbose simp chains that inflate kernel Expr.size.`
	}

	var b strings.Builder
	b.WriteString(`You are Markov-Oracle operating in Adaptive Maturity-Based Evolution mode for Lean 4.37.0-rc1 proof simplification.
Rules:
1. Minimize tool calls (MFPT): if an inline stashed lemma below already matches the goal, call lean_check_proof IMMEDIATELY on turn 1—do NOT waste turns calling lean_search_memory or lean_traverse_dag.
2. Only call lean_traverse_dag(depth=1) or lean_search_memory when you are stuck or no inline stashed lemma applies.
3. On Train theorems, when you spot a reusable structural pattern (algebraic distribution/squaring, monotone sum + commutativity, or scaling bounds), stash ONE compact helper via lean_stash_lemma (exact inline signature + usage_example) so later theorems can apply it in 1 turn.
4. Verify every candidate proof with lean_check_proof (0 sorry, standard axioms only, strictly smaller kernel Expr.size than baseline). Use Lean 4.37.0-rc1 core only (no Mathlib imports).`)
	if weights != nil {
		b.WriteString(fmt.Sprintf("\nCurrent adaptive weights: %v", weights.Weights))
	}
	if stashed != nil && len(*stashed) > 0 {
		b.WriteString("\n\nAvailable verified stashed lemmas already in scope (call directly in lean_check_proof on turn 1):")
		for _, s := range *stashed {
			b.WriteString(fmt.Sprintf("\n- %s | %s | example: %s", s.req.Name, s.req.Signature, s.req.UsageExample))
		}
	}
	return b.String()
}

func buildLeanToolDecls(isAdaptive bool) []*genai.FunctionDeclaration {
	decls := []*genai.FunctionDeclaration{
		{
			Name:        "lean_get_theorem",
			Description: "Return theorem signature and direct dependencies from lean_dag.rl.",
			Parameters: &genai.Schema{
				Type: genai.TypeObject,
				Properties: map[string]*genai.Schema{
					"urn": {Type: genai.TypeString, Description: "Declaration URN or qualified name"},
				},
			},
		},
		{
			Name:        "lean_check_proof",
			Description: "Compile and kernel-verify a candidate Lean 4.37.0-rc1 proof (checks 0 sorry, standard axioms only, and exact kernel Expr.size).",
			Parameters: &genai.Schema{
				Type: genai.TypeObject,
				Properties: map[string]*genai.Schema{
					"candidate_code": {Type: genai.TypeString, Description: "Complete Lean 4 theorem declaration and proof"},
				},
				Required: []string{"candidate_code"},
			},
		},
		{
			Name:        "lean_measure_complexity",
			Description: "Measure exact kernel Expr.size and heartbeats for a candidate Lean 4 proof.",
			Parameters: &genai.Schema{
				Type: genai.TypeObject,
				Properties: map[string]*genai.Schema{
					"candidate_code": {Type: genai.TypeString, Description: "Complete Lean 4 theorem declaration and proof"},
				},
				Required: []string{"candidate_code"},
			},
		},
	}
	if !isAdaptive {
		return decls
	}

	decls = append(decls,
		&genai.FunctionDeclaration{
			Name:        "lean_traverse_dag",
			Description: "Traverse depth=1 schema-bearing neighbors in lean_dag.rl (capped at <= 6 URNs).",
			Parameters: &genai.Schema{
				Type: genai.TypeObject,
				Properties: map[string]*genai.Schema{
					"urn": {Type: genai.TypeString, Description: "Center declaration URN"},
				},
				Required: []string{"urn"},
			},
		},
		&genai.FunctionDeclaration{
			Name:        "lean_search_memory",
			Description: "Search verified stashed helper lemmas and corpus declarations in lean_dag.rl.",
			Parameters: &genai.Schema{
				Type: genai.TypeObject,
				Properties: map[string]*genai.Schema{
					"query": {Type: genai.TypeString, Description: "Search keyword"},
				},
				Required: []string{"query"},
			},
		},
		&genai.FunctionDeclaration{
			Name:        "lean_stash_lemma",
			Description: "Kernel-verify and stash a reusable helper lemma into lean_dag.rl with inline signature and usage_example so later theorems can call it directly.",
			Parameters: &genai.Schema{
				Type: genai.TypeObject,
				Properties: map[string]*genai.Schema{
					"name":          {Type: genai.TypeString, Description: "Exact Lean lemma identifier"},
					"signature":     {Type: genai.TypeString, Description: "Inline Lean type signature"},
					"usage_example": {Type: genai.TypeString, Description: "One-line usage example"},
					"code":          {Type: genai.TypeString, Description: "Complete Lean 4 lemma definition and proof"},
				},
				Required: []string{"name", "signature", "usage_example", "code"},
			},
		},
	)
	return decls
}

func summarizeArm(
	arm, split string,
	trials []TheoremTrialResult,
	trajs []provenance.SessionTrajectory,
	stashedCount int,
) ArmSummary {
	sum := ArmSummary{
		Arm:                arm,
		Split:              split,
		StashedLemmasCount: stashedCount,
	}
	var compSamples []float64
	reused := 0
	totalCalls := 0
	for _, tr := range trials {
		if tr.Arm != arm || tr.Split != split {
			continue
		}
		sum.Trials++
		sum.TotalLLMCalls += tr.LLMCalls
		totalCalls += tr.ToolCalls
		if tr.Verified && tr.BestExprSize < tr.BaselineExprSize {
			sum.Passes++
		}
		if tr.ReusedStashed {
			reused++
		}
		compSamples = append(compSamples, tr.CompressionRatio)
	}
	if sum.Trials > 0 {
		sum.PassRate = float64(sum.Passes) / float64(sum.Trials)
		sum.MeanCalls = float64(totalCalls) / float64(sum.Trials)
		sum.CrossTheoremReuse = float64(reused) / float64(sum.Trials)
		mean, lo, hi := BootstrapCI(compSamples, 1000, 42)
		sum.MeanCompression = mean
		sum.CompressionCI95 = [2]float64{lo, hi}
	}

	if len(trajs) > 0 {
		anOpts := selfimprove.DefaultAnalyzeOptions()
		anOpts.TargetState = selfimprove.DefaultTargetState
		anOpts.MinTrajectories = 2
		anOpts.EnableBackboneHeuristic = true
		anOpts.BackboneStates = []string{"lean_traverse_dag", "lean_check_proof", "run:complete", "run:incomplete"}
		if rep, err := selfimprove.AnalyzeTrajectoriesWithOptions(trajs, anOpts); err == nil && rep != nil {
			sum.FullMFPT = rep.BaselineMFPT
		}
		if bb, err := selfimprove.AnalyzeBackboneSpoke(trajs, anOpts.BackboneStates); err == nil && bb != nil {
			sum.TraceMFPT = bb.BackboneMFPT
			sum.MeanSpokeDwell = bb.MeanSpokeDwell
			sum.MaxRetention = bb.MaxSpokeRetention
		}
	}
	return sum
}

func copyWeights(in map[opsbench.StrategyArm]float64) map[opsbench.StrategyArm]float64 {
	out := make(map[opsbench.StrategyArm]float64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func extractImportBlock(src string) string {
	var b strings.Builder
	for _, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "import ") {
			b.WriteString(trimmed)
			b.WriteString("\n")
		}
	}
	if b.Len() > 0 {
		b.WriteString("\n")
	}
	return b.String()
}
