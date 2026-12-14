package relate

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/stephen-mcelhose/markov-oracle/internal/leanbench"
	"github.com/stephen-mcelhose/markov-oracle/internal/leandag"
)

var _ leanbench.DAGStore = (*Store)(nil)

// GetTheorem fetches a :Declaration by URN (or qualified name) along with its
// direct [:USES_IN_PROOF] and [:MENTIONS_IN_TYPE] targets.
func (s *Store) GetTheorem(_ context.Context, urn string) (leanbench.TheoremRecord, error) {
	if s == nil || s.db == nil {
		return leanbench.TheoremRecord{}, errors.New("leandag/relate: store is closed")
	}
	lookupURN := normalizeDeclURN(urn)

	conn, err := s.db.Connect()
	if err != nil {
		return leanbench.TheoremRecord{}, err
	}
	defer conn.Close()

	res, err := conn.QueryParams(`
MATCH (d:Declaration {id: $id})
RETURN d.id, d.qualified_name, d.module_urn, d.file_path, d.line_start, d.line_end, d.signature, d.usage_example
`, map[string]any{"id": lookupURN})
	if err != nil {
		return leanbench.TheoremRecord{}, fmt.Errorf("leandag/relate: get theorem %q: %w", lookupURN, err)
	}
	if len(res.Rows) == 0 {
		return leanbench.TheoremRecord{}, fmt.Errorf("leandag/relate: theorem %q not found", lookupURN)
	}

	row := res.Rows[0]
	rec := leanbench.TheoremRecord{
		URN:           asString(row[0]),
		QualifiedName: asString(row[1]),
		ModuleName:    strings.TrimPrefix(asString(row[2]), leandag.ModuleURNPrefix),
		FilePath:      asString(row[3]),
		LineStart:     asInt(row[4]),
		LineEnd:       asInt(row[5]),
		Signature:     asString(row[6]),
		UsageExample:  asString(row[7]),
	}

	usesRes, err := conn.QueryParams(`
MATCH (d:Declaration {id: $id})-[:HAS_PROOF]->(:Proof)-[:USES_IN_PROOF]->(t:Declaration)
RETURN DISTINCT t.id
`, map[string]any{"id": lookupURN})
	if err == nil {
		for _, r := range usesRes.Rows {
			rec.DirectUses = append(rec.DirectUses, asString(r[0]))
		}
	}

	typeRes, err := conn.QueryParams(`
MATCH (d:Declaration {id: $id})-[:MENTIONS_IN_TYPE]->(t:Declaration)
RETURN DISTINCT t.id
`, map[string]any{"id": lookupURN})
	if err == nil {
		for _, r := range typeRes.Rows {
			rec.TypeMentions = append(rec.TypeMentions, asString(r[0]))
		}
	}

	return rec, nil
}

// TraverseNeighborhood returns up to limit schema-bearing depth=1 neighbors
// prioritizing [:SEE_ALSO], [:USES_IN_PROOF], and [:MENTIONS_IN_TYPE].
func (s *Store) TraverseNeighborhood(_ context.Context, urn string, limit int) ([]leanbench.NeighborNode, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("leandag/relate: store is closed")
	}
	if limit <= 0 {
		limit = leanbench.MaxTouchedURNsPerTraversal
	}
	lookupURN := normalizeDeclURN(urn)

	conn, err := s.db.Connect()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	seen := make(map[string]struct{})
	var out []leanbench.NeighborNode
	appendRows := func(rows [][]any, rel string) {
		for _, r := range rows {
			if len(out) >= limit {
				return
			}
			id := asString(r[0])
			if id == "" || id == lookupURN {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, leanbench.NeighborNode{
				URN:           id,
				QualifiedName: asString(r[1]),
				Relation:      rel,
				Signature:     asString(r[2]),
				UsageExample:  asString(r[3]),
			})
		}
	}

	if res, err := conn.QueryParams(`
MATCH (d:Declaration {id: $id})-[:SEE_ALSO]->(t:Declaration)
RETURN t.id, t.qualified_name, t.signature, t.usage_example
`, map[string]any{"id": lookupURN}); err == nil {
		appendRows(res.Rows, "SEE_ALSO")
	}

	if len(out) < limit {
		if res, err := conn.QueryParams(`
MATCH (d:Declaration {id: $id})-[:HAS_PROOF]->(:Proof)-[:USES_IN_PROOF]->(t:Declaration)
RETURN DISTINCT t.id, t.qualified_name, t.signature, t.usage_example
`, map[string]any{"id": lookupURN}); err == nil {
			appendRows(res.Rows, "USES_IN_PROOF")
		}
	}

	if len(out) < limit {
		if res, err := conn.QueryParams(`
MATCH (d:Declaration {id: $id})-[:MENTIONS_IN_TYPE]->(t:Declaration)
RETURN DISTINCT t.id, t.qualified_name, t.signature, t.usage_example
`, map[string]any{"id": lookupURN}); err == nil {
			appendRows(res.Rows, "MENTIONS_IN_TYPE")
		}
	}

	return out, nil
}

