package tools

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/sandbox"
)

var (
	// ErrInvalidInput reports a malformed or incomplete tool request.
	ErrInvalidInput = errors.New("tools: invalid input")
	// ErrNilDependency reports a nil GraphReader or CodeRunner passed to NewService.
	ErrNilDependency = errors.New("tools: nil dependency")
)

// GraphReader is the read-only knowledge graph boundary consumed by Service.
type GraphReader interface {
	FindOperators(query string, limit int) ([]graph.OperatorSummary, error)
	OperatorContext(symbolIDOrName string) (*graph.OperatorCard, error)
	SearchKnowledge(query string, limit int) ([]graph.KnowledgeHit, error)
	RulesForScope(scope string, modality string, limit int) ([]graph.RuleHit, []graph.ShapeHit, error)
	InvariantsForSymbols(symbolIDs []string) ([]graph.SymbolInvariants, error)
	AllAntiTerms() ([]string, error)
	RunReadCypher(cypher string, params map[string]any) (*graph.CypherResult, error)
}

// CodeRunner is the sandboxed Go execution boundary consumed by Service.
type CodeRunner interface {
	Run(ctx context.Context, req sandbox.RunRequest) (*sandbox.RunResult, error)
}

var (
	_ GraphReader = (*graph.ReadStore)(nil)
	_ CodeRunner  = (*sandbox.Runner)(nil)
)

// Service orchestrates the three core oracle tools (TraverseMathGraph,
// CheckInvariants, RunMarkovGo) over read-only graph and sandbox boundaries.
type Service struct {
	reader GraphReader
	runner CodeRunner
}

// NewService constructs a Service after validating that reader and runner are non-nil.
func NewService(reader GraphReader, runner CodeRunner) (*Service, error) {
	if reader == nil {
		return nil, fmt.Errorf("%w: reader MUST NOT be nil", ErrNilDependency)
	}
	if runner == nil {
		return nil, fmt.Errorf("%w: runner MUST NOT be nil", ErrNilDependency)
	}
	return &Service{
		reader: reader,
		runner: runner,
	}, nil
}

func effectiveContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func trimNonEmpty(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func dedupSortedStrings(groups ...[]string) []string {
	seen := make(map[string]struct{})
	for _, group := range groups {
		for _, raw := range group {
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" {
				continue
			}
			seen[trimmed] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
