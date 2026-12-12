package leanbench

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// MaxTouchedURNsPerTraversal caps recorded durable URNs per traversal to
	// avoid O(V^5) stalls in MFPTDelta entity suggestion computation (#36).
	MaxTouchedURNsPerTraversal = 6
	// EnforcedTraversalDepth keeps routing headroom (TraceMFPT >= 3.0).
	EnforcedTraversalDepth = 1
)

// TheoremRecord represents a stored :Declaration with direct dependencies.
type TheoremRecord struct {
	URN           string   `json:"urn"`
	QualifiedName string   `json:"qualified_name"`
	ModuleName    string   `json:"module_name"`
	FilePath      string   `json:"file_path"`
	LineStart     int      `json:"line_start"`
	LineEnd       int      `json:"line_end"`
	Signature     string   `json:"signature"`
	UsageExample  string   `json:"usage_example,omitempty"`
	SourceSlice   string   `json:"source_slice,omitempty"`
	DirectUses    []string `json:"direct_uses,omitempty"`
	TypeMentions  []string `json:"type_mentions,omitempty"`
}

// NeighborNode is a schema-bearing neighbor returned by lean_traverse_dag.
type NeighborNode struct {
	URN           string `json:"urn"`
	QualifiedName string `json:"qualified_name"`
	Relation      string `json:"relation"` // USES_IN_PROOF, MENTIONS_IN_TYPE, SEE_ALSO
	Signature     string `json:"signature"`
	UsageExample  string `json:"usage_example,omitempty"`
}

// TraverseResult is the bounded depth=1 neighborhood returned by lean_traverse_dag.
type TraverseResult struct {
	CenterURN   string         `json:"center_urn"`
	Depth       int            `json:"depth"`
	Neighbors   []NeighborNode `json:"neighbors"`
	TouchedURNs []string       `json:"touched_urns"`
}

// MemoryHit is a schema-bearing result returned by lean_search_memory.
type MemoryHit struct {
	URN           string `json:"urn"`
	QualifiedName string `json:"qualified_name"`
	Origin        string `json:"origin"`
	Signature     string `json:"signature"`
	UsageExample  string `json:"usage_example,omitempty"`
}

// StashLemmaRequest persists a newly discovered, kernel-verified reusable lemma.
type StashLemmaRequest struct {
	Name         string `json:"name"`
	Module       string `json:"module,omitempty"`
	Signature    string `json:"signature"`
	UsageExample string `json:"usage_example"`
	Code         string `json:"code"`
	ProvesURN    string `json:"proves_urn,omitempty"`
}

// StashLemmaResult confirms kernel verification and schema-bearing persistence.
type StashLemmaResult struct {
	URN         string           `json:"urn"`
	Stashed     bool             `json:"stashed"`
	CheckResult ProofCheckResult `json:"check_result"`
}

// AuditReport summarizes Tier 1-2 graph integrity checks on lean_dag.rl.
type AuditReport struct {
	Modules            int      `json:"modules"`
	Declarations       int      `json:"declarations"`
	Proofs             int      `json:"proofs"`
	OrphanDeclarations int      `json:"orphan_declarations"`
	OrphanProofs       int      `json:"orphan_proofs"`
	EmptySignatures    int      `json:"empty_signatures"`
	LocalImportCycles  int      `json:"local_import_cycles"`
	VerifiedAnchors    []string `json:"verified_anchors"`
	MissingAnchors     []string `json:"missing_anchors"`
	Pass               bool     `json:"pass"`
}

// DAGStore is the consumer-side persistence port for the 6-tool Lean toolbelt.
type DAGStore interface {
	GetTheorem(ctx context.Context, urn string) (TheoremRecord, error)
	TraverseNeighborhood(ctx context.Context, urn string, limit int) ([]NeighborNode, error)
	SearchMemory(ctx context.Context, query string, limit int) ([]MemoryHit, error)
	StashLemma(ctx context.Context, req StashLemmaRequest, check ProofCheckResult) (string, error)
	ReconcileKernelModule(ctx context.Context, graph KernelModuleGraph) (int, error)
	Audit(ctx context.Context, anchors []string) (AuditReport, error)
}

// Toolbelt exposes the 6 Lean 4 proof-simplification tools backed by a
// DAGStore and an isolated LeanOracle.
type Toolbelt struct {
	store     DAGStore
	oracle    LeanOracle
	corpusDir string
}

// NewToolbelt validates required dependencies at construction.
func NewToolbelt(store DAGStore, oracle LeanOracle, corpusDir string) (*Toolbelt, error) {
	if store == nil {
		return nil, errors.New("leanbench: store MUST NOT be nil")
	}
	if oracle == nil {
		return nil, errors.New("leanbench: oracle MUST NOT be nil")
	}
	return &Toolbelt{
		store:     store,
		oracle:    oracle,
		corpusDir: strings.TrimSpace(corpusDir),
	}, nil
}

// GetTheorem implements lean_get_theorem(urn): returns exact Lean signature,
// read-only file slice (if corpusDir is configured), and direct dependencies.
func (tb *Toolbelt) GetTheorem(ctx context.Context, urn string) (TheoremRecord, error) {
	trimmed := strings.TrimSpace(urn)
	if trimmed == "" {
		return TheoremRecord{}, errors.New("leanbench: urn MUST be non-empty")
	}
	rec, err := tb.store.GetTheorem(ctx, trimmed)
	if err != nil {
		return TheoremRecord{}, err
	}
	if tb.corpusDir != "" && rec.FilePath != "" && rec.LineStart > 0 {
		if slice, readErr := readSourceSlice(tb.corpusDir, rec.FilePath, rec.LineStart, rec.LineEnd); readErr == nil {
			rec.SourceSlice = slice
		}
	}
	return rec, nil
}