// SearchMemory searches stashed verified lemmas first, then corpus declarations,
// returning schema-bearing hits with inline signatures.
func (s *Store) SearchMemory(_ context.Context, query string, limit int) ([]leanbench.MemoryHit, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("leandag/relate: store is closed")
	}
	if limit <= 0 {
		limit = 10
	}
	lowerQ := strings.ToLower(strings.TrimSpace(query))

	conn, err := s.db.Connect()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	var hits []leanbench.MemoryHit
	seen := make(map[string]struct{})
	appendHits := func(rows [][]any) {
		for _, r := range rows {
			if len(hits) >= limit {
				return
			}
			id := asString(r[0])
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			hits = append(hits, leanbench.MemoryHit{
				URN:           id,
				QualifiedName: asString(r[1]),
				Origin:        asString(r[2]),
				Signature:     asString(r[3]),
				UsageExample:  asString(r[4]),
			})
		}
	}

	// Prioritize agent-stashed verified lemmas first.
	if res, err := conn.QueryParams(`
MATCH (d:Declaration)
WHERE d.origin = 'agent_stashed'
  AND (toLower(d.qualified_name) CONTAINS $q OR toLower(d.signature) CONTAINS $q OR toLower(d.usage_example) CONTAINS $q)
RETURN d.id, d.qualified_name, d.origin, d.signature, d.usage_example
`, map[string]any{"q": lowerQ}); err == nil {
		appendHits(res.Rows)
	}

	if len(hits) < limit {
		if res, err := conn.QueryParams(`
MATCH (d:Declaration)
WHERE toLower(d.qualified_name) CONTAINS $q OR toLower(d.signature) CONTAINS $q
RETURN d.id, d.qualified_name, d.origin, d.signature, d.usage_example
LIMIT $lim
`, map[string]any{"q": lowerQ, "lim": limit}); err == nil {
			appendHits(res.Rows)
		}
	}

	return hits, nil
}

