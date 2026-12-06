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
