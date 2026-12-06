package tools

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/graph"
	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
	"github.com/stephen-mcelhose/markov-oracle/internal/verify"
)

// CheckInvariantsInput defines the request DTO for CheckInvariants.
type CheckInvariantsInput struct {
	Symbols         []string               `json:"symbols,omitempty" jsonschema:"Symbol URNs, qualified names (e.g. reduce.Lump), or bare names whose contracts and PROVES invariants to inspect."`
	Scope           string                 `json:"scope,omitempty" jsonschema:"Optional rule scope filter (e.g. fallible_boundary, pure_math_op, tests, docs, workspace)."`
	Modality        string                 `json:"modality,omitempty" jsonschema:"Optional RFC 2119 modality filter (MUST, MUST_NOT, SHOULD, SHOULD_NOT, MAY)."`
	Witness         *verify.WitnessPayload `json:"witness,omitempty" jsonschema:"Optional numerical witness payload to verify against collected PROVES invariants and extra_invariants."`
	ExtraInvariants []string               `json:"extra_invariants,omitempty" jsonschema:"Additional invariant IDs or checker names to evaluate alongside resolved symbol invariants."`
}

// SymbolContract summarizes the preconditions, sentinel errors, invariants,
// and governing rules attached to one resolved symbol.
type SymbolContract struct {
	SymbolID      string               `json:"symbol_id"`
	QualifiedName string               `json:"qualified_name"`
	Precondition  string               `json:"precondition,omitempty"`
	Throws        []graph.ErrorRef     `json:"throws,omitempty"`
	Invariants    []graph.InvariantRef `json:"invariants,omitempty"`
	Rules         []graph.RuleHit      `json:"rules,omitempty"`
	Facts         []graph.FactRef      `json:"facts,omitempty"`
}

// CheckInvariantsOutput bundles resolved symbol contracts, governing rules and
// SHACL constraints, and optional numerical invariant verdicts.
type CheckInvariantsOutput struct {
	Contracts        []SymbolContract          `json:"contracts,omitempty"`
	Rules            []graph.RuleHit           `json:"rules,omitempty"`
	ShapeConstraints []graph.ShapeHit          `json:"shape_constraints,omitempty"`
	Verdicts         []verify.InvariantVerdict `json:"verdicts,omitempty"`
	AllPassed        bool                      `json:"all_passed"`
	Warnings         []string                  `json:"warnings,omitempty"`
}

