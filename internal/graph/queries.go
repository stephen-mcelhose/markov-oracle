package graph

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	relate "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/kb"
)

// OperatorSummary is a compact ranked symbol hit returned by FindOperators.
type OperatorSummary struct {
	ID            string  `json:"id"`
	Package       string  `json:"package"`
	Name          string  `json:"name"`
	QualifiedName string  `json:"qualified_name"`
	Kind          string  `json:"kind"`
	Signature     string  `json:"signature"`
	Def           string  `json:"def,omitempty"`
	MatchSource   string  `json:"match_source"`
	Score         float64 `json:"score"`
}

// ErrorRef identifies an exported sentinel error thrown by an operator.
type ErrorRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Signature string `json:"signature"`
}

// InvariantRef identifies a mathematical invariant proven by an operator.
type InvariantRef struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Expr       string   `json:"expr"`
	References []string `json:"references,omitempty"`
}

// SourceRef identifies a literature or code reference cited by an operator.
type SourceRef struct {
	ID       string `json:"id"`
	Citation string `json:"citation"`
	URL      string `json:"url,omitempty"`
}

// WikiRef identifies a wiki derivation or concept page documenting an operator.
type WikiRef struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

// MaximRef identifies a persona situational maxim applying to an operator.
type MaximRef struct {
	ID             string `json:"id"`
	PersonaID      string `json:"persona_id"`
	Name           string `json:"name"`
	TriggerSymptom string `json:"trigger_symptom,omitempty"`
	MathObject     string `json:"math_object,omitempty"`
	Guidance       string `json:"guidance,omitempty"`
}

// InvariantSectionRef identifies a numbered invariant specification section.
type InvariantSectionRef struct {
	ID                 string `json:"id"`
	SectionNumber      string `json:"section_number"`
	Title              string `json:"title"`
	Formula            string `json:"formula,omitempty"`
	PropertyTestPrefix string `json:"property_test_prefix,omitempty"`
}

// ShortcutRef identifies an optimizer-learned or curated [:SEE_ALSO] neighbor.
type ShortcutRef struct {
	ID            string  `json:"id"`
	QualifiedName string  `json:"qualified_name"`
	Signature     string  `json:"signature,omitempty"`
	Weight        float64 `json:"weight,omitempty"`
	CreatedBy     string  `json:"created_by,omitempty"`
}

// FactRef identifies an operational fact, pitfall, or idiom attached to a symbol
// via (f:Fact)-[:APPLIES_TO]->(s:Symbol).
type FactRef struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Text     string `json:"text"`
	Evidence string `json:"evidence,omitempty"`
}

// OperatorCard is the complete multi-hop context assembled for one symbol.
type OperatorCard struct {
	ID                string                `json:"id"`
	Package           string                `json:"package"`
	File              string                `json:"file,omitempty"`
	Kind              string                `json:"kind"`
	Name              string                `json:"name"`
	QualifiedName     string                `json:"qualified_name"`
	Signature         string                `json:"signature"`
	Def               string                `json:"def,omitempty"`
	Precondition      string                `json:"precondition,omitempty"`
	ErrDoc            string                `json:"err_doc,omitempty"`
	ReceiverType      string                `json:"receiver_type,omitempty"`
	DelegatesTo       string                `json:"delegates_to,omitempty"`
	Throws            []ErrorRef            `json:"throws,omitempty"`
	Invariants        []InvariantRef        `json:"invariants,omitempty"`
	Sources           []SourceRef           `json:"sources,omitempty"`
	WikiPages         []WikiRef             `json:"wiki_pages,omitempty"`
	Maxims            []MaximRef            `json:"maxims,omitempty"`
	Rules             []RuleHit             `json:"rules,omitempty"`
	InvariantSections []InvariantSectionRef `json:"invariant_sections,omitempty"`
	ShapeConstraints  []ShapeHit            `json:"shape_constraints,omitempty"`
	RelatedShortcuts  []ShortcutRef         `json:"related_shortcuts,omitempty"`
	Facts             []FactRef             `json:"facts,omitempty"`
}

// KnowledgeHit is a ranked search result across wiki, glossary, persona, and runbook nodes.
type KnowledgeHit struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	Title   string  `json:"title"`
	Slug    string  `json:"slug,omitempty"`
	Summary string  `json:"summary,omitempty"`
	Score   float64 `json:"score"`
}

