package hypotree

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// LoadSuite reads and parses a declarative JSON benchmark suite manifest.
func LoadSuite(path string) (SuiteManifest, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return SuiteManifest{}, errors.New("hypotree: suite path MUST be non-empty")
	}
	raw, err := os.ReadFile(trimmed)
	if err != nil {
		return SuiteManifest{}, fmt.Errorf("hypotree: read suite %q: %w", trimmed, err)
	}
	var m SuiteManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return SuiteManifest{}, fmt.Errorf("hypotree: parse suite %q: %w", trimmed, err)
	}
	return m, nil
}

// StaticSuiteChecker is the MVP implementation of BaselineChecker.
// It validates declarative suite schema, unique item IDs, non-empty baseline
// artifacts, and presence of both train and heldout splits.
//
// Extension Point: swap in a domain-specific BaselineChecker (e.g. Lean 4
// Docker kernel oracle, `go test -race`, or ML evaluator) for live execution.
type StaticSuiteChecker struct{}

// CheckBaselines validates manifest invariants without invoking external tools.
func (StaticSuiteChecker) CheckBaselines(_ context.Context, manifest SuiteManifest) (BaselineCheckReport, error) {
	rep := BaselineCheckReport{
		SuiteName:   manifest.SuiteName,
		Domain:      manifest.Domain,
		CheckerMode: "mvp_static_schema",
		TotalItems:  len(manifest.Items),
		Diagnostics: make(map[string]string),
	}
	if strings.TrimSpace(manifest.SuiteName) == "" {
		rep.Diagnostics["suite_name"] = "suite_name MUST be non-empty"
	}
	if manifest.Domain != "" && !manifest.Domain.IsValid() {
		rep.Diagnostics["domain"] = fmt.Sprintf("unsupported domain %q", manifest.Domain)
	}
	if len(manifest.Items) == 0 {
		rep.Diagnostics["items"] = "suite MUST contain at least one item"
	}

	seen := make(map[string]struct{}, len(manifest.Items))
	for _, it := range manifest.Items {
		id := strings.TrimSpace(it.ID)
		if id == "" {
			rep.Diagnostics["item_id"] = "every item MUST have a non-empty id"
			continue
		}
		if _, dup := seen[id]; dup {
			rep.Diagnostics[id] = "duplicate item id"
		}
		seen[id] = struct{}{}

		switch it.Split {
		case "train":
			rep.TrainItems++
		case "heldout":
			rep.HeldOutItems++
		default:
			rep.Diagnostics[id] = fmt.Sprintf("invalid split %q (want train|heldout)", it.Split)
		}
		if strings.TrimSpace(it.Name) == "" {
			rep.Diagnostics[id] = "item name MUST be non-empty"
		}
		if strings.TrimSpace(it.BaselineCode) == "" {
			rep.Diagnostics[id] = "baseline_code MUST be non-empty"
		}
	}

	if rep.TrainItems == 0 {
		rep.Diagnostics["train_split"] = "suite MUST contain at least 1 train item"
	}
	if rep.HeldOutItems == 0 {
		rep.Diagnostics["heldout_split"] = "suite MUST contain at least 1 heldout item"
	}

	rep.Passed = len(rep.Diagnostics) == 0
	if rep.Passed {
		rep.Diagnostics = nil
	}
	return rep, nil
}

// DryRun checks pre-flight readiness for an experiment track with zero LLM spend.
func DryRun(ctx context.Context, req DryRunRequest, checker BaselineChecker) (DryRunReport, error) {
	if err := ValidateDirExists(req.ExpDir); err != nil {
		return DryRunReport{}, err
	}
	if checker == nil {
		checker = StaticSuiteChecker{}
	}

	rep := DryRunReport{
		Status:       "dry_run_ok",
		ExpDir:       req.ExpDir,
		LLMCallsMade: 0,
	}

	if spec := strings.TrimSpace(req.SpecPath); spec != "" {
		if info, err := os.Stat(spec); err == nil && !info.IsDir() {
			rep.SpecExists = true
		} else {
			return DryRunReport{}, fmt.Errorf("hypotree: pre-registered spec missing at %q", spec)
		}
	}

	if suitePath := strings.TrimSpace(req.SuitePath); suitePath != "" {
		m, err := LoadSuite(suitePath)
		if err != nil {
			return DryRunReport{}, err
		}
		bRep, err := checker.CheckBaselines(ctx, m)
		if err != nil {
			return DryRunReport{}, err
		}
		if !bRep.Passed {
			return DryRunReport{}, fmt.Errorf("hypotree: suite baseline validation failed: %v", bRep.Diagnostics)
		}
		rep.SuiteValid = true
	}

	if dbPath := strings.TrimSpace(req.DBPath); dbPath != "" {
		if info, err := os.Stat(dbPath); err == nil && !info.IsDir() {
			rep.DBExists = true
		}
	}

	return rep, nil
}
