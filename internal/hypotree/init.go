package hypotree

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var reValidSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)

// InitTrack scaffolds an isolated, self-contained experiment track directory
// under BaseDir/<Slug> with Arbor-aligned documentation and folder structure.
func InitTrack(req InitRequest) (InitResult, error) {
	slug := strings.TrimSpace(req.Slug)
	if !reValidSlug.MatchString(slug) {
		return InitResult{}, fmt.Errorf("hypotree: invalid slug %q (MUST match ^[a-z0-9][a-z0-9-]{1,62}$)", slug)
	}
	domain := req.Domain
	if domain == "" {
		domain = DomainLean4
	}
	if !domain.IsValid() {
		return InitResult{}, fmt.Errorf("hypotree: unsupported domain %q (want lean4|code|ml|eval)", domain)
	}
	baseDir := strings.TrimSpace(req.BaseDir)
	if baseDir == "" {
		baseDir = "experiments"
	}
	oracleKind := strings.TrimSpace(req.OracleKind)
	if oracleKind == "" {
		oracleKind = "docker"
	}

	trackDir := filepath.Join(baseDir, slug)
	if !req.DryRun && !req.Force {
		if _, err := os.Stat(trackDir); err == nil {
			return InitResult{}, fmt.Errorf("hypotree: track directory %q already exists (pass --force to overwrite)", trackDir)
		}
	}

	files := buildTrackTemplates(slug, domain, req.ParentTrack, oracleKind, req.OracleImage)
	relPaths := make([]string, 0, len(files)+2)
	for rel := range files {
		relPaths = append(relPaths, rel)
	}
	relPaths = append(relPaths, "results/.gitkeep", "suites/.gitkeep")
	sort.Strings(relPaths)

	res := InitResult{
		TrackDir:     trackDir,
		Slug:         slug,
		Domain:       domain,
		DryRun:       req.DryRun,
		PlannedFiles: relPaths,
	}
	if req.DryRun {
		return res, nil
	}

	for _, rel := range relPaths {
		fullPath := filepath.Join(trackDir, rel)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			return InitResult{}, fmt.Errorf("hypotree: mkdir %q: %w", filepath.Dir(fullPath), err)
		}
		content := files[rel]
		if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
			return InitResult{}, fmt.Errorf("hypotree: write %q: %w", fullPath, err)
		}
	}
	return res, nil
}

func buildTrackTemplates(slug string, domain Domain, parent, oracleKind, oracleImage string) map[string]string {
	parentLine := "Root"
	if strings.TrimSpace(parent) != "" {
		parentLine = parent
	}
	oracleLine := oracleKind
	if strings.TrimSpace(oracleImage) != "" {
		oracleLine = fmt.Sprintf("%s (`%s`)", oracleKind, oracleImage)
	}

	return map[string]string{
		"OVERVIEW.md": fmt.Sprintf(`# %s — Experiment Track Overview

> **Domain:** `+"`%s`"+` | **Parent Track:** `+"`%s`"+` | **Oracle:** %s

## 1. Core Problem
State the pathology or performance gap this experiment track addresses.

## 2. Guiding Hypothesis
State the falsifiable hypothesis tested across iterations in this track.

## 3. Navigating This Track
- **Hypothesis & Literature:** [docs/hypothesis.md](docs/hypothesis.md)
- **Architecture:** [docs/architecture.md](docs/architecture.md)
- **Evaluations:** [docs/evals.md](docs/evals.md)
- **Hypothesis Tree Ledger:** [docs/hypothesis-tree.md](docs/hypothesis-tree.md)
- **Glossary:** [docs/glossary.md](docs/glossary.md)
- **Governance Contract:** [AGENTS.md](AGENTS.md)
- **Findings:** [findings.md](findings.md)
`, slug, domain, parentLine, oracleLine),

		"README.md": fmt.Sprintf(`# %s — Quick Start Runbook

Managed by `+"`hypo-tree exp`"+`.

`+"```bash"+`
# 1. Pre-register a single-knob iteration
hypo-tree exp pre-register --exp experiments/%s --node iter1 --knob "policy=baseline" --falsification "pass_rate < 0.80"

# 2. Validate declarative benchmark baselines (zero LLM spend)
hypo-tree exp check-baselines --exp experiments/%s --suite experiments/%s/suites/baseline.json

# 3. Pre-flight dry-run
hypo-tree exp dry-run --exp experiments/%s --spec experiments/%s/experiment-spec-iter1.md

# 4. Backpropagate run telemetry into the hypothesis tree
hypo-tree exp backpropagate --exp experiments/%s --node iter1 --result experiments/%s/results/iter1_run.json --verdict KEEP
`+"```"+`
`, slug, slug, slug, slug, slug, slug, slug, slug),

		"AGENTS.md": fmt.Sprintf(`# Experiment Execution Contract (%s)

1. **Pre-Registration Mandatory:** Commit `+"`experiment-spec-<node>.md`"+` BEFORE any paid LLM or compute run.
2. **Single-Knob Cadence:** Turn exactly one variable per iteration; hold all other invariants fixed.
3. **Fail-Closed Baselines:** Run `+"`hypo-tree exp check-baselines`"+` before every new suite run.
4. **Copy-on-Write Isolation:** Never mutate Golden Master state in place; run inside ephemeral overlays.
5. **Secrets Hygiene:** Never print, log, hardcode, or commit `+"`.env`"+` values or credentials.
6. **Verbatim Backpropagation:** Preserve raw JSON in `+"`results/`"+` and log causal Lessons Learned in `+"`findings.md`"+`.
`, slug),

		"findings.md": fmt.Sprintf(`# Longitudinal Findings — %s

| Node | Knob | Arm | Pass | Compression | Reuse | Full MFPT | Max Ret. | Verdict |
| :--- | :--- | :--- | ---: | ---: | ---: | ---: | ---: | :---: |
`, slug),

		"docs/architecture.md": fmt.Sprintf("# %s — System Architecture\n\n- **Domain:** `%s`\n- **Oracle Boundary:** %s\n- **Isolation:** Copy-on-Write (CoW) ephemeral working overlay per run.\n", slug, domain, oracleLine),
		"docs/hypothesis.md":   fmt.Sprintf("# %s — Guiding Hypothesis\n\nDefine the core falsifiable hypothesis, operational metrics, and literature grounding.\n", slug),
		"docs/evals.md":        fmt.Sprintf("# %s — Evaluation Methodology & Suites\n\nDocument stratified train/held-out suites (`suites/*.json`), metrics, and bootstrap CI rules.\n", slug),
		"docs/hypothesis-tree.md": fmt.Sprintf(`# %s — Guided Hypothesis Tree Ledger

**Parent Track:** %s

| Node ID | Spec File | Knob Turned | Realized Outcome | Verdict |
| :--- | :--- | :--- | :--- | :---: |
`, slug, parentLine),
		"docs/glossary.md": fmt.Sprintf("# %s — Domain Glossary\n\nOrganize by domain tier; sort leaf terms lexicographically.\n", slug),
	}
}

// ValidateDirExists checks that an experiment track directory exists.
func ValidateDirExists(dir string) error {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return errors.New("hypotree: --exp directory MUST be non-empty")
	}
	info, err := os.Stat(trimmed)
	if err != nil {
		return fmt.Errorf("hypotree: experiment directory %q unavailable: %w", trimmed, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("hypotree: %q is not a directory", trimmed)
	}
	return nil
}
