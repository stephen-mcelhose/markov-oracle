package graph

import (
	"fmt"
	"strings"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/selfimprove"
)

const mergeShortcutCypher = "MATCH (a {id: $from_id}), (b {id: $to_id}) " +
	"MERGE (a)-[r:SEE_ALSO {created_by: 'oracle_optimizer'}]->(b) " +
	"SET r.weight = $weight RETURN count(r)"

// ApplyShortcutSuggestions opens dbPath in read-write mode and idempotently
// applies validated [:SEE_ALSO] shortcut suggestions produced by selfimprove.
// It refuses any non-canonical URN or non-SEE_ALSO edge type.
func ApplyShortcutSuggestions(dbPath string, suggestions []selfimprove.GraphReorganizationSuggestion) (int, error) {
	trimmed := strings.TrimSpace(dbPath)
	if trimmed == "" {
		return 0, fmt.Errorf("%w: dbPath MUST be non-empty", ErrInvalidInput)
	}
	if len(suggestions) == 0 {
		return 0, nil
	}

	for i, s := range suggestions {
		if s.ProposedEdge != "SEE_ALSO" {
			return 0, fmt.Errorf("%w: suggestion[%d] edge %q MUST be SEE_ALSO", ErrInvalidInput, i, s.ProposedEdge)
		}
		if !selfimprove.IsValidMarkovURN(s.FromEntity) || !selfimprove.IsValidMarkovURN(s.ToEntity) {
			return 0, fmt.Errorf("%w: suggestion[%d] URNs (%q -> %q) MUST be canonical urn:markov:*", ErrInvalidInput, i, s.FromEntity, s.ToEntity)
		}
	}

	db, err := relate.Open(trimmed)
	if err != nil {
		return 0, fmt.Errorf("graph: open writable %q: %w", trimmed, err)
	}
	defer db.Close()

	conn, err := db.Connect()
	if err != nil {
		return 0, fmt.Errorf("graph: connect writable %q: %w", trimmed, err)
	}
	defer conn.Close()

	applied := 0
	for _, s := range suggestions {
		weight := float64(s.SupportCount)
		if w, ok := s.Params["weight"].(float64); ok && w > 0 {
			weight = w
		}
		if weight <= 0 {
			weight = 1.0
		}
		res, qErr := conn.QueryParams(mergeShortcutCypher, map[string]any{
			"from_id": s.FromEntity,
			"to_id":   s.ToEntity,
			"weight":  weight,
		})
		if qErr != nil {
			return applied, fmt.Errorf("graph: apply SEE_ALSO %s -> %s: %w", s.FromEntity, s.ToEntity, qErr)
		}
		if res != nil && len(res.Rows) > 0 && len(res.Rows[0]) > 0 && asInt64(res.Rows[0][0]) > 0 {
			applied++
		}
	}
	return applied, nil
}

// OperationalFact represents a symbol-scoped pitfall, idiom, or witness contract
// persisted in Relate via (f:Fact)-[:APPLIES_TO]->(s:Symbol).
type OperationalFact struct {
	ID        string `json:"id"`
	SymbolURN string `json:"symbol_urn"`
	Kind      string `json:"kind"` // pitfall | idiom | witness
	Text      string `json:"text"`
	Evidence  string `json:"evidence,omitempty"`
}

const mergeFactCypher = "MATCH (s:Symbol {id: $symbol_id}) " +
	"MERGE (f:Fact {id: $id}) " +
	"SET f.kind = $kind, f.text = $text, f.evidence = $evidence, f.created_by = 'oracle_optimizer' " +
	"MERGE (f)-[r:APPLIES_TO]->(s) RETURN count(r)"

// ApplyOperationalFacts idempotently writes symbol-scoped (:Fact)-[:APPLIES_TO]->(:Symbol)
// nodes into dbPath so traverse_math_graph and check_invariants inject them on demand.
func ApplyOperationalFacts(dbPath string, facts []OperationalFact) (int, error) {
	trimmed := strings.TrimSpace(dbPath)
	if trimmed == "" {
		return 0, fmt.Errorf("%w: dbPath MUST be non-empty", ErrInvalidInput)
	}
	if len(facts) == 0 {
		return 0, nil
	}
	for i, f := range facts {
		if strings.TrimSpace(f.ID) == "" || strings.TrimSpace(f.Text) == "" {
			return 0, fmt.Errorf("%w: fact[%d] id and text MUST be non-empty", ErrInvalidInput, i)
		}
		if !selfimprove.IsValidMarkovURN(f.SymbolURN) {
			return 0, fmt.Errorf("%w: fact[%d] symbol URN %q MUST be canonical urn:markov:*", ErrInvalidInput, i, f.SymbolURN)
		}
	}

	db, err := relate.Open(trimmed)
	if err != nil {
		return 0, fmt.Errorf("graph: open writable %q: %w", trimmed, err)
	}
	defer db.Close()

	conn, err := db.Connect()
	if err != nil {
		return 0, fmt.Errorf("graph: connect writable %q: %w", trimmed, err)
	}
	defer conn.Close()

	applied := 0
	for _, f := range facts {
		res, qErr := conn.QueryParams(mergeFactCypher, map[string]any{
			"id":        f.ID,
			"symbol_id": f.SymbolURN,
			"kind":      f.Kind,
			"text":      f.Text,
			"evidence":  f.Evidence,
		})
		if qErr != nil {
			return applied, fmt.Errorf("graph: apply fact %s -> %s: %w", f.ID, f.SymbolURN, qErr)
		}
		if res != nil && len(res.Rows) > 0 && len(res.Rows[0]) > 0 && asInt64(res.Rows[0][0]) > 0 {
			applied++
		}
	}
	return applied, nil
}