// CheckInvariants resolves symbol contracts, gathers deduplicated governing
// rules and shape constraints, and optionally evaluates numerical invariants
// against a supplied witness payload.
func (s *Service) CheckInvariants(ctx context.Context, in CheckInvariantsInput) (out CheckInvariantsOutput, retErr error) {
	start := time.Now()
	defer func() {
		status := provenance.StatusCommitted
		errMsg := ""
		if retErr != nil {
			status = provenance.StatusError
			errMsg = retErr.Error()
		}
		var touched []string
		for _, c := range out.Contracts {
			if c.SymbolID != "" {
				touched = append(touched, c.SymbolID)
			}
		}
		s.provenance.Record(provenance.ToolCallRecord{
			SessionID:   provenance.SessionIDFromContext(ctx),
			ToolName:    "check_invariants",
			Status:      status,
			TouchedURNs: touched,
			Duration:    time.Since(start),
			Error:       errMsg,
		})
	}()

	ctx = effectiveContext(ctx)
	if err := ctx.Err(); err != nil {
		return CheckInvariantsOutput{}, err
	}

	symbols := trimNonEmpty(in.Symbols)
	extraInvs := trimNonEmpty(in.ExtraInvariants)
	scope := strings.TrimSpace(in.Scope)
	modality := strings.TrimSpace(in.Modality)
	hasWitnessClaimed := in.Witness != nil && len(trimNonEmpty(in.Witness.ClaimedInvariants)) > 0

	if len(symbols) == 0 && scope == "" && modality == "" && len(extraInvs) == 0 && !hasWitnessClaimed {
		return CheckInvariantsOutput{}, fmt.Errorf("%w: at least one of symbols, scope, modality, or extra_invariants MUST be provided", ErrInvalidInput)
	}

	var (
		seenSymIDs   = make(map[string]struct{}, len(symbols))
		ruleByID     = make(map[string]graph.RuleHit)
		shapeByID    = make(map[string]graph.ShapeHit)
		symbolInvIDs []string
		firstSymErr  error
	)

	for _, sym := range symbols {
		card, err := s.reader.OperatorContext(sym)
		if err != nil {
			if firstSymErr == nil {
				firstSymErr = err
			}
			out.Warnings = append(out.Warnings, fmt.Sprintf("symbol %q could not be resolved: %v", sym, err))
			continue
		}
		if card == nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("symbol %q returned nil operator card", sym))
			continue
		}
		if _, dup := seenSymIDs[card.ID]; dup {
			continue
		}
		seenSymIDs[card.ID] = struct{}{}

		out.Contracts = append(out.Contracts, SymbolContract{
			SymbolID:      card.ID,
			QualifiedName: card.QualifiedName,
			Precondition:  card.Precondition,
			Throws:        card.Throws,
			Invariants:    card.Invariants,
			Rules:         card.Rules,
			Facts:         card.Facts,
		})
		for _, r := range card.Rules {
			ruleByID[r.ID] = r
		}
		for _, sc := range card.ShapeConstraints {
			shapeByID[sc.ID] = sc
		}
		for _, inv := range card.Invariants {
			if inv.ID != "" {
				symbolInvIDs = append(symbolInvIDs, inv.ID)
			}
		}
	}

	if len(symbols) > 0 && len(out.Contracts) == 0 {
		if firstSymErr != nil {
			return CheckInvariantsOutput{}, firstSymErr
		}
		return CheckInvariantsOutput{}, fmt.Errorf("%w: none of the requested symbols resolved", ErrInvalidInput)
	}

	if scope != "" || modality != "" {
		rules, shapes, err := s.reader.RulesForScope(scope, modality, 0)
		if err != nil {
			return CheckInvariantsOutput{}, err
		}
		for _, r := range rules {
			ruleByID[r.ID] = r
		}
		for _, sc := range shapes {
			shapeByID[sc.ID] = sc
		}
	}

	out.Rules = sortedRules(ruleByID)
	out.ShapeConstraints = sortedShapes(shapeByID)

	invIDs := dedupSortedStrings(symbolInvIDs, extraInvs)
	if len(invIDs) == 0 && hasWitnessClaimed {
		invIDs = dedupSortedStrings(in.Witness.ClaimedInvariants)
	}

	if in.Witness != nil {
		if len(invIDs) > 0 {
			verdicts, allPassed, evalWarnings := evaluateWitnessInvariants(invIDs, in.Witness)
			out.Verdicts = verdicts
			out.AllPassed = allPassed
			out.Warnings = append(out.Warnings, evalWarnings...)
		} else {
			out.Warnings = append(out.Warnings, "witness supplied but no invariants were collected to evaluate")
		}
	}

	return out, nil
}

func evaluateWitnessInvariants(invIDs []string, w *verify.WitnessPayload) ([]verify.InvariantVerdict, bool, []string) {
	verdicts := verify.Evaluate(invIDs, w)
	allPassed := len(verdicts) > 0
	var symbolicOnly []string

	for _, v := range verdicts {
		switch v.Status {
		case verify.StatusPass:
		case verify.StatusSymbolicOnly:
			symbolicOnly = append(symbolicOnly, v.InvariantID)
		case verify.StatusFail, verify.StatusMissingWitness:
			allPassed = false
		default:
			allPassed = false
		}
	}

	var warnings []string
	if len(symbolicOnly) > 0 {
		warnings = append(warnings, fmt.Sprintf("symbolic-only invariants without numerical checker: %s", strings.Join(symbolicOnly, ", ")))
	}
	return verdicts, allPassed, warnings
}

func sortedRules(byID map[string]graph.RuleHit) []graph.RuleHit {
	if len(byID) == 0 {
		return nil
	}
	out := make([]graph.RuleHit, 0, len(byID))
	for _, r := range byID {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func sortedShapes(byID map[string]graph.ShapeHit) []graph.ShapeHit {
	if len(byID) == 0 {
		return nil
	}
	out := make([]graph.ShapeHit, 0, len(byID))
	for _, sc := range byID {
		out = append(out, sc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