// RuleHit represents one normative engineering rule matching a scope/modality filter.
type RuleHit struct {
	ID       string `json:"id"`
	Source   string `json:"source"`
	Category string `json:"category"`
	Modality string `json:"modality"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Scope    string `json:"scope"`
}

// ShapeHit represents one SHACL constraint matching a target or scope filter.
type ShapeHit struct {
	ID          string `json:"id"`
	ShapeName   string `json:"shape_name"`
	TargetClass string `json:"target_class"`
	Path        string `json:"path"`
	Pattern     string `json:"pattern,omitempty"`
	MinCount    *int   `json:"min_count,omitempty"`
	MaxCount    *int   `json:"max_count,omitempty"`
	Message     string `json:"message,omitempty"`
	SourceFile  string `json:"source_file,omitempty"`
}

// SymbolInvariants aggregates preconditions, errors, invariants, and invariant
// sections for one symbol.
type SymbolInvariants struct {
	SymbolID          string                `json:"symbol_id"`
	Package           string                `json:"package"`
	Name              string                `json:"name"`
	QualifiedName     string                `json:"qualified_name"`
	Precondition      string                `json:"precondition,omitempty"`
	Throws            []ErrorRef            `json:"throws,omitempty"`
	Invariants        []InvariantRef        `json:"invariants,omitempty"`
	InvariantSections []InvariantSectionRef `json:"invariant_sections,omitempty"`
}

// CypherResult is a JSON-serializable table returned by RunReadCypher.
type CypherResult struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
}

// FindOperators locates matching Symbol nodes by combining full-text and
// case-insensitive symbol search, reverse [:AVOIDS] anti-term resolution,
// canonical Term links, and SituationalMaxim symptom lookup.
func (s *ReadStore) FindOperators(query string, limit int) ([]OperatorSummary, error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 10
	}

	lowerQ := strings.ToLower(trimmed)
	tokens := queryTokens(trimmed)
	compactQ := strings.Join(tokens, "")
	ftQuery := strings.Join(tokens, " ")

	hits := make(map[string]OperatorSummary)
	record := func(cand OperatorSummary) {
		if cand.ID == "" {
			return
		}
		if prev, exists := hits[cand.ID]; !exists || cand.Score > prev.Score {
			hits[cand.ID] = cand
		}
	}

	err := s.withConn(func(conn *relate.Connection) error {
		// 1. Reverse [:AVOIDS] AntiTerm -> Term -> Symbol resolution.
		antiRes, err := conn.QueryParams(`
MATCH (a:AntiTerm)<-[:AVOIDS]-(t:Term)-[:MAPS_TO]->(s:Symbol)
WHERE toLower(a.name) = $q
   OR ($compact <> '' AND toLower(a.name) = $compact)
   OR toLower(a.name) CONTAINS $q
   OR $q CONTAINS toLower(a.name)
RETURN s.id, s.package_name, s.name, s.qualified_name, s.kind, s.signature, s.def, a.name
`, map[string]any{"q": lowerQ, "compact": compactQ})
		if err != nil {
			return fmt.Errorf("graph: find operators via anti-term: %w", err)
		}
		for _, row := range antiRes.Rows {
			antiName := asString(row[7])
			score := 8.0
			if strings.EqualFold(antiName, trimmed) || (compactQ != "" && strings.EqualFold(antiName, compactQ)) {
				score = 12.0
			}
			record(OperatorSummary{
				ID:            asString(row[0]),
				Package:       asString(row[1]),
				Name:          asString(row[2]),
				QualifiedName: asString(row[3]),
				Kind:          asString(row[4]),
				Signature:     asString(row[5]),
				Def:           asString(row[6]),
				MatchSource:   "antiterm:" + antiName,
				Score:         score,
			})
		}

		// 2. Canonical Term -> Symbol resolution.
		termRes, err := conn.QueryParams(`
MATCH (t:Term)-[:MAPS_TO]->(s:Symbol)
WHERE toLower(t.name) CONTAINS $q
   OR toLower(t.definition) CONTAINS $q
   OR (size($tokens) > 0 AND ANY(tok IN $tokens WHERE toLower(t.name) CONTAINS tok))
RETURN s.id, s.package_name, s.name, s.qualified_name, s.kind, s.signature, s.def, t.name
`, map[string]any{"q": lowerQ, "tokens": tokens})
		if err != nil {
			return fmt.Errorf("graph: find operators via term: %w", err)
		}
		for _, row := range termRes.Rows {
			termName := asString(row[7])
			score := 5.5
			if strings.Contains(strings.ToLower(termName), lowerQ) {
				score = 9.0
			}
			record(OperatorSummary{
				ID:            asString(row[0]),
				Package:       asString(row[1]),
				Name:          asString(row[2]),
				QualifiedName: asString(row[3]),
				Kind:          asString(row[4]),
				Signature:     asString(row[5]),
				Def:           asString(row[6]),
				MatchSource:   "term:" + termName,
				Score:         score,
			})
		}

		// 3. Direct Symbol search (fulltext with graceful fallback + case-insensitive CONTAINS).
		if ftQuery != "" {
			ftRes, ftErr := conn.QueryParams(`
CALL db.index.fulltext.queryNodes('ft_symbol', $ftq, {limit: $limit})
YIELD node, score
RETURN node.id, node.package_name, node.name, node.qualified_name, node.kind, node.signature, node.def, score
`, map[string]any{"ftq": ftQuery, "limit": int64(limit * 2)})
			if ftErr == nil {
				for _, row := range ftRes.Rows {
					record(OperatorSummary{
						ID:            asString(row[0]),
						Package:       asString(row[1]),
						Name:          asString(row[2]),
						QualifiedName: asString(row[3]),
						Kind:          asString(row[4]),
						Signature:     asString(row[5]),
						Def:           asString(row[6]),
						MatchSource:   "symbol",
						Score:         3.0 + asFloat64(row[7]),
					})
				}
			}
		}

		subRes, err := conn.QueryParams(`
MATCH (s:Symbol)
WHERE toLower(s.name) CONTAINS $q
   OR toLower(s.qualified_name) CONTAINS $q
   OR toLower(s.def) CONTAINS $q
   OR toLower(s.signature) CONTAINS $q
   OR toLower(s.req) CONTAINS $q
   OR toLower(s.err) CONTAINS $q
RETURN s.id, s.package_name, s.name, s.qualified_name, s.kind, s.signature, s.def
`, map[string]any{"q": lowerQ})
		if err != nil {
			return fmt.Errorf("graph: find operators via symbol scan: %w", err)
		}
		for _, row := range subRes.Rows {
			name := asString(row[2])
			qual := asString(row[3])
			score := 4.0
			switch {
			case strings.EqualFold(qual, trimmed) || strings.EqualFold(name, trimmed):
				score = 15.0
			case strings.Contains(strings.ToLower(name), lowerQ) || strings.Contains(strings.ToLower(qual), lowerQ):
				score = 7.5
			}
			record(OperatorSummary{
				ID:            asString(row[0]),
				Package:       asString(row[1]),
				Name:          name,
				QualifiedName: qual,
				Kind:          asString(row[4]),
				Signature:     asString(row[5]),
				Def:           asString(row[6]),
				MatchSource:   "symbol",
				Score:         score,
			})
		}

		// 4. SituationalMaxim symptom -> Symbol lookup (fulltext + CONTAINS fallback).
		maximMatched := false
		if ftQuery != "" {
			ftMax, ftErr := conn.QueryParams(`
CALL db.index.fulltext.queryNodes('ft_maxim', $ftq, {limit: $limit})
YIELD node, score
WITH node, score
MATCH (node)-[:APPLIES_TO]->(s:Symbol)
RETURN s.id, s.package_name, s.name, s.qualified_name, s.kind, s.signature, s.def, node.name, score
`, map[string]any{"ftq": ftQuery, "limit": int64(limit * 2)})
			if ftErr == nil && len(ftMax.Rows) > 0 {
				maximMatched = true
				for _, row := range ftMax.Rows {
					record(OperatorSummary{
						ID:            asString(row[0]),
						Package:       asString(row[1]),
						Name:          asString(row[2]),
						QualifiedName: asString(row[3]),
						Kind:          asString(row[4]),
						Signature:     asString(row[5]),
						Def:           asString(row[6]),
						MatchSource:   "maxim:" + asString(row[7]),
						Score:         4.5 + asFloat64(row[8]),
					})
				}
			}
		}
		if !maximMatched {
			maxRes, err := conn.QueryParams(`
MATCH (m:SituationalMaxim)-[:APPLIES_TO]->(s:Symbol)
WHERE toLower(m.trigger_symptom) CONTAINS $q
   OR toLower(m.name) CONTAINS $q
   OR toLower(m.math_object) CONTAINS $q
   OR toLower(m.guidance) CONTAINS $q
   OR (size($tokens) > 0 AND ANY(tok IN $tokens WHERE
        toLower(m.trigger_symptom) CONTAINS tok
        OR toLower(m.guidance) CONTAINS tok
        OR toLower(m.name) CONTAINS tok))
RETURN s.id, s.package_name, s.name, s.qualified_name, s.kind, s.signature, s.def, m.name
`, map[string]any{"q": lowerQ, "tokens": tokens})
			if err != nil {
				return fmt.Errorf("graph: find operators via maxim: %w", err)
			}
			for _, row := range maxRes.Rows {
				record(OperatorSummary{
					ID:            asString(row[0]),
					Package:       asString(row[1]),
					Name:          asString(row[2]),
					QualifiedName: asString(row[3]),
					Kind:          asString(row[4]),
					Signature:     asString(row[5]),
					Def:           asString(row[6]),
					MatchSource:   "maxim:" + asString(row[7]),
					Score:         5.0,
				})
			}
		}

		// 3.5. Core Hub-and-Spoke (:TopicRouter)-[:ROUTES_TO]->(:Symbol) entry search.
		if rtRes, rtErr := conn.QueryParams(`
MATCH (r:TopicRouter)-[:ROUTES_TO]->(s:Symbol)
WHERE toLower(r.name) CONTAINS $q
   OR toLower(r.keywords) CONTAINS $q
   OR (size($tokens) > 0 AND ANY(tok IN $tokens WHERE toLower(r.keywords) CONTAINS tok OR toLower(r.name) CONTAINS tok))
RETURN s.id, s.package_name, s.name, s.qualified_name, s.kind, s.signature, s.def, r.name
`, map[string]any{"q": lowerQ, "tokens": tokens}); rtErr == nil && rtRes != nil {
			for _, row := range rtRes.Rows {
				record(OperatorSummary{
					ID:            asString(row[0]),
					Package:       asString(row[1]),
					Name:          asString(row[2]),
					QualifiedName: asString(row[3]),
					Kind:          asString(row[4]),
					Signature:     asString(row[5]),
					Def:           asString(row[6]),
					MatchSource:   "router:" + asString(row[7]),
					Score:         9.5,
				})
			}
		}

		// 4. Expand 1-hop learned/curated [:SEE_ALSO] shortcuts from matched seed symbols.
		if len(hits) > 0 {
			seedIDs := make([]string, 0, len(hits))
			for id := range hits {
				seedIDs = append(seedIDs, id)
			}
			sort.Strings(seedIDs)
			if saRes, saErr := conn.QueryParams(`
MATCH (a:Symbol)-[r:SEE_ALSO]->(b:Symbol)
WHERE a.id IN $seed_ids
RETURN b.id, b.package_name, b.name, b.qualified_name, b.kind, b.signature, b.def, a.qualified_name, r.weight
`, map[string]any{"seed_ids": seedIDs}); saErr == nil && saRes != nil {
				for _, row := range saRes.Rows {
					w := asFloat64(row[8])
					if w > 5.0 {
						w = 5.0
					}
					record(OperatorSummary{
						ID:            asString(row[0]),
						Package:       asString(row[1]),
						Name:          asString(row[2]),
						QualifiedName: asString(row[3]),
						Kind:          asString(row[4]),
						Signature:     asString(row[5]),
						Def:           asString(row[6]),
						MatchSource:   "see_also:" + asString(row[7]),
						Score:         6.5 + 0.2*w,
					})
				}
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	out := make([]OperatorSummary, 0, len(hits))
	for _, h := range hits {
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].QualifiedName < out[j].QualifiedName
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// OperatorContext resolves a symbol by exact URN id, "<pkg>.<name>", or bare
// "<name>" and collects its full multi-hop context across surface and KB edges.
func (s *ReadStore) OperatorContext(symbolIDOrName string) (*OperatorCard, error) {
	key := strings.TrimSpace(symbolIDOrName)
	if key == "" {
		return nil, fmt.Errorf("%w: symbol identifier MUST be non-empty", ErrInvalidInput)
	}

	var card *OperatorCard
	err := s.withConn(func(conn *relate.Connection) error {
		symRes, err := conn.QueryParams(`
MATCH (s:Symbol)
WHERE s.id = $key
   OR s.qualified_name = $key
   OR s.name = $key
   OR toLower(s.qualified_name) = $lower
   OR toLower(s.name) = $lower
OPTIONAL MATCH (f:File)-[:CONTAINS]->(s)
RETURN s.id, s.package_name, f.path, s.kind, s.name, s.qualified_name,
       s.signature, s.def, s.req, s.err, s.receiver_type, s.delegates_to,
       CASE
         WHEN s.id = $key THEN 0
         WHEN s.qualified_name = $key THEN 1
         WHEN s.name = $key THEN 2
         WHEN toLower(s.qualified_name) = $lower THEN 3
         ELSE 4
       END AS prio
ORDER BY prio ASC, s.id ASC
LIMIT 1
`, map[string]any{"key": key, "lower": strings.ToLower(key)})
		if err != nil {
			return fmt.Errorf("graph: resolve symbol %q: %w", key, err)
		}
		if len(symRes.Rows) == 0 {
			return fmt.Errorf("%w: symbol %q", ErrNotFound, key)
		}

		row := symRes.Rows[0]
		c := &OperatorCard{
			ID:            asString(row[0]),
			Package:       asString(row[1]),
			File:          asString(row[2]),
			Kind:          asString(row[3]),
			Name:          asString(row[4]),
			QualifiedName: asString(row[5]),
			Signature:     asString(row[6]),
			Def:           asString(row[7]),
			Precondition:  asString(row[8]),
			ErrDoc:        asString(row[9]),
			ReceiverType:  asString(row[10]),
			DelegatesTo:   asString(row[11]),
		}
		params := map[string]any{"id": c.ID, "pkg": c.Package}

		// Collect all single-hop and package-level context in one Cypher round-trip.
		ctxRes, err := conn.QueryParams(`
MATCH (s:Symbol {id: $id})
OPTIONAL MATCH (p:Package {name: $pkg})
RETURN
  [(s)-[:REQUIRES]->(pre:Precondition) | pre.expr] AS reqs,
  [(s)-[:RECEIVER]->(r:Symbol) | r.id] AS rcvs,
  [(s)-[:DELEGATES_TO]->(d:Symbol) | d.id] AS dels,
  [(s)-[:THROWS]->(e:Error) | [e.id, e.name, e.signature]] AS throws,
  [(s)-[:PROVES]->(i:Invariant) | [i.id, i.name, i.expr]] AS invs,
  [(s)-[:PROVES]->(i:Invariant)-[:REFERENCES]->(t) | [i.id, t.id]] AS inv_refs,
  [(s)-[:CITED_IN]->(src:Source) | [src.id, src.citation, src.url]] AS srcs,
  [(w:WikiPage)-[:DOCUMENTS]->(s) | [w.id, w.slug, w.title, w.description]] AS wikis,
  [(m:SituationalMaxim)-[:APPLIES_TO]->(s) | [m.id, m.persona_id, m.name, m.trigger_symptom, m.math_object, m.guidance]] AS maxims,
  [(r:Rule)-[:GOVERNS]->(s) | [r.id, r.source, r.category, r.modality, r.title, r.body, r.scope]] AS sym_rules,
  [(r:Rule)-[:GOVERNS]->(p) | [r.id, r.source, r.category, r.modality, r.title, r.body, r.scope]] AS pkg_rules,
  [(sec:InvariantSection)-[:GOVERNS]->(s) | [sec.id, sec.section_number, sec.title, sec.property_test_prefix]] AS sym_secs,
  [(s)-[:PROVES]->(i:Invariant)<-[:GOVERNS]-(sec:InvariantSection) | [sec.id, sec.section_number, sec.title, sec.property_test_prefix]] AS inv_secs,
  [(sc:ShapeConstraint)-[:CONSTRAINS]->(s) | [sc.id, sc.shape_name, sc.target_class, sc.path, sc.pattern, sc.min_count, sc.max_count, sc.message, sc.source_file]] AS shapes,
  [(s)-[r:SEE_ALSO]->(rel:Symbol) | [rel.id, rel.qualified_name, rel.signature, r.weight, r.created_by]] AS see_also,
  [(f:Fact)-[:APPLIES_TO]->(s) | [f.id, f.kind, f.text, f.evidence]] AS facts
`, params)
		if err != nil {
			return fmt.Errorf("graph: query operator context for %q: %w", c.ID, err)
		}
		if len(ctxRes.Rows) > 0 {
			cr := ctxRes.Rows[0]
			if list, ok := cr[0].([]any); ok && len(list) > 0 {
				c.Precondition = asString(list[0])
			}
			if list, ok := cr[1].([]any); ok && len(list) > 0 {
				c.ReceiverType = asString(list[0])
			}
			if list, ok := cr[2].([]any); ok && len(list) > 0 {
				c.DelegatesTo = asString(list[0])
			}
			if list, ok := cr[3].([]any); ok {
				for _, item := range list {
					if tup, ok := item.([]any); ok && len(tup) >= 3 {
						c.Throws = append(c.Throws, ErrorRef{ID: asString(tup[0]), Name: asString(tup[1]), Signature: asString(tup[2])})
					}
				}
				sort.Slice(c.Throws, func(i, j int) bool { return c.Throws[i].ID < c.Throws[j].ID })
			}
			invRefsByID := make(map[string][]string)
			if list, ok := cr[5].([]any); ok {
				for _, item := range list {
					if tup, ok := item.([]any); ok && len(tup) >= 2 {
						invID := asString(tup[0])
						targetID := asString(tup[1])
						if invID != "" && targetID != "" {
							invRefsByID[invID] = append(invRefsByID[invID], targetID)
						}
					}
				}
				for k := range invRefsByID {
					sort.Strings(invRefsByID[k])
				}
			}
			if list, ok := cr[4].([]any); ok {
				for _, item := range list {
					if tup, ok := item.([]any); ok && len(tup) >= 3 {
						id := asString(tup[0])
						c.Invariants = append(c.Invariants, InvariantRef{
							ID:         id,
							Name:       asString(tup[1]),
							Expr:       asString(tup[2]),
							References: invRefsByID[id],
						})
					}
				}
				sort.Slice(c.Invariants, func(i, j int) bool { return c.Invariants[i].ID < c.Invariants[j].ID })
			}
			if list, ok := cr[6].([]any); ok {
				for _, item := range list {
					if tup, ok := item.([]any); ok && len(tup) >= 3 {
						c.Sources = append(c.Sources, SourceRef{ID: asString(tup[0]), Citation: asString(tup[1]), URL: asString(tup[2])})
					}
				}
				sort.Slice(c.Sources, func(i, j int) bool { return c.Sources[i].ID < c.Sources[j].ID })
			}
			if list, ok := cr[7].([]any); ok {
				for _, item := range list {
					if tup, ok := item.([]any); ok && len(tup) >= 4 {
						c.WikiPages = append(c.WikiPages, WikiRef{ID: asString(tup[0]), Slug: asString(tup[1]), Title: asString(tup[2]), Description: asString(tup[3])})
					}
				}
				sort.Slice(c.WikiPages, func(i, j int) bool { return c.WikiPages[i].Slug < c.WikiPages[j].Slug })
			}
			if list, ok := cr[8].([]any); ok {
				for _, item := range list {
					if tup, ok := item.([]any); ok && len(tup) >= 6 {
						c.Maxims = append(c.Maxims, MaximRef{
							ID:             asString(tup[0]),
							PersonaID:      asString(tup[1]),
							Name:           asString(tup[2]),
							TriggerSymptom: asString(tup[3]),
							MathObject:     asString(tup[4]),
							Guidance:       asString(tup[5]),
						})
					}
				}
				sort.Slice(c.Maxims, func(i, j int) bool { return c.Maxims[i].ID < c.Maxims[j].ID })
			}
			ruleByID := make(map[string]RuleHit)
			addRuleTup := func(tup []any) {
				if len(tup) < 7 {
					return
				}
				hit := RuleHit{
					ID:       asString(tup[0]),
					Source:   asString(tup[1]),
					Category: asString(tup[2]),
					Modality: asString(tup[3]),
					Title:    asString(tup[4]),
					Body:     asString(tup[5]),
					Scope:    asString(tup[6]),
				}
				ruleByID[hit.ID] = hit
			}
			if list, ok := cr[9].([]any); ok {
				for _, item := range list {
					if tup, ok := item.([]any); ok {
						addRuleTup(tup)
					}
				}
			}
			if list, ok := cr[10].([]any); ok {
				for _, item := range list {
					if tup, ok := item.([]any); ok {
						addRuleTup(tup)
					}
				}
			}
			for _, hit := range ruleByID {
				c.Rules = append(c.Rules, hit)
			}
			sort.Slice(c.Rules, func(i, j int) bool { return c.Rules[i].ID < c.Rules[j].ID })

			secByID := make(map[string]InvariantSectionRef)
			addSecList := func(raw any) {
				list, ok := raw.([]any)
				if !ok {
					return
				}
				for _, item := range list {
					if tup, ok := item.([]any); ok && len(tup) >= 4 {
						sec := InvariantSectionRef{
							ID:                 asString(tup[0]),
							SectionNumber:      asString(tup[1]),
							Title:              asString(tup[2]),
							PropertyTestPrefix: asString(tup[3]),
						}
						secByID[sec.ID] = sec
					}
				}
			}
			addSecList(cr[11])
			addSecList(cr[12])
			for _, sec := range secByID {
				c.InvariantSections = append(c.InvariantSections, sec)
			}
			sort.Slice(c.InvariantSections, func(i, j int) bool {
				return c.InvariantSections[i].SectionNumber < c.InvariantSections[j].SectionNumber
			})

			if list, ok := cr[13].([]any); ok {
				for _, item := range list {
					if tup, ok := item.([]any); ok && len(tup) >= 9 {
						c.ShapeConstraints = append(c.ShapeConstraints, decodeShapeHit(tup))
					}
				}
				sort.Slice(c.ShapeConstraints, func(i, j int) bool { return c.ShapeConstraints[i].ID < c.ShapeConstraints[j].ID })
			}
			if len(cr) > 14 {
				if list, ok := cr[14].([]any); ok {
					seenSC := make(map[string]ShortcutRef)
					for _, item := range list {
						if tup, ok := item.([]any); ok && len(tup) >= 5 {
							sc := ShortcutRef{
								ID:            asString(tup[0]),
								QualifiedName: asString(tup[1]),
								Signature:     asString(tup[2]),
								Weight:        asFloat64(tup[3]),
								CreatedBy:     asString(tup[4]),
							}
							if prev, exists := seenSC[sc.ID]; !exists || sc.Weight > prev.Weight {
								seenSC[sc.ID] = sc
							}
						}
					}
					for _, sc := range seenSC {
						c.RelatedShortcuts = append(c.RelatedShortcuts, sc)
					}
					sort.Slice(c.RelatedShortcuts, func(i, j int) bool {
						if c.RelatedShortcuts[i].Weight != c.RelatedShortcuts[j].Weight {
							return c.RelatedShortcuts[i].Weight > c.RelatedShortcuts[j].Weight
						}
						return c.RelatedShortcuts[i].ID < c.RelatedShortcuts[j].ID
					})
				}
			}
			if len(cr) > 15 {
				if list, ok := cr[15].([]any); ok {
					seenFact := make(map[string]FactRef)
					for _, item := range list {
						if tup, ok := item.([]any); ok && len(tup) >= 4 {
							f := FactRef{
								ID:       asString(tup[0]),
								Kind:     asString(tup[1]),
								Text:     asString(tup[2]),
								Evidence: asString(tup[3]),
							}
							if f.ID != "" && f.Text != "" {
								seenFact[f.ID] = f
							}
						}
					}
					for _, f := range seenFact {
						c.Facts = append(c.Facts, f)
					}
					sort.Slice(c.Facts, func(i, j int) bool { return c.Facts[i].ID < c.Facts[j].ID })
				}
			}
		}

		card = c
		return nil
	})
	if err != nil {
		return nil, err
	}
	return card, nil
}

// SearchKnowledge searches WikiPage, Term, AntiTerm, SituationalMaxim, and
// Runbook nodes using full-text indexes with case-insensitive fallback.
func (s *ReadStore) SearchKnowledge(query string, limit int) ([]KnowledgeHit, error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 10
	}

	lowerQ := strings.ToLower(trimmed)
	tokens := queryTokens(trimmed)
	ftQuery := strings.Join(tokens, " ")

	hits := make(map[string]KnowledgeHit)
	record := func(h KnowledgeHit) {
		if h.ID == "" {
			return
		}
		if prev, ok := hits[h.ID]; !ok || h.Score > prev.Score {
			hits[h.ID] = h
		}
	}

	err := s.withConn(func(conn *relate.Connection) error {
		// WikiPage (fulltext + CONTAINS fallback).
		wikiFT := false
		if ftQuery != "" {
			res, ftErr := conn.QueryParams(`
CALL db.index.fulltext.queryNodes('ft_wiki', $ftq, {limit: $limit})
YIELD node, score
RETURN node.id, node.title, node.slug, node.description, score
`, map[string]any{"ftq": ftQuery, "limit": int64(limit * 2)})
			if ftErr == nil && len(res.Rows) > 0 {
				wikiFT = true
				for _, r := range res.Rows {
					record(KnowledgeHit{
						ID:      asString(r[0]),
						Label:   "WikiPage",
						Title:   asString(r[1]),
						Slug:    asString(r[2]),
						Summary: asString(r[3]),
						Score:   2.0 + asFloat64(r[4]),
					})
				}
			}
		}
		if !wikiFT {
			res, err := conn.QueryParams(`
MATCH (w:WikiPage)
WHERE toLower(w.title) CONTAINS $q
   OR toLower(w.slug) CONTAINS $q
   OR toLower(w.description) CONTAINS $q
   OR toLower(w.body) CONTAINS $q
RETURN w.id, w.title, w.slug, w.description
`, map[string]any{"q": lowerQ})
			if err != nil {
				return fmt.Errorf("graph: search wiki pages: %w", err)
			}
			for _, r := range res.Rows {
				score := 3.0
				if strings.Contains(strings.ToLower(asString(r[1])), lowerQ) || strings.Contains(strings.ToLower(asString(r[2])), lowerQ) {
					score = 6.0
				}
				record(KnowledgeHit{
					ID:      asString(r[0]),
					Label:   "WikiPage",
					Title:   asString(r[1]),
					Slug:    asString(r[2]),
					Summary: asString(r[3]),
					Score:   score,
				})
			}
		}

		// Term (fulltext + CONTAINS fallback).
		termFT := false
		if ftQuery != "" {
			res, ftErr := conn.QueryParams(`
CALL db.index.fulltext.queryNodes('ft_term', $ftq, {limit: $limit})
YIELD node, score
RETURN node.id, node.name, node.definition, score
`, map[string]any{"ftq": ftQuery, "limit": int64(limit * 2)})
			if ftErr == nil && len(res.Rows) > 0 {
				termFT = true
				for _, r := range res.Rows {
					record(KnowledgeHit{
						ID:      asString(r[0]),
						Label:   "Term",
						Title:   asString(r[1]),
						Summary: asString(r[2]),
						Score:   2.5 + asFloat64(r[3]),
					})
				}
			}
		}
		if !termFT {
			res, err := conn.QueryParams(`
MATCH (t:Term)
WHERE toLower(t.name) CONTAINS $q
   OR toLower(t.definition) CONTAINS $q
RETURN t.id, t.name, t.definition
`, map[string]any{"q": lowerQ})
			if err != nil {
				return fmt.Errorf("graph: search terms: %w", err)
			}
			for _, r := range res.Rows {
				score := 3.5
				if strings.Contains(strings.ToLower(asString(r[1])), lowerQ) {
					score = 7.0
				}
				record(KnowledgeHit{
					ID:      asString(r[0]),
					Label:   "Term",
					Title:   asString(r[1]),
					Summary: asString(r[2]),
					Score:   score,
				})
			}
		}

		// AntiTerm lookup with canonical Term replacement context.
		antiRes, err := conn.QueryParams(`
MATCH (a:AntiTerm)
WHERE toLower(a.name) CONTAINS $q OR $q CONTAINS toLower(a.name)
OPTIONAL MATCH (t:Term)-[:AVOIDS]->(a)
RETURN a.id, a.name, t.name
`, map[string]any{"q": lowerQ})
		if err != nil {
			return fmt.Errorf("graph: search anti-terms: %w", err)
		}
		for _, r := range antiRes.Rows {
			antiName := asString(r[1])
			canonical := asString(r[2])
			summary := "Avoid term"
			if canonical != "" {
				summary = "Avoid; use canonical term " + canonical
			}
			score := 6.0
			if strings.EqualFold(antiName, trimmed) {
				score = 10.0
			}
			record(KnowledgeHit{
				ID:      asString(r[0]),
				Label:   "AntiTerm",
				Title:   antiName,
				Summary: summary,
				Score:   score,
			})
		}

		// SituationalMaxim (fulltext + CONTAINS fallback).
		maximFT := false
		if ftQuery != "" {
			res, ftErr := conn.QueryParams(`
CALL db.index.fulltext.queryNodes('ft_maxim', $ftq, {limit: $limit})
YIELD node, score
RETURN node.id, node.name, node.trigger_symptom, node.guidance, score
`, map[string]any{"ftq": ftQuery, "limit": int64(limit * 2)})
			if ftErr == nil && len(res.Rows) > 0 {
				maximFT = true
				for _, r := range res.Rows {
					summary := asString(r[2])
					if g := asString(r[3]); g != "" {
						if summary != "" {
							summary += " — " + g
						} else {
							summary = g
						}
					}
					record(KnowledgeHit{
						ID:      asString(r[0]),
						Label:   "SituationalMaxim",
						Title:   asString(r[1]),
						Summary: summary,
						Score:   2.5 + asFloat64(r[4]),
					})
				}
			}
		}
		if !maximFT {
			res, err := conn.QueryParams(`
MATCH (m:SituationalMaxim)
WHERE toLower(m.name) CONTAINS $q
   OR toLower(m.trigger_symptom) CONTAINS $q
   OR toLower(m.math_object) CONTAINS $q
   OR toLower(m.guidance) CONTAINS $q
RETURN m.id, m.name, m.trigger_symptom, m.guidance
`, map[string]any{"q": lowerQ})
			if err != nil {
				return fmt.Errorf("graph: search maxims: %w", err)
			}
			for _, r := range res.Rows {
				summary := asString(r[2])
				if g := asString(r[3]); g != "" && summary == "" {
					summary = g
				}
				record(KnowledgeHit{
					ID:      asString(r[0]),
					Label:   "SituationalMaxim",
					Title:   asString(r[1]),
					Summary: summary,
					Score:   4.5,
				})
			}
		}

		// Runbook search.
		rbRes, err := conn.QueryParams(`
MATCH (rb:Runbook)
WHERE toLower(rb.title) CONTAINS $q
   OR toLower(rb.description) CONTAINS $q
   OR toLower(rb.when_to_use) CONTAINS $q
   OR toLower(rb.steps) CONTAINS $q
   OR (size($tokens) > 0 AND ANY(tok IN $tokens WHERE
        toLower(rb.title) CONTAINS tok
        OR toLower(rb.description) CONTAINS tok
        OR toLower(rb.when_to_use) CONTAINS tok))
RETURN rb.id, rb.title, rb.description
`, map[string]any{"q": lowerQ, "tokens": tokens})
		if err != nil {
			return fmt.Errorf("graph: search runbooks: %w", err)
		}
		for _, r := range rbRes.Rows {
			score := 4.0
			if strings.Contains(strings.ToLower(asString(r[1])), lowerQ) {
				score = 7.0
			}
			record(KnowledgeHit{
				ID:      asString(r[0]),
				Label:   "Runbook",
				Title:   asString(r[1]),
				Summary: asString(r[2]),
				Score:   score,
			})
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	out := make([]KnowledgeHit, 0, len(hits))
	for _, h := range hits {
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// RulesForScope retrieves Rule and ShapeConstraint nodes filtered by optional
// scope and RFC 2119 modality. Empty filters match all entries.
func (s *ReadStore) RulesForScope(scope string, modality string, limit int) ([]RuleHit, []ShapeHit, error) {
	normScope := strings.ToLower(strings.TrimSpace(scope))
	normMod := normalizeModalityFilter(modality)

	var (
		rules  []RuleHit
		shapes []ShapeHit
	)

	err := s.withConn(func(conn *relate.Connection) error {
		ruleRes, err := conn.QueryParams(`
MATCH (r:Rule)
WHERE ($scope = '' OR toLower(r.scope) = $scope)
  AND ($mod = '' OR toUpper(r.modality) = $mod)
RETURN r.id, r.source, r.category, r.modality, r.title, r.body, r.scope
ORDER BY r.id
`, map[string]any{"scope": normScope, "mod": normMod})
		if err != nil {
			return fmt.Errorf("graph: query rules: %w", err)
		}
		for _, r := range ruleRes.Rows {
			rules = append(rules, RuleHit{
				ID:       asString(r[0]),
				Source:   asString(r[1]),
				Category: asString(r[2]),
				Modality: asString(r[3]),
				Title:    asString(r[4]),
				Body:     asString(r[5]),
				Scope:    asString(r[6]),
			})
		}

		shapeRes, err := conn.Query(`
MATCH (sc:ShapeConstraint)
RETURN sc.id, sc.shape_name, sc.target_class, sc.path, sc.pattern, sc.min_count, sc.max_count, sc.message, sc.source_file
ORDER BY sc.id
`)
		if err != nil {
			return fmt.Errorf("graph: query shape constraints: %w", err)
		}
		for _, r := range shapeRes.Rows {
			hit := decodeShapeHit(r)
			if !shapeMatchesScope(hit, normScope) {
				continue
			}
			if !shapeMatchesModality(hit, normMod) {
				continue
			}
			shapes = append(shapes, hit)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	if limit > 0 {
		if len(rules) > limit {
			rules = rules[:limit]
		}
		if len(shapes) > limit {
			shapes = shapes[:limit]
		}
	}
	return rules, shapes, nil
}

// InvariantsForSymbols fetches preconditions, sentinel errors, invariants, and
// governing invariant sections for each symbol ID or name in symbolIDs.
func (s *ReadStore) InvariantsForSymbols(symbolIDs []string) ([]SymbolInvariants, error) {
	if len(symbolIDs) == 0 {
		return nil, nil
	}

	var out []SymbolInvariants
	seen := make(map[string]struct{}, len(symbolIDs))

	err := s.withConn(func(conn *relate.Connection) error {
		for _, rawKey := range symbolIDs {
			key := strings.TrimSpace(rawKey)
			if key == "" {
				continue
			}
			res, err := conn.QueryParams(`
MATCH (s:Symbol)
WHERE s.id = $key
   OR s.qualified_name = $key
   OR s.name = $key
   OR toLower(s.qualified_name) = $lower
   OR toLower(s.name) = $lower
RETURN s.id, s.package_name, s.name, s.qualified_name, s.req,
       CASE
         WHEN s.id = $key THEN 0
         WHEN s.qualified_name = $key THEN 1
         WHEN s.name = $key THEN 2
         WHEN toLower(s.qualified_name) = $lower THEN 3
         ELSE 4
       END AS prio
ORDER BY prio ASC, s.id ASC
LIMIT 1
`, map[string]any{"key": key, "lower": strings.ToLower(key)})
			if err != nil {
				return fmt.Errorf("graph: resolve symbol %q for invariants: %w", key, err)
			}
			if len(res.Rows) == 0 {
				continue
			}

			row := res.Rows[0]
			symID := asString(row[0])
			if _, dup := seen[symID]; dup {
				continue
			}
			seen[symID] = struct{}{}

			item := SymbolInvariants{
				SymbolID:      symID,
				Package:       asString(row[1]),
				Name:          asString(row[2]),
				QualifiedName: asString(row[3]),
				Precondition:  asString(row[4]),
			}

			if reqRes, err := conn.QueryParams(
				"MATCH (s:Symbol {id: $id})-[:REQUIRES]->(p:Precondition) RETURN p.expr LIMIT 1",
				map[string]any{"id": symID},
			); err != nil {
				return fmt.Errorf("graph: query precondition for %s: %w", symID, err)
			} else if len(reqRes.Rows) > 0 {
				item.Precondition = asString(reqRes.Rows[0][0])
			}

			throws, err := querySymbolThrows(conn, symID)
			if err != nil {
				return err
			}
			item.Throws = throws

			invs, err := querySymbolInvariants(conn, symID)
			if err != nil {
				return err
			}
			item.Invariants = invs

			secs, err := querySymbolInvariantSections(conn, symID)
			if err != nil {
				return err
			}
			item.InvariantSections = secs

			out = append(out, item)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// AllAntiTerms returns every discouraged AntiTerm name in sorted order.
func (s *ReadStore) AllAntiTerms() ([]string, error) {
	var names []string
	err := s.withConn(func(conn *relate.Connection) error {
		res, err := conn.Query("MATCH (a:AntiTerm) RETURN a.name ORDER BY a.name")
		if err != nil {
			return fmt.Errorf("graph: query anti-terms: %w", err)
		}
		names = make([]string, 0, len(res.Rows))
		for _, r := range res.Rows {
			if n := asString(r[0]); n != "" {
				names = append(names, n)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return names, nil
}

// RunReadCypher executes a read-only Cypher statement and normalizes all Relate
// graph cells (Node, Relationship, Path, temporal/geo/vector values) into
// JSON-serializable Go maps and slices.
func (s *ReadStore) RunReadCypher(cypher string, params map[string]any) (*CypherResult, error) {
	if strings.TrimSpace(cypher) == "" {
		return nil, fmt.Errorf("%w: cypher statement MUST be non-empty", ErrInvalidInput)
	}
	if isWriteCypher(cypher) {
		return nil, ErrReadOnly
	}

	var out *CypherResult
	err := s.withConn(func(conn *relate.Connection) error {
		res, err := conn.QueryParams(cypher, params)
		if err != nil {
			if strings.Contains(err.Error(), "WriteOnReadOnlyAccessDatabase") {
				return fmt.Errorf("%w: %v", ErrReadOnly, err)
			}
			return err
		}
		cols := make([]string, len(res.Columns))
		copy(cols, res.Columns)
		rows := make([][]any, len(res.Rows))
		for i, rawRow := range res.Rows {
			row := make([]any, len(rawRow))
			for j, cell := range rawRow {
				row[j] = normalizeCell(cell)
			}
			rows[i] = row
		}
		out = &CypherResult{
			Columns: cols,
			Rows:    rows,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// GraphCounts returns exact node counts for all 16 primary labels plus the
// total relationship count under key "Edges".
func (s *ReadStore) GraphCounts() (map[string]int64, error) {
	counts := make(map[string]int64, len(primaryLabels)+1)
	err := s.withConn(func(conn *relate.Connection) error {
		for _, label := range primaryLabels {
			res, err := conn.Query(fmt.Sprintf("MATCH (n:%s) RETURN count(n)", label))
			if err != nil {
				return fmt.Errorf("graph: count %s: %w", label, err)
			}
			if len(res.Rows) > 0 && len(res.Rows[0]) > 0 {
				counts[label] = asInt64(res.Rows[0][0])
			} else {
				counts[label] = 0
			}
		}
		edgeCount, err := countEdges(conn)
		if err != nil {
			return err
		}
		counts["Edges"] = edgeCount
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

func querySymbolThrows(conn *relate.Connection, symID string) ([]ErrorRef, error) {
	res, err := conn.QueryParams(
		"MATCH (s:Symbol {id: $id})-[:THROWS]->(e:Error) RETURN e.id, e.name, e.signature ORDER BY e.id",
		map[string]any{"id": symID},
	)
	if err != nil {
		return nil, fmt.Errorf("graph: query throws for %s: %w", symID, err)
	}
	var out []ErrorRef
	for _, r := range res.Rows {
		out = append(out, ErrorRef{
			ID:        asString(r[0]),
			Name:      asString(r[1]),
			Signature: asString(r[2]),
		})
	}
	return out, nil
}

func querySymbolInvariants(conn *relate.Connection, symID string) ([]InvariantRef, error) {
	res, err := conn.QueryParams(
		"MATCH (s:Symbol {id: $id})-[:PROVES]->(inv:Invariant) RETURN inv.id, inv.name, inv.expr ORDER BY inv.id",
		map[string]any{"id": symID},
	)
	if err != nil {
		return nil, fmt.Errorf("graph: query invariants for %s: %w", symID, err)
	}
	if len(res.Rows) == 0 {
		return nil, nil
	}

	refsByInv := make(map[string][]string)
	refRes, err := conn.QueryParams(
		"MATCH (s:Symbol {id: $id})-[:PROVES]->(inv:Invariant)-[:REFERENCES]->(t) RETURN inv.id, t.id ORDER BY inv.id, t.id",
		map[string]any{"id": symID},
	)
	if err == nil {
		for _, r := range refRes.Rows {
			invID := asString(r[0])
			targetID := asString(r[1])
			if invID != "" && targetID != "" {
				refsByInv[invID] = append(refsByInv[invID], targetID)
			}
		}
	}

	out := make([]InvariantRef, 0, len(res.Rows))
	for _, r := range res.Rows {
		id := asString(r[0])
		out = append(out, InvariantRef{
			ID:         id,
			Name:       asString(r[1]),
			Expr:       asString(r[2]),
			References: refsByInv[id],
		})
	}
	return out, nil
}

func querySymbolInvariantSections(conn *relate.Connection, symID string) ([]InvariantSectionRef, error) {
	res, err := conn.QueryParams(
		"MATCH (sec:InvariantSection)-[:GOVERNS]->(s:Symbol {id: $id}) RETURN sec.id, sec.section_number, sec.title, sec.formula, sec.property_test_prefix ORDER BY sec.section_number",
		map[string]any{"id": symID},
	)
	if err != nil {
		return nil, fmt.Errorf("graph: query invariant sections for %s: %w", symID, err)
	}
	var out []InvariantSectionRef
	for _, r := range res.Rows {
		out = append(out, InvariantSectionRef{
			ID:                 asString(r[0]),
			SectionNumber:      asString(r[1]),
			Title:              asString(r[2]),
			Formula:            asString(r[3]),
			PropertyTestPrefix: asString(r[4]),
		})
	}
	return out, nil
}

func decodeShapeHit(row []any) ShapeHit {
	return ShapeHit{
		ID:          asString(row[0]),
		ShapeName:   asString(row[1]),
		TargetClass: asString(row[2]),
		Path:        asString(row[3]),
		Pattern:     asString(row[4]),
		MinCount:    asOptionalIntPtr(row[5]),
		MaxCount:    asOptionalIntPtr(row[6]),
		Message:     asString(row[7]),
		SourceFile:  asString(row[8]),
	}
}

func normalizeModalityFilter(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "_")
	return s
}

func shapeMatchesScope(hit ShapeHit, scope string) bool {
	if scope == "" {
		return true
	}
	tc := strings.ToLower(hit.TargetClass)
	if tc == scope {
		return true
	}
	if strings.Contains(strings.ToLower(hit.ShapeName), scope) ||
		strings.Contains(strings.ToLower(hit.SourceFile), scope) {
		return true
	}
	switch scope {
	case "fallible_boundary", "pure_math_op":
		return tc == "function" || tc == "method" || tc == "error" || tc == "type"
	case "docs", "wiki":
		return tc == "surfacegraph" || tc == "package" || tc == "source" || tc == "runbook" || tc == "persona"
	case "tests":
		return tc == "invariant"
	default:
		return false
	}
}

func shapeMatchesModality(hit ShapeHit, mod string) bool {
	if mod == "" {
		return true
	}
	classified := string(kb.ClassifyModality(hit.Message))
	if classified == mod {
		return true
	}
	// SHACL property constraints without explicit RFC 2119 phrasing are
	// structurally mandatory (MUST).
	return mod == string(kb.ModalityMust) && classified == string(kb.ModalityInfo)
}

// queryTokens extracts lowercase alphanumeric tokens safe for Relate's strict
// Lucene full-text query syntax (avoiding operators, punctuation, and ranges).
func queryTokens(raw string) []string {
	tokens := make([]string, 0)
	seen := make(map[string]struct{})
	var cur strings.Builder
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		tok := cur.String()
		cur.Reset()
		if len(tok) < 2 {
			return
		}
		if _, ok := seen[tok]; ok {
			return
		}
		seen[tok] = struct{}{}
		tokens = append(tokens, tok)
	}

	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(unicode.ToLower(r))
		} else {
			flush()
		}
	}
	flush()
	return tokens
}

func normalizeCell(v any) any {
	switch x := v.(type) {
	case nil, bool, int64, float64, string:
		return x
	case relate.Node:
		return map[string]any{
			"_type":      "node",
			"element_id": x.ElementID,
			"id":         x.ID,
			"labels":     nonNilStrings(x.Labels),
			"properties": normalizeMap(x.Properties),
		}
	case *relate.Node:
		if x == nil {
			return nil
		}
		return normalizeCell(*x)
	case relate.Relationship:
		return map[string]any{
			"_type":            "relationship",
			"element_id":       x.ElementID,
			"start_element_id": x.StartElementID,
			"end_element_id":   x.EndElementID,
			"id":               x.ID,
			"start_id":         x.StartID,
			"end_id":           x.EndID,
			"type":             x.Type,
			"properties":       normalizeMap(x.Properties),
		}
	case *relate.Relationship:
		if x == nil {
			return nil
		}
		return normalizeCell(*x)
	case relate.Path:
		out := make([]any, len(x))
		for i, elem := range x {
			out[i] = normalizeCell(elem)
		}
		return out
	case relate.Date:
		return map[string]any{"_type": "date", "year": x.Year, "month": x.Month, "day": x.Day}
	case relate.LocalTime:
		return map[string]any{"_type": "local_time", "hour": x.Hour, "minute": x.Minute, "second": x.Second, "nanosecond": x.Nanosecond}
	case relate.Time:
		return map[string]any{"_type": "time", "hour": x.Hour, "minute": x.Minute, "second": x.Second, "nanosecond": x.Nanosecond, "offset_seconds": x.OffsetSeconds}
	case relate.LocalDateTime:
		return map[string]any{"_type": "local_datetime", "year": x.Year, "month": x.Month, "day": x.Day, "hour": x.Hour, "minute": x.Minute, "second": x.Second, "nanosecond": x.Nanosecond}
	case relate.DateTime:
		return map[string]any{"_type": "datetime", "year": x.Year, "month": x.Month, "day": x.Day, "hour": x.Hour, "minute": x.Minute, "second": x.Second, "nanosecond": x.Nanosecond, "offset_seconds": x.OffsetSeconds, "zone": x.Zone}
	case relate.Duration:
		return map[string]any{"_type": "duration", "months": x.Months, "days": x.Days, "seconds": x.Seconds, "nanos": x.Nanos}
	case relate.Point:
		m := map[string]any{"_type": "point", "srid": x.SRID, "dimension": x.Dimension, "x": x.X, "y": x.Y}
		if x.Dimension == 3 {
			m["z"] = x.Z
		}
		return m
	case relate.Vector:
		return map[string]any{"_type": "vector", "dtype": x.DType, "ints": x.Ints, "floats": x.Floats}
	case []any:
		out := make([]any, len(x))
		for i, elem := range x {
			out[i] = normalizeCell(elem)
		}
		return out
	case map[string]any:
		return normalizeMap(x)
	default:
		return fmt.Sprint(x)
	}
}

func normalizeMap(m map[string]any) map[string]any {
	if len(m) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = normalizeCell(v)
	}
	return out
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func asInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	default:
		return 0
	}
}

func asFloat64(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case int:
		return float64(x)
	default:
		return 0
	}
}

func asOptionalIntPtr(v any) *int {
	if v == nil {
		return nil
	}
	n := int(asInt64(v))
	return &n
}
