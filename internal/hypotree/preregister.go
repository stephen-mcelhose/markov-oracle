package hypotree

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var reValidNodeID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,47}$`)

// PreRegister renders and (unless DryRun) writes a pre-registered single-knob
// experiment specification file inside spec.ExpDir.
func PreRegister(spec PreRegisterSpec) (PreRegisterResult, error) {
	if err := ValidateDirExists(spec.ExpDir); err != nil {
		return PreRegisterResult{}, err
	}
	nodeID := strings.TrimSpace(spec.NodeID)
	if !reValidNodeID.MatchString(nodeID) {
		return PreRegisterResult{}, fmt.Errorf("hypotree: invalid node id %q", nodeID)
	}
	if strings.TrimSpace(spec.Knob) == "" {
		return PreRegisterResult{}, errors.New("hypotree: --knob MUST be non-empty (single-knob cadence)")
	}
	if strings.TrimSpace(spec.FalsificationExpr) == "" {
		return PreRegisterResult{}, errors.New("hypotree: --falsification MUST be non-empty")
	}

	hypothesis := strings.TrimSpace(spec.Hypothesis)
	if hypothesis == "" {
		hypothesis = fmt.Sprintf("Turning knob `%s` improves held-out performance over ancestor baseline without violating safety invariants.", spec.Knob)
	}

	var heldBlock strings.Builder
	if len(spec.HeldConstant) == 0 {
		heldBlock.WriteString("- *(All other parameters held identical to parent node)*\n")
	} else {
		for _, item := range spec.HeldConstant {
			if t := strings.TrimSpace(item); t != "" {
				heldBlock.WriteString("- `")
				heldBlock.WriteString(t)
				heldBlock.WriteString("`\n")
			}
		}
	}

	suiteLine := "*(to be attached via `--suite`)*"
	if s := strings.TrimSpace(spec.SuitePath); s != "" {
		suiteLine = fmt.Sprintf("`%s`", s)
	}

	content := fmt.Sprintf(`# Pre-Registered Experiment Spec — Node %s

**Status:** Pre-Registered (Locked prior to paid LLM or compute execution)  
**Date (UTC):** %s  
**Track Directory:** `+"`%s`"+`  
**Suite Manifest:** %s  

---

## 1. Independent Variable (Single Knob Turned)
- **Knob (`+"`Δθ`"+`):** `+"`%s`"+`

## 2. Controlled Invariants (Held Strictly Constant)
%s
## 3. Falsifiable Hypothesis
%s

## 4. Explicit Falsification Bar
This node is **DISCONFIRMED (PRUNE)** if the following predicate evaluates to true on Held-Out telemetry:
`+"```text\n%s\n```"+`
`, nodeID, time.Now().UTC().Format(time.RFC3339), spec.ExpDir, suiteLine, spec.Knob, heldBlock.String(), hypothesis, spec.FalsificationExpr)

	specPath := filepath.Join(spec.ExpDir, fmt.Sprintf("experiment-spec-%s.md", nodeID))
	res := PreRegisterResult{
		SpecPath: specPath,
		NodeID:   nodeID,
		DryRun:   spec.DryRun,
		Content:  content,
	}
	if spec.DryRun {
		return res, nil
	}
	if err := os.WriteFile(specPath, []byte(content), 0o644); err != nil {
		return PreRegisterResult{}, fmt.Errorf("hypotree: write spec %q: %w", specPath, err)
	}
	return res, nil
}
