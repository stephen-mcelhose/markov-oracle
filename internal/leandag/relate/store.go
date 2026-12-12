package relate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	relatedb "github.com/relatedb/relate/clients/go"
	"github.com/stephen-mcelhose/markov-oracle/internal/leandag"
)

const txBatchSize = 500

// Store persists and queries a Lean 4 proof DAG in an isolated RelateDB file.
type Store struct {
	db *relatedb.Database
}

// Open opens (or creates) an isolated RelateDB database at dbPath and applies
// the Lean 4 proof-DAG schema.
func Open(dbPath string) (*Store, error) {
	trimmed := strings.TrimSpace(dbPath)
	if trimmed == "" {
		return nil, errors.New("leandag/relate: dbPath MUST be non-empty")
	}
	if err := os.MkdirAll(filepath.Dir(trimmed), 0o755); err != nil {
		return nil, fmt.Errorf("leandag/relate: mkdir %q: %w", filepath.Dir(trimmed), err)
	}

	db, err := relatedb.Open(trimmed)
	if err != nil {
		return nil, fmt.Errorf("leandag/relate: open %q: %w", trimmed, err)
	}

	conn, err := db.Connect()
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("leandag/relate: connect: %w", err)
	}
	defer conn.Close()

	if err := ApplySchema(conn); err != nil {
		db.Close()
		return nil, err
	}

	return &Store{db: db}, nil
}

// Close closes the underlying RelateDB handle.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	s.db.Close()
	return nil
}

