package leanbench

import (
	"bytes"
	"context"
	"strings"
	"time"
)

// Exact delimiter lines emitted by the Lean 4 kernel oracle metaprogram.
const (
	OracleMarkerBegin = "MARKOV_LEAN_BEGIN"
	OracleMarkerEnd   = "MARKOV_LEAN_END"
)

var allowedStandardAxioms = map[string]struct{}{
	"propext":          {},
	"Quot.sound":       {},
	"Classical.choice": {},
}

// LeanOracle verifies Lean 4 proofs and extracts kernel-exact metrics and
// constant dependencies via an isolated Lean 4 environment.
type LeanOracle interface {
	CheckProof(ctx context.Context, req ProofCheckRequest) (ProofCheckResult, error)
	MeasureComplexity(ctx context.Context, req ComplexityRequest) (ComplexityResult, error)
	ExportModuleGraph(ctx context.Context, moduleName string) (KernelModuleGraph, error)
}

// ProofCheckRequest specifies a candidate proof to verify inside the Lean kernel.
type ProofCheckRequest struct {
	Module        string        `json:"module,omitempty"`
	TheoremName   string        `json:"theorem_name"`
	CandidateCode string        `json:"candidate_code"`
	Timeout       time.Duration `json:"timeout,omitempty"`
}

// ProofCheckResult captures kernel-verified proof validity, axioms, AST size,
// deterministic Lean 4 heartbeats (never wall-clock ms), and operational timing.
type ProofCheckResult struct {
	Verified           bool     `json:"verified"`
	HasSorry           bool     `json:"has_sorry"`
	Axioms             []string `json:"axioms"`
	StandardAxiomsOnly bool     `json:"standard_axioms_only"`
	ExprSize           int      `json:"expr_size"`
	Heartbeats         int      `json:"heartbeats"`
	RawHeartbeats      int      `json:"raw_heartbeats,omitempty"`
	WallClockMs        int      `json:"wall_clock_ms,omitempty"`
	UsedConstants      []string `json:"used_constants,omitempty"`
	Diagnostics        string   `json:"diagnostics,omitempty"`
}

// ComplexityRequest specifies a theorem whose kernel complexity should be measured.
type ComplexityRequest struct {
	Module      string        `json:"module,omitempty"`
	TheoremName string        `json:"theorem_name"`
	SourceCode  string        `json:"source_code,omitempty"`
	Timeout     time.Duration `json:"timeout,omitempty"`
}

// ComplexityResult combines kernel Expr.size and deterministic Lean 4 heartbeats
// with operational wall-clock timing and surface tactic counts.
type ComplexityResult struct {
	TheoremName   string `json:"theorem_name"`
	ExprSize      int    `json:"expr_size"`
	Heartbeats    int    `json:"heartbeats"`
	RawHeartbeats int    `json:"raw_heartbeats,omitempty"`
	WallClockMs   int    `json:"wall_clock_ms,omitempty"`
	TacticCount   int    `json:"tactic_count"`
	ProofLines    int    `json:"proof_lines"`
}

// IsParetoImprovement returns true iff the candidate proof strictly improves at
// least one of (ExprSize, Heartbeats) without regressing the other.
// When baseHB <= 0 (e.g. legacy mock or unmeasured baseline), only ExprSize is gated.
func IsParetoImprovement(baseExpr, candExpr, baseHB, candHB int) bool {
	if baseExpr <= 0 || candExpr <= 0 {
		return false
	}
	if candExpr > baseExpr {
		return false
	}
	if baseHB > 0 {
		if candHB <= 0 || candHB > baseHB {
			return false
		}
		return candExpr < baseExpr || candHB < baseHB
	}
	return candExpr < baseExpr
}

// KernelDeclaration captures kernel-exact constant info for DAG reconciliation.
type KernelDeclaration struct {
	QualifiedName string   `json:"qualified_name"`
	KernelKind    string   `json:"kernel_kind"`
	IsProp        bool     `json:"is_prop"`
	ExprSize      int      `json:"expr_size"`
	Axioms        []string `json:"axioms,omitempty"`
	TypeUses      []string `json:"type_uses,omitempty"`
	ProofUses     []string `json:"proof_uses,omitempty"`
}

// KernelModuleGraph holds all kernel-extracted declarations for a Lean module.
type KernelModuleGraph struct {
	Module       string              `json:"module"`
	Declarations []KernelDeclaration `json:"declarations"`
}

// IsStandardAxiomSet returns true iff every axiom in axioms belongs to
// {propext, Quot.sound, Classical.choice} (rejecting sorryAx and custom axioms).
func IsStandardAxiomSet(axioms []string) bool {
	for _, ax := range axioms {
		trimmed := strings.TrimSpace(ax)
		if trimmed == "" {
			continue
		}
		if _, ok := allowedStandardAxioms[trimmed]; !ok {
			return false
		}
	}
	return true
}

// ExtractOracleJSON extracts the JSON payload enclosed between exact
// MARKOV_LEAN_BEGIN and MARKOV_LEAN_END delimiter lines.
func ExtractOracleJSON(output string) ([]byte, bool) {
	lines := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	inBlock := false
	var buf bytes.Buffer
	found := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == OracleMarkerBegin {
			inBlock = true
			buf.Reset()
			continue
		}
		if trimmed == OracleMarkerEnd && inBlock {
			found = true
			break
		}
		if inBlock {
			buf.WriteString(line)
			buf.WriteByte('\n')
		}
	}
	if !found {
		return nil, false
	}
	payload := bytes.TrimSpace(buf.Bytes())
	if len(payload) == 0 {
		return nil, false
	}
	return payload, true
}
