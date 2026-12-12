package hypotree

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// LoadTelemetry parses a verbatim run artifact JSON produced by `leanbench` or
// any domain runner implementing the RunTelemetry contract.
func LoadTelemetry(path string) (RunTelemetry, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return RunTelemetry{}, errors.New("hypotree: result path MUST be non-empty")
	}
	raw, err := os.ReadFile(trimmed)
	if err != nil {
		return RunTelemetry{}, fmt.Errorf("hypotree: read result %q: %w", trimmed, err)
	}
	var t RunTelemetry
	if err := json.Unmarshal(raw, &t); err != nil {
		return RunTelemetry{}, fmt.Errorf("hypotree: parse result %q: %w", trimmed, err)
	}
	return t, nil
}

// FindSummary locates the ArmSplitSummary matching arm and split.
func FindSummary(t RunTelemetry, arm, split string) (ArmSplitSummary, bool) {
	for _, s := range t.Summaries {
		if s.Arm == arm && s.Split == split {
			return s, true
		}
	}
	return ArmSplitSummary{}, false
}

// Backpropagate records a completed experiment node's telemetry into the
// track's `docs/hypothesis-tree.md` ledger (unless DryRun is set).
func Backpropagate(req BackpropRequest) (BackpropResult, error) {
	if err := ValidateDirExists(req.ExpDir); err != nil {
		return BackpropResult{}, err
	}
	if !req.Verdict.IsValid() {
		return BackpropResult{}, fmt.Errorf("hypotree: invalid verdict %q (want KEEP|PRUNE|BRANCH)", req.Verdict)
	}
	nodeID := strings.TrimSpace(req.NodeID)
	if nodeID == "" {
		nodeID = strings.TrimSuffix(filepath.Base(req.ResultPath), filepath.Ext(req.ResultPath))
	}

	tel, err := LoadTelemetry(req.ResultPath)
	if err != nil {
		return BackpropResult{}, err
	}

	outcome := formatOutcomeSummary(tel, req.Lesson)
	specRef := strings.TrimSpace(req.SpecFile)
	if specRef == "" {
		specRef = fmt.Sprintf("experiment-spec-%s.md", nodeID)
	}
	knob := strings.TrimSpace(req.Knob)
	if knob == "" {
		knob = "(see spec)"
	}

	row := fmt.Sprintf("| **%s** | `%s` | `%s` | %s | `%s` |",
		nodeID, specRef, knob, outcome, req.Verdict)

	treePath := filepath.Join(req.ExpDir, "docs", "hypothesis-tree.md")
	res := BackpropResult{
		TreePath:  treePath,
		LedgerRow: row,
		Verdict:   req.Verdict,
		DryRun:    req.DryRun,
	}
	if req.DryRun {
		return res, nil
	}

	existing, err := os.ReadFile(treePath)
	if err != nil {
		return BackpropResult{}, fmt.Errorf("hypotree: read hypothesis tree %q: %w", treePath, err)
	}
	updated := strings.TrimRight(string(existing), "\n") + "\n" + row + "\n"
	if err := os.WriteFile(treePath, []byte(updated), 0o644); err != nil {
		return BackpropResult{}, fmt.Errorf("hypotree: update hypothesis tree %q: %w", treePath, err)
	}
	res.Updated = true
	return res, nil
}