// SaveCorpus idempotently persists a parsed CorpusGraph into RelateDB using
// chunked explicit transactions and finishes with db.Checkpoint().
func (s *Store) SaveCorpus(ctx context.Context, corpus *leandag.CorpusGraph) (leandag.SaveStats, error) {
	if s == nil || s.db == nil {
		return leandag.SaveStats{}, errors.New("leandag/relate: store is closed")
	}
	if corpus == nil {
		return leandag.SaveStats{}, errors.New("leandag/relate: corpus MUST NOT be nil")
	}

	conn, err := s.db.Connect()
	if err != nil {
		return leandag.SaveStats{}, fmt.Errorf("leandag/relate: connect: %w", err)
	}
	defer conn.Close()

	var stats leandag.SaveStats

	if err := runBatched(ctx, conn, len(corpus.StandardAxiom), func(i int) error {
		ax := corpus.StandardAxiom[i]
		_, err := conn.QueryParams(
			"MERGE (a:Axiom {id: $id}) SET a.name = $name, a.is_standard = true",
			map[string]any{"id": leandag.AxiomURNPrefix + ax, "name": ax},
		)
		if err == nil {
			stats.Axioms++
		}
		return err
	}); err != nil {
		return stats, fmt.Errorf("leandag/relate: save axioms: %w", err)
	}

	if err := runBatched(ctx, conn, len(corpus.Attributes), func(i int) error {
		attr := corpus.Attributes[i]
		_, err := conn.QueryParams(
			"MERGE (a:Attribute {id: $id}) SET a.name = $name",
			map[string]any{"id": leandag.AttributeURNPrefix + attr, "name": attr},
		)
		if err == nil {
			stats.Attributes++
		}
		return err
	}); err != nil {
		return stats, fmt.Errorf("leandag/relate: save attributes: %w", err)
	}

	if err := runBatched(ctx, conn, len(corpus.Modules), func(i int) error {
		m := corpus.Modules[i]
		_, err := conn.QueryParams(
			"MERGE (m:Module {id: $id}) "+
				"SET m.name = $name, m.file_path = $file_path, m.is_external = $is_external, "+
				"m.has_module_header = $has_module_header, m.corpus = $corpus, m.pinned_sha = $sha",
			map[string]any{
				"id":                m.URN,
				"name":              m.Name,
				"file_path":         m.FilePath,
				"is_external":       m.IsExternal,
				"has_module_header": m.HasModuleHeader,
				"corpus":            corpus.CorpusName,
				"sha":               corpus.PinnedSHA,
			},
		)
		if err == nil {
			stats.Modules++
		}
		return err
	}); err != nil {
		return stats, fmt.Errorf("leandag/relate: save modules: %w", err)
	}

	if err := runBatched(ctx, conn, len(corpus.Imports), func(i int) error {
		imp := corpus.Imports[i]
		_, err := conn.QueryParams(
			"MATCH (a:Module {id: $from}), (b:Module {id: $to}) "+
				"MERGE (a)-[r:IMPORTS]->(b) SET r.visibility = $vis",
			map[string]any{"from": imp.FromModuleURN, "to": imp.ToModuleURN, "vis": imp.Visibility},
		)
		if err == nil {
			stats.ImportEdges++
		}
		return err
	}); err != nil {
		return stats, fmt.Errorf("leandag/relate: save imports: %w", err)
	}

	if err := runBatched(ctx, conn, len(corpus.Declarations), func(i int) error {
		d := corpus.Declarations[i]
		_, err := conn.QueryParams(
			"MERGE (d:Declaration {id: $id}) "+
				"SET d.qualified_name = $qname, d.short_name = $sname, d.module_urn = $mod_urn, "+
				"d.file_path = $file_path, d.line_start = $line_start, d.line_end = $line_end, "+
				"d.kernel_kind = $kkind, d.surface_kind = $skind, d.visibility = $vis, "+
				"d.exposed = $exposed, d.is_prop = $is_prop, d.signature = $sig, "+
				"d.origin = $origin, d.usage_example = $usage",
			map[string]any{
				"id":         d.URN,
				"qname":      d.QualifiedName,
				"sname":      d.ShortName,
				"mod_urn":    d.ModuleURN,
				"file_path":  d.FilePath,
				"line_start": d.LineStart,
				"line_end":   d.LineEnd,
				"kkind":      d.KernelKind,
				"skind":      d.SurfaceKind,
				"vis":        d.Visibility,
				"exposed":    d.Exposed,
				"is_prop":    d.IsProp,
				"sig":        d.Signature,
				"origin":     string(d.Origin),
				"usage":      d.UsageExample,
			},
		)
		if err != nil {
			return err
		}
		stats.Declarations++

		if _, err := conn.QueryParams(
			"MATCH (d:Declaration {id: $did}), (m:Module {id: $mid}) MERGE (d)-[:DEFINED_IN]->(m)",
			map[string]any{"did": d.URN, "mid": d.ModuleURN},
		); err != nil {
			return err
		}
		stats.DefinedInEdges++

		for _, attr := range d.Attributes {
			if _, err := conn.QueryParams(
				"MATCH (d:Declaration {id: $did}), (a:Attribute {id: $aid}) MERGE (d)-[:HAS_ATTRIBUTE]->(a)",
				map[string]any{"did": d.URN, "aid": leandag.AttributeURNPrefix + attr},
			); err != nil {
				return err
			}
			stats.HasAttrEdges++
		}
		return nil
	}); err != nil {
		return stats, fmt.Errorf("leandag/relate: save declarations: %w", err)
	}

	if err := runBatched(ctx, conn, len(corpus.Proofs), func(i int) error {
		p := corpus.Proofs[i]
		_, err := conn.QueryParams(
			"MERGE (p:Proof {id: $id}) "+
				"SET p.declaration_urn = $durn, p.revision = $rev, p.verification_status = $status, "+
				"p.source_lines = $slines, p.proof_lines = $plines, p.tactic_count = $tactics, "+
				"p.has_sorry = $has_sorry, p.proof_term_size = $pts, p.heartbeats = $hb",
			map[string]any{
				"id":        p.URN,
				"durn":      p.DeclarationURN,
				"rev":       p.Revision,
				"status":    string(p.VerificationStatus),
				"slines":    p.SourceLines,
				"plines":    p.ProofLines,
				"tactics":   p.TacticCount,
				"has_sorry": p.HasSorry,
				"pts":       p.ProofTermSize,
				"hb":        p.Heartbeats,
			},
		)
		if err != nil {
			return err
		}
		stats.Proofs++

		if _, err := conn.QueryParams(
			"MATCH (d:Declaration {id: $did}), (p:Proof {id: $pid}) MERGE (d)-[:HAS_PROOF]->(p)",
			map[string]any{"did": p.DeclarationURN, "pid": p.URN},
		); err != nil {
			return err
		}
		stats.HasProofEdges++
		return nil
	}); err != nil {
		return stats, fmt.Errorf("leandag/relate: save proofs: %w", err)
	}

	if err := runBatched(ctx, conn, len(corpus.TypeMentions), func(i int) error {
		e := corpus.TypeMentions[i]
		_, err := conn.QueryParams(
			"MATCH (a:Declaration {id: $from}), (b:Declaration {id: $to}) MERGE (a)-[:MENTIONS_IN_TYPE]->(b)",
			map[string]any{"from": e.FromURN, "to": e.ToURN},
		)
		if err == nil {
			stats.TypeMentionEdge++
		}
		return err
	}); err != nil {
		return stats, fmt.Errorf("leandag/relate: save type mentions: %w", err)
	}

	if err := runBatched(ctx, conn, len(corpus.ProofUses), func(i int) error {
		e := corpus.ProofUses[i]
		_, err := conn.QueryParams(
			"MATCH (p:Proof {id: $from}), (d:Declaration {id: $to}) MERGE (p)-[:USES_IN_PROOF]->(d)",
			map[string]any{"from": e.FromURN, "to": e.ToURN},
		)
		if err == nil {
			stats.ProofUsesEdges++
		}
		return err
	}); err != nil {
		return stats, fmt.Errorf("leandag/relate: save proof uses: %w", err)
	}

	if err := s.db.Checkpoint(); err != nil {
		return stats, fmt.Errorf("leandag/relate: checkpoint: %w", err)
	}
	return stats, nil
}

func runBatched(ctx context.Context, conn *relatedb.Connection, total int, fn func(i int) error) error {
	for start := 0; start < total; start += txBatchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := start + txBatchSize
		if end > total {
			end = total
		}
		if err := conn.Begin(); err != nil {
			return err
		}
		for i := start; i < end; i++ {
			if err := fn(i); err != nil {
				_ = conn.Rollback()
				return err
			}
		}
		if _, err := conn.Commit(); err != nil {
			_ = conn.Rollback()
			return err
		}
	}
	return nil
}