// StashLemma persists a kernel-verified reusable lemma as a schema-bearing
// :Declaration node + :Proof revision + [:DEPENDS_ON_AXIOM] edges.
func (s *Store) StashLemma(_ context.Context, req leanbench.StashLemmaRequest, check leanbench.ProofCheckResult) (string, error) {
	if s == nil || s.db == nil {
		return "", errors.New("leandag/relate: store is closed")
	}
	declURN := leandag.DeclarationURN(req.Name)
	proofURN := leandag.ProofURN(req.Name, 1)

	conn, err := s.db.Connect()
	if err != nil {
		return "", err
	}
	defer conn.Close()

	if err := conn.Begin(); err != nil {
		return "", err
	}
	rollback := true
	defer func() {
		if rollback {
			_ = conn.Rollback()
		}
	}()

	_, err = conn.QueryParams(`
MERGE (d:Declaration {id: $id})
SET d.qualified_name = $qname,
    d.short_name = $sname,
    d.kernel_kind = 'thm',
    d.surface_kind = 'lemma',
    d.visibility = 'public',
    d.exposed = true,
    d.is_prop = true,
    d.signature = $sig,
    d.origin = 'agent_stashed',
    d.usage_example = $usage
`, map[string]any{
		"id":    declURN,
		"qname": req.Name,
		"sname": lastDotSegment(req.Name),
		"sig":   req.Signature,
		"usage": req.UsageExample,
	})
	if err != nil {
		return "", fmt.Errorf("leandag/relate: stash decl %q: %w", req.Name, err)
	}

	_, err = conn.QueryParams(`
MERGE (p:Proof {id: $pid})
SET p.declaration_urn = $did,
    p.revision = 1,
    p.verification_status = 'kernel_verified',
    p.has_sorry = false,
    p.proof_term_size = $pts,
    p.heartbeats = $hb
WITH p
MATCH (d:Declaration {id: $did})
MERGE (d)-[:HAS_PROOF]->(p)
`, map[string]any{
		"pid": proofURN,
		"did": declURN,
		"pts": check.ExprSize,
		"hb":  check.Heartbeats,
	})
	if err != nil {
		return "", fmt.Errorf("leandag/relate: stash proof %q: %w", req.Name, err)
	}

	for _, ax := range check.Axioms {
		axName := strings.TrimSpace(ax)
		if axName == "" {
			continue
		}
		_, err = conn.QueryParams(`
MERGE (a:Axiom {id: $aid}) SET a.name = $name, a.is_standard = $std
WITH a
MATCH (p:Proof {id: $pid})
MERGE (p)-[:DEPENDS_ON_AXIOM]->(a)
`, map[string]any{
			"aid":  leandag.AxiomURNPrefix + axName,
			"name": axName,
			"std":  leanbench.IsStandardAxiomSet([]string{axName}),
			"pid":  proofURN,
		})
		if err != nil {
			return "", fmt.Errorf("leandag/relate: stash axiom %q: %w", axName, err)
		}
	}

	if proves := strings.TrimSpace(req.ProvesURN); proves != "" {
		provesURN := normalizeDeclURN(proves)
		_, _ = conn.QueryParams(`
MATCH (t:Declaration {id: $target}), (l:Declaration {id: $lemma})
MERGE (t)-[r:SEE_ALSO]->(l) SET r.created_by = 'lean_stash_lemma'
`, map[string]any{"target": provesURN, "lemma": declURN})
	}

	if _, err := conn.Commit(); err != nil {
		return "", err
	}
	rollback = false
	_ = s.db.Checkpoint()
	return declURN, nil
}

// ReconcileKernelModule upgrades declarations in lean_dag.rl for a module with
// kernel-exact Expr.size, axioms, and [:USES_IN_PROOF] edges from LeanOracle.
func (s *Store) ReconcileKernelModule(ctx context.Context, graph leanbench.KernelModuleGraph) (int, error) {
	if s == nil || s.db == nil {
		return 0, errors.New("leandag/relate: store is closed")
	}
	conn, err := s.db.Connect()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	updated := 0
	err = runBatched(ctx, conn, len(graph.Declarations), func(i int) error {
		kd := graph.Declarations[i]
		declURN := leandag.DeclarationURN(kd.QualifiedName)
		proofURN := leandag.ProofURN(kd.QualifiedName, 1)

		_, err := conn.QueryParams(`
MERGE (d:Declaration {id: $did})
SET d.qualified_name = $qname,
    d.short_name = $sname,
    d.kernel_kind = $kkind,
    d.is_prop = $is_prop
`, map[string]any{
			"did":     declURN,
			"qname":   kd.QualifiedName,
			"sname":   lastDotSegment(kd.QualifiedName),
			"kkind":   kd.KernelKind,
			"is_prop": kd.IsProp,
		})
		if err != nil {
			return err
		}
		if kd.IsProp {
			_, err = conn.QueryParams(`
MERGE (p:Proof {id: $pid})
SET p.declaration_urn = $did,
    p.revision = 1,
    p.verification_status = 'kernel_verified',
    p.proof_term_size = $pts
WITH p
MATCH (d:Declaration {id: $did})
MERGE (d)-[:HAS_PROOF]->(p)
`, map[string]any{
				"pid": proofURN,
				"did": declURN,
				"pts": kd.ExprSize,
			})
			if err != nil {
				return err
			}
			for _, ax := range kd.Axioms {
				_, _ = conn.QueryParams(`
MERGE (a:Axiom {id: $aid}) SET a.name = $name
WITH a
MATCH (p:Proof {id: $pid})
MERGE (p)-[:DEPENDS_ON_AXIOM]->(a)
`, map[string]any{"aid": leandag.AxiomURNPrefix + ax, "name": ax, "pid": proofURN})
			}
		}
		updated++
		return nil
	})
	if err != nil {
		return updated, err
	}
	_ = s.db.Checkpoint()
	return updated, nil
}

