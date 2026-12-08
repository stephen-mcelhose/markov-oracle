package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
)

const (
	IntentDiscover     = "discover"
	IntentSymbolDetail = "symbol_detail"
	IntentWiki         = "wiki"
	IntentRules        = "rules"
	IntentCypher       = "cypher"

	defaultTraverseLimit = 10
)

// TraverseInput defines the request DTO for TraverseMathGraph.
// Both ADK-Go and MCP infer their JSON schemas directly from these struct tags.
type TraverseInput struct {
	Intent   string         `json:"intent,omitempty" jsonschema:"Traversal mode: discover, symbol_detail, wiki, rules, or cypher. Defaults to discover when query is set, symbol_detail when symbol is set, or cypher when cypher is set."`
	Query    string         `json:"query,omitempty" jsonschema:"Natural-language, keyword, or anti-term search query for discover or wiki intents (or fallback symbol name for symbol_detail)."`
	Symbol   string         `json:"symbol,omitempty" jsonschema:"Symbol URN, qualified name (e.g. reduce.Lump), or bare name for symbol_detail intent."`
	Scope    string         `json:"scope,omitempty" jsonschema:"Rule scope filter for rules intent (e.g. fallible_boundary, pure_math_op, tests, docs, workspace)."`
	Modality string         `json:"modality,omitempty" jsonschema:"RFC 2119 modality filter for rules intent (MUST, MUST_NOT, SHOULD, SHOULD_NOT, MAY)."`
	Cypher   string         `json:"cypher,omitempty" jsonschema:"Read-only Cypher statement for cypher intent."`
	Params   map[string]any `json:"params,omitempty" jsonschema:"Named parameter bindings for Cypher queries."`
	Limit    int            `json:"limit,omitempty" jsonschema:"Maximum number of results to return; defaults to 10 for discover and wiki."`
}

// TraverseOutput carries the structured knowledge graph traversal result.
type TraverseOutput struct {
	Intent           string                  `json:"intent"`
	Operators        []graph.OperatorSummary `json:"operators,omitempty"`
	Operator         *graph.OperatorCard     `json:"operator,omitempty"`
	Knowledge        []graph.KnowledgeHit    `json:"knowledge,omitempty"`
	Rules            []graph.RuleHit         `json:"rules,omitempty"`
	ShapeConstraints []graph.ShapeHit        `json:"shape_constraints,omitempty"`
	CypherResult     *graph.CypherResult     `json:"cypher_result,omitempty"`
	Warnings         []string                `json:"warnings,omitempty"`
}

// TraverseMathGraph dispatches a single read-only knowledge graph traversal
// according to the resolved intent.
func (s *Service) TraverseMathGraph(ctx context.Context, in TraverseInput) (out TraverseOutput, retErr error) {
	start := time.Now()
	defer func() {
		status := provenance.StatusCommitted
		errMsg := ""
		if retErr != nil {
			status = provenance.StatusError
			errMsg = retErr.Error()
		}
		var touched []string
		if out.Operator != nil {
			touched = append(touched, out.Operator.ID)
		}
		for _, op := range out.Operators {
			touched = append(touched, op.ID)
		}
		intent := out.Intent
		if intent == "" {
			intent, _ = resolveTraverseIntent(in)
		}
		s.provenance.Record(provenance.ToolCallRecord{
			SessionID:   provenance.SessionIDFromContext(ctx),
			ToolName:    "traverse_math_graph",
			Intent:      intent,
			Status:      status,
			TouchedURNs: touched,
			Duration:    time.Since(start),
			Error:       errMsg,
		})
	}()

	return s.traverseMathGraphInner(ctx, in)
}

func (s *Service) traverseMathGraphInner(ctx context.Context, in TraverseInput) (TraverseOutput, error) {
	ctx = effectiveContext(ctx)
	if err := ctx.Err(); err != nil {
		return TraverseOutput{}, err
	}

	intent, err := resolveTraverseIntent(in)
	if err != nil {
		return TraverseOutput{}, err
	}

	out := TraverseOutput{Intent: intent}

	switch intent {
	case IntentDiscover:
		query := strings.TrimSpace(in.Query)
		if query == "" {
			return TraverseOutput{}, fmt.Errorf("%w: discover intent MUST provide a non-empty query", ErrInvalidInput)
		}
		limit := effectiveLimit(in.Limit, defaultTraverseLimit)
		ops, err := s.reader.FindOperators(query, limit)
		if err != nil {
			return TraverseOutput{}, err
		}
		knowledge, err := s.reader.SearchKnowledge(query, limit)
		if err != nil {
			return TraverseOutput{}, err
		}
		out.Operators = ops
		out.Knowledge = knowledge
		return out, nil

	case IntentSymbolDetail:
		target := strings.TrimSpace(in.Symbol)
		if target == "" {
			target = strings.TrimSpace(in.Query)
		}
		if target == "" {
			return TraverseOutput{}, fmt.Errorf("%w: symbol_detail intent MUST provide symbol or query", ErrInvalidInput)
		}
		card, err := s.reader.OperatorContext(target)
		if err != nil {
			return TraverseOutput{}, err
		}
		out.Operator = card
		return out, nil

	case IntentWiki:
		query := strings.TrimSpace(in.Query)
		if query == "" {
			return TraverseOutput{}, fmt.Errorf("%w: wiki intent MUST provide a non-empty query", ErrInvalidInput)
		}
		limit := effectiveLimit(in.Limit, defaultTraverseLimit)
		knowledge, err := s.reader.SearchKnowledge(query, limit)
		if err != nil {
			return TraverseOutput{}, err
		}
		out.Knowledge = knowledge
		return out, nil

	case IntentRules:
		limit := in.Limit
		if limit < 0 {
			limit = 0
		}
		rules, shapes, err := s.reader.RulesForScope(strings.TrimSpace(in.Scope), strings.TrimSpace(in.Modality), limit)
		if err != nil {
			return TraverseOutput{}, err
		}
		out.Rules = rules
		out.ShapeConstraints = shapes
		return out, nil

	case IntentCypher:
		cypher := strings.TrimSpace(in.Cypher)
		if cypher == "" {
			return TraverseOutput{}, fmt.Errorf("%w: cypher intent MUST provide a non-empty cypher statement", ErrInvalidInput)
		}
		res, err := s.reader.RunReadCypher(cypher, in.Params)
		if err != nil {
			return TraverseOutput{}, err
		}
		out.CypherResult = res
		return out, nil

	default:
		return TraverseOutput{}, fmt.Errorf("%w: unknown traverse intent %q", ErrInvalidInput, intent)
	}
}

func resolveTraverseIntent(in TraverseInput) (string, error) {
	if intent := strings.ToLower(strings.TrimSpace(in.Intent)); intent != "" {
		return intent, nil
	}
	if strings.TrimSpace(in.Query) != "" {
		return IntentDiscover, nil
	}
	if strings.TrimSpace(in.Symbol) != "" {
		return IntentSymbolDetail, nil
	}
	if strings.TrimSpace(in.Cypher) != "" {
		return IntentCypher, nil
	}
	if strings.TrimSpace(in.Scope) != "" || strings.TrimSpace(in.Modality) != "" {
		return IntentRules, nil
	}
	return "", fmt.Errorf("%w: intent MUST be specified or inferable from query, symbol, or cypher", ErrInvalidInput)
}

func effectiveLimit(requested, fallback int) int {
	if requested <= 0 {
		return fallback
	}
	return requested
}