// DefaultEmpiricalFacts returns high-leverage operational facts distilled from
// Path 1 (74 empirical trajectories) for Relate add_fact injection.
func DefaultEmpiricalFacts() []OperationalFact {
	return []OperationalFact{
		{
			ID:        "urn:markov:fact:stationary:tol_lt_eps",
			SymbolURN: "urn:markov:sym:solve.Stationary",
			Kind:      "pitfall",
			Text:      "Pass tol strictly smaller than the smallest nonzero off-diagonal coupling eps (use 1e-12 by default, 1e-15 when eps <= 1e-11); passing 1e-9 on eps=1e-9 chains falsely triggers ErrSingularOperator.",
			Evidence:  "Path 1 med_gth_01/02/06 empirical failures",
		},
		{
			ID:        "urn:markov:fact:stationary:errors_is_singular",
			SymbolURN: "urn:markov:sym:solve.Stationary",
			Kind:      "idiom",
			Text:      "Check wrapped sentinel errors with errors.Is(err, markov.ErrSingularOperator), never ==. Never call log.Fatalf before EmitWitness.",
			Evidence:  "Path 1 hard_reducible_01 empirical failure",
		},
		{
			ID:        "urn:markov:fact:newkernel:negative_witness",
			SymbolURN: "urn:markov:sym:markov.NewKernel",
			Kind:      "witness",
			Text:      "Use pre-defined NewKernelFromRows(rows) and EmitWitness(payload). When NewKernel returns ErrNotStochastic (check via errors.Is), do NOT log.Fatalf — emit WitnessPayload{boolean: false} with EmitWitness.",
			Evidence:  "Path 1 simple_stochasticity_04/06/10 empirical failures",
		},
		{
			ID:        "urn:markov:fact:trace:final_traced_kernel",
			SymbolURN: "urn:markov:sym:reduce.Trace",
			Kind:      "witness",
			Text:      "After tracing onto a subset S1, state indices are re-indexed 0..len(S1)-1. For Tower Law verification, set traced_kernel and double_traced_kernel to MatTo2D(finalTraced.P) and direct_traced_kernel to MatTo2D(directTraced.P).",
			Evidence:  "Path 1 hard_schur_trace_03/05 empirical failures",
		},
		{
			ID:        "urn:markov:fact:lump:negative_witness",
			SymbolURN: "urn:markov:sym:reduce.IsStronglyLumpable",
			Kind:      "witness",
			Text:      "When IsStronglyLumpable returns false, emit WitnessPayload with kernel: rows, partition: part, boolean: false via EmitWitness (do NOT call reduce.Lump on a non-lumpable partition).",
			Evidence:  "Path 1 med_lumpability_07 empirical failure",
		},
	}
}

// TopicRouter defines a core hub-and-spoke routing node in Relate:
// (r:TopicRouter)-[:ROUTES_TO]->(s:Symbol) so initial entry search lands on a
// semantic hub and fans out to canonical spokes + atomic (:Fact) nodes in 1 hop.
type TopicRouter struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Keywords string   `json:"keywords"`
	Symbols  []string `json:"symbols"`
}

const mergeRouterCypher = "MATCH (s:Symbol {id: $symbol_id}) " +
	"MERGE (r:TopicRouter {id: $id}) " +
	"SET r.name = $name, r.keywords = $keywords, r.created_by = 'oracle_optimizer' " +
	"MERGE (r)-[e:ROUTES_TO]->(s) RETURN count(e)"

// ApplyTopicRouters idempotently writes (:TopicRouter)-[:ROUTES_TO]->(:Symbol)
// hub-and-spoke routing nodes into dbPath.
func ApplyTopicRouters(dbPath string, routers []TopicRouter) (int, error) {
	trimmed := strings.TrimSpace(dbPath)
	if trimmed == "" {
		return 0, fmt.Errorf("%w: dbPath MUST be non-empty", ErrInvalidInput)
	}
	if len(routers) == 0 {
		return 0, nil
	}

	db, err := relate.Open(trimmed)
	if err != nil {
		return 0, fmt.Errorf("graph: open writable %q: %w", trimmed, err)
	}
	defer db.Close()

	conn, err := db.Connect()
	if err != nil {
		return 0, fmt.Errorf("graph: connect writable %q: %w", trimmed, err)
	}
	defer conn.Close()

	applied := 0
	for _, rt := range routers {
		for _, sym := range rt.Symbols {
			if !selfimprove.IsValidMarkovURN(sym) {
				continue
			}
			res, qErr := conn.QueryParams(mergeRouterCypher, map[string]any{
				"id":        rt.ID,
				"name":      rt.Name,
				"keywords":  rt.Keywords,
				"symbol_id": sym,
			})
			if qErr != nil {
				return applied, fmt.Errorf("graph: apply router %s -> %s: %w", rt.ID, sym, qErr)
			}
			if res != nil && len(res.Rows) > 0 && len(res.Rows[0]) > 0 && asInt64(res.Rows[0][0]) > 0 {
				applied++
			}
		}
	}
	return applied, nil
}