// TraverseDAG implements lean_traverse_dag(urn, depth): enforces depth=1 and
// caps recorded TouchedURNs to <= 6 durable theorem/lemma URNs.
func (tb *Toolbelt) TraverseDAG(ctx context.Context, urn string, _ int) (TraverseResult, error) {
	trimmed := strings.TrimSpace(urn)
	if trimmed == "" {
		return TraverseResult{}, errors.New("leanbench: urn MUST be non-empty")
	}
	neighbors, err := tb.store.TraverseNeighborhood(ctx, trimmed, MaxTouchedURNsPerTraversal)
	if err != nil {
		return TraverseResult{}, err
	}
	if len(neighbors) > MaxTouchedURNsPerTraversal {
		neighbors = neighbors[:MaxTouchedURNsPerTraversal]
	}

	touched := make([]string, 0, len(neighbors))
	for _, n := range neighbors {
		if n.URN != "" {
			touched = append(touched, n.URN)
		}
	}
	return TraverseResult{
		CenterURN:   trimmed,
		Depth:       EnforcedTraversalDepth,
		Neighbors:   neighbors,
		TouchedURNs: touched,
	}, nil
}

// CheckProof implements lean_check_proof: executes inside the isolated LeanOracle
// and enforces 0 errors, 0 sorry, and standard axioms only.
func (tb *Toolbelt) CheckProof(ctx context.Context, req ProofCheckRequest) (ProofCheckResult, error) {
	if strings.TrimSpace(req.TheoremName) == "" {
		return ProofCheckResult{}, errors.New("leanbench: theorem_name MUST be non-empty")
	}
	if strings.TrimSpace(req.CandidateCode) == "" {
		return ProofCheckResult{}, errors.New("leanbench: candidate_code MUST be non-empty")
	}
	res, err := tb.oracle.CheckProof(ctx, req)
	if err != nil {
		return ProofCheckResult{}, err
	}
	res.StandardAxiomsOnly = IsStandardAxiomSet(res.Axioms)
	if res.HasSorry || !res.StandardAxiomsOnly {
		res.Verified = false
	}
	return res, nil
}

// MeasureComplexity implements lean_measure_complexity: extracts kernel
// Expr.size and heartbeats alongside surface tactic counts.
func (tb *Toolbelt) MeasureComplexity(ctx context.Context, req ComplexityRequest) (ComplexityResult, error) {
	if strings.TrimSpace(req.TheoremName) == "" {
		return ComplexityResult{}, errors.New("leanbench: theorem_name MUST be non-empty")
	}
	return tb.oracle.MeasureComplexity(ctx, req)
}

// SearchMemory implements lean_search_memory(query): searches stashed verified
// lemmas and corpus declarations in lean_dag.rl.
func (tb *Toolbelt) SearchMemory(ctx context.Context, query string, limit int) ([]MemoryHit, error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return nil, errors.New("leanbench: query MUST be non-empty")
	}
	if limit <= 0 || limit > 20 {
		limit = 10
	}
	return tb.store.SearchMemory(ctx, trimmed, limit)
}

// StashLemma implements lean_stash_lemma: requires kernel verification (0 sorry,
// standard axioms only) AND schema-bearing inline signature + usage example
// before persisting into lean_dag.rl.
func (tb *Toolbelt) StashLemma(ctx context.Context, req StashLemmaRequest) (StashLemmaResult, error) {
	if strings.TrimSpace(req.Name) == "" {
		return StashLemmaResult{}, errors.New("leanbench: lemma name MUST be non-empty")
	}
	if strings.TrimSpace(req.Signature) == "" {
		return StashLemmaResult{}, errors.New("leanbench: signature MUST be inline and non-empty (no pointer-only hubs)")
	}
	if strings.TrimSpace(req.UsageExample) == "" {
		return StashLemmaResult{}, errors.New("leanbench: usage_example MUST be non-empty (schema-bearing hub)")
	}
	if strings.TrimSpace(req.Code) == "" {
		return StashLemmaResult{}, errors.New("leanbench: code MUST be non-empty")
	}

	check, err := tb.CheckProof(ctx, ProofCheckRequest{
		Module:        req.Module,
		TheoremName:   req.Name,
		CandidateCode: req.Code,
	})
	if err != nil {
		return StashLemmaResult{}, err
	}
	if !check.Verified {
		return StashLemmaResult{
			Stashed:     false,
			CheckResult: check,
		}, fmt.Errorf("leanbench: cannot stash unverified lemma %q (has_sorry=%v standard_axioms=%v)", req.Name, check.HasSorry, check.StandardAxiomsOnly)
	}

	urn, err := tb.store.StashLemma(ctx, req, check)
	if err != nil {
		return StashLemmaResult{}, err
	}
	return StashLemmaResult{
		URN:         urn,
		Stashed:     true,
		CheckResult: check,
	}, nil
}

func readSourceSlice(corpusDir, relPath string, lineStart, lineEnd int) (string, error) {
	cleanRel := filepath.Clean(filepath.FromSlash(relPath))
	if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
		return "", errors.New("leanbench: invalid relative source path")
	}
	raw, err := os.ReadFile(filepath.Join(corpusDir, cleanRel))
	if err != nil {
		return "", err
	}
	lines := strings.Split(string(raw), "\n")
	if lineStart < 1 {
		lineStart = 1
	}
	if lineEnd < lineStart || lineEnd > len(lines) {
		lineEnd = lineStart + 60
		if lineEnd > len(lines) {
			lineEnd = len(lines)
		}
	}
	if lineStart > len(lines) {
		return "", errors.New("leanbench: lineStart out of bounds")
	}
	return strings.Join(lines[lineStart-1:lineEnd], "\n"), nil
}