// Audit runs Tier 1-2 structural, referential, acyclicity, and anchor checks on lean_dag.rl.
func (s *Store) Audit(_ context.Context, anchors []string) (leanbench.AuditReport, error) {
	if s == nil || s.db == nil {
		return leanbench.AuditReport{}, errors.New("leandag/relate: store is closed")
	}
	conn, err := s.db.Connect()
	if err != nil {
		return leanbench.AuditReport{}, err
	}
	defer conn.Close()

	countQuery := func(q string) (int, error) {
		res, qErr := conn.Query(q)
		if qErr != nil || len(res.Rows) == 0 {
			return 0, qErr
		}
		return asInt(res.Rows[0][0]), nil
	}

	var rep leanbench.AuditReport
	if rep.Modules, err = countQuery("MATCH (m:Module) RETURN count(m)"); err != nil {
		return rep, err
	}
	if rep.Declarations, err = countQuery("MATCH (d:Declaration) RETURN count(d)"); err != nil {
		return rep, err
	}
	if rep.Proofs, err = countQuery("MATCH (p:Proof) RETURN count(p)"); err != nil {
		return rep, err
	}
	if rep.OrphanDeclarations, err = countQuery("MATCH (d:Declaration) WHERE d.origin = 'corpus_source' AND NOT (d)-[:DEFINED_IN]->(:Module) RETURN count(d)"); err != nil {
		return rep, err
	}
	if rep.OrphanProofs, err = countQuery("MATCH (p:Proof) WHERE NOT (:Declaration)-[:HAS_PROOF]->(p) RETURN count(p)"); err != nil {
		return rep, err
	}
	if rep.EmptySignatures, err = countQuery("MATCH (d:Declaration) WHERE d.signature IS NULL OR d.signature = '' RETURN count(d)"); err != nil {
		return rep, err
	}
	if rep.LocalImportCycles, err = countQuery("MATCH (a:Module {is_external: false})-[:IMPORTS]->(b:Module {is_external: false})-[:IMPORTS]->(a) RETURN count(a)"); err != nil {
		return rep, err
	}

	for _, anchor := range anchors {
		urn := normalizeDeclURN(anchor)
		res, qErr := conn.QueryParams("MATCH (d:Declaration {id: $id}) RETURN d.id", map[string]any{"id": urn})
		if qErr == nil && len(res.Rows) > 0 {
			rep.VerifiedAnchors = append(rep.VerifiedAnchors, anchor)
		} else {
			rep.MissingAnchors = append(rep.MissingAnchors, anchor)
		}
	}

	rep.Pass = rep.OrphanDeclarations == 0 &&
		rep.OrphanProofs == 0 &&
		rep.EmptySignatures == 0 &&
		rep.LocalImportCycles == 0 &&
		len(rep.MissingAnchors) == 0

	return rep, nil
}

func normalizeDeclURN(in string) string {
	trimmed := strings.TrimSpace(in)
	if strings.HasPrefix(trimmed, leandag.DeclarationURNPrefix) {
		return trimmed
	}
	return leandag.DeclarationURN(trimmed)
}

func lastDotSegment(name string) string {
	if idx := strings.LastIndex(name, "."); idx >= 0 {
		return name[idx+1:]
	}
	return name
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func asInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case uint64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}