// DiffRuns computes metric and stashed-artifact deltas between runA (baseline)
// and runB (candidate) for the requested arm and split (default: adaptive/heldout).
func DiffRuns(pathA, pathB, arm, split string) (DiffReport, error) {
	if strings.TrimSpace(arm) == "" {
		arm = "adaptive"
	}
	if strings.TrimSpace(split) == "" {
		split = "heldout"
	}
	telA, err := LoadTelemetry(pathA)
	if err != nil {
		return DiffReport{}, err
	}
	telB, err := LoadTelemetry(pathB)
	if err != nil {
		return DiffReport{}, err
	}
	sumA, okA := FindSummary(telA, arm, split)
	if !okA {
		return DiffReport{}, fmt.Errorf("hypotree: summary (%s/%s) not found in %q", arm, split, pathA)
	}
	sumB, okB := FindSummary(telB, arm, split)
	if !okB {
		return DiffReport{}, fmt.Errorf("hypotree: summary (%s/%s) not found in %q", arm, split, pathB)
	}

	setA := make(map[string]struct{}, len(telA.StashedLemmas))
	for _, a := range telA.StashedLemmas {
		setA[a.Name] = struct{}{}
	}
	setB := make(map[string]struct{}, len(telB.StashedLemmas))
	for _, b := range telB.StashedLemmas {
		setB[b.Name] = struct{}{}
	}

	var added, removed []string
	for name := range setB {
		if _, ok := setA[name]; !ok {
			added = append(added, name)
		}
	}
	for name := range setA {
		if _, ok := setB[name]; !ok {
			removed = append(removed, name)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)

	return DiffReport{
		RunAPath:           pathA,
		RunBPath:           pathB,
		Arm:                arm,
		Split:              split,
		PassRateDelta:      sumB.PassRate - sumA.PassRate,
		CompressionDelta:   sumB.MeanCompression - sumA.MeanCompression,
		ReuseDelta:         sumB.CrossTheoremReuse - sumA.CrossTheoremReuse,
		FullMFPTDelta:      sumB.FullMFPT - sumA.FullMFPT,
		MaxRetentionDelta:  sumB.MaxRetention - sumA.MaxRetention,
		TotalLLMCallsDelta: sumB.TotalLLMCalls - sumA.TotalLLMCalls,
		AddedArtifacts:     added,
		RemovedArtifacts:   removed,
	}, nil
}

// PlanPromotion builds a gated promotion plan for verified stashed artifacts
// from a completed run artifact.
//
// Gate invariant: Held-Out Adaptive PassRate >= 0.80, MaxRetention < 0.85,
// and at least 1 stashed artifact present.
func PlanPromotion(resultPath, targetPath string, dryRun bool) (PromotionPlan, error) {
	tel, err := LoadTelemetry(resultPath)
	if err != nil {
		return PromotionPlan{}, err
	}
	sum, ok := FindSummary(tel, "adaptive", "heldout")
	if !ok {
		return PromotionPlan{}, fmt.Errorf("hypotree: adaptive/heldout summary missing in %q", resultPath)
	}

	plan := PromotionPlan{
		ResultPath:    resultPath,
		TargetPath:    targetPath,
		DryRun:        dryRun,
		ArtifactCount: len(tel.StashedLemmas),
		Artifacts:     tel.StashedLemmas,
	}

	switch {
	case len(tel.StashedLemmas) == 0:
		plan.GatePassed = false
		plan.GateReason = "no stashed artifacts in run"
	case sum.PassRate < 0.80:
		plan.GatePassed = false
		plan.GateReason = fmt.Sprintf("heldout pass_rate %.2f < 0.80 gate", sum.PassRate)
	case sum.MaxRetention >= 0.85:
		plan.GatePassed = false
		plan.GateReason = fmt.Sprintf("heldout max_retention %.2f >= 0.85 gate", sum.MaxRetention)
	default:
		plan.GatePassed = true
		plan.GateReason = fmt.Sprintf("PASS (pass=%.0f%%, comp=%.1f%%, reuse=%.1f%%, mfpt=%.2f, max_ret=%.2f)",
			sum.PassRate*100, sum.MeanCompression*100, sum.CrossTheoremReuse*100, sum.FullMFPT, sum.MaxRetention)
	}

	if dryRun || !plan.GatePassed || strings.TrimSpace(targetPath) == "" {
		return plan, nil
	}

	// MVP promotion writes a deterministic, reviewable promotion manifest JSON
	// at targetPath; domain-specific Golden Master DB/Git merges are extension points.
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return PromotionPlan{}, fmt.Errorf("hypotree: mkdir promotion target: %w", err)
	}
	raw, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return PromotionPlan{}, err
	}
	if err := os.WriteFile(targetPath, raw, 0o644); err != nil {
		return PromotionPlan{}, fmt.Errorf("hypotree: write promotion manifest %q: %w", targetPath, err)
	}
	plan.PromotedFiles = []string{targetPath}
	return plan, nil
}

// CloneCoWDB creates an isolated Copy-on-Write (CoW) ephemeral copy of a Golden
// Master database file, returning the cloned path and a cleanup function.
func CloneCoWDB(masterPath string) (clonedPath string, cleanup func(), err error) {
	raw, err := os.ReadFile(masterPath)
	if err != nil {
		return "", nil, fmt.Errorf("hypotree: read golden master %q: %w", masterPath, err)
	}
	dir, err := os.MkdirTemp("", "hypo-tree-cow-*")
	if err != nil {
		return "", nil, fmt.Errorf("hypotree: create CoW overlay dir: %w", err)
	}
	dst := filepath.Join(dir, filepath.Base(masterPath))
	if err := os.WriteFile(dst, raw, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, fmt.Errorf("hypotree: write CoW clone: %w", err)
	}
	return dst, func() { _ = os.RemoveAll(dir) }, nil
}

func formatOutcomeSummary(tel RunTelemetry, lesson string) string {
	sum, ok := FindSummary(tel, "adaptive", "heldout")
	if !ok && len(tel.Summaries) > 0 {
		sum = tel.Summaries[0]
		ok = true
	}
	var parts []string
	if ok {
		parts = append(parts, fmt.Sprintf("Pass %.0f%%, Comp %.1f%%, Reuse %.1f%%, MFPT %.2f, MaxRet %.2f, Calls %d",
			sum.PassRate*100, sum.MeanCompression*100, sum.CrossTheoremReuse*100,
			sum.FullMFPT, sum.MaxRetention, sum.TotalLLMCalls))
	}
	if trimmed := strings.TrimSpace(lesson); trimmed != "" {
		parts = append(parts, trimmed)
	}
	return strings.Join(parts, " — ")
}