// ListTopicRouters returns all persisted (:TopicRouter) hubs and their [:ROUTES_TO] symbols.
func ListTopicRouters(dbPath string) ([]TopicRouter, error) {
	store, err := OpenReadOnly(dbPath)
	if err != nil {
		return nil, err
	}
	defer store.Close()

	res, err := store.RunReadCypher(
		"MATCH (r:TopicRouter)-[:ROUTES_TO]->(s:Symbol) RETURN r.id, r.name, r.keywords, s.id",
		nil,
	)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*TopicRouter)
	var ids []string
	for _, row := range res.Rows {
		if len(row) < 4 {
			continue
		}
		id := asString(row[0])
		if id == "" {
			continue
		}
		rt, ok := byID[id]
		if !ok {
			rt = &TopicRouter{
				ID:       id,
				Name:     asString(row[1]),
				Keywords: asString(row[2]),
			}
			byID[id] = rt
			ids = append(ids, id)
		}
		if sym := asString(row[3]); sym != "" {
			rt.Symbols = append(rt.Symbols, sym)
		}
	}
	out := make([]TopicRouter, 0, len(ids))
	for _, id := range ids {
		out = append(out, *byID[id])
	}
	return out, nil
}

// DefaultTopicRouters returns the 6 canonical hub-and-spoke routing nodes for Markov-Oracle.
func DefaultTopicRouters() []TopicRouter {
	return []TopicRouter{
		{
			ID:       "urn:markov:router:stationary",
			Name:     "Stationary & GTH",
			Keywords: "stationary gth nearly disconnected invariant distribution equilibrium steady sensitivity perturbation",
			Symbols:  []string{"urn:markov:sym:solve.Stationary", "urn:markov:sym:markov.NewKernel"},
		},
		{
			ID:       "urn:markov:router:lumpability",
			Name:     "Spatial Quotienting & Lumpability",
			Keywords: "lumpable lumpability partition quotient kemeny snell coarsest merge aggregate",
			Symbols:  []string{"urn:markov:sym:reduce.IsStronglyLumpable", "urn:markov:sym:reduce.Lump", "urn:markov:sym:reduce.CoarsestPartition", "urn:markov:sym:solve.Stationary"},
		},
		{
			ID:       "urn:markov:router:censoring",
			Name:     "Schur Complement & Temporal Censoring",
			Keywords: "schur complement trace tower law censor subset watched states",
			Symbols:  []string{"urn:markov:sym:reduce.Trace", "urn:markov:sym:markov.NewKernel"},
		},
		{
			ID:       "urn:markov:router:absorbing",
			Name:     "Absorbing Chains & MFPT",
			Keywords: "absorbing fundamental matrix transient mfpt first passage hitting recovery",
			Symbols:  []string{"urn:markov:sym:solve.AbsorbingFundamental", "urn:markov:sym:solve.MFPTToTarget", "urn:markov:sym:solve.MFPTDelta"},
		},
		{
			ID:       "urn:markov:router:ergodicity",
			Name:     "Communicating Classes & Reducibility",
			Keywords: "reducible irreducible communicating classes recurrent periodic scc singular",
			Symbols:  []string{"urn:markov:sym:solve.ClassifyStates", "urn:markov:sym:solve.Stationary"},
		},
		{
			ID:       "urn:markov:router:validation",
			Name:     "Kernel Validation & Contracts",
			Keywords: "row stochastic kernel valid invalid negative sentinel error precondition",
			Symbols:  []string{"urn:markov:sym:markov.NewKernel"},
		},
	}
}

// ListOptimizerShortcuts queries existing oracle_optimizer [:SEE_ALSO] edges
// from dbPath so selfimprove can avoid duplicates and detect decayed edges.
func ListOptimizerShortcuts(dbPath string) ([]selfimprove.ExistingShortcut, error) {
	store, err := OpenReadOnly(dbPath)
	if err != nil {
		return nil, err
	}
	defer store.Close()

	res, err := store.RunReadCypher(
		"MATCH (a)-[r:SEE_ALSO {created_by: 'oracle_optimizer'}]->(b) RETURN a.id, b.id, r.weight",
		nil,
	)
	if err != nil {
		return nil, err
	}
	out := make([]selfimprove.ExistingShortcut, 0, len(res.Rows))
	for _, row := range res.Rows {
		if len(row) < 3 {
			continue
		}
		w := 0.0
		if f, ok := row[2].(float64); ok {
			w = f
		}
		out = append(out, selfimprove.ExistingShortcut{
			FromEntity: asString(row[0]),
			ToEntity:   asString(row[1]),
			Weight:     w,
		})
	}
	return out, nil
}
